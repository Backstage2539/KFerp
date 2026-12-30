package customerfulfillment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	salesapp "orderapp/internal/application/sales"
	freightdomain "orderapp/internal/domain/freight"
	inventorydomain "orderapp/internal/domain/inventory"
	progressdomain "orderapp/internal/domain/orderprogress"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	ErrMiniDirectShipUnavailable         = errors.New("mini direct ship unavailable")
	ErrMiniDirectShipStockInsufficient   = errors.New("customer finished stock insufficient")
	ErrPhysicalDispatchStockInsufficient = errors.New("customer physical dispatch stock insufficient")
	ErrMiniDirectShipRequestNotFound     = errors.New("direct ship request not found")
	ErrMiniDirectShipIdempotency         = errors.New("idempotency key already used with different request")
	ErrMiniDirectShipCannotCancel        = errors.New("shipped request cannot be cancelled")
	ErrMiniDirectShipPriceChanged        = errors.New("direct ship price quote changed")
)

type MiniDirectShipItemCommand struct {
	PurchaseProcessing     *salesapp.PurchaseProcessingSelection `json:"purchase_processing,omitempty"`
	ProcessingQuote        *salesapp.PurchaseProcessingQuote     `json:"processing_quote,omitempty"`
	pricedPublicationID    int64
	ProductID              int64   `json:"product_id"`
	BomSpecID              int64   `json:"bom_spec_id,omitempty"`
	BomVariantID           int64   `json:"bom_variant_id,omitempty"`
	BomSpecKey             string  `json:"bom_spec_key,omitempty"`
	ProductName            string  `json:"product_name,omitempty"`
	SKUCode                string  `json:"sku_code,omitempty"`
	SpecLabel              string  `json:"spec_label,omitempty"`
	InventoryUnit          string  `json:"inventory_unit,omitempty"`
	SpecG                  int64   `json:"spec_g"`
	Qty                    int64   `json:"qty"`
	SalesUnit              string  `json:"sales_unit,omitempty"`
	UnitPrice              float64 `json:"unit_price,omitempty"`
	LineAmount             float64 `json:"line_amount,omitempty"`
	IsProcessingProduct    bool    `json:"is_processing_product,omitempty"`
	StockReservedQty       int64   `json:"stock_reserved_qty,omitempty"`
	ProductionReservedQty  int64   `json:"production_reserved_qty,omitempty"`
	ProductionConvertedQty int64   `json:"production_converted_qty,omitempty"`
	ProductionShortfallQty int64   `json:"production_shortfall_qty,omitempty"`
	MaterialUnitWeightG    *string `json:"material_unit_weight_g"`
	MaterialItemWeightG    *string `json:"material_item_weight_g"`
	LogisticsUnitWeightG   *string `json:"logistics_unit_weight_g"`
	LogisticsItemWeightG   *string `json:"logistics_item_weight_g"`
	WeightSnapshotJSON     string  `json:"weight_snapshot_json"`
}

type MiniDirectShipCommand struct {
	SourceEntitlementID   int64                       `json:"source_entitlement_id,omitempty"`
	PhysicalStockOnly     bool                        `json:"physical_stock_only,omitempty"`
	FreightOverride       *freightdomain.Override     `json:"freight_override,omitempty"`
	EmployeeAdjustment    bool                        `json:"-"`
	DeliveryMode          string                      `json:"delivery_mode,omitempty"`
	DeliveryWarehouseCode string                      `json:"delivery_warehouse_code,omitempty"`
	FreightProtocol       string                      `json:"freight_protocol,omitempty"`
	FeeQuoteToken         string                      `json:"fee_quote_token,omitempty"`
	FulfillmentMode       string                      `json:"fulfillment_mode,omitempty"`
	UsageCode             string                      `json:"-"`
	CustomerID            int64                       `json:"-"`
	EmployeeID            int64                       `json:"-"`
	MiniUserID            int64                       `json:"-"`
	IdempotencyKey        string                      `json:"idempotency_key"`
	PriceQuoteToken       string                      `json:"price_quote_token,omitempty"`
	OrderDate             string                      `json:"order_date,omitempty"`
	RecipientName         string                      `json:"recipient_name"`
	RecipientPhone        string                      `json:"recipient_phone"`
	Province              string                      `json:"province,omitempty"`
	City                  string                      `json:"city,omitempty"`
	District              string                      `json:"district,omitempty"`
	DetailAddress         string                      `json:"detail_address"`
	RecipientCompany      string                      `json:"recipient_company,omitempty"`
	Items                 []MiniDirectShipItemCommand `json:"items"`
	Note                  string                      `json:"note,omitempty"`
	Actor                 string                      `json:"-"`
}

type MiniDirectShipCatalogQuery struct {
	editOnDemand    bool
	FulfillmentMode string
	CustomerID      int64
	Q               string
	Category        string
	UsageCode       string
}

type MiniDirectShipCategory struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

type MiniDirectShipCatalog struct {
	FulfillmentSettings *FulfillmentSettings       `json:"fulfillment_settings,omitempty"`
	FulfillmentMode     string                     `json:"fulfillment_mode,omitempty"`
	SourceWarehouse     string                     `json:"source_warehouse,omitempty"`
	CurrentCustomerID   int64                      `json:"current_customer_id"`
	Categories          []MiniDirectShipCategory   `json:"categories,omitempty"`
	ProductFamilies     []map[string]any           `json:"product_families"`
	PriceTables         []MiniDirectShipPriceTable `json:"price_tables"`
}

type MiniDirectShipPriceTable struct {
	ID        int64  `json:"id"`
	TableKey  string `json:"table_key"`
	TableName string `json:"table_name"`
	VersionNo string `json:"version_no"`
	ListType  string `json:"list_type"`
}

type MiniOrderPriceTablePreviewQuery struct {
	CustomerID int64
	UsageCode  string
}

type MiniOrderPriceTablePreviewRow struct {
	PublicationID int64    `json:"publication_id"`
	TableName     string   `json:"table_name"`
	VersionNo     string   `json:"version_no"`
	ProductID     int64    `json:"product_id"`
	ProductName   string   `json:"product_name"`
	BomSpecID     int64    `json:"bom_spec_id,omitempty"`
	BomVariantID  int64    `json:"bom_variant_id,omitempty"`
	SpecName      string   `json:"spec_name"`
	SalesUnit     string   `json:"sales_unit"`
	MinQty        float64  `json:"min_qty"`
	MaxQty        *float64 `json:"max_qty,omitempty"`
	UnitPrice     float64  `json:"unit_price"`
	SortOrder     int      `json:"sort_order,omitempty"`
	IsDefault     bool     `json:"is_default,omitempty"`
}

type MiniOrderPriceTablePreview struct {
	CurrentCustomerID int64                           `json:"current_customer_id"`
	UsageCode         string                          `json:"usage_code"`
	PriceTables       []MiniDirectShipPriceTable      `json:"price_tables"`
	Rows              []MiniOrderPriceTablePreviewRow `json:"rows"`
}

type MiniDirectShipPreviewWarehouse struct {
	Warehouse string                      `json:"warehouse"`
	Items     []MiniDirectShipItemCommand `json:"items"`
}

type MiniDirectShipShortage struct {
	ProductID              int64  `json:"product_id"`
	BomSpecID              int64  `json:"bom_spec_id,omitempty"`
	BomVariantID           int64  `json:"bom_variant_id,omitempty"`
	SpecG                  int64  `json:"spec_g"`
	Qty                    int64  `json:"qty"`
	AvailableQty           int64  `json:"available_qty"`
	StockAvailableQty      int64  `json:"stock_available_qty"`
	ProductionAvailableQty int64  `json:"production_available_qty"`
	Blocking               bool   `json:"blocking"`
	BlockingReason         string `json:"blocking_reason,omitempty"`
}

type MiniDirectShipProductionAllocation struct {
	ProcessingRequestID     int64 `json:"processing_request_id"`
	ProcessingRequestItemID int64 `json:"processing_request_item_id"`
	ProductID               int64 `json:"product_id"`
	BomSpecID               int64 `json:"bom_spec_id,omitempty"`
	BomVariantID            int64 `json:"bom_variant_id,omitempty"`
	SpecG                   int64 `json:"spec_g"`
	Qty                     int64 `json:"qty"`
}

type MiniDirectShipPreview struct {
	PhysicalAvailableQty  *int64                               `json:"physical_available_qty,omitempty"`
	NeedsTopup            bool                                 `json:"needs_topup"`
	PurchaseGapQty        int64                                `json:"purchase_gap_qty"`
	Fees                  *FulfillmentFeeQuote                 `json:"fees,omitempty"`
	FeeQuoteToken         string                               `json:"fee_quote_token,omitempty"`
	CanSubmit             bool                                 `json:"can_submit"`
	StockReady            bool                                 `json:"stock_ready"`
	TotalAmount           float64                              `json:"total_amount"`
	PriceQuoteToken       string                               `json:"price_quote_token"`
	PriceTables           []MiniDirectShipPriceTable           `json:"price_tables"`
	Items                 []MiniDirectShipItemCommand          `json:"items"`
	Warehouses            []MiniDirectShipPreviewWarehouse     `json:"warehouses"`
	Shortages             []MiniDirectShipShortage             `json:"shortages,omitempty"`
	ProductionAllocations []MiniDirectShipProductionAllocation `json:"production_allocations,omitempty"`
}

type ParcelActual struct {
	Name string  `json:"name"`
	Spec string  `json:"spec"`
	Unit string  `json:"unit"`
	Qty  float64 `json:"qty"`
}

