/**
 * How the status bar shows the tab's model. Highlighted by default, in its family's
 * colour, as the model is something to keep an eye on; or plain text, or not at all.
 */

export type ModelDisplay = 'highlight' | 'plain' | 'off';

export type ModelFamily = 'opus' | 'fable' | 'sonnet' | 'haiku' | 'gpt' | 'other';

export function normalModelDisplay(stored: string | undefined): ModelDisplay {
  return stored === 'plain' || stored === 'off' ? stored : 'highlight';
}

/** The model's family, from an id ("claude-opus-5-5") or a /model name ("Opus 5.5"). */
export function modelFamily(model: string): ModelFamily {
  const name = model.toLowerCase();
  for (const family of ['opus', 'fable', 'sonnet', 'haiku'] as const) {
    if (name.includes(family)) return family;
  }
  return /\bgpt|codex|^o\d/.test(name) ? 'gpt' : 'other';
}

export type EffortLevel = 'low' | 'medium' | 'high' | 'xhigh' | 'max' | 'auto' | 'other';

/**
 * Where an effort sits on the status bar's heat scale. Claude Code says low … max or
 * auto; Codex minimal … xhigh. A word not known here stays uncoloured: a guessed
 * colour would claim more than the log says.
 */
export function effortLevel(effort: string): EffortLevel {
  const word = effort.trim().toLowerCase();
  switch (word) {
    case 'none':
    case 'minimal':
    case 'low':
      return 'low';
    case 'medium':
    case 'high':
    case 'xhigh':
    case 'max':
    case 'auto':
      return word;
    default:
      return 'other';
  }
}
