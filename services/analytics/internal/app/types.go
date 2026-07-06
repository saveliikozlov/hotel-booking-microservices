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

type RoomPriceSummary struct {
	RoomType          string `json:"roomType"`
	RoomCount         int64  `json:"roomCount"`
	MinPriceCents     int64  `json:"minPriceCents"`
	MaxPriceCents     int64  `json:"maxPriceCents"`
	AveragePriceCents int64  `json:"averagePriceCents"`
}

type GuestsSummary struct {
	TotalGuests             int64 `json:"totalGuests"`
	GuestsCreatedLast30Days int64 `json:"guestsCreatedLast30Days"`
	UniqueEmailDomains      int64 `json:"uniqueEmailDomains"`
}

type GuestBookingSummary struct {
	GuestID           string `json:"guestId"`
	CompletedBookings int64  `json:"completedBookings"`
	CancelledBookings int64  `json:"cancelledBookings"`
	RecentBookings    int64  `json:"recentBookings"`
}
