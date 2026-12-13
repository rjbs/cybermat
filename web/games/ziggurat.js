// Ziggurat: draws the game's view.  Units match the play area.  The
// pyramid's geometry, where the discs float, and how long everything
// takes come from the round's setup; the view says what colour each cube
// is and where everyone is now.

import { PLAYER, INK, DIM, MUTE, ACCENT, BG, stroke, circle, text, heart } from '../style.js';

// The reverter's colour: a cold acid green, belonging to no one.
const ERASE = '#9dff8a';

export function draw(ctx, v, f) {
  const s = f.setup;
  const pos = ([r, c]) => [s.ox + (2 * c - r) * s.a, s.oy + r * (s.b + s.side)];

  score(ctx, v, f, s);
  for (let r = 0; r < s.rows; r++) {
    for (let c = 0; c <= r; c++) {
      cube(ctx, pos([r, c]), v.cubes[r * (r + 1) / 2 + c], s);
    }
  }
  ripples(ctx, f.recent, s);
  for (let d = 0; d < 2; d++) {
    const riding = v.players.some(r => r.ride > 0 && r.cell[0] === s.discs[d][0] && r.cell[1] === s.discs[d][1]);
    if (!riding) disc(ctx, pos(s.discs[d]), v.discs[d], s, f.t);
  }

  for (const h of v.hazards) {
    if (h.drop > 0) marker(ctx, pos(h.cell), h, s, f.t);
  }
  // Whatever stands on a nearer row is drawn over whatever's behind it,
  // and anything falling or riding a disc over everything.
  const depth = (cell, from, hop, ticks, away) => away ? Infinity : pos(hop > 0 && hop * 2 < ticks ? from : cell)[1];
  const things = [
    ...v.hazards.map(h => [depth(h.cell, h.from, h.hop, s.hazardHop, h.fall > 0), () => hazard(ctx, h, s, pos, v, f)]),
    ...v.players.slice(0, v.solo ? 1 : 2)
      .map((r, p) => [depth(r.cell, r.from, r.hop, s.hopTicks, r.fall > 0 || r.ride > 0), () => drone(ctx, r, p, s, pos, v, f)]),
  ];
  things.sort((x, y) => x[0] - y[0]);
  for (const [, draw] of things) draw();
  for (const ev of f.recent) {
    if (ev.kind === 'bounce' && ev.age < 400) clash(ctx, ev.x, ev.y - 20, ev.age / 400);
  }
}

// score is each player's count of cubes, large in its own top corner, and
// a tag on whoever would win if time ran out now.  Alone, it's player 0's
// count out of every cube, with its lives under it.
function score(ctx, v, f, s) {
  if (v.solo) {
    const n = s.rows * (s.rows + 1) / 2;
    text(ctx, `${v.count[0]}`, 120, 70, { size: 54, weight: 700, color: PLAYER[0], blur: 8 });
    text(ctx, `CUBES · OF ${n}`, 120, 112, { size: 11, color: MUTE, spacing: 3 });
    for (let i = 0; i < s.lives; i++) {
      heart(ctx, 120 + (i - (s.lives - 1) / 2) * 30, 140, 10, PLAYER[0], { lost: i >= v.lives });
    }
    return;
  }
  const level = v.count[0] === v.count[1];
  for (let p = 0; p < 2; p++) {
    const x = p === 0 ? 120 : 840;
    text(ctx, `${v.count[p]}`, x, 70, { size: 54, weight: 700, color: PLAYER[p], blur: 8 });
    const label = f.me === p ? 'YOU · CUBES' : 'CUBES';
    text(ctx, label, x, 112, { size: 11, color: MUTE, spacing: 3 });
    if (v.leader === p) {
      text(ctx, level ? 'AHEAD · FIRST THERE' : 'AHEAD', x, 134, { size: 12, color: PLAYER[p], spacing: 3 });
    }
  }
}

