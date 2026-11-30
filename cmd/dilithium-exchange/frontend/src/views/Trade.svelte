<script>
  import { onMount, onDestroy } from 'svelte'
  import { api } from '../api.js'
  import { addToast } from '../stores.js'
  import { formatDLT, formatPrice, formatVolume, formatTime } from '../utils.js'

  let pair = 'DLT-ETH'
  let ticker  = null
  let ob      = { bids: [], asks: [] }
  let trades  = []
  let myOrders = []
  let account = null

  // Order form
  let side      = 'buy'
  let orderType = 'limit'
  let priceInput  = ''
  let amountInput = ''
  let submitting  = false

  // ── Derived ──────────────────────────────────────────────
  $: quote     = pair === 'DLT-ETH' ? 'ETH' : 'BTC'
  $: divisor   = pair === 'DLT-ETH' ? 1e10  : 1e8
  $: total     = (priceInput && amountInput)
    ? (parseFloat(priceInput || 0) * parseFloat(amountInput || 0)).toFixed(8)
    : ''
  $: availQuote = account?.balances?.[quote]?.available ?? '0'
  $: availDLT   = account?.balances?.DLT?.available    ?? '0'
  $: available  = side === 'buy' ? availQuote : availDLT
  $: availLabel = side === 'buy' ? quote : 'DLT'

  const DEPTH = 12
  $: processedAsks = processBook(ob.asks?.slice(0, DEPTH) ?? [])
  $: processedBids = processBook(ob.bids?.slice(0, DEPTH) ?? [])
  $: bestAsk   = ob.asks?.length ? ob.asks[0].price : null
  $: bestBid   = ob.bids?.length ? ob.bids[0].price : null
  $: spread    = (bestAsk && bestBid) ? formatPrice(bestAsk - bestBid, pair) : '–'
  $: midPrice  = (bestAsk && bestBid)
    ? formatPrice(Math.floor((bestAsk + bestBid) / 2), pair)
    : (ticker ? formatPrice(ticker.last_price, pair) : '–')

  $: openOrders = myOrders.filter(o => o.status === 'open' || o.status === 'partial')

  function processBook(orders) {
    if (!orders.length) return []
    const maxAmt = Math.max(...orders.map(o => o.amount))
    return orders.map(o => ({
      priceDisplay:  formatPrice(o.price, pair),
      amountDisplay: formatDLT(o.amount),
      rawPrice: o.price,
      pct: maxAmt > 0 ? (o.amount / maxAmt) * 100 : 0
    }))
  }

  // ── Data loading ──────────────────────────────────────────
  let pollTimer
  onMount(async () => {
    await loadAll()
    pollTimer = setInterval(poll, 3000)
  })
  onDestroy(() => clearInterval(pollTimer))

  async function loadAll() {
    await Promise.all([poll(), loadAccount(), loadOrders()])
  }

  async function poll() {
    try {
      const [obR, tickerR, tradesR] = await Promise.all([
        api.orderbook(pair),
        api.ticker(pair),
        api.trades(pair, 30)
      ])
      ob     = obR.data     ?? { bids: [], asks: [] }
      ticker = tickerR.data ?? null
      trades = tradesR.data ?? []
    } catch (_) {}
  }

  async function loadAccount() {
    try { account = (await api.account()).data } catch (_) {}
  }

  async function loadOrders() {
    try { myOrders = (await api.myOrders()).data ?? [] } catch (_) {}
  }

  // ── Actions ───────────────────────────────────────────────
  async function switchPair(p) {
    if (p === pair) return
    pair = p
    ob = { bids: [], asks: [] }
    ticker = null; trades = []
    priceInput = ''; amountInput = ''
    await loadAll()
  }

  function clickBookRow(rawPrice) {
    priceInput = String(rawPrice / divisor)
    // strip trailing zeros but keep precision
    priceInput = parseFloat(priceInput).toPrecision(8).replace(/\.?0+$/, '')
  }

  function fillPct(pct) {
    const avail = parseFloat(available) || 0
    if (side === 'buy') {
      const p = parseFloat(priceInput) || 0
      if (p <= 0) { addToast('Enter a price first', 'error'); return }
      amountInput = ((avail * pct / 100) / p).toFixed(4)
    } else {
      amountInput = (avail * pct / 100).toFixed(4)
    }
  }

  async function submitOrder() {
    const amt = parseFloat(amountInput)
    const prc = parseFloat(priceInput)
    if (!amt || amt <= 0) { addToast('Enter an amount', 'error'); return }
    if (orderType === 'limit' && (!prc || prc <= 0)) { addToast('Enter a price', 'error'); return }
    submitting = true
    try {
      await api.placeOrder({ pair, side, order_type: orderType, price: prc || 0, amount: amt })
      addToast(`${side === 'buy' ? 'Buy' : 'Sell'} order placed`, 'success')
      priceInput = ''; amountInput = ''
      await loadAll()
    } catch (e) {
      addToast(e.message || 'Order failed', 'error')
    } finally {
      submitting = false
    }
  }

  async function cancelOrder(id) {
    try {
      await api.cancelOrder(id)
      addToast('Order cancelled', 'success')
      await loadAll()
    } catch (e) { addToast(e.message, 'error') }
  }

  function pctFill(filled, amount) {
    if (!amount) return '0%'
    return Math.round((filled / amount) * 100) + '%'
  }
