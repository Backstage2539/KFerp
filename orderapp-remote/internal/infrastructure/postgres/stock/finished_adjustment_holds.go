package stock

import (
	"context"
	"fmt"

	stockapp "orderapp/internal/application/stock"
	"orderapp/internal/infrastructure/postgres/customerstock"

	"github.com/jackc/pgx/v5"
)

type finishedAdjustmentHold struct {
	G, Units int64
}

func finishedAdjustmentHoldsTx(ctx context.Context, tx pgx.Tx, schema string, cmd stockapp.StockAdjustmentCommand, owner int64) (map[int64]finishedAdjustmentHold, error) {
	unbound, err := hasUnboundStockReservationTx(ctx, tx, schema, cmd.ItemID, owner, cmd.Warehouse, true, &cmd)
	if err != nil {
		return nil, err
	}
	if unbound {
		return nil, fmt.Errorf("成品存在未绑定批次的预留，请先核对")
	}
	if owner <= 0 {
		return nil, nil
	}
	has, err := stockSchemaRelationExistsTx(ctx, tx, schema, "customer_processing_supply_batch_holds")
	if err != nil || !has {
		return nil, err
	}

	// Generic work-order reservations are counted separately. Only add the
	// remaining processing supply holds before the handoff to those orders.
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT stock_batch_id,held_g,held_units FROM (%s) open_holds
		WHERE product_id=$2 AND bom_spec_id=$3 AND warehouse=$4 AND (held_g>0 OR held_units>0)
	`, customerstock.OpenProcessingBatchHoldsSQL(schema)), owner, cmd.ItemID, cmd.BomSpecID, cmd.Warehouse)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	holds := make(map[int64]finishedAdjustmentHold)
	for rows.Next() {
		var id int64
		var hold finishedAdjustmentHold
		if err := rows.Scan(&id, &hold.G, &hold.Units); err != nil {
			return nil, err
		}
		holds[id] = hold
	}
	return holds, rows.Err()
}
