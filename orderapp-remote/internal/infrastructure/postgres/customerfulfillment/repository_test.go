package customerfulfillment

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	app "orderapp/internal/application/customerfulfillment"
	customerportalapp "orderapp/internal/application/customerportal"
	postgresauthz "orderapp/internal/infrastructure/postgres/authz"
	postgresbom "orderapp/internal/infrastructure/postgres/bom"
	postgrescatalog "orderapp/internal/infrastructure/postgres/catalog"
	postgrescompany "orderapp/internal/infrastructure/postgres/company"
	postgrescore "orderapp/internal/infrastructure/postgres/core"
	postgrescosting "orderapp/internal/infrastructure/postgres/costing"
	postgrescustomerportal "orderapp/internal/infrastructure/postgres/customerportal"
	postgresmaterials "orderapp/internal/infrastructure/postgres/materials"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestStoreParsedImportPersistsRowsAndDeduplicatesByCustomerTypeSHA(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('誉观山') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}

	cmd := app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeProcessingWorkbook,
		SourceFilename: "誉观山生产工单&物料库存.xlsx",
		SourceSHA256:   strings.Repeat("a", 64),
		CreatedBy:      "Codex",
		Parsed: app.ParsedWorkbook{
			ImportType: app.ImportTypeProcessingWorkbook,
			Rows: []app.ParsedRow{
				{
					SheetName:   "生豆入库表",
					RowNo:       2,
					RowType:     "raw_bean_receipt",
					ExternalKey: "raw_bean_receipt:IN-001:埃塞花魁",
					Payload: map[string]any{
						"raw_bean_name": "埃塞花魁",
						"quantity_g":    int64(1500),
					},
				},
				{
					SheetName:   "生产工单",
					RowNo:       3,
					RowType:     "processing_work_order",
					ExternalKey: "processing_work_order:WO-001",
					Payload: map[string]any{
						"work_order_no": "WO-001",
						"product_name":  "誉观山花魁227g",
					},
					Error: "投豆量无效",
				},
			},
			Summary: app.ImportSummary{TotalRows: 2, ValidRows: 1, InvalidRows: 1, RawBeanReceipts: 1, ProcessingOrders: 1},
		},
	}

	first, err := repo.StoreParsedImport(ctx, cmd)
	if err != nil {
		t.Fatalf("StoreParsedImport first: %v", err)
	}
	second, err := repo.StoreParsedImport(ctx, cmd)
	if err != nil {
		t.Fatalf("StoreParsedImport duplicate: %v", err)
	}
	if first.ID <= 0 || second.ID != first.ID {
		t.Fatalf("duplicate batch ID = %d, want same positive ID %d", second.ID, first.ID)
	}

	var batchCount, rowCount int
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*) FROM %s.customer_fulfillment_import_batches
		WHERE customer_id=$1 AND import_type=$2 AND source_sha256=$3
	`, schema), customerID, app.ImportTypeProcessingWorkbook, strings.Repeat("a", 64)).Scan(&batchCount); err != nil {
		t.Fatalf("count batches: %v", err)
	}
	if batchCount != 1 {
		t.Fatalf("batch count = %d, want 1", batchCount)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*) FROM %s.customer_fulfillment_import_rows WHERE batch_id=$1
	`, schema), first.ID).Scan(&rowCount); err != nil {
		t.Fatalf("count rows: %v", err)
	}
	if rowCount != 2 {
		t.Fatalf("row count = %d, want 2", rowCount)
	}

	var status, beanName, rowError string
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT status, payload->>'raw_bean_name', error
		FROM %s.customer_fulfillment_import_rows
		WHERE batch_id=$1 AND external_key='raw_bean_receipt:IN-001:埃塞花魁'
	`, schema), first.ID).Scan(&status, &beanName, &rowError); err != nil {
		t.Fatalf("load persisted payload: %v", err)
	}
	if status != "valid" || beanName != "埃塞花魁" || rowError != "" {
		t.Fatalf("persisted row status/payload/error = %q/%q/%q", status, beanName, rowError)
	}

	var invalidStatus, invalidError string
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT status, error
		FROM %s.customer_fulfillment_import_rows
		WHERE batch_id=$1 AND external_key='processing_work_order:WO-001'
	`, schema), first.ID).Scan(&invalidStatus, &invalidError); err != nil {
		t.Fatalf("load invalid row: %v", err)
	}
	if invalidStatus != "invalid" || invalidError != "投豆量无效" {
		t.Fatalf("invalid row status/error = %q/%q", invalidStatus, invalidError)
	}
}

func TestApplyProcessingImportRepositoryWiring(t *testing.T) {
	src := string(readCustomerFulfillmentRepoFile(t, "internal/infrastructure/postgres/customerfulfillment/repository.go"))
	for _, want := range []string{
		"applyProcessingImportRow",
		"raw_bean_receipt",
		"raw_bean_issue",
		"raw_bean_balance",
		"customer_sku",
		"packaging_balance",
		"processing_work_order",
		"packaging_job",
		"conversion_job",
		"customer_custody_ledger_entries",
		"customer_processing_work_orders",
		"customer_processing_packaging_jobs",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("repository.go missing processing apply marker %q", want)
		}
	}
}

func TestImportRowsRepositoryWiring(t *testing.T) {
	src := string(readCustomerFulfillmentRepoFile(t, "internal/infrastructure/postgres/customerfulfillment/repository.go"))
	for _, want := range []string{
		"func (r *Repository) ImportBatch",
		"func (r *Repository) ListImportRows",
		"customer_fulfillment_import_rows",
		"sheet_name, row_no, row_type, external_key, status, error",
		"WHERE batch_id=$1%s",
		"ORDER BY row_no, id",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("repository.go missing import row lookup marker %q", want)
		}
	}
}

func TestApplyProcessingImportCreatesCustodyAndWorkOrdersIdempotently(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('誉观山') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'processing',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert processing capability: %v", err)
	}

	batch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeProcessingWorkbook,
		SourceFilename: "誉观山生产工单&物料库存.xlsx",
		SourceSHA256:   strings.Repeat("b", 64),
		CreatedBy:      "Codex",
		Parsed: app.ParsedWorkbook{
			ImportType: app.ImportTypeProcessingWorkbook,
			Rows: []app.ParsedRow{
				{SheetName: "SKU", RowNo: 2, RowType: "customer_sku", ExternalKey: "customer_sku:YGS-HK-227", Payload: map[string]any{"sku_code": "YGS-HK-227", "sku_name": "誉观山花魁227g", "spec": "227g", "roast_degree": "浅烘"}},
				{SheetName: "生豆入库表", RowNo: 2, RowType: "raw_bean_receipt", ExternalKey: "raw_bean_receipt:IN-001:埃塞花魁", Payload: map[string]any{"receipt_no": "IN-001", "raw_bean_name": "埃塞花魁", "quantity_g": int64(1500)}},
				{SheetName: "生豆出库表", RowNo: 2, RowType: "raw_bean_issue", ExternalKey: "raw_bean_issue:OUT-001:埃塞花魁", Payload: map[string]any{"issue_no": "OUT-001", "raw_bean_name": "埃塞花魁", "quantity_g": int64(500)}},
				{SheetName: "生豆库存表", RowNo: 2, RowType: "raw_bean_balance", ExternalKey: "raw_bean_balance:埃塞花魁", Payload: map[string]any{"raw_bean_name": "埃塞花魁", "quantity_g": int64(1000)}},
				{SheetName: "生产工单", RowNo: 2, RowType: "processing_work_order", ExternalKey: "processing_work_order:WO-001", Payload: map[string]any{"date": "2026-03-05", "work_order_no": "WO-001", "product_name": "誉观山花魁227g", "raw_bean_name": "埃塞花魁", "input_quantity_g": int64(1000), "planned_output_units": int64(4), "status": "已完成"}},
				{SheetName: "生产子工单-包装", RowNo: 2, RowType: "packaging_job", ExternalKey: "packaging_job:WO-001:誉观山花魁227g:227g袋", Payload: map[string]any{"work_order_no": "WO-001", "product_name": "誉观山花魁227g", "packaging_name": "227g袋", "quantity_units": int64(4)}},
				{SheetName: "耗材库存（预估）", RowNo: 2, RowType: "packaging_balance", ExternalKey: "packaging_balance:227g袋", Payload: map[string]any{"packaging_name": "227g袋", "quantity_units": int64(96)}},
				{SheetName: "库存转换工单", RowNo: 2, RowType: "conversion_job", ExternalKey: "conversion_job:CV-001:誉观山花魁227g:誉观山挂耳", Payload: map[string]any{"job_no": "CV-001", "from_product": "誉观山花魁227g", "to_product": "誉观山挂耳", "quantity_units": int64(2)}},
			},
			Summary: app.ImportSummary{TotalRows: 8, ValidRows: 8, CustomerSKUs: 1, RawBeanReceipts: 1, RawBeanIssues: 1, RawBeanBalances: 1, ProcessingOrders: 1, PackagingJobs: 1, PackagingBalances: 1, ConversionJobs: 1},
		},
	})
	if err != nil {
		t.Fatalf("StoreParsedImport: %v", err)
	}

	first, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: batch.ID, Actor: "Codex"})
	if err != nil {
		t.Fatalf("ApplyImport first: %v", err)
	}
	second, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: batch.ID, Actor: "Codex"})
	if err != nil {
		t.Fatalf("ApplyImport second: %v", err)
	}
	if first.AppliedRows != 8 || second.AppliedRows != 0 {
		t.Fatalf("applied rows first/second = %d/%d, want 8/0", first.AppliedRows, second.AppliedRows)
	}

	assertCustomerFulfillmentCount(t, pool, schema, "products", "customer_id=$1 AND name='誉观山花魁227g' AND visibility='customer_only'", customerID, 1)
	assertCustomerFulfillmentCount(t, pool, schema, "customer_custody_items", "customer_id=$1 AND item_type='raw_bean' AND item_name='埃塞花魁'", customerID, 1)
	assertCustomerFulfillmentCount(t, pool, schema, "customer_custody_items", "customer_id=$1 AND item_type='packaging' AND item_name='227g袋'", customerID, 1)
	assertCustomerFulfillmentCount(t, pool, schema, "customer_custody_ledger_entries", "customer_id=$1", customerID, 4)
	assertCustomerFulfillmentCount(t, pool, schema, "customer_processing_work_orders", "customer_id=$1 AND work_order_no='WO-001'", customerID, 1)
	assertCustomerFulfillmentCount(t, pool, schema, "customer_processing_work_order_inputs", "raw_bean_name='埃塞花魁' AND quantity_g=1000", 0, 1)
	assertCustomerFulfillmentCount(t, pool, schema, "customer_processing_packaging_jobs", "customer_id=$1 AND work_order_no='WO-001'", customerID, 1)
	assertCustomerFulfillmentCount(t, pool, schema, "customer_inventory_conversion_jobs", "customer_id=$1 AND job_no='CV-001'", customerID, 1)

	var rawBalanceG, packagingBalanceUnits int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT quantity_g FROM %s.customer_custody_balances
		WHERE customer_id=$1 AND item_type='raw_bean' AND item_name='埃塞花魁'
	`, schema), customerID).Scan(&rawBalanceG); err != nil {
		t.Fatalf("raw bean balance: %v", err)
	}
	if rawBalanceG != 1000 {
		t.Fatalf("raw bean balance = %d, want 1000", rawBalanceG)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT quantity_units FROM %s.customer_custody_balances
		WHERE customer_id=$1 AND item_type='packaging' AND item_name='227g袋'
	`, schema), customerID).Scan(&packagingBalanceUnits); err != nil {
		t.Fatalf("packaging balance: %v", err)
	}
	if packagingBalanceUnits != 96 {
		t.Fatalf("packaging balance = %d, want 96", packagingBalanceUnits)
	}
}

func TestApplyProcessingImportReimportCustomerSKUExternalKeyUpdatesExistingProduct(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('修正客户SKU客户') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'processing',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert processing capability: %v", err)
	}

	parsedSKU := func(name, roast string) app.ParsedWorkbook {
		return app.ParsedWorkbook{
			ImportType: app.ImportTypeProcessingWorkbook,
			Rows: []app.ParsedRow{
				{SheetName: "SKU", RowNo: 2, RowType: "customer_sku", ExternalKey: "customer_sku:YGS-HK-227", Payload: map[string]any{"sku_code": "YGS-HK-227", "sku_name": name, "spec": "227g", "roast_degree": roast}},
			},
			Summary: app.ImportSummary{TotalRows: 1, ValidRows: 1, CustomerSKUs: 1},
		}
	}

	firstBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeProcessingWorkbook,
		SourceFilename: "customer-sku-original.xlsx",
		SourceSHA256:   strings.Repeat("c", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedSKU("誉观山花魁旧名227g", "浅烘"),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport first: %v", err)
	}
	secondBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeProcessingWorkbook,
		SourceFilename: "customer-sku-corrected.xlsx",
		SourceSHA256:   strings.Repeat("d", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedSKU("誉观山花魁新名227g", "中烘"),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport second: %v", err)
	}

	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: firstBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport first batch: %v", err)
	}
	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: secondBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport corrected batch: %v", err)
	}

	assertCustomerFulfillmentCount(t, pool, schema, "products", "customer_id=$1 AND visibility='customer_only' AND active=true", customerID, 1)
	var productName, roastLevel string
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT name, roast_level
		FROM %s.products
		WHERE customer_id=$1 AND visibility='customer_only' AND active=true
	`, schema), customerID).Scan(&productName, &roastLevel); err != nil {
		t.Fatalf("query corrected customer product: %v", err)
	}
	if productName != "誉观山花魁新名227g" || roastLevel != "中烘" {
		t.Fatalf("corrected customer product = %q/%q, want new name/roast", productName, roastLevel)
	}

	options, err := repo.CustomerFulfillmentOptions(ctx, customerID)
	if err != nil {
		t.Fatalf("CustomerFulfillmentOptions: %v", err)
	}
	matching := make([]app.CustomerSKUOption, 0)
	for _, option := range options.CustomerSKUs {
		if option.SKUCode == "YGS-HK-227" || option.ProductName == "誉观山花魁旧名227g" || option.ProductName == "誉观山花魁新名227g" {
			matching = append(matching, option)
		}
	}
	if len(matching) != 1 || matching[0].ProductName != "誉观山花魁新名227g" || matching[0].SKUCode != "YGS-HK-227" {
		t.Fatalf("customer SKU options after corrected reimport = %#v, want single corrected SKU option", matching)
	}
}

func TestApplyProcessingImportReimportWorkOrderInputsReflectLatestRawBeanSet(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('拼配投料客户') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'processing',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert processing capability: %v", err)
	}

	parsedInputs := func(rows ...app.ParsedRow) app.ParsedWorkbook {
		return app.ParsedWorkbook{
			ImportType: app.ImportTypeProcessingWorkbook,
			Rows:       rows,
			Summary:    app.ImportSummary{TotalRows: len(rows), ValidRows: len(rows), ProcessingOrders: len(rows)},
		}
	}
	workOrderRow := func(rowNo int, bean string, qtyG int64) app.ParsedRow {
		return app.ParsedRow{
			SheetName:   "生产工单",
			RowNo:       rowNo,
			RowType:     "processing_work_order",
			ExternalKey: "processing_work_order:WO-BLEND-001",
			Payload: map[string]any{
				"date":                 "2026-03-05",
				"work_order_no":        "WO-BLEND-001",
				"product_name":         "誉观山拼配227g",
				"raw_bean_name":        bean,
				"input_quantity_g":     qtyG,
				"planned_output_units": int64(4),
				"status":               "待生产",
			},
		}
	}

	firstBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeProcessingWorkbook,
		SourceFilename: "processing-work-order-inputs-original.xlsx",
		SourceSHA256:   strings.Repeat("w", 64),
		CreatedBy:      "Codex",
		Parsed: parsedInputs(
			workOrderRow(2, "埃塞花魁", 600),
			workOrderRow(3, "哥伦比亚慧兰", 400),
		),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport first: %v", err)
	}
	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: firstBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport first batch: %v", err)
	}

	var inputCount, inputTotalG, headerInputG int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*), COALESCE(SUM(i.quantity_g),0), MAX(w.input_quantity_g)
		FROM %s.customer_processing_work_order_inputs i
		JOIN %s.customer_processing_work_orders w ON w.id=i.work_order_id
		WHERE w.customer_id=$1 AND w.work_order_no='WO-BLEND-001'
	`, schema, schema), customerID).Scan(&inputCount, &inputTotalG, &headerInputG); err != nil {
		t.Fatalf("load original work-order inputs: %v", err)
	}
	if inputCount != 2 || inputTotalG != 1000 || headerInputG != 1000 {
		t.Fatalf("original work-order inputs = count %d total %d header %d, want 2/1000/1000", inputCount, inputTotalG, headerInputG)
	}

	secondBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeProcessingWorkbook,
		SourceFilename: "processing-work-order-inputs-corrected.xlsx",
		SourceSHA256:   strings.Repeat("x", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedInputs(workOrderRow(2, "埃塞花魁", 700)),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport second: %v", err)
	}
	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: secondBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport corrected batch: %v", err)
	}

	var remainingBean string
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*), COALESCE(SUM(i.quantity_g),0), MAX(w.input_quantity_g), COALESCE(MAX(i.raw_bean_name),'')
		FROM %s.customer_processing_work_order_inputs i
		JOIN %s.customer_processing_work_orders w ON w.id=i.work_order_id
		WHERE w.customer_id=$1 AND w.work_order_no='WO-BLEND-001'
	`, schema, schema), customerID).Scan(&inputCount, &inputTotalG, &headerInputG, &remainingBean); err != nil {
		t.Fatalf("load corrected work-order inputs: %v", err)
	}
	if inputCount != 1 || inputTotalG != 700 || headerInputG != 700 || remainingBean != "埃塞花魁" {
		t.Fatalf("corrected work-order inputs = count %d total %d header %d bean %q, want 1/700/700/埃塞花魁", inputCount, inputTotalG, headerInputG, remainingBean)
	}
}

func TestApplyProcessingImportReimportConversionJobNoUpdatesExistingJob(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('库存转换修正客户') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'processing',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert processing capability: %v", err)
	}

	parsedConversion := func(fromProduct, toProduct string, units int64) app.ParsedWorkbook {
		return app.ParsedWorkbook{
			ImportType: app.ImportTypeProcessingWorkbook,
			Rows: []app.ParsedRow{
				{
					SheetName:   "库存转换工单",
					RowNo:       2,
					RowType:     "conversion_job",
					ExternalKey: fmt.Sprintf("conversion_job:CV-CORRECT-001:%s:%s", fromProduct, toProduct),
					Payload: map[string]any{
						"job_no":         "CV-CORRECT-001",
						"from_product":   fromProduct,
						"to_product":     toProduct,
						"quantity_units": units,
					},
				},
			},
			Summary: app.ImportSummary{TotalRows: 1, ValidRows: 1, ConversionJobs: 1},
		}
	}

	firstBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeProcessingWorkbook,
		SourceFilename: "conversion-original.xlsx",
		SourceSHA256:   strings.Repeat("y", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedConversion("誉观山花魁227g", "誉观山挂耳旧品", 2),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport first: %v", err)
	}
	secondBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeProcessingWorkbook,
		SourceFilename: "conversion-corrected.xlsx",
		SourceSHA256:   strings.Repeat("z", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedConversion("誉观山花魁454g", "誉观山挂耳新品", 3),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport second: %v", err)
	}

	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: firstBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport first batch: %v", err)
	}
	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: secondBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport corrected batch: %v", err)
	}

	var jobCount, quantityUnits int64
	var fromProduct, toProduct string
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*), COALESCE(MAX(from_product),''), COALESCE(MAX(to_product),''), COALESCE(MAX(quantity_units),0)
		FROM %s.customer_inventory_conversion_jobs
		WHERE customer_id=$1 AND job_no='CV-CORRECT-001'
	`, schema), customerID).Scan(&jobCount, &fromProduct, &toProduct, &quantityUnits); err != nil {
		t.Fatalf("load corrected conversion job: %v", err)
	}
	if jobCount != 1 || fromProduct != "誉观山花魁454g" || toProduct != "誉观山挂耳新品" || quantityUnits != 3 {
		t.Fatalf("corrected conversion job = count %d %q->%q qty %d, want single corrected job", jobCount, fromProduct, toProduct, quantityUnits)
	}
}

func TestApplyProcessingImportReimportPackagingJobWorkOrderNoUpdatesExistingJob(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('包装子工单修正客户') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'processing',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert processing capability: %v", err)
	}

	parsedPackagingJob := func(productName, packagingName string, units int64) app.ParsedWorkbook {
		return app.ParsedWorkbook{
			ImportType: app.ImportTypeProcessingWorkbook,
			Rows: []app.ParsedRow{
				{
					SheetName:   "生产子工单-包装",
					RowNo:       2,
					RowType:     "packaging_job",
					ExternalKey: fmt.Sprintf("packaging_job:PK-CORRECT-001:%s:%s", productName, packagingName),
					Payload: map[string]any{
						"work_order_no":  "PK-CORRECT-001",
						"product_name":   productName,
						"packaging_name": packagingName,
						"quantity_units": units,
					},
				},
			},
			Summary: app.ImportSummary{TotalRows: 1, ValidRows: 1, PackagingJobs: 1},
		}
	}

	firstBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeProcessingWorkbook,
		SourceFilename: "packaging-job-original.xlsx",
		SourceSHA256:   strings.Repeat("1", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedPackagingJob("誉观山挂耳旧品", "旧挂耳袋", 20),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport first: %v", err)
	}
	secondBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeProcessingWorkbook,
		SourceFilename: "packaging-job-corrected.xlsx",
		SourceSHA256:   strings.Repeat("2", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedPackagingJob("誉观山挂耳新品", "新挂耳袋", 30),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport second: %v", err)
	}

	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: firstBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport first batch: %v", err)
	}
	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: secondBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport corrected batch: %v", err)
	}

	var jobCount, quantityUnits int64
	var productName, packagingName string
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*), COALESCE(MAX(product_name),''), COALESCE(MAX(packaging_name),''), COALESCE(MAX(quantity_units),0)
		FROM %s.customer_processing_packaging_jobs
		WHERE customer_id=$1 AND work_order_no='PK-CORRECT-001'
	`, schema), customerID).Scan(&jobCount, &productName, &packagingName, &quantityUnits); err != nil {
		t.Fatalf("load corrected packaging job: %v", err)
	}
	if jobCount != 1 || productName != "誉观山挂耳新品" || packagingName != "新挂耳袋" || quantityUnits != 30 {
		t.Fatalf("corrected packaging job = count %d %q/%q qty %d, want single corrected job", jobCount, productName, packagingName, quantityUnits)
	}
}

func TestApplyProcessingImportReimportSameCustodyMovementDoesNotDoubleBalance(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('誉观山') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'processing',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert processing capability: %v", err)
	}

	parsed := app.ParsedWorkbook{
		ImportType: app.ImportTypeProcessingWorkbook,
		Rows: []app.ParsedRow{
			{SheetName: "生豆入库表", RowNo: 2, RowType: "raw_bean_receipt", ExternalKey: "raw_bean_receipt:IN-REIMPORT:埃塞花魁", Payload: map[string]any{"receipt_no": "IN-REIMPORT", "raw_bean_name": "埃塞花魁", "quantity_g": int64(1500)}},
		},
		Summary: app.ImportSummary{TotalRows: 1, ValidRows: 1, RawBeanReceipts: 1},
	}
	firstBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeProcessingWorkbook,
		SourceFilename: "誉观山生产工单&物料库存.xlsx",
		SourceSHA256:   strings.Repeat("6", 64),
		CreatedBy:      "Codex",
		Parsed:         parsed,
	})
	if err != nil {
		t.Fatalf("StoreParsedImport first: %v", err)
	}
	secondBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeProcessingWorkbook,
		SourceFilename: "誉观山生产工单&物料库存-重传.xlsx",
		SourceSHA256:   strings.Repeat("7", 64),
		CreatedBy:      "Codex",
		Parsed:         parsed,
	})
	if err != nil {
		t.Fatalf("StoreParsedImport second: %v", err)
	}
	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: firstBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport first batch: %v", err)
	}
	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: secondBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport second batch: %v", err)
	}

	assertCustomerFulfillmentCount(t, pool, schema, "customer_custody_ledger_entries", "customer_id=$1 AND source_external_key='raw_bean_receipt:IN-REIMPORT:埃塞花魁'", customerID, 1)
	var rawBalanceG int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT quantity_g FROM %s.customer_custody_balances
		WHERE customer_id=$1 AND item_type='raw_bean' AND item_name='埃塞花魁'
	`, schema), customerID).Scan(&rawBalanceG); err != nil {
		t.Fatalf("raw bean balance: %v", err)
	}
	if rawBalanceG != 1500 {
		t.Fatalf("raw bean balance after reimport = %d, want 1500", rawBalanceG)
	}
}

