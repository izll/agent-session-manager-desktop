import { test } from 'node:test';
import assert from 'node:assert/strict';
import { quitFlow } from '../src/lib/utils/quitFlow.ts';

// Every way of closing asks once. With sessions running here and the setting on
// "ask", the session question is that confirmation; otherwise the plain one, after
// which the setting says whether the sessions are stopped.
test('sessions running, asking: the session question, and nothing before it', () => {
  assert.deepEqual(quitFlow({ running: 2, mode: '' }), { ask: 'sessions' });
});

test('nothing running: the plain confirmation, stopping nothing', () => {
  assert.deepEqual(quitFlow({ running: 0, mode: '' }), { ask: 'confirm', stop: false });
  assert.deepEqual(quitFlow({ running: 0, mode: 'stop' }), { ask: 'confirm', stop: false });
});

test('a setting chosen: the plain confirmation, then as the setting says', () => {
  assert.deepEqual(quitFlow({ running: 3, mode: 'stop' }), { ask: 'confirm', stop: true });
  assert.deepEqual(quitFlow({ running: 3, mode: 'keep' }), { ask: 'confirm', stop: false });
});

test('no answer from the app: the plain confirmation, stopping nothing', () => {
  assert.deepEqual(quitFlow(null), { ask: 'confirm', stop: false });
});
