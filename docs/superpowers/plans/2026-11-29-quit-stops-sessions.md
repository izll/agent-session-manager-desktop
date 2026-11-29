# Kilépéskor a munkamenetek leállítása – megvalósítási terv

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Cél:** kilépéskor a program megkérdezi, leállítsa-e a munkameneteket. Igen esetén pontosan az az állapot jöjjön létre, mint a gép újraindítása után: a helyi munkamenetek nem futnak, és a következő induláskor a program felajánlja az újranyitásukat a futott füleikkel együtt (vagy magától újranyitja, ha úgy van beállítva).

**Spec:** a user kérése (2026-11-29): „szeretném, hogy ha kilépéskor megkérdezze-e hogy bezárja -e a claude sessionöket és ha igen, akkor ugye azt az állapotot kell elérni, mint gép induláskor”.

**Architektúra:**
- `OnBeforeClose` → `a.beforeClose`:
  - Ha a beállítás „kérdezzen”, és fut helyi munkamenet, a bezárást megállítja, és `app:quit-requested` eseményt küld.
  - A dialógusból `QuitApp(stop, remember)` jön vissza, ez állítja le a munkameneteket, majd kilép.
- Leállítás projektenként, a másik ablak által zárolt projektek kivételével:
  1. friss „mi futott” feljegyzés (`recordRunning`);
  2. a stop megjelölése a `runningStops`-ban, hogy egy épp futó poll ne írja vissza;
  3. `StopContext` (ez elmenti a Codex resume-azonosítókat és a fülek mappáit);
  4. `UpdateInstanceForProject`;
  5. a feljegyzésben a tmux-azonosító törlése (`MarkLostToQuit`): azonosító nélkül a `JudgeInterruption` „megszakadt”-nak ítél, akkor is, ha a tmux-szerver tovább él.

## Global Constraints
- Csak a helyi munkamenetek: a szerveren futók tovább futnak, ahogy a gép újraindítása után is.
- Egy másik élő ablak (más pid) által zárolt projekthez nem nyúl.
- A háttérparancsok (`asm_bg_`) futva maradnak: nem munkamenetek.
- Beállítás: `quit_stops_sessions` – „” (kérdezzen, alapérték), „stop”, „keep”.
- Minden új szöveg mind a 20 nyelven. Commit csak kérésre.

## Review Focus
1. Kilépés közben futó poll: nem írhatja vissza a tmux-azonosítót.
2. A tmux-szerver tovább él (a user saját munkamenetei miatt): a leállított munkamenetet a következő induláskor akkor is fel kell ajánlani.
3. Nincs futó helyi munkamenet: nincs dialógus, a program egyből kilép.
4. Egy tmux-hívás lefagy: a kilépés legfeljebb munkamenetenként `TmuxCommandTimeout` ideig tart.
5. Headless (`--serve`) mód: nincs ablak, nincs bezárási kérdés.

### Task 1: Go – döntés, leállítás, feljegyzés, beállítás
Tesztek:
- `TestQuitStopsLocalSessionsSoTheyAreOfferedAgain` (izolált tmux, közben egy másik munkamenet életben tartja a szervert);
- `TestQuitLeavesServerSessionsAlone`;
- `TestProjectsToCloseOnQuit` (zárolás: saját pid igen, más élő pid nem);
- `TestQuitDecision`;
- `TestMarkLostToQuit`;
- `TestQuitStopsSessionsSettingRoundTrip`.

### Task 2: Felület – kérdés, beállítás
- `QuitDialog.svelte`: a futó munkamenetek száma, „Leállítás és kilépés”, „Kilépés, fussanak tovább”, „Mégse”, és egy „Ne kérdezze többet” jelölő.
- A Beállításokban egy „Kilépéskor” választó.
- Böngészős teszt saját fixture-rel.
