// Partition: draws the game's view, two boxes side by side, player 0 left.
// The boxes' sizes and places, and the walls they began with, come from
// the round's setup.  Alone, only player 0's box is drawn, with their
// hearts over it.

import { PLAYER, INK, DIM, MUTE, ACCENT, BG, box, solid, stroke, circle, text, heart } from '../style.js';

// CLEAR_MS is how long a capture's ring takes to spread and fade.
const CLEAR_MS = 600;

// cells decodes a grid sent as hex, a bit a cell, row by row, leftmost cell
// the high bit, into an array of 0s and 1s indexed y * cols + x.
function cells(hex, n) {
  const out = new Uint8Array(n);
  for (let i = 0; i < n; i++) out[i] = (parseInt(hex[i >> 2], 16) >> (3 - (i & 3))) & 1;
  return out;
}

function drawBox(ctx, v, b, p, f) {
  const { cols, rows, cell, top, open, need, stunTicks } = f.setup;
  const x0 = f.setup.boxX[p], color = PLAYER[p];
  const wide = cols * cell, tall = rows * cell;
  const filled = cells(b.filled, cols * rows);
  const start = cells(f.setup.start, cols * rows);
  const at = (x, y) => filled[y * cols + x];

  ctx.fillStyle = BG;
  ctx.fillRect(x0, top, wide, tall);

  // Captured area is a faint wash of the player's color, the walls the
  // box began with a neutral one.
  ctx.save();
  for (let y = 0; y < rows; y++) {
    for (let x = 0; x < cols; x++) {
      if (!at(x, y)) continue;
      const old = start[y * cols + x];
      ctx.globalAlpha = old ? 0.22 : 0.16;
      ctx.fillStyle = old ? MUTE : color;
      ctx.fillRect(x0 + x * cell, top + y * cell, cell, cell);
    }
  }
  ctx.restore();

  // The edges between filled and open cells, as glowing lines: neutral
  // for the walls the box began with, the player's color for the rest.
  for (const old of [1, 0]) {
    const tone = old ? MUTE : color;
    ctx.save();
    ctx.strokeStyle = tone;
    ctx.lineWidth = 1.5;
    ctx.shadowColor = tone;
    ctx.shadowBlur = old ? 0 : 6;
    ctx.beginPath();
    for (let y = 0; y < rows; y++) {
      for (let x = 0; x < cols; x++) {
        if (!at(x, y) || start[y * cols + x] !== old) continue;
        const l = x0 + x * cell, t = top + y * cell;
        if (x > 0 && !at(x - 1, y)) { ctx.moveTo(l, t); ctx.lineTo(l, t + cell); }
        if (x < cols - 1 && !at(x + 1, y)) { ctx.moveTo(l + cell, t); ctx.lineTo(l + cell, t + cell); }
        if (y > 0 && !at(x, y - 1)) { ctx.moveTo(l, t); ctx.lineTo(l + cell, t); }
        if (y < rows - 1 && !at(x, y + 1)) { ctx.moveTo(l, t + cell); ctx.lineTo(l + cell, t + cell); }
      }
    }
    ctx.stroke();
    ctx.restore();
  }

  box(ctx, x0 - 3, top - 3, wide + 6, tall + 6, DIM, { blur: 0 });

  for (const ev of f.recent) {
    if (ev.kind !== 'cleared' || ev.player !== p || ev.age >= CLEAR_MS) continue;
    const k = ev.age / CLEAR_MS;
    ctx.save();
    ctx.globalAlpha = 1 - k;
    circle(ctx, ev.x, ev.y, 8 + 90 * (1 - (1 - k) ** 2), color, { width: 2, blur: 14 });
    ctx.restore();
  }

  // A wall going up: the halves in two tones, as in the original, each
  // drawn only while it grows, since a built half is filled cells.
  const w = b.wall;
  if (w) {
    for (let h = 0; h < 2; h++) {
      if (w.state[h] !== 0) continue;
      const mid = (w.horiz ? w.x : w.y) + 0.5;
      const lo = h === 0 ? mid - w.len[h] : mid, hi = h === 0 ? mid : mid + w.len[h];
      const tone = h === 0 ? color : INK;
      if (w.horiz) solid(ctx, x0 + lo * cell, top + w.y * cell + 3, (hi - lo) * cell, cell - 6, tone, { blur: 12 });
      else solid(ctx, x0 + w.x * cell + 3, top + lo * cell, cell - 6, (hi - lo) * cell, tone, { blur: 12 });
    }
  }

  const r = f.setup.ballR * cell;
  for (const [bx, by] of b.balls) {
    const cx = x0 + bx * cell, cy = top + by * cell;
    circle(ctx, cx, cy, r, ACCENT, { width: 2, blur: 10, fill: 0.35 });
    solid(ctx, cx - r * 0.45, cy - r * 0.45, 2, 2, INK, { blur: 4 });
  }

  drawCursor(ctx, b, p, f);

  // The share captured, over the box, with a gauge to the winning mark.
  const pct = Math.floor(100 * b.captured / open);
  const goal = Math.round(100 * need / open);
  const mx = p === 0 ? x0 : x0 + wide;
  const align = p === 0 ? 'left' : 'right';
  text(ctx, `${pct}%`, mx, top - 36, { size: 30, weight: 700, color, blur: 8, align });
  const label = f.me === p ? `YOU · TO ${goal}%` : `TO ${goal}%`;
  text(ctx, label, p === 0 ? x0 + wide : x0, top - 40, { size: 13, color: MUTE, spacing: 3, align: p === 0 ? 'right' : 'left' });
  const gy = top - 16, frac = Math.min(1, b.captured / need);
  stroke(ctx, [[x0, gy], [x0 + wide, gy]], DIM, { width: 4, blur: 0 });
  const from = p === 0 ? x0 : x0 + wide - frac * wide;
  if (frac > 0) solid(ctx, from, gy - 2, frac * wide, 4, color, { blur: 8 });
  stroke(ctx, [[x0 + (p === 0 ? wide : 0), gy - 6], [x0 + (p === 0 ? wide : 0), gy + 6]], ACCENT, { width: 2, blur: 6 });

  if (v.solo) {
    const hearts = v.hearts ?? 0, mid = x0 + wide / 2;
    for (let i = 0; i < v.of; i++) {
      heart(ctx, mid + (i - (v.of - 1) / 2) * 26, top - 42, 9, color, { lost: i >= hearts });
    }
  }

  if (b.stun > 0) {
    ctx.save();
    ctx.globalAlpha = Math.min(1, b.stun / 15);
    text(ctx, 'JAMMED', x0 + wide / 2, top + tall / 2, { size: 26, weight: 700, color: INK, blur: 10, spacing: 6 });
    const k = b.stun / stunTicks;
    stroke(ctx, [[x0 + wide / 2 - 60 * k, top + tall / 2 + 22], [x0 + wide / 2 + 60 * k, top + tall / 2 + 22]], color, { width: 2, blur: 8 });
    ctx.restore();
  }
}

