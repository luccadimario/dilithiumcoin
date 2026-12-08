# dlt-watch

Posts to a Discord channel when:

- a node API stops answering, comes back, or falls behind;
- no block has been found for an hour (and again when blocks resume);
- a new block pays its reward to a `dlt1` address (those coins can't be spent; one alert per address per day);
- someone replies in the Bitcointalk [ANN] thread;
- once a day: height, blocks in the last 24 h, difficulty, hashrate estimate.

## Set up (Raspberry Pi or any Linux box)

1. In Discord: channel settings > Integrations > Webhooks > New Webhook. Copy its URL.
2. On the Pi:

```bash
install -m 755 dlt-watch.py ~/bin/dlt-watch.py
sudo tee /etc/dlt-watch.env >/dev/null <<'EOF'
DLT_WEBHOOK=https://discord.com/api/webhooks/...
DLT_BT_TOPIC=
EOF
sudo chmod 600 /etc/dlt-watch.env
sudo cp dlt-watch.service dlt-watch.timer /etc/systemd/system/
sudo systemctl daemon-reload
sudo env $(sudo cat /etc/dlt-watch.env | xargs) python3 ~/bin/dlt-watch.py --check   # posts a test message
sudo systemctl enable --now dlt-watch.timer
```

3. When the [ANN] thread is up, put its topic number in `DLT_BT_TOPIC`
   (the number after `topic=` in the URL). The first run posts "Watching...",
   then every new reply.

Run `python3 dlt-watch.py --dry-run` to print messages instead of posting.
See the top of `dlt-watch.py` for all settings.
