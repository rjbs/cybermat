// A CPU opponent.  It sees the same state a player would and produces the
// same kind of per-tick input; it never touches the state directly.

import {
  ROWS, STAGES, STAGE_DELAY, ROUND_TICKS, mulberry32, centerClaims, portBusy,
} from './core.js';

const SKILL = {
  easy:   { think: 18, noise: 0.9, spacing: 45 },
  normal: { think: 9,  noise: 0.4, spacing: 32 },
  hard:   { think: 3,  noise: 0.1, spacing: 24 },
};

// Score each edge row by what a pulse there would do to the center right now,
// then decide whether this is the moment to spend a shot.  Holding shots for
// late in the round is good play, since cells keep their color once claimed
// and late pulses are the hardest to answer.
function chooseTarget(state, s, cfg, rng) {
  const side = state.sides[s];
  if (side.shots === 0) return null;

  const remaining = ROUND_TICKS - (state.tick - state.phaseStart);
  if (remaining < STAGES * STAGE_DELAY + 2) return null;

  const me = s, them = 1 - s;
  const claims = centerClaims(state);
  const reach = state.layouts[s].reach;

  let best = null, bestScore = -Infinity;
  for (let r = 0; r < ROWS; r++) {
    if (portBusy(state, s, r)) continue;
    let v = 0;
    for (const h of reach[r].hits) {
      const color = h.inv ? them : me;
      const cur = state.cells[h.row];
      if (color === me) {
        v += cur !== me                   ? 1
           : claims[h.row].has(them)      ? 0.9
           : claims[h.row].has(me)        ? 0
           :                                0.15;
      } else {
        v -= cur === me ? 1.2 : 0.3;
      }
    }
    v += (rng() - 0.5) * 2 * cfg.noise;
    v -= Math.abs(r - side.cursor) * 0.04;
    if (v > bestScore) { bestScore = v; best = r; }
  }

  const slack = remaining - side.shots * cfg.spacing;
  const eager = bestScore >= 2.5 || slack <= 0 || (remaining < 90 && bestScore > 0);
  return bestScore > 0.5 && eager ? best : null;
}

export function makeCpu(player, skill = 'normal', seed = 1) {
  const cfg = SKILL[skill] ?? SKILL.normal;
  const rng = mulberry32(seed);
  let target = null, wait = cfg.think, firedLast = false;

  return function input(state) {
    const out = { up: false, down: false, left: false, right: false, fire: false };
    if (state.phase !== 'play') return out;

    const s = state.sideOf[player];
    const side = state.sides[s];

    if (--wait <= 0) {
      wait = cfg.think;
      target = chooseTarget(state, s, cfg, rng);
    }
    if (target === null) return out;

    if (side.cursor < target)      out.down = true;
    else if (side.cursor > target) out.up = true;
    else if (!firedLast) {
      out.fire = true;
      target = null;
      wait = cfg.think;
    }
    firedLast = out.fire;
    return out;
  };
}
