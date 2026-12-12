// Skyline: draws the gorillas view.  City units match the play area, and the
// city, the throwers' places and the wind come from the round's setup.  The
// windows are scenery only, lit by a hash of where they are so they hold
// still from frame to frame.

import { PLAYER, INK, DIM, MUTE, BG, ACCENT, stroke, box, circle, solid, text, boom } from '../style.js';

const POWER_SCALE = 4;
const WIN_W = 6, WIN_H = 9, WIN_DX = 15, WIN_DY = 22;

function lit(i, col, row) {
  const h = Math.imul(i + 1, 73856093) ^ Math.imul(col + 7, 19349663) ^ Math.imul(row + 3, 83492791);
  return (h >>> 0) % 100;
}

function inHole(holes, x, y) {
  return holes.some(h => Math.hypot(x - h.x, y - h.y) < h.r + 4);
}

function windows(ctx, s, v) {
  ctx.save();
  s.buildings.forEach((b, i) => {
    const cols = Math.floor((b.w - 8) / WIN_DX);
    const x0 = b.x + (b.w - (cols - 1) * WIN_DX - WIN_W) / 2;
    for (let row = 0, y = b.top + 14; y < s.h - WIN_H; row++, y += WIN_DY) {
      for (let col = 0; col < cols; col++) {
        const n = lit(i, col, row), x = x0 + col * WIN_DX;
        if (n >= 34 || inHole(v.holes, x + WIN_W / 2, y + WIN_H / 2)) continue;
        ctx.globalAlpha = n < 24 ? 0.22 : 0.12;
        ctx.fillStyle = n < 24 ? ACCENT : INK;
        ctx.fillRect(x, y, WIN_W, WIN_H);
      }
    }
  });
  ctx.restore();
}

// craters punch the blasted holes out of the buildings: clipped to the
// buildings, so a crater at a roof's edge reads as a bite out of it.
function craters(ctx, s, v) {
  if (!v.holes.length) return;
  ctx.save();
  ctx.beginPath();
  for (const b of s.buildings) ctx.rect(b.x, b.top, b.w, s.h - b.top);
  ctx.clip();
  ctx.fillStyle = BG;
  for (const c of v.holes) {
    ctx.beginPath();
    ctx.arc(c.x, c.y, c.r, 0, Math.PI * 2);
    ctx.fill();
  }
  for (const c of v.holes) circle(ctx, c.x, c.y, c.r, DIM, { width: 1.5, blur: 0 });
  ctx.restore();
}

function trail(ctx, pts, color) {
  if (!pts) return;
  ctx.save();
  ctx.globalAlpha = 0.45;
  for (let i = 0; i < pts.length; i++) solid(ctx, pts[i][0] - 1, pts[i][1] - 1, 2, 2, color, { blur: 0 });
  ctx.restore();
}

// figure draws a thrower as a small stick figure, its throwing arm along
// the aim.
function figure(ctx, feet, dir, color, aim) {
  const { x, y } = feet;
  circle(ctx, x, y - 22, 4.5, color, { width: 2 });
  stroke(ctx, [[x, y - 17], [x, y - 8]], color);
  stroke(ctx, [[x - 5 * dir, y], [x, y - 8], [x + 5 * dir, y]], color);
  stroke(ctx, [[x, y - 14], [x - 6 * dir, y - 7]], color);
  stroke(ctx, [[x, y - 14], [x + aim[0] * 9, y - 14 + aim[1] * 9]], color);
}

// windArrow draws an arrow along y from x0 to x1.
function windArrow(ctx, x0, x1, y) {
  const d = Math.sign(x1 - x0);
  stroke(ctx, [[x0, y], [x1, y]], ACCENT, { width: 2 });
  stroke(ctx, [[x1 - d * 7, y - 5], [x1, y], [x1 - d * 7, y + 5]], ACCENT, { width: 2 });
}

