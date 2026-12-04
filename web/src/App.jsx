import { useArena } from './useArena'
import JoinScreen from './JoinScreen'
import LobbyScreen from './LobbyScreen'
import Board from './Board'
import SidePanel from './SidePanel'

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

      {arena.screen === 'game' && arena.match && (
        <div style={{ display: 'flex', gap: 16, flexWrap: 'wrap'}}>
          <Board
            gridSize={arena.match.gridSize}
            round={arena.lastRound}
            prevPos={arena.prevPos}
          />
          <SidePanel round={arena.lastRound} match={arena.match} />
        </div>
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