// cube draws one cube of the pyramid with the middle of its top at (x,
// y): two dim wireframe sides, and a top that's dark when blank and lit
// in its owner's colour when painted.
function cube(ctx, [x, y], owner, s) {
  const { a, b, side } = s;
  const top = [[x, y - b], [x + a, y], [x, y + b], [x - a, y]];
  const left = [[x - a, y], [x, y + b], [x, y + b + side], [x - a, y + side]];
  const right = [[x + a, y], [x, y + b], [x, y + b + side], [x + a, y + side]];
  fill(ctx, left, BG, 1);
  fill(ctx, left, DIM, 0.42);
  fill(ctx, right, BG, 1);
  fill(ctx, right, DIM, 0.2);
  stroke(ctx, left, DIM, { width: 1.2, blur: 0, close: true });
  stroke(ctx, right, DIM, { width: 1.2, blur: 0, close: true });
  for (const k of [1 / 3, 2 / 3]) {
    stroke(ctx, [[x - a, y + side * k], [x, y + b + side * k], [x + a, y + side * k]], DIM, { width: 0.6, blur: 0 });
  }
  fill(ctx, top, BG, 1);
  if (owner === '.') {
    fill(ctx, top, DIM, 0.25);
    stroke(ctx, top, MUTE, { width: 1.2, blur: 0, close: true });
    return;
  }
  const color = PLAYER[+owner];
  fill(ctx, top, color, 0.5);
  stroke(ctx, top, color, { width: 2, blur: 12, close: true });
  const inner = top.map(([px, py]) => [x + (px - x) * 0.5, y + (py - y) * 0.5]);
  stroke(ctx, inner, INK, { width: 1, blur: 6, close: true });
}

// ripples are rings spreading over a cube's top as it changes colour,
// from the notes each painting sounds.
function ripples(ctx, recent, s) {
  for (const ev of recent) {
    if (ev.kind !== 'note' || ev.age > 350) continue;
    const k = ev.age / 350;
    const grow = 1 + 0.5 * k;
    const color = ev.pitch < 600 ? MUTE : PLAYER[ev.player] ?? INK;
    ctx.save();
    ctx.globalAlpha *= 1 - k;
    stroke(ctx, [[ev.x, ev.y - s.b * grow], [ev.x + s.a * grow, ev.y], [ev.x, ev.y + s.b * grow], [ev.x - s.a * grow, ev.y]],
      color, { width: 2, blur: 10, close: true });
    ctx.restore();
  }
}

// disc is a hover-disc at the end of a row: a glowing ring, spinning, with
// a light under it.  Away being recharged, it's a dashed ghost with an
// arc filling in as it comes back.
function disc(ctx, [x, y], wait, s, t) {
  if (wait > 0) {
    stroke(ctx, ellipse(x, y, 24, 9), DIM, { width: 1.5, blur: 0, close: true, dash: [4, 5] });
    const k = 1 - wait / s.discRecharge;
    ctx.save();
    ctx.strokeStyle = MUTE;
    ctx.lineWidth = 2;
    ctx.beginPath();
    ctx.ellipse(x, y, 24, 9, 0, -Math.PI / 2, -Math.PI / 2 + k * Math.PI * 2);
    ctx.stroke();
    ctx.restore();
    return;
  }
  const bob = Math.sin(t / 300) * 3;
  ringDisc(ctx, x, y + bob, t);
}

function ringDisc(ctx, x, y, t) {
  fill(ctx, ellipse(x, y, 24, 9), ACCENT, 0.15);
  stroke(ctx, ellipse(x, y, 24, 9), ACCENT, { width: 2, blur: 12, close: true });
  stroke(ctx, ellipse(x, y, 12, 4.5), INK, { width: 1, blur: 6, close: true });
  for (let i = 0; i < 3; i++) {
    const ang = t / 180 + i * 2.09;
    circle(ctx, x + Math.cos(ang) * 24, y + Math.sin(ang) * 9, 1.6, INK, { fill: 1, blur: 6, width: 1 });
  }
  ctx.save();
  ctx.globalAlpha *= 0.35;
  stroke(ctx, [[x - 10, y + 12], [x + 10, y + 12]], ACCENT, { width: 1, blur: 8 });
  stroke(ctx, [[x - 5, y + 17], [x + 5, y + 17]], ACCENT, { width: 1, blur: 8 });
  ctx.restore();
}

// where is the point something stands at: on its cube, along the arc of a
// hop arc high, or falling away, fall ticks after it went over.
function where(cell, from, hop, ticks, arc, fall, pos, s) {
  const [x, y] = pos(cell);
  if (fall > 0) {
    const [fx] = pos(from);
    const vx = fx > x ? -s.fall[1] : s.fall[1];
    return [x + vx * fall, y - s.fall[0] * fall + s.fall[2] * fall * fall / 2];
  }
  if (hop <= 0) return [x, y];
  const [x0, y0] = pos(from);
  const k = hop / ticks;
  return [x0 + (x - x0) * k, y0 + (y - y0) * k - arc * Math.sin(Math.PI * k)];
}

