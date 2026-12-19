package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"modelshelf/api/internal/auth"
	"modelshelf/api/internal/store"
)

// registerCatalogue adds model, tag and folder routes.
func registerCatalogue(mux *http.ServeMux, s *server) {
	mux.HandleFunc("GET /api/models", s.needDB(s.listModels))
	mux.HandleFunc("GET /api/models/{id}", s.needDB(s.getModel))
	mux.HandleFunc("PATCH /api/models/{id}", s.needDB(s.patchModel))
	mux.HandleFunc("PUT /api/models/{id}/printed", s.needDB(s.putPrinted))
	mux.HandleFunc("DELETE /api/models/{id}/printed", s.needDB(s.deletePrinted))
	mux.HandleFunc("PUT /api/models/{id}/tags", s.needDB(s.putTags))
	mux.HandleFunc("PUT /api/models/{id}/cover", s.needDB(s.putCover))
	mux.HandleFunc("GET /api/folders", s.needDB(s.listFolders))
	mux.HandleFunc("GET /api/tags", s.needDB(s.listTags))
}

const (
	maxDisplayNameLen = 200
	maxTagsPerModel   = 200
	maxTagLen         = 100
)

type printedByResponse struct {
	User      string    `json:"user"`
	PrintedAt time.Time `json:"printed_at"`
}

type modelSummaryResponse struct {
	ID           int64               `json:"id"`
	Name         string              `json:"name"`
	DirName      string              `json:"dir_name"`
	Folder       string              `json:"folder"`
	LibraryID    int64               `json:"library_id"`
	LibraryLabel string              `json:"library_label"`
	Status       string              `json:"status"`
	Tags         []string            `json:"tags"`
	PrintedBy    []printedByResponse `json:"printed_by"`
	CoverFileID  *int64              `json:"cover_file_id"`
	FileCount    int                 `json:"file_count"`
	TotalSize    int64               `json:"total_size"`
	HasZip       bool                `json:"has_zip"`
	CreatedAt    time.Time           `json:"created_at"`
}

type fileResponse struct {
	ID          int64     `json:"id"`
	RelPath     string    `json:"rel_path"`
	Kind        string    `json:"kind"`
	Size        int64     `json:"size"`
	ModTime     time.Time `json:"mtime"`
	Previewable bool      `json:"previewable"`
}

type modelDetailResponse struct {
	modelSummaryResponse
	Path        string         `json:"path"`
	DisplayName *string        `json:"display_name"`
	Files       []fileResponse `json:"files"`
}

type modelListResponse struct {
	Items   []modelSummaryResponse `json:"items"`
	Total   int                    `json:"total"`
	Page    int                    `json:"page"`
	PerPage int                    `json:"per_page"`
}

type tagCountResponse struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type folderResponse struct {
	LibraryID int64            `json:"library_id"`
	Path      string           `json:"path"`
	Count     int              `json:"count"`
	Children  []folderResponse `json:"children"`
}

func toModelSummary(m store.ModelSummary) modelSummaryResponse {
	tags := m.Tags
	if tags == nil {
		tags = []string{}
	}
	pb := make([]printedByResponse, len(m.PrintedBy))
	for i, p := range m.PrintedBy {
		pb[i] = printedByResponse{User: p.Username, PrintedAt: p.PrintedAt.UTC()}
	}
	return modelSummaryResponse{
		ID:           m.ID,
		Name:         m.Name,
		DirName:      m.DirName,
		Folder:       m.Folder,
		LibraryID:    m.LibraryID,
		LibraryLabel: m.LibraryLabel,
		Status:       m.Status,
		Tags:         tags,
		PrintedBy:    pb,
		CoverFileID:  m.CoverFileID,
		FileCount:    m.FileCount,
		TotalSize:    m.TotalSize,
		HasZip:       m.HasZip,
		CreatedAt:    m.CreatedAt.UTC(),
	}
}

func toFolderResponse(n store.FolderNode) folderResponse {
	children := make([]folderResponse, len(n.Children))
	for i, c := range n.Children {
		children[i] = toFolderResponse(c)
	}
	return folderResponse{
		LibraryID: n.LibraryID,
		Path:      n.Path,
		Count:     n.Count,
		Children:  children,
	}
}

// errUnauthenticated is returned by parseListQuery when a filter needs a login.
var errUnauthenticated = errors.New("Log in to do that")

