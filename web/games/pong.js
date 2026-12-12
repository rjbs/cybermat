// Volley: draws the pong view.  Court units match the play area.

import { PLAYER, INK, DIM, ACCENT, stroke, solid, text } from '../style.js';

const PADDLE_W = 12, PADDLE_H = 84, INSET = 48, BALL = 12;

export function draw(ctx, v, f) {
  const { w, h } = f.area;
  stroke(ctx, [[w / 2, 0], [w / 2, h]], DIM, { dash: [10, 14], blur: 0 });

  text(ctx, `${v.score[0]}`, w / 2 - 70, 60, { size: 56, weight: 700, color: PLAYER[0], blur: 6 });
  text(ctx, `${v.score[1]}`, w / 2 + 70, 60, { size: 56, weight: 700, color: PLAYER[1], blur: 6 });
  if (v.suddenDeath) text(ctx, 'NEXT POINT WINS', w / 2, h - 24, { size: 14, color: ACCENT, spacing: 3 });

  solid(ctx, INSET - PADDLE_W, v.pads[0] - PADDLE_H / 2, PADDLE_W, PADDLE_H, PLAYER[0]);
  solid(ctx, w - INSET, v.pads[1] - PADDLE_H / 2, PADDLE_W, PADDLE_H, PLAYER[1]);

  const blink = v.serving && Math.floor(f.t / 150) % 2;
  if (!blink) solid(ctx, v.ball.x - BALL / 2, v.ball.y - BALL / 2, BALL, BALL, v.serving ? INK : ACCENT, { blur: 12 });
}
