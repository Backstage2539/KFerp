package sales

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	freightdomain "orderapp/internal/domain/freight"
	pdfinfra "orderapp/internal/infrastructure/pdf"
	freightpg "orderapp/internal/infrastructure/postgres/freight"
	"orderapp/internal/infrastructure/postgres/orderweight"
	productionpg "orderapp/internal/infrastructure/postgres/production"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	salesapp "orderapp/internal/application/sales"
	salesdomain "orderapp/internal/domain/sales"
	postgresinfra "orderapp/internal/infrastructure/postgres"
	"orderapp/internal/infrastructure/postgres/orderbeans"
	"orderapp/internal/infrastructure/postgres/orderconfirmation"
	resolutionpg "orderapp/internal/infrastructure/postgres/orderresolution"
	"orderapp/internal/infrastructure/postgres/receipts"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	applyingFinanceOrder int64 // Set only on the transaction-local review copy.
	returnCustomerID     int64 // Request-local order scope for the shared shipping return file.
	// Set only on the request-local copy used to read a scoped order catalog.
	entryCustomerID          int64
	entryPublicationIDs      []int64
	orderTx                  pgx.Tx
	allowZeroSamplePrice     bool
	pool                     *pgxpool.Pool
	schema                   string
	assetDir                 string
	renderer                 SalesOrderPDFRenderer
	deliveryNoteRenderer     DeliveryNotePDFRenderer
	deliveryNoteAssetWriter  func(path string, data []byte) error
	combinedSalesRenderer    CombinedSalesOrderPDFRenderer
	combinedDeliveryRenderer CombinedDeliveryNotePDFRenderer
}

type SalesOrderPDFRenderer interface {
	Render(snapshot salesdomain.SalesOrderSnapshot) ([]byte, error)
	RenderPreview(snapshot salesdomain.SalesOrderSnapshot) ([]byte, error)
	RenderPNG(snapshot salesdomain.SalesOrderSnapshot) ([]byte, error)
}

type DeliveryNotePDFRenderer interface {
	Render(snapshot salesdomain.DeliveryNoteSnapshot) ([]byte, error)
	RenderPreview(snapshot salesdomain.DeliveryNoteSnapshot) ([]byte, error)
	RenderPNG(snapshot salesdomain.DeliveryNoteSnapshot) ([]byte, error)
}

type CombinedSalesOrderPDFRenderer interface {
	RenderCombinedSalesOrder(snapshot salesdomain.CombinedSalesOrderSnapshot) ([]byte, error)
	RenderCombinedSalesOrderPreview(snapshot salesdomain.CombinedSalesOrderSnapshot) ([]byte, error)
	RenderCombinedSalesOrderPNG(snapshot salesdomain.CombinedSalesOrderSnapshot) ([]byte, error)
}

type CombinedDeliveryNotePDFRenderer interface {
	RenderCombinedDeliveryNote(snapshot salesdomain.CombinedDeliveryNoteSnapshot) ([]byte, error)
	RenderCombinedDeliveryNotePreview(snapshot salesdomain.CombinedDeliveryNoteSnapshot) ([]byte, error)
}

type RepositoryOption func(*Repository)

func WithSalesOrderAssetDir(assetDir string) RepositoryOption {
	return func(r *Repository) {
		r.assetDir = assetDir
	}
}

func WithSalesOrderRenderer(renderer SalesOrderPDFRenderer) RepositoryOption {
	return func(r *Repository) {
		r.renderer = renderer
	}
}

func NewRepository(pool *pgxpool.Pool, schema string, opts ...RepositoryOption) Repository {
	repo := Repository{pool: pool, schema: schema, assetDir: "/app/data/assets"}
	for _, opt := range opts {
		opt(&repo)
	}
	if repo.renderer == nil {
		renderer := pdfinfra.SalesOrderRenderer{AssetBaseDir: repo.assetDir}
		repo.renderer = renderer
		repo.combinedSalesRenderer = renderer
	}
	if repo.deliveryNoteRenderer == nil {
		renderer := pdfinfra.DeliveryNoteRenderer{AssetBaseDir: repo.assetDir}
		repo.deliveryNoteRenderer = renderer
		repo.combinedDeliveryRenderer = renderer
	}
	if repo.combinedSalesRenderer == nil {
		repo.combinedSalesRenderer = pdfinfra.SalesOrderRenderer{AssetBaseDir: repo.assetDir}
	}
	if repo.combinedDeliveryRenderer == nil {
		repo.combinedDeliveryRenderer = pdfinfra.DeliveryNoteRenderer{AssetBaseDir: repo.assetDir}
	}
	return repo
}

func lookupDefaultStatusID(ctx context.Context, tx pgx.Tx, schema, table string, names ...string) int64 {
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		var id int64
		q := fmt.Sprintf("SELECT id FROM %s.%s WHERE name=$1 ORDER BY id LIMIT 1", schema, table)
		if err := tx.QueryRow(ctx, q, name).Scan(&id); err == nil && id > 0 {
			return id
		}
	}
	return 0
}

type smallBatchPriceRule struct {
	Enabled     bool    `json:"enabled"`
	ThresholdLB float64 `json:"threshold_lb"`
	TierMinLB   float64 `json:"tier_min_lb"`
	TierMaxLB   float64 `json:"tier_max_lb"`
}

type directShipCapabilityConfig struct {
	SmallBatchPriceRule smallBatchPriceRule `json:"small_batch_price_rule"`
}

func (r Repository) customerDirectShipSmallBatchPriceRuleTx(ctx context.Context, tx pgx.Tx, customerID int64) smallBatchPriceRule {
	if customerID <= 0 {
		return smallBatchPriceRule{}
	}
	var hasCapabilities bool
	if err := tx.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, fmt.Sprintf("%s.customer_service_capabilities", r.schema)).Scan(&hasCapabilities); err != nil || !hasCapabilities {
		return smallBatchPriceRule{}
	}
	var raw []byte
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT config_json
		FROM %s.customer_service_capabilities
		WHERE customer_id=$1 AND capability_code='direct_ship' AND enabled=true
	`, r.schema), customerID).Scan(&raw)
	if err != nil {
		return smallBatchPriceRule{}
	}
	var config directShipCapabilityConfig
	if err := json.Unmarshal(raw, &config); err != nil {
		return smallBatchPriceRule{}
	}
	return normalizeSmallBatchPriceRule(config.SmallBatchPriceRule)
}

func normalizeSmallBatchPriceRule(rule smallBatchPriceRule) smallBatchPriceRule {
	if !rule.Enabled {
		return smallBatchPriceRule{}
	}
	if rule.ThresholdLB <= 0 {
		rule.ThresholdLB = 14
	}
	if rule.TierMinLB <= 0 {
		rule.TierMinLB = 15
	}
	if rule.TierMaxLB <= 0 {
		rule.TierMaxLB = 28
	}
	return rule
}

func normalizeOrderItemDiscountType(value string) string {
	switch strings.TrimSpace(strings.ToLower(value)) {
	case "amount", "fixed", "minus":
		return "amount"
	case "unit_amount", "unit", "unit_discount", "per_unit", "unit_price":
		return "unit_amount"
	case "percent", "discount":
		return "percent"
	case "free":
		return "free"
	default:
		return ""
	}
}

type orderDiscountItem struct {
	productKind   string
	salesUnit     string
	quantityBasis string
	specG         int64
	units         int64
}

func orderItemUnitDiscountUnits(item orderDiscountItem, retailOrder bool) float64 {
	units := item.units
	if units <= 0 {
		return 0
	}
	if strings.TrimSpace(item.quantityBasis) == "sales_spec_count" {
		return float64(units)
	}
	if item.productKind == "drip_bag" || item.salesUnit == "bag" || item.salesUnit == "box" {
		return float64(units)
	}
	if retailOrder {
		return float64(units)
	}
	if item.specG <= 0 {
		return float64(units)
	}
	return float64(item.specG*units) / wholesaleDisplayUnitG(item.specG)
}

func orderManualPriceLineTotal(unitPrice float64, item orderDiscountItem, retailOrder bool) float64 {
	if unitPrice <= 0 || item.units <= 0 {
		return 0
	}
	if strings.TrimSpace(item.quantityBasis) == "sales_spec_count" || item.productKind == "drip_bag" || retailOrder {
		return unitPrice * float64(item.units)
	}
	return wholesaleLineTotalFromDisplayUnit(unitPrice, item.specG, item.units)
}

func applyOrderItemDiscount(baseLineTotal float64, discountType string, discountValue float64, discountUnits ...float64) (float64, float64) {
	baseLineTotal = maxFloat(baseLineTotal, 0)
	discountValue = maxFloat(discountValue, 0)
	if baseLineTotal <= 0 {
		return 0, 0
	}
	unitCount := 1.0
	if len(discountUnits) > 0 {
		unitCount = maxFloat(discountUnits[0], 0)
	}
	switch normalizeOrderItemDiscountType(discountType) {
	case "free":
		return baseLineTotal, 0
	case "amount":
		discountAmount := minFloat(discountValue, baseLineTotal)
		return discountAmount, maxFloat(baseLineTotal-discountAmount, 0)
	case "unit_amount":
		discountAmount := minFloat(discountValue*unitCount, baseLineTotal)
		return discountAmount, maxFloat(baseLineTotal-discountAmount, 0)
	case "percent":
		rate := minFloat(discountValue, 100)
		lineTotal := baseLineTotal * rate / 100
		return maxFloat(baseLineTotal-lineTotal, 0), maxFloat(lineTotal, 0)
	default:
		return 0, baseLineTotal
	}
}

func validateCustomerAliasPublishedPrice(customerProductAliasID int64, priceOverride bool, unitPrice float64) error {
	if customerProductAliasID <= 0 || priceOverride || unitPrice > 0 {
		return nil
	}
	return fmt.Errorf("customer product price unpublished")
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func minFloat(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func (r Repository) orderFulfillmentMarkersTx(ctx context.Context, tx pgx.Tx, customerID int64) (string, string) {
	if customerID <= 0 {
		return "", "finished_goods"
	}
	var hasBindingTable bool
	if err := tx.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, fmt.Sprintf("%s.customer_erp_user_bindings", r.schema)).Scan(&hasBindingTable); err != nil || !hasBindingTable {
		return "", "finished_goods"
	}
	var ok bool
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT EXISTS (
			SELECT 1
			FROM %[1]s.customer_erp_user_bindings b
			JOIN %[1]s.company_employees e ON e.id=b.employee_id
			LEFT JOIN %[1]s.employee_login_passwords lp ON lp.employee_id=e.id
			JOIN %[1]s.customer_portal_profiles p ON p.customer_id=b.customer_id AND p.enabled=true
			WHERE b.customer_id=$1
			  AND b.status='active'
			  AND e.active=true
			  AND e.account_type='channel_customer'
			  AND COALESCE(lp.login_disabled,false)=false
			  AND (
			      p.capability_template_key IN ('processing_fulfillment','public_sku_direct_ship','channel_direct_ship')
			      OR EXISTS (
			          SELECT 1 FROM %[1]s.customer_capability_templates active_template
			          WHERE active_template.template_key=p.capability_template_key
			            AND active_template.active=true
			            AND (jsonb_array_length(active_template.erp_permissions)>0 OR jsonb_array_length(active_template.erp_view_keys)>0)
			      )
			  )
		)
	`, r.schema), customerID).Scan(&ok)
	if err != nil || !ok {
		return "", "finished_goods"
	}
	return "product_order", "finished_goods"
}

func resolveOrderFulfillmentMarkers(existingPortalServiceCode, existingSourceWarehouse, detectedPortalServiceCode, detectedSourceWarehouse string) (string, string) {
	existingPortalServiceCode = strings.TrimSpace(existingPortalServiceCode)
	existingSourceWarehouse = strings.TrimSpace(existingSourceWarehouse)
	detectedPortalServiceCode = strings.TrimSpace(detectedPortalServiceCode)
	detectedSourceWarehouse = strings.TrimSpace(detectedSourceWarehouse)
	if detectedSourceWarehouse == "" {
		detectedSourceWarehouse = "finished_goods"
	}
	if detectedPortalServiceCode == "" {
		return "", detectedSourceWarehouse
	}
	if existingPortalServiceCode != "" {
		if existingSourceWarehouse == "" {
			existingSourceWarehouse = detectedSourceWarehouse
		}
		return existingPortalServiceCode, existingSourceWarehouse
	}
	return detectedPortalServiceCode, detectedSourceWarehouse
}

func orderPaidStatusRequiresPaymentMethod(statusName string) bool {
	statusName = strings.TrimSpace(statusName)
	return strings.Contains(statusName, "预付款") || strings.Contains(statusName, "已付款") || strings.Contains(statusName, "已收款") || strings.Contains(statusName, "已支付")
}

func normalizeOrderPaymentMethodForStatusTx(ctx context.Context, tx pgx.Tx, schema string, payStatusID int64, raw string) (string, error) {
	method := strings.TrimSpace(raw)
	if payStatusID <= 0 {
		return "", nil
	}
	var statusName string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(name,'') FROM %s.pay_statuses WHERE id=$1`, schema), payStatusID).Scan(&statusName); err != nil {
		return "", fmt.Errorf("invalid pay_status_id")
	}
	if orderPaidStatusRequiresPaymentMethod(statusName) {
		if method == "" {
			return "", fmt.Errorf("payment_method required")
		}
		return method, nil
	}
	return "", nil
}

func lookupStatusName(ctx context.Context, tx pgx.Tx, schema, table string, statusID int64) (string, error) {
	if statusID <= 0 {
		return "", nil
	}
	var statusName string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(name,'') FROM %s.%s WHERE id=$1`, schema, table), statusID).Scan(&statusName); err != nil {
		return "", err
	}
	return strings.TrimSpace(statusName), nil
}

func orderPaidStatusRequiresReceipt(statusName string) bool {
	statusName = strings.TrimSpace(statusName)
	return strings.Contains(statusName, "已收款")
}

func orderShippedStatusRequiresLogistics(statusName string) bool {
	statusName = strings.TrimSpace(statusName)
	return strings.Contains(statusName, "已发货")
}

func validateOrderFulfillmentRequirementsTx(ctx context.Context, tx pgx.Tx, schema string, payStatusID, shipStatusID int64, logisticsCompanyID, logisticsProductID int64, paymentGoodsAmount, paymentShippingAmount float64, paymentVoucherAssetID int64, shipMethods ...string) error {
	shipMethod := ""
	if len(shipMethods) > 0 {
		shipMethod = shipMethods[0]
	}
	return validateOrderFulfillmentWithPaymentPolicyTx(ctx, tx, schema, payStatusID, shipStatusID, logisticsCompanyID, logisticsProductID, paymentGoodsAmount, paymentShippingAmount, paymentVoucherAssetID, shipMethod, false, false)
}

func validateOrderFulfillmentWithPaymentPolicyTx(ctx context.Context, tx pgx.Tx, schema string, payStatusID, shipStatusID, logisticsCompanyID, logisticsProductID int64, paymentGoodsAmount, paymentShippingAmount float64, paymentVoucherAssetID int64, shipMethod string, freeSample, zeroGoodsSample bool) error {
	shipStatusName, err := lookupStatusName(ctx, tx, schema, "ship_statuses", shipStatusID)
	if err != nil {
		return fmt.Errorf("invalid ship_status_id")
	}
	if orderShippedStatusRequiresLogistics(shipStatusName) && !salesdomain.IsNonCourierShipMethod(shipMethod) {
		if logisticsCompanyID <= 0 {
			return fmt.Errorf("logistics_company_id required")
		}
		if logisticsProductID <= 0 {
			return fmt.Errorf("logistics_product_id required")
		}
		var ok bool
		q := fmt.Sprintf(`
			SELECT EXISTS (
				SELECT 1
				FROM %s.logistics_products p
				JOIN %s.logistics_companies c ON c.id=p.company_id
				WHERE p.id=$1 AND c.id=$2 AND p.active=true AND c.active=true
			)
		`, schema, schema)
		if err := tx.QueryRow(ctx, q, logisticsProductID, logisticsCompanyID).Scan(&ok); err != nil || !ok {
			return fmt.Errorf("invalid logistics product")
		}
	} else {
		logisticsCompanyID = 0
		logisticsProductID = 0
	}
	_ = logisticsCompanyID
	_ = logisticsProductID

	payStatusName, err := lookupStatusName(ctx, tx, schema, "pay_statuses", payStatusID)
	if err != nil {
		return fmt.Errorf("invalid pay_status_id")
	}
	if orderPaidStatusRequiresReceipt(payStatusName) && !freeSample {
		if paymentGoodsAmount < 0 || paymentGoodsAmount == 0 && !(zeroGoodsSample && paymentShippingAmount > 0) {
			return fmt.Errorf("payment_goods_amount required")
		}
		if paymentShippingAmount < 0 {
			return fmt.Errorf("invalid payment_shipping_amount")
		}
		if paymentVoucherAssetID <= 0 {
			return fmt.Errorf("payment_voucher_asset_id required")
		}
		var ok bool
		q := fmt.Sprintf(`SELECT EXISTS (SELECT 1 FROM %s.sales_order_assets WHERE id=$1 AND kind='payment_voucher')`, schema)
		if err := tx.QueryRow(ctx, q, paymentVoucherAssetID).Scan(&ok); err != nil || !ok {
			return fmt.Errorf("invalid payment_voucher_asset_id")
		}
	}
	return nil
}

func smallBatchTierQuantity(specG int64, qtyLb float64, rule smallBatchPriceRule) (int64, bool) {
	rule = normalizeSmallBatchPriceRule(rule)
	if !rule.Enabled || specG <= 0 || qtyLb <= 0 || qtyLb >= rule.ThresholdLB {
		return 0, false
	}
	targetUnits := int64(math.Ceil(rule.TierMinLB * 454.0 / float64(specG)))
	if targetUnits < 1 {
		targetUnits = 1
	}
	return targetUnits, true
}

func resolveOrderResponsibleParty(ctx context.Context, tx pgx.Tx, schema string, customerID int64) (string, int64, string, error) {
	if customerID <= 0 {
		return "", 0, "", fmt.Errorf("customer_id required")
	}
	var responsibleID int64
	var responsibleName string
	q := fmt.Sprintf(`
		SELECT COALESCE(c.responsible_employee_id,0), COALESCE(e.name,'')
		FROM %s.customers c
		LEFT JOIN %s.company_employees e ON e.id=c.responsible_employee_id
			AND e.active=true
			AND (e.account_type='internal_employee' OR COALESCE(e.account_type,'')='')
		WHERE c.id=$1 AND c.active=true
	`, schema, schema)
	if err := tx.QueryRow(ctx, q, customerID).Scan(&responsibleID, &responsibleName); err != nil {
		return "", 0, "", fmt.Errorf("customer not found")
	}
	if responsibleID <= 0 {
		return "", 0, "", fmt.Errorf("customer responsible employee required")
	}
	responsibleName = strings.TrimSpace(responsibleName)
	if responsibleName == "" {
		return "", 0, "", fmt.Errorf("customer responsible employee not found")
	}
	return "employee", responsibleID, responsibleName, nil
}

func orderResponsiblePartyFallback(cmd salesapp.SaveOrderCommand, err error) (string, int64, string, bool) {
	if err == nil || !cmd.AllowResponsibleEmployeeFallback || cmd.FallbackResponsibleEmployeeID <= 0 {
		return "", 0, "", false
	}
	message := strings.TrimSpace(err.Error())
	if message != "customer responsible employee required" && message != "customer responsible employee not found" {
		return "", 0, "", false
	}
	name := strings.TrimSpace(cmd.FallbackResponsibleEmployeeName)
	if name == "" {
		return "", 0, "", false
	}
	return "employee", cmd.FallbackResponsibleEmployeeID, name, true
}

func wholesaleDisplayUnitG(specG int64) float64 {
	if specG >= 1000 {
		return 1000
	}
	return 454
}

func wholesaleDisplayUnitPriceFromLb(pricePerLb float64, specG int64) float64 {
	unitG := wholesaleDisplayUnitG(specG)
	price := pricePerLb * unitG / 454.0
	if unitG == 1000 {
		return math.Round(price)
	}
	return price
}

func wholesaleLineTotalFromDisplayUnit(unitPrice float64, specG int64, units int64) float64 {
	return unitPrice * (float64(specG*units) / wholesaleDisplayUnitG(specG))
}

func wholesaleLineTotalFromPriceUnit(unitPrice float64, specG int64, units int64, unitG float64) float64 {
	if unitPrice <= 0 || specG <= 0 || units <= 0 {
		return 0
	}
	if unitG <= 0 {
		unitG = wholesaleDisplayUnitG(specG)
	}
	return unitPrice * (float64(specG*units) / unitG)
}

func publishedPricingLineTotal(pricing orderbeans.PublishedPricing, specG int64, units int64) float64 {
	if pricing.UnitPrice <= 0 || units <= 0 {
		return 0
	}
	if strings.TrimSpace(pricing.QuantityBasis) == "sales_spec_count" {
		return pricing.UnitPrice * float64(units)
	}
	return wholesaleLineTotalFromPriceUnit(pricing.UnitPrice, specG, units, pricing.UnitG)
}

func wholesaleTierQuantityForSpec(specG int64, units int64) float64 {
	if specG >= 1000 {
		return float64(specG*units) / 1000.0
	}
	return float64(units)
}

func selectedOrderBeanListPublicationID(cmd salesapp.SaveOrderCommand, listType string) int64 {
	switch strings.TrimSpace(listType) {
	case orderbeans.ListTypeGreen:
		return cmd.GreenBeanListPublicationID
	case orderbeans.ListTypeDrip:
		return cmd.DripBeanListPublicationID
	case orderbeans.ListTypeCommercial:
		if cmd.CommercialBeanListPublicationID > 0 {
			return cmd.CommercialBeanListPublicationID
		}
		return cmd.BeanListPublicationID
	case orderbeans.ListTypeRetail:
		return cmd.BeanListPublicationID
	default:
		return cmd.BeanListPublicationID
	}
}

func orderItemBeanListPublicationID(cmd salesapp.SaveOrderCommand, itemPublicationID int64, listType string) int64 {
	if itemPublicationID > 0 {
		return itemPublicationID
	}
	return selectedOrderBeanListPublicationID(cmd, listType)
}

type orderHeaderPublicationRef struct {
	publicationID int64
	listType      string
}

func resolvedOrderHeaderPublicationID(requestedID int64, refs []orderHeaderPublicationRef, listType string) (int64, bool) {
	publicationIDs := map[int64]bool{}
	for _, ref := range refs {
		if ref.publicationID <= 0 || strings.TrimSpace(ref.listType) != strings.TrimSpace(listType) {
			continue
		}
		publicationIDs[ref.publicationID] = true
	}
	if len(publicationIDs) == 0 {
		return requestedID, false
	}
	if len(publicationIDs) > 1 {
		return 0, true
	}
	for publicationID := range publicationIDs {
		return publicationID, false
	}
	return requestedID, false
}

type orderBeanListCandidate struct {
	ListType               string
	RequestedPublicationID int64
}

func dripOrderBeanListCandidates(cmd salesapp.SaveOrderCommand, itemPublicationID int64, sourceListType string, retailOrder bool) []orderBeanListCandidate {
	sourceListType = strings.TrimSpace(sourceListType)
	primaryListType := orderbeans.ListTypeCommercial
	if retailOrder {
		primaryListType = orderbeans.ListTypeRetail
	}
	if itemPublicationID > 0 {
		switch sourceListType {
		case orderbeans.ListTypeCommercial, orderbeans.ListTypeRetail, orderbeans.ListTypeGreen, orderbeans.ListTypeDrip:
			return []orderBeanListCandidate{{ListType: sourceListType, RequestedPublicationID: itemPublicationID}}
		default:
			return []orderBeanListCandidate{
				{ListType: primaryListType, RequestedPublicationID: itemPublicationID},
				{ListType: orderbeans.ListTypeDrip, RequestedPublicationID: itemPublicationID},
			}
		}
	}
	return []orderBeanListCandidate{
		{ListType: primaryListType, RequestedPublicationID: selectedOrderBeanListPublicationID(cmd, primaryListType)},
		{ListType: orderbeans.ListTypeDrip, RequestedPublicationID: selectedOrderBeanListPublicationID(cmd, orderbeans.ListTypeDrip)},
	}
}

func orderBeanListTypeFromPriceSource(raw string) string {
	var source struct {
		ListType string `json:"list_type"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &source) != nil {
		return ""
	}
	switch strings.TrimSpace(source.ListType) {
	case orderbeans.ListTypeCommercial, orderbeans.ListTypeRetail, orderbeans.ListTypeGreen, orderbeans.ListTypeDrip:
		return strings.TrimSpace(source.ListType)
	default:
		return ""
	}
}

func orderQuantityBasisFromPriceSource(raw string) string {
	var source struct {
		QuantityBasis string `json:"quantity_basis"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &source) != nil {
		return ""
	}
	return strings.TrimSpace(source.QuantityBasis)
}

func beanListPriceSourceJSON(listType string, usage orderbeans.Usage, productID int64) string {
	source := map[string]any{
		"source":                   "bean_list_publication",
		"list_type":                strings.TrimSpace(listType),
		"bean_list_publication_id": usage.PublicationID,
		"bean_list_version_no":     usage.VersionNo,
		"publication_id":           usage.PublicationID,
		"version":                  usage.VersionNo,
		"product_id":               productID,
	}
	buf, err := json.Marshal(source)
	if err != nil {
		return "{}"
	}
	return string(buf)
}

func beanListPriceSourceJSONWithPricing(listType string, usage orderbeans.Usage, productID int64, pricing orderbeans.PublishedPricing, specs ...orderbeans.PublishedProductSpec) string {
	source := map[string]any{
		"source":                   "bean_list_publication",
		"list_type":                strings.TrimSpace(listType),
		"bean_list_publication_id": usage.PublicationID,
		"bean_list_version_no":     usage.VersionNo,
		"publication_id":           usage.PublicationID,
		"version":                  usage.VersionNo,
		"product_id":               productID,
	}
	if strings.TrimSpace(pricing.PriceUnit) != "" {
		source["price_unit"] = strings.TrimSpace(pricing.PriceUnit)
	}
	if pricing.UnitG > 0 {
		source["price_unit_g"] = pricing.UnitG
	}
	if pricing.SourcePriceRecordID > 0 {
		source["source_price_record_id"] = pricing.SourcePriceRecordID
	}
	if strings.TrimSpace(pricing.TierLabel) != "" {
		source["tier_label"] = strings.TrimSpace(pricing.TierLabel)
	}
	if pricing.FinalUnitPrice > 0 {
		source["final_unit_price"] = pricing.FinalUnitPrice
	}
	if strings.TrimSpace(pricing.PricingRuleVersion) != "" {
		source["pricing_rule_version"] = strings.TrimSpace(pricing.PricingRuleVersion)
	}
	source["manual_adjusted"] = pricing.ManualAdjusted
	if strings.TrimSpace(pricing.InventoryUnit) != "" {
		source["inventory_unit"] = strings.TrimSpace(pricing.InventoryUnit)
	}
	if strings.TrimSpace(pricing.InventoryConversionJSON) != "" {
		var conversion map[string]any
		if err := json.Unmarshal([]byte(pricing.InventoryConversionJSON), &conversion); err == nil && len(conversion) > 0 {
			source["inventory_conversion_json"] = conversion
		}
	}
	if strings.TrimSpace(pricing.CostSourceSnapshotJSON) != "" {
		var snapshot map[string]any
		if err := json.Unmarshal([]byte(pricing.CostSourceSnapshotJSON), &snapshot); err == nil && len(snapshot) > 0 {
			source["cost_source_snapshot"] = snapshot
		}
	}
	if strings.TrimSpace(pricing.CustomerSnapshotJSON) != "" {
		var snapshot map[string]any
		if err := json.Unmarshal([]byte(pricing.CustomerSnapshotJSON), &snapshot); err == nil && len(snapshot) > 0 {
			source["customer_reference_snapshot"] = snapshot
		}
	}
	if strings.TrimSpace(pricing.QuantityBasis) != "" {
		source["quantity_basis"] = strings.TrimSpace(pricing.QuantityBasis)
	}
	if strings.TrimSpace(pricing.TierQuantityUnit) != "" {
		source["tier_quantity_unit"] = strings.TrimSpace(pricing.TierQuantityUnit)
	}
	if strings.TrimSpace(pricing.EffectiveSalesSpecJSON) != "" {
		var snapshot map[string]any
		if err := json.Unmarshal([]byte(pricing.EffectiveSalesSpecJSON), &snapshot); err == nil && len(snapshot) > 0 {
			source["effective_sales_spec"] = snapshot
		}
	}
	if len(specs) > 0 {
		if snapshot, err := concreteOrderProductionQuantitySnapshot(specs[0]); err == nil {
			source["production_quantity_snapshot"] = snapshot
		}
	}
	buf, err := json.Marshal(source)
	if err != nil {
		return "{}"
	}
	return string(buf)
}