// spring is how squashed a hopper's spring is, 0 to 1, through a hop of
// ticks: coiled as it leaves and as it lands, stretched between.
function spring(hop, ticks) {
  if (hop <= 0) return 0.25;
  const k = hop / ticks;
  return k < 0.2 ? 1 - k / 0.2 : k > 0.8 ? (k - 0.8) / 0.2 : -0.4;
}

// drone draws player p: a sphere-drone with a lit band and a single lens,
// riding a spring leg on a foot pad, that faces the way it last hopped.
// Riding a disc, it's carried up to the top; falling, it tumbles away;
// knocked out, it's gone until it shimmers back in.  Stunned, sparks ring
// its head; just back, it blinks.
function drone(ctx, r, p, s, pos, v, f) {
  const color = PLAYER[p];
  if (r.down > 0 && r.fall === 0) {
    if (r.down < 20) {
      const [x, y] = pos([0, 0]);
      ctx.save();
      ctx.globalAlpha *= 0.6 * (1 - r.down / 20);
      for (let i = -2; i <= 2; i++) stroke(ctx, [[x + i * 6, y - 4], [x + i * 6, y - 50]], color, { width: 1, blur: 10 });
      ctx.restore();
    }
    return;
  }
  let at, squash = 0.25, tilt = 0;
  if (r.ride > 0) {
    const [dx, dy] = pos(r.cell);
    const [tx, ty] = pos([0, 0]);
    const k = Math.min(1, r.ride / s.rideTicks);
    const e = k * k * (3 - 2 * k);
    at = [dx + (tx - dx) * e, dy + (ty - 70 - dy) * e - Math.sin(Math.PI * k) * 40];
    ringDisc(ctx, at[0], at[1] + 3, f.t);
  } else {
    at = where(r.cell, r.from, r.hop, s.hopTicks, 30, r.fall, pos, s);
    if (r.fall === 0) squash = spring(r.hop, s.hopTicks);
    else tilt = r.fall / 6 * (pos(r.from)[0] > pos(r.cell)[0] ? -1 : 1);
  }
  const [fx] = pos(r.from), [cx] = pos(r.cell);
  const face = r.fall > 0 || fx === cx ? (p === 0 ? 1 : -1) : Math.sign(cx - fx);
  const up = r.fall === 0 && r.cell[0] < r.from[0];

  ctx.save();
  if (r.shield > 0) ctx.globalAlpha *= Math.floor(f.t / 90) % 2 ? 0.3 : 0.9;
  if (r.fall > 0) ctx.globalAlpha *= Math.max(0, 1 - r.fall / 45);
  ctx.translate(at[0], at[1]);
  ctx.rotate(tilt);
  const lw = { width: 2, blur: 8 };
  // Foot pad and spring.
  const legTop = -10 - 12 * (1 - squash * 0.7);
  stroke(ctx, [[-8, -1], [8, -1]], color, lw);
  const coil = [];
  for (let i = 0; i <= 6; i++) coil.push([i % 2 ? 5 : -5, -2 + (legTop + 2) * i / 6]);
  stroke(ctx, [[0, -1], ...coil.slice(1, -1), [0, legTop]], INK, { width: 1.5, blur: 4 });
  // Body: a sphere, a band about it, and a lens.
  const cy = legTop - 13;
  ctx.save();
  ctx.beginPath();
  ctx.arc(0, cy, 14, 0, Math.PI * 2);
  ctx.fillStyle = BG;
  ctx.fill();
  ctx.restore();
  circle(ctx, 0, cy, 14, color, { width: 2.2, blur: 10, fill: 0.18 });
  stroke(ctx, ellipse(0, cy + 2, 14, 4.5).slice(0, 9), color, { width: 1.2, blur: 4 });
  if (!up) {
    const ex = face * 6, ey = cy - 1;
    circle(ctx, ex, ey, 4.5, INK, { width: 1.5, blur: 8 });
    circle(ctx, ex + face * 1.2, ey, 1.8, INK, { fill: 1, blur: 10, width: 1 });
  } else {
    stroke(ctx, [[-6, cy - 9], [6, cy - 9]], color, { width: 1, blur: 4 });
  }
  stroke(ctx, [[-face * 4, cy - 13], [-face * 7, cy - 21]], color, { width: 1.5, blur: 4 });
  circle(ctx, -face * 7, cy - 22, 1.8, ACCENT, { fill: 1, blur: 8, width: 1 });
  ctx.restore();

  if (r.stun > 0) {
    for (let i = 0; i < 3; i++) {
      const ang = f.t / 110 + i * 2.1;
      const sx = at[0] + Math.cos(ang) * 16, sy = at[1] - 58 + Math.sin(ang) * 5;
      stroke(ctx, [[sx - 3, sy], [sx + 3, sy]], ACCENT, { width: 1.5, blur: 8 });
      stroke(ctx, [[sx, sy - 3], [sx, sy + 3]], ACCENT, { width: 1.5, blur: 8 });
    }
  }
  if (f.me === p && v.clock[0] < 150) {
    text(ctx, 'YOU', at[0], at[1] - 72, { size: 13, color, spacing: 3 });
  }
}

