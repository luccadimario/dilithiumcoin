(() => {
  'use strict';
  const $ = (id) => document.getElementById(id);
  const el = (tag, cls, text) => {
    const e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text != null) e.textContent = text;
    return e;
  };
  let token = sessionStorage.getItem('deskToken') || '';

  async function api(path, opts = {}) {
    opts.headers = Object.assign({ Authorization: `Bearer ${token}` }, opts.headers || {});
    const res = await fetch(path, opts);
    if (res.status === 401) { signOut(); throw new Error('Wrong token'); }
    const ct = res.headers.get('Content-Type') || '';
    const body = ct.includes('json') ? await res.json() : await res.blob();
    if (!res.ok) throw new Error((body && body.error) || `HTTP ${res.status}`);
    return body;
  }
  const post = (path, body) => api(path, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body || {}),
  });

  function signOut() {
    token = ''; sessionStorage.removeItem('deskToken');
    $('dash').hidden = true; $('login').hidden = false;
  }

  $('login').addEventListener('submit', async (e) => {
    e.preventDefault();
    token = $('token').value.trim();
    try {
      await load();
      sessionStorage.setItem('deskToken', token);
    } catch (err) {
      $('login-error').textContent = err.message; $('login-error').hidden = false;
    }
  });
  $('logout').addEventListener('click', signOut);
  $('refresh').addEventListener('click', () => load());
  $('filter').addEventListener('change', () => load());

  let paused = false;
  $('pause-btn').addEventListener('click', async () => {
    if (!confirmAction(paused ? 'Resume selling?' : 'Pause the desk? New quotes stop; open orders still finish.')) return;
    await post('/api/admin/pause', { paused: !paused });
    load();
  });

  // Admin-only page; native confirm/prompt are fine here.
  function confirmAction(msg) {
    return window.confirm(msg);
  }

  $('csv-btn').addEventListener('click', async () => {
    const blob = await api('/api/admin/sales.csv');
    const a = el('a');
    a.href = URL.createObjectURL(blob);
    a.download = 'dlt-desk-sales.csv';
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 1000);
  });

  async function load() {
    const [sum, review, orders] = await Promise.all([
      api('/api/admin/summary'),
      api('/api/admin/orders?review=1&limit=200'),
      api(`/api/admin/orders?limit=200&status=${encodeURIComponent($('filter').value)}`),
    ]);
    $('login').hidden = true; $('dash').hidden = false;
    paused = sum.paused;
    $('pause-btn').textContent = paused ? '▶ Resume selling' : '⏸ Pause desk';

    const tiles = $('tiles');
    tiles.replaceChildren();
    const tile = (k, n) => { const t = el('div', 'tile'); t.append(el('span', 'k', k), el('span', 'n', n)); tiles.append(t); };
    tile('Treasury balance', sum.treasury_balance != null ? `${Number(sum.treasury_balance).toLocaleString()} DLT` : `⚠ ${sum.treasury_error}`);
    tile('Sold / on offer', `${Number(sum.ladder_position).toLocaleString()} / ${Number(sum.ladder_total).toLocaleString()}`);
    tile('Owed to buyers', `${Number(sum.dlt_owed).toLocaleString()} DLT`);
    tile('Revenue', `$${sum.revenue_usd}`);
    tile('Received', Object.entries(sum.received).map(([c, v]) => `${v} ${c}`).join(' · ') || '—');
    tile('Needs review', String(sum.needs_review));
    tile('Status', paused ? 'Paused' : 'Selling');

    renderTable($('review'), review, true);
    renderTable($('orders'), orders, false);
  }

  function ago(ts) {
    if (!ts) return '';
    const s = Math.floor(Date.now() / 1000) - ts;
    if (s < 90) return `${s}s ago`;
    if (s < 5400) return `${Math.round(s / 60)}m ago`;
    if (s < 172800) return `${Math.round(s / 3600)}h ago`;
    return new Date(ts * 1000).toLocaleDateString();
  }

  function renderTable(table, rows, withActions) {
    table.replaceChildren();
    if (!rows.length) {
      const tr = el('tr'); const td = el('td', 'muted', withActions ? 'Nothing needs attention.' : 'No orders.');
      tr.append(td); table.append(tr); return;
    }
    const head = el('tr');
    ['#', 'Created', 'Status', 'DLT', 'USD', 'Payment', 'Buyer', 'Notes', withActions ? 'Actions' : ''].forEach((h) => head.append(el('th', null, h)));
    table.append(head);
    rows.forEach((o) => {
      const tr = el('tr');
      tr.append(el('td', 'num', String(o.order_no)));
      tr.append(el('td', null, ago(o.created_at)));
      const st = el('td');
      st.append(el('span', 'pill' + (o.needs_review ? ' review' : ''), o.internal_status));
      tr.append(st);
      tr.append(el('td', 'num', Number(o.dlt_amount).toLocaleString()));
      tr.append(el('td', 'num', `$${o.usd_total}`));
      const pay = el('td', 'mono');
      pay.append(el('div', null, `${o.received_confirmed} / ${o.pay_amount} ${o.pay_currency}`));
      pay.append(el('div', 'muted wrap', o.pay_address));
      tr.append(pay);
      const buyer = el('td', 'mono wrap', o.dlt_address);
      tr.append(buyer);
      const note = el('td'); note.append(el('div', 'note', o.note || ''));
      if (o.dlt_txid) note.append(el('div', 'note mono', `tx ${o.dlt_txid.slice(0, 20)}…`));
      tr.append(note);
      const act = el('td');
      if (withActions) act.append(actionsFor(o));
      tr.append(act);
      table.append(tr);
    });
  }

  function actionsFor(o) {
    const box = el('div', 'actions');
    const btn = (label, fn) => {
      const b = el('button', null, label);
      b.type = 'button';
      b.addEventListener('click', async () => {
        b.disabled = true;
        try { await fn(); await load(); } catch (e) { b.textContent = e.message; } finally { b.disabled = false; }
      });
      box.append(b);
    };
    const s = o.internal_status;
    if (s === 'delivery_failed') {
      btn('Retry send', () => {
        if (!confirmAction(`Send ${o.dlt_amount} DLT to ${o.dlt_address}? The desk checks the earlier tx never landed first.`)) throw new Error('cancelled');
        return post(`/api/admin/orders/${o.order_no}/retry`);
      });
    }
    if (s === 'underpaid' || s === 'late_payment' || s === 'confirming') {
      const suggested = o.pro_rata_dlt || o.dlt_amount;
      btn(`Send ${Number(suggested).toLocaleString()} DLT`, () => {
        const amt = window.prompt(`DLT to send (received ${o.received_confirmed} of ${o.pay_amount} ${o.pay_currency}):`, suggested);
        if (!amt) throw new Error('cancelled');
        return post(`/api/admin/orders/${o.order_no}/approve`, { dlt_amount: amt });
      });
    }
    if (!['paid', 'delivering', 'delivered', 'completed', 'resolved'].includes(s)) {
      btn('Resolve…', () => {
        const note = window.prompt('What did you do? (e.g. "refunded 0.0012 BTC, tx abc…")');
        if (!note) throw new Error('cancelled');
        return post(`/api/admin/orders/${o.order_no}/resolve`, { note });
      });
    }
    if (o.needs_review) btn('Dismiss flag', () => post(`/api/admin/orders/${o.order_no}/acknowledge`));
    return box;
  }

  if (token) load().catch(() => signOut());
})();
