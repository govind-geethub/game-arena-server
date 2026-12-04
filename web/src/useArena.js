import { useState, useRef } from 'react'

const NAME_RE = /^[A-Za-z0-9_]{1,16}$/

export function useArena() {
  const [screen, setScreen] = useState('join') // join | lobby | game | end
  const [name, setName] = useState('')
  const [code, setCode] = useState('')
  const [players, setPlayers] = useState([])
  const [isHost, setIsHost] = useState(false)
  const [error, setError] = useState('')
  const [match, setMatch] = useState(null) // the "start" message
  const [lastRound, setLastRound] = useState(null) // the newest "round" message
  const [scores, setScores] = useState([]) // final scores from "end"
  const [prevPos, setPrevPos] = useState(null) // where you stood the round before 

  const wsRef = useRef(null)
  const tokenRef = useRef('') // host token, only the host has one
  const endedRef = useRef(false)
  const lastRef = useRef(null)  // newest round msg, kept to find prev pos.

  function handle(m) {
    switch (m.type) {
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
        setPrevPos(old ? {x: old.x, y: old.y} : null)
        lastRef.current = m
        setLastRound(m)
        break
      }
      case 'end':
        endedRef.current = true
        setScores(m.scores || [])
        setScreen('end')
        break
      case 'error':
        setError(m.message)
        break
    }
  }

  function connect(codeToJoin, nameToUse) {
    setError('')
    setName(nameToUse)
    endedRef.current = false

    const proto = location.protocol === 'https:' ? 'wss' : 'ws'
    const url =
      `${proto}://${location.host}/ws?code=${encodeURIComponent(codeToJoin)}` +
      `&name=${encodeURIComponent(nameToUse)}`
    const ws = new WebSocket(url)
    wsRef.current = ws

    ws.onmessage = (e) => {
      let m
      try {
        m = JSON.parse(e.data)
      } catch {
        return
      }
      handle(m)
    }
    ws.onclose = () => {
      if (!endedRef.current) {
        setError((prev) => prev || 'Disconnected from the server.')
      }
    }
  }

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
      tokenRef.current = data.token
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
    tokenRef.current = ''
    setIsHost(false)
    connect(c, n)
  }

  async function startMatch() {
    setError('')
    try {
      const res = await fetch('/start?code=' + encodeURIComponent(code), {
        method: 'POST',
        headers: { 'X-Host-Token': tokenRef.current },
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

  return {
    screen, name, code, players, isHost, error, match, lastRound, prevPos, scores,
    createParty, joinParty, startMatch, sendAction,
  }
}