import test from 'node:test';
import assert from 'node:assert/strict';
import {
  ROWS, STAGES, STAGE_DELAY, PULSE_TICKS,
  wire, dead, fork, join, reachability, resolveCell, makeLayout, newRound, step,
} from '../src/core.js';

// Hits are written as row numbers, with "!" marking an inverted arrival.
function reaches(name, stages, start, expected) {
  test(`reach: ${name}`, () => {
    const got = reachability(stages)[start].hits
      .map(h => `${h.row}${h.inv ? '!' : ''}`)
      .sort();
    assert.deepEqual(got, [...expected].sort());
  });
}

reaches('straight wire',            [[wire(0)], [wire(0)]],          0, ['0']);
reaches('dead end',                 [[wire(0)], [dead(0)]],          0, []);
reaches('inverter',                 [[wire(0, true)]],               0, ['0!']);
reaches('double inversion',         [[wire(0, true)], [wire(0, true)]], 0, ['0']);
reaches('fork from top',            [[fork(0, 0)]],                  0, ['0', '1']);
reaches('fork ignores other input', [[fork(0, 0)]],                  1, []);
reaches('join from either input',   [[join(0, 1)]],                  0, ['1']);
reaches('fork, invert one branch',  [[fork(0, 0)], [wire(0), wire(1, true)]], 0, ['0', '1!']);
reaches('mixed polarity rejoin',
  [[fork(0, 0)], [wire(0), wire(1, true)], [join(0, 0)]], 0, ['0', '0!']);

function cell(name, current, claims, color, contested) {
  test(`cell: ${name}`, () => {
    assert.deepEqual(resolveCell(current, new Set(claims)), { color, contested });
  });
}

cell('unclaimed holds',     1, [],     1, false);
cell('single claim takes',  0, [1],    1, false);
cell('own claim keeps',     0, [0],    0, false);
cell('opposed claims hold', 0, [0, 1], 0, true);

const straight = () => Array.from({ length: STAGES },
  () => Array.from({ length: ROWS }, (_, r) => wire(r)));

// Fire one pulse from the left side on `row`, run `ticks` ticks after the
// shot, and check the center column.
function afterFiring(name, { row, ticks, cells, expected }) {
  test(`round: ${name}`, () => {
    const layout = makeLayout(straight());
    const state  = newRound({ seed: 1, layouts: [layout, layout], cells: [...cells] });
    const idle   = { up: false, down: false, left: false, right: false, fire: false };

    step(state, [{ ...idle, fire: true }, idle]);  // confirm side; start play
    step(state, [idle, idle]);                     // release, so fire is a new press
    state.sides[0].cursor = row;
    step(state, [{ ...idle, fire: true }, idle]);
    for (let i = 0; i < ticks; i++) step(state, [idle, idle]);

    assert.deepEqual(state.cells, expected);
  });
}

const allCyan = Array(ROWS).fill(1);
const claimed = row => allCyan.map((c, r) => r === row ? 0 : c);

afterFiring('pulse has not arrived yet',
  { row: 3, ticks: STAGES * STAGE_DELAY - 2, cells: allCyan, expected: allCyan });
afterFiring('pulse arrives',
  { row: 3, ticks: STAGES * STAGE_DELAY + 1, cells: allCyan, expected: claimed(3) });
afterFiring('cell holds after pulse ends',
  { row: 3, ticks: STAGES * STAGE_DELAY + PULSE_TICKS + 10, cells: allCyan, expected: claimed(3) });

test('rounds are deterministic by seed', () => {
  const a = newRound({ seed: 42 });
  const b = newRound({ seed: 42 });
  assert.deepEqual(a, b);
  assert.notDeepEqual(newRound({ seed: 43 }).cells.join() + JSON.stringify(newRound({ seed: 43 }).layouts),
                      a.cells.join() + JSON.stringify(a.layouts));
});
