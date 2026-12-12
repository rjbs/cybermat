// Updraft: draws the game's view.  Units match the play area; the ledges,
// the lava, the spawn points and a rider's proportions all come from the
// round's setup.

import { PLAYER, INK, DIM, MUTE, ACCENT, BG, stroke, circle, text } from '../style.js';

// The mount and its rider are drawn in a frame of their own: facing right,
// y down, feet at the origin, and RIG units tall, scaled to the setup's
// riderH.  The lance is placed by the setup directly, and the bird keeps
// its head below it.
const RIG = 40;
const BODY = [[-13, -17], [-8, -22], [2, -23], [8, -20], [9, -15], [4, -11], [-6, -10], [-11, -13]];
const NECK = [[7, -18], [11, -21], [13, -24]];
const HEAD = [[12, -24], [14, -26], [17, -25], [23, -22], [16, -21]];
const TAIL = [[-13, -17], [-20, -21], [-17, -16], [-21, -15], [-11, -13]];
const SEAT = [-3, -22]; // where the rider sits
const HELM = [-2, -36];
// The near wing at the top of its stroke and the bottom, from the
// shoulder round its feathered tips and back; and folded, on the ground.
const WING_UP = [[-1, -20], [-8, -30], [-19, -38], [-15, -31], [-18, -29], [-12, -24], [-8, -20]];
const WING_DOWN = [[-1, -20], [-5, -12], [-12, -2], [-11, -9], [-16, -8], [-11, -14], [-8, -20]];
const WING_FOLD = [[-1, -20], [-9, -22], [-17, -19], [-11, -17], [-6, -17]];

export function draw(ctx, v, f) {
  const s = f.setup;
  lava(ctx, s, f.t);
  for (const l of s.ledges) ledge(ctx, l, s);
  for (let p = 0; p < 2; p++) pad(ctx, s.spawns[p], p, v.riders[p], s, f.t);

  text(ctx, `${v.score[0]}`, s.w / 2 - 60, 50, { size: 44, weight: 700, color: PLAYER[0], blur: 6 });
  text(ctx, `${v.score[1]}`, s.w / 2 + 60, 50, { size: 44, weight: 700, color: PLAYER[1], blur: 6 });
  if (v.suddenDeath) text(ctx, 'NEXT POINT WINS', s.w / 2, 92, { size: 14, color: ACCENT, spacing: 3 });

  for (let p = 0; p < 2; p++) {
    const r = v.riders[p];
    if (r.down > 0) continue;
    // A rider near an edge shows on both sides of the wrap at once.
    for (const dx of [-s.w, 0, s.w]) {
      const x = r.x + dx;
      if (x < -s.riderW * 2 || x > s.w + s.riderW * 2) continue;
      ctx.save();
      if (r.shield > 0) ctx.globalAlpha *= Math.floor(f.t / 90) % 2 ? 0.35 : 0.85;
      rider(ctx, r, x, PLAYER[p], s);
      ctx.restore();
    }
  }
}

// lava is the deadly lake along the bottom: a glowing surface that rolls
// with time, a few tongues of flame, and a faint wash beneath.
function lava(ctx, s, t) {
  const y0 = s.lavaY;
  ctx.save();
  ctx.globalAlpha *= 0.12;
  ctx.fillStyle = ACCENT;
  ctx.fillRect(0, y0, s.w, s.h - y0);
  ctx.restore();
  const surface = [];
  for (let x = 0; x <= s.w; x += 12) {
    surface.push([x, y0 + 2 * Math.sin(x / 37 + t / 300) + 1.5 * Math.sin(x / 13 - t / 210)]);
  }
  stroke(ctx, surface, ACCENT, { width: 2, blur: 12 });
  for (let i = 0; i < 9; i++) {
    const x = (i * 113 + 40) % s.w;
    const k = (t / 900 + i * 0.37) % 1;
    const tall = 14 * Math.sin(k * Math.PI);
    stroke(ctx, [[x - 5, y0], [x + 2 * Math.sin(t / 120 + i), y0 - tall], [x + 5, y0]], ACCENT,
      { width: 1.5, blur: 10 });
  }
}

// ledge is one floating platform: a slab of rock, ragged underneath, that
// hides what's behind it, with its walking surface lit.  The rag stays
// within the ledge's depth, which is where a rider's head meets it.
function ledge(ctx, l, s) {
  const deep = Math.min(l.thick, s.h - l.y);
  const outline = [[l.x0, l.y]];
  if (deep < s.h - l.y) {
    for (let x = l.x0 + 6; x < l.x1 - 6; x += 10) {
      outline.push([x, l.y + deep * (Math.sin(x * 0.7) > 0 ? 1 : 0.55)]);
    }
  } else {
    outline.push([l.x0, l.y + deep], [l.x1, l.y + deep]);
  }
  outline.push([l.x1, l.y]);
  ctx.save();
  ctx.beginPath();
  ctx.moveTo(...outline[0]);
  for (const pt of outline.slice(1)) ctx.lineTo(...pt);
  ctx.closePath();
  ctx.fillStyle = BG;
  ctx.fill();
  ctx.globalAlpha *= 0.3;
  ctx.fillStyle = DIM;
  ctx.fill();
  ctx.restore();
  stroke(ctx, outline, DIM, { width: 1.5, blur: 0, close: true });
  stroke(ctx, [[l.x0, l.y], [l.x1, l.y]], MUTE, { width: 2, blur: 6 });
}

