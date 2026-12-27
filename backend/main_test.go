package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func newTestServer() *Server {
	store := NewMemoryStore()
	return &Server{store: store}
}

func TestMemoryStoreCardCRUDAndMove(t *testing.T) {
	store := NewMemoryStore()
	card, err := store.CreateCard(t.Context(), Card{
		Title: "Implement tests", Description: "Unit tests only", ColumnID: 2, BoardID: 1, Position: 1,
	})
	if err != nil {
		t.Fatalf("CreateCard failed: %v", err)
	}
	if card.ID == 0 || card.Status != "todo" {
		t.Fatalf("unexpected created card: %+v", card)
	}

	card.Title = "Implement unit tests"
	card.Description = "Updated description"
	card, err = store.UpdateCard(t.Context(), card)
	if err != nil {
		t.Fatalf("UpdateCard failed: %v", err)
	}
	card, err = store.MoveCard(t.Context(), card.ID, 1, 3, 4)
	if err != nil {
		t.Fatalf("MoveCard failed: %v", err)
	}
	if card.ColumnID != 3 || card.Position != 4 {
		t.Fatalf("card was not moved: %+v", card)
	}

	if err := store.DeleteCard(t.Context(), card.ID); err != nil {
		t.Fatalf("DeleteCard failed: %v", err)
	}
	if _, err := store.GetCard(t.Context(), card.ID); err != ErrNotFound {
		t.Fatalf("GetCard after delete: got %v, want ErrNotFound", err)
	}
}

func TestCreateCardFromForm(t *testing.T) {
	srv := newTestServer()
	form := url.Values{
		"title": {"Create from form"}, "description": {"A card description"},
		"board_id": {"1"}, "column_id": {"2"}, "position": {"3"},
	}
	req := httptest.NewRequest(http.MethodPost, "/cards", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	srv.handleCreateCard(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var card Card
	if err := json.Unmarshal(rec.Body.Bytes(), &card); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if card.Title != "Create from form" || card.Description != "A card description" ||
		card.ColumnID != 2 || card.BoardID != 1 {
		t.Fatalf("unexpected card: %+v", card)
	}
}

func TestCreateCardRequiresTitle(t *testing.T) {
	srv := newTestServer()
	req := httptest.NewRequest(http.MethodPost, "/cards", strings.NewReader(`{"description":"missing title"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	srv.handleCreateCard(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestUpdateCardDescriptionPreservesTitle(t *testing.T) {
	srv := newTestServer()
	card, err := srv.store.CreateCard(t.Context(), Card{Title: "Original title", Description: "Original description"})
	if err != nil {
		t.Fatalf("CreateCard failed: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /cards/{id}/update", srv.handleUpdateCard)

	form := url.Values{"description": {"Updated description"}}
	req := httptest.NewRequest(http.MethodPost, "/cards/1/update", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	updated, err := srv.store.GetCard(t.Context(), card.ID)
	if err != nil {
		t.Fatalf("GetCard failed: %v", err)
	}
	if updated.Title != "Original title" || updated.Description != "Updated description" {
		t.Fatalf("unexpected updated card: %+v", updated)
	}
}
