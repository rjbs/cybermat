// Coolant: draws the game's view, two grids side by side, player 0 left,
// each with its queue of pieces on its outer side.  The grids' sizes and
// places, the layout, and the queue come from the round's setup.  In a
// solo round only player 0's is drawn, with the pieces their pipe still
// needs, and once it has them, the reservoir at its end.
//
// A piece is drawn as a hollow tube in a neutral color; coolant fills it
// in its player's color.  Sides of a cell are bits, as setup.dirs orders
// them: north, east, south, west.

import { PLAYER, INK, DIM, MUTE, ACCENT, BG, GRID, box, stroke, circle, text, glow } from '../style.js';

const ARC_STEPS = 10;

function bitIndex(d) {
  return 31 - Math.clz32(d);
}

// sides is the sides set in mask, in bit order.
function sides(mask) {
  return [1, 2, 4, 8].filter(d => mask & d);
}

// channels is the pairs of sides coolant runs between through a piece
// open on mask: a cross has two, across and up and down, as the game
// numbers them.
function channels(mask) {
  if (mask === 15) return [[2, 8], [1, 4]];
  return [sides(mask)];
}

// tube is the points along a piece in the cell at (x, y), size s, from
// side a to side b, the first k of the way: straight across, or a quarter
// circle around the corner between them.
function tube(dirs, x, y, s, a, b, k = 1) {
  const h = s / 2, cx = x + h, cy = y + h;
  const [ax, ay] = dirs[bitIndex(a)], [bx, by] = dirs[bitIndex(b)];
  const from = [cx + ax * h, cy + ay * h], to = [cx + bx * h, cy + by * h];
  if (ax === -bx && ay === -by) {
    return [from, [from[0] + (to[0] - from[0]) * k, from[1] + (to[1] - from[1]) * k]];
  }
  const ox = cx + (ax + bx) * h, oy = cy + (ay + by) * h;
  const t0 = Math.atan2(from[1] - oy, from[0] - ox);
  let sweep = Math.atan2(to[1] - oy, to[0] - ox) - t0;
  if (sweep > Math.PI) sweep -= 2 * Math.PI;
  if (sweep < -Math.PI) sweep += 2 * Math.PI;
  const pts = [];
  const n = Math.max(1, Math.ceil(ARC_STEPS * k));
  for (let i = 0; i <= n; i++) {
    const t = t0 + sweep * k * i / n;
    pts.push([ox + Math.cos(t) * h, oy + Math.sin(t) * h]);
  }
  return pts;
}

// line strokes a run of tube through pts with square ends, so that tubes
// meet flush at the edges of their cells.
function line(ctx, pts, color, width, blur) {
  ctx.save();
  ctx.strokeStyle = color;
  ctx.lineWidth = width;
  ctx.lineCap = 'butt';
  ctx.lineJoin = 'round';
  if (blur) glow(ctx, color, blur);
  ctx.beginPath();
  ctx.moveTo(...pts[0]);
  for (const p of pts.slice(1)) ctx.lineTo(...p);
  ctx.stroke();
  ctx.restore();
}

// piece draws the hollow tube of a piece open on mask in the cell at
// (x, y), size s.  Each channel's outside is stroked first, then all the
// insides, so a cross's tubes join rather than cross.
function piece(ctx, dirs, x, y, s, mask, color, alpha = 1) {
  const w = s * 0.38;
  const paths = channels(mask).map(([a, b]) => tube(dirs, x, y, s, a, b));
  ctx.save();
  ctx.globalAlpha *= alpha;
  for (const p of paths) line(ctx, p, color, w, 4);
  for (const p of paths) line(ctx, p, BG, w - 4, 0);
  ctx.restore();
}

// coolant fills a tube's points with the player's color.
function coolant(ctx, s, pts, color) {
  line(ctx, pts, color, s * 0.38 - 9, 10);
}

// reservoir draws a solo round's reservoir in the cell at (x, y), size s:
// a stub of tube from the side the coolant comes in by to a round pool,
// which fills from the bottom up as k goes from 0 to 1.  It pulses while
// it waits for the coolant.
function reservoir(ctx, dirs, x, y, s, pool, color, t) {
  const h = s / 2, cx = x + h, cy = y + h, r = s * 0.36;
  const [dx, dy] = dirs[bitIndex(pool.in)];
  const stub = [[cx + dx * h, cy + dy * h], [cx + dx * r, cy + dy * r]];
  line(ctx, stub, MUTE, s * 0.38, 4);
  line(ctx, stub, BG, s * 0.38 - 4, 0);
  if (pool.k > 0) coolant(ctx, s, stub, color);
  ctx.save();
  ctx.beginPath();
  ctx.arc(cx, cy, r, 0, Math.PI * 2);
  ctx.fillStyle = BG;
  ctx.fill();
  ctx.clip();
  if (pool.k > 0) {
    const level = cy + r - 2 * r * pool.k;
    ctx.globalAlpha = 0.65;
    ctx.fillStyle = color;
    glow(ctx, color, 12);
    ctx.fillRect(cx - r, level, 2 * r, cy + r - level);
    ctx.globalAlpha = 1;
    stroke(ctx, [[cx - r, level], [cx + r, level]], color, { width: 2, blur: 8 });
  }
  ctx.restore();
  circle(ctx, cx, cy, r, color, { width: 2.5, blur: pool.k >= 1 ? 16 : 8 });
  if (pool.k < 1) {
    const pulse = (t % 800) / 800;
    ctx.save();
    ctx.globalAlpha = 1 - pulse;
    circle(ctx, cx, cy, r + s * 0.12 * pulse, color, { width: 1.5, blur: 6 });
    ctx.restore();
  }
}