func TestApplyProcessingImportReimportCorrectedCustodyMovementAdjustsBalanceDelta(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('修正托管流水客户') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'processing',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert processing capability: %v", err)
	}

	parsedWithQuantities := func(receiptG, issueG int64) app.ParsedWorkbook {
		return app.ParsedWorkbook{
			ImportType: app.ImportTypeProcessingWorkbook,
			Rows: []app.ParsedRow{
				{SheetName: "生豆入库表", RowNo: 2, RowType: "raw_bean_receipt", ExternalKey: "raw_bean_receipt:IN-CORRECT:埃塞花魁", Payload: map[string]any{"receipt_no": "IN-CORRECT", "raw_bean_name": "埃塞花魁", "quantity_g": receiptG}},
				{SheetName: "生豆出库表", RowNo: 2, RowType: "raw_bean_issue", ExternalKey: "raw_bean_issue:OUT-CORRECT:埃塞花魁", Payload: map[string]any{"issue_no": "OUT-CORRECT", "raw_bean_name": "埃塞花魁", "quantity_g": issueG}},
			},
			Summary: app.ImportSummary{TotalRows: 2, ValidRows: 2, RawBeanReceipts: 1, RawBeanIssues: 1},
		}
	}

	firstBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeProcessingWorkbook,
		SourceFilename: "processing-custody-original.xlsx",
		SourceSHA256:   strings.Repeat("7", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedWithQuantities(2000, 500),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport first: %v", err)
	}
	secondBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeProcessingWorkbook,
		SourceFilename: "processing-custody-corrected.xlsx",
		SourceSHA256:   strings.Repeat("8", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedWithQuantities(1500, 300),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport second: %v", err)
	}

	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: firstBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport first batch: %v", err)
	}
	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: secondBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport corrected batch: %v", err)
	}

	var rawBalanceG int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT quantity_g FROM %s.customer_custody_balances
		WHERE customer_id=$1 AND item_type='raw_bean' AND item_name='埃塞花魁'
	`, schema), customerID).Scan(&rawBalanceG); err != nil {
		t.Fatalf("raw bean balance: %v", err)
	}
	if rawBalanceG != 1200 {
		t.Fatalf("raw bean balance after corrected reimport = %d, want 1200", rawBalanceG)
	}

	var receiptDelta, issueDelta int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT qty_g_delta
		FROM %s.customer_custody_ledger_entries
		WHERE customer_id=$1 AND source_external_key='raw_bean_receipt:IN-CORRECT:埃塞花魁'
	`, schema), customerID).Scan(&receiptDelta); err != nil {
		t.Fatalf("receipt ledger delta: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT qty_g_delta
		FROM %s.customer_custody_ledger_entries
		WHERE customer_id=$1 AND source_external_key='raw_bean_issue:OUT-CORRECT:埃塞花魁'
	`, schema), customerID).Scan(&issueDelta); err != nil {
		t.Fatalf("issue ledger delta: %v", err)
	}
	if receiptDelta != 1500 || issueDelta != -300 {
		t.Fatalf("corrected ledger deltas = %d/%d, want 1500/-300", receiptDelta, issueDelta)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "customer_custody_ledger_entries", "customer_id=$1", customerID, 2)
}

func TestApplyProcessingImportReimportCorrectedCustodyMovementRawBeanNameMovesLedgerAndBalance(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('修正生豆名称客户') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'processing',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert processing capability: %v", err)
	}

	parsedWithBean := func(beanName string, receiptG, issueG int64) app.ParsedWorkbook {
		return app.ParsedWorkbook{
			ImportType: app.ImportTypeProcessingWorkbook,
			Rows: []app.ParsedRow{
				{SheetName: "生豆入库表", RowNo: 2, RowType: "raw_bean_receipt", ExternalKey: fmt.Sprintf("raw_bean_receipt:IN-BEAN-NAME-CORRECT:%s", beanName), Payload: map[string]any{"receipt_no": "IN-BEAN-NAME-CORRECT", "raw_bean_name": beanName, "quantity_g": receiptG}},
				{SheetName: "生豆出库表", RowNo: 2, RowType: "raw_bean_issue", ExternalKey: fmt.Sprintf("raw_bean_issue:OUT-BEAN-NAME-CORRECT:%s", beanName), Payload: map[string]any{"issue_no": "OUT-BEAN-NAME-CORRECT", "raw_bean_name": beanName, "quantity_g": issueG}},
			},
			Summary: app.ImportSummary{TotalRows: 2, ValidRows: 2, RawBeanReceipts: 1, RawBeanIssues: 1},
		}
	}

	firstBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeProcessingWorkbook,
		SourceFilename: "processing-custody-bean-original.xlsx",
		SourceSHA256:   strings.Repeat("s", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedWithBean("埃塞花魁", 2000, 500),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport first: %v", err)
	}
	secondBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeProcessingWorkbook,
		SourceFilename: "processing-custody-bean-corrected.xlsx",
		SourceSHA256:   strings.Repeat("t", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedWithBean("肯尼亚AA", 1500, 300),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport second: %v", err)
	}

	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: firstBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport first batch: %v", err)
	}
	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: secondBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport corrected batch: %v", err)
	}

	var oldBeanBalance, latestBeanBalance int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT
			COALESCE(SUM(CASE WHEN item_name='埃塞花魁' THEN quantity_g ELSE 0 END),0),
			COALESCE(SUM(CASE WHEN item_name='肯尼亚AA' THEN quantity_g ELSE 0 END),0)
		FROM %s.customer_custody_balances
		WHERE customer_id=$1 AND item_type='raw_bean'
	`, schema), customerID).Scan(&oldBeanBalance, &latestBeanBalance); err != nil {
		t.Fatalf("query raw bean balances: %v", err)
	}

	var ledgerCount, ledgerSum int64
	var ledgerItemNames string
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*), COALESCE(SUM(l.qty_g_delta),0),
			COALESCE(STRING_AGG(DISTINCT i.item_name, ',' ORDER BY i.item_name),'')
		FROM %s.customer_custody_ledger_entries l
		JOIN %s.customer_custody_items i ON i.id=l.item_id
		WHERE l.customer_id=$1
		  AND l.source_type IN ('raw_bean_receipt','raw_bean_issue')
		  AND l.source_external_key LIKE '%%BEAN-NAME-CORRECT%%'
	`, schema, schema), customerID).Scan(&ledgerCount, &ledgerSum, &ledgerItemNames); err != nil {
		t.Fatalf("query corrected raw bean ledger: %v", err)
	}
	if oldBeanBalance != 0 || latestBeanBalance != 1200 || ledgerCount != 2 || ledgerSum != 1200 || ledgerItemNames != "肯尼亚AA" {
		t.Fatalf("corrected raw bean name balances/ledger = old %d latest %d count %d sum %d names %q, want old 0 latest 1200 count 2 sum 1200 names 肯尼亚AA", oldBeanBalance, latestBeanBalance, ledgerCount, ledgerSum, ledgerItemNames)
	}
}

func TestApplyProcessingImportReimportCorrectedCustodyBalanceUpdatesLedgerDelta(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('修正余额客户') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'processing',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert processing capability: %v", err)
	}

	parsedBalance := func(rawBalanceG, packagingUnits int64) app.ParsedWorkbook {
		return app.ParsedWorkbook{
			ImportType: app.ImportTypeProcessingWorkbook,
			Rows: []app.ParsedRow{
				{SheetName: "生豆入库表", RowNo: 2, RowType: "raw_bean_receipt", ExternalKey: "raw_bean_receipt:IN-BALANCE-CORRECT:埃塞花魁", Payload: map[string]any{"receipt_no": "IN-BALANCE-CORRECT", "raw_bean_name": "埃塞花魁", "quantity_g": int64(1500)}},
				{SheetName: "生豆库存表", RowNo: 3, RowType: "raw_bean_balance", ExternalKey: "raw_bean_balance:埃塞花魁", Payload: map[string]any{"raw_bean_name": "埃塞花魁", "quantity_g": rawBalanceG}},
				{SheetName: "耗材库存（预估）", RowNo: 4, RowType: "packaging_balance", ExternalKey: "packaging_balance:227g袋", Payload: map[string]any{"packaging_name": "227g袋", "quantity_units": packagingUnits}},
			},
			Summary: app.ImportSummary{TotalRows: 3, ValidRows: 3, RawBeanReceipts: 1, RawBeanBalances: 1, PackagingBalances: 1},
		}
	}

	firstBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeProcessingWorkbook,
		SourceFilename: "balance-original.xlsx",
		SourceSHA256:   strings.Repeat("q", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedBalance(1000, 100),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport first: %v", err)
	}
	secondBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeProcessingWorkbook,
		SourceFilename: "balance-corrected.xlsx",
		SourceSHA256:   strings.Repeat("r", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedBalance(1200, 80),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport second: %v", err)
	}

	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: firstBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport first batch: %v", err)
	}
	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: secondBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport corrected batch: %v", err)
	}

	var rawBalance, rawLedgerSum int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT b.quantity_g, COALESCE(SUM(l.qty_g_delta),0)
		FROM %s.customer_custody_balances b
		JOIN %s.customer_custody_ledger_entries l ON l.customer_id=b.customer_id AND l.item_id=b.item_id AND l.item_type='raw_bean'
		WHERE b.customer_id=$1 AND b.item_type='raw_bean' AND b.item_name='埃塞花魁'
		GROUP BY b.quantity_g
	`, schema, schema), customerID).Scan(&rawBalance, &rawLedgerSum); err != nil {
		t.Fatalf("query corrected raw balance and ledger: %v", err)
	}
	if rawBalance != 1200 || rawLedgerSum != 1200 {
		t.Fatalf("raw bean corrected balance/ledger sum = %d/%d, want 1200/1200", rawBalance, rawLedgerSum)
	}

	var packagingBalance, packagingLedgerSum int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT b.quantity_units, COALESCE(SUM(l.qty_units_delta),0)
		FROM %s.customer_custody_balances b
		JOIN %s.customer_custody_ledger_entries l ON l.customer_id=b.customer_id AND l.item_id=b.item_id AND l.item_type='packaging'
		WHERE b.customer_id=$1 AND b.item_type='packaging' AND b.item_name='227g袋'
		GROUP BY b.quantity_units
	`, schema, schema), customerID).Scan(&packagingBalance, &packagingLedgerSum); err != nil {
		t.Fatalf("query corrected packaging balance and ledger: %v", err)
	}
	if packagingBalance != 80 || packagingLedgerSum != 80 {
		t.Fatalf("packaging corrected balance/ledger sum = %d/%d, want 80/80", packagingBalance, packagingLedgerSum)
	}
}

func TestApplyProcessingImportReimportCorrectedCustodyBalanceItemNameMovesLedgerAndBalance(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('修正余额物料名称客户') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'processing',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert processing capability: %v", err)
	}

	parsedBalance := func(rawBeanName, packagingName string, rawBalanceG, packagingUnits int64) app.ParsedWorkbook {
		return app.ParsedWorkbook{
			ImportType: app.ImportTypeProcessingWorkbook,
			Rows: []app.ParsedRow{
				{SheetName: "生豆库存表", RowNo: 3, RowType: "raw_bean_balance", ExternalKey: fmt.Sprintf("raw_bean_balance:%s", rawBeanName), Payload: map[string]any{"raw_bean_name": rawBeanName, "quantity_g": rawBalanceG}},
				{SheetName: "耗材库存（预估）", RowNo: 4, RowType: "packaging_balance", ExternalKey: fmt.Sprintf("packaging_balance:%s", packagingName), Payload: map[string]any{"packaging_name": packagingName, "quantity_units": packagingUnits}},
			},
			Summary: app.ImportSummary{TotalRows: 2, ValidRows: 2, RawBeanBalances: 1, PackagingBalances: 1},
		}
	}

	firstBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeProcessingWorkbook,
		SourceFilename: "balance-name-original.xlsx",
		SourceSHA256:   strings.Repeat("u", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedBalance("埃塞花魁", "227g袋", 1000, 100),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport first: %v", err)
	}
	secondBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeProcessingWorkbook,
		SourceFilename: "balance-name-corrected.xlsx",
		SourceSHA256:   strings.Repeat("v", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedBalance("肯尼亚AA", "挂耳袋", 1200, 80),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport second: %v", err)
	}

	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: firstBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport first batch: %v", err)
	}
	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: secondBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport corrected batch: %v", err)
	}

	var oldRawBalance, latestRawBalance, oldPackagingBalance, latestPackagingBalance int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT
			COALESCE(SUM(CASE WHEN item_type='raw_bean' AND item_name='埃塞花魁' THEN quantity_g ELSE 0 END),0),
			COALESCE(SUM(CASE WHEN item_type='raw_bean' AND item_name='肯尼亚AA' THEN quantity_g ELSE 0 END),0),
			COALESCE(SUM(CASE WHEN item_type='packaging' AND item_name='227g袋' THEN quantity_units ELSE 0 END),0),
			COALESCE(SUM(CASE WHEN item_type='packaging' AND item_name='挂耳袋' THEN quantity_units ELSE 0 END),0)
		FROM %s.customer_custody_balances
		WHERE customer_id=$1
	`, schema), customerID).Scan(&oldRawBalance, &latestRawBalance, &oldPackagingBalance, &latestPackagingBalance); err != nil {
		t.Fatalf("query corrected balance item names: %v", err)
	}

	var rawLedgerCount, rawLedgerSum, packagingLedgerCount, packagingLedgerSum int64
	var rawLedgerNames, packagingLedgerNames string
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*), COALESCE(SUM(l.qty_g_delta),0),
			COALESCE(STRING_AGG(DISTINCT i.item_name, ',' ORDER BY i.item_name),'')
		FROM %s.customer_custody_ledger_entries l
		JOIN %s.customer_custody_items i ON i.id=l.item_id
		WHERE l.customer_id=$1 AND l.source_type='raw_bean_balance'
	`, schema, schema), customerID).Scan(&rawLedgerCount, &rawLedgerSum, &rawLedgerNames); err != nil {
		t.Fatalf("query corrected raw balance ledger: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*), COALESCE(SUM(l.qty_units_delta),0),
			COALESCE(STRING_AGG(DISTINCT i.item_name, ',' ORDER BY i.item_name),'')
		FROM %s.customer_custody_ledger_entries l
		JOIN %s.customer_custody_items i ON i.id=l.item_id
		WHERE l.customer_id=$1 AND l.source_type='packaging_balance'
	`, schema, schema), customerID).Scan(&packagingLedgerCount, &packagingLedgerSum, &packagingLedgerNames); err != nil {
		t.Fatalf("query corrected packaging balance ledger: %v", err)
	}

	if oldRawBalance != 0 || latestRawBalance != 1200 || rawLedgerCount != 1 || rawLedgerSum != 1200 || rawLedgerNames != "肯尼亚AA" {
		t.Fatalf("corrected raw balance item = old %d latest %d ledger count %d sum %d names %q, want old 0 latest 1200 count 1 sum 1200 names 肯尼亚AA", oldRawBalance, latestRawBalance, rawLedgerCount, rawLedgerSum, rawLedgerNames)
	}
	if oldPackagingBalance != 0 || latestPackagingBalance != 80 || packagingLedgerCount != 1 || packagingLedgerSum != 80 || packagingLedgerNames != "挂耳袋" {
		t.Fatalf("corrected packaging balance item = old %d latest %d ledger count %d sum %d names %q, want old 0 latest 80 count 1 sum 80 names 挂耳袋", oldPackagingBalance, latestPackagingBalance, packagingLedgerCount, packagingLedgerSum, packagingLedgerNames)
	}
}

func TestApplyDirectShipImportRepositoryWiring(t *testing.T) {
	src := string(readCustomerFulfillmentRepoFile(t, "internal/infrastructure/postgres/customerfulfillment/repository.go"))
	for _, want := range []string{
		"applyDirectShipImportRow",
		"direct_ship_order",
		"direct_ship_item",
		"customer_direct_ship_import_orders",
		"customer_direct_ship_import_order_items",
		"portal_service_code",
		"direct_ship",
		"processing_warehouse_code",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("repository.go missing direct-ship apply marker %q", want)
		}
	}
}

func TestCustomerFulfillmentOptionsUseCustomerProductAliases(t *testing.T) {
	src := string(readCustomerFulfillmentRepoFile(t, "internal/infrastructure/postgres/customerfulfillment/repository.go"))
	for _, want := range []string{
		"customer_product_aliases",
		"CustomerProductAliasID",
		"CustomerProductDisplayName",
		"CustomerItemCode",
		"if row.CustomerProductAliasID > 0",
		`key = fmt.Sprintf("alias:%d", row.CustomerProductAliasID)`,
		"validateCustomerProductAliasForDirectShipTx",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("repository.go missing customer product alias marker %q", want)
		}
	}
}

