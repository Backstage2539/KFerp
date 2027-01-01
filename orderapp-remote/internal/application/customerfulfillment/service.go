package customerfulfillment

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	salesapp "orderapp/internal/application/sales"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type ImportType string

const (
	ImportTypeProcessingWorkbook ImportType = "processing_workbook"
	ImportTypeDirectShipWorkbook ImportType = "direct_ship_workbook"
	ImportTypeSettlementWorkbook ImportType = "settlement_workbook"
)

var externalUserPhoneRe = regexp.MustCompile(`^1\d{10}$`)

type ParsedWorkbook struct {
	ImportType ImportType    `json:"import_type"`
	Rows       []ParsedRow   `json:"rows"`
	Summary    ImportSummary `json:"summary"`
}

type ParsedRow struct {
	SheetName   string         `json:"sheet_name"`
	RowNo       int            `json:"row_no"`
	RowType     string         `json:"row_type"`
	ExternalKey string         `json:"external_key"`
	Payload     map[string]any `json:"payload"`
	Error       string         `json:"error,omitempty"`
}

type ImportSummary struct {
	TotalRows         int `json:"total_rows"`
	ValidRows         int `json:"valid_rows"`
	InvalidRows       int `json:"invalid_rows"`
	RawBeanReceipts   int `json:"raw_bean_receipts"`
	RawBeanIssues     int `json:"raw_bean_issues"`
	RawBeanBalances   int `json:"raw_bean_balances"`
	CustomerSKUs      int `json:"customer_skus"`
	PackagingBalances int `json:"packaging_balances"`
	ProcessingOrders  int `json:"processing_orders"`
	PackagingJobs     int `json:"packaging_jobs"`
	ConversionJobs    int `json:"conversion_jobs"`
	DirectShipOrders  int `json:"direct_ship_orders"`
	DirectShipItems   int `json:"direct_ship_items"`
	FeeItems          int `json:"fee_items"`
	SettlementBatches int `json:"settlement_batches"`
}

type ParseImportCommand struct {
	CustomerID     int64
	ImportType     ImportType
	SourceFilename string
	Reader         io.Reader
	CreatedBy      string
}

type StoreParsedImportCommand struct {
	CustomerID     int64
	ImportType     ImportType
	SourceFilename string
	SourceSHA256   string
	Parsed         ParsedWorkbook
	CreatedBy      string
}

type ApplyImportCommand struct {
	BatchID int64
	Actor   string
}

type CreateSettlementCommand struct {
	CustomerID  int64
	PeriodFrom  string
	PeriodTo    string
	ChargeTypes []string
	CreatedBy   string
}

type BillingQuery struct {
	IncludeStockSources       bool `json:"-"`
	GroupOrders               bool
	OrderDateSort             string
	GroupProcessing           bool
	ProcessingOnly            bool `json:"-"`
	IncludePurchaseProcessing bool `json:"-"`
	CustomerID                int64
	FeeType                   string
	Status                    string
	DateFrom                  string
	DateTo                    string
	Page                      int
	Limit                     int
}

type BillingSource struct {
	ChargeType string `json:"charge_type"`
	SourceType string `json:"source_type"`
	SourceID   int64  `json:"source_id"`
}

// BillingServiceFee contains only the public pricing basis. A confirmed bill
// keeps the basis used at issue, independent of later customer settings.
type BillingServiceFee struct {
	PricingSource             string `json:"pricing_source,omitempty"`
	DefaultsRevision          int64  `json:"defaults_revision,omitempty"`
	Mode                      string `json:"mode"`
	SettingsRevision          int64  `json:"settings_revision"`
	PackageQty                int64  `json:"package_qty"`
	FixedFeeCents             int64  `json:"fixed_fee_cents"`
	PerPackageFeeCents        int64  `json:"per_package_fee_cents"`
	CalculatedServiceFeeCents int64  `json:"calculated_service_fee_cents"`
	ServiceFeeCents           int64  `json:"service_fee_cents"`
}

type BillingProcessingDetail struct {
	FlowWorkOrderID int64   `json:"flow_work_order_id,omitempty"`
	Manual          bool    `json:"manual,omitempty"`
	CalculatedCents int64   `json:"calculated_cents,omitempty"`
	TemplateID      int64   `json:"template_id,omitempty"`
	VersionID       int64   `json:"template_version_id,omitempty"`
	ProductQuantity float64 `json:"product_quantity,omitempty"`
	ProductUnit     string  `json:"product_unit,omitempty"`
	Updated         bool    `json:"updated,omitempty"`
	RuleID          int64   `json:"rule_id,omitempty"`
	Position        int     `json:"position,omitempty"`
	Basis           string  `json:"basis,omitempty"`
	WorkOrderNo     string  `json:"work_order_no"`
	BatchNo         string  `json:"batch_no,omitempty"`
	ProductName     string  `json:"product_name"`
	VersionNo       int64   `json:"version_no"`
	OperationID     int64   `json:"operation_id,omitempty"`
	OperationName   string  `json:"operation_name,omitempty"`
	BaseQuantity    float64 `json:"base_quantity"`
	BillingUnit     string  `json:"billing_unit"`
	UnitPrice       float64 `json:"unit_price"`
}

// BillingProcessingOutput describes the finished product, independently of
// the measurements used to price each operation.
type BillingProcessingOutput struct {
	FlowWorkOrderID int64    `json:"flow_work_order_id,omitempty"`
	VersionID       int64    `json:"template_version_id,omitempty"`
	VersionNo       int64    `json:"version_no,omitempty"`
	WorkOrderID     int64    `json:"work_order_id"`
	WorkOrderNo     string   `json:"work_order_no"`
	ProductName     string   `json:"product_name"`
	SpecName        string   `json:"spec_name"`
	Quantity        *float64 `json:"quantity,omitempty"`
	Unit            string   `json:"unit,omitempty"`
	OperationName   string   `json:"operation_name,omitempty"`
	BatchNo         string   `json:"batch_no,omitempty"`
	Uncharged       bool     `json:"uncharged,omitempty"`
}

// BillingProcessingSource describes a shipped batch on an internal order row.
// It is never part of a settlement source, preview or customer bill snapshot.
type BillingProcessingSource struct {
	OrderNo     string `json:"-"`
	RequestDate string `json:"request_date,omitempty"`
	RequestNo   string `json:"request_no"`
	BatchNo     string `json:"batch_no,omitempty"`
	BatchCode   string `json:"batch_code,omitempty"`
	TrackingNo  string `json:"tracking_no,omitempty"`
	ProductName string `json:"product_name"`
	Spec        string `json:"spec"`
	Quantity    string `json:"quantity"`
	Unit        string `json:"unit"`
}

type BillingCharge struct {
	DispatchParentNo     string                    `json:"dispatch_parent_no,omitempty"`
	ProcessingSources    []BillingProcessingSource `json:"processing_sources,omitempty"`
	ProcessingOutputs    []BillingProcessingOutput `json:"processing_outputs,omitempty"`
	ProcessingItems      []BillingCharge           `json:"processing_items,omitempty"`
	ProcessingTotalCents int64                     `json:"processing_total_cents,omitempty"`
	OutsideFilter        bool                      `json:"outside_filter,omitempty"`
	Processing           *BillingProcessingDetail  `json:"processing,omitempty"`
	ServiceFee           *BillingServiceFee        `json:"service_fee,omitempty"`
	OrderID              int64                     `json:"order_id,omitempty"`
	DisplayAmountCents   int64                     `json:"display_amount_cents,omitempty"`
	ID                   string                    `json:"id"`
	BillingSource
	Detail             *BillingLineDetail `json:"detail,omitempty"`
	SourceNo           string             `json:"source_no,omitempty"`
	Description        string             `json:"description,omitempty"`
	OccurredAt         string             `json:"occurred_at"`
	ReceivableCents    int64              `json:"receivable_cents"`
	ReceivedCents      int64              `json:"received_cents"`
	DueCents           int64              `json:"due_cents"`
	ConfirmationStatus string             `json:"confirmation_status"`
	SettlementStatus   string             `json:"settlement_status"`
}

type BillingTotals struct {
	TotalUnpaidCents int64 `json:"total_unpaid_cents"`
	UnbilledCents    int64 `json:"unbilled_cents"`
	IssuedCents      int64 `json:"issued_cents"`
}

type BillingBill struct {
	MergedBills              []BillingBill `json:"merged_bills,omitempty"`
	MergeVersion             string        `json:"merge_version,omitempty"`
	MergedIntoID             int64         `json:"merged_into_id,omitempty"`
	MergedIntoNo             string        `json:"merged_into_no,omitempty"`
	PaymentReversalReason    string        `json:"payment_reversal_reason,omitempty"`
	PaymentAdditionalAllowed bool          `json:"payment_additional_allowed"`
	AdjustmentCents          int64         `json:"adjustment_cents"`
	SettlementResult
	CustomerName      string           `json:"customer_name"`
	Status            string           `json:"status"`
	IssuedAt          string           `json:"issued_at"`
	ReceivedCents     int64            `json:"current_received_cents"`
	DueAmountCents    int64            `json:"current_due_amount_cents"`
	PaymentReversible bool             `json:"payment_reversible"`
	PaymentRevision   int64            `json:"payment_revision"`
	Receipts          []BillingReceipt `json:"receipts,omitempty"`
}

