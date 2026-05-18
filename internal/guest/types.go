package guest

import (
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Guest struct {
	ID        uuid.UUID `json:"id"`
	FirstName string    `json:"firstName"`
	LastName  string    `json:"lastName"`
	Email     string    `json:"email"`
	Phone     string    `json:"phone"`
	CreatedAt time.Time `json:"createdAt"`
}

type GuestInput struct {
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
}

var emailPattern = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

func ValidateInput(in *GuestInput) string {
	in.FirstName = strings.TrimSpace(in.FirstName)
	in.LastName = strings.TrimSpace(in.LastName)
	in.Email = strings.TrimSpace(in.Email)
	in.Phone = strings.TrimSpace(in.Phone)
	switch {
	case in.FirstName == "":
		return "firstName is required"
	case in.LastName == "":
		return "lastName is required"
	case !emailPattern.MatchString(in.Email):
		return "email must be valid"
	case in.Phone == "":
		return "phone is required"
	default:
		return ""
	}
}
