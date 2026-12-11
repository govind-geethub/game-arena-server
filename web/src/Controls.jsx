import { useState, useEffect } from 'react'

const MAX_CHARGE = 3

// on-screen pad: [direction, label]. The eye in the middle is scan.
const PAD = [
  ['Up-Left', '↖'], ['Up', '↑'], ['Up-Right', '↗'],
  ['Left', '←'], [null, '👁'], ['Right', '→'],
  ['Down-Left', '↙'], ['Down', '↓'], ['Down-Right', '↘'],
]

// physical numpad keys -> directions (e.code does not change with NumLock)
const NUMPAD = {
  Numpad7: 'Up-Left', Numpad8: 'Up', Numpad9: 'Up-Right',
  Numpad4: 'Left', Numpad6: 'Right',
  Numpad1: 'Down-Left', Numpad2: 'Down', Numpad3: 'Down-Right',
}

export default function Controls({ round, match, onAction }) {
  const [mode, setMode] = useState('move') // move | shoot | double
  const [firstDir, setFirstDir] = useState(null) // first direction of a double attack
  const [queued, setQueued] = useState('') // what you chose this round
  const [note, setNote] = useState('') // why a choice was refused

  const roundNo = round ? round.round : -1
  const canDouble = match.players > 2
  const charged = round ? round.charge >= MAX_CHARGE : false

  // a new round started: last round's choice no longer applies
  useEffect(() => {
    setQueued('')
    setNote('')
  }, [roundNo])

  function selectMode(next) {
    if (next === 'double') {
      if (!canDouble) {
        setNote('not enough players to activate this option')
        return
      }
      if (!charged) {
        setNote('double attack is not charged yet')
        return
      }
    }
    setMode(next)
    setFirstDir(null)
    setNote('')
  }

  function pressDir(dir) {
    setNote('')
    if (mode === 'double') {
      if (!firstDir) {
        setFirstDir(dir)
        setQueued('Double attack: ' + dir + ' + pick a second direction')
        return
      }
      if (dir === firstDir) {
        setNote('pick two different directions')
        return
      }
      onAction({ action: 'double', dir: firstDir, dir2: dir })
      setQueued('Double attack: ' + firstDir + ' + ' + dir)
      setFirstDir(null)
      setMode('move') // the charge is spent, so go back to Move
      return
    }
    onAction({ action: mode, dir })
    setQueued((mode === 'move' ? 'Move ' : 'Shoot ') + dir)
  }

  function doScan() {
    setFirstDir(null)
    setNote('')
    onAction({ action: 'skip' })
    setQueued('Scan')
  }

    // keyboard: numpad = directions, 5 / Space = scan, A / S / D = modes
    useEffect(() => {
    function onKey(e) {
      console.log('key pressed:', e.code, e.key) // temporary, delete once it works
      if (e.repeat || e.ctrlKey || e.altKey || e.metaKey) return
      const tag = e.target.tagName
      if (tag === 'INPUT' || tag === 'TEXTAREA') return

      const dir = NUMPAD[e.code]
      if (dir) {
        e.preventDefault()
        pressDir(dir)
        return
      }

      // the typed letter, only for single-character keys (not "Enter", "Shift", ...)
      const letter = e.key.length === 1 ? e.key.toLowerCase() : ''

      if (e.code === 'Numpad5' || e.code === 'Space') {
        e.preventDefault()
        doScan()
      } else if (e.code === 'KeyA' || letter === 'a') {
        e.preventDefault()
        selectMode('move')
      } else if (e.code === 'KeyS' || letter === 's') {
        e.preventDefault()
        selectMode('shoot')
      } else if (e.code === 'KeyD' || letter === 'd' || e.code === 'NumpadAdd') {
        e.preventDefault()
        selectMode('double')
      }
    }

    window.addEventListener('keydown', onKey, true)
    return () => window.removeEventListener('keydown', onKey, true)
  }, [mode, firstDir, round, match, onAction])

  return (
    <div className="panel">
      <div className="modes">
        <button
          className={'btn mode' + (mode === 'move' ? ' active' : '')}
          onClick={() => selectMode('move')}
        >
          Move (A)
        </button>
        <button
          className={'btn mode' + (mode === 'shoot' ? ' active' : '')}
          onClick={() => selectMode('shoot')}
        >
          Shoot (S)
        </button>
        <button
          className={
            'btn mode' + (mode === 'double' ? ' active' : '') + (!canDouble || !charged ? ' off' : '')
          }
          onClick={() => selectMode('double')}
        >
          Double (D)
        </button>
      </div>

      <div className="pad">
        {PAD.map(([dir, label]) => (
          <button
            key={label}
            className="btn pad-btn"
            title={dir || 'Scan'}
            onClick={dir ? () => pressDir(dir) : doScan}
          >
            {label}
          </button>
        ))}
      </div>

      <div className="queued">{queued ? 'Queued: ' + queued : ''}</div>
      <div className="note">{note}</div>

      <p className="muted small">
        Numpad 7 8 9 / 4 6 / 1 2 3 = directions, 5 or Space = scan, A / S / D = Move / Shoot /
        Double. No numpad? Use the pad and buttons with the mouse.
      </p>
    </div>
  )
}