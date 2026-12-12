// Crossing: draws the frogger view.  Field units match the play area; rows
// count up from the start strip at the bottom.

import { PLAYER, INK, DIM, GRID, ACCENT, stroke, box, circle, text } from '../style.js';

const MEDIAN = 6, GOAL = 12, OUT_TICKS = 45, TURTLE_W = 34;

export function draw(ctx, v, f) {
  const { w, h } = f.area;
  const rowH = h / v.rows;
  const top = r => h - (r + 1) * rowH;
  const mid = r => h - (r + 0.5) * rowH;

  // Scenery: faint bands for the road and the river, dashed lane lines on
  // the road, and the strips of safe ground drawn as edges.
  ctx.save();
  for (let r = 1; r < GOAL; r++) {
    if (r === MEDIAN) continue;
    ctx.globalAlpha = r > MEDIAN ? 0.35 : 0.18;
    ctx.fillStyle = r > MEDIAN ? GRID : DIM;
    ctx.fillRect(0, top(r), w, rowH);
  }
  ctx.restore();
  for (let r = 2; r < MEDIAN; r++) {
    stroke(ctx, [[0, top(r - 1)], [w, top(r - 1)]], DIM, { width: 1, blur: 0, dash: [18, 16] });
  }
  for (const r of [0, MEDIAN]) {
    stroke(ctx, [[0, top(r)], [w, top(r)]], DIM, { width: 1, blur: 0 });
    stroke(ctx, [[0, top(r) + rowH], [w, top(r) + rowH]], DIM, { width: 1, blur: 0 });
  }
  for (let r = MEDIAN + 1; r < GOAL; r++) {
    // A few ripples, drifting with the current.
    const lane = v.lanes.find(l => l.row === r);
    const drift = ((f.t / 40) * (lane?.dir ?? 1)) % 120;
    for (let x = -120 + drift; x < w + 120; x += 120) {
      for (const [dx, dy] of [[0, -10], [60, 10]]) {
        const rx = x + dx, ry = mid(r) + dy;
        stroke(ctx, [[rx, ry], [rx + 10, ry - 3], [rx + 20, ry]], DIM, { width: 1, blur: 0 });
      }
    }
  }
  stroke(ctx, [[0, top(GOAL) + rowH], [w, top(GOAL) + rowH]], ACCENT, { width: 2, blur: 8 });
  text(ctx, 'FAR BANK', w / 4, mid(GOAL), { size: 13, color: ACCENT, spacing: 4 });
  text(ctx, 'FAR BANK', 3 * w / 4, mid(GOAL), { size: 13, color: ACCENT, spacing: 4 });
  stroke(ctx, [[w / 2, top(GOAL) + rowH], [w / 2, h]], DIM, { width: 1, blur: 0, dash: [6, 10] });

  for (const lane of v.lanes) {
    for (const th of lane.things) drawThing(ctx, th, lane.dir, mid(lane.row), rowH);
  }

  for (let p = 0; p < 2; p++) {
    const fr = v.frogs[p];
    if (fr.best > 0) {
      const y = top(fr.best) + rowH, x0 = p * w / 2;
      stroke(ctx, [[x0 + 18, y], [x0 + w / 2 - 18, y]], PLAYER[p], { width: 1, blur: 0, dash: [3, 9] });
      const ex = p === 0 ? 4 : w - 4, dx = p === 0 ? 1 : -1;
      stroke(ctx, [[ex, y - 7], [ex + dx * 10, y], [ex, y + 7]], PLAYER[p], { width: 2, blur: 6, close: true });
    }
  }
  for (let p = 0; p < 2; p++) drawFrog(ctx, v.frogs[p], mid(v.frogs[p].row), PLAYER[p]);
}

function drawThing(ctx, th, dir, y, rowH) {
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
      const n = Math.round(th.w / TURTLE_W), r = TURTLE_W / 2 - 4;
      for (let i = 0; i < n; i++) {
        const cx = th.x + (i + 0.5) * TURTLE_W;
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
// that's out is a cross, fading until it starts again.
function drawFrog(ctx, fr, y, color) {
  const x = fr.x;
  if (fr.out > 0) {
    ctx.save();
    ctx.globalAlpha = fr.out / OUT_TICKS;
    stroke(ctx, [[x - 10, y - 10], [x + 10, y + 10]], color, { width: 2 });
    stroke(ctx, [[x + 10, y - 10], [x - 10, y + 10]], color, { width: 2 });
    circle(ctx, x, y, 15, color, { width: 1, blur: 0 });
    ctx.restore();
    return;
  }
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
