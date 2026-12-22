import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

// Toasts that stay — the GitHub ones — must not sit on the header's buttons, so the
// lane they share starts under the header; with no header it stays where it was.
test('the toast lane starts under the header', async () => {
  const { toastLaneTop } = await import('../src/lib/components/common/toastSlots.ts');
  assert.equal(toastLaneTop(), 20);
  globalThis.document = { querySelector: (sel) => (sel === 'header.header' ? { getBoundingClientRect: () => ({ bottom: 52 }) } : null) };
  try {
    assert.equal(toastLaneTop(), 60);
  } finally {
    delete globalThis.document;
  }
});

test('every toast takes its place from the shared lane top', () => {
  const dir = new URL('../src/lib/components/common/', import.meta.url);
  for (const name of ['Toast.svelte', 'GitHubWatchToasts.svelte']) {
    const source = readFileSync(new URL(name, dir), 'utf8');
    assert.match(source, /toastLaneTop\(\)/, `${name} does not use the shared lane top`);
    assert.doesNotMatch(source, /\b20 \+ /, `${name} still starts the lane at 20px`);
  }
});

// The tint alone is translucent: whatever is under the toast showed through and
// the text could hardly be read. The tint now sits on the app's opaque surface.
test('a toast has an opaque background under its tint', () => {
  const toast = readFileSync(new URL('../src/lib/components/common/Toast.svelte', import.meta.url), 'utf8');
  assert.match(toast, /background: linear-gradient\(\{variantConfig\.bg\}, \{variantConfig\.bg\}\), var\(--bg-raised, #1a1a2e\)/);
});
