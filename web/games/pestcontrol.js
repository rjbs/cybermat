// Pest Control: draws the game's view.  Units match the play area; the
// ledges, the pulse block, the ducts, the spawn points and every size and
// duration come from the round's setup.

import { PLAYER, INK, DIM, MUTE, ACCENT, BG, stroke, box, circle, text, heart } from '../style.js';

// A pest's colour says how many times it has righted itself: amber, then
// ember, then acid.
const LEVELS = [ACCENT, '#ff7a3d', '#d7ff5c'];

// Pests and players are drawn in frames of their own: facing right, y
// down, feet at the origin, RIG_W units across, scaled to the setup's
// sizes.
const PEST_RIG = 28;
const PLAYER_RIG = 22;

// A solo round has player 0 alone: the other seat's exterminator, its pad
// and its score are never drawn, and player 0's lives are shown instead.
export function draw(ctx, v, f) {
  const s = f.setup;
  const seats = s.solo ? 1 : 2;
  ctx.save();
  if (v.pulse > 0) {
    const k = v.pulse / s.pulseTicks;
    ctx.translate(Math.sin(f.t / 17) * 4 * k, Math.cos(f.t / 23) * 3 * k);
  }

  if (s.solo) {
    text(ctx, `${v.score[0]}`, s.w / 2, 44, { size: 40, weight: 700, color: PLAYER[0], blur: 6 });
    text(ctx, `KICK ${s.pointsToWin}`, s.w / 2, 82, { size: 11, color: MUTE, spacing: 3 });
    for (let i = 0; i < s.lives; i++) {
      heart(ctx, s.w / 2 + (i - (s.lives - 1) / 2) * 26, 106, 8, PLAYER[0], { lost: i >= (v.lives ?? 0) });
    }
  } else {
    text(ctx, `${v.score[0]}`, s.w / 2 - 50, 44, { size: 40, weight: 700, color: PLAYER[0], blur: 6 });
    text(ctx, `${v.score[1]}`, s.w / 2 + 50, 44, { size: 40, weight: 700, color: PLAYER[1], blur: 6 });
    text(ctx, `FIRST TO ${s.pointsToWin}`, s.w / 2, 82, { size: 11, color: MUTE, spacing: 3 });
  }
  if (v.suddenDeath) text(ctx, 'NEXT KICK WINS', s.w / 2, 104, { size: 14, color: ACCENT, spacing: 3 });

  s.ledges.forEach((l, i) => ledge(ctx, l, lift(v, s, i), i === 0, s));
  block(ctx, v, s, f.t);
  for (let p = 0; p < seats; p++) pad(ctx, s.spawns[p], p, v.players[p], s, f.t);

  for (const pe of v.pests) {
    for (const dx of [-s.w, 0, s.w]) {
      const x = pe.x + dx;
      if (x < -s.pestW || x > s.w + s.pestW) continue;
      pest(ctx, pe, x, s, f.t);
    }
  }
  for (const d of s.topDucts) duct(ctx, d, true);
  for (const d of s.bottomDucts) duct(ctx, d, false);

  for (let p = 0; p < seats; p++) {
    const r = v.players[p];
    if (r.down > 0) continue;
    for (const dx of [-s.w, 0, s.w]) {
      const x = r.x + dx;
      if (x < -s.playerW || x > s.w + s.playerW) continue;
      ctx.save();
      if (r.shield > 0) ctx.globalAlpha *= Math.floor(f.t / 90) % 2 ? 0.35 : 0.85;
      player(ctx, r, x, PLAYER[p], s, f.t);
      ctx.restore();
    }
  }

  if (v.pulse > 0) {
    const k = 1 - v.pulse / s.pulseTicks;
    const b = s.block;
    ctx.save();
    ctx.globalAlpha *= 1 - k;
    circle(ctx, (b.x0 + b.x1) / 2, b.y + b.thick / 2, 20 + 620 * k, ACCENT, { width: 3, blur: 16 });
    circle(ctx, (b.x0 + b.x1) / 2, b.y + b.thick / 2, 10 + 380 * k, ACCENT, { width: 1.5, blur: 10 });
    ctx.restore();
  }
  ctx.restore();
}

// lift is how far ledge i (or the pulse block, at blockAt) is raised at x
// by the bumps in the view: each a smooth hump about the point struck,
// rising and settling over its time.
function lift(v, s, i) {
  const bumps = v.bulges.filter(b => b.ledge === i);
  const half = s.bumpReach * 1.4;
  return x => {
    let up = 0;
    for (const b of bumps) {
      const d = Math.abs(x - b.x);
      if (d >= half) continue;
      const k = Math.sin(Math.PI * b.t / s.bulgeTicks);
      up += 9 * k * Math.cos(Math.PI / 2 * d / half) ** 2;
    }
    return up;
  };
}

