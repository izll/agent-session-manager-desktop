import { test } from 'node:test';
import assert from 'node:assert/strict';
import { modelFamily, normalModelDisplay } from '../src/lib/utils/modelDisplay.ts';

// The family gives the highlighted model its colour, for ids and /model names alike.
test('a model is told by its family', () => {
  assert.equal(modelFamily('claude-opus-5-5'), 'opus');
  assert.equal(modelFamily('Opus 5.5'), 'opus');
  assert.equal(modelFamily('claude-fable-5-1'), 'fable');
  assert.equal(modelFamily('sonnet (claude-sonnet-5-5)'), 'sonnet');
  assert.equal(modelFamily('claude-haiku-5-5'), 'haiku');
  assert.equal(modelFamily('gpt-6.2-sol'), 'gpt');
  assert.equal(modelFamily('something-new'), 'other');
  assert.equal(modelFamily(''), 'other');
});

test('the display setting: highlighted unless chosen otherwise', () => {
  assert.equal(normalModelDisplay(undefined), 'highlight');
  assert.equal(normalModelDisplay(''), 'highlight');
  assert.equal(normalModelDisplay('plain'), 'plain');
  assert.equal(normalModelDisplay('off'), 'off');
  assert.equal(normalModelDisplay('nonsense'), 'highlight');
});