func normalizeOrderItemProductKind(kind string) string {
	kind = strings.TrimSpace(kind)
	if kind == "" {
		return ""
	}
	if kind == "drip_bag" {
		return "drip_bag"
	}
	return "roasted_bean"
}

func normalizeOrderItemSalesUnit(unit string) string {
	unit = strings.TrimSpace(unit)
	switch unit {
	case "bag", "袋":
		return "bag"
	case "box", "盒":
		return "box"
	default:
		return unit
	}
}

func dripOrderItemLabel(salesUnit string, unitBagCount int64, unitBeanG float64) string {
	switch normalizeOrderItemSalesUnit(salesUnit) {
	case "box":
		if unitBagCount > 0 {
			return fmt.Sprintf("%d袋/盒", unitBagCount)
		}
	case "bag":
		if unitBeanG > 0 {
			return fmt.Sprintf("%s/袋", formatOrderDecimal(unitBeanG, "g"))
		}
	}
	return ""
}

func formatOrderDecimal(v float64, suffix string) string {
	if math.Abs(v-math.Round(v)) < 0.000001 {
		return fmt.Sprintf("%.0f%s", v, suffix)
	}
	return fmt.Sprintf("%.3f%s", v, suffix)
}

func orderItemWeightG(productKind string, salesUnit string, unitBeanG float64, unitBagCount int64, specG int64, units int64) int64 {
	if productKind == "drip_bag" {
		bagsPerUnit := unitBagCount
		if salesUnit != "box" || bagsPerUnit <= 0 {
			bagsPerUnit = 1
		}
		return int64(math.Round(unitBeanG * float64(bagsPerUnit) * float64(units)))
	}
	return specG * units
}

func loadOrderProductUnitDefaultsTx(ctx context.Context, tx pgx.Tx, schema string, productID int64) (string, float64, int64) {
	if productID <= 0 {
		return "", 0, 0
	}
	var productKind string
	var unitBeanG float64
	var unitBagCount int64
	q := fmt.Sprintf(`
		SELECT
			COALESCE(NULLIF(product_kind,''), 'roasted_bean'),
			COALESCE(drip_bag_grams, 0)::float8,
			COALESCE(drip_box_bag_count, 0)
		FROM %s.products
		WHERE id=$1
	`, schema)
	if err := tx.QueryRow(ctx, q, productID).Scan(&productKind, &unitBeanG, &unitBagCount); err != nil {
		return "", 0, 0
	}
	return normalizeOrderItemProductKind(productKind), unitBeanG, unitBagCount
}

type concreteOrderProductIdentity struct {
	SKUID             int64
	ParentProductID   int64
	ParentProductName string
	SKUName           string
	SKUCode           string
	ProductKind       string
}

type concreteOrderPublicationSelection struct {
	Strict   bool
	ListType string
	Usage    orderbeans.Usage
	Spec     orderbeans.PublishedProductSpec
	Product  concreteOrderProductIdentity
}

func loadConcreteOrderProductIdentityTx(ctx context.Context, tx pgx.Tx, schema string, skuID int64) (concreteOrderProductIdentity, error) {
	var result concreteOrderProductIdentity
	q := fmt.Sprintf(`
		SELECT p.id,
		       CASE WHEN COALESCE(p.parent_product_id,0)>0 THEN p.parent_product_id ELSE p.id END,
		       COALESCE(NULLIF(parent.name,''),p.name,''),
		       COALESCE(NULLIF(p.sku_name,''),NULLIF(p.spec_label,''),p.name,''),
		       COALESCE(NULLIF(p.sku_code,''),'SKU-' || p.id::text),
		       COALESCE(NULLIF(p.product_kind,''),'roasted_bean')
		FROM %[1]s.products p
		LEFT JOIN %[1]s.products parent ON parent.id=p.parent_product_id
		WHERE p.id=$1
		  AND COALESCE(p.active,true)=true
		  AND (NOT COALESCE(p.auto_derived_sku,false) OR COALESCE(NULLIF(p.derived_spec_status,''),'active')<>'template_removed')
		  AND (COALESCE(p.parent_product_id,0)=0 OR (parent.id IS NOT NULL AND COALESCE(parent.active,true)=true))
	`, schema)
	if err := tx.QueryRow(ctx, q, skuID).Scan(&result.SKUID, &result.ParentProductID, &result.ParentProductName, &result.SKUName, &result.SKUCode, &result.ProductKind); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return concreteOrderProductIdentity{}, fmt.Errorf("商品规格已停用或不存在，请重新选择")
		}
		return concreteOrderProductIdentity{}, err
	}
	return result, nil
}

func resolveConcreteOrderPublicationSelectionTx(ctx context.Context, tx pgx.Tx, schema string, cmd salesapp.SaveOrderCommand, productID, submittedParentProductID int64, productKind string, retailOrder bool, itemPublicationID int64, sourceListType, sourceJSON string) (concreteOrderPublicationSelection, error) {
	if productID <= 0 {
		return concreteOrderPublicationSelection{}, nil
	}
	candidates := make([]orderBeanListCandidate, 0, 2)
	if strings.TrimSpace(productKind) == "drip_bag" {
		candidates = dripOrderBeanListCandidates(cmd, itemPublicationID, sourceListType, retailOrder)
	} else {
		listType := concreteOrderPublicationListType(productKind, sourceListType, retailOrder, itemPublicationID)
		candidates = append(candidates, orderBeanListCandidate{
			ListType:               listType,
			RequestedPublicationID: orderItemBeanListPublicationID(cmd, itemPublicationID, listType),
		})
	}
	requestedPublication := false
	for _, candidate := range candidates {
		if candidate.RequestedPublicationID > 0 {
			requestedPublication = true
		}
		usage, spec, err := orderbeans.ResolvePublishedProductSpecForPublication(ctx, tx, schema, cmd.CustomerID, productID, candidate.ListType, candidate.RequestedPublicationID)
		if err != nil {
			return concreteOrderPublicationSelection{}, err
		}
		if usage.PublicationID <= 0 {
			continue
		}
		if !spec.ConcretePublication {
			// A commercial legacy publication still wins over historical drip;
			// the existing pricing path decides whether it contains a usable tier.
			if candidate.RequestedPublicationID > 0 && !spec.ProductFound {
				return concreteOrderPublicationSelection{}, fmt.Errorf("所选价格表版本不包含该商品规格，请重新选择价格表和规格")
			}
			return concreteOrderPublicationSelection{
				ListType: candidate.ListType,
				Usage:    usage,
				Spec:     spec,
			}, nil
		}
		if !spec.ProductFound {
			return concreteOrderPublicationSelection{}, fmt.Errorf("所选价格表版本不包含该商品规格，请重新选择价格表和规格")
		}
		product, err := loadConcreteOrderProductIdentityTx(ctx, tx, schema, productID)
		if err != nil {
			return concreteOrderPublicationSelection{}, err
		}
		if spec.SKUID != product.SKUID {
			return concreteOrderPublicationSelection{}, fmt.Errorf("价格表 SKU 与订单商品规格不一致")
		}
		if spec.ParentProductID != product.ParentProductID {
			return concreteOrderPublicationSelection{}, fmt.Errorf("价格表 SKU 不属于订单商品，请重新选择规格")
		}
		if submittedParentProductID > 0 && submittedParentProductID != product.ParentProductID {
			return concreteOrderPublicationSelection{}, fmt.Errorf("提交的商品与 SKU 归属不一致，请重新选择商品规格")
		}
		if err := validateConcreteOrderPriceSourceIdentity(sourceJSON, usage, spec); err != nil {
			return concreteOrderPublicationSelection{}, err
		}
		return concreteOrderPublicationSelection{
			Strict:   true,
			ListType: candidate.ListType,
			Usage:    usage,
			Spec:     spec,
			Product:  product,
		}, nil
	}
	if requestedPublication {
		return concreteOrderPublicationSelection{}, fmt.Errorf("所选价格表版本无效、无权访问或不包含该商品规格，请重新选择价格表和规格")
	}
	return concreteOrderPublicationSelection{}, nil
}

func concreteOrderPublicationListType(productKind, sourceListType string, retailOrder bool, itemPublicationID int64) string {
	fallback := orderbeans.ListTypeForProductKind(productKind, retailOrder)
	if itemPublicationID <= 0 {
		return fallback
	}
	switch strings.TrimSpace(sourceListType) {
	case orderbeans.ListTypeCommercial, orderbeans.ListTypeRetail, orderbeans.ListTypeGreen:
		return strings.TrimSpace(sourceListType)
	default:
		return fallback
	}
}

func concreteOrderProductKindForListType(productKind, listType string) string {
	if strings.TrimSpace(listType) == orderbeans.ListTypeGreen {
		return "green_bean"
	}
	return strings.TrimSpace(productKind)
}

func validateConcreteOrderPriceSourceIdentity(raw string, usage orderbeans.Usage, spec orderbeans.PublishedProductSpec) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var source map[string]any
	if json.Unmarshal([]byte(raw), &source) != nil {
		return nil
	}
	publicationID := anyInt64(source["publication_id"])
	if publicationID <= 0 {
		publicationID = anyInt64(source["bean_list_publication_id"])
	}
	if publicationID > 0 && publicationID != usage.PublicationID {
		return fmt.Errorf("订单行价格表版本与所选发布版本不一致")
	}
	if sourceSKUID := anyInt64(source["sku_id"]); sourceSKUID > 0 && sourceSKUID != spec.SKUID {
		return fmt.Errorf("订单行 SKU 与价格表规格快照不一致")
	}
	if sourceParentID := anyInt64(source["parent_product_id"]); sourceParentID > 0 && sourceParentID != spec.ParentProductID {
		return fmt.Errorf("订单行商品与价格表规格快照不一致")
	}
	if frozen, ok := source["effective_sales_spec"].(map[string]any); ok {
		if sourceSKUID := anyInt64(frozen["sku_id"]); sourceSKUID > 0 && sourceSKUID != spec.SKUID {
			return fmt.Errorf("订单行有效销售规格 SKU 与价格表不一致")
		}
		for _, field := range []struct {
			key  string
			want string
		}{
			{key: "spec_key", want: spec.SpecKey},
			{key: "spec_name", want: spec.SpecName},
			{key: "spec_label", want: spec.SpecLabel},
			{key: "sales_unit", want: spec.SalesUnit},
			{key: "net_content_unit", want: spec.NetContentUnit},
		} {
			if got := strings.TrimSpace(fmt.Sprint(frozen[field.key])); frozen[field.key] != nil && got != "" && got != strings.TrimSpace(field.want) {
				return fmt.Errorf("订单行有效销售规格 %s 与价格表不一致", field.key)
			}
		}
		if got := anyFloat64(frozen["net_content_qty"]); got > 0 && math.Abs(got-spec.NetContentQty) > 0.000001 {
			return fmt.Errorf("订单行有效销售规格净含量与价格表不一致")
		}
	}
	return nil
}

func anyFloat64(value any) float64 {
	switch value := value.(type) {
	case int:
		return float64(value)
	case int64:
		return float64(value)
	case float64:
		return value
	case json.Number:
		parsed, _ := value.Float64()
		return parsed
	case string:
		parsed, _ := strconv.ParseFloat(strings.TrimSpace(value), 64)
		return parsed
	default:
		return 0
	}
}

func anyInt64(value any) int64 {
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

func concreteOrderSpecWeightG(spec orderbeans.PublishedProductSpec) int64 {
	if spec.NetContentQty <= 0 {
		return 0
	}
	factor := float64(0)
	switch strings.ToLower(strings.TrimSpace(spec.NetContentUnit)) {
	case "g", "克":
		factor = 1
	case "kg", "千克", "公斤":
		factor = 1000
	case "lb", "lbs", "磅":
		factor = 453.59237
	}
	if factor <= 0 {
		return 0
	}
	return int64(math.Round(spec.NetContentQty * factor))
}

type orderProductionQuantitySnapshot = orderbeans.ProductionQuantitySnapshot

func concreteOrderProductionQuantitySnapshot(spec orderbeans.PublishedProductSpec) (orderProductionQuantitySnapshot, error) {
	return orderbeans.BuildProductionQuantitySnapshot(spec)
}

func manualConcreteOrderPriceSourceJSON(selection concreteOrderPublicationSelection, productID int64) string {
	source := map[string]any{
		"source":                   "manual",
		"list_type":                selection.ListType,
		"publication_id":           selection.Usage.PublicationID,
		"bean_list_publication_id": selection.Usage.PublicationID,
		"version_no":               selection.Usage.VersionNo,
		"bean_list_version_no":     selection.Usage.VersionNo,
		"product_id":               productID,
		"sku_id":                   selection.Spec.SKUID,
		"parent_product_id":        selection.Spec.ParentProductID,
		"quantity_basis":           "sales_spec_count",
	}
	if raw := strings.TrimSpace(selection.Spec.EffectiveSalesSpecJSON); raw != "" {
		var snapshot map[string]any
		if json.Unmarshal([]byte(raw), &snapshot) == nil && len(snapshot) > 0 {
			source["effective_sales_spec"] = snapshot
		}
	}
	if snapshot, err := concreteOrderProductionQuantitySnapshot(selection.Spec); err == nil {
		source["production_quantity_snapshot"] = snapshot
	}
	buf, err := json.Marshal(source)
	if err != nil {
		return `{"source":"manual"}`
	}
	return string(buf)
}

type orderBOMSpecIdentity struct {
	SpecIdentityMode       string
	ProductID              int64
	BomSpecID              int64
	BomVariantID           int64
	BomSpecKey             string
	BomSpecName            string
	InventoryUnit          string
	LegacyPricingProductID int64
	LegacySpecG            int64
	LegacySalesUnit        string
	ProductName            string
	ProductCode            string
	ProductKind            string
}

func resolveOrderBOMSpecIdentityTx(ctx context.Context, tx pgx.Tx, schema string, productID, bomSpecID, bomVariantID int64) (orderBOMSpecIdentity, error) {
	if productID <= 0 {
		return orderBOMSpecIdentity{}, nil
	}
	if bomSpecID <= 0 {
		return orderBOMSpecIdentity{}, fmt.Errorf("product_bom_spec_not_configured")
	}

	var identity orderBOMSpecIdentity
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT parent.id,
		       spec.id,
		       variant.id,
		       spec.spec_key,
		       COALESCE(NULLIF(variant.spec_name_snapshot,''),spec.name),
		       COALESCE(NULLIF(variant.inventory_unit,''),NULLIF(spec.inventory_unit,''),''),
		       0::bigint,
		       0::bigint,
		       ''::text,
		       parent.name,
		       COALESCE(NULLIF(parent.sku_code,''),'SKU-' || parent.id::text),
		       COALESCE(NULLIF(parent.product_kind,''),'roasted_bean')
		FROM %[1]s.product_bom_spec_authorities authority
		JOIN %[1]s.products parent ON parent.id=authority.product_id AND parent.active=true
		JOIN %[1]s.production_bom_output_bindings binding
		  ON binding.output_type='product' AND binding.output_id=parent.id AND binding.is_default=true
		JOIN %[1]s.production_bom_versions version
		  ON version.id=binding.bom_version_id AND version.bom_id=binding.bom_id AND version.status='published'
		JOIN %[1]s.production_bom_specs spec
		  ON spec.id=$2 AND spec.bom_id=binding.bom_id
		JOIN %[1]s.production_bom_version_variants variant
		  ON variant.version_id=version.id AND variant.bom_spec_id=spec.id
		WHERE authority.product_id=$1 AND authority.configured=true
		  AND ($3::bigint=0 OR variant.id=$3)
		ORDER BY variant.is_default DESC,variant.sort_order,variant.id
		LIMIT 1
        FOR SHARE OF authority,parent,binding,version,spec,variant
	`, schema), productID, bomSpecID, bomVariantID).Scan(
		&identity.ProductID,
		&identity.BomSpecID,
		&identity.BomVariantID,
		&identity.BomSpecKey,
		&identity.BomSpecName,
		&identity.InventoryUnit,
		&identity.LegacyPricingProductID,
		&identity.LegacySpecG,
		&identity.LegacySalesUnit,
		&identity.ProductName,
		&identity.ProductCode,
		&identity.ProductKind,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		if bomVariantID > 0 {
			// Both a superseded variant and a removed specification require a
			// fresh catalog. Never silently substitute an execution version.
			return orderBOMSpecIdentity{}, fmt.Errorf("bom_configuration_updated: 商品生产配置已更新或规格不可用，请刷新规格及运费，核对后重新保存")
		}
		return orderBOMSpecIdentity{}, fmt.Errorf("BOM spec is not published for product")
	}
	return identity, err
}

func withOrderBOMSpecPriceSourceJSON(raw string, identity orderBOMSpecIdentity) string {
	source := map[string]any{}
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &source)
	}
	if source == nil {
		source = map[string]any{}
	}
	if _, ok := source["source"]; !ok {
		source["source"] = "manual"
	}
	source["product_id"] = identity.ProductID
	source["parent_product_id"] = identity.ProductID
	source["bom_spec_id"] = identity.BomSpecID
	source["bom_variant_id"] = identity.BomVariantID
	source["bom_spec_key"] = identity.BomSpecKey
	source["bom_spec_name"] = identity.BomSpecName
	source["inventory_unit"] = identity.InventoryUnit
	source["price_unit"] = identity.InventoryUnit
	source["quantity_basis"] = "sales_spec_count"
	delete(source, "sku_id")
	delete(source, "spec_g")
	if identity.LegacyPricingProductID > 0 {
		source["legacy_pricing_product_id"] = identity.LegacyPricingProductID
	}
	buf, err := json.Marshal(source)
	if err != nil {
		return "{}"
	}
	return string(buf)
}

func withOrderManualPriceSnapshotJSON(raw, priceUnit string, finalUnitPrice float64) string {
	source := map[string]any{}
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &source)
	}
	if source == nil {
		source = map[string]any{}
	}
	if strings.TrimSpace(priceUnit) != "" {
		source["price_unit"] = strings.TrimSpace(priceUnit)
	}
	source["final_unit_price"] = finalUnitPrice
	source["manual_adjusted"] = true
	source["price_selection_mode"] = "manual"
	buf, err := json.Marshal(source)
	if err != nil {
		return "{}"
	}
	return string(buf)
}

func withOrderPriceSelectionSnapshotJSON(raw, mode, rowKey string, usage orderbeans.Usage, pricing orderbeans.PublishedPricing) string {
	source := map[string]any{}
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(strings.TrimSpace(raw)), &source)
	}
	if source == nil {
		source = map[string]any{}
	}
	source["price_selection_mode"] = strings.TrimSpace(mode)
	if strings.TrimSpace(mode) == "tier" {
		source["selected_price_row_key"] = strings.TrimSpace(rowKey)
		source["selected_tier_id"] = pricing.TemplateTierID
		source["selected_tier_label"] = pricing.TierLabel
		source["selected_tier_min_qty"] = pricing.MinQty
		if pricing.MaxQty != nil {
			source["selected_tier_max_qty"] = *pricing.MaxQty
		} else {
			source["selected_tier_max_qty"] = nil
		}
	}
	if usage.PublicationID > 0 {
		source["price_selection_publication_id"] = usage.PublicationID
		source["price_selection_version_no"] = usage.VersionNo
	}
	if pricing.FinalUnitPrice > 0 {
		source["final_unit_price"] = pricing.FinalUnitPrice
	}
	buf, err := json.Marshal(source)
	if err != nil {
		return "{}"
	}
	return string(buf)
}

// retainedSnapshotSpecMatches accepts only weights derived from the original
// stored label or its immutable price-source snapshot. The Vue editor can send
// either the label's integer prefix or a normalized net weight in grams.
var retainedSpecWeightPattern = regexp.MustCompile(`(?i)([0-9]+(?:\.[0-9]+)?)\s*(kg|千克|公斤|mg|毫克|g|克|lbs|lb|磅)`)

func retainedSnapshotSpecMatches(specG int64, label string, source any) bool {
	if specG == 0 {
		return true
	}
	weight := func(qty float64, unit string) int64 {
		switch strings.ToLower(strings.TrimSpace(unit)) {
		case "g", "克":
		case "kg", "千克", "公斤":
			qty *= 1000
		case "lb", "lbs", "磅":
			qty *= 454
		case "mg", "毫克":
			qty /= 1000
		default:
			return 0
		}
		// Vue sends spec_g through parseInt when serializing the form.
		return int64(qty)
	}
	if raw, ok := source.(map[string]any); ok {
		if effective, ok := raw["effective_sales_spec"].(map[string]any); ok {
			if n := int64(anyFloat64(effective["spec_g"])); n > 0 && n == specG {
				return true
			}
			if n := weight(anyFloat64(effective["net_content_qty"]), fmt.Sprint(effective["net_content_unit"])); n > 0 && n == specG {
				return true
			}
		}
	}
	if m := retainedSpecWeightPattern.FindStringSubmatch(label); len(m) == 3 {
		qty, _ := strconv.ParseFloat(m[1], 64)
		if n := weight(qty, m[2]); n > 0 && n == specG {
			return true
		}
	} else if strings.EqualFold(strings.TrimSpace(label), "lb") || strings.EqualFold(strings.TrimSpace(label), "lbs") || strings.TrimSpace(label) == "磅" {
		if specG == 454 {
			return true
		}
	}
	// Before family hydration, Vue initializes spec_g from the label's
	// leading integer, including labels such as "1kg" and "0.5kg".
	label = strings.TrimSpace(label)
	end := 0
	for end < len(label) && label[end] >= '0' && label[end] <= '9' {
		end++
	}
	if end > 0 {
		n, _ := strconv.ParseInt(label[:end], 10, 64)
		return n > 0 && n == specG
	}
	return false
}

func orderItemsInsertSQL(schema string) string {
	return fmt.Sprintf(`INSERT INTO %s.order_items(order_id,line_no,product_id,bom_spec_id,bom_variant_id,customer_product_alias_id,customer_product_reference_id,material_source_mode,customer_product_display_name_snapshot,customer_item_code_snapshot,brand_name_snapshot,product_code_snapshot,product_name_snapshot,price_tier_id,price_overridden,product_kind,bean_list_publication_id,bean_list_version_no,item_name,item_note,qty,unit,spec,unit_price,line_total_before_discount,discount_type,discount_value,discount_amount,line_total,sales_unit,unit_bag_count,unit_bean_g,matched_price_qty,price_source_json)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,$30,$31,$32,$33,$34::jsonb)`, schema)
}

func (r Repository) saveOrderOperationNotesTx(ctx context.Context, tx pgx.Tx, orderID, itemID int64, actor string, productID, bomSpecID, bomVariantID int64, validate bool, notes *[]salesapp.OrderOperationNote) error {
	if notes == nil {
		return nil
	}
	if validate && len(*notes) > 0 {
		options, err := productionpg.OrderOperationOptionsTx(ctx, tx, r.schema, productID, bomSpecID, bomVariantID)
		if err != nil {
			return err
		}
		validated, err := salesapp.MatchOrderOperationNotes(*notes, options)
		if err != nil {
			return err
		}
		notes = &validated
	}
	raw, err := json.Marshal(*notes)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.order_items SET operation_notes_json=$3::jsonb WHERE order_id=$1 AND id=$2`, r.schema), orderID, itemID, string(raw)); err != nil {
		return err
	}
	return postgresinfra.AuditInsertTx(ctx, tx, r.schema, actor, "order", &orderID, "update", postgresinfra.StrPtr("operation_notes"), nil, postgresinfra.StrPtr(string(raw)), postgresinfra.AuditMeta{"order_item_id": itemID})
}

// WithOrderTransaction joins a caller-owned business transaction. The caller commits.
func (r Repository) WithOrderTransaction(tx pgx.Tx) Repository { r.orderTx = tx; return r }

// WithSampleOrderTransaction permits free merchandise only in the sample workflow's
// caller-owned transaction; ordinary order APIs cannot enable it through request JSON.
func (r Repository) WithSampleOrderTransaction(tx pgx.Tx) Repository {
	r.orderTx = tx
	r.allowZeroSamplePrice = tx != nil
	return r
}

