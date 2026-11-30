(() => {
  'use strict';
  const $ = (id) => document.getElementById(id);
  const el = (tag, cls, text) => {
    const e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text != null) e.textContent = text;
    return e;
  };
  const fmt = (n, max = 2) => Number(n).toLocaleString('en-US', { maximumFractionDigits: max });

  async function api(path, opts) {
    const res = await fetch(path, opts);
    let body = null;
    try { body = await res.json(); } catch (_) { /* ignore */ }
    if (!res.ok) throw new Error((body && body.error) || `Request failed (${res.status})`);
    return body;
  }

  // ---------------------------------------------------------------- buy view
  let info = null;
  let unit = 'dlt';
  let currency = null;

  async function showBuy() {
    $('buy-view').hidden = false;
    try {
      info = await api('/api/desk/info');
    } catch (e) {
      $('form-error').textContent = 'Could not load the desk. Please refresh in a moment.';
      $('form-error').hidden = false;
      return;
    }
    $('price').textContent = info.price_usd ? `$${info.price_usd}` : 'Sold out';
    $('remaining').textContent = `${fmt(info.remaining_dlt, 0)} of ${fmt(info.total_dlt, 0)} DLT left`;
    $('paused').hidden = !info.paused;
    $('soldout').hidden = !info.sold_out;
    $('buy-form').hidden = info.paused || info.sold_out;
    $('limits').textContent =
      `Orders from $${info.min_order_usd} to $${info.max_order_usd}` +
      (info.max_order_dlt ? ` (up to about ${fmt(info.max_order_dlt, 0)} DLT right now)` : '') +
      `. Up to $${info.max_address_daily} per address per day. Your price is held for ${info.quote_minutes} minutes.`;

    const ladder = $('ladder');
    ladder.replaceChildren();
    let passedCurrent = false;
    info.tranches.forEach((t) => {
      const li = el('li', 'step');
      if (t.current) { li.classList.add('current'); passedCurrent = true; }
      else if (!passedCurrent && t.sold_pct === 100) li.classList.add('done');
      li.append(el('span', 'p', `$${t.price_usd}`));
      const bar = el('div', 'bar');
      const fill = el('i');
      fill.style.width = `${t.sold_pct}%`;
      bar.append(fill);
      li.append(bar);
      li.append(el('span', 's', `${fmt(t.sold, 0)} / ${fmt(t.dlt, 0)}`));
      ladder.append(li);
    });

    const grid = $('currencies');
    grid.replaceChildren();
    info.currencies.forEach((c, i) => {
      const b = el('button', 'cur');
      b.type = 'button';
      b.dataset.code = c.code;
      b.setAttribute('aria-pressed', 'false');
      b.append(el('span', 'code', c.code));
      b.append(el('span', 'net', c.network));
      b.addEventListener('click', () => selectCurrency(c.code));
      grid.append(b);
      if (i === 0) selectCurrency(c.code);
    });
    updateEstimate();
  }

  function selectCurrency(code) {
    currency = code;
    document.querySelectorAll('.cur').forEach((b) => {
      const on = b.dataset.code === code;
      b.classList.toggle('on', on);
      b.setAttribute('aria-pressed', String(on));
    });
    updateEstimate();
  }

  document.querySelectorAll('.seg-btn').forEach((b) => b.addEventListener('click', () => {
    unit = b.dataset.unit;
    document.querySelectorAll('.seg-btn').forEach((x) => {
      x.classList.toggle('on', x === b);
      x.setAttribute('aria-pressed', String(x === b));
    });
    $('amount').placeholder = unit === 'dlt' ? '1000' : '50';
    updateEstimate();
  }));
  $('amount').addEventListener('input', updateEstimate);

  // Walk the ladder client-side for a live estimate. The server's quote is authoritative.
  function costOf(dlt) {
    let pos = Number(info.sold_dlt), left = dlt, cost = 0, start = 0;
    for (const t of info.tranches) {
      const end = start + Number(t.dlt);
      if (pos < end && left > 0) {
        const take = Math.min(end - pos, left);
        cost += take * Number(t.price_usd);
        pos += take; left -= take;
      }
      start = end;
    }
    return left > 0 ? null : cost;
  }
  function dltFor(usd) {
    let pos = Number(info.sold_dlt), left = usd, dlt = 0, start = 0;
    for (const t of info.tranches) {
      const end = start + Number(t.dlt), p = Number(t.price_usd);
      if (pos < end && left > 0) {
        const take = Math.min(end - pos, left / p);
        dlt += take; left -= take * p; pos += take;
      }
      start = end;
    }
    return dlt;
  }

  function updateEstimate() {
    if (!info) return;
    const v = parseFloat($('amount').value);
    const hint = $('estimate');
    if (!(v > 0)) { hint.textContent = ' '; return; }
    const cur = info.currencies.find((c) => c.code === currency);
    let usd;
    if (unit === 'dlt') {
      usd = costOf(v);
      if (usd == null) { hint.textContent = 'More than is left for sale'; return; }
      hint.textContent = `≈ $${fmt(usd)}`;
    } else {
      usd = v;
      hint.textContent = `≈ ${fmt(dltFor(v), 2)} DLT`;
    }
    if (cur && cur.usd_price && currency !== 'USDC') {
      const digits = currency === 'BTC' ? 8 : 6;
      hint.textContent += ` · ≈ ${(usd / Number(cur.usd_price)).toFixed(digits)} ${currency}`;
    }
  }

  $('buy-form').addEventListener('submit', async (ev) => {
    ev.preventDefault();
    const err = $('form-error');
    err.hidden = true;
    const amount = $('amount').value.trim();
    const address = $('address').value.trim();
    const fail = (m) => { err.textContent = m; err.hidden = false; };
    if (!amount) return fail('Enter an amount.');
    if (!currency) return fail('Pick a payment currency.');
    if (!address) return fail('Enter your DLT address.');
    if (!$('attest').checked) return fail('Please confirm the statement above to continue.');

    const btn = $('submit');
    btn.disabled = true;
    btn.textContent = 'Getting quote…';
    try {
      const body = { dlt_address: address, currency, attest: true };
      if (unit === 'dlt') body.dlt_amount = amount; else body.usd_amount = amount;
      const order = await api('/api/desk/quote', {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body),
      });
      history.pushState(null, '', `/order/${order.id}`);
      $('buy-view').hidden = true;
      showOrder(order.id, order);
    } catch (e) {
      fail(e.message);
    } finally {
      btn.disabled = false;
      btn.textContent = 'Get quote';
    }
  });

  // -------------------------------------------------------------- order view
  let pollTimer = null, tickTimer = null, clockSkew = 0;

  async function showOrder(id, initial) {
    $('order-view').hidden = false;
    if (initial) render(initial);
    const load = async () => {
      try {
        render(await api(`/api/desk/order/${id}`));
      } catch (e) {
        if (/not found/i.test(e.message)) {
          $('order-view').hidden = true;
          $('not-found').hidden = false;
          clearInterval(pollTimer);
        }
      }
    };
    if (!initial) await load();
    pollTimer = setInterval(load, 10000);
  }

  const STEPS = ['pay', 'confirm', 'send', 'done'];
  const STEP_FOR = {
    awaiting_payment: 'pay', confirming: 'confirm', sending: 'send', sent: 'send', completed: 'done',
  };

  function render(o) {
    clockSkew = o.server_time * 1000 - Date.now();
    $('o-id').textContent = o.id;
    $('o-dlt').textContent = fmt(o.dlt_amount, 8);
    $('o-usd').textContent = o.usd_total;
    $('o-address').textContent = o.dlt_address;
    $('o-received').textContent = `${o.received} ${o.pay_currency}` +
      (o.received !== o.received_confirmed ? ` (${o.received_confirmed} confirmed)` : '');
    $('pay-amount').textContent = o.pay_amount;
    $('pay-cur').textContent = o.pay_currency;
    $('pay-address').textContent = o.pay_address;
    $('pay-network').textContent = o.pay_network;
    $('pay-uri').href = o.pay_uri;

    const warn = {
      BTC: 'Send BTC on the Bitcoin network only.',
      ETH: `Send ETH on ${o.pay_network} only. Don't send tokens to this address.`,
      USDC: `Send USDC on ${o.pay_network} only (contract ${o.token_contract}). Other tokens or networks will be lost.`,
    }[o.pay_currency];
    $('network-warning').textContent = warn + ' If your exchange takes its fee out of the amount, add the fee so the full amount arrives.';

    if (o.dlt_txid) { $('o-tx-row').hidden = false; $('o-tx').textContent = o.dlt_txid; }

    const step = STEP_FOR[o.status];
    const idx = STEPS.indexOf(step);
    document.querySelectorAll('#progress li').forEach((li, i) => {
      li.classList.toggle('done', idx >= 0 && (i < idx || o.status === 'completed'));
      li.classList.toggle('active', i === idx && o.status !== 'completed');
    });

    const title = $('order-title'), lead = $('order-lead');
    $('pay-box').hidden = o.status !== 'awaiting_payment';
    clearInterval(tickTimer);
    switch (o.status) {
      case 'awaiting_payment':
        title.textContent = 'Send your payment';
        lead.textContent = `Your price is held until the timer runs out. Once ${o.confirmations} confirmation${o.confirmations === 1 ? '' : 's'} land, your DLT is sent automatically.`;
        tick(o.expires_at); tickTimer = setInterval(() => tick(o.expires_at), 1000);
        break;
      case 'confirming':
        title.textContent = 'Payment received — confirming';
        lead.textContent = `We've seen your payment. Waiting for ${o.confirmations} confirmation${o.confirmations === 1 ? '' : 's'} on ${o.pay_network}. This page updates on its own.`;
        break;
      case 'sending':
        title.textContent = 'Sending your DLT';
        lead.textContent = 'Your payment is confirmed. Your DLT is on its way.';
        break;
      case 'sent':
        title.textContent = 'DLT sent';
        lead.textContent = 'Your DLT has been broadcast and will show in your wallet once it\'s in a block (usually about a minute).';
        break;
      case 'completed':
        title.textContent = 'Done — enjoy your DLT';
        lead.textContent = 'Your DLT is confirmed on the Dilithium network.';
        clearInterval(pollTimer);
        break;
      case 'expired':
        title.textContent = 'Quote expired';
        lead.textContent = 'No payment arrived in time. If you sent one anyway, don\'t worry — it will be reviewed and handled by hand. Otherwise, start a new order.';
        break;
      case 'under_review':
        title.textContent = 'Under review';
        lead.textContent = 'Something about this payment needs a human look (for example it arrived late or was short). It will be sorted out by hand — keep this page\'s link.';
        break;
      default:
        title.textContent = 'Order closed';
        lead.textContent = 'This order has been closed.';
        clearInterval(pollTimer);
    }
  }

  function tick(expiresAt) {
    const left = Math.max(0, Math.floor((expiresAt * 1000 - (Date.now() + clockSkew)) / 1000));
    const t = $('timer');
    if (left === 0) {
      t.textContent = 'Time is up. If you\'ve already sent the payment, it will still be checked.';
      t.classList.add('late');
      return;
    }
    const m = Math.floor(left / 60), s = left % 60;
    t.textContent = `Price held for ${m}:${String(s).padStart(2, '0')}`;
    t.classList.toggle('late', left < 300);
  }

  document.querySelectorAll('.copy').forEach((b) => b.addEventListener('click', async () => {
    const text = $(b.dataset.copy).textContent;
    try {
      await navigator.clipboard.writeText(text);
      b.textContent = 'Copied'; b.classList.add('ok');
      setTimeout(() => { b.textContent = 'Copy'; b.classList.remove('ok'); }, 1500);
    } catch (_) { /* clipboard blocked; user can select text */ }
  }));

  // ------------------------------------------------------------------ router
  const m = location.pathname.match(/^\/order\/([0-9a-f]{24})$/);
  if (m) showOrder(m[1]); else if (location.pathname.startsWith('/order/')) $('not-found').hidden = false; else showBuy();
  window.addEventListener('popstate', () => location.reload());
})();
