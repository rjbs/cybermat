// Echo: draws the game's view.  The shared display, four pads in a
// diamond, sits in the middle and lights in time with the sequence as it
// plays; each player's own smaller diamond is on their side, player 0
// left.  Where every pad is comes from the round's setup.
//
// The view says nothing of which pads a player presses.  A player's own
// presses come to them alone as note events, and their pads light from
// those; an opponent's pads stay dark, with only their progress dots to
// show how far along they are.
//
// Each pad has its own color, none a player's, and a chevron pointing
// its way, so it can be told by place and shape as well as by color.

import { PLAYER, INK, DIM, MUTE, ACCENT, BG, box, stroke, circle, text } from '../style.js';

const PADS = ['#8fe39a', ACCENT, '#a68cff', '#e8dcc2'];
const DIRS = [[0, -1], [1, 0], [0, 1], [-1, 0]];

// pad draws pad i as a diamond centered on (x, y), size from its center
// to a corner, lit from 0 (dark) to 1 (fully lit).  A dead pad is drawn
// in DIM.
function pad(ctx, i, x, y, size, lit, dead = false) {
  const color = dead ? DIM : PADS[i];
  const s = size * 0.92;
  const diamond = [[x, y - s], [x + s, y], [x, y + s], [x - s, y]];
  if (lit > 0) {
    ctx.save();
    ctx.globalAlpha *= lit * 0.45;
    ctx.beginPath();
    diamond.forEach(([px, py], k) => (k ? ctx.lineTo(px, py) : ctx.moveTo(px, py)));
    ctx.closePath();
    ctx.fillStyle = color;
    ctx.fill();
    ctx.restore();
  }
  ctx.save();
  ctx.globalAlpha *= 0.4 + 0.6 * Math.max(lit, dead ? 0.4 : 0.35);
  stroke(ctx, diamond, color, { width: 1.5 + lit * 1.5, blur: 2 + lit * 18, close: true });
  const [dx, dy] = DIRS[i], c = s * 0.3, w = s * 0.32;
  const tip = [x + dx * c * 1.3, y + dy * c * 1.3];
  const back = [x - dx * c * 0.2, y - dy * c * 0.2];
  stroke(ctx, [[back[0] - dy * w, back[1] - dx * w], tip, [back[0] + dy * w, back[1] + dx * w]],
    lit > 0.5 ? INK : color, { width: 2 + lit, blur: 4 + lit * 8 });
  ctx.restore();
}

// fade is how lit something is that came on ms ago and stays on for
// on ms, easing out over its last part.
function fade(ms, on) {
  if (ms < 0 || ms >= on) return 0;
  return Math.min(1, (on - ms) / (on * 0.4));
}

function display(ctx, v, s) {
  const on = v.on * 1000 / 60;
  s.show.forEach((p, i) => {
    let lit = 0;
    if (v.phase === 'play' && v.lit === i) lit = fade((v.t % v.step) * 1000 / 60, on);
    pad(ctx, i, p.x, p.y, s.showSize, lit);
  });

  const cx = s.w / 2, cy = s.show[0].y + (s.show[2].y - s.show[0].y) / 2;
  text(ctx, `${v.len}`, cx, cy - 4, { size: 30, weight: 700, color: INK, blur: 6 });
  text(ctx, 'NOTES', cx, cy + 20, { size: 10, color: MUTE, spacing: 2 });

  const below = s.show[2].y + s.showSize + 34;
  let label = '', color = MUTE;
  if (v.phase === 'play') [label, color] = ['LISTEN', INK];
  else if (v.phase === 'repeat') [label, color] = ['REPEAT', ACCENT];
  else if (v.round === 0) label = 'GET READY';
  else label = 'NEXT';
  text(ctx, label, cx, below, { size: 18, weight: 700, color, spacing: 6, blur: v.phase === 'repeat' ? 6 : 0 });

  // A pip for each note of the sequence, lit as it's played.
  const gap = 14, x0 = cx - (v.len - 1) * gap / 2;
  for (let k = 0; k < v.len; k++) {
    const played = v.phase === 'play' ? k <= v.note : v.phase === 'repeat';
    circle(ctx, x0 + k * gap, below + 24, 3, played ? INK : DIM,
      { width: 1, blur: played ? 4 : 0, fill: played ? 0.8 : 0 });
  }
}

// pressed is how lit each of player p's pads is from their recent presses.
function pressed(f, s, p) {
  const lit = [0, 0, 0, 0];
  for (const ev of f.recent) {
    if (ev.kind !== 'note' || ev.player !== p) continue;
    let best = 0, far = Infinity;
    s.sidePads[p].forEach((q, i) => {
      const d = Math.hypot(q.x - ev.x, q.y - ev.y);
      if (d < far) [best, far] = [i, d];
    });
    lit[best] = Math.max(lit[best], fade(ev.age, (ev.ticks || s.pressNote) * 1000 / 60 + 120));
  }
  return lit;
}

