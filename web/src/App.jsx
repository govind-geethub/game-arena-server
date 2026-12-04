import { useArena } from './useArena'
import JoinScreen from './JoinScreen'
import LobbyScreen from './LobbyScreen'
import Board from './Board'
import SidePanel from './SidePanel'
import EndScreen from './EndScreen'
import Controls from './Controls'

export default function App() {
  const arena = useArena()
  const inGame = arena.screen === 'game' && arena.match

  return (
    <div className="app">
      <h1 className={'logo' + (inGame ? ' small' : '')}>Arena</h1>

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

      {inGame && (
        <div className="game">
          <Board
            gridSize={arena.match.gridSize}
            round={arena.lastRound}
            prevPos={arena.prevPos}
          />
          <div className="side">
            <SidePanel round={arena.lastRound} match={arena.match} />
            <Controls
              round={arena.lastRound}
              match={arena.match}
              onAction={arena.sendAction}
            />
          </div>
        </div>
      )}

      {arena.screen === 'end' && <EndScreen scores={arena.scores} name={arena.name} />}
    </div>
  )
}