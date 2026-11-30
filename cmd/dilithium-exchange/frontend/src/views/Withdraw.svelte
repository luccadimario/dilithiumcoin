<script>
  import { onMount } from 'svelte'
  import { api } from '../api.js'
  import { addToast } from '../stores.js'

  let currency = 'ETH'
  let amount   = ''
  let destination = ''
  let submitting = false
  let account = null
  let recentWithdrawals = []

  const fees = { ETH: 'gas only', BTC: '0.0001 BTC', DLT: '0.0001 DLT' }
  const minimums = { ETH: '0.001', BTC: '0.0001', DLT: '1.0' }
  const units = { ETH: 'ETH', BTC: 'BTC', DLT: 'DLT' }

  onMount(async () => {
    try {
      account = (await api.account()).data
    } catch (_) {}
  })

  function available() {
    if (!account?.balances) return '0'
    return account.balances[currency]?.available ?? '0'
  }

  function setMax() {
    amount = parseFloat(available()).toFixed(8)
  }

  async function submit() {
    const amt = parseFloat(amount)
    if (!amt || amt <= 0)      { addToast('Enter an amount',           'error'); return }
    if (!destination.trim())   { addToast('Enter a destination address','error'); return }
    if (amt < parseFloat(minimums[currency])) {
      addToast(`Minimum withdrawal is ${minimums[currency]} ${currency}`, 'error')
      return
    }

    submitting = true
    try {
      const r = await api.withdraw(currency, amt, destination.trim())
      addToast(`Withdrawal of ${amt} ${currency} queued (ID: ${r.data.withdrawal_id})`, 'success')
      amount = ''
      destination = ''
      account = (await api.account()).data
    } catch (e) {
      addToast(e.message || 'Withdrawal failed', 'error')
    } finally {
      submitting = false
    }
  }
</script>

