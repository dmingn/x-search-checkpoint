package checkpoint

import "testing"

func TestAdd_trimsQuery(t *testing.T) {
	// Arrange
	doc := Document{Version: Version}

	// Act
	err := doc.Add("a", "  from:alice  ")

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got, err := doc.Get("a")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Query != "from:alice" || got.SinceTime != nil {
		t.Fatalf("got %+v", got)
	}
}

func TestAdd_rejectsEmptyQuery(t *testing.T) {
	// Arrange
	doc := Document{Version: Version}

	// Act
	err := doc.Add("a", "   ")

	// Assert
	if err != ErrEmptyQuery {
		t.Fatalf("got %v", err)
	}
}

func TestAdd_rejectsDuplicateQuery(t *testing.T) {
	// Arrange
	doc := Document{Version: Version}
	if err := doc.Add("a", "from:alice"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Act
	err := doc.Add("b", " from:alice ")

	// Assert
	if err != ErrDuplicateQuery {
		t.Fatalf("got %v", err)
	}
}

func TestUpdate_keepsCheckpoint(t *testing.T) {
	// Arrange
	doc := Document{Version: Version}
	if err := doc.Add("a", "from:alice"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := doc.SetSince("a", 100); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Act
	err := doc.Update("a", "from:bob")

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got, err := doc.Get("a")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Query != "from:bob" || got.SinceTime == nil || *got.SinceTime != 100 {
		t.Fatalf("got %+v since %v", got, got.SinceTime)
	}
}

func TestUpdate_allowsUnchangedQuery(t *testing.T) {
	// Arrange
	doc := Document{Version: Version}
	if err := doc.Add("a", "from:alice"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Act
	err := doc.Update("a", " from:alice ")

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUpdate_rejectsDuplicateQuery(t *testing.T) {
	// Arrange
	doc := Document{Version: Version}
	if err := doc.Add("a", "from:alice"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := doc.Add("b", "from:bob"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Act
	err := doc.Update("b", "from:alice")

	// Assert
	if err != ErrDuplicateQuery {
		t.Fatalf("got %v", err)
	}
	got, getErr := doc.Get("b")
	if getErr != nil {
		t.Fatalf("unexpected error: %v", getErr)
	}
	if got.Query != "from:bob" {
		t.Fatalf("query changed to %s", got.Query)
	}
}

func TestDelete_removesCondition(t *testing.T) {
	// Arrange
	doc := Document{Version: Version}
	if err := doc.Add("a", "from:alice"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Act
	err := doc.Delete("a")

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, getErr := doc.Get("a"); getErr != ErrNotFound {
		t.Fatalf("got %v", getErr)
	}
}

func TestClearSince_removesCheckpoint(t *testing.T) {
	// Arrange
	doc := Document{Version: Version}
	if err := doc.Add("a", "from:alice"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := doc.SetSince("a", 100); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Act
	err := doc.ClearSince("a")

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got, getErr := doc.Get("a")
	if getErr != nil {
		t.Fatalf("unexpected error: %v", getErr)
	}
	if got.SinceTime != nil {
		t.Fatalf("since = %d", *got.SinceTime)
	}
}