func (r Repository) SaveOrder(ctx context.Context, cmd salesapp.SaveOrderCommand) (salesapp.SaveOrderResult, error) {
	if cmd.AmendmentID > 0 {
		if cmd.EditID > 0 {
			return salesapp.SaveOrderResult{}, fmt.Errorf("修订必须生成新单")
		}
		cmd.RequireConfirmation = true
	}
	od := cmd.OrderDate
	if od.IsZero() {
		return salesapp.SaveOrderResult{}, fmt.Errorf("invalid order_date")
	}
	documentDate := cmd.DocumentDate
	if documentDate.IsZero() {
		documentDate = od
	}
	if cmd.CustomerID <= 0 {
		return salesapp.SaveOrderResult{}, fmt.Errorf("customer required")
	}

	type item struct {
		processing                         *salesapp.PurchaseProcessingSelection
		processingQuote                    *salesapp.PurchaseProcessingQuote
		conversion                         *salesapp.SpecConversionSelection
		conversionQuote                    *salesapp.SpecConversionQuote
		frozenConversion                   bool
		preserveExistingSnapshot           bool
		itemID                             int64
		productID                          *int64
		submittedParentProductID           int64
		bomSpecID                          int64
		bomVariantID                       int64
		bomSpecKey                         string
		bomSpecName                        string
		bomInventoryUnit                   string
		legacyPricingProductID             int64
		legacyPricingSpecG                 int64
		legacyPricingSalesUnit             string
		canonicalBOMSpec                   bool
		sampleSnapshot                     bool
		canonicalDirectProduct             bool
		customerProductAliasID             int64
		customerProductReferenceID         int64
		customerProductDisplayNameSnapshot string
		customerItemCodeSnapshot           string
		brandNameSnapshot                  string
		productCodeSnapshot                string
		productNameSnapshot                string
		itemBeanListPublicationID          int64
		itemBeanListVersionNo              string
		tierID                             *int64
		manualPrice                        *float64
		discountType                       string
		discountValue                      float64
		discountAmount                     float64
		baseLineTotal                      float64
		name                               string
		note                               string
		operationNotes                     *[]salesapp.OrderOperationNote
		operationNotesSubmitted            bool
		units                              int64
		specG                              int64
		unit                               *string
		spec                               *string
		unitPrice                          float64
		lineTotal                          float64
		priceOverride                      bool
		priceSelectionMode                 string
		selectedPriceRowKey                string
		productKind                        string
		salesUnit                          string
		unitBagCount                       int64
		unitBeanG                          float64
		matchedPriceQty                    float64
		priceSourceJSON                    string
		priceListType                      string
		quantityBasis                      string
	}
	items := make([]item, 0, len(cmd.Items))
	for _, src := range cmd.Items {
		name := strings.TrimSpace(src.Name)
		if src.ProductID == nil && name == "" {
			continue
		}
		it := item{
			processing:                         src.PurchaseProcessing,
			conversion:                         src.SpecConversion,
			preserveExistingSnapshot:           src.PreserveExistingSnapshot,
			itemID:                             src.ItemID,
			productID:                          src.ProductID,
			submittedParentProductID:           src.ParentProductID,
			bomSpecID:                          src.BomSpecID,
			bomVariantID:                       src.BomVariantID,
			customerProductAliasID:             src.CustomerProductAliasID,
			customerProductReferenceID:         src.CustomerProductReferenceID,
			customerProductDisplayNameSnapshot: strings.TrimSpace(src.CustomerProductDisplayNameSnapshot),
			customerItemCodeSnapshot:           strings.TrimSpace(src.CustomerItemCodeSnapshot),
			brandNameSnapshot:                  strings.TrimSpace(src.BrandNameSnapshot),
			productCodeSnapshot:                strings.TrimSpace(src.ProductCodeSnapshot),
			productNameSnapshot:                strings.TrimSpace(src.ProductNameSnapshot),
			itemBeanListPublicationID:          src.BeanListPublicationID,
			itemBeanListVersionNo:              strings.TrimSpace(src.BeanListVersionNo),
			tierID:                             src.TierID,
			priceSelectionMode:                 strings.TrimSpace(src.PriceSelectionMode),
			selectedPriceRowKey:                strings.TrimSpace(src.SelectedPriceRowKey),
			manualPrice:                        src.ManualPrice,
			discountType:                       normalizeOrderItemDiscountType(src.DiscountType),
			discountValue:                      maxFloat(src.DiscountValue, 0),
			name:                               name,
			note:                               strings.TrimSpace(src.Note),
			operationNotes:                     src.OperationNotes,
			operationNotesSubmitted:            src.OperationNotes != nil,
			units:                              src.Units,
			specG:                              src.SpecG,
			productKind:                        normalizeOrderItemProductKind(src.ProductKind),
			salesUnit:                          normalizeOrderItemSalesUnit(src.SalesUnit),
			unitBagCount:                       src.UnitBagCount,
			unitBeanG:                          src.UnitBeanG,
			priceSourceJSON:                    strings.TrimSpace(src.PriceSourceJSON),
			priceListType:                      orderBeanListTypeFromPriceSource(src.PriceSourceJSON),
			quantityBasis:                      orderQuantityBasisFromPriceSource(src.PriceSourceJSON),
		}
		if it.operationNotes != nil {
			normalized, err := salesapp.NormalizeOrderOperationNotes(*it.operationNotes)
			if err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			it.operationNotes = &normalized
		}
		if it.productKind == "drip_bag" {
			if it.unitBeanG <= 0 && it.specG > 0 {
				it.unitBeanG = float64(it.specG)
			}
			if it.specG <= 0 && it.unitBeanG > 0 {
				it.specG = int64(math.Round(it.unitBeanG))
			}
			if it.unitBagCount <= 0 {
				it.unitBagCount = 1
			}
		}
		if it.manualPrice != nil {
			it.priceOverride = true
		}
		if it.priceSelectionMode == "" {
			if it.manualPrice != nil {
				it.priceSelectionMode = "manual"
			} else {
				it.priceSelectionMode = "auto"
			}
		}

		if it.priceSelectionMode != "converted_tier" && it.priceSelectionMode != "bom_tier" && it.conversion != nil {
			return salesapp.SaveOrderResult{}, fmt.Errorf("规格换算参数与计价方式不一致")
		}
		switch it.priceSelectionMode {
		case "converted_tier", "bom_tier":
			if it.conversion != nil && ((it.priceSelectionMode == "bom_tier" && (it.conversion.PricingMethod != "bom_rule" || it.conversion.QuoteRevision == "")) || (it.priceSelectionMode == "converted_tier" && it.conversion.PricingMethod != "")) {
				return salesapp.SaveOrderResult{}, fmt.Errorf("请先按所选计价方式完成报价")
			}
			if cmd.CustomerSubmission || it.conversion == nil || it.selectedPriceRowKey == "" || it.manualPrice != nil || it.bomSpecID <= 0 {
				return salesapp.SaveOrderResult{}, fmt.Errorf("员工规格换算参数无效")
			}

		case "auto":
			if it.selectedPriceRowKey != "" {
				return salesapp.SaveOrderResult{}, fmt.Errorf("自动计价不能携带手选档位，请重新选择计价方式")
			}
		case "tier":
			if it.selectedPriceRowKey == "" || it.manualPrice != nil {
				return salesapp.SaveOrderResult{}, fmt.Errorf("手选价格档无效，请重新选择档位")
			}
		case "manual":
			if it.manualPrice == nil {
				return salesapp.SaveOrderResult{}, fmt.Errorf("手动单价必须大于0")
			}
		default:
			return salesapp.SaveOrderResult{}, fmt.Errorf("无效的计价方式")
		}
		if it.productKind == "drip_bag" {
			spec := dripOrderItemLabel(it.salesUnit, it.unitBagCount, it.unitBeanG)
			it.spec = &spec
		} else if src.SpecG > 0 {
			spec := fmt.Sprintf("%dg", src.SpecG)
			it.spec = &spec
		}
		if unit := strings.TrimSpace(src.Unit); unit != "" {
			it.unit = &unit
			if it.productKind == "drip_bag" && it.salesUnit == "" {
				it.salesUnit = normalizeOrderItemSalesUnit(unit)
			}
		}
		if it.productKind == "drip_bag" && it.salesUnit == "" {
			it.salesUnit = "bag"
		}
		if it.productKind == "drip_bag" {
			spec := dripOrderItemLabel(it.salesUnit, it.unitBagCount, it.unitBeanG)
			it.spec = &spec
		}
		items = append(items, it)
	}
	// Concrete publications restore the authoritative spec after the transaction
	// starts, so only concrete product identity and quantity are required here.
	valid := false
	for _, it := range items {
		if it.productID != nil && *it.productID > 0 && it.units > 0 {
			valid = true
			break
		}
	}
	if !valid {
		return salesapp.SaveOrderResult{}, fmt.Errorf("at least one item required")
	}
	tx := r.orderTx
	var err error
	if tx == nil {
		tx, err = r.pool.Begin(ctx)
		if err != nil {
			return salesapp.SaveOrderResult{}, err
		}
		defer func() { _ = tx.Rollback(ctx) }()
	}
	if cmd.EditID > 0 {
		if err = freightpg.LockOrderFreight(ctx, tx); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}
	if cmd.SubmitCorrection && cmd.EditID <= 0 {
		return salesapp.SaveOrderResult{}, fmt.Errorf("只有已有订单可以提交更正")
	}
	if cmd.EditID > 0 {
		result, gateErr := r.reviewEditGate(ctx, tx, &cmd)
		if gateErr != nil {
			return salesapp.SaveOrderResult{}, gateErr
		}
		if result != nil {
			if err = r.finishCorrection(ctx, tx); err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			return *result, nil
		}
	}
	if cmd.CustomerRequestID != "" {
		if cmd.EditID == 0 {
			if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "order-create-global:"+cmd.CustomerRequestID); err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			var cancelled bool
			if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.order_create_request_cancellations WHERE request_id=$1)`, r.schema), cmd.CustomerRequestID).Scan(&cancelled); err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			if cancelled {
				return salesapp.SaveOrderResult{}, fmt.Errorf("该录单请求已解除，不能再次提交")
			}
			var previous salesapp.SaveOrderResult
			var oldActor, oldHash string
			var oldCustomer int64
			err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT k.order_id,k.customer_id,k.actor,k.request_hash,o.order_no,COALESCE(to_jsonb(o)->>'confirmation_status','accepted'),k.receipt_warning FROM %s.order_create_idempotency_keys k JOIN %s.orders o ON o.id=k.order_id WHERE k.request_id=$1`, r.schema, r.schema), cmd.CustomerRequestID).Scan(&previous.OrderID, &oldCustomer, &oldActor, &oldHash, &previous.OrderNo, &previous.ConfirmationStatus, &previous.ReceiptWarning)
			if err == nil {
				if oldCustomer != cmd.CustomerID || oldActor != cmd.Actor || oldHash != cmd.CustomerRequestHash {
					return salesapp.SaveOrderResult{}, fmt.Errorf("录单请求标识已用于其他内容，请核对原请求")
				}
				previous.Replayed = true
				return previous, nil
			}
			if err != pgx.ErrNoRows {
				return salesapp.SaveOrderResult{}, err
			}
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", fmt.Sprintf("customer-order:%d:%s", cmd.CustomerID, cmd.CustomerRequestID)); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
		var previous salesapp.SaveOrderResult
		var hash string
		if cmd.RequireConfirmation {
			err := tx.QueryRow(ctx, orderConfirmationRequestQuery(r.schema), cmd.CustomerID, cmd.CustomerRequestID).Scan(&previous.OrderID, &previous.OrderNo, &hash, &previous.ConfirmationStatus)
			if err == nil {
				if hash != cmd.CustomerRequestHash {
					return salesapp.SaveOrderResult{}, fmt.Errorf("该请求已保存其他内容，请刷新后重试")
				}
				previous.Replayed = true
				previous.Edited = cmd.EditID > 0
				return previous, nil
			}
			if err != pgx.ErrNoRows {
				return salesapp.SaveOrderResult{}, err
			}
		}
		err := tx.QueryRow(ctx, fmt.Sprintf("SELECT id,order_no,customer_request_hash FROM %s.orders WHERE customer_id=$1 AND customer_request_id=$2", r.schema), cmd.CustomerID, cmd.CustomerRequestID).Scan(&previous.OrderID, &previous.OrderNo, &hash)
		if err == nil {
			if hash != cmd.CustomerRequestHash {
				return salesapp.SaveOrderResult{}, fmt.Errorf("该请求已用于另一张订单，请刷新后重试")
			}
			previous.Replayed = true
			return previous, nil
		}
		if err != pgx.ErrNoRows {
			return salesapp.SaveOrderResult{}, err
		}
	}
	if cmd.EditID == 0 && !cmd.CustomerSubmission && !cmd.BackfillMode && cmd.AmendmentID == 0 {
		if err = validateInitialOrderReceiptDate(cmd.ReceiptDate); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
		if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, r.schema+":finance-period"); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
		if err = receipts.EnsureDateOpenTx(ctx, tx, r.schema, cmd.ReceiptDate); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}
	editID := cmd.EditID
	allowFreeSamplePrice := r.allowZeroSamplePrice && r.orderTx != nil
	sampleEdit := false
	usedSampleItemIDs := map[int64]bool{}
	var orderID int64
	orderNo := ""
	beforeAuditSummary := ""
	var storedOtherFee float64
	var storedOtherFeeNote string
	var confirmationBefore *orderContentSnapshot
	existingPortalServiceCode, existingSourceWarehouse := "", ""
	var existingShipStatusID int64
	var existingTracking string
	var editState salesapp.OrderEditState
	customerChanged, preservePhysical := false, false
	if editID > 0 {
		var lockedCustomerID int64
		if err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT id, order_no, COALESCE(customer_id,0), COALESCE(portal_service_code,''), COALESCE(source_warehouse,''), COALESCE(ship_status_id,0), COALESCE(ship_tracking_no,'')
			FROM %s.orders
			WHERE id=$1
			FOR UPDATE
		`, r.schema), editID).Scan(&orderID, &orderNo, &lockedCustomerID, &existingPortalServiceCode, &existingSourceWarehouse, &existingShipStatusID, &existingTracking); err != nil {
			return salesapp.SaveOrderResult{}, fmt.Errorf("invalid edit_id")
		}
		var storedMode string
		if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT COALESCE(to_jsonb(o)->>'fulfillment_mode','') FROM %s.orders o WHERE id=$1", r.schema), orderID).Scan(&storedMode); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
		if storedMode != "" {
			return salesapp.SaveOrderResult{}, salesapp.NewOrderEditConflictError("代发场景订单不能通过普通录单重建商品；请取消未发货代发后重建，费用通过费用调整修改")
		}
		customerChanged = lockedCustomerID != cmd.CustomerID
		if customerChanged {
			if !cmd.FinanceEditable || strings.TrimSpace(cmd.ExpectedEditRevision) == "" {
				return salesapp.SaveOrderResult{}, salesapp.NewOrderEditConflictError("订单客户已被其他操作修改，请重新打开后再编辑")
			}
			// Re-resolve every customer-specific association under the new customer.
			cmd.PreserveFulfillmentSnapshot, cmd.PreserveResponsibleSnapshot = false, false
			cmd.PortalServiceCode, cmd.SourceWarehouse = "", ""
			cmd.ResponsibleType, cmd.ResponsibleName, cmd.ResponsibleID = "", "", 0
			for i := range items {
				it := &items[i]
				if it.preserveExistingSnapshot {
					return salesapp.SaveOrderResult{}, salesapp.NewOrderEditConflictError("更换客户后请重新核对商品及价格")
				}
			}
		}
		var managed bool
		if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT COALESCE((to_jsonb(o)->>'confirmation_required')::boolean,false) FROM %s.orders o WHERE id=$1", r.schema), orderID).Scan(&managed); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
		cmd.RequireConfirmation = cmd.RequireConfirmation || managed
		if cmd.RequireConfirmation {
			cmd.RequirePreProductionEdit = true
			snapshot, err := orderContentSnapshotTx(ctx, tx, r.schema, orderID)
			if err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			confirmationBefore = &snapshot
		}
		// Old clients omit fee fields. Preserve the revision currently shown to the editor.
		if err := tx.QueryRow(ctx, orderconfirmation.CurrentRead(fmt.Sprintf("SELECT o.other_fee,o.other_fee_note FROM %s.orders o WHERE id=$1", r.schema), r.schema), orderID).Scan(&storedOtherFee, &storedOtherFeeNote); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
		if cmd.RequirePreProductionEdit && strings.TrimSpace(cmd.ExpectedEditRevision) == "" {
			return salesapp.SaveOrderResult{}, salesapp.NewOrderEditConflictError("订单版本信息缺失，请重新打开后再编辑")
		}
		if expectedRevision := strings.TrimSpace(cmd.ExpectedEditRevision); expectedRevision != "" {
			currentRevision, err := currentOrderEditRevisionTx(ctx, tx, r.schema, orderID)
			if err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			if currentRevision != expectedRevision {
				return salesapp.SaveOrderResult{}, salesapp.NewOrderEditConflictError("订单已被其他操作修改，请重新打开后再编辑")
			}
		}
		if cmd.FinanceEditable {
			editState, err = loadOrderEditState(ctx, tx, r.schema, orderID, false)
			if err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			preservePhysical = !salesapp.EvaluateOrderEditability(editState).CanEdit
		} else if err := r.withdrawPurchasePlansTx(ctx, tx, orderID, cmd.Actor); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
		if cmd.RequirePreProductionEdit && !cmd.FinanceEditable {
			state, err := loadOrderEditState(ctx, tx, r.schema, orderID, false)
			if err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			if editability := salesapp.EvaluateOrderEditability(state); !editability.CanEdit {
				return salesapp.SaveOrderResult{}, salesapp.NewOrderEditConflictError(editability.BlockReason)
			}
		}
		beforeAuditSummary, err = loadOrderSaveAuditSummaryTx(ctx, tx, r.schema, orderID)
		if err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}
	if editID > 0 {
		sampleEdit, err = sampleOrderLinked(ctx, tx, r.schema, editID)
		if err != nil {
			return salesapp.SaveOrderResult{}, err
		}
		if sampleEdit && !cmd.FinanceEditable {
			state, stateErr := loadOrderEditState(ctx, tx, r.schema, editID, false)
			if stateErr != nil {
				return salesapp.SaveOrderResult{}, stateErr
			}
			if editable := salesapp.EvaluateOrderEditability(state); !editable.CanEdit {
				return salesapp.SaveOrderResult{}, salesapp.NewOrderEditConflictError(editable.BlockReason)
			}
		}

	}
	if cmd.RequireCurrentDefaultPublications {
		if _, err := tx.Exec(ctx, fmt.Sprintf("LOCK TABLE %s.bean_list_publications IN SHARE MODE", r.schema)); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}
	if cmd.CustomerSubmission && editID == 0 {
		if err := validateCustomerOrderPriceBindingsTx(ctx, tx, r.schema, cmd); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}

	customerProfile, err := r.requiredOrderCustomerProfileTx(ctx, tx, cmd.CustomerID)
	if err != nil {
		return salesapp.SaveOrderResult{}, err
	}
	applyOrderCustomerProfileDefaults(&cmd, customerProfile)
	if strings.TrimSpace(cmd.DeliveryMode) == "customer_stock" {
		var kind string
		err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT kind FROM %s.warehouses WHERE code=$1 AND customer_id=$2 AND active FOR SHARE`, r.schema),
			strings.TrimSpace(cmd.DeliveryWarehouseCode), cmd.CustomerID).Scan(&kind)
		if errors.Is(err, pgx.ErrNoRows) {
			return salesapp.SaveOrderResult{}, fmt.Errorf("留厂交付必须选择当前客户的启用仓库")
		}
		if err != nil {
			return salesapp.SaveOrderResult{}, err
		}
		// The self-service portal continues to use its existing stock warehouse policy.
		if cmd.CustomerSubmission && kind != "finished" && kind != "customer_processing" && kind != "customer_finished" && kind != "customer" {
			return salesapp.SaveOrderResult{}, fmt.Errorf("留厂交付必须选择当前客户的有效成品仓")
		}
	}
	if err := salesapp.ValidateNewRetainedPayment(cmd); err != nil {
		return salesapp.SaveOrderResult{}, err
	}
	if editID == 0 && strings.TrimSpace(cmd.DeliveryMode) == "customer_stock" {
		if cmd.PayStatusID > 0 {
			name, err := lookupStatusName(ctx, tx, r.schema, "pay_statuses", cmd.PayStatusID)
			if err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			if name != "未付款" && name != "未收款" {
				return salesapp.SaveOrderResult{}, fmt.Errorf("新建购货留厂订单须为未付款")
			}
		}
		cmd.PayStatusID = lookupDefaultStatusID(ctx, tx, r.schema, "pay_statuses", "未付款", "未收款")
		if cmd.PayStatusID <= 0 {
			return salesapp.SaveOrderResult{}, fmt.Errorf("请先配置未付款状态")
		}
	}
	if cmd.CustomerSubmission && editID == 0 {
		cmd.PayStatusID = lookupDefaultStatusID(ctx, tx, r.schema, "pay_statuses", "未付款", "未收款")
		cmd.ShipStatusID = lookupDefaultStatusID(ctx, tx, r.schema, "ship_statuses", "未发货", "待发货")
		if cmd.PayStatusID <= 0 || cmd.ShipStatusID <= 0 {
			return salesapp.SaveOrderResult{}, fmt.Errorf("请先配置未付款和未发货状态")
		}
	}
	if cmd.CustomerSubmission && confirmationBefore != nil {
		if err := preserveCustomerOrderFinance(&cmd, confirmationBefore.Order); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}
	storedPurchases, e := r.editablePurchasedLinesTx(ctx, tx, orderID, cmd.FinanceEditable)
	if e != nil {
		return salesapp.SaveOrderResult{}, e
	}
	// A commercial correction does not invalidate the production plan. Only a
	// change to the actual processing assignment needs the old withdrawal path.
	keptPurchases := map[int64]bool{}
	if cmd.FinanceEditable && len(storedPurchases) > 0 {
		for _, it := range items {
			old, exists := storedPurchases[it.itemID]
			if exists && it.productID != nil && *it.productID == old.Product && it.bomSpecID == old.Spec && it.bomVariantID == old.Variant && it.units == old.Purchased &&
				(it.processing == nil || (!it.processing.Cancel && it.processing.Processed == old.Processed && it.processing.TargetVariantID == old.Quote.Route.VariantID && it.processing.QuoteToken == old.Quote.Token)) {
				keptPurchases[it.itemID] = true
			}
		}
		if len(keptPurchases) != len(storedPurchases) {
			if err = r.withdrawPurchasePlansTx(ctx, tx, orderID, cmd.Actor); err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			if _, err = r.editablePurchasedLinesTx(ctx, tx, orderID, false); err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			editState, err = loadOrderEditState(ctx, tx, r.schema, orderID, false)
			if err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			preservePhysical = !salesapp.EvaluateOrderEditability(editState).CanEdit
			if preservePhysical {
				return salesapp.SaveOrderResult{}, fmt.Errorf("原挂耳加工已有履约记录，请先核对已加工数量及交付批次")
			}
		}
	}
	for idx := range items {
		it := &items[idx]
		old, exists := storedPurchases[it.itemID]
		if !exists {
			if it.itemID == 0 && it.productID != nil && it.processing == nil {
				for _, v := range storedPurchases {
					if v.Product == *it.productID && v.Spec == it.bomSpecID {
						return salesapp.SaveOrderResult{}, salesapp.NewOrderEditConflictError("请重新打开含购豆加工的订单，核对原商品明细")
					}
				}
			}
			if it.processing != nil && it.processing.Cancel {
				it.processing = nil
			}
			continue
		}
		if it.processing != nil && it.processing.Cancel {
			it.processing = nil
			it.preserveExistingSnapshot = false
			continue
		}
		if old.Customer != cmd.CustomerID || (cmd.DeliveryMode != "" && cmd.DeliveryMode != "ship") || cmd.FulfillmentMode != "" || it.conversion != nil {
			return salesapp.SaveOrderResult{}, fmt.Errorf("保留购豆加工要求时须使用原客户并按销售订单交付")
		}
		if it.processing != nil && it.productID != nil && *it.productID == old.Product && it.bomSpecID == old.Spec && it.bomVariantID == old.Variant && it.units == old.Purchased && it.processing.Processed == old.Processed && it.processing.TargetVariantID == old.Quote.Route.VariantID && it.processing.QuoteToken == old.Quote.Token {
			it.processingQuote = &old.Quote
		} else if it.processing != nil {
			it.preserveExistingSnapshot = false
		}
		if it.processing == nil {
			if it.productID == nil || *it.productID != old.Product || it.bomSpecID != old.Spec || it.bomVariantID != old.Variant || it.units != old.Purchased {
				return salesapp.SaveOrderResult{}, fmt.Errorf("原订单含挂耳加工，请重新确认加工数量和规格")
			}
			it.processing = &salesapp.PurchaseProcessingSelection{Processed: old.Processed, TargetVariantID: old.Quote.Route.VariantID, QuoteToken: old.Quote.Token}
			it.processingQuote = &old.Quote
		}
	}
	preservedItemIDs := map[int64]bool{}
	resolutionSnapshotsAvailable := false
	if editID > 0 {
		if err := tx.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, r.schema+".order_resolution_requests").Scan(&resolutionSnapshotsAvailable); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
		if resolutionSnapshotsAvailable {
			if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %[1]s.order_resolution_requests r WHERE r.order_id=$1 AND (r.status='pending' OR EXISTS(SELECT 1 FROM %[1]s.order_resolution_line_events e WHERE e.request_id=r.id)))`, r.schema), orderID).Scan(&resolutionSnapshotsAvailable); err != nil {
				return salesapp.SaveOrderResult{}, err
			}
		}
	}
	retainedSnapshotsAvailable := false
	if editID > 0 && strings.TrimSpace(cmd.DeliveryMode) == "customer_stock" {
		if err := tx.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL AND to_regprocedure($2) IS NOT NULL`, r.schema+".customer_stock_entitlements", r.schema+".customer_stock_has_dependencies(bigint)").Scan(&retainedSnapshotsAvailable); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
		if retainedSnapshotsAvailable {
			if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT %s.customer_stock_has_dependencies($1)`, r.schema), orderID).Scan(&retainedSnapshotsAvailable); err != nil {
				return salesapp.SaveOrderResult{}, err
			}
		}
	}
	for idx := range items {
		autoRetainedSnapshot := false
		if !customerChanged && resolutionSnapshotsAvailable && !items[idx].preserveExistingSnapshot && items[idx].itemID > 0 && items[idx].productID != nil && items[idx].conversion == nil {
			autoRetainedSnapshot = true
		}
		if !customerChanged && !items[idx].preserveExistingSnapshot && retainedSnapshotsAvailable && items[idx].itemID > 0 && items[idx].productID != nil && items[idx].conversion == nil {
			if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s.customer_stock_entitlements WHERE source_order_id=$1 AND source_order_item_id=$2)`, r.schema), orderID, items[idx].itemID).Scan(&autoRetainedSnapshot); err != nil {
				return salesapp.SaveOrderResult{}, err
			}
		}
		if !items[idx].preserveExistingSnapshot && !autoRetainedSnapshot {
			continue
		}
		if editID <= 0 || items[idx].itemID <= 0 || items[idx].productID == nil || preservedItemIDs[items[idx].itemID] {
			return salesapp.SaveOrderResult{}, salesapp.NewOrderEditConflictError("原商品明细已变化，请重新打开订单后再编辑")
		}
		var stored struct {
			productID, bomSpecID, bomVariantID, aliasID, referenceID int64
			publicationID, tierID                                    int64
			version, name, note, unit, spec, productKind, salesUnit  string
			customerDisplay, customerCode, brand, productCode        string
			productName, discountType, priceSource                   string
			qty, unitBagCount                                        int64
			unitPrice, baseLineTotal, discountValue, discountAmount  float64
			lineTotal, unitBeanG, matchedPriceQty                    float64
			priceOverride                                            bool
		}
		query := fmt.Sprintf(`SELECT COALESCE(product_id,0),COALESCE(bom_spec_id,0),COALESCE(bom_variant_id,0),COALESCE(customer_product_alias_id,0),COALESCE(customer_product_reference_id,0),COALESCE(bean_list_publication_id,0),COALESCE(price_tier_id,0),COALESCE(bean_list_version_no,''),COALESCE(item_name,''),COALESCE(item_note,''),COALESCE((to_jsonb(order_items)->>'purchased_units')::bigint,qty,0)::bigint,COALESCE(unit,''),COALESCE(spec,''),COALESCE(unit_price,0)::float8,COALESCE(line_total_before_discount,0)::float8,COALESCE(discount_type,''),COALESCE(discount_value,0)::float8,COALESCE(discount_amount,0)::float8,COALESCE(line_total,0)::float8,COALESCE(price_overridden,false),COALESCE(product_kind,'roasted'),COALESCE(sales_unit,''),COALESCE(unit_bag_count,0),COALESCE(unit_bean_g,0)::float8,COALESCE(matched_price_qty,0)::float8,COALESCE(price_source_json,'{}'::jsonb)::text,COALESCE(customer_product_display_name_snapshot,''),COALESCE(customer_item_code_snapshot,''),COALESCE(brand_name_snapshot,''),COALESCE(product_code_snapshot,''),COALESCE(product_name_snapshot,'') FROM %s.order_items WHERE order_id=$1 AND id=$2 FOR UPDATE`, r.schema)
		err := tx.QueryRow(ctx, query, orderID, items[idx].itemID).Scan(
			&stored.productID, &stored.bomSpecID, &stored.bomVariantID, &stored.aliasID, &stored.referenceID, &stored.publicationID, &stored.tierID,
			&stored.version, &stored.name, &stored.note, &stored.qty, &stored.unit, &stored.spec, &stored.unitPrice, &stored.baseLineTotal,
			&stored.discountType, &stored.discountValue, &stored.discountAmount, &stored.lineTotal, &stored.priceOverride, &stored.productKind,
			&stored.salesUnit, &stored.unitBagCount, &stored.unitBeanG, &stored.matchedPriceQty, &stored.priceSource, &stored.customerDisplay,
			&stored.customerCode, &stored.brand, &stored.productCode, &stored.productName,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return salesapp.SaveOrderResult{}, salesapp.NewOrderEditConflictError("原商品明细已变化，请重新打开订单后再编辑")
		}
		if err != nil {
			return salesapp.SaveOrderResult{}, err
		}
		requestedUnit := ""
		if items[idx].unit != nil {
			requestedUnit = strings.TrimSpace(*items[idx].unit)
		}
		storedSalesUnit := stored.salesUnit
		if strings.TrimSpace(storedSalesUnit) == "" {
			storedSalesUnit = stored.unit
		}
		if autoRetainedSnapshot {
			it := &items[idx]
			var storedSource, requestedSource any
			sourceMatches := false
			if json.Unmarshal([]byte(stored.priceSource), &storedSource) == nil && json.Unmarshal([]byte(it.priceSourceJSON), &requestedSource) == nil {
				sourceMatches = reflect.DeepEqual(storedSource, requestedSource)
			}
			// A manual price fully specifies pricing, so an omitted read-only
			// source snapshot need not force recalculation.
			if stored.priceOverride && strings.TrimSpace(it.priceSourceJSON) == "" {
				sourceMatches = true
			}
			storedMode := "auto"
			storedRowKey := ""
			if source, ok := storedSource.(map[string]any); ok {
				if mode, ok := source["price_selection_mode"].(string); ok && mode != "" {
					storedMode = mode
				}
				storedRowKey, _ = source["selected_price_row_key"].(string)
			}
			if stored.priceOverride {
				storedMode = "manual"
			}
			requestedSalesUnit := it.salesUnit
			if requestedSalesUnit == "" {
				requestedSalesUnit = normalizeOrderItemSalesUnit(requestedUnit)
			}
			if requestedUnit == "" && normalizeOrderItemSalesUnit(storedSalesUnit) == requestedSalesUnit {
				requestedUnit = stored.unit
			}
			// For BOM rows the form's legacy gram field is derived from the
			// stored display label; the BOM IDs remain the authoritative identity.
			// Reject a conflicting explicit value instead of silently ignoring it.
			specMatches := it.spec != nil && *it.spec == stored.spec
			if stored.bomSpecID > 0 {
				specMatches = retainedSnapshotSpecMatches(it.specG, stored.spec, storedSource)
			}
			kindMatches := it.productKind == "" || normalizeOrderItemProductKind(stored.productKind) == it.productKind
			if stored.productID != *it.productID || stored.bomSpecID != it.bomSpecID || stored.bomVariantID != it.bomVariantID || stored.qty != it.units ||
				stored.unit != requestedUnit || normalizeOrderItemSalesUnit(storedSalesUnit) != requestedSalesUnit || stored.aliasID != it.customerProductAliasID || stored.referenceID != it.customerProductReferenceID ||
				stored.publicationID != it.itemBeanListPublicationID || strings.TrimSpace(stored.version) != strings.TrimSpace(it.itemBeanListVersionNo) ||
				strings.TrimSpace(stored.name) != it.name || strings.TrimSpace(stored.note) != it.note || normalizeOrderItemDiscountType(stored.discountType) != it.discountType || math.Abs(stored.discountValue-it.discountValue) > 0.0001 ||
				stored.unitBagCount != it.unitBagCount || math.Abs(stored.unitBeanG-it.unitBeanG) > 0.0001 || !specMatches || !kindMatches || !sourceMatches ||
				storedMode != it.priceSelectionMode || (storedMode == "tier" && strings.TrimSpace(storedRowKey) != strings.TrimSpace(it.selectedPriceRowKey)) || stored.priceOverride != it.priceOverride ||
				(stored.priceOverride && (it.manualPrice == nil || math.Abs(stored.unitPrice-*it.manualPrice) > 0.0001)) {
				continue
			}
			it.preserveExistingSnapshot = true
			it.unit = &stored.unit
			it.salesUnit = storedSalesUnit
			it.priceSourceJSON = stored.priceSource
			requestedUnit = stored.unit
		}
		if stored.productID != *items[idx].productID || stored.bomSpecID != items[idx].bomSpecID || stored.bomVariantID != items[idx].bomVariantID ||
			stored.qty != items[idx].units || stored.unit != requestedUnit || storedSalesUnit != items[idx].salesUnit || stored.aliasID != items[idx].customerProductAliasID ||
			stored.publicationID != items[idx].itemBeanListPublicationID || strings.TrimSpace(stored.version) != strings.TrimSpace(items[idx].itemBeanListVersionNo) ||
			strings.TrimSpace(stored.priceSource) != strings.TrimSpace(items[idx].priceSourceJSON) || stored.priceOverride != items[idx].priceOverride ||
			(stored.priceOverride && (items[idx].manualPrice == nil || math.Abs(stored.unitPrice-*items[idx].manualPrice) > 0.0001)) {
			return salesapp.SaveOrderResult{}, salesapp.NewOrderEditConflictError("原商品明细已变化，请重新打开订单后再编辑")
		}
		preservedItemIDs[items[idx].itemID] = true
		it := &items[idx]
		productID := stored.productID
		it.productID = &productID
		it.submittedParentProductID = stored.productID
		it.bomSpecID, it.bomVariantID = stored.bomSpecID, stored.bomVariantID
		it.canonicalBOMSpec = stored.bomSpecID > 0
		it.customerProductAliasID, it.customerProductReferenceID = stored.aliasID, stored.referenceID
		it.customerProductDisplayNameSnapshot, it.customerItemCodeSnapshot = stored.customerDisplay, stored.customerCode
		it.brandNameSnapshot, it.productCodeSnapshot, it.productNameSnapshot = stored.brand, stored.productCode, stored.productName
		it.itemBeanListPublicationID, it.itemBeanListVersionNo = stored.publicationID, stored.version
		if stored.tierID > 0 {
			tierID := stored.tierID
			it.tierID = &tierID
		} else {
			it.tierID = nil
		}
		it.name, it.note, it.units = stored.name, stored.note, stored.qty
		it.unit, it.spec = &stored.unit, &stored.spec
		it.unitPrice, it.baseLineTotal, it.lineTotal = stored.unitPrice, stored.baseLineTotal, stored.lineTotal
		it.discountType, it.discountValue, it.discountAmount = stored.discountType, stored.discountValue, stored.discountAmount
		it.priceOverride, it.productKind, it.salesUnit = stored.priceOverride, stored.productKind, storedSalesUnit
		it.unitBagCount, it.unitBeanG, it.matchedPriceQty = stored.unitBagCount, stored.unitBeanG, stored.matchedPriceQty
		it.priceSourceJSON = stored.priceSource
		it.priceListType = orderBeanListTypeFromPriceSource(stored.priceSource)
		it.quantityBasis = orderQuantityBasisFromPriceSource(stored.priceSource)
		if stored.priceOverride {
			price := stored.unitPrice
			it.manualPrice = &price
			// Preserved rows skip the pricing loop below. Keep the verified
			// sample identity here too, so an address edit cannot attach the
			// customer's current price table to a manually priced sample.
			if sampleEdit && !customerChanged && it.canonicalBOMSpec {
				it.sampleSnapshot = true
				usedSampleItemIDs[it.itemID] = true
			}
		}
		if stored.bomSpecID > 0 {
			it.specG = 0
		}
	}
	for idx := range items {
		if items[idx].preserveExistingSnapshot {
			continue
		}
		if items[idx].productID == nil || *items[idx].productID <= 0 {
			continue
		}

		var identity orderBOMSpecIdentity
		var identityErr error
		if items[idx].priceSelectionMode == "converted_tier" || items[idx].priceSelectionMode == "bom_tier" {
			request := salesapp.SpecConversionQuoteRequest{SpecConversionSelection: *items[idx].conversion, CustomerID: cmd.CustomerID, ProductID: *items[idx].productID, PublicationID: items[idx].itemBeanListPublicationID, PriceRowKey: items[idx].selectedPriceRowKey, TargetSpecID: items[idx].bomSpecID, TargetVariantID: items[idx].bomVariantID, Quantity: items[idx].units}
			quote, frozen, quoteErr := frozenSpecConversionTx(ctx, tx, r.schema, editID, items[idx].itemID, request)
			if quoteErr != nil {
				return salesapp.SaveOrderResult{}, quoteErr
			}
			if !frozen {
				return salesapp.SaveOrderResult{}, fmt.Errorf("%s", salesapp.PriceTableOrderScopeMessage)
			}
			items[idx].conversionQuote = &quote
			items[idx].frozenConversion = frozen
			if frozen {
				if len(cmd.SelectedPriceTableIDs) > 0 {
					selected := false
					for _, id := range cmd.SelectedPriceTableIDs {
						if id == request.PublicationID {
							selected = true
						}
					}
					if !selected {
						return salesapp.SaveOrderResult{}, fmt.Errorf("价格表选择已改变，请重新计价")
					}
				}
				var snapshot struct {
					SpecKey     string `json:"bom_spec_key"`
					ProductName string `json:"product_name"`
					ProductCode string `json:"product_code"`
				}
				_ = json.Unmarshal([]byte(quote.PriceSourceJSON), &snapshot)
				var originalName, originalCode string
				if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT COALESCE(product_name_snapshot,''),COALESCE(product_code_snapshot,'') FROM %s.order_items WHERE order_id=$1 AND id=$2", r.schema), editID, items[idx].itemID).Scan(&originalName, &originalCode); err != nil {
					return salesapp.SaveOrderResult{}, err
				}
				identity = orderBOMSpecIdentity{ProductID: request.ProductID, BomSpecID: request.TargetSpecID, BomVariantID: request.TargetVariantID, BomSpecName: quote.TargetSpecName, BomSpecKey: snapshot.SpecKey, InventoryUnit: quote.TargetUnit, ProductName: originalName, ProductCode: originalCode}
			}
		}
		if !items[idx].frozenConversion {
			identity, identityErr = resolveOrderBOMSpecIdentityTx(ctx, tx, r.schema, *items[idx].productID, items[idx].bomSpecID, items[idx].bomVariantID)
		}
		if identityErr != nil {
			return salesapp.SaveOrderResult{}, identityErr
		}
		if identity.BomSpecID <= 0 {
			continue
		}
		if cmd.DeliveryMode == "customer_stock" {
			requestedUnit := strings.TrimSpace(cmd.Items[idx].SalesUnit)
			if requestedUnit == "" {
				requestedUnit = strings.TrimSpace(cmd.Items[idx].Unit)
			}
			if requestedUnit != "" && normalizeOrderItemSalesUnit(requestedUnit) != normalizeOrderItemSalesUnit(identity.InventoryUnit) {
				return salesapp.SaveOrderResult{}, fmt.Errorf("留厂购货请按 BOM 库存单位 %s 填写数量，暂不支持销售包装单位换算", identity.InventoryUnit)
			}
		}
		items[idx].canonicalBOMSpec = true
		items[idx].submittedParentProductID = identity.ProductID
		items[idx].bomSpecID = identity.BomSpecID
		items[idx].bomVariantID = identity.BomVariantID
		items[idx].bomSpecKey = identity.BomSpecKey
		items[idx].bomSpecName = identity.BomSpecName
		items[idx].bomInventoryUnit = identity.InventoryUnit
		items[idx].legacyPricingProductID = identity.LegacyPricingProductID
		items[idx].legacyPricingSpecG = identity.LegacySpecG
		items[idx].legacyPricingSalesUnit = identity.LegacySalesUnit
		items[idx].quantityBasis = "sales_spec_count"
		items[idx].specG = 0
		items[idx].unitBeanG = 0
		items[idx].unitBagCount = 0
		items[idx].salesUnit = normalizeOrderItemSalesUnit(identity.InventoryUnit)
		unit := identity.InventoryUnit
		items[idx].unit = &unit
		spec := identity.BomSpecName
		items[idx].spec = &spec
		items[idx].productKind = normalizeOrderItemProductKind(identity.ProductKind)
		items[idx].productNameSnapshot = identity.ProductName
		items[idx].productCodeSnapshot = identity.ProductCode
		if items[idx].name == "" {
			items[idx].name = identity.ProductName + " " + identity.BomSpecName
		}
	}

	for idx := range items {
		it := &items[idx]
		if it.processing == nil || it.processingQuote != nil {
			continue
		}
		if it.productID == nil || it.preserveExistingSnapshot || it.conversion != nil || (cmd.DeliveryMode != "" && cmd.DeliveryMode != "ship") || cmd.FulfillmentMode != "" {
			return salesapp.SaveOrderResult{}, fmt.Errorf("购豆加工仅适用于本单购买并发货的工厂商品")
		}
		req := salesapp.PurchaseProcessingRequest{CustomerID: cmd.CustomerID, ProductID: *it.productID, SpecID: it.bomSpecID, VariantID: it.bomVariantID, Purchased: it.units, Processed: it.processing.Processed, TargetVariantID: it.processing.TargetVariantID}
		quote, err := r.quotePurchaseProcessingTx(ctx, tx, req)
		if err != nil {
			return salesapp.SaveOrderResult{}, err
		}
		if quote.Token != it.processing.QuoteToken {
			return salesapp.SaveOrderResult{}, fmt.Errorf("加工配方或费用已变化，请重新试算并确认")
		}
		it.processingQuote = &quote
	}
	publicationIDs := []int64{}
	for _, item := range items {
		if item.itemBeanListPublicationID > 0 {
			publicationIDs = append(publicationIDs, item.itemBeanListPublicationID)
		}
	}
	publicationTypes, err := orderPublicationListTypesTx(ctx, tx, r.schema, publicationIDs)
	if err != nil {
		return salesapp.SaveOrderResult{}, err
	}
	for idx := range items {
		if listType := publicationTypes[items[idx].itemBeanListPublicationID]; listType != "" {
			items[idx].priceListType = listType
		}
	}

	retailOrder := false
	if cmd.OrderTypeID > 0 {
		var orderTypeName string
		_ = tx.QueryRow(ctx, fmt.Sprintf("SELECT COALESCE(name,'') FROM %s.order_types WHERE id=$1", r.schema), cmd.OrderTypeID).Scan(&orderTypeName)
		retailOrder = isRetailOrderTypeName(orderTypeName)
	}
	applyItemDiscount := func(idx int) {
		discountUnits := orderItemUnitDiscountUnits(orderDiscountItem{
			productKind:   items[idx].productKind,
			salesUnit:     items[idx].salesUnit,
			quantityBasis: items[idx].quantityBasis,
			specG:         items[idx].specG,
			units:         items[idx].units,
		}, retailOrder)
		items[idx].discountAmount, items[idx].lineTotal = applyOrderItemDiscount(items[idx].baseLineTotal, items[idx].discountType, items[idx].discountValue, discountUnits)
	}
	canonicalPriceSource := func(idx int, raw string) string {
		if !items[idx].canonicalBOMSpec || items[idx].productID == nil {
			return raw
		}
		return withOrderBOMSpecPriceSourceJSON(raw, orderBOMSpecIdentity{
			ProductID:              *items[idx].productID,
			BomSpecID:              items[idx].bomSpecID,
			BomVariantID:           items[idx].bomVariantID,
			BomSpecKey:             items[idx].bomSpecKey,
			BomSpecName:            items[idx].bomSpecName,
			InventoryUnit:          items[idx].bomInventoryUnit,
			LegacyPricingProductID: items[idx].legacyPricingProductID,
		})
	}
	for idx := range items {
		if items[idx].preserveExistingSnapshot {
			continue
		}
		items[idx].productKind = "roasted"
		if items[idx].productID != nil && *items[idx].productID > 0 {
			items[idx].productKind = productKindForOrderItem(ctx, tx, r.schema, *items[idx].productID)
		}
	}

	// Pricing: wholesale tiers prefer exact package spec tiers, then fall back to
	// bean-list weight tiers so non-454g packaging can still price by total lb.
	totalAmt := 0.0
	itemDiscountAmt := 0.0
	orderWeightG := int64(0)
	resolveEmployeeSelectedTier := func(itemIndex int, productID int64, listType string, publicationID int64, bomSpecID, bomVariantID, specG int64, salesUnit string, unitBagCount int64) (orderbeans.Usage, orderbeans.PublishedPricing, bool, error) {
		if itemIndex < 0 || itemIndex >= len(items) || items[itemIndex].priceSelectionMode != "tier" {
			return orderbeans.Usage{}, orderbeans.PublishedPricing{}, false, nil
		}
		usage, pricing, err := orderbeans.ResolveSelectedPublishedTier(ctx, tx, r.schema, cmd.CustomerID, productID, listType, publicationID, bomSpecID, bomVariantID, specG, items[itemIndex].units, salesUnit, unitBagCount, items[itemIndex].selectedPriceRowKey)
		if err != nil {
			return orderbeans.Usage{}, orderbeans.PublishedPricing{}, true, err
		}
		if usage.PublicationID <= 0 || pricing.UnitPrice <= 0 {
			return orderbeans.Usage{}, orderbeans.PublishedPricing{}, true, fmt.Errorf("所选价格档已失效或不属于当前商品规格，请刷新价格表后重新选择")
		}
		return usage, pricing, true, nil
	}
	for idx := range items {
		if items[idx].preserveExistingSnapshot {
			orderWeightG += orderItemWeightG(items[idx].productKind, items[idx].salesUnit, items[idx].unitBeanG, items[idx].unitBagCount, items[idx].specG, items[idx].units)
			totalAmt += items[idx].baseLineTotal
			itemDiscountAmt += items[idx].discountAmount
			continue
		}
		if items[idx].productID != nil && !items[idx].canonicalBOMSpec {
			productKind, unitBeanG, unitBagCount := loadOrderProductUnitDefaultsTx(ctx, tx, r.schema, *items[idx].productID)
			if items[idx].productKind == "" && productKind != "" {
				items[idx].productKind = productKind
			}
			if items[idx].productKind == "drip_bag" {
				if items[idx].unitBeanG <= 0 {
					items[idx].unitBeanG = unitBeanG
				}
				if items[idx].unitBagCount <= 0 {
					items[idx].unitBagCount = unitBagCount
				}
				if items[idx].unitBagCount <= 0 {
					items[idx].unitBagCount = 1
				}
				if items[idx].salesUnit == "" {
					items[idx].salesUnit = "bag"
				}
				if items[idx].specG <= 0 && items[idx].unitBeanG > 0 {
					items[idx].specG = int64(math.Round(items[idx].unitBeanG))
				}
				spec := dripOrderItemLabel(items[idx].salesUnit, items[idx].unitBagCount, items[idx].unitBeanG)
				items[idx].spec = &spec
			}
		}
		if items[idx].productKind == "" {
			items[idx].productKind = "roasted_bean"
		}
		selection := concreteOrderPublicationSelection{}
		pricingProductID := int64(0)
		pricingSpecG := items[idx].specG
		pricingSalesUnit := items[idx].salesUnit
		if items[idx].productID != nil {
			pricingProductID = *items[idx].productID
		}
		if items[idx].canonicalBOMSpec {
			pricingProductID = items[idx].legacyPricingProductID
			pricingSpecG = items[idx].legacyPricingSpecG
			pricingSalesUnit = items[idx].legacyPricingSalesUnit
		}
		if items[idx].productID != nil && *items[idx].productID > 0 && !items[idx].canonicalBOMSpec {
			if items[idx].submittedParentProductID > 0 {
				identity, identityErr := loadConcreteOrderProductIdentityTx(ctx, tx, r.schema, *items[idx].productID)
				if identityErr != nil {
					return salesapp.SaveOrderResult{}, identityErr
				}
				if identity.ParentProductID != items[idx].submittedParentProductID {
					return salesapp.SaveOrderResult{}, fmt.Errorf("提交的商品与 SKU 归属不一致，请重新选择商品规格")
				}
			}
			selection, err = resolveConcreteOrderPublicationSelectionTx(
				ctx,
				tx,
				r.schema,
				cmd,
				*items[idx].productID,
				items[idx].submittedParentProductID,
				items[idx].productKind,
				retailOrder,
				items[idx].itemBeanListPublicationID,
				items[idx].priceListType,
				items[idx].priceSourceJSON,
			)
			if err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			if items[idx].submittedParentProductID > 0 && selection.Usage.PublicationID <= 0 {
				return salesapp.SaveOrderResult{}, fmt.Errorf("所选价格表版本不包含该商品规格，请重新选择价格表和规格")
			}
			if !items[idx].canonicalDirectProduct {
				selection.Spec, err = orderbeans.ResolveOrderProductionProductSpec(
					ctx,
					tx,
					r.schema,
					*items[idx].productID,
					selection.Spec,
				)
				if err != nil {
					return salesapp.SaveOrderResult{}, err
				}
			}
		}
		if selection.Strict {
			if _, snapshotErr := concreteOrderProductionQuantitySnapshot(selection.Spec); snapshotErr != nil {
				return salesapp.SaveOrderResult{}, snapshotErr
			}
			items[idx].productKind = concreteOrderProductKindForListType(selection.Product.ProductKind, selection.ListType)
			items[idx].priceListType = selection.ListType
			items[idx].itemBeanListPublicationID = selection.Usage.PublicationID
			items[idx].itemBeanListVersionNo = selection.Usage.VersionNo
			items[idx].quantityBasis = "sales_spec_count"
			if frozenSpecG := concreteOrderSpecWeightG(selection.Spec); frozenSpecG > 0 {
				items[idx].specG = frozenSpecG
			}
			items[idx].salesUnit = normalizeOrderItemSalesUnit(selection.Spec.SalesUnit)
			if items[idx].salesUnit == "" {
				return salesapp.SaveOrderResult{}, fmt.Errorf("价格表商品规格缺少销售单位，请重新发布价格表")
			}
			unit := strings.TrimSpace(selection.Spec.SalesUnit)
			items[idx].unit = &unit
			specLabel := firstNonEmpty(selection.Spec.SpecLabel, selection.Spec.SpecName, selection.Product.SKUName)
			items[idx].spec = &specLabel
			if selection.Spec.UnitBagCount > 0 {
				items[idx].unitBagCount = selection.Spec.UnitBagCount
			}
			if selection.Spec.UnitBeanG > 0 {
				items[idx].unitBeanG = selection.Spec.UnitBeanG
			}
			aliasSnapshot, aliasErr := resolveOrderItemCustomerAliasSnapshotTx(ctx, tx, r.schema, cmd.CustomerID, *items[idx].productID, items[idx].customerProductAliasID)
			if aliasErr != nil {
				return salesapp.SaveOrderResult{}, aliasErr
			}
			items[idx].name = firstNonEmpty(aliasSnapshot.DisplayName, selection.Product.ParentProductName)
			items[idx].productNameSnapshot = selection.Product.ParentProductName
			items[idx].productCodeSnapshot = selection.Product.SKUCode
			if aliasSnapshot.AliasID > 0 {
				items[idx].customerProductAliasID = aliasSnapshot.AliasID
				items[idx].customerProductDisplayNameSnapshot = aliasSnapshot.DisplayName
				items[idx].customerItemCodeSnapshot = aliasSnapshot.CustomerItemCode
				items[idx].brandNameSnapshot = aliasSnapshot.BrandName
			}
			items[idx].matchedPriceQty = float64(items[idx].units)
		} else if items[idx].productID != nil && items[idx].specG <= 0 && !items[idx].canonicalBOMSpec {
			return salesapp.SaveOrderResult{}, fmt.Errorf("at least one item required")
		}
		itemWeightG := orderItemWeightG(items[idx].productKind, items[idx].salesUnit, items[idx].unitBeanG, items[idx].unitBagCount, items[idx].specG, items[idx].units)
		orderWeightG += itemWeightG

		if items[idx].conversionQuote != nil {
			quote := items[idx].conversionQuote
			items[idx].unitPrice, _ = strconv.ParseFloat(quote.UnitPrice, 64)
			items[idx].baseLineTotal, _ = strconv.ParseFloat(quote.LineTotal, 64)
			items[idx].quantityBasis = "sales_spec_count"
			items[idx].matchedPriceQty = float64(items[idx].units)
			items[idx].itemBeanListVersionNo = quote.VersionNo
			items[idx].priceSourceJSON = canonicalPriceSource(idx, quote.PriceSourceJSON)
			var source struct {
				ListType string `json:"list_type"`
			}
			_ = json.Unmarshal([]byte(quote.PriceSourceJSON), &source)
			items[idx].priceListType = source.ListType
			items[idx].tierID = nil
			items[idx].priceOverride = false
			applyItemDiscount(idx)
			totalAmt += items[idx].baseLineTotal
			itemDiscountAmt += items[idx].discountAmount
			continue
		}
		if sampleEdit && !usedSampleItemIDs[items[idx].itemID] && items[idx].manualPrice != nil && items[idx].canonicalBOMSpec && items[idx].productID != nil {
			it := &items[idx]
			it.sampleSnapshot, err = sampleOrderItemMatches(ctx, tx, r.schema, editID, it.itemID, *it.productID, it.bomSpecID, it.bomVariantID, it.customerProductAliasID, it.customerProductReferenceID, it.itemBeanListPublicationID)
			if err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			if it.sampleSnapshot {
				usedSampleItemIDs[it.itemID] = true
			}
		}
		if items[idx].manualPrice != nil && (*items[idx].manualPrice <= 0 || math.IsNaN(*items[idx].manualPrice) || math.IsInf(*items[idx].manualPrice, 0)) {
			if !((allowFreeSamplePrice || items[idx].sampleSnapshot) && items[idx].canonicalBOMSpec && *items[idx].manualPrice == 0) {
				return salesapp.SaveOrderResult{}, fmt.Errorf("手动单价必须大于0")
			}
		}
		if items[idx].manualPrice != nil {
			discountItem := orderDiscountItem{
				productKind:   items[idx].productKind,
				salesUnit:     items[idx].salesUnit,
				quantityBasis: items[idx].quantityBasis,
				specG:         items[idx].specG,
				units:         items[idx].units,
			}
			lineTotal := orderManualPriceLineTotal(*items[idx].manualPrice, discountItem, retailOrder)
			if items[idx].canonicalBOMSpec {
				items[idx].matchedPriceQty = float64(items[idx].units)
				identity := orderBOMSpecIdentity{
					ProductID:              *items[idx].productID,
					BomSpecID:              items[idx].bomSpecID,
					BomVariantID:           items[idx].bomVariantID,
					BomSpecKey:             items[idx].bomSpecKey,
					BomSpecName:            items[idx].bomSpecName,
					InventoryUnit:          items[idx].bomInventoryUnit,
					LegacyPricingProductID: items[idx].legacyPricingProductID,
				}
				items[idx].priceSourceJSON = withOrderBOMSpecPriceSourceJSON(`{"source":"manual"}`, identity)
				items[idx].priceSourceJSON = withOrderManualPriceSnapshotJSON(items[idx].priceSourceJSON, identity.InventoryUnit, *items[idx].manualPrice)
			} else if selection.Strict {
				items[idx].matchedPriceQty = float64(items[idx].units)
				items[idx].priceSourceJSON = manualConcreteOrderPriceSourceJSON(selection, *items[idx].productID)
			} else {
				items[idx].matchedPriceQty = float64(items[idx].units)
				items[idx].priceSourceJSON = `{"source":"manual"}`
			}
			if !items[idx].canonicalBOMSpec {
				items[idx].priceSourceJSON, err = orderbeans.AttachProductionQuantitySnapshot(items[idx].priceSourceJSON, selection.Spec)
				if err != nil {
					return salesapp.SaveOrderResult{}, err
				}
			}
			items[idx].priceSourceJSON = withOrderManualPriceSnapshotJSON(items[idx].priceSourceJSON, items[idx].salesUnit, *items[idx].manualPrice)
			items[idx].baseLineTotal = lineTotal
			applyItemDiscount(idx)
			items[idx].unitPrice = *items[idx].manualPrice
			items[idx].priceOverride = true
			totalAmt += items[idx].baseLineTotal
			itemDiscountAmt += items[idx].discountAmount
			continue
		} else if items[idx].canonicalBOMSpec && items[idx].productID != nil {
			// BOM-spec orders must use the selected publication just like concrete
			// SKU orders; legacy product kinds can differ from the published list.
			listType := concreteOrderPublicationListType(items[idx].productKind, items[idx].priceListType, retailOrder, items[idx].itemBeanListPublicationID)
			candidates := []orderBeanListCandidate{{
				ListType:               listType,
				RequestedPublicationID: orderItemBeanListPublicationID(cmd, items[idx].itemBeanListPublicationID, listType),
			}}
			if items[idx].productKind == "drip_bag" {
				candidates = dripOrderBeanListCandidates(cmd, items[idx].itemBeanListPublicationID, items[idx].priceListType, retailOrder)
			}
			var usage orderbeans.Usage
			var pricing orderbeans.PublishedPricing
			tierSelected := false
			for _, candidate := range candidates {
				resolvedUsage, err := orderbeans.ResolveUsageForPublication(ctx, tx, r.schema, cmd.CustomerID, *items[idx].productID, candidate.ListType, candidate.RequestedPublicationID)
				if err != nil {
					return salesapp.SaveOrderResult{}, err
				}
				if resolvedUsage.PublicationID <= 0 {
					continue
				}
				selectedUsage, selectedPricing, selected, err := resolveEmployeeSelectedTier(idx, *items[idx].productID, candidate.ListType, resolvedUsage.PublicationID, items[idx].bomSpecID, items[idx].bomVariantID, 0, items[idx].salesUnit, items[idx].unitBagCount)
				if err != nil {
					return salesapp.SaveOrderResult{}, err
				}
				resolvedPricing := selectedPricing
				if selected {
					resolvedUsage = selectedUsage
					tierSelected = true
				} else {
					resolvedPricing, err = orderbeans.ResolvePublishedPricingForPublicationWithBOMSpec(
						ctx, tx, r.schema, cmd.CustomerID, *items[idx].productID, candidate.ListType,
						resolvedUsage.PublicationID, items[idx].bomSpecID, items[idx].bomVariantID, items[idx].units,
					)
					if err != nil {
						return salesapp.SaveOrderResult{}, err
					}
				}
				if resolvedPricing.UnitPrice <= 0 && items[idx].legacyPricingProductID > 0 {
					resolvedPricing, err = orderbeans.ResolvePublishedPricingForPublicationWithUnit(
						ctx, tx, r.schema, cmd.CustomerID, items[idx].legacyPricingProductID, candidate.ListType,
						resolvedUsage.PublicationID, items[idx].legacyPricingSpecG, items[idx].units,
						items[idx].legacyPricingSalesUnit, items[idx].unitBagCount,
					)
					if err != nil {
						return salesapp.SaveOrderResult{}, err
					}
				}
				if resolvedPricing.UnitPrice <= 0 {
					continue
				}
				usage = resolvedUsage
				pricing = resolvedPricing
				listType = candidate.ListType
				break
			}
			if usage.PublicationID <= 0 || pricing.UnitPrice <= 0 {
				return salesapp.SaveOrderResult{}, fmt.Errorf("缺少商品价格表价格")
			}
			items[idx].productKind = concreteOrderProductKindForListType(items[idx].productKind, listType)
			items[idx].tierID = nil
			if tierSelected && pricing.TemplateTierID > 0 {
				selectedTierID := pricing.TemplateTierID
				items[idx].tierID = &selectedTierID
			}
			items[idx].unitPrice = pricing.UnitPrice
			items[idx].quantityBasis = firstNonEmpty(strings.TrimSpace(pricing.QuantityBasis), "sales_spec_count")
			items[idx].baseLineTotal = pricing.UnitPrice * float64(items[idx].units)
			applyItemDiscount(idx)
			items[idx].matchedPriceQty = float64(items[idx].units)
			items[idx].priceListType = listType
			items[idx].itemBeanListPublicationID = usage.PublicationID
			items[idx].itemBeanListVersionNo = usage.VersionNo
			items[idx].priceSourceJSON = canonicalPriceSource(idx, beanListPriceSourceJSONWithPricing(listType, usage, *items[idx].productID, pricing))
			items[idx].priceSourceJSON = withOrderPriceSelectionSnapshotJSON(items[idx].priceSourceJSON, items[idx].priceSelectionMode, items[idx].selectedPriceRowKey, usage, pricing)
			totalAmt += items[idx].baseLineTotal
			itemDiscountAmt += items[idx].discountAmount
			continue
		} else if items[idx].productKind == "drip_bag" && items[idx].productID != nil {
			if pricingProductID <= 0 {
				return salesapp.SaveOrderResult{}, fmt.Errorf("BOM spec has no compatible published price identity")
			}
			var usage orderbeans.Usage
			var pricing orderbeans.PublishedPricing
			var priceListType string
			tierSelected := false
			for _, candidate := range dripOrderBeanListCandidates(cmd, items[idx].itemBeanListPublicationID, items[idx].priceListType, retailOrder) {
				resolvedUsage, err := orderbeans.ResolveUsageForPublication(ctx, tx, r.schema, cmd.CustomerID, pricingProductID, candidate.ListType, candidate.RequestedPublicationID)
				if err != nil {
					return salesapp.SaveOrderResult{}, err
				}
				if resolvedUsage.PublicationID <= 0 {
					continue
				}
				selectedUsage, resolvedPricing, selected, err := resolveEmployeeSelectedTier(idx, pricingProductID, candidate.ListType, resolvedUsage.PublicationID, 0, 0, pricingSpecG, pricingSalesUnit, items[idx].unitBagCount)
				if err != nil {
					return salesapp.SaveOrderResult{}, err
				}
				if selected {
					resolvedUsage = selectedUsage
					tierSelected = true
				} else {
					resolvedPricing, err = orderbeans.ResolvePublishedPricingForPublicationWithUnit(ctx, tx, r.schema, cmd.CustomerID, pricingProductID, candidate.ListType, resolvedUsage.PublicationID, pricingSpecG, items[idx].units, pricingSalesUnit, items[idx].unitBagCount)
					if err != nil {
						return salesapp.SaveOrderResult{}, err
					}
				}
				if resolvedPricing.UnitPrice <= 0 {
					return salesapp.SaveOrderResult{}, fmt.Errorf("缺少挂耳价格表价格")
				}
				usage = resolvedUsage
				pricing = resolvedPricing
				priceListType = candidate.ListType
				break
			}
			if usage.PublicationID <= 0 || pricing.UnitPrice <= 0 {
				return salesapp.SaveOrderResult{}, fmt.Errorf("缺少挂耳价格表价格")
			}
			items[idx].tierID = nil
			if tierSelected && pricing.TemplateTierID > 0 {
				selectedTierID := pricing.TemplateTierID
				items[idx].tierID = &selectedTierID
			}
			items[idx].unitPrice = pricing.UnitPrice
			items[idx].quantityBasis = strings.TrimSpace(pricing.QuantityBasis)
			items[idx].baseLineTotal = pricing.UnitPrice * float64(items[idx].units)
			applyItemDiscount(idx)
			items[idx].matchedPriceQty = float64(items[idx].units)
			items[idx].priceListType = priceListType
			items[idx].itemBeanListPublicationID = usage.PublicationID
			items[idx].itemBeanListVersionNo = usage.VersionNo
			items[idx].priceSourceJSON = canonicalPriceSource(idx, beanListPriceSourceJSONWithPricing(priceListType, usage, *items[idx].productID, pricing, selection.Spec))
			items[idx].priceSourceJSON = withOrderPriceSelectionSnapshotJSON(items[idx].priceSourceJSON, items[idx].priceSelectionMode, items[idx].selectedPriceRowKey, usage, pricing)
			totalAmt += items[idx].baseLineTotal
			itemDiscountAmt += items[idx].discountAmount
			continue
		} else if retailOrder && items[idx].productID != nil {
			if pricingProductID <= 0 {
				return salesapp.SaveOrderResult{}, fmt.Errorf("BOM spec has no compatible published price identity")
			}
			requestedPublicationID := orderItemBeanListPublicationID(cmd, items[idx].itemBeanListPublicationID, orderbeans.ListTypeRetail)
			usage, err := orderbeans.ResolveUsageForPublication(ctx, tx, r.schema, cmd.CustomerID, pricingProductID, orderbeans.ListTypeRetail, requestedPublicationID)
			if err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			if usage.PublicationID <= 0 {
				return salesapp.SaveOrderResult{}, fmt.Errorf("缺少商品价格表价格")
			}
			selectedUsage, pricing, selected, err := resolveEmployeeSelectedTier(idx, pricingProductID, orderbeans.ListTypeRetail, usage.PublicationID, 0, 0, pricingSpecG, pricingSalesUnit, items[idx].unitBagCount)
			if err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			if selected {
				usage = selectedUsage
			} else {
				pricing, err = orderbeans.ResolvePublishedPricingForPublicationWithUnit(ctx, tx, r.schema, cmd.CustomerID, pricingProductID, orderbeans.ListTypeRetail, usage.PublicationID, pricingSpecG, items[idx].units, pricingSalesUnit, items[idx].unitBagCount)
				if err != nil {
					return salesapp.SaveOrderResult{}, err
				}
			}
			if pricing.UnitPrice <= 0 {
				return salesapp.SaveOrderResult{}, fmt.Errorf("缺少商品价格表价格")
			}
			items[idx].tierID = nil
			if selected && pricing.TemplateTierID > 0 {
				selectedTierID := pricing.TemplateTierID
				items[idx].tierID = &selectedTierID
			}
			items[idx].unitPrice = pricing.UnitPrice
			items[idx].quantityBasis = strings.TrimSpace(pricing.QuantityBasis)
			items[idx].baseLineTotal = publishedPricingLineTotal(pricing, pricingSpecG, items[idx].units)
			applyItemDiscount(idx)
			items[idx].priceListType = orderbeans.ListTypeRetail
			items[idx].itemBeanListPublicationID = usage.PublicationID
			items[idx].itemBeanListVersionNo = usage.VersionNo
			items[idx].priceSourceJSON = canonicalPriceSource(idx, beanListPriceSourceJSONWithPricing(orderbeans.ListTypeRetail, usage, *items[idx].productID, pricing, selection.Spec))
			items[idx].priceSourceJSON = withOrderPriceSelectionSnapshotJSON(items[idx].priceSourceJSON, items[idx].priceSelectionMode, items[idx].selectedPriceRowKey, usage, pricing)
			totalAmt += items[idx].baseLineTotal
			itemDiscountAmt += items[idx].discountAmount
			continue
		} else if items[idx].productID != nil && items[idx].productKind == "green_bean" {
			if pricingProductID <= 0 {
				return salesapp.SaveOrderResult{}, fmt.Errorf("BOM spec has no compatible published price identity")
			}
			requestedPublicationID := orderItemBeanListPublicationID(cmd, items[idx].itemBeanListPublicationID, orderbeans.ListTypeGreen)
			usage, err := orderbeans.ResolveUsageForPublication(ctx, tx, r.schema, cmd.CustomerID, pricingProductID, orderbeans.ListTypeGreen, requestedPublicationID)
			if err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			if usage.PublicationID <= 0 {
				return salesapp.SaveOrderResult{}, fmt.Errorf("缺少生豆豆单价格")
			}
			selectedUsage, pricing, selected, err := resolveEmployeeSelectedTier(idx, pricingProductID, orderbeans.ListTypeGreen, usage.PublicationID, 0, 0, pricingSpecG, pricingSalesUnit, items[idx].unitBagCount)
			if err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			if selected {
				usage = selectedUsage
			} else {
				pricing, err = orderbeans.ResolvePublishedPricingForPublicationWithUnit(ctx, tx, r.schema, cmd.CustomerID, pricingProductID, orderbeans.ListTypeGreen, usage.PublicationID, pricingSpecG, items[idx].units, pricingSalesUnit, items[idx].unitBagCount)
				if err != nil {
					return salesapp.SaveOrderResult{}, err
				}
			}
			if pricing.UnitPrice <= 0 {
				return salesapp.SaveOrderResult{}, fmt.Errorf("缺少生豆豆单价格")
			}
			items[idx].tierID = nil
			if selected && pricing.TemplateTierID > 0 {
				selectedTierID := pricing.TemplateTierID
				items[idx].tierID = &selectedTierID
			}
			items[idx].unitPrice = pricing.UnitPrice
			items[idx].quantityBasis = strings.TrimSpace(pricing.QuantityBasis)
			items[idx].priceListType = orderbeans.ListTypeGreen
			items[idx].itemBeanListPublicationID = usage.PublicationID
			items[idx].itemBeanListVersionNo = usage.VersionNo
			items[idx].priceSourceJSON = canonicalPriceSource(idx, beanListPriceSourceJSONWithPricing(orderbeans.ListTypeGreen, usage, *items[idx].productID, pricing, selection.Spec))
			items[idx].priceSourceJSON = withOrderPriceSelectionSnapshotJSON(items[idx].priceSourceJSON, items[idx].priceSelectionMode, items[idx].selectedPriceRowKey, usage, pricing)
			if items[idx].baseLineTotal <= 0 || strings.TrimSpace(pricing.QuantityBasis) == "sales_spec_count" {
				items[idx].baseLineTotal = publishedPricingLineTotal(pricing, pricingSpecG, items[idx].units)
			}
			applyItemDiscount(idx)
			totalAmt += items[idx].baseLineTotal
			itemDiscountAmt += items[idx].discountAmount
			continue
		} else if items[idx].productID != nil {
			if pricingProductID <= 0 {
				return salesapp.SaveOrderResult{}, fmt.Errorf("BOM spec has no compatible published price identity")
			}
			requestedPublicationID := orderItemBeanListPublicationID(cmd, items[idx].itemBeanListPublicationID, orderbeans.ListTypeCommercial)
			usage, err := orderbeans.ResolveUsageForPublication(ctx, tx, r.schema, cmd.CustomerID, pricingProductID, orderbeans.ListTypeCommercial, requestedPublicationID)
			if err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			if usage.PublicationID <= 0 {
				return salesapp.SaveOrderResult{}, fmt.Errorf("缺少商品价格表价格")
			}
			selectedUsage, pricing, selected, err := resolveEmployeeSelectedTier(idx, pricingProductID, orderbeans.ListTypeCommercial, usage.PublicationID, 0, 0, pricingSpecG, pricingSalesUnit, items[idx].unitBagCount)
			if err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			if selected {
				usage = selectedUsage
			} else {
				pricing, err = orderbeans.ResolvePublishedPricingForPublicationWithUnit(ctx, tx, r.schema, cmd.CustomerID, pricingProductID, orderbeans.ListTypeCommercial, usage.PublicationID, pricingSpecG, items[idx].units, pricingSalesUnit, items[idx].unitBagCount)
				if err != nil {
					return salesapp.SaveOrderResult{}, err
				}
			}
			if pricing.UnitPrice <= 0 {
				return salesapp.SaveOrderResult{}, fmt.Errorf("缺少商品价格表价格")
			}
			items[idx].tierID = nil
			if selected && pricing.TemplateTierID > 0 {
				selectedTierID := pricing.TemplateTierID
				items[idx].tierID = &selectedTierID
			}
			items[idx].unitPrice = pricing.UnitPrice
			items[idx].quantityBasis = strings.TrimSpace(pricing.QuantityBasis)
			items[idx].baseLineTotal = publishedPricingLineTotal(pricing, pricingSpecG, items[idx].units)
			applyItemDiscount(idx)
			items[idx].priceListType = orderbeans.ListTypeCommercial
			items[idx].itemBeanListPublicationID = usage.PublicationID
			items[idx].itemBeanListVersionNo = usage.VersionNo
			items[idx].priceSourceJSON = canonicalPriceSource(idx, beanListPriceSourceJSONWithPricing(orderbeans.ListTypeCommercial, usage, *items[idx].productID, pricing, selection.Spec))
			items[idx].priceSourceJSON = withOrderPriceSelectionSnapshotJSON(items[idx].priceSourceJSON, items[idx].priceSelectionMode, items[idx].selectedPriceRowKey, usage, pricing)
			totalAmt += items[idx].baseLineTotal
			itemDiscountAmt += items[idx].discountAmount
			continue
		}

		if items[idx].baseLineTotal == 0 {
			items[idx].baseLineTotal = items[idx].lineTotal
		}
		if items[idx].baseLineTotal == 0 {
			items[idx].baseLineTotal = orderManualPriceLineTotal(items[idx].unitPrice, orderDiscountItem{
				productKind:   items[idx].productKind,
				salesUnit:     items[idx].salesUnit,
				quantityBasis: items[idx].quantityBasis,
				specG:         items[idx].specG,
				units:         items[idx].units,
			}, retailOrder)
		}
		applyItemDiscount(idx)
		totalAmt += items[idx].baseLineTotal
		itemDiscountAmt += items[idx].discountAmount
	}
	{
		actualIDs := make([]int64, 0, len(items))
		frozenIDs := map[int64]bool{}
		liveIDs := map[int64]bool{}
		for _, it := range items {
			if it.frozenConversion || it.sampleSnapshot || it.preserveExistingSnapshot {
				frozenIDs[it.itemBeanListPublicationID] = true
			} else {
				liveIDs[it.itemBeanListPublicationID] = true
			}
		}
		validationCmd := cmd
		validationCmd.SelectedPriceTableIDs = nil
		for _, id := range cmd.SelectedPriceTableIDs {
			if !frozenIDs[id] || liveIDs[id] {
				validationCmd.SelectedPriceTableIDs = append(validationCmd.SelectedPriceTableIDs, id)
			}
		}
		for _, it := range items {
			if it.frozenConversion || it.sampleSnapshot || it.preserveExistingSnapshot {
				continue
			}
			actualIDs = append(actualIDs, it.itemBeanListPublicationID)
		}
		tableMetadata, selectionErr := validateSelectedPriceTablesTx(ctx, tx, r.schema, validationCmd, actualIDs)
		if selectionErr != nil {
			return salesapp.SaveOrderResult{}, selectionErr
		}
		contents := map[int64][]byte{}
		for i := range items {
			it := &items[i]
			if it.frozenConversion || it.preserveExistingSnapshot {
				continue
			}
			table := tableMetadata[it.itemBeanListPublicationID]
			if table.ReleaseID != "" {
				raw, loaded := contents[table.ID]
				if !loaded {
					if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT content_json FROM %s.bean_list_publications WHERE id=$1", r.schema), table.ID).Scan(&raw); err != nil {
						return salesapp.SaveOrderResult{}, err
					}
					contents[table.ID] = raw
				}
				productID := int64(0)
				if it.productID != nil {
					productID = *it.productID
				}
				// Only original frozen rows were skipped above; every new row must
				// belong to the selected published table, including manual prices.
				if err := validateNamedOrderItemSnapshot(raw, table, productID, it.bomSpecID, it.bomVariantID, it.specG, it.units, it.salesUnit, it.unitBagCount); err != nil {
					return salesapp.SaveOrderResult{}, fmt.Errorf("商品「%s」：%w", it.name, err)
				}
			}
			it.priceSourceJSON = withNamedPriceTableSnapshot(it.priceSourceJSON, table)
		}
	}

	if cmd.RequireCurrentDefaultPublications {
		checked := make(map[string]bool)
		for _, it := range items {
			if it.frozenConversion || it.sampleSnapshot || it.preserveExistingSnapshot {
				continue
			}
			key := fmt.Sprintf("%d:%s", it.itemBeanListPublicationID, it.priceListType)
			if checked[key] {
				continue
			}
			checked[key] = true
			current, err := isCurrentDefaultOrderPublicationTx(ctx, tx, r.schema, cmd.CustomerID, it.itemBeanListPublicationID, it.priceListType, len(cmd.SelectedPriceTableIDs) > 0)
			if err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			if !current {
				return salesapp.SaveOrderResult{}, salesapp.NewOrderEditConflictError("价格表已更新，请重新选择商品规格后保存")
			}
		}
	}

	if allowFreeSamplePrice || sampleEdit {
		if strings.TrimSpace(cmd.ReceiverName) == "" || strings.TrimSpace(cmd.ReceiverPhone) == "" || strings.TrimSpace(cmd.ReceiverAddress) == "" {
			return salesapp.SaveOrderResult{}, fmt.Errorf("请在订单顶部收件信息中补齐收件人、电话和地址")
		}
	}

	// Amount calculation (items + shipping - discount)
	shippingAmt := cmd.ShippingAmount
	var freightSnapshot *freightdomain.Snapshot
	var freightAvailable bool
	if err := tx.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", r.schema+".order_freight_snapshots").Scan(&freightAvailable); err != nil {
		return salesapp.SaveOrderResult{}, err
	}
	var storedFreight *freightdomain.Snapshot
	if freightAvailable && cmd.EditID > 0 {
		fr := freightpg.NewRepository(r.pool, r.schema)
		// Reviewed employee edits change only the customer charge. Actual
		// carrier charges remain independently recorded and never get rewritten.
		if !cmd.FinanceEditable {
			if err := fr.EditableTx(ctx, tx, cmd.EditID); err != nil {
				return salesapp.SaveOrderResult{}, err
			}
		}
		storedFreight, err = fr.SnapshotTx(ctx, tx, cmd.EditID)
		if err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}
	legacyEmployeeFreight := cmd.LegacyEmployeeFreight && cmd.DraftEmployeeID > 0 && !cmd.CustomerSubmission && cmd.EditID == 0 &&
		cmd.FreightProtocol == "" && cmd.FreightQuoteToken == "" && cmd.ExpectedFreightToken == "" && cmd.FreightOverride == nil &&
		cmd.ShippingProvince == "" && cmd.ShippingCity == "" && cmd.ShippingDistrict == ""
	if freightAvailable && (cmd.FreightProtocol == freightdomain.OrderProtocol || legacyEmployeeFreight) && cmd.FulfillmentMode == "" && cmd.DeliveryMode != "customer_stock" {
		if cmd.CustomerSubmission {
			return salesapp.SaveOrderResult{}, fmt.Errorf("客户不能调整本单运费")
		}
		fr := freightpg.NewRepository(r.pool, r.schema)
		weightItems := make([]freightpg.WeightItem, 0, len(items))
		for _, i := range items {
			if i.productID == nil {
				return salesapp.SaveOrderResult{}, fmt.Errorf("商品无效")
			}
			weightItems = appendPurchaseDeliveryWeights(weightItems, freightpg.WeightItem{ProductID: *i.productID, BomSpecID: i.bomSpecID, BomVariantID: i.bomVariantID, Qty: i.units}, i.processingQuote)
		}
		override := cmd.FreightOverride
		if legacyEmployeeFreight {
			// Old employee forms explicitly charge shipping now, including zero.
			// Freeze that amount rather than inventing consent to deferred billing.
			cents := math.Round(cmd.ShippingAmount * 100)
			if math.IsNaN(cents) || math.IsInf(cents, 0) || cents < 0 || cents > float64(freightdomain.MaxCents) || math.Abs(cmd.ShippingAmount*100-cents) > 0.00001 {
				return salesapp.SaveOrderResult{}, fmt.Errorf("运费需为非负金额，最多两位小数")
			}
			amount, free := int64(cents), false
			override = &freightdomain.Override{ManualAmountCents: &amount, FreeShipping: &free}
		}
		q, e := fr.QuoteOrderTx(ctx, tx, cmd.CustomerID, cmd.EditID, cmd.ExpectedFreightToken, freightdomain.Destination{Province: cmd.ShippingProvince, City: cmd.ShippingCity, District: cmd.ShippingDistrict}, weightItems, override)
		if e != nil {
			return salesapp.SaveOrderResult{}, e
		}
		if q.ChargeMode == "auto_current" && !q.EstimateKnown && !q.Policy.FreeShipping {
			return salesapp.SaveOrderResult{}, fmt.Errorf("商品缺少物流重量，请填写本单包裹总重量或手动填写运费")
		}
		if !legacyEmployeeFreight && (q.Token != cmd.FreightQuoteToken || cmd.FreightQuoteToken == "") {
			return salesapp.SaveOrderResult{}, fmt.Errorf("运费已变化，请重新核算")
		}
		if math.Abs(cmd.ShippingAmount-float64(q.CurrentReceivableCents)/100) > 0.00001 {
			return salesapp.SaveOrderResult{}, fmt.Errorf("本单运费与报价不一致")
		}
		if !cmd.FinanceEditable && cmd.PaymentShippingAmount > float64(q.CurrentReceivableCents)/100+0.00001 {
			return salesapp.SaveOrderResult{}, fmt.Errorf("实收运费超过本单运费，请核对收款分配")
		}
		if !cmd.FinanceEditable && q.ChargeMode != "manual_current" && q.ChargeMode != "auto_current" && cmd.PaymentShippingAmount != 0 {
			return salesapp.SaveOrderResult{}, fmt.Errorf("自动预估或包邮不计入本次运费实收")
		}
		if cmd.EditID > 0 {
			old, e := fr.SnapshotTx(ctx, tx, cmd.EditID)
			if e != nil {
				return salesapp.SaveOrderResult{}, e
			}
			if !customerChanged && old != nil && freightdomain.EquivalentOrderQuote(*old, q) {
				q = *old
			}
		}
		freightSnapshot = &q
		shippingAmt = float64(q.CurrentReceivableCents) / 100
		if q.CarrierID > 0 {
			cmd.LogisticsCompanyID = q.CarrierID
			cmd.LogisticsProductID = q.ProductID
		}
	} else if freightAvailable && cmd.EditID == 0 && cmd.FulfillmentMode == "" && cmd.DeliveryMode != "customer_stock" {
		if cmd.FreightProtocol != freightdomain.Protocol {
			return salesapp.SaveOrderResult{}, fmt.Errorf("请更新客户端并确认运费待实际账单出账")
		}
		fr := freightpg.NewRepository(r.pool, r.schema)
		p, e := fr.ResolvePolicy(ctx, tx, cmd.CustomerID, "sale", true)
		if e != nil {
			return salesapp.SaveOrderResult{}, e
		}
		p, e = freightdomain.ApplyOverride(p, cmd.FreightOverride, !cmd.CustomerSubmission)
		if e != nil {
			return salesapp.SaveOrderResult{}, e
		}
		weightItems := make([]freightpg.WeightItem, 0, len(items))
		for _, i := range items {
			if i.productID == nil {
				return salesapp.SaveOrderResult{}, fmt.Errorf("商品未配置物流重量")
			}
			weightItems = appendPurchaseDeliveryWeights(weightItems, freightpg.WeightItem{ProductID: *i.productID, BomSpecID: i.bomSpecID, BomVariantID: i.bomVariantID, Qty: i.units}, i.processingQuote)
		}
		grams, weightBasis, e := fr.WeightTotals(ctx, tx, cmd.CustomerID, weightItems, true)
		if e != nil {
			return salesapp.SaveOrderResult{}, e
		}
		q, e := fr.QuoteWithOverrideTx(ctx, tx, cmd.CustomerID, "sale", freightdomain.Destination{Province: cmd.ShippingProvince, City: cmd.ShippingCity, District: cmd.ShippingDistrict}, grams, cmd.FreightOverride, !cmd.CustomerSubmission)
		if e != nil {
			return salesapp.SaveOrderResult{}, e
		}
		q = freightpg.AttachWeightBasis(q, weightBasis)
		if cmd.FreightQuoteToken == "" || q.Token != cmd.FreightQuoteToken {
			return salesapp.SaveOrderResult{}, fmt.Errorf("预估运费已变化，请重新核算后提交")
		}
		if cmd.ShippingAmount != 0 || cmd.PaymentShippingAmount != 0 {
			return salesapp.SaveOrderResult{}, fmt.Errorf("预估运费不计入当前应付，请在实际账单确认后收取")
		}
		freightSnapshot = &q
		if q.CarrierID > 0 {
			cmd.LogisticsCompanyID = q.CarrierID
			cmd.LogisticsProductID = q.ProductID
		}
		shippingAmt = 0
	}
	if cmd.FinanceEditable && storedFreight != nil && freightSnapshot == nil && cmd.DeliveryMode != "customer_stock" &&
		(customerChanged || math.Abs(shippingAmt-float64(storedFreight.CurrentReceivableCents)/100) > 0.00001) {
		return salesapp.SaveOrderResult{}, fmt.Errorf("请按当前客户及订单重新核算运费")
	}
	if cmd.DeliveryMode == "customer_stock" {
		if shippingAmt != 0 || (!cmd.FinanceEditable && cmd.PaymentShippingAmount != 0) {
			return salesapp.SaveOrderResult{}, fmt.Errorf("购货留厂不发生物流，不收运费")
		}
		shippingAmt = 0
	}

	discountAmt := cmd.DiscountAmount + itemDiscountAmt
	roundToInt := cmd.RoundToInt
	outsourceFees := [6]float64{
		cmd.OutsourceMaterialFee,
		cmd.OutsourceRoastFee,
		cmd.OutsourcePackagingFee,
		cmd.OutsourceManualFee,
		cmd.OutsourceTaxFee,
		cmd.OutsourceOtherFee,
	}
	outsourceTotal := cmd.OutsourceMaterialFee + cmd.OutsourceRoastFee + cmd.OutsourcePackagingFee + cmd.OutsourceManualFee + cmd.OutsourceTaxFee + cmd.OutsourceOtherFee
	otherFee, otherFeeNote := storedOtherFee, storedOtherFeeNote
	if cmd.OtherFee != nil {
		otherFee = *cmd.OtherFee
	}
	if cmd.OtherFeeNote != nil {
		otherFeeNote = strings.TrimSpace(*cmd.OtherFeeNote)
	}
	if otherFee == 0 {
		otherFeeNote = ""
	}
	if editID > 0 && !cmd.FinanceEditable && (otherFee != storedOtherFee || otherFeeNote != storedOtherFeeNote) {
		if err := ensureOtherFeeEditableTx(ctx, tx, r.schema, editID); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}
	grand0 := totalAmt + shippingAmt - discountAmt + outsourceTotal + otherFee
	grandTotal, roundingAmt := applyRoundToInt(grand0, roundToInt)

	// Reject an explicit first-confirmation receipt before the freight helper
	// can rewrite payment fields, then let that helper normalize old orders.
	if cmd.RequireConfirmation && ((cmd.PrepaymentAmount != nil && *cmd.PrepaymentAmount > 0) || cmd.PaymentGoodsAmount > 0 || cmd.PaymentShippingAmount > 0) {
		var accepted int64
		if editID > 0 {
			if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE((to_jsonb(o)->>'confirmation_accepted_revision')::bigint,0) FROM %s.orders o WHERE id=$1`, r.schema), editID).Scan(&accepted); err != nil {
				return salesapp.SaveOrderResult{}, err
			}
		}
		if accepted == 0 {
			return salesapp.SaveOrderResult{}, fmt.Errorf("待首次确认订单不能登记收款；请先提交未收款订单，确认后逐笔登记实际到账")
		}
	}
	if cmd.EditID > 0 && (cmd.FinanceEditable || freightSnapshot != nil || storedFreight != nil || otherFee != storedOtherFee) {
		if e := protectFreightReceiptsTx(ctx, tx, r.schema, cmd.EditID, &cmd, shippingAmt, grandTotal); e != nil {
			return salesapp.SaveOrderResult{}, e
		}
	}
	// 默认付款状态：未选择时自动写入“已付款”（兼容“已收款”命名）。
	payStatusID := cmd.PayStatusID
	if payStatusID == 0 {
		payStatusID = lookupDefaultStatusID(ctx, tx, r.schema, "pay_statuses", "已付款", "已收款")
	}
	prepayment := 0.0
	var previousPay, previousVoucher int64
	if cmd.EditID > 0 {
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE((to_jsonb(o)->>'prepayment_amount')::numeric,0)::float8, COALESCE(o.pay_status_id,0), COALESCE(o.payment_voucher_asset_id,0) FROM %s.orders o WHERE id=$1 FOR UPDATE`, r.schema), cmd.EditID).Scan(&prepayment, &previousPay, &previousVoucher); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}
	previousPrepayment := prepayment
	if cmd.PrepaymentAmount != nil {
		prepayment = *cmd.PrepaymentAmount
	}
	if cmd.RequireConfirmation && (prepayment > 0 || cmd.PaymentGoodsAmount > 0 || cmd.PaymentShippingAmount > 0) {
		var accepted int64
		if editID > 0 {
			if err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE((to_jsonb(o)->>'confirmation_accepted_revision')::bigint,0) FROM %s.orders o WHERE id=$1`, r.schema), editID).Scan(&accepted); err != nil {
				return salesapp.SaveOrderResult{}, err
			}
		}
		if accepted == 0 {
			return salesapp.SaveOrderResult{}, fmt.Errorf("待首次确认订单不能登记收款；请先提交未收款订单，确认后逐笔登记实际到账")
		}
	}
	settlementReason, payStatusID, err := r.resolveSampleSettlementTx(ctx, tx, &cmd, allowFreeSamplePrice || sampleEdit, totalAmt, shippingAmt, outsourceTotal+otherFee, grandTotal, payStatusID, prepayment)
	if err != nil {
		return salesapp.SaveOrderResult{}, err
	}
	if editID == 0 && strings.TrimSpace(cmd.DeliveryMode) == "customer_stock" {
		payStatusID = cmd.PayStatusID
	}
	paymentStatus, err := lookupStatusName(ctx, tx, r.schema, "pay_statuses", payStatusID)
	if err != nil {
		return salesapp.SaveOrderResult{}, err
	}
	if cmd.RequirePaidVoucher && settlementReason != "free_sample" {
		if err := validatePaidVoucherTx(ctx, tx, r.schema, previousPay != payStatusID, paymentStatus, previousVoucher, cmd.PaymentVoucherAssetID, cmd.Actor); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}
	// Reducing the amount due does not rewrite an earlier deposit. Explicitly
	// changed deposits still go through the standard registration checks.
	retainDeposit := cmd.FinanceEditable && previousPay == payStatusID && previousPrepayment == prepayment && prepayment > 0 && prepayment >= grandTotal
	if !retainDeposit {
		if err := salesdomain.ValidatePrepayment(paymentStatus, prepayment, grandTotal); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}
	if editID == 0 && !cmd.CustomerSubmission && !cmd.BackfillMode && !cmd.RequireConfirmation && cmd.AmendmentID == 0 && settlementReason != "free_sample" && cmd.ReceiptDate != "" && (prepayment > 0 || cmd.PaymentGoodsAmount > 0 || cmd.PaymentShippingAmount > 0) {
		if _, valid := initialOrderReceiptConsistent(paymentStatus, grandTotal, shippingAmt, prepayment, cmd.PaymentGoodsAmount, cmd.PaymentShippingAmount); !valid {
			return salesapp.SaveOrderResult{}, fmt.Errorf("实际收款、货款及运费分项和付款状态不一致，请核对")
		}
	}
	paymentMethod := ""
	if settlementReason != "free_sample" {
		paymentMethod, err = normalizeOrderPaymentMethodForStatusTx(ctx, tx, r.schema, payStatusID, cmd.PaymentMethod)
		if err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}

	// 默认发货状态：未选择时自动写入“未发货”。
	shipStatusID := cmd.ShipStatusID
	if cmd.FinanceEditable && shipStatusID == 0 {
		shipStatusID = existingShipStatusID
	}
	if shipStatusID == 0 {
		shipStatusID = lookupDefaultStatusID(ctx, tx, r.schema, "ship_statuses", "未发货")
	}
	if cmd.RequireConfirmation {
		var name string
		if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT name FROM %s.ship_statuses WHERE id=$1", r.schema), shipStatusID).Scan(&name); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
		if name != "未发货" && name != "待发货" {
			return salesapp.SaveOrderResult{}, fmt.Errorf("履约订单保存后待确认，不能同时设置发货状态")
		}
		if strings.TrimSpace(cmd.ShipTrackingNo) != "" {
			var previous struct {
				Tracking string `json:"ship_tracking_no"`
			}
			if confirmationBefore != nil {
				if err := json.Unmarshal(confirmationBefore.Order, &previous); err != nil {
					return salesapp.SaveOrderResult{}, err
				}
			}
			if confirmationBefore == nil || salesapp.TrackingNumbersSummary(salesapp.NormalizeTrackingNumbers(cmd.ShipTrackingNo)) != salesapp.TrackingNumbersSummary(salesapp.NormalizeTrackingNumbers(previous.Tracking)) {
				return salesapp.SaveOrderResult{}, fmt.Errorf("请在订单确认后通过发货操作填写快递单号")
			}
		}
	}
	if salesdomain.IsNonCourierShipMethod(cmd.ShipMethod) {
		cmd.LogisticsCompanyID, cmd.LogisticsProductID = 0, 0
		cmd.ShipTrackingNo = ""
	}
	shipToValidate := shipStatusID
	if cmd.FinanceEditable && existingShipStatusID == shipStatusID && hasRecordedShipment(editState) {
		shipToValidate = 0
	}
	if err := validateOrderFulfillmentWithPaymentPolicyTx(ctx, tx, r.schema, payStatusID, shipToValidate, cmd.LogisticsCompanyID, cmd.LogisticsProductID, cmd.PaymentGoodsAmount, cmd.PaymentShippingAmount, cmd.PaymentVoucherAssetID, cmd.ShipMethod, settlementReason == "free_sample", (allowFreeSamplePrice || sampleEdit) && totalAmt == 0); err != nil {
		return salesapp.SaveOrderResult{}, err
	}

	shipMethod := strings.TrimSpace(cmd.ShipMethod)
	if shipMethod == "" {
		if orderWeightG <= 15000 {
			shipMethod = "sf_small"
		} else {
			shipMethod = "sf_large"
		}
	}
	shipTrackingNo := salesapp.TrackingNumbersSummary(salesapp.NormalizeTrackingNumbers(cmd.ShipTrackingNo))

	responsibleType, responsibleID, responsibleName := strings.TrimSpace(cmd.ResponsibleType), cmd.ResponsibleID, strings.TrimSpace(cmd.ResponsibleName)
	if !cmd.PreserveResponsibleSnapshot {
		responsibleType, responsibleID, responsibleName, err = resolveOrderResponsibleParty(ctx, tx, r.schema, cmd.CustomerID)
		if err != nil {
			if fallbackType, fallbackID, fallbackName, ok := orderResponsiblePartyFallback(cmd, err); ok {
				responsibleType, responsibleID, responsibleName, err = fallbackType, fallbackID, fallbackName, nil
			}
		}
		if err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}

	portalServiceCode, sourceWarehouse := r.orderFulfillmentMarkersTx(ctx, tx, cmd.CustomerID)
	if cmd.PreserveFulfillmentSnapshot {
		portalServiceCode = strings.TrimSpace(cmd.PortalServiceCode)
		sourceWarehouse = strings.TrimSpace(cmd.SourceWarehouse)
	} else if cmd.PortalServiceCode != "" {
		portalServiceCode = cmd.PortalServiceCode
	}
	publicationRefs := make([]orderHeaderPublicationRef, 0, len(items))
	manualSamplesOnly := len(items) > 0
	for _, it := range items {
		manualSamplesOnly = manualSamplesOnly && (allowFreeSamplePrice || it.sampleSnapshot) && it.manualPrice != nil
		publicationRefs = append(publicationRefs, orderHeaderPublicationRef{
			publicationID: it.itemBeanListPublicationID,
			listType:      it.priceListType,
		})
	}
	headerPublicationID, ambiguousHeaderPublication := resolvedOrderHeaderPublicationID(
		selectedOrderBeanListPublicationID(cmd, orderbeans.ListTypeCommercial),
		publicationRefs,
		orderbeans.ListTypeCommercial,
	)
	beanListPublicationID := int64(0)
	beanListVersionNo := ""
	frozenHeaderVersion := ""
	for _, it := range items {
		if (it.frozenConversion || it.preserveExistingSnapshot) && it.itemBeanListPublicationID == headerPublicationID {
			frozenHeaderVersion = it.itemBeanListVersionNo
		}
	}
	if !ambiguousHeaderPublication && frozenHeaderVersion != "" {
		beanListPublicationID, beanListVersionNo = headerPublicationID, frozenHeaderVersion
	} else if !ambiguousHeaderPublication && !(manualSamplesOnly && headerPublicationID == 0) {
		beanListPublicationID, beanListVersionNo, err = r.resolveOrderBeanListPublicationTx(ctx, tx, cmd.CustomerID, headerPublicationID, orderbeans.ListTypeCommercial)
		if err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}

	var originalItemWeights map[int64]frozenOrderItemWeight
	insertItemSQL := orderItemsInsertSQL(r.schema)
	updateIDs := map[int64]bool{}
	if editID > 0 {
		if !cmd.PreserveFulfillmentSnapshot && !customerChanged {
			portalServiceCode, sourceWarehouse = existingPortalServiceCode, existingSourceWarehouse
		}
		uq := fmt.Sprintf(`
				UPDATE %s.orders
				SET document_date=$2,
					order_date=$3,
					customer_id=$4,
					source_id=$5,
					order_type_id=$6,
					pay_status_id=$7,
					payment_method=$8,
					ship_status_id=$9,
					ship_method=$10,
					ship_tracking_no=$11,
					notes=$12,
					total_amount=$13,
					shipping_amount=$14,
					discount_amount=$15,
					round_to_int=$16,
					rounding_amount=$17,
					grand_total=$18,
					express_fee=$19,
					outsource_material_fee=$20,
					outsource_roast_fee=$21,
					outsource_packaging_fee=$22,
					outsource_manual_fee=$23,
					outsource_tax_fee=$24,
					outsource_other_fee=$25,
						outsource_total_fee=$26,
						responsible_party_type=$27,
						responsible_party_id=$28,
						responsible_party_name=$29,
						portal_service_code=$30,
						source_warehouse=$31,
						bean_list_publication_id=$32,
						bean_list_version_no=$33,
						logistics_company_id=$34,
						logistics_product_id=$35,
						payment_goods_amount=$36,
						payment_shipping_amount=$37,
						payment_voucher_asset_id=$38,
						receiver_name=$39,
						receiver_phone=$40,
						receiver_address=$41,
						receiver_company=$42, other_fee=$43, other_fee_note=$44
					WHERE id=$1
			`, r.schema)
		if _, err := tx.Exec(ctx, uq,
			orderID,
			documentDate,
			od,
			cmd.CustomerID,
			nullInt(cmd.SourceID),
			nullInt(cmd.OrderTypeID),
			nullInt(payStatusID),
			paymentMethod,
			nullInt(shipStatusID),
			notNullText(shipMethod),
			notNullText(shipTrackingNo),
			notNullText(cmd.Notes),
			totalAmt,
			shippingAmt,
			discountAmt,
			roundToInt,
			roundingAmt,
			grandTotal,
			notNullText(cmd.ExpressFee),
			outsourceFees[0],
			outsourceFees[1],
			outsourceFees[2],
			outsourceFees[3],
			outsourceFees[4],
			outsourceFees[5],
			outsourceTotal,
			responsibleType,
			responsibleID,
			responsibleName,
			portalServiceCode,
			sourceWarehouse,
			beanListPublicationID,
			beanListVersionNo,
			cmd.LogisticsCompanyID,
			cmd.LogisticsProductID,
			cmd.PaymentGoodsAmount,
			cmd.PaymentShippingAmount,
			cmd.PaymentVoucherAssetID,
			notNullText(cmd.ReceiverName),
			notNullText(cmd.ReceiverPhone),
			notNullText(cmd.ReceiverAddress),
			notNullText(cmd.ReceiverCompany), otherFee, otherFeeNote,
		); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
		if !cmd.RequireConfirmation {
			for _, invalidate := range []string{
				fmt.Sprintf("UPDATE %s.sales_order_documents SET is_latest=false WHERE order_id=$1", r.schema),
				fmt.Sprintf("UPDATE %s.sales_order_images SET is_latest=false WHERE order_id=$1", r.schema),
				fmt.Sprintf("UPDATE %s.delivery_note_documents SET is_latest=false WHERE order_id=$1", r.schema),
				fmt.Sprintf("UPDATE %s.combined_sales_order_documents SET is_latest=false WHERE order_ids @> jsonb_build_array($1::bigint)", r.schema),
				fmt.Sprintf("UPDATE %s.combined_sales_order_images SET is_latest=false WHERE order_ids @> jsonb_build_array($1::bigint)", r.schema),
				fmt.Sprintf("UPDATE %s.combined_delivery_note_documents SET is_latest=false WHERE order_ids @> jsonb_build_array($1::bigint)", r.schema),
			} {
				if _, err := tx.Exec(ctx, invalidate, orderID); err != nil {
					return salesapp.SaveOrderResult{}, err
				}
			}
		}
		originalItemWeights, err = captureOrderItemWeightsTx(ctx, tx, r.schema, orderID)
		if err != nil {
			return salesapp.SaveOrderResult{}, err
		}
		// Order editing can rebuild rows. Carry omitted notes by the exact old
		// item identity before deletion; an explicit empty array clears them.
		for idx := range items {
			it := &items[idx]
			if it.itemID <= 0 || it.operationNotes != nil {
				continue
			}
			var raw string
			var oldProduct, oldSpec, oldVariant int64
			err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(product_id,0),COALESCE(bom_spec_id,0),COALESCE(bom_variant_id,0),COALESCE(to_jsonb(oi)->'operation_notes_json','[]'::jsonb)::text FROM %s.order_items oi WHERE order_id=$1 AND id=$2 FOR UPDATE`, r.schema), orderID, it.itemID).Scan(&oldProduct, &oldSpec, &oldVariant, &raw)
			if errors.Is(err, pgx.ErrNoRows) {
				return salesapp.SaveOrderResult{}, salesapp.NewOrderEditConflictError("原商品明细已变化，请重新打开订单后再编辑")
			}
			if err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			var saved []salesapp.OrderOperationNote
			if err = json.Unmarshal([]byte(raw), &saved); err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			if len(saved) == 0 {
				continue
			}
			if it.productID == nil || *it.productID != oldProduct || it.bomSpecID != oldSpec || it.bomVariantID != oldVariant {
				return salesapp.SaveOrderResult{}, fmt.Errorf("商品规格已变化，请重新核对工序备注")
			}
			it.operationNotes = &saved
		}
		// Preserve validated historical rows in place: the BOM identity guard allows
		// unchanged archived variants on UPDATE, while INSERT correctly requires current identity.
		frozenItemIDs := []int64{}
		seenFrozenItems := map[int64]bool{}
		for _, it := range items {
			if !it.frozenConversion && !it.preserveExistingSnapshot {
				if !cmd.FinanceEditable || it.itemID <= 0 || it.productID == nil {
					continue
				}
				original, ok := originalItemWeights[it.itemID]
				if !ok {
					return salesapp.SaveOrderResult{}, salesapp.NewOrderEditConflictError("原商品明细已变化，请重新打开订单后再编辑")
				}
				// Never repurpose an already linked row for another product, BOM or
				// processing assignment. Keep the original when only its price changes.
				_, purchased := storedPurchases[it.itemID]
				if original.ProductID != *it.productID || original.BomSpecID != it.bomSpecID || original.BomVariantID != it.bomVariantID || purchased && !keptPurchases[it.itemID] {
					continue
				}
				updateIDs[it.itemID] = true
			}
			if seenFrozenItems[it.itemID] {
				return salesapp.SaveOrderResult{}, fmt.Errorf("同一历史明细不能重复提交，请使用新增明细并重新报价")
			}
			seenFrozenItems[it.itemID] = true
			frozenItemIDs = append(frozenItemIDs, it.itemID)
			if purchase, ok := storedPurchases[it.itemID]; ok && it.processingQuote != nil {
				frozenItemIDs = append(frozenItemIDs, purchase.Delivery)
			}
		}
		if preservePhysical {
			if err = retireSalesOrderLinesTx(ctx, tx, r.schema, orderID, frozenItemIDs); err != nil {
				return salesapp.SaveOrderResult{}, err
			}
		} else if _, err := tx.Exec(ctx, fmt.Sprintf("DELETE FROM %s.order_items WHERE order_id=$1 AND line_no>=0 AND NOT(id=ANY($2::bigint[]))", r.schema), orderID, frozenItemIDs); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	} else {
		orderNo, err = nextOrderNoWithAdvisoryLock(ctx, tx, r.schema, documentDate)
		if err != nil {
			return salesapp.SaveOrderResult{}, err
		}
		insertOrderSQL := fmt.Sprintf(`
				INSERT INTO %s.orders(
					document_date, order_date, customer_id,
					source_id, order_type_id, pay_status_id, payment_method, ship_status_id,
					ship_method, ship_tracking_no,
					notes,
					total_amount, shipping_amount, discount_amount,
					round_to_int, rounding_amount, grand_total,
					express_fee,
					outsource_material_fee, outsource_roast_fee, outsource_packaging_fee,
					outsource_manual_fee, outsource_tax_fee, outsource_other_fee, outsource_total_fee,
						responsible_party_type, responsible_party_id, responsible_party_name,
						portal_service_code, source_warehouse,
						receiver_name, receiver_phone, receiver_address, receiver_company,
						bean_list_publication_id, bean_list_version_no,
						order_no,
						logistics_company_id, logistics_product_id,
						payment_goods_amount, payment_shipping_amount, payment_voucher_asset_id, other_fee, other_fee_note
					) VALUES (
						$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,
						$11,$12,$13,
						$14,$15,$16,
						$17,$18,$19,$20,$21,$22,$23,$24,$25,
						$26,$27,$28,
						$29,$30,
						$31,$32,$33,$34,$35,
						$36,$37,
						$38,
						$39,
						$40,$41,$42,$43,$44
					)
					RETURNING id
			`, r.schema)
		err = tx.QueryRow(ctx, insertOrderSQL,
			documentDate,
			od,
			cmd.CustomerID,
			nullInt(cmd.SourceID),
			nullInt(cmd.OrderTypeID),
			nullInt(payStatusID),
			paymentMethod,
			nullInt(shipStatusID),
			notNullText(shipMethod),
			notNullText(shipTrackingNo),
			notNullText(cmd.Notes),
			totalAmt,
			shippingAmt,
			discountAmt,
			roundToInt,
			roundingAmt,
			grandTotal,
			notNullText(cmd.ExpressFee),
			outsourceFees[0],
			outsourceFees[1],
			outsourceFees[2],
			outsourceFees[3],
			outsourceFees[4],
			outsourceFees[5],
			outsourceTotal,
			responsibleType,
			responsibleID,
			responsibleName,
			portalServiceCode,
			sourceWarehouse,
			notNullText(cmd.ReceiverName),
			notNullText(cmd.ReceiverPhone),
			notNullText(cmd.ReceiverAddress),
			notNullText(cmd.ReceiverCompany),
			beanListPublicationID,
			beanListVersionNo,
			orderNo,
			cmd.LogisticsCompanyID,
			cmd.LogisticsProductID,
			cmd.PaymentGoodsAmount,
			cmd.PaymentShippingAmount,
			cmd.PaymentVoucherAssetID, otherFee, otherFeeNote,
		).Scan(&orderID)
		if err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}
	if !cmd.RequireConfirmation && (!cmd.FinanceEditable || existingTracking != shipTrackingNo) {
		if _, err := replaceOrderTrackingNumbersTx(ctx, tx, r.schema, orderID, shipTrackingNo, "order_form", cmd.Actor); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}

	// Rebuild customer supplied production demands from the current order
	// snapshot so edits cannot leave stale customer demand rows behind.
	if !preservePhysical {
		if _, err := tx.Exec(ctx, fmt.Sprintf("DELETE FROM %s.customer_order_production_demands WHERE order_id=$1", r.schema), orderID); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}

	for idx, it := range items {
		if it.preserveExistingSnapshot {
			continue
		}
		qtyAny := any(nil)
		if it.units > 0 {
			qtyAny = it.units
		}
		priceSourceJSON := strings.TrimSpace(it.priceSourceJSON)
		if priceSourceJSON == "" {
			priceSourceJSON = "{}"
		}
		productID := int64(0)
		if it.productID != nil {
			productID = *it.productID
		}
		aliasSnapshot, err := resolveOrderItemCustomerAliasSnapshotTx(ctx, tx, r.schema, cmd.CustomerID, productID, it.customerProductAliasID)
		if err != nil {
			return salesapp.SaveOrderResult{}, err
		}
		if aliasSnapshot.AliasID > 0 {
			it.customerProductAliasID = aliasSnapshot.AliasID
			it.customerProductDisplayNameSnapshot = aliasSnapshot.DisplayName
			it.customerItemCodeSnapshot = aliasSnapshot.CustomerItemCode
			it.brandNameSnapshot = aliasSnapshot.BrandName
		}
		referenceSnapshot, referenceErr := resolveOrderItemCustomerReferenceSnapshotTx(ctx, tx, r.schema, cmd.CustomerID, productID, it.customerProductReferenceID)
		if referenceErr != nil {
			return salesapp.SaveOrderResult{}, referenceErr
		}
		if referenceSnapshot.ReferenceID > 0 {
			it.customerProductReferenceID = referenceSnapshot.ReferenceID
			it.customerProductDisplayNameSnapshot = referenceSnapshot.DisplayName
			it.customerItemCodeSnapshot = referenceSnapshot.CustomerItemCode
			it.brandNameSnapshot = ""
			if strings.TrimSpace(it.productCodeSnapshot) == "" {
				it.productCodeSnapshot = referenceSnapshot.ProductCode
			}
			if strings.TrimSpace(it.productNameSnapshot) == "" {
				it.productNameSnapshot = referenceSnapshot.ProductName
			}
		}
		if strings.TrimSpace(it.productCodeSnapshot) == "" {
			it.productCodeSnapshot = aliasSnapshot.ProductCode
		}
		if strings.TrimSpace(it.productNameSnapshot) == "" {
			it.productNameSnapshot = aliasSnapshot.ProductName
		}
		if strings.TrimSpace(it.customerProductDisplayNameSnapshot) == "" && aliasSnapshot.AliasID > 0 {
			it.customerProductDisplayNameSnapshot = aliasSnapshot.DisplayName
		}
		itemListType := strings.TrimSpace(it.priceListType)
		if itemListType == "" {
			itemListType = orderbeans.ListTypeForProductKind(it.productKind, retailOrder)
		}
		itemPublicationID := orderItemBeanListPublicationID(cmd, it.itemBeanListPublicationID, itemListType)
		if !it.priceOverride && productID > 0 && it.unitPrice <= 0 && it.specG > 0 && it.units > 0 {
			publishedPricing, err := orderbeans.ResolvePublishedPricingForPublicationWithUnit(ctx, tx, r.schema, cmd.CustomerID, productID, itemListType, itemPublicationID, int64(it.specG), int64(it.units), it.salesUnit, it.unitBagCount)
			if err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			if publishedPricing.UnitPrice > 0 {
				it.unitPrice = publishedPricing.UnitPrice
				it.quantityBasis = strings.TrimSpace(publishedPricing.QuantityBasis)
				if it.productKind == "drip_bag" {
					it.baseLineTotal = publishedPricing.UnitPrice * float64(it.units)
				} else {
					it.baseLineTotal = publishedPricingLineTotal(publishedPricing, it.specG, it.units)
				}
				if it.lineTotal <= 0 {
					it.lineTotal = it.baseLineTotal
				}
			}
		}
		usageProductID := productID
		if it.canonicalBOMSpec && it.legacyPricingProductID > 0 {
			usageProductID = it.legacyPricingProductID
		}
		usage := orderbeans.Usage{PublicationID: it.itemBeanListPublicationID, VersionNo: it.itemBeanListVersionNo}
		if it.conversionQuote != nil {
			usage = orderbeans.Usage{PublicationID: it.conversionQuote.PublicationID, VersionNo: it.conversionQuote.VersionNo}
		} else if !(allowFreeSamplePrice || it.sampleSnapshot) || it.manualPrice == nil {
			usage, err = orderbeans.ResolveUsageForPublication(ctx, tx, r.schema, cmd.CustomerID, usageProductID, itemListType, itemPublicationID)
			if err != nil {
				return salesapp.SaveOrderResult{}, err
			}
		}
		if !it.priceOverride && productID > 0 && usage.PublicationID > 0 && strings.TrimSpace(it.priceSourceJSON) == "" {
			priceSourceJSON = beanListPriceSourceJSON(itemListType, usage, productID)
		}
		if it.itemBeanListVersionNo != "" && usage.VersionNo == "" {
			usage.VersionNo = it.itemBeanListVersionNo
		}
		if err := validateCustomerAliasPublishedPrice(it.customerProductAliasID, it.priceOverride, it.unitPrice); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
		if !it.frozenConversion {
			productionConfigJSON, err := loadProductProductionConfigSummaryForOrderItemTx(ctx, tx, r.schema, productID)
			if err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			priceSourceJSON = withProductProductionConfigPriceSourceJSON(priceSourceJSON, productionConfigJSON)
			priceSourceJSON, err = orderPublicationTraceSnapshot(ctx, tx, r.schema, usage.PublicationID, priceSourceJSON, false)
			if err != nil {
				return salesapp.SaveOrderResult{}, err
			}
		}
		if it.frozenConversion {
			if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.order_items SET line_no=$3,item_note=$4,qty=$5,line_total_before_discount=$6,discount_type=$7,discount_value=$8,discount_amount=$9,line_total=$10,matched_price_qty=$11 WHERE order_id=$1 AND id=$2`, r.schema), orderID, it.itemID, idx+1, it.note, qtyAny, it.baseLineTotal, it.discountType, it.discountValue, it.discountAmount, it.lineTotal, it.matchedPriceQty); err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			if err := r.saveOrderOperationNotesTx(ctx, tx, orderID, it.itemID, cmd.Actor, productID, it.bomSpecID, it.bomVariantID, it.operationNotesSubmitted, it.operationNotes); err != nil {
				return salesapp.SaveOrderResult{}, err
			}
			continue
		}
		var insertedItemID int64
		itemQuery := insertItemSQL + " RETURNING id"
		itemArgs := []any{orderID, idx + 1, it.productID, it.bomSpecID, it.bomVariantID, it.customerProductAliasID, it.customerProductReferenceID, nil, it.customerProductDisplayNameSnapshot, it.customerItemCodeSnapshot, it.brandNameSnapshot, it.productCodeSnapshot, it.productNameSnapshot, it.tierID, it.priceOverride, it.productKind, usage.PublicationID, usage.VersionNo, it.name, it.note, qtyAny, notNullTextPtr(it.unit), notNullTextPtr(it.spec), it.unitPrice, it.baseLineTotal, it.discountType, it.discountValue, it.discountAmount, it.lineTotal, it.salesUnit, it.unitBagCount, it.unitBeanG, it.matchedPriceQty, priceSourceJSON}
		if updateIDs[it.itemID] {
			itemQuery = orderItemUpdateSQL(r.schema)
			itemArgs = append(itemArgs, it.itemID)
		}
		if err := tx.QueryRow(ctx, itemQuery, itemArgs...).Scan(&insertedItemID); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
		if q := it.processingQuote; q != nil {
			if keptPurchases[it.itemID] {
				if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.order_items SET qty=$3,price_source_json=jsonb_set(price_source_json,'{purchase_processing}',$4::jsonb) WHERE id=$1 AND order_id=$2`, r.schema), insertedItemID, orderID, q.WholeUnits, q); err != nil {
					return salesapp.SaveOrderResult{}, err
				}
			} else if err := r.SavePurchaseProcessingTx(ctx, tx, orderID, insertedItemID, cmd.CustomerID, it.units, it.processing.Processed, len(items)+idx+1, it.productNameSnapshot, cmd.Actor, *q); err != nil {
				return salesapp.SaveOrderResult{}, err
			}
		}
		if err := r.saveOrderOperationNotesTx(ctx, tx, orderID, insertedItemID, cmd.Actor, productID, it.bomSpecID, it.bomVariantID, it.operationNotesSubmitted, it.operationNotes); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}

	for idx, it := range items {
		original, ok := originalItemWeights[it.itemID]
		productID := int64(0)
		if it.productID != nil {
			productID = *it.productID
		}
		spec, unit := "", ""
		if it.spec != nil {
			spec = *it.spec
		}
		if it.unit != nil {
			unit = *it.unit
		}
		if ok && original.matches(productID, it.bomSpecID, it.bomVariantID, spec, unit) {
			if err := restoreOrderItemWeightTx(ctx, tx, r.schema, orderID, idx+1, original); err != nil {
				return salesapp.SaveOrderResult{}, err
			}
		}
	}
	if err := orderweight.FreezeOrder(ctx, tx, r.schema, orderID); err != nil {
		return salesapp.SaveOrderResult{}, err
	}

	stockItems := make([]orderStockItem, 0, len(items))
	for _, it := range items {
		if it.processingQuote != nil {
			it.units = it.processingQuote.WholeUnits
		}
		if it.productID == nil || *it.productID <= 0 || it.units <= 0 {
			continue
		}
		needG := orderItemWeightG(it.productKind, it.salesUnit, it.unitBeanG, it.unitBagCount, it.specG, it.units)
		if it.bomSpecID > 0 {
			needG = 0
		}
		stockItems = append(stockItems, orderStockItem{
			ProductID:    *it.productID,
			BomSpecID:    it.bomSpecID,
			BomVariantID: it.bomVariantID,
			ProductName:  it.name,
			SpecG:        it.specG,
			Units:        it.units,
			NeedG:        needG,
		})
	}
	mode := strings.TrimSpace(cmd.DeliveryMode)
	if mode == "" {
		mode = "ship"
	}
	if mode != "ship" && mode != "customer_stock" {
		return salesapp.SaveOrderResult{}, fmt.Errorf("交付方式无效")
	}
	// Existing retained sales keep their actual receipt progress. Only entering
	// customer stock initializes pending receipt; old values are read before UPDATE.
	if _, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %s.orders SET delivery_mode=$2,delivery_warehouse_code=$3,delivery_status=CASE WHEN $2='customer_stock' THEN CASE WHEN delivery_mode='customer_stock' THEN delivery_status ELSE 'pending_receipt' END ELSE '' END,fulfillment_mode=$4 WHERE id=$1", r.schema), orderID, mode, strings.TrimSpace(cmd.DeliveryWarehouseCode), strings.TrimSpace(cmd.FulfillmentMode)); err != nil {
		return salesapp.SaveOrderResult{}, err
	}
	stockDecision := strings.TrimSpace(cmd.StockBatchDecision)
	if mode == "customer_stock" {
		stockDecision = "produce"
	}
	if preservePhysical {
		stockDecision = "" // No new reservation was made by the edit.
	}
	if !cmd.RequireConfirmation && !preservePhysical {
		if err := r.applyOrderStockDecisionTx(ctx, tx, orderID, stockItems, stockDecision, cmd.Actor); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}
	if !cmd.RequireConfirmation && mode == "ship" {
		if err := r.applySavedOrderShipmentTx(ctx, tx, orderID, existingShipStatusID, shipStatusID, cmd.Actor); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}
	if cmd.DraftEmployeeID > 0 {
		if _, err := deleteEmployeeOrderDraftTx(ctx, tx, r.schema, cmd.DraftEmployeeID, cmd.Actor, "order_submitted"); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}
	if cmd.PrepaymentAmount != nil {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.orders SET prepayment_amount=$2 WHERE id=$1`, r.schema), orderID, prepayment); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %s.orders SET settlement_reason=$2 WHERE id=$1", r.schema), orderID, settlementReason); err != nil {
		return salesapp.SaveOrderResult{}, err
	}
	if cmd.FinanceEditable && mode == "customer_stock" && storedFreight != nil {
		// Retained goods have no customer delivery charge. Retire the quote
		// into the audit log without touching previous shipments or their bills.
		fr := freightpg.NewRepository(r.pool, r.schema)
		if err = fr.Audit(ctx, tx, cmd.Actor, "order_freight", orderID, "switch_to_customer_stock", storedFreight, nil); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s.order_freight_snapshots WHERE order_id=$1`, r.schema), orderID); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	} else if freightSnapshot != nil {
		fr := freightpg.NewRepository(r.pool, r.schema)
		save := fr.SaveSnapshotTx
		if cmd.FinanceEditable {
			save = fr.SaveReviewSnapshotTx
		}
		if err := save(ctx, tx, orderID, *freightSnapshot, cmd.Actor); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}
	afterAuditSummary, err := loadOrderSaveAuditSummaryTx(ctx, tx, r.schema, orderID)
	if err != nil {
		return salesapp.SaveOrderResult{}, err
	}
	if cmd.FinanceEditable {
		if err := r.recordEditFollowupTx(ctx, tx, orderID, editState, cmd.Actor, beforeAuditSummary, afterAuditSummary); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}
	if err := r.logOrderSaveTx(ctx, tx, cmd.Actor, orderID, orderNo, editID > 0, beforeAuditSummary, afterAuditSummary, beanListPublicationID, beanListVersionNo); err != nil {
		return salesapp.SaveOrderResult{}, err
	}
	if cmd.RequireConfirmation {
		if err := r.stageOrderConfirmationTx(ctx, tx, orderID, confirmationBefore, cmd.Actor); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}
	if cmd.AmendmentID > 0 {
		if err := resolutionpg.AttachAmendmentTx(ctx, tx, r.schema, cmd.AmendmentID, orderID, cmd.Actor); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}
	if cmd.RequireConfirmation && cmd.CustomerRequestID != "" {
		if _, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %s.order_content_versions v SET request_id=$2,request_hash=$3,customer_id=$4 FROM %s.orders o WHERE v.order_id=o.id AND o.id=$1 AND v.revision=o.confirmation_revision", r.schema, r.schema), orderID, cmd.CustomerRequestID, cmd.CustomerRequestHash, cmd.CustomerID); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}
	if cmd.CustomerRequestID != "" {
		if _, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %s.orders SET customer_request_id=$2,customer_request_hash=$3 WHERE id=$1", r.schema), orderID, cmd.CustomerRequestID, cmd.CustomerRequestHash); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
		if editID == 0 {
			if _, err = tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.order_create_idempotency_keys(request_id,actor,customer_id,request_hash,order_id) VALUES($1,$2,$3,$4,$5)`, r.schema), cmd.CustomerRequestID, cmd.Actor, cmd.CustomerID, cmd.CustomerRequestHash, orderID); err != nil {
				return salesapp.SaveOrderResult{}, err
			}
		}
	}
	receiptWarning := ""
	if editID == 0 && !cmd.CustomerSubmission && !cmd.BackfillMode && !cmd.RequireConfirmation && cmd.AmendmentID == 0 && settlementReason != "free_sample" {
		actual, valid := initialOrderReceiptConsistent(paymentStatus, grandTotal, shippingAmt, prepayment, cmd.PaymentGoodsAmount, cmd.PaymentShippingAmount)
		if valid && strings.TrimSpace(paymentMethod) != "" && cmd.CustomerRequestID != "" {
			receivable := int64(math.Round(grandTotal * 100))
			if receivable <= 0 || actual > receivable {
				return salesapp.SaveOrderResult{}, fmt.Errorf("初始收款金额超过订单应收，请核对")
			}
			if err = recordInitialOrderReceipt(ctx, tx, r.schema, orderID, cmd.CustomerID, orderNo, paymentMethod, cmd.Actor, cmd.ReceiptDate, cmd.PaymentVoucherAssetID, actual, receivable); err != nil {
				return salesapp.SaveOrderResult{}, err
			}
		} else if cmd.ReceiptDate != "" && !valid && (prepayment > 0 || cmd.PaymentGoodsAmount > 0 || cmd.PaymentShippingAmount > 0) {
			return salesapp.SaveOrderResult{}, fmt.Errorf("初始收款金额或付款方式不明确，请核对")
		} else if prepayment > 0 || cmd.PaymentGoodsAmount > 0 || cmd.PaymentShippingAmount > 0 {
			receiptWarning = "本次录单未生成逐笔收款单或到账通知，请由财务核对；不要重复登记已计入的款项"
		}
	}
	if editID == 0 && cmd.CustomerRequestID != "" && receiptWarning != "" {
		if _, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.order_create_idempotency_keys SET receipt_warning=$2 WHERE request_id=$1`, r.schema), cmd.CustomerRequestID, receiptWarning); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}
	if editID == 0 && !cmd.RequireConfirmation {
		if err := recordOrderBusinessNotice(ctx, tx, r.schema, "order_accepted", fmt.Sprintf("order_accepted:%d", orderID), orderID, ""); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}
	if r.orderTx == nil {
		if err := tx.Commit(ctx); err != nil {
			return salesapp.SaveOrderResult{}, err
		}
	}

	confirmationStatus := "accepted"
	if cmd.RequireConfirmation {
		confirmationStatus = "pending"
	}
	return salesapp.SaveOrderResult{ConfirmationStatus: confirmationStatus, OrderID: orderID, OrderNo: orderNo, Edited: editID > 0, StockBatchUsed: !cmd.RequireConfirmation && stockDecision == "use_batch", ReceiptWarning: receiptWarning}, nil

}

