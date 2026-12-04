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
    <div style={{ height: 8, background: '#0e1320', borderRadius: 4, overflow: 'hidden', margin: '6px 0 12px' }}>
      <div
        style={{
          height: '100%',
          width: pct + '%',
          background: `hsl(${Math.round(pct * 1.2)}, 70%, 55%)`,
        }}
      />
    </div>
  )
}