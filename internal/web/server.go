// Package web serves the checkpoint list and its forms.
package web

import (
	"embed"
	"errors"
	"html/template"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/dmingn/x-search-checkpoint/internal/checkpoint"
	"github.com/dmingn/x-search-checkpoint/internal/searchurl"
	"github.com/dmingn/x-search-checkpoint/internal/store"
	"github.com/dmingn/x-search-checkpoint/internal/version"
)

//go:embed templates/*.html
var templateFS embed.FS

// JST is fixed so the image does not need tzdata.
var jst = time.FixedZone("JST", 9*60*60)

const (
	msgEmptyQuery     = "Enter a query."
	msgDuplicateQuery = "That query already exists."
	msgNotFound       = "Condition not found."
	msgNoPrevious     = "There is no previous checkpoint."
	msgInvalidImport  = "The file is not a valid checkpoint document."
	msgMissingImport  = "Choose a JSON file."
	maxImportBytes    = 1 << 20
)

type Server struct {
	store     *store.Store
	now       func() time.Time
	templates *template.Template
}

func NewServer(st *store.Store, now func() time.Time) *Server {
	if now == nil {
		now = time.Now
	}
	return &Server{
		store:     st,
		now:       now,
		templates: template.Must(template.ParseFS(templateFS, "templates/*.html")),
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	registerStatic(mux)
	mux.HandleFunc("GET /{$}", s.index)
	mux.HandleFunc("POST /conditions", s.create)
	mux.HandleFunc("POST /conditions/{id}", s.update)
	mux.HandleFunc("POST /conditions/{id}/delete", s.delete)
	mux.HandleFunc("POST /conditions/{id}/checkpoint", s.checkpoint)
	mux.HandleFunc("POST /conditions/{id}/checkpoint/reset", s.reset)
	mux.HandleFunc("POST /conditions/{id}/checkpoint/restore", s.restore)
	mux.HandleFunc("GET /export", s.export)
	mux.HandleFunc("POST /import", s.importJSON)
	return http.NewCrossOriginProtection().Handler(mux)
}

type indexData struct {
	Version    string
	Rows       []row
	Error      string
	Draft      string
	Order      string
	SortGroups []sortGroup
}

type row struct {
	ID            string
	Query         string
	Since         string
	HasCheckpoint bool
	HasPrevious   bool
	SearchURL     string
}

func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	s.renderIndex(w, indexView{
		Status: http.StatusOK,
		Order:  parseOrder(r.URL.Query().Get("sort")),
	})
}

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	query := r.FormValue("query")
	order := parseOrder(r.FormValue("sort"))
	id, err := checkpoint.NewID()
	if err != nil {
		http.Error(w, "failed to create id", http.StatusInternalServerError)
		return
	}
	err = s.store.Update(func(doc *checkpoint.Document) error {
		return doc.Add(id, query)
	})
	if err != nil {
		s.renderMutationError(w, err, func(status int, msg string) {
			s.renderIndex(w, indexView{Status: status, Error: msg, Draft: query, Order: order})
		})
		return
	}
	http.Redirect(w, r, homePath(order), http.StatusSeeOther)
}

func (s *Server) update(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	query := r.FormValue("query")
	order := parseOrder(r.FormValue("sort"))
	err := s.store.Update(func(doc *checkpoint.Document) error {
		return doc.Update(id, query)
	})
	if err != nil {
		s.renderMutationError(w, err, func(status int, msg string) {
			s.renderIndex(w, indexView{Status: status, Error: msg, EditID: id, EditQuery: query, Order: order})
		})
		return
	}
	http.Redirect(w, r, homePath(order), http.StatusSeeOther)
}

func (s *Server) delete(w http.ResponseWriter, r *http.Request) {
	s.mutateAndRedirect(w, r, func(doc *checkpoint.Document) error {
		return doc.Delete(r.PathValue("id"))
	})
}

func (s *Server) checkpoint(w http.ResponseWriter, r *http.Request) {
	unix := s.now().Unix()
	s.mutateAndRedirect(w, r, func(doc *checkpoint.Document) error {
		return doc.SetSince(r.PathValue("id"), unix)
	})
}

func (s *Server) reset(w http.ResponseWriter, r *http.Request) {
	s.mutateAndRedirect(w, r, func(doc *checkpoint.Document) error {
		return doc.ClearSince(r.PathValue("id"))
	})
}

func (s *Server) restore(w http.ResponseWriter, r *http.Request) {
	s.mutateAndRedirect(w, r, func(doc *checkpoint.Document) error {
		return doc.RestorePrevious(r.PathValue("id"))
	})
}

