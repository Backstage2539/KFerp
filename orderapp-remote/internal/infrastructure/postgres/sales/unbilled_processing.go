package sales

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	salesapp "orderapp/internal/application/sales"
)

// UnbilledProcessingItem is a read-only projection. Only processing billing
// can issue a charge for this work order.
type UnbilledProcessingItem struct {
	RequestID       int64
	FlowWorkOrderID int64
	OutputDemandID  int64
	TemplateID      int64
	VersionID       int64
	ProductQuantity float64
	ProductUnit     string
	Updated         bool
	WorkOrderID     int64
	WorkOrderNo     string
	RequestNo       string
	BatchNo         string
	ProductName     string
	Date            string
	VersionNo       int64
	Lines           []salesapp.ProcessingBillingLine
	NeedsReview     bool
}

func (r Repository) UnbilledProcessingWork(ctx context.Context, tx pgx.Tx, customerID int64, from, to string) ([]UnbilledProcessingItem, error) {
	items, err := r.UnbilledProcessingDetails(ctx, tx, customerID, from, to)
	return slices.DeleteFunc(items, func(item UnbilledProcessingItem) bool {
		return !item.NeedsReview && len(item.Lines) == 0
	}), err
}

// UnbilledProcessingDetails also keeps final outputs that carry no charge.
// They give context to a sibling fee, never a separate billing candidate.
func (r Repository) UnbilledProcessingDetails(ctx context.Context, tx pgx.Tx, customerID int64, from, to string) ([]UnbilledProcessingItem, error) {
	// Purchased work already has a separate projection under its sales order.
	excludePurchase := ""
	if relationExistsTx(ctx, tx, r.schema+".order_purchase_processing_jobs") {
		excludePurchase = fmt.Sprintf("AND NOT EXISTS (SELECT 1 FROM %s.order_purchase_processing_jobs j WHERE j.work_order_id=wo.id)", r.schema)
	}
	// A dynamic batch belongs on its parent's application date. Only the
	// final work has a receipt, including any charges for recursive inputs.
	rows, err := tx.Query(ctx, fmt.Sprintf(`WITH work(id,work_no,product_name,request_no,batch_no,request_date,request_id,output_demand_id) AS (
 SELECT DISTINCT ON (wo.id) wo.id,COALESCE(wo.work_order_no,''),COALESCE(wo.product_name,''),
        COALESCE(NULLIF(parent.request_no,''),NULLIF(p.request_no,''),d.request_no,''),
        CASE WHEN parent.id IS NOT NULL THEN COALESCE(NULLIF(p.request_no,''),d.request_no,'') ELSE '' END,
        (COALESCE(parent.created_at,p.created_at,wo.completed_at) AT TIME ZONE 'Asia/Shanghai')::date AS request_date,
        COALESCE(p.id,0),
        CASE WHEN p.id IS NOT NULL AND d.request_item_id>0 AND (
          wo.processing_request_item_id=d.request_item_id OR
          wo.sales_spec_snapshot_json->>'processing_request_item_id'=d.request_item_id::text OR
          (wo.id=d.linked_work_order_id AND `+processingWorkRequestItem+` IS NULL)
        ) THEN d.id ELSE 0 END
 FROM %[1]s.customer_processing_production_demands d
 JOIN %[1]s.work_orders wo ON `+processingWorkDemandJoin+`
 LEFT JOIN %[1]s.processing_job_requests p ON p.id=d.request_id AND p.customer_id=d.customer_id
 LEFT JOIN %[1]s.processing_job_requests parent ON parent.id=p.dynamic_parent_id AND parent.customer_id=d.customer_id
 WHERE d.customer_id=$1 AND wo.status='completed' AND wo.completed_at IS NOT NULL
 AND COALESCE(wo.customer_id,0) IN (0,$1)
 AND (wo.customer_id=$1 OR NOT EXISTS (
   SELECT 1 FROM %[1]s.customer_processing_production_demands other
   WHERE other.linked_work_order_id=wo.id AND other.customer_id<>$1))
 AND (COALESCE(d.request_id,0)=0 OR p.id IS NOT NULL)
 AND (COALESCE(p.dynamic_parent_id,0)=0 OR parent.id IS NOT NULL)
 AND COALESCE(p.status,'')<>'cancelled' AND COALESCE(parent.status,'')<>'cancelled'
 AND COALESCE(p.replaced_by_request_id,0)=0 AND COALESCE(parent.replaced_by_request_id,0)=0
 AND (wo.sales_spec_snapshot_json->>'processing_recursive_request_id' IS NULL OR wo.processing_request_item_id>0)
 AND NOT EXISTS (SELECT 1 FROM %[1]s.processing_billing_work_orders b WHERE b.work_order_id=wo.id AND b.run_kind='standard')
 %[2]s ORDER BY wo.id,d.id
 )
 SELECT id,work_no,product_name,request_no,batch_no,to_char(request_date,'YYYY-MM-DD'),request_id,output_demand_id
 FROM work WHERE (NULLIF($2,'')::date IS NULL OR request_date>=NULLIF($2,'')::date)
 AND (NULLIF($3,'')::date IS NULL OR request_date<=NULLIF($3,'')::date)`, r.schema, excludePurchase), customerID, from, to)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (UnbilledProcessingItem, error) {
		var item UnbilledProcessingItem
		err := row.Scan(&item.WorkOrderID, &item.WorkOrderNo, &item.ProductName, &item.RequestNo, &item.BatchNo, &item.Date, &item.RequestID, &item.OutputDemandID)
		return item, err
	})
	if err != nil {
		return nil, err
	}
	templates := make(map[int64]salesapp.OutsourceTemplate)
	var finals []int64
	hasUpstream := false
	for i := range items {
		item := &items[i]
		err := r.priceUnbilledProcessingWork(ctx, tx, customerID, item, templates)
		if errors.Is(err, errNoMatchingProcessingCharge) {
			// A separate packaging or grinding step can be free under this
			// agreement. Missing work measurements still require a review.
			var reported bool
			if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM %s.job_cards WHERE work_order_id=$1 AND status='completed')", r.schema), item.WorkOrderID).Scan(&reported); err != nil {
				return nil, err
			}
			if reported {
				err = nil
			}
		}
		if err != nil {
			// A pricing/measurement error on one work order must not hide
			// unrelated fees. Database, decoding and cancellation errors fail
			// the read, as the snapshot is no longer trustworthy.
			var pgErr *pgconn.PgError
			var scanErr pgx.ScanArgError
			if ctx.Err() != nil || errors.As(err, &pgErr) || errors.As(err, &scanErr) ||
				errors.Is(err, pgx.ErrNoRows) || tx.Conn().PgConn().TxStatus() != 'T' {
				return nil, err
			}
			item.NeedsReview = true
		}
		if !item.NeedsReview && item.BatchNo == "" && item.VersionID > 0 {
			if item.OutputDemandID > 0 {
				finals = append(finals, item.WorkOrderID)
			} else {
				hasUpstream = true
			}
		}
	}
	if hasUpstream {
		flows, err := r.legacyProcessingFlowsTx(ctx, tx, customerID, finals)
		if err != nil {
			return nil, err
		}
		assignLegacyProcessingFlows(items, flows)
	}
	return slices.DeleteFunc(items, func(item UnbilledProcessingItem) bool {
		return !item.NeedsReview && len(item.Lines) == 0 && item.OutputDemandID == 0 && item.FlowWorkOrderID == 0
	}), nil
}

