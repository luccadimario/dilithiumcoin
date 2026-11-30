<script>
  import { onMount } from 'svelte'
  import { showToast } from '../lib/stores.js'

  let network = { peers: [] }
  let loading = true
  let newPeerAddr = ''

  onMount(refresh)

  async function refresh() {
    loading = true
    try { network = await window.go.main.App.GetPeers() } catch {}
    loading = false
  }

  async function addPeer() {
    if (!newPeerAddr) return
    const result = await window.go.main.App.AddPeer(newPeerAddr)
    if (result.startsWith('Error')) {
      showToast(result, 'error')
    } else {
      showToast('Peer connected', 'success')
      newPeerAddr = ''
      await refresh()
    }
  }

  async function banPeer(addr) {
    await window.go.main.App.BanPeer(addr)
    showToast('Peer banned', 'info')
    await refresh()
  }
</script>

<div class="peers-view">
  <div class="header">
    <h2>Peers ({network.peer_count || 0})</h2>
    <button class="refresh-btn" on:click={refresh} disabled={loading}>Refresh</button>
  </div>

  <div class="stats-row">
    <div class="stat"><span class="stat-l">Inbound</span><span>{network.inbound_count || 0}</span></div>
    <div class="stat"><span class="stat-l">Outbound</span><span>{network.outbound_count || 0}</span></div>
    <div class="stat"><span class="stat-l">Known Addresses</span><span>{network.known_addresses || 0}</span></div>
    <div class="stat"><span class="stat-l">Banned</span><span>{network.banned_count || 0}</span></div>
  </div>

  <div class="add-peer">
    <input type="text" bind:value={newPeerAddr} placeholder="host:port (e.g. 192.168.1.10:1701)" />
    <button class="btn" on:click={addPeer}>Add Peer</button>
  </div>

  {#if !network.peers || network.peers.length === 0}
    <div class="empty">No peers connected</div>
  {:else}
    <div class="peer-list">
      {#each network.peers as peer}
        <div class="peer-row">
          <div class="peer-info">
            <span class="peer-addr">{peer.address}</span>
            <span class="peer-meta">
              <span class="badge" class:inbound={peer.inbound}>{peer.direction}</span>
              <span class="badge state">{peer.state || 'connected'}</span>
            </span>
          </div>
          <button class="ban-btn" on:click={() => banPeer(peer.address)}>Ban</button>
        </div>
      {/each}
    </div>
  {/if}
</div>

<style>
  .peers-view { max-width: 720px; }
  .header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 20px; }
  h2 { font-size: 22px; font-weight: 700; color: #e1e4ea; }
  .refresh-btn {
    padding: 8px 16px; border-radius: 6px; border: 1px solid #2d2f44;
    background: #1e2030; color: #9ca3af; font-size: 13px; cursor: pointer;
  }
  .stats-row { display: flex; gap: 16px; margin-bottom: 16px; }
  .stat {
    background: #1a1c2e; border: 1px solid #232536; border-radius: 8px;
    padding: 10px 16px; font-size: 13px; color: #e1e4ea; flex: 1;
    display: flex; justify-content: space-between;
  }
  .stat-l { color: #6b7280; }
  .add-peer { display: flex; gap: 8px; margin-bottom: 16px; }
  .add-peer input {
    flex: 1; padding: 10px 12px; border-radius: 6px; border: 1px solid #2d2f44;
    background: #161822; color: #e1e4ea; font-size: 13px; outline: none;
  }
  .add-peer input:focus { border-color: #10b981; }
  .btn {
    padding: 10px 16px; border-radius: 6px; border: none;
    background: #1a2e26; color: #10b981; font-size: 13px; font-weight: 500; cursor: pointer;
  }
  .btn:hover { background: #1e3a2e; }
  .peer-list { display: flex; flex-direction: column; gap: 6px; }
  .peer-row {
    display: flex; justify-content: space-between; align-items: center;
    padding: 12px 16px; background: #1a1c2e; border: 1px solid #232536; border-radius: 8px;
  }
  .peer-info { display: flex; flex-direction: column; gap: 4px; }
  .peer-addr { font-family: 'SF Mono', monospace; font-size: 13px; color: #e1e4ea; }
  .peer-meta { display: flex; gap: 6px; }
  .badge {
    font-size: 10px; padding: 2px 8px; border-radius: 4px;
    background: #252840; color: #9ca3af; text-transform: uppercase;
  }
  .badge.inbound { background: #1a2e26; color: #10b981; }
  .badge.state { background: #1e2040; color: #818cf8; }
  .ban-btn {
    padding: 6px 12px; border-radius: 4px; border: 1px solid #6b2d2d;
    background: transparent; color: #ef4444; font-size: 11px; cursor: pointer;
  }
  .ban-btn:hover { background: #1a0f0f; }
  .empty {
    padding: 40px; text-align: center; color: #4b5563;
    background: #1a1c2e; border-radius: 8px; border: 1px solid #232536;
  }
</style>
