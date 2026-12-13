// Momentum: draws the game's view, two boards side by side, player 0
// left.  The boards' sizes and places, their layout and where the gems
// began come from the round's setup; the view has each ball and the gems
// each player has left.  A solo round has player 0's board alone, with
// the balls they have left as hearts under it.
//
// Walls are dim blocks, stops small rings, mines amber spiked balls, gems
// pale diamonds, and the ball its player's color.

import { PLAYER, INK, DIM, MUTE, ACCENT, BG, GRID, box, solid, stroke, circle, heart, text } from '../style.js';

// PICKUP_MS is how long the ring marking a gem pickup takes to spread and
// fade.
const PICKUP_MS = 450;

function diamond(ctx, x, y, r, color, { fill = 0.3, blur = 6, width = 1.5 } = {}) {
  const pts = [[x, y - r], [x + r * 0.8, y], [x, y + r], [x - r * 0.8, y]];
  if (fill) {
    ctx.save();
    ctx.globalAlpha *= fill;
    ctx.fillStyle = color;
    ctx.beginPath();
    ctx.moveTo(...pts[0]);
    for (const p of pts.slice(1)) ctx.lineTo(...p);
    ctx.fill();
    ctx.restore();
  }
  stroke(ctx, pts, color, { width, blur, close: true });
}

function mine(ctx, x, y, r) {
  const spikes = [];
  for (let i = 0; i < 8; i++) {
    const a = i * Math.PI / 4;
    spikes.push([[x + Math.cos(a) * r * 0.55, y + Math.sin(a) * r * 0.55],
                 [x + Math.cos(a) * r, y + Math.sin(a) * r]]);
  }
  for (const s of spikes) stroke(ctx, s, ACCENT, { width: 1.5, blur: 4 });
  circle(ctx, x, y, r * 0.55, ACCENT, { width: 1.5, blur: 6, fill: 0.35 });
}