function side(ctx, v, s, p, f) {
  const w = v.players[p], color = PLAYER[p];
  const c = s.sides[p], reach = s.sidePads[p][1].x - c.x + s.sideSize;
  const lit = pressed(f, s, p);
  s.sidePads[p].forEach((q, i) => pad(ctx, i, q.x, q.y, s.sideSize, w.out ? 0 : lit[i], w.out));

  const top = c.y - reach;
  text(ctx, f.names[p] ?? '', c.x, top - 22, { size: 14, weight: 700, color, spacing: 3 });

  // A score event rings the pads once a sequence is through.
  for (const ev of f.recent) {
    if (ev.kind !== 'score' || ev.player !== p || ev.age > 600) continue;
    const k = ev.age / 600;
    ctx.save();
    ctx.globalAlpha *= 1 - k;
    circle(ctx, c.x, c.y, reach * (0.9 + 0.35 * k), color, { width: 2, blur: 12 });
    ctx.restore();
  }

  const dotsY = c.y + reach + 26, gap = 13, x0 = c.x - (v.len - 1) * gap / 2;
  for (let k = 0; k < v.len; k++) {
    const on = k < w.progress;
    circle(ctx, x0 + k * gap, dotsY, 4, on ? color : DIM,
      { width: 1.5, blur: on ? 6 : 0, fill: on ? 0.9 : 0 });
  }

  const barW = reach * 1.6, barY = dotsY + 18;
  if (w.out) {
    box(ctx, c.x - reach - 4, c.y - 26, 2 * reach + 8, 58, BG, { width: 0, blur: 0, fill: 0.9 });
    text(ctx, 'OUT', c.x, c.y, { size: 34, weight: 700, color, spacing: 8, blur: 12 });
    stroke(ctx, [[c.x - reach * 0.75, c.y + 22], [c.x + reach * 0.75, c.y + 22]], color, { width: 2, blur: 8 });
  } else if (w.done) {
    text(ctx, 'DONE', c.x, barY + 2, { size: 12, weight: 700, color, spacing: 4, blur: 6 });
  } else if (v.phase === 'repeat') {
    const k = Math.max(0, Math.min(1, w.left / v.press));
    const tint = k < 0.35 ? ACCENT : color;
    box(ctx, c.x - barW / 2, barY, barW, 4, DIM, { width: 1, blur: 0 });
    box(ctx, c.x - barW / 2, barY, barW * k, 4, tint, { width: 1, blur: 6, fill: 1 });
  }
}

export function draw(ctx, v, f) {
  const s = f.setup;
  if (!s) return;
  display(ctx, v, s);
  for (const p of [0, 1]) side(ctx, v, s, p, f);
}

// icon draws the game's emblem for a washing machine's window: centred
// on the origin, within radius r, at time t (ms), in color for its
// linework.  The caller has already clipped to the window and will
// rotate it.
//
// Here it's the four pads in their diamond, each with its chevron, lit
// one after another in a little sequence.
export function icon(ctx, r, t, color) {
  const k = r / 40;
  const d = 17, size = 15;
  const seq = [0, 1, 3, 2, 1, 0, 2, 3];
  const step = (t / 600) % seq.length;
  const on = seq[Math.floor(step)], lit = 1 - (step % 1);
  ctx.save();
  ctx.scale(k, k);
  DIRS.forEach(([dx, dy], i) => {
    const x = dx * d, y = dy * d, s = size * 0.92;
    const diamond = [[x, y - s], [x + s, y], [x, y + s], [x - s, y]];
    const shine = i === on ? lit : 0;
    const hue = shine > 0.3 ? ACCENT : color;
    if (shine > 0) {
      ctx.save();
      ctx.globalAlpha *= shine * 0.45;
      ctx.beginPath();
      diamond.forEach(([px, py], j) => (j ? ctx.lineTo(px, py) : ctx.moveTo(px, py)));
      ctx.closePath();
      ctx.fillStyle = ACCENT;
      ctx.fill();
      ctx.restore();
    }
    stroke(ctx, diamond, hue, { width: (1.5 + shine) / k, blur: 4 + shine * 14, close: true });
    const c = s * 0.3, w = s * 0.32;
    const tip = [x + dx * c * 1.3, y + dy * c * 1.3];
    const back = [x - dx * c * 0.2, y - dy * c * 0.2];
    stroke(ctx, [[back[0] - dy * w, back[1] - dx * w], tip, [back[0] + dy * w, back[1] + dx * w]], hue,
      { width: 2 / k, blur: 6 });
  });
  ctx.restore();
}
