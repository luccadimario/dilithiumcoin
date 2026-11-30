const BASE = '/api'

function getToken() {
  return localStorage.getItem('dex_token')
}

async function req(method, path, body) {
  const token = getToken()
  const headers = { 'Content-Type': 'application/json' }
  if (token) headers['Authorization'] = `Bearer ${token}`

  const res = await fetch(BASE + path, {
    method,
    headers,
    body: body !== undefined ? JSON.stringify(body) : undefined
  })

  const data = await res.json().catch(() => ({}))

  if (!res.ok) {
    if (res.status === 401) {
      localStorage.removeItem('dex_token')
      localStorage.removeItem('dex_user')
      window.location.reload()
    }
    throw new Error(data.error || `Request failed (${res.status})`)
  }

  return data
}

export const api = {
  // Auth — MetaMask / SIWE
  challenge: (address) => req('POST', '/auth/challenge', { address }),
  verify: (message, signature) => req('POST', '/auth/verify', { message, signature }),

  // Auth — DLT wallet (no MetaMask needed)
  dltChallenge: (dlt_address) => req('POST', '/auth/dlt-challenge', { dlt_address }),
  dltVerify: (dlt_address, nonce, signature, public_key) =>
    req('POST', '/auth/dlt-verify', { dlt_address, nonce, signature, public_key }),

  linkDLT: (dlt_address, signature, public_key) =>
    req('POST', '/auth/link-dlt', { dlt_address, signature, public_key }),

  // Account
  account: () => req('GET', '/account'),

  // Deposits
  depositETH: () => req('GET', '/deposit/eth'),
  depositBTC: () => req('GET', '/deposit/btc'),
  depositDLT: () => req('GET', '/deposit/dlt'),

  // Public market data
  orderbook: (pair = 'DLT-ETH') => req('GET', `/orderbook?pair=${pair}`),
  trades: (pair = 'DLT-ETH', limit = 30) => req('GET', `/trades?pair=${pair}&limit=${limit}`),
  ticker: (pair = 'DLT-ETH') => req('GET', `/ticker?pair=${pair}`),

  // Orders
  placeOrder: (order) => req('POST', '/order', order),
  cancelOrder: (id) => req('DELETE', `/order/${id}`),
  myOrders: () => req('GET', '/orders'),

  // Withdrawals
  withdraw: (currency, amount, destination) =>
    req('POST', '/withdraw', { currency, amount, destination }),

  // Health
  health: () => req('GET', '/health')
}
