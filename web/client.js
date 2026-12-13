// The browser side: sends button states to the server and draws what it
// sends back.  The series around the games (round cards, the HUD,
// results) is drawn here; each game's own view is drawn by its module in
// games/, which exports draw(ctx, view, frame).  The menus before a
// series run here alone, in menu.js, and only their outcome goes to the
// server.
//
// Besides the view, a renderer's frame carries the round's setup (what
// holds all round, if the game sends one) and its recent events, each
// with its age in ms.  Events also make sounds here, and a hit or a
// destruction gets a burst drawn over the game, so most games need do
// nothing with them.
//
// The client predicts nothing: on a local network the round trip is too
// short to notice.

import * as sound from './sound.js';
import * as net from './netstats.js';
import { drawWall, lineAt, LINE_START, LINE_DRAW, LINE_DONE } from './wall.js';
import { createMenu } from './menu.js';
import { MARGIN, PAUSE_ITEMS, drawMargins, drawPause, drawStrip, resultLines, overLines } from './cycle.js';
import {
  W, H, HUD, AREA, PLAYER, INK, MUTE, DIM, ACCENT, BG,
  backdrop, scanlines, text, box, solid, stroke, explosion,
} from './style.js';

// The keys are an emulator's: the arrows, Z and X for the A and B
// buttons, and Enter for Start.
const BUTTONS = { up: 1, down: 2, left: 4, right: 8, a: 16, b: 32 };
const KEYMAP = {
  ArrowUp: 'up', ArrowDown: 'down', ArrowLeft: 'left', ArrowRight: 'right',
  KeyZ: 'a', KeyX: 'b', Enter: 'start', NumpadEnter: 'start',
};
const TITLE = 'Cyber Laundromat';
// AFTERMATH is how long, in ms, a round's end plays out before its result
// card appears.
const AFTERMATH = 1600;
// MENU_IDLE and OVER_IDLE are how long, in ms, the menus and the end of a
// series may sit untouched before an attract-mode demo begins.
const MENU_IDLE = 60000;
const OVER_IDLE = 20000;
// RECENT is how long, in ms, an event is kept for renderers and effects.
const RECENT = 1600;

const $ = id => document.getElementById(id);
const canvas = $('board');
const ctx = canvas.getContext('2d');

const view = {
  status: 'Connecting…', notice: '',
  hello: null, me: 0, names: ['YOU', 'CPU'],
  known: null, // the last hello, kept across reconnecting, for the games
  code: null, // our room's code, while we wait for a friend
  state: null,
  endedAt: null, // when the round in its result phase ended
  decidedAt: null, // when the series was decided, for the wall's last moments
  lastWon: -1, // the machine played last, which the series' end lights up
  brokeAt: -Infinity, // when a spin cycle's last machine broke
  pauseFocus: 0,      // the pause menu's focused item
  idleSince: 0, // when anything last happened, for starting a demo
  setup: null, // the round's setup, if its game sends one
  recent: [], // the game's recent events, each stamped with when it came
  net: false, // whether the network overlay is showing
};
const renderers = {};
let ws = null;
let held = 0;

// What to connect as: { cpu: true }, { host: true }, or { room: code }.
let mode = new URLSearchParams(location.search).get('room')
  ? { room: new URLSearchParams(location.search).get('room') }
  : { cpu: true };
let switching = false;
// lastStart is the last series asked for, for a rematch, and pendingStart
// one asked for while connecting, to be sent once we're connected.
let lastStart = null, pendingStart = null;

function send(msg) {
  if (ws?.readyState === WebSocket.OPEN) ws.send(JSON.stringify(msg));
}

function setRoomInURL(code) {
  const url = new URL(location.href);
  if (code) url.searchParams.set('room', code);
  else url.searchParams.delete('room');
  history.replaceState(null, '', url);
}

