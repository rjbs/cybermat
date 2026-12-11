// The rules engine.  Everything here is deterministic: given the same seed
// and the same sequence of per-tick inputs, two copies of the game will be in
// the same state.  That is what lets a CPU (or, later, a remote player) be
// nothing more than a source of inputs.
//
// Board sides: 0 is the left side and plays color 0; 1 is the right side and
// plays color 1.  Players choose a side, so "player" and "side" are distinct.

export const ROWS = 12;
export const STAGES = 4;
export const TICK_HZ = 30;

export const STAGE_DELAY = 4;      // ticks for a pulse to cross one stage
export const PULSE_TICKS = 75;     // how long a pulse powers any given point
export const CHOOSE_TICKS = 150;
export const ROUND_TICKS = 360;
export const REPEAT_DELAY = 8;
export const REPEAT_EVERY = 3;

export function mulberry32(seed) {
  let a = seed >>> 0;
  return function () {
    a = (a + 0x6D2B79F5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

// Circuit elements.  Each occupies one or two rows of one stage, and carries
// power from rows on its input boundary to rows on its output boundary.  An
// edge is [fromRow, toRow, flips], where a flipping edge inverts the color
// that the pulse will deliver.
export const wire   = (row, invert = false) =>
  ({ kind: invert ? 'invert' : 'wire', rows: [row], edges: [[row, row, invert]] });
export const dead   = row =>
  ({ kind: 'dead', rows: [row], edges: [] });
export const fork   = (row, from) =>
  ({ kind: 'fork', rows: [row, row + 1], edges: [[from, row, false], [from, row + 1, false]] });
export const join   = (row, to) =>
  ({ kind: 'join', rows: [row, row + 1], edges: [[row, to, false], [row + 1, to, false]] });

function generateStage(rng, stage) {
  const els = [];
  for (let r = 0; r < ROWS;) {
    const roll = rng();
    const pair = r + 1 < ROWS;
    if (pair && roll < 0.10) {
      els.push(fork(r, r + (rng() < 0.5 ? 0 : 1))); r += 2;
    } else if (pair && roll < 0.20) {
      els.push(join(r, r + (rng() < 0.5 ? 0 : 1))); r += 2;
    } else if (stage > 0 && roll < 0.26) {
      els.push(dead(r)); r++;
    } else if (roll < 0.32) {
      els.push(wire(r, true)); r++;
    } else {
      els.push(wire(r)); r++;
    }
  }
  return els;
}

// For each edge row, every node (boundary, row, inverted?) a pulse fired there
// will reach.  Boundary 0 is the edge; boundary stages.length is the center
// column, and the nodes there are also listed as "hits".
export function reachability(stages) {
  return Array.from({ length: ROWS }, (_, start) => {
    const nodes = [];
    let frontier = [{ row: start, inv: false }];
    for (let b = 0; ; b++) {
      for (const n of frontier) nodes.push({ b, row: n.row, inv: n.inv });
      if (b === stages.length) break;

      const next = new Map();
      for (const el of stages[b]) {
        for (const [from, to, flips] of el.edges) {
          for (const n of frontier) {
            if (n.row !== from) continue;
            const inv = n.inv !== flips;
            next.set(`${to}:${inv}`, { row: to, inv });
          }
        }
      }
      frontier = [...next.values()];
    }
    const hits = nodes.filter(n => n.b === stages.length)
                      .map(n => ({ row: n.row, inv: n.inv }));
    return { nodes, hits };
  });
}

export function makeLayout(stages) {
  return { stages, reach: reachability(stages) };
}

// A layout with too few useful (non-inverted) paths to the center makes for a
// dull side, so we reroll until there's something to fight with.
export function generateLayout(rng) {
  for (;;) {
    const stages = Array.from({ length: STAGES }, (_, s) => generateStage(rng, s));
    const layout = makeLayout(stages);
    const good = new Set();
    for (const r of layout.reach) for (const h of r.hits) if (!h.inv) good.add(h.row);
    if (good.size >= 7) return layout;
  }
}

function balancedCells(rng) {
  const cells = Array.from({ length: ROWS }, (_, i) => i % 2);
  for (let i = cells.length - 1; i > 0; i--) {
    const j = Math.floor(rng() * (i + 1));
    [cells[i], cells[j]] = [cells[j], cells[i]];
  }
  return cells;
}

// shots is indexed by player, not by side.  layouts and cells may be given
// to set up a specific board (as tests do).
export function newRound({ seed, shots = [5, 5], layouts, cells }) {
  const rng = mulberry32(seed);
  const genLayouts = [generateLayout(rng), generateLayout(rng)];
  const genCells   = balancedCells(rng);
  return {
    seed,
    tick: 0,
    phase: 'choose',
    phaseStart: 0,
    chooser: 0,
    layouts: layouts ?? genLayouts,
    cells: cells ?? genCells,
    contested: Array(ROWS).fill(false),
    shots,
    sideOf: [0, 1],
    sides: [0, 1].map(() => ({ cursor: Math.floor(ROWS / 2), shots: 0, pulses: [] })),
    prevInput: [{}, {}],
    hold: [{ up: 0, down: 0 }, { up: 0, down: 0 }],
    result: null,
  };
}

export function pulseLive(pulse, boundary, tick) {
  const start = pulse.tick + boundary * STAGE_DELAY;
  return tick >= start && tick < start + PULSE_TICKS;
}

export function portBusy(state, s, row) {
  return state.sides[s].pulses.some(p => p.row === row && pulseLive(p, 0, state.tick));
}

// For each center row, the set of colors being delivered to it right now.
export function centerClaims(state) {
  const claims = Array.from({ length: ROWS }, () => new Set());
  state.sides.forEach((side, s) => {
    const reach = state.layouts[s].reach;
    for (const p of side.pulses) {
      if (!pulseLive(p, STAGES, state.tick)) continue;
      for (const h of reach[p.row].hits) claims[h.row].add(h.inv ? 1 - s : s);
    }
  });
  return claims;
}

// A single claim takes the cell.  Opposing claims stalemate, and the cell
// keeps whatever color it had; with no claims, the cell simply holds.
export function resolveCell(current, claims) {
  if (claims.size === 1) return { color: [...claims][0], contested: false };
  return { color: current, contested: claims.size > 1 };
}

// Which nodes of side s are powered right now, as a map from "b:row" to a
// bitmask: 1 for carrying the side's own color, 2 for carrying the opponent's.
export function nodePower(state, s) {
  const power = new Map();
  const reach = state.layouts[s].reach;
  for (const p of state.sides[s].pulses) {
    for (const n of reach[p.row].nodes) {
      if (!pulseLive(p, n.b, state.tick)) continue;
      const key = `${n.b}:${n.row}`;
      power.set(key, (power.get(key) ?? 0) | (n.inv ? 2 : 1));
    }
  }
  return power;
}

export function counts(cells) {
  const c = [0, 0];
  for (const color of cells) c[color]++;
  return c;
}

function setSide(state, side) {
  const p = state.chooser;
  state.sideOf[p] = side;
  state.sideOf[1 - p] = 1 - side;
}

function startPlay(state) {
  state.phase = 'play';
  state.phaseStart = state.tick;
  state.sideOf.forEach((s, player) => { state.sides[s].shots = state.shots[player]; });
}

function finish(state) {
  const c = counts(state.cells);
  const winnerSide = c[0] > c[1] ? 0 : c[1] > c[0] ? 1 : null;
  state.phase = 'done';
  state.result = {
    counts: c,
    winnerSide,
    winnerPlayer: winnerSide === null ? null : state.sideOf.indexOf(winnerSide),
  };
}

function moveCursor(state, player, input) {
  const side = state.sides[state.sideOf[player]];
  const hold = state.hold[player];
  for (const [key, dir] of [['up', -1], ['down', 1]]) {
    if (!input[key]) { hold[key] = 0; continue; }
    const h = hold[key]++;
    if (h === 0 || (h >= REPEAT_DELAY && (h - REPEAT_DELAY) % REPEAT_EVERY === 0)) {
      side.cursor = Math.min(ROWS - 1, Math.max(0, side.cursor + dir));
    }
  }
}

function fire(state, player) {
  const s = state.sideOf[player];
  const side = state.sides[s];
  if (side.shots <= 0 || portBusy(state, s, side.cursor)) return;
  side.shots--;
  side.pulses.push({ row: side.cursor, tick: state.tick });
}

// Advance one tick.  inputs[player] is { up, down, left, right, fire }, each
// a boolean saying whether that control is held during this tick.
export function step(state, inputs) {
  if (state.phase === 'done') return state;

  inputs.forEach((input, player) => {
    const prev = state.prevInput[player];
    const pressed = k => input[k] && !prev[k];

    if (state.phase === 'choose' && player === state.chooser) {
      if (pressed('left'))  setSide(state, 0);
      if (pressed('right')) setSide(state, 1);
    }

    moveCursor(state, player, input);

    if (pressed('fire')) {
      if (state.phase === 'choose' && player === state.chooser) startPlay(state);
      else if (state.phase === 'play') fire(state, player);
    }

    state.prevInput[player] = { ...input };
  });

  const elapsed = state.tick - state.phaseStart;

  if (state.phase === 'choose' && elapsed >= CHOOSE_TICKS) startPlay(state);

  if (state.phase === 'play') {
    const claims = centerClaims(state);
    for (let r = 0; r < ROWS; r++) {
      const { color, contested } = resolveCell(state.cells[r], claims[r]);
      state.cells[r] = color;
      state.contested[r] = contested;
    }
    const gone = STAGES * STAGE_DELAY + PULSE_TICKS;
    for (const side of state.sides) {
      side.pulses = side.pulses.filter(p => state.tick - p.tick < gone);
    }
    if (elapsed >= ROUND_TICKS) finish(state);
  }

  state.tick++;
  return state;
}