func TestPR629CustomerFulfillmentOptionsUseProductSKUCodeForCustomerReferences(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID, productID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('PR629履约候选客户') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.products(name, sku_code, default_price, active, visibility, product_kind)
		VALUES('PR629工厂商品', 'PR629-SKU-001', 0, true, 'public', 'roasted_bean')
		RETURNING id
	`, schema)).Scan(&productID); err != nil {
		t.Fatalf("insert product: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.product_customer_references(
			product_id, customer_id, customer_item_code, customer_display_name, active
		)
		VALUES($1,$2,'PR629-CUSTOMER-001','PR629客户商品名',true)
	`, schema), productID, customerID); err != nil {
		t.Fatalf("insert customer product reference: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		CREATE VIEW %s.product_bom_spec_authorities AS
		SELECT id AS product_id, false AS configured FROM %s.products
	`, schema, schema)); err != nil {
		t.Fatalf("create product BOM authority view: %v", err)
	}

	options, err := repo.listCustomerSKUOptions(ctx, customerID)
	if err != nil {
		t.Fatalf("listCustomerSKUOptions: %v", err)
	}
	for _, option := range options {
		if option.ProductID != productID {
			continue
		}
		if option.ProductCode != "PR629-SKU-001" || option.ProductName != "PR629客户商品名" || option.SKUCode != "PR629-CUSTOMER-001" {
			t.Fatalf("customer reference option = %#v", option)
		}
		return
	}
	t.Fatalf("customer reference product %d missing from options: %#v", productID, options)
}

func TestDirectShipImportLeavesERPProductIDNullWhenNoProductMatches(t *testing.T) {
	src := string(readCustomerFulfillmentRepoFile(t, "internal/infrastructure/postgres/customerfulfillment/repository.go"))
	if strings.Contains(src, "productID, _ := r.findProductForDirectShipTx") {
		t.Fatalf("direct ship import must not discard missing-product lookup errors and insert product_id=0")
	}
	for _, want := range []string{
		"var productID any",
		"errors.Is(productErr, pgx.ErrNoRows)",
		"productID = matchedProductID",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("repository.go missing nullable direct-ship product marker %q", want)
		}
	}
}

func TestApplyDirectShipImportCreatesOrdersAndSnapshotsIdempotently(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('誉观山') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'direct_ship',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert direct ship capability: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_portal_profiles(customer_id, processing_warehouse_code)
		VALUES($1,'YGS-CUST-WH')
	`, schema), customerID); err != nil {
		t.Fatalf("insert portal profile: %v", err)
	}

	batch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeDirectShipWorkbook,
		SourceFilename: "誉观山&口加-代发.xlsx",
		SourceSHA256:   strings.Repeat("c", 64),
		CreatedBy:      "Codex",
		Parsed: app.ParsedWorkbook{
			ImportType: app.ImportTypeDirectShipWorkbook,
			Rows: []app.ParsedRow{
				{SheetName: "代发信息", RowNo: 2, RowType: "direct_ship_order", ExternalKey: "direct_ship_order:YGS20260304001", Payload: map[string]any{"order_date": "2026-03-04", "sequence_no": "1", "order_no": "YGS20260304001", "receiver_address": "张三 13800000000 浙江杭州西湖区", "waybill_no": "SF123", "status": "待发货"}},
				{SheetName: "代发信息", RowNo: 2, RowType: "direct_ship_item", ExternalKey: "direct_ship_item:YGS20260304001:2:誉观山花魁", Payload: map[string]any{"order_no": "YGS20260304001", "receiver_address": "张三 13800000000 浙江杭州西湖区", "product_title": "誉观山花魁", "spec": "100g", "quantity_units": int64(1), "waybill_no": "SF123"}},
				{SheetName: "代发信息", RowNo: 3, RowType: "direct_ship_item", ExternalKey: "direct_ship_item:YGS20260304001:3:誉观山拼配", Payload: map[string]any{"order_no": "YGS20260304001", "receiver_address": "张三 13800000000 浙江杭州西湖区", "product_title": "誉观山拼配", "spec": "227g", "quantity_units": int64(2), "waybill_no": "SF123"}},
			},
			Summary: app.ImportSummary{TotalRows: 3, ValidRows: 3, DirectShipOrders: 1, DirectShipItems: 2},
		},
	})
	if err != nil {
		t.Fatalf("StoreParsedImport: %v", err)
	}
	first, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: batch.ID, Actor: "Codex"})
	if err != nil {
		t.Fatalf("ApplyImport first: %v", err)
	}
	second, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: batch.ID, Actor: "Codex"})
	if err != nil {
		t.Fatalf("ApplyImport second: %v", err)
	}
	if first.AppliedRows != 3 || first.DirectShipOrders != 1 || second.AppliedRows != 0 {
		t.Fatalf("direct ship apply first/second = %#v/%#v, want 3 rows, 1 order, then 0", first, second)
	}

	assertCustomerFulfillmentCount(t, pool, schema, "customer_direct_ship_import_orders", "customer_id=$1 AND external_order_no='YGS20260304001'", customerID, 1)
	assertCustomerFulfillmentCount(t, pool, schema, "customer_direct_ship_import_order_items", "customer_id=$1", customerID, 2)
	assertCustomerFulfillmentCount(t, pool, schema, "orders", "customer_id=$1 AND portal_service_code='direct_ship'", customerID, 1)
	assertCustomerFulfillmentCount(t, pool, schema, "order_items", "order_id IN (SELECT order_id FROM "+schema+".customer_direct_ship_import_orders WHERE customer_id=$1)", customerID, 2)

	var receiverName, receiverPhone, receiverAddress, trackingNo, warehouse string
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT receiver_name, receiver_phone, receiver_address, ship_tracking_no, source_warehouse
		FROM %s.orders
		WHERE customer_id=$1 AND portal_service_code='direct_ship'
	`, schema), customerID).Scan(&receiverName, &receiverPhone, &receiverAddress, &trackingNo, &warehouse); err != nil {
		t.Fatalf("load created order: %v", err)
	}
	if receiverName != "张三" || receiverPhone != "13800000000" || receiverAddress != "浙江杭州西湖区" || trackingNo != "SF123" || warehouse != "YGS-CUST-WH" {
		t.Fatalf("order snapshot = %q/%q/%q/%q/%q", receiverName, receiverPhone, receiverAddress, trackingNo, warehouse)
	}
}

func TestApplyDirectShipImportReimportSameExternalOrderDoesNotDuplicateItems(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('誉观山') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'direct_ship',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert direct ship capability: %v", err)
	}

	parsed := app.ParsedWorkbook{
		ImportType: app.ImportTypeDirectShipWorkbook,
		Rows: []app.ParsedRow{
			{SheetName: "代发信息", RowNo: 2, RowType: "direct_ship_order", ExternalKey: "direct_ship_order:YGS20260304002", Payload: map[string]any{"order_date": "2026-03-04", "sequence_no": "1", "order_no": "YGS20260304002", "receiver_address": "李四 13900000000 浙江宁波鄞州区", "waybill_no": "SF456", "status": "待发货"}},
			{SheetName: "代发信息", RowNo: 2, RowType: "direct_ship_item", ExternalKey: "direct_ship_item:YGS20260304002:2:誉观山花魁", Payload: map[string]any{"order_no": "YGS20260304002", "product_title": "誉观山花魁", "spec": "100g", "quantity_units": int64(1), "waybill_no": "SF456"}},
			{SheetName: "代发信息", RowNo: 3, RowType: "direct_ship_item", ExternalKey: "direct_ship_item:YGS20260304002:3:誉观山拼配", Payload: map[string]any{"order_no": "YGS20260304002", "product_title": "誉观山拼配", "spec": "227g", "quantity_units": int64(2), "waybill_no": "SF456"}},
		},
		Summary: app.ImportSummary{TotalRows: 3, ValidRows: 3, DirectShipOrders: 1, DirectShipItems: 2},
	}

	firstBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeDirectShipWorkbook,
		SourceFilename: "誉观山&口加-代发.xlsx",
		SourceSHA256:   strings.Repeat("e", 64),
		CreatedBy:      "Codex",
		Parsed:         parsed,
	})
	if err != nil {
		t.Fatalf("StoreParsedImport first: %v", err)
	}
	secondBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeDirectShipWorkbook,
		SourceFilename: "誉观山&口加-代发-重传.xlsx",
		SourceSHA256:   strings.Repeat("f", 64),
		CreatedBy:      "Codex",
		Parsed:         parsed,
	})
	if err != nil {
		t.Fatalf("StoreParsedImport second: %v", err)
	}

	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: firstBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport first batch: %v", err)
	}
	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: secondBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport second batch: %v", err)
	}

	assertCustomerFulfillmentCount(t, pool, schema, "customer_direct_ship_import_orders", "customer_id=$1 AND external_order_no='YGS20260304002'", customerID, 1)
	assertCustomerFulfillmentCount(t, pool, schema, "customer_direct_ship_import_order_items", "customer_id=$1 AND product_title IN ('誉观山花魁','誉观山拼配')", customerID, 2)
	assertCustomerFulfillmentCount(t, pool, schema, "orders", "customer_id=$1 AND order_no='YGS20260304002'", customerID, 1)
	assertCustomerFulfillmentCount(t, pool, schema, "order_items", "order_id IN (SELECT order_id FROM "+schema+".customer_direct_ship_import_orders WHERE customer_id=$1 AND external_order_no='YGS20260304002')", customerID, 2)
}

func TestApplyDirectShipImportReimportCorrectedOrderHeaderUpdatesERPOrderSnapshot(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('修正代发订单头客户') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'direct_ship',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert direct ship capability: %v", err)
	}

	parsedHeader := func(orderDate, receiver, remark string) app.ParsedWorkbook {
		return app.ParsedWorkbook{
			ImportType: app.ImportTypeDirectShipWorkbook,
			Rows: []app.ParsedRow{
				{SheetName: "代发信息", RowNo: 2, RowType: "direct_ship_order", ExternalKey: "direct_ship_order:YGS-HEADER-001", Payload: map[string]any{"order_date": orderDate, "sequence_no": "1", "order_no": "YGS-HEADER-001", "receiver_address": receiver, "waybill_no": "SF-HEADER-001", "status": "待发货", "remark": remark}},
				{SheetName: "代发信息", RowNo: 2, RowType: "direct_ship_item", ExternalKey: "direct_ship_item:YGS-HEADER-001:2:誉观山花魁", Payload: map[string]any{"order_no": "YGS-HEADER-001", "product_title": "誉观山花魁", "spec": "100g", "quantity_units": int64(1), "waybill_no": "SF-HEADER-001"}},
			},
			Summary: app.ImportSummary{TotalRows: 2, ValidRows: 2, DirectShipOrders: 1, DirectShipItems: 1},
		}
	}

	firstBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeDirectShipWorkbook,
		SourceFilename: "direct-ship-header-original.xlsx",
		SourceSHA256:   strings.Repeat("s", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedHeader("2026-03-04", "孙一 13200000000 浙江杭州西湖区", "原备注"),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport first: %v", err)
	}
	secondBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeDirectShipWorkbook,
		SourceFilename: "direct-ship-header-corrected.xlsx",
		SourceSHA256:   strings.Repeat("t", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedHeader("2026-03-06", "周二 13300000000 浙江杭州滨江区", "修正备注"),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport second: %v", err)
	}

	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: firstBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport first batch: %v", err)
	}
	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: secondBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport corrected batch: %v", err)
	}

	var orderDate time.Time
	var receiverName, receiverPhone, receiverAddress, notes string
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT order_date, receiver_name, receiver_phone, receiver_address, notes
		FROM %s.orders
		WHERE customer_id=$1 AND order_no='YGS-HEADER-001'
	`, schema), customerID).Scan(&orderDate, &receiverName, &receiverPhone, &receiverAddress, &notes); err != nil {
		t.Fatalf("load corrected ERP order header: %v", err)
	}
	if got := orderDate.Format("2006-01-02"); got != "2026-03-06" {
		t.Fatalf("ERP direct ship order date after corrected reimport = %s, want 2026-03-06", got)
	}
	if receiverName != "周二" || receiverPhone != "13300000000" || receiverAddress != "浙江杭州滨江区" || notes != "修正备注" {
		t.Fatalf("ERP direct ship order header after corrected reimport = %q/%q/%q/%q, want corrected snapshot", receiverName, receiverPhone, receiverAddress, notes)
	}
}

func TestApplyDirectShipImportReimportCorrectedSequenceNoUpdatesExistingOrder(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('修正代发序号客户') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'direct_ship',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert direct ship capability: %v", err)
	}

	parsedSequence := func(sequenceNo, receiver string) app.ParsedWorkbook {
		return app.ParsedWorkbook{
			ImportType: app.ImportTypeDirectShipWorkbook,
			Rows: []app.ParsedRow{
				{SheetName: "代发信息", RowNo: 2, RowType: "direct_ship_order", ExternalKey: "direct_ship_order:YGS-SEQ-001", Payload: map[string]any{"order_date": "2026-03-04", "sequence_no": sequenceNo, "order_no": "YGS-SEQ-001", "receiver_address": receiver, "status": "待发货", "remark": "序号修正"}},
				{SheetName: "代发信息", RowNo: 2, RowType: "direct_ship_item", ExternalKey: "direct_ship_item:YGS-SEQ-001:2:誉观山花魁", Payload: map[string]any{"order_no": "YGS-SEQ-001", "product_title": "誉观山花魁", "spec": "100g", "quantity_units": int64(1)}},
			},
			Summary: app.ImportSummary{TotalRows: 2, ValidRows: 2, DirectShipOrders: 1, DirectShipItems: 1},
		}
	}

	firstBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeDirectShipWorkbook,
		SourceFilename: "direct-ship-sequence-original.xlsx",
		SourceSHA256:   strings.Repeat("w", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedSequence("1", "吴一 13100000000 浙江杭州西湖区"),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport first: %v", err)
	}
	secondBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeDirectShipWorkbook,
		SourceFilename: "direct-ship-sequence-corrected.xlsx",
		SourceSHA256:   strings.Repeat("x", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedSequence("2", "吴二 13100000001 浙江杭州滨江区"),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport second: %v", err)
	}

	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: firstBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport first batch: %v", err)
	}
	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: secondBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport corrected batch: %v", err)
	}

	var importOrderCount, erpOrderCount, orderItemCount int64
	var externalSeq, receiverName, receiverPhone, receiverAddress string
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*), COALESCE(MAX(external_seq), '')
		FROM %s.customer_direct_ship_import_orders
		WHERE customer_id=$1 AND external_order_no='YGS-SEQ-001'
	`, schema), customerID).Scan(&importOrderCount, &externalSeq); err != nil {
		t.Fatalf("count corrected direct ship import order: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*), COALESCE(MAX(receiver_name), ''), COALESCE(MAX(receiver_phone), ''), COALESCE(MAX(receiver_address), '')
		FROM %s.orders
		WHERE customer_id=$1 AND order_no='YGS-SEQ-001'
	`, schema), customerID).Scan(&erpOrderCount, &receiverName, &receiverPhone, &receiverAddress); err != nil {
		t.Fatalf("count corrected ERP order: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*)
		FROM %s.order_items
		WHERE order_id IN (
			SELECT id FROM %s.orders WHERE customer_id=$1 AND order_no='YGS-SEQ-001'
		)
	`, schema, schema), customerID).Scan(&orderItemCount); err != nil {
		t.Fatalf("count corrected ERP order items: %v", err)
	}
	if importOrderCount != 1 || erpOrderCount != 1 || orderItemCount != 1 || externalSeq != "2" || receiverName != "吴二" || receiverPhone != "13100000001" || receiverAddress != "浙江杭州滨江区" {
		t.Fatalf("corrected direct ship sequence = import orders %d seq %q ERP orders %d items %d receiver %q/%q/%q, want one latest order seq 2", importOrderCount, externalSeq, erpOrderCount, orderItemCount, receiverName, receiverPhone, receiverAddress)
	}
}

func TestApplyDirectShipImportReimportCorrectedStatusUpdatesERPShipStatus(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	for _, statusName := range []string{"待发货", "已发货"} {
		if _, err := pool.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.ship_statuses(name)
			SELECT $1
			WHERE NOT EXISTS (SELECT 1 FROM %s.ship_statuses WHERE name=$1)
		`, schema, schema), statusName); err != nil {
			t.Fatalf("seed ship status %s: %v", statusName, err)
		}
	}

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('修正代发发货状态客户') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'direct_ship',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert direct ship capability: %v", err)
	}

	parsedStatus := func(shipStatus string) app.ParsedWorkbook {
		return app.ParsedWorkbook{
			ImportType: app.ImportTypeDirectShipWorkbook,
			Rows: []app.ParsedRow{
				{SheetName: "代发信息", RowNo: 2, RowType: "direct_ship_order", ExternalKey: "direct_ship_order:YGS-STATUS-001", Payload: map[string]any{"order_date": "2026-03-04", "sequence_no": "1", "order_no": "YGS-STATUS-001", "receiver_address": "郑三 13400000000 浙江杭州余杭区", "waybill_no": "SF-STATUS-001", "status": shipStatus}},
				{SheetName: "代发信息", RowNo: 2, RowType: "direct_ship_item", ExternalKey: "direct_ship_item:YGS-STATUS-001:2:誉观山花魁", Payload: map[string]any{"order_no": "YGS-STATUS-001", "product_title": "誉观山花魁", "spec": "100g", "quantity_units": int64(1), "waybill_no": "SF-STATUS-001"}},
			},
			Summary: app.ImportSummary{TotalRows: 2, ValidRows: 2, DirectShipOrders: 1, DirectShipItems: 1},
		}
	}

	firstBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeDirectShipWorkbook,
		SourceFilename: "direct-ship-status-original.xlsx",
		SourceSHA256:   strings.Repeat("u", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedStatus("待发货"),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport first: %v", err)
	}
	secondBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeDirectShipWorkbook,
		SourceFilename: "direct-ship-status-corrected.xlsx",
		SourceSHA256:   strings.Repeat("v", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedStatus("已发货"),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport second: %v", err)
	}

	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: firstBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport first batch: %v", err)
	}
	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: secondBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport corrected batch: %v", err)
	}

	var shipStatus string
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(ss.name,'')
		FROM %s.orders o
		LEFT JOIN %s.ship_statuses ss ON ss.id=o.ship_status_id
		WHERE o.customer_id=$1 AND o.order_no='YGS-STATUS-001'
	`, schema, schema), customerID).Scan(&shipStatus); err != nil {
		t.Fatalf("load corrected ERP ship status: %v", err)
	}
	if shipStatus != "已发货" {
		t.Fatalf("ERP direct ship status after corrected reimport = %q, want 已发货", shipStatus)
	}
}

func TestApplyDirectShipImportReimportShorterOrderRemovesStaleItems(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('修正代发客户') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'direct_ship',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert direct ship capability: %v", err)
	}

	firstParsed := app.ParsedWorkbook{
		ImportType: app.ImportTypeDirectShipWorkbook,
		Rows: []app.ParsedRow{
			{SheetName: "代发信息", RowNo: 2, RowType: "direct_ship_order", ExternalKey: "direct_ship_order:YGS-SHORT-001", Payload: map[string]any{"order_date": "2026-03-04", "sequence_no": "1", "order_no": "YGS-SHORT-001", "receiver_address": "王五 13700000000 浙江杭州滨江区", "status": "待发货"}},
			{SheetName: "代发信息", RowNo: 2, RowType: "direct_ship_item", ExternalKey: "direct_ship_item:YGS-SHORT-001:2:誉观山花魁", Payload: map[string]any{"order_no": "YGS-SHORT-001", "product_title": "誉观山花魁", "spec": "100g", "quantity_units": int64(1)}},
			{SheetName: "代发信息", RowNo: 3, RowType: "direct_ship_item", ExternalKey: "direct_ship_item:YGS-SHORT-001:3:誉观山拼配", Payload: map[string]any{"order_no": "YGS-SHORT-001", "product_title": "誉观山拼配", "spec": "227g", "quantity_units": int64(2)}},
		},
		Summary: app.ImportSummary{TotalRows: 3, ValidRows: 3, DirectShipOrders: 1, DirectShipItems: 2},
	}
	secondParsed := app.ParsedWorkbook{
		ImportType: app.ImportTypeDirectShipWorkbook,
		Rows: []app.ParsedRow{
			{SheetName: "代发信息", RowNo: 2, RowType: "direct_ship_order", ExternalKey: "direct_ship_order:YGS-SHORT-001", Payload: map[string]any{"order_date": "2026-03-04", "sequence_no": "1", "order_no": "YGS-SHORT-001", "receiver_address": "王五 13700000000 浙江杭州滨江区", "status": "待发货"}},
			{SheetName: "代发信息", RowNo: 2, RowType: "direct_ship_item", ExternalKey: "direct_ship_item:YGS-SHORT-001:2:誉观山花魁", Payload: map[string]any{"order_no": "YGS-SHORT-001", "product_title": "誉观山花魁", "spec": "100g", "quantity_units": int64(3)}},
		},
		Summary: app.ImportSummary{TotalRows: 2, ValidRows: 2, DirectShipOrders: 1, DirectShipItems: 1},
	}

	firstBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeDirectShipWorkbook,
		SourceFilename: "direct-ship-full.xlsx",
		SourceSHA256:   strings.Repeat("1", 64),
		CreatedBy:      "Codex",
		Parsed:         firstParsed,
	})
	if err != nil {
		t.Fatalf("StoreParsedImport first: %v", err)
	}
	secondBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeDirectShipWorkbook,
		SourceFilename: "direct-ship-shorter.xlsx",
		SourceSHA256:   strings.Repeat("2", 64),
		CreatedBy:      "Codex",
		Parsed:         secondParsed,
	})
	if err != nil {
		t.Fatalf("StoreParsedImport second: %v", err)
	}

	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: firstBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport first batch: %v", err)
	}
	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: secondBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport shorter batch: %v", err)
	}

	assertCustomerFulfillmentCount(t, pool, schema, "customer_direct_ship_import_order_items", "customer_id=$1 AND product_title IN ('誉观山花魁','誉观山拼配')", customerID, 1)
	assertCustomerFulfillmentCount(t, pool, schema, "order_items", "order_id IN (SELECT order_id FROM "+schema+".customer_direct_ship_import_orders WHERE customer_id=$1 AND external_order_no='YGS-SHORT-001')", customerID, 1)

	var qty int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(qty,0)::bigint
		FROM %s.order_items
		WHERE order_id IN (
			SELECT order_id
			FROM %s.customer_direct_ship_import_orders
			WHERE customer_id=$1 AND external_order_no='YGS-SHORT-001'
		)
		AND line_no=1
	`, schema, schema), customerID).Scan(&qty); err != nil {
		t.Fatalf("query retained order item qty: %v", err)
	}
	if qty != 3 {
		t.Fatalf("retained line quantity = %d, want corrected quantity 3", qty)
	}
}

func TestApplyDirectShipImportReimportCorrectedWaybillReplacesImportedTrackings(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('修正运单客户') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'direct_ship',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert direct ship capability: %v", err)
	}

	parsedWithWaybill := func(hash, waybill string) app.StoreParsedImportCommand {
		return app.StoreParsedImportCommand{
			CustomerID:     customerID,
			ImportType:     app.ImportTypeDirectShipWorkbook,
			SourceFilename: "direct-ship-waybill-" + waybill + ".xlsx",
			SourceSHA256:   strings.Repeat(hash, 64),
			CreatedBy:      "Codex",
			Parsed: app.ParsedWorkbook{
				ImportType: app.ImportTypeDirectShipWorkbook,
				Rows: []app.ParsedRow{
					{SheetName: "代发信息", RowNo: 2, RowType: "direct_ship_order", ExternalKey: "direct_ship_order:YGS-WAYBILL-001", Payload: map[string]any{"order_date": "2026-03-04", "sequence_no": "1", "order_no": "YGS-WAYBILL-001", "receiver_address": "赵六 13600000000 浙江杭州上城区", "waybill_no": waybill, "status": "待发货"}},
					{SheetName: "代发信息", RowNo: 2, RowType: "direct_ship_item", ExternalKey: "direct_ship_item:YGS-WAYBILL-001:2:誉观山花魁", Payload: map[string]any{"order_no": "YGS-WAYBILL-001", "product_title": "誉观山花魁", "spec": "100g", "quantity_units": int64(1)}},
				},
				Summary: app.ImportSummary{TotalRows: 2, ValidRows: 2, DirectShipOrders: 1, DirectShipItems: 1},
			},
		}
	}

	firstBatch, err := repo.StoreParsedImport(ctx, parsedWithWaybill("3", "SF-OLD-001"))
	if err != nil {
		t.Fatalf("StoreParsedImport first: %v", err)
	}
	secondBatch, err := repo.StoreParsedImport(ctx, parsedWithWaybill("4", "SF-NEW-001"))
	if err != nil {
		t.Fatalf("StoreParsedImport second: %v", err)
	}

	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: firstBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport first batch: %v", err)
	}
	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: secondBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport corrected waybill batch: %v", err)
	}

	var summary string
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT ship_tracking_no
		FROM %s.orders
		WHERE customer_id=$1 AND order_no='YGS-WAYBILL-001'
	`, schema), customerID).Scan(&summary); err != nil {
		t.Fatalf("query corrected waybill summary: %v", err)
	}
	if summary != "SF-NEW-001" {
		t.Fatalf("ship tracking summary = %q, want corrected waybill only", summary)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "order_shipping_trackings", "tracking_no='SF-OLD-001'", 0, 0)
	assertCustomerFulfillmentCount(t, pool, schema, "order_shipping_trackings", "tracking_no='SF-NEW-001'", 0, 1)
}

func TestApplyDirectShipImportReimportBlankWaybillClearsImportedTrackings(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('清空运单客户') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'direct_ship',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert direct ship capability: %v", err)
	}

	parsedWithWaybill := func(hash, waybill string) app.StoreParsedImportCommand {
		return app.StoreParsedImportCommand{
			CustomerID:     customerID,
			ImportType:     app.ImportTypeDirectShipWorkbook,
			SourceFilename: "direct-ship-clear-waybill-" + hash + ".xlsx",
			SourceSHA256:   strings.Repeat(hash, 64),
			CreatedBy:      "Codex",
			Parsed: app.ParsedWorkbook{
				ImportType: app.ImportTypeDirectShipWorkbook,
				Rows: []app.ParsedRow{
					{SheetName: "代发信息", RowNo: 2, RowType: "direct_ship_order", ExternalKey: "direct_ship_order:YGS-WAYBILL-CLEAR-001", Payload: map[string]any{"order_date": "2026-03-04", "sequence_no": "1", "order_no": "YGS-WAYBILL-CLEAR-001", "receiver_address": "钱七 13500000000 浙江杭州拱墅区", "waybill_no": waybill, "status": "待发货"}},
					{SheetName: "代发信息", RowNo: 2, RowType: "direct_ship_item", ExternalKey: "direct_ship_item:YGS-WAYBILL-CLEAR-001:2:誉观山花魁", Payload: map[string]any{"order_no": "YGS-WAYBILL-CLEAR-001", "product_title": "誉观山花魁", "spec": "100g", "quantity_units": int64(1), "waybill_no": waybill}},
				},
				Summary: app.ImportSummary{TotalRows: 2, ValidRows: 2, DirectShipOrders: 1, DirectShipItems: 1},
			},
		}
	}

	firstBatch, err := repo.StoreParsedImport(ctx, parsedWithWaybill("5", "SF-REMOVE-001"))
	if err != nil {
		t.Fatalf("StoreParsedImport first: %v", err)
	}
	secondBatch, err := repo.StoreParsedImport(ctx, parsedWithWaybill("6", ""))
	if err != nil {
		t.Fatalf("StoreParsedImport second: %v", err)
	}

	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: firstBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport first batch: %v", err)
	}
	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: secondBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport blank waybill batch: %v", err)
	}

	var summary string
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT ship_tracking_no
		FROM %s.orders
		WHERE customer_id=$1 AND order_no='YGS-WAYBILL-CLEAR-001'
	`, schema), customerID).Scan(&summary); err != nil {
		t.Fatalf("query cleared waybill summary: %v", err)
	}
	if summary != "" {
		t.Fatalf("ship tracking summary after blank waybill reimport = %q, want empty", summary)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "order_shipping_trackings", "tracking_no='SF-REMOVE-001'", 0, 0)
}

