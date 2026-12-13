// Recall: draws the game's view, two boards of cards side by side, player
// 0 left.  The boards' sizes and places, and the timings the cards turn
// and show by, come from the round's setup.
//
// A card face down shows a faint circuit; face up, a glyph in neutral
// ink.  A pair found lights in its player's color, then stays behind as a
// dim ghost once taken.  A card turning is squashed across to nothing and
// back, its face appearing halfway.
//
// Alone, only player 0's board is drawn: while it's shown to be memorized,
// a draining bar runs over it, and their misses left are hearts.

import { PLAYER, INK, DIM, MUTE, ACCENT, BG, GRID, box, solid, stroke, circle, text, heart } from '../style.js';

// polar is the point at angle a (in turns, 0 straight up, clockwise) and
// radius r from (x, y).
function polar(x, y, r, a) {
  const t = (a - 0.25) * 2 * Math.PI;
  return [x + Math.cos(t) * r, y + Math.sin(t) * r];
}

function ring(n, r, x, y, turn = 0) {
  return Array.from({ length: n }, (_, i) => polar(x, y, r, turn + i / n));
}

// GLYPHS draws each face, by number, centered on (x, y) within radius r.
// Each is meant to be told from the rest by its shape alone.
const GLYPHS = [
  // ring: two circles, one inside the other
  (ctx, x, y, r, c, o) => {
    circle(ctx, x, y, r * 0.85, c, o);
    circle(ctx, x, y, r * 0.38, c, o);
  },
  // triangle, point up
  (ctx, x, y, r, c, o) => stroke(ctx, ring(3, r, x, y + r * 0.15), c, { ...o, close: true }),
  // diamond, with a dot in it
  (ctx, x, y, r, c, o) => {
    stroke(ctx, [[x, y - r], [x + r * 0.68, y], [x, y + r], [x - r * 0.68, y]], c, { ...o, close: true });
    circle(ctx, x, y, r * 0.12, c, { ...o, fill: 1 });
  },
  // cross, a diagonal X
  (ctx, x, y, r, c, o) => {
    const d = r * 0.75;
    stroke(ctx, [[x - d, y - d], [x + d, y + d]], c, o);
    stroke(ctx, [[x + d, y - d], [x - d, y + d]], c, o);
  },
  // star of five points
  (ctx, x, y, r, c, o) => {
    const pts = [];
    for (let i = 0; i < 10; i++) pts.push(polar(x, y + r * 0.08, i % 2 ? r * 0.42 : r, i / 10));
    stroke(ctx, pts, c, { ...o, close: true });
  },
  // wave: two sine waves, one over the other
  (ctx, x, y, r, c, o) => {
    for (const dy of [-r * 0.36, r * 0.36]) {
      const pts = [];
      for (let i = 0; i <= 24; i++) {
        const u = i / 24;
        pts.push([x - r + 2 * r * u, y + dy + Math.sin(u * 3 * Math.PI) * r * 0.28]);
      }
      stroke(ctx, pts, c, o);
    }
  },
  // bolt of lightning
  (ctx, x, y, r, c, o) => {
    const pts = [[0.3, -1], [-0.45, 0.12], [0.02, 0.12], [-0.3, 1], [0.45, -0.18], [-0.02, -0.18]];
    stroke(ctx, pts.map(([u, v]) => [x + u * r, y + v * r]), c, { ...o, close: true });
  },
  // eye: an almond with a pupil
  (ctx, x, y, r, c, o) => {
    const top = [], bottom = [];
    for (let i = 0; i <= 20; i++) {
      const u = i / 20, px = x - r + 2 * r * u, h = Math.sin(u * Math.PI) * r * 0.62;
      top.push([px, y - h]);
      bottom.push([px, y + h]);
    }
    stroke(ctx, top, c, o);
    stroke(ctx, bottom, c, o);
    circle(ctx, x, y, r * 0.26, c, { ...o, fill: 1 });
  },
];

function glyph(ctx, face, x, y, r, color, { width = 2.5, blur = 8 } = {}) {
  (GLYPHS[face] ?? GLYPHS[0])(ctx, x, y, r, color, { width, blur });
}

