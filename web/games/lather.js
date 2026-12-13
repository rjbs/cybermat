// Lather: draws the game's view, two halves side by side, player 0 left,
// or in a solo round player 0's alone.  Each half is in its own
// coordinates, drawn `half` to the right for player 1; the field's sizes
// come from the round's setup.
//
// A half's rows are its board, top to bottom, a character a bubble: '.'
// empty, or a colour's letter from setup.colors.  Odd rows are a
// character shorter and sit half a bubble right.  Popped and fell are
// the bubbles the last clearing shot took, [x, y, colour index], ago
// ticks back.

import { PLAYER, INK, DIM, MUTE, ACCENT, box, circle, solid, stroke, text } from '../style.js';

// HUES are the bubble colours, by letter, kept clear of the players' pink
// and cyan.  Each has its own glyph too, so colour isn't the only tell.
const HUES = { o: '#ff7a45', y: '#f2dc4f', g: '#5ee06a', b: '#5c86ff', w: '#e9e6ff' };

// GUIDE is how long the aiming line is.
const GUIDE = 96;
const TICK_MS = 1000 / 60;

// glyph draws colour c's mark at (x, y), r across: a triangle, a plus, a
// diamond, a ring or a four-point sparkle.
function glyph(ctx, c, x, y, r) {
  const hue = HUES[c];
  ctx.save();
  ctx.fillStyle = hue;
  ctx.strokeStyle = hue;
  ctx.lineWidth = Math.max(1.5, r * 0.32);
  ctx.lineCap = 'round';
  ctx.beginPath();
  switch (c) {
    case 'o':
      ctx.moveTo(x, y - r);
      ctx.lineTo(x + r * 0.9, y + r * 0.65);
      ctx.lineTo(x - r * 0.9, y + r * 0.65);
      ctx.closePath();
      ctx.fill();
      break;
    case 'y':
      ctx.moveTo(x - r, y);
      ctx.lineTo(x + r, y);
      ctx.moveTo(x, y - r);
      ctx.lineTo(x, y + r);
      ctx.stroke();
      break;
    case 'g':
      ctx.moveTo(x, y - r);
      ctx.lineTo(x + r * 0.8, y);
      ctx.lineTo(x, y + r);
      ctx.lineTo(x - r * 0.8, y);
      ctx.closePath();
      ctx.fill();
      break;
    case 'b':
      ctx.arc(x, y, r * 0.72, 0, Math.PI * 2);
      ctx.stroke();
      break;
    default: {
      const k = r * 0.28;
      ctx.moveTo(x, y - r * 1.05);
      ctx.lineTo(x + k, y - k);
      ctx.lineTo(x + r * 1.05, y);
      ctx.lineTo(x + k, y + k);
      ctx.lineTo(x, y + r * 1.05);
      ctx.lineTo(x - k, y + k);
      ctx.lineTo(x - r * 1.05, y);
      ctx.lineTo(x - k, y - k);
      ctx.closePath();
      ctx.fill();
    }
  }
  ctx.restore();
}

// bubble draws a bubble of colour c at (x, y), radius r: a lit rim over a
// faint fill, a sheen at its upper left, and its colour's glyph.
function bubble(ctx, c, x, y, r, { glowing = 6, alpha = 1 } = {}) {
  const hue = HUES[c];
  if (!hue) return;
  ctx.save();
  ctx.globalAlpha *= alpha;
  circle(ctx, x, y, r - 1.5, hue, { width: 2, blur: glowing, fill: 0.16 });
  ctx.save();
  ctx.globalAlpha *= 0.45;
  ctx.strokeStyle = INK;
  ctx.lineWidth = 1.5;
  ctx.lineCap = 'round';
  ctx.beginPath();
  ctx.arc(x, y, r * 0.66, Math.PI * 1.08, Math.PI * 1.42);
  ctx.stroke();
  ctx.restore();
  glyph(ctx, c, x, y + (c === 'o' ? r * 0.06 : 0), r * 0.36);
  ctx.restore();
}

// cell is the middle of the bubble in row r, column c, with the ceiling
// at top.
function cell(s, top, r, c) {
  return [s.fieldL + s.r + c * 2 * s.r + (r % 2) * s.r, top + s.r + r * s.rowH];
}

