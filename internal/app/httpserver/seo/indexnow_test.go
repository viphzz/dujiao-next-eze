package seo

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestIndexNowService_KeyVerificationAndPush(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := newMemorySEOContainer(t)
	svc := NewIndexNowService(c)

	key1, err := svc.GetOrCreateKey()
	if err != nil {
		t.Fatalf("GetOrCreateKey: %v", err)
	}
	if !isValidIndexNowKey(key1) {
		t.Fatalf("invalid key format: %q", key1)
	}

	// Key persists across fresh service instances
	svc2 := NewIndexNowService(c)
	key2, err := svc2.GetOrCreateKey()
	if err != nil || key2 != key1 {
		t.Fatalf("persisted key mismatch: got %q err=%v, want %q", key2, err, key1)
	}

	// Middleware serves matching /<key>.txt and falls through on mismatch
	r := gin.New()
	r.Use(svc.KeyVerificationMiddleware())
	r.NoRoute(func(ctx *gin.Context) {
		ctx.String(http.StatusNotFound, "not found")
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/"+key1+".txt", nil))
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != key1 {
		t.Fatalf("key file response code=%d body=%q", w.Code, w.Body.String())
	}

	wMismatch := httptest.NewRecorder()
	r.ServeHTTP(wMismatch, httptest.NewRequest(http.MethodGet, "/"+strings.Repeat("a", 32)+".txt", nil))
	if wMismatch.Code != http.StatusNotFound {
		t.Fatalf("mismatched key file should not intercept, got %d", wMismatch.Code)
	}

	// Push sends valid IndexNow JSON payload
	var captured struct {
		Host        string   `json:"host"`
		Key         string   `json:"key"`
		KeyLocation string   `json:"keyLocation"`
		URLList     []string `json:"urlList"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&captured); err != nil {
			t.Fatalf("decode payload: %v", err)
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	svc.endpoint = srv.URL
	res, err := svc.Push(context.Background(), "https://eze.ee", nil)
	if err != nil {
		t.Fatalf("Push failed: %v", err)
	}
	if !res.Accepted || res.StatusCode != http.StatusAccepted || res.SubmittedCount == 0 {
		t.Fatalf("unexpected push result: %+v", res)
	}
	if captured.Host != "eze.ee" || captured.Key != key1 || captured.KeyLocation != "https://eze.ee/"+key1+".txt" {
		t.Fatalf("unexpected IndexNow payload: %+v", captured)
	}
	if len(captured.URLList) == 0 {
		t.Fatal("expected non-empty urlList")
	}
}
