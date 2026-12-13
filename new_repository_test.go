package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/izll/agent-session-manager-desktop/core/projectgate"
	"github.com/izll/agent-session-manager-desktop/session"
)

// isolatedGitHome gives git a home of its own for the test: the user's global
// and system configuration, and any identity in the environment, cannot reach
// it. gitconfig is the global configuration the test wants.
func isolatedGitHome(t *testing.T, gitconfig string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	for _, name := range []string{"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL", "EMAIL"} {
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte(gitconfig), 0o600); err != nil {
		t.Fatal(err)
	}
	return home
}

const testGitIdentity = "[user]\n\tname = Test\n\temail = test@example.com\n"

func stepsOf(result RepositorySetupResult) map[string]RepositoryStep {
	steps := map[string]RepositoryStep{}
	for _, step := range result.Steps {
		steps[step.Step] = step
	}
	return steps
}

func requireDone(t *testing.T, result RepositorySetupResult, names ...string) {
	t.Helper()
	steps := stepsOf(result)
	for _, name := range names {
		step, ok := steps[name]
		if !ok || !step.Done || step.Error != "" {
			t.Errorf("step %s = %+v (present %v), want done; all: %+v", name, step, ok, result.Steps)
		}
	}
}

func TestPlanNewFolderRefusesBadNames(t *testing.T) {
	base := t.TempDir()
	if err := os.Mkdir(filepath.Join(base, "taken"), 0o755); err != nil {
		t.Fatal(err)
	}
	app := &App{}
	for _, name := range []string{"a/b", `a\b`, "..", ".", "", "   ", "taken"} {
		if plan := app.PlanNewFolder(base, name); plan.Error == "" {
			t.Errorf("PlanNewFolder(%q) = %+v, want it refused", name, plan)
		}
	}
	if plan := app.PlanNewFolder(filepath.Join(base, "missing"), "x"); plan.Error == "" {
		t.Errorf("a base that does not exist was accepted: %+v", plan)
	}
	plan := app.PlanNewFolder(base, "új projekt")
	if plan.Error != "" || !strings.HasSuffix(plan.Path, string(filepath.Separator)+"új projekt") {
		t.Errorf("PlanNewFolder(új projekt) = %+v", plan)
	}
	// Planning makes nothing.
	if _, err := os.Stat(plan.Path); !os.IsNotExist(err) {
		t.Errorf("planning made the folder: %v", err)
	}

	home := isolatedGitHome(t, testGitIdentity)
	if plan := app.PlanNewFolder("~", "x"); plan.Path != filepath.Join(home, "x") {
		t.Errorf("~ was not the home folder: %+v", plan)
	}
}

