// Antivirus: draws the game's view, two bottles side by side, player 0
// left.  The bottles' sizes and places, the starting viruses and the
// capsule queue come from the round's setup.
//
// A bottle's rows are two characters a cell: '..' is empty; a capital and
// '.' a virus of that color; a small letter a capsule half of that color,
// then which end of its capsule it is ('(' left, ')' right, 'n' top, 'u'
// bottom, or '.' if it's alone).  '*' second marks a cell about to clear.

import { PLAYER, INK, DIM, MUTE, BG, circle, stroke, text } from '../style.js';

// HUES are the three colors, by letter, kept clear of the players' pink
// and cyan.  Each also has its own glyph shape, so color isn't the only
// tell.
const HUES = { a: '#f2b35b', g: '#62d957', v: '#a77bff' };

const PREVIEW = 24;
const CLEAR_MS = 400;

// polygon traces a closed path through points, each [x, y].
function polygon(ctx, pts) {
  ctx.beginPath();
  ctx.moveTo(...pts[0]);
  for (const p of pts.slice(1)) ctx.lineTo(...p);
  ctx.closePath();
}

// shape traces color c's emblem, a triangle, a diamond or a hexagon, of
// radius r about (x, y).
function shape(ctx, c, x, y, r) {
  const n = { a: 3, g: 4, v: 6 }[c];
  const pts = [];
  for (let i = 0; i < n; i++) {
    const ang = -Math.PI / 2 + i * 2 * Math.PI / n;
    pts.push([x + Math.cos(ang) * r, y + Math.sin(ang) * r]);
  }
  polygon(ctx, pts);
}

// virus draws a virus of color c centered at (x, y), cell size s: its
// color's emblem with a dark eye and spines out from each corner,
// wobbling on its own beat.
function virus(ctx, c, x, y, s, t, seed, { dim = false } = {}) {
  const hue = HUES[c];
  const n = { a: 3, g: 4, v: 6 }[c];
  const beat = t / 260 + seed * 1.7;
  const r = s * (0.3 + 0.025 * Math.sin(beat * 1.3));
  const tilt = 0.18 * Math.sin(beat);
  ctx.save();
  ctx.translate(x, y);
  ctx.rotate(tilt);
  ctx.strokeStyle = hue;
  ctx.fillStyle = hue;
  ctx.lineWidth = 2;
  ctx.lineJoin = 'round';
  ctx.lineCap = 'round';
  ctx.shadowColor = hue;
  ctx.shadowBlur = dim ? 0 : 8;
  if (dim) ctx.globalAlpha *= 0.5;
  shape(ctx, c, 0, 0, r);
  const a = ctx.globalAlpha;
  ctx.globalAlpha = a * 0.28;
  ctx.fill();
  ctx.globalAlpha = a;
  ctx.stroke();
  ctx.beginPath();
  for (let i = 0; i < n; i++) {
    const ang = -Math.PI / 2 + i * 2 * Math.PI / n;
    const reach = r * (1.5 + 0.12 * Math.sin(beat * 2 + i));
    ctx.moveTo(Math.cos(ang) * r, Math.sin(ang) * r);
    ctx.lineTo(Math.cos(ang) * reach, Math.sin(ang) * reach);
  }
  ctx.stroke();
  ctx.shadowBlur = 0;
  ctx.fillStyle = BG;
  ctx.beginPath();
  ctx.arc(0, r * 0.05, r * 0.36, 0, Math.PI * 2);
  ctx.fill();
  ctx.fillStyle = hue;
  ctx.beginPath();
  ctx.arc(r * 0.1 * Math.sin(beat * 0.7), r * 0.05, r * 0.15, 0, Math.PI * 2);
  ctx.fill();
  ctx.restore();
}

