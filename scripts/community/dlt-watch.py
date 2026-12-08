#!/usr/bin/env python3
"""dlt-watch: post Dilithium network alerts and Bitcointalk replies to Discord.

Run it every few minutes (see dlt-watch.service / dlt-watch.timer). Each run:

  * checks every node API in DLT_NODES and alerts when a node goes down or
    comes back, when no block has been found for DLT_STALL_MINUTES, and when
    the chain moves again after a stall;
  * alerts when a new block pays its reward to a dlt1 address (unspendable);
  * alerts when a new block pays its reward to a dlt1 address (unspendable);
  * posts any new replies in the Bitcointalk thread DLT_BT_TOPIC;
  * once a day at DLT_SUMMARY_HOUR (UTC), posts a network summary.

Settings come from environment variables (put them in /etc/dlt-watch.env):

  DLT_WEBHOOK         Discord webhook URL. Without it, messages are printed.
  DLT_NODES           comma-separated node API URLs
                      (default: https://api.dilithiumcoin.com,http://198.23.187.153:8001)
  DLT_BT_TOPIC        Bitcointalk topic number, e.g. 5612345 (optional)
  DLT_STALL_MINUTES   alert when the newest block is older than this (default 60)
  DLT_SUMMARY_HOUR    UTC hour for the daily summary, -1 to disable (default 14)
  DLT_STATE           state file (default ~/.dlt-watch.json)

Standard library only, so it runs on any machine with Python 3.8+.
Use --dry-run to print instead of posting, and --check to post a test message.
"""

import html
import json
import os
import re
import sys
import time
import urllib.request

UA = "dlt-watch/1.0 (+https://dilithiumcoin.com)"
WEBHOOK = os.environ.get("DLT_WEBHOOK", "")
NODES = [u.strip().rstrip("/") for u in os.environ.get(
    "DLT_NODES", "https://api.dilithiumcoin.com,http://198.23.187.153:8001").split(",") if u.strip()]
BT_TOPIC = os.environ.get("DLT_BT_TOPIC", "").strip()
STALL_MIN = int(os.environ.get("DLT_STALL_MINUTES", "60"))
SUMMARY_HOUR = int(os.environ.get("DLT_SUMMARY_HOUR", "14"))
STATE_PATH = os.path.expanduser(os.environ.get("DLT_STATE", "~/.dlt-watch.json"))
REALERT_SECONDS = 6 * 3600  # repeat a stall alert this often while it lasts
DRY = "--dry-run" in sys.argv


def get(url, timeout=15):
    req = urllib.request.Request(url, headers={"User-Agent": UA})
    with urllib.request.urlopen(req, timeout=timeout) as r:
        return r.read()


def get_json(url):
    return json.loads(get(url))


def post(text):
    """Send one message (Discord caps content at 2000 characters)."""
    text = text[:1990]
    if DRY or not WEBHOOK:
        print("---\n" + text)
        return
    body = json.dumps({"content": text, "allowed_mentions": {"parse": []}}).encode()
    req = urllib.request.Request(WEBHOOK, data=body, method="POST", headers={
        "Content-Type": "application/json", "User-Agent": UA})
    for attempt in range(3):
        try:
            urllib.request.urlopen(req, timeout=15).read()
            time.sleep(1)  # stay well under Discord's webhook rate limit
            return
        except urllib.error.HTTPError as e:
            if e.code == 429:
                time.sleep(float(e.headers.get("Retry-After", "2")) + 0.5)
                continue
            raise


def load_state():
    try:
        with open(STATE_PATH) as f:
            return json.load(f)
    except (OSError, ValueError):
        return {}


def save_state(state):
    tmp = STATE_PATH + ".tmp"
    with open(tmp, "w") as f:
        json.dump(state, f, indent=1)
    os.replace(tmp, STATE_PATH)


def ago(seconds):
    seconds = int(seconds)
    if seconds < 3600:
        return f"{seconds // 60} min"
    if seconds < 172800:
        return f"{seconds / 3600:.1f} h"
    return f"{seconds / 86400:.1f} days"


def rate(hs):
    for unit, div in (("GH/s", 1e9), ("MH/s", 1e6), ("kH/s", 1e3)):
        if hs >= div:
            return f"{hs / div:.1f} {unit}"
    return f"{hs:.0f} H/s"