func TestSafeRepoName(t *testing.T) {
	for in, want := range map[string]string{
		"új projekt":         "uj-projekt",
		"  Árvíz tűrő!! ":    "Arviz-turo",
		"--x--":              "x",
		"":                   "",
		"my.repo_name-2":     "my.repo_name-2",
		"..hidden..":         "hidden",
		"Straße / ünnep 2.0": "Stra-e-unnep-2.0",
	} {
		if got := safeRepoName(in); got != want {
			t.Errorf("safeRepoName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSetUpRepositoryMakesFolderRepoAndCommit(t *testing.T) {
	isolatedGitHome(t, testGitIdentity)
	base := t.TempDir()
	result, err := (&App{}).SetUpRepository(RepositorySetup{NewFolder: true, Base: base, Name: "my project", Init: true})
	if err != nil {
		t.Fatal(err)
	}
	if result.Path != filepath.Join(base, "my project") {
		t.Fatalf("Path = %q", result.Path)
	}
	requireDone(t, result, "folder", "init", "commit")
	run := gitRunner(t, result.Path)
	if log := run("log", "--oneline"); !strings.Contains(log, "Initial commit") {
		t.Errorf("git log = %q", log)
	}
	readme, err := os.ReadFile(filepath.Join(result.Path, "README.md"))
	if err != nil || string(readme) != "# my project\n" {
		t.Errorf("README = %q, %v", readme, err)
	}
	if branch := strings.TrimSpace(run("symbolic-ref", "--short", "HEAD")); branch != "main" {
		t.Errorf("branch = %q, want main when init.defaultBranch is not set", branch)
	}
}

func TestSetUpRepositoryFollowsTheDefaultBranch(t *testing.T) {
	isolatedGitHome(t, testGitIdentity+"[init]\n\tdefaultBranch = trunk\n")
	result, err := (&App{}).SetUpRepository(RepositorySetup{NewFolder: true, Base: t.TempDir(), Name: "x", Init: true})
	if err != nil {
		t.Fatal(err)
	}
	if branch := strings.TrimSpace(gitRunner(t, result.Path)("symbolic-ref", "--short", "HEAD")); branch != "trunk" {
		t.Errorf("branch = %q, want trunk", branch)
	}
}

func TestSetUpRepositoryExistingFolderOnlyInits(t *testing.T) {
	isolatedGitHome(t, testGitIdentity)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := (&App{}).SetUpRepository(RepositorySetup{Path: dir, Init: true})
	if err != nil {
		t.Fatal(err)
	}
	requireDone(t, result, "init")
	if _, ok := stepsOf(result)["commit"]; ok {
		t.Errorf("an existing folder got a commit step: %+v", result.Steps)
	}
	if _, ok := stepsOf(result)["folder"]; ok {
		t.Errorf("an existing folder got a folder step: %+v", result.Steps)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		t.Errorf("no repository: %v", err)
	}
	if out, err := exec.Command("git", "-C", dir, "rev-parse", "--verify", "-q", "HEAD").CombinedOutput(); err == nil {
		t.Errorf("something was committed: %s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "README.md")); !os.IsNotExist(err) {
		t.Errorf("a README was written into an existing folder: %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "notes.txt")); string(data) != "mine\n" {
		t.Errorf("the user's file changed: %q", data)
	}
}

func TestSetUpRepositoryRefusesAnExistingNewFolder(t *testing.T) {
	isolatedGitHome(t, testGitIdentity)
	base := t.TempDir()
	if err := os.Mkdir(filepath.Join(base, "taken"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := (&App{}).SetUpRepository(RepositorySetup{NewFolder: true, Base: base, Name: "taken", Init: true}); err == nil {
		t.Fatal("an existing folder was taken for a new one")
	}
	if _, err := os.Stat(filepath.Join(base, "taken", ".git")); !os.IsNotExist(err) {
		t.Errorf("the existing folder was made a repository: %v", err)
	}
}

// A user who signs their commits gets a signed first commit or none: a commit
// that cannot be signed is told, never made again without the signature.
func TestACommitThatCannotBeSignedIsReportedNotForced(t *testing.T) {
	isolatedGitHome(t, testGitIdentity+"[commit]\n\tgpgsign = true\n[gpg]\n\tprogram = false\n")
	result, err := (&App{}).SetUpRepository(RepositorySetup{NewFolder: true, Base: t.TempDir(), Name: "signed", Init: true})
	if err != nil {
		t.Fatal(err)
	}
	requireDone(t, result, "folder", "init")
	if step := stepsOf(result)["commit"]; step.Done || step.Error == "" {
		t.Errorf("commit step = %+v, want it failed", step)
	}
	if _, err := os.Stat(filepath.Join(result.Path, ".git")); err != nil {
		t.Errorf("the repository was not kept: %v", err)
	}
	if out, err := exec.Command("git", "-C", result.Path, "rev-parse", "--verify", "-q", "HEAD").CombinedOutput(); err == nil {
		t.Errorf("a commit was made anyway: %s", out)
	}
}

func TestNoGitIdentityIsSaidInWords(t *testing.T) {
	// useConfigOnly: without it git may make up an identity from the account
	// and host name, and the test would depend on the machine.
	isolatedGitHome(t, "[user]\n\tuseConfigOnly = true\n")
	result, err := (&App{}).SetUpRepository(RepositorySetup{NewFolder: true, Base: t.TempDir(), Name: "x", Init: true})
	if err != nil {
		t.Fatal(err)
	}
	requireDone(t, result, "folder", "init")
	step := stepsOf(result)["commit"]
	if step.Done || step.Error != "error.gitIdentityMissing" {
		t.Fatalf("commit step = %+v, want error.gitIdentityMissing", step)
	}
	var en map[string]string
	data, err := os.ReadFile(filepath.Join("frontend", "src", "lib", "i18n", "locales", "en.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &en); err != nil {
		t.Fatal(err)
	}
	words := strings.ToLower(en[step.Error])
	if !strings.Contains(words, "name") || !strings.Contains(words, "email") {
		t.Errorf("the message does not say what is missing: %q", en[step.Error])
	}
}

// ---------------------------------------------------------------------------
// Publishing

type ghCall struct {
	args []string
	env  []string
}

// fakePublishGh stands in for gh. answer gets each call's arguments; its result is
// gh's.
func fakePublishGh(t *testing.T, answer func(args []string) ([]byte, []byte, error)) *[]ghCall {
	t.Helper()
	var mu sync.Mutex
	calls := &[]ghCall{}
	old := runGh
	runGh = func(ctx context.Context, args ...string) ([]byte, []byte, error) {
		mu.Lock()
		*calls = append(*calls, ghCall{args: slices.Clone(args), env: ghEnvFrom(ctx)})
		mu.Unlock()
		return answer(args)
	}
	t.Cleanup(func() { runGh = old })
	return calls
}

func TestPublishTargetsListUserThenOrgs(t *testing.T) {
	fakePublishGh(t, func(args []string) ([]byte, []byte, error) {
		switch strings.Join(args, " ") {
		case "api user --jq .login":
			return []byte("izll\n"), nil, nil
		case "api user/orgs --jq .[].login":
			return []byte("acme\nwidgets\n"), nil, nil
		}
		return nil, nil, errors.New("unexpected")
	})
	targets := (&App{}).GitHubPublishTargets()
	if !targets.Available || targets.Reason != "" {
		t.Fatalf("targets = %+v", targets)
	}
	if want := []string{"izll", "acme", "widgets"}; !slices.Equal(targets.Owners, want) {
		t.Errorf("owners = %v, want %v", targets.Owners, want)
	}
}

func TestPublishTargetsWithoutGh(t *testing.T) {
	fakePublishGh(t, func([]string) ([]byte, []byte, error) { return nil, nil, exec.ErrNotFound })
	if targets := (&App{}).GitHubPublishTargets(); targets.Available || targets.Reason != "error.ghMissing" {
		t.Errorf("without gh: %+v", targets)
	}

	fakePublishGh(t, func([]string) ([]byte, []byte, error) {
		return nil, []byte("To get started with GitHub CLI, please run:  gh auth login\n"), errors.New("exit status 4")
	})
	if targets := (&App{}).GitHubPublishTargets(); targets.Available || targets.Reason != "error.ghNotLoggedIn" {
		t.Errorf("not logged in: %+v", targets)
	}
}

func TestPublishCreatesPrivateWithPush(t *testing.T) {
	isolatedGitHome(t, testGitIdentity)
	calls := fakePublishGh(t, func([]string) ([]byte, []byte, error) {
		return []byte("https://github.com/izll/x\n"), nil, nil
	})
	result, err := (&App{}).SetUpRepository(RepositorySetup{
		NewFolder: true, Base: t.TempDir(), Name: "x", Init: true,
		Publish: true, Owner: "izll", RepoName: "x", Visibility: "private",
	})
	if err != nil {
		t.Fatal(err)
	}
	requireDone(t, result, "folder", "init", "commit", "publish", "push")
	if len(*calls) != 1 {
		t.Fatalf("gh calls = %+v", *calls)
	}
	want := []string{"repo", "create", "izll/x", "--private", "--source", result.Path, "--remote", "origin", "--push"}
	if got := (*calls)[0].args; !slices.Equal(got, want) {
		t.Errorf("gh args = %q, want %q", got, want)
	}
	if env := (*calls)[0].env; !slices.Contains(env, "GIT_TERMINAL_PROMPT=0") || !slices.Contains(env, "GH_PROMPT_DISABLED=1") {
		t.Errorf("gh ran with prompts possible: %v", env)
	}
	if result.RemoteURL != "https://github.com/izll/x" {
		t.Errorf("RemoteURL = %q", result.RemoteURL)
	}
}

func TestPublishWithoutCommitDoesNotPush(t *testing.T) {
	isolatedGitHome(t, testGitIdentity)
	calls := fakePublishGh(t, func([]string) ([]byte, []byte, error) {
		return []byte("https://github.com/izll/x\n"), nil, nil
	})
	dir := t.TempDir()
	result, err := (&App{}).SetUpRepository(RepositorySetup{
		Path: dir, Init: true, Publish: true, Owner: "izll", RepoName: "x", Visibility: "public",
	})
	if err != nil {
		t.Fatal(err)
	}
	requireDone(t, result, "init", "publish")
	if _, ok := stepsOf(result)["push"]; ok {
		t.Errorf("a push step without a commit: %+v", result.Steps)
	}
	want := []string{"repo", "create", "izll/x", "--public", "--source", dir, "--remote", "origin"}
	if len(*calls) != 1 || !slices.Equal((*calls)[0].args, want) {
		t.Errorf("gh calls = %+v, want %q", *calls, want)
	}
}

// gh made the repository and set the remote, and then the push failed (no
// network, no key): the repository and the remote stay, and the push is told
// as the one thing left to do.
func TestPublishPushFailureKeepsTheRepository(t *testing.T) {
	isolatedGitHome(t, testGitIdentity)
	fakePublishGh(t, func(args []string) ([]byte, []byte, error) {
		dir := args[slices.Index(args, "--source")+1]
		if out, err := exec.Command("git", "-C", dir, "remote", "add", "origin", "https://github.com/izll/x.git").CombinedOutput(); err != nil {
			t.Errorf("remote add: %v: %s", err, out)
		}
		return []byte("https://github.com/izll/x\n"),
			[]byte("git@github.com: Permission denied (publickey).\nfatal: Could not read from remote repository.\n"),
			errors.New("exit status 1")
	})
	result, err := (&App{}).SetUpRepository(RepositorySetup{
		NewFolder: true, Base: t.TempDir(), Name: "x", Init: true,
		Publish: true, Owner: "izll", RepoName: "x", Visibility: "private",
	})
	if err != nil {
		t.Fatal(err)
	}
	requireDone(t, result, "folder", "init", "commit", "publish")
	if step := stepsOf(result)["push"]; step.Done || step.Error == "" {
		t.Errorf("push step = %+v, want it failed", step)
	}
	if remote := strings.TrimSpace(gitRunner(t, result.Path)("remote", "get-url", "origin")); remote != "https://github.com/izll/x.git" {
		t.Errorf("remote = %q", remote)
	}
	if result.RemoteURL == "" {
		t.Error("RemoteURL is empty although the repository was made")
	}
}

// gh failing before it made anything: the publish step says so, and no push
// step claims anything.
func TestPublishFailureIsAStepNotAnError(t *testing.T) {
	isolatedGitHome(t, testGitIdentity)
	fakePublishGh(t, func([]string) ([]byte, []byte, error) {
		return nil, []byte("GraphQL: Name already exists on this account (createRepository)\n"), errors.New("exit status 1")
	})
	result, err := (&App{}).SetUpRepository(RepositorySetup{
		NewFolder: true, Base: t.TempDir(), Name: "x", Init: true,
		Publish: true, Owner: "izll", RepoName: "x", Visibility: "private",
	})
	if err != nil {
		t.Fatal(err)
	}
	requireDone(t, result, "folder", "init", "commit")
	if step := stepsOf(result)["publish"]; step.Done || !strings.Contains(step.Error, "Name already exists") {
		t.Errorf("publish step = %+v", step)
	}
	if _, ok := stepsOf(result)["push"]; ok {
		t.Errorf("a push step after a failed publish: %+v", result.Steps)
	}
}

func TestPublishRefusesBadOwnerNameOrVisibility(t *testing.T) {
	isolatedGitHome(t, testGitIdentity)
	calls := fakePublishGh(t, func([]string) ([]byte, []byte, error) { return nil, nil, nil })
	dir := t.TempDir()
	gitRunner(t, dir)("init", "-q")
	for _, c := range []struct{ owner, name, visibility string }{
		{"-izll", "x", "private"},
		{"izll", "--push", "private"},
		{"izll", "a/b", "private"},
		{"izll", "..", "private"},
		{"iz ll", "x", "private"},
		{"", "x", "private"},
		{"izll", "", "private"},
		{"izll", "x", "internal"},
		{"izll", "x", ""},
	} {
		if _, _, err := publishRepository(dir, c.owner, c.name, c.visibility, false); err == nil {
			t.Errorf("publishRepository(%q, %q, %q) was accepted", c.owner, c.name, c.visibility)
		}
	}
	if len(*calls) != 0 {
		t.Errorf("gh was run for a refused publish: %+v", *calls)
	}
}

func TestPublishSessionRepositoryRefusesOneWithARemote(t *testing.T) {
	storage := guardedTestStorage(t)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	repo, _ := unpushedRepo(t)
	inst := &session.Instance{ID: "published", Name: "published", Path: repo, Status: session.StatusStopped}
	if err := storage.AddInstance(inst); err != nil {
		t.Fatal(err)
	}
	app := &App{storage: storage, projectGate: projectgate.Gate{Locked: true}}
	calls := fakePublishGh(t, func([]string) ([]byte, []byte, error) { return nil, nil, nil })
	if _, err := app.PublishSessionRepository(inst.ID, -1, repo, "izll", "x", "private", ""); err == nil {
		t.Fatal("a repository with a remote was published again")
	}
	if len(*calls) != 0 {
		t.Errorf("gh was run: %+v", *calls)
	}
}

func TestPublishSessionRepositoryPublishesTheTabsRepository(t *testing.T) {
	storage := guardedTestStorage(t)
	isolatedGitHome(t, testGitIdentity)
	dir := t.TempDir()
	run := gitRunner(t, dir)
	run("init", "-q")
	commit(t, run, dir, "first")
	inst := &session.Instance{ID: "local", Name: "local", Path: dir, Status: session.StatusStopped}
	if err := storage.AddInstance(inst); err != nil {
		t.Fatal(err)
	}
	app := &App{storage: storage, projectGate: projectgate.Gate{Locked: true}}
	calls := fakePublishGh(t, func([]string) ([]byte, []byte, error) { return []byte("https://github.com/izll/x\n"), nil, nil })
	result, err := app.PublishSessionRepository(inst.ID, -1, dir, "izll", "x", "private", "")
	if err != nil {
		t.Fatal(err)
	}
	requireDone(t, result, "publish", "push")
	if len(*calls) != 1 || !slices.Contains((*calls)[0].args, "--push") {
		t.Errorf("gh calls = %+v", *calls)
	}
}

// The badge offers "Publish to GitHub…" only where there is no remote yet.
func TestTheBadgeKnowsWhetherThereIsARemote(t *testing.T) {
	isolatedGitHome(t, testGitIdentity)
	withRemote, _ := unpushedRepo(t)
	if info := branchInfo(t, withRemote); !info.HasRemote {
		t.Errorf("a clone reads as having no remote: %+v", info)
	}
	alone := t.TempDir()
	run := gitRunner(t, alone)
	run("init", "-q")
	commit(t, run, alone, "first")
	if info := branchInfo(t, alone); info.HasRemote {
		t.Errorf("a repository without a remote reads as having one: %+v", info)
	}
}

// A folder that is already a repository with commits and no remote, chosen
// with ~ (which the dialog's repository check does not expand): nothing of it
// may reach GitHub. The dialog only offers publishing a repository it has just
// made; the user's own history is theirs to publish from the branch menu.
func TestAnExistingRepositoryIsNeverPublishedFromTheDialog(t *testing.T) {
	home := isolatedGitHome(t, testGitIdentity)
	calls := fakePublishGh(t, func([]string) ([]byte, []byte, error) {
		return []byte("https://github.com/izll/x\n"), nil, nil
	})
	dir := filepath.Join(home, "proj")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init"}, {"commit", "--allow-empty", "-m", "mine"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	result, err := (&App{}).SetUpRepository(RepositorySetup{
		Path: "~/proj", Init: true, Publish: true, Owner: "izll", RepoName: "x", Visibility: "private",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 0 {
		t.Errorf("gh was called for an existing repository: %q", (*calls)[0].args)
	}
	if step := stepsOf(result)["publish"]; step.Done || step.Error == "" {
		t.Errorf("publish step = %+v, want refused", step)
	}
}

// The dialog decides whether to offer a repository by asking this; it has to
// read ~ the way SetUpRepository does.
func TestRepositoryRootOfExpandsHome(t *testing.T) {
	home := isolatedGitHome(t, testGitIdentity)
	dir := filepath.Join(home, "proj")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", dir, "init").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	root, _ := (&App{}).RepositoryRootOf("~/proj")
	if root == "" {
		t.Errorf("RepositoryRootOf(~/proj) = %q, want the repository", root)
	}
}
