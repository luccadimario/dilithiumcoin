<script>
  import { api } from '../api.js'
  import { token, user, addToast } from '../stores.js'

  let tab = 'dlt'   // 'metamask' | 'dlt'
  let hasMetaMask = typeof window !== 'undefined' && !!window.ethereum

  // MetaMask flow
  let mmConnecting = false
  let mmError = ''

  // DLT wallet flow
  let dltAddress = ''
  let dltSignature = ''
  let dltPubKey = ''
  let dltChallenge = ''
  let dltNonce = ''
  let dltStep = 1   // 1=enter address, 2=sign & paste
  let dltLoading = false
  let dltError = ''

  async function connectMetaMask() {
    mmError = ''
    mmConnecting = true
    try {
      if (!window.ethereum) {
        mmError = 'No Ethereum wallet detected. Install MetaMask or use a browser with a built-in wallet (Brave, etc.).'
        return
      }
      const accounts = await window.ethereum.request({ method: 'eth_requestAccounts' })
      const address = accounts[0]
      const challengeRes = await api.challenge(address)
      const message = challengeRes.data.message
      const signature = await window.ethereum.request({ method: 'personal_sign', params: [message, address] })
      const verifyRes = await api.verify(message, signature)
      token.set(verifyRes.data.token)
      user.set({ eth_address: verifyRes.data.eth_address, user_id: verifyRes.data.user_id })
      addToast('Signed in successfully', 'success')
    } catch (e) {
      mmError = e.code === 4001 ? 'Signature rejected. Please approve the request in MetaMask.' : (e.message || 'Connection failed')
    } finally {
      mmConnecting = false
    }
  }

  async function getDLTChallenge() {
    dltError = ''
    const addr = dltAddress.trim().toLowerCase()
    if (!/^[0-9a-f]{40}$/.test(addr)) {
      dltError = 'Enter your 40-character hex DLT address (no prefix).'
      return
    }
    dltLoading = true
    try {
      const res = await api.dltChallenge(addr)
      dltChallenge = res.data.message
      dltNonce = res.data.nonce
      dltStep = 2
    } catch (e) {
      dltError = e.message || 'Failed to get challenge'
    } finally {
      dltLoading = false
    }
  }

  async function verifyDLT() {
    dltError = ''
    if (!dltSignature.trim()) { dltError = 'Paste the Signature line'; return }
    if (!dltPubKey.trim())    { dltError = 'Paste the PublicKey line'; return }
    dltLoading = true
    try {
      const res = await api.dltVerify(dltAddress.trim().toLowerCase(), dltNonce, dltSignature.trim(), dltPubKey.trim())
      token.set(res.data.token)
      user.set({ eth_address: res.data.eth_address, dlt_address: res.data.dlt_address, user_id: res.data.user_id })
      addToast('Signed in with DLT wallet', 'success')
    } catch (e) {
      dltError = e.message || 'Verification failed'
    } finally {
      dltLoading = false
    }
  }

  function resetDLT() { dltStep = 1; dltChallenge = ''; dltNonce = ''; dltSignature = ''; dltPubKey = ''; dltError = '' }

  function copy(text) {
    navigator.clipboard.writeText(text)
    addToast('Copied', 'success')
  }
</script>

