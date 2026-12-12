// The browser side: sends intents to the server, draws what it sends back.
//
// The one thing the client predicts is its own cursor.  Each keypress moves
// it one row at once and tells the server where it's headed; the server
// follows at its speed limit, so a burst of quick taps may leave it briefly
// behind.  A shot is sent with the row it's meant for, so it lands where
// the player saw the cursor even if the server's cursor is still catching
// up.

import { makeRenderer } from './render.js';
import * as sound from './sound.js';

const KEYMAP = {
  ArrowUp: 'up', KeyW: 'up', ArrowDown: 'down', KeyS: 'down',
  ArrowLeft: 'left', KeyA: 'left', ArrowRight: 'right', KeyD: 'right',
  Space: 'fire', Enter: 'fire',
  KeyM: 'mute',
};

const $ = id => document.getElementById(id);
const render = makeRenderer($('board'));

const view = {
  status: 'Connecting…', notice: '',
  rules: null, rows: 12, stages: 4,
  me: 0, opponent: 'CPU',
  layouts: null, state: null,
  mySide: null, myCursor: 0,
};
let ws = null;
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
    view.hasLed = false;
    view.mySide = null;
    doneAt = null;
  },
  state(m) {
    if (m.phase === 'play' && view.state?.phase !== 'play') sound.roundStart();
    view.state = m;
    const side = m.sideOf[view.me];
    if (side !== view.mySide) {
      view.mySide = side;
      view.myCursor = m.sides[side].cursor;
    }
    if (m.phase === 'done' && doneAt === null) doneAt = performance.now();
    if (m.phase === 'play' && !view.hasLed) {
      const mine = m.cells.filter(c => c === 0).length;
      view.hasLed = mine * 2 !== m.cells.length;
    }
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
  if (k === 'mute') {
    if (!sound.toggleMute()) sound.blip();
    return;
  }
  if (k === 'fire') {
    const settled = doneAt !== null && performance.now() - doneAt > 600;
    if (!st) {
      if (view.rules) newRound();
    } else if (st.phase === 'done' && settled && st.result.winnerPlayer >= 0) newRound();
    else if (st.phase === 'choose') send({ type: 'start' });
    else if (st.phase === 'play') send({ type: 'fire', row: view.myCursor });
  }
  if (k === 'up' || k === 'down') moveCursor(k === 'up' ? -1 : 1);
  if (st?.phase === 'choose' && (k === 'left' || k === 'right')) {
    send({ type: 'side', side: k === 'left' ? 0 : 1 });
  }
}

addEventListener('keydown', e => {
  const k = KEYMAP[e.code];
  if (!k || e.target instanceof HTMLInputElement) return;
  e.preventDefault();
  sound.unlock();
  if (!e.repeat) press(k);
});
for (const sel of document.querySelectorAll('select')) {
  sel.addEventListener('change', () => sel.blur());
}

function moveCursor(dir) {
  const st = view.state;
  if (!st || st.phase === 'done' || view.mySide === null) return;
  const row = (view.myCursor + dir + view.rows) % view.rows;
  view.myCursor = row;
  send({ type: 'move', row });
}

function frame() {
  render(view);
  requestAnimationFrame(frame);
}
requestAnimationFrame(frame);
