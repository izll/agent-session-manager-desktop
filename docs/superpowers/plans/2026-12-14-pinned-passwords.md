# Pinned Passwords Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Entries of any password source can be pinned; pinned ones come first in the picker in the order set in the manager.

**Architecture:** The `passwords` package stores an ordered `pinned` list in `passwords.json` and keeps it consistent on deletes; three App methods expose pin/unpin/reorder and `GetPasswords` returns the list. A pure TS helper orders the picker; the manager gets a Pinned section reusing the drag-and-arrows pattern of `ViewOrderEditor.svelte`.

**Tech Stack:** Go, Svelte 5 legacy mode, Wails v2, node --test.

**Spec:** `docs/superpowers/specs/2026-12-14-pinned-passwords-design.md`

## Global Constraints
- A pin holds `source`, `id`, `name` only — never a secret.
- New UI strings in all 20 locales (`frontend/src/lib/i18n/locales/*.json`), real translations, keys under `passwords.*`.
- Only the three named App methods are new exported App methods. Regenerate bindings (`/home/izll/go/bin/wails generate module -tags webkit2_41`, the node normalisation of `models.ts`, `chmod 0644`); only additions.
- Tests never touch the user's config, keyring, vaults or tmux.
- Checks: `go build ./... && go vet ./...`, `GOOS=windows go vet ./core/... ./session ./passwords`, `go test -race -count=1 ./...`, `cd frontend && npm run check` (0 errors), `npm test`.
- No commits (the owner commits on request).

## Review Focus
1. Two windows of the manager open, one reorders with a stale list → refused, nothing dropped (Task 1 test `TestReorderRefusesADifferentSet`).
2. Pinning the same entry twice → one pin, place kept (Task 1 `TestPinIsIdempotent`).
3. An entry renamed in its source (same id, new name) → the stored name follows the live one when listed (Task 1 `TestPinNameFollowsTheEntry`).
4. Search in the picker with pinned and unpinned matches → pinned matches first, in pin order (Task 2 test).
5. A pin of a locked source and of a missing entry → hidden in the picker, shown "locked"/"not found" in the manager (Task 2 `pinState` test).

---

### Task 1: Pins in the passwords package and the App (Go)

**Files:**
- Create: `passwords/pinned.go`, `passwords/pinned_test.go`
- Modify: `passwords/passwords.go` (config `Pinned []PinnedPassword \`json:"pinned,omitempty"\``; `DeleteLocal` drops its pin), `passwords/custom.go` (`DeleteCustom` drops the source's pins), `passwords/bitwarden_accounts.go` (`DeleteBitwardenAccount` drops the source's pins), `passwords_api.go`

**Interfaces — Produces:**
- `type PinnedPassword struct { Source string \`json:"source"\`; ID string \`json:"id"\`; Name string \`json:"name"\` }`
- `func (m *Manager) Pinned() []PinnedPassword` (a copy, in order)
- `func (m *Manager) Pin(source, id, name string) error` — appends; already pinned → no change (place kept, name updated); empty source/id → error.
- `func (m *Manager) Unpin(source, id string) error` — absent → no error.
- `func (m *Manager) ReorderPinned(order []PinnedPassword) error` — same set of (source,id) as stored, else `ErrPinnedChanged` (exported var, message "the pinned passwords changed; reopen the list").
- `List` updates a stored pin's Name when its entry is listed under a new name (saved only when something changed).
- All writes through `m.change(...)`.
- `PasswordList.Pinned []passwords.PinnedPassword \`json:"pinned"\``; App: `PinPassword(source, id, name string) error`, `UnpinPassword(source, id string) error`, `ReorderPinnedPasswords(order []passwords.PinnedPassword) error`.

- [ ] Step 1: tests in `passwords/pinned_test.go` (Manager on a temp path as the existing tests build it): `TestPinKeepsOrderAndSurvivesReload` (pin a, b, c → reopen manager on the same file → Pinned is a,b,c); `TestPinIsIdempotent` (pin a, b, a → a,b); `TestUnpin`; `TestReorderPinned` (c,a,b stored after reorder); `TestReorderRefusesADifferentSet` (missing one or an extra one → `errors.Is(err, ErrPinnedChanged)`, stored order unchanged); `TestDeletingALocalEntryUnpinsIt`; `TestDeletingACustomSourceUnpinsItsEntries` (pins of other sources kept); `TestPinNameFollowsTheEntry` (local entry pinned as "old", renamed via SaveLocal to "new", List → Pinned()[0].Name == "new"); `TestPinStoresNoSecret` (file bytes after pinning a local entry contain no password text).
- [ ] Step 2: `go test ./passwords -run 'Pin|Unpin|Reorder|Deleting'` → FAIL (undefined).
- [ ] Step 3: implement; Bitwarden-account delete drops pins whose Source is that account's source string.
- [ ] Step 4: same run → PASS; App methods + `PasswordList.Pinned`; `go test -race -count=1 ./...` green; bindings regenerated.

### Task 2: Picker order and the manager's Pinned section (frontend)

**Files:**
- Modify: `frontend/src/lib/utils/passwordPicker.ts`, `frontend/tests/` (the existing picker test file, or `pinnedPasswords.test.mjs`), `frontend/src/lib/components/Dialogs/PasswordPickerDialog.svelte`, `frontend/src/lib/components/Dialogs/PasswordManagerDialog.svelte`, 20 locales

**Interfaces — Consumes:** Task 1's methods and `pinned`. **Produces (passwordPicker.ts):**
- `type PinnedPassword = { source: string; id: string; name: string }`
- `pinKey(source: string, id: string): string`
- `orderWithPins(entries: PasswordEntry[], pinned: PinnedPassword[]): PasswordEntry[]` — pinned present entries first in pin order, the rest in their incoming order.
- `pinState(pin: PinnedPassword, entries: PasswordEntry[], lockedSources: string[]): 'ok' | 'locked' | 'not-found'`

- [ ] Step 1: tests: `orderWithPins` (pins c,a over a,b,c,d → c,a,b,d; a pin with no entry ignored); filtered-then-ordered (`orderWithPins(filterPasswords(...), pins)` keeps pinned matches first); `pinState` three cases.
- [ ] Step 2: `npm test` → FAIL.
- [ ] Step 3: picker: `shown = orderWithPins(filterPasswords(entries, query), pinned)`; a ☆/★ button at each row's end (click only, `stopPropagation` so it does not insert; `tabindex="-1"` so arrow/Enter flow is unchanged) calling Pin/Unpin then reloading the list. Manager: a "Pinned" section first — rows with drag handle and ↑/↓ buttons (pattern of `ViewOrderEditor.svelte`), name, source label (the dialog's existing `sourceLabel`), mark for `locked`/`not-found`, unpin button; reorder calls `ReorderPinnedPasswords`, on error reloads and shows it; own-list rows get the ☆/★ toggle. Empty state: one hint line ("Pin a password with ☆ in the list or when inserting one").
- [ ] Step 4: `npm test`, `npm run check` green; 20 locales.

### Final
- [ ] Full checks; dev and normal build; `asmgr-desktop-run` copy refreshed.