<div class="page">
  <div class="card">
    <div class="logo">◈</div>
    <h1>Dilithium Exchange</h1>
    <p class="sub">Post-quantum cryptocurrency trading</p>

    <!-- Tab switcher -->
    <div class="tabs">
      <button class="tab" class:active={tab === 'dlt'} on:click={() => tab = 'dlt'}>
        ◈ DLT Wallet
      </button>
      <button class="tab" class:active={tab === 'metamask'} on:click={() => tab = 'metamask'}>
        Ξ MetaMask
      </button>
    </div>

    <!-- ── DLT Wallet Login ── -->
    {#if tab === 'dlt'}
      {#if dltStep === 1}
        <p class="tab-desc">Sign in using your Dilithium wallet and the <code>dilithium-cli</code>. No MetaMask needed.</p>

        <div class="field">
          <div class="flabel">Your DLT address</div>
          <input
            type="text"
            bind:value={dltAddress}
            placeholder="f21d6b988a1dfe7d519fddafbb1efea4bf234cb4"
            class="inp mono"
          />
        </div>

        {#if dltError}
          <div class="err">{dltError}</div>
        {/if}

        <button class="primary-btn" disabled={dltLoading} on:click={getDLTChallenge}>
          {#if dltLoading}<span class="spin"></span>{:else}Get Sign Challenge{/if}
        </button>

      {:else}
        <!-- Step 2: sign & paste -->
        <p class="tab-desc">Run this command in your terminal, then paste the output below.</p>

        <div class="cmd-block">
          <div class="flabel">Run in terminal</div>
          <div class="cmd-row">
            <code class="cmd">{`dilithium-cli sign-message --message "${dltChallenge}"`}</code>
            <button class="copy-btn" on:click={() => copy(`dilithium-cli sign-message --message "${dltChallenge}"`)}>Copy</button>
          </div>
        </div>

        <div class="field">
          <div class="flabel">Signature: line from output</div>
          <input type="text" bind:value={dltSignature} placeholder="3a9f2c…" class="inp mono" />
        </div>

        <div class="field">
          <div class="flabel">PublicKey: line from output</div>
          <input type="text" bind:value={dltPubKey} placeholder="8b4e1a…" class="inp mono" />
        </div>

        {#if dltError}
          <div class="err">{dltError}</div>
        {/if}

        <div class="btn-row">
          <button class="back-btn" on:click={resetDLT}>← Back</button>
          <button class="primary-btn" disabled={dltLoading} on:click={verifyDLT}>
            {#if dltLoading}<span class="spin"></span> Verifying…{:else}Sign In{/if}
          </button>
        </div>
      {/if}
    {/if}

    <!-- ── MetaMask Login ── -->
    {#if tab === 'metamask'}
      {#if hasMetaMask}
        <p class="tab-desc">Sign in with your Ethereum wallet using EIP-4361 (Sign-In With Ethereum).</p>
      {:else}
        <div class="install-box">
          <p>No Ethereum wallet detected in this browser.</p>
          <a href="https://metamask.io/download/" target="_blank" rel="noopener" class="install-link">
            Install MetaMask →
          </a>
          <p class="hint">Brave Browser has a built-in wallet. Coinbase Wallet extension also works.</p>
        </div>
      {/if}

      {#if mmError}
        <div class="err">{mmError}</div>
      {/if}

      <button class="primary-btn metamask-btn" disabled={mmConnecting} on:click={connectMetaMask}>
        {#if mmConnecting}
          <span class="spin"></span> Connecting…
        {:else}
          <svg class="mm" viewBox="0 0 35 33" xmlns="http://www.w3.org/2000/svg">
            <path d="M32.96 1L19.35 10.49L21.85 4.9L32.96 1Z" fill="#E17726"/>
            <path d="M2.05 1L15.53 10.59L13.15 4.9L2.05 1Z" fill="#E27625"/>
            <path d="M28.23 23.53L24.58 29.09L32.2 31.19L34.37 23.66L28.23 23.53Z" fill="#E27625"/>
            <path d="M0.64 23.66L2.8 31.19L10.4 29.09L6.77 23.53L0.64 23.66Z" fill="#E27625"/>
            <path d="M10.02 14.52L7.92 17.71L15.47 18.05L15.21 9.91L10.02 14.52Z" fill="#E27625"/>
            <path d="M24.98 14.52L19.72 9.8L19.53 18.05L27.08 17.71L24.98 14.52Z" fill="#E27625"/>
            <path d="M10.4 29.09L14.99 26.88L11.02 23.72L10.4 29.09Z" fill="#E27625"/>
            <path d="M20.01 26.88L24.58 29.09L23.98 23.72L20.01 26.88Z" fill="#E27625"/>
          </svg>
          Connect MetaMask
        {/if}
      </button>
    {/if}

    <p class="footer-note">Dilithium Exchange · CRYSTALS-Dilithium post-quantum security</p>
  </div>
</div>

<style>
  .page {
    min-height: 100vh;
    display: flex;
    align-items: center;
    justify-content: center;
    background: #0f1117;
    padding: 20px;
  }

  .card {
    background: #1a1c2e;
    border: 1px solid #232536;
    border-radius: 20px;
    padding: 44px 40px;
    width: 100%;
    max-width: 480px;
    text-align: center;
  }

  .logo {
    width: 72px; height: 72px;
    border-radius: 18px;
    background: linear-gradient(135deg, #6366f1, #8b5cf6);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    font-size: 36px;
    font-weight: 700;
    box-shadow: 0 8px 32px rgba(99,102,241,0.3);
    margin-bottom: 20px;
  }

  h1 { font-size: 26px; font-weight: 700; color: #e1e4ea; margin-bottom: 6px; }
  .sub { color: #6b7280; font-size: 14px; margin-bottom: 28px; }

  .tabs {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 6px;
    margin-bottom: 24px;
  }

  .tab {
    padding: 10px;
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

  .tab-desc {
    color: #9ca3af;
    font-size: 13px;
    margin-bottom: 20px;
    line-height: 1.6;
    text-align: left;
  }

  .tab-desc code {
    font-family: 'SF Mono','Fira Code',monospace;
    font-size: 12px;
    background: #161822;
    padding: 1px 5px;
    border-radius: 4px;
    color: #a78bfa;
  }

  .field {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin-bottom: 14px;
    text-align: left;
  }

  .flabel {
    font-size: 11px;
    font-weight: 600;
    color: #9ca3af;
    text-transform: uppercase;
    letter-spacing: 0.5px;
  }

  .inp {
    padding: 11px 14px;
    background: #161822;
    border: 1px solid #2d2f44;
    border-radius: 8px;
    color: #e1e4ea;
    font-size: 13px;
    outline: none;
    width: 100%;
    transition: border-color 0.15s;
  }
  .inp:focus { border-color: #6366f1; }
  .inp::placeholder { color: #4b5563; }
  .mono { font-family: 'SF Mono','Fira Code',monospace; }

  .cmd-block {
    margin-bottom: 16px;
    text-align: left;
  }

  .cmd-row {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    background: #0f1117;
    border: 1px solid #232536;
    border-radius: 8px;
    padding: 12px 14px;
    margin-top: 6px;
  }

  .cmd {
    flex: 1;
    font-family: 'SF Mono','Fira Code',monospace;
    font-size: 12px;
    color: #a78bfa;
    word-break: break-all;
    text-align: left;
    background: none;
  }

  .copy-btn {
    padding: 4px 10px;
    border-radius: 5px;
    border: 1px solid #2d2f44;
    background: #1e2030;
    color: #9ca3af;
    font-size: 11px;
    font-weight: 600;
    cursor: pointer;
    white-space: nowrap;
    flex-shrink: 0;
    transition: all 0.15s;
  }
  .copy-btn:hover { background: #252840; color: #e1e4ea; }

  .err {
    background: #2a1111;
    border: 1px solid #6b2d2d;
    color: #ef9a9a;
    padding: 10px 14px;
    border-radius: 8px;
    font-size: 13px;
    margin-bottom: 14px;
    text-align: left;
  }

  .btn-row { display: flex; gap: 8px; }

  .primary-btn {
    flex: 1;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    padding: 13px 24px;
    background: linear-gradient(135deg, #6366f1, #8b5cf6);
    color: #fff;
    border: none;
    border-radius: 10px;
    font-size: 15px;
    font-weight: 600;
    cursor: pointer;
    transition: all 0.2s;
    box-shadow: 0 2px 12px rgba(99,102,241,0.25);
    width: 100%;
  }
  .primary-btn:hover:not(:disabled) { box-shadow: 0 4px 24px rgba(99,102,241,0.5); transform: translateY(-1px); }
  .primary-btn:disabled { opacity: 0.6; cursor: not-allowed; transform: none; }

  .back-btn {
    padding: 13px 16px;
    border-radius: 10px;
    border: 1px solid #2d2f44;
    background: #1e2030;
    color: #9ca3af;
    font-size: 14px;
    font-weight: 600;
    cursor: pointer;
    transition: all 0.15s;
    white-space: nowrap;
  }
  .back-btn:hover { background: #252840; color: #e1e4ea; }

  .metamask-btn { margin-top: 8px; }
  .mm { width: 22px; height: 21px; }

  .install-box {
    background: #161822;
    border: 1px solid #232536;
    border-radius: 10px;
    padding: 18px;
    margin-bottom: 16px;
    text-align: left;
  }
  .install-box p { color: #9ca3af; font-size: 14px; margin-bottom: 10px; }

  .install-link {
    display: inline-block;
    padding: 8px 16px;
    border-radius: 6px;
    background: rgba(99,102,241,0.15);
    border: 1px solid #6366f1;
    color: #818cf8;
    font-size: 14px;
    font-weight: 600;
    text-decoration: none;
    margin-bottom: 10px;
    transition: all 0.15s;
  }
  .install-link:hover { background: rgba(99,102,241,0.25); }

  .hint { font-size: 12px; color: #4b5563; margin-bottom: 0 !important; }

  .spin {
    display: inline-block;
    width: 16px; height: 16px;
    border: 2px solid rgba(255,255,255,0.3);
    border-top-color: #fff;
    border-radius: 50%;
    animation: spin 0.7s linear infinite;
  }
  @keyframes spin { to { transform: rotate(360deg); } }

  .footer-note { color: #4b5563; font-size: 11px; margin-top: 20px; }
</style>
