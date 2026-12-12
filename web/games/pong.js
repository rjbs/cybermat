// Volley: draws the pong view.  Court units match the play area, and the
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
