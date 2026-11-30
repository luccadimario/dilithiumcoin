<script>
  import { user, logout } from '../stores.js'
  import { shortAddr } from '../utils.js'

  export let currentView = 'trade'

  const nav = [
    { id: 'trade',    icon: '⇄',  label: 'Trade'    },
    { id: 'deposit',  icon: '↓',  label: 'Deposit'  },
    { id: 'withdraw', icon: '↑',  label: 'Withdraw' },
    { id: 'account',  icon: '◎',  label: 'Account'  },
  ]
</script>

<aside class="sidebar">
  <div class="logo">
    <div class="logo-icon">◈</div>
    <div class="logo-text">
      <span class="logo-title">DLT</span>
      <span class="logo-sub">Exchange</span>
    </div>
  </div>

  <nav class="nav">
    {#each nav as item}
      <button
        class="nav-item"
        class:active={currentView === item.id}
        on:click={() => currentView = item.id}
      >
        <span class="nav-icon">{item.icon}</span>
        <span>{item.label}</span>
      </button>
    {/each}
  </nav>

  <div class="footer">
    {#if $user}
      <div class="addr">{shortAddr($user.eth_address)}</div>
    {/if}
    <button class="logout-btn" on:click={logout}>Sign Out</button>
  </div>
</aside>

<style>
  .sidebar {
    width: 196px;
    min-width: 196px;
    background: #161822;
    border-right: 1px solid #232536;
    display: flex;
    flex-direction: column;
    height: 100vh;
  }

  .logo {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 18px 16px;
    border-bottom: 1px solid #232536;
  }

  .logo-icon {
    width: 36px;
    height: 36px;
    border-radius: 9px;
    background: linear-gradient(135deg, #6366f1, #8b5cf6);
    display: flex;
    align-items: center;
    justify-content: center;
    font-size: 18px;
    font-weight: 700;
    flex-shrink: 0;
    box-shadow: 0 4px 12px rgba(99,102,241,0.3);
  }

  .logo-text { display: flex; flex-direction: column; }

  .logo-title {
    font-size: 15px;
    font-weight: 700;
    color: #e1e4ea;
    line-height: 1.1;
  }

  .logo-sub {
    font-size: 10px;
    color: #6b7280;
    text-transform: uppercase;
    letter-spacing: 0.8px;
  }

  .nav {
    flex: 1;
    padding: 10px 8px;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .nav-item {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 10px 12px;
    border-radius: 8px;
    border: none;
    background: transparent;
    color: #9ca3af;
    font-size: 14px;
    font-weight: 500;
    cursor: pointer;
    transition: all 0.15s;
    width: 100%;
    text-align: left;
  }

  .nav-item:hover { background: #1e2030; color: #e1e4ea; }
  .nav-item.active { background: #252840; color: #8b5cf6; }

  .nav-icon {
    font-size: 16px;
    width: 20px;
    text-align: center;
    flex-shrink: 0;
  }

  .footer {
    padding: 14px 12px;
    border-top: 1px solid #232536;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .addr {
    font-family: 'SF Mono', 'Fira Code', monospace;
    font-size: 11px;
    color: #4b5563;
    text-align: center;
  }

  .logout-btn {
    background: #1e2030;
    border: 1px solid #2d2f44;
    color: #9ca3af;
    padding: 8px;
    border-radius: 6px;
    font-size: 13px;
    cursor: pointer;
    transition: all 0.15s;
    width: 100%;
  }

  .logout-btn:hover { background: #252840; color: #e1e4ea; }
</style>
