// Sound cues, synthesized with Web Audio so there are no files to fetch.
//
// Browsers won't play audio until the page has had a user gesture, so the
// context is created (or resumed) by unlock(), which the client calls from
// its keydown handler.  Cues asked for before then are silently skipped.

const MUTE_KEY = 'cybermat.muted';

let ctx = null;
let muted = localStorage.getItem(MUTE_KEY) === '1';

export function unlock() {
  ctx ??= new AudioContext();
  if (ctx.state !== 'running') ctx.resume();
}

export function toggleMute() {
  muted = !muted;
  localStorage.setItem(MUTE_KEY, muted ? '1' : '0');
  return muted;
}

// voice plays one square-wave note from t0 for len seconds, gliding from
// freq to freqEnd, with a short attack and an exponential release.
function voice(t0, len, freq, freqEnd, gain) {
  const osc = ctx.createOscillator();
  const amp = ctx.createGain();
  osc.type = 'square';
  osc.frequency.setValueAtTime(freq, t0);
  osc.frequency.exponentialRampToValueAtTime(freqEnd, t0 + len);
  amp.gain.setValueAtTime(0.0001, t0);
  amp.gain.exponentialRampToValueAtTime(gain, t0 + 0.01);
  amp.gain.exponentialRampToValueAtTime(0.0001, t0 + len);
  osc.connect(amp).connect(ctx.destination);
  osc.start(t0);
  osc.stop(t0 + len + 0.02);
}

// whenReady runs play once the context is running.  A browser may suspend
// a context that has sat idle or in a background tab (Safari also has an
// "interrupted" state), and a cue scheduled on a stopped context never
// sounds, or sounds late, so resume it first.  Cues skipped for want of a
// keypress, or that wait on a resume, are logged to the console, to help
// pin down any that still go missing.
function whenReady(name, play) {
  if (muted) return;
  if (!ctx) return console.debug(`sound: ${name} skipped, no keypress yet`);
  if (ctx.state === 'running') return play();
  console.debug(`sound: ${name} waiting to resume from ${ctx.state}`);
  ctx.resume().then(play, e => console.debug(`sound: ${name} skipped`, e));
}

// roundStart is the "circuits energized" cue: a quick rising arpeggio,
// each step a short upward chirp, over a low swell that resolves upward.
export function roundStart() {
  whenReady('roundStart', () => {
    const t = ctx.currentTime + 0.02;
    const steps = [220, 277, 330, 440, 554, 659, 880];
    steps.forEach((f, i) => voice(t + i * 0.055, 0.07, f, f * 1.06, 0.06));
    voice(t, 0.5, 55, 110, 0.05);
  });
}

// blip is a short tick, played to confirm that sound has been turned on.
export function blip() {
  whenReady('blip', () => voice(ctx.currentTime + 0.02, 0.06, 880, 990, 0.05));
}

// noise plays a burst of white noise from t0 for len seconds through a
// low-pass filter falling from freq to freqEnd: the body of a crash.
function noise(t0, len, freq, freqEnd, gain) {
  const buf = ctx.createBuffer(1, Math.ceil(ctx.sampleRate * len), ctx.sampleRate);
  const data = buf.getChannelData(0);
  for (let i = 0; i < data.length; i++) data[i] = Math.random() * 2 - 1;
  const src = ctx.createBufferSource();
  src.buffer = buf;
  const lp = ctx.createBiquadFilter();
  lp.type = 'lowpass';
  lp.frequency.setValueAtTime(freq, t0);
  lp.frequency.exponentialRampToValueAtTime(freqEnd, t0 + len);
  const amp = ctx.createGain();
  amp.gain.setValueAtTime(gain, t0);
  amp.gain.exponentialRampToValueAtTime(0.0001, t0 + len);
  src.connect(lp).connect(amp).connect(ctx.destination);
  src.start(t0);
}

