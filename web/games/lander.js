// Touchdown: draws the lander view.  Units match the play area; each
// player's half arrives already placed, player 1's mirrored to the right.

import { PLAYER, INK, DIM, MUTE, ACCENT, stroke, solid, text, explosion } from '../style.js';

const BOOM_MS = 1300; // how long a crash's explosion takes to play out
const FOOT = 12;   // feet below the lander's center
const SCALE = 20;  // readout units per play-area unit per tick
const PANEL = 140; // the width of each instrument panel

// The lander in its own frame, upright, y down, centered on the body.
const CABIN = [[-6, -2], [-6, -7], [-3, -10], [3, -10], [6, -7], [6, -2]];
const STAGE = [[-8, -2], [8, -2], [8, 4], [-8, 4]];
const NOZZLE = [[-3, 4], [-4, 7], [4, 7], [3, 4]];
const LEGS = [
  [[-6, 4], [-12, 12]], [[6, 4], [12, 12]],
  [[-15, 12], [-9, 12]], [[9, 12], [15, 12]],
];

export function draw(ctx, v, f) {
  const { w, h } = f.area;
  stroke(ctx, [[w / 2, 0], [w / 2, h]], DIM, { dash: [10, 14], blur: 0 });
  for (let p = 0; p < 2; p++) {
    ground(ctx, v.terrain[p], v.pads[p], f.t);
    lander(ctx, v.landers[p], p, f.t, f.after);
    readout(ctx, v, p, p === 0 ? 16 : w - 16 - PANEL);
  }
}

function ground(ctx, terrain, pad, t) {
  stroke(ctx, terrain, DIM, { width: 2, blur: 4 });
  stroke(ctx, [[pad.x0, pad.y], [pad.x1, pad.y]], ACCENT, { width: 4, blur: 10 });
  const lit = Math.floor(t / 400) % 2 === 0;
  for (const x of [pad.x0, pad.x1]) {
    stroke(ctx, [[x, pad.y], [x, pad.y + 10]], ACCENT, { width: 1, blur: 0 });
    if (lit) solid(ctx, x - 2, pad.y - 6, 4, 4, ACCENT, { blur: 10 });
  }
}

// after is how long ago, in ms, the round ended, or null while it runs.
function lander(ctx, l, p, t, after) {
  const color = PLAYER[p];
  if (l.crashed) {
    // A crash ends the round, so the time since is the explosion's clock;
    // with none to go by, show only the settled wreck.
    const k = after == null ? 1 : after / BOOM_MS;
    wreck(ctx, l, color, k);
    explosion(ctx, l.x, l.y, k, color, { size: 110, shards: 20 });
    return;
  }
  ctx.save();
  ctx.translate(l.x, l.y);
  ctx.rotate(l.angle);
  if (l.firing) {
    const len = 9 + 5 * Math.abs(Math.sin(t / 37)) + 3 * Math.abs(Math.sin(t / 13));
    stroke(ctx, [[-3, 8], [0, 8 + len], [3, 8]], color, { width: 1.5, blur: 12 });
  }
  stroke(ctx, CABIN, color, { close: true });
  stroke(ctx, STAGE, color, { close: true });
  stroke(ctx, NOZZLE, color, { width: 1.5 });
  for (const leg of LEGS) stroke(ctx, leg, color, { width: 1.5 });
  ctx.restore();
  if (l.landed) text(ctx, 'LANDED', l.x, l.y - 30, { size: 13, color, spacing: 3, blur: 6 });
}

// wreck scatters the lander's parts where it came down, flung outward as
// the explosion runs (k from 0 to 1) and then lying still.
function wreck(ctx, l, color, k) {
  const spread = 0.3 + 1.7 * (1 - (1 - Math.min(1, k)) ** 2);
  for (let i = 0; i < 9; i++) {
    const a = i * 2.4 + l.x * 0.01;
    const r0 = (4 + (i % 3) * 5) * spread, r1 = r0 + 6 + (i % 4) * 3;
    const seg = [[l.x + Math.cos(a) * r0, l.y + Math.sin(a) * r0 * 0.6],
      [l.x + Math.cos(a + 0.5) * r1, l.y + Math.sin(a + 0.5) * r1 * 0.6]];
    stroke(ctx, seg, i % 3 ? color : ACCENT, { width: 1.5, blur: 8 });
  }
}

// groundY is the height of a half's terrain at x.
function groundY(terrain, x) {
  for (let i = 1; i < terrain.length; i++) {
    const [ax, ay] = terrain[i - 1], [bx, by] = terrain[i];
    if (x >= ax && x <= bx) return bx === ax ? Math.min(ay, by) : ay + (by - ay) * (x - ax) / (bx - ax);
  }
  return null;
}

// readout is the instrument panel for player p, laid out the same in the
// top outer corner of each half: fuel, altitude and both speeds, each
// speed amber while too fast to land.
function readout(ctx, v, p, x) {
  const l = v.landers[p];
  const color = PLAYER[p];
  const row = (label, value, y, tint) => {
    text(ctx, label, x, y, { size: 12, color: MUTE, align: 'left', spacing: 2 });
    text(ctx, value, x + PANEL, y, { size: 14, color: tint, align: 'right', weight: 700 });
  };

  const share = Math.max(0, l.fuel / v.fuelMax);
  row('FUEL', `${l.fuel}`, 18, share > 0.2 ? INK : ACCENT);
  stroke(ctx, [[x, 32], [x + PANEL, 32]], DIM, { width: 3, blur: 0 });
  if (share > 0) stroke(ctx, [[x, 32], [x + PANEL * share, 32]], color, { width: 3, blur: 6 });

  const g = groundY(v.terrain[p], l.x);
  const alt = g === null ? 0 : Math.max(0, (g - l.y - FOOT) / 2);
  row('ALT', `${Math.round(alt)}`, 50, INK);

  const hs = Math.round(Math.abs(l.vx) * SCALE), vs = Math.round(Math.abs(l.vy) * SCALE);
  const across = l.vx < -0.01 ? '← ' : l.vx > 0.01 ? '→ ' : '';
  const down = l.vy < -0.01 ? '↑ ' : l.vy > 0.01 ? '↓ ' : '';
  row('HORIZ', `${across}${hs}`, 70, Math.abs(l.vx) > v.safe.vx ? ACCENT : INK);
  row('VERT', `${down}${vs}`, 90, l.vy > v.safe.vy ? ACCENT : INK);
  if (Math.abs(l.angle) > v.safe.tilt && !l.crashed && !l.landed) {
    text(ctx, 'TILT', x, 110, { size: 12, color: ACCENT, align: 'left', spacing: 2 });
  }
}
