// shots.mjs draws the screenshots and icons for the website in docs/, from
// rounds recorded by tools/shots/record, with the games' own renderers.
// Given a third directory, it also draws there the previews that the game
// select shows: each game's play area alone, smaller; and, in its gallery/,
// the three frames of each game that the gallery's pages show, as
// KEY-1.webp to KEY-3.webp.
//
//   go run ./tools/shots/record ROUNDS
//   node tools/shots/shots.mjs ROUNDS docs/shots web/shots
//
// It needs @napi-rs/canvas (npm install it in tools/shots).  If FONTS
// names a directory holding the Chakra Petch TTFs, they're used, so that
// text looks as it does in the browser.
//
// Each game's screenshot is the moment `at` of the way through its round,
// from MOMENTS, or else halfway; change one there to pick a better frame.
// To look for one, ONLY=key AT=0.1,0.2,... draws just that game, once for
// each moment, as key-0.1.webp and so on.  The gallery's frames are taken
// at the moments in FRAMES, or else early, halfway and late.

import { createCanvas, GlobalFonts } from '@napi-rs/canvas';
import { readFileSync, readdirSync, writeFileSync, mkdirSync } from 'node:fs';
import { join } from 'node:path';
import {
  W, H, HUD, AREA, PLAYER, INK, DIM, ACCENT, BG,
  backdrop, scanlines, text, solid, stroke,
} from '../../web/style.js';
import { drawWall } from '../../web/wall.js';

const [rounds, out, previews] = process.argv.slice(2);
if (!rounds || !out) {
  console.error('usage: node shots.mjs ROUNDS OUT [PREVIEWS]');
  process.exit(2);
}
mkdirSync(out, { recursive: true });
if (previews) mkdirSync(join(previews, 'gallery'), { recursive: true });
// PREVIEW_W is how wide a preview is drawn: twice the size the game select
// shows it at, for sharp screens.  FRAME_W is how wide a gallery frame is,
// smaller, since there are three of each game.
const PREVIEW_W = 840;
const FRAME_W = 480;

if (process.env.FONTS) {
  for (const f of readdirSync(process.env.FONTS)) {
    if (f.endsWith('.ttf')) GlobalFonts.registerFromPath(join(process.env.FONTS, f), 'Chakra Petch');
  }
}

const MOMENTS = {
  circuitduel: 0.7, volley: 0.35, lightline: 0.6, tankduel: 0.95, touchdown: 0.55, crossing: 0.5,
  stackdown: 0.7, skyline: 0.4, showdown: 0.95, updraft: 0.6, gravitywell: 0.3, coolant: 0.6,
  partition: 0.6, momentum: 0.5, recall: 0.6, echo: 0.5, antivirus: 0.6, pestcontrol: 0.5,
  ziggurat: 0.6, patchbay: 0.55, gridlock: 0.45,
};
const FRAMES = {};
const EARLY_MID_LATE = [0.12, 0.5, 0.88];
const SCALE = 2;
const NAMES = ['YOU', 'SUDZ-80'];
const games = JSON.parse(readFileSync(join(rounds, 'games.json'), 'utf8'));
const renderers = {};
for (const g of games) renderers[g.key] = await import(`../../web/games/${g.key}.js`);

function canvas(w, h) {
  const c = createCanvas(w * SCALE, h * SCALE);
  const ctx = c.getContext('2d');
  ctx.scale(SCALE, SCALE);
  return [c, ctx];
}

function save(c, name) {
  writeFileSync(join(out, name), c.toBuffer('image/webp', 88));
}

// hud draws the strip above the board much as the client does: names,
// machines claimed, a title and, if frac is given, the clock.
function hud(ctx, title, color, frac, wins = [2, 1]) {
  ctx.fillStyle = BG;
  ctx.fillRect(0, 0, W, HUD);
  stroke(ctx, [[0, HUD - 0.5], [W, HUD - 0.5]], DIM, { width: 1, blur: 0 });
  text(ctx, NAMES[0], 24, 20, { align: 'left', color: PLAYER[0], size: 16, weight: 700, spacing: 2 });
  text(ctx, NAMES[1], W - 24, 20, { align: 'right', color: PLAYER[1], size: 16, weight: 700, spacing: 2 });
  for (const p of [0, 1]) {
    for (let i = 0; i < wins[p]; i++) {
      const x = p === 0 ? 24 + i * 18 : W - 24 - i * 18 - 12;
      solid(ctx, x, 36, 12, 12, PLAYER[p], { blur: 6 });
    }
  }
  text(ctx, title, W / 2, 20, { size: 15, color, spacing: 3 });
  if (frac != null) {
    ctx.fillStyle = DIM;
    ctx.fillRect(W / 2 - 160, 38, 320, 4);
    ctx.fillStyle = frac < 0.2 ? ACCENT : INK;
    ctx.fillRect(W / 2 - 160, 38, 320 * frac, 4);
  }
}

