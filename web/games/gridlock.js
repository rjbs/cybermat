// Gridlock: draws the game's view.  Units match the play area.  The track,
// where every dot sits, and the speeds and times come from the round's
// setup; the view says where the cars are and what they're doing, which
// dots are left, and the counts and clock.

import { PLAYER, INK, DIM, MUTE, ACCENT, BG, stroke, circle, text } from '../style.js';

export function draw(ctx, v, f) {
  const s = f.setup;
  track(ctx, s);
  centre(ctx, v, s);
  dots(ctx, v.dots, s);
  ripples(ctx, f.recent);
  v.cars.forEach((c, p) => car(ctx, c, p, s, v, f));
  score(ctx, v, f);
}

// rr is where arc length d along a rounded rectangle hw by hh with corners
// of radius r is, relative to its middle, and which way clockwise heads
// there: measured, as the game measures its lanes, clockwise from the
// middle of the top.  Every quarter is a reflection of the first.
function rr(hw, hh, r, d) {
  const top = hw - r, arc = Math.PI / 2 * r, q = hw + hh - 2 * r + arc;
  d = ((d % (4 * q)) + 4 * q) % (4 * q);
  const j = Math.min(3, Math.floor(d / q));
  let e = d - j * q;
  if (j === 1 || j === 3) e = q - e;
  let x, y, h;
  if (e <= top) {
    [x, y, h] = [e, -hh, 0];
  } else if (e <= top + arc) {
    const a = -Math.PI / 2 + (e - top) / r;
    [x, y, h] = [hw - r + r * Math.cos(a), -hh + r + r * Math.sin(a), a + Math.PI / 2];
  } else {
    [x, y, h] = [hw, -hh + r + e - top - arc, Math.PI / 2];
  }
  if (j === 1) [y, h] = [-y, Math.PI - h];
  else if (j === 2) [x, y, h] = [-x, -y, h + Math.PI];
  else if (j === 3) [x, h] = [-x, -h];
  return [x, y, h];
}

function quarterOf(hw, hh, r) { return hw + hh - 2 * r + Math.PI / 2 * r; }

// run is the points along a rounded rectangle from arc length a to b,
// offset to (cx, cy).
function run(cx, cy, hw, hh, r, a, b) {
  const pts = [];
  const n = Math.max(2, Math.ceil((b - a) / 6));
  for (let i = 0; i <= n; i++) {
    const [x, y] = rr(hw, hh, r, a + (b - a) * i / n);
    pts.push([cx + x, cy + y]);
  }
  return pts;
}

// track draws the walls: a solid one round the outside, one between each
// pair of lanes broken at the four junctions, and the block in the middle.
// Faint rungs mark where a car may cross.
function track(ctx, s) {
  const { cx, cy, gap } = s;
  const out = s.lanes[0], inn = s.lanes[s.lanes.length - 1];
  const oq = quarterOf(out.hw + gap / 2, out.hh + gap / 2, s.round + gap / 2);
  stroke(ctx, run(cx, cy, out.hw + gap / 2, out.hh + gap / 2, s.round + gap / 2, 0, 4 * oq), MUTE,
    { width: 2, blur: 8, close: true });
  for (let i = 0; i < s.lanes.length - 1; i++) {
    const hw = s.lanes[i].hw - gap / 2, hh = s.lanes[i].hh - gap / 2;
    const q = quarterOf(hw, hh, s.round), half = s.junctionW / 2;
    for (let j = 0; j < 4; j++) {
      const wall = run(cx, cy, hw, hh, s.round, j * q + half, (j + 1) * q - half);
      stroke(ctx, wall, DIM, { width: 2, blur: 8 });
      for (const [x, y] of [wall[0], wall[wall.length - 1]]) circle(ctx, x, y, 1.6, MUTE, { width: 1, fill: 1, blur: 6 });
    }
  }
  const mids = [[0, -1], [1, 0], [0, 1], [-1, 0]];
  for (const [mx, my] of mids) {
    const far = [cx + mx * (out.hw + gap / 2), cy + my * (out.hh + gap / 2)];
    const nearer = [cx + mx * (inn.hw - gap / 2), cy + my * (inn.hh - gap / 2)];
    for (const side of [-1, 1]) {
      const ox = my ? side * s.junctionW / 2 : 0, oy = mx ? side * s.junctionW / 2 : 0;
      ctx.save();
      ctx.globalAlpha *= 0.55;
      stroke(ctx, [[far[0] + ox, far[1] + oy], [nearer[0] + ox, nearer[1] + oy]], DIM, { width: 1, blur: 0, dash: [3, 7] });
      ctx.restore();
    }
  }
  const bw = inn.hw - gap / 2, bh = inn.hh - gap / 2, br = Math.max(4, s.round - gap / 2);
  const block = run(cx, cy, bw, bh, br, 0, 4 * quarterOf(bw, bh, br));
  ctx.save();
  ctx.beginPath();
  ctx.moveTo(...block[0]);
  for (const pt of block.slice(1)) ctx.lineTo(...pt);
  ctx.closePath();
  ctx.globalAlpha *= 0.3;
  ctx.fillStyle = DIM;
  ctx.fill();
  ctx.restore();
  stroke(ctx, block, MUTE, { width: 2, blur: 8, close: true });
}

