<script>
  import { onMount, onDestroy } from 'svelte'

  let logs = []
  let interval

  onMount(async () => { await refresh(); interval = setInterval(refresh, 2000) })
  onDestroy(() => { if (interval) clearInterval(interval) })

  async function refresh() {
    try { logs = await window.go.main.App.GetLogs() || [] } catch {}
  }
</script>

<div class="logs-view">
  <div class="header">
    <h2>Mining Logs</h2>
    <button class="refresh-btn" on:click={refresh}>Refresh</button>
  </div>

  <div class="log-container">
    {#if logs.length === 0}
      <div class="empty">No logs yet. Start mining to see activity.</div>
    {:else}
      {#each logs as log}
        <div class="log-entry log-{log.type}">
          <span class="log-time">{log.time}</span>
          <span class="log-msg">{log.message}</span>
        </div>
      {/each}
    {/if}
  </div>
</div>

<style>
  .logs-view { max-width: 800px; height: calc(100vh - 64px); display: flex; flex-direction: column; }
  .header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 16px; }
  h2 { font-size: 22px; font-weight: 700; color: #e1e4ea; }
  .refresh-btn {
    padding: 8px 16px; border-radius: 6px; border: 1px solid #2d2f44;
    background: #1e2030; color: #9ca3af; font-size: 13px; cursor: pointer;
  }
  .log-container {
    flex: 1; overflow-y: auto; background: #0a0b0f; border: 1px solid #232536;
    border-radius: 8px; padding: 12px; font-family: 'SF Mono', monospace; font-size: 12px;
  }
  .log-entry { padding: 4px 8px; border-radius: 4px; margin-bottom: 2px; display: flex; gap: 12px; }
  .log-entry:hover { background: #161822; }
  .log-time { color: #4b5563; min-width: 65px; }
  .log-msg { color: #9ca3af; }
  .log-success .log-msg { color: #22c55e; }
  .log-error .log-msg { color: #ef4444; }
  .log-info .log-msg { color: #8ec5fc; }
  .empty { padding: 40px; text-align: center; color: #4b5563; }
</style>