type BillingReceipt struct {
	ReceiptNo   string `json:"receipt_no"`
	ReceiptDate string `json:"receipt_date"`
	AmountCents int64  `json:"amount_cents"`
	Reversed    bool   `json:"reversed"`
}

type BillingFeeOption struct {
	Value string `json:"value"`
	Label string `json:"label,omitempty"`
}

type BillingPage struct {
	OrderTotal       int                `json:"order_total"`
	FeeTotal         int                `json:"fee_total"`
	FulfillmentCents int64              `json:"fulfillment_cents"`
	FeeOptions       []BillingFeeOption `json:"fee_options"`
	ProcessingCents  int64              `json:"processing_cents"`
	SelectableTotal  int                `json:"selectable_total"`
	Rows             []BillingCharge    `json:"rows"`
	Total            int                `json:"total"`
	Page             int                `json:"page"`
	Limit            int                `json:"limit"`
}

type IssuedBillSummary struct {
	Count            int   `json:"count"`
	UnpaidCount      int   `json:"unpaid_count"`
	TotalAmountCents int64 `json:"total_amount_cents"`
	ReceivedCents    int64 `json:"received_cents"`
	DueAmountCents   int64 `json:"due_amount_cents"`
	AdjustmentCents  int64 `json:"adjustment_cents"`
}

func SummarizeIssuedBills(rows []BillingBill) IssuedBillSummary {
	var result IssuedBillSummary
	for _, bill := range rows {
		result.Count++
		if bill.DueAmountCents > 0 {
			result.UnpaidCount++
		}
		result.TotalAmountCents += bill.TotalAmountCents
		result.ReceivedCents += bill.ReceivedCents
		result.DueAmountCents += bill.DueAmountCents
		result.AdjustmentCents += bill.AdjustmentCents
	}
	return result
}

type BillingBillsPage struct {
	Summary IssuedBillSummary `json:"summary"`
	Rows    []BillingBill     `json:"rows"`
	Total   int               `json:"total"`
	Page    int               `json:"page"`
	Limit   int               `json:"limit"`
}

type BillingPDFPlacement struct {
	LayoutVersion   int     `json:"layout_version,omitempty"`
	PageNumber      int     `json:"page_number"`
	X               float64 `json:"x"`
	Y               float64 `json:"y"`
	Width           float64 `json:"width"`
	Height          float64 `json:"height"`
	Kind            string  `json:"kind,omitempty"`
	Resizable       bool    `json:"resizable,omitempty"`
	LockAspectRatio bool    `json:"lock_aspect_ratio,omitempty"`
	MinWidth        float64 `json:"min_width,omitempty"`
	MinHeight       float64 `json:"min_height,omitempty"`
}

type BillingPDFSettings struct {
	LayoutVersion int                   `json:"layout_version,omitempty"`
	LayoutNotice  string                `json:"layout_notice,omitempty"`
	CustomerID    int64                 `json:"customer_id"`
	SettlementID  int64                 `json:"settlement_id"`
	SealAssetID   int64                 `json:"seal_asset_id"`
	Placements    []BillingPDFPlacement `json:"placements"`
}

type BillingPreviewCommand struct {
	CustomerID int64           `json:"customer_id"`
	Sources    []BillingSource `json:"sources"`
	Actor      string          `json:"-"`
}

type BillingPreview struct {
	PreviewVersion   string                  `json:"preview_version"`
	CustomerID       int64                   `json:"customer_id"`
	CustomerName     string                  `json:"customer_name"`
	PeriodFrom       string                  `json:"period_from"`
	PeriodTo         string                  `json:"period_to"`
	FeeItems         int                     `json:"fee_items"`
	TotalAmountCents int64                   `json:"total_amount_cents"`
	Lines            []SettlementLineSummary `json:"lines"`
}

type IssueBillingCommand struct {
	BillingPreviewCommand
	PreviewVersion string `json:"preview_version"`
	IdempotencyKey string `json:"idempotency_key"`
}

type BillingRepository interface {
	BillingSummary(context.Context, int64) (BillingTotals, error)
	ListUnbilledCharges(context.Context, BillingQuery) (BillingPage, error)
	ListIssuedBills(context.Context, BillingQuery) (BillingBillsPage, error)
	GetIssuedBill(context.Context, int64, int64) (BillingBill, error)
	PreviewBilling(context.Context, BillingPreviewCommand) (BillingPreview, error)
	IssueBilling(context.Context, IssueBillingCommand) (BillingBill, error)
	GetBillingPDFSettings(context.Context, int64, int64) (BillingPDFSettings, error)
	SaveBillingPDFSettings(context.Context, BillingPDFSettings, string) (BillingPDFSettings, error)
}

var customerSettlementChargeTypes = map[string]struct{}{
	"order_goods": {}, "shipping": {}, "direct_ship_service": {}, "product": {},
	"roasting": {}, "labor": {}, "material": {}, "processing": {}, "packaging": {}, "storage": {}, "adjustment": {},
}

func NormalizeSettlementChargeTypes(values []string) ([]string, error) {
	if values == nil { // Old callers retain the original all-unsettled-fees behavior.
		return nil, nil
	}
	if len(values) == 0 {
		return nil, fmt.Errorf("at least one charge type is required")
	}
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if _, ok := customerSettlementChargeTypes[value]; !ok {
			return nil, fmt.Errorf("invalid settlement charge type: %s", value)
		}
		if !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out, nil
}

var (
	ErrCustomerERPBindingNotFound = errors.New("customer erp binding not found")
	ErrCustomerPortalNotEnabled   = errors.New("customer portal not enabled")
)

type CustomerERPContext struct {
	EmployeeID    int64  `json:"employee_id"`
	CustomerID    int64  `json:"customer_id"`
	CustomerName  string `json:"customer_name"`
	BindingRole   string `json:"binding_role"`
	BindingStatus string `json:"binding_status"`
}

type CustomerPortalOverview struct {
	CustomerID       int64                    `json:"customer_id"`
	CustomerName     string                   `json:"customer_name"`
	Capabilities     []string                 `json:"capabilities,omitempty"`
	CustodyBalances  []CustodyBalance         `json:"custody_balances,omitempty"`
	FinishedGoods    []FinishedGoodsBalance   `json:"finished_goods,omitempty"`
	ProcessingOrders []ProcessingOrderSummary `json:"processing_orders,omitempty"`
	DirectShipOrders []DirectShipOrderSummary `json:"direct_ship_orders,omitempty"`
	Fees             []FeeItemSummary         `json:"fees,omitempty"`
	Settlements      []SettlementSummary      `json:"settlements,omitempty"`
	PriceLists       []CustomerPriceList      `json:"price_lists,omitempty"`
}

// CustomerPriceList is the customer-scoped, published factory supply price
// list exposed in the fulfillment workbench. Content is retained as JSON so
// the workbench can preview the exact frozen publication without re-resolving
// another version.
type CustomerPriceList struct {
	ID          int64           `json:"id"`
	ListType    string          `json:"list_type"`
	VersionNo   string          `json:"version_no"`
	Status      string          `json:"status"`
	PublishedAt string          `json:"published_at,omitempty"`
	ProductType string          `json:"product_type,omitempty"`
	Changelog   string          `json:"changelog,omitempty"`
	Content     json.RawMessage `json:"content,omitempty"`
}

type SubmitCustomerProcessingWorkOrderCommand struct {
	EmployeeID         int64
	CustomerID         int64
	ProductID          int64
	ProductName        string
	RawBeanItemID      int64
	RawBeanName        string
	InputQuantityG     int64
	PlannedOutputUnits int64
	ExpectedDate       string
	Note               string
}

type SubmitCustomerDirectShipOrderCommand struct {
	FreightProtocol       string
	FreightQuoteToken     string
	ShippingProvince      string
	ShippingCity          string
	ShippingDistrict      string
	DeliveryMode          string
	DeliveryWarehouseCode string
	FulfillmentMode       string
	EmployeeID            int64
	CustomerID            int64
	OrderDate             string
	ReceiverName          string
	ReceiverPhone         string
	ReceiverAddress       string
	ReceiverCompany       string
	ShippingAmount        float64
	ProductID             int64
	ProductName           string
	Spec                  string
	QuantityUnits         int64
	Items                 []SubmitCustomerDirectShipOrderItem
	Note                  string
	Actor                 string
	CustomerRequestID     string
	CustomerRequestHash   string
	SelectedPriceTableIDs []int64
	PortalServiceCode     string
}

