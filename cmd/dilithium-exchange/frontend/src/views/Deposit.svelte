<script>
  import { onMount } from 'svelte'
  import { api } from '../api.js'
  import { addToast } from '../stores.js'

  let tab = 'ETH'
  let ethAddr = ''
  let btcAddr = ''
  let dltAddr = ''
  let dltFromAddr = ''
  let loading = { ETH: false, BTC: false, DLT: false }
  let dltError = ''

  onMount(() => loadAddr(tab))

  async function loadAddr(currency) {
    if (loading[currency]) return
    loading[currency] = true
    try {
      if (currency === 'ETH' && !ethAddr) {
        const r = await api.depositETH()
        ethAddr = r.data.address
      } else if (currency === 'BTC' && !btcAddr) {
        const r = await api.depositBTC()
        btcAddr = r.data.address
      } else if (currency === 'DLT') {
        dltError = ''
        try {
          const r = await api.depositDLT()
          dltAddr = r.data.address
          dltFromAddr = r.data.from_address
        } catch (e) {
          dltError = e.message
        }
      }
    } catch (e) {
      addToast(e.message, 'error')
    } finally {
      loading[currency] = false
    }
  }

  function switchTab(t) {
    tab = t
    loadAddr(t)
  }

  function copy(text) {
    navigator.clipboard.writeText(text).then(() => addToast('Copied to clipboard', 'success'))
  }
</script>

