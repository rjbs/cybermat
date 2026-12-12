// netstats.js keeps the last few seconds of figures on the connection to
// the server, and draws them as the network overlay that ~ toggles:
//
//   PING    the round trip of the latest ping
//   JITTER  how unevenly states arrive: the standard deviation of the time
//           between them, while the server is sending one every tick
//   IN      what's arriving, in KB a second
//   LOST    of the states the server offered, the share it dropped because
//           this client had fallen behind
//   STALL   the longest wait between two states
//   STATES  states arriving a second
//
// The figures only mean much while a round is played or a machine picked,
// when the server sends every tick; between rounds it sends rarely, and
// those states aren't counted.  A figure over its limit is drawn in amber.

import { W, MUTE, ACCENT, text } from './style.js';

// WINDOW is how far back, in ms, the figures look.
const WINDOW = 5000;

const pings = [];
const states = [];
const sizes = [];
let last = null;
let since = null;

function prune(list, now) {
  while (list.length && now - list[0].at > WINDOW) list.shift();
}

// ping sends a ping, by the given send function, stamped with the time.
export function ping(send) {
  send({ type: 'ping', t: performance.now() });
}

// message records any message's arrival and size; a pong also gives the
// round trip, and a state its time since the last.  steady says whether
// the server is sending a state every tick, so that the time between two
// is worth measuring.
export function message(m, size, now, steady) {
  since ??= now;
  sizes.push({ at: now, n: size });
  if (m.type === 'pong') pings.push({ at: now, rtt: now - m.t });
  if (m.type !== 'state') return;
  // A lower number than the last means a new connection, which starts
  // counting again.
  if (last && steady && m.seq > last.seq) {
    states.push({ at: now, gap: now - last.at, steps: m.seq - last.seq });
  }
  last = { at: now, seq: m.seq };
}

// figures sums up the window, with null for anything there's nothing yet to
// measure.
export function figures(now = performance.now()) {
  for (const list of [pings, states, sizes]) prune(list, now);
  const secs = since === null ? 1 : Math.max(1, Math.min(WINDOW, now - since)) / 1000;
  const even = states.filter(s => s.steps === 1).map(s => s.gap);
  const mean = even.reduce((a, b) => a + b, 0) / even.length;
  const steps = states.reduce((a, s) => a + s.steps, 0);
  return {
    ping: pings.at(-1)?.rtt ?? null,
    jitter: even.length > 1 ? Math.sqrt(even.reduce((a, g) => a + (g - mean) ** 2, 0) / even.length) : null,
    kbps: sizes.reduce((a, s) => a + s.n, 0) / 1024 / secs,
    lost: steps ? 100 * (steps - states.length) / steps : null,
    stall: states.length ? Math.max(...states.map(s => s.gap)) : null,
    rate: states.length / secs,
  };
}

// draw puts the figures in the strip above the board, either side of the
// round's clock, where nothing else is; in a demo, whose strip has the
// title and INSERT COIN at its ends, either side of the middle.
export function draw(ctx, demo, now = performance.now()) {
  const f = figures(now);
  const ms = v => v === null ? '–' : `${Math.round(v)} MS`;
  const sides = [
    [[`PING ${ms(f.ping)}`, f.ping > 100],
     [`JITTER ${ms(f.jitter)}`, f.jitter > 8],
     [`IN ${f.kbps.toFixed(1)} KB/S`, false]],
    [[`LOST ${f.lost === null ? '–' : `${f.lost.toFixed(1)}%`}`, f.lost > 1],
     [`STALL ${ms(f.stall)}`, f.stall > 100],
     [`STATES ${Math.round(f.rate)}/S`, false]],
  ];
  const gap = demo ? 12 : 172;
  sides.forEach((lines, side) => {
    const x = side === 0 ? W / 2 - gap : W / 2 + gap;
    lines.forEach(([str, bad], i) => {
      text(ctx, str, x, 30 + i * 11, {
        align: side === 0 ? 'right' : 'left', size: 9, color: bad ? ACCENT : MUTE, spacing: 1,
      });
    });
  });
}
