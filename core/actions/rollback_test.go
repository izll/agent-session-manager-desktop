package actions

import (
	"errors"
	"testing"
)

func TestExternalMutationPersistenceFailureRunsRollbackAndJoinsErrors(t *testing.T) {
	persistErr := errors.New("save failed")
	rollbackErr := errors.New("tmux rollback failed")
	rolledBack := false

	err := PersistOrRollback(
		func() error { return persistErr },
		func() error {
			rolledBack = true
			return rollbackErr
		},
	)
	if !rolledBack {
		t.Fatal("external mutation was not rolled back after persistence failed")
	}
	if !errors.Is(err, persistErr) || !errors.Is(err, rollbackErr) {
		t.Fatalf("joined error = %v, want persistence and rollback failures", err)
	}
}

func TestExternalMutationSuccessDoesNotRollback(t *testing.T) {
	rolledBack := false
	if err := PersistOrRollback(
		func() error { return nil },
		func() error { rolledBack = true; return nil },
	); err != nil {
		t.Fatal(err)
	}
	if rolledBack {
		t.Fatal("successful persistence unexpectedly rolled back the tmux mutation")
	}
}
