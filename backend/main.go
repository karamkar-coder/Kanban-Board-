package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Card struct {
	ID     int    `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

type Server struct {
	db *pgxpool.Pool
}

func main() {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL environment variable is required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Fatalf("unable to create connection pool: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("unable to ping database: %v", err)
	}

	if err := initAndSeed(ctx, pool); err != nil {
		log.Fatalf("failed to initialize and seed database: %v", err)
	}

	srv := &Server{db: pool}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /", srv.handleHomeText)
	mux.HandleFunc("GET /cards", srv.handleListCards)
	mux.HandleFunc("POST /cards", srv.handleCreateCard)
	mux.HandleFunc("GET /cards/{id}", srv.handleGetCard)
	mux.HandleFunc("PUT /cards/{id}", srv.handleUpdateCard)
	mux.HandleFunc("DELETE /cards/{id}", srv.handleDeleteCard)

	log.Println("Listening on :8080...")
	if err := http.ListenAndServe(":8080", mux); err != nil {
		log.Fatal(err)
	}
}

func initAndSeed(ctx context.Context, db *pgxpool.Pool) error {
	const createTableSQL = `
CREATE TABLE IF NOT EXISTS cards (
	id SERIAL PRIMARY KEY,
	title TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'todo'
);`
	if _, err := db.Exec(ctx, createTableSQL); err != nil {
		return err
	}

	var count int
	if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM cards`).Scan(&count); err != nil {
		return err
	}

	if count == 0 {
		samples := []struct {
			title  string
			status string
		}{
			{"Set up project repository", "done"},
			{"Connect Go API to PostgreSQL", "in-progress"},
			{"Build Kanban board UI", "todo"},
		}
		for _, s := range samples {
			if _, err := db.Exec(ctx, `INSERT INTO cards (title, status) VALUES ($1, $2)`, s.title, s.status); err != nil {
				return err
			}
		}
	}

	return nil
}

func (s *Server) handleHomeText(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, title, status FROM cards ORDER BY id`)
	if err != nil {
		http.Error(w, "failed to load cards", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var b strings.Builder
	b.WriteString("Kanban Cards:\n")
	for rows.Next() {
		var c Card
		if err := rows.Scan(&c.ID, &c.Title, &c.Status); err != nil {
			http.Error(w, "failed to read card row", http.StatusInternalServerError)
			return
		}
		fmt.Fprintf(&b, "- [%d] (%s) %s\n", c.ID, c.Status, c.Title)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "row iteration error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprint(w, b.String())
}

func (s *Server) handleListCards(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, title, status FROM cards ORDER BY id`)
	if err != nil {
		http.Error(w, "failed to query cards", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	cards := make([]Card, 0)
	for rows.Next() {
		var c Card
		if err := rows.Scan(&c.ID, &c.Title, &c.Status); err != nil {
			http.Error(w, "failed to scan card", http.StatusInternalServerError)
			return
		}
		cards = append(cards, c)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "row error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, cards)
}

func (s *Server) handleCreateCard(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Title  string `json:"title"`
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	input.Title = strings.TrimSpace(input.Title)
	input.Status = strings.TrimSpace(input.Status)
	if input.Title == "" {
		http.Error(w, "title is required", http.StatusBadRequest)
		return
	}
	if input.Status == "" {
		input.Status = "todo"
	}

	var created Card
	err := s.db.QueryRow(
		r.Context(),
		`INSERT INTO cards (title, status) VALUES ($1, $2) RETURNING id, title, status`,
		input.Title, input.Status,
	).Scan(&created.ID, &created.Title, &created.Status)
	if err != nil {
		http.Error(w, "failed to create card", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleGetCard(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid card id", http.StatusBadRequest)
		return
	}

	var c Card
	err = s.db.QueryRow(
		r.Context(),
		`SELECT id, title, status FROM cards WHERE id = $1`,
		id,
	).Scan(&c.ID, &c.Title, &c.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "card not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "failed to fetch card", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleUpdateCard(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid card id", http.StatusBadRequest)
		return
	}

	var input struct {
		Title  string `json:"title"`
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	input.Title = strings.TrimSpace(input.Title)
	input.Status = strings.TrimSpace(input.Status)
	if input.Title == "" || input.Status == "" {
		http.Error(w, "title and status are required", http.StatusBadRequest)
		return
	}

	var updated Card
	err = s.db.QueryRow(
		r.Context(),
		`UPDATE cards SET title = $1, status = $2 WHERE id = $3 RETURNING id, title, status`,
		input.Title, input.Status, id,
	).Scan(&updated.ID, &updated.Title, &updated.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "card not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "failed to update card", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteCard(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid card id", http.StatusBadRequest)
		return
	}

	cmdTag, err := s.db.Exec(r.Context(), `DELETE FROM cards WHERE id = $1`, id)
	if err != nil {
		http.Error(w, "failed to delete card", http.StatusInternalServerError)
		return
	}
	if cmdTag.RowsAffected() == 0 {
		http.Error(w, "card not found", http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func parseID(raw string) (int, error) {
	id, err := strconv.Atoi(raw)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
