// Floodgate: draws the flood view, one shared grid of colored cells with
// each player's territory outlined in their color, growing from opposite
// corners.  Beside each player's corner is their palette, a column of
// swatches; above the grid, a tug-of-war bar of the counts.  The grid's
// size and place, the palettes' places and orders, and the counts to win
// come from the round's setup.
//
// Cells' colors are digits in view.cells.  view.marks says who owns each
// cell ('0', '1'), or for an unowned cell whose selected color would take
// it in: 'a' player 0's, 'b' player 1's, 'c' both.

import { PLAYER, INK, DIM, MUTE, BG, box, stroke, text } from '../style.js';

// HUES are the cells' colors, chosen to stay clear of the two players'
// pink and cyan.
const HUES = ['#e8463a', '#ecd04a', '#5ccf4e', '#3f6cf5', '#a45cf0', '#dcd8c8'];

const PREVIEW = ['a', 'b'];

// edges is the sides of player p's territory that face something else,
// each as [x0, y0, x1, y1] in pixels.
function edges(marks, p, s, x0, y0) {
  const mine = String(p);
  const own = (x, y) => marks[y]?.[x] === mine;
  const out = [];
  marks.forEach((row, y) => {
    for (let x = 0; x < row.length; x++) {
      if (row[x] !== mine) continue;
      const l = x0 + x * s, t = y0 + y * s, r = l + s, b = t + s;
      if (!own(x, y - 1)) out.push([l, t, r, t]);
      if (!own(x + 1, y)) out.push([r, t, r, b]);
      if (!own(x, y + 1)) out.push([l, b, r, b]);
      if (!own(x - 1, y)) out.push([l, t, l, b]);
    }
  });
  return out;
}

function outline(ctx, segs, color, width, blur) {
  ctx.save();
  ctx.strokeStyle = color;
  ctx.lineWidth = width;
  ctx.lineCap = 'square';
  ctx.shadowColor = color;
  ctx.shadowBlur = blur;
  ctx.beginPath();
  for (const [a, b, c, d] of segs) { ctx.moveTo(a, b); ctx.lineTo(c, d); }
  ctx.stroke();
  ctx.restore();
}

function board(ctx, v, f) {
  const { cell: s, x: x0, y: y0 } = f.setup;
  const pulse = 0.5 + 0.5 * Math.sin(f.t / 160);

  v.cells.forEach((row, y) => {
    for (let x = 0; x < row.length; x++) {
      const hue = HUES[+row[x]];
      const m = v.marks[y][x];
      const cx = x0 + x * s, cy = y0 + y * s;
      if (m === '0' || m === '1') {
        ctx.fillStyle = hue;
        ctx.globalAlpha = 0.8;
        ctx.fillRect(cx, cy, s, s);
        ctx.globalAlpha = 1;
      } else {
        box(ctx, cx + 3, cy + 3, s - 6, s - 6, hue, { width: 1, blur: 0, fill: 0.62 });
      }
    }
  });

  // Each territory is outlined boldly in its player's color, dark first so
  // the outline stands off any cell color.  The strokes are clipped to the
  // territory, so that where two meet, both their outlines show.
  for (const p of [0, 1]) {
    ctx.save();
    ctx.beginPath();
    v.marks.forEach((row, y) => {
      for (let x = 0; x < row.length; x++) {
        if (row[x] === String(p)) ctx.rect(x0 + x * s, y0 + y * s, s, s);
      }
    });
    ctx.clip();
    const segs = edges(v.marks, p, s, x0, y0);
    outline(ctx, segs, BG, 10, 0);
    outline(ctx, segs, PLAYER[p], 6, 10);
    ctx.restore();
  }

  // What my selected color would take in, pulsing.
  const me = f.me;
  if (me === 0 || me === 1) {
    v.marks.forEach((row, y) => {
      for (let x = 0; x < row.length; x++) {
        if (row[x] !== PREVIEW[me] && row[x] !== 'c') continue;
        const cx = x0 + x * s, cy = y0 + y * s;
        ctx.save();
        ctx.globalAlpha = 0.55 + 0.45 * pulse;
        box(ctx, cx + 3, cy + 3, s - 6, s - 6, HUES[+v.cells[y][x]], { width: 1, blur: 0, fill: 0.9 });
        box(ctx, cx + 2, cy + 2, s - 4, s - 4, PLAYER[me], { width: 2.5, blur: 10 });
        ctx.restore();
      }
    });
  }
}

