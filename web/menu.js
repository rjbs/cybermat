// menu.js runs the screens before a series: the top menu, choosing an
// opponent, inviting a friend, and choosing the games.  They run wholly in
// the browser, so moving around them never waits on the network; the
// server hears only the outcome, as a start.
//
// Every screen takes the same keys: the arrows move, OK (Z, or Enter for
// Start) chooses, and back (X) goes back a screen.  A choice made sounds a
// tick, and one that can't be made, like an empty game select's START, a
// buzz.  On the game select, a tap
// of OK toggles a game, and holding it chooses that game alone.
//
// On the top menu, or in attract mode, the old code (up, up, down, down,
// left, right, left, right, B, A) opens the system menu, for the staff.
//
// What the menus need of the client, they get from ctl:
//   games()       the games a series may use, in order of name
//   renderers     each game's renderer, by key, for its icon
//   connection()  'cpu', 'host' or 'guest': how we're connected now
//   ready()       whether the server has said hello
//   friendHere()  whether a friend has joined us
//   link()        the invite link for our room, once it has one
//   status()      what to say about the connection, if anything
//   notice()      a message to show, if any
//   toCPU()       connect to play the CPU, if we aren't already
//   toHost()      open a room for a friend, if we haven't already
//   start(opts)   start a series with { skill, games }
//   attract()     ask for an attract-mode demo
//   copy(text)    put text on the clipboard
//   preview(key)  a game's preview image, once it has loaded
//   sounds()      every sound, for the sound board: { key, label, note }
//   play(key)     play one of them
//   muted()       whether sound is off
import { W, H, HUD, AREA, PLAYER, INK, MUTE, DIM, ACCENT, BG, FONT, box, circle, stroke, text } from './style.js';

// HOLD is how long, in ms, OK must be held on a game to choose it alone.
export const HOLD = 750;

const TITLE = 'CYBER LAUNDROMAT';
const TURN = 9000; // ms per turn of an icon

const MODES = [
  { key: 'classic', label: 'CLASSIC', note: 'Every game on the wall · three in a row takes it' },
  { key: 'spin', label: 'SPIN CYCLE', note: 'The timer is running · keep the machines running too!' },
  { key: 'delicate', label: 'DELICATE CYCLE', note: 'Just play some games, as long as you like' },
  { key: 'custom', label: 'CUSTOM', note: 'Choose the cycle, and which games are in it' },
];
// CYCLES are what CUSTOM chooses among, and SOLO the ones played alone.
const CYCLES = MODES.filter(x => x.key !== 'custom');
const SOLO = ['spin', 'delicate'];
// CODE is the way into the system menu, and SYSTEM what's on it.
const CODE = ['up', 'up', 'down', 'down', 'left', 'right', 'left', 'right', 'b', 'a'];
const SYSTEM = [
  { key: 'sounds', label: 'SOUND BOARD', note: 'Hear every sound effect' },
];
const OPPONENTS = [
  { skill: 0, label: 'CPU · EASY', note: 'Takes it gently' },
  { skill: 1, label: 'CPU · NORMAL', note: 'A fair fight' },
  { skill: 2, label: 'CPU · HARD', note: 'Plays to win' },
  { human: true, label: 'HUMAN', note: 'Invite a friend with a link' },
];