func loadProductProductionConfigSummaryForOrderItemTx(ctx context.Context, tx pgx.Tx, schema string, productID int64) (string, error) {
	if productID <= 0 {
		return "{}", nil
	}
	var raw string
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		WITH config AS (
			SELECT ppc.product_id,
				       COALESCE(ppc.production_bom_id,0) AS production_bom_id,
				       COALESCE(ppc.production_bom_version_id,0) AS production_bom_version_id,
				       COALESCE(ppc.process_route_id,0) AS process_route_id,
				       COALESCE(ppc.industry_field_template_id,0) AS industry_field_template_id,
				       COALESCE(ppc.expected_loss_rate,0)::float8 AS expected_loss_rate
			FROM %[1]s.product_production_configs ppc
			WHERE ppc.product_id=$1
		),
		templates AS (
			SELECT selected.product_id,
			       jsonb_agg(selected.template_id ORDER BY selected.sort_order, selected.template_id) AS template_ids_json
			FROM %[1]s.product_production_config_industry_templates selected
			WHERE selected.product_id=$1
			GROUP BY selected.product_id
		),
		fields AS (
			SELECT ppcf.product_id,
			       jsonb_agg(jsonb_build_object(
			         'field_key', ppcf.field_key,
			         'label', ppcf.label,
			         'field_type', ppcf.field_type,
			         'unit', ppcf.unit,
			         'value_text', ppcf.value_text,
				         'value_number', ppcf.value_number,
				         'value_bool', ppcf.value_bool,
				         'template_field_key', COALESCE(ppcf.template_field_key,''),
				         'required', COALESCE(ppcf.required,false),
				         'options_json', COALESCE(ppcf.options_json, '[]'::jsonb),
				         'show_in_price_list', ppcf.show_in_price_list,
			         'sort_order', ppcf.sort_order
			       ) ORDER BY ppcf.sort_order, ppcf.id) AS fields_json
			FROM %[1]s.product_production_config_fields ppcf
			WHERE ppcf.product_id=$1
			GROUP BY ppcf.product_id
		)
		SELECT COALESCE(jsonb_build_object(
			'product_id', c.product_id,
			'production_bom_id', c.production_bom_id,
				'production_bom_version_id', c.production_bom_version_id,
				'process_route_id', c.process_route_id,
				'industry_field_template_id', c.industry_field_template_id,
				'industry_field_template_ids', COALESCE(t.template_ids_json, CASE WHEN c.industry_field_template_id > 0 THEN jsonb_build_array(c.industry_field_template_id) ELSE '[]'::jsonb END),
				'expected_loss_rate', c.expected_loss_rate,
			'fields', COALESCE(f.fields_json, '[]'::jsonb)
		), '{}'::jsonb)::text
		FROM config c
		LEFT JOIN templates t ON t.product_id=c.product_id
		LEFT JOIN fields f ON f.product_id=c.product_id
	`, schema), productID).Scan(&raw)
	if err == pgx.ErrNoRows {
		return "{}", nil
	}
	if err != nil {
		if strings.Contains(err.Error(), "product_production_configs") {
			return "{}", nil
		}
		return "", err
	}
	return raw, nil
}

func withProductProductionConfigPriceSourceJSON(existing string, configJSON string) string {
	var obj map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(existing)), &obj); err != nil || obj == nil {
		obj = map[string]any{}
	}
	var config map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(configJSON)), &config); err == nil && len(config) > 0 {
		obj["production_config"] = config
	}
	b, err := json.Marshal(obj)
	if err != nil {
		return existing
	}
	return string(b)
}

func (r Repository) resolveOrderBeanListPublicationTx(ctx context.Context, tx pgx.Tx, customerID, requestedID int64, listType string) (int64, string, error) {
	if !relationExistsTx(ctx, tx, fmt.Sprintf("%s.bean_list_publications", r.schema)) {
		return 0, "", nil
	}
	customerKey := fmt.Sprintf("%d", customerID)
	listType = strings.TrimSpace(listType)
	if listType == "" {
		listType = orderbeans.ListTypeCommercial
	}
	if requestedID > 0 {
		var version string
		err := tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT version_no
			FROM %s.bean_list_publications
			WHERE id=$1 AND status='published'
			  AND publication_purpose='factory_supply'
			  AND list_type=$2
			  AND ((owner_type='customer' AND owner_key=$3) OR owner_type='official')
		`, r.schema), requestedID, listType, customerKey).Scan(&version)
		if err != nil {
			return 0, "", fmt.Errorf("invalid bean list publication")
		}
		return requestedID, version, nil
	}

	var fixedID int64
	if relationExistsTx(ctx, tx, fmt.Sprintf("%s.customer_portal_profiles", r.schema)) {
		err := tx.QueryRow(ctx, fmt.Sprintf(`
				SELECT COALESCE(p.bean_list_publication_id,0)
				FROM %s.customer_portal_profiles p
				JOIN %s.bean_list_publications b ON b.id=p.bean_list_publication_id
				WHERE p.customer_id=$1 AND p.bean_list_mode='fixed'
				  AND b.owner_type='customer' AND b.owner_key=$2 AND b.status='published'
				  AND b.publication_purpose='factory_supply'
				  AND b.list_type=$3
			`, r.schema, r.schema), customerID, customerKey, listType).Scan(&fixedID)
		if err == nil && fixedID > 0 {
			requestedID = fixedID
		}
	}
	if requestedID <= 0 {
		ids, err := orderbeans.CurrentPublicationIDs(ctx, tx, r.schema, customerKey, listType)
		if err != nil || len(ids) == 0 {
			return 0, "", err
		}
		requestedID = ids[0]
	}
	var version string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT version_no FROM %s.bean_list_publications WHERE id=$1
		  AND status='published' AND publication_purpose='factory_supply' AND list_type=$2
		  AND (owner_type='official' OR (owner_type='customer' AND owner_key=$3))
	`, r.schema), requestedID, listType, customerKey).Scan(&version); err != nil {
		if err == pgx.ErrNoRows {
			return 0, "", nil
		}
		return 0, "", err
	}
	return requestedID, version, nil
}

type requiredOrderCustomerProfile struct {
	customerType string
	sourceID     int64
	orderTypeID  int64
}

func applyOrderCustomerProfileDefaults(cmd *salesapp.SaveOrderCommand, profile requiredOrderCustomerProfile) {
	if cmd == nil || (cmd.EditID > 0 && cmd.PreserveFulfillmentSnapshot) {
		return
	}
	cmd.SourceID = profile.sourceID
	cmd.OrderTypeID = profile.orderTypeID
}

func (r Repository) requiredOrderCustomerProfileTx(ctx context.Context, tx pgx.Tx, customerID int64) (requiredOrderCustomerProfile, error) {
	var profile requiredOrderCustomerProfile
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(customer_type,''), COALESCE(default_source_id,0), COALESCE(default_order_type_id,0)
		FROM %s.customers
		WHERE id=$1 AND active=true
	`, r.schema), customerID).Scan(&profile.customerType, &profile.sourceID, &profile.orderTypeID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return requiredOrderCustomerProfile{}, fmt.Errorf("customer required")
		}
		return requiredOrderCustomerProfile{}, err
	}
	missing := make([]string, 0, 3)
	switch strings.TrimSpace(profile.customerType) {
	case "retail", "ecommerce", "wholesale", "channel":
	default:
		missing = append(missing, "客户类型")
	}
	if profile.sourceID <= 0 {
		missing = append(missing, "来源")
	}
	if profile.orderTypeID <= 0 {
		missing = append(missing, "订单类型")
	}
	if len(missing) > 0 {
		return requiredOrderCustomerProfile{}, fmt.Errorf("客户资料缺少%s，请先在客户资料维护", strings.Join(missing, "、"))
	}
	return profile, nil
}

