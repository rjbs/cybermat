// The browser side: sends button states to the server and draws what it
// sends back.  The series around the games (title, round cards, the HUD,
// results) is drawn here; each game's own view is drawn by its module in
// games/, which exports draw(ctx, view, frame).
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
import { drawWall } from './wall.js';
import {
  W, H, HUD, AREA, PLAYER, INK, MUTE, DIM, ACCENT, BG,
  backdrop, scanlines, text, box, solid, stroke, explosion,
} from './style.js';

const BUTTONS = { up: 1, down: 2, left: 4, right: 8, a: 16, b: 32 };
const KEYMAP = {
  ArrowUp: 'up', KeyW: 'up', ArrowDown: 'down', KeyS: 'down',
  ArrowLeft: 'left', KeyA: 'left', ArrowRight: 'right', KeyD: 'right',
  Space: 'a', Enter: 'a', KeyZ: 'a',
  KeyX: 'b', ShiftLeft: 'b', ShiftRight: 'b',
};
const TITLE = 'Cyber Laundromat';
// AFTERMATH is how long, in ms, a round's end plays out before its result
// card appears.
const AFTERMATH = 1600;
// ATTRACT_IDLE is how long, in ms, the title may sit untouched before an
// attract-mode demo begins.
const ATTRACT_IDLE = 20000;
// RECENT is how long, in ms, an event is kept for renderers and effects.
const RECENT = 1600;

const $ = id => document.getElementById(id);
const canvas = $('board');
const ctx = canvas.getContext('2d');

const view = {
  status: 'Connecting…', notice: '',
  hello: null, me: 0, names: ['YOU', 'CPU'],
  state: null,
  endedAt: null, // when the round in its result phase ended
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

function send(msg) {
  if (ws?.readyState === WebSocket.OPEN) ws.send(JSON.stringify(msg));
}

function showInvite(code) {
  $('invite').hidden = !code;
  $('copy-link').textContent = 'Copy';
  if (code) $('invite-link').value = `${location.origin}/?room=${code}`;
}

function setRoomInURL(code) {
  const url = new URL(location.href);
  if (code) url.searchParams.set('room', code);
  else url.searchParams.delete('room');
  history.replaceState(null, '', url);
}

const handlers = {
  hello(m) {
    view.hello = m;
    view.me = m.player;
    view.names = m.player === 0 ? ['YOU', m.opponent] : [m.opponent, 'YOU'];
    view.notice = mode.cpu ? view.notice : '';
    view.status = m.vsCPU ? 'Space to start' : 'Opponent here — Space to start';
    showInvite(null);

    const only = $('only');
    const chosen = only.value;
    only.replaceChildren(new Option('Random machines', ''));
    for (const g of playable(m)) only.add(new Option(`Only ${g.name}`, g.key));
    only.value = chosen;
    for (const id of ['skill', 'only']) $(id).disabled = !m.host;
    $('settings-note').hidden = m.host;
    $('skill-label').hidden = !m.vsCPU;

    for (const g of m.games) {
      import(`./games/${g.key}.js`).then(mod => { renderers[g.key] = mod; });
    }
  },
  room(m) {
    view.status = 'Waiting for your opponent…';
    view.notice = 'Send them the link below.';
    showInvite(m.code);
  },
  state(m) {
    if (m.phase !== view.state?.phase || m.demo !== view.state?.demo) view.idleSince = performance.now();
    if (m.phase === 'play' && view.state?.phase !== 'play' && !m.demo) sound.roundStart();
    if (m.phase === 'result' && view.state?.phase !== 'result') view.endedAt = performance.now();
    if (m.phase !== 'result') view.endedAt = null;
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
    Object.assign(view, { state: null, hello: null });
    showInvite(null);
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
    }
    view.status = 'Reconnecting…';
    setTimeout(connect, 1000);
  };
}

function switchTo(newMode) {
  mode = newMode;
  setRoomInURL(null);
  view.notice = '';
  view.status = 'Connecting…';
  switching = true;
  ws.close();
}

connect();
setInterval(() => net.ping(send), 1000);

$('play-cpu').addEventListener('click', e => { e.currentTarget.blur(); switchTo({ cpu: true }); });
$('play-friend').addEventListener('click', e => { e.currentTarget.blur(); switchTo({ host: true }); });
$('copy-link').addEventListener('click', async () => {
  try {
    await navigator.clipboard.writeText($('invite-link').value);
    $('copy-link').textContent = 'Copied';
  } catch {
    $('invite-link').select();
  }
});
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
$('full-screen').addEventListener('click', e => { e.currentTarget.blur(); toggleFullScreen(); });

