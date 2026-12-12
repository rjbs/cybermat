// Tank Duel: draws the combat view.  Arena units match the play area, and
// the arena and sizes come from the round's setup.

import { PLAYER, DIM, ACCENT, stroke, box, circle, text, boom } from '../style.js';

// The tank's outline, facing right, centered on its pivot: two treads, a
// hull between them, a turret and a barrel.
const TREAD = [[-13, -13], [13, -13], [13, -7], [-13, -7]];
const HULL = [[-10, -7], [9, -7], [11, -3], [11, 3], [9, 7], [-10, 7]];
const TURRET = [[-6, -4], [3, -4], [3, 4], [-6, 4]];
const BARREL = [[3, 0], [21, 0]];

export function draw(ctx, v, f) {
  const { w, h, wall, blocks, headings, shellR } = f.setup;

  for (const [x, y, bw, bh] of [[0, 0, w, wall], [0, h - wall, w, wall], [0, wall, wall, h - 2 * wall], [w - wall, wall, wall, h - 2 * wall]]) {
    box(ctx, x, y, bw, bh, DIM, { fill: 0.35, blur: 0 });
  }
  box(ctx, wall, wall, w - 2 * wall, h - 2 * wall, DIM, { blur: 0 });
  for (const b of blocks) box(ctx, b.x, b.y, b.w, b.h, DIM, { fill: 0.35, blur: 0 });

  text(ctx, `${v.score[0]}`, w / 2 - 70, 60, { size: 56, weight: 700, color: PLAYER[0], blur: 6 });
  text(ctx, `${v.score[1]}`, w / 2 + 70, 60, { size: 56, weight: 700, color: PLAYER[1], blur: 6 });
  if (v.suddenDeath) text(ctx, 'NEXT HIT WINS', w / 2, h - 34, { size: 14, color: ACCENT, spacing: 3 });

  v.tanks.forEach((t, p) => {
    // The hit that ends the round leaves its target spinning: it fades as
    // the client's burst spreads over it.
    const k = f.after != null && t.spin > 0 ? boom(f) : 0;
    ctx.save();
    ctx.globalAlpha *= Math.max(0, 1 - k * 1.6);
    tank(ctx, t, PLAYER[p], f.t, headings);
    ctx.restore();
  });
  v.shells.forEach((s, p) => { if (s) circle(ctx, s.x, s.y, shellR, PLAYER[p], { fill: 1, blur: 12 }); });
}

// tank draws one tank, turned to its heading out of headings.  One spinning
// out after a hit flickers inside a ring.
function tank(ctx, t, color, now, headings) {
  ctx.save();
  if (t.spin > 0) {
    circle(ctx, t.x, t.y, 22, color, { width: 1, blur: 4 });
    ctx.globalAlpha *= Math.floor(now / 70) % 2 ? 0.35 : 1;
  }
  ctx.translate(t.x, t.y);
  ctx.rotate(t.h * 2 * Math.PI / headings);
  for (const sign of [1, -1]) stroke(ctx, TREAD.map(([x, y]) => [x, y * sign]), color, { close: true, width: 1.5 });
  stroke(ctx, HULL, color, { close: true });
  stroke(ctx, TURRET, color, { close: true, width: 1.5 });
  stroke(ctx, BARREL, color, { width: 3 });
  ctx.restore();
}

// icon draws the game's emblem for a washing machine's window: centred
// on the origin, within radius r, at time t (ms), in color for its
// linework.  The caller has already clipped to the window and will
// rotate it.
//
// Here it's the tank itself, a shell leaving its barrel now and then.
export function icon(ctx, r, t, color) {
  const k = r / 28;
  const lw = (width, blur = 6) => ({ width: width / k, blur });
  ctx.save();
  ctx.scale(k, k);
  ctx.translate(-5, 0);
  for (const sign of [1, -1]) stroke(ctx, TREAD.map(([x, y]) => [x, y * sign]), color, { ...lw(1.5), close: true });
  stroke(ctx, HULL, color, { ...lw(2), close: true });
  stroke(ctx, TURRET, color, { ...lw(1.5), close: true });
  stroke(ctx, BARREL, color, lw(3));
  const fly = (t / 1800) % 1;
  if (fly < 0.4) circle(ctx, 24 + fly * 20, 0, 2.2, ACCENT, { ...lw(1, 10), fill: 1 });
  ctx.restore();
}