func relationExistsTx(ctx context.Context, tx pgx.Tx, relation string) bool {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, relation).Scan(&exists); err != nil {
		return false
	}
	return exists
}

type orderItemCustomerAliasSnapshot struct {
	AliasID             int64
	DisplayName         string
	CustomerItemCode    string
	BrandName           string
	ProductCode         string
	ProductName         string
	DisplayCategoryID   int64
	DisplayCategoryName string
}

type orderItemCustomerReferenceSnapshot struct {
	ReferenceID      int64
	DisplayName      string
	CustomerItemCode string
	ProductCode      string
	ProductName      string
}

func resolveOrderItemCustomerReferenceSnapshotTx(ctx context.Context, tx pgx.Tx, schema string, customerID, productID, requestedReferenceID int64) (orderItemCustomerReferenceSnapshot, error) {
	snap := orderItemCustomerReferenceSnapshot{ProductCode: fmt.Sprintf("SKU-%d", productID)}
	if productID <= 0 || customerID <= 0 || !relationExistsTx(ctx, tx, fmt.Sprintf("%s.product_customer_references", schema)) {
		if requestedReferenceID > 0 {
			return orderItemCustomerReferenceSnapshot{}, fmt.Errorf("客户商品引用与当前客户或商品不匹配，或已停用")
		}
		return snap, nil
	}
	var effectiveParentID int64
	_ = tx.QueryRow(ctx, fmt.Sprintf(`SELECT CASE WHEN COALESCE(parent_product_id,0)>0 THEN parent_product_id ELSE id END FROM %s.products WHERE id=$1`, schema), productID).Scan(&effectiveParentID)
	q := fmt.Sprintf(`
		SELECT ref.id,
		       COALESCE(NULLIF(ref.customer_display_name,''), parent.name, p.name, ''),
		       COALESCE(ref.customer_item_code,''),
		       COALESCE(NULLIF(p.sku_code,''),'SKU-' || p.id::text),
		       COALESCE(parent.name,p.name,'')
		FROM %s.product_customer_references ref
		JOIN %s.products p ON p.id=ref.product_id
		LEFT JOIN %s.products parent ON parent.id=CASE WHEN COALESCE(p.parent_product_id,0)>0 THEN p.parent_product_id ELSE p.id END
		WHERE ref.customer_id=$1 AND ref.active=true
		  AND (ref.product_id=$2 OR ref.product_id=$3)
	`, schema, schema, schema)
	args := []any{customerID, productID, effectiveParentID}
	if requestedReferenceID > 0 {
		q += " AND ref.id=$4"
		args = append(args, requestedReferenceID)
	}
	q += " ORDER BY CASE WHEN ref.product_id=$2 THEN 0 ELSE 1 END, ref.id LIMIT 1"
	err := tx.QueryRow(ctx, q, args...).Scan(&snap.ReferenceID, &snap.DisplayName, &snap.CustomerItemCode, &snap.ProductCode, &snap.ProductName)
	if errors.Is(err, pgx.ErrNoRows) {
		if requestedReferenceID > 0 {
			return orderItemCustomerReferenceSnapshot{}, fmt.Errorf("客户商品引用与当前客户或商品不匹配，或已停用")
		}
		return snap, nil
	}
	if err != nil {
		return orderItemCustomerReferenceSnapshot{}, err
	}
	return snap, nil
}

