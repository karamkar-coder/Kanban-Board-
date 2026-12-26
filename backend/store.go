package main

import (
	"context"
	"errors"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrInvalidInput = errors.New("invalid input")
)

type Board struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	Position int    `json:"position"`
}

type Column struct {
	ID       int    `json:"id"`
	BoardID  int    `json:"board_id"`
	Title    string `json:"title"`
	Position int    `json:"position"`
}

type Card struct {
	ID          int    `json:"id"`
	BoardID     int    `json:"board_id,omitempty"`
	ColumnID    int    `json:"column_id,omitempty"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Status      string `json:"status,omitempty"`
	Position    int    `json:"position"`
}

type Store interface {
	ListBoards(ctx context.Context) ([]Board, error)
	CreateBoard(ctx context.Context, board Board) (Board, error)
	GetBoard(ctx context.Context, id int) (Board, error)
	UpdateBoard(ctx context.Context, board Board) (Board, error)
	DeleteBoard(ctx context.Context, id int) error

	ListColumns(ctx context.Context, boardID int) ([]Column, error)
	CreateColumn(ctx context.Context, column Column) (Column, error)
	GetColumn(ctx context.Context, id int) (Column, error)
	UpdateColumn(ctx context.Context, column Column) (Column, error)
	DeleteColumn(ctx context.Context, id int) error
	MoveColumn(ctx context.Context, id, boardID, position int) (Column, error)

	ListCards(ctx context.Context, columnID int) ([]Card, error)
	CreateCard(ctx context.Context, card Card) (Card, error)
	GetCard(ctx context.Context, id int) (Card, error)
	UpdateCard(ctx context.Context, card Card) (Card, error)
	DeleteCard(ctx context.Context, id int) error
	MoveCard(ctx context.Context, id, boardID, columnID, position int) (Card, error)
}