// launcher draws player p's launcher: a dome at the bottom, its barrel
// turned to aim (degrees anticlockwise from rightward), and a short guide
// line out along it.
function launcher(ctx, s, aim, color, guide) {
  const x = s.launchX, y = s.launchY, a = aim * Math.PI / 180;
  const dx = Math.cos(a), dy = -Math.sin(a);
  if (guide) {
    ctx.save();
    ctx.globalAlpha *= 0.55;
    stroke(ctx, [[x + dx * (s.r + 6), y + dy * (s.r + 6)], [x + dx * (s.r + GUIDE), y + dy * (s.r + GUIDE)]],
      color, { width: 1.5, blur: 4, dash: [4, 7] });
    ctx.restore();
  }
  const bw = s.r * 0.55, bl = s.r + 14;
  const nx = -dy, ny = dx;
  stroke(ctx, [
    [x + nx * bw, y + ny * bw], [x + nx * bw * 0.7 + dx * bl, y + ny * bw * 0.7 + dy * bl],
    [x - nx * bw * 0.7 + dx * bl, y - ny * bw * 0.7 + dy * bl], [x - nx * bw, y - ny * bw],
  ], color, { width: 2, blur: 8 });
  const base = s.r + 10;
  stroke(ctx, Array.from({ length: 13 }, (_, i) => {
    const t = Math.PI + (i / 12) * Math.PI;
    return [x + Math.cos(t) * base, y + 14 + Math.sin(t) * base * 0.7];
  }), color, { width: 2, blur: 6 });
  stroke(ctx, [[x - base - 8, y + 14], [x + base + 8, y + 14]], color, { width: 2, blur: 6 });
}

