<script>
  import { onMount, onDestroy } from 'svelte'
  import { formatDLT, truncateHash, timeAgo } from '../lib/formatters.js'

  let txs = []
  let loading = true
  let interval

  onMount(async () => { await refresh(); interval = setInterval(refresh, 10000) })
  onDestroy(() => { if (interval) clearInterval(interval) })

  async function refresh() {
    loading = true
    try { txs = await window.go.main.App.GetMempool() || [] } catch {}
    loading = false
  }
</script>

<div class="mempool-view">
  <div class="header">
    <h2>Mempool ({txs.length})</h2>
    <button class="refresh-btn" on:click={refresh} disabled={loading}>Refresh</button>
  </div>

  {#if txs.length === 0}
    <div class="empty">Mempool is empty</div>
  {:else}
    <div class="tx-list">
      {#each txs as tx}
        <div class="tx-row">
          <div class="tx-addrs">
            <span class="mono">{truncateHash(tx.from, 6)}</span>
            <span class="arrow">→</span>
            <span class="mono">{truncateHash(tx.to, 6)}</span>
          </div>
          <div class="tx-amount">{formatDLT(tx.amount_dlt)} DLT</div>
          <div class="tx-time">{timeAgo(tx.timestamp)}</div>
        </div>
      {/each}
    </div>
  {/if}
</div>

<style>
  .mempool-view { max-width: 720px; }
  .header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 20px; }
  h2 { font-size: 22px; font-weight: 700; color: #e1e4ea; }
  .refresh-btn {
    padding: 8px 16px; border-radius: 6px; border: 1px solid #2d2f44;
    background: #1e2030; color: #9ca3af; font-size: 13px; cursor: pointer;
  }
  .tx-list { display: flex; flex-direction: column; gap: 6px; }
  .tx-row {
    display: flex; align-items: center; justify-content: space-between;
    padding: 12px 16px; background: #1a1c2e; border: 1px solid #232536; border-radius: 8px;
  }
  .tx-addrs { display: flex; align-items: center; gap: 8px; }
  .mono { font-family: 'SF Mono', monospace; font-size: 12px; color: #9ca3af; }
  .arrow { color: #4b5563; }
  .tx-amount { font-family: 'SF Mono', monospace; font-size: 14px; font-weight: 600; color: #e1e4ea; }
  .tx-time { font-size: 12px; color: #6b7280; width: 70px; text-align: right; }
  .empty {
    padding: 40px; text-align: center; color: #4b5563;
    background: #1a1c2e; border-radius: 8px; border: 1px solid #232536;
  }
</style>