// parseListQuery parses and validates /api/models query parameters.
func parseListQuery(r *http.Request) (store.ListQuery, error) {
	vals := r.URL.Query()
	var q store.ListQuery
	q.Q = vals.Get("q")
	q.Folder = vals.Get("folder")
	q.Sort = vals.Get("sort")
	if strings.ContainsRune(q.Q, 0) || strings.ContainsRune(q.Folder, 0) {
		return q, errors.New("query contains invalid character")
	}

	if raw := vals.Get("library"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			return q, errors.New("library must be a positive integer")
		}
		q.LibraryID = id
	}

	if raw := vals.Get("tags"); raw != "" {
		if strings.ContainsRune(raw, 0) {
			return q, errors.New("tags contain invalid character")
		}
		for _, part := range strings.Split(raw, ",") {
			if t := strings.TrimSpace(part); t != "" {
				q.Tags = append(q.Tags, t)
			}
		}
	}

	if raw := vals.Get("printed"); raw != "" {
		switch raw {
		case "true":
			v := true
			q.Printed = &v
		case "false":
			v := false
			q.Printed = &v
		default:
			return q, errors.New("printed must be true or false")
		}
		// printed_by only qualifies printed; alone it is ignored.
		if by := vals.Get("printed_by"); by != "" {
			if by != "me" {
				return q, errors.New("printed_by must be me")
			}
			u := auth.Current(r)
			if !u.LoggedIn() {
				return q, errUnauthenticated
			}
			q.PrintedBy = u.ID
		}
	}

	status := vals.Get("status")
	switch status {
	case "":
		q.Status = "present"
	case "present", "missing":
		q.Status = status
	default:
		return q, errors.New("status must be present or missing")
	}

	page, err := queryInt(r, "page", 1, 1, 100000)
	if err != nil {
		return q, err
	}
	perPage, err := queryInt(r, "per_page", 48, 1, 200)
	if err != nil {
		return q, err
	}
	q.Page, q.PerPage = page, perPage
	return q, nil
}

func (s *server) listModels(w http.ResponseWriter, r *http.Request) {
	q, err := parseListQuery(r)
	if errors.Is(err, errUnauthenticated) {
		writeError(w, http.StatusUnauthorized, codeUnauthenticated, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, codeBadRequest, err.Error())
		return
	}
	page, err := s.Store.ListModels(r.Context(), q)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	items := make([]modelSummaryResponse, len(page.Items))
	for i, m := range page.Items {
		items[i] = toModelSummary(m)
	}
	writeJSON(w, http.StatusOK, modelListResponse{
		Items:   items,
		Total:   page.Total,
		Page:    page.Page,
		PerPage: page.PerPage,
	})
}

func (s *server) writeModelDetail(w http.ResponseWriter, r *http.Request, id int64) {
	ctx := r.Context()
	d, err := s.Store.GetModel(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "Model not found")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	maxMB := s.Settings.Fallback().Values.PreviewMaxMB
	if eff, err := s.Settings.Get(ctx); err != nil {
		s.Log.Warn("model detail: load settings", "err", err)
	} else {
		maxMB = eff.Values.PreviewMaxMB
	}
	maxBytes := int64(maxMB) << 20

	files := make([]fileResponse, len(d.Files))
	for i, f := range d.Files {
		files[i] = fileResponse{
			ID:          f.ID,
			RelPath:     f.RelPath,
			Kind:        f.Kind,
			Size:        f.Size,
			ModTime:     f.ModTime.UTC(),
			Previewable: f.Kind == "model" && f.Size <= maxBytes,
		}
	}
	writeJSON(w, http.StatusOK, modelDetailResponse{
		modelSummaryResponse: toModelSummary(d.ModelSummary),
		Path:                 d.AbsPath,
		DisplayName:          d.DisplayName,
		Files:                files,
	})
}

func (s *server) getModel(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	s.writeModelDetail(w, r, id)
}

