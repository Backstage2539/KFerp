package sales

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	salesdomain "orderapp/internal/domain/sales"
)

func requireCourierOrderTx(ctx context.Context, tx pgx.Tx, schema string, orderID int64) error {
	var method string
	var correcting bool
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(to_jsonb(o)->>'ship_method',''),to_jsonb(o)->>'shipping_correction_id' IS NOT NULL FROM %s.orders o WHERE id=$1 FOR UPDATE`, schema), orderID).Scan(&method, &correcting); err != nil {
		return err
	}
	if correcting {
		return fmt.Errorf("本单已发货，请从寄件回传重新选择快递单，不能再次发货")
	}
	if salesdomain.IsNonCourierShipMethod(method) {
		return fmt.Errorf("自提或本地送货订单不能使用快递发货或回填单号")
	}
	return nil
}