export function createMenu(ctl) {
  const m = {
    // screen is one of attract (waiting for a key, behind any demo), top,
    // opponent, invite or games.  A guest sees only their own screen.
    screen: 'attract',
    stack: [], // the screens to go back to
    mode: 'classic', // classic, spin or delicate
    custom: false, // whether the games are to be chosen
    skill: 1,
    focus: { top: 0, cycle: 0, opponent: 1, invite: 0, games: 0, system: 0, sounds: 0 },
    typed: [], // the last keys pressed on the top menu or in attract mode
    picked: null, // the chosen games' keys, once the games are known
    // holding is set while OK is held on a game: since when, on which
    // game, and whether it has already chosen that game alone.
    holding: null,
    copied: -Infinity, // when the link was last copied
    shown: null, // the game the game select last had focused, for its preview
    greeted: false, // whether the invite screen has seen our friend arrive
  };

  function go(screen) {
    m.stack.push(m.screen);
    m.screen = screen;
  }

  function back() {
    m.screen = m.stack.pop() ?? 'top';
  }

  // reset goes straight to screen, forgetting the way back.
  function reset(screen) {
    m.stack = [];
    m.screen = screen;
    m.holding = null;
  }

  // picked is the chosen games, all of them at first, less any no longer
  // offered.
  function picked() {
    const keys = ctl.games().map(g => g.key);
    if (!m.picked) m.picked = new Set(keys);
    for (const k of m.picked) if (!keys.includes(k)) m.picked.delete(k);
    return m.picked;
  }

  // onward leaves the opponent screens: classic starts at once, and
  // custom goes on to choose its games.
  function onward() {
    if (!m.custom) ctl.start({ skill: m.skill, games: [] });
    else go('games');
  }

  // begin begins the given mode, from the top menu or custom's choice of
  // cycle: a solo cycle needs no opponent, and starts at once unless its
  // games are to be chosen.
  function begin(mode, custom) {
    m.mode = mode;
    m.custom = custom;
    if (!SOLO.includes(mode)) return go('opponent');
    ctl.toCPU();
    if (custom) go('games');
    else ctl.start({ mode });
  }

  // offered is the games the game select offers: for a solo cycle, only
  // those with a solo round.
  function offered() {
    const games = ctl.games();
    return SOLO.includes(m.mode) ? games.filter(g => g.solo) : games;
  }

  // secret notes key a toward the code, where it counts, and says whether
  // it was taken for the code rather than its usual meaning.  Once the
  // arrows are in, B would go back and A choose CLASSIC, so those are
  // kept for the code instead.
  function secret(a) {
    if (!['top', 'attract'].includes(m.screen) || ctl.connection() === 'guest') {
      m.typed = [];
      return false;
    }
    m.typed = [...m.typed, a].slice(-CODE.length);
    if (a === 'b' && endsWith(m.typed, CODE.slice(0, -1))) return true;
    if (a === 'a' && endsWith(m.typed, CODE)) {
      m.typed = [];
      reset('top');
      m.focus.system = 0;
      ok();
      go('system');
      return true;
    }
    return false;
  }

  // ok sounds a choice made, and nope one that can't be.
  const ok = () => ctl.play('select');
  const nope = () => ctl.play('denied');

  // cycle moves a focus index by d through n items, wrapping.
  function cycle(i, d, n) {
    return (i + d + n) % n;
  }

  const screens = {
    attract: { key() { reset('top'); } },

    top: {
      key(a) {
        if (a === 'up' || a === 'down') m.focus.top = cycle(m.focus.top, a === 'up' ? -1 : 1, MODES.length);
        if (a === 'a' && modes()[m.focus.top].off) nope();
        if (a === 'a' && !modes()[m.focus.top].off) {
          ok();
          const key = MODES[m.focus.top].key;
          if (key === 'custom') go('cycle');
          else begin(key, false);
        }
        if (a === 'b' && ctl.connection() === 'cpu') {
          reset('attract');
          ctl.attract();
        }
      },
      draw(ctx, t) {
        const cy = HUD + (H - HUD) / 2;
        text(ctx, TITLE, W / 2, cy - 170, { size: 56, weight: 700, color: PLAYER[0], blur: 14, spacing: 10 });
        text(ctx, 'Open all hours.  Play a friend or the staff on the wall, or take a cycle alone.',
          W / 2, cy - 112, { size: 17, color: MUTE });
        list(ctx, modes(), m.focus.top, cy - 50, t);
        hint(ctx, ctl.connection() === 'cpu' ? '↑ ↓ move · Z choose · X back' : '↑ ↓ move · Z choose');
      },
    },

    cycle: {
      key(a) {
        const items = cycles();
        if (a === 'up' || a === 'down') m.focus.cycle = cycle(m.focus.cycle, a === 'up' ? -1 : 1, items.length);
        if (a === 'a' && items[m.focus.cycle].off) nope();
        if (a === 'a' && !items[m.focus.cycle].off) {
          ok();
          begin(items[m.focus.cycle].key, true);
        }
        if (a === 'b') back();
      },
      draw(ctx, t) {
        heading(ctx, 'CHOOSE THE CYCLE', 'CUSTOM');
        list(ctx, cycles(), m.focus.cycle, 200, t);
        hint(ctx, '↑ ↓ move · Z choose · X back');
      },
    },

    opponent: {
      key(a) {
        if (a === 'up' || a === 'down') m.focus.opponent = cycle(m.focus.opponent, a === 'up' ? -1 : 1, OPPONENTS.length);
        if (a === 'b') back();
        if (a !== 'a') return;
        ok();
        const o = OPPONENTS[m.focus.opponent];
        if (o.human) {
          ctl.toHost();
          m.focus.invite = 0;
          m.greeted = false;
          go('invite');
        } else {
          m.skill = o.skill;
          ctl.toCPU();
          onward();
        }
      },
      draw(ctx, t) {
        heading(ctx, 'CHOOSE AN OPPONENT', modeLabel());
        list(ctx, OPPONENTS, m.focus.opponent, 200, t);
        hint(ctx, '↑ ↓ move · Z choose · X back');
      },
    },

    invite: {
      items() {
        const copied = performance.now() - m.copied < 1500;
        return [
          { label: copied ? 'COPIED' : 'COPY LINK', note: 'Put the invite link on your clipboard', off: !ctl.link() },
          { label: 'NEXT', note: ctl.friendHere() ? 'Your opponent is here' : 'Once your opponent is here', off: !ctl.friendHere() },
        ];
      },
      key(a) {
        if (a === 'up' || a === 'down') m.focus.invite = cycle(m.focus.invite, 1, 2);
        if (a === 'b') {
          ctl.toCPU();
          back();
        }
        if (a !== 'a') return;
        if (this.items()[m.focus.invite].off) return nope();
        ok();
        if (m.focus.invite === 0 && ctl.link()) {
          ctl.copy(ctl.link());
          m.copied = performance.now();
        }
        if (m.focus.invite === 1 && ctl.friendHere()) onward();
      },
      draw(ctx, t) {
        // When our friend arrives, the focus moves on to NEXT for them.
        if (ctl.friendHere() && !m.greeted) {
          m.greeted = true;
          m.focus.invite = 1;
        }
        heading(ctx, 'INVITE A FRIEND', modeLabel());
        const link = ctl.link();
        if (ctl.friendHere()) {
          text(ctx, 'YOUR OPPONENT IS HERE', W / 2, 220, { size: 26, weight: 700, color: PLAYER[1], blur: 10, spacing: 4 });
        } else {
          text(ctx, link ? 'Send your friend this link:' : 'Opening a room…', W / 2, 180, { size: 16, color: MUTE });
          if (link) {
            box(ctx, W / 2 - 330, 200, 660, 50, DIM, { width: 1.5, blur: 0 });
            text(ctx, link, W / 2, 226, { size: 22, weight: 700, color: ACCENT, blur: 6, spacing: 1 });
          }
          if (Math.floor(t / 600) % 2 === 0) {
            text(ctx, 'WAITING FOR YOUR OPPONENT', W / 2, 284, { size: 15, color: MUTE, spacing: 3 });
          }
        }
        list(ctx, this.items(), m.focus.invite, 350, t);
        hint(ctx, '↑ ↓ move · Z choose · X back');
      },
    },

    games: {
      key(a, down, t) {
        const items = gameItems(offered());
        const f = Math.min(m.focus.games, items.length - 1);
        const it = items[f];
        if (!down) {
          if (a === 'a' && m.holding && !m.holding.alone) toggle(m.holding.key);
          if (a === 'a') m.holding = null;
          return;
        }
        if (['up', 'down', 'left', 'right'].includes(a)) {
          m.holding = null;
          m.focus.games = items.indexOf(step(items, it, a));
        }
        if (a === 'b') {
          m.holding = null;
          back();
        }
        if (a !== 'a') return;
        const chosen = picked();
        if (it.kind === 'game') m.holding = { at: t, key: it.key, alone: false };
        if (it.kind === 'all') for (const g of offered()) chosen.add(g.key);
        if (it.kind === 'none') chosen.clear();
        const games = offered().map(g => g.key).filter(k => chosen.has(k));
        if (it.kind === 'start' && games.length === 0) return nope();
        ok();
        if (it.kind === 'start') {
          ctl.start(SOLO.includes(m.mode) ? { mode: m.mode, games } : { skill: m.skill, games });
        }
      },
      draw(ctx, t) {
        const games = offered();
        const items = gameItems(games);
        const chosen = picked();
        const count = games.filter(g => chosen.has(g.key)).length;
        const f = Math.min(m.focus.games, items.length - 1);
        if (m.holding && !m.holding.alone && t - m.holding.at >= HOLD) {
          m.holding.alone = true;
          chosen.clear();
          chosen.add(m.holding.key);
          ok();
        }
        heading(ctx, 'CHOOSE THE GAMES', null, 84);
        text(ctx, modeLabel(), 30, 84, { align: 'left', size: 14, color: MUTE, spacing: 2 });
        text(ctx, `${count} OF ${games.length}`, W - 30, 84, { align: 'right', size: 14, color: MUTE, spacing: 2 });
        items.forEach((it, i) => {
          const focused = i === f;
          if (it.kind === 'game') {
            const hold = focused && m.holding?.key === it.key ? m.holding : null;
            gameCell(ctx, it, chosen.has(it.key), focused, i, t, ctl.renderers[it.key], hold);
          } else {
            const off = it.kind === 'start' && count === 0;
            button(ctx, it, focused, off, t);
          }
        });
        if (items[f]?.kind === 'game') m.shown = items[f].key;
        const g = games.find(g => g.key === m.shown) ?? games[0];
        if (g) panel(ctx, g, chosen.has(g.key), ctl.preview(g.key));
        hint(ctx, 'ARROWS move · Z toggle · HOLD Z for this game alone · X back');
      },
    },

    system: {
      key(a) {
        if (a === 'up' || a === 'down') m.focus.system = cycle(m.focus.system, a === 'up' ? -1 : 1, SYSTEM.length);
        if (a === 'a') {
          ok();
          go(SYSTEM[m.focus.system].key);
        }
        if (a === 'b') back();
      },
      draw(ctx, t) {
        heading(ctx, 'SYSTEM', 'STAFF ONLY');
        list(ctx, SYSTEM, m.focus.system, 200, t);
        hint(ctx, '↑ ↓ move · Z choose · X back');
      },
    },

    sounds: {
      key(a) {
        // Two columns: left and right swap between them, and up and down
        // go by rows, wrapping.  The last row may have only one.
        const n = ctl.sounds().length, rows = Math.ceil(n / 2);
        const f = m.focus.sounds, col = f % 2, row = Math.floor(f / 2);
        if (a === 'left' || a === 'right') m.focus.sounds = Math.min(n - 1, row * 2 + 1 - col);
        if (a === 'up' || a === 'down') m.focus.sounds = Math.min(n - 1, cycle(row, a === 'up' ? -1 : 1, rows) * 2 + col);
        if (a === 'a') ctl.play(ctl.sounds()[f].key);
        if (a === 'b') back();
      },
      draw(ctx, t) {
        heading(ctx, 'SOUND BOARD', ctl.muted() ? 'SOUND IS OFF · M TURNS IT ON' : null);
        grid(ctx, ctl.sounds(), m.focus.sounds, 2, 168, t);
        hint(ctx, 'ARROWS move · Z play · X back');
      },
    },

    guest: {
      key() {},
      draw(ctx) {
        heading(ctx, "YOU'VE JOINED A FRIEND", null);
        text(ctx, 'The host is choosing what to play.', W / 2, 260, { size: 18, color: MUTE });
        text(ctx, 'WAITING FOR THE HOST', W / 2, 310, { size: 20, weight: 700, color: PLAYER[1], blur: 6, spacing: 3 });
      },
    },
  };
  screens.attract.draw = (ctx, t) => {
    const cy = HUD + (H - HUD) / 2;
    text(ctx, TITLE, W / 2, cy - 40, { size: 56, weight: 700, color: PLAYER[0], blur: 14, spacing: 10 });
    if (Math.floor(t / 600) % 2 === 0) {
      text(ctx, 'INSERT COIN', W / 2, cy + 40, { size: 22, weight: 700, color: ACCENT, blur: 8, spacing: 4 });
    }
  };

  // modes is the top menu's items, and cycles custom's, with the solo
  // cycles off if no game has a solo round.
  function modes() {
    return withSolo(MODES);
  }
  function cycles() {
    return withSolo(CYCLES);
  }
  function withSolo(items) {
    const solo = ctl.games().some(g => g.solo);
    return items.map(x => SOLO.includes(x.key) && !solo ? { ...x, off: true } : x);
  }

  function toggle(key) {
    const chosen = picked();
    if (chosen.has(key)) chosen.delete(key);
    else chosen.add(key);
  }

  function modeLabel() {
    return MODES.find(x => x.key === m.mode).label;
  }

  // current is the screen to show: a guest's own, whatever else is set.
  function current() {
    return ctl.connection() === 'guest' ? screens.guest : screens[m.screen];
  }

  // gameItems lays out the game select.  The left half has a row with
  // select all and clear all, and the games' icons in rows beneath; the
  // right half has the focused game's panel and, beneath it, start.  Each
  // item has its centre and row, for drawing and for moving between rows.
  function gameItems(games) {
    const cols = Math.max(5, Math.ceil(games.length / 5));
    const cw = Math.min(96, 460 / cols);
    const items = [
      { kind: 'all', label: 'SELECT ALL', x: GRID_X - 90, y: 128, row: 0 },
      { kind: 'none', label: 'CLEAR ALL', x: GRID_X + 90, y: 128, row: 0 },
    ];
    const rows = Math.ceil(games.length / cols);
    games.forEach((g, i) => {
      const r = Math.floor(i / cols), c = i % cols;
      items.push({ kind: 'game', key: g.key, name: g.name, x: GRID_X + (c - (cols - 1) / 2) * cw, y: 188 + r * 86, row: r + 1 });
    });
    items.push({ kind: 'start', label: 'START', x: PANEL.x + PANEL.w / 2, y: 578, row: rows + 1 });
    return items;
  }

  return {
    get screen() { return m.screen; },
    reset,
    // key takes an action (up, down, left, right, a or b), whether its key
    // went down or up, and the time, in ms.  Only the game select cares
    // about a key coming up.
    key(a, down, t) {
      if (down && secret(a)) return;
      const s = current();
      if (s === screens.games) s.key(a, down, t);
      else if (down) s.key(a);
    },
    // remember counts a key toward the code without its doing anything,
    // as for the key that ends a demo.
    remember(a) { secret(a); },
    // cancel forgets any hold in progress, as when the page loses focus.
    cancel() { m.holding = null; },
    draw(ctx, t) {
      ctx.fillStyle = BG;
      ctx.fillRect(0, 0, W, HUD);
      stroke(ctx, [[0, HUD - 0.5], [W, HUD - 0.5]], DIM, { width: 1, blur: 0 });
      if (!['attract', 'top'].includes(m.screen) || ctl.connection() === 'guest') {
        text(ctx, TITLE, 32, HUD / 2, { align: 'left', size: 18, weight: 700, color: PLAYER[0], blur: 8, spacing: 6 });
      }
      current().draw(ctx, t);
      const note = ctl.status() || ctl.notice();
      if (note) text(ctx, note, W - 32, HUD / 2, { align: 'right', size: 15, color: ACCENT });
    },
  };
}