type MiniDirectShipPackage struct {
	ShippedItems        []ParcelActual                `json:"shipped_items,omitempty"`
	FulfillmentProgress *progressdomain.Progress      `json:"fulfillment_progress,omitempty"`
	ID                  int64                         `json:"id"`
	OrderID             int64                         `json:"order_id"`
	OrderNo             string                        `json:"order_no"`
	Warehouse           string                        `json:"warehouse"`
	Status              string                        `json:"status"`
	ProcessStatus       string                        `json:"process_status,omitempty"`
	ShipStatus          string                        `json:"ship_status,omitempty"`
	CarrierName         string                        `json:"carrier_name,omitempty"`
	TrackingNo          string                        `json:"tracking_no,omitempty"`
	ShippedAt           string                        `json:"shipped_at,omitempty"`
	DeliveredAt         string                        `json:"delivered_at,omitempty"`
	Items               []MiniDirectShipItemCommand   `json:"items,omitempty"`
	Events              []MiniDirectShipTrackingEvent `json:"events,omitempty"`
}

type MiniDirectShipTrackingEvent struct {
	Time        string `json:"time"`
	Status      string `json:"status"`
	Description string `json:"description"`
	Location    string `json:"location,omitempty"`
}

type MiniDirectShipRequest struct {
	Freight          *freightdomain.OrderView    `json:"freight,omitempty"`
	FulfillmentMode  string                      `json:"fulfillment_mode,omitempty"`
	ID               int64                       `json:"id"`
	RequestNo        string                      `json:"request_no"`
	Status           string                      `json:"status"`
	RecipientName    string                      `json:"recipient_name"`
	RecipientPhone   string                      `json:"recipient_phone"`
	Province         string                      `json:"province,omitempty"`
	City             string                      `json:"city,omitempty"`
	District         string                      `json:"district,omitempty"`
	DetailAddress    string                      `json:"detail_address"`
	RecipientCompany string                      `json:"recipient_company,omitempty"`
	Items            []MiniDirectShipItemCommand `json:"items"`
	Packages         []MiniDirectShipPackage     `json:"packages,omitempty"`
	CreatedAt        string                      `json:"created_at"`
	Note             string                      `json:"note,omitempty"`
	OrderID          int64                       `json:"order_id,omitempty"`
	OrderNo          string                      `json:"order_no,omitempty"`
	TotalAmount      float64                     `json:"total_amount,omitempty"`
	PriceTables      []MiniDirectShipPriceTable  `json:"price_tables,omitempty"`
}

type PreparedMiniDirectShipOrder struct {
	Command               MiniDirectShipCommand
	RequestHash           string
	SelectedPriceTableIDs []int64
	PriceTables           []MiniDirectShipPriceTable
	Existing              *MiniDirectShipRequest
}

type MiniDirectShipOrderRepository interface {
	DirectShipPriceTables(context.Context, int64) ([]MiniDirectShipPriceTable, error)
	PrepareMiniDirectShipOrder(context.Context, MiniDirectShipCommand) (PreparedMiniDirectShipOrder, error)
	RecordMiniDirectShipOrder(context.Context, PreparedMiniDirectShipOrder, DirectShipOrderSummary) (MiniDirectShipRequest, error)
}

type MiniDirectShipCatalogEnricher interface {
	EnrichMiniDirectShipCatalog(context.Context, MiniDirectShipCatalogQuery, MiniDirectShipCatalog) (MiniDirectShipCatalog, error)
}

type MiniDirectShipAtomicOrderRepository interface {
	SubmitPreparedMiniDirectShipOrder(context.Context, PreparedMiniDirectShipOrder, SubmitCustomerDirectShipOrderCommand) (MiniDirectShipRequest, error)
}

type MiniCustomerOrderPriceTableRepository interface {
	CustomerOrderPriceTables(context.Context, int64, string) ([]MiniDirectShipPriceTable, error)
}

// Inventory-backed shipments do not require a sale price, but their catalog
// should still report any explicitly bound, valid price-list metadata.
type MiniCustomerOrderPriceTableCatalogRepository interface {
	BoundCustomerOrderPriceTables(context.Context, int64, string) ([]MiniDirectShipPriceTable, error)
}

type MiniDirectShipListQuery struct {
	CustomerID  int64
	Q           string
	ShippedFrom string
	ShippedTo   string
	Page        int
	Limit       int
}

type MiniDirectShipListResult struct {
	Rows       []MiniDirectShipRequest `json:"rows"`
	Total      int                     `json:"total"`
	Page       int                     `json:"page"`
	Limit      int                     `json:"limit"`
	TotalPages int                     `json:"total_pages"`
	HasNext    bool                    `json:"has_next"`
}

type CustomerInventorySummary struct {
	ReturnedQty          *int64   `json:"returned_qty,omitempty"`
	PurchasedQty         *int64   `json:"purchased_qty,omitempty"`
	ReceivedQty          *int64   `json:"received_qty,omitempty"`
	PhysicalAvailableQty int64    `json:"physical_available_qty"`
	PendingInboundQty    int64    `json:"pending_inbound_qty"`
	PendingReservedQty   int64    `json:"pending_reserved_qty"`
	ProductID            int64    `json:"product_id"`
	BomSpecID            int64    `json:"bom_spec_id,omitempty"`
	BomVariantID         int64    `json:"bom_variant_id,omitempty"`
	BomSpecKey           string   `json:"bom_spec_key,omitempty"`
	BomSpecName          string   `json:"bom_spec_name,omitempty"`
	InventoryUnit        string   `json:"inventory_unit,omitempty"`
	IsDefaultSpec        bool     `json:"is_default_spec,omitempty"`
	ProductName          string   `json:"product_name"`
	ParentProductID      int64    `json:"parent_product_id,omitempty"`
	SKUCode              string   `json:"sku_code,omitempty"`
	SpecG                int64    `json:"spec_g"`
	AvailableQty         int64    `json:"available_qty"`
	ReservedQty          int64    `json:"reserved_qty"`
	TotalQty             int64    `json:"total_qty"`
	Warehouses           []string `json:"warehouses"`
}

type CustomerInventoryListQuery struct {
	BoundVirtualOnly bool
	CustomerID       int64
	Q                string
	Page             int
	Limit            int
	LegacyAll        bool
}

type CustomerInventoryListResult struct {
	Rows       []CustomerInventorySummary `json:"rows"`
	Total      int                        `json:"total"`
	Page       int                        `json:"page"`
	Limit      int                        `json:"limit"`
	TotalPages int                        `json:"total_pages"`
	HasNext    bool                       `json:"has_next"`
}

type CustomerInventoryBatch struct {
	BatchID                         int64                           `json:"batch_id"`
	BatchNo                         string                          `json:"batch_no"`
	ProductID                       int64                           `json:"product_id"`
	BomSpecID                       int64                           `json:"bom_spec_id,omitempty"`
	BomVariantID                    int64                           `json:"bom_variant_id,omitempty"`
	BomSpecKey                      string                          `json:"bom_spec_key,omitempty"`
	BomSpecName                     string                          `json:"bom_spec_name,omitempty"`
	InventoryUnit                   string                          `json:"inventory_unit,omitempty"`
	ProductName                     string                          `json:"product_name"`
	SKUCode                         string                          `json:"sku_code,omitempty"`
	SpecG                           int64                           `json:"spec_g"`
	Warehouse                       string                          `json:"warehouse"`
	ProductionDate                  string                          `json:"production_date,omitempty"`
	InboundAt                       string                          `json:"inbound_at,omitempty"`
	AvailableQty                    int64                           `json:"available_qty"`
	ReservedQty                     int64                           `json:"reserved_qty"`
	QualityStatus                   string                          `json:"quality_status"`
	HistoricalWithoutProductionDate bool                            `json:"historical_without_production_date,omitempty"`
	SourceProcessingRequestID       int64                           `json:"source_processing_request_id,omitempty"`
	SourceProcessingRequestNo       string                          `json:"source_processing_request_no,omitempty"`
	SourceWorkOrderID               int64                           `json:"source_work_order_id,omitempty"`
	SourceWorkOrderNo               string                          `json:"source_work_order_no,omitempty"`
	SourceStockEntryID              int64                           `json:"source_stock_entry_id,omitempty"`
	SourceStockEntryNo              string                          `json:"source_stock_entry_no,omitempty"`
	RelatedOrders                   []CustomerInventoryRelatedOrder `json:"related_orders,omitempty"`
}

type CustomerInventoryRelatedOrder struct {
	OrderID     int64  `json:"order_id"`
	OrderNo     string `json:"order_no"`
	ReservedQty int64  `json:"reserved_qty"`
	Status      string `json:"status"`
}

type CustomerInventoryBatchQuery struct {
	BoundVirtualOnly bool
	CustomerID       int64
	ProductID        int64
	BomSpecID        int64
	BomVariantID     int64
	SpecG            int64
}

type CustomerAssetWarehouseBalance struct {
	TotalQty        float64 `json:"total_qty"`
	WarehouseCode   string  `json:"warehouse_code"`
	WarehouseName   string  `json:"warehouse_name"`
	AvailableQty    float64 `json:"available_qty"`
	OccupiedQty     float64 `json:"occupied_qty"`
	InProductionQty float64 `json:"in_production_qty"`
}

type CustomerAssetInventoryBatch struct {
	BatchID         int64   `json:"batch_id"`
	BatchNo         string  `json:"batch_no"`
	WarehouseCode   string  `json:"warehouse_code"`
	WarehouseName   string  `json:"warehouse_name"`
	TotalQty        float64 `json:"total_qty"`
	AvailableQty    float64 `json:"available_qty"`
	OccupiedQty     float64 `json:"occupied_qty"`
	InProductionQty float64 `json:"in_production_qty"`
	QualityStatus   string  `json:"quality_status"`
	InboundAt       string  `json:"inbound_at,omitempty"`
}

// CustomerAssetOrderSource describes a traceable retained-stock order, not its current stock balance.
type CustomerAssetOrderSource struct {
	ReturnedQty       int64  `json:"returned_qty"`
	OrderID           int64  `json:"order_id"`
	OrderNo           string `json:"order_no"`
	PayStatus         string `json:"pay_status"`
	PendingInboundQty int64  `json:"pending_inbound_qty"`
	ReceivedQty       int64  `json:"received_qty"`
}

