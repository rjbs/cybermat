// wall.js draws the machine wall: nine washing machines, each with its
// game's icon tumbling slowly behind the glass, tinted by whoever has
// claimed it, with the picker's cursor on one and, once the series is
// won, the winning line across.
import { AREA, HUD, PLAYER, INK, DIM, MUTE, ACCENT, BG, box, circle, stroke, text } from './style.js';

const COLS = 3, MW = 150, MH = 168, GAP_X = 26, GAP_Y = 12;
const X0 = (AREA.w - (COLS * MW + (COLS - 1) * GAP_X)) / 2;
const Y0 = HUD + (AREA.h - (3 * MH + 2 * GAP_Y)) / 2;
const DOOR = 50;          // the door's glass radius
const TURN = 9000;        // ms per turn of the drum

// spot is where machine i stands: its top left, and its door's centre.
function spot(i) {
  const x = X0 + (i % COLS) * (MW + GAP_X), y = Y0 + Math.floor(i / COLS) * (MH + GAP_Y);
  return { x, y, cx: x + MW / 2, cy: y + 34 + (MH - 34) / 2 };
}

// drawWall draws the wall in st (a series state with a wall), using the
// renderers' icons.  t is the time in ms, for the drums and the cursor.
export function drawWall(ctx, st, renderers, t) {
  st.wall.forEach((m, i) => drawMachine(ctx, m, i, renderers[m.key], t, st));
  if (st.phase === 'pick') drawCursor(ctx, spot(st.cursor), PLAYER[st.picker], t);
  if (st.line) {
    const [a, , c] = st.line.map(spot);
    const color = PLAYER[st.wall[st.line[0]].owner];
    stroke(ctx, [[a.cx, a.cy], [c.cx, c.cy]], color, { width: 6, blur: 18 });
  }
}

function drawMachine(ctx, m, i, mod, t, st) {
  const { x, y, cx, cy } = spot(i);
  const owner = m.owner;
  const color = owner >= 0 ? PLAYER[owner] : INK;
  const pointed = st.phase === 'pick' && st.cursor === i;
  const lit = owner >= 0 || pointed;
  const rim = owner >= 0 ? color : pointed ? PLAYER[st.picker] : DIM;

  ctx.fillStyle = BG;
  ctx.fillRect(x, y, MW, MH);
  box(ctx, x, y, MW, MH, owner >= 0 ? color : DIM, { width: owner >= 0 ? 2 : 1.5, blur: owner >= 0 ? 10 : 0 });

  // The control panel: a seam, a coin slot and a status light.
  stroke(ctx, [[x, y + 30], [x + MW, y + 30]], DIM, { width: 1, blur: 0 });
  box(ctx, x + 14, y + 11, 22, 8, DIM, { width: 1, blur: 0 });
  stroke(ctx, [[x + 21, y + 15], [x + 29, y + 15]], MUTE, { width: 1.5, blur: 0 });
  circle(ctx, x + MW - 20, y + 15, 4, owner >= 0 ? color : ACCENT, { fill: 1, blur: 8 });
  for (let k = 0; k < 3; k++) circle(ctx, x + MW - 64 + k * 13, y + 15, 3, DIM, { width: 1, blur: 0 });

  // The door: a rim, the glass, and the game tumbling inside.
  circle(ctx, cx, cy, DOOR + 9, rim, { width: 2, blur: lit ? 8 : 0 });
  ctx.save();
  ctx.beginPath();
  ctx.arc(cx, cy, DOOR, 0, Math.PI * 2);
  ctx.fillStyle = '#07060e';
  ctx.fill();
  ctx.clip();
  ctx.translate(cx, cy);
  // Each drum turns at its own phase, so the wall doesn't spin in step.
  ctx.rotate((t / TURN + i * 0.37) * Math.PI * 2);
  if (mod?.icon) mod.icon(ctx, DOOR - 8, t, color);
  else text(ctx, '?', 0, 0, { size: 40, weight: 700, color });
  ctx.restore();
  // The glass: a sheen that doesn't turn.
  ctx.save();
  ctx.globalAlpha = 0.18;
  stroke(ctx, arc(cx, cy, DOOR - 6, 3.6, 4.6), INK, { width: 3, blur: 0 });
  ctx.restore();
  circle(ctx, cx, cy, DOOR, rim, { width: 1, blur: 0 });
}

function arc(cx, cy, r, a0, a1) {
  const pts = [];
  for (let k = 0; k <= 12; k++) {
    const a = a0 + (a1 - a0) * k / 12;
    pts.push([cx + r * Math.cos(a), cy + r * Math.sin(a)]);
  }
  return pts;
}

// drawCursor brackets the machine at p in the picker's color, breathing.
function drawCursor(ctx, p, color, t) {
  const pad = 7 + 3 * Math.sin(t / 220), len = 22;
  const l = p.x - pad, r = p.x + MW + pad, tp = p.y - pad, b = p.y + MH + pad;
  for (const [x, y, dx, dy] of [[l, tp, 1, 1], [r, tp, -1, 1], [l, b, 1, -1], [r, b, -1, -1]]) {
    stroke(ctx, [[x + dx * len, y], [x, y], [x, y + dy * len]], color, { width: 3, blur: 12 });
  }
}
