export function formatDLT(baseUnits, decimals = 4) {
  if (baseUnits == null) return '0'
  return (Number(baseUnits) / 1e8).toFixed(decimals)
}

export function formatPrice(baseUnits, pair, decimals = 8) {
  if (baseUnits == null || baseUnits === 0) return '0.' + '0'.repeat(decimals)
  const divisor = pair === 'DLT-ETH' ? 1e10 : 1e8
  return (Number(baseUnits) / divisor).toFixed(decimals)
}

export function formatETH(wei, decimals = 6) {
  if (!wei) return '0'
  return (Number(wei) / 1e18).toFixed(decimals)
}

export function formatBTC(satoshis, decimals = 6) {
  if (!satoshis) return '0'
  return (Number(satoshis) / 1e8).toFixed(decimals)
}

export function formatVolume(baseUnits) {
  if (!baseUnits) return '0 DLT'
  const dlt = Number(baseUnits) / 1e8
  if (dlt >= 1e6) return (dlt / 1e6).toFixed(2) + 'M DLT'
  if (dlt >= 1e3) return (dlt / 1e3).toFixed(2) + 'K DLT'
  return dlt.toFixed(2) + ' DLT'
}

export function formatTime(ts) {
  if (!ts) return ''
  return new Date(ts * 1000).toLocaleTimeString('en-US', {
    hour12: false, hour: '2-digit', minute: '2-digit', second: '2-digit'
  })
}

export function formatDate(ts) {
  if (!ts) return ''
  return new Date(ts * 1000).toLocaleString('en-US', {
    month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit'
  })
}

export function shortAddr(addr) {
  if (!addr || addr.length < 10) return addr || ''
  return addr.slice(0, 6) + '…' + addr.slice(-4)
}

export function quoteSymbol(pair) {
  return pair === 'DLT-ETH' ? 'ETH' : 'BTC'
}

export function priceDivisor(pair) {
  return pair === 'DLT-ETH' ? 1e10 : 1e8
}
