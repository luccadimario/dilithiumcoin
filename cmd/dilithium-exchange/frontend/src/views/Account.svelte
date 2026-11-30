<script>
  import { onMount } from 'svelte'
  import { api } from '../api.js'
  import { user, addToast } from '../stores.js'
  import { shortAddr, formatDate } from '../utils.js'

  let account    = null
  let loading    = true

  // Link DLT form
  let dltAddress = ''
  let dltSig     = ''
  let dltPubKey  = ''
  let linking    = false
  let showLinkForm = false

  onMount(async () => {
    try {
      account = (await api.account()).data
    } catch (e) {
      addToast(e.message, 'error')
    } finally {
      loading = false
    }
  })

  async function linkDLT() {
    if (!dltAddress.trim()) { addToast('Enter your DLT address', 'error'); return }
    if (!dltSig.trim())     { addToast('Enter the signature',    'error'); return }
    if (!dltPubKey.trim())  { addToast('Enter the public key',   'error'); return }
    linking = true
    try {
      await api.linkDLT(dltAddress.trim(), dltSig.trim(), dltPubKey.trim())
      addToast('DLT address linked successfully!', 'success')
      account = (await api.account()).data
      showLinkForm = false
      dltAddress = ''; dltSig = ''; dltPubKey = ''
    } catch (e) {
      addToast(e.message || 'Linking failed', 'error')
    } finally {
      linking = false
    }
  }

  function copy(text) {
    navigator.clipboard.writeText(text).then(() => addToast('Copied', 'success'))
  }

  $: signMessage = account && dltAddress
    ? `link-dlt:${dltAddress.trim().toLowerCase()}:${account.eth_address}`
    : 'link-dlt:<your-dlt-address>:<your-eth-address>'
</script>

