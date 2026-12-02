package application_test

import (
	"bytes"
	"context"
	"encoding/json"
	stdhttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-framework/internal/application"
)

func TestAppNotesHTTPAndOpenAPIIntegration(t *testing.T) {
	ctx := context.Background()
	app, err := application.NewApp(ctx, application.Config{
		HTTPAddr:        ":0",
		StorageMode:     application.StorageModeMemory,
		ShutdownTimeout: time.Second,
		HealthTimeout:   time.Second,
	}, nil)
	if err != nil {
		t.Fatalf("NewApp failed: %v", err)
	}
	defer app.Close()

	// 1. Technical health endpoint returns 200 UP in memory mode.
	rec := doJSON(t, app.Handler(), stdhttp.MethodGet, "/api/system/health", nil)
	if rec.Code != stdhttp.StatusOK {
		t.Fatalf("expected 200 health, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. OpenAPI 3.1 document exposes Chinese descriptions and all registered endpoints.
	rec = doJSON(t, app.Handler(), stdhttp.MethodGet, "/openapi.json", nil)
	if rec.Code != stdhttp.StatusOK {
		t.Fatalf("expected 200 openapi.json, got %d", rec.Code)
	}
	spec := rec.Body.String()
	for _, want := range []string{"/api/notes", "/api/notes/archive", "/api/system/health", "创建备忘项", "归档备忘项"} {
		if !strings.Contains(spec, want) {
			t.Fatalf("openapi.json missing expected token %q", want)
		}
	}

	// 3. Create note returns 201 Created.
	rec = doJSON(t, app.Handler(), stdhttp.MethodPost, "/api/notes", map[string]any{
		"slug":  "go-porto-template",
		"title": "Go Porto 模板",
		"body":  "通过架构守卫与 Huma OpenAPI 校验",
	})
	if rec.Code != stdhttp.StatusCreated {
		t.Fatalf("expected 201 create, got %d: %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID     string `json:"id"`
		Slug   string `json:"slug"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal created note: %v", err)
	}
	if created.ID == "" || created.Slug != "go-porto-template" || created.Status != "ACTIVE" {
		t.Fatalf("unexpected created note: %+v", created)
	}

	// 4. Duplicate slug returns 409 Conflict.
	rec = doJSON(t, app.Handler(), stdhttp.MethodPost, "/api/notes", map[string]any{
		"slug":  "go-porto-template",
		"title": "重复短码",
	})
	if rec.Code != stdhttp.StatusConflict {
		t.Fatalf("expected 409 duplicate slug, got %d: %s", rec.Code, rec.Body.String())
	}

	// 5. Get note by ID returns 200 OK.
	rec = doJSON(t, app.Handler(), stdhttp.MethodGet, "/api/notes/"+created.ID, nil)
	if rec.Code != stdhttp.StatusOK {
		t.Fatalf("expected 200 get, got %d: %s", rec.Code, rec.Body.String())
	}

	// 6. Archive note via JSON body returns 200 OK, and second archive returns 409 Conflict.
	rec = doJSON(t, app.Handler(), stdhttp.MethodPost, "/api/notes/archive", map[string]any{
		"noteId": created.ID,
	})
	if rec.Code != stdhttp.StatusOK {
		t.Fatalf("expected 200 archive, got %d: %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, app.Handler(), stdhttp.MethodPost, "/api/notes/archive", map[string]any{
		"noteId": created.ID,
	})
	if rec.Code != stdhttp.StatusConflict {
		t.Fatalf("expected 409 second archive, got %d: %s", rec.Code, rec.Body.String())
	}

	// 7. Unknown ID returns 404 Not Found.
	rec = doJSON(t, app.Handler(), stdhttp.MethodGet, "/api/notes/does-not-exist", nil)
	if rec.Code != stdhttp.StatusNotFound {
		t.Fatalf("expected 404 missing note, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAppPostgresModeLazyStartAndUnreachableHealth503(t *testing.T) {
	ctx := context.Background()
	app, err := application.NewApp(ctx, application.Config{
		HTTPAddr:        ":0",
		StorageMode:     application.StorageModePostgres,
		PostgresDSN:     "postgres://postgres:postgres@127.0.0.1:1/unreachable?sslmode=disable&connect_timeout=1",
		ShutdownTimeout: time.Second,
		HealthTimeout:   200 * time.Millisecond,
	}, nil)
	if err != nil {
		t.Fatalf("NewApp should initialize lazily without requiring live DB: %v", err)
	}
	defer app.Close()

	rec := doJSON(t, app.Handler(), stdhttp.MethodGet, "/api/system/health", nil)
	if rec.Code != stdhttp.StatusServiceUnavailable {
		t.Fatalf("expected 503 for unreachable postgres, got %d: %s", rec.Code, rec.Body.String())
	}
}

func doJSON(t *testing.T, handler stdhttp.Handler, method, path string, payload any) *httptest.ResponseRecorder {
	t.Helper()
	var body *bytes.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}
		body = bytes.NewReader(raw)
	} else {
		body = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, body)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}
