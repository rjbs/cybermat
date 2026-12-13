// gallery.js has what the menus' gallery of games draws beyond the usual:
// the sign hung on a game that's out of order, and a diagram of a game's
// keys, read from its line of controls help.

import { INK, MUTE, DIM, ACCENT, BG, box, stroke, circle, text, wrap } from './style.js';

// KEY matches one key as the controls help names it, and SPEC one or more
// joined by slashes, as "←/→".
const KEY = '(?:[←→↑↓]|Z|X|Enter)';
const SPEC = `${KEY}(?:/${KEY})*`;
const ARROWS = { '←': 'left', '→': 'right', '↑': 'up', '↓': 'down' };
const NAMES = { ...ARROWS, Z: 'a', X: 'b', Enter: 'start' };

// clause reads one clause of controls help that begins with keys: "←/→
// move", "↑ or Z thrust", "arrows aim", or "Tap Z to flap".  It's the
// keys' names and what they do, or null if the clause doesn't begin with
// keys.
function clause(str) {
  let m = str.match(/^arrows\s+(.+)$/);
  if (m) return { keys: ['up', 'down', 'left', 'right'], label: m[1] };
  m = str.match(new RegExp(`^Tap (${KEY}) to (.+)$`));
  if (m) return { keys: [NAMES[m[1]]], label: `tap to ${m[2]}` };
  m = str.match(new RegExp(`^(${SPEC})(?: or (${SPEC}))?\\s+(.+)$`));
  if (m) {
    const keys = [m[1], m[2]].filter(Boolean).flatMap(s => s.split('/')).map(k => NAMES[k]);
    return { keys, label: m[3] };
  }
  return null;
}

/**
 * parseControls reads a game's line of controls help, like "←/→ move, X
 * turn, Z turn back" or "arrows aim · Z fires", into what each key does.
 * It returns { keys, notes }: keys maps each key used (up, down, left,
 * right, a for Z, b for X, start for Enter) to its label, and notes are
 * the clauses that name no key, like "reach the far bank".
 *
 * Clauses are split at "·" and ";", and at commas where what follows
 * begins with keys, so "Z launch, and fire the laser" stays whole.  A
 * clause that leaves its verb to the one before, as "Z fires from the
 * left base, X from the right", borrows it.
 *
 * If the help can't be read cleanly (no keys at all, one key given two
 * meanings, or a note that still mentions keys, as in "↓+← down-left")
 * it returns null, and the raw help should be shown instead.
 */
export function parseControls(str) {
  const parts = [];
  for (const part of str.split(/\s+·\s+|;\s+/)) {
    part.split(', ').forEach((piece, i) => {
      if (i > 0 && !clause(piece)) parts[parts.length - 1] += `, ${piece}`;
      else parts.push(piece);
    });
  }
  const keys = {}, notes = [];
  let verb = null;
  for (const part of parts.map(p => p.trim().replace(/\.$/, ''))) {
    const c = clause(part);
    if (!c) {
      if (new RegExp(`[←→↑↓]|\\b[ZX]\\b`).test(part)) return null;
      notes.push(part);
      continue;
    }
    let label = c.label;
    if (/^(from|to|at|with)\b/.test(label) && verb) label = `${verb} ${label}`;
    verb = label.split(' ')[0];
    for (const k of c.keys) {
      if (keys[k] && keys[k] !== label) return null;
      keys[k] = label;
    }
  }
  if (!Object.keys(keys).length) return null;
  return { keys, notes };
}

// CAP is a key cap's size, and GAP the space between caps.
const CAP = 34, GAP = 5;
const LABEL = 12, LEAD = 15;

/**
 * drawKeys draws the keys a game uses, in the box at (x, y), w wide: the
 * arrows as a cluster, Z and X beside it, and Enter if it's used, each
 * key used lit and labelled with what it does, and any notes beneath.
 * If the controls help can't be read, it shows the help as written.  It
 * returns the y it drew down to.
 */
