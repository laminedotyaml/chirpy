package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRespondWithJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	payload := map[string]string{"hello": "world"}

	if err := respondWithJSON(rec, http.StatusCreated, payload); err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}

	if rec.Code != http.StatusCreated {
		t.Errorf("status = %d; esperado %d", rec.Code, http.StatusCreated)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q; esperado application/json", ct)
	}
	if cors := rec.Header().Get("Access-Control-Allow-Origin"); cors != "*" {
		t.Errorf("Access-Control-Allow-Origin = %q; esperado *", cors)
	}

	var got map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("corpo não é JSON válido: %v", err)
	}
	if got["hello"] != "world" {
		t.Errorf("corpo = %v; esperado %v", got, payload)
	}
}

func TestRespondWithJSON_PayloadInvalido(t *testing.T) {
	rec := httptest.NewRecorder()

	// canais não podem ser convertidos em JSON
	err := respondWithJSON(rec, http.StatusOK, make(chan int))
	if err == nil {
		t.Fatal("esperava erro ao serializar um canal, veio nil")
	}
}

func TestRespondWithError(t *testing.T) {
	rec := httptest.NewRecorder()

	if err := respondWithError(rec, http.StatusBadRequest, "Chirp is too long"); err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d; esperado %d", rec.Code, http.StatusBadRequest)
	}

	var got map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("corpo não é JSON válido: %v", err)
	}
	if got["error"] != "Chirp is too long" {
		t.Errorf("error = %q; esperado %q", got["error"], "Chirp is too long")
	}
}

func TestMiddlewareMetricsInc(t *testing.T) {
	cfg := &apiConfig{}
	chamadas := 0

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chamadas++
		w.WriteHeader(http.StatusOK)
	})
	handler := cfg.middlewareMetricsInc(next)

	const total = 3
	for i := 0; i < total; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/app/", nil)
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("status = %d; esperado %d", rec.Code, http.StatusOK)
		}
	}

	if got := cfg.fileserverHits.Load(); got != total {
		t.Errorf("fileserverHits = %d; esperado %d", got, total)
	}
	if chamadas != total {
		t.Errorf("handler seguinte chamado %d vezes; esperado %d", chamadas, total)
	}
}
