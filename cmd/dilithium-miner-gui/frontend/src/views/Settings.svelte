<script>
  import { onMount } from 'svelte'
  import { showToast } from '../lib/stores.js'

  let nodeURL = ''
  let address = ''
  let threads = 1
  let maxThreads = 1
  let appVersion = ''

  onMount(async () => {
    nodeURL = await window.go.main.App.GetNodeURL()
    address = await window.go.main.App.GetAddress()
    threads = await window.go.main.App.GetThreads()
    maxThreads = await window.go.main.App.GetMaxThreads()
    appVersion = await window.go.main.App.GetVersion()
  })

  async function saveAll() {
    await window.go.main.App.SetNodeURL(nodeURL)
    await window.go.main.App.SetAddress(address)
    await window.go.main.App.SetThreads(threads)
    showToast('Settings saved', 'success')
  }

  async function testConnection() {
    const result = await window.go.main.App.TestConnection()
    if (result === 'Connected') showToast('Connected to node!', 'success')
    else showToast(result, 'error')
  }
</script>

<div class="settings-view">
  <h2>Settings</h2>

  <div class="section">
    <h3>Miner Configuration</h3>
    <div class="card">
      <div class="form-group">
        <label>Wallet Address (receives mining rewards)</label>
        <input type="text" bind:value={address} placeholder="Your dilithium wallet address" />
      </div>

      <div class="form-group">
        <label>Mining Threads ({threads} / {maxThreads})</label>
        <input type="range" min="1" max={maxThreads} bind:value={threads} />
      </div>

      <div class="form-group">
        <label>Node URL</label>
        <div class="input-row">
          <input type="text" bind:value={nodeURL} placeholder="http://localhost:8001" />
          <button class="btn" on:click={testConnection}>Test</button>
        </div>
      </div>

      <button class="btn btn-primary" on:click={saveAll}>Save Settings</button>
    </div>
  </div>

  <div class="section">
    <h3>About</h3>
    <div class="card">
      <div>Dilithium Miner GUI v{appVersion}</div>
      <div class="sub">Desktop mining application for the Dilithium blockchain</div>
      <div class="sub">Mines blocks using SHA-256 proof-of-work with bit-based difficulty</div>
    </div>
  </div>
</div>

<style>
  .settings-view { max-width: 600px; }
  h2 { font-size: 22px; font-weight: 700; color: #e1e4ea; margin-bottom: 24px; }
  .section { margin-bottom: 24px; }
  h3 { font-size: 14px; font-weight: 600; color: #9ca3af; text-transform: uppercase; letter-spacing: 0.5px; margin-bottom: 12px; }
  .card {
    background: #1a1c2e; border: 1px solid #232536; border-radius: 10px; padding: 20px;
    color: #e1e4ea; font-size: 14px;
  }
  .form-group { margin-bottom: 16px; }
  label { display: block; font-size: 12px; color: #6b7280; margin-bottom: 6px; text-transform: uppercase; letter-spacing: 0.5px; }
  input[type="text"] {
    width: 100%; padding: 10px 12px; border-radius: 6px; border: 1px solid #2d2f44;
    background: #161822; color: #e1e4ea; font-size: 13px; outline: none;
  }
  input[type="text"]:focus { border-color: #f59e0b; }
  input[type="range"] { width: 100%; accent-color: #f59e0b; }
  .input-row { display: flex; gap: 8px; }
  .input-row input { flex: 1; }
  .btn {
    padding: 10px 16px; border-radius: 6px; border: 1px solid #2d2f44;
    background: #252840; color: #9ca3af; font-size: 13px; cursor: pointer;
  }
  .btn:hover { background: #2d3050; color: #e1e4ea; }
  .btn-primary {
    width: 100%; background: linear-gradient(135deg, #f59e0b, #d97706);
    color: #1a1a1a; border: none; font-weight: 600;
  }
  .btn-primary:hover { box-shadow: 0 4px 16px rgba(245, 158, 11, 0.3); }
  .sub { font-size: 12px; color: #6b7280; margin-top: 4px; }
</style>