// GRID_X is the middle of the game select's grid, and PANEL where the
// focused game's preview goes, in the board's proportions.
const GRID_X = 250;
const PANEL = { x: 510, y: 112, w: 420, h: Math.round(420 * AREA.h / AREA.w) };

// panel shows a game on the game select: its preview, dimmed if it's left
// off the wall, and beneath it its name, its goal and its controls.
function panel(ctx, g, on, img) {
  const { x, y, w, h } = PANEL, cx = x + w / 2;
  ctx.fillStyle = BG;
  ctx.fillRect(x, y, w, h);
  if (img) {
    ctx.save();
    if (!on) ctx.globalAlpha = 0.3;
    ctx.drawImage(img, x, y, w, h);
    ctx.restore();
  }
  box(ctx, x, y, w, h, on ? MUTE : DIM, { width: 1.5, blur: 0 });
  if (!on) text(ctx, 'LEFT OFF THE WALL', cx, y + h / 2, { size: 18, weight: 700, color: MUTE, spacing: 4 });
  text(ctx, g.name.toUpperCase(), cx, y + h + 30, { size: 22, weight: 700, color: on ? INK : MUTE, spacing: 5 });
  text(ctx, g.goal.toUpperCase(), cx, y + h + 64, { size: 24, weight: 700, color: ACCENT, blur: on ? 8 : 0, spacing: 3 });
  wrap(ctx, g.controls, w, 13).forEach((line, i) => {
    text(ctx, line, cx, y + h + 98 + i * 19, { size: 13, color: MUTE });
  });
}

