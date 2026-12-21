// Reading the backend's answers to the git operations: switch, new branch,
// stash, merge (git_branch_ops.go, git_stash.go, git_merge.go).
//
// Kept free of imports so the tests can load it directly.

/** The text of an error as Wails hands it over, without its "Error: " prefix. */
export function rawError(error: unknown): string {
  const raw = String((error as { message?: string })?.message ?? error ?? '');
  return raw.replace(/^Error:\s*/, '').trim();
}

/** The key of a keyed backend error ("error.gitBranchExists"), else ''. */
export function errorKey(error: unknown): string {
  const text = rawError(error);
  return text.startsWith('error.') ? text.split('|')[0] : '';
}

/** The first value carried after the key, else ''. */
export function errorDetail(error: unknown): string {
  const text = rawError(error);
  const at = text.indexOf('|');
  return text.startsWith('error.') && at >= 0 ? text.slice(at + 1) : '';
}

/**
 * The files of a switch git refused because local changes would be
 * overwritten — the case "Stash and switch" is offered for. null for any
 * other failure. The list can be empty when git named no file.
 */
export function switchRefusal(error: string): string[] | null {
  if (errorKey(error) !== 'error.gitSwitchLocalChanges') return null;
  return errorDetail(error)
    .split(', ')
    .map((file) => file.trim())
    .filter((file) => file !== '');
}

export interface AgentStateWords {
  busy: string;
  waiting: string;
}

/**
 * The busy guard names the tabs it waited for as "Alpha › claude (busy)", in
 * English: the backend knows no language. This puts the state in the user's,
 * leaving everything else — the session and tab names — as it was.
 */
export function localizeAgentStates(error: unknown, words: AgentStateWords): string {
  const text = rawError(error);
  if (errorKey(text) !== 'error.gitAgentWorking') return text;
  return text
    .replace(/ \(busy\)(?=, |$)/g, ` (${words.busy})`)
    .replace(/ \(waiting\)(?=, |$)/g, ` (${words.waiting})`);
}
