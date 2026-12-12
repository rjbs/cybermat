// The browser side: sends intents to the server, draws what it sends back.
//
// The one thing the client predicts is its own cursor.  It moves locally at
// the same speed limit the server enforces and tells the server where it's
// headed; the server follows at that speed, so the two stay in step, and a
// shot is sent with the row it's meant for, so it lands where the player
// saw the cursor even if the server's cursor is still catching up.

import { makeRenderer } from './render.js';

const KEYMAP = {
  ArrowUp: 'up', KeyW: 'up', ArrowDown: 'down', KeyS: 'down',
  ArrowLeft: 'left', KeyA: 'left', ArrowRight: 'right', KeyD: 'right',
  Space: 'fire', Enter: 'fire',
};

const $ = id => document.getElementById(id);
const render = makeRenderer($('board'));
const held = new Set();

const view = {
  status: 'Connecting…', notice: '',
  rules: null, rows: 12, stages: 4,
  me: 0, opponent: 'CPU',
  layouts: null, state: null,
  mySide: null, myCursor: 0,
};
let ws = null;
let nextMoveAt = 0;
let doneAt = null;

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
    Object.assign(view, {
      rules: m.rules, rows: m.rules.rows, stages: m.rules.stages,
      me: m.player, opponent: m.opponent,
      notice: mode.cpu ? view.notice : '',
      status: m.opponent === 'CPU' ? 'Space to begin' : 'Opponent here — Space to begin',
    });
    showInvite(null);
    for (const id of ['wiring', 'skill', 'your-shots', 'cpu-shots']) $(id).disabled = !m.host;
    $('settings-note').hidden = m.host;
    $('skill-label').hidden = m.opponent !== 'CPU';
  },
  room(m) {
    view.status = 'Waiting for your opponent…';
    view.notice = 'Send them the link below.';
    showInvite(m.code);
  },
  round(m) {
    view.layouts = m.layouts;
    view.mySide = null;
    doneAt = null;
  },
  state(m) {
    view.state = m;
    const side = m.sideOf[view.me];
    if (side !== view.mySide) {
      view.mySide = side;
      view.myCursor = m.sides[side].cursor;
    }
    if (m.phase === 'done' && doneAt === null) doneAt = performance.now();
  },
  left(m) { view.notice = m.text; },
  error(m) { view.notice = m.text; },
};

function connect() {
  const q = mode.room ? `?room=${encodeURIComponent(mode.room)}` : mode.host ? '?host' : '';
  ws = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/ws${q}`);
  ws.onmessage = e => {
    const m = JSON.parse(e.data);
    handlers[m.type]?.(m);
  };
  ws.onclose = () => {
    Object.assign(view, { state: null, layouts: null });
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

function newRound() {
  view.notice = '';
  send({
    type: 'newRound', skill: $('skill').value, wiring: $('wiring').value,
    shots: [+$('your-shots').value, +$('cpu-shots').value],
  });
}

function press(k) {
  const st = view.state;
  if (k === 'fire') {
    const settled = doneAt !== null && performance.now() - doneAt > 600;
    if (!st) {
      if (view.rules) newRound();
    } else if (st.phase === 'done' && settled && st.result.winnerPlayer >= 0) newRound();
    else if (st.phase === 'choose') send({ type: 'start' });
    else if (st.phase === 'play') send({ type: 'fire', row: view.myCursor });
  }
  if (st?.phase === 'choose' && (k === 'left' || k === 'right')) {
    send({ type: 'side', side: k === 'left' ? 0 : 1 });
  }
}

addEventListener('keydown', e => {
  const k = KEYMAP[e.code];
  if (!k || e.target instanceof HTMLInputElement) return;
  e.preventDefault();
  if (!e.repeat) press(k);
  held.add(k);
});
addEventListener('keyup', e => { const k = KEYMAP[e.code]; if (k) held.delete(k); });
addEventListener('blur', () => held.clear());
for (const sel of document.querySelectorAll('select')) {
  sel.addEventListener('change', () => sel.blur());
}

function moveCursor(now) {
  const st = view.state;
  if (!st || st.phase === 'done' || view.mySide === null) return;
  const dir = held.has('up') ? -1 : held.has('down') ? 1 : 0;
  if (!dir || now < nextMoveAt) return;
  const row = Math.max(0, Math.min(view.rows - 1, view.myCursor + dir));
  if (row === view.myCursor) return;
  view.myCursor = row;
  nextMoveAt = now + view.rules.moveTicks * 1000 / view.rules.tickHz;
  send({ type: 'move', row });
}

function frame(now) {
  moveCursor(now);
  render(view);
  requestAnimationFrame(frame);
}
requestAnimationFrame(frame);
