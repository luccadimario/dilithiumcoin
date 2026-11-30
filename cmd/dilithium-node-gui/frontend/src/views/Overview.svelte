<script>
  import { onMount, onDestroy } from 'svelte'
  import { formatHashRate } from '../lib/formatters.js'

  let stats = {}
  let status = {}
  let loading = true
  let interval

  onMount(async () => { await refresh(); interval = setInterval(refresh, 10000) })
  onDestroy(() => { if (interval) clearInterval(interval) })

  async function refresh() {
    loading = true
    try {
      const [s, st] = await Promise.all([
        window.go.main.App.GetExplorerStats(),
        window.go.main.App.GetStatus(),
      ])
      stats = s
      status = st
    } catch {}
    loading = false
  }
</script>

<div class="overview">
  <div class="header">
    <h2>Node Overview</h2>
    <button class="refresh-btn" on:click={refresh} disabled={loading}>
      {loading ? 'Refreshing...' : 'Refresh'}
    </button>
  </div>

  {#if !status.connected}
    <div class="alert">Not connected to node. Check Settings to configure the node URL.</div>
  {:else}
    <div class="grid">
      <div class="card">
        <div class="card-label">Block Height</div>
        <div class="card-value">{stats.height || 0}</div>
      </div>
      <div class="card">
        <div class="card-label">Difficulty (bits)</div>
        <div class="card-value">{stats.difficulty_bits || stats.difficulty || 0}</div>
      </div>
      <div class="card">
        <div class="card-label">Network Hashrate</div>
        <div class="card-value">{formatHashRate(stats.hash_rate || 0)}</div>
      </div>
      <div class="card">
        <div class="card-label">Avg Block Time</div>
        <div class="card-value">{(stats.avg_block_time || 0).toFixed(1)}s</div>
      </div>
      <div class="card">
        <div class="card-label">Connected Peers</div>
        <div class="card-value">{stats.peer_count || 0}</div>
      </div>
      <div class="card">
        <div class="card-label">Mempool</div>
        <div class="card-value">{stats.mempool_size || 0} txs</div>
      </div>
      <div class="card">
        <div class="card-label">Total Transactions</div>
        <div class="card-value">{stats.total_txs || 0}</div>
      </div>
      <div class="card">
        <div class="card-label">Block Reward</div>
        <div class="card-value">{stats.block_reward || '50.00'} DLT</div>
      </div>
    </div>

    <div class="info-section">
      <h3>Node Info</h3>
      <div class="info-card">
        <div class="info-row"><span>Version</span><span>{status.version}</span></div>
        <div class="info-row"><span>Mining</span><span>{status.mining_active ? 'Active' : status.mining_enabled ? 'Enabled (idle)' : 'Disabled'}</span></div>
        {#if status.miner_address}
          <div class="info-row"><span>Miner Address</span><span class="mono-sm">{status.miner_address}</span></div>
        {/if}
        <div class="info-row"><span>Last Block</span><span class="mono-sm">{(status.last_block_hash || '').slice(0, 16)}...</span></div>
        <div class="info-row"><span>Known Addresses</span><span>{stats.known_addresses || 0}</span></div>
      </div>
    </div>
  {/if}
</div>

<style>
  .overview { max-width: 800px; }
  .header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 24px; }
  h2 { font-size: 22px; font-weight: 700; color: #e1e4ea; }
  .refresh-btn {
    padding: 8px 16px; border-radius: 6px; border: 1px solid #2d2f44;
    background: #1e2030; color: #9ca3af; font-size: 13px; cursor: pointer;
  }
  .refresh-btn:hover:not(:disabled) { background: #252840; color: #e1e4ea; }
  .refresh-btn:disabled { opacity: 0.5; }
  .alert {
    padding: 16px; border-radius: 8px; background: #2a1a1a;
    border: 1px solid #6b2d2d; color: #ef4444; font-size: 14px;
  }
  .grid { display: grid; grid-template-columns: repeat(4, 1fr); gap: 12px; margin-bottom: 28px; }
  .card {
    background: #1a1c2e; border: 1px solid #232536; border-radius: 10px; padding: 16px;
  }
  .card-label { font-size: 11px; color: #6b7280; text-transform: uppercase; letter-spacing: 0.5px; margin-bottom: 6px; }
  .card-value { font-size: 20px; font-weight: 700; color: #e1e4ea; font-family: 'SF Mono', monospace; }
  .info-section { margin-bottom: 24px; }
  h3 { font-size: 14px; font-weight: 600; color: #9ca3af; text-transform: uppercase; letter-spacing: 0.5px; margin-bottom: 12px; }
  .info-card { background: #1a1c2e; border: 1px solid #232536; border-radius: 10px; padding: 16px; }
  .info-row {
    display: flex; justify-content: space-between; padding: 8px 0;
    border-bottom: 1px solid #232536; font-size: 13px; color: #e1e4ea;
  }
  .info-row:last-child { border-bottom: none; }
  .info-row span:first-child { color: #6b7280; }
  .mono-sm { font-family: 'SF Mono', monospace; font-size: 11px; }
</style>
