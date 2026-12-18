// The session token lives in localStorage so a login survives reloads.
// Trade-off: any script running on the page can read it, so the app must not
// render untrusted HTML. Moving to an HttpOnly cookie is a later option.

const KEY = 'bc.session'

type Listener = () => void
const listeners = new Set<Listener>()

function emit() {
  listeners.forEach((l) => l())
}

// Another tab logging in or out changes the key; follow it here too.
function onStorage(e: StorageEvent) {
  if (e.key === KEY || e.key === null) emit()
}

export const session = {
  getToken(): string | null {
    return localStorage.getItem(KEY)
  },
  setToken(token: string) {
    localStorage.setItem(KEY, token)
    emit()
  },
  clear() {
    if (localStorage.getItem(KEY) === null) return
    localStorage.removeItem(KEY)
    emit()
  },
  subscribe(listener: Listener): () => void {
    if (listeners.size === 0) window.addEventListener('storage', onStorage)
    listeners.add(listener)
    return () => {
      listeners.delete(listener)
      if (listeners.size === 0) window.removeEventListener('storage', onStorage)
    }
  },
}