// ledge is one platform: a slab with a lit walking surface, its top and
// underside raised wherever it's been bumped.  The floor is lit the same
// and shaded down to the bottom.
function ledge(ctx, l, up, floor, s) {
  const xs = [];
  for (let x = l.x0; x < l.x1; x += 6) xs.push(x);
  xs.push(l.x1);
  const top = xs.map(x => [x, l.y - up(x)]);
  if (floor) {
    ctx.save();
    ctx.globalAlpha *= 0.18;
    ctx.fillStyle = DIM;
    ctx.fillRect(l.x0, l.y, l.x1 - l.x0, l.thick);
    ctx.restore();
    for (let y = l.y + 10; y < l.y + l.thick; y += 10) {
      stroke(ctx, [[l.x0, y], [l.x1, y]], DIM, { width: 1, blur: 0 });
    }
    stroke(ctx, top, MUTE, { width: 2, blur: 8 });
    return;
  }
  const bottom = xs.map(x => [x, l.y + l.thick - up(x)]).reverse();
  const outline = [...top, ...bottom];
  ctx.save();
  ctx.beginPath();
  ctx.moveTo(...outline[0]);
  for (const pt of outline.slice(1)) ctx.lineTo(...pt);
  ctx.closePath();
  ctx.fillStyle = BG;
  ctx.fill();
  ctx.globalAlpha *= 0.35;
  ctx.fillStyle = DIM;
  ctx.fill();
  ctx.restore();
  stroke(ctx, outline, DIM, { width: 1.5, blur: 0, close: true });
  stroke(ctx, top, MUTE, { width: 2, blur: 8 });
}

// block is the pulse block: an amber cell with a ripple sigil, cracking
// and flickering as its strikes are spent, with a pip for each one left.
// Spent, it leaves a faint dashed ghost.
function block(ctx, v, s, t) {
  const b = s.block;
  const cx = (b.x0 + b.x1) / 2;
  const up = lift(v, s, s.blockAt)(cx);
  const y = b.y - up;
  const w = b.x1 - b.x0;
  if (v.uses <= 0) {
    stroke(ctx, [[b.x0, b.y], [b.x1, b.y], [b.x1, b.y + b.thick], [b.x0, b.y + b.thick]], DIM,
      { width: 1, blur: 0, close: true, dash: [4, 6] });
    return;
  }
  ctx.save();
  if (v.uses === 1) ctx.globalAlpha *= 0.55 + 0.45 * Math.abs(Math.sin(t / 70) * Math.sin(t / 31));
  ctx.fillStyle = BG;
  ctx.fillRect(b.x0, y, w, b.thick);
  box(ctx, b.x0, y, w, b.thick, ACCENT, { width: 2, blur: 12, fill: 0.12 });
  const cy = y + b.thick / 2;
  for (const r of [5, 10]) {
    stroke(ctx, [[cx, cy - r], [cx + r, cy], [cx, cy + r], [cx - r, cy]], ACCENT, { width: 1.5, blur: 8, close: true });
  }
  circle(ctx, cx, cy, 1.5, ACCENT, { fill: 1, blur: 8 });
  if (v.uses <= 2) {
    stroke(ctx, [[b.x0 + 4, y + 3], [b.x0 + 10, y + 11], [b.x0 + 8, y + 17], [b.x0 + 14, y + 24]], ACCENT, { width: 1, blur: 4 });
  }
  if (v.uses <= 1) {
    stroke(ctx, [[b.x1 - 3, y + b.thick - 4], [b.x1 - 11, y + 20], [b.x1 - 8, y + 13], [b.x1 - 15, y + 5]], ACCENT, { width: 1, blur: 4 });
  }
  ctx.restore();
  for (let i = 0; i < s.uses; i++) {
    const px = cx + (i - (s.uses - 1) / 2) * 9;
    circle(ctx, px, y + b.thick + 8, 2, i < v.uses ? ACCENT : DIM, { fill: i < v.uses ? 1 : 0, width: 1, blur: i < v.uses ? 6 : 0 });
  }
}

