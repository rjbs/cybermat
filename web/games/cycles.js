// Lightline: draws the cycles view.  Positions come in grid cells, each
// setup.cell units square in the play area.

import { PLAYER, INK, DIM, ACCENT, stroke, solid, box, circle } from '../style.js';

export function draw(ctx, v, f) {
  const { cols, rows, cell } = f.setup;
  const w = cols * cell, h = rows * cell;
  const at = c => c * cell + cell / 2;
  const inset = v.closed * cell;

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
    const n = inset + cell;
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
      return;
    }
    solid(ctx, at(x) - cell / 2, at(y) - cell / 2, cell, cell, PLAYER[p], { blur: 14 });
    solid(ctx, at(x) - 2, at(y) - 2, 4, 4, INK, { blur: 4 });
  });
}

// icon draws the game's emblem for a washing machine's window: centred
// on the origin, within radius r, at time t (ms), in color for its
// linework.  The caller has already clipped to the window and will
// rotate it.
//
// Here it's two light trails turning square corners as they race head to
// head: a faint one, and a bright one with a lit head.
export function icon(ctx, r, t, color) {
  const k = r / 40;
  ctx.save();
  ctx.scale(k, k);
  ctx.save();
  ctx.globalAlpha *= 0.45;
  stroke(ctx, [[30, -22], [20, -22], [20, 12], [8, 12]], color, { width: 3 / k });
  solid(ctx, 1, 8, 8, 8, color, { blur: 8 });
  ctx.restore();
  stroke(ctx, [[-32, 14], [-12, 14], [-12, -8], [2, -8]], color, { width: 3 / k });
  solid(ctx, 1, -12, 8, 8, color, { blur: 14 });
  solid(ctx, 3.5, -9.5, 3, 3, ACCENT, { blur: 4 });
  ctx.restore();
}