<div class="page">
  <div class="header">
    <h2>Account</h2>
    <p>Manage your exchange account and wallet connections.</p>
  </div>

  {#if loading}
    <div class="loading">Loading account…</div>
  {:else if account}

    <!-- ETH Address -->
    <div class="section">
      <div class="section-head">Ethereum Address</div>
      <div class="addr-card">
        <div class="addr-icon eth-icon">Ξ</div>
        <div class="addr-info">
          <div class="addr-full mono">{account.eth_address}</div>
          <div class="addr-meta">Sign-In With Ethereum · Joined {formatDate(account.created_at)}</div>
        </div>
        <button class="copy-btn" on:click={() => copy(account.eth_address)}>Copy</button>
      </div>
    </div>

    <!-- DLT Address -->
    <div class="section">
      <div class="section-head">
        Dilithium Address
        {#if !account.dlt_address}
          <span class="unlinked-badge">Not linked</span>
        {/if}
      </div>

      {#if account.dlt_address}
        <div class="addr-card">
          <div class="addr-icon dlt-icon">◈</div>
          <div class="addr-info">
            <div class="addr-full mono">{account.dlt_address}</div>
            <div class="addr-meta">Used for DLT deposits · Post-quantum CRYSTALS-Dilithium</div>
          </div>
          <button class="copy-btn" on:click={() => copy(account.dlt_address)}>Copy</button>
        </div>
      {:else}
        <div class="link-prompt">
          <p>Link your Dilithium wallet to enable DLT deposits. You'll need your DLT private key to sign a challenge message.</p>
          <button class="link-btn" on:click={() => showLinkForm = !showLinkForm}>
            {showLinkForm ? 'Cancel' : 'Link DLT Address'}
          </button>
        </div>

        {#if showLinkForm}
          <div class="link-form">
            <h4>Link Dilithium Address</h4>

            <!-- Step 1: address -->
            <div class="step">
              <div class="step-num">1</div>
              <div class="step-body">
                <div class="flabel">Your DLT address (40-character hex)</div>
                <input type="text" bind:value={dltAddress} placeholder="a1b2c3d4..." class="text-inp" />
              </div>
            </div>

            <!-- Step 2: sign message -->
            <div class="step">
              <div class="step-num">2</div>
              <div class="step-body">
                <div class="flabel">Sign this message with your DLT private key</div>
                <div class="msg-box">
                  <code>{signMessage}</code>
                  <button class="copy-btn small" on:click={() => copy(signMessage)}>Copy</button>
                </div>
                <div class="cli-hint">
                  Using dilithium-cli:
                  <code class="inline-code">dilithium-cli sign-message --message "{signMessage}"</code>
                </div>
              </div>
            </div>

            <!-- Step 3: paste signature -->
            <div class="step">
              <div class="step-num">3</div>
              <div class="step-body">
                <div class="flabel">Paste the signature output</div>
                <textarea bind:value={dltSig} placeholder="Hex-encoded Dilithium signature…" rows="3"></textarea>
              </div>
            </div>

            <!-- Step 4: paste public key -->
            <div class="step">
              <div class="step-num">4</div>
              <div class="step-body">
                <div class="flabel">Paste your public key</div>
                <textarea bind:value={dltPubKey} placeholder="Hex-encoded Dilithium public key…" rows="3"></textarea>
              </div>
            </div>

            <button class="submit-btn" disabled={linking} on:click={linkDLT}>
              {#if linking}<span class="spin"></span> Linking…{:else}Link Address{/if}
            </button>
          </div>
        {/if}
      {/if}
    </div>

    <!-- Balances -->
    <div class="section">
      <div class="section-head">Balances</div>
      <div class="bal-grid">
        {#each ['DLT','ETH','BTC'] as c}
          <div class="bal-card">
            <div class="bal-sym">{c}</div>
            <div class="bal-avail">{account.balances[c]?.available ?? '0'}</div>
            <div class="bal-label">Available</div>
            {#if parseFloat(account.balances[c]?.locked ?? 0) > 0}
              <div class="bal-locked">{account.balances[c]?.locked} locked</div>
            {/if}
          </div>
        {/each}
      </div>
    </div>

  {/if}
</div>

<style>
  .page { padding: 32px; max-width: 680px; }

  .header { margin-bottom: 32px; }
  .header h2 { font-size: 22px; font-weight: 700; color: #e1e4ea; margin-bottom: 6px; }
  .header p  { color: #6b7280; font-size: 14px; }

  .loading { color: #4b5563; padding: 20px 0; }

  .section { margin-bottom: 32px; }

  .section-head {
    display: flex;
    align-items: center;
    gap: 10px;
    font-size: 12px;
    font-weight: 600;
    color: #6b7280;
    text-transform: uppercase;
    letter-spacing: 0.6px;
    margin-bottom: 12px;
  }

  .unlinked-badge {
    padding: 2px 8px;
    border-radius: 4px;
    background: rgba(239,68,68,0.15);
    border: 1px solid rgba(239,68,68,0.3);
    color: #ef9a9a;
    font-size: 10px;
    text-transform: uppercase;
    letter-spacing: 0.5px;
  }

  .addr-card {
    display: flex;
    align-items: center;
    gap: 14px;
    background: #1a1c2e;
    border: 1px solid #232536;
    border-radius: 12px;
    padding: 18px 20px;
  }

  .addr-icon {
    width: 44px; height: 44px;
    border-radius: 12px;
    display: flex;
    align-items: center;
    justify-content: center;
    font-size: 20px;
    font-weight: 700;
    flex-shrink: 0;
  }
  .eth-icon { background: rgba(99,102,241,0.15); color: #818cf8; border: 1px solid rgba(99,102,241,0.3); }
  .dlt-icon { background: rgba(139,92,246,0.15); color: #8b5cf6; border: 1px solid rgba(139,92,246,0.3); }

  .addr-info { flex: 1; min-width: 0; }

  .addr-full {
    font-size: 13px;
    color: #e1e4ea;
    word-break: break-all;
    margin-bottom: 4px;
  }

  .mono { font-family: 'SF Mono','Fira Code',monospace; }

  .addr-meta { font-size: 12px; color: #4b5563; }

  .copy-btn {
    padding: 7px 14px;
    border-radius: 6px;
    border: 1px solid #2d2f44;
    background: #1e2030;
    color: #9ca3af;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
    transition: all 0.15s;
    flex-shrink: 0;
  }
  .copy-btn.small { padding: 4px 10px; font-size: 11px; }
  .copy-btn:hover { background: #252840; color: #e1e4ea; border-color: #6366f1; }

  .link-prompt {
    background: #1a1c2e;
    border: 1px solid #232536;
    border-radius: 12px;
    padding: 22px 24px;
    display: flex;
    align-items: center;
    gap: 20px;
  }
  .link-prompt p { color: #9ca3af; font-size: 14px; flex: 1; line-height: 1.6; }

  .link-btn {
    padding: 10px 18px;
    border-radius: 8px;
    border: 1px solid #6366f1;
    background: rgba(99,102,241,0.1);
    color: #818cf8;
    font-size: 14px;
    font-weight: 600;
    cursor: pointer;
    transition: all 0.15s;
    white-space: nowrap;
    flex-shrink: 0;
  }
  .link-btn:hover { background: rgba(99,102,241,0.2); }

  .link-form {
    background: #1a1c2e;
    border: 1px solid #2d2a4a;
    border-radius: 12px;
    padding: 24px;
    margin-top: 12px;
    display: flex;
    flex-direction: column;
    gap: 20px;
  }

  .link-form h4 { font-size: 16px; font-weight: 700; color: #e1e4ea; }

  .step { display: flex; gap: 14px; }

  .step-num {
    width: 26px; height: 26px;
    border-radius: 50%;
    background: rgba(99,102,241,0.2);
    border: 1px solid #6366f1;
    color: #818cf8;
    font-size: 12px;
    font-weight: 700;
    display: flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
    margin-top: 2px;
  }

  .step-body { flex: 1; display: flex; flex-direction: column; gap: 8px; }
  .flabel {
    font-size: 12px;
    font-weight: 600;
    color: #9ca3af;
    text-transform: uppercase;
    letter-spacing: 0.4px;
  }

  .text-inp {
    padding: 10px 12px;
    background: #161822;
    border: 1px solid #2d2f44;
    border-radius: 8px;
    color: #e1e4ea;
    font-size: 13px;
    font-family: 'SF Mono','Fira Code',monospace;
    outline: none;
    transition: border-color 0.15s;
    width: 100%;
  }
  .text-inp:focus { border-color: #6366f1; }

  .msg-box {
    display: flex;
    align-items: center;
    gap: 10px;
    background: #0f1117;
    border: 1px solid #232536;
    border-radius: 8px;
    padding: 10px 14px;
  }
  .msg-box code {
    flex: 1;
    font-family: 'SF Mono','Fira Code',monospace;
    font-size: 12px;
    color: #a78bfa;
    word-break: break-all;
  }

  .cli-hint {
    font-size: 12px;
    color: #6b7280;
    line-height: 1.6;
  }

  .inline-code {
    display: block;
    margin-top: 6px;
    background: #0f1117;
    border: 1px solid #232536;
    border-radius: 6px;
    padding: 8px 12px;
    font-family: 'SF Mono','Fira Code',monospace;
    font-size: 11px;
    color: #a78bfa;
    word-break: break-all;
  }

  textarea {
    padding: 10px 12px;
    background: #161822;
    border: 1px solid #2d2f44;
    border-radius: 8px;
    color: #e1e4ea;
    font-size: 12px;
    font-family: 'SF Mono','Fira Code',monospace;
    outline: none;
    resize: vertical;
    width: 100%;
    transition: border-color 0.15s;
    line-height: 1.4;
  }
  textarea:focus { border-color: #6366f1; }
  textarea::placeholder { color: #4b5563; }

  .submit-btn {
    padding: 12px;
    border: none;
    border-radius: 8px;
    background: linear-gradient(135deg, #6366f1, #8b5cf6);
    color: #fff;
    font-size: 14px;
    font-weight: 700;
    cursor: pointer;
    transition: all 0.2s;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    box-shadow: 0 2px 12px rgba(99,102,241,0.25);
  }
  .submit-btn:hover:not(:disabled) { box-shadow: 0 4px 20px rgba(99,102,241,0.4); }
  .submit-btn:disabled { opacity: 0.6; cursor: not-allowed; }

  .spin {
    display: inline-block;
    width: 14px; height: 14px;
    border: 2px solid rgba(255,255,255,0.3);
    border-top-color: #fff;
    border-radius: 50%;
    animation: spin 0.7s linear infinite;
  }
  @keyframes spin { to { transform: rotate(360deg); } }

  /* Balances */
  .bal-grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 12px; }
  .bal-card {
    background: #1a1c2e;
    border: 1px solid #232536;
    border-radius: 12px;
    padding: 20px;
  }
  .bal-sym   { font-size: 12px; color: #6b7280; font-weight: 600; margin-bottom: 6px; }
  .bal-avail { font-size: 20px; font-weight: 700; color: #e1e4ea; font-family: 'SF Mono','Fira Code',monospace; }
  .bal-label { font-size: 11px; color: #4b5563; margin-top: 2px; }
  .bal-locked { font-size: 11px; color: #f59e0b; margin-top: 4px; font-family: 'SF Mono','Fira Code',monospace; }
</style>