func (s *server) patchModel(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, auth.ModelWrite, nil) {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var raw map[string]json.RawMessage
	if !readJSON(w, r, &raw) {
		return
	}
	val, present := raw["display_name"]
	if !present {
		writeError(w, http.StatusBadRequest, codeBadRequest, "display_name is required")
		return
	}
	var name *string
	if err := json.Unmarshal(val, &name); err != nil {
		writeError(w, http.StatusBadRequest, codeBadRequest, "display_name must be a string or null")
		return
	}
	if name != nil {
		if strings.ContainsRune(*name, 0) {
			writeError(w, http.StatusBadRequest, codeBadRequest, "display_name contains invalid character")
			return
		}
		if utf8.RuneCountInString(strings.TrimSpace(*name)) > maxDisplayNameLen {
			writeError(w, http.StatusBadRequest, codeBadRequest, "display_name is too long")
			return
		}
	}
	err := s.Store.SetDisplayName(r.Context(), id, name)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "Model not found")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	s.writeModelDetail(w, r, id)
}

func (s *server) putPrinted(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, auth.PrintedWrite, nil) {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	at := time.Now().UTC()
	hasBody := false
	if r.Body != nil {
		var buf [1]byte
		n, err := r.Body.Read(buf[:])
		if n > 0 {
			hasBody = true
			r.Body = struct {
				io.Reader
				io.Closer
			}{io.MultiReader(bytes.NewReader(buf[:n]), r.Body), r.Body}
		} else if err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, codeBadRequest, "Invalid request body")
			return
		}
	}
	if hasBody {
		var body struct {
			PrintedAt *string `json:"printed_at"`
		}
		if !readJSON(w, r, &body) {
			return
		}
		if body.PrintedAt != nil && *body.PrintedAt != "" {
			parsed, err := time.Parse(time.RFC3339, *body.PrintedAt)
			if err != nil {
				writeError(w, http.StatusBadRequest, codeBadRequest, "printed_at must be an RFC3339 timestamp")
				return
			}
			at = parsed.UTC()
		}
	}
	err := s.Store.MarkPrinted(r.Context(), id, auth.Current(r).ID, at)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "Model not found")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) deletePrinted(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, auth.PrintedWrite, nil) {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.Store.UnmarkPrinted(r.Context(), id, auth.Current(r).ID); err != nil {
		s.internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) putTags(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, auth.TagsWrite, nil) {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var names []string
	if !readJSON(w, r, &names) {
		return
	}
	if names == nil {
		writeError(w, http.StatusBadRequest, codeBadRequest, "Tags must be a JSON array")
		return
	}
	if len(names) > maxTagsPerModel {
		writeError(w, http.StatusBadRequest, codeBadRequest, "Too many tags")
		return
	}
	for _, t := range names {
		if strings.ContainsRune(t, 0) {
			writeError(w, http.StatusBadRequest, codeBadRequest, "Tag contains invalid character")
			return
		}
		if utf8.RuneCountInString(strings.TrimSpace(t)) > maxTagLen {
			writeError(w, http.StatusBadRequest, codeBadRequest, "Tag is too long")
			return
		}
	}
	out, err := s.Store.SetTags(r.Context(), id, names)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "Model not found")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if out == nil {
		out = []string{}
	}
	writeJSON(w, http.StatusOK, map[string][]string{"tags": out})
}

// putCover pins {"file_id": N}, an image of the model, as its cover. Only the
// database changes.
func (s *server) putCover(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, auth.ModelWrite, nil) {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body struct {
		FileID *int64 `json:"file_id"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.FileID == nil || *body.FileID <= 0 {
		writeError(w, http.StatusBadRequest, codeBadRequest, "file_id must be a positive integer")
		return
	}
	err := s.Store.SetCover(r.Context(), id, *body.FileID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, "Model not found")
	case errors.Is(err, store.ErrNotCoverImage):
		writeError(w, http.StatusBadRequest, codeBadRequest, "The cover must be an image of this model")
	case err != nil:
		s.internalError(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *server) listTags(w http.ResponseWriter, r *http.Request) {
	tags, err := s.Store.ListTags(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := make([]tagCountResponse, len(tags))
	for i, tc := range tags {
		out[i] = tagCountResponse{Name: tc.Name, Count: tc.Count}
	}
	writeJSON(w, http.StatusOK, map[string][]tagCountResponse{"tags": out})
}

func (s *server) listFolders(w http.ResponseWriter, r *http.Request) {
	nodes, err := s.Store.FolderTree(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := make([]folderResponse, len(nodes))
	for i, n := range nodes {
		out[i] = toFolderResponse(n)
	}
	writeJSON(w, http.StatusOK, map[string][]folderResponse{"folders": out})
}
