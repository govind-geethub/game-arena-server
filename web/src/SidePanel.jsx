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
    const seen = m.scan || []
    const next = seen.filter((e) => Math.max(Math.abs(e.dx), Math.abs(e.dy)) === 1).length
    msg =
      seen.length === 0
        ? 'Scan: nobody within 2 cells.'
        : 'Scan: ' + next + ' next to you, ' + (seen.length - next) + ' two away.'
  }
  if (m.surge) msg = (msg ? msg + ' ' : '') + 'Energy surge nearby!'
  return msg
}

function AlertTile({ label, n }) {
  return (
    <div className={'tile' + (n > 0 ? ' hot' : '')}>
      <b>{n}</b>
      {label}
    </div>
  )
}

export default function SidePanel({ round, match }) {
  if (!round) return null
  const ready = round.charge >= MAX_CHARGE

  return (
    <div className="panel">
      <div className="round-text">
        Round {round.round} <span className="muted">/ {match.rounds}</span>
      </div>
      <RoundTimer roundMs={match.roundMs} resetKey={round.round} />

      <div className="score">
        Score <b>{round.score.toFixed(2)}</b>
      </div>

      <div className={'charge-label' + (ready ? ' ready' : '')}>
        Double attack charge{ready ? ' - READY' : ''}
      </div>
      <div className="pips">
        {Array.from({ length: MAX_CHARGE }, (_, i) => (
          <div key={i} className={'pip' + (i < round.charge ? ' on' : '')} />
        ))}
      </div>

      <div className="alerts">
        <AlertTile label="Front" n={round.front} />
        <AlertTile label="Behind" n={round.back} />
        <AlertTile label="Sides" n={round.sides} />
        <AlertTile label="2 away" n={round.near} />
      </div>

      <div className="notice">{noticeText(round)}</div>
    </div>
  )
}