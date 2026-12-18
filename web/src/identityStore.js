// Everything this browser remembers about who it is, kept in localStorage.
// localStorage survives closing the tab and the browser; sessionStorage does not.
const IDENT_KEY = 'arena.identities'
const LAST_UID_KEY = 'arena.lastUid'

// one entry per name. The "n_" prefix means odd names like __proto__ are just ordinary keys.
const keyFor = (name) => 'n_' + name.toLowerCase()

function loadAll() {
  try {
    const all = JSON.parse(localStorage.getItem(IDENT_KEY))
    return all && typeof all === 'object' ? all : {}
  } catch {
    return {} // nothing stored yet, or unreadable: start empty
  }
}

// what we know about this name: { token, uid } or null
export function recallIdentity(name) {
  return loadAll()[keyFor(name)] || null
}

// save the token (and the uid, when the server sent one) under this name
export function rememberIdentity(name, info) {
  try {
    const all = loadAll()
    const merged = { ...all[keyFor(name)], token: info.token }
    if (info.uid) merged.uid = info.uid // never overwrite a known uid with "" (Redis was down)
    all[keyFor(name)] = merged
    localStorage.setItem(IDENT_KEY, JSON.stringify(all))
    if (info.uid) localStorage.setItem(LAST_UID_KEY, info.uid)
  } catch {
    // storage can be blocked (private window): the game still works, it just forgets you
  }
}

// the UID of the last player on this browser, used to pre-fill the overview
export function recallLastUid() {
  try {
    return localStorage.getItem(LAST_UID_KEY) || ''
  } catch {
    return ''
  }
}