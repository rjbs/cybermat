import {
  ROWS, STAGES, CHOOSE_TICKS, ROUND_TICKS, TICK_HZ, nodePower, portBusy, counts,
} from './core.js';

export const COLORS = ['#ff5436', '#4b9dff'];
export const NAMES  = ['RED', 'BLUE'];

const W = 960, H = 620;
const BG = '#0c3326', DIM = '#6b4a2a', BOTH = '#fff7e0', TEXT = '#e8f0e4';
const FONT = '"Chakra Petch", ui-monospace, monospace';

const TOP = 100, ROW_H = 38;
const CELL_W = 56, CX = W / 2;
const EDGE_X = 120;
const INNER_X = CX - CELL_W / 2;
const bx = b => EDGE_X + b * (INNER_X - EDGE_X) / STAGES;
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

  function text(str, x, y, { size = 16, color = TEXT, align = 'center', weight = 600 } = {}) {
    ctx.font = `${weight} ${size}px ${FONT}`;
    ctx.fillStyle = color;
    ctx.textAlign = align;
    ctx.textBaseline = 'middle';
    ctx.fillText(str, x, y);
  }

  function strokeColor(mask, s) {
    if (mask === 3) return BOTH;
    if (mask === 1) return COLORS[s];
    if (mask === 2) return COLORS[1 - s];
    return DIM;
  }

  function path(points, color, lit) {
    ctx.strokeStyle = color;
    ctx.lineWidth = lit ? 4 : 3;
    ctx.shadowColor = lit ? color : 'transparent';
    ctx.shadowBlur = lit ? 10 : 0;
    ctx.beginPath();
    ctx.moveTo(...points[0]);
    for (const p of points.slice(1)) ctx.lineTo(...p);
    ctx.stroke();
    ctx.shadowBlur = 0;
  }

  function drawSide(state, s) {
    const X = x => s === 0 ? x : W - x;
    const power = nodePower(state, s);
    const maskAt = (b, row) => power.get(`${b}:${row}`) ?? 0;
    const flip = m => ((m & 1) << 1) | ((m & 2) >> 1);

    state.layouts[s].stages.forEach((els, b) => {
      const x0 = X(bx(b)), x1 = X(bx(b + 1)), xm = (x0 + x1) / 2;
      for (const el of els) {
        if (el.kind === 'dead') {
          const y = ry(el.rows[0]);
          const m = maskAt(b, el.rows[0]);
          path([[x0, y], [xm, y]], strokeColor(m, s), m);
          path([[xm, y - 8], [xm, y + 8]], strokeColor(m, s), m);
          continue;
        }
        for (const [from, to, flips] of el.edges) {
          const yf = ry(from), yt = ry(to);
          const mIn = maskAt(b, from);
          const mOut = flips ? flip(mIn) : mIn;
          path([[x0, yf], [xm, yf]], strokeColor(mIn, s), mIn);
          path([[xm, yf], [xm, yt], [x1, yt]], strokeColor(mOut, s), mOut);
        }
        if (el.kind === 'invert') {
          const y = ry(el.rows[0]);
          ctx.fillStyle = BG;
          ctx.strokeStyle = BOTH;
          ctx.lineWidth = 2;
          ctx.beginPath();
          ctx.moveTo(xm, y - 9); ctx.lineTo(xm + 9, y); ctx.lineTo(xm, y + 9); ctx.lineTo(xm - 9, y);
          ctx.closePath(); ctx.fill(); ctx.stroke();
        }
        if (el.kind === 'fork' || el.kind === 'join') {
          const joint = el.kind === 'fork'
            ? [xm, ry(el.edges[0][0])]
            : [xm, ry(el.edges[0][1])];
          ctx.fillStyle = TEXT;
          ctx.beginPath(); ctx.arc(...joint, 4, 0, Math.PI * 2); ctx.fill();
        }
      }
    });

    for (let r = 0; r < ROWS; r++) {
      ctx.fillStyle = portBusy(state, s, r) ? COLORS[s] : DIM;
      ctx.fillRect(Math.min(X(EDGE_X - 10), X(EDGE_X)), ry(r) - 5, 10, 10);
    }

    const side = state.sides[s];
    const cy = ry(side.cursor), cx = X(EDGE_X - 30), dir = s === 0 ? 1 : -1;
    ctx.fillStyle = COLORS[s];
    ctx.shadowColor = COLORS[s]; ctx.shadowBlur = 12;
    ctx.beginPath();
    ctx.moveTo(cx + dir * 12, cy); ctx.lineTo(cx - dir * 8, cy - 10); ctx.lineTo(cx - dir * 8, cy + 10);
    ctx.closePath(); ctx.fill();
    ctx.shadowBlur = 0;

    const player = state.sideOf.indexOf(s);
    const shots = state.phase === 'choose' ? state.shots[player] : side.shots;
    text(player === 0 ? 'YOU' : 'CPU', X(EDGE_X - 30), 52,
         { color: COLORS[s], size: 18, weight: 800 });
    for (let i = 0; i < shots; i++) {
      ctx.fillStyle = COLORS[s];
      ctx.fillRect(X(EDGE_X + 20 + i * 18) - 5, 47, 10, 10);
    }
  }

  function drawCenter(state) {
    const flicker = Math.floor(state.tick / 3) % 2;
    for (let r = 0; r < ROWS; r++) {
      const color = state.contested[r] ? COLORS[flicker] : COLORS[state.cells[r]];
      ctx.fillStyle = color;
      ctx.globalAlpha = state.contested[r] ? 0.7 : 1;
      ctx.fillRect(INNER_X + 2, ry(r) - ROW_H / 2 + 3, CELL_W - 4, ROW_H - 6);
      ctx.globalAlpha = 1;
    }
    const c = counts(state.cells);
    text(`${c[0]}`, CX - 20, TOP + ROWS * ROW_H + 26, { color: COLORS[0], size: 22, weight: 800 });
    text(`${c[1]}`, CX + 20, TOP + ROWS * ROW_H + 26, { color: COLORS[1], size: 22, weight: 800 });
  }

  function drawHud(state) {
    const elapsed = state.tick - state.phaseStart;
    if (state.phase === 'choose') {
      const secs = Math.ceil((CHOOSE_TICKS - elapsed) / TICK_HZ);
      text(`CHOOSE A SIDE  ←/→    SPACE TO START  (${secs})`, CX, 22, { size: 15 });
    } else if (state.phase === 'play') {
      const frac = Math.max(0, 1 - elapsed / ROUND_TICKS);
      ctx.fillStyle = DIM;
      ctx.fillRect(CX - 200, 16, 400, 10);
      ctx.fillStyle = TEXT;
      ctx.fillRect(CX - 200, 16, 400 * frac, 10);
    }
  }

  function drawResult(state) {
    const { winnerPlayer, counts: c } = state.result;
    ctx.fillStyle = 'rgba(4, 20, 14, 0.85)';
    ctx.fillRect(0, H / 2 - 70, W, 140);
    const headline = winnerPlayer === null ? 'DEADLOCK — REWIRING'
                   : winnerPlayer === 0   ? 'TAKEOVER COMPLETE'
                   :                        'TRANSFER FAILED';
    const color = winnerPlayer === null ? TEXT : COLORS[state.result.winnerSide];
    text(headline, CX, H / 2 - 18, { size: 36, weight: 800, color });
    text(`${c[0]} : ${c[1]}` + (winnerPlayer === null ? '' : '    SPACE TO PLAY AGAIN'),
         CX, H / 2 + 26, { size: 16 });
  }

  function drawTitle() {
    text('CIRCUIT DUEL', CX, H / 2 - 60, { size: 48, weight: 800, color: COLORS[0] });
    text('Fire pulses down your wiring to claim the center column.', CX, H / 2, { size: 16 });
    text('More cells in your color when time runs out wins.', CX, H / 2 + 26, { size: 16 });
    text('SPACE TO BEGIN', CX, H / 2 + 80, { size: 20, weight: 800, color: COLORS[1] });
  }

  return function render(state) {
    ctx.fillStyle = BG;
    ctx.fillRect(0, 0, W, H);
    if (!state) return drawTitle();

    ctx.lineCap = 'round';
    ctx.lineJoin = 'round';
    drawSide(state, 0);
    drawSide(state, 1);
    drawCenter(state);
    drawHud(state);
    if (state.phase === 'done') drawResult(state);
  };
}
