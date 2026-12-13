// Ricochet: draws the game's view, two halves side by side, player 0
// left, or in a solo round player 0's alone with the balls left.  Each
// half is in its own coordinates, drawn `half` to the right for player 1;
// the field's sizes come from the round's setup.
//
// A half's rows are its wall, top to bottom, a character a cell: '.'
// empty, 'o' a brick, 'O' one that takes two hits, 'x' one of those hit
// once, '#' one that can't be broken, 'j' junk sent by the opponent.

import { PLAYER, INK, DIM, MUTE, ACCENT, box, circle, heart, solid, stroke, text } from '../style.js';

// BREAK_MS is how long a broken brick's ghost takes to fade.
const BREAK_MS = 260;

// brick draws one cell of the wall at (x, y), w by h, by its character.
function brick(ctx, c, x, y, w, h) {
  const l = x + 2, t = y + 2, bw = w - 4, bh = h - 4;
  switch (c) {
    case 'o':
      box(ctx, l, t, bw, bh, MUTE, { width: 1.5, blur: 4, fill: 0.14 });
      break;
    case 'O':
      box(ctx, l, t, bw, bh, INK, { width: 1.5, blur: 6, fill: 0.18 });
      box(ctx, l + 4, t + 4, bw - 8, bh - 8, INK, { width: 1, blur: 0 });
      break;
    case 'x':
      box(ctx, l, t, bw, bh, INK, { width: 1.5, blur: 4, fill: 0.1 });
      stroke(ctx, [[l + bw * 0.3, t], [l + bw * 0.42, t + bh * 0.55], [l + bw * 0.58, t + bh * 0.35],
        [l + bw * 0.7, t + bh]], INK, { width: 1, blur: 0 });
      break;
    case '#':
      box(ctx, l, t, bw, bh, ACCENT, { width: 1.5, blur: 6, fill: 0.22 });
      for (let i = 1; i <= 3; i++) {
        const hx = l + (bw * i) / 4;
        stroke(ctx, [[hx - 3, t + bh - 2], [hx + 3, t + 2]], ACCENT, { width: 1, blur: 0 });
      }
      break;
    case 'j':
      box(ctx, l, t, bw, bh, DIM, { width: 1, blur: 0, fill: 0.55 });
      stroke(ctx, [[l + 3, t + 3], [l + bw - 3, t + bh - 3]], MUTE, { width: 1.5, blur: 0 });
      stroke(ctx, [[l + 3, t + bh - 3], [l + bw - 3, t + 3]], MUTE, { width: 1.5, blur: 0 });
      break;
  }
}

// lozenge traces a capsule's outline: a bar with pointed ends, w by h,
// centred on (x, y).
function lozenge(ctx, x, y, w, h) {
  const k = h / 2;
  ctx.beginPath();
  ctx.moveTo(x - w / 2, y);
  ctx.lineTo(x - w / 2 + k, y - h / 2);
  ctx.lineTo(x + w / 2 - k, y - h / 2);
  ctx.lineTo(x + w / 2, y);
  ctx.lineTo(x + w / 2 - k, y + h / 2);
  ctx.lineTo(x - w / 2 + k, y + h / 2);
  ctx.closePath();
}

// capsule draws a falling capsule of kind k (0 wide, 1 multi-ball, 2
// laser), its glyph inside: arrows apart, three balls, or twin bolts.
function capsule(ctx, x, y, k, s) {
  const w = s.capW, h = s.capH;
  ctx.save();
  lozenge(ctx, x, y, w, h);
  ctx.globalAlpha *= 0.2;
  ctx.fillStyle = ACCENT;
  ctx.fill();
  ctx.restore();
  ctx.save();
  lozenge(ctx, x, y, w, h);
  ctx.strokeStyle = ACCENT;
  ctx.lineWidth = 1.5;
  ctx.shadowColor = ACCENT;
  ctx.shadowBlur = 8;
  ctx.stroke();
  ctx.restore();
  const g = { width: 1.5, blur: 0 };
  if (k === 0) {
    stroke(ctx, [[x - 3, y - 3], [x - 6, y], [x - 3, y + 3]], ACCENT, g);
    stroke(ctx, [[x + 3, y - 3], [x + 6, y], [x + 3, y + 3]], ACCENT, g);
  } else if (k === 1) {
    for (const dx of [-5, 0, 5]) solid(ctx, x + dx - 1.25, y - 1.25, 2.5, 2.5, ACCENT, { blur: 0 });
  } else {
    for (const dx of [-3, 3]) stroke(ctx, [[x + dx, y - 3.5], [x + dx, y + 3.5]], ACCENT, g);
  }
}

// paddle draws player p's paddle: a bright bar over a fainter keel, with
// emitters at its ends while it has the laser.
function paddle(ctx, x, w, s, color, laser) {
  const y = s.padY;
  solid(ctx, x - w / 2, y, w, 3, color, { blur: 10 });
  box(ctx, x - w / 2 + 6, y + 3, w - 12, s.padH - 3, color, { width: 1.5, blur: 4, fill: 0.2 });
  if (laser) {
    for (const dx of [-(w / 2 - 4), w / 2 - 4]) solid(ctx, x + dx - 1.5, y - 5, 3, 5, color, { blur: 8 });
  }
}