type SubmitCustomerDirectShipOrderItem struct {
	PurchaseProcessing                 *salesapp.PurchaseProcessingSelection `json:"purchase_processing,omitempty"`
	BeanListPublicationID              int64                                 `json:"-"`
	ProductID                          int64                                 `json:"product_id"`
	BomSpecID                          int64                                 `json:"bom_spec_id,omitempty"`
	BomVariantID                       int64                                 `json:"bom_variant_id,omitempty"`
	BomSpecKey                         string                                `json:"bom_spec_key,omitempty"`
	BomSpecName                        string                                `json:"bom_spec_name,omitempty"`
	InventoryUnit                      string                                `json:"inventory_unit,omitempty"`
	CustomerProductAliasID             int64                                 `json:"customer_product_alias_id,omitempty"`
	CustomerProductReferenceID         int64                                 `json:"customer_product_reference_id,omitempty"`
	CustomerProductDisplayNameSnapshot string                                `json:"customer_product_display_name_snapshot,omitempty"`
	CustomerItemCodeSnapshot           string                                `json:"customer_item_code_snapshot,omitempty"`
	ProductCodeSnapshot                string                                `json:"product_code_snapshot,omitempty"`
	ProductNameSnapshot                string                                `json:"product_name_snapshot,omitempty"`
	ProductName                        string                                `json:"product_name,omitempty"`
	Spec                               string                                `json:"spec,omitempty"`
	SpecG                              int64                                 `json:"spec_g,omitempty"`
	SalesUnit                          string                                `json:"sales_unit,omitempty"`
	QuantityUnits                      int64                                 `json:"quantity_units"`
	DiscountType                       string                                `json:"discount_type,omitempty"`
	DiscountValue                      float64                               `json:"discount_value,omitempty"`
	Note                               string                                `json:"note,omitempty"`
}

type AdjustCustodyInventoryCommand struct {
	CustomerID         int64
	ItemType           string
	ItemName           string
	Spec               string
	QuantityGDelta     int64
	QuantityUnitsDelta int64
	Note               string
	Actor              string
}

type UpsertCustomerERPBindingCommand struct {
	CustomerID int64
	EmployeeID int64
	Role       string
	Status     string
	Actor      string
}

type CustomerERPBinding struct {
	CustomerID   int64  `json:"customer_id"`
	EmployeeID   int64  `json:"employee_id"`
	EmployeeName string `json:"employee_name"`
	Role         string `json:"role"`
	Status       string `json:"status"`
	UpdatedBy    string `json:"updated_by,omitempty"`
	UpdatedAt    string `json:"updated_at,omitempty"`
}

type CreateExternalUserCommand struct {
	CustomerID int64
	Name       string
	Phone      string
	Password   string
	Actor      string
}

type ResetExternalUserPasswordCommand struct {
	CustomerID int64
	EmployeeID int64
	Password   string
	Actor      string
}

type SetExternalUserLoginEnabledCommand struct {
	CustomerID   int64
	EmployeeID   int64
	LoginEnabled bool
	Actor        string
}

type CustomerExternalUser struct {
	CustomerID    int64  `json:"customer_id"`
	EmployeeID    int64  `json:"employee_id"`
	Name          string `json:"name"`
	Phone         string `json:"phone"`
	LoginEnabled  bool   `json:"login_enabled"`
	HasPassword   bool   `json:"has_password"`
	BindingStatus string `json:"binding_status"`
	UpdatedAt     string `json:"updated_at,omitempty"`
}

type CustomerFulfillmentOptions struct {
	CustomerSKUs []CustomerSKUOption `json:"customer_skus,omitempty"`
	CustodyItems []CustodyItemOption `json:"custody_items,omitempty"`
	Employees    []EmployeeOption    `json:"employees,omitempty"`
	Recipients   []RecipientOption   `json:"recipients,omitempty"`
}

type CustomerSKUOption struct {
	ProductID                  int64                  `json:"product_id"`
	BomSpecID                  int64                  `json:"bom_spec_id,omitempty"`
	BomVariantID               int64                  `json:"bom_variant_id,omitempty"`
	BomSpecKey                 string                 `json:"bom_spec_key,omitempty"`
	BomSpecName                string                 `json:"bom_spec_name,omitempty"`
	InventoryUnit              string                 `json:"inventory_unit,omitempty"`
	MigrationState             string                 `json:"migration_state,omitempty"`
	CustomerProductAliasID     int64                  `json:"customer_product_alias_id,omitempty"`
	CustomerProductReferenceID int64                  `json:"customer_product_reference_id,omitempty"`
	CustomerProductDisplayName string                 `json:"customer_product_display_name,omitempty"`
	CustomerItemCode           string                 `json:"customer_item_code,omitempty"`
	BrandName                  string                 `json:"brand_name,omitempty"`
	ProductCode                string                 `json:"product_code,omitempty"`
	ProductRecordName          string                 `json:"product_record_name,omitempty"`
	BaseProductID              int64                  `json:"base_product_id,omitempty"`
	SKUCode                    string                 `json:"sku_code,omitempty"`
	ProductName                string                 `json:"product_name"`
	ProductKind                string                 `json:"product_kind,omitempty"`
	SalesUnits                 []string               `json:"sales_units,omitempty"`
	Spec                       string                 `json:"spec,omitempty"`
	RoastDegree                string                 `json:"roast_degree,omitempty"`
	DripBagGrams               float64                `json:"drip_bag_grams,omitempty"`
	DripBoxBagCount            int                    `json:"drip_box_bag_count,omitempty"`
	DefaultPrice               float64                `json:"default_price,omitempty"`
	Tiers                      []CustomerSKUPriceTier `json:"tiers,omitempty"`
	Source                     string                 `json:"source,omitempty"`
}

type CustomerSKUPriceTier struct {
	ID           int64    `json:"id"`
	BomSpecID    int64    `json:"bom_spec_id,omitempty"`
	BomVariantID int64    `json:"bom_variant_id,omitempty"`
	ProductKind  string   `json:"product_kind,omitempty"`
	SalesUnit    string   `json:"sales_unit,omitempty"`
	SpecG        int64    `json:"spec_g,omitempty"`
	Min          float64  `json:"min"`
	Max          *float64 `json:"max,omitempty"`
	UnitPrice    float64  `json:"unit_price"`
	UnitBagCount float64  `json:"unit_bag_count,omitempty"`
	PriceSource  string   `json:"price_source,omitempty"`
}

type CustodyItemOption struct {
	ItemID        int64  `json:"item_id"`
	ItemType      string `json:"item_type"`
	ItemName      string `json:"item_name"`
	Spec          string `json:"spec,omitempty"`
	QuantityG     int64  `json:"quantity_g"`
	QuantityUnits int64  `json:"quantity_units"`
}

type EmployeeOption struct {
	ID         int64  `json:"employee_id"`
	Name       string `json:"name"`
	Phone      string `json:"phone,omitempty"`
	Department string `json:"department,omitempty"`
	Active     bool   `json:"active"`
}

type RecipientOption struct {
	ReceiverName    string `json:"receiver_name,omitempty"`
	ReceiverPhone   string `json:"receiver_phone,omitempty"`
	ReceiverCompany string `json:"receiver_company,omitempty"`
	ReceiverAddress string `json:"receiver_address"`
	LastOrderNo     string `json:"last_order_no,omitempty"`
	LastUsedAt      string `json:"last_used_at,omitempty"`
}

type OverviewQuery struct {
	CustomerID int64
}

type ListImportsQuery struct {
	CustomerID int64
	Limit      int
	Offset     int
}

type ListImportRowsQuery struct {
	BatchID int64
	Status  string
	Limit   int
	Offset  int
}

type ImportPreviewQuery struct {
	BatchID int64
}

type ImportBatch struct {
	ID             int64         `json:"id"`
	CustomerID     int64         `json:"customer_id"`
	ImportType     ImportType    `json:"import_type"`
	SourceFilename string        `json:"source_filename"`
	SourceSHA256   string        `json:"source_sha256"`
	Status         string        `json:"status"`
	Summary        ImportSummary `json:"summary"`
	CreatedBy      string        `json:"created_by"`
	CreatedAt      string        `json:"created_at"`
	AppliedAt      string        `json:"applied_at,omitempty"`
}

type ImportRow struct {
	ID          int64  `json:"id"`
	BatchID     int64  `json:"batch_id"`
	SheetName   string `json:"sheet_name"`
	RowNo       int    `json:"row_no"`
	RowType     string `json:"row_type"`
	ExternalKey string `json:"external_key,omitempty"`
	Status      string `json:"status"`
	Error       string `json:"error,omitempty"`
}

type ImportPreviewEffect struct {
	Label string `json:"label"`
	Value int    `json:"value"`
}

type ImportPreview struct {
	Batch   ImportBatch           `json:"batch"`
	Effects []ImportPreviewEffect `json:"effects"`
	Warning string                `json:"warning"`
}

type ApplyResult struct {
	BatchID          int64 `json:"batch_id"`
	AppliedRows      int   `json:"applied_rows"`
	SkippedRows      int   `json:"skipped_rows"`
	ProcessingOrders int   `json:"processing_orders"`
	DirectShipOrders int   `json:"direct_ship_orders"`
	FeeItems         int   `json:"fee_items"`
}