// CUES are the sounds for game events, by kind; each is given the start
// time.  A kind with no cue is silent.
const CUES = {
  fire: t => voice(t, 0.09, 1400, 300, 0.04),
  bounce: t => voice(t, 0.04, 660, 640, 0.04),
  score: t => { voice(t, 0.08, 523, 530, 0.05); voice(t + 0.08, 0.12, 784, 800, 0.05); },
  hit: t => { noise(t, 0.25, 3000, 200, 0.12); voice(t, 0.15, 180, 60, 0.05); },
  destroyed: t => { noise(t, 0.9, 4000, 80, 0.2); voice(t, 0.6, 140, 35, 0.07); },
  landed: t => { voice(t, 0.1, 392, 400, 0.05); voice(t + 0.1, 0.18, 587, 600, 0.05); },
  cleared: t => [523, 659, 784, 1047].forEach((f, i) => voice(t + i * 0.05, 0.08, f, f * 1.02, 0.04)),
  denied: t => { voice(t, 0.06, 150, 145, 0.05); voice(t + 0.08, 0.07, 110, 105, 0.05); },
  // select is a menu choice: a quick, bright two-step tick.
  select: t => { voice(t, 0.03, 1047, 1100, 0.04); voice(t + 0.04, 0.05, 1568, 1600, 0.04); },
};

// lastAt keeps the same cue from stacking on itself when a burst of events
// of one kind arrives together, as when a client catches up.
const lastAt = {};

// tone plays a soft triangle-wave note of len seconds at freq, held and
// then released over its last part: the voice of a tune.
function tone(t0, len, freq) {
  const osc = ctx.createOscillator();
  const amp = ctx.createGain();
  osc.type = 'triangle';
  osc.frequency.setValueAtTime(freq, t0);
  amp.gain.setValueAtTime(0.0001, t0);
  amp.gain.exponentialRampToValueAtTime(0.09, t0 + 0.015);
  amp.gain.setValueAtTime(0.09, t0 + len * 0.7);
  amp.gain.exponentialRampToValueAtTime(0.0001, t0 + len);
  osc.connect(amp).connect(ctx.destination);
  osc.start(t0);
  osc.stop(t0 + len + 0.02);
}

// event plays the cue for a game event, by its kind.  A note sounds at its
// own pitch and length, and isn't held back by lastAt, since a tune may
// repeat a note quickly.
export function event(ev) {
  if (!ctx || muted || ctx.state !== 'running') return;
  if (ev.kind === 'note') {
    if (ev.pitch > 0) tone(ctx.currentTime + 0.01, (ev.ticks || 18) / 60, ev.pitch);
    return;
  }
  const kind = ev.kind;
  const cue = CUES[kind];
  if (!cue) return;
  if (ctx.currentTime - (lastAt[kind] ?? -1) < 0.04) return;
  lastAt[kind] = ctx.currentTime;
  cue(ctx.currentTime + 0.01);
}

export function isMuted() {
  return muted;
}

// BOARD is every sound there is, for the system menu's sound board: each
// event's cue, the tone a note plays, and the cues of their own.
export const BOARD = [
  { key: 'fire', label: 'FIRE', note: 'A shot, throw or launch' },
  { key: 'bounce', label: 'BOUNCE', note: 'Off a paddle, wall or block' },
  { key: 'score', label: 'SCORE', note: 'A point scored' },
  { key: 'hit', label: 'HIT', note: 'Hit, but playing on' },
  { key: 'destroyed', label: 'DESTROYED', note: 'Blown up' },
  { key: 'landed', label: 'LANDED', note: 'Come safely to rest' },
  { key: 'cleared', label: 'CLEARED', note: 'Lines and such cleared away' },
  { key: 'denied', label: 'DENIED', note: "Can't do that" },
  { key: 'select', label: 'SELECT', note: 'A menu choice made' },
  { key: 'note', label: 'NOTE', note: "A pad's tone, at A 440" },
  { key: 'roundStart', label: 'ROUND START', note: 'A round goes live' },
  { key: 'blip', label: 'BLIP', note: 'Sound turned back on' },
];

// play plays the sound board's sound named key.
export function play(key) {
  if (key === 'roundStart') return roundStart();
  if (key === 'blip') return blip();
  whenReady(key, () => {
    if (key === 'note') tone(ctx.currentTime + 0.01, 24 / 60, 440);
    else CUES[key]?.(ctx.currentTime + 0.01);
  });
}
