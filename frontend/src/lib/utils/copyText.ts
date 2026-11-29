/**
 * Text copied from a terminal, made into the text that was meant.
 *
 * Claude Code lays out its own output: it wraps every paragraph at the pane's
 * width with real newlines, and starts every line with a two-space margin. A
 * copied answer arrived broken into screen-wide lines, each with two spaces in
 * front. The terminal cannot tell those newlines from real ones; their width can.
 *
 * The wrap is greedy: a line breaks where its next word would not have fitted.
 * So a newline is the wrap's when the line, a space and the next line's first
 * word would not have fitted in the pane — and the writer's when they would
 * have. Measured on a 220-column pane: every wrapped break passed that test, and
 * every real one failed it. List items, headings and blank lines are never
 * joined to the line before them, whatever its width.
 */

/** Columns a string takes in a terminal: two for wide characters, none for combining marks. */
export function displayWidth(text: string): number {
  let width = 0;
  for (const char of text) {
    const code = char.codePointAt(0) ?? 0;
    if ((code >= 0x0300 && code <= 0x036f) || code === 0x200b || code === 0xfe0f) continue;
    width += isWide(code) ? 2 : 1;
  }
  return width;
}

function isWide(code: number): boolean {
  return (
    (code >= 0x1100 && code <= 0x115f) ||
    (code >= 0x2e80 && code <= 0xa4cf && code !== 0x303f) ||
    (code >= 0xac00 && code <= 0xd7a3) ||
    (code >= 0xf900 && code <= 0xfaff) ||
    (code >= 0xfe30 && code <= 0xfe4f) ||
    (code >= 0xff00 && code <= 0xff60) ||
    (code >= 0xffe0 && code <= 0xffe6) ||
    (code >= 0x1f300 && code <= 0x1f64f) ||
    (code >= 0x1f900 && code <= 0x1f9ff) ||
    (code >= 0x20000 && code <= 0x3fffd)
  );
}

/** A line that starts something of its own: a list item, a heading, a quote, a tree. */
const STARTS_ITS_OWN = /^\s*(?:[-*+•·‣◦▪⏺⎿▎│├└]|\d+[.)]|#+)(?:\s|$)/;

/** A diff line's continuation, as Claude's diff view draws it: "+" or "-" right
 *  against the text. Joined, the marker would land in the middle of the code. */
const DIFF_CONTINUATION = /^\s*[+-]\S/;

/** Box drawing and blocks: frames are drawn to the full width, like a wrapped line. */
const FRAME = /[\u2500-\u259f]/;

function isFrame(line: string): boolean {
  const text = line.trim();
  return FRAME.test(text.charAt(0)) || FRAME.test(text.charAt(text.length - 1));
}

function indentOf(line: string): number {
  return line.length - line.trimStart().length;
}

/** True when the newline after `line` was the wrap's, not the writer's. */
function wrappedBefore(line: string, next: string, cols: number): boolean {
  if (!line.trim() || !next.trim() || STARTS_ITS_OWN.test(next)) return false;
  if (DIFF_CONTINUATION.test(next) || isFrame(line) || isFrame(next)) return false;
  const firstWord = next.trimStart().split(/\s/)[0];
  return displayWidth(line.trimEnd()) + 1 + displayWidth(firstWord) > cols;
}

/** True when `line` is one word filling the line, which the wrap broke mid-word. */
function brokenWord(line: string, cols: number): boolean {
  const text = line.trim();
  return !/\s/.test(text) && displayWidth(line.trimEnd()) >= cols;
}

/**
 * Joins the lines Claude Code wrapped, takes off the margin every line shares
 * (keeping indentation inside, as in code), and drops trailing spaces. `cols` is
 * the pane's width; without one, only the margin and trailing spaces go.
 */
export function cleanCopiedText(text: string, cols: number): string {
  if (!text) return text;
  const lines = text.split('\n').map((line) => line.replace(/\s+$/, ''));

  const joined: string[] = [];
  // For each joined line, the last screen line it was made of: the width test is
  // about the line as it stood on screen, not as joined so far.
  const lastOnScreen: string[] = [];
  for (const line of lines) {
    const at = joined.length - 1;
    if (cols > 0 && at >= 0 && wrappedBefore(lastOnScreen[at], line, cols)) {
      const glue = brokenWord(lastOnScreen[at], cols) ? '' : ' ';
      joined[at] += glue + line.trimStart();
      lastOnScreen[at] = line;
      continue;
    }
    joined.push(line);
    lastOnScreen.push(line);
  }

  const margin = Math.min(...joined.filter((line) => line.trim()).map(indentOf));
  if (!Number.isFinite(margin) || margin === 0) return joined.join('\n');
  return joined.map((line) => line.slice(Math.min(margin, indentOf(line)))).join('\n');
}

/**
 * The agents whose output is wrapped by the agent itself, measured on live panes:
 * Claude Code and Codex both break at the pane's width with a two-space margin.
 * Gemini, Cursor and Antigravity showed no wrapping of their own, and a shell's
 * lines are its programs' — the terminal joins what it wrapped itself.
 */
export const DEFAULT_COPY_CLEAN_AGENTS = ['claude', 'codex'];

/** Whether text copied from a tab running `agent` is cleaned. */
export function copyCleansFor(enabled: boolean, agents: readonly string[], agent: string | undefined): boolean {
  return enabled && !!agent && agents.includes(agent);
}
