// smoke.mjs replays recorded rounds through the games' renderers, to catch
// one that throws on real data or draws at NaN, which is what a view field
// it misreads usually comes to.  It doesn't judge how anything looks.
//
//   node web/smoke.mjs ROUND.json...
//
// Each file is a gametest.Round, as games/render_test.go writes them.  The
// canvas is a stand-in that accepts anything and checks numeric arguments.

import { readFileSync } from 'node:fs';
import { AREA } from './style.js';

const problems = [];

// fakeContext is a 2D context that draws nothing.  Any call or numeric
// property given NaN or Infinity is noted against `where`.
function fakeContext(where) {
  const gradient = { addColorStop() {} };
  const state = {
    globalAlpha: 1, lineWidth: 1, shadowBlur: 0, font: '10px sans-serif',
    canvas: { width: 960, height: 640 },
    measureText: s => ({ width: String(s).length * 6 }),
    createLinearGradient: () => gradient,
    createRadialGradient: () => gradient,
    createPattern: () => gradient,
    getTransform: () => ({ a: 1, b: 0, c: 0, d: 1, e: 0, f: 0 }),
    getLineDash: () => [],
  };
  const bad = v => typeof v === 'number' && !Number.isFinite(v);
  return new Proxy(state, {
    get(t, k) {
      if (k in t) return t[k];
      return (...args) => {
        if (args.some(bad)) problems.push(`${where()}: ${String(k)}(${args.join(', ')})`);
      };
    },
    set(t, k, v) {
      if (bad(v)) problems.push(`${where()}: ${String(k)} = ${v}`);
      t[k] = v;
      return true;
    },
  });
}

for (const file of process.argv.slice(2)) {
  const round = JSON.parse(readFileSync(file, 'utf8'));
  const { draw } = await import(`./games/${round.game}.js`);
  let at = '';
  const ctx = fakeContext(() => at);
  round.views.forEach((view, i) => {
    for (const me of [0, 1, -1]) {
      for (const after of [null, 0, 400, 1600]) {
        at = `${round.game} view ${i} me ${me} after ${after}`;
        const f = {
          me, names: ['YOU', 'CPU'], t: 1000 + i * 250, area: AREA, after,
          setup: round.setup,
          recent: (round.events ?? []).map((ev, j) => ({ ...ev, age: j * 40 })),
        };
        try {
          draw(ctx, view, f);
        } catch (err) {
          problems.push(`${at}: ${err.stack.split('\n').slice(0, 3).join(' / ')}`);
        }
      }
    }
  });
}

// The same fault shows up in frame after frame, so report each (game,
// call) once, with how often it came up.
const seen = new Map();
for (const p of problems) {
  const key = p.replace(/ view .*?: (\S+?)[(= ].*/s, ' $1');
  if (!seen.has(key)) seen.set(key, { first: p, n: 0 });
  seen.get(key).n++;
}
for (const { first, n } of seen.values()) console.log(n > 1 ? `${first}  (and ${n - 1} more like it)` : first);
process.exit(problems.length ? 1 : 0);
