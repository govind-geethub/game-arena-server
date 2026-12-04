import RoundTimer from './RoundTimer'

const MAX_CHARGE = 3

// the one line of text under the panel, worked out from the newest round message
function noticeText(m) {
  let msg = ''
  if (m.notice) msg = m.notice
  else if (m.died) msg = 'You were shot (from the ' + (m.shotFrom || []).join(' and ') + ') and respawned.'
  else if ((m.shots || []).some((s) => s.hit)) msg = 'Hit!'
  else if ((m.shots || []).length > 0) msg = 'Missed.'
  else if (m.didScan) {
    const n = (m.scan || []).length
    msg = n === 0 ? 'Scan: nobody next to you.' : 'Scan: ' + n + ' next to you.'
  }
  if (m.surge) msg = (msg ? msg + ' ' : '') + 'Energy surge nearby!'
  return msg
}

function AlertTile({ label, n }) {
  const hot = n > 0
  return (
    <div
      style={{
        background: hot ? '#3a1f26' : '#0e1320',
        color: hot ? '#ff5c6c' : '#8b93a8',
        borderRadius: 8,
        padding: '8px 4px',
        textAlign: 'center',
        fontSize: '0.75rem',
        transition: 'background 0.4s, color 0.4s',
      }}
    >
      <b style={{ display: 'block', fontSize: '1.3rem', color: hot ? '#ff5c6c' : '#e6e9f2' }}>{n}</b>
      {label}
    </div>
  )
}

export default function SidePanel({ round, match }) {
  if (!round) return null
  const ready = round.charge >= MAX_CHARGE

  return (
    <div
      style={{
        background: '#161d2f',
        color: '#e6e9f2',
        borderRadius: 12,
        padding: 16,
        flex: '1 1 260px',
        minWidth: 240,
        maxWidth: 340,
      }}
    >
      <div>
        Round {round.round} / {match.rounds}
      </div>
      <RoundTimer roundMs={match.roundMs} resetKey={round.round} />

      <div style={{ marginBottom: 12 }}>
        Score: <b>{round.score.toFixed(2)}</b>
      </div>

      <div style={{ fontSize: '0.8rem', color: ready ? '#ffb84d' : '#8b93a8' }}>
        Double attack charge{ready ? ' - READY' : ''}
      </div>
      <div style={{ display: 'flex', gap: 6, margin: '6px 0 12px' }}>
        {Array.from({ length: MAX_CHARGE }, (_, i) => (
          <div
            key={i}
            style={{
              width: 26,
              height: 10,
              borderRadius: 5,
              background: i < round.charge ? '#ffb84d' : '#0e1320',
              transition: 'background 0.3s',
            }}
          />
        ))}
      </div>

      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(4, 1fr)', gap: 6, marginBottom: 12 }}>
        <AlertTile label="Front" n={round.front} />
        <AlertTile label="Behind" n={round.back} />
        <AlertTile label="Sides" n={round.sides} />
        <AlertTile label="2 away" n={round.near} />
      </div>

      <div style={{ color: '#ffb84d', minHeight: '1.3em', fontWeight: 600 }}>{noticeText(round)}</div>
    </div>
  )
}