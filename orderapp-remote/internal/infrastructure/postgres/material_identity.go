package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// NextMaterialIdentity reserves the row ID and skips codes already used by legacy archives.
func NextMaterialIdentity(ctx context.Context, tx pgx.Tx, schema string, customerID int64) (int64, string, error) {
	prefix := "MAT-"
	if customerID > 0 {
		prefix = "CSTM-"
	}
	for {
		var id int64
		if err := tx.QueryRow(ctx, "SELECT nextval(pg_get_serial_sequence($1,'id'))", schema+".materials").Scan(&id); err != nil {
			return 0, "", err
		}
		code := fmt.Sprintf("%s%010d", prefix, id)
		var taken bool
		if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM %s.materials WHERE code=$1 OR id=$2)", schema), code, id).Scan(&taken); err != nil {
			return 0, "", err
		}
		if !taken {
			return id, code, nil
		}
	}
}
