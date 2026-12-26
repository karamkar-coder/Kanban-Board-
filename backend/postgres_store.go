package main

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresStore struct {
	db *pgxpool.Pool
}

func NewPostgresStore(db *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{db: db}
}

func (s *PostgresStore) Init(ctx context.Context) error {
	const schema = `
CREATE TABLE IF NOT EXISTS boards (
	id SERIAL PRIMARY KEY,
	title TEXT NOT NULL,
	position INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS columns (
	id SERIAL PRIMARY KEY,
	board_id INTEGER NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
	title TEXT NOT NULL,
	position INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS cards (
	id SERIAL PRIMARY KEY,
	board_id INTEGER NOT NULL DEFAULT 0,
	column_id INTEGER NOT NULL REFERENCES columns(id) ON DELETE CASCADE,
	title TEXT NOT NULL,
	description TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'todo',
	position INTEGER NOT NULL DEFAULT 0
);`
	if _, err := s.db.Exec(ctx, schema); err != nil {
		return err
	}

	// Keep the original card table usable when upgrading an older database.
	_, _ = s.db.Exec(ctx, `ALTER TABLE cards ADD COLUMN IF NOT EXISTS board_id INTEGER NOT NULL DEFAULT 0`)
	_, _ = s.db.Exec(ctx, `ALTER TABLE cards ADD COLUMN IF NOT EXISTS column_id INTEGER NOT NULL DEFAULT 0`)
	_, _ = s.db.Exec(ctx, `ALTER TABLE cards ADD COLUMN IF NOT EXISTS description TEXT NOT NULL DEFAULT ''`)
	_, _ = s.db.Exec(ctx, `ALTER TABLE cards ADD COLUMN IF NOT EXISTS position INTEGER NOT NULL DEFAULT 0`)
	return nil
}

