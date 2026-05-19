package app

import (
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound   = errors.New("not found")
	ErrReferenced = errors.New("record is referenced")
	ErrDuplicate  = errors.New("duplicate record")
)

type Guest struct {
	ID        uuid.UUID `json:"id"`
	FirstName string    `json:"firstName"`
	LastName  string    `json:"lastName"`
	Email     string    `json:"email"`
	Phone     string    `json:"phone"`
	CreatedAt time.Time `json:"createdAt"`
}

var emailPattern = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

func NewGuest(id uuid.UUID, firstName, lastName, email, phone string) (Guest, error) {
	firstName = strings.TrimSpace(firstName)
	lastName = strings.TrimSpace(lastName)
	email = strings.TrimSpace(email)
	phone = strings.TrimSpace(phone)
	switch {
	case firstName == "":
		return Guest{}, ValidationError{Message: "firstName is required"}
	case lastName == "":
		return Guest{}, ValidationError{Message: "lastName is required"}
	case !emailPattern.MatchString(email):
		return Guest{}, ValidationError{Message: "email must be valid"}
	case phone == "":
		return Guest{}, ValidationError{Message: "phone is required"}
	default:
		if id == uuid.Nil {
			id = uuid.New()
		}
		return Guest{
			ID:        id,
			FirstName: firstName,
			LastName:  lastName,
			Email:     email,
			Phone:     phone,
		}, nil
	}
}
