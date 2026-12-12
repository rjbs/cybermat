// Volley: draws the game's view.  Court units match the play area, and the
// sizes come from the round's setup.

import { PLAYER, INK, DIM, ACCENT, stroke, solid, text } from '../style.js';

export function draw(ctx, v, f) {
  const { w, h, paddleW, paddleH, inset, ballSize } = f.setup;
  stroke(ctx, [[w / 2, 0], [w / 2, h]], DIM, { dash: [10, 14], blur: 0 });

  text(ctx, `${v.score[0]}`, w / 2 - 70, 60, { size: 56, weight: 700, color: PLAYER[0], blur: 6 });
  text(ctx, `${v.score[1]}`, w / 2 + 70, 60, { size: 56, weight: 700, color: PLAYER[1], blur: 6 });
  if (v.suddenDeath) text(ctx, 'NEXT POINT WINS', w / 2, h - 24, { size: 14, color: ACCENT, spacing: 3 });

  solid(ctx, inset - paddleW, v.pads[0] - paddleH / 2, paddleW, paddleH, PLAYER[0]);
  solid(ctx, w - inset, v.pads[1] - paddleH / 2, paddleW, paddleH, PLAYER[1]);

  const blink = v.serving && Math.floor(f.t / 150) % 2;
  if (!blink) solid(ctx, v.ball.x - ballSize / 2, v.ball.y - ballSize / 2, ballSize, ballSize, v.serving ? INK : ACCENT, { blur: 12 });
}

// icon draws the game's emblem for a washing machine's window: centred
// on the origin, within radius r, at time t (ms), in color for its
// linework.  The caller has already clipped to the window and will
// rotate it.
//
// Here it's two paddles and the ball between them, a rally that never
// ends.
export function icon(ctx, r, t, color) {
  const k = r / 40;
  ctx.save();
  ctx.scale(k, k);
  ctx.save();
  ctx.globalAlpha *= 0.4;
  stroke(ctx, [[0, -30], [0, 30]], color, { width: 1.5 / k, blur: 0, dash: [5 / k, 6 / k] });
  ctx.restore();
  const tri = u => 1 - 2 * Math.abs((((u % 2) + 2) % 2) - 1);
  const bx = 19 * tri(t / 1500), by = 14 * tri(t / 2100 + 0.5);
  const near = side => by * (0.5 + 0.4 * Math.max(0, side * bx) / 19);
  solid(ctx, -29, near(-1) - 11, 5, 22, color, { blur: 10 });
  solid(ctx, 24, near(1) - 11, 5, 22, color, { blur: 10 });
  solid(ctx, bx - 3, by - 3, 6, 6, ACCENT, { blur: 12 });
  ctx.restore();
}
