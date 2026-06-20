package app

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

type stubReader struct {
	room  RoomDetails
	err   error
	calls int
}

func (s *stubReader) GetRoom(context.Context, uuid.UUID) (RoomDetails, error) {
	s.calls++
	return s.room, s.err
}

func TestDualReaderFlagOffUsesSourceOnly(t *testing.T) {
	id := uuid.New()
	replica := &stubReader{room: RoomDetails{ID: id, PricePerNightCents: 1}}
	source := &stubReader{room: RoomDetails{ID: id, PricePerNightCents: 2}}
	reader := NewDualRoomReader(replica, source, false)

	room, err := reader.GetRoom(context.Background(), id)
	if err != nil {
		t.Fatalf("GetRoom: %v", err)
	}
	if room.PricePerNightCents != 2 {
		t.Errorf("price = %d, want 2 (source)", room.PricePerNightCents)
	}
	if replica.calls != 0 {
		t.Errorf("replica calls = %d, want 0 when flag off", replica.calls)
	}
}

func TestDualReaderFlagOnReturnsReplicaAndComparesSource(t *testing.T) {
	id := uuid.New()
	replica := &stubReader{room: RoomDetails{ID: id, PricePerNightCents: 10000, MaxGuests: 2}}
	source := &stubReader{room: RoomDetails{ID: id, PricePerNightCents: 10000, MaxGuests: 2}}
	reader := NewDualRoomReader(replica, source, true)

	room, err := reader.GetRoom(context.Background(), id)
	if err != nil {
		t.Fatalf("GetRoom: %v", err)
	}
	if room.PricePerNightCents != 10000 {
		t.Errorf("price = %d, want 10000 (replica)", room.PricePerNightCents)
	}
	if replica.calls != 1 || source.calls != 1 {
		t.Errorf("replica/source calls = %d/%d, want 1/1 (read replica, compare source)", replica.calls, source.calls)
	}
}

func TestDualReaderFlagOnMissFallsBackToSource(t *testing.T) {
	id := uuid.New()
	replica := &stubReader{err: ErrNotFound}
	source := &stubReader{room: RoomDetails{ID: id, PricePerNightCents: 7000}}
	reader := NewDualRoomReader(replica, source, true)

	room, err := reader.GetRoom(context.Background(), id)
	if err != nil {
		t.Fatalf("GetRoom: %v", err)
	}
	if room.PricePerNightCents != 7000 {
		t.Errorf("price = %d, want 7000 (source fallback)", room.PricePerNightCents)
	}
	if source.calls != 1 {
		t.Errorf("source calls = %d, want 1", source.calls)
	}
}

func TestDualReaderFlagOnReplicaErrorFallsBackToSource(t *testing.T) {
	id := uuid.New()
	replica := &stubReader{err: errors.New("replica db down")}
	source := &stubReader{room: RoomDetails{ID: id, PricePerNightCents: 5000}}
	reader := NewDualRoomReader(replica, source, true)

	room, err := reader.GetRoom(context.Background(), id)
	if err != nil {
		t.Fatalf("GetRoom: %v", err)
	}
	if room.PricePerNightCents != 5000 {
		t.Errorf("price = %d, want 5000 (source fallback on replica error)", room.PricePerNightCents)
	}
}

func TestDualReaderFlagOnMissPropagatesSourceNotFound(t *testing.T) {
	id := uuid.New()
	replica := &stubReader{err: ErrNotFound}
	source := &stubReader{err: ErrNotFound}
	reader := NewDualRoomReader(replica, source, true)

	if _, err := reader.GetRoom(context.Background(), id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}