for (const sel of document.querySelectorAll('select')) {
  sel.addEventListener('change', () => sel.blur());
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
  // Any key but those above ends a demo and goes back to the title, and
  // does nothing else, so the key that stops it doesn't also start a
  // series.
  if (view.state?.demo) {
    e.preventDefault();
    sound.unlock();
    if (!e.repeat) send({ type: 'lobby' });
    return;
  }
  const k = KEYMAP[e.code];
  if (!k) return;
  e.preventDefault();
  sound.unlock();
  if (e.repeat) return;
  setHeld(held | BUTTONS[k]);
  const phase = view.state?.phase;
  if (k === 'a' && view.hello && (phase === 'lobby' || phase === 'over')) {
    view.notice = '';
    send({ type: 'start', skill: +$('skill').value, games: $('only').value ? [$('only').value] : [] });
  }
});
addEventListener('keyup', e => {
  const k = KEYMAP[e.code];
  if (k) setHeld(held & ~BUTTONS[k]);
});
addEventListener('blur', () => setHeld(0));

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

// idleCheck asks for an attract-mode demo once the title, or the end of a
// series, has sat untouched for ATTRACT_IDLE ms.  Only against the CPU: a
// friend may be about to press start.
function idleCheck() {
  const phase = view.state?.phase;
  if (!mode.cpu || !view.hello || view.state?.demo || (phase !== 'lobby' && phase !== 'over')) return;
  if (performance.now() - view.idleSince < ATTRACT_IDLE) return;
  view.idleSince = performance.now();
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
// are only for demos, and aren't offered or listed.  They're in order
// of name, as they're listed.
function playable(hello) {
  return hello.games.filter(g => hello.playable.includes(g.key))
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

  if (st.phase === 'play' || st.phase === 'pick') {
    // A game may supply its own clock, [elapsed, total], for a timer that
    // isn't simply the round's limit.
    const [done, total] = st.view?.clock ?? [st.tick, st.limit];
    const frac = Math.max(0, 1 - done / total);
    ctx.fillStyle = DIM;
    ctx.fillRect(W / 2 - 160, 38, 320, 4);
    ctx.fillStyle = frac < 0.2 ? ACCENT : INK;
    ctx.fillRect(W / 2 - 160, 38, 320 * frac, 4);
  }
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
function drawOver(st) {
  const w = st.winner, cy = HUD + AREA.h / 2;
  const [who, wins] = does(w, 'WIN');
  const how = st.line ? ['THREE', 'IN A ROW'] : [`${Math.max(...st.wins)} MACHINES`, `TO ${Math.min(...st.wins)}`];
  const big = { size: 30, weight: 700, color: PLAYER[w], blur: 10, spacing: 3 };
  text(ctx, who, 112, cy - 40, big);
  text(ctx, wins, 112, cy, big);
  text(ctx, 'THE WALL', 112, cy + 40, big);
  text(ctx, how[0], W - 112, cy - 30, { size: 20, weight: 700, color: INK, spacing: 3 });
  text(ctx, how[1], W - 112, cy, { size: 20, weight: 700, color: INK, spacing: 3 });
  text(ctx, 'Space for a rematch', W - 112, cy + 44, { size: 14, color: MUTE });
}

function drawTitle() {
  const cy = HUD + AREA.h / 2;
  text(ctx, TITLE.toUpperCase(), W / 2, cy - 110, { size: 56, weight: 700, color: PLAYER[0], blur: 14, spacing: 10 });
  text(ctx, 'Nine machines.  Win a game to claim its machine.  Three in a row takes the wall.',
    W / 2, cy - 50, { size: 17, color: MUTE });
  const games = view.hello ? playable(view.hello) : [];
  games.forEach((g, i) => {
    const col = i % 3, row = Math.floor(i / 3);
    text(ctx, g.name.toUpperCase(), W / 2 + (col - 1) * 220, cy + 4 + row * 28, { size: 14, color: INK, spacing: 3 });
  });
  const y = cy + 40 + Math.ceil(games.length / 3) * 28;
  text(ctx, view.status, W / 2, y, { size: 20, weight: 700, color: PLAYER[1], blur: 6 });
  if (view.notice) text(ctx, view.notice, W / 2, y + 34, { size: 16, color: ACCENT });
}

function frame() {
  const scale = canvas.width / W;
  ctx.setTransform(scale, 0, 0, scale, 0, 0);
  backdrop(ctx, W, H);
  const st = view.state;
  if (!st || st.phase === 'lobby') {
    drawTitle();
  } else {
    const live = st.phase === 'play';
    // For a moment after a round ends, the game stays bright, and its
    // renderer is told how long it's been, so a winning blow can play
    // out before the result card covers it.
    const after = view.endedAt === null ? null : performance.now() - view.endedAt;
    const settling = after !== null && after < AFTERMATH;
    if (st.wall && (st.phase === 'pick' || st.phase === 'over')) {
      drawWall(ctx, st, renderers, performance.now());
    } else {
      drawGame(st, !live && !settling, after);
    }
    drawHud(st);
    if (st.phase === 'intro') drawIntro(st);
    if (st.phase === 'result' && !settling) drawResult(st);
    if (st.phase === 'over') drawOver(st);
    if (view.notice && !live && !st.demo) text(ctx, view.notice, W / 2, H - 24, { size: 16, color: ACCENT });
  }
  if (view.net) net.draw(ctx, !!st?.demo);
  idleCheck();
  scanlines(ctx, W, H);
  requestAnimationFrame(frame);
}
requestAnimationFrame(frame);
