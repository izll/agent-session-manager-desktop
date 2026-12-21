import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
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

// The effort's colour runs cooler to hotter with the effort, across the words
// Claude Code and Codex use; one not known stays uncoloured rather than guessed.
test('effort levels map to a heat scale', async () => {
  const { effortLevel } = await import('../src/lib/utils/modelDisplay.ts');
  assert.equal(effortLevel('low'), 'low');
  assert.equal(effortLevel('minimal'), 'low');
  assert.equal(effortLevel('none'), 'low');
  assert.equal(effortLevel('Medium'), 'medium');
  assert.equal(effortLevel('high'), 'high');
  assert.equal(effortLevel('xhigh'), 'xhigh');
  assert.equal(effortLevel('max'), 'max');
  assert.equal(effortLevel('auto'), 'auto');
  assert.equal(effortLevel('turbo'), 'other');
  assert.equal(effortLevel(''), 'other');
});

test('the status bar colours the effort by its level', () => {
  const panel = readFileSync(
    new URL('../src/lib/components/MainPanel/MainPanel.svelte', import.meta.url), 'utf8');
  assert.match(panel, /class="status-effort effort-\{effortLevel\(tabEffort\)\}"/);
  for (const level of ['low', 'medium', 'high', 'xhigh', 'max', 'auto']) {
    assert.match(panel, new RegExp(`\\.status-effort\\.effort-${level}\\b`), `no colour for ${level}`);
  }
});

// The backend reads the model of Gemini and Cursor tabs too; the badge has to ask.
test('the status bar asks for the model of every agent the backend can read', () => {
  const panel = readFileSync(
    new URL('../src/lib/components/MainPanel/MainPanel.svelte', import.meta.url), 'utf8');
  const list = panel.match(/const MODEL_AGENTS = \[([^\]]*)\]/)?.[1] ?? '';
  for (const agent of ['claude', 'codex', 'gemini', 'cursor']) {
    assert.match(list, new RegExp(`'${agent}'`), `${agent} is not asked`);
  }
});
