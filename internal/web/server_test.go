package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dmingn/x-search-checkpoint/internal/checkpoint"
	"github.com/dmingn/x-search-checkpoint/internal/store"
	"github.com/dmingn/x-search-checkpoint/internal/version"
)

var fixedNow = time.Date(2026, 12, 8, 1, 23, 45, 0, time.UTC)

func TestIndex_showsVersion(t *testing.T) {
	// Arrange
	srv := newServer(t)

	// Act
	res, err := srv.Client().Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	body := readBody(t, res)

	// Assert
	want := `<span class="version">` + version.String() + `</span>`
	if !strings.Contains(body, want) {
		t.Fatalf("body: %s", body)
	}
}

func TestCreate_showsQueryWithoutCheckpoint(t *testing.T) {
	// Arrange
	srv := newServer(t)

	// Act
	res := postForm(t, srv, "/conditions", url.Values{"query": {"from:alice"}})
	body := readBody(t, res)

	// Assert
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	if !strings.Contains(body, "from:alice") || !strings.Contains(body, "none") {
		t.Fatalf("body missing condition: %s", body)
	}
	wantLink := "https://x.com/search?f=live&amp;q=from%3Aalice"
	if !strings.Contains(body, wantLink) || strings.Contains(body, "since_time") {
		t.Fatalf("link = %s", body)
	}
}

func TestCreate_rejectsEmptyQuery(t *testing.T) {
	// Arrange
	srv, st := newServerWithStore(t)

	// Act
	res := postForm(t, srv, "/conditions", url.Values{"query": {"   "}})
	body := readBody(t, res)

	// Assert
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d", res.StatusCode)
	}
	if !strings.Contains(body, msgEmptyQuery) {
		t.Fatalf("body: %s", body)
	}
	assertConditionCount(t, st, 0)
}

func TestCreate_rejectsDuplicateQuery(t *testing.T) {
	// Arrange
	srv := newServer(t)
	postForm(t, srv, "/conditions", url.Values{"query": {"from:alice"}})

	// Act
	res := postForm(t, srv, "/conditions", url.Values{"query": {" from:alice "}})
	body := readBody(t, res)

	// Assert
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d", res.StatusCode)
	}
	if !strings.Contains(body, msgDuplicateQuery) {
		t.Fatalf("body: %s", body)
	}
}

func TestCreate_rejectsCrossSitePost(t *testing.T) {
	// Arrange
	srv, st := newServerWithStore(t)
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/conditions", strings.NewReader("query=from:alice"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "cross-site")

	// Act
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer res.Body.Close()

	// Assert
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("status %d", res.StatusCode)
	}
	assertConditionCount(t, st, 0)
}

func TestCreate_escapesQuery(t *testing.T) {
	// Arrange
	srv := newServer(t)

	// Act
	res := postForm(t, srv, "/conditions", url.Values{"query": {"<script>"}})
	body := readBody(t, res)

	// Assert
	if !strings.Contains(body, `>&lt;script&gt;</textarea>`) || strings.Contains(body, `><script></textarea>`) {
		t.Fatalf("body: %s", body)
	}
}

func TestIndex_confirmsDestructiveActions(t *testing.T) {
	// Arrange
	srv, st := newServerWithStore(t)
	seed(t, st, "a", "from:alice", nil)

	// Act
	res, err := srv.Client().Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	body := readBody(t, res)

	// Assert
	for _, confirm := range []string{
		"Open the search and update the checkpoint to the current time?",
		"Update the checkpoint to the current time?",
		"Clear the checkpoint?",
		"Delete this condition?",
	} {
		if !strings.Contains(body, confirm) {
			t.Fatalf("missing confirm %s", confirm)
		}
	}
	if strings.Contains(body, "confirm(") || !strings.Contains(body, "<dialog") {
		t.Fatalf("confirmation is not in the page: %s", body)
	}
	if strings.Contains(body, "Restore the previous checkpoint?") || strings.Contains(body, ">Restore previous<") {
		t.Fatalf("restore shown without previous: %s", body)
	}
}

