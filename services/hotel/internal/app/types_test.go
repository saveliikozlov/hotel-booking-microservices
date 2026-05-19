package app

import (
	"testing"

	"github.com/google/uuid"
)

func TestNewHotelTrimsFields(t *testing.T) {
	hotel, err := NewHotel(uuid.Nil, " Grand Kyiv Hotel ", " Khreshchatyk 1 ", " Kyiv ", 5, " Central hotel ")
	if err != nil {
		t.Fatalf("NewHotel error = %v", err)
	}
	if hotel.Name != "Grand Kyiv Hotel" {
		t.Fatalf("name = %q, want trimmed value", hotel.Name)
	}
	if hotel.Address != "Khreshchatyk 1" {
		t.Fatalf("address = %q, want trimmed value", hotel.Address)
	}
	if hotel.City != "Kyiv" {
		t.Fatalf("city = %q, want trimmed value", hotel.City)
	}
	if hotel.Description != "Central hotel" {
		t.Fatalf("description = %q, want trimmed value", hotel.Description)
	}
}

func TestNewRoomRejectsInvalidType(t *testing.T) {
	_, err := NewRoom(uuid.Nil, uuid.New(), "101", "Tent", 1000, 1)
	if err == nil {
		t.Fatal("expected error for invalid room type")
	}
}
