import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import ts from 'typescript';

const source = readFileSync(new URL('../src/lib/utils/passwordPicker.ts', import.meta.url), 'utf8');
const compiled = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText;
const { filterPasswords, orderPasswords } = await import(`data:text/javascript,${encodeURIComponent(compiled)}`);

const entry = (id, name, source = 'local') => ({ source, id, name, username: '', group: '' });
const pin = (id, source = 'local') => ({ source, id, name: id });
const use = (id, last, count, source = 'local') => ({ source, id, last, count });
const ids = (list) => list.map((e) => e.id);

// As they come from the backend: alphabetical across every source.
const entries = [
  entry('a', 'alpha', 'keepassxc'),
  entry('b', 'Bravo'),
  entry('c', 'charlie', 'bitwarden:work'),
  entry('d', 'Delta', 'custom:x'),
  entry('e', 'echo', 'keepassxc'),
  entry('f', 'Foxtrot'),
];
const usage = [
  use('e', '2026-12-20T10:00:00Z', 1, 'keepassxc'),
  use('b', '2026-12-01T10:00:00Z', 5),
  use('f', '2026-12-10T10:00:00Z', 5),
  use('c', '2026-12-15T10:00:00Z', 2, 'bitwarden:work'),
  // Another source's entry with the same id is another entry.
  use('a', '2026-12-21T10:00:00Z', 9, 'local'),
];

// The backend's List sorts by name, ignoring case; alphabetical is its order, not
// a second one here that could disagree with it.
test('alphabetical keeps the order the backend sent', () => {
  const sent = [entries[5], entries[2], entries[0], entries[4], entries[1], entries[3]];
  assert.deepEqual(ids(orderPasswords(sent, [], 'alpha', usage, [])), ['f', 'c', 'a', 'e', 'b', 'd']);
  assert.deepEqual(ids(orderPasswords(entries, [], 'alpha', usage, [])), ['a', 'b', 'c', 'd', 'e', 'f']);
});

test('alphabetical still puts the pinned first', () => {
  const sent = [entries[5], entries[2], entries[0], entries[4], entries[1], entries[3]];
  assert.deepEqual(ids(orderPasswords(sent, [pin('b')], 'alpha', usage, [])), ['b', 'f', 'c', 'a', 'e', 'd']);
});

test('an unknown or missing mode is alphabetical', () => {
  const sent = [entries[5], entries[2], entries[0], entries[4], entries[1], entries[3]];
  assert.deepEqual(ids(orderPasswords(sent, [], 'nonsense', usage, [])), ['f', 'c', 'a', 'e', 'b', 'd']);
  assert.deepEqual(ids(orderPasswords(entries, null, undefined, null, null)), ['a', 'b', 'c', 'd', 'e', 'f']);
});

test('recently used first, the never used after in alphabetical order', () => {
  assert.deepEqual(ids(orderPasswords(entries, [], 'recent', usage, [])), ['e', 'c', 'f', 'b', 'a', 'd']);
});

test('most used first, ties by recency, the never used after in alphabetical order', () => {
  assert.deepEqual(ids(orderPasswords(entries, [], 'frequent', usage, [])), ['f', 'b', 'c', 'e', 'a', 'd']);
});

test('by source in the order set, alphabetical inside each', () => {
  const order = ['keepassxc', 'local', 'bitwarden:work', 'custom:x'];
  assert.deepEqual(ids(orderPasswords(entries, [], 'source', usage, order)), ['a', 'e', 'b', 'f', 'c', 'd']);
});

// A Bitwarden account added after the order was set: last, not hidden.
test('a source missing from the order goes last, by its label', () => {
  const list = [...entries, entry('g', 'golf', 'bitwarden:new')];
  const labels = { 'bitwarden:new': 'Alpha vault', 'custom:x': 'Zulu tool', 'bitwarden:work': 'Work' };
  const shown = orderPasswords(list, [], 'source', usage, ['local', 'keepassxc'], (s) => labels[s] || s);
  assert.deepEqual(ids(shown), ['b', 'f', 'a', 'e', 'g', 'c', 'd']);
  assert.equal(shown.length, list.length);
});

test('pinned come first in pin order and never twice, in every mode', () => {
  const pins = [pin('d', 'custom:x'), pin('gone'), pin('b')];
  for (const mode of ['alpha', 'recent', 'frequent', 'source']) {
    const shown = orderPasswords(entries, pins, mode, usage, ['keepassxc', 'local']);
    assert.deepEqual(ids(shown).slice(0, 2), ['d', 'b'], mode);
    assert.equal(shown.length, entries.length, mode);
    assert.equal(new Set(shown).size, entries.length, mode);
  }
});

test('with a search, pinned matches first, then the rest of the matches in the mode', () => {
  const list = [entry('1', 'Mail work'), entry('2', 'Mail home'), entry('3', 'Bank'), entry('4', 'Mail old')];
  const used = [use('1', '2026-12-01T00:00:00Z', 1), use('2', '2026-12-05T00:00:00Z', 1), use('3', '2026-12-09T00:00:00Z', 1)];
  const shown = orderPasswords(filterPasswords(list, 'mail'), [pin('3'), pin('4')], 'recent', used, []);
  assert.deepEqual(ids(shown), ['4', '2', '1']);
});

test('the picker orders through orderPasswords, the manager sets the mode and the sources', () => {
  const picker = readFileSync(new URL('../src/lib/components/Dialogs/PasswordPickerDialog.svelte', import.meta.url), 'utf8');
  const manager = readFileSync(new URL('../src/lib/components/Dialogs/PasswordManagerDialog.svelte', import.meta.url), 'utf8');
  assert.match(picker, /orderPasswords\(filterPasswords\(entries, query\), pinned, sortMode, usage, sourceOrder, sourceLabel\)/);
  assert.match(manager, /SetPasswordSortMode\(/);
  assert.match(manager, /SetPasswordSourceOrder\(/);
  // Queued like the pin moves, so two saves cannot land the other way round.
  const start = manager.indexOf('function moveSource(');
  const body = manager.slice(start, manager.indexOf('\n  }\n', start));
  assert.match(body, /pinSaves = pinSaves\.then\(/);
});

test('the sources are listed each once, the ones not in the order last by label', async () => {
  const { orderSources } = await import(`data:text/javascript,${encodeURIComponent(compiled)}`);
  const labels = { 'bitwarden:b': 'Bitwarden B', 'bitwarden:a': 'Archive' };
  const shown = orderSources(['local', 'keepassxc', 'bitwarden:b', 'bitwarden:a'], ['keepassxc', 'gone', 'keepassxc', 'local'], (s) => labels[s] || s);
  assert.deepEqual(shown, ['keepassxc', 'local', 'bitwarden:a', 'bitwarden:b']);
});
