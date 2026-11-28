package production

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	sales "orderapp/internal/application/sales"
)

func applyCustomerProcessingRouteTx(ctx context.Context, tx pgx.Tx, schema string, requestItems []int64, route *processTemplateSnapshot, kind string, id, spec int64) error {
	if len(requestItems) == 0 {
		return nil
	}
	var selected []sales.OrderOperationOption
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(jsonb_agg(DISTINCT step),'[]'::jsonb) FROM %[1]s.processing_job_request_items i CROSS JOIN LATERAL jsonb_array_elements(COALESCE(to_jsonb(i)->'operation_selection','[]')) step WHERE i.id=ANY($1::bigint[])`, schema), requestItems).Scan(&selected); err != nil {
		return err
	}
	if len(selected) == 0 {
		return nil
	}
	return filterCustomerProcessingRoute(route, selected, kind, id, spec)
}

func filterCustomerProcessingRoute(route *processTemplateSnapshot, selected []sales.OrderOperationOption, kind string, id, spec int64) error {
	wanted := map[int64]int64{}
	for _, step := range selected {
		if step.OutputType == kind && step.OutputID == id && step.BomSpecID == spec && step.RouteID == route.RouteID {
			wanted[step.StepID] = step.OperationID
		}
	}
	if len(wanted) == 0 {
		return fmt.Errorf("客户工单未选择此产出的制造工序或绑定路线已变更")
	}
	filtered := make([]processSnapshotOperation, 0, len(wanted))
	for _, step := range route.Operations {
		if operation, ok := wanted[step.StepID]; ok && operation == step.OperationID {
			filtered = append(filtered, step)
			delete(wanted, step.StepID)
		}
	}
	if len(wanted) > 0 {
		return fmt.Errorf("客户选择的工序已变更，请核对工艺路线")
	}
	route.Operations = filtered
	return nil
}
