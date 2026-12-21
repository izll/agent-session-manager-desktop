import { mount, tick } from 'svelte';
import GitBranchBadge from '../../src/lib/components/common/GitBranchBadge.svelte';
import { refreshGitBranch } from '../../src/lib/stores/gitBranch';

// Both badges, as in the app: the header's and the status bar's.
const branch = {
  path: '/repo', repository: true, branch: 'master', upstream: 'origin/master',
  behind: 2, unpushed: 9, unpushedKnown: true,
};
const stubs: Record<string, (...args: unknown[]) => Promise<unknown>> = {
  GetGitBranch: async () => branch,
  ListGitBranches: async () => ({
    path: '/repo', repository: true, total: 1, truncated: false,
    branches: [{ name: 'master', hash: 'abc1234', committed: '', current: true }],
  }),
};
const backend = new Proxy({}, { get: (_target, name) => stubs[name as string] ?? (async () => undefined) });
(window as any).go = { main: { App: backend, DictationService: backend } };
(window as any).runtime = new Proxy({}, { get: () => (..._args: unknown[]) => () => {} });

// Through the store, as the app does: the badge's menu acts on the tab the
// store was pointed at, and the app never shows a branch without one.
await refreshGitBranch('p1', 's1', 0, '/repo');

for (const [id, variant] of [['header', 'header'], ['status', 'statusbar']] as const) {
  const target = document.getElementById(id);
  if (!target) throw new Error(`fixture target ${id} is missing`);
  mount(GitBranchBadge, { target, props: { variant } });
}
await tick();
document.body.dataset.fixtureReady = 'true';