func TestIndex_confirmsRestorePrevious(t *testing.T) {
	// Arrange
	srv, st := newServerWithStore(t)
	since := int64(100)
	seed(t, st, "a", "from:alice", &since)
	postForm(t, srv, "/conditions/a/checkpoint", nil)

	// Act
	res, err := srv.Client().Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	body := readBody(t, res)

	// Assert
	if !strings.Contains(body, "Restore the previous checkpoint?") {
		t.Fatalf("missing confirm: %s", body)
	}
}

func TestIndex_openAndUpdateUsesCurrentSearch(t *testing.T) {
	// Arrange
	srv, st := newServerWithStore(t)
	since := int64(100)
	seed(t, st, "a", "from:alice", &since)

	// Act
	res, err := srv.Client().Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	body := readBody(t, res)

	// Assert
	want := `action="/conditions/a/checkpoint" data-open="https://x.com/search?f=live&amp;q=from%3Aalice&#43;since_time%3A100" data-confirm="Open the search and update the checkpoint to the current time?"`
	if !strings.Contains(body, want) || !strings.Contains(body, ">Open and update<") {
		t.Fatalf("body: %s", body)
	}
}

func TestUpdate_keepsCheckpoint(t *testing.T) {
	// Arrange
	srv, st := newServerWithStore(t)
	since := int64(100)
	seed(t, st, "a", "from:alice", &since)

	// Act
	res := postForm(t, srv, "/conditions/a", url.Values{"query": {"from:bob"}})
	body := readBody(t, res)

	// Assert
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	if !strings.Contains(body, "from:bob") || strings.Contains(body, "from:alice") {
		t.Fatalf("body: %s", body)
	}
	if !strings.Contains(body, "since_time%3A100") {
		t.Fatalf("checkpoint lost: %s", body)
	}
}

func TestUpdate_rejectsDuplicateQuery(t *testing.T) {
	// Arrange
	srv, st := newServerWithStore(t)
	seed(t, st, "a", "from:alice", nil)
	seed(t, st, "b", "from:bob", nil)

	// Act
	res := postForm(t, srv, "/conditions/b", url.Values{"query": {"from:alice"}})
	body := readBody(t, res)

	// Assert
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d", res.StatusCode)
	}
	if !strings.Contains(body, msgDuplicateQuery) {
		t.Fatalf("body: %s", body)
	}
	doc, err := st.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got, err := doc.Get("b")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Query != "from:bob" {
		t.Fatalf("query = %s", got.Query)
	}
}

func TestCheckpoint_usesInjectedTime(t *testing.T) {
	// Arrange
	srv, st := newServerWithStore(t)
	seed(t, st, "a", "from:alice", nil)

	// Act
	res := postForm(t, srv, "/conditions/a/checkpoint", nil)
	body := readBody(t, res)

	// Assert
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	if !strings.Contains(body, "2026-12-08 10:23:45") {
		t.Fatalf("jst display missing: %s", body)
	}
	want := "since_time%3A" + strconv.FormatInt(fixedNow.Unix(), 10)
	if !strings.Contains(body, want) {
		t.Fatalf("link missing %s: %s", want, body)
	}
}

func TestCheckpoint_hidesRestoreAfterFirstUpdate(t *testing.T) {
	// Arrange
	srv, st := newServerWithStore(t)
	seed(t, st, "a", "from:alice", nil)

	// Act
	res := postForm(t, srv, "/conditions/a/checkpoint", nil)
	body := readBody(t, res)

	// Assert
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	if strings.Contains(body, ">Restore previous<") {
		t.Fatalf("restore shown after first update: %s", body)
	}
}

func TestCheckpoint_offersRestorePrevious(t *testing.T) {
	// Arrange
	srv, st := newServerWithStore(t)
	since := int64(100)
	seed(t, st, "a", "from:alice", &since)

	// Act
	res := postForm(t, srv, "/conditions/a/checkpoint", nil)
	body := readBody(t, res)

	// Assert
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	want := `action="/conditions/a/checkpoint/restore" data-confirm="Restore the previous checkpoint?"`
	if !strings.Contains(body, want) || !strings.Contains(body, ">Restore previous<") {
		t.Fatalf("body: %s", body)
	}
}

