// Crossing: draws the game's view.  Field units match the play area; rows
// count up from the start strip at the bottom.  The lanes, what's in them,
// and the field's measure come from the round's setup; the view says only
// where things are now.
//
// A solo round is played on the left half alone: only player 0's frog is
// drawn, with its frogs left as hearts and its count of pads filled along
// the start strip, and a frog sitting in each pad it has filled.

import { PLAYER, INK, DIM, MUTE, GRID, ACCENT, stroke, box, circle, text, heart } from '../style.js';

export function draw(ctx, v, f) {
  const { w, h, half, rowH, median, goal, turtleW, lanes } = f.setup;
  const top = r => h - (r + 1) * rowH;
  const mid = r => h - (r + 0.5) * rowH;

  // Scenery: faint bands for the road and the river, dashed lane lines on
  // the road, and the strips of safe ground drawn as edges.
  ctx.save();
  for (let r = 1; r < goal; r++) {
    if (r === median) continue;
    ctx.globalAlpha = r > median ? 0.35 : 0.18;
    ctx.fillStyle = r > median ? GRID : DIM;
    ctx.fillRect(0, top(r), w, rowH);
  }
  ctx.restore();
  for (let r = 2; r < median; r++) {
    stroke(ctx, [[0, top(r - 1)], [w, top(r - 1)]], DIM, { width: 1, blur: 0, dash: [18, 16] });
  }
  // The start strip and the median are safe ground, and look alike: kerbed
  // both sides and faintly hatched, like nothing on the road or the river.
  for (const r of [0, median]) {
    ctx.save();
    ctx.beginPath();
    ctx.rect(0, top(r), w, rowH);
    ctx.clip();
    ctx.globalAlpha = 0.7;
    for (let x = -rowH; x < w; x += 14) {
      stroke(ctx, [[x, top(r) + rowH], [x + rowH, top(r)]], DIM, { width: 1, blur: 0 });
    }
    ctx.restore();
    stroke(ctx, [[0, top(r)], [w, top(r)]], MUTE, { width: 1, blur: 0 });
    stroke(ctx, [[0, top(r) + rowH], [w, top(r) + rowH]], MUTE, { width: 1, blur: 0 });
  }
  for (let r = median + 1; r < goal; r++) {
    // A few ripples, drifting with the current.
    const lane = lanes.find(l => l.row === r);
    const drift = ((f.t / 40) * (lane?.dir ?? 1)) % 120;
    for (let x = -120 + drift; x < w + 120; x += 120) {
      for (const [dx, dy] of [[0, -10], [60, 10]]) {
        const rx = x + dx, ry = mid(r) + dy;
        stroke(ctx, [[rx, ry], [rx + 10, ry - 3], [rx + 20, ry]], DIM, { width: 1, blur: 0 });
      }
    }
  }
  stroke(ctx, [[0, top(goal) + rowH], [w, top(goal) + rowH]], ACCENT, { width: 2, blur: 8 });
  drawBank(ctx, f.setup, mid(goal), rowH);
  stroke(ctx, [[half, top(goal) + rowH], [half, h]], DIM, { width: 1, blur: 0, dash: [6, 10] });

  // Each thing is drawn where it is, and again a half-width to either
  // side: on the other frog's half, and where it has wrapped around.
  lanes.forEach((lane, i) => {
    lane.things.forEach((th, j) => {
      const at = v.lanes[i][j];
      for (let k = -1; k <= 1; k++) {
        const x = at.x + k * half;
        if (x < w && x + th.w > 0) {
          drawThing(ctx, { ...th, x, sub: at.sub ?? 0 }, lane.dir, mid(lane.row), rowH, turtleW);
        }
      }
    });
  });

  const players = v.solo ? [0] : [0, 1];
  if (v.solo) drawSolo(ctx, v, f.setup, mid);
  for (const p of players) {
    const fr = v.frogs[p];
    if (fr.best > 0) {
      const y = top(fr.best) + rowH, x0 = p * half;
      stroke(ctx, [[x0 + 18, y], [x0 + half - 18, y]], PLAYER[p], { width: 1, blur: 0, dash: [3, 9] });
      const ex = p === 0 ? 4 : w - 4, dx = p === 0 ? 1 : -1;
      stroke(ctx, [[ex, y - 7], [ex + dx * 10, y], [ex, y + 7]], PLAYER[p], { width: 2, blur: 6, close: true });
    }
  }
  for (const p of players) {
    if (!v.frogs[p].out) drawFrog(ctx, v.frogs[p], mid(v.frogs[p].row), PLAYER[p]);
  }
}

