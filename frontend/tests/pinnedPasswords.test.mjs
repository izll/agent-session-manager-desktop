import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import ts from 'typescript';

const source = readFileSync(new URL('../src/lib/utils/passwordPicker.ts', import.meta.url), 'utf8');
const compiled = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText;
const { filterPasswords, orderWithPins, pinKey, pinState } = await import(`data:text/javascript,${encodeURIComponent(compiled)}`);

const entry = (id, name, source = 'local') => ({ source, id, name, username: '', group: '' });
const pin = (id, source = 'local') => ({ source, id, name: id.toUpperCase() });

const entries = [entry('a', 'Alpha'), entry('b', 'Bravo'), entry('c', 'Charlie'), entry('d', 'Delta')];

test('pinned entries come first, in the order pinned, the rest as they came', () => {
  const ordered = orderWithPins(entries, [pin('c'), pin('a')]);
  assert.deepEqual(ordered.map((e) => e.id), ['c', 'a', 'b', 'd']);
});

test('a pin with no entry listed now is passed over', () => {
  const ordered = orderWithPins(entries, [pin('gone'), pin('b'), pin('a', 'keepassxc')]);
  assert.deepEqual(ordered.map((e) => e.id), ['b', 'a', 'c', 'd']);
});

test('no pins leaves the order alone', () => {
  assert.deepEqual(orderWithPins(entries, []).map((e) => e.id), ['a', 'b', 'c', 'd']);
  assert.deepEqual(orderWithPins(entries, undefined).map((e) => e.id), ['a', 'b', 'c', 'd']);
});

// The same id in two sources is two entries.
test('a pin matches its own source only', () => {
  const mixed = [entry('x', 'Local X'), entry('x', 'Vault X', 'keepassxc')];
  const ordered = orderWithPins(mixed, [pin('x', 'keepassxc')]);
  assert.deepEqual(ordered.map((e) => e.source), ['keepassxc', 'local']);
  assert.notEqual(pinKey('a:b', 'c'), pinKey('a', 'b:c'));
});

test('with a search, the pinned matches come first, in pin order', () => {
  const list = [entry('1', 'Mail work'), entry('2', 'Mail home'), entry('3', 'Bank'), entry('4', 'Mail old')];
  const pins = [pin('3'), pin('4'), pin('2')];
  const shown = orderWithPins(filterPasswords(list, 'mail'), pins);
  assert.deepEqual(shown.map((e) => e.id), ['4', '2', '1']);
});

test('a pin is ok, locked, or not found', () => {
  assert.equal(pinState(pin('a'), entries, []), 'ok');
  assert.equal(pinState(pin('k', 'keepassxc'), entries, ['keepassxc']), 'locked');
  assert.equal(pinState(pin('gone'), entries, ['keepassxc']), 'not-found');
});

// A pin shows in the manager whatever its state; only the picker leaves it out.
test('the picker orders with the pins, the manager marks with pinState', () => {
  const picker = readFileSync(new URL('../src/lib/components/Dialogs/PasswordPickerDialog.svelte', import.meta.url), 'utf8');
  const manager = readFileSync(new URL('../src/lib/components/Dialogs/PasswordManagerDialog.svelte', import.meta.url), 'utf8');
  assert.match(picker, /orderPasswords\(filterPasswords\(entries, query\), pinned,/);
  // The star sits inside a row a click types from: it must not type, nor join the
  // keys' path through the list.
  const star = picker.slice(picker.indexOf('class="pin-btn"') - 60, picker.indexOf("? '★' : '☆'"));
  assert.match(star, /tabindex="-1"/);
  assert.match(star, /on:click\|stopPropagation=\{\(\) => togglePin\(entry\)\}/);
  assert.doesNotMatch(star, /disabled=/, 'a disabled button can hand its click to the row');
  assert.match(manager, /pinState\(/);
  assert.match(manager, /ReorderPinnedPasswords\(/);
});

// Moves are saved one after another; a pin or unpin sent past them would land
// between two moves, make the next one refused, and read the list back before
// the queued moves were saved — undoing a move the user made.
test('pinning and unpinning in the manager wait for the queued moves', () => {
  const manager = readFileSync(
    new URL('../src/lib/components/Dialogs/PasswordManagerDialog.svelte', import.meta.url), 'utf8');
  for (const name of ['togglePin', 'unpin']) {
    const start = manager.indexOf(`async function ${name}(`);
    const body = manager.slice(start, manager.indexOf('\n  }\n', start));
    assert.match(body, /pinSaves = pinSaves\.then\(/, `${name} is not queued behind the moves`);
  }
});

test('the drop mark leaves a row the drag has left', () => {
  const manager = readFileSync(
    new URL('../src/lib/components/Dialogs/PasswordManagerDialog.svelte', import.meta.url), 'utf8');
  assert.match(manager, /on:dragleave=/);
});