type CustomerAssetInventory struct {
	DisplayCategory            string                          `json:"display_category,omitempty"`
	ProductKind                string                          `json:"-"`
	PhysicalAvailableQty       float64                         `json:"physical_available_qty"`
	PendingInboundQty          float64                         `json:"pending_inbound_qty"`
	PendingReservedQty         float64                         `json:"pending_reserved_qty"`
	InventoryType              string                          `json:"inventory_type"`
	ItemID                     int64                           `json:"item_id"`
	ProductID                  int64                           `json:"product_id,omitempty"`
	BomSpecID                  int64                           `json:"bom_spec_id,omitempty"`
	BomVariantID               int64                           `json:"bom_variant_id,omitempty"`
	SpecG                      int64                           `json:"spec_g,omitempty"`
	ItemCode                   string                          `json:"item_code,omitempty"`
	ItemName                   string                          `json:"item_name"`
	Spec                       string                          `json:"spec,omitempty"`
	Unit                       string                          `json:"unit"`
	TotalQty                   float64                         `json:"total_qty"`
	AvailableQty               float64                         `json:"available_qty"`
	OccupiedQty                float64                         `json:"occupied_qty"`
	InProductionQty            float64                         `json:"in_production_qty"`
	QualityStatus              string                          `json:"quality_status"`
	Legacy                     bool                            `json:"legacy,omitempty"`
	CanCreateProcessingRequest bool                            `json:"can_create_processing_request,omitempty"`
	Warehouses                 []CustomerAssetWarehouseBalance `json:"warehouses"`
	Batches                    []CustomerAssetInventoryBatch   `json:"batches"`
	OrderSources               []CustomerAssetOrderSource      `json:"order_sources"`
}

// CustomerPendingInbound is a sales entitlement in its original warehouse and sales unit.
type CustomerPendingInbound struct {
	EntitlementID         int64   `json:"entitlement_id"`
	OrderID               int64   `json:"order_id"`
	OrderNo               string  `json:"order_no"`
	ProductID             int64   `json:"product_id"`
	ItemName              string  `json:"item_name"`
	BomSpecID             int64   `json:"bom_spec_id"`
	BomVariantID          int64   `json:"bom_variant_id"`
	SpecG                 int64   `json:"spec_g"`
	Spec                  string  `json:"spec"`
	Unit                  string  `json:"unit"`
	WarehouseCode         string  `json:"warehouse_code"`
	WarehouseName         string  `json:"warehouse_name"`
	PendingInboundQty     float64 `json:"pending_inbound_qty"`
	PendingReservedQty    float64 `json:"pending_reserved_qty"`
	AvailableToReserveQty int64   `json:"available_to_reserve_qty"`
	OrderableQty          int64   `json:"orderable_qty"`
	CanReserveDispatch    bool    `json:"can_reserve_dispatch"`
}

func DisablePendingInboundDispatch(rows []CustomerPendingInbound) {
	for i := range rows {
		rows[i].CanReserveDispatch = false
		rows[i].AvailableToReserveQty = 0
		rows[i].OrderableQty = 0
	}
}

type CustomerAssetInventoryQuery struct {
	PhysicalOnly  bool
	CustomerID    int64
	InventoryType string
	Q             string
}

type CustomerAssetInventoryLedgerQuery struct {
	CustomerID    int64
	InventoryType string
	ItemID        int64
	BomSpecID     int64
	SpecG         int64
	Limit         int
}

type CustomerAssetInventoryLedgerEntry struct {
	BalanceAfter  *float64 `json:"balance_after,omitempty"`
	ID            int64    `json:"id"`
	OccurredAt    string   `json:"occurred_at"`
	MovementType  string   `json:"movement_type"`
	SourceType    string   `json:"source_type"`
	SourceID      int64    `json:"source_id,omitempty"`
	SourceNo      string   `json:"source_no,omitempty"`
	BatchNo       string   `json:"batch_no,omitempty"`
	WarehouseCode string   `json:"warehouse_code,omitempty"`
	WarehouseName string   `json:"warehouse_name,omitempty"`
	QuantityDelta float64  `json:"quantity_delta"`
	Unit          string   `json:"unit"`
	Note          string   `json:"note,omitempty"`
}

type CustomerAssetInventoryRepository interface {
	ListCustomerAssetInventory(context.Context, CustomerAssetInventoryQuery) ([]CustomerAssetInventory, error)
	ListCustomerAssetInventoryLedger(context.Context, CustomerAssetInventoryLedgerQuery) ([]CustomerAssetInventoryLedgerEntry, error)
}

// MiniDirectShipRepository is kept separate from the legacy fulfillment
// repository contract so the closed-loop endpoints can be introduced without
// widening every test double used by the import and settlement workflows.
type MiniDirectShipRepository interface {
	MiniDirectShipCatalog(context.Context, MiniDirectShipCatalogQuery) (MiniDirectShipCatalog, error)
	PreviewMiniDirectShip(context.Context, MiniDirectShipCommand) (MiniDirectShipPreview, error)
	SubmitMiniDirectShip(context.Context, MiniDirectShipCommand) (MiniDirectShipRequest, error)
	ListMiniDirectShipRequests(context.Context, MiniDirectShipListQuery) (MiniDirectShipListResult, error)
	GetMiniDirectShipRequest(context.Context, int64, int64) (MiniDirectShipRequest, error)
	CancelMiniDirectShipRequest(context.Context, int64, int64, string) (MiniDirectShipRequest, error)
	ListCustomerCentralInventory(context.Context, int64) ([]CustomerInventorySummary, error)
	ListCustomerCentralInventoryBatches(context.Context, CustomerInventoryBatchQuery) ([]CustomerInventoryBatch, error)
}

func (s *Service) miniDirectShipRepository() (MiniDirectShipRepository, error) {
	repo, ok := s.repo.(MiniDirectShipRepository)
	if !ok || repo == nil {
		return nil, ErrMiniDirectShipUnavailable
	}
	return repo, nil
}

func (q MiniDirectShipCatalogQuery) includesPurchaseProcessing() bool {
	return q.UsageCode == "product_order" || q.editOnDemand && q.FulfillmentMode == "on_demand"
}

func (s *Service) MiniDirectShipCatalog(ctx context.Context, query MiniDirectShipCatalogQuery) (MiniDirectShipCatalog, error) {
	if query.CustomerID <= 0 {
		return MiniDirectShipCatalog{}, fmt.Errorf("customer required")
	}
	query.Q = strings.TrimSpace(query.Q)
	query.Category = strings.TrimSpace(query.Category)
	query.UsageCode = strings.TrimSpace(query.UsageCode)
	if query.UsageCode == "" {
		query.UsageCode = "direct_ship"
	}
	if query.UsageCode != "direct_ship" && query.UsageCode != "product_order" {
		return MiniDirectShipCatalog{}, fmt.Errorf("invalid customer order usage")
	}
	repo, err := s.miniDirectShipRepository()
	if err != nil {
		return MiniDirectShipCatalog{}, err
	}
	var settings *FulfillmentSettings
	if configured, ok := s.repo.(interface {
		LoadFulfillmentSettings(context.Context, int64) (FulfillmentSettings, error)
	}); ok {
		loaded, e := configured.LoadFulfillmentSettings(ctx, query.CustomerID)
		if e != nil {
			return MiniDirectShipCatalog{}, e
		}
		settings = &loaded
		if query.UsageCode == "direct_ship" && query.FulfillmentMode != "" {
			allowed := false
			for _, m := range loaded.Modes {
				if m.Mode == query.FulfillmentMode && m.Enabled {
					allowed = true
				}
			}
			if !allowed {
				return MiniDirectShipCatalog{}, fmt.Errorf("该客户未启用所选代发场景")
			}
		}
		if query.FulfillmentMode == "" && query.UsageCode == "direct_ship" {
			enabled := []string{}
			for _, mode := range loaded.Modes {
				if mode.Enabled {
					enabled = append(enabled, mode.Mode)
				}
			}
			if len(enabled) == 1 {
				query.FulfillmentMode = enabled[0]
			} else if loaded.Revision > 0 {
				return MiniDirectShipCatalog{CurrentCustomerID: query.CustomerID, FulfillmentSettings: settings, ProductFamilies: []map[string]any{}}, nil
			}
		}
	}
	if query.FulfillmentMode == "stock" {
		catalog, e := repo.MiniDirectShipCatalog(ctx, query)
		if e != nil {
			return MiniDirectShipCatalog{}, e
		}
		catalog.PriceTables = []MiniDirectShipPriceTable{}
		if bindings, ok := repo.(MiniCustomerOrderPriceTableCatalogRepository); ok {
			catalog.PriceTables, e = bindings.BoundCustomerOrderPriceTables(ctx, query.CustomerID, "direct_ship")
			if e != nil {
				return MiniDirectShipCatalog{}, e
			}
		}
		catalog.FulfillmentSettings = settings
		catalog.FulfillmentMode = "stock"
		if settings != nil {
			for _, m := range settings.Modes {
				if m.Mode == "stock" {
					catalog.SourceWarehouse = m.WarehouseCode
				}
			}
		}
		return catalog, e
	}
	if bridge, ok := repo.(MiniDirectShipOrderRepository); ok && s.sales != nil {
		tables, tableErr := miniOrderCatalogTables(ctx, bridge, query.CustomerID, query.UsageCode)
		if tableErr != nil {
			return MiniDirectShipCatalog{}, tableErr
		}
		ids := make([]int64, 0, len(tables))
		for _, table := range tables {
			ids = append(ids, table.ID)
		}
		form, formErr := s.sales.CustomerOrderCatalog(ctx, salesapp.CustomerOrderCatalogQuery{
			CustomerID: query.CustomerID, PublicationIDs: ids,
			IncludePurchaseProcessing: query.includesPurchaseProcessing(),
		})
		if formErr != nil {
			return MiniDirectShipCatalog{}, formErr
		}
		products, filterErr := miniOrderPublishedProducts(form, query.CustomerID, ids)
		if filterErr != nil {
			return MiniDirectShipCatalog{}, filterErr
		}
		catalog := miniDirectShipCatalogFromSales(query, tables, products, form.ProductBOMSpecOptions)
		catalog.FulfillmentSettings = settings
		catalog.FulfillmentMode = query.FulfillmentMode
		if enricher, ok := repo.(MiniDirectShipCatalogEnricher); ok {
			return enricher.EnrichMiniDirectShipCatalog(ctx, query, catalog)
		}
		return catalog, nil
	}
	if query.UsageCode == "product_order" {
		return MiniDirectShipCatalog{}, ErrMiniDirectShipUnavailable
	}
	return repo.MiniDirectShipCatalog(ctx, query)
}