function wind(ctx, s) {
  const cx = s.w / 2, y = 26;
  text(ctx, 'WIND', cx, 10, { size: 11, color: MUTE, spacing: 3 });
  const strength = Math.round(Math.abs(s.wind) * 10);
  if (strength === 0) {
    text(ctx, 'CALM', cx, y, { size: 13, color: ACCENT, spacing: 2 });
    return;
  }
  // Wind blows outward from the middle (above zero) or inward toward it,
  // the same on both halves.
  const len = 14 + strength * 6;
  text(ctx, `${strength}`, cx, y, { size: 14, color: ACCENT, weight: 700 });
  if (s.wind > 0) {
    windArrow(ctx, cx - 14, cx - 14 - len, y);
    windArrow(ctx, cx + 14, cx + 14 + len, y);
  } else {
    windArrow(ctx, cx - 14 - len, cx - 14, y);
    windArrow(ctx, cx + 14 + len, cx + 14, y);
  }
}

export function draw(ctx, v, f) {
  const s = f.setup, { w, h } = s;

  windows(ctx, s, v);
  for (const b of s.buildings) box(ctx, b.x, b.top, b.w, h - b.top + 4, DIM, { width: 2, blur: 0 });
  craters(ctx, s, v);

  wind(ctx, s);
  for (const p of [0, 1]) {
    const best = v.best[p] < 0 ? '—' : `${v.best[p]}`;
    const opts = { size: 12, color: PLAYER[p], spacing: 2, align: p ? 'right' : 'left' };
    text(ctx, `NEAREST ${best}`, p ? w - 16 : 16, 16, opts);
  }

  v.trails.forEach((pts, p) => trail(ctx, pts, PLAYER[p]));

  v.aims.forEach((t, p) => {
    const dir = p ? -1 : 1;
    const a = t.angle * Math.PI / 180;
    const aim = [dir * Math.cos(a), -Math.sin(a)];
    // A hit thrower fades out under the burst the client draws for it,
    // timed from the round's end.
    ctx.save();
    if (v.hit[p]) ctx.globalAlpha *= Math.max(0, 1 - boom(f) * 1.6);
    figure(ctx, s.feet[p], dir, PLAYER[p], aim);
    ctx.restore();
    if (v.done) return;

    const { x: hx, y: hy } = s.hands[p];
    const full = s.maxPower * POWER_SCALE, len = t.power * POWER_SCALE;
    stroke(ctx, [[hx, hy], [hx + aim[0] * full, hy + aim[1] * full]], DIM, { width: 1, blur: 0, dash: [2, 4] });
    ctx.save();
    ctx.globalAlpha = v.ready[p] ? 0.9 : 0.35;
    stroke(ctx, [[hx, hy], [hx + aim[0] * len, hy + aim[1] * len]], PLAYER[p], { width: 2 });
    ctx.restore();
  });

  for (const c of v.shots) circle(ctx, c.x, c.y, 4, ACCENT, { fill: 1, blur: 14 });
}

// icon draws the game's emblem for a washing machine's window: centred
// on the origin, within radius r, at time t (ms), in color for its
// linework.  The caller has already clipped to the window and will
// rotate it.
//
// Here it's three tower blocks with a few lit windows, and a shot lobbed
// from one rooftop over to another.
export function icon(ctx, r, t, color) {
  const k = r / 40;
  ctx.save();
  ctx.scale(k, k);
  const towers = [[-30, -4, 16], [-12, -12, 18], [8, 2, 20]];
  ctx.save();
  ctx.globalAlpha *= 0.55;
  ctx.fillStyle = ACCENT;
  for (const [x, y] of [[-26, 2], [-8, -6], [-8, 6], [12, 8], [20, 8], [12, 18]]) ctx.fillRect(x, y, 3, 5);
  ctx.restore();
  for (const [x, y, w] of towers) box(ctx, x, y, w, 30 - y, color, { width: 2 / k, blur: 4 });
  const arc = u => [-22 + 40 * u, -4 + 6 * u - 104 * u * (1 - u)];
  const pts = [];
  for (let i = 0; i <= 14; i++) pts.push(arc(i / 14));
  stroke(ctx, pts, color, { width: 1.2 / k, blur: 0, dash: [2 / k, 4 / k] });
  const u = (t / 2200) % 1;
  const [bx, by] = arc(u);
  circle(ctx, bx, by, 2.8, ACCENT, { width: 1 / k, fill: 1, blur: 12 });
  ctx.restore();
}
