// Skyline: draws the gorillas view.  City units match the play area.  The
// windows are scenery only, lit by a hash of where they are so they hold
// still from frame to frame.

import { PLAYER, INK, DIM, MUTE, BG, ACCENT, stroke, box, circle, solid, text, explosion } from '../style.js';

const BOOM_MS = 1300; // how long a hit thrower's explosion takes to play out
const MAX_POWER = 16, POWER_SCALE = 4;
const HAND_RISE = 20, HIT_RADIUS = 20;
const BLAST_TIME = 24, CRATER = 16;
const WIN_W = 6, WIN_H = 9, WIN_DX = 15, WIN_DY = 22;

function lit(i, col, row) {
  const h = Math.imul(i + 1, 73856093) ^ Math.imul(col + 7, 19349663) ^ Math.imul(row + 3, 83492791);
  return (h >>> 0) % 100;
}

function inHole(holes, x, y) {
  return holes.some(h => Math.hypot(x - h.x, y - h.y) < h.r + 4);
}

function windows(ctx, v, h) {
  ctx.save();
  v.buildings.forEach((b, i) => {
    const cols = Math.floor((b.w - 8) / WIN_DX);
    const x0 = b.x + (b.w - (cols - 1) * WIN_DX - WIN_W) / 2;
    for (let row = 0, y = b.top + 14; y < h - WIN_H; row++, y += WIN_DY) {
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
function craters(ctx, v, h) {
  if (!v.holes.length) return;
  ctx.save();
  ctx.beginPath();
  for (const b of v.buildings) ctx.rect(b.x, b.top, b.w, h - b.top);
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
function figure(ctx, t, dir, color, aim) {
  const { x, y } = t;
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

function wind(ctx, v, w) {
  const cx = w / 2, y = 26;
  text(ctx, 'WIND', cx, 10, { size: 11, color: MUTE, spacing: 3 });
  const strength = Math.round(Math.abs(v.wind) * 10);
  if (strength === 0) {
    text(ctx, 'CALM', cx, y, { size: 13, color: ACCENT, spacing: 2 });
    return;
  }
  // Wind blows outward from the middle (above zero) or inward toward it,
  // the same on both halves.
  const len = 14 + strength * 6;
  text(ctx, `${strength}`, cx, y, { size: 14, color: ACCENT, weight: 700 });
  if (v.wind > 0) {
    windArrow(ctx, cx - 14, cx - 14 - len, y);
    windArrow(ctx, cx + 14, cx + 14 + len, y);
  } else {
    windArrow(ctx, cx - 14 - len, cx - 14, y);
    windArrow(ctx, cx + 14 + len, cx + 14, y);
  }
}

export function draw(ctx, v, f) {
  const { w, h } = f.area;

  windows(ctx, v, h);
  for (const b of v.buildings) box(ctx, b.x, b.top, b.w, h - b.top + 4, DIM, { width: 2, blur: 0 });
  craters(ctx, v, h);

  wind(ctx, v, w);
  for (const p of [0, 1]) {
    const best = v.best[p] < 0 ? '—' : `${v.best[p]}`;
    const opts = { size: 12, color: PLAYER[p], spacing: 2, align: p ? 'right' : 'left' };
    text(ctx, `NEAREST ${best}`, p ? w - 16 : 16, 16, opts);
  }

  v.trails.forEach((pts, p) => trail(ctx, pts, PLAYER[p]));

  v.throwers.forEach((t, p) => {
    const dir = p ? -1 : 1;
    const a = t.angle * Math.PI / 180;
    const aim = [dir * Math.cos(a), -Math.sin(a)];
    // A hit thrower goes up in a burst timed from the round's end, and
    // fades out as it does.
    const boom = v.hit[p] ? (f.after == null ? 1 : f.after / BOOM_MS) : 0;
    ctx.save();
    if (v.hit[p]) ctx.globalAlpha *= Math.max(0, 1 - boom * 1.6);
    figure(ctx, t, dir, PLAYER[p], aim);
    ctx.restore();
    if (v.hit[p]) explosion(ctx, t.x, t.y - 12, boom, PLAYER[p], { size: 130, shards: 22 });
    if (v.done) return;

    const hx = t.x + dir * 6, hy = t.y - HAND_RISE;
    const full = MAX_POWER * POWER_SCALE, len = t.power * POWER_SCALE;
    stroke(ctx, [[hx, hy], [hx + aim[0] * full, hy + aim[1] * full]], DIM, { width: 1, blur: 0, dash: [2, 4] });
    ctx.save();
    ctx.globalAlpha = v.ready[p] ? 0.9 : 0.35;
    stroke(ctx, [[hx, hy], [hx + aim[0] * len, hy + aim[1] * len]], PLAYER[p], { width: 2 });
    ctx.restore();
  });

  for (const s of v.shots) circle(ctx, s.x, s.y, 4, ACCENT, { fill: 1, blur: 14 });

  for (const b of v.blasts) {
    // A hit's own burst is drawn over the thrower it hit.
    if (v.done && b.hit) continue;
    const k = Math.min(1, b.age / BLAST_TIME);
    const reach = b.hit ? HIT_RADIUS * 2.2 : CRATER * 1.4;
    ctx.save();
    ctx.globalAlpha = 1 - k;
    circle(ctx, b.x, b.y, 3 + k * reach, ACCENT, { width: 2.5, blur: 12 });
    if (b.hit) circle(ctx, b.x, b.y, 2 + k * reach * 0.6, INK, { width: 1.5, blur: 8 });
    ctx.restore();
  }
}
