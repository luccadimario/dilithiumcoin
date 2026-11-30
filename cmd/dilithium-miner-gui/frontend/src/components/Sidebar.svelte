<script>
  import { currentView } from '../lib/stores.js'
  import { onMount, onDestroy } from 'svelte'

  let mining = false
  let interval

  const navItems = [
    { id: 'dashboard', label: 'Mining', icon: '⛏' },
    { id: 'logs', label: 'Logs', icon: '☰' },
    { id: 'settings', label: 'Settings', icon: '⚙' },
  ]

  onMount(() => {
    checkStatus()
    interval = setInterval(checkStatus, 3000)
  })
  onDestroy(() => { if (interval) clearInterval(interval) })

  async function checkStatus() {
    try {
      const s = await window.go.main.App.GetStatus()
      mining = s.mining
    } catch {}
  }
</script>

<aside class="sidebar">
  <div class="logo-section">
    <div class="logo">M</div>
    <div class="logo-text">
      <span class="logo-title">Dilithium</span>
      <span class="logo-subtitle">Miner</span>
    </div>
  </div>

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
    <div class="status-dot" class:mining></div>
    <span class="status-text">{mining ? 'Mining' : 'Idle'}</span>
  </div>
</aside>

<style>
  .sidebar {
    width: 200px; min-width: 200px; background: #161822;
    border-right: 1px solid #232536; display: flex; flex-direction: column;
    padding: 20px 0; height: 100vh;
  }
  .logo-section { display: flex; align-items: center; gap: 12px; padding: 0 20px; margin-bottom: 28px; }
  .logo {
    width: 40px; height: 40px; border-radius: 10px;
    background: linear-gradient(135deg, #f59e0b, #d97706);
    display: flex; align-items: center; justify-content: center;
    font-size: 20px; font-weight: 700; color: white;
  }
  .logo-text { display: flex; flex-direction: column; }
  .logo-title { font-size: 16px; font-weight: 700; color: #e1e4ea; }
  .logo-subtitle { font-size: 11px; color: #6b7280; text-transform: uppercase; letter-spacing: 1px; }
  nav { flex: 1; display: flex; flex-direction: column; gap: 2px; padding: 0 8px; }
  .nav-item {
    display: flex; align-items: center; gap: 12px; padding: 10px 16px;
    border: none; background: none; color: #9ca3af; font-size: 14px;
    cursor: pointer; border-radius: 8px; transition: all 0.15s; text-align: left; width: 100%;
  }
  .nav-item:hover { background: #1e2030; color: #e1e4ea; }
  .nav-item.active { background: #2a2416; color: #f59e0b; }
  .nav-icon { font-size: 16px; width: 20px; text-align: center; }
  .nav-label { font-weight: 500; }
  .status-section {
    display: flex; align-items: center; gap: 8px; padding: 16px 20px;
    border-top: 1px solid #232536; margin-top: auto;
  }
  .status-dot { width: 8px; height: 8px; border-radius: 50%; background: #4b5563; }
  .status-dot.mining { background: #f59e0b; animation: pulse 1.5s infinite; }
  .status-text { font-size: 12px; color: #6b7280; }
  @keyframes pulse { 0%, 100% { opacity: 1; } 50% { opacity: 0.4; } }
</style>