type SettlementResult struct {
	BatchID          int64                   `json:"batch_id"`
	CustomerID       int64                   `json:"customer_id"`
	SettlementNo     string                  `json:"settlement_no,omitempty"`
	PeriodFrom       string                  `json:"period_from"`
	PeriodTo         string                  `json:"period_to"`
	ChargeTypes      []string                `json:"charge_types,omitempty"`
	FeeItems         int                     `json:"fee_items"`
	ReceivableCents  int64                   `json:"receivable_cents"`
	TotalAmountCents int64                   `json:"total_amount_cents"`
	ReceivedCents    int64                   `json:"received_cents"`
	DueAmountCents   int64                   `json:"due_amount_cents"`
	Lines            []SettlementLineSummary `json:"lines,omitempty"`
	ChargeTotals     SettlementChargeTotals  `json:"charge_totals"`
}

type SettlementLineSummary struct {
	SourceSettlementNo  string             `json:"source_settlement_no,omitempty"`
	CashReceivedCents   int64              `json:"cash_received_cents,omitempty"`
	SettledOutCents     int64              `json:"settled_out_cents,omitempty"`
	AdjustmentCents     int64              `json:"adjustment_cents,omitempty"`
	Detail              *BillingLineDetail `json:"detail,omitempty"`
	ID                  int64              `json:"id,omitempty"`
	ChargeType          string             `json:"charge_type"`
	SourceType          string             `json:"source_type"`
	SourceID            int64              `json:"source_id"`
	SourceNo            string             `json:"source_no,omitempty"`
	Description         string             `json:"description,omitempty"`
	OccurredAt          string             `json:"occurred_at"`
	ReceivableCents     int64              `json:"receivable_cents"`
	AmountCents         int64              `json:"amount_cents"`
	ReceivedCents       int64              `json:"received_cents"`
	IssuedReceivedCents int64              `json:"issued_received_cents,omitempty"`
	DueCents            int64              `json:"due_cents"`
	ConfirmationStatus  string             `json:"confirmation_status"`
	SettlementStatus    string             `json:"settlement_status"`
}

type SettlementChargeTotals struct {
	OrderGoodsReceivableCents      int64 `json:"order_goods_receivable_cents"`
	OrderGoodsReceivedCents        int64 `json:"order_goods_received_cents"`
	OrderGoodsDueCents             int64 `json:"order_goods_due_cents"`
	ShippingReceivableCents        int64 `json:"shipping_receivable_cents"`
	ShippingReceivedCents          int64 `json:"shipping_received_cents"`
	ShippingDueCents               int64 `json:"shipping_due_cents"`
	DirectShipServiceCents         int64 `json:"direct_ship_service_cents"`
	DirectShipServiceReceivedCents int64 `json:"direct_ship_service_received_cents"`
	DirectShipServiceDueCents      int64 `json:"direct_ship_service_due_cents"`
}

type FulfillmentOperations struct {
	PendingShipment          int   `json:"pending_shipment"`
	StockWaiting             int   `json:"stock_waiting"`
	MissingRecipient         int   `json:"missing_recipient"`
	PendingPayment           int   `json:"pending_payment"`
	PendingConfirmation      int   `json:"pending_confirmation"`
	PendingOrderCents        int64 `json:"pending_order_cents"`
	UnsettledFeeCents        int64 `json:"unsettled_fee_cents"`
	UnsettledFeeCount        int   `json:"unsettled_fee_count"`
	DraftSettlementCents     int64 `json:"draft_settlement_cents"`
	ConfirmedSettlementCents int64 `json:"confirmed_settlement_cents"`
	PaidSettlementCents      int64 `json:"paid_settlement_cents"`
}

var ErrPurchaseProcessingFeesDisabled = errors.New("客户未开通费用查看")

type Overview struct {
	PendingInbound        []CustomerPendingInbound `json:"pending_inbound"`
	HasPurchaseProcessing bool                     `json:"has_purchase_processing,omitempty"`
	HasProcessingHistory  bool                     `json:"has_processing_history"`
	Operations            FulfillmentOperations    `json:"operations"`
	Assets                []CustomerAssetInventory `json:"assets"`

	CustomerID       int64                    `json:"customer_id"`
	CustomerName     string                   `json:"customer_name"`
	Capabilities     []string                 `json:"capabilities,omitempty"`
	Imports          []ImportBatch            `json:"imports,omitempty"`
	CustodyBalances  []CustodyBalance         `json:"custody_balances,omitempty"`
	FinishedGoods    []FinishedGoodsBalance   `json:"finished_goods,omitempty"`
	ProcessingOrders []ProcessingOrderSummary `json:"processing_orders,omitempty"`
	DirectShipOrders []DirectShipOrderSummary `json:"direct_ship_orders,omitempty"`
	Fees             []FeeItemSummary         `json:"fees,omitempty"`
	Settlements      []SettlementSummary      `json:"settlements,omitempty"`
	OrderCharges     []SettlementLineSummary  `json:"order_charges,omitempty"`
	ChargeTotals     SettlementChargeTotals   `json:"charge_totals"`
	PriceLists       []CustomerPriceList      `json:"price_lists,omitempty"`
}

type CustodyBalance struct {
	ItemType      string `json:"item_type"`
	ItemName      string `json:"item_name"`
	Spec          string `json:"spec,omitempty"`
	QuantityG     int64  `json:"quantity_g"`
	QuantityUnits int64  `json:"quantity_units"`
}

type FinishedGoodsBalance struct {
	ProductID     int64  `json:"product_id"`
	ProductName   string `json:"product_name"`
	SpecG         int64  `json:"spec_g"`
	Warehouse     string `json:"warehouse"`
	QuantityG     int64  `json:"quantity_g"`
	QuantityUnits int64  `json:"quantity_units"`
	Status        string `json:"status"`
}

type ProcessingOrderSummary struct {
	WorkOrderNo string `json:"work_order_no"`
	ProductName string `json:"product_name"`
	Status      string `json:"status"`
	QuantityG   int64  `json:"quantity_g"`
	Units       int64  `json:"units"`
}

type DirectShipOrderSummary struct {
	OrderID         int64  `json:"order_id,omitempty"`
	OrderNo         string `json:"order_no"`
	OrderDate       string `json:"order_date"`
	ReceiverAddress string `json:"receiver_address"`
	Status          string `json:"status"`
	ItemCount       int    `json:"item_count"`
}

type FeeItemSummary struct {
	ID                int64  `json:"id"`
	SourceID          int64  `json:"source_id"`
	Status            string `json:"status"`
	SettlementBatchID int64  `json:"settlement_batch_id"`
	OccurredAt        string `json:"occurred_at"`

	FeeType            string `json:"fee_type"`
	FeeName            string `json:"fee_name"`
	AmountCents        int64  `json:"amount_cents"`
	Source             string `json:"source,omitempty"`
	ConfirmationStatus string `json:"confirmation_status"`
	SettlementStatus   string `json:"settlement_status"`
	ReceivedCents      int64  `json:"received_cents"`
	DueCents           int64  `json:"due_cents"`
}

type SettlementSummary struct {
	BatchID          int64                   `json:"batch_id"`
	PeriodFrom       string                  `json:"period_from"`
	PeriodTo         string                  `json:"period_to"`
	Status           string                  `json:"status"`
	TotalAmountCents int64                   `json:"total_amount_cents"`
	ReceivedCents    int64                   `json:"received_cents"`
	DueAmountCents   int64                   `json:"due_amount_cents"`
	ChargeTypes      []string                `json:"charge_types,omitempty"`
	Lines            []SettlementLineSummary `json:"lines,omitempty"`
}

type Repository interface {
	StoreParsedImport(context.Context, StoreParsedImportCommand) (ImportBatch, error)
	ImportBatch(context.Context, int64) (ImportBatch, error)
	ListImportRows(context.Context, ListImportRowsQuery) ([]ImportRow, error)
	ApplyImport(context.Context, ApplyImportCommand) (ApplyResult, error)
	CustomerPortalContext(context.Context, int64) (CustomerERPContext, error)
	InternalCustomerPortalOverview(context.Context, int64) (CustomerPortalOverview, error)
	InternalCustomerPortalOptions(context.Context, int64) (CustomerFulfillmentOptions, error)
	CustomerPortalOverview(context.Context, int64) (CustomerPortalOverview, error)
	SubmitCustomerProcessingWorkOrder(context.Context, SubmitCustomerProcessingWorkOrderCommand) (ProcessingOrderSummary, error)
	SubmitCustomerDirectShipOrder(context.Context, SubmitCustomerDirectShipOrderCommand) (DirectShipOrderSummary, error)
	AdjustCustodyInventory(context.Context, AdjustCustodyInventoryCommand) (CustodyBalance, error)
	UpsertCustomerERPBinding(context.Context, UpsertCustomerERPBindingCommand) (CustomerERPBinding, error)
	ListCustomerERPBindings(context.Context, int64) ([]CustomerERPBinding, error)
	CustomerERPWorkbenchAvailable(context.Context, int64) (bool, error)
	CreateExternalUser(context.Context, CreateExternalUserCommand) (CustomerExternalUser, error)
	ListExternalUsers(context.Context, int64) ([]CustomerExternalUser, error)
	ResetExternalUserPassword(context.Context, ResetExternalUserPasswordCommand) (CustomerExternalUser, error)
	SetExternalUserLoginEnabled(context.Context, SetExternalUserLoginEnabledCommand) (CustomerExternalUser, error)
	CustomerFulfillmentOptions(context.Context, int64) (CustomerFulfillmentOptions, error)
	CreateSettlement(context.Context, CreateSettlementCommand) (SettlementResult, error)
	CustomerPurchaseProcessing(context.Context, int64, int64, int, bool) ([]salesapp.PurchaseProcessingHistoryLine, error)
	Overview(context.Context, OverviewQuery) (Overview, error)
	ListImports(context.Context, ListImportsQuery) ([]ImportBatch, error)
}

