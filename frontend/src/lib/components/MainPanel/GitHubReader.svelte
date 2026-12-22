<script lang="ts">
  // Reading the tab's repository on GitHub: its pull requests or its issues, each with
  // its description and discussion, and a pull request's files and diff. Read only.
  // The repository is the origin of the tab's folder; GitHub is asked through gh on
  // this computer (github_reader.go). Shown as a view of the view bar, or inside
  // GitHubDialog.
  import { createEventDispatcher, onDestroy, tick } from 'svelte';
  import { get } from 'svelte/store';
  import * as App from '../../../../wailsjs/go/main/App';
  import { BrowserOpenURL } from '../../../../wailsjs/runtime/runtime';
  import type { main } from '../../../../wailsjs/go/models';
  import { t, locale } from '../../i18n';
  import { describeBackendError } from '../../utils/backendError';
  import { renderMarkdown } from '../../utils/markdownRender';
  import { capLines, parsePatch, relativeTime, safeLink, repoCountModes } from '../../utils/githubView';
  import { refreshGitHubOpenCounts } from '../../stores/githubCounts';
  import { settings, saveSettings } from '../../stores/settings';
  import { diffFolderVersion } from '../../stores/diffFolder';
  import { openRequestDue, type GitHubOpenRequest } from '../../utils/githubWatch';
  import Select from '../common/Select.svelte';

  export let kind: 'prs' | 'issues' = 'prs';
  export let sessionId = '';
  export let windowIdx = 0;
  /** Loads when first shown for a tab, not before. */
  export let active = false;
  /** An item to open once the list is in: a toast's Open (GitHubWatchToasts). Said
   *  back with "opened", so the one who asked lets go of it. */
  export let openRequest: GitHubOpenRequest | null = null;

  const dispatch = createEventDispatcher<{ repo: string; opened: GitHubOpenRequest }>();

  let state = 'open';
  let search = '';
  // Whose: every one, your own (pull requests you opened, issues assigned to you), or
  // the pull requests waiting for your review. Opens on what the count beside the
  // button counts, so the two agree.
  type Scope = 'all' | 'mine' | 'reviews';
  let scope: Scope = 'all';
  const scopeQualifier = (which: Scope, of: 'prs' | 'issues') =>
    which === 'mine' ? (of === 'prs' ? 'author:@me' : 'assignee:@me')
      : which === 'reviews' && of === 'prs' ? 'review-requested:@me' : '';
  let repo = '';
  let error = '';
  let loading = false;
  let items: main.GitHubItem[] = [];
  let selected = 0;
  let detail: main.GitHubDetail | null = null;
  let detailError = '';
  let detailLoading = false;
  let view: 'discussion' | 'files' = 'discussion';
  let files: main.GitHubFile[] | null = null;
  let filesLoading = false;
  let diffError = '';
  let openFile = '';
  let loadedFor = '';
  // Bumped on every change of what is asked, so a late answer is dropped.
  let repoGeneration = 0;
  let listGeneration = 0;
  let detailGeneration = 0;
  // Closed or gone: nothing still on its way is wanted, not even by whoever listens.
  onDestroy(() => {
    repoGeneration++;
    listGeneration++;
    detailGeneration++;
  });

  $: stateOptions = [
    { value: 'open', label: $t('github.stateOpen') },
    { value: 'closed', label: $t('github.stateClosed') },
    ...(kind === 'prs' ? [{ value: 'merged', label: $t('github.stateMerged') }] : []),
    { value: 'all', label: $t('github.stateAll') },
  ];

  // The repository is the one the diff shows: another folder chosen for it reads again.
  $: if (active && `${sessionId}:${windowIdx}:${kind}:${$diffFolderVersion}` !== loadedFor) void start();

  async function start() {
    loadedFor = `${sessionId}:${windowIdx}:${kind}:${get(diffFolderVersion)}`;
    // A pull request's states are not all an issue's.
    if (kind === 'issues' && state === 'merged') state = 'open';
    // Whatever an earlier opening still waits for is no longer wanted.
    const generation = ++repoGeneration;
    listGeneration++;
    repo = '';
    error = '';
    items = [];
    loading = true;
    clearDetail();
    repoChoices = [];
    note = '';
    try {
      // The others near the tab are looked for alongside; the list does not wait for
      // them when the diff's own repository is known.
      const nearRequest = App.GitHubReposOfTab(sessionId, windowIdx).catch(() => [] as main.GitHubRepoChoice[]);
      void nearRequest.then((near) => {
        if (generation === repoGeneration) repoChoices = near || [];
      });
      const info = await App.GitHubRepoOfTab(sessionId, windowIdx);
      if (generation !== repoGeneration) return;
      if (info.repo) {
        repo = info.repo;
      } else {
        // No repository of its own — a folder of several — opens on the first near it,
        // saying why when the diff's folder is a repository of somewhere else.
        const near = (await nearRequest) || [];
        if (generation !== repoGeneration) return;
        if (!near.length) {
          error = describeBackendError(info.error || 'error.githubNoRepo');
          loading = false;
          return;
        }
        if (info.error && info.error !== 'error.githubNoRepo') note = describeBackendError(info.error);
        repo = near[0].repo;
      }
      dispatch('repo', repo);
      scope = countedScope();
    } catch (e) {
      if (generation !== repoGeneration) return;
      error = describeBackendError(e);
      loading = false;
      return;
    }
    await loadList();
  }

  async function loadList() {
    if (!repo) return;
    const generation = ++listGeneration;
    loading = true;
    error = '';
    try {
      const query = [search.trim(), scopeQualifier(scope, kind)].filter(Boolean).join(' ');
      const found = kind === 'prs'
        ? await App.ListPullRequests(repo, state, query)
        : await App.ListIssues(repo, state, query);
      if (generation !== listGeneration) return;
      items = found || [];
      // The number beside the view or button is to agree with the list just shown.
      void refreshGitHubOpenCounts(repo, true);
    } catch (e) {
      if (generation !== listGeneration) return;
      items = [];
      error = describeBackendError(e);
    } finally {
      if (generation === listGeneration) loading = false;
    }
  }

  function clearDetail() {
    detailGeneration++;
    selected = 0;
    detail = null;
    detailError = '';
    detailLoading = false;
    files = null;
    filesLoading = false;
    diffError = '';
    openFile = '';
    view = 'discussion';
  }

  // What this repository's count counts — its own choice, or the setting for every
  // repository — and so what its list opens on.
  const countField = () => (kind === 'prs' ? 'prs' : 'issues');
  function countedScope(): Scope {
    return repoCountModes(repo, get(settings))[countField()] === 'mine' ? 'mine' : 'all';
  }
  $: ownCounting = (repo && $settings.githubRepoCounts?.[repo.toLowerCase()]?.[kind === 'prs' ? 'prs' : 'issues']) || 'default';
  $: globalCountingLabel = (kind === 'prs' ? $settings.githubPrCount : $settings.githubIssueCount) === 'mine'
    ? (kind === 'prs' ? $t('settings.githubPrCountMine') : $t('settings.githubIssueCountMine'))
    : $t('settings.githubCountAll');
  $: countingOptions = [
    { value: 'default', label: $t('sessionMenu.githubCountsDefault', { current: globalCountingLabel }) },
    { value: 'all', label: $t('settings.githubCountAll') },
    { value: 'mine', label: kind === 'prs' ? $t('settings.githubPrCountMine') : $t('settings.githubIssueCountMine') },
  ];

  async function chooseCounting(next: string) {
    if (!repo) return;
    // GitHub's names are not case-sensitive: one repository, one choice.
    const key = repo.toLowerCase();
    const all = { ...(get(settings).githubRepoCounts || {}) };
    const own = { ...(all[key] || {}) };
    if (next === 'all' || next === 'mine') own[countField()] = next;
    else delete own[countField()];
    if (own.issues || own.prs) all[key] = own;
    else delete all[key];
    await saveSettings({ githubRepoCounts: all });
    const next_ = countedScope();
    if (next_ !== scope) chooseScope(next_);
  }

  // The repositories near the tab: the diff's, the tab's, its linked folders', and those
  // right under its folder (github_reader.go GitHubReposOfTab).
  let repoChoices: main.GitHubRepoChoice[] = [];
  /** Why the repository shown is not the diff's own, when there is something to say. */
  let note = '';
  const folderOf = (dir: string) => dir.split(/[\\/]/).filter(Boolean).pop() ?? dir;
  $: repoOptions = repoChoices.map((choice) => ({ value: choice.repo, label: `${choice.repo} · ${folderOf(choice.dir)}` }));

  function chooseRepo(next: string) {
    if (next === repo) return;
    repo = next;
    dispatch('repo', repo);
    scope = countedScope();
    clearDetail();
    void loadList();
  }

  function chooseScope(next: Scope) {
    if (next === scope) return;
    scope = next;
    clearDetail();
    void loadList();
  }

  function chooseState(next: string) {
    state = next;
    clearDetail();
    void loadList();
  }

  async function choose(item: main.GitHubItem) {
    clearDetail();
    selected = item.number;
    const generation = detailGeneration;
    detailLoading = true;
    try {
      const found = kind === 'prs' ? await App.GetPullRequest(repo, item.number) : await App.GetIssue(repo, item.number);
      if (generation === detailGeneration) detail = found;
    } catch (e) {
      if (generation === detailGeneration) detailError = describeBackendError(e);
    } finally {
      if (generation === detailGeneration) detailLoading = false;
    }
  }

  async function showFiles() {
    view = 'files';
    if (files || filesLoading || !detail) return;
    const generation = detailGeneration;
    filesLoading = true;
    diffError = '';
    try {
      const found = await App.GetPullRequestFiles(repo, detail.number);
      if (generation !== detailGeneration) return;
      files = found || [];
      openFile = files[0]?.path ?? '';
    } catch (e) {
      if (generation === detailGeneration) diffError = describeBackendError(e);
    } finally {
      if (generation === detailGeneration) filesLoading = false;
    }
  }

  // A file's patch, drawn only so far: a lockfile can be tens of thousands of lines.
  const PATCH_LINE_LIMIT = 3000;
  $: openPatch = files?.find((f) => f.path === openFile) ?? null;
  $: openPatchView = capLines(openPatch?.patch ? parsePatch(openPatch.patch) : [], PATCH_LINE_LIMIT);

  // The language comes in as an argument, so the markup re-runs these when it changes.
  type Translate = (key: string) => string;

  function ago(iso: string, language: string): string {
    return relativeTime(iso, new Date(), language || 'en');
  }

  function stateLabel(item: main.GitHubItem, tr: Translate): string {
    if (item.isDraft && item.state === 'OPEN') return tr('github.draft');
    return { OPEN: tr('github.badgeOpen'), CLOSED: tr('github.badgeClosed'), MERGED: tr('github.badgeMerged') }[item.state] ?? item.state;
  }

  function reviewLabel(state: string, tr: Translate): string {
    return { APPROVED: tr('github.reviewApproved'), CHANGES_REQUESTED: tr('github.reviewChanges'), COMMENTED: tr('github.reviewCommented'),
      DISMISSED: tr('github.reviewDismissed') }[state] ?? state;
  }

  /** Links in a description open in the browser, web ones only; nothing navigates here. */
  function openLink(e: MouseEvent) {
    // Image-map areas are taken out in renderMarkdown; any other link is caught here.
    const anchor = (e.target as HTMLElement | null)?.closest('a, area');
    if (!anchor) return;
    e.preventDefault();
    const href = safeLink(anchor.getAttribute('href') ?? '');
    if (href) BrowserOpenURL(href);
  }

  async function submitSearch() {
    clearDetail();
    await tick();
    void loadList();
  }

  // Opened once, when this reader shows the item's repository and its list is in, and
  // not at all when it waited too long. Said back, so it is not opened again by a
  // reader made later — the dialog opened again, the views shown again.
  let openedRequest: GitHubOpenRequest | null = null;
  $: if (openRequest && openRequestDue(openRequest, { kind, repo, loading, opened: openedRequest, now: Date.now() })) {
    openedRequest = openRequest;
    void choose({ number: openRequest.number } as main.GitHubItem);
    dispatch('opened', openRequest);
  }
