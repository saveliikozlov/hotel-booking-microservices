package cdc

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	sharedcdc "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/cdc"
	"github.com/google/uuid"
)

type GuestReplicaWriter interface {
	UpsertGuestReplica(ctx context.Context, guest app.GuestReplica) (bool, error)
}

type GuestProjector struct {
	writer GuestReplicaWriter
	logger *slog.Logger
}

func NewGuestProjector(writer GuestReplicaWriter, logger *slog.Logger) *GuestProjector {
	if logger == nil {
		logger = slog.Default()
	}
	return &GuestProjector{writer: writer, logger: logger}
}

func (p *GuestProjector) Project(ctx context.Context, message sharedcdc.Message) error {
	if len(message.Value) == 0 {
		return nil
	}
	guest, err := parseGuest(message.Key, message.Value)
	if err != nil {
		return err
	}
	applied, err := p.writer.UpsertGuestReplica(ctx, guest)
	if err != nil {
		return err
	}
	messageText := "cdc guest replica upsert skipped"
	if applied {
		messageText = "cdc guest replica upsert applied"
	}
	p.logger.InfoContext(ctx, messageText,
		"guest_id", guest.ID.String(),
		"replica_lsn", guest.ReplicaLSN,
		"is_deleted", guest.IsDeleted,
	)
	return nil
}

type guestMessage struct {
	ID        string    `json:"id"`
	FirstName string    `json:"first_name"`
	LastName  string    `json:"last_name"`
	Email     string    `json:"email"`
	Phone     string    `json:"phone"`
	CreatedAt time.Time `json:"created_at"`
	LSN       int64     `json:"__lsn"`
	Deleted   string    `json:"__deleted"`
}

func parseGuest(key, value []byte) (app.GuestReplica, error) {
	var msg guestMessage
	if err := json.Unmarshal(value, &msg); err != nil {
		return app.GuestReplica{}, fmt.Errorf("decode cdc guest value: %w", err)
	}
	id, err := guestID(msg.ID, key)
	if err != nil {
		return app.GuestReplica{}, err
	}
	return app.GuestReplica{
		ID:         id,
		FirstName:  msg.FirstName,
		LastName:   msg.LastName,
		Email:      msg.Email,
		Phone:      msg.Phone,
		CreatedAt:  msg.CreatedAt,
		ReplicaLSN: msg.LSN,
		IsDeleted:  msg.Deleted == "true",
	}, nil
}

func guestID(valueID string, key []byte) (uuid.UUID, error) {
	if valueID != "" {
		return uuid.Parse(valueID)
	}
	if len(key) > 0 {
		var k struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(key, &k); err == nil && k.ID != "" {
			return uuid.Parse(k.ID)
		}
	}
	return uuid.Nil, fmt.Errorf("cdc guest message missing id")
}
