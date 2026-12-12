// Bastion: draws the missile view, two halves side by side, player 0
// left.  Each half is in its own coordinates, drawn `half` to the right
// for player 1; the ground's layout comes from the round's setup.

import { PLAYER, INK, DIM, MUTE, ACCENT, stroke, solid, circle, text } from '../style.js';

// IMPACT_MS is how long a missile striking open ground flashes.
const IMPACT_MS = 400;

// skyline is a city's glyph: towers of a few heights, as one outline
// along the ground, centred on x.
const TOWERS = [[-15, 9], [-9, 19], [-3, 13], [3, 24], [9, 11], [15, 0]];

function city(ctx, x, ground, w, color, standing) {
  if (!standing) {
    stroke(ctx, [[x - w / 2, ground], [x - 9, ground - 4], [x - 3, ground - 2], [x + 4, ground - 6],
      [x + 10, ground - 1], [x + w / 2, ground]], DIM, { width: 1.5, blur: 0 });
    return;
  }
  const pts = [[x - w / 2, ground]];
  for (let i = 0; i < TOWERS.length - 1; i++) {
    const [x0, h] = TOWERS[i], x1 = TOWERS[i + 1][0];
    pts.push([x + x0, ground - h], [x + x1, ground - h]);
  }
  pts.push([x + w / 2, ground]);
  stroke(ctx, pts, color, { width: 1.5, blur: 8 });
  // A few lit windows.
  for (const [dx, dy] of [[-7, 12], [5, 16], [5, 9], [-12, 5]]) solid(ctx, x + dx, ground - dy, 2, 2, ACCENT, { blur: 4 });
}

function base(ctx, x, ground, s, color, standing, ammo, aimX, aimY) {
  const r = s.baseW / 2;
  if (!standing) {
    stroke(ctx, [[x - r, ground], [x - r / 2, ground - 5], [x, ground - 2], [x + r / 2, ground - 7], [x + r, ground]],
      DIM, { width: 1.5, blur: 0 });
  } else {
    ctx.save();
    ctx.beginPath();
    ctx.ellipse(x, ground, r, s.baseH, 0, Math.PI, 0);
    ctx.strokeStyle = color;
    ctx.lineWidth = 2;
    ctx.shadowColor = color;
    ctx.shadowBlur = 8;
    ctx.stroke();
    ctx.restore();
    // The barrel leans toward the crosshair.
    const top = ground - s.baseH, a = Math.atan2(aimY - top, aimX - x);
    stroke(ctx, [[x, top], [x + Math.cos(a) * 10, top + Math.sin(a) * 10]], color, { width: 2.5, blur: 6 });
  }
  // Shots left, as pips under the base.
  const step = s.baseW / s.baseAmmo;
  for (let i = 0; i < s.baseAmmo; i++) {
    const lit = standing && i < ammo;
    solid(ctx, x - r + i * step + 0.5, ground + 7, step - 1.2, 6, lit ? color : DIM, { blur: lit ? 5 : 0 });
  }
}

function crosshair(ctx, x, y, color) {
  const g = 3, l = 9;
  for (const [dx, dy] of [[1, 0], [-1, 0], [0, 1], [0, -1]]) {
    stroke(ctx, [[x + dx * g, y + dy * g], [x + dx * l, y + dy * l]], color, { width: 2, blur: 8 });
  }
}