# --- network ----------------------------------------------------------------

def node_status(url):
    d = get_json(url + "/status")["data"]
    tip = d["blockchain_height"] - 1
    block = get_json(f"{url}/block?index={tip}")["data"]
    return {"tip": tip, "time": block["Timestamp"], "bits": d.get("difficulty_bits", 0),
            "hash": d.get("last_block_hash", "")}


def block_time(url, index):
    return get_json(f"{url}/block?index={index}")["data"]["Timestamp"]


def check_network(state):
    now = time.time()
    up = state.setdefault("nodes_up", {})
    best = None
    best_url = None
    for url in NODES:
        try:
            st = node_status(url)
        except Exception as e:  # noqa: BLE001 - any failure means "down"
            if up.get(url, True):
                post(f":red_circle: Node **{url}** is not answering ({type(e).__name__}).")
            up[url] = False
            continue
        if not up.get(url, True):
            post(f":green_circle: Node **{url}** is back (block #{st['tip']:,}).")
        up[url] = True
        if best is None or st["tip"] > best["tip"]:
            best, best_url = st, url

    if best is None:
        return None, None

    # Nodes that are up but far behind the best one.
    behind = state.setdefault("behind", {})
    for url in NODES:
        if not up.get(url) or url == best_url:
            continue
        try:
            tip = get_json(url + "/status")["data"]["blockchain_height"] - 1
        except Exception:  # noqa: BLE001
            continue
        lag = best["tip"] - tip
        if lag > 10 and not behind.get(url):
            post(f":warning: Node **{url}** is {lag} blocks behind (#{tip:,} vs #{best['tip']:,}).")
            behind[url] = True
        elif lag <= 2 and behind.get(url):
            post(f":white_check_mark: Node **{url}** has caught up (#{tip:,}).")
            behind[url] = False

    # Stall detection: newest block too old.
    age = now - best["time"]
    stall = state.setdefault("stall", {"active": False, "last_alert": 0})
    if age > STALL_MIN * 60:
        if not stall["active"] or now - stall["last_alert"] > REALERT_SECONDS:
            post(f":hourglass: No new block for **{ago(age)}**. Tip is #{best['tip']:,} at "
                 f"difficulty {best['bits']} bits. Miners needed: anyone running "
                 f"`dilithium-cpu-gpu-miner` helps the chain move again.")
            stall["last_alert"] = now
        stall["active"] = True
    elif stall["active"]:
        post(f":white_check_mark: Blocks are flowing again: #{best['tip']:,} found "
             f"{ago(age)} ago (difficulty {best['bits']} bits).")
        stall["active"] = False
    return best, best_url


def daily_summary(state, best, url):
    if SUMMARY_HOUR < 0 or best is None:
        return
    today = time.strftime("%Y-%m-%d", time.gmtime())
    if time.gmtime().tm_hour < SUMMARY_HOUR or state.get("summary_day") == today:
        return
    state["summary_day"] = today
    tip = best["tip"]
    now = time.time()
    # Count blocks in the last 24 h by stepping back until we pass the cutoff.
    lo, hi = max(0, tip - 5000), tip
    if block_time(url, lo) > now - 86400:
        lo = max(0, tip - 50000)
    while lo < hi:  # first block with time >= cutoff
        mid = (lo + hi) // 2
        if block_time(url, mid) < now - 86400:
            lo = mid + 1
        else:
            hi = mid
    blocks_24h = tip - lo + 1 if block_time(url, lo) >= now - 86400 else 0
    supply = tip * 50  # 50 DLT per block until the first halving
    lines = [f":bar_chart: **Dilithium daily** ({today})",
             f"Height: #{tip:,} | blocks in 24 h: {blocks_24h} (target 1,440)",
             f"Difficulty: {best['bits']} bits"]
    if blocks_24h:
        lines.append(f"Network hashrate (estimate): {rate((2 ** best['bits']) * blocks_24h / 86400)}")
    if tip < 250000:
        lines.append(f"Supply: {supply:,} DLT | first halving in {250000 - tip:,} blocks")
    post("\n".join(lines))


