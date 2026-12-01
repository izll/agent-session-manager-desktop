import test from 'node:test';
import assert from 'node:assert/strict';

const order = await import('../src/lib/utils/viewOrder.ts');

test('a stored order keeps every view once, and only the ones the app has', () => {
  assert.deepEqual(order.normalizeViewOrder(['diff', 'terminal']),
    ['diff', 'terminal', 'notes', 'tasks', 'browser', 'prs', 'issues']);
  assert.deepEqual(order.normalizeViewOrder(['notes', 'inbox', 'notes', 42, 'terminal']),
    ['notes', 'terminal', 'tasks', 'browser', 'diff', 'prs', 'issues']);
  assert.deepEqual(order.normalizeViewOrder(null), [...order.DEFAULT_VIEW_ORDER]);
  assert.deepEqual(order.normalizeViewOrder([]), [...order.DEFAULT_VIEW_ORDER]);
});

test('a view the stored order lacks is added at the end', () => {
  // Saved before "browser" existed: shown, after the views the user placed.
  assert.deepEqual(order.normalizeViewOrder(['tasks', 'terminal', 'notes', 'diff']),
    ['tasks', 'terminal', 'notes', 'diff', 'browser', 'prs', 'issues']);
  // Saved before the pull requests and issues were views: they come last.
  assert.deepEqual(order.normalizeViewOrder(['diff', 'browser', 'tasks', 'notes', 'terminal']),
    ['diff', 'browser', 'tasks', 'notes', 'terminal', 'prs', 'issues']);
});

test('a tab\'s own order wins, and an empty one follows the global', () => {
  assert.deepEqual(order.resolveViewOrder(['diff'], ['notes']),
    ['diff', 'terminal', 'notes', 'tasks', 'browser', 'prs', 'issues']);
  assert.deepEqual(order.resolveViewOrder([], ['notes']),
    ['notes', 'terminal', 'tasks', 'browser', 'diff', 'prs', 'issues']);
  assert.deepEqual(order.resolveViewOrder(undefined, undefined), [...order.DEFAULT_VIEW_ORDER]);
});

test('moving a view', () => {
  const start = [...order.DEFAULT_VIEW_ORDER];
  assert.deepEqual(order.moveView(start, 4, 0), ['diff', 'terminal', 'notes', 'tasks', 'browser', 'prs', 'issues']);
  assert.deepEqual(order.moveView(start, 0, 2), ['notes', 'tasks', 'terminal', 'browser', 'diff', 'prs', 'issues']);
  assert.deepEqual(order.moveView(start, 0, 9), start);
  assert.equal(order.isDefaultViewOrder(start), true);
  assert.equal(order.isDefaultViewOrder(order.moveView(start, 1, 2)), false);
});

// The pull requests and issues are views only when they are put in the view bar.
test('the GitHub views show only when they are in the view bar', () => {
  const start = [...order.DEFAULT_VIEW_ORDER];
  assert.deepEqual(order.visibleViews(start, true), start);
  assert.deepEqual(order.visibleViews(start, false), ['terminal', 'notes', 'tasks', 'browser', 'diff']);
  assert.equal(order.VIEW_LABEL_KEYS.prs, 'github.pullRequests');
  assert.equal(order.VIEW_LABEL_KEYS.issues, 'github.issues');
});

// Reordered where some views are not shown: those keep their places, and only the
// shown ones move — the GitHub views placed first stay first.
test('a reorder of the shown views leaves the hidden ones where they were', () => {
  const full = ['prs', 'issues', 'terminal', 'notes', 'tasks', 'browser', 'diff'];
  assert.deepEqual(order.mergeVisibleOrder(full, ['notes', 'terminal', 'tasks', 'browser', 'diff']),
    ['prs', 'issues', 'notes', 'terminal', 'tasks', 'browser', 'diff']);
  const mixed = ['terminal', 'prs', 'notes', 'issues', 'tasks', 'browser', 'diff'];
  assert.deepEqual(order.mergeVisibleOrder(mixed, ['diff', 'terminal', 'notes', 'tasks', 'browser']),
    ['diff', 'prs', 'terminal', 'issues', 'notes', 'tasks', 'browser']);
  // All shown: the order as given.
  assert.deepEqual(order.mergeVisibleOrder(full, [...full].reverse()), [...full].reverse());
});