function grid(ctx, w, p, f, countdown, pool) {
  const { cols, rows, cell: s, top, dirs, opens, source, sourceOut } = f.setup;
  const x0 = f.setup.gridX[p], color = PLAYER[p];
  const wide = cols * s, tall = rows * s;
  const at = (cx, cy) => [x0 + cx * s, top + cy * s];

  ctx.fillStyle = BG;
  ctx.fillRect(x0, top, wide, tall);
  ctx.strokeStyle = GRID;
  ctx.lineWidth = 1;
  ctx.beginPath();
  for (let i = 1; i < cols; i++) { ctx.moveTo(x0 + i * s + 0.5, top); ctx.lineTo(x0 + i * s + 0.5, top + tall); }
  for (let i = 1; i < rows; i++) { ctx.moveTo(x0, top + i * s + 0.5); ctx.lineTo(x0 + wide, top + i * s + 0.5); }
  ctx.stroke();
  box(ctx, x0 - 3, top - 3, wide + 6, tall + 6, w.spilled ? DIM : color, { width: 1.5, blur: w.spilled ? 0 : 6 });

  for (const b of f.setup.blocked) {
    const [bx, by] = at(b.x, b.y);
    box(ctx, bx + 6, by + 6, s - 12, s - 12, DIM, { blur: 0, fill: 0.5 });
    stroke(ctx, [[bx + 6, by + 6], [bx + s - 6, by + s - 6]], DIM, { width: 1.5, blur: 0 });
    stroke(ctx, [[bx + s - 6, by + 6], [bx + 6, by + s - 6]], DIM, { width: 1.5, blur: 0 });
  }

  // The source: a tank with a stub of pipe to its outlet.
  const [sx, sy] = at(source.x, source.y);
  const [ox, oy] = dirs[bitIndex(sourceOut)];
  const stub = [[sx + s / 2, sy + s / 2], [sx + s / 2 + ox * s / 2, sy + s / 2 + oy * s / 2]];
  line(ctx, stub, MUTE, s * 0.38, 4);
  line(ctx, stub, BG, s * 0.38 - 4, 0);
  if (!countdown) coolant(ctx, s, stub, color);
  circle(ctx, sx + s / 2, sy + s / 2, s * 0.3, ACCENT, { width: 2, blur: 8, fill: countdown ? 0.2 : 0.5 });
  if (countdown) {
    const pulse = (f.t % 1000) / 1000;
    ctx.save();
    ctx.globalAlpha = 1 - pulse;
    circle(ctx, sx + s / 2, sy + s / 2, s * (0.3 + 0.25 * pulse), ACCENT, { width: 1.5, blur: 6 });
    ctx.restore();
  }

  const flow = w.flow;
  const isPool = (x, y) => pool && pool.x === x && pool.y === y;
  for (let y = 0; y < rows; y++) {
    for (let x = 0; x < cols; x++) {
      const ch = w.rows[y][x];
      if (ch === '.') continue;
      const [cx, cy] = at(x, y);
      if (isPool(x, y)) {
        reservoir(ctx, dirs, cx, cy, s, pool, color, f.t);
        continue;
      }
      const mask = opens[ch];
      piece(ctx, dirs, cx, cy, s, mask, MUTE);
      const full = +w.full[y][x];
      channels(mask).forEach(([a, b], i) => {
        if (full & (1 << i)) coolant(ctx, s, tube(dirs, cx, cy, s, a, b), color);
      });
    }
  }
  if (flow.in && !w.spilled && !(isPool(flow.x, flow.y) && flow.in === pool.in)) {
    const [cx, cy] = at(flow.x, flow.y);
    coolant(ctx, s, tube(dirs, cx, cy, s, flow.in, flow.out, flow.k), color);
  }

  // A spill: coolant pooled where it ran out.
  if (w.spilled) {
    const [dx, dy] = dirs[bitIndex(flow.out)];
    const px = x0 + (flow.x + 0.5 + dx / 2) * s, py = top + (flow.y + 0.5 + dy / 2) * s;
    ctx.save();
    ctx.globalAlpha = 0.6;
    circle(ctx, px, py, s * 0.28, color, { width: 1.5, blur: 12, fill: 0.5 });
    circle(ctx, px + dy * s * 0.22, py + dx * s * 0.22, s * 0.14, color, { width: 1, blur: 8, fill: 0.5 });
    ctx.restore();
  }

  if (!w.spilled && !pool) {
    const [cx, cy] = at(w.cursor.x, w.cursor.y);
    const next = f.setup.queue[w.next];
    ctx.save();
    ctx.globalAlpha = 0.3;
    piece(ctx, dirs, cx, cy, s, opens[next], color);
    ctx.restore();
    const c = 9;
    for (const [qx, qy, ex, ey] of [[cx, cy, 1, 1], [cx + s, cy, -1, 1], [cx, cy + s, 1, -1], [cx + s, cy + s, -1, -1]]) {
      stroke(ctx, [[qx + ex * c, qy], [qx, qy], [qx, qy + ey * c]], color, { width: 2.5, blur: 8 });
    }
    if (w.busy > 0) {
      const left = w.busy / f.setup.replaceDelay;
      box(ctx, cx + 4, cy + s - 7, (s - 8) * left, 3, ACCENT, { width: 1, blur: 6, fill: 1 });
    }
  }

  const mid = x0 + wide / 2;
  if (countdown) {
    text(ctx, `COOLANT IN ${Math.ceil(countdown / 60)}`, mid, top - 26, { size: 16, color: ACCENT, spacing: 3, blur: 6 });
  } else {
    text(ctx, `${w.filled}`, mid, top - 30, { size: 30, weight: 700, color, blur: 8 });
  }
  if (w.spilled) {
    text(ctx, 'SPILLED', mid, top + tall + 28, { size: 16, weight: 700, color: INK, spacing: 4 });
  }
  if (f.me === p) {
    text(ctx, 'YOU', mid, top + tall + (w.spilled ? 54 : 28), { size: 13, color, spacing: 3 });
  }
}