// marker is the warning on the cube a hazard is dropping onto: a dashed
// outline closing in as it comes.
function marker(ctx, [x, y], h, s, t) {
  const k = 0.6 + 0.8 * h.drop / s.dropTicks;
  const color = h.kind === 'reverter' ? ERASE : h.kind === 'spark' ? ACCENT : INK;
  stroke(ctx, [[x, y - s.b * k], [x + s.a * k, y], [x, y + s.b * k], [x - s.a * k, y]], color,
    { width: 1.5, blur: 6, close: true, dash: [5, 5] });
}

// hazard draws h where it is: dropping in from above, hopping down the
// pyramid, or falling away off it.
function hazard(ctx, h, s, pos, v, f) {
  const at = where(h.cell, h.from, h.hop, s.hazardHop, 22, h.fall, pos, s);
  ctx.save();
  if (h.drop > 0) {
    at[1] -= 260 * (h.drop / s.dropTicks) ** 2;
    ctx.globalAlpha *= 1 - 0.6 * h.drop / s.dropTicks;
  }
  if (h.fall > 0) ctx.globalAlpha *= Math.max(0, 1 - h.fall / 50);
  const squash = h.drop > 0 || h.fall > 0 ? 0 : spring(h.hop, s.hazardHop);
  if (h.kind === 'spark') spark(ctx, at, f.t, h.id);
  else if (h.kind === 'chaser') chaser(ctx, at, squash, h, v, pos, f.t);
  else reverter(ctx, at, squash, f.t);
  ctx.restore();
}

// spark is a crackling amber ball of charge with jagged arcs flickering
// out of it.
function spark(ctx, [x, y], t, id) {
  const cy = y - 16;
  circle(ctx, x, cy, 10, ACCENT, { fill: 0.15, blur: 16, width: 1 });
  circle(ctx, x, cy, 7, ACCENT, { fill: 0.9, blur: 16, width: 1.5 });
  circle(ctx, x, cy, 2.5, INK, { fill: 1, blur: 8, width: 1 });
  for (let i = 0; i < 6; i++) {
    const ang = i * 1.0472 + t / 90 + id;
    const len = 19 + 5 * Math.sin(t / 37 + i * 3 + id);
    const mx = x + Math.cos(ang + 0.4) * len * 0.55, my = cy + Math.sin(ang + 0.4) * len * 0.55;
    stroke(ctx, [[x + Math.cos(ang) * 7, cy + Math.sin(ang) * 7], [mx, my], [x + Math.cos(ang) * len, cy + Math.sin(ang) * len]],
      ACCENT, { width: 1.6, blur: 10 });
  }
}

// chaser is the hunter: an accordion stack of hexagonal plates, wide at
// the bottom, that squeezes down to hop, with a scanning amber slit on its
// top plate turned toward whoever it's after.
function chaser(ctx, [x, y], squash, h, v, pos, t) {
  let look = 0;
  if (h.prey >= 0) {
    const [px] = pos(v.players[h.prey].cell);
    look = Math.max(-1, Math.min(1, (px - x) / 60));
  }
  ctx.save();
  ctx.translate(x, y);
  ctx.scale(1.35, 1.35);
  const gap = 9 - 4 * Math.max(0, squash);
  for (let i = 0; i < 4; i++) {
    const w = 17 - i * 2.5, cy = -4 - i * gap;
    const hex = [[-w, cy], [-w / 2, cy - 4], [w / 2, cy - 4], [w, cy], [w / 2, cy + 4], [-w / 2, cy + 4]];
    fill(ctx, hex, BG, 1);
    stroke(ctx, hex, INK, { width: 1.6, blur: 8, close: true });
  }
  const top = -4 - 4 * gap;
  const head = [[-10, top], [-6, top - 10], [6, top - 10], [10, top], [6, top + 4], [-6, top + 4]];
  fill(ctx, head, BG, 1);
  stroke(ctx, head, INK, { width: 1.8, blur: 10, close: true });
  const sx = look * 4 + Math.sin(t / 140) * 1.5;
  stroke(ctx, [[sx - 4, top - 4], [sx + 4, top - 4]], ACCENT, { width: 2.6, blur: 12 });
  stroke(ctx, [[0, top - 10], [0, top - 17]], INK, { width: 1, blur: 4 });
  circle(ctx, 0, top - 18, 1.6, ACCENT, { fill: 1, blur: 8, width: 1 });
  ctx.restore();
}

