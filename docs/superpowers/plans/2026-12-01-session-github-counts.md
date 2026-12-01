# GitHub-számok a munkamenet-listában – megvalósítási terv

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Cél:** munkamenetenként bekapcsolható, hogy a bal oldali listában megjelenjen a nyitott pull requestek és issue-k száma. Két helyen állhat:
- a fülek státuszsoraiban, mindegyikben a saját repójáé;
- a munkamenet saját sorában, a fülek különböző repóinak összegeként. Ennek akkor van értelme, ha egy munkamenet több repóban dolgozik.

**Spec:** a user kérése (2026-12-01): „esetleg jó lenne tudni bekapcsolni is sessionönként, hogy a session listában megjelenjen a státusz sorában az issue szám és azt is jó lenne tudni állítani, hogy mondjuk ott ne jelenjen meg, de a csoport session sorában igen összeadva”. Válaszok:
- **Hely:** választható (ki / fülsorokban / a munkamenet sorában összeadva).
- **Számok:** PR és issue is.
- **Kapcsoló:** a jobbklikk-menüből, alapból ki.

**Architektúra:**
- **Mező:** `Instance.GitHubCounts` („” / „tabs” / „session”). Beállítása: `SetSessionGitHubCounts(sessionID, mode, expectedProjectID)`. A `SessionInfo.githubCounts` viszi a felületre.
- **Repók:** a `GitHubReposOfSession(sessionID) map[int]string` fülenként megadja a GitHubos repót (`GitHubRepoOfTab`).
- **Frissítés:**
  - a `sessionGitHub.ts` store a bekapcsolt munkamenetek repóit tölti be: amikor változik a munkamenet beállítása vagy a fülei, és 5 percenként;
  - a számok a közös `githubOpenCounts` store-ból jönnek (repónként egy `gh` hívás, 2 perc gyorsítótár).
- **Összegzés:** tiszta függvények (`sessionTotals`, `tabCounts`); egy repó csak egyszer számít.

## Global Constraints
- Alapból ki: kikapcsolt munkamenetért nem fut `gh`.
- A globális „Nyitott elemek száma” kikapcsolása itt is elrejti a számokat.
- Mind a 20 nyelv. Commit csak kérésre.

## Review Focus
1. Két fül ugyanabban a repóban: az összegben egyszer számít.
2. Leállított munkamenet „fülsorokban” módban: nincs státuszsor, így nincs szám. Ez várt viselkedés, de dokumentálni kell.
3. Nem GitHubos fül vagy egy sikertelen számlálás: az a fül nem kap jelvényt, a többi igen.
4. Sok bekapcsolt munkamenet ugyanazzal a repóval: repónként egyetlen `gh` hívás.