<div class="page">
  <div class="header">
    <h2>Deposit</h2>
    <p>Fund your exchange account to start trading.</p>
  </div>

  <div class="tabs">
    {#each ['ETH', 'BTC', 'DLT'] as t}
      <button class="tab" class:active={tab === t} on:click={() => switchTab(t)}>{t}</button>
    {/each}
  </div>

  <!-- ETH -->
  {#if tab === 'ETH'}
    <div class="card">
      <div class="card-icon eth-icon">Ξ</div>
      <h3>Deposit Ethereum (ETH)</h3>
      <p class="card-desc">
        Send ETH to the address below. Credited after <strong>12 confirmations</strong> (~3 minutes).
      </p>

      {#if loading.ETH}
        <div class="loading-addr">Loading deposit address…</div>
      {:else if ethAddr}
        <div class="addr-block">
          <div class="field-label">Your ETH Deposit Address</div>
          <div class="addr-row">
            <span class="addr-text">{ethAddr}</span>
            <button class="copy-btn" on:click={() => copy(ethAddr)}>Copy</button>
          </div>
        </div>
        <div class="info-box">
          <div class="info-row">⚠ Only send ETH (ERC-20 tokens are not supported)</div>
          <div class="info-row">⚠ This address is unique to your account</div>
          <div class="info-row">⚠ Minimum deposit: 0.001 ETH</div>
        </div>
      {/if}
    </div>
  {/if}

  <!-- BTC -->
  {#if tab === 'BTC'}
    <div class="card">
      <div class="card-icon btc-icon">₿</div>
      <h3>Deposit Bitcoin (BTC)</h3>
      <p class="card-desc">
        Send BTC to the address below. Credited after <strong>3 confirmations</strong> (~30 minutes).
      </p>

      {#if loading.BTC}
        <div class="loading-addr">Loading deposit address…</div>
      {:else if btcAddr}
        <div class="addr-block">
          <div class="field-label">Your BTC Deposit Address</div>
          <div class="addr-row">
            <span class="addr-text">{btcAddr}</span>
            <button class="copy-btn" on:click={() => copy(btcAddr)}>Copy</button>
          </div>
        </div>
        <div class="info-box">
          <div class="info-row">⚠ Native SegWit (bech32) address — ensure your wallet supports it</div>
          <div class="info-row">⚠ This address is unique to your account</div>
          <div class="info-row">⚠ Minimum deposit: 0.0001 BTC</div>
        </div>
      {/if}
    </div>
  {/if}

  <!-- DLT -->
  {#if tab === 'DLT'}
    <div class="card">
      <div class="card-icon dlt-icon">◈</div>
      <h3>Deposit Dilithium (DLT)</h3>

      {#if dltError}
        <div class="dlt-error">
          <strong>DLT address not linked.</strong> You must link your DLT wallet address to your account before depositing.
          Go to <strong>Account → Link DLT Address</strong> first.
        </div>
      {:else if loading.DLT}
        <div class="loading-addr">Loading deposit instructions…</div>
      {:else if dltAddr}
        <p class="card-desc">
          Send DLT <strong>from your linked address only</strong>. The exchange identifies your deposit by your sender address.
        </p>

        <div class="addr-block">
          <div class="field-label">Exchange DLT Address (send TO this address)</div>
          <div class="addr-row">
            <span class="addr-text mono">{dltAddr}</span>
            <button class="copy-btn" on:click={() => copy(dltAddr)}>Copy</button>
          </div>
        </div>

        <div class="addr-block">
          <div class="field-label">Your Linked DLT Address (send FROM this address)</div>
          <div class="addr-row">
            <span class="addr-text mono">{dltFromAddr}</span>
            <button class="copy-btn" on:click={() => copy(dltFromAddr)}>Copy</button>
          </div>
        </div>

        <div class="info-box">
          <div class="info-row">⚠ Credited after <strong>1 confirmation</strong> (~2 minutes)</div>
          <div class="info-row">⚠ Only deposits <strong>from your linked address</strong> will be credited</div>
          <div class="info-row">⚠ Minimum deposit: 1 DLT</div>
        </div>

        <div class="cli-box">
          <div class="field-label">Example CLI command</div>
          <code>dilithium-cli send --to {dltAddr} --amount 100</code>
        </div>
      {/if}
    </div>
  {/if}
</div>

<style>
  .page { padding: 32px; max-width: 640px; }

  .header { margin-bottom: 28px; }
  .header h2 { font-size: 22px; font-weight: 700; color: #e1e4ea; margin-bottom: 6px; }
  .header p  { color: #6b7280; font-size: 14px; }

  .tabs {
    display: flex;
    gap: 6px;
    margin-bottom: 24px;
  }

  .tab {
    padding: 8px 20px;
    border-radius: 8px;
    border: 1px solid #2d2f44;
    background: transparent;
    color: #9ca3af;
    font-size: 14px;
    font-weight: 600;
    cursor: pointer;
    transition: all 0.15s;
  }
  .tab:hover  { background: #1e2030; color: #e1e4ea; }
  .tab.active { background: #252840; border-color: #6366f1; color: #8b5cf6; }

  .card {
    background: #1a1c2e;
    border: 1px solid #232536;
    border-radius: 14px;
    padding: 32px;
  }

  .card-icon {
    width: 52px; height: 52px;
    border-radius: 14px;
    display: flex;
    align-items: center;
    justify-content: center;
    font-size: 24px;
    font-weight: 700;
    margin-bottom: 18px;
  }
  .eth-icon { background: rgba(99,102,241,0.15); color: #818cf8; border: 1px solid rgba(99,102,241,0.3); }
  .btc-icon { background: rgba(245,158,11,0.15); color: #fbbf24; border: 1px solid rgba(245,158,11,0.3); }
  .dlt-icon { background: linear-gradient(135deg, rgba(99,102,241,0.15), rgba(139,92,246,0.15)); color: #8b5cf6; border: 1px solid rgba(139,92,246,0.3); }

  .card h3    { font-size: 18px; font-weight: 700; color: #e1e4ea; margin-bottom: 10px; }
  .card-desc  { color: #9ca3af; font-size: 14px; margin-bottom: 24px; line-height: 1.6; }

  .loading-addr { color: #4b5563; font-size: 14px; padding: 20px 0; }

  .addr-block { margin-bottom: 20px; }
  .field-label {
    display: block;
    font-size: 11px;
    color: #6b7280;
    text-transform: uppercase;
    letter-spacing: 0.5px;
    margin-bottom: 8px;
    font-weight: 600;
  }

  .addr-row {
    display: flex;
    align-items: center;
    gap: 10px;
    background: #161822;
    border: 1px solid #2d2f44;
    border-radius: 8px;
    padding: 12px 14px;
  }

  .addr-text {
    flex: 1;
    font-family: 'SF Mono','Fira Code',monospace;
    font-size: 13px;
    color: #e1e4ea;
    word-break: break-all;
  }

  .mono { font-family: 'SF Mono','Fira Code',monospace; }

  .copy-btn {
    padding: 6px 12px;
    border-radius: 6px;
    border: 1px solid #2d2f44;
    background: #1e2030;
    color: #9ca3af;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
    transition: all 0.15s;
    white-space: nowrap;
    flex-shrink: 0;
  }
  .copy-btn:hover { background: #252840; color: #e1e4ea; border-color: #6366f1; }

  .info-box {
    background: #161822;
    border: 1px solid #232536;
    border-radius: 8px;
    padding: 14px 16px;
    display: flex;
    flex-direction: column;
    gap: 7px;
    margin-top: 4px;
  }
  .info-row { font-size: 13px; color: #9ca3af; }
  .info-row strong { color: #e1e4ea; }

  .dlt-error {
    background: #2a1111;
    border: 1px solid #6b2d2d;
    color: #ef9a9a;
    padding: 16px;
    border-radius: 8px;
    font-size: 14px;
    line-height: 1.6;
    margin: 8px 0 20px;
  }
  .dlt-error strong { color: #fca5a5; }

  .cli-box {
    margin-top: 20px;
  }
  .cli-box label {
    display: block;
    font-size: 11px;
    color: #6b7280;
    text-transform: uppercase;
    letter-spacing: 0.5px;
    margin-bottom: 8px;
    font-weight: 600;
  }
  .cli-box code {
    display: block;
    background: #0f1117;
    border: 1px solid #232536;
    border-radius: 8px;
    padding: 12px 16px;
    font-family: 'SF Mono','Fira Code',monospace;
    font-size: 12px;
    color: #a78bfa;
    word-break: break-all;
  }
</style>
