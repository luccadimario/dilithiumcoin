import { writable, derived } from 'svelte/store'

export const token = writable(localStorage.getItem('dex_token') || '')
export const user = writable(
  localStorage.getItem('dex_user') ? JSON.parse(localStorage.getItem('dex_user')) : null
)
export const currentPair = writable('DLT-ETH')
export const toasts = writable([])

token.subscribe(v => {
  if (v) localStorage.setItem('dex_token', v)
  else localStorage.removeItem('dex_token')
})

user.subscribe(v => {
  if (v) localStorage.setItem('dex_user', JSON.stringify(v))
  else localStorage.removeItem('dex_user')
})

export const isLoggedIn = derived(token, $t => !!$t)

let _toastId = 0
export function addToast(message, type = 'info', duration = 4500) {
  const id = ++_toastId
  toasts.update(t => [...t, { id, message, type }])
  setTimeout(() => toasts.update(t => t.filter(x => x.id !== id)), duration)
}

export function logout() {
  token.set('')
  user.set(null)
}