func resolveOrderItemCustomerAliasSnapshotTx(ctx context.Context, tx pgx.Tx, schema string, customerID, productID, requestedAliasID int64) (orderItemCustomerAliasSnapshot, error) {
	snap := orderItemCustomerAliasSnapshot{ProductCode: fmt.Sprintf("SKU-%d", productID)}
	if productID <= 0 {
		return orderItemCustomerAliasSnapshot{}, nil
	}
	effectiveParentID := productID
	_ = tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(NULLIF(p.sku_code,''),'SKU-' || p.id::text),
		       CASE WHEN COALESCE(p.parent_product_id,0)>0 THEN p.parent_product_id ELSE p.id END,
		       COALESCE(NULLIF(parent.name,''),p.name,'')
		FROM %[1]s.products p
		LEFT JOIN %[1]s.products parent ON parent.id=p.parent_product_id
		WHERE p.id=$1
	`, schema), productID).Scan(&snap.ProductCode, &effectiveParentID, &snap.ProductName)
	if !relationExistsTx(ctx, tx, fmt.Sprintf("%s.customer_product_aliases", schema)) {
		if requestedAliasID > 0 {
			return orderItemCustomerAliasSnapshot{}, fmt.Errorf("客户商品别名与当前客户或父商品不匹配，或已停用")
		}
		return snap, nil
	}

	q := fmt.Sprintf(`
		SELECT a.id,
		       COALESCE(NULLIF(a.display_name,''), effective_parent.name, alias_product.name, ''),
		       COALESCE(a.customer_item_code,''),
		       COALESCE(a.brand_name,''),
		       COALESCE(effective_parent.name, alias_product.name, ''),
		       COALESCE(a.display_category_id,0),
		       ''
		FROM %[1]s.customer_product_aliases a
		JOIN %[1]s.products alias_product ON alias_product.id=a.product_id
		LEFT JOIN %[1]s.products effective_parent ON effective_parent.id=CASE WHEN COALESCE(alias_product.parent_product_id,0)>0 THEN alias_product.parent_product_id ELSE alias_product.id END
		WHERE a.customer_id=$1
		  AND CASE WHEN COALESCE(alias_product.parent_product_id,0)>0 THEN alias_product.parent_product_id ELSE alias_product.id END=$2
		  AND a.active=true
	`, schema)
	args := []any{customerID, effectiveParentID}
	if requestedAliasID > 0 {
		q += " AND a.id=$3"
		args = append(args, requestedAliasID)
	}
	q += " ORDER BY a.include_in_price_list DESC, a.sort_order, a.id LIMIT 1"
	err := tx.QueryRow(ctx, q, args...).Scan(
		&snap.AliasID,
		&snap.DisplayName,
		&snap.CustomerItemCode,
		&snap.BrandName,
		&snap.ProductName,
		&snap.DisplayCategoryID,
		&snap.DisplayCategoryName,
	)
	if err == pgx.ErrNoRows {
		if requestedAliasID > 0 {
			return orderItemCustomerAliasSnapshot{}, fmt.Errorf("客户商品别名与当前客户或父商品不匹配，或已停用")
		}
		return snap, nil
	}
	if err != nil {
		return orderItemCustomerAliasSnapshot{}, err
	}
	return snap, nil
}

func (r Repository) UpdateHeader(ctx context.Context, id int64, cmd salesapp.UpdateHeaderCommand) error {
	if err := updateOrderHeader(ctx, r.pool, r.schema, id, cmd); err != nil {
		return err
	}
	r.logOrderHeaderUpdate(ctx, cmd.Actor, id)
	return nil
}

func (r Repository) InlineUpdate(ctx context.Context, id int64, actor string, cmd salesapp.InlineUpdateCommand) error {
	req := inlineUpdateRequest{
		OrderTypeID:     cmd.OrderTypeID,
		PayStatusID:     cmd.PayStatusID,
		PaymentMethod:   cmd.PaymentMethod,
		ShipStatusID:    cmd.ShipStatusID,
		ProcessStatusID: cmd.ProcessStatusID,
		Notes:           cmd.Notes,
	}
	return inlineUpdateOrder(ctx, r.pool, r.schema, id, actor, &req)
}

func productKindForOrderItem(ctx context.Context, tx pgx.Tx, schema string, productID int64) string {
	if productID <= 0 {
		return "roasted"
	}
	var kind string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(NULLIF(product_kind,''),'roasted')
		FROM %s.products
		WHERE id=$1
	`, schema), productID).Scan(&kind); err != nil {
		return "roasted"
	}
	kind = strings.TrimSpace(kind)
	if kind == "" {
		return "roasted"
	}
	return kind
}

