// The shared visual language: an understated 80s cyberpunk look.  Dark
// indigo ground, a faint grid, thin vector strokes with a soft glow, one
// color per player, amber for anything that belongs to neither.
//
// Every game draws through these so the collection reads as one thing.
// Prefer outlines to solid fills, keep glow modest (the default is enough),
// and use the two player colors only for the two players.

export const W = 960, H = 640, HUD = 60;

// Each game draws in the play area below the HUD, translated so that its
// top left is (0, 0).
export const AREA = { w: W, h: H - HUD };

export const BG = '#0c0b16';
export const GRID = '#171530';
export const DIM = '#3a3558';     // inactive lines, walls, scenery
export const MUTE = '#8a83ad';    // secondary text
export const INK = '#d6d0f0';     // primary text and neutral objects
export const ACCENT = '#f2b35b';  // things neither player owns: balls, hazards, goals
export const PLAYER = ['#ff5ea8', '#3ccfe6'];
export const FONT = '"Chakra Petch", ui-monospace, monospace';

export function glow(ctx, color, blur = 8) {
  ctx.shadowColor = color;
  ctx.shadowBlur = blur;
}

export function noGlow(ctx) {
  ctx.shadowBlur = 0;
  ctx.shadowColor = 'transparent';
}

// stroke draws a polyline through points, each [x, y].
export function stroke(ctx, points, color, { width = 2, blur = 6, close = false, dash = null } = {}) {
  ctx.save();
  ctx.strokeStyle = color;
  ctx.lineWidth = width;
  ctx.lineJoin = 'round';
  ctx.lineCap = 'round';
  if (dash) ctx.setLineDash(dash);
  glow(ctx, color, blur);
  ctx.beginPath();
  ctx.moveTo(...points[0]);
  for (const p of points.slice(1)) ctx.lineTo(...p);
  if (close) ctx.closePath();
  ctx.stroke();
  ctx.restore();
}

// box outlines a rectangle, with an optional translucent fill of the same
// color (fill is its opacity, 0 to 1).
export function box(ctx, x, y, w, h, color, { width = 2, blur = 6, fill = 0 } = {}) {
  ctx.save();
  if (fill) {
    const a = ctx.globalAlpha;
    ctx.globalAlpha = a * fill;
    ctx.fillStyle = color;
    ctx.fillRect(x, y, w, h);
    ctx.globalAlpha = a;
  }
  ctx.strokeStyle = color;
  ctx.lineWidth = width;
  glow(ctx, color, blur);
  ctx.strokeRect(x, y, w, h);
  ctx.restore();
}

// solid fills a rectangle, for small things that should read as lit.
export function solid(ctx, x, y, w, h, color, { blur = 8 } = {}) {
  ctx.save();
  ctx.fillStyle = color;
  glow(ctx, color, blur);
  ctx.fillRect(x, y, w, h);
  ctx.restore();
}

export function circle(ctx, x, y, r, color, { width = 2, blur = 6, fill = 0 } = {}) {
  ctx.save();
  ctx.beginPath();
  ctx.arc(x, y, r, 0, Math.PI * 2);
  if (fill) {
    const a = ctx.globalAlpha;
    ctx.globalAlpha = a * fill;
    ctx.fillStyle = color;
    ctx.fill();
    ctx.globalAlpha = a;
  }
  ctx.strokeStyle = color;
  ctx.lineWidth = width;
  glow(ctx, color, blur);
  ctx.stroke();
  ctx.restore();
}

export function text(ctx, str, x, y, {
  size = 16, color = INK, weight = 600, align = 'center', baseline = 'middle', blur = 0, spacing = 0,
} = {}) {
  ctx.save();
  ctx.font = `${weight} ${size}px ${FONT}`;
  ctx.fillStyle = color;
  ctx.textAlign = align;
  ctx.textBaseline = baseline;
  if ('letterSpacing' in ctx) ctx.letterSpacing = `${spacing}px`;
  if (blur) glow(ctx, color, blur);
  ctx.fillText(str, x, y);
  ctx.restore();
}