// playArea is game g's play area alone, at the moment `at` of the way
// through its round, w wide, as webp of the given quality.
function playArea(g, round, at, w, quality) {
  const i = Math.round(at * (round.views.length - 1));
  const frame = {
    me: 0, names: NAMES, t: i * 1000 / 60, area: AREA, after: null,
    setup: round.setup, recent: [],
  };
  const k = w / AREA.w;
  const p = createCanvas(w, Math.round(AREA.h * k));
  const pctx = p.getContext('2d');
  pctx.scale(k, k);
  backdrop(pctx, AREA.w, AREA.h);
  renderers[g.key].draw(pctx, round.views[i], frame);
  scanlines(pctx, AREA.w, AREA.h);
  return p.toBuffer('image/webp', quality);
}

const trials = process.env.ONLY
  ? process.env.AT.split(',').map(at => [games.find(g => g.key === process.env.ONLY), +at])
  : games.map(g => [g, MOMENTS[g.key] ?? 0.5]);

trials.forEach(([g, at], n) => {
  const round = JSON.parse(readFileSync(join(rounds, `${g.key}.json`), 'utf8'));
  const i = Math.round(at * (round.views.length - 1));
  const frame = {
    me: 0, names: NAMES, t: i * 1000 / 60, area: AREA, after: null,
    setup: round.setup, recent: [],
  };
  const [c, ctx] = canvas(W, H);
  backdrop(ctx, W, H);
  ctx.save();
  ctx.translate(0, HUD);
  ctx.beginPath();
  ctx.rect(0, 0, AREA.w, AREA.h);
  ctx.clip();
  renderers[g.key].draw(ctx, round.views[i], frame);
  ctx.restore();
  if (previews && !process.env.ONLY) {
    writeFileSync(join(previews, `${g.key}.webp`), playArea(g, round, at, PREVIEW_W, 80));
    (FRAMES[g.key] ?? EARLY_MID_LATE).forEach((at, n) => {
      writeFileSync(join(previews, 'gallery', `${g.key}-${n + 1}.webp`), playArea(g, round, at, FRAME_W, 75));
    });
  }
  hud(ctx, `ROUND ${(n % 5) + 2}  ·  ${g.name.toUpperCase()}`, INK, 1 - i / g.limit);
  scanlines(ctx, W, H);
  save(c, process.env.ONLY ? `${g.key}-${at}.webp` : `${g.key}.webp`);
});
if (process.env.ONLY) process.exit(0);

// The wall, mid-series, with the person picking.
{
  const keys = ['touchdown', 'ziggurat', 'tankduel', 'stackdown', 'pestcontrol', 'recall', 'gridlock', 'updraft', 'patchbay'];
  const owners = [0, -1, 1, -1, 0, -1, 1, -1, -1];
  const st = { phase: 'pick', picker: 0, cursor: 8, wall: keys.map((key, i) => ({ key, owner: owners[i] })) };
  const [c, ctx] = canvas(W, H);
  backdrop(ctx, W, H);
  drawWall(ctx, st, renderers, 2600);
  hud(ctx, 'YOU PICK  ·  PATCHBAY', PLAYER[0], 0.7);
  scanlines(ctx, W, H);
  save(c, 'wall.webp');
}

// Each game's icon, alone on a clear ground, for the site's own machines to
// turn: icon-KEY.png unclaimed, and icon-KEY-0.png and -1.png as each
// player's.
for (const g of games) {
  for (const [suffix, color] of [['', INK], ['-0', PLAYER[0]], ['-1', PLAYER[1]]]) {
    const size = 240;
    const c = createCanvas(size, size);
    const ctx = c.getContext('2d');
    ctx.translate(size / 2, size / 2);
    renderers[g.key].icon(ctx, size * 0.42, 2600, color);
    writeFileSync(join(out, `icon-${g.key}${suffix}.png`), c.toBuffer('image/png'));
  }
}