// back draws the back of a card w by h centered on (0, 0): a frame and a
// faint trace of circuitry.
function back(ctx, w, h) {
  box(ctx, -w / 2, -h / 2, w, h, DIM, { width: 1.5, blur: 0, fill: 0.25 });
  const iw = w / 2 - 9, ih = h / 2 - 9;
  ctx.save();
  ctx.globalAlpha *= 0.9;
  box(ctx, -iw, -ih, iw * 2, ih * 2, GRID, { width: 1, blur: 0 });
  const o = { width: 1, blur: 0 };
  stroke(ctx, [[-iw, -ih * 0.45], [-iw * 0.35, -ih * 0.45], [-iw * 0.12, -ih * 0.2]], DIM, o);
  stroke(ctx, [[iw, ih * 0.45], [iw * 0.35, ih * 0.45], [iw * 0.12, ih * 0.2]], DIM, o);
  stroke(ctx, [[0, -ih], [0, -ih * 0.55]], DIM, o);
  stroke(ctx, [[0, ih], [0, ih * 0.55]], DIM, o);
  stroke(ctx, [[-iw * 0.25, 0], [0, -iw * 0.25], [iw * 0.25, 0], [0, iw * 0.25]], DIM, { ...o, close: true });
  for (const [px, py] of [[-iw * 0.12, -ih * 0.2], [iw * 0.12, ih * 0.2], [0, -ih * 0.55], [0, ih * 0.55]]) {
    circle(ctx, px, py, 2, DIM, { width: 1, blur: 0 });
  }
  ctx.restore();
}

// face draws the face of a card w by h centered on (0, 0), showing glyph
// f: lit in the player's color if it has just made a pair, edged in amber
// if it's a miss.
function face(ctx, w, h, f, color, shown) {
  const edge = shown === 'match' ? color : shown === 'miss' ? ACCENT : MUTE;
  box(ctx, -w / 2, -h / 2, w, h, edge, { width: shown ? 2 : 1.5, blur: shown ? 8 : 3, fill: 0.08 });
  ctx.fillStyle = BG;
  ctx.fillRect(-w / 2 + 2, -h / 2 + 2, w - 4, h - 4);
  glyph(ctx, f, 0, 0, Math.min(w, h) * 0.32, shown === 'match' ? color : INK);
}

function card(ctx, c, x, y, s, color, shown) {
  const { cardW: w, cardH: h, flipTicks } = s;
  if (c.s === 'taken') {
    // A ghost of the pair, after a moment's glow.
    const fresh = Math.max(0, 1 - c.t / 30);
    const a = ctx.globalAlpha;
    ctx.save();
    ctx.globalAlpha = a * (0.12 + 0.8 * fresh);
    box(ctx, x - w / 2, y - h / 2, w, h, color, { width: 1, blur: 12 * fresh, fill: 0.25 * fresh });
    ctx.globalAlpha = a * (0.22 + 0.68 * fresh);
    glyph(ctx, c.f, x, y, Math.min(w, h) * 0.32, color, { width: 1.5, blur: 2 + 10 * fresh });
    ctx.restore();
    return;
  }
  let k = 1, up = c.s === 'up';
  if (c.s === 'rising' || c.s === 'falling') {
    const turned = Math.min(1, c.t / flipTicks);
    up = (c.s === 'rising') === turned >= 0.5;
    k = Math.abs(Math.cos(turned * Math.PI));
  }
  ctx.save();
  ctx.translate(x, y);
  ctx.scale(Math.max(0.02, k), 1);
  if (up && c.f >= 0) face(ctx, w, h, c.f, color, c.s === 'up' ? shown : '');
  else back(ctx, w, h);
  ctx.restore();
}

