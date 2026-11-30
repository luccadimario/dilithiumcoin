<script>
  import { onMount, onDestroy } from 'svelte'
  import { showToast } from '../lib/stores.js'

  let status = {
    mining: false, address: '', node_url: '', threads: 1, max_threads: 1,
    blocks_mined: 0, total_hashes: 0, hash_rate: 0, earnings_dlt: '0.00',
    uptime: '00:00:00', node_height: 0, difficulty: 0, diff_bits: 0, node_online: false,
  }
  let interval

  onMount(async () => {
    await refresh()
    interval = setInterval(refresh, 2000)
  })
  onDestroy(() => { if (interval) clearInterval(interval) })

  async function refresh() {
    try { status = await window.go.main.App.GetStatus() } catch {}
  }

  async function startMining() {
    const err = await window.go.main.App.StartMining()
    if (err) showToast(err, 'error')
    else showToast('Mining started!', 'success')
    await refresh()
  }

  async function stopMining() {
    await window.go.main.App.StopMining()
    showToast('Mining stopped', 'info')
    await refresh()
  }

  function formatHashRate(hr) {
    if (hr >= 1e6) return (hr / 1e6).toFixed(2) + ' MH/s'
    if (hr >= 1e3) return (hr / 1e3).toFixed(2) + ' KH/s'
    return hr.toFixed(0) + ' H/s'
  }

  function formatHashes(h) {
    if (h >= 1e9) return (h / 1e9).toFixed(2) + 'B'
    if (h >= 1e6) return (h / 1e6).toFixed(2) + 'M'
    if (h >= 1e3) return (h / 1e3).toFixed(1) + 'K'
    return h.toString()
  }

  function formatDLT(s) {
    if (!s) return '0.00'
    const parts = s.split('.')
    if (parts.length === 1) return s + '.00'
    let d = parts[1].replace(/0+$/, '')
    if (d.length < 2) d = d.padEnd(2, '0')
    return parts[0] + '.' + d
  }
</script>

<div class="dashboard">
  <div class="header">
    <h2>Mining Dashboard</h2>
    <div class="controls">
      {#if status.mining}
        <button class="btn btn-stop" on:click={stopMining}>Stop Mining</button>
      {:else}
        <button class="btn btn-start" on:click={startMining}
          disabled={!status.address || !status.node_online}>
          Start Mining
        </button>
      {/if}
    </div>
  </div>

  {#if !status.address}
    <div class="alert">No miner address configured. Go to Settings to set your wallet address.</div>
  {:else if !status.node_online}
    <div class="alert">Cannot connect to node at {status.node_url}. Check Settings.</div>
  {/if}

  <div class="stats-grid">
    <div class="stat-card primary">
      <div class="stat-label">Hashrate</div>
      <div class="stat-value">{formatHashRate(status.hash_rate)}</div>
    </div>
    <div class="stat-card">
      <div class="stat-label">Blocks Mined</div>
      <div class="stat-value">{status.blocks_mined}</div>
    </div>
    <div class="stat-card">
      <div class="stat-label">Earnings</div>
      <div class="stat-value">{formatDLT(status.earnings_dlt)} <span class="unit">DLT</span></div>
    </div>
    <div class="stat-card">
      <div class="stat-label">Total Hashes</div>
      <div class="stat-value">{formatHashes(status.total_hashes)}</div>
    </div>
  </div>

  <div class="info-grid">
    <div class="info-card">
      <h3>Miner</h3>
      <div class="info-row"><span>Status</span>
        <span class="status-badge" class:mining={status.mining}>
          {status.mining ? 'Mining' : 'Idle'}
        </span>
      </div>
      <div class="info-row"><span>Threads</span><span>{status.threads} / {status.max_threads}</span></div>
      <div class="info-row"><span>Uptime</span><span class="mono">{status.uptime}</span></div>
      <div class="info-row"><span>Address</span>
        <span class="mono-sm">{status.address ? status.address.slice(0, 12) + '...' : 'Not set'}</span>
      </div>
    </div>
    <div class="info-card">
      <h3>Network</h3>
      <div class="info-row"><span>Node</span>
        <span class="node-status" class:online={status.node_online}>
          {status.node_online ? 'Online' : 'Offline'}
        </span>
      </div>
      <div class="info-row"><span>Block Height</span><span class="mono">{status.node_height}</span></div>
      <div class="info-row"><span>Difficulty</span><span class="mono">{status.difficulty}</span></div>
      <div class="info-row"><span>Diff Bits</span><span class="mono">{status.diff_bits}</span></div>
    </div>
  </div>
</div>

<style>
  .dashboard { max-width: 800px; }
  .header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 24px; }
  h2 { font-size: 22px; font-weight: 700; color: #e1e4ea; }
  .btn {
    padding: 10px 24px; border-radius: 8px; border: none;
    font-size: 14px; font-weight: 600; cursor: pointer; transition: all 0.2s;
  }
  .btn:disabled { opacity: 0.4; cursor: not-allowed; }
  .btn-start { background: linear-gradient(135deg, #f59e0b, #d97706); color: #1a1a1a; }
  .btn-start:hover:not(:disabled) { box-shadow: 0 4px 16px rgba(245, 158, 11, 0.4); }
  .btn-stop { background: #7f1d1d; color: #fca5a5; }
  .btn-stop:hover { background: #991b1b; }
  .alert {
    padding: 14px 16px; border-radius: 8px; background: #2a1a1a;
    border: 1px solid #6b2d2d; color: #ef4444; font-size: 13px; margin-bottom: 20px;
  }
  .stats-grid { display: grid; grid-template-columns: repeat(4, 1fr); gap: 12px; margin-bottom: 20px; }
  .stat-card {
    background: #1a1c2e; border: 1px solid #232536; border-radius: 10px; padding: 18px;
  }
  .stat-card.primary { border-color: #4a3510; background: #1a1810; }
  .stat-label { font-size: 11px; color: #6b7280; text-transform: uppercase; letter-spacing: 0.5px; margin-bottom: 6px; }
  .stat-value {
    font-size: 22px; font-weight: 700; color: #e1e4ea;
    font-family: 'SF Mono', monospace;
  }
  .stat-card.primary .stat-value { color: #f59e0b; }
  .unit { font-size: 12px; color: #f59e0b; }
  .info-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
  .info-card { background: #1a1c2e; border: 1px solid #232536; border-radius: 10px; padding: 18px; }
  h3 { font-size: 13px; font-weight: 600; color: #9ca3af; text-transform: uppercase; letter-spacing: 0.5px; margin-bottom: 12px; }
  .info-row {
    display: flex; justify-content: space-between; padding: 6px 0;
    font-size: 13px; color: #e1e4ea; border-bottom: 1px solid #1e2030;
  }
  .info-row:last-child { border-bottom: none; }
  .info-row span:first-child { color: #6b7280; }
  .mono { font-family: 'SF Mono', monospace; }
  .mono-sm { font-family: 'SF Mono', monospace; font-size: 11px; }
  .status-badge { padding: 2px 8px; border-radius: 4px; font-size: 11px; background: #252840; color: #6b7280; }
  .status-badge.mining { background: #2a2416; color: #f59e0b; }
  .node-status { color: #ef4444; }
  .node-status.online { color: #22c55e; }
</style>
