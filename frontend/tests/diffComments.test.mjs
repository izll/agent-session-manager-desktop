import test from 'node:test';
import assert from 'node:assert/strict';

const { hunkLineNumbers, formatDiffComments } = await import('../src/lib/utils/diffComments.ts');

// Each line of a hunk numbered from its header: an added line has only a new number,
// a removed one only an old one, a kept one both.
test('a hunk\'s lines are numbered from its header', () => {
  const lines = [
    { type: 'context', text: ' keep' },
    { type: 'remove', text: '-old' },
    { type: 'add', text: '+new' },
    { type: 'add', text: '+more' },
    { type: 'context', text: ' tail' },
  ];
  assert.deepEqual(hunkLineNumbers('@@ -10,3 +20,4 @@ func x()', lines), [
    { old: 10, new: 20 }, { old: 11, new: null }, { old: null, new: 21 }, { old: null, new: 22 }, { old: 12, new: 23 },
  ]);
  // A header it cannot read numbers nothing.
  assert.deepEqual(hunkLineNumbers('garbage', lines.slice(0, 1)), [{ old: null, new: null }]);
});

// What the agent is sent: each comment with where it is and the line it is about.
test('the comments become one message for the agent', () => {
  const text = formatDiffComments([
    { file: 'a.go', line: 21, side: 'new', code: 'return nil', text: 'Handle the error here.' },
    { file: 'docs/b.md', line: 11, side: 'old', code: 'old wording', text: 'Why was this removed?\\nIt was right.' },
  ]);
  assert.equal(text, [
    'Review comments on the diff:',
    '',
    'a.go:21',
    '> return nil',
    'Handle the error here.',
    '',
    'docs/b.md:11 (removed line)',
    '> old wording',
    'Why was this removed?\\nIt was right.',
  ].join('\n'));
  assert.equal(formatDiffComments([]), '');
});
