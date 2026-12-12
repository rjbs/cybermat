// Showdown: draws the gunfight view.  Arena units match the play area, and
// the sizes come from the round's setup.

import { PLAYER, INK, DIM, ACCENT, stroke, solid, box, circle, text } from '../style.js';

export function draw(ctx, v, f) {
  const s = f.setup;
  const { w, h, third, bodyW, barrel } = s;

  for (const x of [third, w - third]) stroke(ctx, [[x, 0], [x, h]], DIM, { width: 1, blur: 0, dash: [4, 10] });
  const edge = v.reach + bodyW / 2 + barrel;
  if (edge > third + 1) {
    for (const x of [edge, w - edge]) stroke(ctx, [[x, 0], [x, h]], DIM, { width: 2, blur: 0, dash: [10, 8] });
  }

  drawCover(ctx, v.cover, s);
  if (v.crumbling) text(ctx, 'CLOSING IN', w / 2, h - 18, { size: 14, color: ACCENT, spacing: 3 });

  v.bullets.forEach((b, p) => {
    if (!b) return;
    const k = 1.8;
    stroke(ctx, [[b.x - b.vx * k, b.y - b.vy * k], [b.x, b.y]], PLAYER[p], { width: 3, blur: 10 });
    solid(ctx, b.x - 2, b.y - 2, 4, 4, INK, { blur: 8 });
  });

  v.men.forEach((m, p) => {
    drawMan(ctx, m, p, v.down[p], s);
    drawPips(ctx, m, p, s);
  });
}

// drawCover outlines the standing blocks of cover as one silhouette, so
// that each chip knocked out of it shows as a notch.
function drawCover(ctx, rows, { third, cell }) {
  const up = (r, c) => r >= 0 && r < rows.length && c >= 0 && c < rows[r].length && rows[r][c] === '#';
  ctx.save();
  ctx.globalAlpha = 0.35;
  rows.forEach((row, r) => {
    for (let c = 0; c < row.length; c++) {
      if (up(r, c)) solid(ctx, third + c * cell, r * cell, cell, cell, DIM, { blur: 0 });
    }
  });
  ctx.restore();
  rows.forEach((row, r) => {
    for (let c = 0; c < row.length; c++) {
      if (!up(r, c)) continue;
      const x0 = third + c * cell, y0 = r * cell, x1 = x0 + cell, y1 = y0 + cell;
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
function drawMan(ctx, m, p, down, { barrel, slant }) {
  const color = PLAYER[p];
  const face = p === 0 ? 1 : -1;
  const dx = m.aim === 1 ? face : face * Math.cos(slant);
  const dy = (m.aim - 1) * Math.sin(slant);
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
  stroke(ctx, [[x + 10 * dx, y + 10 * dy], [x + barrel * dx, y + barrel * dy]], down ? color : INK, { width: 3 });
  ctx.restore();
}

// drawPips shows the shots left in a gunfighter's gun down their own end
// of the arena; while they reload, the pips fill back in.
function drawPips(ctx, m, p, { w, h, magazine, reload }) {
  const size = 8, gap = 14;
  const x = p === 0 ? 3 : w - 3 - size;
  const top = h / 2 - (magazine * gap) / 2;
  const refilled = m.reload > 0 ? Math.floor((1 - m.reload / reload) * magazine) : 0;
  for (let i = 0; i < magazine; i++) {
    const y = top + i * gap;
    if (i < m.shots) solid(ctx, x, y, size, size, PLAYER[p], { blur: 6 });
    else if (i < refilled) box(ctx, x, y, size, size, PLAYER[p], { width: 1, blur: 0 });
    else box(ctx, x, y, size, size, DIM, { width: 1, blur: 0 });
  }
}

// icon draws the game's emblem for a washing machine's window: centred
// on the origin, within radius r, at time t (ms), in color for its
// linework.  The caller has already clipped to the window and will
// rotate it.
//
// Here it's the gunfighter's wide-brimmed hat, with a bullet hole through
// its crown and the shot that made it whipping past now and then.
export function icon(ctx, r, t, color) {
  const k = r / 40;
  const lw = { width: 2.5 / k, blur: 6 };
  ctx.save();
  ctx.scale(k, k);
  ctx.translate(0, 4);
  stroke(ctx, [[-30, -6], [-25, 1], [-14, 5], [14, 5], [25, 1], [30, -6]], color, lw);
  stroke(ctx, [[-30, -6], [-22, -3], [-12, -1], [12, -1], [22, -3], [30, -6]], color, lw);
  stroke(ctx, [[-12, -1], [-13, -20], [-6, -24], [0, -19], [6, -24], [13, -20], [12, -1]], color, lw);
  stroke(ctx, [[-12, -6], [12, -6]], color, { width: 1.5 / k, blur: 4 });
  circle(ctx, 4, -13, 2.4, ACCENT, { width: 1.5 / k, blur: 8 });
  const fly = (t / 1800) % 1;
  if (fly < 0.3) {
    const x = -40 + fly / 0.3 * 80;
    stroke(ctx, [[x - 10, -13 + 2], [x, -13]], ACCENT, { width: 2.5 / k, blur: 10 });
  }
  ctx.restore();
}