type CustomerSalesService interface {
	SaveOrder(context.Context, salesapp.SaveOrderCommand) (salesapp.SaveOrderResult, error)
	CustomerOrderCatalog(context.Context, salesapp.CustomerOrderCatalogQuery) (salesapp.OrderFormData, error)
}

type Service struct {
	sales CustomerSalesService
	repo  Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) ParseImport(ctx context.Context, cmd ParseImportCommand) (ImportBatch, error) {
	if cmd.CustomerID <= 0 {
		return ImportBatch{}, fmt.Errorf("customer required")
	}
	if !validImportType(cmd.ImportType) {
		return ImportBatch{}, fmt.Errorf("import type invalid")
	}
	if cmd.Reader == nil {
		return ImportBatch{}, fmt.Errorf("file required")
	}
	const maxImportBytes = 20 << 20
	data, err := io.ReadAll(io.LimitReader(cmd.Reader, maxImportBytes+1))
	if err != nil {
		return ImportBatch{}, err
	}
	if len(data) == 0 {
		return ImportBatch{}, fmt.Errorf("file required")
	}
	if len(data) > maxImportBytes {
		return ImportBatch{}, fmt.Errorf("file too large")
	}
	sum := sha256.Sum256(data)
	parsed, err := ParseWorkbook(cmd.ImportType, bytes.NewReader(data))
	if err != nil {
		return ImportBatch{}, err
	}
	sourceFilename := strings.TrimSpace(cmd.SourceFilename)
	if sourceFilename == "" {
		sourceFilename = "upload.xlsx"
	}
	return s.repo.StoreParsedImport(ctx, StoreParsedImportCommand{
		CustomerID:     cmd.CustomerID,
		ImportType:     cmd.ImportType,
		SourceFilename: sourceFilename,
		SourceSHA256:   hex.EncodeToString(sum[:]),
		Parsed:         parsed,
		CreatedBy:      strings.TrimSpace(cmd.CreatedBy),
	})
}

func (s *Service) ApplyImport(ctx context.Context, cmd ApplyImportCommand) (ApplyResult, error) {
	if cmd.BatchID <= 0 {
		return ApplyResult{}, fmt.Errorf("batch required")
	}
	cmd.Actor = strings.TrimSpace(cmd.Actor)
	return s.repo.ApplyImport(ctx, cmd)
}

func (s *Service) CustomerPortalOverview(ctx context.Context, employeeID int64) (CustomerPortalOverview, error) {
	if employeeID <= 0 {
		return CustomerPortalOverview{}, fmt.Errorf("employee required")
	}
	return s.repo.CustomerPortalOverview(ctx, employeeID)
}

// BoundCustomerID exposes the authenticated ERP workbench customer boundary
// to adjacent HTTP modules without exposing a caller supplied customer id.
func (s *Service) BoundCustomerID(ctx context.Context, employeeID int64) (int64, error) {
	if employeeID <= 0 {
		return 0, fmt.Errorf("employee required")
	}
	current, err := s.repo.CustomerPortalContext(ctx, employeeID)
	if err != nil {
		return 0, err
	}
	return current.CustomerID, nil
}

// RequireERPWorkbenchLogin reuses the customer workbench context boundary for
// channel-customer ERP sessions. Mini-program login intentionally does not use
// this method because a portal account does not itself grant ERP workbench access.
func (s *Service) RequireERPWorkbenchLogin(ctx context.Context, employeeID int64) error {
	if employeeID <= 0 {
		return fmt.Errorf("employee required")
	}
	_, err := s.repo.CustomerPortalContext(ctx, employeeID)
	return err
}

func (s *Service) CustomerPortalOptions(ctx context.Context, employeeID int64) (CustomerFulfillmentOptions, error) {
	if employeeID <= 0 {
		return CustomerFulfillmentOptions{}, fmt.Errorf("employee required")
	}
	current, err := s.repo.CustomerPortalContext(ctx, employeeID)
	if err != nil {
		return CustomerFulfillmentOptions{}, err
	}
	return s.repo.CustomerFulfillmentOptions(ctx, current.CustomerID)
}

func (s *Service) InternalCustomerPortalOverview(ctx context.Context, customerID int64) (CustomerPortalOverview, error) {
	if customerID <= 0 {
		return CustomerPortalOverview{}, fmt.Errorf("customer required")
	}
	return s.repo.InternalCustomerPortalOverview(ctx, customerID)
}

func (s *Service) InternalCustomerPortalOptions(ctx context.Context, customerID int64) (CustomerFulfillmentOptions, error) {
	if customerID <= 0 {
		return CustomerFulfillmentOptions{}, fmt.Errorf("customer required")
	}
	return s.repo.CustomerFulfillmentOptions(ctx, customerID)
}

func (s *Service) SubmitCustomerProcessingWorkOrder(ctx context.Context, cmd SubmitCustomerProcessingWorkOrderCommand) (ProcessingOrderSummary, error) {
	if cmd.EmployeeID <= 0 && cmd.CustomerID <= 0 {
		return ProcessingOrderSummary{}, fmt.Errorf("employee or customer required")
	}
	if cmd.CustomerID < 0 {
		return ProcessingOrderSummary{}, fmt.Errorf("customer invalid")
	}
	cmd.ProductName = strings.Join(strings.Fields(strings.TrimSpace(cmd.ProductName)), " ")
	cmd.RawBeanName = strings.Join(strings.Fields(strings.TrimSpace(cmd.RawBeanName)), " ")
	cmd.ExpectedDate = normalizeOptionalDate(cmd.ExpectedDate)
	cmd.Note = strings.TrimSpace(cmd.Note)
	if cmd.ProductName == "" && cmd.ProductID <= 0 {
		return ProcessingOrderSummary{}, fmt.Errorf("product required")
	}
	if cmd.InputQuantityG <= 0 {
		return ProcessingOrderSummary{}, fmt.Errorf("input quantity required")
	}
	if cmd.PlannedOutputUnits <= 0 {
		return ProcessingOrderSummary{}, fmt.Errorf("planned output required")
	}
	return s.repo.SubmitCustomerProcessingWorkOrder(ctx, cmd)
}

