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

// The winning line's moments, in ms from the series being decided: the
// machine just won flashes, then the line draws across, flashing each
// machine as it reaches it, and settles to a slow pulse.
export const LINE_START = 450;
export const LINE_DRAW = 900;
export const LINE_DONE = LINE_START + LINE_DRAW;
const FLASH = 450; // how long a machine's flash lasts

// drawWall draws the wall in st (a series state with a wall), using the
// renderers' icons.  t is the time in ms, for the drums and the cursor.
// Once the series is decided, ending says how long ago, for the winning
// line to draw itself, and last which machine was won last; without
// ending, the line is simply there.
export function drawWall(ctx, st, renderers, t, { ending = Infinity, last = -1 } = {}) {
  st.wall.forEach((m, i) => drawMachine(ctx, m, i, renderers[m.key], t, st));
  if (st.phase === 'pick') drawCursor(ctx, spot(st.cursor), PLAYER[st.picker], t);
  if (st.phase !== 'over') return;
  const winner = st.winner >= 0 ? st.winner : null;
  if (last >= 0 && winner !== null) flash(ctx, spot(last), PLAYER[winner], ending / FLASH);
  if (!st.line) return;
  const [a, b, c] = st.line.map(spot);
  const color = PLAYER[st.wall[st.line[0]].owner];
  const k = Math.max(0, Math.min(1, (ending - LINE_START) / LINE_DRAW));
  if (k <= 0) return;
  const ease = 1 - (1 - k) ** 3;
  const x = a.cx + (c.cx - a.cx) * ease, y = a.cy + (c.cy - a.cy) * ease;
  // Once drawn, the line breathes.
  const blur = k < 1 ? 18 : 18 + 8 * Math.sin((ending - LINE_DONE) / 300);
  stroke(ctx, [[a.cx, a.cy], [x, y]], color, { width: 6, blur });
  [a, b, c].forEach((p, i) => {
    const reached = LINE_START + lineAt(i / 2) * LINE_DRAW;
    if (ending >= reached) flash(ctx, p, color, (ending - reached) / FLASH);
  });
}

// lineAt is how far through its drawing time the eased line reaches
// fraction f of the way across: the inverse of the easing above.
export function lineAt(f) {
  return 1 - Math.cbrt(1 - f);
}

// flash rings the door at p in color, swelling and fading as k goes from
// 0 to 1.
function flash(ctx, p, color, k) {
  if (k < 0 || k >= 1) return;
  ctx.save();
  ctx.globalAlpha = 1 - k;
  circle(ctx, p.cx, p.cy, DOOR + 9 + k * 34, color, { width: 4 * (1 - k) + 1, blur: 20 });
  ctx.restore();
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
  ctx.fillStyle = BG;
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
