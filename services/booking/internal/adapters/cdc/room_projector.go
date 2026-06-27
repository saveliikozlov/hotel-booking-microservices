package cdc

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	sharedcdc "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/cdc"
	"github.com/google/uuid"
)

type RoomReplicaWriter interface {
	UpsertRoomReplica(ctx context.Context, room app.RoomReplica) (bool, error)
}

type RoomProjector struct {
	writer RoomReplicaWriter
	logger *slog.Logger
}

func NewRoomProjector(writer RoomReplicaWriter, logger *slog.Logger) *RoomProjector {
	if logger == nil {
		logger = slog.Default()
	}
	return &RoomProjector{writer: writer, logger: logger}
}

func (p *RoomProjector) Project(ctx context.Context, message sharedcdc.Message) error {
	if len(message.Value) == 0 {
		return nil
	}
	room, err := parseRoom(message.Key, message.Value)
	if err != nil {
		return err
	}
	applied, err := p.writer.UpsertRoomReplica(ctx, room)
	if err != nil {
		return err
	}
	messageText := "cdc room replica upsert skipped"
	if applied {
		messageText = "cdc room replica upsert applied"
	}
	p.logger.InfoContext(ctx, messageText,
		"room_id", room.ID.String(),
		"replica_lsn", room.ReplicaLSN,
		"is_deleted", room.IsDeleted,
	)
	return nil
}

type roomMessage struct {
	ID                 string `json:"id"`
	HotelID            string `json:"hotel_id"`
	RoomNumber         string `json:"room_number"`
	Type               string `json:"type"`
	PricePerNightCents int    `json:"price_per_night_cents"`
	MaxGuests          int    `json:"max_guests"`
	LSN                int64  `json:"__lsn"`
	Deleted            string `json:"__deleted"`
}

func parseRoom(key, value []byte) (app.RoomReplica, error) {
	var msg roomMessage
	if err := json.Unmarshal(value, &msg); err != nil {
		return app.RoomReplica{}, fmt.Errorf("decode cdc room value: %w", err)
	}
	id, err := roomID(msg.ID, key)
	if err != nil {
		return app.RoomReplica{}, err
	}
	var hotelID uuid.UUID
	if msg.HotelID != "" {
		hotelID, err = uuid.Parse(msg.HotelID)
		if err != nil {
			return app.RoomReplica{}, fmt.Errorf("parse cdc room hotel_id: %w", err)
		}
	}
	return app.RoomReplica{
		ID:                 id,
		HotelID:            hotelID,
		RoomNumber:         msg.RoomNumber,
		Type:               msg.Type,
		PricePerNightCents: msg.PricePerNightCents,
		MaxGuests:          msg.MaxGuests,
		ReplicaLSN:         msg.LSN,
		IsDeleted:          msg.Deleted == "true",
	}, nil
}

func roomID(valueID string, key []byte) (uuid.UUID, error) {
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
	return uuid.Nil, fmt.Errorf("cdc room message missing id")
}
