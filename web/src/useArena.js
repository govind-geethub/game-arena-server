import { useState, useRef, useEffect } from 'react'
import { recallIdentity, rememberIdentity } from './identityStore'

const NAME_RE = /^[A-Za-z0-9_]{1,16}$/
const SESSION_KEY = 'arena.session'
// where the God's eye page lives: the Go server (port 8080) while developing
const GOD_ORIGIN = import.meta.env.DEV ? 'http://localhost:8080' : ''

// the session is only "where was I": party code, name. It is per tab, so a refresh rejoins.
function loadSession() {
  try {
    return JSON.parse(sessionStorage.getItem(SESSION_KEY))
  } catch {
    return null
  }
}

function saveSession(s) {
  try {
    sessionStorage.setItem(SESSION_KEY, JSON.stringify(s))
  } catch {
    // storage may be blocked; the game still works, only rejoin-after-refresh is lost
  }
}

function clearSession() {
  try {
    sessionStorage.removeItem(SESSION_KEY)
  } catch {
    // nothing to clear
  }
}

export function useArena() {
  const [screen, setScreen] = useState('join') // join | lobby | game | end
  const [name, setName] = useState('')
  const [uid, setUid] = useState('') // your public UID, sent by the server in "welcome"
  const [code, setCode] = useState('')
  const [players, setPlayers] = useState([])
  const [isHost, setIsHost] = useState(false)
  const [error, setError] = useState('')
  const [match, setMatch] = useState(null) // the "start" message
  const [lastRound, setLastRound] = useState(null) // the newest "round" message
  const [prevPos, setPrevPos] = useState(null) // where you stood the round before
  const [scores, setScores] = useState([]) // final scores from "end"

  const wsRef = useRef(null)
  const sessionRef = useRef(null) // what we keep in sessionStorage
  const hostTokenRef = useRef('') // host token, only the host has one
  const playerTokenRef = useRef('') // this player's own token
  const endedRef = useRef(false)
  const lastRef = useRef(null) // newest round message, kept to find the previous position

  function updateSession(changes) {
    sessionRef.current = { ...sessionRef.current, ...changes }
    saveSession(sessionRef.current)
  }

  function handle(m) {
    switch (m.type) {
      case 'welcome':
        playerTokenRef.current = m.token
        setName(m.name)
        setUid(m.uid || '')
        updateSession({ token: m.token, name: m.name })
        // remember this identity in the browser for good (one entry per name)
        rememberIdentity(m.name, { token: m.token, uid: m.uid || '' })
        break
      case 'lobby':
        setCode(m.code)
        setPlayers(m.players || [])
        setScreen((s) => (s === 'game' || s === 'end' ? s : 'lobby'))
        break
      case 'start':
        setMatch(m)
        lastRef.current = null
        setPrevPos(null)
        setLastRound(null)
        setScreen('game')
        break
      case 'round': {
        const old = lastRef.current
        setPrevPos(old ? { x: old.x, y: old.y } : null)
        lastRef.current = m
        setLastRound(m)
        break
      }
      case 'end':
        endedRef.current = true
        clearSession()
        setScores(m.scores || [])
        setScreen('end')
        break
      case 'error':
        clearSession() // the server refused us, so the saved session is no good
        setError(m.message) // the identity in localStorage is NOT touched by a refusal
        break
    }
  }

  // tokenHint: a token from this tab's session, used only if localStorage has none for this name
  function connect(codeToJoin, nameToUse, tokenHint = '') {
    setError('')
    setName(nameToUse)
    endedRef.current = false

    // a token this browser already holds for this name wins: that is how you stay yourself
    // across tabs and days. "a || b" gives a when it is non-empty, otherwise b.
    const saved = recallIdentity(nameToUse)
    playerTokenRef.current = (saved && saved.token) || tokenHint

    updateSession({
      code: codeToJoin,
      name: nameToUse,
      token: playerTokenRef.current,
      hostToken: hostTokenRef.current,
    })

    const proto = location.protocol === 'https:' ? 'wss' : 'ws'
    const url =
      `${proto}://${location.host}/ws?code=${encodeURIComponent(codeToJoin)}` +
      `&name=${encodeURIComponent(nameToUse)}`
    const ws = new WebSocket(url)
    wsRef.current = ws

    // the player token goes in the first message, never in the URL
    ws.onopen = () => ws.send(JSON.stringify({ token: playerTokenRef.current }))

    ws.onmessage = (e) => {
      if (wsRef.current !== ws) return // an old socket we already replaced
      let m
      try {
        m = JSON.parse(e.data)
      } catch {
        return
      }
      handle(m)
    }

    ws.onclose = () => {
      if (wsRef.current !== ws || endedRef.current) return
      setError((prev) => prev || 'Disconnected from the server. Refresh the page to come back.')
    }
  }

  // on page load: if this tab has a saved session, rejoin it
  useEffect(() => {
    const s = loadSession()
    if (s && s.code) {
      hostTokenRef.current = s.hostToken || ''
      setIsHost(Boolean(s.hostToken))
      connect(s.code, s.name || '', s.token || '')
    }
    return () => {
      const ws = wsRef.current
      wsRef.current = null
      if (ws) ws.close()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  async function createParty(nameInput) {
    const n = nameInput.trim()
    if (!NAME_RE.test(n)) {
      setError('Name must be 1-16 letters, digits or underscores.')
      return
    }
    try {
      const res = await fetch('/create', { method: 'POST' })
      if (!res.ok) throw new Error((await res.text()).trim())
      const data = await res.json()
      hostTokenRef.current = data.token
      setIsHost(true)
      connect(data.code, n)
    } catch (err) {
      setError(err.message || 'Could not create a party.')
    }
  }

  function joinParty(nameInput, codeInput) {
    const n = nameInput.trim()
    const c = codeInput.trim().toUpperCase()
    if (!NAME_RE.test(n)) {
      setError('Name must be 1-16 letters, digits or underscores.')
      return
    }
    if (c.length !== 6) {
      setError('Enter the 6-character party code.')
      return
    }
    hostTokenRef.current = ''
    setIsHost(false)
    connect(c, n)
  }

  async function startMatch() {
    setError('')
    try {
      const res = await fetch('/start?code=' + encodeURIComponent(code), {
        method: 'POST',
        headers: { 'X-Host-Token': hostTokenRef.current },
      })
      if (!res.ok) setError((await res.text()).trim())
    } catch {
      setError('Could not reach the server.')
    }
  }

  function sendAction(obj) {
    const ws = wsRef.current
    if (ws && ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify(obj))
  }

  // host only: the read-only full view opens in a new tab
  function openGodsEye() {
    if (!hostTokenRef.current || !code) return
    window.open(GOD_ORIGIN + '/godseye.html#' + code + '.' + hostTokenRef.current, '_blank')
  }

  return {
    screen, name, uid, code, players, isHost, error, match, lastRound, prevPos, scores,
    createParty, joinParty, startMatch, sendAction, openGodsEye,
  }
}