import { useState, useRef} from 'react'

const NAME_RE = /^[A-Za-z0-9_]{1,16}$/

export default function App() {
  const [name, setName] = useState('')
  const [log, setLog] = useState([])
  const wsRef = useRef(null)

  function addLog(text) {
    setLog((old) => [text, ...old].slice(0, 20))
  }

  function connect(code) {
    const proto = location.protocol === 'https:' ? 'wss' : 'ws'
    const url = `${proto}://${location.host}/ws?code=${code}&name=${encodeURIComponent(name)}`
    const ws = new WebSocket(url)
    ws.onmessage = (e) => addLog(e.data)
    ws.onclose = () => addLog('(disconnected)')
    wsRef.current = ws
  }

  async function createParty() {
    if (!NAME_RE.test(name)) {
      addLog('name must be 1-16 letters, digits or underscores')
      return
    }

    const res = await fetch('/create', {method: 'POST'})
    if (!res.ok) {
      addLog('create failed: ' + (await res.text()))
      return
    }

    const data = await res.json()
    addLog('party created: ' + data.code)
    connect(data.code)
  }

  return (
    <div style = {{padding: 16, fontfamily: 'system-ui, sans-serif', textAlign: 'left'}}>
      <h1>Arena</h1>
      <input
        value={name}
        onChange={(e) => setName(e.target.value)}
        placeholder="Your Name"
        maxLength={16}
        />
        <button onClick={createParty}>Create Party</button>
        <pre>{log.join('\n\n')}</pre>
    </div>
  )
}