</script>

<!-- ─────────────────────────────── Template ─────────────────────────────── -->
<div class="trade-page">

  <!-- Ticker bar -->
  <div class="ticker-bar">
    <div class="pair-tabs">
      <button class="ptab" class:active={pair === 'DLT-ETH'} on:click={() => switchPair('DLT-ETH')}>DLT/ETH</button>
      <button class="ptab" class:active={pair === 'DLT-BTC'} on:click={() => switchPair('DLT-BTC')}>DLT/BTC</button>
    </div>
    {#if ticker}
      <div class="tstat">
        <span class="tlast">{formatPrice(ticker.last_price, pair)}</span>
        <span class="tunit">{quote}</span>
      </div>
      <div class="tstat">
        <span class="tlabel">24h High</span>
        <span class="tval">{formatPrice(ticker.high_24h, pair)}</span>
      </div>
      <div class="tstat">
        <span class="tlabel">24h Low</span>
        <span class="tval">{formatPrice(ticker.low_24h, pair)}</span>
      </div>
      <div class="tstat">
        <span class="tlabel">Volume</span>
        <span class="tval">{formatVolume(ticker.volume_24h)}</span>
      </div>
    {:else}
      <span class="tloading">Loading market data…</span>
    {/if}
  </div>

  <!-- Main 3-column body -->
  <div class="body">

    <!-- ── Order Book ── -->
    <div class="col book-col">
      <div class="col-head">Order Book</div>

      <div class="book-labels">
        <span>Price ({quote})</span>
        <span>Amount (DLT)</span>
      </div>

      <!-- Asks — reversed so lowest ask is nearest to spread -->
      <div class="asks-wrap">
        {#each [...processedAsks].reverse() as row}
          <button class="book-row ask-row" style="--d:{row.pct}%"
                  on:click={() => clickBookRow(row.rawPrice)}>
            <span class="bprice aprice">{row.priceDisplay}</span>
            <span class="bamt">{row.amountDisplay}</span>
          </button>
        {/each}
        {#if processedAsks.length === 0}
          <div class="book-empty">No asks</div>
        {/if}
      </div>

      <!-- Spread row -->
      <div class="spread">
        <span class="spread-mid">{midPrice}</span>
        <span class="spread-val">spread {spread}</span>
      </div>

      <!-- Bids -->
      <div class="bids-wrap">
        {#each processedBids as row}
          <button class="book-row bid-row" style="--d:{row.pct}%"
                  on:click={() => clickBookRow(row.rawPrice)}>
            <span class="bprice bprice-g">{row.priceDisplay}</span>
            <span class="bamt">{row.amountDisplay}</span>
          </button>
        {/each}
        {#if processedBids.length === 0}
          <div class="book-empty">No bids</div>
        {/if}
      </div>
    </div>

    <!-- ── Order Form ── -->
    <div class="col form-col">

      <!-- Buy / Sell tabs -->
      <div class="side-tabs">
        <button class="stab" class:sbuy={side === 'buy'}   on:click={() => side = 'buy'}>Buy DLT</button>
        <button class="stab" class:ssell={side === 'sell'} on:click={() => side = 'sell'}>Sell DLT</button>
      </div>

      <!-- Order type -->
      <div class="type-row">
        <button class="tybtn" class:active={orderType === 'limit'}
                on:click={() => orderType = 'limit'}>Limit</button>
        <button class="tybtn" class:active={orderType === 'market'}
                on:click={() => orderType = 'market'}>Market</button>
      </div>

      <!-- Price input (limit only) -->
      {#if orderType === 'limit'}
        <div class="field">
          <div class="flabel">Price</div>
          <div class="inp-wrap">
            <input type="number" bind:value={priceInput}
                   placeholder="0.00000000" step="any" min="0" />
            <span class="inp-unit">{quote}/DLT</span>
          </div>
        </div>
      {:else}
        <div class="mkt-note">Executes at best available price</div>
      {/if}

      <!-- Amount input -->
      <div class="field">
        <div class="flabel">Amount</div>
        <div class="inp-wrap">
          <input type="number" bind:value={amountInput}
                 placeholder="0.0000" step="any" min="0" />
          <span class="inp-unit">DLT</span>
        </div>
      </div>

      <!-- % fill shortcuts -->
      <div class="pcts">
        {#each [25, 50, 75, 100] as p}
          <button class="pct-btn" on:click={() => fillPct(p)}>{p}%</button>
        {/each}
      </div>

      <!-- Total -->
      {#if orderType === 'limit' && total}
        <div class="total">
          <span class="total-l">Total</span>
          <span class="total-v">{total} {quote}</span>
        </div>
      {/if}

      <!-- Available balance -->
      <div class="avail">
        <span>Available</span>
        <span class="avail-v">{available} {availLabel}</span>
      </div>

      <!-- Submit -->
      <button
        class="submit"
        class:sbuy-btn={side === 'buy'}
        class:ssell-btn={side === 'sell'}
        disabled={submitting}
        on:click={submitOrder}
      >
        {#if submitting}
          <span class="spin"></span>
        {:else}
          {side === 'buy' ? 'Buy DLT' : 'Sell DLT'}
        {/if}
      </button>
    </div>

    <!-- ── Recent Trades ── -->
    <div class="col trades-col">
      <div class="col-head">Recent Trades</div>
      <div class="trade-labels">
        <span>Price</span>
        <span>Amount</span>
        <span>Time</span>
      </div>
      {#each trades as t}
        <div class="trow" class:tbuy={t.side === 'buy'} class:tsell={t.side === 'sell'}>
          <span class:aprice={t.side === 'sell'} class:bprice-g={t.side === 'buy'}>
            {formatPrice(t.price, pair)}
          </span>
          <span class="tamt">{formatDLT(t.amount)}</span>
          <span class="ttime">{formatTime(t.executed_at)}</span>
        </div>
      {/each}
      {#if trades.length === 0}
        <div class="book-empty">No trades yet</div>
      {/if}
    </div>

  </div><!-- /body -->

  <!-- ── Open Orders ── -->
  {#if openOrders.length > 0}
    <div class="open-orders">
      <div class="col-head">Open Orders ({openOrders.length})</div>
      <table class="otable">
        <thead>
          <tr>
            <th>Pair</th><th>Side</th><th>Type</th>
            <th>Price</th><th>Amount</th><th>Filled</th>
            <th>Status</th><th></th>
          </tr>
        </thead>
        <tbody>
          {#each openOrders as o}
            <tr>
              <td>{o.pair}</td>
              <td class:buy-text={o.side === 'buy'} class:sell-text={o.side === 'sell'}>
                {o.side.toUpperCase()}
              </td>
              <td>{o.order_type}</td>
              <td class="mono">{formatPrice(o.price, o.pair)}</td>
              <td class="mono">{formatDLT(o.amount)}</td>
              <td class="mono">{formatDLT(o.filled)}</td>
              <td><span class="badge badge-{o.status}">{o.status}</span></td>
              <td>
                <button class="cancel-btn" on:click={() => cancelOrder(o.id)} title="Cancel">×</button>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}

</div><!-- /trade-page -->

<!-- ───────────────────────────────── Styles ───────────────────────────────── -->
<style>
  /* ── Layout ── */
  .trade-page {
    display: flex;
    flex-direction: column;
    height: 100%;
    overflow: hidden;
    background: #0f1117;
  }

  .ticker-bar {
    display: flex;
    align-items: center;
    gap: 28px;
    padding: 10px 16px;
    background: #161822;
    border-bottom: 1px solid #232536;
    flex-shrink: 0;
    flex-wrap: wrap;
  }

  .pair-tabs { display: flex; gap: 4px; }

  .ptab {
    padding: 6px 14px;
    border-radius: 6px;
    border: 1px solid #2d2f44;
    background: transparent;
    color: #9ca3af;
    font-size: 13px;
    font-weight: 600;
    cursor: pointer;
    transition: all 0.15s;
  }
  .ptab:hover { background: #1e2030; color: #e1e4ea; }
  .ptab.active { background: #252840; border-color: #6366f1; color: #8b5cf6; }

  .tstat { display: flex; flex-direction: column; }
  .tlast { font-size: 18px; font-weight: 700; color: #e1e4ea; font-family: 'SF Mono','Fira Code',monospace; }
  .tunit { font-size: 11px; color: #6b7280; }
  .tlabel { font-size: 11px; color: #6b7280; text-transform: uppercase; letter-spacing: 0.4px; }
  .tval   { font-size: 13px; font-weight: 600; color: #e1e4ea; font-family: 'SF Mono','Fira Code',monospace; }
  .tloading { color: #4b5563; font-size: 13px; }

  .body {
    display: grid;
    grid-template-columns: 240px 1fr 220px;
    flex: 1;
    overflow: hidden;
    min-height: 0;
  }

  .col { display: flex; flex-direction: column; overflow: hidden; }

  .col-head {
    font-size: 11px;
    font-weight: 600;
    color: #6b7280;
    text-transform: uppercase;
    letter-spacing: 0.6px;
    padding: 10px 12px 6px;
    border-bottom: 1px solid #1e2030;
    flex-shrink: 0;
  }

  /* ── Order Book ── */
  .book-col { border-right: 1px solid #232536; }

  .book-labels {
    display: flex;
    justify-content: space-between;
    padding: 5px 12px;
    font-size: 11px;
    color: #4b5563;
    flex-shrink: 0;
  }

  .asks-wrap, .bids-wrap {
    flex: 1;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
  }

  .book-row {
    display: flex;
    justify-content: space-between;
    padding: 3px 12px;
    font-size: 12px;
    font-family: 'SF Mono','Fira Code',monospace;
    cursor: pointer;
    border: none;
    background: transparent;
    position: relative;
    width: 100%;
    text-align: left;
    transition: background 0.1s;
  }

  .book-row::before {
    content: '';
    position: absolute;
    right: 0; top: 0; bottom: 0;
    width: var(--d, 0%);
    pointer-events: none;
    transition: width 0.3s;
  }

  .ask-row::before { background: rgba(239,68,68,0.12); }
  .bid-row::before { background: rgba(34,197,94,0.12); }
  .book-row:hover { background: #1a1c2e; }

  .bprice { font-weight: 600; position: relative; }
  .aprice { color: #ef4444; }
  .bprice-g { color: #22c55e; }
  .bamt { color: #9ca3af; position: relative; }

  .spread {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 7px 12px;
    background: #1a1c2e;
    border-top: 1px solid #232536;
    border-bottom: 1px solid #232536;
    flex-shrink: 0;
  }

  .spread-mid {
    font-size: 15px;
    font-weight: 700;
    color: #e1e4ea;
    font-family: 'SF Mono','Fira Code',monospace;
  }

  .spread-val { font-size: 11px; color: #4b5563; font-family: 'SF Mono','Fira Code',monospace; }

  .book-empty { padding: 16px 12px; font-size: 12px; color: #4b5563; text-align: center; }

  /* ── Order Form ── */
  .form-col {
    padding: 16px 20px;
    overflow-y: auto;
    border-right: 1px solid #232536;
    gap: 14px;
  }

  .side-tabs {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 6px;
    margin-bottom: 4px;
  }

  .stab {
    padding: 10px;
    border-radius: 8px;
    border: 1px solid #2d2f44;
    background: #161822;
    color: #9ca3af;
    font-size: 14px;
    font-weight: 600;
    cursor: pointer;
    transition: all 0.15s;
  }
  .stab.sbuy  { background: rgba(34,197,94,0.15);  border-color: #22c55e; color: #22c55e; }
  .stab.ssell { background: rgba(239,68,68,0.15);  border-color: #ef4444; color: #ef4444; }

  .type-row { display: flex; gap: 6px; }

  .tybtn {
    flex: 1;
    padding: 7px;
    border-radius: 6px;
    border: 1px solid #2d2f44;
    background: transparent;
    color: #6b7280;
    font-size: 13px;
    cursor: pointer;
    transition: all 0.15s;
  }
  .tybtn.active { background: #252840; border-color: #6366f1; color: #8b5cf6; }
  .tybtn:hover:not(.active) { background: #1e2030; color: #9ca3af; }

  .field { display: flex; flex-direction: column; gap: 5px; }
  .flabel {
    font-size: 11px;
    color: #9ca3af;
    text-transform: uppercase;
    letter-spacing: 0.5px;
    font-weight: 600;
  }

  .inp-wrap {
    display: flex;
    align-items: center;
    background: #161822;
    border: 1px solid #2d2f44;
    border-radius: 8px;
    overflow: hidden;
    transition: border-color 0.15s;
  }
  .inp-wrap:focus-within { border-color: #6366f1; }

  .inp-wrap input {
    flex: 1;
    padding: 10px 12px;
    background: transparent;
    border: none;
    color: #e1e4ea;
    font-size: 14px;
    outline: none;
    font-family: 'SF Mono','Fira Code',monospace;
    min-width: 0;
  }
  .inp-wrap input::placeholder { color: #4b5563; }

  .inp-unit {
    padding: 0 12px;
    font-size: 12px;
    color: #6b7280;
    white-space: nowrap;
    font-family: 'SF Mono','Fira Code',monospace;
  }

  .mkt-note {
    font-size: 12px;
    color: #6b7280;
    background: #1a1c2e;
    border: 1px solid #232536;
    border-radius: 8px;
    padding: 10px 12px;
    font-style: italic;
  }

  .pcts { display: flex; gap: 6px; }
  .pct-btn {
    flex: 1;
    padding: 6px 4px;
    border-radius: 6px;
    border: 1px solid #2d2f44;
    background: transparent;
    color: #6b7280;
    font-size: 12px;
    cursor: pointer;
    transition: all 0.15s;
  }
  .pct-btn:hover { background: #1e2030; color: #9ca3af; border-color: #3d3f54; }

  .total {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 8px 12px;
    background: #161822;
    border-radius: 8px;
    border: 1px solid #232536;
  }
  .total-l { font-size: 12px; color: #6b7280; text-transform: uppercase; letter-spacing: 0.5px; }
  .total-v { font-size: 14px; font-weight: 600; color: #e1e4ea; font-family: 'SF Mono','Fira Code',monospace; }

  .avail {
    display: flex;
    justify-content: space-between;
    font-size: 12px;
    color: #6b7280;
    padding: 0 2px;
  }
  .avail-v { color: #9ca3af; font-family: 'SF Mono','Fira Code',monospace; }

  .submit {
    width: 100%;
    padding: 13px;
    border: none;
    border-radius: 8px;
    font-size: 15px;
    font-weight: 700;
    cursor: pointer;
    transition: all 0.2s;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    margin-top: 4px;
  }
  .submit:disabled { opacity: 0.6; cursor: not-allowed; }

  .sbuy-btn  {
    background: linear-gradient(135deg, #16a34a, #22c55e);
    color: #fff;
    box-shadow: 0 2px 12px rgba(34,197,94,0.25);
  }
  .sbuy-btn:hover:not(:disabled) { box-shadow: 0 4px 20px rgba(34,197,94,0.4); transform: translateY(-1px); }

  .ssell-btn {
    background: linear-gradient(135deg, #dc2626, #ef4444);
    color: #fff;
    box-shadow: 0 2px 12px rgba(239,68,68,0.25);
  }
  .ssell-btn:hover:not(:disabled) { box-shadow: 0 4px 20px rgba(239,68,68,0.4); transform: translateY(-1px); }

  .spin {
    display: inline-block;
    width: 16px; height: 16px;
    border: 2px solid rgba(255,255,255,0.3);
    border-top-color: #fff;
    border-radius: 50%;
    animation: spin 0.7s linear infinite;
  }
  @keyframes spin { to { transform: rotate(360deg); } }

  /* ── Recent Trades ── */
  .trades-col { overflow-y: auto; }

  .trade-labels {
    display: grid;
    grid-template-columns: 1fr 1fr 1fr;
    padding: 5px 12px;
    font-size: 11px;
    color: #4b5563;
    flex-shrink: 0;
    border-bottom: 1px solid #1e2030;
  }

  .trow {
    display: grid;
    grid-template-columns: 1fr 1fr 1fr;
    padding: 4px 12px;
    font-size: 11px;
    font-family: 'SF Mono','Fira Code',monospace;
    border-bottom: 1px solid #141520;
  }
  .trow:hover { background: #1a1c2e; }

  .tamt  { color: #9ca3af; }
  .ttime { color: #4b5563; font-size: 10px; align-self: center; }

  /* ── Open Orders ── */
  .open-orders {
    border-top: 1px solid #232536;
    flex-shrink: 0;
    max-height: 200px;
    overflow-y: auto;
    background: #0f1117;
  }

  .otable {
    width: 100%;
    border-collapse: collapse;
    font-size: 12px;
  }

  .otable th {
    text-align: left;
    padding: 6px 12px;
    color: #4b5563;
    font-weight: 600;
    font-size: 11px;
    text-transform: uppercase;
    letter-spacing: 0.4px;
    white-space: nowrap;
    background: #0f1117;
    position: sticky;
    top: 0;
  }

  .otable td {
    padding: 7px 12px;
    color: #9ca3af;
    border-bottom: 1px solid #1a1c2e;
    white-space: nowrap;
  }

  .otable tr:hover td { background: #1a1c2e; }

  .mono { font-family: 'SF Mono','Fira Code',monospace; }
  .buy-text  { color: #22c55e !important; font-weight: 600; }
  .sell-text { color: #ef4444 !important; font-weight: 600; }

  .badge {
    display: inline-block;
    padding: 2px 8px;
    border-radius: 4px;
    font-size: 10px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.4px;
  }
  .badge-open    { background: rgba(99,102,241,0.2); color: #818cf8; }
  .badge-partial { background: rgba(245,158,11,0.2); color: #fbbf24; }
  .badge-filled  { background: rgba(34,197,94,0.2);  color: #4ade80; }
  .badge-cancelled { background: #1a1c2e; color: #4b5563; }

  .cancel-btn {
    width: 24px; height: 24px;
    border-radius: 4px;
    border: 1px solid #2d2f44;
    background: transparent;
    color: #6b7280;
    font-size: 16px;
    line-height: 1;
    cursor: pointer;
    transition: all 0.15s;
    display: flex;
    align-items: center;
    justify-content: center;
  }
  .cancel-btn:hover { background: rgba(239,68,68,0.15); border-color: #ef4444; color: #ef4444; }
</style>
