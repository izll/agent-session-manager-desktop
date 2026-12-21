import { get } from 'svelte/store';
import { t } from '../i18n';
import { describeBackendError } from './backendError';
import { localizeAgentStates } from './gitOps';

/**
 * A git operation's failure in the user's language: the key translated as
 * every backend error is, and the busy guard's "(busy)"/"(waiting)" too.
 */
export function describeGitOpError(error: unknown): string {
  const translate = get(t);
  return describeBackendError(localizeAgentStates(error, {
    busy: translate('statistics.busy'),
    waiting: translate('statistics.waiting'),
  }));
}
