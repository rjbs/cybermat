// Draws the board from the server's state.  Nothing here knows the rules;
// it only shows what the server says is powered, latched, and claimed.

export const COLORS = ['#ff5436', '#4b9dff'];

const W = 960, H = 640;
const BG = '#0c3326', DIM = '#6b4a2a', BOTH = '#fff7e0', TEXT = '#e8f0e4';
const FONT = '"Chakra Petch", ui-monospace, monospace';

const TOP = 120, ROW_H = 38;
const CELL_W = 56, CX = W / 2;
const EDGE_X = 120;
const INNER_X = CX - CELL_W / 2;
const ry = r => TOP + (r + 0.5) * ROW_H;

export function makeRenderer(canvas) {
  const ctx = canvas.getContext('2d');

  function resize() {
    const dpr = window.devicePixelRatio || 1;
    const cssW = canvas.clientWidth;
    canvas.width  = Math.round(cssW * dpr);
    canvas.height = Math.round(cssW * H / W * dpr);
    ctx.setTransform(canvas.width / W, 0, 0, canvas.height / H, 0, 0);
  }
  window.addEventListener('resize', resize);
  resize();

  function text(str, x, y, { size = 16, color = TEXT, weight = 600 } = {}) {
    ctx.font = `${weight} ${size}px ${FONT}`;
    ctx.fillStyle = color;
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    ctx.fillText(str, x, y);
  }

  function strokeColor(mask, s) {
    if (mask === 3) return BOTH;
    if (mask === 1) return COLORS[s];
    if (mask === 2) return COLORS[1 - s];
    return DIM;
  }

  function path(points, mask, s) {
    const color = strokeColor(mask, s);
    ctx.strokeStyle = color;
    ctx.lineWidth = mask ? 4 : 3;
    ctx.shadowColor = mask ? color : 'transparent';
    ctx.shadowBlur = mask ? 10 : 0;
    ctx.beginPath();
    ctx.moveTo(...points[0]);
    for (const p of points.slice(1)) ctx.lineTo(...p);
    ctx.stroke();
    ctx.shadowBlur = 0;
  }

  // A triangle centered at (x, y), pointing in direction dir (+1 or -1 in x).
  function triangle(x, y, dir, fill, stroke) {
    ctx.beginPath();
    ctx.moveTo(x + dir * 9, y);
    ctx.lineTo(x - dir * 7, y - 9);
    ctx.lineTo(x - dir * 7, y + 9);
    ctx.closePath();
    ctx.fillStyle = fill;
    ctx.fill();
    ctx.strokeStyle = stroke;
    ctx.lineWidth = 2;
    ctx.stroke();
  }

  function drawSide(view, s) {
    const { state, layouts, stages } = view;
    const X = x => s === 0 ? x : W - x;
    const bx = b => X(EDGE_X + b * (INNER_X - EDGE_X) / stages);
    const toward = s === 0 ? 1 : -1;
    const power = state.sides[s].power;
    const mask = (b, r) => power[b][r];
    const deadEnd = (x, y, m) => {
      const color = strokeColor(m, s);
      triangle(x, y, -toward, BG, color === DIM ? TEXT : color);
    };

    layouts[s].stages.forEach((els, b) => {
      const x0 = bx(b), x1 = bx(b + 1), xm = (x0 + x1) / 2;
      for (const el of els) {
        for (const r of el.from) path([[x0, ry(r)], [xm, ry(r)]], mask(b, r), s);
        for (const r of el.to)   path([[xm, ry(r)], [x1, ry(r)]], mask(b + 1, r), s);
        for (const r of el.stubs ?? []) {
          const xd = xm - toward * 22;
          path([[x0, ry(r)], [xd, ry(r)]], mask(b, r), s);
          deadEnd(xd, ry(r), mask(b, r));
        }

        const rows = [...el.from, ...el.to];
        const top = Math.min(...rows), bottom = Math.max(...rows);
        const r = el.from[0];

        switch (el.kind) {
          case 'fork':
            path([[xm, ry(top)], [xm, ry(bottom)]], mask(b, r), s);
            ctx.fillStyle = strokeColor(mask(b, r), s);
            ctx.beginPath(); ctx.arc(xm, ry(r), 5, 0, Math.PI * 2); ctx.fill();
            break;
          case 'and': {
            const on = mask(b + 1, el.to[0]);
            ctx.fillStyle = on ? COLORS[s] : BG;
            ctx.strokeStyle = on ? COLORS[s] : TEXT;
            ctx.lineWidth = 2;
            ctx.beginPath();
            ctx.roundRect(xm - 8, ry(top) - 8, 16, ry(bottom) - ry(top) + 16, 8);
            ctx.fill(); ctx.stroke();
            break;
          }
          case 'dead':
            deadEnd(xm, ry(r), mask(b, r));
            break;
          case 'latch': {
            const on = mask(b + 1, r);
            triangle(xm, ry(r), toward, on ? strokeColor(on, s) : BG, on ? strokeColor(on, s) : TEXT);
            break;
          }
          case 'invert':
            ctx.fillStyle = COLORS[1 - s];
            ctx.strokeStyle = BG;
            ctx.lineWidth = 2;
            ctx.fillRect(xm - 8, ry(r) - 8, 16, 16);
            ctx.strokeRect(xm - 8, ry(r) - 8, 16, 16);
            break;
        }
      }
    });

    for (let r = 0; r < view.rows; r++) {
      ctx.fillStyle = mask(0, r) ? COLORS[s] : DIM;
      ctx.fillRect(Math.min(X(EDGE_X - 10), X(EDGE_X)), ry(r) - 5, 10, 10);
    }

    const cursor = s === view.mySide ? view.myCursor : state.sides[s].cursor;
    const cy = ry(cursor), cx = X(EDGE_X - 30);
    ctx.fillStyle = COLORS[s];
    ctx.shadowColor = COLORS[s]; ctx.shadowBlur = 12;
    ctx.beginPath();
    ctx.moveTo(cx + toward * 12, cy); ctx.lineTo(cx - toward * 8, cy - 10); ctx.lineTo(cx - toward * 8, cy + 10);
    ctx.closePath(); ctx.fill();
    ctx.shadowBlur = 0;

    const player = state.sideOf.indexOf(s);
    const shots = state.phase === 'choose' ? state.shots[player] : state.sides[s].shots;
    text(player === view.me ? 'YOU' : view.opponent, X(EDGE_X - 30), 52,
         { color: COLORS[s], size: 18, weight: 700 });
    for (let i = 0; i < shots; i++) {
      ctx.fillStyle = COLORS[s];
      ctx.fillRect(X(EDGE_X + 20 + i * 18) - 5, 47, 10, 10);
    }
  }

  function drawCenter(view) {
    const { state } = view;
    const flicker = Math.floor(state.tick / 3) % 2;
    for (let r = 0; r < view.rows; r++) {
      ctx.fillStyle = state.contested[r] ? COLORS[flicker] : COLORS[state.cells[r]];
      ctx.globalAlpha = state.contested[r] ? 0.7 : 1;
      ctx.fillRect(INNER_X + 2, ry(r) - ROW_H / 2 + 3, CELL_W - 4, ROW_H - 6);
      ctx.globalAlpha = 1;
    }
    const c = [0, 0];
    for (const color of state.cells) c[color]++;

    // The leader box sits atop the column in the color that holds more
    // cells.  It stays black until someone first takes the lead, and after
    // that flickers like a contested cell whenever the count is tied.
    const tied = c[0] === c[1];
    const lead = c[0] > c[1] ? 0 : 1;
    const boxH = 40, boxTop = TOP - boxH - 6;
    ctx.fillStyle = !view.hasLed ? '#000' : COLORS[tied ? flicker : lead];
    ctx.globalAlpha = view.hasLed && tied ? 0.7 : 1;
    ctx.fillRect(INNER_X + 2, boxTop, CELL_W - 4, boxH);
    ctx.globalAlpha = 1;
    ctx.strokeStyle = TEXT;
    ctx.lineWidth = 2;
    ctx.strokeRect(INNER_X - 1, boxTop - 3, CELL_W + 2, boxH + 6);

    const y = TOP + view.rows * ROW_H + 26;
    text(`${c[0]}`, CX - 20, y, { color: COLORS[0], size: 22, weight: 700 });
    text(`${c[1]}`, CX + 20, y, { color: COLORS[1], size: 22, weight: 700 });
  }

  function drawHud(view) {
    const { state, rules } = view;
    if (state.phase === 'choose') {
      const secs = Math.ceil((rules.chooseTicks - state.elapsed) / rules.tickHz);
      const prompt = state.chooser === view.me
        ? 'Choose a side  ←/→    Space to start'
        : 'Your opponent is choosing a side';
      text(`${prompt}  (${secs})`, CX, 22, { size: 15 });
    } else if (state.phase === 'play') {
      const frac = Math.max(0, 1 - state.elapsed / rules.roundTicks);
      ctx.fillStyle = DIM;
      ctx.fillRect(CX - 200, 16, 400, 10);
      ctx.fillStyle = TEXT;
      ctx.fillRect(CX - 200, 16, 400 * frac, 10);
    }
  }

  function drawResult(view) {
    const { winnerPlayer, winnerSide, counts } = view.state.result;
    ctx.fillStyle = 'rgba(4, 20, 14, 0.85)';
    ctx.fillRect(0, H / 2 - 70, W, 140);
    const tie = winnerPlayer < 0;
    const headline = tie ? 'Deadlock — rewiring'
                   : winnerPlayer === view.me ? 'Takeover complete'
                   : 'Transfer failed';
    text(headline, CX, H / 2 - 18, { size: 36, weight: 700, color: tie ? TEXT : COLORS[winnerSide] });
    text(`${counts[0]} : ${counts[1]}` + (tie ? '' : '    Space to play again'),
         CX, H / 2 + 26, { size: 16 });
  }

  function drawTitle(status, notice) {
    text('Circuit duel', CX, H / 2 - 60, { size: 48, weight: 700, color: COLORS[0] });
    text('Fire pulses down your wiring to claim the center column.', CX, H / 2, { size: 16 });
    text('More cells in your color when time runs out wins.', CX, H / 2 + 26, { size: 16 });
    text(status, CX, H / 2 + 80, { size: 20, weight: 700, color: COLORS[1] });
    if (notice) text(notice, CX, H / 2 + 116, { size: 16, color: COLORS[0] });
  }

  return function render(view) {
    ctx.fillStyle = BG;
    ctx.fillRect(0, 0, W, H);
    if (!view.state || !view.layouts) return drawTitle(view.status, view.notice);

    ctx.lineCap = 'round';
    ctx.lineJoin = 'round';
    drawSide(view, 0);
    drawSide(view, 1);
    drawCenter(view);
    drawHud(view);
    if (view.state.phase === 'done') drawResult(view);
  };
}