// duct is a pipe in the side wall that pests come out of or go into: a
// ribbed conduit with a flanged mouth.  The top ducts are fed by a riser
// from above.  Each hides what's inside it.
function duct(ctx, d, top) {
  const mx = d.mouth > 0 ? d.x1 : d.x0;
  const wall = d.mouth > 0 ? d.x0 : d.x1;
  ctx.save();
  ctx.fillStyle = BG;
  ctx.fillRect(d.x0, d.y0, d.x1 - d.x0, d.y1 - d.y0);
  if (top) {
    const rx0 = d.mouth > 0 ? wall + 8 : wall - 34;
    ctx.fillRect(rx0, 0, 26, d.y0);
    stroke(ctx, [[rx0, 0], [rx0, d.y0]], MUTE, { width: 1.5, blur: 6 });
    stroke(ctx, [[rx0 + 26, 0], [rx0 + 26, d.y0]], MUTE, { width: 1.5, blur: 6 });
    stroke(ctx, [[rx0 + 13, 0], [rx0 + 13, d.y0 - 8]], DIM, { width: 1, blur: 0, dash: [2, 6] });
    stroke(ctx, [[rx0 - 3, d.y0 - 12], [rx0 + 29, d.y0 - 12], [rx0 + 29, d.y0 - 6], [rx0 - 3, d.y0 - 6]], MUTE,
      { width: 1.5, blur: 6, close: true });
  }
  ctx.restore();
  stroke(ctx, [[wall, d.y0], [mx, d.y0]], MUTE, { width: 1.5, blur: 6 });
  stroke(ctx, [[wall, d.y1], [mx, d.y1]], MUTE, { width: 1.5, blur: 6 });
  for (let i = 1; i < 4; i++) {
    const x = wall + (mx - wall) * i / 4.5;
    stroke(ctx, [[x, d.y0], [x, d.y1]], DIM, { width: 1, blur: 0 });
  }
  const fx = mx - d.mouth * 5;
  stroke(ctx, [[fx, d.y0 - 5], [mx, d.y0 - 5], [mx, d.y1 + 5], [fx, d.y1 + 5]], INK, { width: 1.5, blur: 8, close: true });
  stroke(ctx, [[mx, d.y0 + 4], [mx, d.y1 - 4]], ACCENT, { width: 1, blur: 10, dash: [3, 4] });
}

// pad marks player p's start on the floor.  While its player is down, a
// new one shimmers into being there as the wait runs out.
function pad(ctx, [x, y], p, r, s, t) {
  const color = PLAYER[p];
  stroke(ctx, [[x - s.playerW / 2 - 4, y + 5], [x + s.playerW / 2 + 4, y + 5]], color, { width: 2, blur: 8 });
  if (r.down <= 0) return;
  const k = 1 - r.down / s.respawnTicks;
  if (k < 0.4) return;
  const rise = s.playerH * (k - 0.4) / 0.6;
  ctx.save();
  ctx.globalAlpha *= 0.3 + 0.5 * k;
  for (let i = -2; i <= 2; i++) {
    const jx = x + i * s.playerW / 5 + Math.sin(t / 60 + i * 2);
    stroke(ctx, [[jx, y], [jx, y - rise]], color, { width: 1, blur: 10 });
  }
  ctx.restore();
}

// pest draws one pest standing at (x, pe.y), facing pe.face: upright and
// scuttling, or on its back with its legs kicking, or tumbling away once
// kicked.  Near the end of a flip it shivers, about to right itself.
function pest(ctx, pe, x, s, t) {
  const k = s.pestW / PEST_RIG;
  const color = LEVELS[Math.min(pe.level, LEVELS.length - 1)];
  const lw = { width: 1.8 / k, blur: 7 };
  const mid = -10; // the middle of the body, in the rig
  ctx.save();
  ctx.translate(x, pe.y);
  ctx.scale(k * (pe.face < 0 ? -1 : 1), k);
  let wave = pe.x / 5; // legs step as it walks
  if (pe.kicked) {
    ctx.translate(0, mid);
    ctx.rotate(t / 60 * pe.face);
    ctx.scale(1, -1);
    ctx.translate(0, -mid);
    wave = t / 40;
  } else if (pe.flip > 0) {
    const shiver = pe.flip < s.flipTicks / 4 ? Math.sin(t / 25) * 2 : 0;
    ctx.translate(shiver, mid);
    ctx.scale(1, -1);
    ctx.translate(0, -mid);
    wave = t / 55;
  }
  const kicking = pe.flip > 0 || pe.kicked;
  if (pe.kind === 'plated') plated(ctx, pe, color, lw, wave, kicking);
  else if (pe.kind === 'hopper') hopper(ctx, pe, color, lw, wave, kicking);
  else crawler(ctx, color, lw, wave, kicking);
  ctx.restore();
  // Under a flipped pest, the time it has left on its back runs down.
  if (pe.flip > 0 && pe.on >= 0) {
    const half = s.pestW / 2 * pe.flip / s.flipTicks;
    stroke(ctx, [[x - half, pe.y + 5], [x + half, pe.y + 5]], INK, { width: 2, blur: 8 });
  }
}

