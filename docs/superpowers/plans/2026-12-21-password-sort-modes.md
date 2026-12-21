# Password Sort Modes Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans. Steps use checkbox (`- [ ]`) syntax.

**Goal:** The unpinned passwords follow a chosen sort mode: alphabetical, recently used, most used, or by source in a user-set source order.
**Architecture:** `passwords` stores usage, mode and source order in `passwords.json` beside the pins; `InsertPassword` records a use after a successful paste; a pure TS function orders the picker; the manager sets mode and source order.
**Tech Stack:** Go, Svelte 5 legacy mode, Wails v2, node --test.
**Spec:** `docs/superpowers/specs/2026-12-21-password-sort-modes-design.md`

## Global Constraints
- Nothing secret stored: usage is `{source, id, last (RFC 3339), count}`.
- Every write through the Manager's locked re-read-then-save path (`changeIf` in passwords/pinned.go / passwords.go).
- New strings in all 20 locales after the last `passwords.pin*` key; bindings only additions/changes you make (regenerate + normalise + chmod 0644).
- Tests never touch the user's config, keyring, vaults or tmux.

## Review Focus
1. Pinned entries never appear twice and stay first in every mode, also with a search.
2. A source missing from the stored source order (a new Bitwarden account) → last, not hidden.
3. Usage cap: the 2001st distinct entry drops the least recently used one.
4. A failed insert (paste error, cancelled) records no use.
5. Deleting an own-list entry / custom source / Bitwarden account drops its usage (like its pins).

### Task 1: Go
**Files:** Create `passwords/usage.go`, `passwords/usage_test.go`; modify `passwords/passwords.go` (config `Usage []PasswordUse \`json:"usage,omitempty"\``, `SortMode string \`json:"sort_mode,omitempty"\``, `SourceOrder []string \`json:"source_order,omitempty"\``; deletes drop usage), `passwords/custom.go`, `passwords/bitwarden_accounts.go`, `passwords_api.go`, `passwords_api_test.go`.
- `type PasswordUse struct { Source, ID, Last string; Count int }` (json `source`, `id`, `last`, `count`).
- `func (m *Manager) RecordUse(source, id string, at time.Time) error` — count+1, last=at; cap 2000 (drop oldest `Last`).
- `func (m *Manager) Usage() []PasswordUse`; `SortMode() string` (`"alpha"` when empty/unknown); `SetSortMode(mode string) error` (only `alpha|recent|frequent|source`, else error key `error.passwordSortMode`); `SourceOrder() []string`; `SetSourceOrder(order []string) error` (no duplicates, else error).
- App: `PasswordList` gains `usage`, `sortMode`, `sourceOrder`; methods `SetPasswordSortMode(mode string) error`, `SetPasswordSourceOrder(order []string) error`; `InsertPassword` calls `RecordUse` only after `PasteSecretToWindow` returned nil (a RecordUse error is logged, not returned).
- [ ] Tests first: `TestRecordUseCountsAndKeepsTheLatest`, `TestUsageIsCapped`, `TestSortModeDefaultsAndRejectsUnknown`, `TestSourceOrderRejectsDuplicates`, `TestDeletingDropsUsage` (local entry, custom source, Bitwarden account), `TestUsageStoresNoSecret`, App-level `TestAFailedInsertRecordsNoUse` and `TestAnInsertRecordsAUse` (use the existing InsertPassword test seams) → FAIL → implement → PASS; `go test -race -count=1 ./...`.

### Task 2: Frontend
**Files:** modify `frontend/src/lib/utils/passwordPicker.ts`, `PasswordPickerDialog.svelte`, `PasswordManagerDialog.svelte`, 20 locales; tests `frontend/tests/pinnedPasswords.test.mjs` (or a new `passwordSort.test.mjs`).
- `type SortMode = 'alpha' | 'recent' | 'frequent' | 'source'`; `orderPasswords(entries, pinned, mode, usage, sourceOrder): PasswordEntry[]` — pinned present entries first in pin order, then the rest: alpha = name (case-insensitive); recent = `last` desc, never-used after in alpha; frequent = `count` desc, ties `last` desc, never-used after in alpha; source = by index in `sourceOrder` (unknown sources last, in their alphabetical source label order), alpha inside. Replace `orderWithPins` use in the picker with it (keep `orderWithPins` if other code uses it).
- Manager: under the Pinned section a "Sort the rest" `<Select>` (appendTo body where supported) saving via `SetPasswordSortMode`; when `source`, a list of the present sources (labels as the dialog shows them) with ↑/↓ and drag (pattern of the Pinned list), saved via `SetPasswordSourceOrder`, saves queued like the pin moves.
- [ ] Tests first for `orderPasswords` (each mode; Review Focus 1, 2; search then order) → FAIL → implement → PASS; `npm run check` 0 errors, `npm test` green.