func (r Repository) Void(ctx context.Context, id int64, actor, reason string) error {
	_, err := r.VoidMany(ctx, []int64{id}, actor, reason)
	return err
}

func (r Repository) VoidMany(ctx context.Context, ids []int64, actor, reason string) (int, error) {
	return 0, fmt.Errorf("请刷新页面，从“订单处理”选择原因、关联处置和账期，预览后提交；旧失效入口不能跳过确认")
}

func loadOrderSaveAuditSummaryTx(ctx context.Context, tx pgx.Tx, schema string, orderID int64) (string, error) {
	var summary string
	query := fmt.Sprintf(`
		SELECT jsonb_build_object(
			'customer_id', COALESCE(o.customer_id,0),
			'order_date', COALESCE(to_char(o.order_date,'YYYY-MM-DD'),''),
			'notes', COALESCE(o.notes,''),
			'receiver_name', COALESCE(o.receiver_name,''),
			'receiver_phone', COALESCE(o.receiver_phone,''),
			'receiver_address', COALESCE(o.receiver_address,''),
			'receiver_company', COALESCE(o.receiver_company,''),
			'prepayment_amount', COALESCE((to_jsonb(o)->>'prepayment_amount')::numeric,0),
			'pay_status_id', to_jsonb(o)->'pay_status_id',
   'grand_total',COALESCE((to_jsonb(o)->>'grand_total')::numeric,0),
   'payment_goods_amount',to_jsonb(o)->'payment_goods_amount',
   'payment_shipping_amount',to_jsonb(o)->'payment_shipping_amount',
   'payment_method',to_jsonb(o)->'payment_method',
   'payment_voucher_asset_id',to_jsonb(o)->'payment_voucher_asset_id',
            'settlement_reason', to_jsonb(o)->'settlement_reason',
            'portal_service_code', to_jsonb(o)->'portal_service_code',
            'order_type_id', to_jsonb(o)->'order_type_id',
            'ship_method', to_jsonb(o)->'ship_method',
            'delivery_mode', to_jsonb(o)->'delivery_mode',
            'delivery_warehouse_code', to_jsonb(o)->'delivery_warehouse_code',
            'ship_status_id', to_jsonb(o)->'ship_status_id',
            'ship_tracking_no', to_jsonb(o)->'ship_tracking_no',
			'other_fee',COALESCE((to_jsonb(o)->>'other_fee')::numeric,0), 'other_fee_note',COALESCE(to_jsonb(o)->>'other_fee_note',''),
            'shipping_amount', COALESCE(o.shipping_amount,0),
			'order_discount_amount', GREATEST(
				COALESCE(o.discount_amount,0) - COALESCE((
					SELECT SUM(discount_item.discount_amount)
					FROM %[1]s.order_items discount_item
					WHERE discount_item.order_id=o.id
				),0),
				0
			),
			'item_count', (SELECT COUNT(*) FROM %[1]s.order_items count_item WHERE count_item.order_id=o.id AND count_item.line_no>=0),
			'order_items', COALESCE((
				SELECT jsonb_agg(jsonb_build_object(
					'line_no', COALESCE(oi.line_no,0),
					'product_id', COALESCE(oi.product_id,0),
					'product_kind', COALESCE(oi.product_kind,''),
					'name', COALESCE(oi.item_name,''),
					'note', COALESCE(oi.item_note,''),
					'qty', COALESCE(oi.qty,0),
					'unit', COALESCE(oi.unit,''),
					'spec', COALESCE(oi.spec,''),
					'sales_unit', COALESCE(oi.sales_unit,''),
					'unit_price', COALESCE(oi.unit_price,0),
					'line_total', COALESCE(oi.line_total,0),
					'discount_type', COALESCE(oi.discount_type,''),
					'discount_value', COALESCE(oi.discount_value,0),
					'discount_amount', COALESCE(oi.discount_amount,0),
					'bean_list_publication_id', COALESCE(oi.bean_list_publication_id,0),
					'bean_list_version_no', COALESCE(oi.bean_list_version_no,''),
                    'bom_spec_id', to_jsonb(oi)->'bom_spec_id',
                    'bom_variant_id', to_jsonb(oi)->'bom_variant_id',
                    'material_unit_weight_g',to_jsonb(oi)->'material_unit_weight_g',
                    'material_item_weight_g',to_jsonb(oi)->'material_item_weight_g',
                    'logistics_unit_weight_g',to_jsonb(oi)->'logistics_unit_weight_g',
                    'logistics_item_weight_g',to_jsonb(oi)->'logistics_item_weight_g',
                    'weight_snapshot',to_jsonb(oi)->'weight_snapshot_json',
                    'spec_conversion', to_jsonb(oi)->'price_source_json'->'spec_conversion'
				) ORDER BY oi.line_no, oi.id)
				FROM %[1]s.order_items oi
				WHERE oi.order_id=o.id AND oi.line_no>=0
			), '[]'::jsonb)
		)::text
		FROM %[1]s.orders o
		WHERE o.id=$1
	`, schema)
	if err := tx.QueryRow(ctx, query, orderID).Scan(&summary); err != nil {
		return "", err
	}
	return summary, nil
}

