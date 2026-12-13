// Patchbay: draws the game's view, two boards side by side, player 0 left.
// The boards' sizes and places, the tiles as dealt and the source come
// from the round's setup; the view has how far each player has turned
// each tile, and which tiles are wired back to the source.
//
// A tile is a dark cell with its wires running from the middle to its
// sides: lit in its player's color when wired to the source, dim when
// not.  A tile with a single wire ends it in a small terminal; the source
// is an amber hub.  Sides of a tile are bits, as setup.dirs orders them:
// north, east, south, west.

import { PLAYER, INK, DIM, ACCENT, BG, box, stroke, circle, text } from '../style.js';

const FLASH_MS = 1200;    // a solved board's flash
const TILE = '#13112a';   // a tile's face
const UNLIT = '#57517c';  // wires not joined to the source: DIM, lifted to read on TILE

// turned is mask turned k quarter turns clockwise.
function turned(mask, k) {
  k = ((k % 4) + 4) % 4;
  return ((mask << k) | (mask >> (4 - k))) & 15;
}

function sides(mask) {
  return [0, 1, 2, 3].filter(i => mask & (1 << i));
}

// wires draws the wires of a tile open on mask, centred at (cx, cy) with
// cells s across, turned an extra angle radians: a line from the middle
// to each side, and a terminal on the end of a lone wire, or the source's
// hub.
function wires(ctx, dirs, cx, cy, s, mask, angle, { color, width, blur, hub = false }) {
  ctx.save();
  ctx.translate(cx, cy);
  ctx.rotate(angle);
  const h = s / 2;
  const out = sides(mask);
  for (const i of out) {
    const [dx, dy] = dirs[i];
    stroke(ctx, [[0, 0], [dx * h, dy * h]], color, { width, blur });
  }
  if (hub) {
    circle(ctx, 0, 0, s * 0.22, ACCENT, { width: 2.5, blur: 12, fill: 0.35 });
    circle(ctx, 0, 0, s * 0.09, ACCENT, { width: 2, blur: 6, fill: 1 });
  } else if (out.length === 1) {
    const t = s * 0.13;
    box(ctx, -t, -t, 2 * t, 2 * t, color, { width: 2, blur, fill: 0 });
    ctx.fillStyle = BG;
    ctx.fillRect(-t + 1, -t + 1, 2 * t - 2, 2 * t - 2);
    box(ctx, -t / 2, -t / 2, t, t, color, { width: 1, blur: 0, fill: 1 });
  }
  ctx.restore();
}

