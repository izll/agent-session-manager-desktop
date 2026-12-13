/**
 * The New Session dialog's repository steps, put into words.
 *
 * Pure, with the translator passed in, so the wording can be tested against
 * the real English text without the app's stores.
 */

export interface RepositoryStepLike {
  step: string;
  done: boolean;
  error: string;
}

export interface RepositorySetupLike {
  path?: string;
  steps: RepositoryStepLike[] | null;
  remoteUrl?: string;
}

export type Translate = (key: string, params?: Record<string, string | number>) => string;

/**
 * A folder's name as GitHub takes it: accents dropped ("új projekt" →
 * "uj-projekt"), every run of anything else a dash, no dash or dot at either
 * end. The same rules as safeRepoName in new_repository.go, so the default the
 * dialog offers is one the backend accepts.
 */
export function safeRepoName(name: string): string {
  return name
    .normalize('NFD')
    .replace(/\p{Mn}/gu, '')
    .replace(/[^A-Za-z0-9._-]+/g, '-')
    .replace(/^[-.]+|[-.]+$/g, '');
}

/** An owner or repository name GitHub takes — the backend's own check, so the
 *  dialogs can hold the button back instead of sending a name to be refused. */
export function validGitHubName(name: string): boolean {
  return /^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$/.test(name);
}

/** The last part of a path, on either separator. */
export function folderNameOf(path: string): string {
  const parts = path.replace(/[/\\]+$/, '').split(/[/\\]/);
  return parts[parts.length - 1] || '';
}

const stepLabels: Record<string, string> = {
  folder: 'repoSetup.stepFolder',
  init: 'repoSetup.stepInit',
  commit: 'repoSetup.stepCommit',
  publish: 'repoSetup.stepPublish',
  push: 'repoSetup.stepPush',
};

/**
 * What the steps did, for the notice shown once the session is made.
 *
 * ok is false when a step failed; the session exists either way. The message
 * names each failed step with its reason and says how to finish: a publish
 * that failed is retried from "Publish to GitHub…" in the branch menu, a push
 * from the branch badge's push. Empty when there is nothing worth saying.
 */
export function describeSetup(result: RepositorySetupLike | null | undefined, tr: Translate): { ok: boolean; message: string } {
  const steps = result?.steps ?? [];
  const failed = steps.filter(step => !step.done);
  const parts = failed.map(step => tr('repoSetup.notDone', {
    step: tr(stepLabels[step.step] ?? step.step),
    error: stepError(step.error, tr),
  }));

  const publish = steps.find(step => step.step === 'publish');
  const push = steps.find(step => step.step === 'push');
  if (publish && !publish.done) {
    parts.push(tr('repoSetup.publishLater', { action: tr('publishRepo.menuItem') }));
  } else if (push && !push.done) {
    parts.push(tr('repoSetup.pushLater'));
  } else if (publish?.done) {
    if (result?.remoteUrl) parts.push(tr('repoSetup.published', { url: result.remoteUrl }));
    if (!push) parts.push(tr('repoSetup.nothingPushed'));
  }
  return { ok: failed.length === 0, message: parts.join(' ') };
}

/** A step's error in words: a backend key translated, its values filled in;
 *  anything else as the backend sent it. */
function stepError(error: string, tr: Translate): string {
  if (!error.startsWith('error.')) return error;
  const [key, ...values] = error.split('|');
  const text = tr(key);
  if (text === key) return values.length > 0 ? `${key}: ${values.join(' ')}` : key;
  return values.reduce((message, value, index) => message.split(`{${index}}`).join(value), text);
}