func (s *PostgresStore) ListBoards(ctx context.Context) ([]Board, error) {
	rows, err := s.db.Query(ctx, `SELECT id, title, position FROM boards ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Board, 0)
	for rows.Next() {
		var item Board
		if err := rows.Scan(&item.ID, &item.Title, &item.Position); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) CreateBoard(ctx context.Context, board Board) (Board, error) {
	board.Title = strings.TrimSpace(board.Title)
	if board.Title == "" {
		return Board{}, ErrInvalidInput
	}
	err := s.db.QueryRow(ctx,
		`INSERT INTO boards (title, position) VALUES ($1, $2) RETURNING id, title, position`,
		board.Title, board.Position).Scan(&board.ID, &board.Title, &board.Position)
	return board, err
}

func (s *PostgresStore) GetBoard(ctx context.Context, id int) (Board, error) {
	var board Board
	err := s.db.QueryRow(ctx, `SELECT id, title, position FROM boards WHERE id=$1`, id).
		Scan(&board.ID, &board.Title, &board.Position)
	if errors.Is(err, pgx.ErrNoRows) {
		return Board{}, ErrNotFound
	}
	return board, err
}

func (s *PostgresStore) UpdateBoard(ctx context.Context, board Board) (Board, error) {
	board.Title = strings.TrimSpace(board.Title)
	if board.Title == "" {
		return Board{}, ErrInvalidInput
	}
	err := s.db.QueryRow(ctx,
		`UPDATE boards SET title=$1, position=$2 WHERE id=$3 RETURNING id, title, position`,
		board.Title, board.Position, board.ID).Scan(&board.ID, &board.Title, &board.Position)
	if errors.Is(err, pgx.ErrNoRows) {
		return Board{}, ErrNotFound
	}
	return board, err
}

func (s *PostgresStore) DeleteBoard(ctx context.Context, id int) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM boards WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) ListColumns(ctx context.Context, boardID int) ([]Column, error) {
	rows, err := s.db.Query(ctx,
		`SELECT id, board_id, title, position FROM columns
		 WHERE ($1=0 OR board_id=$1) ORDER BY position, id`, boardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Column, 0)
	for rows.Next() {
		var item Column
		if err := rows.Scan(&item.ID, &item.BoardID, &item.Title, &item.Position); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) CreateColumn(ctx context.Context, column Column) (Column, error) {
	column.Title = strings.TrimSpace(column.Title)
	if column.Title == "" {
		return Column{}, ErrInvalidInput
	}
	err := s.db.QueryRow(ctx,
		`INSERT INTO columns (board_id, title, position) VALUES ($1,$2,$3)
		 RETURNING id, board_id, title, position`,
		column.BoardID, column.Title, column.Position).
		Scan(&column.ID, &column.BoardID, &column.Title, &column.Position)
	return column, err
}

func (s *PostgresStore) GetColumn(ctx context.Context, id int) (Column, error) {
	var item Column
	err := s.db.QueryRow(ctx, `SELECT id, board_id, title, position FROM columns WHERE id=$1`, id).
		Scan(&item.ID, &item.BoardID, &item.Title, &item.Position)
	if errors.Is(err, pgx.ErrNoRows) {
		return Column{}, ErrNotFound
	}
	return item, err
}

func (s *PostgresStore) UpdateColumn(ctx context.Context, column Column) (Column, error) {
	column.Title = strings.TrimSpace(column.Title)
	if column.Title == "" {
		return Column{}, ErrInvalidInput
	}
	err := s.db.QueryRow(ctx,
		`UPDATE columns SET board_id=$1, title=$2, position=$3 WHERE id=$4
		 RETURNING id, board_id, title, position`,
		column.BoardID, column.Title, column.Position, column.ID).
		Scan(&column.ID, &column.BoardID, &column.Title, &column.Position)
	if errors.Is(err, pgx.ErrNoRows) {
		return Column{}, ErrNotFound
	}
	return column, err
}

func (s *PostgresStore) DeleteColumn(ctx context.Context, id int) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM columns WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) MoveColumn(ctx context.Context, id, boardID, position int) (Column, error) {
	var item Column
	err := s.db.QueryRow(ctx,
		`UPDATE columns SET board_id=$1, position=$2 WHERE id=$3
		 RETURNING id, board_id, title, position`,
		boardID, position, id).Scan(&item.ID, &item.BoardID, &item.Title, &item.Position)
	if errors.Is(err, pgx.ErrNoRows) {
		return Column{}, ErrNotFound
	}
	return item, err
}

func (s *PostgresStore) ListCards(ctx context.Context, columnID int) ([]Card, error) {
	rows, err := s.db.Query(ctx,
		`SELECT id, board_id, column_id, title, description, status, position FROM cards
		 WHERE ($1=0 OR column_id=$1) ORDER BY position, id`, columnID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Card, 0)
	for rows.Next() {
		var item Card
		if err := rows.Scan(&item.ID, &item.BoardID, &item.ColumnID, &item.Title,
			&item.Description, &item.Status, &item.Position); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) CreateCard(ctx context.Context, card Card) (Card, error) {
	card.Title = strings.TrimSpace(card.Title)
	if card.Title == "" {
		return Card{}, ErrInvalidInput
	}
	if card.Status == "" {
		card.Status = "todo"
	}
	err := s.db.QueryRow(ctx,
		`INSERT INTO cards (board_id, column_id, title, description, status, position)
		 VALUES ($1,$2,$3,$4,$5,$6)
		 RETURNING id, board_id, column_id, title, description, status, position`,
		card.BoardID, card.ColumnID, card.Title, card.Description, card.Status, card.Position).
		Scan(&card.ID, &card.BoardID, &card.ColumnID, &card.Title, &card.Description, &card.Status, &card.Position)
	return card, err
}

func (s *PostgresStore) GetCard(ctx context.Context, id int) (Card, error) {
	var card Card
	err := s.db.QueryRow(ctx,
		`SELECT id, board_id, column_id, title, description, status, position FROM cards WHERE id=$1`, id).
		Scan(&card.ID, &card.BoardID, &card.ColumnID, &card.Title,
			&card.Description, &card.Status, &card.Position)
	if errors.Is(err, pgx.ErrNoRows) {
		return Card{}, ErrNotFound
	}
	return card, err
}

func (s *PostgresStore) UpdateCard(ctx context.Context, card Card) (Card, error) {
	card.Title = strings.TrimSpace(card.Title)
	if card.Title == "" {
		return Card{}, ErrInvalidInput
	}
	err := s.db.QueryRow(ctx,
		`UPDATE cards SET board_id=$1, column_id=$2, title=$3, description=$4, status=$5, position=$6
		 WHERE id=$7
		 RETURNING id, board_id, column_id, title, description, status, position`,
		card.BoardID, card.ColumnID, card.Title, card.Description, card.Status, card.Position, card.ID).
		Scan(&card.ID, &card.BoardID, &card.ColumnID, &card.Title,
			&card.Description, &card.Status, &card.Position)
	if errors.Is(err, pgx.ErrNoRows) {
		return Card{}, ErrNotFound
	}
	return card, err
}

func (s *PostgresStore) DeleteCard(ctx context.Context, id int) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM cards WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) MoveCard(ctx context.Context, id, boardID, columnID, position int) (Card, error) {
	var card Card
	err := s.db.QueryRow(ctx,
		`UPDATE cards SET board_id=$1, column_id=$2, position=$3 WHERE id=$4
		 RETURNING id, board_id, column_id, title, description, status, position`,
		boardID, columnID, position, id).
		Scan(&card.ID, &card.BoardID, &card.ColumnID, &card.Title,
			&card.Description, &card.Status, &card.Position)
	if errors.Is(err, pgx.ErrNoRows) {
		return Card{}, ErrNotFound
	}
	return card, err
}