// half draws a capsule half of color c in the cell at (x, y), size s,
// rounded at its end of the capsule ('(', ')', 'n', 'u'; '.' is rounded
// all round) and square where it meets its partner.  A small emblem of its
// color sits inside.
function half(ctx, c, link, x, y, s, { alpha = 1, glowing = 8 } = {}) {
  const hue = HUES[c];
  const m = 2.5, r = (s - 2 * m) / 2;
  const l = x + m, tp = y + m, rt = x + s - m, bt = y + s - m;
  // Each corner is square if it's on the partner's side, and joined
  // halves reach across the gap between cells to meet.
  const up = link === 'u', right = link === '(', down = link === 'n', left = link === ')';
  const sq = { tl: up || left, tr: up || right, br: down || right, bl: down || left };
  const L = left ? x : l, R = right ? x + s : rt;
  const T = up ? y : tp, B = down ? y + s : bt;
  ctx.save();
  ctx.globalAlpha *= alpha;
  ctx.beginPath();
  ctx.roundRect(L, T, R - L, B - T, [sq.tl ? 2 : r, sq.tr ? 2 : r, sq.br ? 2 : r, sq.bl ? 2 : r]);
  const a = ctx.globalAlpha;
  ctx.globalAlpha = a * 0.3;
  ctx.fillStyle = hue;
  ctx.fill();
  ctx.globalAlpha = a;
  ctx.strokeStyle = hue;
  ctx.lineWidth = 2;
  ctx.shadowColor = hue;
  ctx.shadowBlur = glowing;
  ctx.stroke();
  ctx.shadowBlur = 0;
  shape(ctx, c, x + s / 2, y + s / 2 + (c === 'a' ? 1 : 0), s * 0.15);
  ctx.fillStyle = hue;
  ctx.fill();
  ctx.restore();
}

// bottle outlines player p's bottle, with a neck over the middle where
// capsules come in.
function bottle(ctx, x0, top, wide, tall, s, cols, color) {
  const n0 = x0 + (cols / 2 - 1) * s, n1 = x0 + (cols / 2 + 1) * s, g = 5;
  ctx.fillStyle = BG;
  ctx.fillRect(x0, top, wide, tall);
  ctx.save();
  ctx.globalAlpha = 0.7;
  stroke(ctx, [
    [n0 - g, top - 18], [n0 - g, top - g], [x0 - g, top - g], [x0 - g, top + tall + g],
    [x0 + wide + g, top + tall + g], [x0 + wide + g, top - g], [n1 + g, top - g], [n1 + g, top - 18],
  ], color, { width: 1.5, blur: 6 });
  ctx.restore();
}

