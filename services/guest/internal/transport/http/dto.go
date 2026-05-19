package httptransport

import "github.com/google/uuid"

type CreateGuestRequest struct {
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
}

type UpdateGuestRequest struct {
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
}

type ExistsRequest struct {
	IDs []uuid.UUID `json:"ids"`
}

type ExistsResponse struct {
	Missing []uuid.UUID `json:"missing"`
}