function board(ctx, v, w, p, f) {
  const s = f.setup, color = PLAYER[p];
  const x0 = s.boardX[p], top = s.top;
  const wide = s.cols * s.cardW + (s.cols - 1) * s.gap;
  const tall = s.rows * s.cardH + (s.rows - 1) * s.gap;
  const at = i => [x0 + (i % s.cols) * (s.cardW + s.gap) + s.cardW / 2, top + Math.floor(i / s.cols) * (s.cardH + s.gap) + s.cardH / 2];

  w.cards.forEach((c, i) => card(ctx, c, ...at(i), s, color, w.shown));

  if (w.shown === 'miss') {
    const left = w.wait / s.missShow;
    const ups = w.cards.map((c, i) => [c, i]).filter(([c]) => c.s === 'up');
    for (const [, i] of ups) {
      const [cx, cy] = at(i);
      box(ctx, cx - s.cardW / 2 + 6, cy + s.cardH / 2 - 9, (s.cardW - 12) * left, 3, ACCENT, { width: 1, blur: 6, fill: 1 });
    }
  }

  const [cx, cy] = at(w.cursor.y * s.cols + w.cursor.x);
  const l = cx - s.cardW / 2 - 5, r = cx + s.cardW / 2 + 5, u = cy - s.cardH / 2 - 5, d = cy + s.cardH / 2 + 5;
  const n = 12;
  ctx.save();
  if (w.locked) ctx.globalAlpha *= 0.5;
  for (const [qx, qy, ex, ey] of [[l, u, 1, 1], [r, u, -1, 1], [l, d, 1, -1], [r, d, -1, -1]]) {
    stroke(ctx, [[qx + ex * n, qy], [qx, qy], [qx, qy + ey * n]], color, { width: 2.5, blur: 8 });
  }
  ctx.restore();

  const mid = x0 + wide / 2;
  if (v.solo) {
    soloHeader(ctx, v, w, x0, wide, top, s, color);
  } else {
    text(ctx, `${w.pairs}`, mid - 8, top - 40, { size: 30, weight: 700, color, blur: 8, align: 'right' });
    text(ctx, `/ ${s.pairs} PAIRS`, mid, top - 36, { size: 13, color: MUTE, spacing: 2, align: 'left' });
  }
  if (f.me === p) {
    text(ctx, 'YOU', mid, top + tall + 26, { size: 13, color, spacing: 3 });
  }
}

// soloHeader draws, over a solo player's board, the pairs taken, or while
// the board is shown to be memorized a bar draining away, and the misses
// left as hearts.
function soloHeader(ctx, v, w, x0, wide, top, s, color) {
  if (v.memorize > 0) {
    text(ctx, 'MEMORIZE', x0, top - 40, { size: 13, color: MUTE, spacing: 3, align: 'left' });
    const gy = top - 18, frac = v.memorize / s.preview;
    stroke(ctx, [[x0, gy], [x0 + wide, gy]], DIM, { width: 4, blur: 0 });
    solid(ctx, x0, gy - 2, frac * wide, 4, color, { blur: 8 });
  } else {
    text(ctx, `${w.pairs}`, x0, top - 40, { size: 30, weight: 700, color, blur: 8, align: 'left' });
    text(ctx, `/ ${s.pairs} PAIRS`, x0 + 26, top - 36, { size: 13, color: MUTE, spacing: 2, align: 'left' });
  }
  const left = v.mistakes ?? 0;
  for (let i = 0; i < v.of; i++) {
    heart(ctx, x0 + wide - 9 - (v.of - 1 - i) * 26, top - 40, 9, color, { lost: i >= left });
  }
}

export function draw(ctx, v, f) {
  v.players.forEach((w, p) => { if (!v.solo || p === 0) board(ctx, v, w, p, f); });
}

// icon draws the game's emblem for a washing machine's window: centred
// on the origin, within radius r, at time t (ms), in color for its
// linework.  The caller has already clipped to the window and will
// rotate it.
//
// Here it's a matched pair of cards, fanned, both showing the star; the
// front one turns over now and then.
export function icon(ctx, r, t, color) {
  const k = r / 40;
  const w = 24, h = 34;
  ctx.save();
  ctx.scale(k, k);
  const turn = (t / 4000) % 1;
  const squash = turn < 0.12 ? Math.abs(Math.cos(turn / 0.12 * Math.PI)) : 1;
  [[-8, -2, -0.22, 1], [9, 3, 0.18, squash]].forEach(([x, y, tilt, sx]) => {
    ctx.save();
    ctx.translate(x, y);
    ctx.rotate(tilt);
    ctx.scale(Math.max(sx, 0.02), 1);
    ctx.fillStyle = BG;
    ctx.fillRect(-w / 2, -h / 2, w, h);
    box(ctx, -w / 2, -h / 2, w, h, color, { width: 2 / k, blur: 6, fill: 0.08 });
    glyph(ctx, 4, 0, 0, 8.5, ACCENT, { width: 1.8 / k, blur: 8 });
    ctx.restore();
  });
  ctx.restore();
}