func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	doc, err := s.store.Load()
	if err != nil {
		http.Error(w, "failed to load checkpoints", http.StatusInternalServerError)
		return
	}
	data, err := store.EncodeJSON(doc)
	if err != nil {
		http.Error(w, "failed to export checkpoints", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="checkpoints.json"`)
	if _, err := w.Write(data); err != nil {
		log.Printf("export: %v", err)
	}
}

func (s *Server) importJSON(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxImportBytes)
	if err := r.ParseMultipartForm(maxImportBytes); err != nil {
		s.renderIndex(w, indexView{Status: http.StatusBadRequest, Error: msgInvalidImport, Order: orderOldest})
		return
	}
	order := parseOrder(r.FormValue("sort"))

	file, _, err := r.FormFile("file")
	if err != nil {
		s.renderIndex(w, indexView{Status: http.StatusBadRequest, Error: msgMissingImport, Order: order})
		return
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		s.renderIndex(w, indexView{Status: http.StatusBadRequest, Error: msgInvalidImport, Order: order})
		return
	}
	doc, err := store.ParseJSON(data)
	if err != nil {
		s.renderIndex(w, indexView{Status: http.StatusBadRequest, Error: importErrorMessage(err), Order: order})
		return
	}
	if err := s.store.Replace(doc); err != nil {
		http.Error(w, "failed to update checkpoints", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, homePath(order), http.StatusSeeOther)
}

func importErrorMessage(err error) string {
	switch {
	case errors.Is(err, checkpoint.ErrEmptyQuery):
		return msgEmptyQuery
	case errors.Is(err, checkpoint.ErrDuplicateQuery):
		return msgDuplicateQuery
	default:
		return msgInvalidImport
	}
}

func (s *Server) mutateAndRedirect(w http.ResponseWriter, r *http.Request, fn func(*checkpoint.Document) error) {
	order := parseOrder(r.FormValue("sort"))
	if err := s.store.Update(fn); err != nil {
		s.renderMutationError(w, err, nil)
		return
	}
	http.Redirect(w, r, homePath(order), http.StatusSeeOther)
}

func (s *Server) renderMutationError(w http.ResponseWriter, err error, renderForm func(status int, msg string)) {
	status, msg, ok := clientMessage(err)
	if !ok || renderForm == nil {
		if msg == "" {
			msg = "failed to update checkpoints"
		}
		http.Error(w, msg, status)
		return
	}
	renderForm(status, msg)
}

func clientMessage(err error) (int, string, bool) {
	switch {
	case err == checkpoint.ErrEmptyQuery:
		return http.StatusBadRequest, msgEmptyQuery, true
	case err == checkpoint.ErrDuplicateQuery:
		return http.StatusBadRequest, msgDuplicateQuery, true
	case err == checkpoint.ErrNotFound:
		return http.StatusNotFound, msgNotFound, true
	case err == checkpoint.ErrNoPrevious:
		return http.StatusBadRequest, msgNoPrevious, true
	default:
		return http.StatusInternalServerError, "", false
	}
}

type indexView struct {
	Status    int
	Error     string
	Draft     string
	EditID    string
	EditQuery string
	Order     listOrder
}

func (s *Server) renderIndex(w http.ResponseWriter, view indexView) {
	doc, err := s.store.Load()
	if err != nil {
		http.Error(w, "failed to load checkpoints", http.StatusInternalServerError)
		return
	}
	order := view.Order
	if order == "" {
		order = orderOldest
	}
	s.render(w, view.Status, "index.html", indexData{
		Version:    version.String(),
		Rows:       rows(arrange(doc.Conditions, order), view.EditID, view.EditQuery),
		Error:      view.Error,
		Draft:      view.Draft,
		Order:      string(order),
		SortGroups: sortGroups(order),
	})
}

func (s *Server) render(w http.ResponseWriter, status int, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := s.templates.ExecuteTemplate(w, name, data); err != nil {
		log.Printf("render %s: %v", name, err)
	}
}

func rows(conditions []checkpoint.Condition, editID, editQuery string) []row {
	out := make([]row, 0, len(conditions))
	for _, c := range conditions {
		query := c.Query
		if c.ID == editID {
			query = editQuery
		}
		out = append(out, row{
			ID:            c.ID,
			Query:         query,
			Since:         formatSince(c.SinceTime),
			HasCheckpoint: c.SinceTime != nil,
			HasPrevious:   c.PreviousSinceTime != nil,
			SearchURL:     searchurl.Build(c.Query, c.SinceTime),
		})
	}
	return out
}

func formatSince(since *int64) string {
	if since == nil {
		return "none"
	}
	return time.Unix(*since, 0).In(jst).Format("2006-01-02 15:04:05")
}