const handlers = {
  hello(m) {
    view.hello = view.known = m;
    view.me = m.player;
    view.names = m.player === 0 ? ['YOU', m.opponent] : [m.opponent, 'YOU'];
    view.notice = mode.cpu ? view.notice : '';
    view.status = '';
    view.code = null;

    for (const g of m.games) {
      import(`./games/${g.key}.js`).then(mod => { renderers[g.key] = mod; });
    }
    if (pendingStart) {
      send({ type: 'start', ...pendingStart });
      pendingStart = null;
    } else if (mode.cpu && menu.screen === 'attract') {
      send({ type: 'attract' });
    }
  },
  room(m) {
    view.status = '';
    view.code = m.code;
  },
  state(m) {
    if (m.phase !== view.state?.phase || m.demo !== view.state?.demo) view.idleSince = performance.now();
    if (m.phase === 'play' && view.state?.phase !== 'play' && !m.demo) sound.roundStart();
    if (m.phase === 'result' && view.state?.phase !== 'result') view.endedAt = performance.now();
    if (m.phase !== 'result') view.endedAt = null;
    if (m.chosen >= 0) view.lastWon = m.chosen;
    if (m.cycle && m.cycle.lives < (view.state?.cycle?.lives ?? m.cycle.lives)) view.brokeAt = performance.now();
    if (m.phase === 'over' && view.state?.phase !== 'over') {
      view.decidedAt = performance.now();
      if (!m.demo && !m.cycle) cheer(m);
    }
    if (m.tick === 0) view.setup = m.setup ?? null;
    if (m.phase === 'intro' && m.tick === 0) view.recent = [];
    const now = performance.now();
    for (const ev of m.events ?? []) {
      view.recent.push({ ...ev, at: now });
      if (!m.demo) sound.event(ev);
    }
    view.state = m;
  },
  left(m) { view.notice = m.text; },
  error(m) { view.notice = m.text; },
};

