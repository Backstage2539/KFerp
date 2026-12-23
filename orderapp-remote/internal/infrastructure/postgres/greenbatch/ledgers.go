package greenbatch

import (
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/jackc/pgx/v5"
)

// Each external identity owns its entire green ledger, including counters and
// audit history. Scope is selected by the authenticated server-side identity.
func (s Store) External(ctx context.Context, employee int64) (Store, error) {
	if employee <= 0 {
		return Store{}, fmt.Errorf("invalid green ledger owner")
	}
	sum := sha256.Sum256([]byte(s.schema))
	scoped := s
	scoped.schema = pgx.Identifier{fmt.Sprintf("green_ext_%x_%d", sum[:8], employee)}.Sanitize()
	s.ledgers.mu.Lock()
	defer s.ledgers.mu.Unlock()
	if s.ledgers.ready[employee] {
		return scoped, nil
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", scoped.schema); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "CREATE SCHEMA IF NOT EXISTS "+scoped.schema); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, scoped.sql("CREATE TABLE IF NOT EXISTS @.audit_logs(id bigserial PRIMARY KEY,ts timestamptz NOT NULL DEFAULT now(),actor text,entity_type text,entity_id bigint,action text,field text,old_value text,new_value text,meta jsonb)")); err != nil {
			return err
		}
		return scoped.install(ctx, tx)
	})
	if err != nil {
		return Store{}, err
	}
	s.ledgers.ready[employee] = true
	return scoped, nil
}
