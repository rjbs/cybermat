// Circuit Duel: draws the transfer game's view.  Nothing here knows the
// rules; it only shows what the server says is powered, latched, and
// claimed.  Each side is drawn in the color of the player holding it.

import { PLAYER, INK, MUTE, DIM, BG, ACCENT, stroke, solid, box, text } from '../style.js';

const TOP = 70, ROW_H = 38;
const CELL_W = 56;
const EDGE_X = 120;
const BOTH = INK;

export function draw(ctx, v, f) {
  const { w } = f.area;
  const cx = w / 2, innerX = cx - CELL_W / 2;
  const ry = r => TOP + (r + 0.5) * ROW_H;
  const owner = s => v.sideOf.indexOf(s);
  const sideColor = s => PLAYER[owner(s)];

  // A wire's color: the side's own when it carries that side's power, the
  // opponent's when it carries theirs (past an inverter), pale for both.
  const wireColor = (mask, s) =>
    mask === 3 ? BOTH : mask === 1 ? sideColor(s) : mask === 2 ? sideColor(1 - s) : DIM;

  function triangle(x, y, dir, fill, edge) {
    ctx.save();
    ctx.beginPath();
    ctx.moveTo(x + dir * 9, y);
    ctx.lineTo(x - dir * 7, y - 9);
    ctx.lineTo(x - dir * 7, y + 9);
    ctx.closePath();
    ctx.fillStyle = fill;
    ctx.fill();
    ctx.strokeStyle = edge;
    ctx.lineWidth = 2;
    ctx.stroke();
    ctx.restore();
  }

  function drawSide(s) {
    const X = x => s === 0 ? x : w - x;
    const bx = b => X(EDGE_X + b * (innerX - EDGE_X) / f.setup.stages);
    const toward = s === 0 ? 1 : -1;
    const power = v.sides[s].power;
    const mask = (b, r) => power[b][r];
    const wire = (pts, m) => stroke(ctx, pts, wireColor(m, s), { width: m ? 3 : 2, blur: m ? 8 : 0 });
    const deadEnd = (x, y, m) => {
      const color = wireColor(m, s);
      triangle(x, y, -toward, BG, color === DIM ? MUTE : color);
    };

    f.setup.layouts[s].stages.forEach((els, b) => {
      const x0 = bx(b), x1 = bx(b + 1), xm = (x0 + x1) / 2;
      for (const el of els) {
        for (const r of el.from) wire([[x0, ry(r)], [xm, ry(r)]], mask(b, r));
        for (const r of el.to) wire([[xm, ry(r)], [x1, ry(r)]], mask(b + 1, r));
        for (const r of el.stubs ?? []) {
          const xd = xm - toward * 22;
          wire([[x0, ry(r)], [xd, ry(r)]], mask(b, r));
          deadEnd(xd, ry(r), mask(b, r));
        }

        const rows = [...el.from, ...el.to];
        const top = Math.min(...rows), bottom = Math.max(...rows);
        const r = el.from[0];

        switch (el.kind) {
          case 'fork':
            wire([[xm, ry(top)], [xm, ry(bottom)]], mask(b, r));
            ctx.fillStyle = wireColor(mask(b, r), s);
            ctx.beginPath(); ctx.arc(xm, ry(r), 5, 0, Math.PI * 2); ctx.fill();
            break;
          case 'and': {
            const on = mask(b + 1, el.to[0]);
            ctx.save();
            ctx.fillStyle = on ? sideColor(s) : BG;
            ctx.strokeStyle = on ? sideColor(s) : MUTE;
            ctx.lineWidth = 2;
            ctx.beginPath();
            ctx.roundRect(xm - 8, ry(top) - 8, 16, ry(bottom) - ry(top) + 16, 8);
            ctx.fill(); ctx.stroke();
            ctx.restore();
            break;
          }
          case 'dead':
            deadEnd(xm, ry(r), mask(b, r));
            break;
          case 'latch': {
            const on = mask(b + 1, r);
            triangle(xm, ry(r), toward, on ? wireColor(on, s) : BG, on ? wireColor(on, s) : MUTE);
            break;
          }
          case 'invert':
            solid(ctx, xm - 8, ry(r) - 8, 16, 16, sideColor(1 - s), { blur: 4 });
            break;
        }
      }
    });

    for (let r = 0; r < f.setup.rows; r++) {
      ctx.fillStyle = mask(0, r) ? sideColor(s) : DIM;
      ctx.fillRect(Math.min(X(EDGE_X - 10), X(EDGE_X)), ry(r) - 5, 10, 10);
    }

    const player = owner(s);
    const cursor = player === f.me ? v.targets[player] : v.sides[s].cursor;
    const cy = ry(cursor), cxr = X(EDGE_X - 30);
    ctx.save();
    ctx.fillStyle = sideColor(s);
    ctx.shadowColor = sideColor(s); ctx.shadowBlur = 12;
    ctx.beginPath();
    ctx.moveTo(cxr + toward * 12, cy); ctx.lineTo(cxr - toward * 8, cy - 10); ctx.lineTo(cxr - toward * 8, cy + 10);
    ctx.closePath(); ctx.fill();
    ctx.restore();

    const shots = v.phase === 'choose' ? v.shots[player] : v.sides[s].shots;
    text(ctx, f.names[player], X(EDGE_X - 30), 24, { color: sideColor(s), size: 16, weight: 700, spacing: 2 });
    for (let i = 0; i < shots; i++) {
      solid(ctx, X(EDGE_X + 20 + i * 18) - 5, 19, 10, 10, sideColor(s), { blur: 4 });
    }
  }

  function drawCenter() {
    const flicker = Math.floor(v.tick / 3) % 2;
    for (let r = 0; r < f.setup.rows; r++) {
      const color = v.contested[r] ? sideColor(flicker) : sideColor(v.cells[r]);
      ctx.save();
      ctx.globalAlpha *= v.contested[r] ? 0.7 : 1;
      solid(ctx, innerX + 2, ry(r) - ROW_H / 2 + 3, CELL_W - 4, ROW_H - 6, color, { blur: 6 });
      ctx.restore();
    }

    const c = [0, 0];
    for (const side of v.cells) c[side]++;

    // The leader box sits atop the column in the color that holds more
    // cells.  It stays dark until someone first takes the lead, and after
    // that flickers like a contested cell whenever the count is tied.
    const tied = c[0] === c[1];
    const lead = c[0] > c[1] ? 0 : 1;
    const boxH = 40, boxTop = TOP - boxH - 6;
    if (v.hasLed) {
      ctx.save();
      ctx.globalAlpha *= tied ? 0.7 : 1;
      solid(ctx, innerX + 2, boxTop, CELL_W - 4, boxH, sideColor(tied ? flicker : lead));
      ctx.restore();
    }
    box(ctx, innerX - 1, boxTop - 3, CELL_W + 2, boxH + 6, MUTE, { blur: 0 });

    const y = TOP + f.setup.rows * ROW_H + 26;
    if (v.phase === 'choose') {
      const prompt = v.chooser === f.me
        ? 'Choose a side  ←/→     Space to start'
        : 'Your opponent is choosing a side';
      text(ctx, prompt, cx, y, { size: 15, color: ACCENT, spacing: 1 });
    } else {
      text(ctx, `${c[0]}`, cx - 20, y, { color: sideColor(0), size: 22, weight: 700 });
      text(ctx, `${c[1]}`, cx + 20, y, { color: sideColor(1), size: 22, weight: 700 });
    }
  }

  drawSide(0);
  drawSide(1);
  drawCenter();
}

