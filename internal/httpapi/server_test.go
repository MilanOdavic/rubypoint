package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"homework-go/internal/store"
)

func setupTestServer(t *testing.T) (*Server, *store.Store, func()) {
	tmpFile := "test_handler.db"
	st, err := store.New(tmpFile)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}

	if err := st.Reset(context.Background()); err != nil {
		t.Fatalf("failed to reset: %v", err)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	srv := NewServer(st, "test-token", logger)

	cleanup := func() {
		st.Close()
		os.Remove(tmpFile)
	}

	return srv, st, cleanup
}

func TestHandleHealth(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/healthz", nil)
	w := httptest.NewRecorder()

	srv.handleHealth(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	var resp map[string]string
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if resp["status"] != "ok" {
		t.Errorf("expected status 'ok', got %s", resp["status"])
	}
}

func TestHandleListParts(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/v1/parts", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	w := httptest.NewRecorder()

	srv.handleListParts(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	var parts []store.Part
	if err := json.NewDecoder(w.Body).Decode(&parts); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(parts) != 6 {
		t.Errorf("expected 6 parts, got %d", len(parts))
	}
}

func TestHandleGetPart(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/v1/parts/part-001", nil)
	req.SetPathValue("id", "part-001")
	req.Header.Set("Authorization", "Bearer test-token")
	w := httptest.NewRecorder()

	srv.handleGetPart(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	var part store.Part
	if err := json.NewDecoder(w.Body).Decode(&part); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if part.ID != "part-001" {
		t.Errorf("expected part-001, got %s", part.ID)
	}
}

func TestHandleGetPartNotFound(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/v1/parts/nonexistent", nil)
	req.SetPathValue("id", "nonexistent")
	req.Header.Set("Authorization", "Bearer test-token")
	w := httptest.NewRecorder()

	srv.handleGetPart(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status 404, got %d", w.Code)
	}
}

func TestHandleUpdatePartStatus(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	body := bytes.NewBufferString(`{"status":"Approved"}`)
	req := httptest.NewRequest("PATCH", "/v1/parts/part-003/status", body)
	req.SetPathValue("id", "part-003")
	req.Header.Set("Authorization", "Bearer test-token")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	srv.handleUpdatePartStatus(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	var part store.Part
	if err := json.NewDecoder(w.Body).Decode(&part); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if part.Status != "Approved" {
		t.Errorf("expected status 'Approved', got %s", part.Status)
	}
}

func TestHandleUpdatePartStatusInvalid(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	body := bytes.NewBufferString(`{"status":"InvalidStatus"}`)
	req := httptest.NewRequest("PATCH", "/v1/parts/part-003/status", body)
	req.SetPathValue("id", "part-003")
	req.Header.Set("Authorization", "Bearer test-token")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	srv.handleUpdatePartStatus(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", w.Code)
	}
}

func TestRequireAuth(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/v1/parts", nil)
	w := httptest.NewRecorder()

	handler := srv.requireAuth(srv.handleListParts)
	handler(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected status 401, got %d", w.Code)
	}
}
