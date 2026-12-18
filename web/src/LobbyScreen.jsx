export default function LobbyScreen({ code, players, name, uid, isHost, error, onStart, onGodsEye }) {
  return (
    <div className="card">
      <div className="code-label">Party code</div>
      <div className="code-big">{code}</div>
      <p className="muted small">Share this code. Only players who enter it can join this party.</p>

      <div className="chips">
        {players.map((p) => (
          <span key={p} className={'chip' + (p === name ? ' me' : '')}>
            <span className="dot" />
            {p === name ? p + ' (you)' : p}
          </span>
        ))}
      </div>

      {uid && (
        <p className="muted small">
          Your UID: <b>{uid}</b>. Share it so others can look up your stats.
        </p>
      )}

      <div className="stack">
        {isHost ? (
          <>
            <button className="btn primary block" onClick={onStart}>
              Start match
            </button>
            <button className="btn block" onClick={onGodsEye}>
              Open God's eye (host view)
            </button>
          </>
        ) : (
          <p className="muted">Waiting for the host to start the match...</p>
        )}
      </div>

      <p className="error">{error}</p>
    </div>
  )
}