// survival.js draws what's particular to a survival run: the margins
// either side of a game shown alone, with the games cleared on the left
// and the player's three machines on the right, each with a heart
// tumbling behind its glass while it works; and the run's result cards.
import { W, H, HUD, AREA, PLAYER, INK, MUTE, DIM, ACCENT, BG, box, circle, stroke, text } from './style.js';

// MARGIN is how wide each side margin is: a quarter of the board, as a
// game shown alone takes the middle half.
export const MARGIN = W / 4;
// BREAK is how long, in ms, a machine takes to break, flickering.
const BREAK = 1200;
const TURN = 7000; // ms per turn of a heart

// drawMargins draws both margins, over whatever the game drew there.
// broke is when the last machine broke, for its flicker.
export function drawMargins(ctx, sv, t, broke) {
  ctx.fillStyle = BG;
  ctx.fillRect(0, HUD, MARGIN, AREA.h);
  ctx.fillRect(W - MARGIN, HUD, MARGIN, AREA.h);
  stroke(ctx, [[MARGIN - 0.5, HUD], [MARGIN - 0.5, H]], DIM, { width: 1, blur: 0 });
  stroke(ctx, [[W - MARGIN + 0.5, HUD], [W - MARGIN + 0.5, H]], DIM, { width: 1, blur: 0 });

  const cx = MARGIN / 2, cy = HUD + AREA.h / 2;
  text(ctx, 'CLEARED', cx, cy - 50, { size: 15, color: MUTE, spacing: 4 });
  text(ctx, `${sv.cleared}`, cx, cy + 4, { size: 64, weight: 700, color: PLAYER[0], blur: 12 });

  const breaking = t - broke < BREAK;
  for (let i = 0; i < 3; i++) {
    // The machine that broke last flickers between working and broken.  Machines
    // break from the top down.
    let works = i >= 3 - sv.lives;
    if (i === 2 - sv.lives && breaking) works = Math.floor((t - broke) / 90) % 2 === 0;
    machine(ctx, W - MARGIN / 2, HUD + 100 + i * 175, works, t, i);
  }
}

// machine draws one of the player's machines centred at (cx, cy): working,
// a heart tumbling behind its glass, or broken, its glass cracked.
function machine(ctx, cx, cy, works, t, i) {
  const w = 120, h = 140, x = cx - w / 2, y = cy - h / 2;
  const color = works ? PLAYER[0] : DIM;
  ctx.fillStyle = BG;
  ctx.fillRect(x, y, w, h);
  box(ctx, x, y, w, h, color, { width: works ? 2 : 1.5, blur: works ? 10 : 0 });
  stroke(ctx, [[x, y + 26], [x + w, y + 26]], DIM, { width: 1, blur: 0 });
  circle(ctx, x + w - 16, y + 13, 4, works ? PLAYER[0] : DIM, { fill: 1, blur: works ? 8 : 0 });
  const dx = cx, dy = y + 26 + (h - 26) / 2, r = 42;
  circle(ctx, dx, dy, r + 6, color, { width: 2, blur: works ? 8 : 0 });
  if (works) {
    ctx.save();
    ctx.translate(dx, dy);
    ctx.rotate((t / TURN + i * 0.31) * Math.PI * 2);
    heart(ctx, 20 + 1.5 * Math.sin(t / 260 + i), PLAYER[0]);
    ctx.restore();
  } else {
    stroke(ctx, [[dx - 26, dy - 30], [dx - 4, dy - 2], [dx - 14, dy + 8], [dx + 18, dy + 34]], DIM, { width: 2, blur: 0 });
    stroke(ctx, [[dx - 4, dy - 2], [dx + 28, dy - 16]], DIM, { width: 2, blur: 0 });
  }
  circle(ctx, dx, dy, r, color, { width: 1, blur: 0 });
}

// heart draws a heart of size s centred on the origin.
function heart(ctx, s, color) {
  ctx.save();
  ctx.beginPath();
  ctx.moveTo(0, s * 0.9);
  ctx.bezierCurveTo(-s * 1.3, 0, -s * 0.9, -s * 1.1, 0, -s * 0.45);
  ctx.bezierCurveTo(s * 0.9, -s * 1.1, s * 1.3, 0, 0, s * 0.9);
  ctx.fillStyle = color;
  ctx.shadowColor = color;
  ctx.shadowBlur = 14;
  ctx.fill();
  ctx.restore();
}

// resultLines are the lines of the card after a round of a run, for the
// game's card helper: whether it was cleared, and how the run stands.
export function resultLines(st) {
  const sv = st.survival;
  const machines = sv.lives === 1 ? '1 machine left' : `${sv.lives} machines left`;
  if (st.winner === 0) {
    return [
      ['CLEARED!', -12, { size: 34, weight: 700, color: PLAYER[0], blur: 8, spacing: 3 }],
      [`${sv.cleared} cleared · ${machines}`, 32, { size: 16, color: MUTE }],
    ];
  }
  return [
    ['A MACHINE BREAKS', -12, { size: 34, weight: 700, color: ACCENT, blur: 8, spacing: 3 }],
    [sv.lives === 0 ? 'That was the last one' : machines, 32, { size: 16, color: MUTE }],
  ];
}

// overLines are the lines of the card once the run is over.
export function overLines(st, host) {
  const n = st.survival.cleared;
  return [
    ['OUT OF MACHINES', -50, { size: 34, weight: 700, color: ACCENT, blur: 8, spacing: 4 }],
    [n === 1 ? '1 GAME CLEARED' : `${n} GAMES CLEARED`, 0, { size: 26, weight: 700, color: INK, spacing: 3 }],
    [host ? 'Z to try again · X for the menu' : 'Z to try again', 46, { size: 15, color: MUTE }],
  ];
}