function board(ctx, w, p, f) {
  const { cols, rows, cell: s, top, layout, gems, start, dirs, respawnTicks } = f.setup;
  const x0 = f.setup.boardX[p], color = PLAYER[p];
  const wide = cols * s, tall = rows * s;
  const mid = (cx, cy) => [x0 + (cx + 0.5) * s, top + (cy + 0.5) * s];

  ctx.fillStyle = BG;
  ctx.fillRect(x0, top, wide, tall);
  ctx.strokeStyle = GRID;
  ctx.lineWidth = 1;
  ctx.beginPath();
  for (let i = 1; i < cols; i++) { ctx.moveTo(x0 + i * s + 0.5, top); ctx.lineTo(x0 + i * s + 0.5, top + tall); }
  for (let i = 1; i < rows; i++) { ctx.moveTo(x0, top + i * s + 0.5); ctx.lineTo(x0 + wide, top + i * s + 0.5); }
  ctx.stroke();
  box(ctx, x0 - 3, top - 3, wide + 6, tall + 6, color, { width: 1.5, blur: 6 });

  for (let y = 0; y < rows; y++) {
    for (let x = 0; x < cols; x++) {
      const [cx, cy] = mid(x, y);
      switch (layout[y][x]) {
        case '#':
          box(ctx, x0 + x * s + 3, top + y * s + 3, s - 6, s - 6, MUTE, { width: 1.5, blur: 2, fill: 0.4 });
          break;
        case 'o':
          circle(ctx, cx, cy, s * 0.16, MUTE, { width: 1.5, blur: 4 });
          break;
        case '*':
          mine(ctx, cx, cy, s * 0.34);
          break;
      }
    }
  }
  {
    const [cx, cy] = mid(start.x, start.y);
    circle(ctx, cx, cy, s * 0.3, DIM, { width: 1, blur: 0 });
  }

  gems.forEach((g, i) => {
    if (!(w.left & (1 << i))) return;
    const [cx, cy] = mid(g.x, g.y);
    diamond(ctx, cx, cy, s * 0.26, INK);
  });

  for (const ev of f.recent) {
    if (ev.kind !== 'score' || ev.player !== p || ev.age >= PICKUP_MS) continue;
    const k = ev.age / PICKUP_MS;
    ctx.save();
    ctx.globalAlpha = 1 - k;
    diamond(ctx, ev.x, ev.y, s * (0.3 + 0.5 * k), color, { fill: 0, blur: 10, width: 2 });
    ctx.restore();
  }

  const [bx, by] = mid(w.x, w.y);
  const r = s * 0.3;
  if (w.dead) {
    // The ball waits to be put back: a ring closing in on where it will
    // reappear.
    const k = 1 - w.dead / respawnTicks;
    const [hx, hy] = mid(w.home.x, w.home.y);
    ctx.save();
    ctx.globalAlpha = 0.3 + 0.5 * k;
    circle(ctx, hx, hy, r + (1 - k) * s * 0.6, color, { width: 1.5, blur: 8 });
    ctx.restore();
  } else {
    if (w.move >= 0) {
      const [dx, dy] = dirs[w.move];
      const tail = s * 0.9 / Math.hypot(dx, dy);
      ctx.save();
      ctx.globalAlpha = 0.45;
      stroke(ctx, [[bx - dx * r * 0.6, by - dy * r * 0.6], [bx - dx * tail, by - dy * tail]], color, { width: r * 1.1, blur: 10 });
      ctx.restore();
    }
    circle(ctx, bx, by, r, color, { width: 2, blur: 12, fill: 0.55 });
    solid(ctx, bx - r * 0.45, by - r * 0.45, r * 0.3, r * 0.3, INK, { blur: 4 });
  }

  // The tally: a diamond for every gem, lit for each one collected.
  const total = gems.length, step = 22;
  const cx = x0 + wide / 2;
  text(ctx, `${w.got}`, cx, top - 62, { size: 30, weight: 700, color, blur: 8 });
  for (let i = 0; i < total; i++) {
    const gx = cx + (i - (total - 1) / 2) * step;
    if (i < w.got) diamond(ctx, gx, top - 24, 7, color, { fill: 0.7, blur: 6 });
    else diamond(ctx, gx, top - 24, 7, DIM, { fill: 0, blur: 0, width: 1 });
  }
  if (f.me === p) {
    text(ctx, 'YOU', cx, top + tall + 28, { size: 13, color, spacing: 3 });
  }
}

// lives draws a solo player's balls under their board: a heart for each,
// spent ones hollow.
function lives(ctx, w, f) {
  const { cols, rows, cell: s, top, lives: all } = f.setup;
  const cx = f.setup.boardX[0] + cols * s / 2, y = top + rows * s + 62;
  for (let i = 0; i < all; i++) {
    heart(ctx, cx + (i - (all - 1) / 2) * 34, y, 12, PLAYER[0], { lost: i >= w.lives });
  }
}

export function draw(ctx, v, f) {
  if (v.solo) {
    board(ctx, v.players[0], 0, f);
    lives(ctx, v.players[0], f);
    return;
  }
  v.players.forEach((w, p) => board(ctx, w, p, f));
}

// icon draws the game's emblem for a washing machine's window: centred
// on the origin, within radius r, at time t (ms), in color for its
// linework.  The caller has already clipped to the window and will
// rotate it.
//
// Here it's a ball sliding across with speed lines behind it, toward a
// gem, past a mine.
export function icon(ctx, r, t, color) {
  const k = r / 40;
  ctx.save();
  ctx.scale(k, k);
  const slide = 3 * Math.sin(t / 700);
  for (const [dy, len] of [[-6, 10], [0, 16], [6, 10]]) {
    stroke(ctx, [[-20 - len + slide, 6 + dy], [-20 + slide, 6 + dy]], color, { width: 1.5 / k, blur: 4 });
  }
  circle(ctx, -10 + slide, 6, 8, color, { width: 2 / k, fill: 0.35, blur: 10 });
  diamond(ctx, 20, 6, 12, color, { width: 2 / k, blur: 8 });
  mine(ctx, 4, -20, 8);
  ctx.restore();
}
