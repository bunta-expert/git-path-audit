package version

import "testing"

func TestDefaultVersion(t *testing.T) {
	if got := Info(); got != "0.0.1" {
		t.Fatalf("Info() = %q", got)
	}
}