func miniOrderCatalogTables(ctx context.Context, repo MiniDirectShipOrderRepository, customerID int64, usage string) ([]MiniDirectShipPriceTable, error) {
	if exact, ok := repo.(MiniCustomerOrderPriceTableRepository); ok {
		return exact.CustomerOrderPriceTables(ctx, customerID, usage)
	}
	return repo.DirectShipPriceTables(ctx, customerID)
}

func (s *Service) MiniOrderPriceTablePreview(ctx context.Context, query MiniOrderPriceTablePreviewQuery) (MiniOrderPriceTablePreview, error) {
	if query.CustomerID <= 0 {
		return MiniOrderPriceTablePreview{}, fmt.Errorf("customer required")
	}
	query.UsageCode = strings.TrimSpace(query.UsageCode)
	if query.UsageCode != "direct_ship" && query.UsageCode != "product_order" {
		return MiniOrderPriceTablePreview{}, fmt.Errorf("invalid customer order usage")
	}
	repo, err := s.miniDirectShipRepository()
	if err != nil {
		return MiniOrderPriceTablePreview{}, err
	}
	bridge, ok := repo.(MiniDirectShipOrderRepository)
	if !ok || s.sales == nil {
		return MiniOrderPriceTablePreview{}, ErrMiniDirectShipUnavailable
	}
	tables, err := miniOrderCatalogTables(ctx, bridge, query.CustomerID, query.UsageCode)
	if err != nil {
		return MiniOrderPriceTablePreview{}, err
	}
	ids := make([]int64, 0, len(tables))
	for _, table := range tables {
		ids = append(ids, table.ID)
	}
	form, err := s.sales.CustomerOrderCatalog(ctx, salesapp.CustomerOrderCatalogQuery{CustomerID: query.CustomerID, PublicationIDs: ids})
	if err != nil {
		return MiniOrderPriceTablePreview{}, err
	}
	products, err := miniOrderPublishedProducts(form, query.CustomerID, ids)
	if err != nil {
		return MiniOrderPriceTablePreview{}, err
	}
	return miniOrderPriceTablePreviewFromSales(query, tables, products, form.ProductBOMSpecOptions), nil
}

func (s *Service) MiniProductOrderCatalog(ctx context.Context, query MiniDirectShipCatalogQuery) (MiniDirectShipCatalog, error) {
	query.UsageCode = "product_order"
	return s.MiniDirectShipCatalog(ctx, query)
}

func (s *Service) ListInventoryDispatchAvailable(ctx context.Context, customerID int64, items []MiniDirectShipItemCommand) ([]int64, error) {
	repo, ok := s.repo.(interface {
		ListInventoryDispatchAvailable(context.Context, int64, []MiniDirectShipItemCommand) ([]int64, error)
	})
	if !ok {
		return nil, ErrMiniDirectShipUnavailable
	}
	return repo.ListInventoryDispatchAvailable(ctx, customerID, items)
}

func (s *Service) PreviewMiniDirectShip(ctx context.Context, cmd MiniDirectShipCommand) (MiniDirectShipPreview, error) {
	cmd, err := normalizeMiniDirectShipCommand(cmd, false)
	if err != nil {
		return MiniDirectShipPreview{}, err
	}
	repo, err := s.miniDirectShipRepository()
	if err != nil {
		return MiniDirectShipPreview{}, err
	}
	preview, err := repo.PreviewMiniDirectShip(ctx, cmd)
	if err != nil {
		return MiniDirectShipPreview{}, err
	}
	if bridge, ok := repo.(MiniDirectShipOrderRepository); ok && s.sales != nil {
		prepared, prepareErr := bridge.PrepareMiniDirectShipOrder(ctx, cmd)
		if prepareErr != nil {
			return MiniDirectShipPreview{}, prepareErr
		}
		cmd.Items = prepared.Command.Items
		if cmd.PhysicalStockOnly && prepared.Existing != nil {
			preview.CanSubmit = true
			preview.StockReady = true
			preview.Shortages = nil
		}
		preview.PriceTables = prepared.PriceTables
		preview.Items, preview.TotalAmount, err = s.pricePreparedMiniDirectShipOrder(ctx, prepared)
		if err != nil {
			return MiniDirectShipPreview{}, err
		}
		preview.PriceQuoteToken, err = miniDirectShipPriceQuoteToken(prepared, preview.Items)
		if err != nil {
			return MiniDirectShipPreview{}, err
		}
	}
	if cmd.FulfillmentMode != "" || cmd.UsageCode == "product_order" && cmd.DeliveryMode != "customer_stock" {
		if billing, ok := s.repo.(interface {
			QuoteFulfillmentFees(context.Context, FulfillmentFeeQuoteCommand) (FulfillmentFeeQuote, error)
		}); ok {
			fees, e := billing.QuoteFulfillmentFees(ctx, miniFulfillmentFeeCommand(cmd))
			if e != nil {
				return MiniDirectShipPreview{}, e
			}
			preview.Fees = &fees
			preview.FeeQuoteToken = fees.FeeQuoteToken
		}
	}
	return preview, nil
}

func (s *Service) PreviewMiniProductOrder(ctx context.Context, cmd MiniDirectShipCommand) (MiniDirectShipPreview, error) {
	cmd.UsageCode = "product_order"
	return s.PreviewMiniDirectShip(ctx, cmd)
}

func (s *Service) SubmitMiniDirectShip(ctx context.Context, cmd MiniDirectShipCommand) (MiniDirectShipRequest, error) {
	cmd, err := normalizeMiniDirectShipCommand(cmd, true)
	if err != nil {
		return MiniDirectShipRequest{}, err
	}
	if _, modern := s.repo.(FulfillmentSettingsRepository); modern && cmd.DeliveryMode != "customer_stock" {
		if cmd.FreightProtocol != freightdomain.Protocol || cmd.UsageCode != "product_order" && cmd.FulfillmentMode == "" {
			return MiniDirectShipRequest{}, fmt.Errorf("请更新客户端后确认运费待实际账单出账")
		}
	}
	repo, err := s.miniDirectShipRepository()
	if err != nil {
		return MiniDirectShipRequest{}, err
	}
	if bridge, ok := repo.(MiniDirectShipOrderRepository); ok && s.sales != nil {
		prepared, prepareErr := bridge.PrepareMiniDirectShipOrder(ctx, cmd)
		if prepareErr != nil {
			return MiniDirectShipRequest{}, prepareErr
		}
		if prepared.Existing != nil {
			return *prepared.Existing, nil
		}
		pricedItems, _, priceErr := s.pricePreparedMiniDirectShipOrder(ctx, prepared)
		if priceErr != nil {
			return MiniDirectShipRequest{}, priceErr
		}
		if quoteErr := requireMiniDirectShipPriceQuote(cmd.PriceQuoteToken, prepared, pricedItems); quoteErr != nil {
			return MiniDirectShipRequest{}, quoteErr
		}
		items := make([]SubmitCustomerDirectShipOrderItem, 0, len(prepared.Command.Items))
		for index, item := range prepared.Command.Items {
			var processing *salesapp.PurchaseProcessingSelection
			if q := pricedItems[index].ProcessingQuote; q != nil {
				copy := *item.PurchaseProcessing
				copy.QuoteToken = q.Token
				processing = &copy
			}
			items = append(items, SubmitCustomerDirectShipOrderItem{
				PurchaseProcessing:    processing,
				BeanListPublicationID: pricedItems[index].pricedPublicationID,
				ProductID:             item.ProductID, BomSpecID: item.BomSpecID, BomVariantID: item.BomVariantID,
				BomSpecKey: item.BomSpecKey, InventoryUnit: item.InventoryUnit, ProductName: item.ProductName,
				Spec: item.SpecLabel, SpecG: item.SpecG, SalesUnit: item.SalesUnit, QuantityUnits: item.Qty,
			})
		}
		fullAddress := strings.TrimSpace(prepared.Command.Province + prepared.Command.City + prepared.Command.District + prepared.Command.DetailAddress)
		usageCode := prepared.Command.UsageCode
		if usageCode == "" {
			usageCode = "direct_ship"
		}
		orderCommand := SubmitCustomerDirectShipOrderCommand{
			FreightProtocol: prepared.Command.FreightProtocol, ShippingProvince: prepared.Command.Province, ShippingCity: prepared.Command.City, ShippingDistrict: prepared.Command.District,
			CustomerID: prepared.Command.CustomerID, ReceiverName: prepared.Command.RecipientName,
			ReceiverPhone: prepared.Command.RecipientPhone, ReceiverAddress: fullAddress,
			ReceiverCompany: prepared.Command.RecipientCompany, Items: items, Note: prepared.Command.Note,
			OrderDate:           prepared.Command.OrderDate,
			Actor:               prepared.Command.Actor,
			CustomerRequestID:   fmt.Sprintf("mini-%s:%d:%s", usageCode, prepared.Command.CustomerID, prepared.Command.IdempotencyKey),
			CustomerRequestHash: prepared.RequestHash, SelectedPriceTableIDs: prepared.SelectedPriceTableIDs,
			PortalServiceCode: usageCode,
			FulfillmentMode:   prepared.Command.FulfillmentMode,
			DeliveryMode:      prepared.Command.DeliveryMode, DeliveryWarehouseCode: prepared.Command.DeliveryWarehouseCode,
		}
		if atomic, ok := repo.(MiniDirectShipAtomicOrderRepository); ok {
			return atomic.SubmitPreparedMiniDirectShipOrder(ctx, prepared, orderCommand)
		}
		if cmd.PhysicalStockOnly {
			return MiniDirectShipRequest{}, ErrMiniDirectShipUnavailable
		}
		order, orderErr := s.SubmitCustomerDirectShipOrder(ctx, orderCommand)
		if orderErr != nil {
			return MiniDirectShipRequest{}, orderErr
		}
		return bridge.RecordMiniDirectShipOrder(ctx, prepared, order)
	}
	return repo.SubmitMiniDirectShip(ctx, cmd)
}

