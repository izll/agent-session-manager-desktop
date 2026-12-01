# Pull requestek és issue-k: két gomb, választható hely, számok – megvalósítási terv

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Cél:** a GitHub-olvasó két külön belépési pontot kap, egyet a pull requesteknek és egyet az issue-knak. Hogy hol jelennek meg, az választható:
- **balra, a nézetsávban (alapértelmezés):** két nézetként a Terminál, a Jegyzetek, a Feladatok, a Fájlok és a Diff mellett;
- **jobbra:** két ikongombként, amelyek ablakban nyílnak.

Mindkét belépési pont mutatja a nyitott elemek számát; ez kikapcsolható.

**Spec:** a user kérése (2026-12-01): „én ezt választhatóvá tenném hogy balra a fülekhez (terminál/diff/issue/request/jegyzetet stb és ez legyen a defautl) vagy jobbra a kis gombokhoz kerüljön, de mindenképp két gombra szedném és számokkal is jelölném, hogy miből mennyi de ez is legyen kapcsolható”.

**Architektúra:**
- **`GitHubReader.svelte`:** a lista és a részletek; a `kind` prop rögzíti, hogy PR-okat vagy issue-kat mutat.
  - A `GitHubDialog` ezt csomagolja ablakba.
  - A nézetpanel közvetlenül használja, ugyanúgy, mint a Fájlokat.
- **Nézetsorrend:** a `prs` és az `issues` új nézetazonosító (a TS és a Go oldalon is). Egy régi, elmentett sorrend a végére kapja őket.
- **Mikor látszik:** mindkét helyen csak akkor, ha a fül repója GitHubon van (`GitHubRepoOfTab`, fülváltáskor).
- **Számok:**
  - `GitHubOpenCounts(repo)`: egy `gh repo view --json pullRequests,issues` hívás. Ez csak a nyitottakat számolja.
  - A háttér repónként 2 percig gyorsítótárazza.
  - A felület fülváltáskor kéri, és amíg látszik, 5 percenként újra.
- **Beállítások:**
  - `githubPlacement`: „” a nézetsáv, „icons” a jobb oldal;
  - `githubHideCounts`: a számok elrejtése.
  - A Terminál fülön, a „Nézetsáv és állapotsáv” részben.

## Global Constraints
- Alapértelmezés: a nézetsáv, a számok bekapcsolva.
- Nem GitHubos fülön nincs se nézet, se gomb.
- Ha a számot nem sikerül lekérni (nincs `gh`, nincs bejelentkezés), a gomb ott marad szám nélkül.
- Mind a 20 nyelv. Commit csak kérésre.

## Review Focus
1. Egy PR- vagy issue-nézet van nyitva, és a user átvált egy nem GitHubos fülre, vagy átállítja a helyet „jobbra”: a terminál jelenjen meg, ne egy üres panel.
2. Gyors fülváltás: egy késve érkező repó- vagy számválasz ne a másik fülre kerüljön.
3. A nézetléptetés (Ctrl+PgUp/PgDn) hagyja ki a nem látható nézeteket.
4. Egy régi, elmentett nézetsorrend nem tartalmazza az új nézeteket: a végére kerüljenek.
5. 0 nyitott elem: a 0 is látszódjon, mert ez is információ.
