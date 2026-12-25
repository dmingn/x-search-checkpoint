package web

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dmingn/x-search-checkpoint/internal/checkpoint"
)

func TestExport_downloadsCurrentDocument(t *testing.T) {
	// Arrange
	srv, st := newServerWithStore(t)
	since := int64(100)
	seed(t, st, "a", "from:alice", &since)

	// Act
	res, err := srv.Client().Get(srv.URL + "/export")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	body := readBody(t, res)

	// Assert
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	if got := res.Header.Get("Content-Disposition"); got != `attachment; filename="checkpoints.json"` {
		t.Fatalf("content-disposition %s", got)
	}
	var doc checkpoint.Document
	if err := json.Unmarshal([]byte(body), &doc); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if doc.Version != checkpoint.Version || len(doc.Conditions) != 1 || doc.Conditions[0].Query != "from:alice" {
		t.Fatalf("got %+v", doc)
	}
	if doc.Conditions[0].SinceTime == nil || *doc.Conditions[0].SinceTime != 100 {
		t.Fatalf("since = %v", doc.Conditions[0].SinceTime)
	}
}

func TestImport_replacesConditions(t *testing.T) {
	// Arrange
	srv, st := newServerWithStore(t)
	seed(t, st, "a", "from:alice", nil)

	// Act
	res := postImport(t, srv, `{"version":1,"conditions":[{"id":"b","query":"from:bob","since_time":200}]}`)
	body := readBody(t, res)

	// Assert
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	if !strings.Contains(body, "from:bob") || strings.Contains(body, "from:alice") {
		t.Fatalf("body: %s", body)
	}
	assertStoredIDs(t, st, "b")
}

func TestImport_keepsConditionsWhenDocumentIsInvalid(t *testing.T) {
	// Arrange
	srv, st := newServerWithStore(t)
	seed(t, st, "a", "from:alice", nil)

	// Act
	res := postImport(t, srv, `{"version":2,"conditions":[]}`)
	body := readBody(t, res)

	// Assert
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d", res.StatusCode)
	}
	if !strings.Contains(body, msgInvalidImport) {
		t.Fatalf("body: %s", body)
	}
	assertStoredIDs(t, st, "a")
}

func TestImport_rejectsMissingFile(t *testing.T) {
	// Arrange
	srv, st := newServerWithStore(t)
	seed(t, st, "a", "from:alice", nil)

	// Act
	res := postImportFile(t, srv, "", false)
	body := readBody(t, res)

	// Assert
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d", res.StatusCode)
	}
	if !strings.Contains(body, msgMissingImport) {
		t.Fatalf("body: %s", body)
	}
	assertStoredIDs(t, st, "a")
}

func postImport(t *testing.T, srv *httptest.Server, body string) *http.Response {
	t.Helper()
	return postImportFile(t, srv, body, true)
}

func postImportFile(t *testing.T, srv *httptest.Server, body string, withFile bool) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if err := writer.WriteField("sort", "oldest"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if withFile {
		part, err := writer.CreateFormFile("file", "checkpoints.json")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if _, err := part.Write([]byte(body)); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	req, err := http.NewRequest(http.MethodPost, srv.URL+"/import", &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return res
}