func (s *Service) SubmitMiniProductOrder(ctx context.Context, cmd MiniDirectShipCommand) (MiniDirectShipRequest, error) {
	cmd.UsageCode = "product_order"
	return s.SubmitMiniDirectShip(ctx, cmd)
}

func (s *Service) pricePreparedMiniDirectShipOrder(ctx context.Context, prepared PreparedMiniDirectShipOrder) ([]MiniDirectShipItemCommand, float64, error) {
	// A purchase retry has no new sale to price. Use the already saved snapshot;
	// Prepare intentionally skips today's tables when it finds the same request.
	if prepared.Existing != nil && prepared.Command.UsageCode == "product_order" {
		return append([]MiniDirectShipItemCommand(nil), prepared.Existing.Items...), prepared.Existing.TotalAmount, nil
	}
	if prepared.Command.FulfillmentMode == "stock" {
		items := append([]MiniDirectShipItemCommand(nil), prepared.Command.Items...)
		for i := range items {
			items[i].UnitPrice = 0
			items[i].LineAmount = 0
		}
		return items, 0, nil
	}
	form, err := s.sales.CustomerOrderCatalog(ctx, salesapp.CustomerOrderCatalogQuery{
		CustomerID: prepared.Command.CustomerID, PublicationIDs: prepared.SelectedPriceTableIDs,
	})
	if err != nil {
		return nil, 0, err
	}
	products, err := miniOrderPublishedProducts(form, prepared.Command.CustomerID, prepared.SelectedPriceTableIDs)
	if err != nil {
		return nil, 0, err
	}
	items, total, err := priceMiniDirectShipItems(prepared.Command.Items, products, prepared.Command.FulfillmentMode == "on_demand")
	if err != nil {
		return nil, 0, err
	}
	for i := range items {
		item := &items[i]
		if item.PurchaseProcessing == nil {
			continue
		}
		quoter, ok := s.sales.(interface {
			QuotePurchaseProcessing(context.Context, salesapp.PurchaseProcessingRequest) (salesapp.PurchaseProcessingQuote, error)
		})
		if !ok {
			return nil, 0, ErrMiniDirectShipUnavailable
		}
		selection := item.PurchaseProcessing
		q, err := quoter.QuotePurchaseProcessing(ctx, salesapp.PurchaseProcessingRequest{CustomerID: prepared.Command.CustomerID, ProductID: item.ProductID, SpecID: item.BomSpecID, VariantID: item.BomVariantID, Purchased: item.Qty, Processed: selection.Processed, TargetVariantID: selection.TargetVariantID})
		if err != nil {
			return nil, 0, err
		}
		item.ProcessingQuote = &q
	}
	return items, total, nil
}

