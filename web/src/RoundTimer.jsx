import { useState, useEffect } from 'react'

export default function RoundTimer({ roundMs, resetKey }) {
  const [pct, setPct] = useState(100)

  useEffect(() => {
    const start = Date.now()
    const id = setInterval(() => {
      const left = Math.max(0, roundMs - (Date.now() - start))
      setPct((left / roundMs) * 100)
    }, 50)
    return () => clearInterval(id)
  }, [roundMs, resetKey])

    return (
    <div className="timer-track">
      <div
        className="timer-fill"
        style={{ width: pct + '%', background: `hsl(${Math.round(pct * 1.2)}, 75%, 55%)` }}
      />
    </div>
  )
}