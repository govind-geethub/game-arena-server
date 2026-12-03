import { useArena } from './useArena'
import JoinScreen from './JoinScreen'
import LobbyScreen from './LobbyScreen'

export default function App() {
  const arena = useArena()

  return (
    <div style={{ padding: 16, fontFamily: 'system-ui, sans-serif', textAlign: 'left' }}>
      {arena.screen === 'join' && (
        <JoinScreen
          error={arena.error}
          onCreate={arena.createParty}
          onJoin={arena.joinParty}
        />
      )}

      {arena.screen === 'lobby' && (
        <LobbyScreen
          code={arena.code}
          players={arena.players}
          name={arena.name}
          isHost={arena.isHost}
          error={arena.error}
          onStart={arena.startMatch}
        />
      )}

      {arena.screen === 'game' && (
        <p>Game screen comes in R3. Round: {arena.lastRound ? arena.lastRound.round : '-'}</p>
      )}

      {arena.screen === 'end' && (
        <div>
          <p>Match over. Final scores:</p>
          {arena.scores.map((s) => (
            <div key={s.name}>
              {s.name}: {s.score.toFixed(2)}
            </div>
          ))}
        </div>
      )}
    </div>
  )
}