func TestApplyDirectShipImportRejectsCustomerWithoutDirectShipCapability(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name, customer_type) VALUES('零售商城客户','retail') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	batch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeDirectShipWorkbook,
		SourceFilename: "retail-direct-ship.xlsx",
		SourceSHA256:   strings.Repeat("e", 64),
		CreatedBy:      "Codex",
		Parsed: app.ParsedWorkbook{
			ImportType: app.ImportTypeDirectShipWorkbook,
			Rows: []app.ParsedRow{
				{SheetName: "代发信息", RowNo: 2, RowType: "direct_ship_order", ExternalKey: "direct_ship_order:RETAIL001", Payload: map[string]any{"order_date": "2026-03-04", "sequence_no": "1", "order_no": "RETAIL001", "receiver_address": "张三 13800000000 浙江杭州西湖区", "status": "待发货"}},
			},
			Summary: app.ImportSummary{TotalRows: 1, ValidRows: 1, DirectShipOrders: 1},
		},
	})
	if err != nil {
		t.Fatalf("StoreParsedImport: %v", err)
	}

	_, err = repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: batch.ID, Actor: "Codex"})
	if err == nil || !strings.Contains(err.Error(), "customer capability direct_ship unavailable") {
		t.Fatalf("ApplyImport err=%v, want direct_ship capability unavailable", err)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "customer_direct_ship_import_orders", "customer_id=$1", customerID, 0)
	assertCustomerFulfillmentCount(t, pool, schema, "orders", "customer_id=$1 AND portal_service_code='direct_ship'", customerID, 0)
}

func TestOverviewIncludesCustomerPortalDirectShipOrders(t *testing.T) {
	ctx := context.Background()
	pool, schema := newMiniDirectShipTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID, employeeID, shipStatusID, orderID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name, customer_type) VALUES('岩师傅','wholesale') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.company_employees(name, phone, account_type, department_id, active)
		VALUES('岩师傅账号','13800138201','channel_customer',(SELECT id FROM %[1]s.company_departments WHERE name='销售' LIMIT 1),true)
		RETURNING id
	`, schema)).Scan(&employeeID); err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_erp_user_bindings(customer_id, employee_id, status)
		VALUES($1,$2,'active')
	`, schema), customerID, employeeID); err != nil {
		t.Fatalf("insert binding: %v", err)
	}
	seedCustomerFulfillmentWorkbenchProfile(t, pool, schema, customerID, "public_sku_direct_ship")
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES
			($1,'direct_ship',true),
			($1,'processing',false),
			($1,'settlement',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert capabilities: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT id FROM %s.ship_statuses WHERE name='未发货' ORDER BY id LIMIT 1
	`, schema)).Scan(&shipStatusID); err != nil {
		t.Fatalf("load ship status: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.orders(
			order_no, order_date, customer_id, portal_service_code,
			receiver_name, receiver_phone, receiver_address, ship_status_id
		) VALUES ('CP-DS-20260512-0001','2026-05-12',$1,'direct_ship','张三','13800000000','浙江杭州西湖区',$2)
		RETURNING id
	`, schema), customerID, shipStatusID).Scan(&orderID); err != nil {
		t.Fatalf("insert portal direct ship order: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.order_items(order_id,line_no,item_name,qty,unit)
		VALUES ($1,1,'誉观山冷萃豆',1,'件'), ($1,2,'誉观山花魁',2,'件')
	`, schema), orderID); err != nil {
		t.Fatalf("insert order items: %v", err)
	}

	got, err := repo.Overview(ctx, app.OverviewQuery{CustomerID: customerID})
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}
	if len(got.DirectShipOrders) != 1 {
		t.Fatalf("direct ship orders = %#v, want one customer portal order", got.DirectShipOrders)
	}
	if strings.Join(got.Capabilities, ",") != "product_order,direct_ship,settlement" {
		t.Fatalf("overview capabilities = %#v, want capability-template product order, direct ship, and settlement", got.Capabilities)
	}
	order := got.DirectShipOrders[0]
	if order.OrderNo != "CP-DS-20260512-0001" || order.ItemCount != 2 || order.Status != "未发货" {
		t.Fatalf("direct ship summary = %#v", order)
	}
	if !strings.Contains(order.ReceiverAddress, "张三") || !strings.Contains(order.ReceiverAddress, "浙江杭州西湖区") {
		t.Fatalf("receiver summary = %q", order.ReceiverAddress)
	}
}

func TestSubmitCustomerDirectShipOrderCreatesERPOrder(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID, employeeID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name, customer_type) VALUES('岩师傅','wholesale') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.company_employees(name, phone, account_type, department_id, active)
		VALUES('13800138065','13800138065','channel_customer',(SELECT id FROM %[1]s.company_departments WHERE name='销售' LIMIT 1),true)
		RETURNING id
	`, schema)).Scan(&employeeID); err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_erp_user_bindings(customer_id, employee_id, status)
		VALUES($1,$2,'active')
	`, schema), customerID, employeeID); err != nil {
		t.Fatalf("insert binding: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'direct_ship',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert direct ship capability: %v", err)
	}
	var productID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.products(
			name, default_price, active, customer_id, visibility, custom_type, product_kind,
			spec_label, net_content_qty, net_content_unit, unit_rule_override_json
		)
		VALUES(
			'岩师傅冷萃豆', 82, true, $1, 'customer_only', 'public_sku_alias', 'roasted_bean',
			'1000g', 1000, 'g', '{"default_sales_unit":"kg","inventory_unit":"kg","unit_conversion_json":{"kg":{"kg":1}}}'::jsonb
		)
		RETURNING id
	`, schema), customerID).Scan(&productID); err != nil {
		t.Fatalf("insert direct ship product: %v", err)
	}
	content := fmt.Sprintf(`{
		"groups":[{
			"items":[{
				"productId":%d,
				"name":"岩师傅冷萃豆",
				"commercial_wholesale_tiers":[{
					"label":"25kg+",
					"source_price_record_id":902,
					"spec_g":1000,
					"min_qty":25,
					"final_unit_price":82,
					"price_unit":"kg",
					"display_unit":"kg",
					"inventory_unit":"kg",
					"inventory_conversion_json":{"kg":{"kg":1}}
				}]
			}]
		}]
	}`, productID)
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.bean_list_publications(list_type, version_no, status, owner_type, owner_key, config_json, content_json, changelog, actor)
		VALUES('commercial','V-AUDIT','published','customer',$1,'{}'::jsonb,$2::jsonb,'','test')
	`, schema), fmt.Sprint(customerID), content); err != nil {
		t.Fatalf("insert direct ship publication: %v", err)
	}

	got, err := repo.SubmitCustomerDirectShipOrder(ctx, app.SubmitCustomerDirectShipOrderCommand{
		EmployeeID:      employeeID,
		CustomerID:      customerID,
		ReceiverName:    "刘祎泊",
		ReceiverPhone:   "15302787466",
		ReceiverAddress: "云南省昆明市西山区西坝新村30号C区",
		ShippingAmount:  12,
		Items: []app.SubmitCustomerDirectShipOrderItem{
			{ProductID: productID, ProductName: "岩师傅冷萃豆", SpecG: 1000, QuantityUnits: 25},
			{ProductID: productID, ProductName: "岩师傅冷萃豆", SpecG: 1000, QuantityUnits: 25},
		},
		Note:  "客户门户代发",
		Actor: "认证客户操作人",
	})
	if err != nil {
		t.Fatalf("SubmitCustomerDirectShipOrder: %v", err)
	}
	if got.OrderNo == "" {
		t.Fatal("OrderNo is empty")
	}

	var orderID, linkedOrderID int64
	var orderNo, portalServiceCode, receiverName, receiverPhone, receiverAddress string
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT id, order_no, portal_service_code, receiver_name, receiver_phone, receiver_address
		FROM %s.orders
		WHERE customer_id=$1 AND order_no=$2
	`, schema), customerID, got.OrderNo).Scan(&orderID, &orderNo, &portalServiceCode, &receiverName, &receiverPhone, &receiverAddress); err != nil {
		t.Fatalf("load created order: %v", err)
	}
	if orderNo != got.OrderNo || portalServiceCode != "direct_ship" || receiverName != "刘祎泊" || receiverPhone != "15302787466" || receiverAddress != "云南省昆明市西山区西坝新村30号C区" {
		t.Fatalf("created order = %d/%q/%q/%q/%q/%q", orderID, orderNo, portalServiceCode, receiverName, receiverPhone, receiverAddress)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT order_id
		FROM %s.customer_direct_ship_import_orders
		WHERE customer_id=$1 AND external_order_no=$2
	`, schema), customerID, got.OrderNo).Scan(&linkedOrderID); err != nil {
		t.Fatalf("load direct ship link: %v", err)
	}
	if linkedOrderID != orderID {
		t.Fatalf("direct ship linked order_id = %d, want %d", linkedOrderID, orderID)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "order_items", "order_id=$1", orderID, 2)
	var totalAmount, shippingAmount, grandTotal float64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(total_amount,0)::float8, COALESCE(shipping_amount,0)::float8, COALESCE(grand_total,0)::float8
		FROM %s.orders
		WHERE id=$1
	`, schema), orderID).Scan(&totalAmount, &shippingAmount, &grandTotal); err != nil {
		t.Fatalf("load order amounts: %v", err)
	}
	if totalAmount <= 0 || shippingAmount != 12 || grandTotal <= totalAmount {
		t.Fatalf("order amounts total/shipping/grand = %.2f/%.2f/%.2f", totalAmount, shippingAmount, grandTotal)
	}
	var auditCount int
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*)
		FROM %s.audit_logs
		WHERE entity_type='customer_fulfillment_order' AND entity_id=$1
	`, schema), orderID).Scan(&auditCount); err != nil {
		t.Fatalf("count direct ship audit: %v", err)
	}
	if auditCount != 1 {
		t.Fatalf("direct ship audit count = %d, want exactly 1 per request", auditCount)
	}
	var auditActor, auditAction, auditOrderNo, auditImportOrderID, auditCustomerID, auditItemCount string
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT actor,
		       action,
		       COALESCE(meta->>'order_no',''),
		       COALESCE(meta->>'import_order_id',''),
		       COALESCE(meta->>'customer_id',''),
		       COALESCE(meta->>'item_count','')
		FROM %s.audit_logs
		WHERE entity_type='customer_fulfillment_order' AND entity_id=$1
	`, schema), orderID).Scan(&auditActor, &auditAction, &auditOrderNo, &auditImportOrderID, &auditCustomerID, &auditItemCount); err != nil {
		t.Fatalf("load direct ship audit: %v", err)
	}
	if auditActor != "认证客户操作人" || auditAction != "submit" || auditOrderNo != got.OrderNo || auditImportOrderID == "" || auditCustomerID != fmt.Sprintf("%d", customerID) || auditItemCount != "2" {
		t.Fatalf("direct ship audit = actor:%q action:%q order:%q import:%q customer:%q items:%q", auditActor, auditAction, auditOrderNo, auditImportOrderID, auditCustomerID, auditItemCount)
	}
	var ordersBefore, importsBefore int
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM %s.orders WHERE customer_id=$1 AND portal_service_code='direct_ship'`, schema), customerID).Scan(&ordersBefore); err != nil {
		t.Fatalf("count direct ship orders before audit failure: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM %s.customer_direct_ship_import_orders WHERE customer_id=$1`, schema), customerID).Scan(&importsBefore); err != nil {
		t.Fatalf("count direct ship imports before audit failure: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		ALTER TABLE %s.audit_logs
		ADD CONSTRAINT reject_new_customer_fulfillment_order_audit
		CHECK (entity_type <> 'customer_fulfillment_order') NOT VALID
	`, schema)); err != nil {
		t.Fatalf("install direct ship audit failure constraint: %v", err)
	}
	_, err = repo.SubmitCustomerDirectShipOrder(ctx, app.SubmitCustomerDirectShipOrderCommand{
		EmployeeID:      employeeID,
		CustomerID:      customerID,
		ReceiverName:    "审计失败收件人",
		ReceiverPhone:   "13800000000",
		ReceiverAddress: "浙江杭州",
		Items: []app.SubmitCustomerDirectShipOrderItem{
			{ProductID: productID, ProductName: "岩师傅冷萃豆", SpecG: 1000, QuantityUnits: 25},
		},
		Actor: "审计失败操作人",
	})
	if err == nil {
		t.Fatal("SubmitCustomerDirectShipOrder with rejected audit unexpectedly succeeded")
	}
	var ordersAfter, importsAfter, failedAuditCount int
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM %s.orders WHERE customer_id=$1 AND portal_service_code='direct_ship'`, schema), customerID).Scan(&ordersAfter); err != nil {
		t.Fatalf("count direct ship orders after audit failure: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM %s.customer_direct_ship_import_orders WHERE customer_id=$1`, schema), customerID).Scan(&importsAfter); err != nil {
		t.Fatalf("count direct ship imports after audit failure: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM %s.audit_logs WHERE actor='审计失败操作人'`, schema)).Scan(&failedAuditCount); err != nil {
		t.Fatalf("count rejected direct ship audit: %v", err)
	}
	if ordersAfter != ordersBefore || importsAfter != importsBefore || failedAuditCount != 0 {
		t.Fatalf("audit failure persisted partial rows: orders %d->%d imports %d->%d audits=%d", ordersBefore, ordersAfter, importsBefore, importsAfter, failedAuditCount)
	}
}

func TestSubmitCustomerDirectShipOrderRejectsAliasWithoutPublishedPrice(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID, employeeID, productID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name, customer_type) VALUES('Karen','wholesale') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.company_employees(name, phone, account_type, department_id, active)
		VALUES('Karen门户账号','13800138970','channel_customer',(SELECT id FROM %[1]s.company_departments WHERE name='销售' LIMIT 1),true)
		RETURNING id
	`, schema)).Scan(&employeeID); err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_erp_user_bindings(customer_id, employee_id, status)
		VALUES($1,$2,'active')
	`, schema), customerID, employeeID); err != nil {
		t.Fatalf("insert binding: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'direct_ship',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert capability: %v", err)
	}
	seedCustomerFulfillmentWorkbenchProfile(t, pool, schema, customerID, "public_sku_direct_ship")
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.products(name, default_price, active, visibility, product_kind)
		VALUES('无发布价商品档案', 0, true, 'public', 'roasted_bean')
		RETURNING id
	`, schema)).Scan(&productID); err != nil {
		t.Fatalf("insert product: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.customer_product_aliases(
			customer_id, product_id, display_name, customer_item_code, brand_name,
			display_category_id, sort_order, include_in_price_list, active
		)
		VALUES($1,$2,'Karen 无发布价商品名','KAREN-NOPRICE','',0,1,true,true)
	`, schema), customerID, productID); err != nil {
		t.Fatalf("insert alias: %v", err)
	}

	_, err := repo.SubmitCustomerDirectShipOrder(ctx, app.SubmitCustomerDirectShipOrderCommand{
		EmployeeID:      employeeID,
		ReceiverName:    "刘祎泊",
		ReceiverPhone:   "15302787466",
		ReceiverAddress: "云南省昆明市西山区",
		Items: []app.SubmitCustomerDirectShipOrderItem{{
			ProductID:     productID,
			ProductName:   "Karen 无发布价商品名",
			Spec:          "454g",
			QuantityUnits: 1,
		}},
	})
	if err == nil || !strings.Contains(err.Error(), "缺少商品价格表价格") {
		t.Fatalf("SubmitCustomerDirectShipOrder err=%v, want missing published product price", err)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "orders", "customer_id=$1 AND portal_service_code='direct_ship'", customerID, 0)
}

func TestInternalCustomerFulfillmentSubmitRequiresCustomerCapability(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name, customer_type) VALUES('未开履约能力客户','retail') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}

	_, err := repo.SubmitCustomerProcessingWorkOrder(ctx, app.SubmitCustomerProcessingWorkOrderCommand{
		CustomerID:         customerID,
		ProductName:        "越权加工",
		InputQuantityG:     500,
		PlannedOutputUnits: 5,
	})
	if err == nil || !strings.Contains(err.Error(), "customer capability processing unavailable") {
		t.Fatalf("internal processing submit error = %v, want processing capability rejection", err)
	}
	_, err = repo.SubmitCustomerDirectShipOrder(ctx, app.SubmitCustomerDirectShipOrderCommand{
		CustomerID:      customerID,
		ReceiverName:    "张三",
		ReceiverPhone:   "13800000000",
		ReceiverAddress: "浙江杭州",
		ProductName:     "越权代发",
		Spec:            "100g",
		QuantityUnits:   1,
	})
	if err == nil || !strings.Contains(err.Error(), "customer capability direct_ship unavailable") {
		t.Fatalf("internal direct ship submit error = %v, want direct ship capability rejection", err)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "customer_processing_work_orders", "customer_id=$1", customerID, 0)
	assertCustomerFulfillmentCount(t, pool, schema, "customer_direct_ship_import_orders", "customer_id=$1", customerID, 0)
	assertCustomerFulfillmentCount(t, pool, schema, "orders", "customer_id=$1 AND portal_service_code='direct_ship'", customerID, 0)
}

func TestInternalCustomerFulfillmentOverviewUsesEnabledCustomerWithoutExternalLogin(t *testing.T) {
	ctx := context.Background()
	pool, schema := newMiniDirectShipTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name, customer_type, active) VALUES('未绑定履约客户','wholesale',true) RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.customer_portal_profiles(customer_id, capability_template_key, enabled)
		VALUES($1,'processing_fulfillment',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert capability profile: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES
			($1,'processing',true),
			($1,'direct_ship',true),
			($1,'inventory_custody',true),
			($1,'settlement',true);
	`, schema), customerID); err != nil {
		t.Fatalf("insert capabilities: %v", err)
	}

	overview, err := repo.Overview(ctx, app.OverviewQuery{CustomerID: customerID})
	if err != nil || overview.CustomerID != customerID {
		t.Fatalf("internal overview without external login: %+v, %v", overview, err)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "customer_erp_user_bindings", "customer_id=$1", customerID, 0)
	if _, err = pool.Exec(ctx, fmt.Sprintf(`UPDATE %s.customers SET active=false WHERE id=$1`, schema), customerID); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.Overview(ctx, app.OverviewQuery{CustomerID: customerID}); err == nil {
		t.Fatal("inactive customer allowed")
	}

}

func TestAdjustCustodyInventoryRequiresCustomerInventoryCapability(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name, customer_type) VALUES('零售商城客户','retail') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}

	_, err := repo.AdjustCustodyInventory(ctx, app.AdjustCustodyInventoryCommand{
		CustomerID:     customerID,
		ItemType:       "raw_bean",
		ItemName:       "越权生豆",
		QuantityGDelta: 1000,
		Note:           "越权补录",
		Actor:          "Codex",
	})
	if err == nil || !strings.Contains(err.Error(), "customer capability inventory_custody unavailable") {
		t.Fatalf("AdjustCustodyInventory err=%v, want inventory custody capability rejection", err)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "customer_custody_items", "customer_id=$1", customerID, 0)
	assertCustomerFulfillmentCount(t, pool, schema, "customer_custody_ledger_entries", "customer_id=$1", customerID, 0)
	assertCustomerFulfillmentCount(t, pool, schema, "customer_custody_balances", "customer_id=$1", customerID, 0)
	assertCustomerFulfillmentCount(t, pool, schema, "audit_logs", "entity_type='stock_adjustment'", 0, 0)
}

func TestAdjustCustodyInventoryAuditsInSameTransaction(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)
	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('托管客户') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES ($1,'inventory_custody',true)
	`, schema), customerID); err != nil {
		t.Fatal(err)
	}
	cmd := app.AdjustCustodyInventoryCommand{
		CustomerID: customerID, ItemType: "product", ItemName: "测试成品", Spec: "250g",
		QuantityGDelta: 1000, QuantityUnitsDelta: 4, Actor: "库管", Note: "核对托管账",
	}
	if _, err := repo.AdjustCustodyInventory(ctx, cmd); err != nil {
		t.Fatal(err)
	}
	cmd.QuantityGDelta, cmd.QuantityUnitsDelta = -250, -1
	if _, err := repo.AdjustCustodyInventory(ctx, cmd); err != nil {
		t.Fatal(err)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "audit_logs", "entity_type='stock_adjustment' AND action='adjust'", 0, 2)
	assertCustomerFulfillmentCount(t, pool, schema, "audit_logs", fmt.Sprintf(`
		actor='库管' AND field LIKE '%%托管库存%%' AND old_value='1000 g / 4 件' AND new_value='750 g / 3 件'
		AND meta->>'adjustment_type'='customer_custody' AND (meta->>'customer_id')::bigint=$1
		AND meta->>'item_type'='product' AND meta->>'item_name'='测试成品' AND meta->>'spec'='250g'
		AND meta->>'reason'='核对托管账' AND EXISTS (
			SELECT 1 FROM %s.customer_custody_ledger_entries l WHERE l.customer_id=$1
			AND l.source_external_key=meta->>'source_external_key' AND l.qty_g_delta=-250 AND l.qty_units_delta=-1
		)
	`, schema), customerID, 1)

	if _, err := pool.Exec(ctx, fmt.Sprintf("ALTER TABLE %s.audit_logs ADD CHECK (actor <> '禁止记账')", schema)); err != nil {
		t.Fatal(err)
	}
	cmd.Actor = "禁止记账"
	if _, err := repo.AdjustCustodyInventory(ctx, cmd); err == nil {
		t.Fatal("custody adjustment succeeded despite rejected audit")
	}
	assertCustomerFulfillmentCount(t, pool, schema, "customer_custody_ledger_entries", "customer_id=$1", customerID, 2)
	assertCustomerFulfillmentCount(t, pool, schema, "customer_custody_balances", "customer_id=$1 AND quantity_g=750 AND quantity_units=3", customerID, 1)
}

