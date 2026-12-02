/**
 * Comments on a diff's lines, sent to the tab's agent as one message — a review
 * written where the change is. Pure, so a test can reach it without the view.
 */

export type DiffComment = {
  file: string;
  /** The line's number on its side: the new file's, or the old one's for a removed line. */
  line: number;
  side: 'new' | 'old';
  /** The line itself, so the agent sees what is meant without counting. */
  code: string;
  text: string;
};

export type LineNumbers = { old: number | null; new: number | null };

/**
 * Numbers each line of a hunk from its header ("@@ -10,3 +20,4 @@"): a kept line has
 * both numbers, an added one only a new one, a removed one only an old one.
 */
export function hunkLineNumbers(header: string, lines: { type: string }[]): LineNumbers[] {
  const match = /^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@/.exec(header);
  if (!match) return lines.map(() => ({ old: null, new: null }));
  let oldLine = Number(match[1]);
  let newLine = Number(match[2]);
  return lines.map((line) => {
    if (line.type === 'add') return { old: null, new: newLine++ };
    if (line.type === 'remove') return { old: oldLine++, new: null };
    if (line.type === 'context') return { old: oldLine++, new: newLine++ };
    return { old: null, new: null };
  });
}

/** The comments as one message for the agent; empty when there are none. */
export function formatDiffComments(comments: DiffComment[]): string {
  if (!comments.length) return '';
  const parts = comments.map((comment) => [
    `${comment.file}:${comment.line}${comment.side === 'old' ? ' (removed line)' : ''}`,
    `> ${comment.code}`,
    comment.text,
  ].join('\n'));
  return ['Review comments on the diff:', '', parts.join('\n\n')].join('\n');
}