func (s *Service) SubmitCustomerDirectShipOrder(ctx context.Context, cmd SubmitCustomerDirectShipOrderCommand) (DirectShipOrderSummary, error) {
	if _, modern := s.repo.(FulfillmentSettingsRepository); modern && cmd.DeliveryMode != "customer_stock" && cmd.FreightProtocol != "deferred_freight_v1" {
		return DirectShipOrderSummary{}, fmt.Errorf("请使用新版代发录单入口，确认预估运费待实际账单出账")
	}
	if cmd.EmployeeID <= 0 && cmd.CustomerID <= 0 {
		return DirectShipOrderSummary{}, fmt.Errorf("employee or customer required")
	}
	if cmd.CustomerID < 0 {
		return DirectShipOrderSummary{}, fmt.Errorf("customer invalid")
	}
	cmd.ReceiverName = strings.Join(strings.Fields(strings.TrimSpace(cmd.ReceiverName)), " ")
	cmd.ReceiverPhone = strings.TrimSpace(cmd.ReceiverPhone)
	cmd.ReceiverAddress = strings.Join(strings.Fields(strings.TrimSpace(cmd.ReceiverAddress)), " ")
	cmd.ReceiverCompany = strings.Join(strings.Fields(strings.TrimSpace(cmd.ReceiverCompany)), " ")
	orderDate, err := normalizeCustomerOrderDate(cmd.OrderDate, time.Now())
	if err != nil {
		return DirectShipOrderSummary{}, err
	}
	cmd.OrderDate = orderDate.Format("2006-01-02")
	cmd.ProductName = strings.Join(strings.Fields(strings.TrimSpace(cmd.ProductName)), " ")
	cmd.Spec = strings.Join(strings.Fields(strings.TrimSpace(cmd.Spec)), " ")
	if cmd.ShippingAmount < 0 {
		cmd.ShippingAmount = 0
	}
	customerWorkbenchSubmit := cmd.EmployeeID > 0 && cmd.CustomerID <= 0
	if customerWorkbenchSubmit {
		cmd.ShippingAmount = 0
	}
	for i := range cmd.Items {
		cmd.Items[i].ProductName = strings.Join(strings.Fields(strings.TrimSpace(cmd.Items[i].ProductName)), " ")
		cmd.Items[i].Spec = strings.Join(strings.Fields(strings.TrimSpace(cmd.Items[i].Spec)), " ")
		cmd.Items[i].BomSpecKey = strings.TrimSpace(cmd.Items[i].BomSpecKey)
		cmd.Items[i].BomSpecName = strings.Join(strings.Fields(strings.TrimSpace(cmd.Items[i].BomSpecName)), " ")
		cmd.Items[i].InventoryUnit = strings.TrimSpace(cmd.Items[i].InventoryUnit)
		cmd.Items[i].SalesUnit = normalizeCustomerFulfillmentSalesUnit(cmd.Items[i].SalesUnit)
		cmd.Items[i].DiscountType = strings.TrimSpace(strings.ToLower(cmd.Items[i].DiscountType))
		if cmd.Items[i].DiscountValue < 0 {
			cmd.Items[i].DiscountValue = 0
		}
		if customerWorkbenchSubmit {
			cmd.Items[i].DiscountType = ""
			cmd.Items[i].DiscountValue = 0
		}
		cmd.Items[i].Note = strings.TrimSpace(cmd.Items[i].Note)
	}
	cmd.Note = strings.TrimSpace(cmd.Note)
	if cmd.ReceiverName == "" {
		return DirectShipOrderSummary{}, fmt.Errorf("receiver_name required")
	}
	if cmd.ReceiverPhone == "" {
		return DirectShipOrderSummary{}, fmt.Errorf("receiver_phone required")
	}
	if cmd.ReceiverAddress == "" {
		return DirectShipOrderSummary{}, fmt.Errorf("receiver_address required")
	}
	if len(cmd.Items) == 0 {
		cmd.Items = []SubmitCustomerDirectShipOrderItem{{
			ProductID:     cmd.ProductID,
			ProductName:   cmd.ProductName,
			Spec:          cmd.Spec,
			SalesUnit:     "bag",
			QuantityUnits: cmd.QuantityUnits,
			Note:          cmd.Note,
		}}
	}
	for _, item := range cmd.Items {
		if item.ProductID <= 0 && item.ProductName == "" {
			return DirectShipOrderSummary{}, fmt.Errorf("product required")
		}
		canonicalBOMSpec := item.BomSpecID > 0 || item.BomVariantID > 0
		if canonicalBOMSpec {
			if item.BomSpecID <= 0 {
				return DirectShipOrderSummary{}, fmt.Errorf("bom_spec_id required")
			}
			if item.SpecG > 0 {
				return DirectShipOrderSummary{}, fmt.Errorf("canonical BOM spec must not use spec_g")
			}
		} else {
			specG := item.SpecG
			if specG <= 0 {
				specG = parseCustomerFulfillmentSpecG(item.Spec)
			}
			if specG <= 0 {
				return DirectShipOrderSummary{}, fmt.Errorf("spec required")
			}
		}
		if item.QuantityUnits <= 0 {
			return DirectShipOrderSummary{}, fmt.Errorf("quantity required")
		}
	}
	if s.sales != nil {
		return s.submitSharedSalesOrder(ctx, cmd)
	}
	return s.repo.SubmitCustomerDirectShipOrder(ctx, cmd)
}

func normalizeCustomerFulfillmentSalesUnit(unit string) string {
	switch strings.TrimSpace(strings.ToLower(unit)) {
	case "box":
		return "box"
	case "bag":
		return "bag"
	default:
		return strings.TrimSpace(unit)
	}
}

