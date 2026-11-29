/**
 * What closing the app asks. Every way of closing asks once: with sessions running
 * on this computer and the quit setting on "ask", the session question is that
 * confirmation; otherwise the plain one, after which the setting decides whether
 * the sessions are stopped. Not knowing (no answer from the app) is the plain
 * question, stopping nothing.
 */

export type QuitPlan = { running: number; mode: string };

export type QuitStep = { ask: 'sessions' } | { ask: 'confirm'; stop: boolean };

export function quitFlow(plan: QuitPlan | null | undefined): QuitStep {
  if (!plan) return { ask: 'confirm', stop: false };
  if (plan.running > 0 && !plan.mode) return { ask: 'sessions' };
  return { ask: 'confirm', stop: plan.running > 0 && plan.mode === 'stop' };
}