// reverter is the eraser: a hollow downward wedge of cold green with a
// scan line sweeping across it and drips falling from its point.
function reverter(ctx, [x, y], squash, t) {
  ctx.save();
  ctx.translate(x, y);
  ctx.scale(1.35, 1.35);
  const cy = -20 + 4 * Math.max(0, squash);
  const wedge = [[-15, cy - 10], [15, cy - 10], [0, cy + 14]];
  fill(ctx, wedge, BG, 1);
  fill(ctx, wedge, ERASE, 0.12);
  stroke(ctx, wedge, ERASE, { width: 2, blur: 10, close: true });
  const k = (Math.sin(t / 160) + 1) / 2;
  const sy = cy - 10 + 20 * k, half = 15 * (1 - (sy - (cy - 10)) / 24);
  stroke(ctx, [[-half, sy], [half, sy]], INK, { width: 1.2, blur: 6 });
  for (let i = 0; i < 2; i++) {
    const d = (t / 9 + i * 9) % 18;
    circle(ctx, 0, cy + 16 + d, 1.4, ERASE, { fill: 1, blur: 6, width: 1 });
  }
  ctx.restore();
}

// clash is the flash where both players came down on one cube together.
function clash(ctx, x, y, k) {
  ctx.save();
  ctx.globalAlpha *= 1 - k;
  for (let i = 0; i < 8; i++) {
    const ang = i * Math.PI / 4;
    const r0 = 6 + 20 * k, r1 = 14 + 30 * k;
    stroke(ctx, [[x + Math.cos(ang) * r0, y + Math.sin(ang) * r0], [x + Math.cos(ang) * r1, y + Math.sin(ang) * r1]],
      INK, { width: 2, blur: 10 });
  }
  ctx.restore();
}

function ellipse(cx, cy, rx, ry) {
  const pts = [];
  for (let i = 0; i < 16; i++) {
    const ang = i / 16 * Math.PI * 2;
    pts.push([cx + Math.cos(ang) * rx, cy + Math.sin(ang) * ry]);
  }
  return pts;
}

// fill fills a polygon with color at the opacity given.
function fill(ctx, pts, color, alpha) {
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
// Here it's a small pyramid of three cubes, their tops painted one at a
// time and then wiped.
export function icon(ctx, r, t, color) {
  const k = r / 40;
  const a = 13, b = 7.5, side = 13;
  const thin = { width: 1.2 / k, blur: 0 };
  ctx.save();
  ctx.scale(k, k);
  ctx.translate(0, -(b + 2 * side) / 2);
  const painted = Math.floor(t / 900) % 4;
  [[0, 0], [-a, b + side], [a, b + side]].forEach(([x, y], i) => {
    const top = [[x, y - b], [x + a, y], [x, y + b], [x - a, y]];
    const left = [[x - a, y], [x, y + b], [x, y + b + side], [x - a, y + side]];
    const right = [[x + a, y], [x, y + b], [x, y + b + side], [x + a, y + side]];
    fill(ctx, left, color, 0.18);
    fill(ctx, right, color, 0.08);
    ctx.save();
    ctx.globalAlpha *= 0.55;
    stroke(ctx, left, color, { ...thin, close: true });
    stroke(ctx, right, color, { ...thin, close: true });
    ctx.restore();
    if (i < painted) {
      fill(ctx, top, color, 0.45);
      stroke(ctx, top, color, { width: 2 / k, blur: 12, close: true });
      const inner = top.map(([px, py]) => [x + (px - x) * 0.5, y + (py - y) * 0.5]);
      stroke(ctx, inner, ACCENT, { width: 1 / k, blur: 6, close: true });
    } else {
      stroke(ctx, top, color, { width: 1.5 / k, blur: 4, close: true });
    }
  });
  ctx.restore();
}