// icon draws the game's emblem for a washing machine's window: centred
// on the origin, within radius r, at time t (ms), in color for its
// linework.  The caller has already clipped to the window and will
// rotate it.
//
// Here it's the middle column of cells with wires running into it from
// both sides: ours through a latch, theirs faint, and a pulse of power
// running in to take the middle cell.
export function icon(ctx, r, t, color) {
  const k = r / 40;
  const lw = { width: 2.5 / k, blur: 6 };
  const rows = [-17, 0, 17], c = 6;
  ctx.save();
  ctx.scale(k, k);
  ctx.save();
  ctx.globalAlpha *= 0.35;
  for (const y of rows) stroke(ctx, [[c, y], [34, y]], color, { width: 2 / k, blur: 0 });
  ctx.restore();
  for (const y of rows) stroke(ctx, [[-34, y], [-c, y]], color, lw);
  ctx.save();
  ctx.beginPath();
  ctx.moveTo(-12, 0);
  ctx.lineTo(-24, -8);
  ctx.lineTo(-24, 8);
  ctx.closePath();
  ctx.fillStyle = BG;
  ctx.fill();
  ctx.restore();
  stroke(ctx, [[-12, 0], [-24, -8], [-24, 8]], color, { width: 2 / k, blur: 6, close: true });
  const run = (t / 2200) % 1;
  for (const y of rows) box(ctx, -c, y - c, 2 * c, 2 * c, color, { width: 1.5 / k, blur: 4 });
  if (run < 0.55) {
    const x = -34 + (34 - c) * run / 0.55;
    solid(ctx, x - 2.5, -2.5, 5, 5, ACCENT, { blur: 10 });
  } else {
    box(ctx, -c, -c, 2 * c, 2 * c, ACCENT, { width: 2 / k, blur: 12, fill: 0.6 });
  }
  ctx.restore();
}
