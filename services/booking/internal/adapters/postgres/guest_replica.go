package postgres

import (
	"context"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
)

func (r *Repository) UpsertGuestReplica(ctx context.Context, guest app.GuestReplica) (bool, error) {
	result, err := r.db.Exec(ctx, `
		insert into guest_replica (id, first_name, last_name, email, phone, created_at, replica_lsn, is_deleted, updated_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, now())
		on conflict (id) do update set
			first_name = excluded.first_name,
			last_name = excluded.last_name,
			email = excluded.email,
			phone = excluded.phone,
			created_at = excluded.created_at,
			replica_lsn = excluded.replica_lsn,
			is_deleted = excluded.is_deleted,
			updated_at = now()
		where excluded.replica_lsn > guest_replica.replica_lsn`,
		guest.ID, guest.FirstName, guest.LastName, guest.Email, guest.Phone, guest.CreatedAt, guest.ReplicaLSN, guest.IsDeleted)
	if err != nil {
		return false, err
	}
	return result.RowsAffected() > 0, nil
}