function board(ctx, w, p, f) {
  const { cols, rows, cell: s, top, tiles, source, dirs, spinTicks } = f.setup;
  const x0 = f.setup.boardX[p], color = PLAYER[p];
  const wide = cols * s, tall = rows * s, n = cols * rows;
  const flash = w.solved && f.after != null && f.after < FLASH_MS ? 1 - f.after / FLASH_MS : 0;
  const pulse = flash ? 0.5 + 0.5 * Math.cos(f.after / 90) : 0;

  ctx.fillStyle = BG;
  ctx.fillRect(x0, top, wide, tall);
  box(ctx, x0 - 4, top - 4, wide + 8, tall + 8, color, { width: w.solved ? 2.5 : 1.5, blur: w.solved ? 14 : 6 });

  const [spinAt, spinDir, spin] = w.spin;
  for (let i = 0; i < n; i++) {
    const x = i % cols, y = Math.floor(i / cols);
    const tx = x0 + x * s, ty = top + y * s;
    box(ctx, tx + 3, ty + 3, s - 6, s - 6, DIM, { width: 1, blur: 0 });
    ctx.fillStyle = TILE;
    ctx.fillRect(tx + 3.5, ty + 3.5, s - 7, s - 7);
    const mask = turned(parseInt(tiles[i], 16), +w.turns[i]);
    const lit = (w.lit >>> i) & 1;
    // A tile just turned is drawn the rest of the way round from where it
    // was, to where it now is.
    const angle = i === spinAt && spin > 0 ? -spinDir * (spin / spinTicks) * Math.PI / 2 : 0;
    const style = lit
      ? { color: flash && pulse > 0.5 ? INK : color, width: 5, blur: 10 + 8 * flash }
      : { color: UNLIT, width: 4, blur: 0 };
    const hub = x === source.x && y === source.y;
    wires(ctx, dirs, tx + s / 2, ty + s / 2, s, mask, angle, { ...style, hub });
  }

  if (!w.solved) {
    const cx = x0 + w.cursor.x * s, cy = top + w.cursor.y * s;
    const c = 12;
    for (const [qx, qy, ex, ey] of [[cx, cy, 1, 1], [cx + s, cy, -1, 1], [cx, cy + s, 1, -1], [cx + s, cy + s, -1, -1]]) {
      stroke(ctx, [[qx + ex * c, qy], [qx, qy], [qx, qy + ey * c]], color, { width: 3, blur: 8 });
    }
  }

  // The tally: the count lit, and a pip for every tile, lit for each one
  // wired up.
  const mid = x0 + wide / 2;
  text(ctx, `${w.count}`, mid, top - 62, { size: 30, weight: 700, color, blur: 8 });
  const step = wide / n;
  for (let i = 0; i < n; i++) {
    const px = x0 + i * step + 1.5;
    if (i < w.count) box(ctx, px, top - 30, step - 3, 10, color, { width: 1, blur: 6, fill: 0.8 });
    else box(ctx, px, top - 30, step - 3, 10, DIM, { width: 1, blur: 0 });
  }

  if (w.solved) {
    const secs = (w.solved / 60).toFixed(1);
    text(ctx, `CONNECTED  ${secs}s`, mid, top + tall + 30, { size: 16, weight: 700, color: INK, spacing: 3, blur: 6 });
  }
  if (f.me === p) {
    text(ctx, 'YOU', mid, top + tall + (w.solved ? 58 : 30), { size: 13, color, spacing: 3 });
  }
}

// In a solo round, only player 0's board is drawn: seat 1 is empty.
export function draw(ctx, v, f) {
  v.players.forEach((w, p) => {
    if (!v.solo || p === 0) board(ctx, w, p, f);
  });
}

// The icon's patch of tiles: a tree on a 3 by 3 grid around the hub, each
// tile's wires as a mask.  SPIN is the tile that turns into place.
const PATCH = [
  [2, 14, 12],
  [2, 13, 5],
  [2, 9, 1],
];
const SPIN = [2, 0];
const ICON_DIRS = [[0, -1], [1, 0], [0, 1], [-1, 0]];

// icon draws the game's emblem for a washing machine's window: centred
// on the origin, within radius r, at time t (ms), in color for its
// linework.  The caller has already clipped to the window and will
// rotate it.
//
// Here it's a patch of wiring around an amber hub, with one corner tile
// turning a quarter at a time until it joins up the wires beyond it, which
// light, and then turning on again.
export function icon(ctx, r, t, color) {
  const k = r / 40;
  const s = 23;
  // The corner makes four quarter turns a cycle, pausing between them,
  // and longest at the one that lands it in place.
  const holds = [700, 700, 700, 2200], turnMs = 180;
  const cycle = holds.reduce((a, b) => a + b);
  let at = t % cycle, step = 0;
  while (at >= holds[step]) at -= holds[step++];
  const moving = Math.min(1, at / turnMs);
  const quarters = step + moving;
  const placed = quarters === 0 || quarters >= 4;
  const spinAngle = (quarters % 4) * Math.PI / 2;

  ctx.save();
  ctx.scale(k, k);
  for (let y = 0; y < 3; y++) {
    for (let x = 0; x < 3; x++) {
      const cx = (x - 1) * s, cy = (y - 1) * s;
      const spinning = x === SPIN[0] && y === SPIN[1];
      // Past the turning corner the wiring is lit only once it's in place.
      const beyond = x === 2;
      const lit = !beyond || placed;
      const style = lit
        ? { color, width: 3 / k, blur: 8 }
        : { color, width: 2 / k, blur: 0 };
      ctx.save();
      if (!lit) ctx.globalAlpha *= 0.35;
      wires(ctx, ICON_DIRS, cx, cy, s, PATCH[y][x], spinning ? spinAngle : 0,
            { ...style, hub: x === 1 && y === 1 });
      ctx.restore();
    }
  }
  ctx.restore();
}
