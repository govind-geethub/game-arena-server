import { useState } from 'react'

export default function JoinScreen({ error, onCreate, onJoin }) {
  const [name, setName] = useState('')
  const [code, setCode] = useState('')

  return (
    <div>
      <h1>Arena</h1>

      <div style={{ marginBottom: 8 }}>
        <input
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="Your name (letters, digits, _)"
          maxLength={16}
        />
      </div>

      <div style={{ marginBottom: 8 }}>
        <button onClick={() => onCreate(name)}>Create party</button>
        <span> or </span>
        <input
          value={code}
          onChange={(e) => setCode(e.target.value.toUpperCase())}
          placeholder="Party code"
          maxLength={6}
          style={{ width: 130 }}
        />
        <button onClick={() => onJoin(name, code)}>Join party</button>
      </div>

      <p style={{ color: 'crimson', minHeight: '1.2em' }}>{error}</p>
    </div>
  )
}