def check_dlt1_rewards(state, url, tip):
    """Alert when new blocks pay their reward to the dlt1 address form.

    Rewards paid to "dlt1..." are credited to that literal string and can't
    be spent (until the v5 fork merges them); the miner usually doesn't know.
    One alert per address per day, with a block count.
    """
    last = state.get("scan_height")
    if last is None or last > tip:
        state["scan_height"] = tip  # first run: start from the tip
        return
    found = {}
    try:
        for h in range(last + 1, min(tip, last + 100) + 1):  # catch up gently
            txs = get_json(f"{url}/block?index={h}")["data"].get("transactions") or []
            for tx in txs:
                to = tx.get("to", "")
                if tx.get("from") == "SYSTEM" and to.startswith("dlt1") and len(to) == 48:
                    found.setdefault(to, []).append(h)
            state["scan_height"] = h
            time.sleep(0.2)  # stay well under the node's read rate limit
    finally:
        alerted = state.setdefault("dlt1_alerted", {})
        now = time.time()
        for to, heights in found.items():
            if now - alerted.get(to, 0) < 86400:
                continue
            alerted[to] = now
            raw = to[4:44]
            post(f":rotating_light: {len(heights)} new block(s) (latest #{heights[-1]:,}) paid their reward to "
                 f"**{to}**, the dlt1 form of `{raw}`. Rewards sent to the dlt1 form can't be spent. "
                 f"If that's your address: upgrade your miner to v4.4.3 or newer, or mine to `{raw}`. "
                 f"https://dilithiumcoin.com/docs#mining-address")


# --- Bitcointalk --------------------------------------------------------------

HEAD_RE = re.compile(r"Title: <b>(?P<title>.*?)</b><br />\s*Post by: <b>(?P<author>.*?)</b> on <b>(?P<date>.*?)</b>\s*<hr />", re.S)


def parse_posts(doc):
    """Split SMF's printpage view into (author, date, body_html) per post."""
    posts = []
    for chunk in doc.split('<hr size="2" width="100%" />')[1:]:
        m = HEAD_RE.search(chunk)
        if m:
            body = chunk[m.end():].split('<div align="center" class="smalltext">', 1)[0]  # page footer
            body = body.rsplit("</div>", 1)[0]
            posts.append((m["author"], m["date"], body))
    return posts


def text_of(fragment):
    t = re.sub(r"<br\s*/?>", "\n", fragment)
    t = re.sub(r"<div class=\"quoteheader\">.*?</div>", "", t, flags=re.S)
    t = re.sub(r"<div class=\"quote\">.*?</div>", "[quote]", t, flags=re.S)
    t = re.sub(r"<[^>]+>", "", t)
    t = html.unescape(t)
    return re.sub(r"\n{3,}", "\n\n", t).strip()


def check_bitcointalk(state):
    if not BT_TOPIC:
        return
    page = get(f"https://bitcointalk.org/index.php?action=printpage;topic={BT_TOPIC}.0", timeout=30)
    posts = parse_posts(page.decode("iso-8859-1", errors="replace"))
    if not posts:
        return  # layout changed or blocked; try again next run
    key = f"bt_{BT_TOPIC}"
    seen = state.get(key)
    if seen is None:  # first run: start from here, don't flood the channel
        state[key] = len(posts)
        post(f":eyes: Watching Bitcointalk topic {BT_TOPIC} ({len(posts)} posts so far).")
        return
    for i, (author, date, body_html) in enumerate(posts[seen:], start=seen):
        body = text_of(body_html)
        if len(body) > 900:
            body = body[:900] + " ..."
        link = f"https://bitcointalk.org/index.php?topic={BT_TOPIC}.{(i // 20) * 20}"
        post(f":speech_balloon: **{html.unescape(author)}** replied ({date}):\n"
             f">>> {body}\n{link}")
    state[key] = len(posts)


def main():
    if "--check" in sys.argv:
        post(":wave: dlt-watch is connected.")
        return
    state = load_state()
    try:
        best, url = check_network(state)
        if best is not None:
            daily_summary(state, best, url)
            check_dlt1_rewards(state, url, best["tip"])
            check_dlt1_rewards(state, url, best["tip"])
    except Exception as e:  # noqa: BLE001 - keep the forum check running
        print(f"network check failed: {e}", file=sys.stderr)
    try:
        check_bitcointalk(state)
    except Exception as e:  # noqa: BLE001
        print(f"bitcointalk check failed: {e}", file=sys.stderr)
    save_state(state)


if __name__ == "__main__":
    main()
