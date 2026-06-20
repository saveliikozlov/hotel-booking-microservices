package app

import (
	"context"
	"errors"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"
	"github.com/google/uuid"
)

type DualRoomReader struct {
	replica    RoomReader
	source     RoomReader
	useReplica bool
}

func NewDualRoomReader(replica, source RoomReader, useReplica bool) *DualRoomReader {
	return &DualRoomReader{replica: replica, source: source, useReplica: useReplica}
}

func (d *DualRoomReader) GetRoom(ctx context.Context, id uuid.UUID) (RoomDetails, error) {
	if !d.useReplica {
		return d.source.GetRoom(ctx, id)
	}

	replicaRoom, err := d.replica.GetRoom(ctx, id)
	if errors.Is(err, ErrNotFound) {
		correlation.Logger(ctx).WarnContext(ctx, "room replica miss; falling back to hotel service", "room_id", id.String())
		return d.source.GetRoom(ctx, id)
	}
	if err != nil {
		correlation.Logger(ctx).WarnContext(ctx, "room replica read failed; falling back to hotel service", "room_id", id.String(), "error", err)
		return d.source.GetRoom(ctx, id)
	}

	sourceRoom, sourceErr := d.source.GetRoom(ctx, id)
	logDiscrepancy(ctx, id, replicaRoom, sourceRoom, sourceErr)
	return replicaRoom, nil
}

func logDiscrepancy(ctx context.Context, id uuid.UUID, replica, source RoomDetails, sourceErr error) {
	logger := correlation.Logger(ctx)
	if sourceErr != nil {
		logger.WarnContext(ctx, "room dual-read source unavailable for comparison", "room_id", id.String(), "error", sourceErr)
		return
	}
	if replica == source {
		logger.InfoContext(ctx, "room dual-read match",
			"room_id", id.String(),
			"replica_price_per_night_cents", replica.PricePerNightCents,
			"source_price_per_night_cents", source.PricePerNightCents,
			"replica_max_guests", replica.MaxGuests,
			"source_max_guests", source.MaxGuests,
		)
		return
	}
	logger.WarnContext(ctx, "room dual-read mismatch",
		"room_id", id.String(),
		"replica_price_per_night_cents", replica.PricePerNightCents,
		"source_price_per_night_cents", source.PricePerNightCents,
		"replica_max_guests", replica.MaxGuests,
		"source_max_guests", source.MaxGuests,
	)
}