function palette(ctx, w, other, p, f) {
  const { swatch: s, swatchGap: gap, order, paletteX, paletteY, cooldown } = f.setup;
  const x = paletteX[p], color = PLAYER[p];
  order[p].forEach((c, i) => {
    const y = paletteY[p] + i * (s + gap);
    const hue = HUES[c];
    const mine = c === w.color, theirs = c === other.color;
    if (mine || theirs) {
      // A color nobody may pick: dimmed, ringed in whoever holds it.
      box(ctx, x + 6, y + 6, s - 12, s - 12, hue, { width: 1, blur: 0, fill: 0.25 });
      const holder = mine ? p : 1 - p;
      box(ctx, x + 1, y + 1, s - 2, s - 2, PLAYER[holder], { width: 1.5, blur: 0 });
      stroke(ctx, [[x + 8, y + s - 8], [x + s - 8, y + 8]], DIM, { width: 2, blur: 0 });
      return;
    }
    box(ctx, x + 5, y + 5, s - 10, s - 10, hue, { width: 1.5, blur: 4, fill: 0.75 });
    if (c !== w.sel) return;
    const ready = 1 - w.cool / cooldown;
    box(ctx, x - 1, y - 1, s + 2, s + 2, color, { width: 3, blur: ready === 1 ? 12 : 0 });
    if (ready < 1) {
      ctx.save();
      ctx.fillStyle = BG;
      ctx.globalAlpha = 0.6;
      ctx.fillRect(x + 5, y + 5, s - 10, (s - 10) * (1 - ready));
      ctx.restore();
    }
    // The gain goes on the side away from the grid.
    const gx = p === 0 ? x - 10 : x + s + 10;
    text(ctx, `+${w.gain}`, gx, y + s / 2, { size: 16, weight: 700, color, align: p === 0 ? 'right' : 'left', blur: 6 });
  });
  const tall = order[p].length * (s + gap) - gap;
  if (f.me === p) {
    const ly = p === 0 ? paletteY[p] + tall + 22 : paletteY[p] - 22;
    text(ctx, 'YOU', x + s / 2, ly, { size: 13, color, spacing: 3 });
  }
}

// tug is the bar above the grid: each player's share growing from their
// end, with a mark at what wins outright.
function tug(ctx, v, f) {
  const { x: x0, y: y0, cell: s, cols, total, need } = f.setup;
  const wide = cols * s, y = y0 - 48, h = 10;
  const [a, b] = v.players.map(w => w.count / total * wide);
  box(ctx, x0, y, wide, h, DIM, { width: 1, blur: 0 });
  box(ctx, x0, y, a, h, PLAYER[0], { width: 1, blur: 8, fill: 0.8 });
  box(ctx, x0 + wide - b, y, b, h, PLAYER[1], { width: 1, blur: 8, fill: 0.8 });
  const mid = x0 + wide / 2;
  stroke(ctx, [[mid, y - 7], [mid, y + h + 7]], INK, { width: 2, blur: 4 });
  text(ctx, `${need} WINS`, mid, y + h + 18, { size: 11, color: MUTE, spacing: 2 });
  v.players.forEach((w, p) => {
    const tx = p === 0 ? x0 - 16 : x0 + wide + 16;
    text(ctx, `${w.count}`, tx, y + h / 2, {
      size: 28, weight: 700, color: PLAYER[p], blur: 8, align: p === 0 ? 'right' : 'left',
    });
  });
}

export function draw(ctx, v, f) {
  const { x, y, cell: s, cols, rows } = f.setup;
  box(ctx, x - 4, y - 4, cols * s + 8, rows * s + 8, DIM, { width: 1, blur: 0 });
  board(ctx, v, f);
  tug(ctx, v, f);
  v.players.forEach((w, p) => palette(ctx, w, v.players[1 - p], p, f));
}