// wrap breaks str into lines no wider than w, set at size.
function wrap(ctx, str, w, size) {
  ctx.save();
  ctx.font = `600 ${size}px ${FONT}`;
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

// endsWith is whether list ends with the items of tail.
function endsWith(list, tail) {
  return list.length >= tail.length && list.slice(-tail.length).join() === tail.join();
}

// grid draws items as boxes in cols columns, from y down, each a label
// over a note, with the focused one bracketed.
function grid(ctx, items, focus, cols, y, t) {
  const w = 380, h = 50, gapX = 24, gapY = 62;
  const x0 = W / 2 - (cols * w + (cols - 1) * gapX) / 2;
  items.forEach((it, i) => {
    const x = x0 + (i % cols) * (w + gapX), top = y + Math.floor(i / cols) * gapY;
    const focused = i === focus;
    box(ctx, x, top, w, h, focused ? PLAYER[0] : DIM, { width: focused ? 2 : 1.5, blur: focused ? 10 : 0 });
    text(ctx, it.label, x + w / 2, top + 18, { size: 17, weight: 700, color: focused ? PLAYER[0] : INK, blur: focused ? 6 : 0, spacing: 3 });
    text(ctx, it.note, x + w / 2, top + 37, { size: 12, color: MUTE });
    if (focused) brackets(ctx, x, top, w, h, PLAYER[0], t);
  });
}

// step is the item a move in direction a takes the focus to from it:
// along its row, or to the row above or below, at the item nearest
// across.  Both wrap around.
function step(items, it, a) {
  const rows = Math.max(...items.map(i => i.row)) + 1;
  if (a === 'left' || a === 'right') {
    const row = items.filter(i => i.row === it.row);
    return row[(row.indexOf(it) + (a === 'left' ? -1 : 1) + row.length) % row.length];
  }
  const r = (it.row + (a === 'up' ? -1 : 1) + rows) % rows;
  const row = items.filter(i => i.row === r);
  return row.reduce((best, i) => Math.abs(i.x - it.x) < Math.abs(best.x - it.x) ? i : best);
}

function heading(ctx, title, sub, y = 110) {
  text(ctx, title, W / 2, y, { size: 30, weight: 700, color: INK, spacing: 6 });
  if (sub) text(ctx, sub, W / 2, y + 34, { size: 14, color: MUTE, spacing: 4 });
}

function hint(ctx, str) {
  text(ctx, str, W / 2, H - 18, { size: 13, color: MUTE, spacing: 1 });
}

// list draws a column of items, each a label over a note, from y down,
// with the focused one bracketed.  An item marked off is dimmed.
function list(ctx, items, focus, y, t) {
  const w = 460, h = 60, gap = 76;
  items.forEach((it, i) => {
    const x = W / 2 - w / 2, top = y + i * gap;
    const focused = i === focus;
    const color = it.off ? DIM : focused ? PLAYER[0] : INK;
    box(ctx, x, top, w, h, focused ? PLAYER[0] : DIM, { width: focused ? 2 : 1.5, blur: focused ? 10 : 0 });
    text(ctx, it.label, W / 2, top + 22, { size: 20, weight: 700, color, blur: focused && !it.off ? 6 : 0, spacing: 4 });
    text(ctx, it.note, W / 2, top + 45, { size: 13, color: it.off ? DIM : MUTE });
    if (focused) brackets(ctx, x, top, w, h, PLAYER[0], t);
  });
}

function button(ctx, it, focused, off, t) {
  const w = 170, h = 34, x = it.x - w / 2, y = it.y - h / 2;
  const color = off ? DIM : focused ? PLAYER[0] : INK;
  box(ctx, x, y, w, h, focused ? PLAYER[0] : DIM, { width: focused ? 2 : 1.5, blur: focused ? 10 : 0 });
  text(ctx, it.label, it.x, it.y + 1, { size: 15, weight: 700, color, spacing: 3 });
  if (focused) brackets(ctx, x, y, w, h, PLAYER[0], t);
}

// gameCell draws one game on the game select: its icon tumbling behind a
// little porthole, lit if it's chosen, with its name beneath.  The
// focused one is bracketed, and while OK is held on it (hold, if set,
// says since when) a ring fills toward choosing it alone.
function gameCell(ctx, it, on, focused, i, t, mod, hold) {
  const r = 26;
  const color = on ? INK : MUTE;
  circle(ctx, it.x, it.y, r + 5, on ? MUTE : DIM, { width: 1.5, blur: 0 });
  ctx.save();
  ctx.beginPath();
  ctx.arc(it.x, it.y, r, 0, Math.PI * 2);
  ctx.fillStyle = BG;
  ctx.fill();
  ctx.clip();
  if (!on) ctx.globalAlpha = 0.35;
  ctx.translate(it.x, it.y);
  ctx.rotate((t / TURN + i * 0.37) * Math.PI * 2);
  if (mod?.icon) mod.icon(ctx, r - 6, t, color);
  else text(ctx, '?', 0, 0, { size: 24, weight: 700, color });
  ctx.restore();
  text(ctx, it.name.toUpperCase(), it.x, it.y + r + 15, { size: 11, color: on ? INK : DIM, spacing: 1 });
  if (focused) {
    brackets(ctx, it.x - 45, it.y - r - 3, 90, 2 * r + 25, PLAYER[0], t);
    if (hold) {
      const k = Math.min(1, (t - hold.at) / HOLD);
      ctx.save();
      ctx.beginPath();
      ctx.arc(it.x, it.y, r + 5, -Math.PI / 2, -Math.PI / 2 + k * Math.PI * 2);
      ctx.strokeStyle = ACCENT;
      ctx.lineWidth = 4;
      ctx.shadowColor = ACCENT;
      ctx.shadowBlur = 10;
      ctx.stroke();
      ctx.restore();
    }
  }
}

// brackets marks a box's corners, breathing, as the wall's cursor does.
function brackets(ctx, x, y, w, h, color, t) {
  const pad = 6 + 2 * Math.sin(t / 220), len = 16;
  const l = x - pad, r = x + w + pad, tp = y - pad, b = y + h + pad;
  for (const [px, py, dx, dy] of [[l, tp, 1, 1], [r, tp, -1, 1], [l, b, 1, -1], [r, b, -1, -1]]) {
    stroke(ctx, [[px + dx * len, py], [px, py], [px, py + dy * len]], color, { width: 2.5, blur: 10 });
  }
}
