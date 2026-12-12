// Showdown: draws the gunfight view.  Arena units match the play area.

import { PLAYER, INK, DIM, ACCENT, stroke, solid, box, text, explosion, boom } from '../style.js';

const THIRD = 320, CELL = 20, BODY_W = 24, BARREL = 22, MAGAZINE = 6, RELOAD = 90;
const SLANT = Math.PI / 6;

export function draw(ctx, v, f) {
  const { w, h } = f.area;

  for (const x of [THIRD, w - THIRD]) stroke(ctx, [[x, 0], [x, h]], DIM, { width: 1, blur: 0, dash: [4, 10] });
  const edge = v.reach + BODY_W / 2 + BARREL;
  if (edge > THIRD + 1) {
    for (const x of [edge, w - edge]) stroke(ctx, [[x, 0], [x, h]], DIM, { width: 2, blur: 0, dash: [10, 8] });
  }

  drawCover(ctx, v.cover);
  if (v.crumbling) text(ctx, 'CLOSING IN', w / 2, h - 18, { size: 14, color: ACCENT, spacing: 3 });

  v.bullets.forEach((b, p) => {
    if (!b) return;
    const k = 1.8;
    stroke(ctx, [[b.x - b.vx * k, b.y - b.vy * k], [b.x, b.y]], PLAYER[p], { width: 3, blur: 10 });
    solid(ctx, b.x - 2, b.y - 2, 4, 4, INK, { blur: 8 });
  });

  v.men.forEach((m, p) => {
    drawMan(ctx, m, p, v.down[p]);
    drawPips(ctx, m, p, w, h);
    if (v.down[p] && f.after != null) explosion(ctx, m.x, m.y, boom(f), PLAYER[p], { size: 100, shards: 18 });
  });
}

// drawCover outlines the standing blocks of cover as one silhouette, so
// that each chip knocked out of it shows as a notch.
function drawCover(ctx, rows) {
  const up = (r, c) => r >= 0 && r < rows.length && c >= 0 && c < rows[r].length && rows[r][c] === '#';
  ctx.save();
  ctx.globalAlpha = 0.35;
  rows.forEach((row, r) => {
    for (let c = 0; c < row.length; c++) {
      if (up(r, c)) solid(ctx, THIRD + c * CELL, r * CELL, CELL, CELL, DIM, { blur: 0 });
    }
  });
  ctx.restore();
  rows.forEach((row, r) => {
    for (let c = 0; c < row.length; c++) {
      if (!up(r, c)) continue;
      const x0 = THIRD + c * CELL, y0 = r * CELL, x1 = x0 + CELL, y1 = y0 + CELL;
      const opts = { width: 2, blur: 4 };
      if (!up(r - 1, c)) stroke(ctx, [[x0, y0], [x1, y0]], INK, opts);
      if (!up(r + 1, c)) stroke(ctx, [[x0, y1], [x1, y1]], INK, opts);
      if (!up(r, c - 1)) stroke(ctx, [[x0, y0], [x0, y1]], INK, opts);
      if (!up(r, c + 1)) stroke(ctx, [[x1, y0], [x1, y1]], INK, opts);
    }
  });
}

// drawMan draws a gunfighter as a small stick figure in a wide-brimmed
// hat, gun arm out along their aim.  A fallen one lies on their back.
function drawMan(ctx, m, p, down) {
  const color = PLAYER[p];
  const face = p === 0 ? 1 : -1;
  const dx = m.aim === 1 ? face : face * Math.cos(SLANT);
  const dy = (m.aim - 1) * Math.sin(SLANT);
  const { x, y } = m;

  ctx.save();
  if (down) {
    ctx.translate(x, y + 20);
    ctx.rotate(-face * Math.PI / 2);
    ctx.translate(-x, -(y + 20));
    ctx.globalAlpha = 0.6;
  }
  stroke(ctx, [[x - 11, y - 14], [x + 11, y - 14]], color);
  stroke(ctx, [[x - 6, y - 14], [x - 5, y - 21], [x + 5, y - 21], [x + 6, y - 14]], color);
  stroke(ctx, [[x - 4, y - 13], [x - 4, y - 6], [x + 4, y - 6], [x + 4, y - 13]], color);
  stroke(ctx, [[x, y - 5], [x, y + 8]], color);
  stroke(ctx, [[x - 6, y + 20], [x, y + 8], [x + 6, y + 20]], color);
  stroke(ctx, [[x, y - 2], [x - face * 7, y + 6]], color);
  stroke(ctx, [[x, y - 2], [x + 10 * dx, y + 10 * dy]], color);
  stroke(ctx, [[x + 10 * dx, y + 10 * dy], [x + BARREL * dx, y + BARREL * dy]], down ? color : INK, { width: 3 });
  ctx.restore();
}

// drawPips shows the shots left in a gunfighter's gun down their own end
// of the arena; while they reload, the pips fill back in.
function drawPips(ctx, m, p, w, h) {
  const size = 8, gap = 14;
  const x = p === 0 ? 3 : w - 3 - size;
  const top = h / 2 - (MAGAZINE * gap) / 2;
  const refilled = m.reload > 0 ? Math.floor((1 - m.reload / RELOAD) * MAGAZINE) : 0;
  for (let i = 0; i < MAGAZINE; i++) {
    const y = top + i * gap;
    if (i < m.shots) solid(ctx, x, y, size, size, PLAYER[p], { blur: 6 });
    else if (i < refilled) box(ctx, x, y, size, size, PLAYER[p], { width: 1, blur: 0 });
    else box(ctx, x, y, size, size, DIM, { width: 1, blur: 0 });
  }
}
