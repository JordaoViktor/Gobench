package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"gobench/internal/benchmark"
)

const (
	sseHeartbeatInterval = 15 * time.Second
	sseWriteTimeout      = 10 * time.Second
)

func (s *Server) handleRunEvents(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	run, ok := s.manager.Get(id)
	if !ok {
		writeError(w, http.StatusNotFound, "run_not_found", "run not found or expired", nil)
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming_unsupported", "streaming is not supported by this server", nil)
		return
	}
	controller := http.NewResponseController(w)

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()
	s.logger.Info("sse connected", "run_id", id)

	heartbeat := time.NewTicker(sseHeartbeatInterval)
	defer heartbeat.Stop()

	writeEvent := func(event string, snap benchmark.Snapshot) error {
		payload, err := json.Marshal(snap)
		if err != nil {
			return err
		}
		if err := controller.SetWriteDeadline(time.Now().Add(sseWriteTimeout)); err != nil {
			// Servers without write deadline support may return an error; keep streaming.
		}
		_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, payload)
		if err != nil {
			return err
		}
		flusher.Flush()
		return nil
	}

	for {
		snap, notify := run.snapshotAndSubscribe()
		event := eventForStatus(snap.Status)
		if err := writeEvent(event, snap); err != nil {
			return
		}
		if snap.Status != benchmark.StatusRunning {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-notify:
		case <-heartbeat.C:
			if err := controller.SetWriteDeadline(time.Now().Add(sseWriteTimeout)); err == nil {
				if _, err := fmt.Fprint(w, ": heartbeat\n\n"); err != nil {
					return
				}
				flusher.Flush()
			} else {
				if _, err := fmt.Fprint(w, ": heartbeat\n\n"); err != nil {
					return
				}
				flusher.Flush()
			}
		}
	}
}

func eventForStatus(status benchmark.Status) string {
	switch status {
	case benchmark.StatusCompleted:
		return "completed"
	case benchmark.StatusCanceled:
		return "canceled"
	case benchmark.StatusFailed:
		return "failed"
	default:
		return "progress"
	}
}
