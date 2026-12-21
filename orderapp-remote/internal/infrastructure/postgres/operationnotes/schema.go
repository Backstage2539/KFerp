package operationnotes

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Versions and originals are immutable so a started card can keep referring to a removed label.
func EnsureSchema(ctx context.Context, pool *pgxpool.Pool, schema string) error {
	_, err := pool.Exec(ctx, fmt.Sprintf(`
 CREATE TABLE IF NOT EXISTS %[1]s.customer_operation_note_images (
 id bigserial PRIMARY KEY, customer_id bigint NOT NULL, operation_id bigint NOT NULL,
 content_type text NOT NULL, original bytea NOT NULL, thumbnail bytea NOT NULL);
 CREATE TABLE IF NOT EXISTS %[1]s.customer_operation_note_versions (
 id bigserial PRIMARY KEY, customer_id bigint NOT NULL, operation_id bigint NOT NULL,
 note text NOT NULL, image_ids bigint[] NOT NULL DEFAULT '{}');
 ALTER TABLE %[1]s.customer_operation_note_versions ADD COLUMN IF NOT EXISTS entries jsonb;
 CREATE INDEX IF NOT EXISTS customer_operation_note_operations ON %[1]s.customer_operation_note_versions(operation_id);
 CREATE INDEX IF NOT EXISTS customer_operation_note_latest ON %[1]s.customer_operation_note_versions(customer_id,operation_id,id DESC);`, schema))
	return err
}