export function drawKeys(ctx, controls, x, y, w) {
  const parsed = parseControls(controls);
  if (!parsed) {
    const lines = wrap(ctx, controls, w, 15);
    lines.forEach((line, i) => text(ctx, line, x + w / 2, y + 20 + i * 22, { size: 15, color: INK }));
    return y + 20 + lines.length * 22;
  }
  const { keys, notes } = parsed;
  const cx = x + 140, my = y + CAP * 1.5 + GAP + LEAD + 6;
  const step = CAP + GAP;
  const caps = {
    up: [cx, my - step, '↑'], left: [cx - step, my, '←'], down: [cx, my, '↓'], right: [cx + step, my, '→'],
  };
  for (const [k, [kx, ky, glyph]] of Object.entries(caps)) cap(ctx, kx, ky, glyph, !!keys[k]);

  const arrows = ['up', 'down', 'left', 'right'].map(k => keys[k]);
  let bottom = my + CAP / 2;
  if (arrows.every(l => l && l === arrows[0])) {
    bottom = labels(ctx, keys.up, cx, my + CAP / 2 + 6, 220, 'center');
  } else {
    if (keys.up) labels(ctx, keys.up, cx, my - step - CAP / 2 - 6, 200, 'center', true);
    if (keys.down) bottom = labels(ctx, keys.down, cx, my + CAP / 2 + 6, 200, 'center');
    const side = cx - x - step - CAP / 2 - 10;
    if (keys.left) bottom = Math.max(bottom, labels(ctx, keys.left, cx - step - CAP / 2 - 10, my, side, 'right'));
    if (keys.right) bottom = Math.max(bottom, labels(ctx, keys.right, cx + step + CAP / 2 + 10, my, side, 'left'));
  }

  // Z, X and Enter stand in a column to the right, each with its label.
  const bx = x + w - 150;
  const buttons = [['a', 'Z'], ['b', 'X'], ...(keys.start ? [['start', 'ENTER']] : [])];
  buttons.forEach(([k, glyph], i) => {
    const by = my - step / 2 + i * step - (buttons.length - 2) * step / 2;
    cap(ctx, bx, by, glyph, !!keys[k], glyph.length > 1 ? 64 : CAP);
    bottom = Math.max(bottom, by + CAP / 2);
    if (keys[k]) bottom = Math.max(bottom, labels(ctx, keys[k], bx + CAP / 2 + 10 + (glyph.length > 1 ? 15 : 0), by, x + w - bx - CAP / 2 - 10, 'left'));
  });

  bottom += 18;
  for (const note of notes) {
    for (const line of wrap(ctx, note, w, 13)) {
      text(ctx, line, x + w / 2, bottom, { size: 13, color: MUTE });
      bottom += 18;
    }
  }
  return bottom;
}

// cap draws a key cap centred on (x, y), lit if it's used.
function cap(ctx, x, y, glyph, used, w = CAP) {
  const color = used ? INK : DIM;
  ctx.save();
  ctx.fillStyle = BG;
  ctx.fillRect(x - w / 2, y - CAP / 2, w, CAP);
  ctx.restore();
  box(ctx, x - w / 2, y - CAP / 2, w, CAP, color, { width: used ? 1.5 : 1, blur: used ? 6 : 0 });
  stroke(ctx, [[x - w / 2 + 4, y + CAP / 2 - 5], [x + w / 2 - 4, y + CAP / 2 - 5]], color, { width: 1, blur: 0 });
  text(ctx, glyph, x, y - 2, { size: glyph.length > 1 ? 12 : 16, weight: 700, color, spacing: glyph.length > 1 ? 1 : 0 });
}

// labels sets str wrapped to w at (x, y): aligned left or right, its
// lines centred on y; or centred, running down from y, or up from it if
// up is set.  It returns the y below its last line.
function labels(ctx, str, x, y, w, align, up = false) {
  const lines = wrap(ctx, str, w, LABEL);
  let y0 = align === 'center' ? y + LEAD / 2 : y - (lines.length - 1) * LEAD / 2;
  if (up) y0 = y - LEAD / 2 - (lines.length - 1) * LEAD;
  lines.forEach((line, i) => text(ctx, line, x, y0 + i * LEAD, { size: LABEL, color: ACCENT, align }));
  return y0 + (lines.length - 1) * LEAD + LEAD / 2;
}

/**
 * outOfOrder hangs a little OUT OF ORDER card from a pin at (x, pin), its
 * middle at (x, y), turned askew by tilt radians, on two strings.
 */
export function outOfOrder(ctx, x, pin, y, tilt, { w = 92, h = 22, size = 10 } = {}) {
  const corner = dx => [x + dx * Math.cos(tilt) + (h / 2) * Math.sin(tilt), y + dx * Math.sin(tilt) - (h / 2) * Math.cos(tilt)];
  const a = corner(-w / 2 + 8), b = corner(w / 2 - 8);
  stroke(ctx, [a, [x, pin], b], MUTE, { width: 1, blur: 0 });
  circle(ctx, x, pin, 2.5, INK, { width: 1.5, blur: 4, fill: 1 });
  ctx.save();
  ctx.translate(x, y);
  ctx.rotate(tilt);
  ctx.fillStyle = BG;
  ctx.fillRect(-w / 2, -h / 2, w, h);
  box(ctx, -w / 2, -h / 2, w, h, ACCENT, { width: 1.5, blur: 6 });
  text(ctx, 'OUT OF ORDER', 0, 1, { size, weight: 700, color: ACCENT, blur: 4, spacing: 1.5 });
  ctx.restore();
}
