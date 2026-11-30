<script>
  import { isLoggedIn } from './stores.js'
  import Login    from './views/Login.svelte'
  import Trade    from './views/Trade.svelte'
  import Deposit  from './views/Deposit.svelte'
  import Withdraw from './views/Withdraw.svelte'
  import Account  from './views/Account.svelte'
  import Sidebar  from './components/Sidebar.svelte'
  import Toast    from './components/Toast.svelte'

  let currentView = 'trade'
</script>

<Toast />

{#if !$isLoggedIn}
  <Login />
{:else}
  <div class="app">
    <Sidebar bind:currentView />
    <main class="content" class:no-scroll={currentView === 'trade'}>
      {#if currentView === 'trade'}
        <Trade />
      {:else if currentView === 'deposit'}
        <Deposit />
      {:else if currentView === 'withdraw'}
        <Withdraw />
      {:else if currentView === 'account'}
        <Account />
      {/if}
    </main>
  </div>
{/if}

<style>
  :global(*) { margin: 0; padding: 0; box-sizing: border-box; }

  :global(body) {
    background: #0f1117;
    color: #e1e4ea;
    font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif;
    font-size: 14px;
    line-height: 1.5;
  }

  :global(input), :global(select), :global(button) {
    font-family: inherit;
  }

  :global(::-webkit-scrollbar) { width: 6px; height: 6px; }
  :global(::-webkit-scrollbar-track) { background: #0f1117; }
  :global(::-webkit-scrollbar-thumb) { background: #2d2f44; border-radius: 3px; }
  :global(::-webkit-scrollbar-thumb:hover) { background: #3d3f54; }

  .app {
    display: flex;
    height: 100vh;
    overflow: hidden;
  }

  .content {
    flex: 1;
    overflow-y: auto;
    min-width: 0;
  }

  .content.no-scroll {
    overflow: hidden;
  }
</style>