func miniDirectShipPriceQuoteToken(prepared PreparedMiniDirectShipOrder, items []MiniDirectShipItemCommand) (string, error) {
	tables := append([]MiniDirectShipPriceTable(nil), prepared.PriceTables...)
	sort.Slice(tables, func(i, j int) bool {
		if tables[i].ID != tables[j].ID {
			return tables[i].ID < tables[j].ID
		}
		return tables[i].ListType < tables[j].ListType
	})
	quotedItems := append([]MiniDirectShipItemCommand(nil), items...)
	sort.Slice(quotedItems, func(i, j int) bool {
		if quotedItems[i].ProductID != quotedItems[j].ProductID {
			return quotedItems[i].ProductID < quotedItems[j].ProductID
		}
		if quotedItems[i].BomSpecID != quotedItems[j].BomSpecID {
			return quotedItems[i].BomSpecID < quotedItems[j].BomSpecID
		}
		if quotedItems[i].SpecG != quotedItems[j].SpecG {
			return quotedItems[i].SpecG < quotedItems[j].SpecG
		}
		return quotedItems[i].SalesUnit < quotedItems[j].SalesUnit
	})
	raw, err := json.Marshal(struct {
		Tables []MiniDirectShipPriceTable  `json:"tables"`
		Items  []MiniDirectShipItemCommand `json:"items"`
	}{Tables: tables, Items: quotedItems})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func requireMiniDirectShipPriceQuote(expected string, prepared PreparedMiniDirectShipOrder, items []MiniDirectShipItemCommand) error {
	actual, err := miniDirectShipPriceQuoteToken(prepared, items)
	if err != nil {
		return err
	}
	if strings.TrimSpace(expected) == "" || strings.TrimSpace(expected) != actual {
		return fmt.Errorf("%w：价格表或商品价格已更新，请重新预览并确认", ErrMiniDirectShipPriceChanged)
	}
	return nil
}

type miniOrderBOMSpecKey struct {
	parentID, specID, variantID int64
}

// Catalog, price preview and submission all use the same customer-bound tiers.
// A manufacturing revision changes the variant, not the stable sale spec. Project
// only onto a published option of the same product, spec and compatible unit.
// PrepareMiniDirectShipOrder independently verifies the submitted active variant.
func miniOrderPublishedProducts(form salesapp.OrderFormData, customerID int64, ids []int64) ([]salesapp.ProductOption, error) {
	products, err := salesapp.FilterOrderProductsForExactCustomerPublications(form.Products, customerID, form.BeanListVersionOptions, form.CustomerPublicUsages, ids, false)
	if err != nil {
		return nil, err
	}
	options := miniOrderBOMSpecOptions(customerID, form.ProductBOMSpecOptions)
	for i, product := range products {
		parentID := product.ParentProductID
		if parentID <= 0 {
			parentID = product.ID
		}
		tiers := product.Tiers[:0]
		for _, tier := range product.Tiers {
			specID, variantID := miniOrderTierBOMSpecIdentity(tier)
			option, ok := miniOrderBOMSpecOption(options, parentID, specID, variantID)
			if ok && option.BomVariantID > 0 && option.BomVariantID != variantID {
				if !salesapp.OrderTierMatchesBOMSpec(tier, option) {
					continue
				}
				tier.BomVariantID = option.BomVariantID
			}
			tiers = append(tiers, tier)
		}
		products[i].Tiers = tiers
	}
	return products, nil
}

func miniOrderBOMSpecOptions(customerID int64, options []salesapp.ProductBOMSpecOption) map[miniOrderBOMSpecKey]salesapp.ProductBOMSpecOption {
	out := make(map[miniOrderBOMSpecKey]salesapp.ProductBOMSpecOption)
	for _, option := range options {
		if !option.Published || option.ParentProductID <= 0 || option.BomSpecID <= 0 || (option.OwnerCustomerID != 0 && option.OwnerCustomerID != customerID) {
			continue
		}
		key := miniOrderBOMSpecKey{option.ParentProductID, option.BomSpecID, option.BomVariantID}
		current, exists := out[key]
		if !exists || current.OwnerCustomerID == 0 && option.OwnerCustomerID == customerID {
			out[key] = option
		}
		if option.BomVariantID > 0 {
			fallback := miniOrderBOMSpecKey{option.ParentProductID, option.BomSpecID, 0}
			if _, exists := out[fallback]; !exists {
				out[fallback] = option
			}
		}
	}
	return out
}

func miniOrderBOMSpecOption(options map[miniOrderBOMSpecKey]salesapp.ProductBOMSpecOption, parentID, specID, variantID int64) (salesapp.ProductBOMSpecOption, bool) {
	option, ok := options[miniOrderBOMSpecKey{parentID, specID, variantID}]
	if !ok {
		option, ok = options[miniOrderBOMSpecKey{parentID, specID, 0}]
	}
	return option, ok
}

func miniOrderTierBOMSpecIdentity(tier salesapp.ProductTierOption) (int64, int64) {
	specID, variantID := tier.BomSpecID, tier.BomVariantID
	if specID <= 0 {
		specID = miniOrderMapInt64(tier.EffectiveSalesSpec, "bom_spec_id")
	}
	if variantID <= 0 {
		variantID = miniOrderMapInt64(tier.EffectiveSalesSpec, "bom_variant_id")
	}
	return specID, variantID
}

func miniOrderMapInt64(values map[string]any, key string) int64 {
	value, ok := values[key]
	if !ok {
		return 0
	}
	switch value := value.(type) {
	case int:
		return int64(value)
	case int64:
		return value
	case float64:
		return int64(value)
	case json.Number:
		parsed, _ := value.Int64()
		return parsed
	case string:
		parsed, _ := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		return parsed
	default:
		return 0
	}
}

func miniDirectShipCatalogFromSales(query MiniDirectShipCatalogQuery, tables []MiniDirectShipPriceTable, products []salesapp.ProductOption, specOptions []salesapp.ProductBOMSpecOption) MiniDirectShipCatalog {
	type familyState struct {
		row   map[string]any
		specs []map[string]any
	}
	byParent := map[int64]*familyState{}
	families := make([]*familyState, 0)
	categorySeen := map[string]bool{}
	categories := make([]MiniDirectShipCategory, 0)
	q := strings.ToLower(strings.TrimSpace(query.Q))
	categoryFilter := strings.TrimSpace(query.Category)
	options := miniOrderBOMSpecOptions(query.CustomerID, specOptions)
	for _, product := range products {
		categoryKey := ""
		if product.ProductTypeCategoryID > 0 {
			categoryKey = fmt.Sprint(product.ProductTypeCategoryID)
			if !categorySeen[categoryKey] {
				categorySeen[categoryKey] = true
				categories = append(categories, MiniDirectShipCategory{Key: categoryKey, Label: product.ProductTypeName})
			}
		}
		if categoryFilter != "" && categoryFilter != categoryKey && !strings.EqualFold(categoryFilter, product.ProductTypeName) {
			continue
		}
		name := strings.TrimSpace(product.CustomerProductDisplayName)
		if name == "" {
			name = strings.TrimSpace(product.ParentProductName)
		}
		if name == "" {
			name = strings.TrimSpace(product.Name)
		}
		search := strings.ToLower(strings.Join([]string{name, product.Name, product.SKUName, product.SKUCode, product.CustomerItemCode}, " "))
		if q != "" && !strings.Contains(search, q) {
			continue
		}
		parentID := product.ParentProductID
		if parentID <= 0 {
			parentID = product.ID
		}
		state := byParent[parentID]
		if state == nil {
			state = &familyState{row: map[string]any{
				"parent_product_id": parentID, "parent_product_name": product.ParentProductName,
				"name": name, "customer_product_display_name": product.CustomerProductDisplayName,
				"customer_item_code": product.CustomerItemCode, "product_code": product.ProductCode,
				"product_type_name": product.ProductTypeName, "product_kind": product.ProductKind,
			}}
			byParent[parentID] = state
			families = append(families, state)
		}
		tierGroups := map[string][]salesapp.ProductTierOption{}
		tierGroupOrder := make([]string, 0)
		for _, tier := range product.Tiers {
			specID, variantID := miniOrderTierBOMSpecIdentity(tier)
			key := fmt.Sprintf("%d:%d:%d:%s:%d", specID, variantID, tier.SpecG, tier.SalesUnit, tier.UnitBagCount)
			if _, exists := tierGroups[key]; !exists {
				tierGroupOrder = append(tierGroupOrder, key)
			}
			tierGroups[key] = append(tierGroups[key], tier)
		}
		for _, groupKey := range tierGroupOrder {
			tiers := tierGroups[groupKey]
			first := tiers[0]
			bomSpecID, bomVariantID := miniOrderTierBOMSpecIdentity(first)
			specLabel := strings.TrimSpace(product.SpecLabel)
			option, hasOption := miniOrderBOMSpecOption(options, parentID, bomSpecID, bomVariantID)
			unit := product.InventoryUnit
			if hasOption {
				unit = option.InventoryUnit
			}
			if query.UsageCode != "product_order" && inventorydomain.IsLooseRoastedStock(product.ProductKind, unit) {
				continue
			}
			if bomSpecID > 0 {
				if hasOption {
					specLabel = strings.TrimSpace(option.SpecName)
				} else {
					specLabel = strings.TrimSpace(product.SKUName)
				}
			}
			if specLabel == "" && first.SpecG > 0 {
				specLabel = fmt.Sprintf("%dg", first.SpecG)
			}
			priceTiers := make([]map[string]any, 0, len(tiers))
			for _, tier := range tiers {
				priceTiers = append(priceTiers, map[string]any{
					"min_qty": tier.MinQty, "max_qty": tier.MaxQty, "unit_price": tier.UnitPrice,
					"sales_unit": tier.SalesUnit, "publication_id": tier.PublicationID,
				})
			}
			specRow := map[string]any{
				"product_id": product.ID, "sku_id": product.SKUID, "bom_spec_id": bomSpecID,
				"bom_variant_id": bomVariantID, "sku_code": product.SKUCode, "sku_name": product.SKUName,
				"spec_label": specLabel, "net_content_qty": product.NetContentQty,
				"net_content_unit": product.NetContentUnit, "inventory_unit": product.InventoryUnit,
				"sales_unit": first.SalesUnit, "spec_g": first.SpecG, "unit_bag_count": first.UnitBagCount,
				"unit_price": first.UnitPrice, "price_tiers": priceTiers, "available_qty": int64(0),
			}
			if hasOption {
				specRow["product_id"] = option.ParentProductID
				specRow["sku_id"] = option.ParentProductID
				specRow["bom_spec_id"] = option.BomSpecID
				specRow["bom_variant_id"] = option.BomVariantID
				if query.includesPurchaseProcessing() && option.PurchaseProcessing != nil {
					specRow["purchase_processing"] = option.PurchaseProcessing
				}
				specRow["spec_code"] = option.SpecCode
				specRow["spec_key"] = option.SpecKey
				specRow["spec_name"] = option.SpecName
				specRow["spec_label"] = option.SpecName
				specRow["inventory_unit"] = option.InventoryUnit
				specRow["is_default"] = option.IsDefault
				specRow["is_default_sku"] = option.IsDefault
				specRow["sort_order"] = option.SortOrder
				specRow["migration_state"] = option.MigrationState
				if option.IsDefault {
					state.row["default_bom_spec_id"] = option.BomSpecID
				}
			}
			state.specs = append(state.specs, specRow)
		}
	}
	out := make([]map[string]any, 0, len(families))
	for _, family := range families {
		if len(family.specs) > 0 {
			sort.SliceStable(family.specs, func(i, j int) bool {
				leftDefault, _ := family.specs[i]["is_default"].(bool)
				rightDefault, _ := family.specs[j]["is_default"].(bool)
				if leftDefault != rightDefault {
					return leftDefault
				}
				leftOrder, _ := family.specs[i]["sort_order"].(int)
				rightOrder, _ := family.specs[j]["sort_order"].(int)
				if leftOrder != rightOrder {
					return leftOrder < rightOrder
				}
				return fmt.Sprint(family.specs[i]["spec_label"]) < fmt.Sprint(family.specs[j]["spec_label"])
			})
			family.row["specs"] = family.specs
			out = append(out, family.row)
		}
	}
	return MiniDirectShipCatalog{CurrentCustomerID: query.CustomerID, Categories: categories, ProductFamilies: out, PriceTables: tables}
}

func miniOrderPriceTablePreviewFromSales(query MiniOrderPriceTablePreviewQuery, tables []MiniDirectShipPriceTable, products []salesapp.ProductOption, specOptions []salesapp.ProductBOMSpecOption) MiniOrderPriceTablePreview {
	options := miniOrderBOMSpecOptions(query.CustomerID, specOptions)
	tableByID := make(map[int64]MiniDirectShipPriceTable, len(tables))
	for _, table := range tables {
		tableByID[table.ID] = table
	}
	rows := make([]MiniOrderPriceTablePreviewRow, 0)
	for _, product := range products {
		parentID := product.ParentProductID
		if parentID <= 0 {
			parentID = product.ID
		}
		productName := strings.TrimSpace(product.CustomerProductDisplayName)
		if productName == "" {
			productName = strings.TrimSpace(product.ParentProductName)
		}
		if productName == "" {
			productName = strings.TrimSpace(product.Name)
		}
		for _, tier := range product.Tiers {
			bomSpecID, bomVariantID := miniOrderTierBOMSpecIdentity(tier)
			option, hasOption := miniOrderBOMSpecOption(options, parentID, bomSpecID, bomVariantID)
			specName := strings.TrimSpace(product.SpecLabel)
			sortOrder := 0
			isDefault := product.IsDefaultSKU
			if bomSpecID > 0 {
				specName = strings.TrimSpace(product.SKUName)
			}
			if hasOption {
				specName, sortOrder, isDefault = strings.TrimSpace(option.SpecName), option.SortOrder, option.IsDefault
			}
			if specName == "" && tier.SpecG > 0 {
				specName = fmt.Sprintf("%dg", tier.SpecG)
			}
			table := tableByID[tier.PublicationID]
			rows = append(rows, MiniOrderPriceTablePreviewRow{
				PublicationID: tier.PublicationID, TableName: table.TableName, VersionNo: table.VersionNo,
				ProductID: parentID, ProductName: productName, BomSpecID: bomSpecID, BomVariantID: bomVariantID,
				SpecName: specName, SalesUnit: tier.SalesUnit, MinQty: tier.MinQty, MaxQty: tier.MaxQty,
				UnitPrice: tier.UnitPrice, SortOrder: sortOrder, IsDefault: isDefault,
			})
		}
	}
	return MiniOrderPriceTablePreview{CurrentCustomerID: query.CustomerID, UsageCode: query.UsageCode, PriceTables: tables, Rows: rows}
}

func miniOrderQuantityRange(tier salesapp.ProductTierOption, unit string) string {
	low := max(1, math.Ceil(tier.MinQty))
	if tier.MaxQty == nil {
		return fmt.Sprintf("%.0f%s及以上", low, unit)
	}
	high := math.Floor(*tier.MaxQty)
	if high < low {
		return ""
	}
	if high == low {
		return fmt.Sprintf("%.0f%s", low, unit)
	}
	return fmt.Sprintf("%.0f–%.0f%s", low, high, unit)
}

func priceMiniDirectShipItems(items []MiniDirectShipItemCommand, products []salesapp.ProductOption, requireUniqueTier bool) ([]MiniDirectShipItemCommand, float64, error) {
	out := append([]MiniDirectShipItemCommand(nil), items...)
	total := float64(0)
	for idx := range out {
		item := &out[idx]
		found, hasSpec, hasUnit := false, false, false
		var ranges []string
		bestMin := float64(-1)
		for _, product := range products {
			if product.ID != item.ProductID && product.ParentProductID != item.ProductID {
				continue
			}
			for _, tier := range product.Tiers {
				tierBomSpecID, tierBomVariantID := miniOrderTierBOMSpecIdentity(tier)
				if item.BomSpecID > 0 {
					if tierBomSpecID != item.BomSpecID {
						continue
					}
					if item.BomVariantID > 0 && tierBomVariantID != item.BomVariantID {
						continue
					}
				} else if tier.SpecG != item.SpecG {
					continue
				}
				hasSpec = true
				if item.SalesUnit != "" && tier.SalesUnit != "" && !strings.EqualFold(item.SalesUnit, tier.SalesUnit) {
					continue
				}
				hasUnit = true
				qty := float64(item.Qty)
				if qty < tier.MinQty || tier.MaxQty != nil && qty > *tier.MaxQty {
					if tier.UnitPrice > 0 {
						if span := miniOrderQuantityRange(tier, item.SalesUnit); span != "" {
							ranges = append(ranges, span)
						}
					}
					continue
				}
				if requireUniqueTier && found {
					return nil, 0, fmt.Errorf("商品「%s」数量 %d 在代发价格表中命中多个档位，请核对数量区间和绑定版本", item.ProductName, item.Qty)
				}
				if requireUniqueTier && tier.UnitPrice <= 0 {
					return nil, 0, fmt.Errorf("商品「%s」数量 %d 对应的代发价格表单价无效", item.ProductName, item.Qty)
				}
				if tier.UnitPrice <= 0 || tier.MinQty < bestMin {
					continue
				}
				bestMin = tier.MinQty
				item.pricedPublicationID = tier.PublicationID
				item.UnitPrice = tier.UnitPrice
				item.SalesUnit = tier.SalesUnit
				item.LineAmount = float64(item.Qty) * tier.UnitPrice
				found = true
			}
		}
		if !found {
			switch {
			case !hasSpec:
				return nil, 0, fmt.Errorf("当前价格表没有「%s」这一规格的报价，请重新选择规格或联系负责人更新价格表", item.ProductName)
			case !hasUnit:
				return nil, 0, fmt.Errorf("「%s」的下单单位「%s」与价格表不一致，请重新选择商品规格", item.ProductName, item.SalesUnit)
			case len(ranges) > 0:
				return nil, 0, fmt.Errorf("「%s」本次选择了%d%s，当前价格表支持%s，请调整数量", item.ProductName, item.Qty, item.SalesUnit, strings.Join(ranges, "、"))
			default:
				return nil, 0, fmt.Errorf("「%s」在当前价格表中没有有效单价，请联系负责人核对价格表", item.ProductName)
			}
		}
		total += item.LineAmount
	}
	return out, total, nil
}

func (s *Service) ListMiniDirectShipRequests(ctx context.Context, query MiniDirectShipListQuery) (MiniDirectShipListResult, error) {
	query, err := normalizeMiniDirectShipListQuery(query)
	if err != nil {
		return MiniDirectShipListResult{}, err
	}
	repo, err := s.miniDirectShipRepository()
	if err != nil {
		return MiniDirectShipListResult{}, err
	}
	return repo.ListMiniDirectShipRequests(ctx, query)
}

func normalizeMiniDirectShipListQuery(query MiniDirectShipListQuery) (MiniDirectShipListQuery, error) {
	if query.CustomerID <= 0 {
		return MiniDirectShipListQuery{}, fmt.Errorf("customer required")
	}
	query.Q = strings.Join(strings.Fields(strings.TrimSpace(query.Q)), " ")
	query.ShippedFrom = strings.TrimSpace(query.ShippedFrom)
	query.ShippedTo = strings.TrimSpace(query.ShippedTo)
	var from, to time.Time
	var err error
	if query.ShippedFrom != "" {
		from, err = time.Parse("2006-01-02", query.ShippedFrom)
		if err != nil {
			return MiniDirectShipListQuery{}, fmt.Errorf("shipped_from invalid")
		}
	}
	if query.ShippedTo != "" {
		to, err = time.Parse("2006-01-02", query.ShippedTo)
		if err != nil {
			return MiniDirectShipListQuery{}, fmt.Errorf("shipped_to invalid")
		}
	}
	if !from.IsZero() && !to.IsZero() && from.After(to) {
		return MiniDirectShipListQuery{}, fmt.Errorf("shipment date range invalid")
	}
	if query.Page <= 0 {
		query.Page = 1
	}
	if query.Limit <= 0 {
		query.Limit = 50
	} else if query.Limit > 100 {
		query.Limit = 100
	}
	return query, nil
}

func (s *Service) GetMiniDirectShipRequest(ctx context.Context, customerID, requestID int64) (MiniDirectShipRequest, error) {
	if customerID <= 0 || requestID <= 0 {
		return MiniDirectShipRequest{}, fmt.Errorf("customer and request required")
	}
	repo, err := s.miniDirectShipRepository()
	if err != nil {
		return MiniDirectShipRequest{}, err
	}
	return repo.GetMiniDirectShipRequest(ctx, customerID, requestID)
}

func (s *Service) CancelMiniDirectShipRequest(ctx context.Context, customerID, requestID int64, actor string) (MiniDirectShipRequest, error) {
	if customerID <= 0 || requestID <= 0 {
		return MiniDirectShipRequest{}, fmt.Errorf("customer and request required")
	}
	repo, err := s.miniDirectShipRepository()
	if err != nil {
		return MiniDirectShipRequest{}, err
	}
	return repo.CancelMiniDirectShipRequest(ctx, customerID, requestID, strings.TrimSpace(actor))
}

func (s *Service) ListCustomerCentralInventory(ctx context.Context, query CustomerInventoryListQuery) (CustomerInventoryListResult, error) {
	query, err := normalizeCustomerInventoryListQuery(query)
	if err != nil {
		return CustomerInventoryListResult{}, err
	}
	repo, err := s.miniDirectShipRepository()
	if err != nil {
		return CustomerInventoryListResult{}, err
	}
	var rows []CustomerInventorySummary
	if query.BoundVirtualOnly {
		bound, ok := repo.(CustomerBoundInventoryRepository)
		if !ok {
			return CustomerInventoryListResult{}, fmt.Errorf("customer inventory scope unavailable")
		}
		rows, err = bound.ListCustomerBoundVirtualInventory(ctx, query.CustomerID)
	} else {
		rows, err = repo.ListCustomerCentralInventory(ctx, query.CustomerID)
	}
	if err != nil {
		return CustomerInventoryListResult{}, err
	}
	return customerInventoryListResult(rows, query), nil
}

func normalizeCustomerInventoryListQuery(query CustomerInventoryListQuery) (CustomerInventoryListQuery, error) {
	if query.CustomerID <= 0 {
		return CustomerInventoryListQuery{}, fmt.Errorf("customer required")
	}
	query.Q = normalizedCustomerInventorySearch(query.Q)
	if query.LegacyAll {
		query.Page = 1
		query.Limit = 0
		return query, nil
	}
	if query.Page <= 0 {
		query.Page = 1
	}
	if query.Limit <= 0 {
		query.Limit = 20
	} else if query.Limit > 100 {
		query.Limit = 100
	}
	return query, nil
}

func customerInventoryListResult(rows []CustomerInventorySummary, query CustomerInventoryListQuery) CustomerInventoryListResult {
	filtered := make([]CustomerInventorySummary, 0, len(rows))
	for _, row := range rows {
		if query.Q != "" && !strings.Contains(normalizedCustomerInventorySearch(row.ProductName), query.Q) {
			continue
		}
		filtered = append(filtered, row)
	}
	total := len(filtered)
	if query.LegacyAll {
		limit := total
		if limit <= 0 {
			limit = 1
		}
		totalPages := 0
		if total > 0 {
			totalPages = 1
		}
		return CustomerInventoryListResult{
			Rows: filtered, Total: total, Page: 1, Limit: limit, TotalPages: totalPages,
		}
	}
	totalPages := 0
	if total > 0 {
		totalPages = (total + query.Limit - 1) / query.Limit
		if query.Page > totalPages {
			query.Page = totalPages
		}
	} else {
		query.Page = 1
	}
	offset := (query.Page - 1) * query.Limit
	end := offset + query.Limit
	if end > total {
		end = total
	}
	return CustomerInventoryListResult{
		Rows:       append([]CustomerInventorySummary(nil), filtered[offset:end]...),
		Total:      total,
		Page:       query.Page,
		Limit:      query.Limit,
		TotalPages: totalPages,
		HasNext:    query.Page < totalPages,
	}
}

func normalizedCustomerInventorySearch(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(value)), ""))
}