// centre writes the time left and the dots left on the block in the
// middle.
function centre(ctx, v, s) {
  const left = Math.max(0, Math.ceil((v.clock[1] - v.clock[0]) / 60));
  const urgent = left <= 5 && v.clock[0] < v.clock[1];
  text(ctx, `${left}`, s.cx, s.cy - 6, { size: 34, weight: 700, color: urgent ? INK : MUTE, blur: urgent ? 8 : 0 });
  let n = 0;
  for (const ch of v.dots) for (let b = parseInt(ch, 16); b; b &= b - 1) n++;
  text(ctx, `${n} DOTS LEFT`, s.cx, s.cy + 22, { size: 10, color: MUTE, spacing: 3 });
}

// dots draws every dot still there as a small amber point, all in one
// path so a full track costs one fill.
function dots(ctx, hex, s) {
  ctx.save();
  ctx.fillStyle = ACCENT;
  ctx.shadowColor = ACCENT;
  ctx.shadowBlur = 6;
  ctx.beginPath();
  for (let i = 0; i < s.dots.length; i++) {
    if (!((parseInt(hex[i >> 2], 16) >> (i & 3)) & 1)) continue;
    const [x, y] = s.dots[i];
    ctx.moveTo(x + 2.6, y);
    ctx.arc(x, y, 2.6, 0, Math.PI * 2);
  }
  ctx.fill();
  ctx.restore();
}

// ripples are quick rings where dots were taken and lanes changed.
function ripples(ctx, recent) {
  for (const ev of recent) {
    if (ev.kind === 'note' && ev.age < 260) {
      const k = ev.age / 260;
      ctx.save();
      ctx.globalAlpha *= 1 - k;
      circle(ctx, ev.x, ev.y, 6 + 12 * k, ACCENT, { width: 1.2, blur: 8 });
      ctx.restore();
    } else if (ev.kind === 'bounce' && ev.age < 300) {
      const k = ev.age / 300;
      ctx.save();
      ctx.globalAlpha *= 0.8 * (1 - k);
      circle(ctx, ev.x, ev.y, 10 + 22 * k, PLAYER[ev.player] ?? INK, { width: 1.5, blur: 10 });
      ctx.restore();
    }
  }
}

// car draws player p's car: a low wedge with a canopy and skids, nose
// first.  On the gas it trails exhaust; braking, its tail lights flare.
// A queued move shows as a chevron beside it, pointing in or out.
// Stalled, it's dark with a ring running down; a ghost, it flickers.
function car(ctx, c, p, s, v, f) {
  const color = PLAYER[p];
  ctx.save();
  if (c.stall > 0) ctx.globalAlpha *= 0.45;
  else if (c.ghost > 0) ctx.globalAlpha *= Math.floor(f.t / 70) % 2 ? 0.2 : 0.75;
  ctx.translate(c.x, c.y);
  ctx.rotate(c.a);
  ctx.scale(1.15, 1.15);
  if (c.gas > 0 && c.stall === 0) {
    for (const side of [-3.5, 3.5]) {
      const len = 9 + 5 * Math.abs(Math.sin(f.t / 45 + side));
      stroke(ctx, [[-15, side], [-15 - len, side]], color, { width: 2.5, blur: 12 });
      stroke(ctx, [[-15, side], [-15 - len * 0.5, side]], INK, { width: 1.2, blur: 6 });
    }
  }
  const body = [[16, 0], [10, -7.5], [-11, -8.5], [-14, -5.5], [-14, 5.5], [-11, 8.5], [10, 7.5]];
  shape(ctx, body, BG, 1);
  shape(ctx, body, color, 0.2);
  stroke(ctx, body, color, { width: 2, blur: 10, close: true });
  stroke(ctx, [[6, -4], [-3, -5], [-7, -3.5], [-7, 3.5], [-3, 5], [6, 4]], INK, { width: 1.2, blur: 4, close: true });
  for (const side of [-10.5, 10.5]) {
    stroke(ctx, [[-10, side], [-4, side]], color, { width: 1.6, blur: 6 });
    stroke(ctx, [[4, side * 0.9], [9, side * 0.85]], color, { width: 1.6, blur: 6 });
  }
  circle(ctx, 12, -2.5, 1.2, INK, { width: 1, fill: 1, blur: 6 });
  circle(ctx, 12, 2.5, 1.2, INK, { width: 1, fill: 1, blur: 6 });
  if (c.gas < 0 && c.stall === 0) {
    stroke(ctx, [[-14.5, -5], [-14.5, 5]], INK, { width: 3, blur: 14 });
  } else {
    stroke(ctx, [[-14.5, -4], [-14.5, 4]], color, { width: 1, blur: 4 });
  }
  ctx.restore();

  if (c.stall > 0) {
    const k = Math.min(1, c.stall / Math.max(...s.stalls));
    ctx.save();
    ctx.strokeStyle = MUTE;
    ctx.lineWidth = 2;
    ctx.beginPath();
    ctx.arc(c.x, c.y, 22, -Math.PI / 2, -Math.PI / 2 + k * Math.PI * 2);
    ctx.stroke();
    ctx.restore();
  }
  if (c.want) chevron(ctx, c, s, f.t);
  if (f.me === p && v.clock[0] < 150) {
    text(ctx, 'YOU', c.x, c.y - 26, { size: 12, color, spacing: 3 });
  }
}