func TestCustomerPortalSubmitRequiresBoundCustomerCapability(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var directCustomerID, processingCustomerID, directEmployeeID, processingEmployeeID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name, customer_type) VALUES('公共SKU代发客户','wholesale') RETURNING id
	`, schema)).Scan(&directCustomerID); err != nil {
		t.Fatalf("insert direct customer: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name, customer_type) VALUES('代加工客户','wholesale') RETURNING id
	`, schema)).Scan(&processingCustomerID); err != nil {
		t.Fatalf("insert processing customer: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.company_employees(name, phone, account_type, department_id, active)
		VALUES('公共SKU账号','13800138101','channel_customer',(SELECT id FROM %[1]s.company_departments WHERE name='销售' LIMIT 1),true)
		RETURNING id
	`, schema)).Scan(&directEmployeeID); err != nil {
		t.Fatalf("insert direct employee: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.company_employees(name, phone, account_type, department_id, active)
		VALUES('代加工账号','13800138102','channel_customer',(SELECT id FROM %[1]s.company_departments WHERE name='销售' LIMIT 1),true)
		RETURNING id
	`, schema)).Scan(&processingEmployeeID); err != nil {
		t.Fatalf("insert processing employee: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.customer_erp_user_bindings(customer_id, employee_id, status)
		VALUES($1,$2,'active'),($3,$4,'active')
	`, schema), directCustomerID, directEmployeeID, processingCustomerID, processingEmployeeID); err != nil {
		t.Fatalf("insert bindings: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'direct_ship',true),($2,'processing',true)
	`, schema), directCustomerID, processingCustomerID); err != nil {
		t.Fatalf("insert capabilities: %v", err)
	}
	seedCustomerFulfillmentWorkbenchProfile(t, pool, schema, directCustomerID, "public_sku_direct_ship")
	seedCustomerFulfillmentWorkbenchProfile(t, pool, schema, processingCustomerID, "test_processing_only")

	_, err := repo.SubmitCustomerProcessingWorkOrder(ctx, app.SubmitCustomerProcessingWorkOrderCommand{
		EmployeeID:         directEmployeeID,
		ProductName:        "越权加工",
		InputQuantityG:     500,
		PlannedOutputUnits: 5,
	})
	if err == nil || !strings.Contains(err.Error(), "customer capability processing unavailable") {
		t.Fatalf("processing submit error = %v, want processing capability rejection", err)
	}
	_, err = repo.SubmitCustomerDirectShipOrder(ctx, app.SubmitCustomerDirectShipOrderCommand{
		EmployeeID:      processingEmployeeID,
		ReceiverName:    "张三",
		ReceiverPhone:   "13800000000",
		ReceiverAddress: "浙江杭州",
		ProductName:     "越权代发",
		Spec:            "100g",
		QuantityUnits:   1,
	})
	if err == nil || !strings.Contains(err.Error(), "customer capability direct_ship unavailable") {
		t.Fatalf("direct ship submit error = %v, want direct ship capability rejection", err)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "customer_processing_work_orders", "customer_id=$1", directCustomerID, 0)
	assertCustomerFulfillmentCount(t, pool, schema, "customer_direct_ship_import_orders", "customer_id=$1", processingCustomerID, 0)
}

func TestCustomerPortalDirectShipSubmitRepositoryWiresERPOrderCreation(t *testing.T) {
	src := string(readCustomerFulfillmentRepoFile(t, "internal/infrastructure/postgres/customerfulfillment/repository.go"))
	for _, want := range []string{
		"createSubmittedDirectShipERPOrderTx",
		"backfillSubmittedDirectShipERPOrders",
		"repairSubmittedDirectShipERPOrderReceivers",
		"product_bom_spec_not_configured",
		"UPDATE %s.customer_direct_ship_import_orders\n\t\tSET order_id=$2",
		"requireCustomerCapability(ctx, customerID, \"processing\")",
		"requireCustomerCapability(ctx, customerID, \"direct_ship\")",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("repository.go missing customer portal direct ship ERP order marker %q", want)
		}
	}
}

func TestCustomerPortalDirectShipSubmitWritesOneTransactionalAuditPerRequest(t *testing.T) {
	src := string(readCustomerFulfillmentRepoFile(t, "internal/infrastructure/postgres/customerfulfillment/repository.go"))
	start := strings.Index(src, "func (r *Repository) SubmitCustomerDirectShipOrder")
	if start < 0 {
		t.Fatal("SubmitCustomerDirectShipOrder source start not found")
	}
	end := strings.Index(src[start:], "\ntype submittedDirectShipItem struct")
	if end < 0 {
		t.Fatal("SubmitCustomerDirectShipOrder source boundary not found")
	}
	body := src[start : start+end]
	if got := strings.Count(body, "postgresinfra.AuditInsertTx("); got != 1 {
		t.Fatalf("SubmitCustomerDirectShipOrder AuditInsertTx calls in source = %d, want one", got)
	}
	for _, want := range []string{
		`"customer_fulfillment_order", &orderID, "submit"`,
		`"customer_id":`,
		`"import_order_id":`,
		`"order_no":`,
		`"item_count":`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("SubmitCustomerDirectShipOrder transactional audit missing %q", want)
		}
	}
	if strings.Contains(body, "for _, item := range quotedItems {\n\t\tif item.ProductKind") {
		t.Fatal("SubmitCustomerDirectShipOrder still writes per-item audit rows")
	}
	if !strings.Contains(body, "defer func() { _ = tx.Rollback(ctx) }()") {
		t.Fatal("SubmitCustomerDirectShipOrder must retain rollback-on-error around order, import, and audit writes")
	}
	auditAt := strings.Index(body, "postgresinfra.AuditInsertTx(")
	commitAt := strings.Index(body, "tx.Commit(ctx)")
	helperAt := strings.Index(body, "submitCustomerDirectShipOrderTx(ctx, tx")
	if auditAt < 0 || commitAt < 0 || helperAt < 0 || helperAt > commitAt {
		t.Fatal("direct ship audit must be written before the transaction commits")
	}
}

func TestSubmittedDirectShipReceiverCorrectsAddressPhoneNameSnapshot(t *testing.T) {
	name, phone, address, company := submittedDirectShipReceiver(map[string]any{
		"receiver_name":  "云南省昆明市西山区西坝新村30号C区",
		"receiver_phone": "15302787466",
	}, "云南省昆明市西山区西坝新村30号C区 15302787466 刘祎泊")
	if name != "刘祎泊" || phone != "15302787466" || address != "云南省昆明市西山区西坝新村30号C区" || company != "" {
		t.Fatalf("receiver = %q/%q/%q/%q", name, phone, address, company)
	}
}

func TestApplySettlementImportRepositoryWiring(t *testing.T) {
	src := string(readCustomerFulfillmentRepoFile(t, "internal/infrastructure/postgres/customerfulfillment/repository.go"))
	for _, want := range []string{
		"applySettlementImportRow",
		"customer_fee_items",
		"customer_fulfillment_import",
		"mapSettlementFeeType",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("repository.go missing settlement apply marker %q", want)
		}
	}
}

func TestApplySettlementImportCreatesFeeItemsIdempotently(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('誉观山') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'settlement',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert settlement capability: %v", err)
	}
	batch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeSettlementWorkbook,
		SourceFilename: "YGS-DJG-20260304.xlsx",
		SourceSHA256:   strings.Repeat("d", 64),
		CreatedBy:      "Codex",
		Parsed: app.ParsedWorkbook{
			ImportType: app.ImportTypeSettlementWorkbook,
			Rows: []app.ParsedRow{
				{SheetName: "结算单", RowNo: 3, RowType: "fee_item", ExternalKey: "fee_item:roasting:3:烘焙费", Payload: map[string]any{"fee_type": "roasting", "fee_name": "烘焙费", "amount_cents": int64(8000), "date": "2026-03-04"}},
				{SheetName: "结算单", RowNo: 5, RowType: "fee_item", ExternalKey: "fee_item:direct_ship_service:5:代发费", Payload: map[string]any{"fee_type": "direct_ship_service", "fee_name": "代发费", "amount_cents": int64(900), "date": "2026-03-04"}},
				{SheetName: "结算单", RowNo: 6, RowType: "fee_item", ExternalKey: "fee_item:storage:6:生豆仓储费", Payload: map[string]any{"fee_type": "storage", "fee_name": "生豆仓储费", "amount_cents": int64(5000), "date": "2026-03-04"}},
				{SheetName: "结算单", RowNo: 8, RowType: "fee_item", ExternalKey: "fee_item:shipping:8:物流费", Payload: map[string]any{"fee_type": "shipping", "fee_name": "物流费", "amount_cents": int64(2400), "date": "2026-03-04"}},
			},
			Summary: app.ImportSummary{TotalRows: 4, ValidRows: 4, FeeItems: 4},
		},
	})
	if err != nil {
		t.Fatalf("StoreParsedImport: %v", err)
	}
	first, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: batch.ID, Actor: "Codex"})
	if err != nil {
		t.Fatalf("ApplyImport first: %v", err)
	}
	second, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: batch.ID, Actor: "Codex"})
	if err != nil {
		t.Fatalf("ApplyImport second: %v", err)
	}
	if first.AppliedRows != 4 || first.FeeItems != 4 || second.AppliedRows != 0 {
		t.Fatalf("settlement apply first/second = %#v/%#v", first, second)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "customer_fee_items", "customer_id=$1", customerID, 4)

	var totalCents int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(ROUND(SUM(amount) * 100),0)::bigint
		FROM %s.customer_fee_items
		WHERE customer_id=$1
	`, schema), customerID).Scan(&totalCents); err != nil {
		t.Fatalf("sum fees: %v", err)
	}
	if totalCents != 16300 {
		t.Fatalf("total fee cents = %d, want 16300", totalCents)
	}
}

func TestApplySettlementImportReimportSameFeeDoesNotDuplicateFeeItems(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('誉观山') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'settlement',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert settlement capability: %v", err)
	}
	parsed := app.ParsedWorkbook{
		ImportType: app.ImportTypeSettlementWorkbook,
		Rows: []app.ParsedRow{
			{SheetName: "结算单", RowNo: 3, RowType: "fee_item", ExternalKey: "fee_item:roasting:3:烘焙费", Payload: map[string]any{"fee_type": "roasting", "fee_name": "烘焙费", "amount_cents": int64(8000), "date": "2026-03-04"}},
		},
		Summary: app.ImportSummary{TotalRows: 1, ValidRows: 1, FeeItems: 1},
	}
	firstBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeSettlementWorkbook,
		SourceFilename: "YGS-DJG-20260304.xlsx",
		SourceSHA256:   strings.Repeat("8", 64),
		CreatedBy:      "Codex",
		Parsed:         parsed,
	})
	if err != nil {
		t.Fatalf("StoreParsedImport first: %v", err)
	}
	secondBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeSettlementWorkbook,
		SourceFilename: "YGS-DJG-20260304-重传.xlsx",
		SourceSHA256:   strings.Repeat("9", 64),
		CreatedBy:      "Codex",
		Parsed:         parsed,
	})
	if err != nil {
		t.Fatalf("StoreParsedImport second: %v", err)
	}
	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: firstBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport first batch: %v", err)
	}
	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: secondBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport second batch: %v", err)
	}

	assertCustomerFulfillmentCount(t, pool, schema, "customer_fee_items", "customer_id=$1 AND note='烘焙费'", customerID, 1)
	var totalCents int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(ROUND(SUM(amount) * 100),0)::bigint
		FROM %s.customer_fee_items
		WHERE customer_id=$1
	`, schema), customerID).Scan(&totalCents); err != nil {
		t.Fatalf("sum fees: %v", err)
	}
	if totalCents != 8000 {
		t.Fatalf("total fee cents after settlement reimport = %d, want 8000", totalCents)
	}
}

func TestApplySettlementImportReimportCorrectedFeeUpdatesUnsettledFeeItem(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('修正结算客户') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'settlement',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert settlement capability: %v", err)
	}

	parsedWithAmount := func(amountCents int64) app.ParsedWorkbook {
		return app.ParsedWorkbook{
			ImportType: app.ImportTypeSettlementWorkbook,
			Rows: []app.ParsedRow{
				{SheetName: "结算单", RowNo: 3, RowType: "fee_item", ExternalKey: "fee_item:roasting:3:烘焙费", Payload: map[string]any{"fee_type": "roasting", "fee_name": "烘焙费", "amount_cents": amountCents, "date": "2026-03-04"}},
			},
			Summary: app.ImportSummary{TotalRows: 1, ValidRows: 1, FeeItems: 1},
		}
	}

	firstBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeSettlementWorkbook,
		SourceFilename: "settlement-original.xlsx",
		SourceSHA256:   strings.Repeat("a", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedWithAmount(8000),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport first: %v", err)
	}
	secondBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeSettlementWorkbook,
		SourceFilename: "settlement-corrected.xlsx",
		SourceSHA256:   strings.Repeat("b", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedWithAmount(9500),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport second: %v", err)
	}

	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: firstBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport first batch: %v", err)
	}
	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: secondBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport corrected batch: %v", err)
	}

	assertCustomerFulfillmentCount(t, pool, schema, "customer_fee_items", "customer_id=$1 AND note='烘焙费'", customerID, 1)
	var totalCents int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(ROUND(SUM(amount) * 100),0)::bigint
		FROM %s.customer_fee_items
		WHERE customer_id=$1
	`, schema), customerID).Scan(&totalCents); err != nil {
		t.Fatalf("sum corrected fees: %v", err)
	}
	if totalCents != 9500 {
		t.Fatalf("total fee cents after corrected settlement reimport = %d, want 9500", totalCents)
	}
}

func TestApplySettlementImportReimportCorrectedFeeNameUpdatesExistingFeeItem(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('结算费用名称修正客户') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'settlement',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert settlement capability: %v", err)
	}

	parsedFee := func(feeName string, amountCents int64) app.ParsedWorkbook {
		return app.ParsedWorkbook{
			ImportType: app.ImportTypeSettlementWorkbook,
			Rows: []app.ParsedRow{
				{
					SheetName:   "结算单",
					RowNo:       3,
					RowType:     "fee_item",
					ExternalKey: fmt.Sprintf("fee_item:storage:3:%s", feeName),
					Payload: map[string]any{
						"fee_type":     "storage",
						"fee_name":     feeName,
						"amount_cents": amountCents,
						"date":         "2026-03-04",
					},
				},
			},
			Summary: app.ImportSummary{TotalRows: 1, ValidRows: 1, FeeItems: 1},
		}
	}

	firstBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeSettlementWorkbook,
		SourceFilename: "settlement-fee-name-original.xlsx",
		SourceSHA256:   strings.Repeat("3", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedFee("仓储费旧名称", 8000),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport first: %v", err)
	}
	secondBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeSettlementWorkbook,
		SourceFilename: "settlement-fee-name-corrected.xlsx",
		SourceSHA256:   strings.Repeat("4", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedFee("仓储费新名称", 9500),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport second: %v", err)
	}

	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: firstBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport first batch: %v", err)
	}
	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: secondBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport corrected batch: %v", err)
	}

	var feeCount, totalCents int64
	var notes string
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*), COALESCE(ROUND(SUM(amount) * 100),0)::bigint, COALESCE(STRING_AGG(note, ',' ORDER BY id),'')
		FROM %s.customer_fee_items
		WHERE customer_id=$1 AND source_type='customer_fulfillment_import'
	`, schema), customerID).Scan(&feeCount, &totalCents, &notes); err != nil {
		t.Fatalf("sum corrected fee-name rows: %v", err)
	}
	if feeCount != 1 || totalCents != 9500 || notes != "仓储费新名称" {
		t.Fatalf("corrected settlement fee name = count %d total %d notes %q, want one latest fee", feeCount, totalCents, notes)
	}
}

func TestApplySettlementImportReimportCorrectedFeeTypeUpdatesExistingFeeItem(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('结算费用类型修正客户') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'settlement',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert settlement capability: %v", err)
	}

	parsedFee := func(feeType, feeName string, amountCents int64) app.ParsedWorkbook {
		return app.ParsedWorkbook{
			ImportType: app.ImportTypeSettlementWorkbook,
			Rows: []app.ParsedRow{
				{
					SheetName:   "结算单",
					RowNo:       3,
					RowType:     "fee_item",
					ExternalKey: fmt.Sprintf("fee_item:%s:3:%s", feeType, feeName),
					Payload: map[string]any{
						"fee_type":     feeType,
						"fee_name":     feeName,
						"amount_cents": amountCents,
						"date":         "2026-03-04",
					},
				},
			},
			Summary: app.ImportSummary{TotalRows: 1, ValidRows: 1, FeeItems: 1},
		}
	}

	firstBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeSettlementWorkbook,
		SourceFilename: "settlement-fee-type-original.xlsx",
		SourceSHA256:   strings.Repeat("5", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedFee("storage", "仓储费", 8000),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport first: %v", err)
	}
	secondBatch, err := repo.StoreParsedImport(ctx, app.StoreParsedImportCommand{
		CustomerID:     customerID,
		ImportType:     app.ImportTypeSettlementWorkbook,
		SourceFilename: "settlement-fee-type-corrected.xlsx",
		SourceSHA256:   strings.Repeat("6", 64),
		CreatedBy:      "Codex",
		Parsed:         parsedFee("shipping", "物流费", 9500),
	})
	if err != nil {
		t.Fatalf("StoreParsedImport second: %v", err)
	}

	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: firstBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport first batch: %v", err)
	}
	if _, err := repo.ApplyImport(ctx, app.ApplyImportCommand{BatchID: secondBatch.ID, Actor: "Codex"}); err != nil {
		t.Fatalf("ApplyImport corrected batch: %v", err)
	}

	var feeCount, totalCents int64
	var feeTypes, notes string
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*), COALESCE(ROUND(SUM(amount) * 100),0)::bigint,
			COALESCE(STRING_AGG(fee_type, ',' ORDER BY id),''),
			COALESCE(STRING_AGG(note, ',' ORDER BY id),'')
		FROM %s.customer_fee_items
		WHERE customer_id=$1 AND source_type='customer_fulfillment_import'
	`, schema), customerID).Scan(&feeCount, &totalCents, &feeTypes, &notes); err != nil {
		t.Fatalf("sum corrected fee-type rows: %v", err)
	}
	if feeCount != 1 || totalCents != 9500 || feeTypes != "shipping" || notes != "物流费" {
		t.Fatalf("corrected settlement fee type = count %d total %d types %q notes %q, want one latest fee", feeCount, totalCents, feeTypes, notes)
	}
}

func TestCreateSettlementAggregatesUnsettledFees(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('誉观山') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'settlement',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert settlement capability: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_fee_items(customer_id, source_type, source_id, fee_type, amount, occurred_at, status)
		VALUES
			($1,'manual',1,'processing',80,'2026-03-04','unsettled'),
			($1,'manual',2,'shipping',24,'2026-03-05','unsettled'),
			($1,'manual',3,'shipping',99,'2026-04-01','unsettled')
	`, schema), customerID); err != nil {
		t.Fatalf("insert fees: %v", err)
	}
	got, err := repo.CreateSettlement(ctx, app.CreateSettlementCommand{
		CustomerID: customerID,
		PeriodFrom: "2026-03-01",
		PeriodTo:   "2026-03-31",
		CreatedBy:  "Codex",
	})
	if err != nil {
		t.Fatalf("CreateSettlement: %v", err)
	}
	if got.BatchID <= 0 || got.FeeItems != 2 || got.TotalAmountCents != 10400 {
		t.Fatalf("settlement result = %#v, want 2 fee rows and 10400 cents", got)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "customer_settlement_batches", "customer_id=$1 AND settlement_no='CS-"+fmt.Sprint(customerID)+"-20260301-20260331'", customerID, 1)
	assertCustomerFulfillmentCount(t, pool, schema, "customer_fee_items", "customer_id=$1 AND settlement_batch_id="+fmt.Sprint(got.BatchID), customerID, 2)
	assertCustomerFulfillmentCount(t, pool, schema, "customer_fee_items", "customer_id=$1 AND settlement_batch_id=0", customerID, 1)
}

func TestIssueBillingReleasesDraftSourceAndIsIdempotent(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)
	var customerID, feeID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customers(name) VALUES('费用测试客户') RETURNING id`, schema)).Scan(&customerID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.customer_service_capabilities(customer_id,capability_code,enabled) VALUES($1,'settlement',true)`, schema), customerID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customer_fee_items(customer_id,source_type,source_id,fee_type,amount,note,occurred_at,status) VALUES($1,'freight_actual',71,'shipping',12.34,'实际运费','2026-10-22','unsettled') RETURNING id`, schema), customerID).Scan(&feeID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateSettlement(ctx, app.CreateSettlementCommand{CustomerID: customerID, PeriodFrom: "2026-10-01", PeriodTo: "2026-10-31", ChargeTypes: []string{"shipping"}, CreatedBy: "Codex"}); err != nil {
		t.Fatalf("legacy draft: %v", err)
	}
	cmd := app.BillingPreviewCommand{CustomerID: customerID, Sources: []app.BillingSource{{ChargeType: "shipping", SourceType: "customer_fee_item", SourceID: feeID}}}
	preview, err := repo.PreviewBilling(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	if preview.TotalAmountCents != 1234 || preview.FeeItems != 1 {
		t.Fatalf("preview=%+v", preview)
	}
	issue := app.IssueBillingCommand{BillingPreviewCommand: cmd, PreviewVersion: preview.PreviewVersion, IdempotencyKey: "issue-10-22"}
	first, err := repo.IssueBilling(ctx, issue)
	if err != nil {
		t.Fatal(err)
	}
	second, err := repo.IssueBilling(ctx, issue)
	if err != nil {
		t.Fatal(err)
	}
	if first.BatchID == 0 || first.BatchID != second.BatchID || first.Status != "confirmed" || first.TotalAmountCents != 1234 {
		t.Fatalf("first=%+v second=%+v", first, second)
	}
	var settlementID int64
	var feeStatus string
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT settlement_batch_id,status FROM %s.customer_fee_items WHERE id=$1`, schema), feeID).Scan(&settlementID, &feeStatus); err != nil {
		t.Fatal(err)
	}
	if settlementID != first.BatchID || feeStatus != "settled" {
		t.Fatalf("fee assignment=%d/%s", settlementID, feeStatus)
	}
	var auditCount int
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %s.audit_logs WHERE entity_type='customer_fulfillment_settlement' AND entity_id=$1 AND action='issue'`, schema), first.BatchID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 1 {
		t.Fatalf("issue audit rows=%d", auditCount)
	}
	var noticeCount int
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %s.message_business_events WHERE event_type='bill_issued' AND source_key=$1`, schema), fmt.Sprintf("bill_issued:%d", first.BatchID)).Scan(&noticeCount); err != nil || noticeCount != 1 {
		t.Fatalf("bill issue marker rows=%d err=%v", noticeCount, err)
	}
	_, err = repo.IssueBilling(ctx, app.IssueBillingCommand{BillingPreviewCommand: cmd, PreviewVersion: preview.PreviewVersion, IdempotencyKey: "issue-again-with-new-key"})
	if err == nil || !strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("second issue with new key error=%v, want source already issued", err)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "customer_settlement_lines", fmt.Sprintf("customer_id=$1 AND source_id=%d AND reversed_at IS NULL", feeID), customerID, 1)
}

