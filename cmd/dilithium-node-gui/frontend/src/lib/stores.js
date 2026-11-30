import { writable } from 'svelte/store'

export const currentView = writable('overview')
export const nodeConnected = writable(false)
export const toast = writable({ message: '', type: 'info', visible: false })

export function showToast(message, type = 'info', duration = 4000) {
  toast.set({ message, type, visible: true })
  setTimeout(() => toast.update(t => ({ ...t, visible: false })), duration)
}
