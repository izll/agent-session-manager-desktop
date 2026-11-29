import { test } from 'node:test';
import assert from 'node:assert/strict';
import { cleanCopiedText, displayWidth, copyCleansFor, DEFAULT_COPY_CLEAN_AGENTS } from '../src/lib/utils/copyText.ts';

// Claude Code wraps its own output at the pane's width, with real newlines, and
// starts every line with two spaces. A 30-column pane makes it easy to see.
const COLS = 30;

test('a paragraph Claude wrapped comes back as one line', () => {
  const copied = [
    '  The quick brown fox jumps',
    '  over the lazy dog and runs',
    '  away.',
  ].join('\n');
  assert.equal(cleanCopiedText(copied, COLS), 'The quick brown fox jumps over the lazy dog and runs away.');
});

test('a newline that was really there stays', () => {
  // "First line." would have had room for "Second": the break is the writer's.
  const copied = '  First line.\n  Second line.';
  assert.equal(cleanCopiedText(copied, COLS), 'First line.\nSecond line.');
});

test('list items stay apart, and a wrapped item comes back whole', () => {
  const copied = [
    '  - one short item',
    '  - a longer item that Claude',
    '    had to wrap onto two lines',
    '  - last',
  ].join('\n');
  assert.equal(cleanCopiedText(copied, COLS), [
    '- one short item',
    '- a longer item that Claude had to wrap onto two lines',
    '- last',
  ].join('\n'));
});

test('a full line before a list item or a blank line is not joined', () => {
  const copied = ['  aaaa bbbb cccc dddd eeee ff', '  - item', '', '  aaaa bbbb cccc dddd eeee ff', '  1. step'].join('\n');
  assert.equal(cleanCopiedText(copied, COLS), ['aaaa bbbb cccc dddd eeee ff', '- item', '', 'aaaa bbbb cccc dddd eeee ff', '1. step'].join('\n'));
});

test('the margin goes, the indentation inside stays', () => {
  const copied = ['  if (x) {', '    run();', '  }'].join('\n');
  assert.equal(cleanCopiedText(copied, COLS), ['if (x) {', '  run();', '}'].join('\n'));
});

test('trailing spaces go', () => {
  assert.equal(cleanCopiedText('  one   \n  two  ', COLS), 'one\ntwo');
});

test('a word longer than a line, broken by the wrap, is joined without a space', () => {
  const copied = ['  https://example.com/aaaaaaaaa', '  bbbbbbbb/end'].join('\n');
  assert.equal(cleanCopiedText(copied, COLS), 'https://example.com/aaaaaaaaabbbbbbbb/end');
});

test('wide characters take two columns', () => {
  assert.equal(displayWidth('日本'), 4);
  assert.equal(displayWidth('árvíztűrő'), 9);
  // 13 wide characters fill 26 of the 28 columns after the margin: the next word
  // ("next", 4) would not have fitted, so the break was the wrap.
  const copied = ['  ' + '日'.repeat(13), '  next'].join('\n');
  assert.equal(cleanCopiedText(copied, COLS), '日'.repeat(13) + ' next');
});

test('without a width it only takes the margin off', () => {
  assert.equal(cleanCopiedText('  a\n  b', 0), 'a\nb');
});

test('one line keeps its words, and loses its margin', () => {
  assert.equal(cleanCopiedText('  just this', COLS), 'just this');
  assert.equal(cleanCopiedText('', COLS), '');
});

test('a next word that would have just fitted means the break was the writer\'s', () => {
  // 2 + 23 + space + "word" (4) = 30: it fitted, so the wrap would not have broken here.
  const copied = ['  ' + 'x'.repeat(23), '  word'].join('\n');
  assert.equal(cleanCopiedText(copied, COLS), 'x'.repeat(23) + '\nword');
  // One column more, and it would not have.
  const wrapped = ['  ' + 'x'.repeat(24), '  word'].join('\n');
  assert.equal(cleanCopiedText(wrapped, COLS), 'x'.repeat(24) + ' word');
});

test('after a join, the next break is judged by the last line on screen', () => {
  const copied = [
    '  aaaa bbbb cccc dddd eeee fff',
    '  gggg.',
    '  Next sentence here.',
  ].join('\n');
  assert.equal(cleanCopiedText(copied, COLS), 'aaaa bbbb cccc dddd eeee fff gggg.\nNext sentence here.');
});

// Seen in Gemini's and Claude's panes: frames are drawn to the full width, and the
// width test alone would glue them to their neighbours.
test('a line of a frame is never joined, before or after', () => {
  const frame = '  │' + ' '.repeat(26) + '│';
  const copied = [frame, '  inside the box text', '  ╰' + '─'.repeat(26) + '╯', '  after'].join('\n');
  assert.equal(cleanCopiedText(copied, COLS), [frame.slice(2), 'inside the box text', '╰' + '─'.repeat(26) + '╯', 'after'].join('\n'));
});

// Claude's diff view continues a long code line on a line of its own, marked "+",
// without a line number: joined, the marker would land in the middle of the code.
test('a diff line\'s continuation is left as it is', () => {
  const copied = [
    '      117 +  text: tr("Proxy for the widget',
    '          +HTTPS_PROXY and ALL_PROXY")',
  ].join('\n');
  assert.equal(cleanCopiedText(copied, 40), [
    '117 +  text: tr("Proxy for the widget',
    '    +HTTPS_PROXY and ALL_PROXY")',
  ].join('\n'));
});

test('which tabs are cleaned: the chosen agents, while it is on', () => {
  assert.equal(copyCleansFor(true, ['claude', 'codex'], 'claude'), true);
  assert.equal(copyCleansFor(true, ['claude', 'codex'], 'codex'), true);
  assert.equal(copyCleansFor(true, ['claude', 'codex'], 'terminal'), false);
  assert.equal(copyCleansFor(true, ['claude'], undefined), false);
  assert.equal(copyCleansFor(false, ['claude'], 'claude'), false);
  assert.deepEqual(DEFAULT_COPY_CLEAN_AGENTS, ['claude', 'codex']);
});