func TestIssueBillingRejectsStalePreviewWithoutChangingFee(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)
	var customerID, feeID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customers(name) VALUES('费用测试客户') RETURNING id`, schema)).Scan(&customerID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.customer_service_capabilities(customer_id,capability_code,enabled) VALUES($1,'settlement',true)`, schema), customerID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customer_fee_items(customer_id,source_type,source_id,fee_type,amount,note,occurred_at,status) VALUES($1,'freight_actual',72,'shipping',12.34,'实际运费','2026-10-22','unsettled') RETURNING id`, schema), customerID).Scan(&feeID); err != nil {
		t.Fatal(err)
	}
	cmd := app.BillingPreviewCommand{CustomerID: customerID, Sources: []app.BillingSource{{ChargeType: "shipping", SourceType: "customer_fee_item", SourceID: feeID}}}
	preview, err := repo.PreviewBilling(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_fee_items SET amount=15.00 WHERE id=$1`, schema), feeID); err != nil {
		t.Fatal(err)
	}
	_, err = repo.IssueBilling(ctx, app.IssueBillingCommand{BillingPreviewCommand: cmd, PreviewVersion: preview.PreviewVersion, IdempotencyKey: "stale-preview"})
	if err == nil || !strings.Contains(err.Error(), "preview changed") {
		t.Fatalf("IssueBilling error=%v want stale preview", err)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "customer_settlement_batches", "customer_id=$1 AND status='confirmed'", customerID, 0)
	assertCustomerFulfillmentCount(t, pool, schema, "customer_fee_items", "id=$1 AND settlement_batch_id=0 AND status='unsettled'", feeID, 1)
}

func TestBillingPDFSettingsWorkWithoutSalesSettingsAndAuditLayoutChanges(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)
	var customerID, billID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customers(name) VALUES('账单盖章测试客户') RETURNING id`, schema)).Scan(&customerID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customer_settlement_batches(customer_id,settlement_no,status,total_amount,created_by) VALUES($1,'BILL-PDF-1','confirmed',12.34,'Codex') RETURNING id`, schema), customerID).Scan(&billID); err != nil {
		t.Fatal(err)
	}

	initial, err := repo.GetBillingPDFSettings(ctx, customerID, billID)
	if err != nil {
		t.Fatalf("load default settings without sales_order_settings: %v", err)
	}
	if initial.SealAssetID != 0 || len(initial.Placements) != 0 {
		t.Fatalf("initial settings=%+v, want empty layout", initial)
	}

	want := app.BillingPDFSettings{
		CustomerID: customerID, SettlementID: billID,
		Placements: []app.BillingPDFPlacement{{PageNumber: 2, X: .62, Y: .71, Width: .18, Height: .12, Kind: "seal", Resizable: true}},
	}
	if _, err := repo.SaveBillingPDFSettings(ctx, want, "Codex"); err != nil {
		t.Fatalf("save PDF settings: %v", err)
	}
	got, err := repo.GetBillingPDFSettings(ctx, customerID, billID)
	if err != nil {
		t.Fatalf("reload PDF settings: %v", err)
	}
	if len(got.Placements) != 1 || got.Placements[0] != want.Placements[0] {
		t.Fatalf("saved placements=%+v, want %+v", got.Placements, want.Placements)
	}
	var auditCount int
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %s.audit_logs WHERE entity_type='customer_fulfillment_settlement' AND entity_id=$1 AND action='pdf_layout'`, schema), billID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 1 {
		t.Fatalf("PDF layout audit rows=%d, want 1", auditCount)
	}
}

func TestReleaseLegacyBillingDraftsPreservesSnapshotsAndSkipsProcessingRuns(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)
	var customerID, draftID, processingDraftID, legacyFeeID, processingFeeID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customers(name) VALUES('旧草稿迁移测试客户') RETURNING id`, schema)).Scan(&customerID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customer_settlement_batches(customer_id,settlement_no,status,total_amount,created_by) VALUES($1,'LEGACY-DRAFT','draft',12.34,'Codex') RETURNING id`, schema), customerID).Scan(&draftID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customer_settlement_batches(customer_id,settlement_no,status,total_amount,created_by,processing_billing_run_id) VALUES($1,'PROCESSING-DRAFT','draft',2.00,'Codex',77) RETURNING id`, schema), customerID).Scan(&processingDraftID); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		batchID int64
		source  int64
		feeID   *int64
	}{{draftID, 101, &legacyFeeID}, {processingDraftID, 102, &processingFeeID}} {
		if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customer_fee_items(customer_id,source_type,source_id,fee_type,amount,note,occurred_at,status,settlement_batch_id) VALUES($1,'freight_actual',$2,'shipping',1.00,'历史快照','2026-10-22','settled',$3) RETURNING id`, schema), customerID, item.source, item.batchID).Scan(item.feeID); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.customer_settlement_lines(customer_id,settlement_batch_id,charge_type,source_type,source_id,source_no,description,occurred_at,receivable_cents,amount_cents,due_cents,settlement_status) VALUES($1,$2,'shipping','customer_fee_item',$3,'SF-TEST','旧费用名称','2026-10-22',100,100,100,'draft')`, schema), customerID, item.batchID, *item.feeID); err != nil {
			t.Fatal(err)
		}
	}

	if err := repo.ReleaseLegacyBillingDrafts(ctx); err != nil {
		t.Fatalf("release old billing drafts: %v", err)
	}
	if err := repo.ReleaseLegacyBillingDrafts(ctx); err != nil {
		t.Fatalf("repeat old billing draft migration: %v", err)
	}
	unbilled, err := repo.ListUnbilledCharges(ctx, app.BillingQuery{CustomerID: customerID, FeeType: "shipping", DateFrom: "2026-10-01", DateTo: "2026-10-31", Page: 1, Limit: 10})
	if err != nil {
		t.Fatalf("list released legacy fee: %v", err)
	}
	if unbilled.Total != 1 || len(unbilled.Rows) != 1 || unbilled.Rows[0].SourceID != legacyFeeID || unbilled.Rows[0].SettlementStatus != "unsettled" {
		t.Fatalf("released legacy fee page=%+v, want only the released fee to return as unbilled", unbilled)
	}
	var legacyBatchStatus, processingBatchStatus, legacyFeeStatus, processingFeeStatus, archivedLineStatus string
	var legacyReleased, processingReleased, archived bool
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT status FROM %s.customer_settlement_batches WHERE id=$1`, schema), draftID).Scan(&legacyBatchStatus); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT status FROM %s.customer_settlement_batches WHERE id=$1`, schema), processingDraftID).Scan(&processingBatchStatus); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT status,settlement_batch_id=0 FROM %s.customer_fee_items WHERE id=$1`, schema), legacyFeeID).Scan(&legacyFeeStatus, &legacyReleased); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT status,settlement_batch_id=$2 FROM %s.customer_fee_items WHERE id=$1`, schema), processingFeeID, processingDraftID).Scan(&processingFeeStatus, &processingReleased); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT settlement_status,reversed_at IS NOT NULL FROM %s.customer_settlement_lines WHERE settlement_batch_id=$1`, schema), draftID).Scan(&archivedLineStatus, &archived); err != nil {
		t.Fatal(err)
	}
	if legacyBatchStatus != "reversed" || processingBatchStatus != "draft" || legacyFeeStatus != "unsettled" || !legacyReleased || processingFeeStatus != "settled" || !processingReleased || archivedLineStatus != "draft_archived" || !archived {
		t.Fatalf("migration states: legacy batch=%s fee=%s released=%t line=%s archived=%t; processing batch=%s fee=%s unchanged=%t", legacyBatchStatus, legacyFeeStatus, legacyReleased, archivedLineStatus, archived, processingBatchStatus, processingFeeStatus, processingReleased)
	}
	var auditCount int
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %s.audit_logs WHERE entity_type='customer_fulfillment_settlement' AND entity_id=$1 AND action='legacy_draft_release'`, schema), draftID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 1 {
		t.Fatalf("migration audit rows=%d, want one idempotent record", auditCount)
	}
}

func TestCreateSettlementSelectedSourcesSnapshotsOnlyUnpaidAndAudits(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)
	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customers(name) VALUES('费用月结客户') RETURNING id`, schema)).Scan(&customerID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.customer_service_capabilities(customer_id,capability_code,enabled) VALUES($1,'settlement',true)`, schema), customerID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`ALTER TABLE %s.orders ADD COLUMN IF NOT EXISTS prepayment_amount NUMERIC NOT NULL DEFAULT 0; ALTER TABLE %s.orders ADD COLUMN IF NOT EXISTS payment_goods_amount NUMERIC NOT NULL DEFAULT 0; ALTER TABLE %s.orders ADD COLUMN IF NOT EXISTS payment_shipping_amount NUMERIC NOT NULL DEFAULT 0`, schema, schema, schema)); err != nil {
		t.Fatal(err)
	}
	var partialID, paidID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT id FROM %s.pay_statuses WHERE name='预付款（付款未完成）' LIMIT 1`, schema)).Scan(&partialID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT id FROM %s.pay_statuses WHERE name='已付款' LIMIT 1`, schema)).Scan(&paidID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.orders(order_no,customer_id,order_date,pay_status_id,grand_total,shipping_amount,prepayment_amount,payment_goods_amount,payment_shipping_amount,is_void)
		VALUES('ORDER-PARTIAL',$1,'2026-03-12',$2,110,10,60,60,0,false),('ORDER-PAID',$1,'2026-03-13',$3,50,5,50,45,5,false)
	`, schema), customerID, partialID, paidID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.orders(order_no,customer_id,order_date,pay_status_id,total_amount,grand_total,shipping_amount,is_void) VALUES('ORDER-LEGACY-TOTAL',$1,'2026-03-13',$2,80,0,0,false)`, schema), customerID, partialID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.orders(order_no,customer_id,order_date,pay_status_id,grand_total,portal_service_code) VALUES('STOCK-DIRECT-SHIP',$1,'2026-03-15',$2,999,'direct_ship')`, schema), customerID, partialID); err != nil {
		t.Fatal(err)
	}
	var stockDropshipID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT id FROM %s.orders WHERE order_no='STOCK-DIRECT-SHIP'`, schema)).Scan(&stockDropshipID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_fee_items(customer_id,source_type,source_id,fee_type,amount,occurred_at,status,note)
		VALUES($1,'freight_actual',301,'shipping',25,'2026-03-14','unsettled','实际运费'),($1,'order',1,'direct_ship_service',20,'2026-03-14','unsettled','代发服务费')
	`, schema), customerID); err != nil {
		t.Fatal(err)
	}
	got, err := repo.CreateSettlement(ctx, app.CreateSettlementCommand{
		CustomerID: customerID, PeriodFrom: "2026-03-01", PeriodTo: "2026-03-31",
		ChargeTypes: []string{"order_goods", "shipping", "direct_ship_service"}, CreatedBy: "Codex",
	})
	if err != nil {
		t.Fatalf("CreateSettlement: %v", err)
	}
	if got.TotalAmountCents != 16500 || got.ReceivedCents != 6000 || got.DueAmountCents != 16500 || got.ReceivableCents != 22500 || got.FeeItems != 4 {
		t.Fatalf("settlement totals = %#v, want unpaid discounted goods, legacy total fallback and confirmed fees (16500 cents), exclude freight estimate and stock dropship goods", got)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "customer_settlement_lines", "settlement_batch_id=$1", got.BatchID, 4)
	assertCustomerFulfillmentCount(t, pool, schema, "customer_settlement_lines", fmt.Sprintf("settlement_batch_id=$1 AND source_type='order' AND source_id=%d AND charge_type='order_goods'", stockDropshipID), got.BatchID, 0)
	var auditCount int
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM %s.audit_logs WHERE entity_type='customer_fulfillment_settlement' AND entity_id=$1 AND action IN ('create','refresh')`, schema), got.BatchID).Scan(&auditCount); err != nil || auditCount != 1 {
		t.Fatalf("settlement audit count=%d err=%v, want one", auditCount, err)
	}
	unbilled, err := repo.ListUnbilledCharges(ctx, app.BillingQuery{CustomerID: customerID, Page: 1, Limit: 25})
	if err != nil || len(unbilled.Rows) != 4 {
		t.Fatalf("unbilled before issue rows=%d err=%v, want 4 sources including the old draft", len(unbilled.Rows), err)
	}
	var orderCharge *app.BillingCharge
	for i := range unbilled.Rows {
		if unbilled.Rows[i].ChargeType == "order_goods" {
			orderCharge = &unbilled.Rows[i]
			break
		}
	}
	if orderCharge == nil {
		t.Fatal("unbilled order-goods source not found")
	}
	issueCommand := app.BillingPreviewCommand{CustomerID: customerID, Sources: []app.BillingSource{{ChargeType: orderCharge.ChargeType, SourceType: orderCharge.SourceType, SourceID: orderCharge.SourceID}}}
	orderPreview, err := repo.PreviewBilling(ctx, issueCommand)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = repo.IssueBilling(ctx, app.IssueBillingCommand{BillingPreviewCommand: issueCommand, PreviewVersion: orderPreview.PreviewVersion, IdempotencyKey: "bill-order-goods-once"}); err != nil {
		t.Fatalf("issue order goods: %v", err)
	}
	unbilled, err = repo.ListUnbilledCharges(ctx, app.BillingQuery{CustomerID: customerID, Page: 1, Limit: 25})
	if err != nil || len(unbilled.Rows) != 3 {
		t.Fatalf("unbilled after order issue rows=%d err=%v, want 3 without duplicate order goods", len(unbilled.Rows), err)
	}
	for _, row := range unbilled.Rows {
		if row.ChargeType == "order_goods" && row.SourceID == orderCharge.SourceID {
			t.Fatalf("issued order goods appeared again as unbilled: %+v", row)
		}
	}
}

func TestCreateSettlementOverlappingScopesDoNotDuplicateSourcesAndRefreshDraft(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)
	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customers(name) VALUES('跨类型月结客户') RETURNING id`, schema)).Scan(&customerID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.customer_service_capabilities(customer_id,capability_code,enabled) VALUES($1,'settlement',true)`, schema), customerID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.orders(order_no,customer_id,order_date,grand_total) VALUES('ORDER-ONCE',$1,'2026-03-12',100)`, schema), customerID); err != nil {
		t.Fatal(err)
	}
	first, err := repo.CreateSettlement(ctx, app.CreateSettlementCommand{CustomerID: customerID, PeriodFrom: "2026-03-01", PeriodTo: "2026-03-31", ChargeTypes: []string{"order_goods"}, CreatedBy: "Codex"})
	if err != nil {
		t.Fatalf("CreateSettlement order goods: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.customer_fee_items(customer_id,source_type,source_id,fee_type,amount,occurred_at,status,note) VALUES($1,'manual',90,'processing',15,'2026-03-20','unsettled','加工费')`, schema), customerID); err != nil {
		t.Fatal(err)
	}
	second, err := repo.CreateSettlement(ctx, app.CreateSettlementCommand{CustomerID: customerID, PeriodFrom: "2026-03-01", PeriodTo: "2026-03-31", ChargeTypes: []string{"order_goods", "processing"}, CreatedBy: "Codex"})
	if err != nil {
		t.Fatalf("CreateSettlement overlapping scope: %v", err)
	}
	if second.BatchID == first.BatchID || second.TotalAmountCents != 1500 || second.FeeItems != 1 {
		t.Fatalf("overlapping scope result = %#v, want only the new 1500-cent processing source", second)
	}
	refreshed, err := repo.CreateSettlement(ctx, app.CreateSettlementCommand{CustomerID: customerID, PeriodFrom: "2026-03-01", PeriodTo: "2026-03-31", ChargeTypes: []string{"processing", "order_goods"}, CreatedBy: "Codex"})
	if err != nil {
		t.Fatalf("CreateSettlement refresh: %v", err)
	}
	if refreshed.BatchID != second.BatchID || refreshed.TotalAmountCents != 1500 || refreshed.FeeItems != 1 {
		t.Fatalf("refreshed scope = %#v, want same draft and one source", refreshed)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "customer_settlement_lines", "customer_id=$1 AND charge_type='order_goods' AND source_type='order' AND source_id=1 AND reversed_at IS NULL", customerID, 1)
	assertCustomerFulfillmentCount(t, pool, schema, "customer_settlement_lines", "customer_id=$1 AND charge_type='processing' AND source_type='customer_fee_item' AND reversed_at IS NULL", customerID, 1)
	assertCustomerFulfillmentCount(t, pool, schema, "audit_logs", "entity_type='customer_fulfillment_settlement' AND entity_id=$1", second.BatchID, 2)
}

func TestCreateSettlementDuplicatePeriodKeepsExistingBatchTotals(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('重复结算客户') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'settlement',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert settlement capability: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_fee_items(customer_id, source_type, source_id, fee_type, amount, occurred_at, status)
		VALUES
			($1,'manual',1,'processing',80,'2026-03-04','unsettled'),
			($1,'manual',2,'shipping',24,'2026-03-05','unsettled')
	`, schema), customerID); err != nil {
		t.Fatalf("insert fees: %v", err)
	}

	first, err := repo.CreateSettlement(ctx, app.CreateSettlementCommand{
		CustomerID: customerID,
		PeriodFrom: "2026-03-01",
		PeriodTo:   "2026-03-31",
		CreatedBy:  "Codex",
	})
	if err != nil {
		t.Fatalf("CreateSettlement first: %v", err)
	}
	second, err := repo.CreateSettlement(ctx, app.CreateSettlementCommand{
		CustomerID: customerID,
		PeriodFrom: "2026-03-01",
		PeriodTo:   "2026-03-31",
		CreatedBy:  "Codex",
	})
	if err != nil {
		t.Fatalf("CreateSettlement duplicate: %v", err)
	}
	if second.BatchID != first.BatchID || second.FeeItems != 2 || second.TotalAmountCents != 10400 {
		t.Fatalf("duplicate settlement result = %#v, want same batch %d with 2 fee rows and 10400 cents", second, first.BatchID)
	}
	var totalCents int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(ROUND(total_amount * 100),0)::bigint FROM %s.customer_settlement_batches WHERE id=$1`, schema), first.BatchID).Scan(&totalCents); err != nil {
		t.Fatalf("query settlement total: %v", err)
	}
	if totalCents != 10400 {
		t.Fatalf("settlement batch total cents = %d, want 10400 after duplicate create", totalCents)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "customer_fee_items", "customer_id=$1 AND settlement_batch_id="+fmt.Sprint(first.BatchID)+" AND status='settled'", customerID, 2)
}

func TestCreateSettlementRejectsEmptyPeriodWithoutWritingBatch(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('空月结客户') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'settlement',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert settlement capability: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_fee_items(customer_id, source_type, source_id, fee_type, amount, occurred_at, status)
		VALUES($1,'manual',9,'shipping',24,'2026-04-05','unsettled')
	`, schema), customerID); err != nil {
		t.Fatalf("insert out-of-period fee: %v", err)
	}

	_, err := repo.CreateSettlement(ctx, app.CreateSettlementCommand{
		CustomerID: customerID,
		PeriodFrom: "2026-03-01",
		PeriodTo:   "2026-03-31",
		CreatedBy:  "Codex",
	})
	if err == nil || !strings.Contains(err.Error(), "no fees for settlement period") {
		t.Fatalf("CreateSettlement empty period err=%v, want no fees for settlement period", err)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "customer_settlement_batches", "customer_id=$1", customerID, 0)
	assertCustomerFulfillmentCount(t, pool, schema, "customer_fee_items", "customer_id=$1 AND settlement_batch_id=0 AND status='unsettled'", customerID, 1)
}

func TestCreateSettlementRejectsNonDraftExistingBatchWithoutChangingFees(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name) VALUES('已结算批次客户') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'settlement',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert settlement capability: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_fee_items(customer_id, source_type, source_id, fee_type, amount, occurred_at, status)
		VALUES
			($1,'manual',1,'processing',80,'2026-03-04','unsettled'),
			($1,'manual',2,'shipping',24,'2026-03-05','unsettled')
	`, schema), customerID); err != nil {
		t.Fatalf("insert initial fees: %v", err)
	}
	first, err := repo.CreateSettlement(ctx, app.CreateSettlementCommand{
		CustomerID: customerID,
		PeriodFrom: "2026-03-01",
		PeriodTo:   "2026-03-31",
		CreatedBy:  "Codex",
	})
	if err != nil {
		t.Fatalf("CreateSettlement first: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`UPDATE %s.customer_settlement_batches SET status='settled' WHERE id=$1`, schema), first.BatchID); err != nil {
		t.Fatalf("mark settlement settled: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_fee_items(customer_id, source_type, source_id, fee_type, amount, occurred_at, status)
		VALUES($1,'manual',3,'shipping',5,'2026-03-06','unsettled')
	`, schema), customerID); err != nil {
		t.Fatalf("insert late fee: %v", err)
	}

	_, err = repo.CreateSettlement(ctx, app.CreateSettlementCommand{
		CustomerID: customerID,
		PeriodFrom: "2026-03-01",
		PeriodTo:   "2026-03-31",
		CreatedBy:  "Codex",
	})
	if err == nil || !strings.Contains(err.Error(), "settlement batch is not draft") {
		t.Fatalf("CreateSettlement non-draft err=%v, want settlement batch is not draft", err)
	}
	var totalCents int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(ROUND(total_amount * 100),0)::bigint FROM %s.customer_settlement_batches WHERE id=$1`, schema), first.BatchID).Scan(&totalCents); err != nil {
		t.Fatalf("query settlement total: %v", err)
	}
	if totalCents != 10400 {
		t.Fatalf("settlement batch total cents = %d, want unchanged 10400", totalCents)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "customer_fee_items", "customer_id=$1 AND settlement_batch_id=0 AND status='unsettled'", customerID, 1)
	assertCustomerFulfillmentCount(t, pool, schema, "customer_fee_items", "customer_id=$1 AND settlement_batch_id="+fmt.Sprint(first.BatchID)+" AND status='settled'", customerID, 2)
}