function queue(ctx, w, p, f) {
  const { preview: s, shown, queue: q, opens, dirs, top, queueX } = f.setup;
  const x = queueX[p];
  text(ctx, 'NEXT', x + s / 2, top - 26, { size: 13, color: MUTE, spacing: 3 });
  for (let i = 0; i < shown; i++) {
    const y = top + i * (s + 10);
    const ch = q[(w.next + i) % q.length];
    box(ctx, x, y, s, s, i === 0 ? PLAYER[p] : DIM, { width: i === 0 ? 2 : 1, blur: i === 0 ? 6 : 0 });
    piece(ctx, dirs, x + 4, y + 4, s - 8, opens[ch], i === 0 ? INK : MUTE, i === 0 ? 1 : 0.7);
  }
}

export function draw(ctx, v, f) {
  if (v.solo) {
    grid(ctx, v.players[0], 0, f, v.countdown, v.pool);
    queue(ctx, v.players[0], 0, f);
    toGo(ctx, v.toGo ?? 0, f);
    return;
  }
  v.players.forEach((w, p) => {
    grid(ctx, w, p, f, v.countdown);
    queue(ctx, w, p, f);
  });
}

// toGo draws a solo round's countdown of pieces the pipe still needs,
// under player 0's queue.
function toGo(ctx, n, f) {
  const { top, preview, shown, queueX } = f.setup;
  const cx = queueX[0] + preview / 2, y = top + shown * (preview + 10) + 30;
  text(ctx, 'PIECES', cx, y, { size: 13, color: MUTE, spacing: 3 });
  text(ctx, 'TO GO', cx, y + 17, { size: 13, color: MUTE, spacing: 3 });
  text(ctx, `${n}`, cx, y + 58, { size: 48, weight: 700, color: n > 0 ? INK : PLAYER[0], blur: n > 0 ? 0 : 12 });
}

// icon draws the game's emblem for a washing machine's window: centred
// on the origin, within radius r, at time t (ms), in color for its
// linework.  The caller has already clipped to the window and will
// rotate it.
//
// Here it's a run of hollow tube, across and around a corner, flanged at
// its joints, with coolant filling it and draining away again.
export function icon(ctx, r, t, color) {
  const k = r / 40;
  const s = 24, wd = s * 0.38;
  const dirs = [[0, -1], [1, 0], [0, 1], [-1, 0]];
  // Each piece is its cell's top left corner and the sides coolant
  // enters and leaves by.
  const run = [[-s, 0, 8, 2], [0, 0, 8, 1], [0, -s, 4, 1]];
  ctx.save();
  ctx.scale(k, k);
  ctx.translate(-s / 4, -s / 4 + 6);
  const paths = run.map(([x, y, a, b]) => tube(dirs, x, y, s, a, b));
  for (const p of paths) line(ctx, p, color, wd, 6);
  for (const p of paths) line(ctx, p, BG, wd - 4 / k, 0);
  const fillTo = Math.min(1, ((t / 4500) % 1) / 0.7) * run.length;
  run.forEach(([x, y, a, b], i) => {
    const part = Math.min(1, fillTo - i);
    if (part > 0) line(ctx, tube(dirs, x, y, s, a, b, part), ACCENT, wd - 9 / k, 10);
  });
  const lip = wd / 2 + 3;
  for (const [x, y, along] of [[-s, s / 2, 0], [0, s / 2, 0], [s / 2, 0, 1], [s / 2, -s, 1]]) {
    const seg = along ? [[x - lip, y], [x + lip, y]] : [[x, y - lip], [x, y + lip]];
    stroke(ctx, seg, color, { width: 2 / k, blur: 6 });
  }
  ctx.restore();
}
