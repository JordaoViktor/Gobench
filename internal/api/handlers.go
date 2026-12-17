package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"gobench/internal/benchmark"
)

const maxRequestBodyBytes = 8 << 10

type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string                 `json:"code"`
	Message string                 `json:"message"`
	Fields  []benchmark.FieldError `json:"fields,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string, fields []benchmark.FieldError) {
	writeJSON(w, status, errorBody{Error: errorDetail{Code: code, Message: message, Fields: fields}})
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleStartRun(w http.ResponseWriter, r *http.Request) {
	if !requireJSONContentType(w, r) {
		return
	}
	if r.ContentLength > maxRequestBodyBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "request_too_large", "request body exceeds 8 KiB", nil)
		return
	}
	body := http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	defer func() { _ = body.Close() }()

	cfg := benchmark.DefaultConfig()
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "request_too_large", "request body exceeds 8 KiB", nil)
			return
		}
		writeError(w, http.StatusBadRequest, "invalid_json", "request body must be a valid JSON object with known fields", nil)
		return
	}
	var extra struct{}
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body must contain a single JSON object", nil)
		return
	}

	snap, err := s.manager.Start(cfg)
	if err != nil {
		var ve *benchmark.ValidationError
		if errors.As(err, &ve) {
			writeError(w, http.StatusBadRequest, "invalid_request", ve.Error(), ve.Fields)
			return
		}
		if errors.Is(err, ErrActiveRun) {
			writeError(w, http.StatusConflict, "run_active", "another benchmark run is already active", nil)
			return
		}
		s.logger.Error("failed to start run", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to start run", nil)
		return
	}
	s.logger.Info("run started", "run_id", snap.RunID, "requests", snap.Config.Requests, "concurrency", snap.Config.Concurrency, "max_rps", snap.Config.MaxRPS)
	w.Header().Set("Location", "/api/v1/runs/"+snap.RunID)
	writeJSON(w, http.StatusAccepted, snap)
}

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	run, ok := s.manager.Get(id)
	if !ok {
		writeError(w, http.StatusNotFound, "run_not_found", "run not found or expired", nil)
		return
	}
	writeJSON(w, http.StatusOK, run.Snapshot())
}

func (s *Server) handleCancelRun(w http.ResponseWriter, r *http.Request) {
	if !requireJSONContentType(w, r) {
		return
	}
	if r.ContentLength > maxRequestBodyBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "request_too_large", "request body exceeds 8 KiB", nil)
		return
	}
	body := http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	defer func() { _ = body.Close() }()
	_, _ = io.Copy(io.Discard, body)

	id := r.PathValue("id")
	snap, ok := s.manager.Cancel(id)
	if !ok {
		writeError(w, http.StatusNotFound, "run_not_found", "run not found or expired", nil)
		return
	}
	s.logger.Info("run cancel requested", "run_id", id)
	writeJSON(w, http.StatusOK, snap)
}

func requireJSONContentType(w http.ResponseWriter, r *http.Request) bool {
	ct := r.Header.Get("Content-Type")
	mediaType := ct
	if idx := strings.IndexByte(ct, ';'); idx >= 0 {
		mediaType = ct[:idx]
	}
	if !strings.EqualFold(strings.TrimSpace(mediaType), "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type must be application/json", nil)
		return false
	}
	return true
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 100 {
			writeError(w, http.StatusBadRequest, "invalid_request", "limit must be an integer between 1 and 100", []benchmark.FieldError{{Field: "limit", Message: "must be between 1 and 100"}})
			return
		}
		limit = parsed
	}
	runs, err := s.manager.History(limit)
	if err != nil {
		s.logger.Error("failed to list history", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to load history", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

func (s *Server) handleCompare(w http.ResponseWriter, r *http.Request) {
	currentID := r.PathValue("id")
	baselineID := r.URL.Query().Get("baseline")
	if baselineID == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "baseline query parameter is required", []benchmark.FieldError{{Field: "baseline", Message: "baseline run id is required"}})
		return
	}
	current, ok := s.manager.Lookup(currentID)
	if !ok {
		writeError(w, http.StatusNotFound, "run_not_found", "run not found or expired", nil)
		return
	}
	baseline, ok := s.manager.Lookup(baselineID)
	if !ok {
		writeError(w, http.StatusNotFound, "baseline_not_found", "baseline run not found or expired", nil)
		return
	}
	writeJSON(w, http.StatusOK, CompareSnapshots(current, baseline))
}
