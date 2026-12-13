// cycle.js draws what's particular to a solo cycle, spin or delicate: the
// margins either side of a game shown alone, with the games cleared on the
// left, and on the right, in a spin cycle, the player's three machines,
// each with a heart tumbling behind its glass while it works, or in a
// delicate cycle the rounds played; the same, small, in the strip above
// a game that takes the whole board; the cycle's cards; and its pause.
import { W, H, HUD, AREA, PLAYER, INK, MUTE, DIM, ACCENT, BG, box, circle, heart, stroke, text } from './style.js';

// MARGIN is how wide each side margin is: a quarter of the board, as a
// game shown alone takes the middle half.
export const MARGIN = W / 4;
// BREAK is how long, in ms, a machine takes to break, flickering.
const BREAK = 1200;
const TURN = 7000; // ms per turn of a heart

// drawMargins draws both margins, over whatever the game drew there.
// broke is when the last machine broke, for its flicker.
export function drawMargins(ctx, sv, t, broke) {
  const delicate = sv.mode === 'delicate';
  ctx.fillStyle = BG;
  ctx.fillRect(0, HUD, MARGIN, AREA.h);
  ctx.fillRect(W - MARGIN, HUD, MARGIN, AREA.h);
  stroke(ctx, [[MARGIN - 0.5, HUD], [MARGIN - 0.5, H]], DIM, { width: 1, blur: 0 });
  stroke(ctx, [[W - MARGIN + 0.5, HUD], [W - MARGIN + 0.5, H]], DIM, { width: 1, blur: 0 });

  const cx = MARGIN / 2, cy = HUD + AREA.h / 2;
  text(ctx, 'CLEARED', cx, cy - 50, { size: 15, color: MUTE, spacing: 4 });
  text(ctx, `${sv.cleared}`, cx, cy + 4, { size: 64, weight: 700, color: PLAYER[0], blur: 12 });
  if (delicate) {
    text(ctx, 'PLAYED', W - cx, cy - 50, { size: 15, color: MUTE, spacing: 4 });
    text(ctx, `${sv.played}`, W - cx, cy + 4, { size: 64, weight: 700, color: INK, blur: 6 });
    return;
  }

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
    heart(ctx, 0, 0, 20 + 1.5 * Math.sin(t / 260 + i), PLAYER[0]);
    ctx.restore();
  } else {
    stroke(ctx, [[dx - 26, dy - 30], [dx - 4, dy - 2], [dx - 14, dy + 8], [dx + 18, dy + 34]], DIM, { width: 2, blur: 0 });
    stroke(ctx, [[dx - 4, dy - 2], [dx + 28, dy - 16]], DIM, { width: 2, blur: 0 });
  }
  circle(ctx, dx, dy, r, color, { width: 1, blur: 0 });
}

// resultLines are the lines of the card after a round of a run, for the
// game's card helper: whether it was cleared, and how the run stands.
export function resultLines(st) {
  const sv = st.cycle;
  if (sv.mode === 'delicate') {
    const tally = `${sv.cleared} cleared · ${sv.played} played`;
    return st.winner === 0
      ? [['CLEARED!', -12, { size: 34, weight: 700, color: PLAYER[0], blur: 8, spacing: 3 }], [tally, 32, { size: 16, color: MUTE }]]
      : [['NOT THIS TIME', -12, { size: 34, weight: 700, color: INK, blur: 4, spacing: 3 }], [tally, 32, { size: 16, color: MUTE }]];
  }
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

// overLines are the lines of the card once a cycle is over: a spin cycle
// out of machines, or a delicate one quit.
export function overLines(st, host) {
  const sv = st.cycle, n = sv.cleared;
  if (sv.mode === 'delicate') {
    return [
      ['ALL DONE', -50, { size: 34, weight: 700, color: PLAYER[0], blur: 8, spacing: 4 }],
      [`${n} CLEARED · ${sv.played} PLAYED`, 0, { size: 26, weight: 700, color: INK, spacing: 3 }],
      [host ? 'Z to play again · X for the menu' : 'Z to play again', 46, { size: 15, color: MUTE }],
    ];
  }
  return [
    ['OUT OF MACHINES', -50, { size: 34, weight: 700, color: ACCENT, blur: 8, spacing: 4 }],
    [n === 1 ? '1 GAME CLEARED' : `${n} GAMES CLEARED`, 0, { size: 26, weight: 700, color: INK, spacing: 3 }],
    [host ? 'Z to try again · X for the menu' : 'Z to try again', 46, { size: 15, color: MUTE }],
  ];
}

// drawStrip draws a run's status in the strip above the board, for a game
// that takes the whole board and leaves no margins: the games cleared and
// the player's three machines, small, at the right.
export function drawStrip(ctx, sv, t, broke) {
  const breaking = t - broke < BREAK;
  if (sv.mode === 'delicate') {
    text(ctx, 'PLAYED', W - 30, 20, { align: 'right', size: 12, color: MUTE, spacing: 2 });
    text(ctx, `${sv.played}`, W - 30, 40, { align: 'right', size: 20, weight: 700, color: INK });
  }
  for (let i = 0; i < 3 && sv.mode !== 'delicate'; i++) {
    let works = i >= 3 - sv.lives;
    if (i === 2 - sv.lives && breaking) works = Math.floor((t - broke) / 90) % 2 === 0;
    const x = W - 118 + i * 34, y = 10, w = 26, h = 34, color = works ? PLAYER[0] : DIM;
    box(ctx, x, y, w, h, color, { width: 1.5, blur: works ? 6 : 0 });
    circle(ctx, x + w / 2, y + 20, 9, color, { width: 1.5, blur: 0 });
    if (works) heart(ctx, x + w / 2, y + 20, 4.5, PLAYER[0], { blur: 6 });
  }
  text(ctx, 'CLEARED', W - 150, 20, { align: 'right', size: 12, color: MUTE, spacing: 2 });
  text(ctx, `${sv.cleared}`, W - 150, 40, { align: 'right', size: 20, weight: 700, color: PLAYER[0] });
}

// PAUSE_ITEMS are the pause menu's choices, the first chosen at first.
export const PAUSE_ITEMS = ['RESUME', 'QUIT'];

// drawPause blanks the game where it's drawn, at x across and w wide,
// like a screen that has lost its signal, and puts the pause menu over
// it with the given item focused.
export function drawPause(ctx, x, w, focus, t) {
  ctx.fillStyle = '#000';
  ctx.fillRect(x, HUD, w, AREA.h);
  // A few faint bands roll down the dead screen.
  for (let i = 0; i < 4; i++) {
    const y = HUD + ((t / 9 + i * AREA.h / 4) % AREA.h);
    ctx.fillStyle = 'rgba(138, 131, 173, 0.05)';
    ctx.fillRect(x, y, w, 10 + 6 * i);
  }
  const cx = x + w / 2, cy = HUD + AREA.h / 2;
  text(ctx, 'PAUSED', cx, cy - 70, { size: 34, weight: 700, color: INK, blur: 8, spacing: 8 });
  PAUSE_ITEMS.forEach((item, i) => {
    const y = cy + i * 52, on = i === focus;
    if (on) box(ctx, cx - 90, y - 20, 180, 40, PLAYER[0], { width: 2, blur: 10 });
    text(ctx, item, cx, y, { size: 20, weight: 700, color: on ? PLAYER[0] : MUTE, spacing: 4 });
  });
  text(ctx, '↑↓ move · Z choose · X or Enter resume', cx, cy + 130, { size: 13, color: MUTE });
}
