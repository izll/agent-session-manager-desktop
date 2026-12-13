// The remote half of the commit history's branch list.
//
// Kept free of imports so the tests can load it directly.

/** The part of a backend GitRemoteBranch these helpers read. */
export interface RemoteBranchLike {
  remote: string;
  name: string;
}

export interface RemoteBranchGroup<T extends RemoteBranchLike> {
  remote: string;
  branches: T[];
}

/**
 * The branches per remote. The backend sends them newest first across all
 * remotes; grouping keeps that order inside each remote, and puts the remotes
 * in the order their newest branch came — the one most recently worked on
 * comes first, which is usually the one being looked for.
 */
export function groupByRemote<T extends RemoteBranchLike>(list: T[] | null | undefined): RemoteBranchGroup<T>[] {
  const groups: RemoteBranchGroup<T>[] = [];
  const byRemote = new Map<string, RemoteBranchGroup<T>>();
  for (const branch of list ?? []) {
    let group = byRemote.get(branch.remote);
    if (!group) {
      group = { remote: branch.remote, branches: [] };
      byRemote.set(branch.remote, group);
      groups.push(group);
    }
    group.branches.push(branch);
  }
  return groups;
}

/**
 * The branch's name under its remote's heading: "feature" for
 * "origin/feature". The remote's name is cut by its length, not at the first
 * slash — both may contain slashes.
 */
export function branchWithoutRemote(branch: RemoteBranchLike): string {
  const prefix = `${branch.remote}/`;
  return branch.name.startsWith(prefix) ? branch.name.slice(prefix.length) : branch.name;
}