func (r Repository) priceUnbilledProcessingWork(ctx context.Context, tx pgx.Tx, customerID int64, item *UnbilledProcessingItem, templates map[int64]salesapp.OutsourceTemplate) error {
	ids := []int64{item.WorkOrderID}
	version, changes, err := r.processingPricesTx(ctx, tx, customerID, ids)
	if err != nil {
		return err
	}
	if version <= 0 {
		// Older requests need finance to choose a template. Never substitute
		// the current customer price for an absent historical quote.
		item.NeedsReview = true
		return nil
	}
	template, ok := templates[version]
	if !ok {
		template, _, err = r.loadProcessingBillingTemplateTx(ctx, tx, 0, version, true)
		if err != nil {
			return err
		}
		templates[version] = template
	}
	item.VersionNo = int64(template.CurrentVersionNo)
	item.TemplateID, item.VersionID, item.Updated = template.ID, version, len(changes) > 0
	preview, err := r.buildProcessingBillingPreviewTx(ctx, tx, customerID, ids, template, template.Rules, processingPreviewOptions{changes: changes})
	if err != nil {
		return err
	}
	m := preview.WorkOrders[0]
	item.WorkOrderNo, item.ProductName = m.WorkOrderNo, m.ProductName
	item.ProductQuantity, item.ProductUnit = m.ActualUnits, m.InventoryUnit
	if m.BatchUnit != "" {
		item.ProductUnit = m.BatchUnit
	}
	if item.ProductQuantity <= 0 && m.ActualOutputKG > 0 {
		item.ProductQuantity, item.ProductUnit = m.ActualOutputKG, "kg"
	}
	item.Lines = slices.DeleteFunc(preview.Lines, func(line salesapp.ProcessingBillingLine) bool { return line.Amount == 0 && !item.Updated })
	return nil
}
