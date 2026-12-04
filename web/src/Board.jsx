import { useRef, useEffect } from 'react'

const DIRS = {
  'Up': [0, -1], 'Down': [0, 1], 'Left': [-1, 0], 'Right': [1, 0],
  'Up-Left': [-1, -1], 'Up-Right': [1, -1], 'Down-Left': [-1, 1], 'Down-Right': [1, 1],
}

// palette as [red, green, blue]
const YELLOW = [255, 205, 70]
const AMBER = [255, 170, 60]
const RED = [255, 80, 90]
const GREEN = [61, 220, 151]
const CYAN = [90, 210, 230]

// blend two colours: t=0 gives a, t=1 gives b
const mix = (a, b, t) => a.map((v, i) => Math.round(v + (b[i] - v) * t))
const rgba = (c, alpha) => `rgba(${c[0]}, ${c[1]}, ${c[2]}, ${alpha})`
// move a value 12% of the way to its target each frame: a smooth fade
const approach = (cur, target) => cur + (target - cur) * 0.12

// soft round light: bright in the middle, fading to nothing at radius r
function glow(ctx, x, y, r, color, alpha) {
  const g = ctx.createRadialGradient(x, y, 0, x, y, r)
  g.addColorStop(0, rgba(color, alpha))
  g.addColorStop(1, rgba(color, 0))
  ctx.fillStyle = g
  ctx.fillRect(x - r, y - r, r * 2, r * 2)
}

// a player face with a coloured outline and a soft halo
function face(ctx, cell, x, y, fill, ring, blur) {
  const mx = x * cell + cell / 2
  const my = y * cell + cell / 2
  ctx.save()
  ctx.shadowColor = rgba(ring, 0.9)
  ctx.shadowBlur = blur
  ctx.fillStyle = rgba(fill, 1)
  ctx.beginPath()
  ctx.arc(mx, my, cell * 0.34, 0, Math.PI * 2)
  ctx.fill()
  ctx.lineWidth = 3
  ctx.strokeStyle = rgba(ring, 1)
  ctx.stroke()
  ctx.restore()

  ctx.fillStyle = '#0e1320'
  ctx.beginPath()
  ctx.arc(mx - cell * 0.12, my - cell * 0.06, cell * 0.05, 0, Math.PI * 2)
  ctx.fill()
  ctx.beginPath()
  ctx.arc(mx + cell * 0.12, my - cell * 0.06, cell * 0.05, 0, Math.PI * 2)
  ctx.fill()
}

function mark(ctx, cell, cx, cy, text) {
  ctx.font = Math.floor(cell * 0.6) + 'px sans-serif'
  ctx.textAlign = 'center'
  ctx.textBaseline = 'middle'
  ctx.fillStyle = '#e6e9f2'
  ctx.fillText(text, cx * cell + cell / 2, cy * cell + cell / 2)
}

// arrow on cell (cx, cy) pointing in direction (dx, dy)
function arrow(ctx, cell, cx, cy, dx, dy) {
  ctx.save()
  ctx.translate(cx * cell + cell / 2, cy * cell + cell / 2)
  ctx.rotate(Math.atan2(dy, dx))
  ctx.fillStyle = rgba(RED, 1)
  ctx.beginPath()
  ctx.moveTo(cell * 0.3, 0)
  ctx.lineTo(-cell * 0.2, -cell * 0.22)
  ctx.lineTo(-cell * 0.2, cell * 0.22)
  ctx.closePath()
  ctx.fill()
  ctx.restore()
}

// each frame, fade the effects toward what the newest round says
function step(a, m) {
  const adjacent = m.front + m.back + m.sides
  a.near = approach(a.near, m.near > 0 ? 1 : 0)
  a.danger = approach(a.danger, adjacent > 0 ? 1 : 0)
  a.front = approach(a.front, m.front > 0 ? 1 : 0)
  a.back = approach(a.back, m.back > 0 ? 1 : 0)
  a.sides = approach(a.sides, m.sides > 0 ? 1 : 0)
  a.flash *= 0.94
}