</script>

<div class="github-body" data-github-reader={kind}>
  <aside class="github-list">
    {#if note}
    <p class="github-note" data-github-note>{note}</p>
  {/if}
  {#if repoChoices.length > 1}
    <!-- Another repository near the tab: one right under its folder, say. The diff's
         stays as it is. -->
    <div class="repo-pick" data-github-repo-select>
      <Select value={repo} options={repoOptions} on:change={(e) => chooseRepo(e.detail)} />
    </div>
  {/if}
  {#if repo}
    <!-- What this repository's count counts, and so what its list opens on: one you
         own counted in full, say, while the rest count your own. -->
    <div class="repo-count" data-github-repo-count title={$t('github.repoCountHint')}>
      <span class="repo-count-label">{$t('github.repoCount')}</span>
      <Select value={ownCounting} options={countingOptions} on:change={(e) => chooseCounting(e.detail)} />
    </div>
  {/if}
  <div class="scope-switch" role="group" aria-label={$t('github.scope')}>
    <button data-github-scope="all" aria-pressed={scope === 'all'} class:active={scope === 'all'}
      on:click={() => chooseScope('all')}>{$t('github.scopeAll')}</button>
    <button data-github-scope="mine" aria-pressed={scope === 'mine'} class:active={scope === 'mine'}
      on:click={() => chooseScope('mine')}>{kind === 'prs' ? $t('settings.githubPrCountMine') : $t('settings.githubIssueCountMine')}</button>
    {#if kind === 'prs'}
      <button data-github-scope="reviews" aria-pressed={scope === 'reviews'} class:active={scope === 'reviews'}
        on:click={() => chooseScope('reviews')}>{$t('github.scopeReviews')}</button>
    {/if}
  </div>
  <div class="list-tools">
      <div class="state-select" data-github-state>
        <Select value={state} options={stateOptions} on:change={(e) => chooseState(e.detail)} />
      </div>
      <button class="tool-btn" title={$t('github.refresh')} aria-label={$t('github.refresh')} on:click={() => loadList()} disabled={!repo || loading}>
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><polyline points="23 4 23 10 17 10"/><path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"/></svg>
      </button>
    </div>
    <input class="search" type="search" data-github-search placeholder={$t('github.search')} bind:value={search}
      on:keydown={(e) => { if (e.key === 'Enter') void submitSearch(); }} disabled={!repo} />

    {#if error}
      <p class="github-error" role="alert" data-github-error>{error}</p>
    {:else if loading && items.length === 0}
      <p class="github-note">{$t('github.loading')}</p>
    {:else if repo && items.length === 0}
      <p class="github-note">{$t('github.empty')}</p>
    {/if}

    <div class="rows">
      {#each items as item (item.number)}
        <button class="row" class:selected={item.number === selected} data-github-row on:click={() => choose(item)}>
          <span class="row-title"><span class="num">#{item.number}</span> {item.title}</span>
          <span class="row-meta">
            <span class="badge state-{(item.isDraft && item.state === 'OPEN') ? 'draft' : item.state.toLowerCase()}">{stateLabel(item, $t)}</span>
            {item.author} · {ago(item.updatedAt, $locale)}
            {#if item.comments > 0}<span class="comments" title={$t('github.comments')}>💬 {item.comments}</span>{/if}
            {#each item.labels as label (label.name)}
              <span class="label" style="--label: #{label.color || '6b7280'}">{label.name}</span>
            {/each}
          </span>
        </button>
      {/each}
    </div>
  </aside>

  <section class="github-detail" data-github-detail>
    {#if detailError}
      <p class="github-error" role="alert">{detailError}</p>
    {:else if detailLoading}
      <p class="github-note">{$t('github.loading')}</p>
    {:else if detail}
      <div class="detail-head">
        <h3><span class="num">#{detail.number}</span> {detail.title}</h3>
        <div class="detail-meta">
          <span class="badge state-{(detail.isDraft && detail.state === 'OPEN') ? 'draft' : detail.state.toLowerCase()}">{stateLabel(detail, $t)}</span>
          <span>{detail.author} · {ago(detail.createdAt, $locale)}</span>
          {#if detail.headRef}<span class="branch">{detail.baseRef} ← {detail.headRef}</span>{/if}
          {#if detail.reviewDecision}<span class="badge review" data-review-state={detail.reviewDecision}>{reviewLabel(detail.reviewDecision, $t)}</span>{/if}
          {#if detail.checks}<span class="badge checks-{detail.checks}">{$t(`github.checks.${detail.checks}`)}</span>{/if}
          {#each detail.labels as label (label.name)}
            <span class="label" style="--label: #{label.color || '6b7280'}">{label.name}</span>
          {/each}
          <button class="open-btn" data-github-open on:click={() => BrowserOpenURL(detail?.url ?? '')}>{$t('github.openInBrowser')}</button>
        </div>
        {#if kind === 'prs'}
          <div class="view-switch" role="tablist">
            <button role="tab" aria-selected={view === 'discussion'} class:active={view === 'discussion'} data-github-tab="discussion"
              on:click={() => { view = 'discussion'; }}>{$t('github.discussion')}</button>
            <button role="tab" aria-selected={view === 'files'} class:active={view === 'files'} data-github-tab="files"
              on:click={showFiles}>{$t('github.files')} ({detail.changedFiles}) <span class="plus">+{detail.additions}</span> <span class="minus">−{detail.deletions}</span></button>
          </div>
        {/if}
      </div>

      {#if view === 'discussion'}
        <!-- svelte-ignore a11y-click-events-have-key-events a11y-no-static-element-interactions -->
        <div class="discussion" on:click={openLink} on:auxclick={openLink}>
          <article class="entry body-entry">
            {#if detail.body.trim()}
              <div class="markdown">{@html renderMarkdown(detail.body)}</div>
            {:else}
              <p class="github-note">{$t('github.noDescription')}</p>
            {/if}
          </article>
          {#each detail.discussion as entry, at (at)}
            <article class="entry">
              <header>
                <strong>{entry.author}</strong>
                {#if entry.kind === 'review'}<span class="badge review" data-review-state={entry.state}>{reviewLabel(entry.state, $t)}</span>{/if}
                <span class="when">{ago(entry.createdAt, $locale)}</span>
              </header>
              {#if entry.body.trim()}<div class="markdown">{@html renderMarkdown(entry.body)}</div>{/if}
            </article>
          {/each}
        </div>
      {:else}
        <div class="files-view">
          <div class="file-list">
            {#each files ?? [] as file (file.path)}
              <button class="file" class:active={file.path === openFile} data-github-file={file.path}
                on:click={() => { openFile = file.path; }}
                title={file.previousPath ? `${file.previousPath} → ${file.path}` : file.path}>
                <span class="file-path">{file.path}</span>
                <span class="plus">+{file.additions}</span> <span class="minus">−{file.deletions}</span>
              </button>
            {/each}
          </div>
          <div class="diff" data-github-diff>
            {#if diffError}
              <p class="github-error" role="alert">{diffError}</p>
            {:else if !files}
              <p class="github-note">{$t('github.loading')}</p>
            {:else if openPatch && !openPatch.patch}
              <p class="github-note" data-github-no-patch>{$t('github.noDiff')}</p>
            {:else if openPatch}
              <pre>{#each openPatchView.lines as line}<div class={line.type}>{line.text || ' '}</div>{/each}</pre>
              {#if openPatchView.cut}<p class="github-note" data-github-patch-cut>{$t('github.diffTruncated')}</p>{/if}
            {/if}
          </div>
        </div>
      {/if}
    {:else if repo}
      <p class="github-note select-hint">{$t('github.selectHint')}</p>
    {/if}
  </section>
</div>

<style>
  .github-body { flex: 1; height: 100%; min-height: 0; display: flex; gap: 12px; padding: 12px 16px 16px; box-sizing: border-box; }
  .github-list { width: 380px; flex-shrink: 0; display: flex; flex-direction: column; gap: 8px; min-height: 0; }
  .view-switch { display: flex; gap: 2px; }
  .scope-switch { display: flex; gap: 2px; flex-wrap: wrap; }
  .repo-count { display: flex; align-items: center; gap: 8px; }
  .repo-count-label { font-size: 11.5px; color: #a1a1aa; white-space: nowrap; }
  .repo-count :global(.select-wrapper), .repo-count :global(.select) { flex: 1; min-width: 0; }
  .scope-switch button {
    padding: 3px 9px; border-radius: 999px; border: 1px solid rgba(255, 255, 255, 0.1); background: transparent;
    color: #a1a1aa; cursor: pointer; font-size: 12px;
  }
  .scope-switch button.active { background: rgba(var(--accent-rgb), 0.18); border-color: rgba(var(--accent-rgb), 0.45); color: #e4e4e7; }
  .view-switch button {
    flex: 0 0 auto; padding: 5px 10px; border-radius: 6px; border: 0; background: transparent; color: #a1a1aa; cursor: pointer; font-size: 12.5px;
  }
  .view-switch button.active { background: rgba(var(--accent-rgb), 0.18); color: #e4e4e7; }
  .list-tools { display: flex; gap: 6px; align-items: center; }
  .state-select { flex: 1; }
  .tool-btn { display: flex; align-items: center; justify-content: center; width: 30px; height: 30px; border-radius: 6px;
    border: 1px solid rgba(255, 255, 255, 0.1); background: transparent; color: #a1a1aa; cursor: pointer; }
  .tool-btn:disabled { opacity: 0.4; cursor: default; }
  .search { padding: 6px 10px; border-radius: 6px; border: 1px solid rgba(255, 255, 255, 0.1); background: rgba(0, 0, 0, 0.25);
    color: #e4e4e7; font-size: 12.5px; }
  .rows { flex: 1; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; gap: 2px; }
  .row { display: flex; flex-direction: column; gap: 3px; padding: 7px 9px; border-radius: 6px; border: 1px solid transparent;
    background: transparent; color: #e4e4e7; text-align: left; cursor: pointer; }
  .row:hover { background: rgba(255, 255, 255, 0.04); }
  .row.selected { border-color: rgba(var(--accent-rgb), 0.45); background: rgba(var(--accent-rgb), 0.12); }
  .row-title { font-size: 13px; line-height: 1.35; }
  .num { color: #a1a1aa; }
  .row-meta { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; font-size: 11.5px; color: #a1a1aa; }
  .badge { padding: 0 7px; border-radius: 999px; font-size: 11px; line-height: 18px; border: 1px solid transparent; }
  .badge.state-open { color: #86efac; border-color: rgba(134, 239, 172, 0.4); }
  .badge.state-closed { color: #fca5a5; border-color: rgba(252, 165, 165, 0.4); }
  .badge.state-merged { color: #c4b5fd; border-color: rgba(196, 181, 253, 0.4); }
  .badge.state-draft { color: #a1a1aa; border-color: rgba(161, 161, 170, 0.4); }
  .badge.review { color: #93c5fd; border-color: rgba(147, 197, 253, 0.4); }
  .badge.review[data-review-state='APPROVED'] { color: #86efac; border-color: rgba(134, 239, 172, 0.4); }
  .badge.review[data-review-state='CHANGES_REQUESTED'] { color: #fca5a5; border-color: rgba(252, 165, 165, 0.4); }
  .badge.checks-success { color: #86efac; border-color: rgba(134, 239, 172, 0.4); }
  .badge.checks-failure { color: #fca5a5; border-color: rgba(252, 165, 165, 0.4); }
  .badge.checks-pending { color: #fde68a; border-color: rgba(253, 230, 138, 0.4); }
  .label { padding: 0 6px; border-radius: 999px; font-size: 10.5px; line-height: 17px; color: #e4e4e7;
    background: color-mix(in srgb, var(--label) 35%, transparent); border: 1px solid color-mix(in srgb, var(--label) 70%, transparent); }
  .github-error { color: #fca5a5; font-size: 12.5px; line-height: 1.45; margin: 4px 0; }
  .github-note { color: #a1a1aa; font-size: 12.5px; margin: 6px 0; }
  .select-hint { margin: auto; }
  .github-detail { flex: 1; min-width: 0; display: flex; flex-direction: column; border: 1px solid rgba(255, 255, 255, 0.08);
    border-radius: 8px; overflow: hidden; padding: 12px 14px; gap: 10px; }
  .detail-head { display: flex; flex-direction: column; gap: 8px; }
  .detail-head h3 { margin: 0; font-size: 15px; color: #f4f4f5; }
  .detail-meta { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; font-size: 12px; color: #a1a1aa; }
  .branch { font-family: var(--font-mono, ui-monospace, monospace); font-size: 11.5px; }
  .open-btn { margin-left: auto; padding: 3px 10px; border-radius: 6px; border: 1px solid rgba(var(--accent-rgb), 0.45);
    background: rgba(var(--accent-rgb), 0.12); color: #e4e4e7; cursor: pointer; font-size: 12px; }
  .plus { color: #86efac; }
  .minus { color: #fca5a5; }
  .discussion { flex: 1; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; gap: 10px; }
  .entry { border: 1px solid rgba(255, 255, 255, 0.07); border-radius: 8px; padding: 10px 12px; }
  .entry header { display: flex; align-items: center; gap: 8px; font-size: 12.5px; color: #e4e4e7; margin-bottom: 6px; }
  .when { color: #71717a; font-size: 11.5px; }
  .markdown { font-size: 13px; line-height: 1.55; color: #d4d4d8; overflow-wrap: anywhere; }
  .markdown :global(pre) { background: rgba(0, 0, 0, 0.35); padding: 8px 10px; border-radius: 6px; overflow-x: auto; }
  .markdown :global(code) { font-family: var(--font-mono, ui-monospace, monospace); font-size: 12px; }
  .markdown :global(a) { color: var(--accent-light); }
  .markdown :global(img) { max-width: 100%; }
  .markdown :global(h1), .markdown :global(h2), .markdown :global(h3) { font-size: 14px; margin: 10px 0 6px; color: #f4f4f5; }
  .files-view { flex: 1; min-height: 0; display: flex; gap: 10px; }
  .file-list { width: 280px; flex-shrink: 0; overflow-y: auto; display: flex; flex-direction: column; gap: 2px; }
  .file { display: flex; gap: 6px; align-items: center; padding: 5px 8px; border-radius: 6px; border: 0; background: transparent;
    color: #d4d4d8; cursor: pointer; font-size: 12px; text-align: left; }
  .file.active { background: rgba(var(--accent-rgb), 0.16); }
  .file-path { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; direction: rtl; text-align: left; }
  .diff { flex: 1; min-width: 0; overflow: auto; border-radius: 6px; background: rgba(0, 0, 0, 0.3); }
  .diff pre { margin: 0; padding: 8px 0; font-family: var(--font-mono, ui-monospace, monospace); font-size: 12px; line-height: 1.5; }
  .diff pre div { padding: 0 12px; white-space: pre; color: #d4d4d8; }
  .diff pre .add { background: rgba(34, 197, 94, 0.12); color: #bbf7d0; }
  .diff pre .remove { background: rgba(239, 68, 68, 0.12); color: #fecaca; }
  .diff pre .header { color: #93c5fd; }
  .diff pre .meta { color: #71717a; }
</style>
