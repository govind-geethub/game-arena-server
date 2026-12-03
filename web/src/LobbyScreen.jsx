export default function LobbyScreen({ code, players, name, isHost, error, onStart }) {
  return (
    <div>
      <div>Party code</div>
      <div style={{ fontSize: '2rem', letterSpacing: '0.3em', fontWeight: 700 }}>
        {code}
      </div>
      <p style={{ fontSize: '0.85rem' }}>
        Share this code. Only players who enter it can join this party.
      </p>

      <div style={{ marginBottom: 12 }}>
        {players.map((p) => (
          <span
            key={p}
            style={{
              display: 'inline-block',
              border: '1px solid #888',
              borderRadius: 999,
              padding: '4px 12px',
              margin: '0 6px 6px 0',
            }}
          >
            {p === name ? p + ' (you)' : p}
          </span>
        ))}
      </div>

      {isHost ? (
        <button onClick={onStart}>Start match</button>
      ) : (
        <p>Waiting for the host to start the match...</p>
      )}

      <p style={{ color: 'crimson', minHeight: '1.2em' }}>{error}</p>
    </div>
  )
}