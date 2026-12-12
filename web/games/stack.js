// Stackdown: draws the stack view, two wells side by side, player 0 left.

import { PLAYER, INK, DIM, MUTE, ACCENT, BG, box, solid, text } from '../style.js';

const COLS = 10, ROWS = 20, CELL = 26, TOP = 30;
const WELL_X = [170, 960 - 170 - COLS * CELL];
const PREVIEW = 20;

// square draws one cell of a well, inset so neighbors read as separate.
function square(ctx, x0, cx, cy, color, opts) {
  box(ctx, x0 + cx * CELL + 3, TOP + cy * CELL + 3, CELL - 6, CELL - 6, color, opts);
}

function well(ctx, w, p, f) {
  const x0 = WELL_X[p], color = PLAYER[p];
  const wide = COLS * CELL, tall = ROWS * CELL;

  ctx.fillStyle = BG;
  ctx.fillRect(x0, TOP, wide, tall);
  box(ctx, x0 - 3, TOP - 3, wide + 6, tall + 6, DIM, { blur: 0 });

  w.rows.forEach((row, y) => {
    for (let x = 0; x < COLS; x++) {
      if (row[x] === 'x') square(ctx, x0, x, y, color, { width: 1.5, blur: 4, fill: 0.12 });
      if (row[x] === 'g') square(ctx, x0, x, y, MUTE, { width: 1.5, blur: 0, fill: 0.15 });
    }
  });

  if (!w.out) {
    ctx.save();
    ctx.globalAlpha = 0.3;
    for (const c of w.ghost) square(ctx, x0, c.x, c.y, color, { width: 1, blur: 0 });
    ctx.restore();
  }
  for (const c of w.piece) square(ctx, x0, c.x, c.y, w.out ? MUTE : color, { width: 2, blur: 10, fill: 0.4 });

  // Junk waiting to rise, as a gauge up the well's inner edge.
  const gx = p === 0 ? x0 + wide + 8 : x0 - 14;
  for (let i = 0; i < Math.min(w.pending, ROWS); i++) {
    solid(ctx, gx, TOP + tall - (i + 1) * CELL + 3, 6, CELL - 6, ACCENT, { blur: 6 });
  }

  // The next piece, outside the well.
  const px = p === 0 ? x0 - 40 - 4 * PREVIEW : x0 + wide + 40;
  text(ctx, 'NEXT', px + 2 * PREVIEW, TOP + 10, { size: 13, color: MUTE, spacing: 3 });
  const off = (4 - w.nextBox) * PREVIEW / 2;
  for (const c of w.next) {
    box(ctx, px + off + c.x * PREVIEW + 2, TOP + 34 + off + c.y * PREVIEW + 2, PREVIEW - 4, PREVIEW - 4, color,
      { width: 1.5, blur: 6, fill: 0.2 });
  }
  if (f.me === p) text(ctx, 'YOU', px + 2 * PREVIEW, TOP + 140, { size: 13, color, spacing: 3 });

  if (w.flash > 0) {
    ctx.save();
    ctx.globalAlpha = Math.min(1, w.flash / 20);
    const rise = (45 - w.flash) * 0.6;
    text(ctx, `+${w.sent} SENT`, x0 + wide / 2, TOP + tall / 3 - rise, { size: 26, weight: 700, color: ACCENT, blur: 8, spacing: 2 });
    ctx.restore();
  }

  if (w.out) {
    ctx.fillStyle = 'rgba(12, 11, 22, 0.6)';
    ctx.fillRect(x0, TOP + tall / 2 - 30, wide, 60);
    text(ctx, 'TOPPED OUT', x0 + wide / 2, TOP + tall / 2, { size: 22, weight: 700, color: INK, spacing: 3 });
  }
}

export function draw(ctx, v, f) {
  v.wells.forEach((w, p) => well(ctx, w, p, f));
}
