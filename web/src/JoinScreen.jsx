import { useState } from 'react'

export default function JoinScreen({ error, onCreate, onJoin, onOverview }) {
  const [name, setName] = useState('')
  const [code, setCode] = useState('')

  return (
    <div className="card">
      <div className="stack">
        <input
          className="input"
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="Your name"
          maxLength={16}
        />

        <button className="btn primary block" onClick={() => onCreate(name)}>
          Create party
        </button>

        <div className="divider">or join one</div>

        <input
          className="input code"
          value={code}
          onChange={(e) => setCode(e.target.value.toUpperCase())}
          placeholder="PARTY CODE"
          maxLength={6}
        />

        <button className="btn block" onClick={() => onJoin(name, code)}>
          Join party
        </button>
      </div>

      <p className="error">{error}</p>

      <button className="btn block" onClick={onOverview}>
        Leaderboard and stats
      </button>
    </div>
  )
}