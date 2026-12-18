import { useState } from 'react'
import { useArena } from './useArena'
import JoinScreen from './JoinScreen'
import LobbyScreen from './LobbyScreen'
import Board from './Board'
import SidePanel from './SidePanel'
import Controls from './Controls'
import EndScreen from './EndScreen'
import Overview from './Overview'

export default function App() {
  const arena = useArena()
  const [showOverview, setShowOverview] = useState(false)

  // the overview replaces whichever screen opened it (join or end)
  const page = showOverview ? 'overview' : arena.screen
  const inGame = page === 'game' && arena.match
  const openOverview = () => setShowOverview(true)

  return (
    <div className="app">
      <h1 className={'logo' + (inGame ? ' small' : '')}>Arena</h1>

      {page === 'join' && (
        <JoinScreen
          error={arena.error}
          onCreate={arena.createParty}
          onJoin={arena.joinParty}
          onOverview={openOverview}
        />
      )}

      {page === 'lobby' && (
        <LobbyScreen
          code={arena.code}
          players={arena.players}
          name={arena.name}
          uid={arena.uid}
          isHost={arena.isHost}
          error={arena.error}
          onStart={arena.startMatch}
          onGodsEye={arena.openGodsEye}
        />
      )}

      {inGame && (
        <>
          {arena.error && <p className="error">{arena.error}</p>}
          <div className="game">
            <Board
              gridSize={arena.match.gridSize}
              round={arena.lastRound}
              prevPos={arena.prevPos}
              scanRadius={arena.match.scanRadius || 2}
            />
            <div className="side">
              <SidePanel round={arena.lastRound} match={arena.match} />
              <Controls
                round={arena.lastRound}
                match={arena.match}
                onAction={arena.sendAction}
              />
              {arena.isHost && (
                <button className="btn block" onClick={arena.openGodsEye}>
                  God's eye (host view)
                </button>
              )}
            </div>
          </div>
        </>
      )}

      {page === 'end' && (
        <EndScreen scores={arena.scores} name={arena.name} onOverview={openOverview} />
      )}

      {page === 'overview' && <Overview onBack={() => setShowOverview(false)} />}
    </div>
  )
}