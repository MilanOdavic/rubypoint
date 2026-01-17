package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"homework-go/internal/store"
)

type Server struct {
	store     *store.Store
	authToken string
	logger    *slog.Logger
}

func NewServer(store *store.Store, authToken string, logger *slog.Logger) *Server {
	return &Server{
		store:     store,
		authToken: authToken,
		logger:    logger,
	}
}

func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("POST /debug/reset", s.handleDebugReset)
	mux.HandleFunc("GET /debug/stats", s.handleDebugStats)
	mux.HandleFunc("GET /v1/parts", s.requireAuth(s.handleListParts))
	mux.HandleFunc("GET /v1/parts/{id}", s.requireAuth(s.handleGetPart))
	mux.HandleFunc("PATCH /v1/parts/{id}/status", s.requireAuth(s.handleUpdatePartStatus))
}

func (s *Server) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		s.logger.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"duration", time.Since(start).String(),
		)
	})
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		expected := "Bearer " + s.authToken
		if auth != expected {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleDebugReset(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Reset(r.Context()); err != nil {
		w.Header().Set("Content-Type", "application/json")
		http.Error(w, `{"error":"reset failed"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "reset complete"})
}

func (s *Server) handleDebugStats(w http.ResponseWriter, r *http.Request) {
	stats, err := s.store.GetStats(r.Context())
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		http.Error(w, `{"error":"failed to get stats"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(stats)
}

func (s *Server) handleListParts(w http.ResponseWriter, r *http.Request) {
	parts, err := s.store.ListParts(r.Context())
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		http.Error(w, `{"error":"failed to list parts"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(parts)
}

func (s *Server) handleGetPart(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	part, err := s.store.GetPart(r.Context(), id)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		http.Error(w, `{"error":"failed to get part"}`, http.StatusInternalServerError)
		return
	}
	if part == nil {
		w.Header().Set("Content-Type", "application/json")
		http.Error(w, `{"error":"part not found"}`, http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(part)
}

func (s *Server) handleUpdatePartStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	var req struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.Header().Set("Content-Type", "application/json")
		http.Error(w, `{"error":"invalid request body"}`, http.StatusBadRequest)
		return
	}

	validStatuses := map[string]bool{
		"Draft":     true,
		"In Review": true,
		"Approved":  true,
		"Rejected":  true,
	}
	if !validStatuses[req.Status] {
		w.Header().Set("Content-Type", "application/json")
		http.Error(w, `{"error":"invalid status"}`, http.StatusBadRequest)
		return
	}

	requestID := r.Header.Get("X-Request-ID")
	if requestID == "" {
		requestID = generateRequestID()
	}

	idempotencyKey := r.Header.Get("Idempotency-Key")

	err := s.store.UpdatePartStatusIdempotent(r.Context(), id, req.Status, requestID, idempotencyKey)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			w.Header().Set("Content-Type", "application/json")
			http.Error(w, `{"error":"part not found"}`, http.StatusNotFound)
			return
		}
		if strings.Contains(err.Error(), "idempotency key used for different part") {
			w.Header().Set("Content-Type", "application/json")
			http.Error(w, `{"error":"idempotency key conflict"}`, http.StatusConflict)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		http.Error(w, `{"error":"failed to update status"}`, http.StatusInternalServerError)
		return
	}

	part, _ := s.store.GetPart(r.Context(), id)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(part)
}

func generateRequestID() string {
	return time.Now().Format("20060102150405")
}

func (s *Server) Middleware(next http.Handler) http.Handler {
	return s.loggingMiddleware(s.contextMiddleware(next))
}

func (s *Server) contextMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