// chevron marks car c's queued move: a pair of arrowheads beside it,
// pointing across its lane toward the middle of the track for a move in,
// or away for a move out.
function chevron(ctx, c, s, t) {
  let nx = -Math.sin(c.a), ny = Math.cos(c.a);
  if (nx * (s.cx - c.x) + ny * (s.cy - c.y) < 0) [nx, ny] = [-nx, -ny];
  if (c.want < 0) [nx, ny] = [-nx, -ny];
  const tx = ny, ty = -nx;
  const bob = 2 * Math.sin(t / 120);
  ctx.save();
  ctx.globalAlpha *= 0.95;
  for (const k of [0, 6]) {
    const d = 15 + k + bob;
    const tip = [c.x + nx * (d + 4), c.y + ny * (d + 4)];
    stroke(ctx, [[c.x + nx * d + tx * 5, c.y + ny * d + ty * 5], tip, [c.x + nx * d - tx * 5, c.y + ny * d - ty * 5]],
      INK, { width: 2, blur: 8 });
  }
  ctx.restore();
}

// score is each player's count, large at its own side of the track, and
// a tag on whoever would win if the clock ran out now.
function score(ctx, v, f) {
  const level = v.count[0] === v.count[1];
  for (let p = 0; p < 2; p++) {
    const x = p === 0 ? 56 : 904;
    text(ctx, `${v.count[p]}`, x, 270, { size: 46, weight: 700, color: PLAYER[p], blur: 8 });
    text(ctx, f.me === p ? 'YOU' : 'DOTS', x, 306, { size: 11, color: MUTE, spacing: 3 });
    if (v.leader === p) {
      text(ctx, level ? 'FIRST' : 'AHEAD', x, 326, { size: 11, color: PLAYER[p], spacing: 3 });
    }
  }
}

// shape fills a polygon with color at the opacity given.
function shape(ctx, pts, color, alpha) {
  ctx.save();
  ctx.globalAlpha *= alpha;
  ctx.beginPath();
  ctx.moveTo(...pts[0]);
  for (const pt of pts.slice(1)) ctx.lineTo(...pt);
  ctx.closePath();
  ctx.fillStyle = color;
  ctx.fill();
  ctx.restore();
}

// icon draws the game's emblem for a washing machine's window: centred
// on the origin, within radius r, at time t (ms), in color for its
// linework.  The caller has already clipped to the window and will
// rotate it.
//
// Here it's two walls of a track, open at the middle of each side, with
// a car running round the lane between them toward an amber dot.
export function icon(ctx, r, t, color) {
  const k = r / 40;
  const lw = { width: 2 / k, blur: 6 };
  ctx.save();
  ctx.scale(k, k);
  const walls = [[33, 24, 9], [17, 8, 4]];
  for (const [hw, hh, rad] of walls) {
    const q = quarterOf(hw, hh, rad);
    for (let j = 0; j < 4; j++) stroke(ctx, run(0, 0, hw, hh, rad, j * q + 4, (j + 1) * q - 4), color, lw);
  }
  const [hw, hh, rad] = [25, 16, 6.5];
  const len = 4 * quarterOf(hw, hh, rad);
  const d = (t / 40) % len;
  const [dx, dy] = rr(hw, hh, rad, len * 0.62);
  if ((d - len * 0.62 + len) % len > len * 0.25) {
    circle(ctx, dx, dy, 2.2, ACCENT, { width: 1 / k, fill: 1, blur: 8 });
  }
  const [x, y, h] = rr(hw, hh, rad, d);
  ctx.translate(x, y);
  ctx.rotate(h);
  ctx.scale(1.25, 1.25);
  const body = [[7, 0], [4, -3.5], [-5, -4], [-6, -2.5], [-6, 2.5], [-5, 4], [4, 3.5]];
  shape(ctx, body, color, 0.3);
  stroke(ctx, body, color, { width: 1.6 / k, blur: 8, close: true });
  ctx.restore();
}
