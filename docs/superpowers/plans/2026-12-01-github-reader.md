# Pull requestek és issue-k olvasása – megvalósítási terv

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Cél:** a program felületén olvashatók legyenek a fül repójának pull requestjei és issue-i: lista szűréssel és kereséssel, a kiválasztott elem leírása, hozzászólásai, PR-nál a review-k, a módosított fájlok és a diff.

**Spec:** a user kérése (2026-12-01): „a pull requestek olvasására és az issue-k olvasására kérek szépen felületeket”. Csak olvasás.

**Architektúra:**
- A repó a fül mappájának `origin` remote-jából jön, a fül gépén (szerveren is, a meglévő `gitOutputOn` úton).
- A `gh` mindig ezen a gépen fut, a user saját bejelentkezésével, `-R owner/repo`-val, shell nélkül.
- A háttér a `gh` JSON-válaszát szűkíti a felületnek: a listában csak a hozzászólások száma szerepel.
- A felület egy saját, maximalizálható ablak („GitHub”): a fejléc jobb oldali ikonsorából nyílik, a kapcsolt mappák gombja mellől.

## Global Constraints
- Csak olvasás: semmilyen írási `gh` parancs.
- A repó azonosítója csak `owner/repo` alakú lehet, a szám csak pozitív egész, az állapot csak open, closed, merged vagy all; különben a `gh` el sem indul.
- Ha a `gh` hiányzik vagy nincs bejelentkezve, érthető hibaüzenet jelenjen meg, ne nyers kimenet.
- A szövegek (leírás, hozzászólás) a meglévő, tisztító `renderMarkdown`-on át jelennek meg.
- Minden új szöveg mind a 20 nyelven. Commit csak kérésre.

## Review Focus
1. Nem GitHub-os remote (GitLab, saját szerver), vagy nincs `origin`: üzenet, ne hiba.
2. SSH-alias host (`git@github.com-work:owner/repo.git`): ezt is GitHubnak kell felismerni.
3. Hosszú PR-diff (több ezer sor): a felület ne fagyjon le (a diffet fájlonként kell mutatni).
4. Rossz vagy lassú hálózat: időkorlát, és a hiba a felületen jelenjen meg.
5. Markdown a szövegben (HTML, kép, link): tisztított megjelenítés, a linkek böngészőben nyílnak.

### Task 1: Go – repó, lista, részlet, diff
- `parseGitHubRepo`, `GitHubRepoOfTab`, `ListPullRequests`, `ListIssues`, `GetPullRequest`, `GetIssue`, `GetPullRequestDiff`.
- A `runGh` cserélhető a tesztekben.
- Tesztek: remote-alakok; az argumentumok pontosan; a hibák lefordítása; a rossz bemenet elutasítása `gh`-hívás nélkül; a lista szűkítése.

### Task 2: Felület
- `GitHubDialog.svelte`: PR- és issue-fül, állapotszűrő, keresés, frissítés, lista és részletek. PR-nál fülek: leírás, hozzászólások, fájlok és diff. Megnyitás böngészőben.
- Ikongomb a fejlécben.
- Böngészős teszt saját fixture-rel.
