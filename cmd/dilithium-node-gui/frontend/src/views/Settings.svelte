<script>
  import { onMount } from 'svelte'
  import { showToast } from '../lib/stores.js'

  let nodeInput = ''
  let testing = false
  let testResult = null
  let appVersion = ''

  onMount(async () => {
    nodeInput = await window.go.main.App.GetNodeURL()
    appVersion = await window.go.main.App.GetVersion()
  })

  async function testNode() {
    testing = true
    testResult = null
    await window.go.main.App.SetNodeURL(nodeInput)
    testResult = await window.go.main.App.GetStatus()
    if (testResult.connected) showToast('Connected!', 'success')
    else showToast('Connection failed', 'error')
    testing = false
  }

  async function saveURL() {
    await window.go.main.App.SetNodeURL(nodeInput)
    showToast('Node URL saved', 'success')
  }
</script>

<div class="settings-view">
  <h2>Settings</h2>

  <div class="section">
    <h3>Node Connection</h3>
    <div class="card">
      <div class="form-group">
        <label>Node API URL</label>
        <div class="input-row">
          <input type="text" bind:value={nodeInput} placeholder="http://localhost:8001" />
          <button class="btn" on:click={testNode} disabled={testing}>{testing ? '...' : 'Test'}</button>
          <button class="btn" on:click={saveURL}>Save</button>
        </div>
      </div>
      {#if testResult}
        <div class="test-result" class:connected={testResult.connected}>
          {#if testResult.connected}
            <div class="ok">Connected — v{testResult.version}, height {testResult.block_height}</div>
          {:else}
            <div class="fail">{testResult.error}</div>
          {/if}
        </div>
      {/if}
    </div>
  </div>

  <div class="section">
    <h3>About</h3>
    <div class="card">
      <div>Dilithium Node GUI v{appVersion}</div>
      <div class="sub">Desktop dashboard for Dilithium blockchain nodes</div>
    </div>
  </div>
</div>

<style>
  .settings-view { max-width: 600px; }
  h2 { font-size: 22px; font-weight: 700; color: #e1e4ea; margin-bottom: 24px; }
  .section { margin-bottom: 24px; }
  h3 { font-size: 14px; font-weight: 600; color: #9ca3af; text-transform: uppercase; letter-spacing: 0.5px; margin-bottom: 12px; }
  .card { background: #1a1c2e; border: 1px solid #232536; border-radius: 10px; padding: 20px; color: #e1e4ea; font-size: 14px; }
  .form-group { margin-bottom: 8px; }
  label { display: block; font-size: 12px; color: #6b7280; margin-bottom: 6px; text-transform: uppercase; letter-spacing: 0.5px; }
  .input-row { display: flex; gap: 8px; }
  .input-row input {
    flex: 1; padding: 10px 12px; border-radius: 6px; border: 1px solid #2d2f44;
    background: #161822; color: #e1e4ea; font-size: 13px; outline: none;
  }
  .btn {
    padding: 10px 16px; border-radius: 6px; border: 1px solid #2d2f44;
    background: #252840; color: #9ca3af; font-size: 13px; cursor: pointer;
  }
  .btn:hover { background: #2d3050; color: #e1e4ea; }
  .test-result { margin-top: 10px; padding: 10px; border-radius: 6px; background: #161822; font-size: 13px; }
  .ok { color: #22c55e; }
  .fail { color: #ef4444; }
  .sub { font-size: 12px; color: #6b7280; margin-top: 4px; }
</style>
