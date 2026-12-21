# Start Several Tabs Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans. Steps use checkbox (`- [ ]`) syntax.

**Goal:** Start chosen stopped tabs together, in a running or a stopped session.
**Architecture:** Pure helpers decide which tabs are stopped and in which order they start; StartDialog gains the "Choose…" list; App.svelte/TabBar route Start through one question.
**Tech Stack:** Svelte 5 legacy mode, TypeScript, node --test.
**Spec:** `docs/superpowers/specs/2026-12-21-start-several-tabs-design.md`

## Global Constraints
- Same per-tab paths as today (`startTabOnly`, `restartTab` from stores/sessions.ts); no backend change expected.
- New strings in all 20 locales after the last `start.*` key; `npm run check` 0 errors, `npm test` green.
- Do not touch core/tabmodel, session/gemini_session_detect.go (other work in progress), passwords, git files.

## Review Focus
1. Current tab not ticked in a stopped session → the first ticked tab starts the session, not the current one.
2. A tab failing midway → the rest still start; one message names the failed ones.
3. Selection changes while the dialog is open → dialog closes, nothing starts.
4. Only one stopped tab in a running session → no question (today's behaviour).
5. The main window (index 0) stopped while followed tabs run → listed like any other stopped tab.

### Task 1: helpers
**Files:** Create `frontend/src/lib/utils/startTabs.ts`, `frontend/tests/startTabs.test.mjs`.
- `type StartableTab = { index: number; name: string; agent: string; current: boolean }`
- `stoppedTabs(session, liveWindows, currentIdx): StartableTab[]` — running session: its stopped tabs (main window via `mainWindowStopped`, followed ones via their stopped state, a `Dead` live window); stopped session: every tab.
- `startOrder(chosen: number[], currentIdx: number): number[]` — current first if chosen, then ascending.
- `needsQuestion(session, stopped: StartableTab[]): 'none' | 'running' | 'stopped'`.
- [ ] tests for the five Review Focus cases that the helpers own (1, 4, 5 and ordering) → FAIL → implement → PASS.

### Task 2: dialog and wiring
**Files:** Modify `StartDialog.svelte` (third option "Choose…" and the checklist view; `export let tabs: StartableTab[]`; new event `startTabs: number[]`; mode prop for running/stopped wording), `App.svelte` (`handleStart` asks for a stopped session with several tabs as today plus "Choose…"; a handler that starts the chosen tabs in `startOrder` — stopped session: first via `startTabOnly`, rest via `restartTab`; running: `restartTab` each; collects failures and shows one error), `TabBar.svelte` (`handleStartStop`: when the current tab is stopped and `stoppedTabs` has ≥2, dispatch the question instead of restarting directly), 20 locales.
- [ ] source-level tests in the repo's style: the TabBar path asks when ≥2 stopped; failures are collected (a loop with try/catch, one message); the dialog closes on selection change (existing guard covers the new target) → FAIL → implement → PASS; `npm run check`, `npm test` green.
