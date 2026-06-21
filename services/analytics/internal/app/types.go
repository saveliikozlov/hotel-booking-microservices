package app

type HotelsByCity struct {
	City       string `json:"city"`
	HotelCount int64  `json:"hotelCount"`
}

type HotelCapacity struct {
	HotelID       string `json:"hotelId"`
	HotelName     string `json:"hotelName"`
	City          string `json:"city"`
	RoomCount     int64  `json:"roomCount"`
	TotalCapacity int64  `json:"totalCapacity"`
}