// crawler is a soft, segmented mite with a round head and feelers.
function crawler(ctx, color, lw, wave, kicking) {
  for (let i = 0; i < 3; i++) {
    const x = -7 + i * 7;
    const sw = (kicking ? 4 : 3) * Math.sin(wave + i * 2.1);
    stroke(ctx, [[x, -5], [x - 2 + sw, -2], [x - 3 + sw, 0]], color, lw);
  }
  shape(ctx, ellipse(-1, -9, 11, 6), color, lw);
  stroke(ctx, [[-5, -14], [-4, -9], [-5, -4]], color, { ...lw, width: lw.width * 0.6 });
  stroke(ctx, [[2, -15], [3, -9], [2, -3]], color, { ...lw, width: lw.width * 0.6 });
  shape(ctx, ellipse(11, -10, 3.5, 3.5), color, lw);
  stroke(ctx, [[12, -13], [16, -19], [19, -19]], color, { ...lw, width: lw.width * 0.7 });
  stroke(ctx, [[10, -13], [11, -20], [13, -22]], color, { ...lw, width: lw.width * 0.7 });
}

// plated is a squat machine-beetle: an angular carapace in plates, a horn
// raked forward, a visor slit that burns white once it's angry, and
// short stiff legs.
function plated(ctx, pe, color, lw, wave, kicking) {
  for (let i = 0; i < 3; i++) {
    const x = -8 + i * 8;
    const sw = (kicking ? 3 : 1.5) * Math.sin(wave * 1.3 + i * 2);
    stroke(ctx, [[x, -4], [x + sw, 0]], color, lw);
  }
  shape(ctx, [[-13, -4], [-12, -13], [-7, -18], [5, -18], [11, -13], [13, -6], [13, -4]], color, lw);
  stroke(ctx, [[-4, -17], [-4, -5]], color, { ...lw, width: lw.width * 0.6 });
  stroke(ctx, [[4, -17], [4, -5]], color, { ...lw, width: lw.width * 0.6 });
  stroke(ctx, [[4, -18], [10, -24], [8, -17]], color, lw);
  const eye = pe.angry ? INK : color;
  stroke(ctx, [[7, -11], [12, -10]], eye, { width: (pe.angry ? 2.4 : 1.4) * lw.width / 1.8, blur: pe.angry ? 12 : 6 });
  if (pe.angry && !kicking) {
    stroke(ctx, [[-6, -21], [-8, -25]], eye, { ...lw, width: lw.width * 0.6 });
    stroke(ctx, [[-1, -21], [-1, -26]], eye, { ...lw, width: lw.width * 0.6 });
  }
}

// hopper is a flea-like jumper: a small hunched body with a beak, and a
// great folded hind leg that straightens as it leaps.
function hopper(ctx, pe, color, lw, wave, kicking) {
  const leaping = pe.on < 0 && !kicking;
  const knee = kicking ? [-10 + 3 * Math.sin(wave), -17] : leaping ? [-11, -8] : [-11, -17];
  const foot = kicking ? [-14, -4 + 3 * Math.sin(wave * 1.4)] : leaping ? [-17, -1] : [-10, -2];
  stroke(ctx, [[-4, -9], knee, foot, [foot[0] - 4, foot[1] + 1]], color, lw);
  const sw = kicking ? 3 * Math.sin(wave * 1.7) : 0;
  stroke(ctx, [[3, -6], [5 + sw, -2], [7 + sw, 0]], color, lw);
  stroke(ctx, [[0, -6], [0 - sw, -2], [1 - sw, 0]], color, lw);
  shape(ctx, ellipse(-1, -11, 8, 6, -0.35), color, lw);
  shape(ctx, ellipse(8, -10, 3, 3), color, lw);
  stroke(ctx, [[10, -9], [15, -5]], color, { ...lw, width: lw.width * 0.7 });
  stroke(ctx, [[8, -13], [10, -19]], color, { ...lw, width: lw.width * 0.7 });
}

