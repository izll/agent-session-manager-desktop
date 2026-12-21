// What the Diff view's commit box commits, and when it may.
//
// Kept free of imports so the tests can load it directly.

export interface CommitFile {
  path: string;
  /** Set for a rename: where the file was. */
  oldPath?: string;
}

/** Every file ticked: the list is what the agent changed, and the usual
 *  commit is all of it. */
export function defaultTicks(files: { path: string }[]): Set<string> {
  return new Set(files.map((file) => file.path));
}

/**
 * The ticked files of a list that refreshes under the box. What is kept is the
 * user's unticking, not the ticks: a file that appears later is ticked like
 * the rest were, and one that went away drops out.
 */
export function tickedFiles(files: { path: string }[], unticked: Set<string>): Set<string> {
  const ticked = defaultTicks(files);
  for (const path of unticked) ticked.delete(path);
  return ticked;
}

/**
 * Whether the commit button may be pressed. A message always; outside a merge
 * at least one ticked file; during one, no file still conflicted — the merge
 * is committed whole, and the ticks are not shown.
 */
export function canCommit(message: string, ticked: Set<string>, merging: boolean, conflicted: number): boolean {
  if (message.trim() === '') return false;
  if (merging) return conflicted === 0;
  return ticked.size > 0;
}

/**
 * The paths to send for the ticked files, in list order. A rename sends both
 * sides: committed alone, the new path would leave the old one's deletion
 * behind, uncommitted.
 */
export function commitPaths(files: CommitFile[], ticked: Set<string>): string[] {
  const paths: string[] = [];
  for (const file of files) {
    if (!ticked.has(file.path)) continue;
    paths.push(file.path);
    if (file.oldPath && file.oldPath !== file.path) paths.push(file.oldPath);
  }
  return paths;
}
