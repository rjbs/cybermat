// Gravity Well: draws the spacewar view.  Units match the play area; the
// star, the sizes of things, each ship's fuel and torpedo loads and the
// starfield come from the round's setup.

import { PLAYER, INK, DIM, MUTE, ACCENT, stroke, circle, text, boom } from '../style.js';

const DRIFT = 0.004; // how fast the starfield creeps left, in units per ms
const PANEL = 120;   // the width of each player's gauges

// The two ships of the original, facing right, in units of the ship's
// radius: player 0 flies the needle, player 1 the wedge.
const NEEDLE = [
  [1.35, 0], [0.4, -0.16], [-0.75, -0.16], [-1.05, -0.5], [-1.15, -0.5], [-1, -0.16],
  [-1, 0.16], [-1.15, 0.5], [-1.05, 0.5], [-0.75, 0.16], [0.4, 0.16],
];
const WEDGE = [[1.25, 0], [-0.85, -0.75], [-0.55, -0.3], [-0.85, 0], [-0.55, 0.3], [-0.85, 0.75]];
const HULLS = [NEEDLE, WEDGE];
const TAIL = [-1.05, -0.9]; // where each ship's exhaust starts

export function draw(ctx, v, f) {
  const s = f.setup;
  sky(ctx, s, f.t);
  star(ctx, s, v, f.t);

  v.torps.forEach(t => torp(ctx, t, s.torpR, PLAYER[t.p]));
  v.ships.forEach((ship, p) => {
    // The ship that's lost fades as the client's burst spreads over it.
    const k = ship.dead ? boom(f) : 0;
    if (k >= 0.6) return;
    ctx.save();
    ctx.globalAlpha *= 1 - k / 0.6;
    wrapped(s, ship, s.shipR * 1.5, (x, y) => craft(ctx, ship, x, y, p, s.shipR, f.t));
    ctx.restore();
  });

  v.ships.forEach((ship, p) => gauges(ctx, ship, s, p, p === 0 ? 16 : s.w - 16 - PANEL));
  if (v.collapsing) text(ctx, 'THE WELL IS COLLAPSING', s.w / 2, s.h - 24, { size: 14, color: ACCENT, spacing: 3 });
}

// sky is the starfield, creeping slowly leftward as the original's did.
function sky(ctx, s, t) {
  ctx.save();
  for (const st of s.sky) {
    const x = ((st.x - t * DRIFT) % s.w + s.w) % s.w;
    ctx.globalAlpha = [0, 0.3, 0.55, 0.9][st.b];
    ctx.fillStyle = st.b === 3 ? INK : MUTE;
    const r = st.b === 3 ? 1.5 : 1;
    ctx.fillRect(x - r / 2, st.y - r / 2, r, r);
  }
  ctx.restore();
}

// star is the sun at the center of the well: a bright core with
// flickering rays.  Once the well collapses it swells to its present
// reach, ringed by a slow pulse.
function star(ctx, s, v, t) {
  const r = v.reach;
  if (v.collapsing) {
    const k = (t / 1200) % 1;
    ctx.save();
    ctx.globalAlpha *= 0.6 * (1 - k);
    circle(ctx, s.starX, s.starY, r + 8 + 50 * k, ACCENT, { width: 1, blur: 8 });
    ctx.restore();
  }
  circle(ctx, s.starX, s.starY, r, ACCENT, { fill: 0.25, blur: 18 });
  circle(ctx, s.starX, s.starY, r * 0.4, INK, { fill: 0.9, blur: 14, width: 1 });
  for (let i = 0; i < 12; i++) {
    const a = i * Math.PI / 6 + t / 3000;
    const len = r * ((i % 2 ? 1.5 : 2) + 0.4 * Math.sin(t / 90 + i * 2.1) + 0.25 * Math.sin(t / 37 + i));
    stroke(ctx, [[s.starX + Math.cos(a) * r * 0.7, s.starY + Math.sin(a) * r * 0.7],
      [s.starX + Math.cos(a) * len, s.starY + Math.sin(a) * len]], ACCENT, { width: 1.5, blur: 10 });
  }
}

