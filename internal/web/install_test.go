package web

import (
	"encoding/json"
	"fmt"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIndex_linksWebAppManifest(t *testing.T) {
	// Arrange
	srv := newServer(t)

	// Act
	res, err := srv.Client().Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	body := readBody(t, res)

	// Assert
	want := `<link rel="manifest" href="/manifest.webmanifest" crossorigin="use-credentials">`
	if !strings.Contains(body, want) {
		t.Fatalf("body: %s", body)
	}
}

func TestIndex_offersInstallPrompt(t *testing.T) {
	// Arrange
	srv := newServer(t)

	// Act
	res, err := srv.Client().Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	body := readBody(t, res)

	// Assert
	for _, want := range []string{
		`<div class="install" id="install" hidden>`,
		"Install this app?",
		"beforeinstallprompt",
		"event.preventDefault()",
		"deferred.prompt()",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s", want)
		}
	}
}

func TestIndex_remembersInstallDismissal(t *testing.T) {
	// Arrange
	srv := newServer(t)

	// Act
	res, err := srv.Client().Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	body := readBody(t, res)

	// Assert
	for _, want := range []string{
		`const installDismissed = "install-dismissed"`,
		"sessionStorage.getItem(installDismissed)",
		`sessionStorage.setItem(installDismissed, "1")`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s", want)
		}
	}
}

func TestManifest_declaresInstallableApp(t *testing.T) {
	// Arrange
	srv := newServer(t)

	// Act
	res, err := srv.Client().Get(srv.URL + "/manifest.webmanifest")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	body := readBody(t, res)

	// Assert
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	if got := res.Header.Get("Content-Type"); got != "application/manifest+json" {
		t.Fatalf("content-type %s", got)
	}
	var doc struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		ShortName string `json:"short_name"`
		StartURL  string `json:"start_url"`
		Scope     string `json:"scope"`
		Display   string `json:"display"`
		Icons     []struct {
			Src     string `json:"src"`
			Sizes   string `json:"sizes"`
			Type    string `json:"type"`
			Purpose string `json:"purpose"`
		} `json:"icons"`
	}
	if err := json.Unmarshal([]byte(body), &doc); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if doc.ID != "/" || doc.Name != "x-search-checkpoint" || doc.ShortName != "x-search" {
		t.Fatalf("identity %+v", doc)
	}
	if doc.StartURL != "/" || doc.Scope != "/" || doc.Display != "standalone" {
		t.Fatalf("display %+v", doc)
	}
	found := map[string]bool{"192x192": false, "512x512": false}
	for _, icon := range doc.Icons {
		if icon.Type != "image/png" || !hasPurpose(icon.Purpose, "any") {
			continue
		}
		if _, ok := found[icon.Sizes]; !ok {
			continue
		}
		found[icon.Sizes] = true
		assertIcon(t, srv, icon.Src, icon.Sizes)
	}
	for size, ok := range found {
		if !ok {
			t.Fatalf("missing %s icon: %s", size, body)
		}
	}
}

func hasPurpose(purpose, want string) bool {
	for _, part := range strings.Fields(purpose) {
		if part == want {
			return true
		}
	}
	return false
}

func assertIcon(t *testing.T, srv *httptest.Server, src, sizes string) {
	t.Helper()
	var width, height int
	if _, err := fmt.Sscanf(sizes, "%dx%d", &width, &height); err != nil {
		t.Fatalf("sizes %q: %v", sizes, err)
	}
	res, err := srv.Client().Get(srv.URL + src)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	if got := res.Header.Get("Content-Type"); got != "image/png" {
		t.Fatalf("content-type %s", got)
	}
	img, err := png.Decode(res.Body)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	b := img.Bounds()
	if b.Dx() != width || b.Dy() != height {
		t.Fatalf("size %dx%d", b.Dx(), b.Dy())
	}
}