func TestRestore_returnsToPreviousCheckpoint(t *testing.T) {
	// Arrange
	srv, st := newServerWithStore(t)
	since := int64(100)
	seed(t, st, "a", "from:alice", &since)
	postForm(t, srv, "/conditions/a/checkpoint", nil)

	// Act
	res := postForm(t, srv, "/conditions/a/checkpoint/restore", nil)
	body := readBody(t, res)

	// Assert
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	if !strings.Contains(body, "since_time%3A100") {
		t.Fatalf("previous checkpoint missing: %s", body)
	}
	if strings.Contains(body, "since_time%3A"+strconv.FormatInt(fixedNow.Unix(), 10)) {
		t.Fatalf("current checkpoint kept: %s", body)
	}
}

func TestRestore_returnsAfterClear(t *testing.T) {
	// Arrange
	srv, st := newServerWithStore(t)
	since := int64(100)
	seed(t, st, "a", "from:alice", &since)
	postForm(t, srv, "/conditions/a/checkpoint/reset", nil)

	// Act
	res := postForm(t, srv, "/conditions/a/checkpoint/restore", nil)
	body := readBody(t, res)

	// Assert
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	if !strings.Contains(body, "since_time%3A100") {
		t.Fatalf("previous checkpoint missing: %s", body)
	}
}

func TestRestore_rejectsAfterFirstUpdate(t *testing.T) {
	// Arrange
	srv, st := newServerWithStore(t)
	seed(t, st, "a", "from:alice", nil)
	postForm(t, srv, "/conditions/a/checkpoint", nil)

	// Act
	res := postForm(t, srv, "/conditions/a/checkpoint/restore", nil)
	body := readBody(t, res)

	// Assert
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d", res.StatusCode)
	}
	if !strings.Contains(body, msgNoPrevious) {
		t.Fatalf("body: %s", body)
	}
}

func TestRestore_rejectsMissingPrevious(t *testing.T) {
	// Arrange
	srv, st := newServerWithStore(t)
	seed(t, st, "a", "from:alice", nil)

	// Act
	res := postForm(t, srv, "/conditions/a/checkpoint/restore", nil)
	body := readBody(t, res)

	// Assert
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d", res.StatusCode)
	}
	if !strings.Contains(body, msgNoPrevious) {
		t.Fatalf("body: %s", body)
	}
}

func TestReset_clearsCheckpoint(t *testing.T) {
	// Arrange
	srv, st := newServerWithStore(t)
	since := int64(100)
	seed(t, st, "a", "from:alice", &since)

	// Act
	res := postForm(t, srv, "/conditions/a/checkpoint/reset", nil)
	body := readBody(t, res)

	// Assert
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	if !strings.Contains(body, "none") || strings.Contains(body, "since_time") {
		t.Fatalf("body: %s", body)
	}
}

func TestIndex_showsOldestCheckpointFirst(t *testing.T) {
	// Arrange
	srv, st := newServerWithStore(t)
	seedSortedExamples(t, st)

	// Act
	res, err := srv.Client().Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	body := readBody(t, res)

	// Assert
	assertBefore(t, body, "from:mia", "from:amy", "from:zoe")
	if !strings.Contains(body, `<option value="oldest" selected>Oldest checkpoint</option>`) {
		t.Fatalf("body: %s", body)
	}
	// The add form, plus the save, checkpoint, update, reset, and delete forms on each row.
	const formsPerCondition = 5
	wantFields := 1 + formsPerCondition*3
	if got := strings.Count(body, `<input type="hidden" name="sort" value="oldest">`); got != wantFields {
		t.Fatalf("sort fields = %d", got)
	}
}

func TestIndex_usesOldestCheckpointForUnknownSort(t *testing.T) {
	// Arrange
	srv, st := newServerWithStore(t)
	seedSortedExamples(t, st)

	// Act
	res, err := srv.Client().Get(srv.URL + "/?sort=nope")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	body := readBody(t, res)

	// Assert
	assertBefore(t, body, "from:mia", "from:amy", "from:zoe")
	if !strings.Contains(body, `<option value="oldest" selected>Oldest checkpoint</option>`) {
		t.Fatalf("body: %s", body)
	}
}

