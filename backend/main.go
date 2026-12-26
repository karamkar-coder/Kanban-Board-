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

	"github.com/jackc/pgx/v5/pgxpool"
)

type Server struct {
	store Store
}

func main() {
	dbURL := os.Getenv("DATABASE_URL")
	var srv *Server
	if dbURL == "" {
		log.Println("DATABASE_URL is not set; using the in-memory store")
		srv = &Server{store: NewMemoryStore()}
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		pool, err := pgxpool.New(ctx, dbURL)
		if err != nil {
			cancel()
			log.Fatalf("unable to create connection pool: %v", err)
		}
		if err := pool.Ping(ctx); err != nil {
			cancel()
			pool.Close()
			log.Fatalf("unable to ping database: %v", err)
		}
		cancel()

		store := NewPostgresStore(pool)
		if err := store.Init(context.Background()); err != nil {
			pool.Close()
			log.Fatalf("failed to initialize database: %v", err)
		}
		srv = &Server{store: store}
		defer pool.Close()
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /", srv.handleHomeText)
	mux.HandleFunc("GET /cards", srv.handleListCards)
	mux.HandleFunc("POST /cards", srv.handleCreateCard)
	mux.HandleFunc("GET /cards/{id}", srv.handleGetCard)
	mux.HandleFunc("PUT /cards/{id}", srv.handleUpdateCard)
	mux.HandleFunc("DELETE /cards/{id}", srv.handleDeleteCard)
	mux.HandleFunc("POST /cards/{id}/update", srv.handleUpdateCard)
	mux.HandleFunc("POST /cards/{id}/rename", srv.handleUpdateCard)
	mux.HandleFunc("POST /cards/{id}/description", srv.handleUpdateCard)
	mux.HandleFunc("POST /cards/{id}/move", srv.handleMoveCard)
	mux.HandleFunc("POST /cards/{id}/delete", srv.handleDeleteCard)
	mux.HandleFunc("GET /boards", srv.handleListBoards)
	mux.HandleFunc("POST /boards", srv.handleCreateBoard)
	mux.HandleFunc("POST /boards/{id}/update", srv.handleUpdateBoard)
	mux.HandleFunc("POST /boards/{id}/rename", srv.handleUpdateBoard)
	mux.HandleFunc("POST /boards/{id}/delete", srv.handleDeleteBoard)
	mux.HandleFunc("GET /boards/{board_id}/columns", srv.handleListColumns)
	mux.HandleFunc("POST /columns", srv.handleCreateColumn)
	mux.HandleFunc("POST /columns/{id}/update", srv.handleUpdateColumn)
	mux.HandleFunc("POST /columns/{id}/rename", srv.handleUpdateColumn)
	mux.HandleFunc("POST /columns/{id}/move", srv.handleMoveColumn)
	mux.HandleFunc("POST /columns/{id}/delete", srv.handleDeleteColumn)

	log.Println("Listening on :8080...")
	if err := http.ListenAndServe(":8080", mux); err != nil {
		log.Fatal(err)
	}
}

func (s *Server) handleHomeText(w http.ResponseWriter, r *http.Request) {
	cards, err := s.store.ListCards(r.Context(), 0)
	if err != nil {
		http.Error(w, "failed to load cards", http.StatusInternalServerError)
		return
	}
	var b strings.Builder
	b.WriteString("Kanban Cards:\n")
	for _, c := range cards {
		fmt.Fprintf(&b, "- [%d] (%s) %s\n", c.ID, c.Status, c.Title)
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprint(w, b.String())
}

func (s *Server) handleListCards(w http.ResponseWriter, r *http.Request) {
	columnID, _ := strconv.Atoi(r.URL.Query().Get("column_id"))
	cards, err := s.store.ListCards(r.Context(), columnID)
	if err != nil {
		http.Error(w, "failed to query cards", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, cards)
}

func (s *Server) handleCreateCard(w http.ResponseWriter, r *http.Request) {
	card, err := s.readCard(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	created, err := s.store.CreateCard(r.Context(), card)
	if errors.Is(err, ErrInvalidInput) {
		http.Error(w, "title is required", http.StatusBadRequest)
		return
	}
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
	card, err := s.store.GetCard(r.Context(), id)
	if errors.Is(err, ErrNotFound) {
		http.Error(w, "card not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "failed to fetch card", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, card)
}

func (s *Server) handleUpdateCard(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid card id", http.StatusBadRequest)
		return
	}
	current, err := s.store.GetCard(r.Context(), id)
	if errors.Is(err, ErrNotFound) {
		http.Error(w, "card not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "failed to fetch card", http.StatusInternalServerError)
		return
	}

	input, err := s.readCardUpdate(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	mergeCardUpdate(&current, input)
	updated, err := s.store.UpdateCard(r.Context(), current)
	if errors.Is(err, ErrInvalidInput) {
		http.Error(w, "title is required", http.StatusBadRequest)
		return
	}
	if errors.Is(err, ErrNotFound) {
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
	if err := s.store.DeleteCard(r.Context(), id); errors.Is(err, ErrNotFound) {
		http.Error(w, "card not found", http.StatusNotFound)
		return
	} else if err != nil {
		http.Error(w, "failed to delete card", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMoveCard(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid card id", http.StatusBadRequest)
		return
	}
	_ = r.ParseForm()
	boardID, _ := strconv.Atoi(r.Form.Get("board_id"))
	columnID, _ := strconv.Atoi(r.Form.Get("column_id"))
	position, _ := strconv.Atoi(r.Form.Get("position"))
	card, err := s.store.MoveCard(r.Context(), id, boardID, columnID, position)
	if errors.Is(err, ErrNotFound) {
		http.Error(w, "card not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "failed to move card", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, card)
}

func (s *Server) handleListBoards(w http.ResponseWriter, r *http.Request) {
	boards, err := s.store.ListBoards(r.Context())
	if err != nil {
		http.Error(w, "failed to query boards", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, boards)
}

func (s *Server) handleCreateBoard(w http.ResponseWriter, r *http.Request) {
	board, err := s.readBoard(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	created, err := s.store.CreateBoard(r.Context(), board)
	writeStoreResult(w, http.StatusCreated, created, err)
}

func (s *Server) handleUpdateBoard(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid board id", http.StatusBadRequest)
		return
	}
	board, err := s.readBoard(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	board.ID = id
	updated, err := s.store.UpdateBoard(r.Context(), board)
	writeStoreResult(w, http.StatusOK, updated, err)
}

func (s *Server) handleDeleteBoard(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid board id", http.StatusBadRequest)
		return
	}
	if err := s.store.DeleteBoard(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListColumns(w http.ResponseWriter, r *http.Request) {
	boardID, _ := strconv.Atoi(r.PathValue("board_id"))
	columns, err := s.store.ListColumns(r.Context(), boardID)
	if err != nil {
		http.Error(w, "failed to query columns", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, columns)
}

func (s *Server) handleCreateColumn(w http.ResponseWriter, r *http.Request) {
	column, err := s.readColumn(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	created, err := s.store.CreateColumn(r.Context(), column)
	writeStoreResult(w, http.StatusCreated, created, err)
}

func (s *Server) handleUpdateColumn(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid column id", http.StatusBadRequest)
		return
	}
	column, err := s.readColumn(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	column.ID = id
	updated, err := s.store.UpdateColumn(r.Context(), column)
	writeStoreResult(w, http.StatusOK, updated, err)
}

func (s *Server) handleMoveColumn(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid column id", http.StatusBadRequest)
		return
	}
	_ = r.ParseForm()
	column, err := s.store.MoveColumn(r.Context(), id, formInt(r, "board_id"), formInt(r, "position"))
	writeStoreResult(w, http.StatusOK, column, err)
}

func (s *Server) handleDeleteColumn(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid column id", http.StatusBadRequest)
		return
	}
	if err := s.store.DeleteColumn(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) readCard(r *http.Request) (Card, error) {
	var card Card
	if r.Header.Get("Content-Type") == "application/json" ||
		strings.HasPrefix(r.Header.Get("Content-Type"), "application/json;") {
		if err := json.NewDecoder(r.Body).Decode(&card); err != nil {
			return Card{}, errors.New("invalid JSON body")
		}
	} else {
		if err := r.ParseForm(); err != nil {
			return Card{}, errors.New("invalid form")
		}
		card = Card{
			Title: r.Form.Get("title"), Description: r.Form.Get("description"),
			Status: r.Form.Get("status"), BoardID: formInt(r, "board_id"),
			ColumnID: formInt(r, "column_id"), Position: formInt(r, "position"),
		}
	}
	card.Title = strings.TrimSpace(card.Title)
	card.Status = strings.TrimSpace(card.Status)
	card.Description = strings.TrimSpace(card.Description)
	if card.Status == "" {
		card.Status = "todo"
	}
	if card.Title == "" {
		return Card{}, ErrInvalidInput
	}
	return card, nil
}

type cardUpdateInput struct {
	Title       *string
	Description *string
	Status      *string
	BoardID     *int
	ColumnID    *int
	Position    *int
}

func (s *Server) readCardUpdate(r *http.Request) (cardUpdateInput, error) {
	var input cardUpdateInput
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		var fields map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&fields); err != nil {
			return input, errors.New("invalid JSON body")
		}
		if raw, ok := fields["title"]; ok {
			var value string
			if err := json.Unmarshal(raw, &value); err != nil {
				return input, errors.New("invalid title")
			}
			input.Title = &value
		}
		if raw, ok := fields["description"]; ok {
			var value string
			if err := json.Unmarshal(raw, &value); err != nil {
				return input, errors.New("invalid description")
			}
			input.Description = &value
		}
		if raw, ok := fields["status"]; ok {
			var value string
			if err := json.Unmarshal(raw, &value); err != nil {
				return input, errors.New("invalid status")
			}
			input.Status = &value
		}
		if raw, ok := fields["board_id"]; ok {
			var value int
			if err := json.Unmarshal(raw, &value); err != nil {
				return input, errors.New("invalid board_id")
			}
			input.BoardID = &value
		}
		if raw, ok := fields["column_id"]; ok {
			var value int
			if err := json.Unmarshal(raw, &value); err != nil {
				return input, errors.New("invalid column_id")
			}
			input.ColumnID = &value
		}
		if raw, ok := fields["position"]; ok {
			var value int
			if err := json.Unmarshal(raw, &value); err != nil {
				return input, errors.New("invalid position")
			}
			input.Position = &value
		}
	} else {
		if err := r.ParseForm(); err != nil {
			return input, errors.New("invalid form")
		}
		if r.Form.Has("title") {
			value := r.Form.Get("title")
			input.Title = &value
		}
		if r.Form.Has("description") {
			value := r.Form.Get("description")
			input.Description = &value
		}
		if r.Form.Has("status") {
			value := r.Form.Get("status")
			input.Status = &value
		}
		if r.Form.Has("board_id") {
			value, _ := strconv.Atoi(r.Form.Get("board_id"))
			input.BoardID = &value
		}
		if r.Form.Has("column_id") {
			value, _ := strconv.Atoi(r.Form.Get("column_id"))
			input.ColumnID = &value
		}
		if r.Form.Has("position") {
			value, _ := strconv.Atoi(r.Form.Get("position"))
			input.Position = &value
		}
	}
	return input, nil
}

func mergeCardUpdate(card *Card, input cardUpdateInput) {
	if input.Title != nil {
		card.Title = strings.TrimSpace(*input.Title)
	}
	if input.Description != nil {
		card.Description = strings.TrimSpace(*input.Description)
	}
	if input.Status != nil {
		card.Status = strings.TrimSpace(*input.Status)
	}
	if input.BoardID != nil {
		card.BoardID = *input.BoardID
	}
	if input.ColumnID != nil {
		card.ColumnID = *input.ColumnID
	}
	if input.Position != nil {
		card.Position = *input.Position
	}
}

func (s *Server) readBoard(r *http.Request) (Board, error) {
	var board Board
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		if err := json.NewDecoder(r.Body).Decode(&board); err != nil {
			return Board{}, errors.New("invalid JSON body")
		}
	} else {
		if err := r.ParseForm(); err != nil {
			return Board{}, errors.New("invalid form")
		}
		board = Board{Title: r.Form.Get("title"), Position: formInt(r, "position")}
	}
	board.Title = strings.TrimSpace(board.Title)
	if board.Title == "" {
		return Board{}, ErrInvalidInput
	}
	return board, nil
}

func (s *Server) readColumn(r *http.Request) (Column, error) {
	var column Column
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		if err := json.NewDecoder(r.Body).Decode(&column); err != nil {
			return Column{}, errors.New("invalid JSON body")
		}
	} else {
		if err := r.ParseForm(); err != nil {
			return Column{}, errors.New("invalid form")
		}
		column = Column{
			BoardID:  formInt(r, "board_id"),
			Title:    r.Form.Get("title"),
			Position: formInt(r, "position"),
		}
	}
	column.Title = strings.TrimSpace(column.Title)
	if column.Title == "" {
		return Column{}, ErrInvalidInput
	}
	return column, nil
}

func formInt(r *http.Request, name string) int {
	value, _ := strconv.Atoi(r.FormValue(name))
	return value
}

func writeStoreResult(w http.ResponseWriter, status int, payload any, err error) {
	if errors.Is(err, ErrNotFound) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if errors.Is(err, ErrInvalidInput) {
		http.Error(w, "title is required", http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, "store operation failed", http.StatusInternalServerError)
		return
	}
	writeJSON(w, status, payload)
}

func writeStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrNotFound) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	http.Error(w, "store operation failed", http.StatusInternalServerError)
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