func TestCreateSettlementRejectsCustomerWithoutSettlementCapability(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name, customer_type) VALUES('零售商城客户','retail') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_fee_items(customer_id, source_type, source_id, fee_type, amount, occurred_at, status)
		VALUES($1,'manual',1,'shipping',24,'2026-03-05','unsettled')
	`, schema), customerID); err != nil {
		t.Fatalf("insert fees: %v", err)
	}

	_, err := repo.CreateSettlement(ctx, app.CreateSettlementCommand{
		CustomerID: customerID,
		PeriodFrom: "2026-03-01",
		PeriodTo:   "2026-03-31",
		CreatedBy:  "Codex",
	})
	if err == nil || !strings.Contains(err.Error(), "customer capability settlement unavailable") {
		t.Fatalf("CreateSettlement err=%v, want settlement capability unavailable", err)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "customer_settlement_batches", "customer_id=$1", customerID, 0)
	assertCustomerFulfillmentCount(t, pool, schema, "customer_fee_items", "customer_id=$1 AND settlement_batch_id=0 AND status='unsettled'", customerID, 1)
}

func TestUpsertCustomerERPBindingDoesNotGrantHiddenTemplateRoles(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID, employeeID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customers(name) VALUES('客户A') RETURNING id`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.company_employees(name, phone, account_type, department_id, active)
		VALUES('客户A账号','13900000001','channel_customer',(SELECT id FROM %[1]s.company_departments WHERE name='销售' LIMIT 1),true)
		RETURNING id
	`, schema)).Scan(&employeeID); err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_portal_profiles(customer_id, capability_template_key)
		VALUES($1,'public_sku_direct_ship')
	`, schema), customerID); err != nil {
		t.Fatalf("insert portal profile: %v", err)
	}
	got, err := repo.UpsertCustomerERPBinding(ctx, app.UpsertCustomerERPBindingCommand{
		CustomerID: customerID,
		EmployeeID: employeeID,
		Role:       "customer",
		Status:     "active",
		Actor:      "Codex",
	})
	if err != nil {
		t.Fatalf("UpsertCustomerERPBinding: %v", err)
	}
	if got.CustomerID != customerID || got.EmployeeID != employeeID || got.EmployeeName != "客户A账号" {
		t.Fatalf("binding=%+v", got)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "employee_roles", "employee_id=$1", employeeID, 0)
}

func TestUpsertCustomerERPBindingRejectsTemplateWithoutERPWorkbench(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID, employeeID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customers(name, customer_type) VALUES('零售商城客户','retail') RETURNING id`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.company_employees(name, phone, account_type, department_id, active)
		VALUES('零售账号','13900000002','channel_customer',(SELECT id FROM %[1]s.company_departments WHERE name='销售' LIMIT 1),true)
		RETURNING id
	`, schema)).Scan(&employeeID); err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_portal_profiles(customer_id, capability_template_key)
		VALUES($1,'retail_mall')
	`, schema), customerID); err != nil {
		t.Fatalf("insert portal profile: %v", err)
	}

	_, err := repo.UpsertCustomerERPBinding(ctx, app.UpsertCustomerERPBindingCommand{
		CustomerID: customerID,
		EmployeeID: employeeID,
		Role:       "customer",
		Status:     "active",
		Actor:      "Codex",
	})
	if err == nil || !strings.Contains(err.Error(), "ERP workbench unavailable for capability template") {
		t.Fatalf("UpsertCustomerERPBinding err=%v, want ERP workbench template rejection", err)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "customer_erp_user_bindings", "customer_id=$1 AND status='active'", customerID, 0)
	assertCustomerFulfillmentCount(t, pool, schema, "employee_roles", "employee_id=$1", employeeID, 0)
}

func TestUpsertCustomerERPBindingRejectsUnknownTemplateKey(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID, employeeID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customers(name, customer_type) VALUES('未知模板客户','wholesale') RETURNING id`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.company_employees(name, phone, account_type, department_id, active)
		VALUES('未知模板账号','13900000004','channel_customer',(SELECT id FROM %[1]s.company_departments WHERE name='销售' LIMIT 1),true)
		RETURNING id
	`, schema)).Scan(&employeeID); err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_portal_profiles(customer_id, capability_template_key)
		VALUES($1,'legacy_unknown_template')
	`, schema), customerID); err != nil {
		t.Fatalf("insert portal profile: %v", err)
	}

	_, err := repo.UpsertCustomerERPBinding(ctx, app.UpsertCustomerERPBindingCommand{
		CustomerID: customerID,
		EmployeeID: employeeID,
		Role:       "customer",
		Status:     "active",
		Actor:      "Codex",
	})
	if err == nil || !strings.Contains(err.Error(), "ERP workbench unavailable for capability template") {
		t.Fatalf("UpsertCustomerERPBinding err=%v, want unknown template rejection", err)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "customer_erp_user_bindings", "customer_id=$1 AND status='active'", customerID, 0)
}

func TestUpsertCustomerERPBindingRejectsDisabledLoginAccount(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID, employeeID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customers(name, customer_type) VALUES('登录停用客户','wholesale') RETURNING id`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.company_employees(name, phone, account_type, department_id, active)
		VALUES('登录停用账号','13900000006','channel_customer',(SELECT id FROM %[1]s.company_departments WHERE name='销售' LIMIT 1),true)
		RETURNING id
	`, schema)).Scan(&employeeID); err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.employee_login_passwords(employee_id, password_hash, login_disabled)
		VALUES($1,'disabled-hash',true)
	`, schema), employeeID); err != nil {
		t.Fatalf("insert disabled login: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.customer_portal_profiles(customer_id, capability_template_key)
		VALUES($1,'processing_fulfillment')
	`, schema), customerID); err != nil {
		t.Fatalf("insert portal profile: %v", err)
	}

	_, err := repo.UpsertCustomerERPBinding(ctx, app.UpsertCustomerERPBindingCommand{
		CustomerID: customerID,
		EmployeeID: employeeID,
		Role:       "customer",
		Status:     "active",
		Actor:      "Codex",
	})
	if err == nil || !strings.Contains(err.Error(), "login-enabled channel customer account required") {
		t.Fatalf("UpsertCustomerERPBinding err=%v, want login-enabled channel account rejection", err)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "customer_erp_user_bindings", "customer_id=$1 AND status='active'", customerID, 0)
}

func TestCreateExternalUserAllowsNonWorkbenchTemplate(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name, customer_type, active)
		VALUES('非工作台模板客户','wholesale',true)
		RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_portal_profiles(customer_id, capability_template_key)
		VALUES($1,'retail_mall')
	`, schema), customerID); err != nil {
		t.Fatalf("insert portal profile: %v", err)
	}

	got, err := repo.CreateExternalUser(ctx, app.CreateExternalUserCommand{
		CustomerID: customerID,
		Name:       "门户账号",
		Phone:      "13900000123",
		Password:   "secret123",
		Actor:      "Codex",
	})
	if err != nil {
		t.Fatalf("CreateExternalUser: %v", err)
	}
	if got.CustomerID != customerID || got.Name != "门户账号" || got.Phone != "13900000123" || !got.LoginEnabled || !got.HasPassword || got.BindingStatus != "active" {
		t.Fatalf("external user = %+v", got)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "customer_erp_user_bindings", "customer_id=$1 AND status='active'", customerID, 1)

	listed, err := repo.ListExternalUsers(ctx, customerID)
	if err != nil {
		t.Fatalf("ListExternalUsers: %v", err)
	}
	if len(listed) != 1 || listed[0].EmployeeID != got.EmployeeID || listed[0].Phone != got.Phone {
		t.Fatalf("external users = %+v, want created user %+v", listed, got)
	}
	reset, err := repo.ResetExternalUserPassword(ctx, app.ResetExternalUserPasswordCommand{
		CustomerID: customerID,
		EmployeeID: got.EmployeeID,
		Password:   "secret456",
		Actor:      "Codex",
	})
	if err != nil {
		t.Fatalf("ResetExternalUserPassword: %v", err)
	}
	if !reset.HasPassword || !reset.LoginEnabled {
		t.Fatalf("reset external user = %+v", reset)
	}
	login, err := postgrescustomerportal.NewRepository(pool, schema).CreatePasswordLoginSession(ctx, customerportalapp.CreatePasswordLoginSessionCommand{
		Login:    got.Phone,
		Password: "secret456",
	})
	if err != nil {
		t.Fatalf("CreatePasswordLoginSession: %v", err)
	}
	if login.CurrentCustomerID != customerID || len(login.Bindings) != 1 || login.Bindings[0].CustomerID != customerID {
		t.Fatalf("password login = %+v, want customer %d", login, customerID)
	}
	if _, err := repo.CustomerPortalContext(ctx, got.EmployeeID); !errors.Is(err, app.ErrCustomerERPBindingNotFound) {
		t.Fatalf("CustomerPortalContext err=%v, want non-workbench binding filtered", err)
	}
}

func TestCreateExternalUserAllowsPortalEnabledCustomerWithoutCapabilityTemplate(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name, customer_type, active)
		VALUES('karen','wholesale',true)
		RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_portal_profiles(customer_id, enabled, capability_template_key)
		VALUES($1,true,'')
	`, schema), customerID); err != nil {
		t.Fatalf("insert portal profile: %v", err)
	}

	got, err := repo.CreateExternalUser(ctx, app.CreateExternalUserCommand{
		CustomerID: customerID,
		Name:       "karen",
		Phone:      "13900000124",
		Password:   "secret123",
		Actor:      "Codex",
	})
	if err != nil {
		t.Fatalf("CreateExternalUser without capability template: %v", err)
	}
	if got.CustomerID != customerID || got.Name != "karen" || got.Phone != "13900000124" || !got.LoginEnabled || !got.HasPassword || got.BindingStatus != "active" {
		t.Fatalf("external user = %+v", got)
	}
	listed, err := repo.ListExternalUsers(ctx, customerID)
	if err != nil {
		t.Fatalf("ListExternalUsers without capability template: %v", err)
	}
	if len(listed) != 1 || listed[0].EmployeeID != got.EmployeeID {
		t.Fatalf("external users without capability template = %+v", listed)
	}
	if _, err := repo.ResetExternalUserPassword(ctx, app.ResetExternalUserPasswordCommand{
		CustomerID: customerID,
		EmployeeID: got.EmployeeID,
		Password:   "secret789",
		Actor:      "Codex",
	}); err != nil {
		t.Fatalf("ResetExternalUserPassword without capability template: %v", err)
	}
	login, err := postgrescustomerportal.NewRepository(pool, schema).CreatePasswordLoginSession(ctx, customerportalapp.CreatePasswordLoginSessionCommand{
		Login:    got.Phone,
		Password: "secret789",
	})
	if err != nil {
		t.Fatalf("CreatePasswordLoginSession without capability template: %v", err)
	}
	if login.CurrentCustomerID != customerID {
		t.Fatalf("password login current customer = %d, want %d", login.CurrentCustomerID, customerID)
	}
	if _, err := repo.CustomerPortalContext(ctx, got.EmployeeID); !errors.Is(err, app.ErrCustomerERPBindingNotFound) {
		t.Fatalf("CustomerPortalContext err=%v, want empty-template binding filtered", err)
	}
}

func TestCustomerPortalContextRejectsLegacyBindingWithoutERPWorkbench(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID, employeeID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customers(name, customer_type) VALUES('零售商城客户','retail') RETURNING id`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.company_employees(name, phone, account_type, department_id, active)
		VALUES('历史零售工作台账号','13900000003','channel_customer',(SELECT id FROM %[1]s.company_departments WHERE name='销售' LIMIT 1),true)
		RETURNING id
	`, schema)).Scan(&employeeID); err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.customer_portal_profiles(customer_id, capability_template_key)
		VALUES($1,'retail_mall')
	`, schema), customerID); err != nil {
		t.Fatalf("insert portal profile: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.customer_erp_user_bindings(customer_id, employee_id, role, status, updated_by)
		VALUES($1,$2,'customer','active','legacy')
	`, schema), customerID, employeeID); err != nil {
		t.Fatalf("insert legacy binding: %v", err)
	}

	_, err := repo.CustomerPortalContext(ctx, employeeID)
	if !errors.Is(err, app.ErrCustomerERPBindingNotFound) {
		t.Fatalf("CustomerPortalContext err=%v, want ErrCustomerERPBindingNotFound for non-workbench template", err)
	}
	_, err = repo.CustomerPortalOverview(ctx, employeeID)
	if !errors.Is(err, app.ErrCustomerERPBindingNotFound) {
		t.Fatalf("CustomerPortalOverview err=%v, want ErrCustomerERPBindingNotFound for non-workbench template", err)
	}
}

func TestCustomerPortalContextRejectsDisabledLoginBinding(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID, employeeID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customers(name, customer_type) VALUES('禁用绑定客户','wholesale') RETURNING id`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.company_employees(name, phone, account_type, department_id, active)
		VALUES('历史禁用工作台账号','13900000007','channel_customer',(SELECT id FROM %[1]s.company_departments WHERE name='销售' LIMIT 1),true)
		RETURNING id
	`, schema)).Scan(&employeeID); err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.employee_login_passwords(employee_id, password_hash, login_disabled)
		VALUES($1,'disabled-hash',true)
	`, schema), employeeID); err != nil {
		t.Fatalf("insert disabled login: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.customer_portal_profiles(customer_id, capability_template_key)
		VALUES($1,'processing_fulfillment')
	`, schema), customerID); err != nil {
		t.Fatalf("insert portal profile: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.customer_erp_user_bindings(customer_id, employee_id, role, status, updated_by)
		VALUES($1,$2,'customer','active','legacy')
	`, schema), customerID, employeeID); err != nil {
		t.Fatalf("insert legacy binding: %v", err)
	}

	_, err := repo.CustomerPortalContext(ctx, employeeID)
	if !errors.Is(err, app.ErrCustomerERPBindingNotFound) {
		t.Fatalf("CustomerPortalContext err=%v, want ErrCustomerERPBindingNotFound for disabled login account", err)
	}
	_, err = repo.CustomerPortalOverview(ctx, employeeID)
	if !errors.Is(err, app.ErrCustomerERPBindingNotFound) {
		t.Fatalf("CustomerPortalOverview err=%v, want ErrCustomerERPBindingNotFound for disabled login account", err)
	}

	bindings, err := repo.ListCustomerERPBindings(ctx, customerID)
	if err != nil {
		t.Fatalf("ListCustomerERPBindings: %v", err)
	}
	for _, binding := range bindings {
		if binding.EmployeeID == employeeID && binding.Status == "active" {
			t.Fatalf("ListCustomerERPBindings returned active disabled binding: %+v", binding)
		}
	}
}

func TestCustomerPortalContextRejectsLegacyBindingWithUnknownTemplateKey(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID, employeeID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customers(name, customer_type) VALUES('未知模板客户','wholesale') RETURNING id`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.company_employees(name, phone, account_type, department_id, active)
		VALUES('历史未知模板账号','13900000005','channel_customer',(SELECT id FROM %[1]s.company_departments WHERE name='销售' LIMIT 1),true)
		RETURNING id
	`, schema)).Scan(&employeeID); err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.customer_portal_profiles(customer_id, capability_template_key)
		VALUES($1,'legacy_unknown_template')
	`, schema), customerID); err != nil {
		t.Fatalf("insert portal profile: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.customer_erp_user_bindings(customer_id, employee_id, role, status, updated_by)
		VALUES($1,$2,'customer','active','legacy')
	`, schema), customerID, employeeID); err != nil {
		t.Fatalf("insert legacy binding: %v", err)
	}

	_, err := repo.CustomerPortalContext(ctx, employeeID)
	if !errors.Is(err, app.ErrCustomerERPBindingNotFound) {
		t.Fatalf("CustomerPortalContext err=%v, want ErrCustomerERPBindingNotFound for unknown template", err)
	}
}

func TestCustomerERPWorkbenchAvailableRejectsTemplateWithoutWorkbench(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customers(name, customer_type) VALUES('零售商城客户','wholesale') RETURNING id`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_portal_profiles(customer_id, capability_template_key)
		VALUES($1,'retail_mall')
	`, schema), customerID); err != nil {
		t.Fatalf("insert portal profile: %v", err)
	}

	available, err := repo.CustomerERPWorkbenchAvailable(ctx, customerID)
	if err != nil {
		t.Fatalf("CustomerERPWorkbenchAvailable err=%v", err)
	}
	if available {
		t.Fatalf("CustomerERPWorkbenchAvailable = true, want false for retail_mall template")
	}
}

func TestCustomerERPWorkbenchAvailableRejectsUnknownTemplateKey(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.customers(name, customer_type) VALUES('未知模板客户','wholesale') RETURNING id`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_portal_profiles(customer_id, capability_template_key)
		VALUES($1,'legacy_unknown_template')
	`, schema), customerID); err != nil {
		t.Fatalf("insert portal profile: %v", err)
	}

	available, err := repo.CustomerERPWorkbenchAvailable(ctx, customerID)
	if err != nil {
		t.Fatalf("CustomerERPWorkbenchAvailable err=%v", err)
	}
	if available {
		t.Fatalf("CustomerERPWorkbenchAvailable = true, want false for unknown template")
	}
}

func TestSubmittedDirectShipERPItemPricingKeepsFreeLineAndOrderDiscount(t *testing.T) {
	items := []submittedDirectShipERPItemSeed{{
		lineNo:         1,
		productID:      91,
		productTitle:   "曜石2.0",
		spec:           "80g",
		quantity:       1,
		unitPrice:      63,
		lineTotal:      0,
		baseLineTotal:  63,
		discountType:   "free",
		discountAmount: 63,
	}}

	totalAmount, discountAmount := submittedDirectShipERPOrderAmounts(items)

	if totalAmount != 63 || discountAmount != 63 {
		t.Fatalf("submitted direct ship ERP amounts total=%v discount=%v, want 63/63", totalAmount, discountAmount)
	}
	if items[0].lineTotal != 0 {
		t.Fatalf("free line total = %v, want 0", items[0].lineTotal)
	}
}

func TestCustomerFulfillmentSubmittedPricingUsesKgDisplayUnitAndTotals(t *testing.T) {
	if got := customerFulfillmentTierQuantityForSpec(2500, 10); got != 25 {
		t.Fatalf("2.5kg x 10 tier quantity = %v, want 25kg", got)
	}
	if got := customerFulfillmentTierQuantityForSpec(1000, 25); got != 25 {
		t.Fatalf("1000g x 25 tier quantity = %v, want 25kg", got)
	}
	if got := customerFulfillmentTierQuantityForSpec(454, 25); got != 25 {
		t.Fatalf("454g x 25 tier quantity = %v, want 25 packages", got)
	}

	pricePerLb := 81.91 * 454.0 / 1000.0
	unitPrice := customerFulfillmentDisplayUnitPriceFromLb(pricePerLb, 1000)
	if unitPrice != 82 {
		t.Fatalf("1000g display unit price = %v, want rounded 82/kg", unitPrice)
	}
	if got := customerFulfillmentLineTotalFromDisplayUnit(unitPrice, 1000, 25); got != 2050 {
		t.Fatalf("1000g x 25 line total = %v, want 2050", got)
	}
	if got := customerFulfillmentLineTotalFromDisplayUnit(unitPrice, 2500, 10); got != 2050 {
		t.Fatalf("2.5kg x 10 line total at 82/kg = %v, want 2050", got)
	}
}

func TestSubmitCustomerDirectShipOrderUsesKgTierPriceAsDisplayUnit(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID, employeeID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name, customer_type) VALUES('岩师傅','wholesale') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.company_employees(name, phone, account_type, department_id, active)
		VALUES('13800138066','13800138066','channel_customer',(SELECT id FROM %[1]s.company_departments WHERE name='销售' LIMIT 1),true)
		RETURNING id
	`, schema)).Scan(&employeeID); err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_erp_user_bindings(customer_id, employee_id, status)
		VALUES($1,$2,'active')
	`, schema), customerID, employeeID); err != nil {
		t.Fatalf("insert binding: %v", err)
	}
	seedCustomerFulfillmentWorkbenchProfile(t, pool, schema, customerID, "public_sku_direct_ship")
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'direct_ship',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert direct ship capability: %v", err)
	}
	var productID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.products(
			name, default_price, active, customer_id, visibility, custom_type, product_kind,
			spec_label, net_content_qty, net_content_unit, unit_rule_override_json
		)
		VALUES(
			'岩师傅兰卡拼配', 180, true, $1, 'customer_only', 'public_sku_alias', 'roasted_bean',
			'1kg', 1000, 'g', '{"default_sales_unit":"kg","inventory_unit":"kg","unit_conversion_json":{"kg":{"kg":1}}}'::jsonb
		)
		RETURNING id
	`, schema), customerID).Scan(&productID); err != nil {
		t.Fatalf("insert product: %v", err)
	}
	content := fmt.Sprintf(`{
		"groups":[{
			"items":[{
				"productId":%d,
				"name":"岩师傅兰卡拼配",
				"commercial_wholesale_tiers":[{
					"label":"25kg+",
					"source_price_record_id":900,
					"spec_g":1000,
					"min_qty":25,
					"final_unit_price":82,
					"price_unit":"kg",
					"display_unit":"kg",
					"inventory_unit":"kg",
					"inventory_conversion_json":{"kg":{"kg":1}}
				}]
			}]
		}]
	}`, productID)
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.bean_list_publications(list_type,version_no,status,owner_type,owner_key,config_json,content_json,changelog,actor)
		VALUES('commercial','V-KG-UNIT','published','customer',$1,'{}'::jsonb,$2::jsonb,'','test')
	`, schema), fmt.Sprint(customerID), content); err != nil {
		t.Fatalf("insert published kg price: %v", err)
	}

	got, err := repo.SubmitCustomerDirectShipOrder(ctx, app.SubmitCustomerDirectShipOrderCommand{
		EmployeeID:      employeeID,
		ReceiverName:    "自红波",
		ReceiverPhone:   "13769940806",
		ReceiverAddress: "普洱市思茅区",
		ShippingAmount:  59,
		Items: []app.SubmitCustomerDirectShipOrderItem{{
			ProductID:     productID,
			ProductName:   "岩师傅兰卡拼配",
			SpecG:         1000,
			QuantityUnits: 25,
			DiscountType:  "",
			DiscountValue: 0,
		}},
	})
	if err != nil {
		t.Fatalf("SubmitCustomerDirectShipOrder: %v", err)
	}

	var unitPrice, lineTotal, totalAmount, shippingAmount, grandTotal float64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT oi.unit_price::float8, oi.line_total::float8, o.total_amount::float8, o.shipping_amount::float8, o.grand_total::float8
		FROM %[1]s.orders o
		JOIN %[1]s.order_items oi ON oi.order_id=o.id
		WHERE o.order_no=$1
	`, schema), got.OrderNo).Scan(&unitPrice, &lineTotal, &totalAmount, &shippingAmount, &grandTotal); err != nil {
		t.Fatalf("load order item: %v", err)
	}
	if unitPrice != 82 || lineTotal != 2050 || totalAmount != 2050 || shippingAmount != 59 || grandTotal != 2109 {
		t.Fatalf("kg order pricing unit/line/total/shipping/grand = %.2f/%.2f/%.2f/%.2f/%.2f, want 82/2050/2050/59/2109", unitPrice, lineTotal, totalAmount, shippingAmount, grandTotal)
	}
}