func parseCustomerFulfillmentSpecG(spec string) int64 {
	spec = strings.TrimSpace(strings.TrimSuffix(strings.ToLower(spec), "g"))
	if spec == "" {
		return 0
	}
	n, err := strconv.ParseInt(spec, 10, 64)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func (s *Service) AdjustCustodyInventory(ctx context.Context, cmd AdjustCustodyInventoryCommand) (CustodyBalance, error) {
	if cmd.CustomerID <= 0 {
		return CustodyBalance{}, fmt.Errorf("customer required")
	}
	cmd.ItemType = normalizeCustodyItemType(cmd.ItemType)
	cmd.ItemName = strings.Join(strings.Fields(strings.TrimSpace(cmd.ItemName)), " ")
	cmd.Spec = strings.Join(strings.Fields(strings.TrimSpace(cmd.Spec)), " ")
	cmd.Note = strings.TrimSpace(cmd.Note)
	cmd.Actor = strings.TrimSpace(cmd.Actor)
	if cmd.ItemType == "" {
		return CustodyBalance{}, fmt.Errorf("item_type invalid")
	}
	if cmd.ItemName == "" {
		return CustodyBalance{}, fmt.Errorf("item_name required")
	}
	if cmd.QuantityGDelta == 0 && cmd.QuantityUnitsDelta == 0 {
		return CustodyBalance{}, fmt.Errorf("quantity delta required")
	}
	return s.repo.AdjustCustodyInventory(ctx, cmd)
}

func (s *Service) UpsertCustomerERPBinding(ctx context.Context, cmd UpsertCustomerERPBindingCommand) (CustomerERPBinding, error) {
	if cmd.CustomerID <= 0 {
		return CustomerERPBinding{}, fmt.Errorf("customer required")
	}
	if cmd.EmployeeID <= 0 {
		return CustomerERPBinding{}, fmt.Errorf("employee required")
	}
	cmd.Role = strings.TrimSpace(cmd.Role)
	if cmd.Role == "" {
		cmd.Role = "customer"
	}
	cmd.Status = normalizeCustomerERPBindingStatus(cmd.Status)
	cmd.Actor = strings.TrimSpace(cmd.Actor)
	return s.repo.UpsertCustomerERPBinding(ctx, cmd)
}

func (s *Service) ListCustomerERPBindings(ctx context.Context, customerID int64) ([]CustomerERPBinding, error) {
	if customerID <= 0 {
		return nil, fmt.Errorf("customer required")
	}
	return s.repo.ListCustomerERPBindings(ctx, customerID)
}

func (s *Service) CustomerERPWorkbenchAvailable(ctx context.Context, customerID int64) (bool, error) {
	if customerID <= 0 {
		return false, fmt.Errorf("customer required")
	}
	return s.repo.CustomerERPWorkbenchAvailable(ctx, customerID)
}

func (s *Service) CreateExternalUser(ctx context.Context, cmd CreateExternalUserCommand) (CustomerExternalUser, error) {
	if cmd.CustomerID <= 0 {
		return CustomerExternalUser{}, fmt.Errorf("customer required")
	}
	cmd.Name = strings.Join(strings.Fields(strings.TrimSpace(cmd.Name)), " ")
	cmd.Phone = strings.TrimSpace(cmd.Phone)
	cmd.Password = strings.TrimSpace(cmd.Password)
	cmd.Actor = strings.TrimSpace(cmd.Actor)
	if cmd.Name == "" {
		return CustomerExternalUser{}, fmt.Errorf("name required")
	}
	if !externalUserPhoneRe.MatchString(cmd.Phone) {
		return CustomerExternalUser{}, fmt.Errorf("phone invalid")
	}
	if len(cmd.Password) < 6 {
		return CustomerExternalUser{}, fmt.Errorf("password too short")
	}
	return s.repo.CreateExternalUser(ctx, cmd)
}

func (s *Service) ListExternalUsers(ctx context.Context, customerID int64) ([]CustomerExternalUser, error) {
	if customerID <= 0 {
		return nil, fmt.Errorf("customer required")
	}
	return s.repo.ListExternalUsers(ctx, customerID)
}

func (s *Service) ResetExternalUserPassword(ctx context.Context, cmd ResetExternalUserPasswordCommand) (CustomerExternalUser, error) {
	if cmd.CustomerID <= 0 {
		return CustomerExternalUser{}, fmt.Errorf("customer required")
	}
	if cmd.EmployeeID <= 0 {
		return CustomerExternalUser{}, fmt.Errorf("employee required")
	}
	cmd.Password = strings.TrimSpace(cmd.Password)
	cmd.Actor = strings.TrimSpace(cmd.Actor)
	if len(cmd.Password) < 6 {
		return CustomerExternalUser{}, fmt.Errorf("password too short")
	}
	return s.repo.ResetExternalUserPassword(ctx, cmd)
}

func (s *Service) SetExternalUserLoginEnabled(ctx context.Context, cmd SetExternalUserLoginEnabledCommand) (CustomerExternalUser, error) {
	if cmd.CustomerID <= 0 {
		return CustomerExternalUser{}, fmt.Errorf("customer required")
	}
	if cmd.EmployeeID <= 0 {
		return CustomerExternalUser{}, fmt.Errorf("employee required")
	}
	cmd.Actor = strings.TrimSpace(cmd.Actor)
	return s.repo.SetExternalUserLoginEnabled(ctx, cmd)
}

func (s *Service) CustomerFulfillmentOptions(ctx context.Context, customerID int64) (CustomerFulfillmentOptions, error) {
	if customerID <= 0 {
		return CustomerFulfillmentOptions{}, fmt.Errorf("customer required")
	}
	return s.repo.CustomerFulfillmentOptions(ctx, customerID)
}

func (s *Service) ListImportRows(ctx context.Context, query ListImportRowsQuery) ([]ImportRow, error) {
	if query.BatchID <= 0 {
		return nil, fmt.Errorf("batch required")
	}
	query.Status = normalizeImportRowStatus(query.Status)
	if query.Limit <= 0 {
		query.Limit = 200
	}
	if query.Limit > 500 {
		query.Limit = 500
	}
	if query.Offset < 0 {
		query.Offset = 0
	}
	return s.repo.ListImportRows(ctx, query)
}

func (s *Service) ImportPreview(ctx context.Context, query ImportPreviewQuery) (ImportPreview, error) {
	if query.BatchID <= 0 {
		return ImportPreview{}, fmt.Errorf("batch required")
	}
	batch, err := s.repo.ImportBatch(ctx, query.BatchID)
	if err != nil {
		return ImportPreview{}, err
	}
	return ImportPreview{
		Batch:   batch,
		Effects: importPreviewEffects(batch.Summary),
		Warning: "预览不写入业务数据；确认应用后才会写入库存、工单、订单和费用。",
	}, nil
}

func (s *Service) CreateSettlement(ctx context.Context, cmd CreateSettlementCommand) (SettlementResult, error) {
	if cmd.CustomerID <= 0 {
		return SettlementResult{}, fmt.Errorf("customer required")
	}
	from, err := time.Parse("2006-01-02", strings.TrimSpace(cmd.PeriodFrom))
	if err != nil {
		return SettlementResult{}, fmt.Errorf("period from invalid")
	}
	to, err := time.Parse("2006-01-02", strings.TrimSpace(cmd.PeriodTo))
	if err != nil {
		return SettlementResult{}, fmt.Errorf("period to invalid")
	}
	if to.Before(from) {
		return SettlementResult{}, fmt.Errorf("period invalid")
	}
	cmd.PeriodFrom = from.Format("2006-01-02")
	cmd.PeriodTo = to.Format("2006-01-02")
	cmd.ChargeTypes, err = NormalizeSettlementChargeTypes(cmd.ChargeTypes)
	if err != nil {
		return SettlementResult{}, err
	}
	cmd.CreatedBy = strings.TrimSpace(cmd.CreatedBy)
	return s.repo.CreateSettlement(ctx, cmd)
}

func (s *Service) billingRepository() (BillingRepository, error) {
	repo, ok := s.repo.(BillingRepository)
	if !ok {
		return nil, fmt.Errorf("customer billing unavailable")
	}
	return repo, nil
}

func (s *Service) BillingSummary(ctx context.Context, customerID int64) (BillingTotals, error) {
	if customerID <= 0 {
		return BillingTotals{}, fmt.Errorf("customer required")
	}
	repo, err := s.billingRepository()
	if err != nil {
		return BillingTotals{}, err
	}
	return repo.BillingSummary(ctx, customerID)
}

func (s *Service) ListUnbilledCharges(ctx context.Context, query BillingQuery) (BillingPage, error) {
	if query.CustomerID <= 0 {
		return BillingPage{}, fmt.Errorf("customer required")
	}
	if query.Page <= 0 {
		query.Page = 1
	}
	if query.Limit <= 0 || query.Limit > 200 {
		query.Limit = 50
	}
	repo, err := s.billingRepository()
	if err != nil {
		return BillingPage{}, err
	}
	return repo.ListUnbilledCharges(ctx, query)
}

func (s *Service) ListIssuedBills(ctx context.Context, query BillingQuery) (BillingBillsPage, error) {
	if query.CustomerID <= 0 {
		return BillingBillsPage{}, fmt.Errorf("customer required")
	}
	if query.Page <= 0 {
		query.Page = 1
	}
	if query.Limit <= 0 || query.Limit > 200 {
		query.Limit = 50
	}
	repo, err := s.billingRepository()
	if err != nil {
		return BillingBillsPage{}, err
	}
	return repo.ListIssuedBills(ctx, query)
}

func (s *Service) GetIssuedBill(ctx context.Context, customerID, batchID int64) (BillingBill, error) {
	if customerID <= 0 || batchID <= 0 {
		return BillingBill{}, fmt.Errorf("bill required")
	}
	repo, err := s.billingRepository()
	if err != nil {
		return BillingBill{}, err
	}
	return repo.GetIssuedBill(ctx, customerID, batchID)
}

func (s *Service) PreviewBilling(ctx context.Context, cmd BillingPreviewCommand) (BillingPreview, error) {
	if cmd.CustomerID <= 0 {
		return BillingPreview{}, fmt.Errorf("customer required")
	}
	if len(cmd.Sources) == 0 {
		return BillingPreview{}, fmt.Errorf("at least one billing source is required")
	}
	if err := validateBillingSources(cmd.Sources); err != nil {
		return BillingPreview{}, err
	}
	repo, err := s.billingRepository()
	if err != nil {
		return BillingPreview{}, err
	}
	cmd.Actor = strings.TrimSpace(cmd.Actor)
	return repo.PreviewBilling(ctx, cmd)
}

func (s *Service) IssueBilling(ctx context.Context, cmd IssueBillingCommand) (BillingBill, error) {
	if cmd.CustomerID <= 0 {
		return BillingBill{}, fmt.Errorf("customer required")
	}
	if strings.TrimSpace(cmd.PreviewVersion) == "" || strings.TrimSpace(cmd.IdempotencyKey) == "" {
		return BillingBill{}, fmt.Errorf("preview version and idempotency key required")
	}
	if len(cmd.Sources) == 0 {
		return BillingBill{}, fmt.Errorf("at least one billing source is required")
	}
	if err := validateBillingSources(cmd.Sources); err != nil {
		return BillingBill{}, err
	}
	repo, err := s.billingRepository()
	if err != nil {
		return BillingBill{}, err
	}
	cmd.Actor = strings.TrimSpace(cmd.Actor)
	cmd.IdempotencyKey = strings.TrimSpace(cmd.IdempotencyKey)
	return repo.IssueBilling(ctx, cmd)
}

func (s *Service) GetBillingPDFSettings(ctx context.Context, customerID, settlementID int64) (BillingPDFSettings, error) {
	if customerID <= 0 || settlementID <= 0 {
		return BillingPDFSettings{}, fmt.Errorf("bill required")
	}
	repo, err := s.billingRepository()
	if err != nil {
		return BillingPDFSettings{}, err
	}
	return repo.GetBillingPDFSettings(ctx, customerID, settlementID)
}

func (s *Service) SaveBillingPDFSettings(ctx context.Context, settings BillingPDFSettings, actor string) (BillingPDFSettings, error) {
	if settings.CustomerID <= 0 || settings.SettlementID <= 0 {
		return BillingPDFSettings{}, fmt.Errorf("bill required")
	}
	if len(settings.Placements) > 100 {
		return BillingPDFSettings{}, fmt.Errorf("too many seal placements")
	}
	for _, p := range settings.Placements {
		if p.PageNumber <= 0 || p.X < 0 || p.Y < 0 || p.Width <= 0 || p.Height <= 0 {
			return BillingPDFSettings{}, fmt.Errorf("seal placement invalid")
		}
	}
	repo, err := s.billingRepository()
	if err != nil {
		return BillingPDFSettings{}, err
	}
	return repo.SaveBillingPDFSettings(ctx, settings, strings.TrimSpace(actor))
}

func validateBillingSources(sources []BillingSource) error {
	seen := make(map[string]struct{}, len(sources))
	for _, source := range sources {
		if _, ok := customerSettlementChargeTypes[source.ChargeType]; !ok || source.SourceID <= 0 || strings.TrimSpace(source.SourceType) == "" {
			return fmt.Errorf("billing source invalid")
		}
		key := fmt.Sprintf("%s|%s|%d", source.ChargeType, source.SourceType, source.SourceID)
		if _, ok := seen[key]; ok {
			return fmt.Errorf("duplicate billing source")
		}
		seen[key] = struct{}{}
	}
	return nil
}

func (s *Service) CustomerPurchaseProcessing(ctx context.Context, customer, before int64, limit int, fees bool) ([]salesapp.PurchaseProcessingHistoryLine, error) {
	if customer <= 0 || before < 0 || limit < 1 || limit > 101 {
		return nil, fmt.Errorf("查询范围无效")
	}
	return s.repo.CustomerPurchaseProcessing(ctx, customer, before, limit, fees)
}

func (s *Service) Overview(ctx context.Context, query OverviewQuery) (Overview, error) {
	if query.CustomerID <= 0 {
		return Overview{}, fmt.Errorf("customer required")
	}
	return s.repo.Overview(ctx, query)
}

func (s *Service) ListImports(ctx context.Context, query ListImportsQuery) ([]ImportBatch, error) {
	if query.CustomerID <= 0 {
		return nil, fmt.Errorf("customer required")
	}
	return s.repo.ListImports(ctx, query)
}

func validImportType(importType ImportType) bool {
	switch importType {
	case ImportTypeProcessingWorkbook, ImportTypeDirectShipWorkbook, ImportTypeSettlementWorkbook:
		return true
	default:
		return false
	}
}

func normalizeImportRowStatus(status string) string {
	switch strings.TrimSpace(status) {
	case "valid", "invalid", "applied":
		return strings.TrimSpace(status)
	default:
		return ""
	}
}

func normalizeOptionalDate(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return ""
	}
	return parsed.Format("2006-01-02")
}

