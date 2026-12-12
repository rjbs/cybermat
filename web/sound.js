// Sound cues, synthesized with Web Audio so there are no files to fetch.
//
// Browsers won't play audio until the page has had a user gesture, so the
// context is created (or resumed) by unlock(), which the client calls from
// its keydown handler.  Cues asked for before then are silently skipped.

const MUTE_KEY = 'circuitduel.muted';

let ctx = null;
let muted = localStorage.getItem(MUTE_KEY) === '1';

export function unlock() {
  ctx ??= new AudioContext();
  if (ctx.state === 'suspended') ctx.resume();
}

export function isMuted() { return muted; }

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

// roundStart is the "circuits energized" cue: a quick rising arpeggio,
// each step a short upward chirp, over a low swell that resolves upward.
export function roundStart() {
  if (muted || !ctx || ctx.state !== 'running') return;
  const t = ctx.currentTime + 0.02;
  const steps = [220, 277, 330, 440, 554, 659, 880];
  steps.forEach((f, i) => voice(t + i * 0.055, 0.07, f, f * 1.06, 0.06));
  voice(t, 0.5, 55, 110, 0.05);
}

// blip is a short tick, played to confirm that sound has been turned on.
export function blip() {
  if (muted || !ctx || ctx.state !== 'running') return;
  voice(ctx.currentTime + 0.02, 0.06, 880, 990, 0.05);
}