// drawSolo draws a solo round's standing on player 0's half: a frog home
// in each filled pad, and along the start strip, the frogs left as hearts
// at the left and the pads filled of those needed at the right.
function drawSolo(ctx, v, { half, pads, goal }, mid) {
  (v.filled ?? []).forEach((on, i) => {
    if (on) drawFrog(ctx, { x: pads[i], face: 0 }, mid(goal), PLAYER[0]);
  });
  const y = mid(0);
  for (let i = 0; i < 3; i++) {
    heart(ctx, 22 + i * 26, y, 8, PLAYER[0], { lost: i >= (v.lives ?? 0) });
  }
  const filled = (v.filled ?? []).filter(Boolean).length;
  text(ctx, 'HOME', half - 64, y, { size: 13, color: MUTE, spacing: 3, align: 'right' });
  text(ctx, `${filled}/${v.need}`, half - 16, y, { size: 18, color: PLAYER[0], align: 'right' });
}

// drawBank draws the far bank, along y, on both halves: a hedge, with a
// gap at each lily pad and the pad in it, a disc with a notch cut out.
function drawBank(ctx, { half, pads, padW }, y, rowH) {
  const r = Math.min(padW / 2 - 4, rowH * 0.42);
  for (const x0 of [0, half]) {
    let from = x0 + 6;
    for (const c of [...pads.map(p => x0 + p), x0 + half - 6 + padW / 2]) {
      const to = c - padW / 2;
      const zig = [];
      for (let x = from, i = 0; x <= to; x += 6, i++) zig.push([x, y + (i % 2 ? 7 : -7)]);
      if (zig.length > 1) stroke(ctx, zig, DIM, { width: 1.5, blur: 0 });
      from = c + padW / 2;
    }
    for (const p of pads) {
      const pts = [[x0 + p, y]];
      for (let a = 0.45; a <= 2 * Math.PI - 0.45; a += 0.2) {
        pts.push([x0 + p + r * Math.cos(a - Math.PI / 2), y + r * Math.sin(a - Math.PI / 2)]);
      }
      stroke(ctx, pts, ACCENT, { width: 2, blur: 6, close: true });
    }
  }
}

