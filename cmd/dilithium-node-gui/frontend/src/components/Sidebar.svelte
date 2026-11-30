<script>
  import { currentView, nodeConnected } from '../lib/stores.js'
  import { onMount, onDestroy } from 'svelte'

  let status = {}
  let interval

  const navItems = [
    { id: 'overview', label: 'Overview', icon: '◆' },
    { id: 'peers', label: 'Peers', icon: '⬡' },
    { id: 'blocks', label: 'Blocks', icon: '▦' },
    { id: 'mempool', label: 'Mempool', icon: '↔' },
    { id: 'settings', label: 'Settings', icon: '⚙' },
  ]

  onMount(() => {
    checkStatus()
    interval = setInterval(checkStatus, 5000)
  })

  onDestroy(() => { if (interval) clearInterval(interval) })

  async function checkStatus() {
    try {
      status = await window.go.main.App.GetStatus()
      $nodeConnected = status.connected
    } catch { $nodeConnected = false }
  }
</script>

<aside class="sidebar">
  <div class="logo-section">
    <div class="logo">N</div>
    <div class="logo-text">
      <span class="logo-title">Dilithium</span>
      <span class="logo-subtitle">Node</span>
    </div>
  </div>

  {#if $nodeConnected}
    <div class="status-card">
      <div class="stat-row"><span>Height</span><span class="mono">{status.block_height || 0}</span></div>
      <div class="stat-row"><span>Peers</span><span class="mono">{status.peer_count || 0}</span></div>
      <div class="stat-row"><span>Mempool</span><span class="mono">{status.pending_txs || 0}</span></div>
    </div>
  {/if}

  <nav>
    {#each navItems as item}
      <button class="nav-item" class:active={$currentView === item.id}
        on:click={() => $currentView = item.id}>
        <span class="nav-icon">{item.icon}</span>
        <span class="nav-label">{item.label}</span>
      </button>
    {/each}
  </nav>

  <div class="status-section">
    <div class="status-dot" class:connected={$nodeConnected}></div>
    <span class="status-text">{$nodeConnected ? `v${status.version || '?'}` : 'Disconnected'}</span>
  </div>
</aside>

<style>
  .sidebar {
    width: 220px; min-width: 220px; background: #161822;
    border-right: 1px solid #232536; display: flex; flex-direction: column;
    padding: 20px 0; height: 100vh;
  }
  .logo-section { display: flex; align-items: center; gap: 12px; padding: 0 20px; margin-bottom: 20px; }
  .logo {
    width: 40px; height: 40px; border-radius: 10px;
    background: linear-gradient(135deg, #10b981, #059669);
    display: flex; align-items: center; justify-content: center;
    font-size: 20px; font-weight: 700; color: white;
  }
  .logo-text { display: flex; flex-direction: column; }
  .logo-title { font-size: 16px; font-weight: 700; color: #e1e4ea; }
  .logo-subtitle { font-size: 11px; color: #6b7280; text-transform: uppercase; letter-spacing: 1px; }
  .status-card {
    margin: 0 12px 20px; padding: 12px 16px; background: #1e2030;
    border-radius: 8px; display: flex; flex-direction: column; gap: 6px;
  }
  .stat-row { display: flex; justify-content: space-between; font-size: 12px; color: #9ca3af; }
  .mono { font-family: 'SF Mono', 'Fira Code', monospace; color: #10b981; }
  nav { flex: 1; display: flex; flex-direction: column; gap: 2px; padding: 0 8px; }
  .nav-item {
    display: flex; align-items: center; gap: 12px; padding: 10px 16px;
    border: none; background: none; color: #9ca3af; font-size: 14px;
    cursor: pointer; border-radius: 8px; transition: all 0.15s; text-align: left; width: 100%;
  }
  .nav-item:hover { background: #1e2030; color: #e1e4ea; }
  .nav-item.active { background: #1a2e26; color: #10b981; }
  .nav-icon { font-size: 16px; width: 20px; text-align: center; }
  .nav-label { font-weight: 500; }
  .status-section {
    display: flex; align-items: center; gap: 8px; padding: 16px 20px;
    border-top: 1px solid #232536; margin-top: auto;
  }
  .status-dot { width: 8px; height: 8px; border-radius: 50%; background: #ef4444; }
  .status-dot.connected { background: #22c55e; }
  .status-text { font-size: 12px; color: #6b7280; }
</style>
