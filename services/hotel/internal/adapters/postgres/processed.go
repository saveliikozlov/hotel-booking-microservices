package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func alreadyProcessed(ctx context.Context, tx pgx.Tx, messageID uuid.UUID) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx, `select exists(select 1 from processed_messages where message_id=$1)`, messageID).Scan(&exists)
	return exists, err
}

func markProcessed(ctx context.Context, tx pgx.Tx, messageID uuid.UUID, messageType string) error {
	_, err := tx.Exec(ctx, `insert into processed_messages (message_id, message_type) values ($1,$2)`, messageID, messageType)
	return err
}
