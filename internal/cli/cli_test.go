package cli

import (
	"strings"
	"testing"
)

func TestDBPurgeRequiresForce(t *testing.T) {
	command := dbCommand()
	command.SetArgs([]string{"purge"})

	err := command.Execute()
	if err == nil {
		t.Fatal("db purge succeeded without --force")
	}
	if !strings.Contains(err.Error(), "--force") {
		t.Fatalf("db purge error = %q, want --force guidance", err.Error())
	}
}