function half(ctx, h, p, f) {
  const s = f.setup, color = PLAYER[p];
  const top = s.fieldTop + h.drop * s.rowH;
  const line = s.fieldTop + s.rows * s.rowH + (2 * s.r - s.rowH);
  ctx.save();
  ctx.translate(p * s.half, 0);

  // The walls, and the ceiling, with what it has come down marked off
  // above it.
  const foot = s.launchY + 30;
  stroke(ctx, [[s.fieldL - 3, foot], [s.fieldL - 3, s.fieldTop - 3], [s.fieldR + 3, s.fieldTop - 3],
    [s.fieldR + 3, foot]], DIM, { width: 2, blur: 0 });
  if (h.drop > 0) {
    ctx.save();
    ctx.beginPath();
    ctx.rect(s.fieldL, s.fieldTop, s.fieldR - s.fieldL, top - s.fieldTop);
    ctx.clip();
    ctx.globalAlpha *= 0.6;
    for (let x = s.fieldL - (top - s.fieldTop); x < s.fieldR; x += 14) {
      stroke(ctx, [[x, top], [x + (top - s.fieldTop), s.fieldTop]], DIM, { width: 1, blur: 0 });
    }
    ctx.restore();
  }
  stroke(ctx, [[s.fieldL - 3, top], [s.fieldR + 3, top]], MUTE, { width: 2, blur: 4 });

  // The line, brighter as the board nears it.
  const deepest = h.rows.length - 1;
  const near = deepest < 0 ? 0 : Math.max(0, 1 - (s.rows - h.drop - 1 - deepest) / 3);
  ctx.save();
  ctx.globalAlpha *= 0.35 + 0.65 * near;
  stroke(ctx, [[s.fieldL, line], [s.fieldR, line]], ACCENT, { width: 1.5, blur: 6 * near, dash: [8, 8] });
  ctx.restore();

  h.rows.forEach((row, r) => {
    for (let c = 0; c < row.length; c++) {
      if (row[c] === '.') continue;
      const [x, y] = cell(s, top, r, c);
      bubble(ctx, row[c], x, y, s.r);
    }
  });

  // What the last clearing shot took: popped bubbles burst into rings,
  // and fallen ones drop away, both fading.
  const k = h.ago / s.recent;
  if (k < 1 && h.popped) {
    for (const [x, y, ci] of h.popped) {
      ctx.save();
      ctx.globalAlpha *= 1 - k;
      circle(ctx, x, y, s.r * (0.9 + 0.8 * k), HUES[s.colors[ci]], { width: 2 * (1 - k) + 0.5, blur: 10 });
      ctx.restore();
    }
    for (const [x, y, ci] of h.fell ?? []) {
      bubble(ctx, s.colors[ci], x, y + 0.5 * 0.9 * h.ago * h.ago, s.r, { alpha: 1 - k, glowing: 3 });
    }
  }

  for (const ev of f.recent) {
    if (ev.kind !== 'hit' || ev.player !== p || ev.age >= 500) continue;
    const q = ev.age / 500;
    ctx.save();
    ctx.globalAlpha *= 1 - q;
    circle(ctx, ev.x - p * s.half, ev.y, s.r * (1 + 2.5 * q), INK, { width: 1.5, blur: 10 });
    ctx.restore();
  }

  if (h.shot) bubble(ctx, h.shotColor, h.shot[0], h.shot[1], s.r, { glowing: 12 });

  launcher(ctx, s, h.aim, color, !h.out);
  if (!h.shot && !h.out) {
    // A bubble waiting too long blinks as it nears firing itself.
    const hurry = h.loaded && h.idle > s.autoFire - 2 * 60;
    const blink = hurry && Math.floor(f.t / 140) % 2 === 0;
    bubble(ctx, h.cur, s.launchX, s.launchY, s.r, { glowing: blink ? 18 : 10, alpha: h.loaded ? 1 : 0.5 });
    if (h.loaded) {
      const left = 1 - h.idle / s.autoFire;
      if (left < 0.4) {
        ctx.save();
        ctx.strokeStyle = ACCENT;
        ctx.lineWidth = 2;
        ctx.beginPath();
        ctx.arc(s.launchX, s.launchY, s.r + 4, -Math.PI / 2, -Math.PI / 2 + left * 2 * Math.PI);
        ctx.stroke();
        ctx.restore();
      }
    }
  }

  // Beside the launcher, the bubble after; beside the walls, the shots to
  // the ceiling coming down, and junk on its way.
  const nx = s.launchX - 76, ny = s.launchY + 14;
  text(ctx, 'NEXT', nx, ny - 30, { size: 11, color: MUTE, spacing: 2 });
  bubble(ctx, h.next, nx, ny, s.r * 0.7, { glowing: 4 });

  const outer = p === 0 ? s.fieldL - 22 : s.fieldR + 22;
  const inner = p === 0 ? s.fieldR + 22 : s.fieldL - 22;
  const due = s.dropEvery - (h.shots % s.dropEvery);
  for (let i = 0; i < s.dropEvery; i++) {
    const py = top + 8 + i * 13;
    if (i < due) solid(ctx, outer - 4, py, 8, 5, i === 0 && due === 1 ? ACCENT : MUTE, { blur: 0 });
    else box(ctx, outer - 4, py, 8, 5, DIM, { width: 1, blur: 0 });
  }
  for (let i = 0; i < h.pending; i++) {
    const bob = 2 * Math.sin(f.t / 150 + i);
    circle(ctx, inner, s.fieldTop + 14 + i * 22 + bob, 8, INK, { width: 1.5, blur: 6, fill: 0.2 });
  }
  if (h.pending) {
    const ay = s.fieldTop + 14 + h.pending * 22;
    stroke(ctx, [[inner - 5, ay - 3], [inner, ay + 3], [inner + 5, ay - 3]], MUTE, { width: 1.5, blur: 0 });
  }

  const y = s.h - 10;
  if (f.solo) {
    text(ctx, 'BUBBLES', s.fieldR - 30, y, { size: 12, color: MUTE, spacing: 2, align: 'right' });
    text(ctx, String(h.left), s.fieldR, y, { size: 14, weight: 700, color: INK, align: 'right' });
  } else {
    text(ctx, `BUBBLES ${h.left}`, s.fieldL, y, { size: 12, color, spacing: 2, align: 'left', blur: 4 });
  }
  if (f.me === p && !f.solo) text(ctx, 'YOU', s.fieldR, y, { size: 12, color, spacing: 3, align: 'right' });

  if (h.flash > 0) {
    ctx.save();
    ctx.globalAlpha *= Math.min(1, h.flash / 20);
    const rise = (s.flashTicks - h.flash) * 0.6;
    text(ctx, `+${h.sent} SENT`, s.launchX, line - 60 - rise, { size: 24, weight: 700, color: INK, blur: 8, spacing: 2 });
    ctx.restore();
  }

  const banner = h.out ? ['OVERFLOW', INK] : h.left === 0 ? ['CLEARED', color] : null;
  if (banner) {
    const my = (s.fieldTop + line) / 2;
    ctx.fillStyle = 'rgba(12, 11, 22, 0.7)';
    ctx.fillRect(s.fieldL, my - 28, s.fieldR - s.fieldL, 56);
    text(ctx, banner[0], s.launchX, my, { size: 24, weight: 700, color: banner[1], spacing: 4, blur: 6 });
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
// Here it's a cluster of bubbles hanging from a ceiling, and one rising
// from a launcher below to join them.
export function icon(ctx, r, t, color) {
  const k = r / 40;
  ctx.save();
  ctx.scale(k, k);
  const br = 6.5, rh = br * Math.sqrt(3);
  const opts = { width: 2 / k, blur: 6, fill: 0.18 };
  stroke(ctx, [[-26, -30], [26, -30]], color, { width: 2 / k, blur: 4 });
  for (const [row, cols] of [[0, [-3, -1, 1, 3]], [1, [-2, 0, 2]], [2, [-1, 1]]]) {
    for (const c of cols) {
      if (row === 2 && c === 1) continue;
      circle(ctx, c * br, -30 + br + row * rh, br - 0.8, color, opts);
    }
  }
  const u = (t % 1600) / 1600;
  const rise = Math.min(1, u / 0.7);
  const by = 22 - (22 - (-30 + br + 2 * rh)) * rise, bx = br * rise;
  ctx.save();
  ctx.globalAlpha *= u < 0.85 ? 1 : 1 - (u - 0.85) / 0.15;
  circle(ctx, bx, by, br - 0.8, ACCENT, { width: 2 / k, blur: 10, fill: 0.35 });
  ctx.restore();
  stroke(ctx, [[-12, 30], [-12 * 0.6, 24], [12 * 0.6, 24], [12, 30]], color, { width: 2 / k, blur: 6 });
  stroke(ctx, [[-3, 24], [-2, 17], [2, 17], [3, 24]], color, { width: 2 / k, blur: 6 });
  ctx.restore();
}