func TestSubmitCustomerDirectShipOrderUsesPublishedPriceSnapshot(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID, employeeID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name, customer_type) VALUES('岩师傅','wholesale') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.company_employees(name, phone, account_type, department_id, active)
		VALUES('13800138067','13800138067','channel_customer',(SELECT id FROM %[1]s.company_departments WHERE name='销售' LIMIT 1),true)
		RETURNING id
	`, schema)).Scan(&employeeID); err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_erp_user_bindings(customer_id, employee_id, status)
		VALUES($1,$2,'active')
	`, schema), customerID, employeeID); err != nil {
		t.Fatalf("insert binding: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'direct_ship',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert capability: %v", err)
	}
	seedCustomerFulfillmentWorkbenchProfile(t, pool, schema, customerID, "public_sku_direct_ship")

	var productID, publicationID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.products(
			name, default_price, active, customer_id, visibility, custom_type, product_kind,
			spec_label, net_content_qty, net_content_unit, unit_rule_override_json
		)
		VALUES(
			'岩师傅兰卡拼配快照', 180, true, $1, 'customer_only', 'public_sku_alias', 'roasted_bean',
			'1kg', 1000, 'g', '{"default_sales_unit":"kg","inventory_unit":"kg","unit_conversion_json":{"kg":{"kg":1}}}'::jsonb
		)
		RETURNING id
	`, schema), customerID).Scan(&productID); err != nil {
		t.Fatalf("insert product: %v", err)
	}
	content := fmt.Sprintf(`{
		"groups":[{
			"items":[{
				"productId":%d,
				"name":"岩师傅兰卡拼配快照",
				"commercial_wholesale_tiers":[{
					"label":"25kg+",
					"source_price_record_id":901,
					"spec_g":1000,
					"min_qty":25,
					"final_unit_price":82,
					"price_unit":"kg",
					"display_unit":"kg",
					"inventory_unit":"kg",
					"inventory_conversion_json":{"kg":{"kg":1}}
				}]
			}]
		}]
	}`, productID)
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.bean_list_publications(list_type, version_no, status, owner_type, owner_key, config_json, content_json, changelog, actor)
		VALUES('commercial','V-SNAPSHOT','published','customer',$1,'{}'::jsonb,$2::jsonb,'','test')
		RETURNING id
	`, schema), fmt.Sprint(customerID), content).Scan(&publicationID); err != nil {
		t.Fatalf("insert publication: %v", err)
	}

	got, err := repo.SubmitCustomerDirectShipOrder(ctx, app.SubmitCustomerDirectShipOrderCommand{
		EmployeeID:      employeeID,
		ReceiverName:    "自红波",
		ReceiverPhone:   "13769940806",
		ReceiverAddress: "普洱市思茅区",
		ShippingAmount:  59,
		Items: []app.SubmitCustomerDirectShipOrderItem{{
			ProductID:                productID,
			ProductName:              "岩师傅兰卡拼配快照",
			SpecG:                    1000,
			QuantityUnits:            25,
			DiscountType:             "",
			DiscountValue:            0,
			CustomerItemCodeSnapshot: "",
		}},
	})
	if err != nil {
		t.Fatalf("SubmitCustomerDirectShipOrder: %v", err)
	}

	var unitPrice, lineTotal, totalAmount, shippingAmount, grandTotal float64
	var rowPublicationID int64
	var rowVersionNo, priceSourceJSON string
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT oi.unit_price::float8,
		       oi.line_total::float8,
		       o.total_amount::float8,
		       o.shipping_amount::float8,
		       o.grand_total::float8,
		       COALESCE(oi.bean_list_publication_id,0),
		       COALESCE(oi.bean_list_version_no,''),
		       COALESCE(oi.price_source_json,'{}'::jsonb)::text
		FROM %[1]s.orders o
		JOIN %[1]s.order_items oi ON oi.order_id=o.id
		WHERE o.order_no=$1
	`, schema), got.OrderNo).Scan(&unitPrice, &lineTotal, &totalAmount, &shippingAmount, &grandTotal, &rowPublicationID, &rowVersionNo, &priceSourceJSON); err != nil {
		t.Fatalf("load order item: %v", err)
	}
	if unitPrice != 82 || lineTotal != 2050 || totalAmount != 2050 || shippingAmount != 59 || grandTotal != 2109 {
		t.Fatalf("snapshot pricing unit/line/total/shipping/grand = %.2f/%.2f/%.2f/%.2f/%.2f, want 82/2050/2050/59/2109", unitPrice, lineTotal, totalAmount, shippingAmount, grandTotal)
	}
	if rowPublicationID != publicationID || rowVersionNo != "V-SNAPSHOT" {
		t.Fatalf("bean list usage = %d/%q, want %d/V-SNAPSHOT", rowPublicationID, rowVersionNo, publicationID)
	}
	for _, want := range []string{`"published_price_snapshot"`, `"source_price_record_id": 901`, `"inventory_conversion_json"`} {
		if !strings.Contains(priceSourceJSON, want) {
			t.Fatalf("price_source_json=%s missing %s", priceSourceJSON, want)
		}
	}
}

func TestSubmitCustomerDirectShipOrderRejectsLegacyPriceFallbackWithoutSnapshot(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	repo := NewRepository(pool, schema)

	var customerID, employeeID, productID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name, customer_type) VALUES('旧价格客户','wholesale') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.company_employees(name, phone, account_type, department_id, active)
		VALUES('13800138068','13800138068','channel_customer',(SELECT id FROM %[1]s.company_departments WHERE name='销售' LIMIT 1),true)
		RETURNING id
	`, schema)).Scan(&employeeID); err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_erp_user_bindings(customer_id, employee_id, status)
		VALUES($1,$2,'active')
	`, schema), customerID, employeeID); err != nil {
		t.Fatalf("insert binding: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_service_capabilities(customer_id, capability_code, enabled)
		VALUES($1,'direct_ship',true)
	`, schema), customerID); err != nil {
		t.Fatalf("insert capability: %v", err)
	}
	seedCustomerFulfillmentWorkbenchProfile(t, pool, schema, customerID, "public_sku_direct_ship")
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.products(name, default_price, active, customer_id, visibility, custom_type, product_kind)
		VALUES('旧阶梯不可兜底商品', 180, true, $1, 'customer_only', 'public_sku_alias', 'roasted_bean')
		RETURNING id
	`, schema), customerID).Scan(&productID); err != nil {
		t.Fatalf("insert product: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.product_price_tiers(product_id, spec_g, min_qty_units, max_qty_units, price_per_unit, price_per_lb, active)
		VALUES($1,1000,1,999,82,82*454.0/1000.0,true)
	`, schema), productID); err != nil {
		t.Fatalf("insert legacy tier: %v", err)
	}

	_, err := repo.SubmitCustomerDirectShipOrder(ctx, app.SubmitCustomerDirectShipOrderCommand{
		EmployeeID:      employeeID,
		ReceiverName:    "旧价收件人",
		ReceiverPhone:   "13769940806",
		ReceiverAddress: "普洱市思茅区",
		Items: []app.SubmitCustomerDirectShipOrderItem{{
			ProductID:     productID,
			ProductName:   "旧阶梯不可兜底商品",
			SpecG:         1000,
			QuantityUnits: 25,
		}},
	})
	if err == nil || !strings.Contains(err.Error(), "缺少商品价格表价格") {
		t.Fatalf("SubmitCustomerDirectShipOrder err=%v, want missing product price table snapshot", err)
	}
	assertCustomerFulfillmentCount(t, pool, schema, "orders", "customer_id=$1 AND portal_service_code='direct_ship'", customerID, 0)
}

func TestRepairSubmittedDirectShipERPOrderDiscountsKeepsHistoricalPricingForInactiveAlias(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		CREATE VIEW %[1]s.product_bom_spec_authorities AS
			SELECT id AS product_id, false AS configured FROM %[1]s.products;
		CREATE TABLE IF NOT EXISTS %[1]s.customer_product_aliases (
			id BIGSERIAL PRIMARY KEY,
			customer_id BIGINT NOT NULL DEFAULT 0,
			product_id BIGINT NOT NULL DEFAULT 0,
			display_name TEXT NOT NULL DEFAULT '',
			customer_item_code TEXT NOT NULL DEFAULT '',
			brand_name TEXT NOT NULL DEFAULT '',
			display_category_id BIGINT NOT NULL DEFAULT 0,
			sort_order INTEGER NOT NULL DEFAULT 0,
			include_in_price_list BOOLEAN NOT NULL DEFAULT true,
			active BOOLEAN NOT NULL DEFAULT true
		)
	`, schema)); err != nil {
		t.Fatalf("create alias table: %v", err)
	}

	var customerID, productID, aliasID, orderID, importOrderID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name, customer_type) VALUES('历史代发客户','wholesale') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.products(name, default_price, active, visibility, product_kind)
		VALUES('历史代发商品', 0, true, 'public', 'roasted_bean')
		RETURNING id
	`, schema)).Scan(&productID); err != nil {
		t.Fatalf("insert product: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.customer_product_aliases(
			customer_id, product_id, display_name, customer_item_code,
			display_category_id, sort_order, include_in_price_list, active
		)
		VALUES($1,$2,'历史客户商品名','HISTORY-ALIAS',0,1,true,false)
		RETURNING id
	`, schema), customerID, productID).Scan(&aliasID); err != nil {
		t.Fatalf("insert inactive alias: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.orders(order_no, order_date, customer_id, portal_service_code, total_amount, grand_total)
		VALUES('HISTORY-CDS-001','2026-06-05',$1,'direct_ship',58,58)
		RETURNING id
	`, schema), customerID).Scan(&orderID); err != nil {
		t.Fatalf("insert order: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_direct_ship_import_orders(
			batch_id, customer_id, external_order_no, external_seq, order_date,
			receiver_address, status, order_id, payload
		)
		VALUES(0,$1,'HISTORY-CDS-001','1','2026-06-05','历史收件人 13800000000 云南昆明','submitted',$2,$3::jsonb)
		RETURNING id
	`, schema), customerID, orderID, mustPayloadJSON(map[string]any{
		"receiver_name":    "历史收件人",
		"receiver_phone":   "13800000000",
		"receiver_address": "云南昆明",
	})).Scan(&importOrderID); err != nil {
		t.Fatalf("insert import order: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_direct_ship_import_order_items(
			import_order_id, batch_id, customer_id, line_no, product_title, spec, quantity_units, payload
		)
		VALUES($1,0,$2,1,'历史客户商品名','500g',1,$3::jsonb)
	`, schema), importOrderID, customerID, mustPayloadJSON(map[string]any{
		"product_id":                             productID,
		"customer_product_alias_id":              aliasID,
		"customer_product_display_name_snapshot": "历史客户商品名",
		"customer_item_code_snapshot":            "HISTORY-ALIAS",
		"product_code_snapshot":                  fmt.Sprintf("SKU-%d", productID),
		"product_name_snapshot":                  "历史代发商品",
		"product_kind":                           "roasted_bean",
		"unit_price":                             58,
		"line_total_before_discount":             58,
		"line_total":                             58,
		"price_source_snapshot":                  `{"price_source":"historical_snapshot","unit_price":58}`,
	})); err != nil {
		t.Fatalf("insert import item: %v", err)
	}

	if err := repairSubmittedDirectShipERPOrderDiscounts(ctx, pool, schema); err != nil {
		t.Fatalf("repairSubmittedDirectShipERPOrderDiscounts: %v", err)
	}

	var gotProductID, gotAliasID int64
	var itemName string
	var unitPrice, lineTotal float64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(product_id,0), COALESCE(customer_product_alias_id,0), item_name, unit_price::float8, line_total::float8
		FROM %s.order_items
		WHERE order_id=$1
	`, schema), orderID).Scan(&gotProductID, &gotAliasID, &itemName, &unitPrice, &lineTotal); err != nil {
		t.Fatalf("load repaired order item: %v", err)
	}
	if gotProductID != productID || gotAliasID != aliasID || itemName != "历史客户商品名" || unitPrice != 58 || lineTotal != 58 {
		t.Fatalf("repaired historical item product/alias/name/price = %d/%d/%q/%.2f/%.2f, want %d/%d/历史客户商品名/58/58", gotProductID, gotAliasID, itemName, unitPrice, lineTotal, productID, aliasID)
	}
}

func TestRepairSubmittedDirectShipERPOrderDiscountsKeepsCurrentRequestOrderItemIdentity(t *testing.T) {
	ctx := context.Background()
	pool, schema := newCustomerFulfillmentTestDB(t)

	var customerID, productID, orderID, orderItemID, importOrderID, requestID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customers(name, customer_type) VALUES('当前代发客户','wholesale') RETURNING id
	`, schema)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.products(name, default_price, active, visibility, product_kind)
		VALUES('当前代发商品', 36.8, true, 'public', 'roasted_bean') RETURNING id
	`, schema)).Scan(&productID); err != nil {
		t.Fatalf("insert product: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.orders(order_no, order_date, customer_id, portal_service_code, total_amount, grand_total)
		VALUES('CURRENT-CDS-001','2026-09-16',$1,'direct_ship',736,736) RETURNING id
	`, schema), customerID).Scan(&orderID); err != nil {
		t.Fatalf("insert order: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.order_items(order_id,line_no,product_id,item_name,qty,unit,spec,unit_price,line_total)
		VALUES($1,1,$2,'当前代发商品',20,'件','454g/件',36.8,736) RETURNING id
	`, schema), orderID, productID).Scan(&orderItemID); err != nil {
		t.Fatalf("insert order item: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_direct_ship_import_orders(
			batch_id, customer_id, external_order_no, external_seq, order_date,
			receiver_address, status, order_id, payload
		) VALUES(0,$1,'CURRENT-CDS-001','1','2026-09-16','验收地址','submitted',$2,'{}'::jsonb)
		RETURNING id
	`, schema), customerID, orderID).Scan(&importOrderID); err != nil {
		t.Fatalf("insert import order: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_direct_ship_import_order_items(
			import_order_id,batch_id,customer_id,line_no,product_id,product_title,spec,quantity_units,payload
		) VALUES($1,0,$2,1,$3,'当前代发商品','454g/件',20,$4::jsonb)
	`, schema), importOrderID, customerID, productID, mustPayloadJSON(map[string]any{
		"product_id":                 productID,
		"product_name_snapshot":      "当前代发商品",
		"product_kind":               "roasted_bean",
		"sales_unit":                 "件",
		"unit_price":                 36.8,
		"line_total_before_discount": 736,
		"line_total":                 736,
		"price_source_snapshot":      `{"price_source":"current_request","unit_price":36.8}`,
	})); err != nil {
		t.Fatalf("insert import item: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_direct_ship_requests(customer_id,request_no,status)
		VALUES($1,'DSR-CURRENT-001','reserved') RETURNING id
	`, schema), customerID).Scan(&requestID); err != nil {
		t.Fatalf("insert direct ship request: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s.customer_direct_ship_request_orders(request_id,order_id,warehouse_code,order_no,status)
		VALUES($1,$2,'','CURRENT-CDS-001','reserved')
	`, schema), requestID, orderID); err != nil {
		t.Fatalf("insert request order: %v", err)
	}

	if err := repairSubmittedDirectShipERPOrderDiscounts(ctx, pool, schema); err != nil {
		t.Fatalf("repairSubmittedDirectShipERPOrderDiscounts: %v", err)
	}
	var preserved int
	if err := pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*) FROM %s.order_items WHERE id=$1 AND order_id=$2
	`, schema), orderItemID, orderID).Scan(&preserved); err != nil {
		t.Fatalf("count preserved order item: %v", err)
	}
	if preserved != 1 {
		t.Fatalf("current direct-ship order item identity was rebuilt: id=%d order_id=%d", orderItemID, orderID)
	}
}

func TestSubmittedDirectShipDiscountRepairDecisionKeepsCurrentRequestOrders(t *testing.T) {
	if shouldRepairSubmittedDirectShipOrder(true) {
		t.Fatal("current direct-ship request orders must keep their stable order-item identity")
	}
	if !shouldRepairSubmittedDirectShipOrder(false) {
		t.Fatal("historical import-only orders must remain eligible for frozen discount repair")
	}
}

func TestSubmittedDirectShipERPRebuildKeepsHistoricalPricingErrors(t *testing.T) {
	for _, msg := range []string{
		"product unavailable",
		"customer_product_alias invalid",
		"customer product price unpublished",
		"缺少商品价格表价格",
		"product_bom_spec_not_configured",
	} {
		if !submittedDirectShipERPRebuildKeepsHistoricalPricing(errors.New(msg)) {
			t.Fatalf("submittedDirectShipERPRebuildKeepsHistoricalPricing(%q) = false, want true", msg)
		}
	}
	if submittedDirectShipERPRebuildKeepsHistoricalPricing(errors.New("database unavailable")) {
		t.Fatalf("submittedDirectShipERPRebuildKeepsHistoricalPricing(database unavailable) = true, want false")
	}
}

func TestRepairSubmittedDirectShipERPOrderDiscountsSkipsUnconfiguredHistoricalBOMSpecs(t *testing.T) {
	source, err := os.ReadFile("repository.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	start := strings.Index(text, "func repairSubmittedDirectShipERPOrderDiscounts")
	end := strings.Index(text[start:], "func (r *Repository) createSubmittedDirectShipERPOrderTx")
	if start < 0 || end < 0 {
		t.Fatal("repairSubmittedDirectShipERPOrderDiscounts source boundary missing")
	}
	body := text[start : start+end]
	if !strings.Contains(body, "submittedDirectShipERPRebuildKeepsHistoricalPricing(err)") || !strings.Contains(body, "continue") {
		t.Fatal("historical direct-ship discount repair must keep the frozen order when its current BOM specification is unavailable")
	}
}

func TestCustomerFulfillmentPublishedPriceUnitTotals(t *testing.T) {
	if got := customerFulfillmentLineTotalFromPriceUnit(82, 1000, 25, 1000); got != 2050 {
		t.Fatalf("1000g x 25 at 82/kg = %v, want 2050", got)
	}
	if got := customerFulfillmentLineTotalFromPriceUnit(82, 2500, 10, 1000); got != 2050 {
		t.Fatalf("2.5kg x 10 at 82/kg = %v, want 2050", got)
	}
	if got := customerFulfillmentLineTotalFromPriceUnit(48, 454, 10, 454); got != 480 {
		t.Fatalf("454g x 10 at 48/lb = %v, want 480", got)
	}
}

func seedCustomerFulfillmentWorkbenchProfile(t *testing.T, pool *pgxpool.Pool, schema string, customerID int64, templateKey string) {
	t.Helper()
	if templateKey == "test_processing_only" {
		if _, err := pool.Exec(context.Background(), fmt.Sprintf(`
			INSERT INTO %s.customer_capability_templates(
				template_key,label,erp_permissions,erp_view_keys,capabilities_json,active,updated_by
			)
			VALUES(
				'test_processing_only','测试专用仅加工工作台',
				'["customer_processing.read"]'::jsonb,
				'["customerProcessingPortal"]'::jsonb,
				'[{"code":"processing","label":"生产工单","enabled":true,"config":{}}]'::jsonb,
				true,'test'
			)
			ON CONFLICT(template_key) DO NOTHING
		`, schema)); err != nil {
			t.Fatalf("seed processing-only capability template: %v", err)
		}
	}
	if _, err := pool.Exec(context.Background(), fmt.Sprintf(`
		INSERT INTO %s.customer_portal_profiles(customer_id,status,enabled,capability_template_key)
		VALUES($1,'active',true,$2)
		ON CONFLICT(customer_id) DO UPDATE
		SET status='active',enabled=true,capability_template_key=excluded.capability_template_key
	`, schema), customerID, templateKey); err != nil {
		t.Fatalf("seed customer workbench profile: %v", err)
	}
}

func assertCustomerFulfillmentCount(t *testing.T, pool *pgxpool.Pool, schema, table, where string, customerID int64, want int) {
	t.Helper()
	args := []any{}
	if customerID > 0 {
		args = append(args, customerID)
	}
	var got int
	if err := pool.QueryRow(context.Background(), fmt.Sprintf(`SELECT COUNT(*) FROM %s.%s WHERE %s`, schema, table, where), args...).Scan(&got); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	if got != want {
		t.Fatalf("%s count = %d, want %d", table, got, want)
	}
}

func newCustomerFulfillmentTestDB(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("ORDERAPP_TEST_DATABASE_URL"))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("DATABASE_URL"))
	}
	if dsn == "" {
		t.Skip("ORDERAPP_TEST_DATABASE_URL or DATABASE_URL is required for customer fulfillment postgres tests")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	schema := fmt.Sprintf("test_customer_fulfillment_%d", time.Now().UnixNano())
	if _, err := pool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		pool.Close()
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DROP SCHEMA IF EXISTS "+schema+" CASCADE")
		pool.Close()
	})
	if err := postgrescore.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatalf("core.EnsureSchema: %v", err)
	}
	if err := postgrescompany.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatalf("company.EnsureSchema: %v", err)
	}
	if err := postgresauthz.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatalf("authz.EnsureSchema: %v", err)
	}
	if err := postgrescustomerportal.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatalf("customerportal.EnsureSchema: %v", err)
	}
	if err := postgresmaterials.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatalf("materials.EnsureSchema: %v", err)
	}
	if err := postgresbom.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatalf("bom.EnsureSchema: %v", err)
	}
	if err := postgrescatalog.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatalf("catalog.EnsureSchema: %v", err)
	}
	if err := postgrescosting.EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatalf("costing.EnsureSchema: %v", err)
	}
	if err := EnsureSchema(ctx, pool, schema); err != nil {
		t.Fatalf("customerfulfillment.EnsureSchema: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		CREATE TABLE %s.audit_logs (
			id BIGSERIAL PRIMARY KEY,
			ts TIMESTAMPTZ NOT NULL DEFAULT now(),
			actor TEXT NOT NULL,
			entity_type TEXT NOT NULL,
			entity_id BIGINT,
			action TEXT NOT NULL,
			field TEXT,
			old_value TEXT,
			new_value TEXT,
			meta JSONB
		)
	`, schema)); err != nil {
		t.Fatalf("create audit_logs: %v", err)
	}
	return pool, schema
}
