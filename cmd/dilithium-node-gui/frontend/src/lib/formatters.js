export function formatDLT(s) {
  if (!s) return '0.00'
  const parts = s.split('.')
  if (parts.length === 1) return s + '.00'
  let d = parts[1].replace(/0+$/, '')
  if (d.length < 2) d = d.padEnd(2, '0')
  return parts[0] + '.' + d
}

export function truncateHash(h, n = 8) {
  if (!h || h.length <= n * 2) return h
  return h.slice(0, n) + '...' + h.slice(-n)
}

export function formatTimestamp(ts) {
  if (!ts) return ''
  return new Date(ts * 1000).toLocaleString()
}

export function timeAgo(ts) {
  if (!ts) return ''
  const diff = Math.floor(Date.now() / 1000) - ts
  if (diff < 60) return diff + 's ago'
  if (diff < 3600) return Math.floor(diff / 60) + 'm ago'
  if (diff < 86400) return Math.floor(diff / 3600) + 'h ago'
  return Math.floor(diff / 86400) + 'd ago'
}

export function formatHashRate(hr) {
  if (hr >= 1e12) return (hr / 1e12).toFixed(2) + ' TH/s'
  if (hr >= 1e9) return (hr / 1e9).toFixed(2) + ' GH/s'
  if (hr >= 1e6) return (hr / 1e6).toFixed(2) + ' MH/s'
  if (hr >= 1e3) return (hr / 1e3).toFixed(2) + ' KH/s'
  return hr.toFixed(0) + ' H/s'
}
