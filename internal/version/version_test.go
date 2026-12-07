package version

import "testing"

func TestString_defaultsToDevel(t *testing.T) {
	// Act
	got := String()

	// Assert
	if got != "devel" {
		t.Fatalf("got %s", got)
	}
}
