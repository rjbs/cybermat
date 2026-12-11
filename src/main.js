import { newRound, step, TICK_HZ } from './core.js';
import { makeCpu } from './ai.js';
import { makeRenderer } from './render.js';

const KEYMAP = {
  ArrowUp: 'up', KeyW: 'up', ArrowDown: 'down', KeyS: 'down',
  ArrowLeft: 'left', KeyA: 'left', ArrowRight: 'right', KeyD: 'right',
  Space: 'fire', Enter: 'fire',
};

const held = new Set();
const render = makeRenderer(document.getElementById('board'));
const setting = id => document.getElementById(id).value;

let state = null;
let cpu = null;
let doneAt = null;

function begin() {
  const seed = (Math.random() * 2 ** 32) >>> 0;
  state = newRound({ seed, shots: [+setting('your-shots'), +setting('cpu-shots')] });
  cpu = makeCpu(1, setting('skill'), seed ^ 0x9e3779b9);
  doneAt = null;
}

addEventListener('keydown', e => {
  const k = KEYMAP[e.code];
  if (!k) return;
  e.preventDefault();
  if (k === 'fire' && !e.repeat) {
    const settled = doneAt !== null && performance.now() - doneAt > 600;
    if (!state || (state.phase === 'done' && settled && state.result.winnerPlayer !== null)) {
      begin();
      return;
    }
  }
  held.add(k);
});
addEventListener('keyup', e => { const k = KEYMAP[e.code]; if (k) held.delete(k); });
addEventListener('blur', () => held.clear());
for (const sel of document.querySelectorAll('select')) {
  sel.addEventListener('change', () => sel.blur());
}

const human = () => ({
  up: held.has('up'), down: held.has('down'),
  left: held.has('left'), right: held.has('right'), fire: held.has('fire'),
});

const TICK_MS = 1000 / TICK_HZ;
let last = performance.now(), acc = 0;

function frame(now) {
  acc = Math.min(acc + now - last, 250);
  last = now;
  while (state && acc >= TICK_MS) {
    acc -= TICK_MS;
    if (state.phase === 'done') break;
    step(state, [human(), cpu(state)]);
    if (state.phase === 'done') doneAt = now;
  }
  if (state?.phase === 'done' && state.result.winnerPlayer === null && now - doneAt > 2000) {
    begin();
  }
  render(state);
  requestAnimationFrame(frame);
}
requestAnimationFrame(frame);
