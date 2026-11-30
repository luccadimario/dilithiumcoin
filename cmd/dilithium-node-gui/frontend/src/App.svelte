<script>
  import { currentView, toast } from './lib/stores.js'
  import Sidebar from './components/Sidebar.svelte'
  import Overview from './views/Overview.svelte'
  import Peers from './views/Peers.svelte'
  import Blocks from './views/Blocks.svelte'
  import Mempool from './views/Mempool.svelte'
  import Settings from './views/Settings.svelte'
</script>

<main>
  <div class="app-layout">
    <Sidebar />
    <div class="content">
      {#if $currentView === 'overview'}
        <Overview />
      {:else if $currentView === 'peers'}
        <Peers />
      {:else if $currentView === 'blocks'}
        <Blocks />
      {:else if $currentView === 'mempool'}
        <Mempool />
      {:else if $currentView === 'settings'}
        <Settings />
      {:else}
        <Overview />
      {/if}
    </div>
  </div>

  {#if $toast.visible}
    <div class="toast toast-{$toast.type}">{$toast.message}</div>
  {/if}
</main>

<style>
  main { width: 100vw; height: 100vh; display: flex; }
  .app-layout { display: flex; height: 100vh; width: 100%; }
  .content { flex: 1; overflow-y: auto; padding: 32px; background: #0f1117; }
  .toast {
    position: fixed; bottom: 24px; right: 24px; padding: 12px 20px;
    border-radius: 8px; font-size: 14px; font-weight: 500; z-index: 1000;
    animation: slideIn 0.3s ease; max-width: 400px;
  }
  .toast-info { background: #1e3a5f; border: 1px solid #2d5a8e; color: #8ec5fc; }
  .toast-success { background: #1a3a2a; border: 1px solid #2d6b4a; color: #6bcf8e; }
  .toast-error { background: #3a1a1a; border: 1px solid #6b2d2d; color: #cf6b6b; }
  @keyframes slideIn {
    from { transform: translateY(20px); opacity: 0; }
    to { transform: translateY(0); opacity: 1; }
  }
</style>
