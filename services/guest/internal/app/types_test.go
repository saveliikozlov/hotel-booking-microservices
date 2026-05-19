package app

import (
	"testing"

	"github.com/google/uuid"
)

func TestNewGuestTrimsFields(t *testing.T) {
	guest, err := NewGuest(uuid.Nil, " Oleksii ", " Melnyk ", " oleksii@example.com ", " +380501112233 ")
	if err != nil {
		t.Fatalf("NewGuest error = %v", err)
	}
	if guest.FirstName != "Oleksii" {
		t.Fatalf("firstName = %q, want trimmed value", guest.FirstName)
	}
	if guest.LastName != "Melnyk" {
		t.Fatalf("lastName = %q, want trimmed value", guest.LastName)
	}
	if guest.Email != "oleksii@example.com" {
		t.Fatalf("email = %q, want trimmed value", guest.Email)
	}
	if guest.Phone != "+380501112233" {
		t.Fatalf("phone = %q, want trimmed value", guest.Phone)
	}
}

func TestNewGuestRejectsInvalidEmail(t *testing.T) {
	_, err := NewGuest(uuid.Nil, "Oleksii", "Melnyk", "bad-email", "+380501112233")
	if err == nil {
		t.Fatal("expected invalid email error")
	}
}
