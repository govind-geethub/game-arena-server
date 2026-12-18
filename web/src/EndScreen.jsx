export default function EndScreen({ scores, name, onOverview }) {
  const top = scores[0]
  const title = top ? (top.name === name ? 'You win!' : top.name + ' wins!') : 'Match over'

  return (
    <div className="card wide">
      <h2 className="winner">{title}</h2>

      {scores.map((s, i) => (
        <div key={s.name} className={'score-row r' + (i + 1) + (s.name === name ? ' me' : '')}>
          <span className="rank">{i + 1}</span>
          <span className="name">
            {s.name}
            {s.name === name ? ' (you)' : ''}
          </span>
          <span className="pts">{s.score.toFixed(2)}</span>
        </div>
      ))}

      <div className="stack" style={{ marginTop: 14 }}>
        <button className="btn block" onClick={onOverview}>
          Leaderboard and stats
        </button>
        <button className="btn primary block" onClick={() => window.location.reload()}>
          Back to start
        </button>
      </div>
      <p className="muted small">Stats are saved a moment after the match ends. Press Refresh if yours look old.</p>
    </div>
  )
}