// player draws an exterminator standing at (x, r.y), facing r.face: a
// helmet with a lit visor, a tank on its back and a spray wand held out
// in front.  Its legs stride as it runs and tuck as it jumps; knocked
// silly, sparks circle its head.
function player(ctx, r, x, color, s, t) {
  const k = s.playerW / PLAYER_RIG;
  const lw = { width: 2 / k, blur: 6 };
  ctx.save();
  ctx.translate(x, r.y);
  ctx.scale(k * (r.face < 0 ? -1 : 1), s.playerH / 36);
  if (r.on >= 0) {
    const sw = Math.abs(r.vx) > 0.3 ? 6 * Math.sin(r.x / 7) : 0;
    stroke(ctx, [[-1, -12], [-1 + sw / 2, -6], [-1 + sw, 0], [2 + sw, 0]], color, lw);
    stroke(ctx, [[1, -12], [1 - sw / 2, -6], [1 - sw, 0], [4 - sw, 0]], color, lw);
  } else {
    stroke(ctx, [[-2, -12], [-6, -7], [-3, -2]], color, lw);
    stroke(ctx, [[2, -12], [5, -6], [3, -1]], color, lw);
  }
  shape(ctx, [[-10, -24], [-6, -26], [-5, -24], [-5, -13], [-10, -13]], color, { ...lw, width: lw.width * 0.8 });
  shape(ctx, [[-5, -23], [-2, -25], [4, -25], [5, -21], [5, -12], [-5, -12]], color, lw);
  stroke(ctx, [[-8, -13], [-7, -9], [2, -10], [6, -15]], color, { ...lw, width: lw.width * 0.6 });
  const reach = r.on < 0 ? -4 : 0;
  stroke(ctx, [[1, -22], [6, -18 + reach], [10, -18 + reach]], INK, lw);
  stroke(ctx, [[8, -18 + reach], [16, -20 + reach]], INK, { ...lw, width: lw.width * 0.8 });
  shape(ctx, ellipse(0, -31, 6, 6), color, lw);
  stroke(ctx, [[1, -32], [6, -32]], INK, { width: 2.4 / k, blur: 10 });
  ctx.restore();
  if (r.stun > 0) {
    for (let i = 0; i < 3; i++) {
      const a = t / 120 + i * 2.1;
      const sx = x + Math.cos(a) * 12, sy = r.y - s.playerH - 6 + Math.sin(a) * 4;
      stroke(ctx, [[sx - 2, sy], [sx + 2, sy]], ACCENT, { width: 1.5, blur: 8 });
      stroke(ctx, [[sx, sy - 2], [sx, sy + 2]], ACCENT, { width: 1.5, blur: 8 });
    }
  }
}

// ellipse is the outline of an ellipse about (cx, cy), turned by rot.
function ellipse(cx, cy, rx, ry, rot = 0) {
  const pts = [];
  for (let i = 0; i < 16; i++) {
    const a = i / 16 * Math.PI * 2;
    const x = Math.cos(a) * rx, y = Math.sin(a) * ry;
    pts.push([cx + x * Math.cos(rot) - y * Math.sin(rot), cy + x * Math.sin(rot) + y * Math.cos(rot)]);
  }
  return pts;
}

// shape outlines a closed shape and hides what's behind it, so that
// overlapping parts of the line art don't tangle.
function shape(ctx, pts, color, opts) {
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

// icon draws the game's emblem for a washing machine's window: centred
// on the origin, within radius r, at time t (ms), in color for its
// linework.  The caller has already clipped to the window and will
// rotate it.
//
// Here it's a soft segmented mite, feelers up and legs paddling.
export function icon(ctx, r, t, color) {
  const k = r / 22;
  const lw = { width: 2 / k, blur: 6 };
  const thin = { ...lw, width: 1.3 / k };
  ctx.save();
  ctx.scale(k, k);
  ctx.translate(-3, 10);
  const wave = t / 160;
  for (let i = 0; i < 3; i++) {
    const x = -7 + i * 7;
    const sw = 3 * Math.sin(wave + i * 2.1);
    stroke(ctx, [[x, -5], [x - 2 + sw, -2], [x - 3 + sw, 0]], color, lw);
  }
  shape(ctx, ellipse(-1, -9, 11, 6), color, lw);
  stroke(ctx, [[-5, -14], [-4, -9], [-5, -4]], color, thin);
  stroke(ctx, [[2, -15], [3, -9], [2, -3]], color, thin);
  shape(ctx, ellipse(11, -10, 3.5, 3.5), color, lw);
  stroke(ctx, [[12, -13], [16, -19], [19, -19]], color, thin);
  stroke(ctx, [[10, -13], [11, -20], [13, -22]], color, thin);
  circle(ctx, 12.5, -10.5, 1.2, ACCENT, { width: 1 / k, fill: 1, blur: 8 });
  ctx.restore();
}
