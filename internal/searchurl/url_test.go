package searchurl

import "testing"

func TestBuild_omitsCheckpoint(t *testing.T) {
	// Arrange
	query := "from:alice"

	// Act
	got := Build(query, nil)

	// Assert
	want := "https://x.com/search?f=live&q=from%3Aalice"
	if got != want {
		t.Fatalf("got %s", got)
	}
}

func TestBuild_includesCheckpoint(t *testing.T) {
	// Arrange
	since := int64(1_700_000_000)

	// Act
	got := Build("from:alice", &since)

	// Assert
	want := "https://x.com/search?f=live&q=from%3Aalice+since_time%3A1700000000"
	if got != want {
		t.Fatalf("got %s", got)
	}
}

func TestBuild_encodesSpaces(t *testing.T) {
	// Arrange
	query := "foo bar"

	// Act
	got := Build(query, nil)

	// Assert
	want := "https://x.com/search?f=live&q=foo+bar"
	if got != want {
		t.Fatalf("got %s", got)
	}
}
