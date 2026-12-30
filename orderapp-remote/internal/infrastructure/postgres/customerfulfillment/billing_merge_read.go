package customerfulfillment

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/customerfulfillment"
)

// ReadIssuedBills reads the selected bills and their live balances at one
// snapshot. Confirmation uses readIssuedBills again inside the write transaction.
func (r *Repository) ReadIssuedBills(ctx context.Context, customerID int64, batchIDs []int64) ([]app.BillingBill, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	bills, err := r.readIssuedBills(ctx, tx, customerID, batchIDs)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return bills, nil
}

func (r *Repository) readIssuedBills(ctx context.Context, q billingReader, customerID int64, batchIDs []int64) ([]app.BillingBill, error) {
	receipts, err := r.currentOrderReceipts(ctx, q, customerID)
	if err != nil {
		return nil, err
	}
	bills := make([]app.BillingBill, 0, len(batchIDs))
	for _, id := range batchIDs {
		bill, err := r.getIssuedBill(ctx, q, customerID, id, receipts)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("所选履约账单不存在或已变更，请刷新后重选")
		}
		if err != nil {
			return nil, err
		}
		if bill.Status != "confirmed" || bill.DueAmountCents <= 0 {
			return nil, fmt.Errorf("只能合并未收清且尚未合并的履约账单")
		}
		bills = append(bills, bill)
	}
	return bills, nil
}
