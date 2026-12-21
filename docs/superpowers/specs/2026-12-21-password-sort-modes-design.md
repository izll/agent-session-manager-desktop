# Ordering the unpinned passwords

The owner's request (2026-12-21), after pinned passwords: the passwords that are not
pinned should be orderable too. Of the two ways offered — a manual order over every
entry (A) or a choosable sort for the rest (B) — the owner chose **B**.

## Design
- Pinned entries stay first, in their own order (unchanged). Below them, the rest in
  the chosen **sort mode**:
  - **Alphabetical** (default; today's order);
  - **Recently used** first, then alphabetical for never used;
  - **Most used** first (count, ties by recency), then alphabetical;
  - **By source**: grouped by source in an order the user sets (e.g. KeePassXC,
    Bitwarden (work), own list…), alphabetical inside each group; a source not in the
    stored order goes last.
- The same order in the picker, also while searching (pinned matches, then the rest
  of the matches in the mode).
- **Where it is set:** the password manager, under the Pinned section: a "Sort the
  rest" select; with "By source" a small list of the sources with ↑/↓ (and drag).
- **Usage** is recorded when a password is inserted successfully: per entry
  (`source`, `id`) the time of the last use and a count. Kept in `passwords.json`
  beside the pins, never a secret. *(My call)* At most 2000 entries kept, the least
  recently used dropped first; deleting an own-list entry, a custom source or a
  Bitwarden account drops its usage, as it drops its pins.
- Mode and source order are saved in `passwords.json` too, so they travel with the
  pins.

## Non-goals
- A manual order of the unpinned entries (approach A).
- Syncing usage between machines.

## Calls made (for the owner to check)
- Usage counts only real inserts (not opening the picker or selecting a row).
- Alphabetical stays the default; nothing changes until a mode is chosen.
- The usage list is capped at 2000 entries.
