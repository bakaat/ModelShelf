package httpapi

import (
	"errors"
	"net/http"
	"time"

	"modelshelf/api/internal/auth"
	"modelshelf/api/internal/store"
)

// registerMissing adds missing-model review routes.
func registerMissing(mux *http.ServeMux, s *server) {
	mux.HandleFunc("GET /api/missing", s.needDB(s.listMissing))
	mux.HandleFunc("POST /api/missing/{id}/migrate", s.needDB(s.migrateMissing))
	mux.HandleFunc("POST /api/missing/{id}/dismiss", s.needDB(s.dismissMissing))
	mux.HandleFunc("DELETE /api/missing/{id}", s.needDB(s.deleteMissing))
}

type suggestionResponse struct {
	Model   modelSummaryResponse `json:"model"`
	Score   float64              `json:"score"`
	Matched int                  `json:"matched"`
	Total   int                  `json:"total"`
}

type missingItemResponse struct {
	Model        modelSummaryResponse `json:"model"`
	MissingSince time.Time            `json:"missing_since"`
	Suggestion   *suggestionResponse  `json:"suggestion"`
}

func (s *server) listMissing(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListMissing(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := make([]missingItemResponse, len(items))
	for i, it := range items {
		item := missingItemResponse{
			Model:        toModelSummary(it.Model),
			MissingSince: it.MissingSince.UTC(),
		}
		if it.Suggestion != nil {
			item.Suggestion = &suggestionResponse{
				Model:   toModelSummary(it.Suggestion.Model),
				Score:   it.Suggestion.Score,
				Matched: it.Suggestion.Matched,
				Total:   it.Suggestion.Total,
			}
		}
		out[i] = item
	}
	writeJSON(w, http.StatusOK, map[string][]missingItemResponse{"items": out})
}

func (s *server) migrateMissing(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, auth.MissingWrite, nil) {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body struct {
		TargetModelID int64 `json:"target_model_id"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.TargetModelID <= 0 {
		writeError(w, http.StatusBadRequest, codeBadRequest, "target_model_id must be a positive integer")
		return
	}
	err := s.Store.Migrate(r.Context(), id, body.TargetModelID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, "Model not found")
		return
	case errors.Is(err, store.ErrNotMissing):
		writeError(w, http.StatusConflict, codeConflict, "Model is not missing")
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) dismissMissing(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, auth.MissingWrite, nil) {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body struct {
		CandidateModelID int64 `json:"candidate_model_id"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.CandidateModelID <= 0 {
		writeError(w, http.StatusBadRequest, codeBadRequest, "candidate_model_id must be a positive integer")
		return
	}
	err := s.Store.DismissSuggestion(r.Context(), id, body.CandidateModelID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "Suggestion not found")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) deleteMissing(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, auth.MissingWrite, nil) {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	err := s.Store.DeleteMissing(r.Context(), id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, "Model not found")
		return
	case errors.Is(err, store.ErrNotMissing):
		writeError(w, http.StatusConflict, codeConflict, "Model is not missing")
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