// wrapped calls draw at each place a thing of radius r at b shows: where
// it is, and across any edge it overlaps.
function wrapped(s, b, r, draw) {
  const xs = [b.x], ys = [b.y];
  if (b.x < r) xs.push(b.x + s.w);
  if (b.x > s.w - r) xs.push(b.x - s.w);
  if (b.y < r) ys.push(b.y + s.h);
  if (b.y > s.h - r) ys.push(b.y - s.h);
  for (const x of xs) for (const y of ys) draw(x, y);
}

// craft draws player p's ship at (x, y), with a flickering flame behind
// it while it burns.
function craft(ctx, ship, x, y, p, size, t) {
  const color = PLAYER[p];
  ctx.save();
  ctx.translate(x, y);
  ctx.rotate(ship.angle);
  ctx.scale(size, size);
  if (ship.burning) {
    const back = TAIL[p];
    const len = 0.7 + 0.35 * Math.abs(Math.sin(t / 31)) + 0.25 * Math.abs(Math.sin(t / 13));
    stroke(ctx, [[back, -0.22], [back - len, 0], [back, 0.22]], ACCENT, { width: 1.5 / size, blur: 10 });
  }
  stroke(ctx, HULLS[p], color, { close: true, width: 2 / size });
  ctx.restore();
}

// torp draws a torpedo with a short tail along its track.
function torp(ctx, t, r, color) {
  stroke(ctx, [[t.x - t.vx * 2.5, t.y - t.vy * 2.5], [t.x, t.y]], color, { width: 1, blur: 4 });
  circle(ctx, t.x, t.y, r, color, { fill: 1, blur: 10, width: 1 });
}

// gauges shows player p's fuel and torpedoes left, at x along the top.
function gauges(ctx, ship, s, p, x) {
  const color = PLAYER[p];
  const share = Math.max(0, ship.fuel / s.fuelMax);
  text(ctx, 'FUEL', x, 16, { size: 12, color: MUTE, align: 'left', spacing: 2 });
  stroke(ctx, [[x, 30], [x + PANEL, 30]], DIM, { width: 3, blur: 0 });
  if (share > 0) stroke(ctx, [[x, 30], [x + PANEL * share, 30]], share > 0.2 ? color : ACCENT, { width: 3, blur: 6 });
  const step = PANEL / s.torpsMax;
  for (let i = 0; i < s.torpsMax; i++) {
    const cx = x + step * (i + 0.5);
    if (i < ship.torps) circle(ctx, cx, 44, 2.5, color, { fill: 1, blur: 6, width: 1 });
    else circle(ctx, cx, 44, 2.5, DIM, { blur: 0, width: 1 });
  }
}

// icon draws the game's emblem for a washing machine's window: centred
// on the origin, within radius r, at time t (ms), in color for its
// linework.  The caller has already clipped to the window and will
// rotate it.
//
// Here it's the star at the bottom of the well with the needle and the
// wedge falling round it.
export function icon(ctx, r, t, color) {
  const k = r / 40;
  ctx.save();
  ctx.scale(k, k);
  const sr = 5;
  circle(ctx, 0, 0, sr, ACCENT, { width: 1.5 / k, fill: 0.5, blur: 14 });
  for (let i = 0; i < 8; i++) {
    const a = i * Math.PI / 4 + t / 3000;
    const len = sr * ((i % 2 ? 1.6 : 2.2) + 0.3 * Math.sin(t / 120 + i * 2.1));
    stroke(ctx, [[Math.cos(a) * sr * 1.3, Math.sin(a) * sr * 1.3], [Math.cos(a) * len, Math.sin(a) * len]], ACCENT,
      { width: 1.2 / k, blur: 8 });
  }
  HULLS.forEach((hull, i) => {
    const a = -t / 2400 + i * Math.PI;
    const orbit = 25;
    ctx.save();
    ctx.translate(Math.cos(a) * orbit, Math.sin(a) * orbit);
    ctx.rotate(a - Math.PI / 2);
    ctx.scale(11, 11);
    stroke(ctx, hull, color, { width: 2 / k / 11, blur: 8, close: true });
    ctx.restore();
  });
  ctx.restore();
}