function half(ctx, h, p, f) {
  const s = f.setup, color = PLAYER[p];
  ctx.save();
  ctx.translate(p * s.half, 0);

  const foot = s.padY + 34;
  stroke(ctx, [[s.fieldL - 2, foot], [s.fieldL - 2, s.fieldTop - 2], [s.fieldR + 2, s.fieldTop - 2],
    [s.fieldR + 2, foot]], DIM, { width: 2, blur: 0 });

  h.rows.forEach((row, y) => {
    for (let x = 0; x < s.cols; x++) {
      if (row[x] !== '.') brick(ctx, row[x], s.fieldL + x * s.brickW, s.brickTop + y * s.brickH, s.brickW, s.brickH);
    }
  });

  for (const ev of f.recent) {
    if (ev.kind !== 'note' || ev.player !== p || ev.age >= BREAK_MS) continue;
    const k = ev.age / BREAK_MS, grow = 1 + 0.5 * k;
    const bw = (s.brickW - 4) * grow, bh = (s.brickH - 4) * grow;
    ctx.save();
    ctx.globalAlpha *= 1 - k;
    box(ctx, ev.x - p * s.half - bw / 2, ev.y - bh / 2, bw, bh, INK, { width: 1.5, blur: 10 });
    ctx.restore();
  }

  for (const [x, y, k] of h.capsules) capsule(ctx, x, y, k, s);
  for (const [x, y] of h.shots) stroke(ctx, [[x, y], [x, y + 9]], color, { width: 2, blur: 8 });

  paddle(ctx, h.pad[0], h.pad[1], s, color, h.laser > 0);
  const blink = h.resting && Math.floor(f.t / 220) % 2;
  for (const [x, y] of h.balls) {
    circle(ctx, x, y, s.ballR, color, { width: 1.5, blur: 12, fill: blink ? 0.3 : 0.9 });
  }

  // The tally along the bottom: bricks left, then any effect running, and
  // alone, the balls left.
  const y = s.h - 10;
  if (f.solo) {
    for (let i = 0; i < s.lives; i++) heart(ctx, s.fieldL + 8 + i * 22, y, 7, color, { lost: i >= (h.lives ?? 0) });
    text(ctx, 'BRICKS', s.fieldR - 30, y, { size: 12, color: MUTE, spacing: 2, align: 'right' });
    text(ctx, String(h.left), s.fieldR, y, { size: 14, weight: 700, color: INK, align: 'right' });
  } else {
    text(ctx, `BRICKS ${h.left}`, s.fieldL, y, { size: 12, color, spacing: 2, align: 'left', blur: 4 });
  }
  const effects = [];
  if (h.wide) effects.push('WIDE');
  if (h.laser) effects.push('LASER');
  if (effects.length) text(ctx, effects.join(' · '), s.half / 2, y, { size: 12, color: ACCENT, spacing: 2 });

  if (h.left === 0) {
    const my = s.brickTop + (s.rows * s.brickH) / 2;
    ctx.fillStyle = 'rgba(12, 11, 22, 0.7)';
    ctx.fillRect(s.fieldL, my - 26, s.fieldR - s.fieldL, 52);
    text(ctx, 'CLEARED', s.half / 2, my, { size: 24, weight: 700, color, spacing: 4, blur: 6 });
  }
  ctx.restore();
}

export function draw(ctx, v, f) {
  const s = f.setup;
  if (v.solo) {
    half(ctx, v.halves[0], 0, { ...f, solo: true });
    return;
  }
  stroke(ctx, [[s.half, 0], [s.half, s.h]], DIM, { dash: [10, 14], blur: 0 });
  v.halves.forEach((h, p) => half(ctx, h, p, f));
}

// icon draws the game's emblem for a washing machine's window: centred
// on the origin, within radius r, at time t (ms), in color for its
// linework.  The caller has already clipped to the window and will
// rotate it.
//
// Here it's two rows of bricks with a gap knocked in them, and a ball
// rebounding between the gap and a paddle below.
export function icon(ctx, r, t, color) {
  const k = r / 40;
  ctx.save();
  ctx.scale(k, k);
  const bw = 15, bh = 9;
  const opts = { width: 2 / k, blur: 6, fill: 0.18 };
  for (const [y, gap] of [[-29, null], [-19, 0]]) {
    for (let i = -2; i <= 1; i++) {
      if (i === gap) continue;
      box(ctx, i * bw + 1.5, y, bw - 3, bh - 2, color, opts);
    }
  }
  solid(ctx, -14, 20, 28, 4, color, { blur: 10 });
  const u = (t % 1400) / 1400, tri = 1 - Math.abs(2 * u - 1);
  const bx = 3 + 4.5 * tri, by = 16.5 - 28 * tri;
  solid(ctx, bx - 3, by - 3, 6, 6, ACCENT, { blur: 12 });
  ctx.restore();
}