func (r Repository) logOrderSaveTx(ctx context.Context, tx pgx.Tx, actor string, orderID int64, orderNo string, edited bool, beforeSummary, afterSummary string, beanListPublicationID int64, beanListVersionNo string) error {
	action := "create"
	field := "created"
	newValue := strings.TrimSpace(afterSummary)
	var oldValue *string
	if edited {
		action = "update"
		field = "order"
		if before := strings.TrimSpace(beforeSummary); before != "" {
			oldValue = postgresinfra.StrPtr(before)
		}
	}
	if newValue == "" {
		newValue = orderNo
	}
	actor = strings.TrimSpace(actor)
	if actor == "" {
		actor = "unknown"
	}
	if _, err := tx.Exec(ctx,
		fmt.Sprintf(`INSERT INTO %s.order_audit_logs(order_id, actor, field, old_value, new_value) VALUES ($1,$2,$3,$4,$5)`, r.schema),
		orderID, actor, field, oldValue, postgresinfra.StrPtr(newValue),
	); err != nil {
		return err
	}
	meta := postgresinfra.AuditMeta{"order_id": orderID, "order_no": orderNo}
	if beanListPublicationID > 0 {
		meta["bean_list_publication_id"] = beanListPublicationID
		meta["bean_list_version_no"] = beanListVersionNo
	}
	return postgresinfra.AuditInsertTx(ctx, tx, r.schema, actor, "order", &orderID, action, postgresinfra.StrPtr(field), oldValue, postgresinfra.StrPtr(newValue), meta)
}

func (r Repository) logOrderHeaderUpdate(ctx context.Context, actor string, orderID int64) {
	r.insertOrderAudit(ctx, actor, orderID, "header", nil, postgresinfra.StrPtr("updated"))
	postgresinfra.AuditInsert(ctx, r.pool, r.schema, actor, "order", &orderID, "update", postgresinfra.StrPtr("header"), nil, postgresinfra.StrPtr("updated"), postgresinfra.AuditMeta{"order_id": orderID})
}

func (r Repository) insertOrderAudit(ctx context.Context, actor string, orderID int64, field string, oldValue, newValue *string) {
	actor = strings.TrimSpace(actor)
	if actor == "" {
		actor = "unknown"
	}
	_, _ = r.pool.Exec(ctx,
		fmt.Sprintf(`INSERT INTO %s.order_audit_logs(order_id, actor, field, old_value, new_value) VALUES ($1,$2,$3,$4,$5)`, r.schema),
		orderID,
		actor,
		field,
		oldValue,
		newValue,
	)
}

func (r Repository) ListOutsourceTemplates(ctx context.Context) ([]salesapp.OutsourceTemplate, error) {
	q := fmt.Sprintf(`SELECT id,name,is_default,COALESCE(roast_unit_price,0),COALESCE(bean_pack_unit_price,0),COALESCE(drip_pack_unit_price,0),COALESCE(sc_unit_price,0)
		FROM %s.outsource_templates WHERE active=true ORDER BY is_default DESC, id DESC`, r.schema)
	rows, err := r.pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]salesapp.OutsourceTemplate, 0)
	for rows.Next() {
		var row salesapp.OutsourceTemplate
		if err := rows.Scan(&row.ID, &row.Name, &row.IsDefault, &row.RoastUnitPrice, &row.BeanPackUnitPrice, &row.DripPackUnitPrice, &row.SCUnitPrice); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for i := range out {
		err := r.pool.QueryRow(ctx, fmt.Sprintf(`
			SELECT id,version_no,status
			FROM %s.outsource_template_versions
			WHERE template_id=$1 AND status='published'
			ORDER BY version_no DESC,id DESC
			LIMIT 1
		`, r.schema), out[i].ID).Scan(&out[i].CurrentVersionID, &out[i].CurrentVersionNo, &out[i].CurrentVersionStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		ruleRows, err := r.pool.Query(ctx, fmt.Sprintf(`
			SELECT id,version_id,fee_type,name,basis,COALESCE(unit_price,0)::float8,sort_order,pricing_json
			FROM %s.outsource_template_rules
			WHERE version_id=$1
			ORDER BY sort_order,id
		`, r.schema), out[i].CurrentVersionID)
		if err != nil {
			return nil, err
		}
		for ruleRows.Next() {
			var rule salesapp.OutsourceTemplateRule
			if err := ruleRows.Scan(&rule.ID, &rule.VersionID, &rule.FeeType, &rule.Name, &rule.Basis, &rule.UnitPrice, &rule.SortOrder, &rule.ProcessingRulePricing); err != nil {
				ruleRows.Close()
				return nil, err
			}
			out[i].Rules = append(out[i].Rules, rule)
		}
		if err := ruleRows.Err(); err != nil {
			ruleRows.Close()
			return nil, err
		}
		ruleRows.Close()
	}
	return out, nil
}

func (r Repository) SaveOutsourceTemplate(ctx context.Context, cmd salesapp.SaveOutsourceTemplateCommand) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if cmd.IsDefault {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.outsource_templates SET is_default=false WHERE is_default=true`, r.schema)); err != nil {
			return err
		}
	}
	var templateID int64
	err = tx.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s.outsource_templates(name,is_default,roast_unit_price,bean_pack_unit_price,drip_pack_unit_price,sc_unit_price,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,now())
		ON CONFLICT (name) DO UPDATE SET
			is_default=excluded.is_default,
			roast_unit_price=excluded.roast_unit_price,
			bean_pack_unit_price=excluded.bean_pack_unit_price,
			drip_pack_unit_price=excluded.drip_pack_unit_price,
			sc_unit_price=excluded.sc_unit_price,
			updated_at=now()
		RETURNING id`, r.schema),
		cmd.Name, cmd.IsDefault, cmd.RoastUnitPrice, cmd.BeanPackUnitPrice, cmd.DripPackUnitPrice, cmd.SCUnitPrice).Scan(&templateID)
	if err != nil {
		return err
	}
	var versionNo int
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(MAX(version_no),0)+1
		FROM %s.outsource_template_versions
		WHERE template_id=$1
	`, r.schema), templateID).Scan(&versionNo); err != nil {
		return err
	}
	var versionID int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.outsource_template_versions(
			template_id,version_no,status,roast_unit_price,bean_pack_unit_price,drip_pack_unit_price,sc_unit_price,created_by,published_at,created_at
		) VALUES($1,$2,'published',$3,$4,$5,$6,$7,now(),now())
		RETURNING id
	`, r.schema), templateID, versionNo, cmd.RoastUnitPrice, cmd.BeanPackUnitPrice, cmd.DripPackUnitPrice, cmd.SCUnitPrice, cmd.Actor).Scan(&versionID); err != nil {
		return err
	}
	rules := cmd.Rules
	if len(rules) == 0 {
		rules = legacyOutsourceTemplateRules(cmd)
	}
	for _, rule := range rules {
		if err := r.bindDynamicRuleTx(ctx, tx, &rule); err != nil {
			return err
		}
		if rule.Basis == salesapp.BillingBasisFactoryMaterialConsumed {
			if err := r.bindNegotiatedMaterialRuleTx(ctx, tx, &rule); err != nil {
				return err
			}
		}
		if rule.OperationID > 0 {
			if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT name FROM %s.manufacturing_operations WHERE id=$1 AND status='active' FOR SHARE`, r.schema), rule.OperationID).Scan(&rule.OperationName); err != nil {
				return fmt.Errorf("计费工序无效: %w", err)
			}
		} else {
			rule.OperationName = ""
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s.outsource_template_rules(version_id,fee_type,name,basis,unit_price,sort_order,pricing_json)
			VALUES($1,$2,$3,$4,$5,$6,$7)
		`, r.schema), versionID, rule.FeeType, rule.Name, rule.Basis, rule.UnitPrice, rule.SortOrder, rule.ProcessingRulePricing); err != nil {
			return err
		}
	}
	if err := postgresinfra.AuditInsertTx(ctx, tx, r.schema, cmd.Actor, "outsource_template_version", &versionID, "publish", postgresinfra.StrPtr("version_no"), nil, postgresinfra.StrPtr(fmt.Sprintf("%d", versionNo)), postgresinfra.AuditMeta{"template_id": templateID, "template_name": cmd.Name, "rule_count": len(rules)}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func legacyOutsourceTemplateRules(cmd salesapp.SaveOutsourceTemplateCommand) []salesapp.OutsourceTemplateRuleInput {
	candidates := []salesapp.OutsourceTemplateRuleInput{
		{FeeType: "processing", Name: "烘焙费", Basis: salesapp.BillingBasisActualInputKG, UnitPrice: cmd.RoastUnitPrice, SortOrder: 10},
		{FeeType: "packaging", Name: "咖啡豆包装费", Basis: salesapp.BillingBasisActualUnits, UnitPrice: cmd.BeanPackUnitPrice, SortOrder: 20},
		{FeeType: "packaging", Name: "挂耳包装费", Basis: salesapp.BillingBasisActualUnits, UnitPrice: cmd.DripPackUnitPrice, SortOrder: 30},
		{FeeType: "processing", Name: "SC挂靠费", Basis: salesapp.BillingBasisActualUnits, UnitPrice: cmd.SCUnitPrice, SortOrder: 40},
	}
	out := make([]salesapp.OutsourceTemplateRuleInput, 0, len(candidates))
	for _, rule := range candidates {
		if rule.UnitPrice > 0 {
			out = append(out, rule)
		}
	}
	return out
}

type inlineUpdateRequest struct {
	OrderTypeID     string
	PayStatusID     string
	PaymentMethod   string
	ShipStatusID    string
	ProcessStatusID string
	Notes           string
}

func inlineUpdateOrder(ctx context.Context, pool *pgxpool.Pool, schema string, orderID int64, actor string, req *inlineUpdateRequest) error {
	actor = strings.TrimSpace(actor)
	if actor == "" {
		actor = "unknown"
	}

	var curOrderType *int64
	var curPay *int64
	var curPaymentMethod *string
	var curShip *int64
	var curProc *int64
	var curNotes *string
	q := fmt.Sprintf("SELECT order_type_id, pay_status_id, payment_method, ship_status_id, process_status_id, notes FROM %s.orders WHERE id=$1", schema)
	if err := pool.QueryRow(ctx, q, orderID).Scan(&curOrderType, &curPay, &curPaymentMethod, &curShip, &curProc, &curNotes); err != nil {
		return err
	}

	parseID := func(s string) (*int64, error) {
		s = strings.TrimSpace(s)
		if s == "" {
			return nil, nil
		}
		id, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, err
		}
		if id <= 0 {
			return nil, nil
		}
		return &id, nil
	}

	nextOrderType, err := parseID(req.OrderTypeID)
	if err != nil {
		return fmt.Errorf("invalid order_type_id")
	}
	nextPay, err := parseID(req.PayStatusID)
	if err != nil {
		return fmt.Errorf("invalid pay_status_id")
	}
	nextShip, err := parseID(req.ShipStatusID)
	if err != nil {
		return fmt.Errorf("invalid ship_status_id")
	}
	nextProc, err := parseID(req.ProcessStatusID)
	if err != nil {
		return fmt.Errorf("invalid process_status_id")
	}
	paymentMethodRaw := strings.TrimSpace(req.PaymentMethod)
	if paymentMethodRaw == "" && eqIntPtr(curPay, nextPay) && curPaymentMethod != nil {
		paymentMethodRaw = strings.TrimSpace(*curPaymentMethod)
	}
	nextNotes := strings.TrimSpace(req.Notes)
	nextNotesPtr := &nextNotes

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := NewRepository(pool, schema).checkReviewStatus(ctx, tx, orderID); err != nil {
		return err
	}
	if err := requireOrdinaryOrderEditTx(ctx, tx, schema, orderID); err != nil {
		return err
	}

	payStatusID := int64(0)
	if nextPay != nil {
		payStatusID = *nextPay
	}
	paymentMethod, err := normalizeOrderPaymentMethodForStatusTx(ctx, tx, schema, payStatusID, paymentMethodRaw)
	if err != nil {
		return err
	}
	if err := validateStoredPrepaymentTx(ctx, tx, schema, orderID, payStatusID, nil); err != nil {
		return err
	}
	var nextPaymentMethod *string
	if paymentMethod != "" {
		nextPaymentMethod = &paymentMethod
	}

	changed := false
	if !eqIntPtr(curOrderType, nextOrderType) || !eqIntPtr(curPay, nextPay) || !eqStrPtr(curPaymentMethod, nextPaymentMethod) || !eqIntPtr(curShip, nextShip) || !eqIntPtr(curProc, nextProc) || !eqStrPtr(curNotes, nextNotesPtr) {
		upd := fmt.Sprintf(`UPDATE %s.orders SET order_type_id=$2, pay_status_id=$3, payment_method=$4, ship_status_id=$5, process_status_id=$6, notes=$7 WHERE id=$1`, schema)
		if _, err := tx.Exec(ctx, upd, orderID, nextOrderType, nextPay, paymentMethod, nextShip, nextProc, nextNotes); err != nil {
			return err
		}
		changed = true
	}

	ins := fmt.Sprintf(`INSERT INTO %s.order_audit_logs(order_id, actor, field, old_value, new_value) VALUES ($1,$2,$3,$4,$5)`, schema)
	logDiff := func(changed bool, field string, oldS, newS *string) error {
		if !changed {
			return nil
		}
		if _, err := tx.Exec(ctx, ins, orderID, actor, field, oldS, newS); err != nil {
			return err
		}
		return postgresinfra.AuditInsertTx(ctx, tx, schema, actor, "order", &orderID, "update", postgresinfra.StrPtr(field), oldS, newS, postgresinfra.AuditMeta{"order_id": orderID})
	}
	if err := logDiff(!eqIntPtr(curOrderType, nextOrderType), "order_type_id", intPtrToStr(curOrderType), intPtrToStr(nextOrderType)); err != nil {
		return err
	}
	if err := logDiff(!eqIntPtr(curPay, nextPay), "pay_status_id", intPtrToStr(curPay), intPtrToStr(nextPay)); err != nil {
		return err
	}
	if err := logDiff(!eqStrPtr(curPaymentMethod, nextPaymentMethod), "payment_method", strPtr(curPaymentMethod), strPtr(nextPaymentMethod)); err != nil {
		return err
	}
	if err := logDiff(!eqIntPtr(curShip, nextShip), "ship_status_id", intPtrToStr(curShip), intPtrToStr(nextShip)); err != nil {
		return err
	}
	if err := logDiff(!eqIntPtr(curProc, nextProc), "process_status_id", intPtrToStr(curProc), intPtrToStr(nextProc)); err != nil {
		return err
	}
	if err := logDiff(!eqStrPtr(curNotes, nextNotesPtr), "notes", strPtr(curNotes), strPtr(nextNotesPtr)); err != nil {
		return err
	}
	if !changed {
		return nil
	}
	if err := invalidatePrepaymentDocumentsTx(ctx, tx, schema, orderID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func updateOrderHeader(ctx context.Context, pool *pgxpool.Pool, schema string, id int64, req salesapp.UpdateHeaderCommand) error {
	orderDate := strings.TrimSpace(req.OrderDate)
	if orderDate == "" {
		return fmt.Errorf("order_date required")
	}
	if _, err := time.Parse("2006-01-02", orderDate); err != nil {
		return fmt.Errorf("invalid order_date")
	}
	documentDate := strings.TrimSpace(req.DocumentDate)
	if documentDate == "" {
		documentDate = orderDate
	}
	if _, err := time.Parse("2006-01-02", documentDate); err != nil {
		return fmt.Errorf("invalid document_date")
	}
	if req.CustomerID <= 0 {
		return fmt.Errorf("customer required")
	}

	ship, err := parseFee(req.ShippingAmount)
	if err != nil {
		return fmt.Errorf("invalid shipping_amount")
	}
	disc, err := parseFee(req.DiscountAmount)
	if err != nil {
		return fmt.Errorf("invalid discount_amount")
	}
	paymentGoodsAmount, err := parseFee(req.PaymentGoodsAmount)
	if err != nil {
		return fmt.Errorf("invalid payment_goods_amount")
	}
	paymentShippingAmount, err := parseFee(req.PaymentShippingAmount)
	if err != nil {
		return fmt.Errorf("invalid payment_shipping_amount")
	}
	round := strings.TrimSpace(req.RoundToInt) != ""

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := requireOrdinaryOrderEditTx(ctx, tx, schema, id); err != nil {
		return err
	}

	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT id, COALESCE(spec,''), COALESCE(qty,0), COALESCE(unit_price,0)
		FROM %s.order_items
		WHERE order_id=$1
		ORDER BY line_no, id
	`, schema), id)
	if err != nil {
		return err
	}
	defer rows.Close()

	type rowItem struct {
		id        int64
		specG     int64
		qty       float64
		unitPrice float64
	}
	old := make([]rowItem, 0)
	for rows.Next() {
		var rid int64
		var spec string
		var qty, up float64
		if err := rows.Scan(&rid, &spec, &qty, &up); err != nil {
			return err
		}
		old = append(old, rowItem{id: rid, specG: parseSpecG(spec), qty: qty, unitPrice: up})
	}
	if err := rows.Err(); err != nil {
		return err
	}

	qtyMap := map[int64]float64{}
	upMap := map[int64]float64{}
	for i := 0; i < len(req.ItemID); i++ {
		rid, err := strconv.ParseInt(strings.TrimSpace(req.ItemID[i]), 10, 64)
		if err != nil || rid <= 0 {
			continue
		}
		q, _ := strconv.ParseFloat(strings.TrimSpace(getStr(req.Qty, i)), 64)
		if q < 0 {
			q = 0
		}
		u, _ := strconv.ParseFloat(strings.TrimSpace(getStr(req.UnitPrice, i)), 64)
		if u < 0 {
			u = 0
		}
		qtyMap[rid] = q
		upMap[rid] = u
	}

	if err := orderweight.MarkHistoricalUnknown(ctx, tx, schema, id); err != nil {
		return err
	}
	totalAmt := 0.0
	for _, it := range old {
		q := it.qty
		if v, ok := qtyMap[it.id]; ok {
			q = v
		}
		u := it.unitPrice
		if v, ok := upMap[it.id]; ok {
			u = v
		}
		if q <= 0 {
			q = 0
		}
		if u < 0 {
			u = 0
		}
		qtyLb := (float64(it.specG) * q) / 454.0
		line := qtyLb * u
		totalAmt += line
		if _, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %s.order_items SET qty=$2,unit_price=$3,line_total=$4,price_overridden=true WHERE id=$1", schema), it.id, q, u, line); err != nil {
			return err
		}
	}

	if err := orderweight.FreezeOrder(ctx, tx, schema, id); err != nil {
		return err
	}

	outsourceTotal, outsourceFees, err := calcOutsourceTotal(req)
	if err != nil {
		return err
	}
	var storedOtherFee float64
	if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT other_fee FROM %s.orders WHERE id=$1 FOR UPDATE", schema), id).Scan(&storedOtherFee); err != nil {
		return err
	}
	grand0 := totalAmt + ship - disc + outsourceTotal + storedOtherFee
	grandTotal, roundingAmt := applyRoundToInt(grand0, round)
	paymentMethod, err := normalizeOrderPaymentMethodForStatusTx(ctx, tx, schema, req.PayStatusID, req.PaymentMethod)
	if err != nil {
		return err
	}
	if salesdomain.IsNonCourierShipMethod(req.ShipMethod) {
		req.LogisticsCompanyID, req.LogisticsProductID = 0, 0
		req.ShipTrackingNo = ""
	}
	if err := validateOrderFulfillmentRequirementsTx(ctx, tx, schema, req.PayStatusID, req.ShipStatusID, req.LogisticsCompanyID, req.LogisticsProductID, paymentGoodsAmount, paymentShippingAmount, req.PaymentVoucherAssetID, req.ShipMethod); err != nil {
		return err
	}
	if err := validateStoredPrepaymentTx(ctx, tx, schema, id, req.PayStatusID, &grandTotal); err != nil {
		return err
	}
	shipTrackingNo := salesapp.TrackingNumbersSummary(salesapp.NormalizeTrackingNumbers(req.ShipTrackingNo))
	q := fmt.Sprintf(`
		UPDATE %s.orders
		SET document_date=$2,
			order_date=$3,
			customer_id=$4,
			source_id=$5,
			order_type_id=$6,
			pay_status_id=$7,
			payment_method=$8,
			ship_status_id=$9,
			notes=$10,
			total_amount=$11,
			shipping_amount=$12,
			discount_amount=$13,
			round_to_int=$14,
			rounding_amount=$15,
			grand_total=$16,
			express_fee=$17,
			outsource_material_fee=$18,
			outsource_roast_fee=$19,
			outsource_packaging_fee=$20,
			outsource_manual_fee=$21,
			outsource_tax_fee=$22,
			outsource_other_fee=$23,
			outsource_total_fee=$24,
			ship_method=$25,
			ship_tracking_no=$26,
			logistics_company_id=$27,
			logistics_product_id=$28,
			payment_goods_amount=$29,
			payment_shipping_amount=$30,
			payment_voucher_asset_id=$31
		WHERE id=$1
	`, schema)
	if _, err := tx.Exec(ctx, q,
		id,
		documentDate,
		orderDate,
		req.CustomerID,
		nullInt(req.SourceID),
		nullInt(req.OrderTypeID),
		nullInt(req.PayStatusID),
		paymentMethod,
		nullInt(req.ShipStatusID),
		notNullText(req.Notes),
		totalAmt,
		ship,
		disc,
		round,
		roundingAmt,
		grandTotal,
		notNullText(req.ExpressFee),
		outsourceFees[0],
		outsourceFees[1],
		outsourceFees[2],
		outsourceFees[3],
		outsourceFees[4],
		outsourceFees[5],
		outsourceTotal,
		notNullText(req.ShipMethod),
		notNullText(shipTrackingNo),
		req.LogisticsCompanyID,
		req.LogisticsProductID,
		paymentGoodsAmount,
		paymentShippingAmount,
		req.PaymentVoucherAssetID,
	); err != nil {
		return err
	}
	if _, err := replaceOrderTrackingNumbersTx(ctx, tx, schema, id, shipTrackingNo, "order_header", req.Actor); err != nil {
		return err
	}
	if err := invalidatePrepaymentDocumentsTx(ctx, tx, schema, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func nextOrderNo(ctx context.Context, tx pgx.Tx, schema string, od time.Time) (string, error) {
	ymd := od.Format("20060102")
	prefix := "SO-" + ymd + "-"
	var maxNo int
	q := fmt.Sprintf(`
		SELECT COALESCE(MAX(CAST(right(order_no,4) AS INT)), 0)
		FROM %s.orders
		WHERE order_no LIKE $1
	`, schema)
	if err := tx.QueryRow(ctx, q, prefix+"%").Scan(&maxNo); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%04d", prefix, maxNo+1), nil
}

func nextOrderNoWithAdvisoryLock(ctx context.Context, tx pgx.Tx, schema string, od time.Time) (string, error) {
	lockKey := fmt.Sprintf("%s:orders:order_no:%s", schema, od.Format("20060102"))
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1)::bigint)`, lockKey); err != nil {
		return "", err
	}
	return nextOrderNo(ctx, tx, schema, od)
}

func calcOutsourceTotal(req salesapp.UpdateHeaderCommand) (float64, [6]float64, error) {
	material, err := parseFee(req.OutsourceMaterialFee)
	if err != nil {
		return 0, [6]float64{}, fmt.Errorf("invalid outsource_material_fee")
	}
	roast, err := parseFee(req.OutsourceRoastFee)
	if err != nil {
		return 0, [6]float64{}, fmt.Errorf("invalid outsource_roast_fee")
	}
	packaging, err := parseFee(req.OutsourcePackagingFee)
	if err != nil {
		return 0, [6]float64{}, fmt.Errorf("invalid outsource_packaging_fee")
	}
	manual, err := parseFee(req.OutsourceManualFee)
	if err != nil {
		return 0, [6]float64{}, fmt.Errorf("invalid outsource_manual_fee")
	}
	tax, err := parseFee(req.OutsourceTaxFee)
	if err != nil {
		return 0, [6]float64{}, fmt.Errorf("invalid outsource_tax_fee")
	}
	other, err := parseFee(req.OutsourceOtherFee)
	if err != nil {
		return 0, [6]float64{}, fmt.Errorf("invalid outsource_other_fee")
	}
	fees := [6]float64{material, roast, packaging, manual, tax, other}
	return material + roast + packaging + manual + tax + other, fees, nil
}

func parseFee(v string) (float64, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0, err
	}
	return f, nil
}

func applyRoundToInt(total float64, enabled bool) (grand float64, rounding float64) {
	return salesdomain.ApplyRoundToInt(total, enabled)
}

func isRetailOrderTypeName(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	return strings.Contains(name, "零售") || strings.Contains(name, "retail")
}

func parseSpecG(spec string) int64 {
	s := strings.TrimSpace(strings.ToLower(spec))
	s = strings.TrimSuffix(s, "g")
	n, _ := strconv.ParseInt(s, 10, 64)
	if n > 0 {
		return n
	}
	return 0
}

func getStr(s []string, i int) string {
	if i < 0 || i >= len(s) {
		return ""
	}
	return s[i]
}

func notNullText(v string) string {
	return strings.TrimSpace(v)
}

func notNullTextPtr(v *string) string {
	if v == nil {
		return ""
	}
	return notNullText(*v)
}

func nullInt(v int64) any {
	if v <= 0 {
		return nil
	}
	return v
}

func eqIntPtr(a, b *int64) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func eqStrPtr(a, b *string) bool {
	av := ""
	if a != nil {
		av = *a
	}
	bv := ""
	if b != nil {
		bv = *b
	}
	return av == bv
}

func intPtrToStr(p *int64) *string {
	if p == nil {
		return nil
	}
	s := fmt.Sprintf("%d", *p)
	return &s
}

func strPtr(p *string) *string {
	if p == nil {
		return nil
	}
	s := *p
	return &s
}