function well(ctx, b, p, f) {
  const { cols, rows, square: s, top, start, queue, flashTicks } = f.setup;
  const x0 = f.setup.bottleX[p], color = PLAYER[p];
  const wide = cols * s, tall = rows * s;
  const cx = x => x0 + x * s, cy = y => top + y * s;

  bottle(ctx, x0, top, wide, tall, s, cols, color);

  // Where a virus has been purged, a faint mark stays.
  start.forEach((row, y) => {
    for (let x = 0; x < cols; x++) {
      if (row[2 * x] === '.' || b.rows[y][2 * x] === row[2 * x]) continue;
      const mx = cx(x) + s / 2, my = cy(y) + s / 2, k = s * 0.12;
      stroke(ctx, [[mx - k, my - k], [mx + k, my + k]], DIM, { width: 1.5, blur: 0 });
      stroke(ctx, [[mx - k, my + k], [mx + k, my - k]], DIM, { width: 1.5, blur: 0 });
    }
  });

  const blink = Math.floor(f.t / 70) % 2 === 0;
  b.rows.forEach((row, y) => {
    for (let x = 0; x < cols; x++) {
      const c = row[2 * x], mark = row[2 * x + 1];
      if (c === '.') continue;
      const doomed = mark === '*';
      if (doomed) {
        ctx.save();
        ctx.globalAlpha = blink ? 0.9 : 0.35;
        ctx.fillStyle = INK;
        ctx.shadowColor = INK;
        ctx.shadowBlur = 14;
        ctx.fillRect(cx(x) + 6, cy(y) + 6, s - 12, s - 12);
        ctx.restore();
      }
      const low = c.toLowerCase();
      if (c !== low) virus(ctx, low, cx(x) + s / 2, cy(y) + s / 2, s, f.t, x * 3 + y * 5);
      else half(ctx, c, doomed ? '.' : mark, cx(x), cy(y), s);
    }
  });

  for (const ev of f.recent) {
    if (ev.kind !== 'cleared' || ev.player !== p || ev.age >= CLEAR_MS) continue;
    const k = ev.age / CLEAR_MS;
    ctx.save();
    ctx.globalAlpha = 1 - k;
    circle(ctx, ev.x, ev.y, s * (0.5 + 2.5 * k), INK, { width: 2, blur: 14 });
    ctx.restore();
  }

  if (b.capsule) {
    const [[x1, y1], [x2, y2]] = b.capsule.cells;
    const link = (dx, dy) => dx > 0 ? '(' : dx < 0 ? ')' : dy > 0 ? 'n' : 'u';
    half(ctx, b.capsule.colors[0], link(x2 - x1, y2 - y1), cx(x1), cy(y1), s, { glowing: 14 });
    half(ctx, b.capsule.colors[1], link(x1 - x2, y1 - y2), cx(x2), cy(y2), s, { glowing: 14 });
  }

  // Junk on its way, as loose halves waiting above the bottle's inner
  // shoulder.
  const inner = p === 0 ? x0 + wide + 14 : x0 - 14 - s * 0.7;
  [...b.pending].forEach((c, i) => {
    const bob = 2 * Math.sin(f.t / 150 + i);
    half(ctx, c, '.', inner, top + 8 + i * s * 0.8 + bob, s * 0.7);
  });
  if (b.pending.length) {
    const ax = inner + s * 0.35, ay = top + 14 + b.pending.length * s * 0.8;
    stroke(ctx, [[ax - 5, ay], [ax, ay + 6], [ax + 5, ay]], MUTE, { width: 1.5, blur: 0 });
  }

  // Beside the bottle: the next capsule and the viruses left.
  const px = p === 0 ? x0 - 50 - 2 * PREVIEW : x0 + wide + 50;
  const mid = px + PREVIEW;
  text(ctx, 'NEXT', mid, top + 10, { size: 13, color: MUTE, spacing: 3 });
  const nx = queue.slice(2 * b.next, 2 * b.next + 2);
  half(ctx, nx[0], '(', px, top + 30, PREVIEW);
  half(ctx, nx[1], ')', px + PREVIEW, top + 30, PREVIEW);

  text(ctx, 'VIRUSES', mid, top + 110, { size: 13, color: MUTE, spacing: 3 });
  text(ctx, String(b.viruses), mid, top + 146, { size: 36, weight: 700, color: b.viruses ? INK : color, blur: 8 });
  if (f.me === p) text(ctx, 'YOU', mid, top + 200, { size: 13, color, spacing: 3 });

  if (b.flash > 0) {
    ctx.save();
    ctx.globalAlpha = Math.min(1, b.flash / 20);
    const rise = (flashTicks - b.flash) * 0.6;
    text(ctx, `+${b.sent} SENT`, x0 + wide / 2, top + tall / 3 - rise,
      { size: 26, weight: 700, color: INK, blur: 8, spacing: 2 });
    ctx.restore();
  }

  const banner = b.out ? ['OVERRUN', INK] : b.viruses === 0 ? ['PURGED', color] : null;
  if (banner) {
    ctx.fillStyle = 'rgba(12, 11, 22, 0.7)';
    ctx.fillRect(x0, top + tall / 2 - 30, wide, 60);
    text(ctx, banner[0], x0 + wide / 2, top + tall / 2, { size: 24, weight: 700, color: banner[1], spacing: 4, blur: 6 });
  }
}

export function draw(ctx, v, f) {
  v.bottles.forEach((b, p) => well(ctx, b, p, f));
}

// icon draws the game's emblem for a washing machine's window: centred
// on the origin, within radius r, at time t (ms), in color for its
// linework.  The caller has already clipped to the window and will
// rotate it.
//
// Here it's a two-coloured capsule tumbling toward a virus, spines out
// and eye roving.
export function icon(ctx, r, t, color) {
  const k = r / 40;
  ctx.save();
  ctx.scale(k, k);
  ctx.save();
  ctx.translate(-8, -9);
  ctx.rotate(-0.6);
  const hw = 15, hh = 8.5;
  ctx.lineWidth = 2 / k;
  ctx.shadowBlur = 8;
  for (const [side, alpha] of [[-1, 0.4], [1, 0.1]]) {
    ctx.beginPath();
    ctx.roundRect(side < 0 ? -hw : 0, -hh, hw, 2 * hh, side < 0 ? [hh, 1, 1, hh] : [1, hh, hh, 1]);
    ctx.save();
    ctx.globalAlpha *= alpha;
    ctx.fillStyle = color;
    ctx.fill();
    ctx.restore();
    ctx.strokeStyle = color;
    ctx.shadowColor = color;
    ctx.stroke();
  }
  ctx.restore();
  virus(ctx, 'a', 14, 14, 30, t, 0);
  ctx.restore();
}