function half(ctx, h, p, f) {
  const s = f.setup, color = PLAYER[p], ground = s.ground;
  ctx.save();
  ctx.translate(p * s.half, 0);

  stroke(ctx, [[4, ground], [s.half - 4, ground]], DIM, { width: 1.5, blur: 0 });
  s.cities.forEach((x, i) => city(ctx, x, ground, s.cityW, color, h.cities[i]));
  s.bases.forEach((x, i) => base(ctx, x, ground, s, color, h.bases[i], h.ammo[i], h.cross[0], h.cross[1]));

  for (const [x0, y0, x, y, sent] of h.missiles) {
    // A missile sent over is drawn in the color of the one who sent it.
    const c = sent ? PLAYER[1 - p] : ACCENT;
    ctx.save();
    ctx.globalAlpha *= 0.55;
    stroke(ctx, [[x0, y0], [x, y]], c, { width: 1.2, blur: 4 });
    ctx.restore();
    solid(ctx, x - 1.5, y - 1.5, 3, 3, INK, { blur: 10 });
    circle(ctx, x, y, 3.5, c, { width: 1, blur: 8 });
  }

  for (const [x, y, tx, ty, base] of h.shots) {
    const bx = s.bases[base], by = s.ground - s.baseH;
    stroke(ctx, [[bx, by], [x, y]], color, { width: 1.2, blur: 4 });
    solid(ctx, x - 1.5, y - 1.5, 3, 3, INK, { blur: 8 });
    stroke(ctx, [[tx - 4, ty - 4], [tx + 4, ty + 4]], color, { width: 1.2, blur: 0 });
    stroke(ctx, [[tx - 4, ty + 4], [tx + 4, ty - 4]], color, { width: 1.2, blur: 0 });
  }

  for (const [x, y, r] of h.blasts) {
    const k = r / s.blastR;
    circle(ctx, x, y, r, color, { width: 2, blur: 16, fill: 0.12 });
    circle(ctx, x, y, r * 0.6, INK, { width: 1, blur: 10 });
    if (k > 0.4) circle(ctx, x, y, r * 1.12, ACCENT, { width: 1, blur: 6 });
  }

  for (const ev of f.recent) {
    if (ev.kind !== 'impact' || ev.player !== p || ev.age >= IMPACT_MS) continue;
    const k = ev.age / IMPACT_MS;
    ctx.save();
    ctx.globalAlpha *= 1 - k;
    circle(ctx, ev.x - p * s.half, ev.y, 4 + 14 * k, ACCENT, { width: 1.5, blur: 10 });
    ctx.restore();
  }

  crosshair(ctx, h.cross[0], h.cross[1], color);

  // The tally along the bottom: cities and shots left, missiles to come.
  const cities = h.cities.filter(Boolean).length;
  const ammo = h.ammo.reduce((n, a, i) => n + (h.bases[i] ? a : 0), 0);
  const y = s.h - 9;
  text(ctx, `CITIES ${cities}`, 72, y, { size: 12, color, spacing: 2, align: 'left', blur: 4 });
  text(ctx, `SHOTS ${ammo}`, s.half / 2, y, { size: 12, color: MUTE, spacing: 2 });
  if (h.coming) text(ctx, `INBOUND ${h.coming}`, s.half - 72, y, { size: 12, color: ACCENT, spacing: 2, align: 'right' });
  ctx.restore();
}

export function draw(ctx, v, f) {
  const s = f.setup;
  stroke(ctx, [[s.half, 0], [s.half, s.h]], DIM, { dash: [10, 14], blur: 0 });
  v.halves.forEach((h, p) => half(ctx, h, p, f));
}

// icon draws the game's emblem for a washing machine's window: centred
// on the origin, within radius r, at time t (ms), in color for its
// linework.  The caller has already clipped to the window and will
// rotate it.
//
// Here it's a dome on the ground, a missile trail falling toward it, and
// a blast swelling and fading across the trail's head.
export function icon(ctx, r, t, color) {
  const k = r / 40;
  ctx.save();
  ctx.scale(k, k);
  const w = 1.6 / k;
  stroke(ctx, [[-30, 24], [30, 24]], color, { width: w, blur: 0 });
  ctx.beginPath();
  ctx.ellipse(0, 24, 13, 10, 0, Math.PI, 0);
  ctx.strokeStyle = color;
  ctx.lineWidth = 2.5 / k;
  ctx.shadowColor = color;
  ctx.shadowBlur = 10;
  ctx.stroke();
  ctx.shadowBlur = 0;
  stroke(ctx, [[0, 14], [5, 8]], color, { width: 3 / k, blur: 6 });

  ctx.save();
  ctx.globalAlpha *= 0.7;
  stroke(ctx, [[-28, -30], [-8, -6]], ACCENT, { width: 1.5 / k, blur: 6 });
  ctx.restore();
  const phase = (t % 1800) / 1800, swell = Math.sin(Math.PI * phase);
  circle(ctx, -8, -6, 4 + 13 * swell, color, { width: 2.5 / k, blur: 14, fill: 0.15 });
  solid(ctx, -10, -8, 4, 4, INK, { blur: 10 });
  ctx.restore();
}
