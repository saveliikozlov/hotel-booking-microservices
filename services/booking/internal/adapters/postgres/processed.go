package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func claimMessageProcessing(ctx context.Context, tx pgx.Tx, messageID uuid.UUID, messageType string) (bool, error) {
	var claimed uuid.UUID
	err := tx.QueryRow(ctx, `
		insert into processed_messages (message_id, message_type)
		values ($1,$2)
		on conflict (message_id) do nothing
		returning message_id`, messageID, messageType).Scan(&claimed)
	if err == nil {
		return true, nil
	}
	if err == pgx.ErrNoRows {
		return false, nil
	}
	return false, err
}
