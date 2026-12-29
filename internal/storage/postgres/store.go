package postgres

import "github.com/jackc/pgx/v5/pgxpool"

// Store implements the PostgreSQL repositories used by the API services.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore constructs a Store around an initialized connection pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}