function drawThing(ctx, th, dir, y, rowH, turtleW) {
  const hh = rowH * 0.62;
  switch (th.kind) {
    case 'car': {
      box(ctx, th.x + 2, y - hh / 2 + 3, th.w - 4, hh - 6, INK, { width: 2 });
      const cab = dir > 0 ? th.x + th.w - 18 : th.x + 6;
      box(ctx, cab, y - hh / 2 + 9, 12, hh - 18, INK, { width: 1.5, blur: 0 });
      break;
    }
    case 'truck': {
      const cabW = 24, front = dir > 0;
      const bodyX = front ? th.x + 2 : th.x + cabW + 4;
      box(ctx, bodyX, y - hh / 2, th.w - cabW - 6, hh, DIM, { width: 2, fill: 0.15 });
      box(ctx, front ? th.x + th.w - cabW - 2 : th.x + 2, y - hh / 2 + 4, cabW, hh - 8, INK, { width: 2 });
      break;
    }
    case 'log': {
      box(ctx, th.x + 2, y - hh / 2, th.w - 4, hh, ACCENT, { width: 2, fill: 0.08 });
      for (const gx of [th.x + 14, th.x + th.w - 14]) {
        stroke(ctx, [[gx, y - hh / 4], [gx, y + hh / 4]], ACCENT, { width: 1, blur: 0 });
      }
      stroke(ctx, [[th.x + 28, y], [th.x + th.w - 28, y]], ACCENT, { width: 1, blur: 0, dash: [10, 12] });
      break;
    }
    case 'turtles': {
      const n = Math.round(th.w / turtleW), r = turtleW / 2 - 4;
      for (let i = 0; i < n; i++) {
        const cx = th.x + (i + 0.5) * turtleW;
        if (th.sub === 2) {
          stroke(ctx, [[cx - 8, y], [cx - 3, y - 3], [cx + 3, y], [cx + 8, y - 3]], DIM, { width: 1, blur: 0 });
          continue;
        }
        ctx.save();
        if (th.sub === 1) ctx.globalAlpha = 0.45;
        circle(ctx, cx, y, r, ACCENT, { width: 2 });
        circle(ctx, cx + dir * (r + 3), y, 3, ACCENT, { width: 1.5, blur: 0 });
        ctx.restore();
      }
      break;
    }
  }
}

// drawFrog draws a frog centered at (x, y), turned the way it last hopped:
// a pointed body with four legs, the legs stretched out mid-hop.  A frog
// that's out isn't drawn; the client's burst for its hit marks the spot.
function drawFrog(ctx, fr, y, color) {
  const x = fr.x;
  ctx.save();
  ctx.translate(x, y);
  ctx.rotate(fr.face * Math.PI / 2);
  const reach = fr.hop ? 15 : 11;
  stroke(ctx, [[0, -12], [8, -2], [6, 9], [-6, 9], [-8, -2]], color, { width: 2, close: true });
  stroke(ctx, [[6, -4], [reach, -9], [reach, -13]], color, { width: 2 });
  stroke(ctx, [[-6, -4], [-reach, -9], [-reach, -13]], color, { width: 2 });
  stroke(ctx, [[6, 7], [reach, 11], [reach - 2, 15]], color, { width: 2 });
  stroke(ctx, [[-6, 7], [-reach, 11], [-reach + 2, 15]], color, { width: 2 });
  circle(ctx, 0, 1, 2.5, color, { width: 1.5, blur: 0 });
  ctx.restore();
}

// icon draws the game's emblem for a washing machine's window: centred
// on the origin, within radius r, at time t (ms), in color for its
// linework.  The caller has already clipped to the window and will
// rotate it.
//
// Here it's the frog, kicking out its legs in a hop now and then, between
// two lane markings.
export function icon(ctx, r, t, color) {
  const k = r / 26;
  ctx.save();
  ctx.scale(k, k);
  ctx.save();
  ctx.globalAlpha *= 0.4;
  for (const y of [-20, 21]) stroke(ctx, [[-26, y], [26, y]], color, { width: 1.5 / k, blur: 0, dash: [6, 5] });
  ctx.restore();
  ctx.translate(0, -1);
  const hop = (t / 1400) % 1 < 0.22;
  const reach = hop ? 15 : 11;
  const lw = { width: 2 / k };
  stroke(ctx, [[0, -12], [8, -2], [6, 9], [-6, 9], [-8, -2]], color, { ...lw, close: true });
  stroke(ctx, [[6, -4], [reach, -9], [reach, -13]], color, lw);
  stroke(ctx, [[-6, -4], [-reach, -9], [-reach, -13]], color, lw);
  stroke(ctx, [[6, 7], [reach, 11], [reach - 2, 15]], color, lw);
  stroke(ctx, [[-6, 7], [-reach, 11], [-reach + 2, 15]], color, lw);
  circle(ctx, 0, 1, 2.5, ACCENT, { width: 1.5 / k, blur: 6 });
  ctx.restore();
}
