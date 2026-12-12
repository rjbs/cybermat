// Lightline: draws the cycles view.  Positions come in grid cells, each
// CELL units square in the play area.

import { PLAYER, INK, DIM, ACCENT, stroke, solid, box, circle, explosion, boom } from '../style.js';

const CELL = 10;
const at = c => c * CELL + CELL / 2;

export function draw(ctx, v, f) {
  const { w, h } = f.area;
  const inset = v.closed * CELL;

  if (v.closed > 0) {
    // The closed-in wall: a faint amber band around the arena, edged
    // where it meets the open grid.
    ctx.save();
    ctx.globalAlpha = 0.1;
    ctx.fillStyle = ACCENT;
    ctx.beginPath();
    ctx.rect(0, 0, w, h);
    ctx.rect(inset, inset, w - 2 * inset, h - 2 * inset);
    ctx.fill('evenodd');
    ctx.restore();
    box(ctx, inset, inset, w - 2 * inset, h - 2 * inset, ACCENT);
  } else {
    box(ctx, 1, 1, w - 2, h - 2, DIM, { blur: 0 });
  }
  if (v.warn && Math.floor(f.t / 120) % 2) {
    const n = inset + CELL;
    box(ctx, n, n, w - 2 * n, h - 2 * n, ACCENT, { width: 1, blur: 4 });
  }

  ctx.save();
  ctx.beginPath();
  ctx.rect(inset, inset, w - 2 * inset, h - 2 * inset);
  ctx.clip();
  v.trails.forEach((trail, p) => {
    if (trail.length > 1) stroke(ctx, trail.map(([x, y]) => [at(x), at(y)]), PLAYER[p], { width: 3 });
  });
  ctx.restore();

  v.trails.forEach((trail, p) => {
    const [x, y] = trail[trail.length - 1];
    if (v.dead[p]) {
      circle(ctx, at(x), at(y), 14, PLAYER[p], { blur: 12 });
      circle(ctx, at(x), at(y), 6, ACCENT, { blur: 8 });
      if (f.after != null) explosion(ctx, at(x), at(y), boom(f), PLAYER[p], { size: 110, shards: 20 });
      return;
    }
    solid(ctx, at(x) - 5, at(y) - 5, 10, 10, PLAYER[p], { blur: 14 });
    solid(ctx, at(x) - 2, at(y) - 2, 4, 4, INK, { blur: 4 });
  });
}