func (s *Service) ListCustomerCentralInventoryBatches(ctx context.Context, query CustomerInventoryBatchQuery) ([]CustomerInventoryBatch, error) {
	if query.CustomerID <= 0 || query.ProductID <= 0 {
		return nil, fmt.Errorf("customer and product required")
	}
	if query.BomSpecID < 0 || query.BomVariantID < 0 || query.SpecG < 0 {
		return nil, fmt.Errorf("spec invalid")
	}
	canonical := query.BomSpecID > 0 || query.BomVariantID > 0
	if canonical {
		if query.BomSpecID <= 0 || query.SpecG > 0 {
			return nil, fmt.Errorf("bom spec invalid")
		}
		query.SpecG = 0
	} else if query.SpecG <= 0 {
		return nil, fmt.Errorf("spec required")
	}
	repo, err := s.miniDirectShipRepository()
	if err != nil {
		return nil, err
	}
	return repo.ListCustomerCentralInventoryBatches(ctx, query)
}

func (s *Service) ListCustomerAssetInventory(ctx context.Context, query CustomerAssetInventoryQuery) ([]CustomerAssetInventory, error) {
	if query.CustomerID <= 0 {
		return nil, fmt.Errorf("customer required")
	}
	query.InventoryType = strings.TrimSpace(query.InventoryType)
	if query.InventoryType != "" && query.InventoryType != "finished_product" && query.InventoryType != "raw_material" && query.InventoryType != "green_bean" && query.InventoryType != "packaging" && query.InventoryType != "semi_finished" {
		return nil, fmt.Errorf("inventory type invalid")
	}
	query.Q = strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(query.Q)), ""))
	repo, err := s.miniDirectShipRepository()
	if err != nil {
		return nil, err
	}
	assets, ok := repo.(CustomerAssetInventoryRepository)
	if !ok {
		return nil, fmt.Errorf("customer asset inventory unavailable")
	}
	return assets.ListCustomerAssetInventory(ctx, query)
}

func (s *Service) ListCustomerPendingInbound(ctx context.Context, customerID int64) ([]CustomerPendingInbound, error) {
	if customerID <= 0 {
		return nil, fmt.Errorf("customer required")
	}
	reader, ok := s.repo.(interface {
		ListCustomerPendingInbound(context.Context, int64) ([]CustomerPendingInbound, error)
	})
	if !ok {
		return nil, fmt.Errorf("customer pending receipts unavailable")
	}
	return reader.ListCustomerPendingInbound(ctx, customerID)
}

