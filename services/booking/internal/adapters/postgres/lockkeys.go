package postgres

// Advisory lock keys used with pg_try_advisory_lock / pg_advisory_unlock.
// Keys are derived from the ASCII bytes of a short tag to avoid collisions.
const (
	// LockExpirePendingBookings serialises ExpirePending across replicas.
	// ASCII "BookExpi" → 0x426F6F6B45787069
	LockExpirePendingBookings int64 = 0x426F6F6B45787069
)
