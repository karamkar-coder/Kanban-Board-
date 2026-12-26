package main

import (
	"context"
	"sort"
	"strings"
	"sync"
)

type MemoryStore struct {
	mu                              sync.RWMutex
	boards                          map[int]Board
	columns                         map[int]Column
	cards                           map[int]Card
	nextBoard, nextColumn, nextCard int
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		boards: make(map[int]Board), columns: make(map[int]Column), cards: make(map[int]Card),
		nextBoard: 1, nextColumn: 1, nextCard: 1,
	}
}

func (s *MemoryStore) ListBoards(ctx context.Context) ([]Board, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Board, 0, len(s.boards))
	for _, board := range s.boards {
		result = append(result, board)
	}
	sortBoards(result)
	return result, nil
}

func (s *MemoryStore) CreateBoard(ctx context.Context, board Board) (Board, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	board.Title = strings.TrimSpace(board.Title)
	if board.Title == "" {
		return Board{}, ErrInvalidInput
	}
	board.ID = s.nextBoard
	s.nextBoard++
	s.boards[board.ID] = board
	return board, nil
}

func (s *MemoryStore) GetBoard(ctx context.Context, id int) (Board, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	board, ok := s.boards[id]
	if !ok {
		return Board{}, ErrNotFound
	}
	return board, nil
}

func (s *MemoryStore) UpdateBoard(ctx context.Context, board Board) (Board, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, ok := s.boards[board.ID]
	if !ok {
		return Board{}, ErrNotFound
	}
	board.Title = strings.TrimSpace(board.Title)
	if board.Title == "" {
		return Board{}, ErrInvalidInput
	}
	if board.Position == 0 {
		board.Position = current.Position
	}
	s.boards[board.ID] = board
	return board, nil
}

func (s *MemoryStore) DeleteBoard(ctx context.Context, id int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.boards[id]; !ok {
		return ErrNotFound
	}
	delete(s.boards, id)
	for columnID, column := range s.columns {
		if column.BoardID == id {
			delete(s.columns, columnID)
			for cardID, card := range s.cards {
				if card.BoardID == id || card.ColumnID == columnID {
					delete(s.cards, cardID)
				}
			}
		}
	}
	return nil
}

func (s *MemoryStore) ListColumns(ctx context.Context, boardID int) ([]Column, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Column, 0)
	for _, column := range s.columns {
		if boardID == 0 || column.BoardID == boardID {
			result = append(result, column)
		}
	}
	sortColumns(result)
	return result, nil
}

func (s *MemoryStore) CreateColumn(ctx context.Context, column Column) (Column, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	column.Title = strings.TrimSpace(column.Title)
	if column.Title == "" {
		return Column{}, ErrInvalidInput
	}
	column.ID = s.nextColumn
	s.nextColumn++
	s.columns[column.ID] = column
	return column, nil
}

func (s *MemoryStore) GetColumn(ctx context.Context, id int) (Column, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	column, ok := s.columns[id]
	if !ok {
		return Column{}, ErrNotFound
	}
	return column, nil
}

func (s *MemoryStore) UpdateColumn(ctx context.Context, column Column) (Column, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, ok := s.columns[column.ID]
	if !ok {
		return Column{}, ErrNotFound
	}
	column.Title = strings.TrimSpace(column.Title)
	if column.Title == "" {
		return Column{}, ErrInvalidInput
	}
	if column.BoardID == 0 {
		column.BoardID = current.BoardID
	}
	if column.Position == 0 {
		column.Position = current.Position
	}
	s.columns[column.ID] = column
	return column, nil
}

func (s *MemoryStore) DeleteColumn(ctx context.Context, id int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.columns[id]; !ok {
		return ErrNotFound
	}
	delete(s.columns, id)
	for cardID, card := range s.cards {
		if card.ColumnID == id {
			delete(s.cards, cardID)
		}
	}
	return nil
}

func (s *MemoryStore) MoveColumn(ctx context.Context, id, boardID, position int) (Column, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	column, ok := s.columns[id]
	if !ok {
		return Column{}, ErrNotFound
	}
	if boardID > 0 {
		column.BoardID = boardID
	}
	if position > 0 {
		column.Position = position
	}
	s.columns[id] = column
	return column, nil
}

func (s *MemoryStore) ListCards(ctx context.Context, columnID int) ([]Card, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Card, 0)
	for _, card := range s.cards {
		if columnID == 0 || card.ColumnID == columnID {
			result = append(result, card)
		}
	}
	sortCards(result)
	return result, nil
}

func (s *MemoryStore) CreateCard(ctx context.Context, card Card) (Card, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	card.Title = strings.TrimSpace(card.Title)
	if card.Title == "" {
		return Card{}, ErrInvalidInput
	}
	if card.Status == "" {
		card.Status = "todo"
	}
	card.ID = s.nextCard
	s.nextCard++
	s.cards[card.ID] = card
	return card, nil
}

func (s *MemoryStore) GetCard(ctx context.Context, id int) (Card, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	card, ok := s.cards[id]
	if !ok {
		return Card{}, ErrNotFound
	}
	return card, nil
}

func (s *MemoryStore) UpdateCard(ctx context.Context, card Card) (Card, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, ok := s.cards[card.ID]
	if !ok {
		return Card{}, ErrNotFound
	}
	card.Title = strings.TrimSpace(card.Title)
	if card.Title == "" {
		return Card{}, ErrInvalidInput
	}
	if card.ColumnID == 0 {
		card.ColumnID = current.ColumnID
	}
	if card.BoardID == 0 {
		card.BoardID = current.BoardID
	}
	if card.Position == 0 {
		card.Position = current.Position
	}
	if card.Status == "" {
		card.Status = current.Status
	}
	s.cards[card.ID] = card
	return card, nil
}

func (s *MemoryStore) DeleteCard(ctx context.Context, id int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.cards[id]; !ok {
		return ErrNotFound
	}
	delete(s.cards, id)
	return nil
}

func (s *MemoryStore) MoveCard(ctx context.Context, id, boardID, columnID, position int) (Card, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	card, ok := s.cards[id]
	if !ok {
		return Card{}, ErrNotFound
	}
	if boardID > 0 {
		card.BoardID = boardID
	}
	if columnID > 0 {
		card.ColumnID = columnID
	}
	if position > 0 {
		card.Position = position
	}
	s.cards[id] = card
	return card, nil
}

func sortBoards(items []Board) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].Position == items[j].Position {
			return items[i].ID < items[j].ID
		}
		return items[i].Position < items[j].Position
	})
}

func sortColumns(items []Column) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].Position == items[j].Position {
			return items[i].ID < items[j].ID
		}
		return items[i].Position < items[j].Position
	})
}

func sortCards(items []Card) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].Position == items[j].Position {
			return items[i].ID < items[j].ID
		}
		return items[i].Position < items[j].Position
	})
}
