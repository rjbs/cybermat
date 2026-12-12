// Tank Duel: draws the combat view.  Arena units match the play area.

import { PLAYER, DIM, ACCENT, stroke, box, circle, text, explosion, boom } from '../style.js';

const WALL = 16, HEADINGS = 16, SHELL = 3;

// The tank's outline, facing right, centered on its pivot: two treads, a
// hull between them, a turret and a barrel.
const TREAD = [[-13, -13], [13, -13], [13, -7], [-13, -7]];
const HULL = [[-10, -7], [9, -7], [11, -3], [11, 3], [9, 7], [-10, 7]];
const TURRET = [[-6, -4], [3, -4], [3, 4], [-6, 4]];
const BARREL = [[3, 0], [21, 0]];

export function draw(ctx, v, f) {
  const { w, h } = f.area;

  for (const [x, y, bw, bh] of [[0, 0, w, WALL], [0, h - WALL, w, WALL], [0, WALL, WALL, h - 2 * WALL], [w - WALL, WALL, WALL, h - 2 * WALL]]) {
    box(ctx, x, y, bw, bh, DIM, { fill: 0.35, blur: 0 });
  }
  box(ctx, WALL, WALL, w - 2 * WALL, h - 2 * WALL, DIM, { blur: 0 });
  for (const b of v.blocks) box(ctx, b.x, b.y, b.w, b.h, DIM, { fill: 0.35, blur: 0 });

  text(ctx, `${v.score[0]}`, w / 2 - 70, 60, { size: 56, weight: 700, color: PLAYER[0], blur: 6 });
  text(ctx, `${v.score[1]}`, w / 2 + 70, 60, { size: 56, weight: 700, color: PLAYER[1], blur: 6 });
  if (v.suddenDeath) text(ctx, 'NEXT HIT WINS', w / 2, h - 34, { size: 14, color: ACCENT, spacing: 3 });

  v.tanks.forEach((t, p) => {
    // The hit that ends the round leaves its target spinning: blow it up,
    // the tank fading as the burst spreads.
    const k = f.after != null && t.spin > 0 ? boom(f) : 0;
    ctx.save();
    ctx.globalAlpha *= Math.max(0, 1 - k * 1.6);
    tank(ctx, t, PLAYER[p], f.t);
    ctx.restore();
    if (k > 0) explosion(ctx, t.x, t.y, k, PLAYER[p], { size: 110, shards: 20 });
  });
  v.shells.forEach((s, p) => { if (s) circle(ctx, s.x, s.y, SHELL, PLAYER[p], { fill: 1, blur: 12 }); });
}

// tank draws one tank.  One spinning out after a hit flickers inside a ring.
function tank(ctx, t, color, now) {
  ctx.save();
  if (t.spin > 0) {
    circle(ctx, t.x, t.y, 22, color, { width: 1, blur: 4 });
    ctx.globalAlpha *= Math.floor(now / 70) % 2 ? 0.35 : 1;
  }
  ctx.translate(t.x, t.y);
  ctx.rotate(t.h * 2 * Math.PI / HEADINGS);
  for (const sign of [1, -1]) stroke(ctx, TREAD.map(([x, y]) => [x, y * sign]), color, { close: true, width: 1.5 });
  stroke(ctx, HULL, color, { close: true });
  stroke(ctx, TURRET, color, { close: true, width: 1.5 });
  stroke(ctx, BARREL, color, { width: 3 });
  ctx.restore();
}
