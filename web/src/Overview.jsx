import { useState, useEffect } from 'react'
import { recallLastUid } from './identityStore'

const UID_RE = /^[A-Za-z0-9]{4}-[A-Za-z0-9]{4}$/

// fetch JSON from the server. A failure becomes a short message, not a crash.
async function getJSON(url) {
  let res
  try {
    res = await fetch(url)
  } catch {
    throw new Error('Could not reach the server.')
  }
  const body = await res.json().catch(() => ({})) // an unreadable body becomes {}
  if (!res.ok) throw new Error(body.error || 'Something went wrong (' + res.status + ').')
  return body
}

function Stat({ label, value, sub }) {
  return (
    <div className="stat">
      <b>{value}</b>
      <span>{label}</span>
      {sub && <small>{sub}</small>}
    </div>
  )
}

function StatsCard({ s }) {
  const winRate = s.matches > 0 ? Math.round((s.wins * 100) / s.matches) + '%' : '-'
  return (
    <div>
      <div className="player-head">
        <div className="player-name">{s.name}</div>
        <div className="muted small">UID {s.uid}</div>
      </div>
      <div className="stat-grid">
        <Stat label="Rating" value={s.rating} sub={s.rankAll ? 'Rank #' + s.rankAll : 'Unranked'} />
        <Stat
          label="This week"
          value={s.weekPoints.toFixed(2)}
          sub={s.weekRank ? 'Rank #' + s.weekRank : 'No points yet'}
        />
        <Stat label="Matches" value={s.matches} sub={s.wins + ' won (' + winRate + ')'} />
        <Stat label="Points" value={s.points.toFixed(2)} sub={'Best match ' + s.best.toFixed(2)} />
        <Stat label="Accuracy" value={s.accuracy.toFixed(1) + '%'} sub={s.hits + ' of ' + s.shots + ' shots'} />
        <Stat label="Kills / deaths" value={s.hits + ' / ' + s.deaths} sub={'K/D ' + s.kd.toFixed(2)} />
        <Stat label="Scans" value={s.scans} sub={s.scanFound + ' found someone'} />
        <Stat label="Double attacks" value={s.doubles} />
      </div>
    </div>
  )
}

export default function Overview({ onBack }) {
  const [period, setPeriod] = useState('all') // 'all' | 'week'
  const [reloadKey, setReloadKey] = useState(0) // the Refresh button bumps this to refetch

  // each result remembers which request it answers (key), so a slow old answer
  // can never be mistaken for the new one, and "loading" needs no extra state
  const [boardRes, setBoardRes] = useState({ key: '', data: null, error: '' })
  const [statsRes, setStatsRes] = useState({ key: '', data: null, error: '' })

  // useState(recallLastUid) passes the function itself: React calls it once, on first draw
  const [uidInput, setUidInput] = useState(recallLastUid)
  const [shownUid, setShownUid] = useState(recallLastUid)
  const [inputError, setInputError] = useState('')

  // the leaderboard: reload when the tab or the Refresh button changes
  useEffect(() => {
    let stale = false // set when a newer request has replaced this one
    const key = period + ':' + reloadKey
    getJSON('/leaderboard?period=' + period + '&limit=10')
      .then((data) => {
        if (!stale) setBoardRes({ key, data, error: '' })
      })
      .catch((err) => {
        if (!stale) setBoardRes({ key, data: null, error: err.message })
      })
    return () => {
      stale = true
    }
  }, [period, reloadKey])

  // one player's stats: reload when a different UID is chosen or on Refresh
  useEffect(() => {
    if (!shownUid) return
    let stale = false
    const key = shownUid + ':' + reloadKey
    getJSON('/player?uid=' + encodeURIComponent(shownUid))
      .then((data) => {
        if (!stale) setStatsRes({ key, data, error: '' })
      })
      .catch((err) => {
        if (!stale) setStatsRes({ key, data: null, error: err.message })
      })
    return () => {
      stale = true
    }
  }, [shownUid, reloadKey])

  const loadingBoard = boardRes.key !== period + ':' + reloadKey
  const loadingStats = shownUid !== '' && statsRes.key !== shownUid + ':' + reloadKey

  function lookUp(raw) {
    const u = raw.trim().toUpperCase()
    if (!UID_RE.test(u)) {
      setInputError('A UID looks like ABCD-2345.')
      return
    }
    setInputError('')
    setUidInput(u)
    setShownUid(u)
  }

  const entries = boardRes.data ? boardRes.data.entries : []
  const isAll = boardRes.data ? boardRes.data.period === 'all' : period === 'all'

  return (
    <div className="card overview">
      <div className="overview-top">
        <button className="btn" onClick={onBack}>
          Back
        </button>
        <button className="btn" onClick={() => setReloadKey((k) => k + 1)}>
          Refresh
        </button>
      </div>

      <h2 className="section-title">Leaderboard</h2>
      <div className="tabs">
        <button className={'tab' + (period === 'all' ? ' active' : '')} onClick={() => setPeriod('all')}>
          All-time
        </button>
        <button className={'tab' + (period === 'week' ? ' active' : '')} onClick={() => setPeriod('week')}>
          This week
        </button>
      </div>

      {loadingBoard && <p className="muted">Loading...</p>}
      {!loadingBoard && boardRes.error && <p className="error">{boardRes.error}</p>}
      {!loadingBoard && boardRes.data && entries.length === 0 && (
        <p className="muted">No matches recorded yet. Play one and come back.</p>
      )}

      {!loadingBoard && entries.length > 0 && (
        <div>
          <div className="lb-head">
            <span>#</span>
            <span>Player</span>
            <span className="lb-num">{isAll ? 'Rating' : 'Points'}</span>
            <span className="lb-num">Wins</span>
            <span className="lb-num lb-kills">Kills</span>
          </div>
          {entries.map((e) => (
            <button
              key={e.uid || e.rank}
              className={'lb-row r' + e.rank}
              onClick={() => lookUp(e.uid)}
              disabled={!e.uid}
            >
              <span className="lb-rank">{e.rank}</span>
              <span className="lb-name">
                {e.name}
                <small>{e.uid}</small>
              </span>
              <span className="lb-num">{isAll ? e.rating : e.score.toFixed(2)}</span>
              <span className="lb-num">{e.wins}</span>
              <span className="lb-num lb-kills">{e.hits}</span>
            </button>
          ))}
          {!isAll && boardRes.data && (
            <p className="muted small">Week {boardRes.data.week}. Weeks start every Monday (UTC).</p>
          )}
        </div>
      )}

      <h2 className="section-title">Player stats</h2>
      <div className="lookup">
        <input
          className="input code"
          value={uidInput}
          onChange={(e) => setUidInput(e.target.value.toUpperCase())}
          placeholder="ABCD-2345"
          maxLength={9}
        />
        <button className="btn primary" onClick={() => lookUp(uidInput)}>
          Look up
        </button>
      </div>
      <p className="error">{inputError}</p>

      {!shownUid && (
        <p className="muted">Play a match to get your UID, tap a leaderboard row, or look one up above.</p>
      )}
      {loadingStats && <p className="muted">Loading...</p>}
      {!loadingStats && statsRes.error && <p className="error">{statsRes.error}</p>}
      {!loadingStats && statsRes.data && <StatsCard s={statsRes.data} />}
    </div>
  )
}