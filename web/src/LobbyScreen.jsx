export default function LobbyScreen({ code, players, name, isHost, error, onStart }) {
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

      {isHost ? (
        <button className="btn primary block" onClick={onStart}>
          Start match
        </button>
      ) : (
        <p className="muted">Waiting for the host to start the match...</p>
      )}

      <p className="error">{error}</p>
    </div>
  )
}