// Stackdown: draws the stack view, two wells side by side, player 0 left.
// The wells' sizes and places come from the round's setup.

import { PLAYER, INK, DIM, MUTE, ACCENT, BG, box, solid, text } from '../style.js';

const PREVIEW = 20;
// CLEAR_MS is how long a line clear flashes across its well.
const CLEAR_MS = 350;

function well(ctx, w, p, f) {
  const { cols, rows, square: cell, top, flashTicks } = f.setup;
  const x0 = f.setup.wellX[p], color = PLAYER[p];
  const wide = cols * cell, tall = rows * cell;

  // square draws one cell of the well, inset so neighbors read as separate.
  const square = (cx, cy, color, opts) =>
    box(ctx, x0 + cx * cell + 3, top + cy * cell + 3, cell - 6, cell - 6, color, opts);

  ctx.fillStyle = BG;
  ctx.fillRect(x0, top, wide, tall);
  box(ctx, x0 - 3, top - 3, wide + 6, tall + 6, DIM, { blur: 0 });

  w.rows.forEach((row, y) => {
    for (let x = 0; x < cols; x++) {
      if (row[x] === 'x') square(x, y, color, { width: 1.5, blur: 4, fill: 0.12 });
      if (row[x] === 'g') square(x, y, MUTE, { width: 1.5, blur: 0, fill: 0.15 });
    }
  });

  for (const ev of f.recent) {
    if (ev.kind !== 'cleared' || ev.player !== p || ev.age >= CLEAR_MS) continue;
    const k = ev.age / CLEAR_MS, half = cell * (0.5 + k);
    ctx.save();
    ctx.globalAlpha = 1 - k;
    solid(ctx, x0, ev.y - half, wide, 2 * half, color, { blur: 16 });
    ctx.restore();
  }

  if (!w.out) {
    ctx.save();
    ctx.globalAlpha = 0.3;
    for (const c of w.ghost) square(c.x, c.y, color, { width: 1, blur: 0 });
    ctx.restore();
  }
  for (const c of w.piece) square(c.x, c.y, w.out ? MUTE : color, { width: 2, blur: 10, fill: 0.4 });

  // Junk waiting to rise, as a gauge up the well's inner edge.
  const gx = p === 0 ? x0 + wide + 8 : x0 - 14;
  for (let i = 0; i < Math.min(w.pending, rows); i++) {
    solid(ctx, gx, top + tall - (i + 1) * cell + 3, 6, cell - 6, ACCENT, { blur: 6 });
  }

  // The next piece, outside the well.
  const px = p === 0 ? x0 - 40 - 4 * PREVIEW : x0 + wide + 40;
  text(ctx, 'NEXT', px + 2 * PREVIEW, top + 10, { size: 13, color: MUTE, spacing: 3 });
  const off = (4 - w.nextBox) * PREVIEW / 2;
  for (const c of w.next) {
    box(ctx, px + off + c.x * PREVIEW + 2, top + 34 + off + c.y * PREVIEW + 2, PREVIEW - 4, PREVIEW - 4, color,
      { width: 1.5, blur: 6, fill: 0.2 });
  }
  if (f.me === p) text(ctx, 'YOU', px + 2 * PREVIEW, top + 140, { size: 13, color, spacing: 3 });

  if (w.flash > 0) {
    ctx.save();
    ctx.globalAlpha = Math.min(1, w.flash / 20);
    const rise = (flashTicks - w.flash) * 0.6;
    text(ctx, `+${w.sent} SENT`, x0 + wide / 2, top + tall / 3 - rise, { size: 26, weight: 700, color: ACCENT, blur: 8, spacing: 2 });
    ctx.restore();
  }

  if (w.out) {
    ctx.fillStyle = 'rgba(12, 11, 22, 0.6)';
    ctx.fillRect(x0, top + tall / 2 - 30, wide, 60);
    text(ctx, 'TOPPED OUT', x0 + wide / 2, top + tall / 2, { size: 22, weight: 700, color: INK, spacing: 3 });
  }
}

export function draw(ctx, v, f) {
  v.wells.forEach((w, p) => well(ctx, w, p, f));
}
