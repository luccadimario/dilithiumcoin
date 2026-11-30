<script>
  import { onMount } from 'svelte'
  import { truncateHash, timeAgo } from '../lib/formatters.js'

  let blocks = []
  let loading = true

  onMount(refresh)

  async function refresh() {
    loading = true
    try { blocks = await window.go.main.App.GetRecentBlocks(50) || [] } catch {}
    loading = false
  }
</script>

<div class="blocks-view">
  <div class="header">
    <h2>Recent Blocks</h2>
    <button class="refresh-btn" on:click={refresh} disabled={loading}>Refresh</button>
  </div>

  {#if blocks.length === 0}
    <div class="empty">No blocks loaded</div>
  {:else}
    <div class="block-table">
      <div class="table-header">
        <span class="col-idx">#</span>
        <span class="col-hash">Hash</span>
        <span class="col-txs">TXs</span>
        <span class="col-diff">Diff</span>
        <span class="col-nonce">Nonce</span>
        <span class="col-time">Time</span>
      </div>
      {#each blocks as block}
        <div class="table-row">
          <span class="col-idx mono">{block.index}</span>
          <span class="col-hash mono">{truncateHash(block.hash, 10)}</span>
          <span class="col-txs">{block.tx_count}</span>
          <span class="col-diff">{block.difficulty}</span>
          <span class="col-nonce mono">{block.nonce}</span>
          <span class="col-time">{timeAgo(block.timestamp)}</span>
        </div>
      {/each}
    </div>
  {/if}
</div>

<style>
  .blocks-view { max-width: 850px; }
  .header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 20px; }
  h2 { font-size: 22px; font-weight: 700; color: #e1e4ea; }
  .refresh-btn {
    padding: 8px 16px; border-radius: 6px; border: 1px solid #2d2f44;
    background: #1e2030; color: #9ca3af; font-size: 13px; cursor: pointer;
  }
  .block-table {
    background: #1a1c2e; border: 1px solid #232536; border-radius: 10px; overflow: hidden;
  }
  .table-header {
    display: flex; padding: 10px 16px; background: #161822; border-bottom: 1px solid #232536;
    font-size: 11px; color: #6b7280; text-transform: uppercase; letter-spacing: 0.5px;
  }
  .table-row {
    display: flex; padding: 10px 16px; border-bottom: 1px solid #1e2030;
    font-size: 13px; color: #e1e4ea; transition: background 0.1s;
  }
  .table-row:hover { background: #1e2030; }
  .table-row:last-child { border-bottom: none; }
  .col-idx { width: 60px; }
  .col-hash { flex: 1; }
  .col-txs { width: 50px; text-align: center; }
  .col-diff { width: 50px; text-align: center; }
  .col-nonce { width: 100px; }
  .col-time { width: 80px; text-align: right; color: #6b7280; }
  .mono { font-family: 'SF Mono', monospace; font-size: 12px; }
  .empty {
    padding: 40px; text-align: center; color: #4b5563;
    background: #1a1c2e; border-radius: 8px; border: 1px solid #232536;
  }
</style>