func (s *Service) ListCustomerAssetInventoryLedger(ctx context.Context, query CustomerAssetInventoryLedgerQuery) ([]CustomerAssetInventoryLedgerEntry, error) {
	if query.CustomerID <= 0 || query.ItemID <= 0 {
		return nil, fmt.Errorf("customer and item required")
	}
	query.InventoryType = strings.TrimSpace(query.InventoryType)
	if query.InventoryType != "finished_product" && query.InventoryType != "raw_material" && query.InventoryType != "green_bean" && query.InventoryType != "packaging" && query.InventoryType != "semi_finished" {
		return nil, fmt.Errorf("inventory type invalid")
	}
	if query.Limit <= 0 {
		query.Limit = 100
	} else if query.Limit > 200 {
		query.Limit = 200
	}
	repo, err := s.miniDirectShipRepository()
	if err != nil {
		return nil, err
	}
	assets, ok := repo.(CustomerAssetInventoryRepository)
	if !ok {
		return nil, fmt.Errorf("customer asset inventory unavailable")
	}
	return assets.ListCustomerAssetInventoryLedger(ctx, query)
}

func normalizeMiniDirectShipCommand(cmd MiniDirectShipCommand, requireIdempotency bool) (MiniDirectShipCommand, error) {
	if cmd.CustomerID <= 0 {
		return MiniDirectShipCommand{}, fmt.Errorf("customer required")
	}
	cmd.FulfillmentMode = strings.TrimSpace(cmd.FulfillmentMode)
	if cmd.FulfillmentMode != "" && cmd.FulfillmentMode != "stock" && cmd.FulfillmentMode != "on_demand" {
		return MiniDirectShipCommand{}, fmt.Errorf("代发场景无效")
	}
	if cmd.DeliveryMode != "" && cmd.DeliveryMode != "ship" && cmd.DeliveryMode != "customer_stock" {
		return MiniDirectShipCommand{}, fmt.Errorf("交付方式无效")
	}
	cmd.IdempotencyKey = strings.TrimSpace(cmd.IdempotencyKey)
	cmd.UsageCode = strings.TrimSpace(cmd.UsageCode)
	if cmd.UsageCode == "" {
		cmd.UsageCode = "direct_ship"
	}
	if cmd.UsageCode != "direct_ship" && cmd.UsageCode != "product_order" {
		return MiniDirectShipCommand{}, fmt.Errorf("invalid customer order usage")
	}
	if cmd.UsageCode == "product_order" && cmd.FulfillmentMode != "" {
		return MiniDirectShipCommand{}, fmt.Errorf("商品下单不能使用代发场景")
	}
	if cmd.UsageCode == "direct_ship" && (cmd.DeliveryMode != "" || cmd.DeliveryWarehouseCode != "") {
		return MiniDirectShipCommand{}, fmt.Errorf("代发不能设置销售留厂交付方式")
	}
	if cmd.SourceEntitlementID < 0 || cmd.SourceEntitlementID > 0 && (cmd.PhysicalStockOnly || cmd.FulfillmentMode != "stock" || cmd.UsageCode != "direct_ship" || len(cmd.Items) != 1) {
		return MiniDirectShipCommand{}, fmt.Errorf("待入库预订须使用一项库存代发商品")
	}
	if cmd.PhysicalStockOnly && (cmd.FulfillmentMode != "stock" || cmd.UsageCode != "direct_ship" || len(cmd.Items) != 1 || cmd.Items[0].BomSpecID <= 0) {
		return MiniDirectShipCommand{}, fmt.Errorf("从库存发起的代发场景只支持一个成品规格")
	}
	cmd.PriceQuoteToken = strings.TrimSpace(cmd.PriceQuoteToken)
	orderDate, err := normalizeCustomerOrderDate(cmd.OrderDate, time.Now())
	if err != nil {
		return MiniDirectShipCommand{}, err
	}
	cmd.OrderDate = orderDate.Format("2006-01-02")
	if requireIdempotency && cmd.IdempotencyKey == "" {
		return MiniDirectShipCommand{}, fmt.Errorf("idempotency_key required")
	}
	if len(cmd.IdempotencyKey) > 160 {
		return MiniDirectShipCommand{}, fmt.Errorf("idempotency_key too long")
	}
	cmd.RecipientName = compactMiniDirectShipText(cmd.RecipientName)
	cmd.RecipientPhone = strings.TrimSpace(cmd.RecipientPhone)
	cmd.Province = compactMiniDirectShipText(cmd.Province)
	cmd.City = compactMiniDirectShipText(cmd.City)
	cmd.District = compactMiniDirectShipText(cmd.District)
	cmd.DetailAddress = compactMiniDirectShipText(cmd.DetailAddress)
	cmd.RecipientCompany = compactMiniDirectShipText(cmd.RecipientCompany)
	cmd.Note = strings.TrimSpace(cmd.Note)
	cmd.Actor = strings.TrimSpace(cmd.Actor)
	retainedPurchase := cmd.UsageCode == "product_order" && cmd.DeliveryMode == "customer_stock"
	if !retainedPurchase && cmd.RecipientName == "" {
		return MiniDirectShipCommand{}, fmt.Errorf("recipient_name required")
	}
	if !retainedPurchase && cmd.RecipientPhone == "" {
		return MiniDirectShipCommand{}, fmt.Errorf("recipient_phone required")
	}
	if !retainedPurchase && cmd.DetailAddress == "" {
		return MiniDirectShipCommand{}, fmt.Errorf("detail_address required")
	}
	for _, item := range cmd.Items {
		if item.PurchaseProcessing == nil {
			continue
		}
		if cmd.UsageCode != "product_order" || cmd.FulfillmentMode != "" || cmd.DeliveryMode == "customer_stock" {
			return cmd, fmt.Errorf("购豆加工请从商品下单选择订单交付")
		}
		if item.PurchaseProcessing.Processed <= 0 || item.PurchaseProcessing.Processed > item.Qty || item.PurchaseProcessing.TargetVariantID <= 0 {
			return cmd, fmt.Errorf("请核对加工数量和挂耳规格")
		}
	}
	items, err := normalizeMiniDirectShipItems(cmd.Items)
	if err != nil {
		return MiniDirectShipCommand{}, err
	}
	cmd.Items = items
	return cmd, nil
}

func normalizeMiniDirectShipItems(items []MiniDirectShipItemCommand) ([]MiniDirectShipItemCommand, error) {
	if len(items) == 0 {
		return nil, fmt.Errorf("items required")
	}
	out := make([]MiniDirectShipItemCommand, 0, len(items))
	byKey := make(map[string]int, len(items))
	for _, item := range items {
		if item.ProductID <= 0 {
			return nil, fmt.Errorf("product required")
		}
		canonicalBOMSpec := item.BomSpecID > 0 || item.BomVariantID > 0
		if canonicalBOMSpec {
			if item.BomSpecID <= 0 {
				return nil, fmt.Errorf("bom_spec_id required")
			}
			if item.SpecG > 0 {
				return nil, fmt.Errorf("canonical BOM spec must not use spec_g")
			}
		} else if item.SpecG <= 0 {
			return nil, fmt.Errorf("spec required")
		}
		if item.Qty <= 0 {
			return nil, fmt.Errorf("quantity required")
		}
		// Names and codes are response snapshots, never trusted from the mini
		// client when reserving stock.
		item.ProcessingQuote = nil
		item.MaterialUnitWeightG = nil
		item.MaterialItemWeightG = nil
		item.LogisticsUnitWeightG = nil
		item.LogisticsItemWeightG = nil
		item.WeightSnapshotJSON = ""
		item.ProductName = ""
		item.SKUCode = ""
		item.SpecLabel = ""
		item.BomSpecKey = strings.TrimSpace(item.BomSpecKey)
		item.InventoryUnit = strings.TrimSpace(item.InventoryUnit)
		item.SalesUnit = strings.TrimSpace(item.SalesUnit)
		key := fmt.Sprintf("%d:legacy:%d", item.ProductID, item.SpecG)
		if canonicalBOMSpec {
			key = fmt.Sprintf("%d:bom_spec:%d", item.ProductID, item.BomSpecID)
		}
		if idx, ok := byKey[key]; ok {
			if canonicalBOMSpec && out[idx].BomVariantID > 0 && item.BomVariantID > 0 && out[idx].BomVariantID != item.BomVariantID {
				return nil, fmt.Errorf("bom_variant_id mismatch for BOM spec")
			}
			if canonicalBOMSpec && out[idx].BomVariantID == 0 {
				out[idx].BomVariantID = item.BomVariantID
			}
			if out[idx].PurchaseProcessing != nil || item.PurchaseProcessing != nil {
				return nil, fmt.Errorf("同一豆款规格请合并为一行，填写购买总数及其中的加工数量")
			}
			out[idx].Qty += item.Qty
			continue
		}
		byKey[key] = len(out)
		out = append(out, item)
	}
	return out, nil
}

func compactMiniDirectShipText(value string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
}

func MiniFulfillmentFeeCommand(cmd MiniDirectShipCommand) FulfillmentFeeQuoteCommand {
	return miniFulfillmentFeeCommand(cmd)
}
func miniFulfillmentFeeCommand(cmd MiniDirectShipCommand) FulfillmentFeeQuoteCommand {
	out := FulfillmentFeeQuoteCommand{FreightOverride: cmd.FreightOverride, EmployeeAdjustment: cmd.EmployeeAdjustment, CustomerID: cmd.CustomerID, FulfillmentMode: cmd.FulfillmentMode, Province: cmd.Province, City: cmd.City, District: cmd.District}
	if cmd.UsageCode == "product_order" && out.FulfillmentMode == "" {
		out.FulfillmentMode = "sale"
	}
	for _, i := range cmd.Items {
		out.Items = append(out.Items, FulfillmentFeeItem{PurchaseProcessing: i.PurchaseProcessing, ProductID: i.ProductID, BomSpecID: i.BomSpecID, BomVariantID: i.BomVariantID, SpecG: i.SpecG, Qty: i.Qty})
	}
	return out
}