// drawCursor marks the crosshair's cell with a double-headed arrow along
// the way a wall started there would grow, greyed while no wall can start.
function drawCursor(ctx, b, p, f) {
  const { cell, top } = f.setup;
  const x0 = f.setup.boxX[p];
  const cx = x0 + (b.cursor[0] + 0.5) * cell, cy = top + (b.cursor[1] + 0.5) * cell;
  const ready = !b.wall && b.stun === 0;
  const color = ready ? INK : MUTE;
  const reach = cell * 0.9, head = 5;
  const [dx, dy] = b.horiz ? [1, 0] : [0, 1];
  const [nx, ny] = [-dy, dx];
  ctx.save();
  if (!ready) ctx.globalAlpha = 0.6;
  box(ctx, cx - cell / 2, cy - cell / 2, cell, cell, PLAYER[p], { width: 1, blur: 6 });
  stroke(ctx, [[cx - dx * reach, cy - dy * reach], [cx + dx * reach, cy + dy * reach]], color, { width: 2, blur: 6 });
  for (const s of [-1, 1]) {
    const tx = cx + s * dx * reach, ty = cy + s * dy * reach;
    stroke(ctx, [[tx - s * dx * head + nx * head, ty - s * dy * head + ny * head], [tx, ty],
                 [tx - s * dx * head - nx * head, ty - s * dy * head - ny * head]], color, { width: 2, blur: 6 });
  }
  ctx.restore();
}

export function draw(ctx, v, f) {
  v.boxes.forEach((b, p) => { if (!v.solo || p === 0) drawBox(ctx, v, b, p, f); });
}

// icon draws the game's emblem for a washing machine's window: centred
// on the origin, within radius r, at time t (ms), in color for its
// linework.  The caller has already clipped to the window and will
// rotate it.
//
// Here it's a box with a wall growing across it from the middle, cutting
// off a half the ball isn't in.
export function icon(ctx, r, t, color) {
  const k = r / 40;
  const s = 26, wx = 6;
  ctx.save();
  ctx.scale(k, k);
  const phase = (t / 3600) % 1;
  const grow = Math.min(1, phase / 0.55);
  if (grow >= 1) {
    ctx.save();
    ctx.globalAlpha *= 0.25 * Math.min(1, (phase - 0.55) * 6);
    ctx.fillStyle = color;
    ctx.fillRect(wx, -s, s - wx, 2 * s);
    ctx.restore();
  }
  box(ctx, -s, -s, 2 * s, 2 * s, color, { width: 2 / k, blur: 6 });
  stroke(ctx, [[wx, -s * grow], [wx, s * grow]], color, { width: 2.5 / k, blur: 8 });
  const tri = u => 1 - Math.abs(((u % 2) + 2) % 2 - 1) * 2;
  const bx = -s + 5 + (wx - 5 + s - 5) * (tri(t / 1700) + 1) / 2;
  const by = (s - 5) * tri(t / 2300 + 0.3);
  circle(ctx, bx, by, 4, ACCENT, { width: 1.5 / k, blur: 10, fill: 0.35 });
  ctx.restore();
}