function connect() {
  const q = mode.room ? `?room=${encodeURIComponent(mode.room)}` : mode.host ? '?host' : '';
  ws = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/ws${q}`);
  ws.onmessage = e => {
    const m = JSON.parse(e.data);
    net.message(m, e.data.length, performance.now(), m.phase === 'play' || m.phase === 'pick');
    handlers[m.type]?.(m);
  };
  ws.onclose = () => {
    Object.assign(view, { state: null, hello: null, code: null, decidedAt: null, lastWon: -1 });
    // An intended switch reconnects at once in the new mode.  Anything else
    // (opponent left, bad link, server restart) falls back to the CPU.
    if (switching) {
      switching = false;
      connect();
      return;
    }
    if (!mode.cpu) {
      mode = { cpu: true };
      setRoomInURL(null);
      menu.reset('top');
    }
    view.status = 'Reconnecting…';
    setTimeout(connect, 1000);
  };
}

// switchTo drops the connection and makes a new one in the new mode.  We
// count as unconnected at once, so that a start asked for straight after
// waits for the new connection rather than going down the old one.
function switchTo(newMode) {
  mode = newMode;
  setRoomInURL(null);
  view.notice = '';
  view.status = 'Connecting…';
  view.hello = null;
  switching = true;
  ws.close();
}

// copyText puts str on the clipboard.  The clipboard API is offered only
// to secure pages, which a friend game over a LAN address usually isn't,
// so there it falls back to the old way, copying from a hidden textarea.
function copyText(str) {
  if (window.isSecureContext && navigator.clipboard) {
    navigator.clipboard.writeText(str).catch(() => {});
    return;
  }
  const ta = document.createElement('textarea');
  ta.value = str;
  ta.style.position = 'fixed';
  ta.style.opacity = '0';
  document.body.append(ta);
  ta.select();
  document.execCommand('copy');
  ta.remove();
}

const menu = createMenu({
  games: () => view.known ? playable(view.known) : [],
  catalog: () => view.known ? catalog(view.known) : [],
  renderers,
  connection: () => mode.cpu ? 'cpu' : mode.host ? 'host' : 'guest',
  friendHere: () => !!view.hello && !view.hello.vsCPU,
  link: () => view.code ? `${location.origin}/?room=${view.code}` : null,
  status: () => view.status,
  notice: () => view.notice,
  toCPU() { if (!mode.cpu) switchTo({ cpu: true }); },
  toHost() { if (!mode.host) switchTo({ host: true }); },
  start: startSeries,
  attract: () => send({ type: 'attract' }),
  copy: copyText,
  preview,
  frames,
  sounds: () => sound.BOARD,
  play: sound.play,
  muted: sound.isMuted,
});

// picture is the image at path, loaded the first time it's asked for;
// until it has loaded, there's none.
const pictures = {};
function picture(path) {
  if (!pictures[path]) {
    pictures[path] = new Image();
    pictures[path].src = path;
  }
  return pictures[path].complete && pictures[path].naturalWidth ? pictures[path] : null;
}

// preview is the game select's picture of a game, from shots/, and frames
// the gallery's three, from early, middle and late in a round, each null
// until it has loaded.
function preview(key) {
  return picture(`shots/${key}.webp`);
}
function frames(key) {
  return [1, 2, 3].map(n => picture(`shots/gallery/${key}-${n}.webp`));
}

// startSeries asks for a series, with { skill, games }, now if we're
// connected and otherwise once we are.
function startSeries(opts) {
  lastStart = opts;
  view.notice = '';
  if (view.hello) send({ type: 'start', ...opts });
  else pendingStart = opts;
}

connect();
setInterval(() => net.ping(send), 1000);
// toggleFullScreen puts the board, and nothing else on the page, on the
// whole screen, or takes it back off.  Safari before 16.4 knows only the
// webkit-prefixed calls.
function toggleFullScreen() {
  const stage = $('stage');
  if (document.fullscreenElement ?? document.webkitFullscreenElement) {
    (document.exitFullscreen ?? document.webkitExitFullscreen).call(document);
  } else {
    (stage.requestFullscreen ?? stage.webkitRequestFullscreen).call(stage);
  }
}

function setHeld(next) {
  if (next === held) return;
  held = next;
  send({ type: 'buttons', held });
}

addEventListener('keydown', e => {
  if (e.target instanceof HTMLInputElement) return;
  if (e.code === 'KeyF') {
    toggleFullScreen();
    return;
  }
  if (e.code === 'Backquote') {
    e.preventDefault();
    view.net = !view.net;
    return;
  }
  if (e.code === 'KeyM') {
    if (!sound.toggleMute()) sound.blip();
    return;
  }
  view.idleSince = performance.now();
  // Any key but those above ends a demo and goes to the top menu, and
  // does nothing else, so the key that stops it doesn't also choose
  // something there.
  if (view.state?.demo) {
    e.preventDefault();
    sound.unlock();
    if (!e.repeat) {
      send({ type: 'lobby' });
      menu.reset('top');
      if (KEYMAP[e.code]) menu.remember(KEYMAP[e.code]);
    }
    return;
  }
  if (!KEYMAP[e.code]) return;
  e.preventDefault();
  sound.unlock();
  if (e.repeat) return;
  if (paused()) {
    pauseKey(KEYMAP[e.code]);
    return;
  }
  // Start pauses a solo cycle.  Whatever's held is let go first, so
  // it isn't still held when play resumes.
  if (KEYMAP[e.code] === 'start' && canPause()) {
    startAs = null;
    setHeld(0);
    view.pauseFocus = 0;
    send({ type: 'pause' });
    return;
  }
  const k = KEYMAP[e.code] === 'start' ? (startAs = asStart()) : KEYMAP[e.code];
  if (!k) return;
  if (inMenus()) {
    menu.key(k, true, performance.now());
    return;
  }
  setHeld(held | BUTTONS[k]);
  // At the end of a series, OK asks for a rematch, with the same settings,
  // and back (for the host, whose settings they are) goes to the menus.
  if (view.state?.phase === 'over') {
    if (k === 'a') startSeries(lastStart ?? {});
    if (k === 'b' && view.hello?.host) {
      send({ type: 'lobby' });
      menu.reset('top');
    }
  }
});
addEventListener('keyup', e => {
  const k = KEYMAP[e.code] === 'start' ? startAs : KEYMAP[e.code];
  if (!k) return;
  if (inMenus()) menu.key(k, false, performance.now());
  setHeld(held & ~BUTTONS[k]);
});
addEventListener('blur', () => {
  setHeld(0);
  menu.cancel();
});

// startAs is what Start was taken for when it went down, so that it's
// let go as the same, even if the phase has changed since.
let startAs = null;

// asStart is what Start means now.  There's no Start button in the games
// yet, so for now it confirms where there's something to confirm, as OK:
// in the menus, picking a machine, and at the end of a series.  In play,
// it does nothing.
function asStart() {
  return inMenus() || ['pick', 'over'].includes(view.state?.phase) ? 'a' : null;
}

// paused is whether a solo cycle is paused, and canPause whether it can
// be: while it's being played, not once it's over.
function paused() {
  return !!view.state?.cycle?.paused;
}
function canPause() {
  const st = view.state;
  return !!st?.cycle && !st.cycle.paused && ['intro', 'play', 'result'].includes(st.phase);
}

// pauseKey handles key k in the pause menu: up and down move, OK chooses,
// and back or Start resumes.
function pauseKey(k) {
  const n = PAUSE_ITEMS.length;
  if (k === 'up') view.pauseFocus = (view.pauseFocus + n - 1) % n;
  if (k === 'down') view.pauseFocus = (view.pauseFocus + 1) % n;
  const choice = k === 'a' ? PAUSE_ITEMS[view.pauseFocus] : k === 'b' || k === 'start' ? 'RESUME' : null;
  if (k === 'a') sound.play('select');
  if (choice === 'RESUME') send({ type: 'resume' });
  // Quitting a delicate cycle ends it, with its tally; quitting a spin
  // cycle abandons it.
  if (choice === 'QUIT') {
    send({ type: 'quit' });
    if (view.state.cycle.mode !== 'delicate') menu.reset('top');
  }
}

// halves is whether the game being played alone shows only player 0's
// half, centred, leaving margins either side.
function halves(st) {
  return !!(st.cycle && gameInfo(st.game)?.halves);
}

// inMenus is whether the menus have the keys: while we're connecting,
// and whenever neither a series nor a demo is running.
function inMenus() {
  return !view.state || (view.state.phase === 'lobby' && !view.state.demo);
}

// --- drawing -------------------------------------------------------------

function resize() {
  const dpr = window.devicePixelRatio || 1;
  canvas.width = Math.round(canvas.clientWidth * dpr);
  canvas.height = Math.round(canvas.clientWidth * H / W * dpr);
}
addEventListener('resize', resize);
document.addEventListener('fullscreenchange', resize);
document.addEventListener('webkitfullscreenchange', resize);
resize();

// seats is who's at each seat, for drawing: in a demo, the CPU at both,
// and no one watching is either.
function seats() {
  return view.state?.demo ? { me: -1, names: view.state.names ?? ['CPU', 'CPU'] } : { me: view.me, names: view.names };
}

// idleCheck asks for an attract-mode demo once the menus have sat
// untouched for MENU_IDLE ms, or the end of a series for OVER_IDLE.  Only
// against the CPU: a friend may be about to press start, or to join.
function idleCheck() {
  const phase = view.state?.phase;
  if (!mode.cpu || !view.hello || view.state?.demo) return;
  const wait = phase === 'over' ? OVER_IDLE : phase === 'lobby' && menu.screen !== 'attract' ? MENU_IDLE : null;
  if (wait === null || performance.now() - view.idleSince < wait) return;
  view.idleSince = performance.now();
  menu.reset('attract');
  send({ type: 'attract' });
}

// drawDemo marks a demo as one, in the strip the HUD would take, which a
// demo has no use for: the title and a blinking call to insert a coin.
// The play area below is left whole.
function drawDemo() {
  const y = HUD / 2;
  text(ctx, TITLE.toUpperCase(), 32, y, { align: 'left', size: 18, weight: 700, color: PLAYER[0], blur: 8, spacing: 6 });
  if (Math.floor(performance.now() / 600) % 2 === 0) {
    text(ctx, 'INSERT COIN', W - 32, y, { align: 'right', size: 18, weight: 700, color: ACCENT, blur: 8, spacing: 4 });
  }
}

// playable is the games a series may draw, of those in a hello; the rest
// are only for demos or the gallery, and aren't offered.  They're in order
// of name, as they're listed.
function playable(hello) {
  return catalog(hello).filter(g => g.playable);
}

// catalog is every game in a hello, for the gallery, in order of name,
// each marked playable or not.
function catalog(hello) {
  return hello.games.map(g => ({ ...g, playable: hello.playable.includes(g.key) }))
    .sort((a, b) => a.name.localeCompare(b.name));
}

function gameInfo(key) {
  return view.hello?.games.find(g => g.key === key);
}

// drawGame draws the round's game in the play area, dimmed if it isn't live.
function drawGame(st, dim, after) {
  const mod = renderers[st.game];
  if (!mod || !st.view) return;
  const now = performance.now();
  view.recent = view.recent.filter(ev => now - ev.at < RECENT);
  const recent = view.recent.map(ev => ({ ...ev, age: now - ev.at }));
  ctx.save();
  ctx.translate(0, HUD);
  ctx.beginPath();
  ctx.rect(0, 0, AREA.w, AREA.h);
  ctx.clip();
  // A game of halves, played alone, shows only player 0's half, centred.
  if (halves(st)) {
    ctx.translate(MARGIN, 0);
    ctx.beginPath();
    ctx.rect(0, 0, AREA.w / 2, AREA.h);
    ctx.clip();
  }
  mod.draw(ctx, st.view, {
    ...seats(), t: now, area: AREA, after,
    setup: view.setup, recent,
  });
  drawBursts(recent);
  if (dim) {
    ctx.fillStyle = 'rgba(12, 11, 22, 0.62)';
    ctx.fillRect(0, 0, AREA.w, AREA.h);
  }
  ctx.restore();
}

// BURSTS says which events get a burst drawn where they happened, and how
// big.
const BURSTS = {
  hit: { size: 45, shards: 10, ms: 700 },
  destroyed: { size: 110, shards: 20, ms: 1300 },
};

function drawBursts(recent) {
  for (const ev of recent) {
    const b = BURSTS[ev.kind];
    if (!b) continue;
    const color = PLAYER[ev.player] ?? ACCENT;
    explosion(ctx, ev.x, ev.y, ev.age / b.ms, color, b);
  }
}

// pips shows how many machines a player has claimed.
function pips(x, player, dir) {
  for (let i = 0; i < view.state.wins[player]; i++) {
    const px = x + dir * i * 18 - (dir < 0 ? 12 : 0);
    solid(ctx, px, 36, 12, 12, PLAYER[player], { blur: 6 });
  }
}

function drawHud(st) {
  ctx.fillStyle = BG;
  ctx.fillRect(0, 0, W, HUD);
  stroke(ctx, [[0, HUD - 0.5], [W, HUD - 0.5]], DIM, { width: 1, blur: 0 });

  if (st.demo) return drawDemo();
  if (st.cycle) return drawCycleHud(st);
  text(ctx, seats().names[0], 24, 20, { align: 'left', color: PLAYER[0], size: 16, weight: 700, spacing: 2 });
  text(ctx, seats().names[1], W - 24, 20, { align: 'right', color: PLAYER[1], size: 16, weight: 700, spacing: 2 });
  pips(24, 0, 1);
  pips(W - 24, 1, -1);

  let title = TITLE.toUpperCase(), color = INK;
  if (st.phase === 'pick') {
    // While a machine is being picked, the title names who picks and the
    // game under their cursor.
    const info = gameInfo(st.wall[st.cursor].key);
    title = `${does(st.picker, 'PICK').join(' ')}  ·  ${info?.name.toUpperCase() ?? '?'}`;
    color = PLAYER[st.picker];
  } else if (st.phase !== 'over' && gameInfo(st.game)) {
    title = `ROUND ${st.round}  ·  ${gameInfo(st.game).name.toUpperCase()}`;
  }
  text(ctx, title, W / 2, 20, { size: 15, color, spacing: 3 });

  if (st.phase === 'play' || st.phase === 'pick') clock(st);
}

// clock is the bar under the HUD's title, running down the time left.  A
// game may supply its own clock, [elapsed, total], for a timer that isn't
// simply the round's limit.
function clock(st) {
  const [done, total] = st.view?.clock ?? [st.tick, st.limit];
  const frac = Math.max(0, 1 - done / total);
  ctx.fillStyle = DIM;
  ctx.fillRect(W / 2 - 160, 38, 320, 4);
  ctx.fillStyle = frac < 0.2 ? ACCENT : INK;
  ctx.fillRect(W / 2 - 160, 38, 320 * frac, 4);
}

// drawCycleHud is the strip above a solo cycle: the cycle's name, the
// round and its game, and the clock, if there is one.
function drawCycleHud(st) {
  text(ctx, st.cycle.mode === 'delicate' ? 'DELICATE CYCLE' : 'SPIN CYCLE', 24, HUD / 2, { align: 'left', color: PLAYER[0], size: 16, weight: 700, spacing: 3 });
  const info = gameInfo(st.game);
  if (info) text(ctx, `ROUND ${st.round}  ·  ${info.name.toUpperCase()}`, W / 2, 20, { size: 15, color: INK, spacing: 3 });
  if (st.phase === 'play' && st.limit && !paused()) clock(st);
  if (!halves(st)) drawStrip(ctx, st.cycle, performance.now(), view.brokeAt);
}

// card is a band across the board, centred on y, with lines of text on
// it, each [text, offset from the band's middle, text options].
function card(lines, { tall = 180, y = HUD + AREA.h / 2 } = {}) {
  const y0 = y - tall / 2;
  ctx.fillStyle = 'rgba(8, 7, 16, 0.86)';
  ctx.fillRect(0, y0, W, tall);
  stroke(ctx, [[0, y0], [W, y0]], DIM, { width: 1, blur: 0 });
  stroke(ctx, [[0, y0 + tall], [W, y0 + tall]], DIM, { width: 1, blur: 0 });
  for (const [str, dy, opts] of lines) text(ctx, str, W / 2, y0 + tall / 2 + dy, opts);
}

function drawIntro(st) {
  const info = gameInfo(st.game);
  if (!info) return;
  const left = Math.max(0, 1 - st.tick / view.hello.introTicks);
  card([
    [info.name.toUpperCase(), -46, { size: 40, weight: 700, color: INK, spacing: 6 }],
    [info.goal.toUpperCase(), 8, { size: 30, weight: 700, color: ACCENT, blur: 10, spacing: 4 }],
    [info.controls, 52, { size: 15, color: MUTE }],
  ], { tall: 200 });
  ctx.fillStyle = ACCENT;
  ctx.fillRect(W / 2 - 120 * left, HUD + AREA.h / 2 + 88, 240 * left, 2);
}

// SUBJECTS are the seat names that change when they do something: a seat
// labelled THEM is THEY when it wins.  YOU and THEY take the plain verb,
// any other name the -S form.
const SUBJECTS = { YOU: 'YOU', THEM: 'THEY' };

// does is player p doing verb, as [subject, verb]: ['YOU', 'WIN'],
// ['THEY', 'PICK'], ['SUDZ-80', 'WINS'].
function does(p, verb) {
  const name = seats().names[p];
  const subject = SUBJECTS[name];
  return subject ? [subject, verb] : [name, `${verb}S`];
}

function nameWins(p) {
  return does(p, 'WIN').join(' ');
}

function drawResult(st) {
  if (st.cycle) return card(resultLines(st), { tall: 140 });
  const w = st.winner;
  card([
    [w < 0 ? 'DRAW' : `${nameWins(w)} THE MACHINE`, -12,
     { size: 34, weight: 700, color: w < 0 ? INK : PLAYER[w], blur: 8, spacing: 3 }],
    [w < 0 ? 'The machine stays open, and the same player picks again' : `${st.wins[0]} – ${st.wins[1]} machines`,
     32, { size: 16, color: MUTE }],
  ], { tall: 140 });
}

// drawOver puts the series' result in the margins either side of the
// wall, so that nothing covers the wall or its winning line.
// REVEAL is how long after the series is decided its result is shown,
// once the wall has had its moment, by whether there's a winning line.
const REVEAL = { line: LINE_DONE, none: 450 };

// cheer plays the end of a series: a rising note as the winning line
// reaches each of its machines, then a flourish; or, with no line, just
// the flourish.
function cheer(st) {
  const notes = st.line ? [523, 659, 784] : [];
  notes.forEach((pitch, i) => {
    setTimeout(() => sound.event({ kind: 'note', pitch, ticks: 12 }), LINE_START + lineAt(i / 2) * LINE_DRAW);
  });
  setTimeout(() => sound.event({ kind: 'cleared' }), st.line ? LINE_DONE + 60 : REVEAL.none);
}

function drawOver(st) {
  const ending = view.decidedAt === null ? Infinity : performance.now() - view.decidedAt;
  const fade = Math.max(0, Math.min(1, (ending - REVEAL[st.line ? 'line' : 'none']) / 400));
  if (fade <= 0) return;
  ctx.save();
  ctx.globalAlpha = fade;
  drawOverText(st);
  ctx.restore();
}

function drawOverText(st) {
  const w = st.winner, cy = HUD + AREA.h / 2;
  const [who, wins] = does(w, 'WIN');
  const how = st.line ? ['THREE', 'IN A ROW'] : [`${Math.max(...st.wins)} MACHINES`, `TO ${Math.min(...st.wins)}`];
  const big = { size: 30, weight: 700, color: PLAYER[w], blur: 10, spacing: 3 };
  text(ctx, who, 112, cy - 40, big);
  text(ctx, wins, 112, cy, big);
  text(ctx, 'THE WALL', 112, cy + 40, big);
  text(ctx, how[0], W - 112, cy - 30, { size: 20, weight: 700, color: INK, spacing: 3 });
  text(ctx, how[1], W - 112, cy, { size: 20, weight: 700, color: INK, spacing: 3 });
  text(ctx, 'Z for a rematch', W - 112, cy + 44, { size: 14, color: MUTE });
  if (view.hello?.host) text(ctx, 'X for the menu', W - 112, cy + 66, { size: 14, color: MUTE });
}

function frame() {
  const scale = canvas.width / W;
  ctx.setTransform(scale, 0, 0, scale, 0, 0);
  backdrop(ctx, W, H);
  const st = view.state;
  if (!st || st.phase === 'lobby') {
    menu.draw(ctx, performance.now());
  } else {
    const live = st.phase === 'play';
    // For a moment after a round ends, the game stays bright, and its
    // renderer is told how long it's been, so a winning blow can play
    // out before the result card covers it.
    const after = view.endedAt === null ? null : performance.now() - view.endedAt;
    const settling = after !== null && after < AFTERMATH;
    if (st.wall && (st.phase === 'pick' || st.phase === 'over')) {
      const ending = st.phase === 'over' && view.decidedAt !== null
        ? { ending: performance.now() - view.decidedAt, last: view.lastWon }
        : undefined;
      drawWall(ctx, st, renderers, performance.now(), ending);
    } else {
      drawGame(st, !live && !settling, after);
    }
    if (halves(st)) drawMargins(ctx, st.cycle, performance.now(), view.brokeAt);
    if (paused()) {
      const [x, w] = halves(st) ? [MARGIN, W / 2] : [0, W];
      drawPause(ctx, x, w, view.pauseFocus, performance.now());
    }
    drawHud(st);
    if (st.phase === 'intro' && !paused()) drawIntro(st);
    if (st.phase === 'result' && !settling && !paused()) drawResult(st);
    if (st.phase === 'over') {
      if (st.cycle) card(overLines(st, view.hello?.host), { tall: 180 });
      else drawOver(st);
    }
    if (view.notice && !live && !st.demo) text(ctx, view.notice, W / 2, H - 24, { size: 16, color: ACCENT });
  }
  if (view.net) net.draw(ctx, !!st?.demo);
  idleCheck();
  scanlines(ctx, W, H);
  requestAnimationFrame(frame);
}
requestAnimationFrame(frame);