func normalizeCustodyItemType(value string) string {
	switch strings.TrimSpace(value) {
	case "raw_bean", "packaging", "product":
		return strings.TrimSpace(value)
	default:
		return ""
	}
}

func normalizeCustomerERPBindingStatus(value string) string {
	switch strings.TrimSpace(value) {
	case "inactive", "disabled":
		return "inactive"
	default:
		return "active"
	}
}

func importPreviewEffects(summary ImportSummary) []ImportPreviewEffect {
	effects := make([]ImportPreviewEffect, 0, 12)
	addPreviewEffect(&effects, "将应用有效行", summary.ValidRows)
	addPreviewEffect(&effects, "需先处理错误行", summary.InvalidRows)
	addPreviewEffect(&effects, "托管生豆入库", summary.RawBeanReceipts)
	addPreviewEffect(&effects, "托管生豆出库", summary.RawBeanIssues)
	addPreviewEffect(&effects, "托管生豆盘点", summary.RawBeanBalances)
	addPreviewEffect(&effects, "客户 SKU", summary.CustomerSKUs)
	addPreviewEffect(&effects, "包材库存", summary.PackagingBalances)
	addPreviewEffect(&effects, "加工工单", summary.ProcessingOrders)
	addPreviewEffect(&effects, "包装任务", summary.PackagingJobs)
	addPreviewEffect(&effects, "库存转换", summary.ConversionJobs)
	addPreviewEffect(&effects, "代发订单", summary.DirectShipOrders)
	addPreviewEffect(&effects, "代发明细", summary.DirectShipItems)
	addPreviewEffect(&effects, "费用明细", summary.FeeItems)
	addPreviewEffect(&effects, "结算批次", summary.SettlementBatches)
	return effects
}

func addPreviewEffect(effects *[]ImportPreviewEffect, label string, value int) {
	if value <= 0 {
		return
	}
	*effects = append(*effects, ImportPreviewEffect{Label: label, Value: value})
}

// CustomerWorkspace reads one capability page without eagerly loading the catalog.
func (s *Service) CustomerWorkspace(ctx context.Context, employeeID, customerID int64, page string, publicationID int64) (map[string]any, error) {
	if employeeID > 0 {
		current, err := s.repo.CustomerPortalContext(ctx, employeeID)
		if err != nil {
			return nil, err
		}
		if customerID > 0 && customerID != current.CustomerID {
			return nil, fmt.Errorf("customer scope mismatch")
		}
		customerID = current.CustomerID
	}
	if customerID <= 0 {
		return nil, fmt.Errorf("customer required")
	}
	repo, ok := s.repo.(interface {
		CustomerWorkspace(context.Context, int64, string, int64) (map[string]any, error)
	})
	if !ok {
		return nil, fmt.Errorf("workspace unavailable")
	}
	return repo.CustomerWorkspace(ctx, customerID, page, publicationID)
}

func (s *Service) UseSalesOrderService(sales CustomerSalesService) { s.sales = sales }
func (s *Service) submitSharedSalesOrder(ctx context.Context, cmd SubmitCustomerDirectShipOrderCommand) (DirectShipOrderSummary, error) {
	customerID := cmd.CustomerID
	external := cmd.EmployeeID > 0 && customerID <= 0
	if external {
		current, err := s.repo.CustomerPortalContext(ctx, cmd.EmployeeID)
		if err != nil {
			return DirectShipOrderSummary{}, err
		}
		customerID = current.CustomerID
	}
	data, err := s.CustomerWorkspace(ctx, 0, customerID, "context", 0)
	if err != nil {
		return DirectShipOrderSummary{}, err
	}
	codes, _ := data["capabilities"].([]string)
	mode := ""
	requestedMode := strings.TrimSpace(cmd.PortalServiceCode)
	for _, code := range codes {
		if requestedMode != "" && code == requestedMode {
			mode = requestedMode
			break
		}
		if requestedMode == "" {
			if code == "direct_ship" {
				mode = "direct_ship"
				break
			}
			if code == "product_order" {
				mode = "product_order"
			}
		}
	}
	if mode == "" {
		return DirectShipOrderSummary{}, fmt.Errorf("录单能力未开通")
	}
	date, err := normalizeCustomerOrderDate(cmd.OrderDate, time.Now())
	if err != nil {
		return DirectShipOrderSummary{}, err
	}
	save := salesapp.SaveOrderCommand{
		CustomerSubmission:                external || strings.TrimSpace(cmd.CustomerRequestID) != "",
		CustomerID:                        customerID,
		CustomerRequestID:                 strings.TrimSpace(cmd.CustomerRequestID),
		CustomerRequestHash:               strings.TrimSpace(cmd.CustomerRequestHash),
		SelectedPriceTableIDs:             append([]int64(nil), cmd.SelectedPriceTableIDs...),
		Actor:                             cmd.Actor,
		DocumentDate:                      date,
		OrderDate:                         date,
		ReceiverName:                      cmd.ReceiverName,
		ReceiverPhone:                     cmd.ReceiverPhone,
		ReceiverAddress:                   cmd.ReceiverAddress,
		ReceiverCompany:                   cmd.ReceiverCompany,
		PortalServiceCode:                 mode,
		ShippingAmount:                    cmd.ShippingAmount,
		Notes:                             cmd.Note,
		RequireCurrentDefaultPublications: false,
		OrdersScope:                       "fulfillment",
		FulfillmentMode:                   cmd.FulfillmentMode,
	}
	for _, item := range cmd.Items {
		if item.ProductID <= 0 {
			options, err := s.repo.CustomerFulfillmentOptions(ctx, customerID)
			if err != nil {
				return DirectShipOrderSummary{}, err
			}
			for _, sku := range options.CustomerSKUs {
				if sku.ProductName != item.ProductName && sku.ProductRecordName != item.ProductName && sku.CustomerProductDisplayName != item.ProductName {
					continue
				}
				if item.Spec != "" && sku.Spec != "" && parseCustomerFulfillmentSpecG(sku.Spec) != parseCustomerFulfillmentSpecG(item.Spec) {
					continue
				}
				if item.ProductID > 0 && item.ProductID != sku.ProductID {
					return DirectShipOrderSummary{}, fmt.Errorf("存在同名商品，请重新选择商品")
				}
				item.ProductID = sku.ProductID
			}
			if item.ProductID <= 0 {
				return DirectShipOrderSummary{}, fmt.Errorf("商品不在客户可用目录中")
			}
		}
		id := item.ProductID
		spec := item.SpecG
		if spec <= 0 && item.BomSpecID == 0 {
			spec = parseCustomerFulfillmentSpecG(item.Spec)
		}
		save.Items = append(save.Items, salesapp.OrderItemCommand{PurchaseProcessing: item.PurchaseProcessing, ProductID: &id, BeanListPublicationID: item.BeanListPublicationID, BomSpecID: item.BomSpecID, BomVariantID: item.BomVariantID, CustomerProductAliasID: item.CustomerProductAliasID, CustomerProductReferenceID: item.CustomerProductReferenceID, CustomerProductDisplayNameSnapshot: item.CustomerProductDisplayNameSnapshot, CustomerItemCodeSnapshot: item.CustomerItemCodeSnapshot, ProductCodeSnapshot: item.ProductCodeSnapshot, ProductNameSnapshot: item.ProductNameSnapshot, Name: item.ProductName, SpecG: spec, SalesUnit: item.SalesUnit, Unit: item.InventoryUnit, Units: item.QuantityUnits, Note: item.Note, DiscountType: item.DiscountType, DiscountValue: item.DiscountValue})
	}
	result, err := s.sales.SaveOrder(ctx, save)
	if err != nil {
		return DirectShipOrderSummary{}, err
	}
	return DirectShipOrderSummary{OrderID: result.OrderID, OrderNo: result.OrderNo, OrderDate: date.Format("2006-01-02"), ReceiverAddress: cmd.ReceiverAddress, Status: "submitted", ItemCount: len(save.Items)}, nil
}

func normalizeCustomerOrderDate(value string, now time.Time) (time.Time, error) {
	location := time.FixedZone("Asia/Shanghai", 8*60*60)
	value = strings.TrimSpace(value)
	if value == "" {
		current := now.In(location)
		return time.Date(current.Year(), current.Month(), current.Day(), 0, 0, 0, 0, location), nil
	}
	date, err := time.ParseInLocation("2006-01-02", value, location)
	if err != nil || date.Format("2006-01-02") != value {
		return time.Time{}, fmt.Errorf("order_date invalid")
	}
	return date, nil
}
