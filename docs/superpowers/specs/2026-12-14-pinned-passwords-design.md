# Pinned passwords, in the user's own order

The owner's request (2026-12-14): the order of the passwords offered when one is
inserted into a tab should be settable — set in the password manager, not in the
picker. They keep passwords in all three kinds of source: the app's own list,
KeePassXC and Bitwarden.

## Intent
Today the picker lists every entry of every open source in one alphabetical list.
With three sources and a Bitwarden vault that may hold hundreds of items, the few
passwords used daily are found by typing each time. The owner wants those in front,
in an order they choose.

## Goals
- Any entry of any source can be **pinned**; the pinned ones come first in the
  picker, in the order set in the manager; everything else follows as today
  (alphabetical).
- The manager has a **Pinned** section at the top: drag to reorder, unpin.
- Pinning from the picker (☆ on the row) and from the manager's own-list rows.

## Non-goals
- Ordering the unpinned entries, or the sources themselves (approaches A and B).
- Syncing the pins between machines.

## Anti-goals
- No secret leaves its source: the pin keeps the source, the id and the name only.
- A locked or failing source does not lose its pins.

## Approaches
- A — one order over every entry, all draggable: unworkable with hundreds of items.
- B — an order per source, and of the sources: the same problem per block.
- **C — pinned entries first, in the user's order; the rest alphabetical** (picked
  by the owner).

## Design
- **Identity:** a pin is `{source, id, name}`. Stable ids exist for each source:
  the own list's id, the KeePassXC entry path, the Bitwarden item id, the custom
  source's line. A KeePassXC entry renamed or moved is a new entry (its old pin is
  then unmatched — see below).
- **Storage:** an ordered `pinned` list in `passwords.json`, beside `local`,
  written through the Manager like the rest of the file. *(My call)* The name is
  stored so the manager can show a pin of a locked source; names are not secrets.
- **Picker:** the pinned entries that are present now (source open, entry listed)
  first, in the stored order, then the rest as today. With a search, the matches
  keep that rule: pinned matches first. Each row gets a ☆/★ toggle (click only;
  the keyboard flow of the picker is unchanged).
- **Manager:** a "Pinned" section above the sources: one row per pin with a drag
  handle, the name, the source's label, and an unpin button. A pin whose source is
  locked shows "locked"; one whose source is open but has no such entry shows "not
  found" — kept, not dropped, until the user unpins it (a rename in a vault should
  not silently lose the place). The own list's rows get the ☆/★ toggle too.
- **Deleting** an own-list entry removes its pin; deleting a custom source or a
  Bitwarden account removes the pins of that source.
- **Backend:** `PasswordList` gains `pinned` (the stored list, in order). New
  methods: `PinPassword(source, id, name string) error`,
  `UnpinPassword(source, id string) error`,
  `ReorderPinnedPasswords(order []PinnedPassword) error` (the same set, new order;
  anything else is refused so a stale dialog cannot drop or add pins).

## Constraints
- New UI text in all 20 languages; Wails bindings regenerated and normalised.
- Tests never touch the user's config, keyring or vaults.

## Calls made in writing this (for the owner to check)
- The pin stores the entry's name, in `passwords.json`.
- A pin whose entry is gone is kept and shown as "not found", not removed by itself.
- Pinning from the picker is by mouse; the picker's keys stay as they are.

## Left to the builder
- How the drag is done (the app's existing reorder pattern if there is one), and a
  keyboard way to move a row.
- The exact look of the ☆/★ toggle and the "locked"/"not found" marks.