<div class="page">
  <div class="header">
    <h2>Withdraw</h2>
    <p>Send funds from your exchange account to an external wallet.</p>
  </div>

  <div class="form-card">
    <!-- Currency selector -->
    <div class="field">
      <div class="flabel">Currency</div>
      <div class="cur-btns">
        {#each ['ETH','BTC','DLT'] as c}
          <button class="cur-btn" class:active={currency === c} on:click={() => currency = c}>{c}</button>
        {/each}
      </div>
    </div>

    <!-- Amount -->
    <div class="field">
      <div class="label-row">
        <div class="flabel">Amount</div>
        <span class="avail-hint">Available: <strong>{available()} {currency}</strong></span>
      </div>
      <div class="inp-wrap">
        <input type="number" bind:value={amount}
               placeholder="0.00000000" step="any" min="0" />
        <span class="unit">{currency}</span>
        <button class="max-btn" on:click={setMax}>MAX</button>
      </div>
      <div class="min-hint">Min withdrawal: {minimums[currency]} {currency}</div>
    </div>

    <!-- Destination -->
    <div class="field">
      <div class="flabel">Destination Address</div>
      <input class="addr-inp" type="text" bind:value={destination}
             placeholder={currency === 'ETH' ? '0x...' : currency === 'BTC' ? 'bc1...' : 'dlt1... or hex address'} />
    </div>

    <!-- Fee info -->
    <div class="fee-row">
      <span class="fee-l">Network fee</span>
      <span class="fee-v">{fees[currency]}</span>
    </div>

    <!-- Submit -->
    <button class="submit-btn" disabled={submitting} on:click={submit}>
      {#if submitting}
        <span class="spin"></span> Processing…
      {:else}
        Withdraw {currency}
      {/if}
    </button>

    <p class="note">
      Withdrawals are processed within a few minutes. You will receive the amount minus the network fee.
    </p>
  </div>

  <!-- Balance summary -->
  {#if account?.balances}
    <div class="balances">
      <div class="bal-head">Your Balances</div>
      <div class="bal-grid">
        {#each ['DLT','ETH','BTC'] as c}
          <div class="bal-card" class:cur-active={c === currency} on:click={() => currency = c} on:keypress={() => currency = c} role="button" tabindex="0">
            <div class="bal-sym">{c}</div>
            <div class="bal-avail">{account.balances[c]?.available ?? '0'}</div>
            {#if parseFloat(account.balances[c]?.locked ?? 0) > 0}
              <div class="bal-locked">Locked: {account.balances[c]?.locked}</div>
            {/if}
          </div>
        {/each}
      </div>
    </div>
  {/if}
</div>

<style>
  .page { padding: 32px; max-width: 540px; }

  .header { margin-bottom: 28px; }
  .header h2 { font-size: 22px; font-weight: 700; color: #e1e4ea; margin-bottom: 6px; }
  .header p  { color: #6b7280; font-size: 14px; }

  .form-card {
    background: #1a1c2e;
    border: 1px solid #232536;
    border-radius: 14px;
    padding: 28px;
    display: flex;
    flex-direction: column;
    gap: 20px;
    margin-bottom: 24px;
  }

  .field { display: flex; flex-direction: column; gap: 6px; }
  .flabel {
    font-size: 11px;
    font-weight: 600;
    color: #9ca3af;
    text-transform: uppercase;
    letter-spacing: 0.5px;
  }

  .label-row { display: flex; justify-content: space-between; align-items: baseline; }
  .avail-hint { font-size: 12px; color: #6b7280; }
  .avail-hint strong { color: #9ca3af; }

  .cur-btns { display: flex; gap: 8px; }
  .cur-btn {
    flex: 1;
    padding: 9px;
    border-radius: 8px;
    border: 1px solid #2d2f44;
    background: transparent;
    color: #9ca3af;
    font-size: 14px;
    font-weight: 600;
    cursor: pointer;
    transition: all 0.15s;
  }
  .cur-btn:hover  { background: #1e2030; color: #e1e4ea; }
  .cur-btn.active { background: #252840; border-color: #6366f1; color: #8b5cf6; }

  .inp-wrap {
    display: flex;
    align-items: center;
    background: #161822;
    border: 1px solid #2d2f44;
    border-radius: 8px;
    overflow: hidden;
    transition: border-color 0.15s;
  }
  .inp-wrap:focus-within { border-color: #6366f1; }

  .inp-wrap input {
    flex: 1;
    padding: 11px 12px;
    background: transparent;
    border: none;
    color: #e1e4ea;
    font-size: 14px;
    font-family: 'SF Mono','Fira Code',monospace;
    outline: none;
    min-width: 0;
  }
  .inp-wrap input::placeholder { color: #4b5563; }

  .unit {
    padding: 0 10px;
    font-size: 12px;
    color: #6b7280;
    font-family: 'SF Mono','Fira Code',monospace;
  }

  .max-btn {
    padding: 8px 12px;
    background: #1e2030;
    border: none;
    border-left: 1px solid #2d2f44;
    color: #8b5cf6;
    font-size: 12px;
    font-weight: 700;
    cursor: pointer;
    transition: background 0.15s;
  }
  .max-btn:hover { background: #252840; }

  .min-hint { font-size: 11px; color: #4b5563; }

  .addr-inp {
    padding: 11px 14px;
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
  .addr-inp:focus { border-color: #6366f1; }
  .addr-inp::placeholder { color: #4b5563; }

  .fee-row {
    display: flex;
    justify-content: space-between;
    padding: 10px 14px;
    background: #161822;
    border-radius: 8px;
    border: 1px solid #232536;
  }
  .fee-l { font-size: 13px; color: #6b7280; }
  .fee-v { font-size: 13px; color: #9ca3af; font-weight: 600; }

  .submit-btn {
    width: 100%;
    padding: 13px;
    border: none;
    border-radius: 8px;
    background: linear-gradient(135deg, #6366f1, #8b5cf6);
    color: #fff;
    font-size: 15px;
    font-weight: 700;
    cursor: pointer;
    transition: all 0.2s;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    box-shadow: 0 2px 12px rgba(99,102,241,0.25);
  }
  .submit-btn:hover:not(:disabled) { box-shadow: 0 4px 20px rgba(99,102,241,0.45); transform: translateY(-1px); }
  .submit-btn:disabled { opacity: 0.6; cursor: not-allowed; transform: none; }

  .spin {
    display: inline-block;
    width: 16px; height: 16px;
    border: 2px solid rgba(255,255,255,0.3);
    border-top-color: #fff;
    border-radius: 50%;
    animation: spin 0.7s linear infinite;
  }
  @keyframes spin { to { transform: rotate(360deg); } }

  .note { font-size: 12px; color: #4b5563; text-align: center; }

  /* Balances */
  .balances { }
  .bal-head {
    font-size: 12px;
    font-weight: 600;
    color: #6b7280;
    text-transform: uppercase;
    letter-spacing: 0.5px;
    margin-bottom: 12px;
  }
  .bal-grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 10px; }
  .bal-card {
    background: #1a1c2e;
    border: 1px solid #232536;
    border-radius: 10px;
    padding: 16px;
    cursor: pointer;
    transition: all 0.15s;
  }
  .bal-card:hover { border-color: #2d2f44; background: #1e2030; }
  .bal-card.cur-active { border-color: #6366f1; background: #1e1a38; }

  .bal-sym { font-size: 12px; color: #6b7280; font-weight: 600; margin-bottom: 4px; }
  .bal-avail { font-size: 15px; font-weight: 700; color: #e1e4ea; font-family: 'SF Mono','Fira Code',monospace; }
  .bal-locked { font-size: 11px; color: #4b5563; margin-top: 4px; font-family: 'SF Mono','Fira Code',monospace; }
</style>