function draw(ctx, grid, cell, m, prev, a, time) {
  const size = grid * cell
  const x0 = m.x
  const y0 = m.y
  const px = x0 * cell
  const py = y0 * cell
  const cx = px + cell / 2
  const cy = py + cell / 2
  const pulse = 0.75 + 0.25 * Math.sin(time / 280) // slow breathing, 0.5 to 1
  const ring = mix(YELLOW, RED, a.danger) // yellow, blending to red as danger grows
  const inside = (x, y) => x >= 0 && y >= 0 && x < grid && y < grid

  ctx.clearRect(0, 0, size, size)

  // tiles
  for (let y = 0; y < grid; y++) {
    for (let x = 0; x < grid; x++) {
            ctx.fillStyle = (x + y) % 2 ? '#141824' : '#0c0f17'
      ctx.fillRect(x * cell, y * cell, cell, cell)
    }
  }

  // fog: everything hidden except your own cell, and the 3x3 around you after a scan
  const reach = m.didScan ? 1 : 0
  ctx.fillStyle = 'rgba(0, 0, 0, 0.94)'
  for (let y = 0; y < grid; y++) {
    for (let x = 0; x < grid; x++) {
      if (Math.abs(x - x0) > reach || Math.abs(y - y0) > reach) {
        ctx.fillRect(x * cell, y * cell, cell, cell)
      }
    }
  }

  // a cool tint over the scanned 3x3
  if (m.didScan) {
    ctx.fillStyle = rgba(CYAN, 0.1)
    ctx.fillRect((x0 - 1) * cell, (y0 - 1) * cell, cell * 3, cell * 3)
  }

  // glows are added on top of the dark board like light
  ctx.save()
  ctx.globalCompositeOperation = 'lighter'

  if (a.near > 0.01) {
    // enemy two cells away: a soft ring of yellow light around you
    const g = ctx.createRadialGradient(cx, cy, cell * 1.4, cx, cy, cell * 3.1)
    g.addColorStop(0, rgba(ring, 0))
    g.addColorStop(0.55, rgba(ring, 0.3 * a.near * pulse))
    g.addColorStop(1, rgba(ring, 0))
    ctx.fillStyle = g
    ctx.fillRect(0, 0, size, size)
  }
  if (a.danger > 0.01) {
    // enemy next to you: a red wash around your cell
    glow(ctx, cx, cy, cell * 1.8, RED, 0.5 * a.danger * pulse)
  }
  // which side the danger is on (sector only, never the exact cell)
  if (a.front > 0.01) glow(ctx, cx, py, cell * 1.2, RED, 0.55 * a.front * pulse)
  if (a.back > 0.01) glow(ctx, cx, py + cell, cell * 1.2, RED, 0.55 * a.back * pulse)
  if (a.sides > 0.01) {
    glow(ctx, px, cy, cell * 1.2, AMBER, 0.55 * a.sides * pulse)
    glow(ctx, px + cell, cy, cell * 1.2, AMBER, 0.55 * a.sides * pulse)
  }
  ctx.restore()

  // the thin dashed boundary of the "2 away" zone
  if (a.near > 0.01) {
    ctx.strokeStyle = rgba(ring, 0.85 * a.near)
    ctx.lineWidth = 2
    ctx.setLineDash([8, 6])
    ctx.beginPath()
    ctx.arc(cx, cy, cell * 2.5, 0, Math.PI * 2)
    ctx.stroke()
    ctx.setLineDash([])
  }

  // you: green, with an outline that fades green -> yellow -> red as enemies close in
  const alert = Math.max(a.near, a.danger)
  const outline = mix(mix(GREEN, YELLOW, a.near), RED, a.danger)
  face(ctx, cell, x0, y0, m.died ? RED : GREEN, m.died ? RED : outline, 4 + cell * 0.5 * alert * pulse)

  // enemies revealed by a scan (exact neighbours only)
  if (m.didScan) {
    for (const name of m.scan || []) {
      const d = DIRS[name]
      if (d && inside(x0 + d[0], y0 + d[1])) face(ctx, cell, x0 + d[0], y0 + d[1], RED, RED, cell * 0.3)
    }
  }

  // shots you fired (from where you stood; if you died, that was the previous cell)
  const origin = m.died && prev ? prev : { x: x0, y: y0 }
  for (const s of m.shots || []) {
    const d = DIRS[s.dir]
    if (d && inside(origin.x + d[0], origin.y + d[1])) {
      mark(ctx, cell, origin.x + d[0], origin.y + d[1], s.hit ? '💥' : '✖')
    }
  }

  // if you were shot you already respawned, so show the spot where it happened
  if (m.died && prev) {
    mark(ctx, cell, prev.x, prev.y, '☠')
    for (const name of m.shotFrom || []) {
      const d = DIRS[name]
      if (d && inside(prev.x + d[0], prev.y + d[1])) {
        arrow(ctx, cell, prev.x + d[0], prev.y + d[1], -d[0], -d[1])
      }
    }
  }

  // red flash over the whole board when you are shot, fading out
  if (a.flash > 0.01) {
    ctx.fillStyle = rgba(RED, 0.35 * a.flash)
    ctx.fillRect(0, 0, size, size)
  }

  // outer wall
  ctx.strokeStyle = '#2f3a58'
  ctx.lineWidth = 3
  ctx.strokeRect(1.5, 1.5, size - 3, size - 3)
}

export default function Board({ gridSize, round, prevPos }) {
  const canvasRef = useRef(null)
  const roundRef = useRef(round)
  const prevRef = useRef(prevPos)
  const anim = useRef({ near: 0, danger: 0, front: 0, back: 0, sides: 0, flash: 0, seen: -1 })

  const cell = Math.max(18, Math.floor(Math.min(560, window.innerWidth - 32) / gridSize))
  const size = cell * gridSize

  // keep the newest data where the animation loop can read it
  useEffect(() => {
    roundRef.current = round
    prevRef.current = prevPos
    if (round && round.round !== anim.current.seen) {
      anim.current.seen = round.round
      if (round.died) anim.current.flash = 1
    }
  }, [round, prevPos])

  // the animation loop: repaint about 60 times a second
  useEffect(() => {
    const ctx = canvasRef.current.getContext('2d')
    let frame
    function loop(time) {
      const m = roundRef.current
      if (m) {
        step(anim.current, m)
        draw(ctx, gridSize, cell, m, prevRef.current, anim.current, time)
      }
      frame = requestAnimationFrame(loop)
    }
    frame = requestAnimationFrame(loop)
    return () => cancelAnimationFrame(frame)
  }, [gridSize, cell])

  return (
    <canvas
      ref={canvasRef}
      width={size}
      height={size}
      style={{
        background: '#000',
        border: '1px solid #242b3d',
        borderRadius: 12,
        boxShadow: '0 0 40px rgba(61, 220, 151, 0.12)',
        maxWidth: '100%',
        height: 'auto',
        display: 'block',
      }}
    />
  )
}