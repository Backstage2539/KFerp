package stock

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	app "orderapp/internal/application/stock"
)

// Use the transfer operation's free balance for the lots on this page.
func (r Repository) describeCustomerLots(ctx context.Context, tx pgx.Tx, rows []app.WarehouseInventoryRow) error {
	byWarehouse := map[string][]int64{}
	for _, row := range rows {
		if row.CustomerLot != nil {
			byWarehouse[row.Warehouse] = append(byWarehouse[row.Warehouse], row.BatchID)
		}
	}
	if len(byWarehouse) == 0 {
		return nil
	}
	type lotKey struct {
		warehouse string
		id        int64
	}
	free := map[lotKey]app.TransferOptionRow{}
	var ids []int64
	for warehouse, batches := range byWarehouse {
		options, err := r.ListTransferOptionsTx(ctx, tx, app.TransferOptionsQuery{Warehouse: warehouse, ItemType: "material", MaterialBatchIDs: batches, Limit: len(batches)})
		if err != nil {
			return err
		}
		for _, o := range options.Rows {
			free[lotKey{warehouse, o.BatchID}] = o
		}
		ids = append(ids, batches...)
	}
	green, err := stockSchemaRelationExistsTx(ctx, tx, r.schema, "customer_green_receipts")
	if err != nil {
		return err
	}
	saleJoin := ""
	saleNo := "''::text"
	if green {
		saleJoin = fmt.Sprintf(` LEFT JOIN %[1]s.customer_green_receipts g ON b.source_doc_type='retained_green_sale' AND g.id=b.source_doc_id
 LEFT JOIN %[1]s.customer_stock_entitlements e ON e.id=g.entitlement_id AND e.customer_id=mb.owner_customer_id
 LEFT JOIN %[1]s.orders o ON o.id=e.source_order_id`, r.schema)
		saleNo = "o.order_no"
	}
	records, err := tx.Query(ctx, fmt.Sprintf(`SELECT mb.id,coalesce(mb.owner_customer_id,0),coalesce(nullif(c.company_name,''),nullif(c.name,''),'客户 #' || coalesce(mb.owner_customer_id,0)::text),
 CASE WHEN b.source_doc_type='retained_green_sale' THEN '留厂购豆' WHEN doc.purpose='customer_receipt' THEN '客户来料' WHEN doc.id IS NOT NULL THEN '库存单' ELSE '历史库存' END,coalesce(nullif(%[2]s,''),doc.entry_no,'')
 FROM %[1]s.material_batches mb JOIN %[1]s.materials m ON m.id=mb.material_id AND m.unit IN ('kg','g','公斤','千克','克') AND m.kind IN ('bean','green_bean','other') LEFT JOIN %[1]s.customers c ON c.id=mb.owner_customer_id
 LEFT JOIN %[1]s.stock_batches b ON b.batch_code=mb.batch_code AND b.item_type='material' AND b.item_id=mb.material_id
 LEFT JOIN %[1]s.stock_entry_items item ON b.source_doc_type='stock_entry_item' AND item.id=b.source_doc_id
 LEFT JOIN %[1]s.stock_entries doc ON doc.id=item.stock_entry_id %[3]s WHERE mb.id=ANY($1)`, r.schema, saleNo, saleJoin), ids)
	if err != nil {
		return err
	}
	defer records.Close()
	lots := map[int64]app.CustomerInventoryLot{}
	for records.Next() {
		var id int64
		var lot app.CustomerInventoryLot
		if err := records.Scan(&id, &lot.OwnerID, &lot.OwnerName, &lot.Source, &lot.DocumentNo); err != nil {
			return err
		}
		lots[id] = lot
	}
	if err = records.Err(); err != nil {
		return err
	}
	for i, row := range rows {
		if row.CustomerLot == nil {
			continue
		}
		lot, ok := lots[row.BatchID]
		if !ok || lot.OwnerID != row.CustomerLot.OwnerID {
			rows[i].CustomerLot = nil
			continue
		}
		option := free[lotKey{row.Warehouse, row.BatchID}]
		if option.OwnerCustomerID == lot.OwnerID {
			lot.AvailableG = option.AvailableG
		}
		rows[i].CustomerLot = &lot
	}
	return nil
}