// pad marks player p's spawn point on its ledge.  While its rider is
// unhorsed, a new one shimmers into being there as the wait runs out.
function pad(ctx, [x, y], p, r, s, t) {
  const color = PLAYER[p];
  stroke(ctx, [[x - s.riderW / 2, y + 4], [x + s.riderW / 2, y + 4]], color, { width: 2, blur: 8 });
  if (r.down <= 0) return;
  const k = 1 - r.down / s.respawnTicks;
  if (k < 0.4) return;
  const rise = s.riderH * (k - 0.4) / 0.6;
  ctx.save();
  ctx.globalAlpha *= 0.3 + 0.5 * k;
  for (let i = -2; i <= 2; i++) {
    const jx = x + i * s.riderW / 5 + Math.sin(t / 60 + i * 2);
    stroke(ctx, [[jx, y], [jx, y - rise]], color, { width: 1, blur: 10 });
  }
  ctx.restore();
}

// rider draws a mount and its rider standing at (x, r.y), facing r.face:
// x is r.x, or one of its copies across the wrap.
// The wings beat down on a flap and lift back over the next few ticks;
// on a ledge they fold, and the legs stride as it walks.
function rider(ctx, r, x, color, s) {
  const k = s.riderH / RIG;
  ctx.save();
  ctx.translate(x, r.y);
  ctx.scale(r.face < 0 ? -1 : 1, 1);

  ctx.save();
  ctx.scale(k, k);
  const lw = { width: 2 / k, blur: 6 };
  if (r.ground) {
    const swing = Math.abs(r.vx) > 0.3 ? 5 * Math.sin(r.x / 6) : 0;
    stroke(ctx, [[-3, -11], [-5 + swing / 2, -5], [-3 + swing, 0], [1 + swing, 0]], color, lw);
    stroke(ctx, [[2, -11], [0 - swing / 2, -5], [3 - swing, 0], [7 - swing, 0]], color, lw);
  } else {
    stroke(ctx, [[-3, -11], [-9, -7], [-15, -7]], color, lw);
    stroke(ctx, [[2, -11], [-4, -5], [-10, -4]], color, lw);
  }
  solidShape(ctx, BODY, color, lw);
  stroke(ctx, TAIL, color, lw);
  stroke(ctx, NECK, color, lw);
  stroke(ctx, HEAD, color, { ...lw, close: true });

  stroke(ctx, [SEAT, [-2, -32]], INK, lw);
  stroke(ctx, [[-2, -29], [4, -s.lanceH / k]], INK, lw);
  stroke(ctx, [SEAT, [3, -15], [5, -14]], INK, lw);
  circle(ctx, HELM[0], HELM[1], 3.5, INK, { width: 2 / k, blur: 6 });
  stroke(ctx, [[HELM[0] - 3, HELM[1] - 2], [HELM[0] - 8, HELM[1] - 5]], INK, { ...lw, width: 1.5 / k });

  solidShape(ctx, wing(r), color, lw);
  ctx.restore();

  const ly = -s.lanceH;
  stroke(ctx, [[-s.lanceLen * 0.45, ly], [s.lanceLen, ly]], INK, { width: 2, blur: 6 });
  stroke(ctx, [[s.lanceLen - 6, ly - 2.5], [s.lanceLen + 3, ly], [s.lanceLen - 6, ly + 2.5]], ACCENT,
    { width: 1.5, blur: 8, close: true });
  ctx.restore();
}

// solidShape outlines a closed shape and hides what's behind it, so that
// overlapping parts of the line art don't tangle.
function solidShape(ctx, pts, color, opts) {
  ctx.save();
  ctx.beginPath();
  ctx.moveTo(...pts[0]);
  for (const pt of pts.slice(1)) ctx.lineTo(...pt);
  ctx.closePath();
  ctx.fillStyle = BG;
  ctx.fill();
  ctx.restore();
  stroke(ctx, pts, color, { ...opts, close: true });
}

// wing is the near wing's outline, in the rig's frame: down hard on the
// beat, held a moment, then back up to a glide.
function wing(r) {
  if (r.ground) return WING_FOLD;
  const k = Math.max(0, Math.min(1, (r.beat - 3) / 8));
  return WING_DOWN.map(([x, y], i) => [x + (WING_UP[i][0] - x) * k, y + (WING_UP[i][1] - y) * k]);
}

// icon draws the game's emblem for a washing machine's window: centred
// on the origin, within radius r, at time t (ms), in color for its
// linework.  The caller has already clipped to the window and will
// rotate it.
//
// Here it's a mount in flight, wings beating slowly, its rider's lance
// levelled.
export function icon(ctx, r, t, color) {
  const k = r / 27;
  const lw = { width: 2 / k, blur: 6 };
  ctx.save();
  ctx.scale(k, k);
  ctx.translate(-3, 19);
  stroke(ctx, [[-3, -11], [-9, -7], [-15, -7]], color, lw);
  stroke(ctx, TAIL, color, lw);
  stroke(ctx, NECK, color, lw);
  stroke(ctx, HEAD, color, { ...lw, close: true });
  stroke(ctx, [SEAT, [-2, -32]], color, lw);
  circle(ctx, HELM[0], HELM[1], 3.5, color, lw);
  solidShape(ctx, BODY, color, lw);
  const beat = 0.3 + 0.3 * Math.sin(t / 450);
  solidShape(ctx, WING_DOWN.map(([x, y], i) => [x + (WING_UP[i][0] - x) * beat, y + (WING_UP[i][1] - y) * beat]), color, lw);
  stroke(ctx, [[-2, -29], [4, -27]], color, lw);
  stroke(ctx, [[-10, -27], [22, -27]], color, lw);
  stroke(ctx, [[21, -29.5], [28, -27], [21, -24.5]], ACCENT, { width: 1.5 / k, blur: 8, close: true });
  ctx.restore();
}
