# Starting several stopped tabs at once

Owner's request (2026-12-19/21): when several tabs of a session are stopped, starting
should not mean one tab at a time — ask whether only the current tab, or let several
be chosen. Approved as proposed, including the fully stopped session.

## Today
- Session fully stopped and it has more than one tab: Start asks "Entire session" or
  "Current tab" (StartDialog). One tab: starts the session.
- Session running, current tab stopped: Start restarts that tab only, no question.

## Design
- **Running session, two or more stopped tabs** (the current one among them): Start asks
  "Only this tab" / "Choose…" / Cancel. One stopped tab: as today, no question.
- **Fully stopped session with several tabs:** the existing question gets a third
  option, "Choose…".
- **Choose…**: a checklist of the stopped tabs (all of them when the session is
  stopped), each with its name and agent, the current one marked "(this)", all ticked;
  "Start (N)" disabled at 0.
- **Starting the chosen ones**, one after another, through the paths a single tab
  takes today, so resume behaves the same:
  - stopped session: the first chosen tab starts the session with only that tab
    (`StartTabOnly`), the current tab first if it is chosen; the others then as a
    running session's stopped tabs (`RestartTab`);
  - running session: `RestartTab` for each.
  - One failing does not stop the rest; at the end one message names the tabs that did
    not start, with the reason.
- The dialog closes itself if the selected session or tab changes meanwhile (as the
  start question does today).

## Non-goals
- Choosing which tabs to stop; changing how a single tab resumes.

## Constraints
- New UI text in all 20 languages. No new backend method unless the frontend sequence
  cannot be made correct without one.