// wrap breaks str into lines no wider than w, set at size and weight.
export function wrap(ctx, str, w, size, weight = 600) {
  ctx.save();
  ctx.font = `${weight} ${size}px ${FONT}`;
  const lines = [];
  let line = '';
  for (const word of str.split(' ')) {
    const next = line ? `${line} ${word}` : word;
    if (line && ctx.measureText(next).width > w) {
      lines.push(line);
      line = word;
    } else {
      line = next;
    }
  }
  if (line) lines.push(line);
  ctx.restore();
  return lines;
}

// backdrop paints the ground and its grid over a w by h region.
export function backdrop(ctx, w, h, step = 40) {
  ctx.fillStyle = BG;
  ctx.fillRect(0, 0, w, h);
  ctx.strokeStyle = GRID;
  ctx.lineWidth = 1;
  ctx.beginPath();
  for (let x = step; x < w; x += step) { ctx.moveTo(x + 0.5, 0); ctx.lineTo(x + 0.5, h); }
  for (let y = step; y < h; y += step) { ctx.moveTo(0, y + 0.5); ctx.lineTo(w, y + 0.5); }
  ctx.stroke();
}

// scanlines lays faint horizontal lines over everything, last.
export function scanlines(ctx, w, h) {
  ctx.save();
  ctx.fillStyle = 'rgba(0, 0, 0, 0.18)';
  for (let y = 0; y < h; y += 3) ctx.fillRect(0, y, w, 1);
  ctx.restore();
}

// explosion draws a burst at (x, y), k of the way through it (0 to 1): a
// white flash, two rings racing outward, and shards flung clear, all
// fading as k nears 1.  It marks a player being destroyed, so unlike the
// rest of the look it's allowed to be loud.
export function explosion(ctx, x, y, k, color, { size = 70, shards = 16 } = {}) {
  if (k < 0 || k >= 1) return;
  const out = 1 - (1 - k) ** 3;
  const a = ctx.globalAlpha;
  ctx.save();
  if (k < 0.18) {
    ctx.globalAlpha = a * (1 - k / 0.18);
    circle(ctx, x, y, size * (0.2 + k), INK, { fill: 0.85, blur: 30 });
  }
  ctx.globalAlpha = a * (1 - k);
  circle(ctx, x, y, 4 + size * out, ACCENT, { width: 1 + 3 * (1 - k), blur: 16 });
  circle(ctx, x, y, 2 + size * 0.6 * out, color, { width: 1 + 2 * (1 - k), blur: 12 });
  for (let i = 0; i < shards; i++) {
    const ang = i * 2.39996;
    const far = size * (0.45 + (i % 5) * 0.16) * out;
    const near = far * 0.72;
    stroke(ctx, [[x + Math.cos(ang) * near, y + Math.sin(ang) * near],
                 [x + Math.cos(ang) * far, y + Math.sin(ang) * far]],
           i % 3 ? color : ACCENT, { width: 2, blur: 10 });
  }
  ctx.restore();
}

// boom is how far through its explosion a loss is, 0 to 1, timed from the
// end of the round (frame.after); 1, all over, if the round hasn't ended
// or the time isn't known.
export function boom(f, ms = 1300) {
  return f.after == null ? 1 : f.after / ms;
}

// heart draws a filled heart of size s centred at (x, y), as games show
// lives: filled while a life is left, and an outline of DIM once it's
// lost, if lost is set.
export function heart(ctx, x, y, s, color, { lost = false, blur = 14 } = {}) {
  ctx.save();
  ctx.beginPath();
  ctx.moveTo(x, y + s * 0.9);
  ctx.bezierCurveTo(x - s * 1.3, y, x - s * 0.9, y - s * 1.1, x, y - s * 0.45);
  ctx.bezierCurveTo(x + s * 0.9, y - s * 1.1, x + s * 1.3, y, x, y + s * 0.9);
  if (lost) {
    ctx.strokeStyle = DIM;
    ctx.lineWidth = 1.5;
    ctx.stroke();
  } else {
    ctx.fillStyle = color;
    ctx.shadowColor = color;
    ctx.shadowBlur = blur;
    ctx.fill();
  }
  ctx.restore();
}