func TestIndex_ordersByQueryWithoutChangingStoredOrder(t *testing.T) {
	// Arrange
	srv, st := newServerWithStore(t)
	seedSortedExamples(t, st)

	// Act
	res, err := srv.Client().Get(srv.URL + "/?sort=query")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	body := readBody(t, res)

	// Assert
	assertBefore(t, body, "from:amy", "from:mia", "from:zoe")
	if !strings.Contains(body, `<option value="query" selected>Query A to Z</option>`) {
		t.Fatalf("body: %s", body)
	}
	assertStoredIDs(t, st, "zoe", "amy", "mia")
}

func TestCheckpoint_keepsSelectedSort(t *testing.T) {
	// Arrange
	srv, st := newServerWithStore(t)
	seedSortedExamples(t, st)

	// Act
	res := postForm(t, srv, "/conditions/amy/checkpoint", url.Values{"sort": {"query"}})
	body := readBody(t, res)

	// Assert
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	assertBefore(t, body, "from:amy", "from:mia", "from:zoe")
	if !strings.Contains(body, `<option value="query" selected>Query A to Z</option>`) {
		t.Fatalf("body: %s", body)
	}
	assertStoredIDs(t, st, "zoe", "amy", "mia")
}

func TestDelete_removesCondition(t *testing.T) {
	// Arrange
	srv, st := newServerWithStore(t)
	seed(t, st, "a", "from:alice", nil)

	// Act
	res := postForm(t, srv, "/conditions/a/delete", nil)
	body := readBody(t, res)

	// Assert
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	if !strings.Contains(body, "No conditions yet.") || strings.Contains(body, "from:alice") {
		t.Fatalf("body: %s", body)
	}
}

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv, _ := newServerWithStore(t)
	return srv
}

func newServerWithStore(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	st := store.New(filepath.Join(t.TempDir(), "checkpoints.json"))
	srv := httptest.NewServer(NewServer(st, func() time.Time { return fixedNow }).Handler())
	t.Cleanup(srv.Close)
	return srv, st
}

func seed(t *testing.T, st *store.Store, id, query string, since *int64) {
	t.Helper()
	err := st.Update(func(doc *checkpoint.Document) error {
		if err := doc.Add(id, query); err != nil {
			return err
		}
		if since == nil {
			return nil
		}
		for i := range doc.Conditions {
			if doc.Conditions[i].ID != id {
				continue
			}
			v := *since
			doc.Conditions[i].SinceTime = &v
			return nil
		}
		return checkpoint.ErrNotFound
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func postForm(t *testing.T, srv *httptest.Server, path string, values url.Values) *http.Response {
	t.Helper()
	res, err := srv.Client().PostForm(srv.URL+path, values)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return res
}

func readBody(t *testing.T, res *http.Response) string {
	t.Helper()
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return string(data)
}

func seedSortedExamples(t *testing.T, st *store.Store) {
	t.Helper()
	newer := int64(200)
	older := int64(100)
	seed(t, st, "zoe", "from:zoe", &newer)
	seed(t, st, "amy", "from:amy", &older)
	seed(t, st, "mia", "from:mia", nil)
}

func assertBefore(t *testing.T, body string, parts ...string) {
	t.Helper()
	last := -1
	for _, part := range parts {
		at := strings.Index(body, part)
		if at == -1 || at <= last {
			t.Fatalf("%q is not before the later parts in %s", part, body)
		}
		last = at
	}
}

func assertStoredIDs(t *testing.T, st *store.Store, ids ...string) {
	t.Helper()
	doc, err := st.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(doc.Conditions) != len(ids) {
		t.Fatalf("conditions = %d", len(doc.Conditions))
	}
	for i, id := range ids {
		if doc.Conditions[i].ID != id {
			t.Fatalf("id[%d] = %s", i, doc.Conditions[i].ID)
		}
	}
}

func assertConditionCount(t *testing.T, st *store.Store, want int) {
	t.Helper()
	doc, err := st.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(doc.Conditions) != want {
		t.Fatalf("conditions = %d", len(doc.Conditions))
	}
}
