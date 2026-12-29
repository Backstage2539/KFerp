package customerportal

import (
	"context"
	"errors"
	"fmt"
	"math"
	salesapp "orderapp/internal/application/sales"
	freightdomain "orderapp/internal/domain/freight"
	progressdomain "orderapp/internal/domain/orderprogress"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	CapabilityMall             = "mall"
	CapabilityBeanList         = "bean_list"
	CapabilityProductOrder     = "product_order"
	CapabilityDirectShip       = "direct_ship"
	CapabilityProcessing       = "processing"
	CapabilityInventoryCustody = "inventory_custody"
	CapabilityShippingQuery    = "shipping_query"
	CapabilitySettlement       = "settlement"
)

const (
	CapabilityTemplateProcessingFulfillment = "processing_fulfillment"
	CapabilityTemplatePublicSKUDirectShip   = "public_sku_direct_ship"
	CapabilityTemplateChannelDirectShip     = "channel_direct_ship"
	CapabilityTemplateRetailMall            = "retail_mall"
)

const (
	ServiceKeyBeanList     = "beanList"
	ServiceKeyOrders       = "orders"
	ServiceKeyProductOrder = "productOrder"
	ServiceKeyDirectShip   = "directShip"
	ServiceKeyProcessing   = "processing"
	ServiceKeyInventory    = "inventory"
	ServiceKeyShipping     = "shipping"
	ServiceKeySettlement   = "settlement"
)

const (
	PortalServiceProductOrder       = "product_order"
	PortalServiceDirectShip         = "direct_ship"
	PortalServiceProcessingShipment = "processing_ship"
	PortalServiceMall               = "mall"
)

const (
	PortalThemeCoffeeFactory  = "coffee_factory"
	PortalThemeCleanOps       = "clean_ops"
	PortalThemePremiumPartner = "premium_partner"
)

const (
	MiniappEntryModeServices = "services"
	MiniappEntryModeMall     = "mall"
)

const (
	MallProductStatusDraft     = "draft"
	MallProductStatusPublished = "published"
)

const (
	MallTemplateHero    = "hero"
	MallTemplateCompact = "compact"
	MallTemplateWide    = "wide"
)

var (
	ErrCustomerBindingNotFound                   = errors.New("customer binding not found")
	ErrMiniSessionNotFound                       = errors.New("mini session not found")
	ErrMiniLoginDisabled                         = errors.New("mini login disabled")
	ErrMiniUserDisabled                          = errors.New("mini user disabled")
	ErrMiniInvalidLogin                          = errors.New("mini invalid login")
	ErrMiniAccountLoginDisabled                  = errors.New("mini account login disabled")
	ErrCapabilityNotEnabled                      = errors.New("capability not enabled")
	ErrPortalCustomerNotFound                    = errors.New("portal customer not found")
	ErrBeanListPublicationNotFound               = errors.New("bean list publication not found")
	ErrResaleGradientTemplateNotFound            = errors.New("resale gradient template not found")
	ErrCapabilityTemplateInvalid                 = errors.New("capability template invalid")
	ErrCapabilityTemplateERPWorkbenchUnavailable = errors.New("ERP workbench unavailable for capability template")
	ErrProcessingRequestIdempotency              = errors.New("processing request idempotency conflict")
)

type LoginCommand struct {
	Mode      string
	Code      string
	Phone     string
	PhoneCode string
	Nickname  string
}

type PasswordLoginCommand struct {
	Login    string
	Password string
}

type MiniIdentity struct {
	OpenID  string
	UnionID string
}

type MiniPhoneNumber struct {
	PhoneNumber     string
	PurePhoneNumber string
	CountryCode     string
}

type CreateLoginSessionCommand struct {
	OpenID   string
	UnionID  string
	Phone    string
	Nickname string
}

type CreatePhoneVerifiedLoginSessionCommand struct {
	Registration   bool
	Identify       bool
	CredentialHash string
	OpenID         string
	UnionID        string
	Phone          string
	Nickname       string
}

type CreatePasswordLoginSessionCommand struct {
	Login    string
	Password string
}

type LoginResult struct {
	RegistrationComplete bool                 `json:"registration_complete"`
	Registration         *RegistrationProfile `json:"registration,omitempty"`
	Token                string               `json:"token"`
	MiniUserID           int64                `json:"mini_user_id"`
	AccountType          string               `json:"account_type"`
	EmployeeID           int64                `json:"employee_id,omitempty"`
	EmployeeName         string               `json:"employee_name,omitempty"`
	Roles                []string             `json:"roles"`
	Permissions          []string             `json:"permissions"`
	CurrentCustomerID    int64                `json:"current_customer_id"`
	ThemeKey             string               `json:"theme_key"`
	MiniappEntryMode     string               `json:"miniapp_entry_mode"`
	Bindings             []CustomerBinding    `json:"bindings"`
	Capabilities         []Capability         `json:"capabilities"`
}

type CustomerBinding struct {
	CustomerID   int64  `json:"customer_id"`
	CustomerName string `json:"customer_name"`
	Role         string `json:"role"`
	Status       string `json:"status"`
}

type Capability struct {
	Code    string         `json:"code"`
	Enabled bool           `json:"enabled"`
	Config  map[string]any `json:"config,omitempty"`
}

type CurrentContext struct {
	CanActForCustomer      bool                 `json:"can_act_for_customer,omitempty"`
	ActingEmployeeID       int64                `json:"acting_employee_id,omitempty"`
	ResponsibleEmployeeID  int64                `json:"-"`
	HasProcessingHistory   bool                 `json:"has_processing_history,omitempty"`
	HasBoundPriceTable     *bool                `json:"has_bound_price_table,omitempty"`
	FulfillmentModes       []string             `json:"fulfillment_modes"`
	RegistrationComplete   bool                 `json:"registration_complete"`
	Registration           *RegistrationProfile `json:"registration,omitempty"`
	MiniUserID             int64                `json:"mini_user_id"`
	AccountType            string               `json:"account_type"`
	EmployeeID             int64                `json:"employee_id,omitempty"`
	EmployeeName           string               `json:"employee_name,omitempty"`
	Roles                  []string             `json:"roles"`
	Permissions            []string             `json:"permissions"`
	CurrentCustomerID      int64                `json:"current_customer_id"`
	CurrentCustomerName    string               `json:"current_customer_name"`
	CurrentCustomerContact string               `json:"current_customer_contact,omitempty"`
	CurrentCustomerPhone   string               `json:"current_customer_phone,omitempty"`
	CurrentCustomerAddress string               `json:"current_customer_address,omitempty"`
	BusinessContactName    string               `json:"business_contact_name,omitempty"`
	BusinessContactPhone   string               `json:"business_contact_phone,omitempty"`
	ThemeKey               string               `json:"theme_key"`
	MiniappEntryMode       string               `json:"miniapp_entry_mode"`
	Bindings               []CustomerBinding    `json:"bindings"`
	Capabilities           []Capability         `json:"capabilities"`
}

type CustomerRecipientAddress struct {
	ID            int64  `json:"id"`
	CustomerID    int64  `json:"customer_id"`
	RecipientName string `json:"recipient_name"`
	Phone         string `json:"phone"`
	Company       string `json:"company,omitempty"`
	Province      string `json:"province,omitempty"`
	City          string `json:"city,omitempty"`
	District      string `json:"district,omitempty"`
	DetailAddress string `json:"detail_address"`
	IsDefault     bool   `json:"is_default"`
	Revision      int64  `json:"revision"`
	UpdatedAt     string `json:"updated_at,omitempty"`
}

type SaveCustomerRecipientAddressCommand struct {
	ID               int64  `json:"id,omitempty"`
	CustomerID       int64  `json:"customer_id,omitempty"`
	RecipientName    string `json:"recipient_name"`
	Phone            string `json:"phone"`
	Company          string `json:"company,omitempty"`
	Province         string `json:"province,omitempty"`
	City             string `json:"city,omitempty"`
	District         string `json:"district,omitempty"`
	DetailAddress    string `json:"detail_address"`
	IsDefault        bool   `json:"is_default"`
	ExpectedRevision int64  `json:"expected_revision,omitempty"`
	Actor            string `json:"-"`
}

type DeleteCustomerRecipientAddressCommand struct {
	ID               int64
	CustomerID       int64
	ExpectedRevision int64
	Actor            string
}

type ServiceMetric struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type BeanListSummary struct {
	SpecPricingGroup        bool                   `json:"-"`
	ID                      int64                  `json:"id"`
	ListType                string                 `json:"list_type"`
	VersionNo               string                 `json:"version_no"`
	Status                  string                 `json:"status"`
	PublishedAt             string                 `json:"published_at"`
	Changelog               string                 `json:"changelog"`
	PDFURL                  string                 `json:"pdf_url,omitempty"`
	CacheKey                string                 `json:"cache_key,omitempty"`
	Title                   string                 `json:"title,omitempty"`
	Subtitle                string                 `json:"subtitle,omitempty"`
	ListTypeLabel           string                 `json:"list_type_label,omitempty"`
	BrandName               string                 `json:"brand_name,omitempty"`
	BrandIntro              string                 `json:"brand_intro,omitempty"`
	LayoutStyle             string                 `json:"layout_style,omitempty"`
	CardsPerRow             int                    `json:"cards_per_row,omitempty"`
	ShowVersion             bool                   `json:"show_version"`
	ShowChangelog           bool                   `json:"show_changelog"`
	ShowCategoryNumbers     bool                   `json:"show_category_numbers"`
	BackgroundColor         string                 `json:"background_color,omitempty"`
	FontColor               string                 `json:"font_color,omitempty"`
	BackgroundImage         string                 `json:"background_image,omitempty"`
	LogoImage               string                 `json:"logo_image,omitempty"`
	Groups                  []BeanListGroupSummary `json:"groups,omitempty"`
	RequiresAcknowledgement bool                   `json:"requires_acknowledgement"`
	Diff                    BeanListDiff           `json:"diff,omitempty"`
}

type BeanListVersionOption struct {
	ID          int64  `json:"id"`
	ListType    string `json:"list_type"`
	VersionNo   string `json:"version_no"`
	Title       string `json:"title"`
	PublishedAt string `json:"published_at"`
	CacheKey    string `json:"cache_key"`
}

type BeanListPublicationAsset struct {
	PublicationID int64
	AssetType     string
	ContentType   string
	CacheKey      string
	Payload       []byte
}

type ResaleBeanListPage struct {
	FactorySupplyBeanLists   []BeanListSummary         `json:"factory_supply_bean_lists"`
	CustomerResaleBeanLists  []BeanListSummary         `json:"customer_resale_bean_lists"`
	GradientTemplates        []ResaleGradientTemplate  `json:"gradient_templates"`
	FactoryPriceTableGroups  []CustomerPriceTableGroup `json:"factory_price_table_groups,omitempty"`
	CustomerPriceTableGroups []CustomerPriceTableGroup `json:"customer_price_table_groups,omitempty"`
	CurrentCustomerID        int64                     `json:"current_customer_id,omitempty"`
	CurrentCustomerName      string                    `json:"current_customer_name,omitempty"`
}

type CustomerProductsPage struct {
	CurrentCustomerID        int64                                 `json:"current_customer_id,omitempty"`
	CurrentCustomerName      string                                `json:"current_customer_name,omitempty"`
	ClassificationTemplate   CustomerProductClassificationTemplate `json:"classification_template"`
	Categories               []CustomerProductCategory             `json:"categories"`
	Products                 []CustomerProductSummary              `json:"products"`
	FactoryPriceTableGroups  []CustomerPriceTableGroup             `json:"factory_price_table_groups"`
	CustomerPriceTableGroups []CustomerPriceTableGroup             `json:"customer_price_table_groups"`
}

type CustomerProductClassificationTemplate struct {
	ID                    int64  `json:"id"`
	CustomerID            int64  `json:"customer_id"`
	DerivedFromTemplateID int64  `json:"derived_from_template_id,omitempty"`
	Name                  string `json:"name"`
	ReadOnly              bool   `json:"read_only,omitempty"`
}

type CustomerProductCategory struct {
	ID           int64  `json:"id"`
	TemplateID   int64  `json:"template_id"`
	ParentID     int64  `json:"parent_id"`
	Name         string `json:"name"`
	Level        int    `json:"level"`
	SortOrder    int    `json:"sort_order"`
	ProductCount int    `json:"product_count,omitempty"`
}

type CustomerProductSummary struct {
	ID            int64  `json:"id"`
	ProductID     int64  `json:"product_id"`
	Code          string `json:"code,omitempty"`
	Name          string `json:"name"`
	ProductKind   string `json:"product_kind,omitempty"`
	ListType      string `json:"list_type"`
	ListTypeLabel string `json:"list_type_label"`
	CategoryID    int64  `json:"category_id,omitempty"`
	CategoryName  string `json:"category_name,omitempty"`
	SortOrder     int    `json:"sort_order,omitempty"`
}

type CustomerPriceTableGroup struct {
	ListType        string            `json:"list_type"`
	ListTypeLabel   string            `json:"list_type_label"`
	ProductCount    int               `json:"product_count"`
	PriceTableCount int               `json:"price_table_count"`
	LatestVersion   BeanListSummary   `json:"latest_version,omitempty"`
	Versions        []BeanListSummary `json:"versions,omitempty"`
}

type CustomerProductCategoryCommand struct {
	ID         int64  `json:"id,omitempty"`
	CustomerID int64  `json:"customer_id,omitempty"`
	ParentID   int64  `json:"parent_id"`
	Name       string `json:"name"`
	SortOrder  int    `json:"sort_order,omitempty"`
	Actor      string `json:"actor,omitempty"`
}

type CustomerProductCategoryMoveCommand struct {
	ID         int64  `json:"id,omitempty"`
	CustomerID int64  `json:"customer_id,omitempty"`
	ParentID   int64  `json:"parent_id"`
	Direction  string `json:"direction,omitempty"`
	SortOrder  int    `json:"sort_order,omitempty"`
	Actor      string `json:"actor,omitempty"`
}

type CustomerProductCategoryAssignmentCommand struct {
	ProductID  int64  `json:"product_id,omitempty"`
	CustomerID int64  `json:"customer_id,omitempty"`
	CategoryID int64  `json:"category_id"`
	SortOrder  int    `json:"sort_order,omitempty"`
	Actor      string `json:"actor,omitempty"`
}

type ResaleBeanListEditor struct {
	CopySourceType    string                   `json:"copy_source_type,omitempty"`
	Source            BeanListSummary          `json:"source"`
	PriceSource       BeanListSummary          `json:"price_source,omitempty"`
	NextVersionNo     string                   `json:"next_version_no"`
	GradientTemplates []ResaleGradientTemplate `json:"gradient_templates"`
}

type ResaleGradientTemplate struct {
	ID          int64                        `json:"id"`
	Name        string                       `json:"name"`
	DisplayUnit string                       `json:"display_unit"`
	Tiers       []ResaleGradientTemplateTier `json:"tiers"`
}

type ResaleGradientTemplateTier struct {
	ID         int64    `json:"id"`
	Label      string   `json:"label"`
	MinWeightG float64  `json:"min_weight_g"`
	MaxWeightG *float64 `json:"max_weight_g,omitempty"`
	Position   int      `json:"position"`
}

type ResaleBeanListCommand struct {
	SourcePublicationID int64                         `json:"source_publication_id"`
	VersionNo           string                        `json:"version_no"`
	GradientTemplateID  int64                         `json:"gradient_template_id"`
	SelectedItemCodes   []string                      `json:"selected_item_codes"`
	CategoryDrafts      []ResaleBeanListCategoryDraft `json:"category_drafts,omitempty"`
	Config              map[string]any                `json:"config"`
	PriceRule           ResaleBeanListPriceRule       `json:"price_rule"`
	ItemOverrides       []ResaleBeanListItemOverride  `json:"item_overrides"`
	Changelog           string                        `json:"changelog"`
}

type ResaleBeanListPriceRule struct {
	AddAmount  float64 `json:"add_amount"`
	Multiplier float64 `json:"multiplier"`
}

type ResaleBeanListItemOverride struct {
	Code                string   `json:"code"`
	Label               string   `json:"label,omitempty"`
	Price               float64  `json:"price,omitempty"`
	BadgeLabel          string   `json:"badge_label,omitempty"`
	ClearBadge          bool     `json:"clear_badge,omitempty"`
	RecommendedUse      string   `json:"recommended_use,omitempty"`
	Description         string   `json:"description,omitempty"`
	HighlightTerms      []string `json:"highlight_terms,omitempty"`
	ClearHighlightTerms bool     `json:"clear_highlight_terms,omitempty"`
}

type ResaleBeanListCategoryDraft struct {
	ID             string   `json:"id,omitempty"`
	SourceCategory string   `json:"source_category,omitempty"`
	Name           string   `json:"name"`
	ItemCodes      []string `json:"item_codes,omitempty"`
	Collapsed      bool     `json:"collapsed,omitempty"`
	Deleted        bool     `json:"deleted,omitempty"`
	SortOrder      int      `json:"sort_order,omitempty"`
}

type SaveCustomerResaleBeanListPublicationCommand struct {
	PublicationPurpose       string         `json:"publication_purpose"`
	Status                   string         `json:"status"`
	CustomerID               int64          `json:"customer_id"`
	ListType                 string         `json:"list_type"`
	VersionNo                string         `json:"version_no"`
	PriceSourcePublicationID int64          `json:"price_source_publication_id"`
	StyleSourcePublicationID int64          `json:"style_source_publication_id"`
	SourceVersionNo          string         `json:"source_version_no"`
	Config                   map[string]any `json:"config"`
	Content                  map[string]any `json:"content"`
	Changelog                string         `json:"changelog"`
	Actor                    string         `json:"actor"`
}

type BeanListGroupSummary struct {
	Category     string                   `json:"category"`
	ShowCategory bool                     `json:"show_category"`
	Items        []BeanListProductSummary `json:"items"`
}

type BeanListProductAttribute struct {
	Key              string `json:"key"`
	Label            string `json:"label"`
	Value            string `json:"value"`
	TemplateID       int64  `json:"template_id,omitempty"`
	TemplatePosition int64  `json:"template_position,omitempty"`
	Position         int64  `json:"position,omitempty"`
}

type BeanListProductSummary struct {
	ProductID         int64                      `json:"product_id,omitempty"`
	SampleKey         string                     `json:"sample_key,omitempty"`
	ProductAttributes []BeanListProductAttribute `json:"product_attributes,omitempty"`
	AttributeLines    []string                   `json:"attribute_lines,omitempty"`
	Code              string                     `json:"code,omitempty"`
	Name              string                     `json:"name"`
	Badge             string                     `json:"badge,omitempty"`
	BadgeLabel        string                     `json:"badge_label,omitempty"`
	RecommendedUse    string                     `json:"recommended_use,omitempty"`
	Flavor            string                     `json:"flavor,omitempty"`
	Description       string                     `json:"description,omitempty"`
	BeanListQuality   BeanListQualitySummary     `json:"bean_list_quality,omitempty"`
	HighlightTerms    []string                   `json:"highlight_terms,omitempty"`
	Prices            []BeanListPriceSummary     `json:"prices,omitempty"`
}

type BeanListQualitySummary struct {
	FactoryFlavorDescription string `json:"factory_flavor_description,omitempty"`
	Moisture                 string `json:"moisture,omitempty"`
	Density                  string `json:"density,omitempty"`
	InspectionCreatedAt      string `json:"inspection_created_at,omitempty"`
	InspectionReferenceNo    string `json:"inspection_reference_no,omitempty"`
}

type BeanListPriceSummary struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Red   bool   `json:"red,omitempty"`
}

type BeanListDiff struct {
	Added   []BeanListDiffItem   `json:"added,omitempty"`
	Removed []BeanListDiffItem   `json:"removed,omitempty"`
	Changed []BeanListDiffChange `json:"changed,omitempty"`
}

type BeanListDiffItem struct {
	Code string `json:"code,omitempty"`
	Name string `json:"name"`
}

type BeanListDiffChange struct {
	Code   string   `json:"code,omitempty"`
	Name   string   `json:"name"`
	Fields []string `json:"fields"`
}

func (c BeanListDiffChange) HasField(field string) bool {
	field = strings.TrimSpace(field)
	for _, item := range c.Fields {
		if item == field {
			return true
		}
	}
	return false
}

func BeanListDiffBetween(oldList, newList BeanListSummary) BeanListDiff {
	oldItems := beanListItemsByStableKey(oldList)
	newItems := beanListItemsByStableKey(newList)
	keys := make([]string, 0, len(oldItems)+len(newItems))
	seen := map[string]bool{}
	for key := range oldItems {
		keys = append(keys, key)
		seen[key] = true
	}
	for key := range newItems {
		if !seen[key] {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)

	diff := BeanListDiff{}
	for _, key := range keys {
		oldItem, hadOld := oldItems[key]
		newItem, hasNew := newItems[key]
		switch {
		case !hadOld && hasNew:
			diff.Added = append(diff.Added, beanListDiffItem(newItem))
		case hadOld && !hasNew:
			diff.Removed = append(diff.Removed, beanListDiffItem(oldItem))
		case hadOld && hasNew:
			fields := beanListChangedFields(oldItem, newItem)
			if len(fields) > 0 {
				diff.Changed = append(diff.Changed, BeanListDiffChange{Code: newItem.Code, Name: newItem.Name, Fields: fields})
			}
		}
	}
	return diff
}

func beanListItemsByStableKey(list BeanListSummary) map[string]BeanListProductSummary {
	out := map[string]BeanListProductSummary{}
	for _, group := range list.Groups {
		for _, item := range group.Items {
			key := strings.TrimSpace(item.Code)
			if key == "" {
				key = strings.ToLower(strings.Join(strings.Fields(item.Name), ""))
			}
			if key != "" {
				out[key] = item
			}
		}
	}
	return out
}

func beanListDiffItem(item BeanListProductSummary) BeanListDiffItem {
	return BeanListDiffItem{Code: item.Code, Name: item.Name}
}

func beanListChangedFields(oldItem, newItem BeanListProductSummary) []string {
	fields := make([]string, 0, 4)
	if strings.TrimSpace(oldItem.RecommendedUse) != strings.TrimSpace(newItem.RecommendedUse) {
		fields = append(fields, "recommended_use")
	}
	if strings.TrimSpace(oldItem.Flavor) != strings.TrimSpace(newItem.Flavor) {
		fields = append(fields, "flavor")
	}
	if strings.TrimSpace(oldItem.Description) != strings.TrimSpace(newItem.Description) {
		fields = append(fields, "description")
	}
	if beanListPricesSignature(oldItem.Prices) != beanListPricesSignature(newItem.Prices) {
		fields = append(fields, "prices")
	}
	return fields
}

func beanListPricesSignature(prices []BeanListPriceSummary) string {
	parts := make([]string, 0, len(prices))
	for _, price := range prices {
		parts = append(parts, strings.TrimSpace(price.Label)+"="+strings.TrimSpace(price.Value))
	}
	sort.Strings(parts)
	return strings.Join(parts, "|")
}

type ProductSummary struct {
	BeanListPublicationID int64               `json:"bean_list_publication_id,omitempty"`
	PriceTableName        string              `json:"price_table_name,omitempty"`
	ID                    int64               `json:"id"`
	BomSpecID             int64               `json:"bom_spec_id,omitempty"`
	BomVariantID          int64               `json:"bom_variant_id,omitempty"`
	Name                  string              `json:"name"`
	SpecName              string              `json:"spec_name,omitempty"`
	InventoryUnit         string              `json:"inventory_unit,omitempty"`
	MigrationState        string              `json:"migration_state,omitempty"`
	IsDefault             bool                `json:"is_default,omitempty"`
	SortOrder             int                 `json:"sort_order,omitempty"`
	RoastLevel            string              `json:"roast_level"`
	ProductKind           string              `json:"product_kind,omitempty"`
	SalesUnits            []string            `json:"sales_units,omitempty"`
	DripBagGrams          float64             `json:"drip_bag_grams,omitempty"`
	DripBoxBagCount       int                 `json:"drip_box_bag_count,omitempty"`
	DripPriceGradients    []UnitPriceGradient `json:"drip_price_gradients,omitempty"`
	DefaultPrice          string              `json:"default_price"`
	RetailPrice100        string              `json:"retail_price_100g"`
	RetailPrice200        string              `json:"retail_price_200g"`
	RetailPrice227        string              `json:"retail_price_227g"`
	RetailPrice250        string              `json:"retail_price_250g"`
}

type UnitPriceGradient struct {
	ID           int64    `json:"id,omitempty"`
	ProductKind  string   `json:"product_kind,omitempty"`
	SalesUnit    string   `json:"sales_unit"`
	MinQty       float64  `json:"min_qty"`
	MaxQty       *float64 `json:"max_qty,omitempty"`
	UnitPrice    float64  `json:"unit_price"`
	UnitBagCount float64  `json:"unit_bag_count,omitempty"`
	PriceSource  string   `json:"price_source,omitempty"`
}

type MallProduct struct {
	ID              int64    `json:"id"`
	ProductID       int64    `json:"product_id"`
	BomSpecID       int64    `json:"bom_spec_id,omitempty"`
	BomVariantID    int64    `json:"bom_variant_id,omitempty"`
	ProductName     string   `json:"product_name"`
	SpecName        string   `json:"spec_name,omitempty"`
	InventoryUnit   string   `json:"inventory_unit,omitempty"`
	ProductKind     string   `json:"product_kind,omitempty"`
	SalesUnits      []string `json:"sales_units,omitempty"`
	Title           string   `json:"title"`
	Subtitle        string   `json:"subtitle"`
	Description     string   `json:"description"`
	ImageURL        string   `json:"image_url"`
	SpecG           int64    `json:"spec_g"`
	DripBagGrams    float64  `json:"drip_bag_grams,omitempty"`
	DripBoxBagCount int      `json:"drip_box_bag_count,omitempty"`
	UnitPrice       float64  `json:"unit_price"`
	MallPrice       float64  `json:"mall_price,omitempty"`
	TemplateKey     string   `json:"template_key"`
	Status          string   `json:"status"`
	SortOrder       int      `json:"sort_order"`
	UpdatedAt       string   `json:"updated_at"`
}

type MallProductOption struct {
	ID            int64   `json:"id"`
	ProductID     int64   `json:"product_id,omitempty"`
	BomSpecID     int64   `json:"bom_spec_id,omitempty"`
	BomVariantID  int64   `json:"bom_variant_id,omitempty"`
	Name          string  `json:"name"`
	SpecName      string  `json:"spec_name,omitempty"`
	InventoryUnit string  `json:"inventory_unit,omitempty"`
	ProductKind   string  `json:"product_kind"`
	DefaultPrice  float64 `json:"default_price"`
}

type MallPage struct {
	ThemeKey            string        `json:"theme_key"`
	MiniappEntryMode    string        `json:"miniapp_entry_mode"`
	CurrentCustomerID   int64         `json:"current_customer_id"`
	CurrentCustomerName string        `json:"current_customer_name"`
	Products            []MallProduct `json:"products"`
}

type SaveMallProductCommand struct {
	ID           int64
	ProductID    int64
	BomSpecID    int64
	BomVariantID int64
	Title        string
	Subtitle     string
	Description  string
	ImageURL     string
	SpecG        int64
	UnitPrice    float64
	TemplateKey  string
	Status       string
	SortOrder    int
	Actor        string
}

type UpdateMallProductImageCommand struct {
	ID       int64
	ImageURL string
	Actor    string
}

type MallOrderItemCommand struct {
	OperationNotes *[]salesapp.OrderOperationNote `json:"operation_notes,omitempty"`
	MallProductID  int64                          `json:"mall_product_id"`
	ProductID      int64                          `json:"product_id,omitempty"`
	BomSpecID      int64                          `json:"bom_spec_id,omitempty"`
	BomVariantID   int64                          `json:"bom_variant_id,omitempty"`
	Qty            int64                          `json:"qty"`
	SalesUnit      string                         `json:"sales_unit"`
	UnitBagCount   int64                          `json:"unit_bag_count"`
	UnitBeanG      float64                        `json:"unit_bean_g"`
}

type CreateMallOrderCommand struct {
	Actor               string
	CustomerID          int64
	CreatedByMiniUserID int64
	RecipientName       string
	RecipientPhone      string
	RecipientAddress    string
	RecipientCompany    string
	ShippingAmount      float64
	Note                string
	Items               []MallOrderItemCommand
}

type CustomerOrderFeeSummary struct {
	HasBilledFees bool  `json:"has_billed_fees"`
	GoodsCents    int64 `json:"goods_cents"`
	ShippingCents int64 `json:"shipping_cents"`
	ServiceCents  int64 `json:"service_cents"`
	PayableCents  int64 `json:"payable_cents"`
	PaidCents     int64 `json:"paid_cents"`
	UnpaidCents   int64 `json:"unpaid_cents"`
}

type CustomerOrderLogisticsEvent struct {
	TrackingNo  string `json:"tracking_no"`
	EventTime   string `json:"event_time"`
	Status      string `json:"status"`
	Description string `json:"description"`
	Location    string `json:"location"`
}

type CustomerOrderSummary struct {
	LogisticsEvent        *CustomerOrderLogisticsEvent `json:"logistics_event,omitempty"`
	OrderKind             string                       `json:"order_kind"`
	ConfirmationStatus    string                       `json:"confirmation_status"`
	IsVoid                bool                         `json:"is_void"`
	FeeSummary            *CustomerOrderFeeSummary     `json:"fee_summary,omitempty"`
	FulfillmentProgress   *progressdomain.Progress     `json:"fulfillment_progress,omitempty"`
	Freight               *freightdomain.OrderView     `json:"freight,omitempty"`
	DeliveryMode          string                       `json:"delivery_mode"`
	DeliveryWarehouseCode string                       `json:"delivery_warehouse_code"`
	DeliveryStatus        string                       `json:"delivery_status"`
	FulfillmentMode       string                       `json:"fulfillment_mode"`
	PrepaymentAmount      string                       `json:"prepayment_amount"`
	PaidAmount            string                       `json:"paid_amount"`
	UnpaidAmount          string                       `json:"unpaid_amount"`
	ID                    int64                        `json:"id"`
	OrderNo               string                       `json:"order_no"`
	OrderDate             string                       `json:"order_date"`
	ReceiverName          string                       `json:"receiver_name"`
	ReceiverPhone         string                       `json:"receiver_phone"`
	ReceiverAddress       string                       `json:"receiver_address"`
	ProcessStatus         string                       `json:"process_status"`
	PayStatus             string                       `json:"pay_status"`
	PaymentMethod         string                       `json:"payment_method"`
	ShipStatus            string                       `json:"ship_status"`
	ShipTrackingNo        string                       `json:"ship_tracking_no"`
	OtherFee              string                       `json:"other_fee"`
	OtherFeeNote          string                       `json:"other_fee_note"`
	GrandTotal            string                       `json:"grand_total"`
	ShippingAmount        string                       `json:"shipping_amount"`
	SalesOrderURL         string                       `json:"sales_order_url,omitempty"`
	DeliveryNoteURL       string                       `json:"delivery_note_url,omitempty"`
	Items                 []CustomerOrderItemSummary   `json:"items,omitempty"`
}

type CustomerOrderItemSummary struct {
	PurchaseProcessingStatus *salesapp.PurchaseProcessingStatus `json:"purchase_processing_status,omitempty"`
	ID                       int64                              `json:"id"`
	ItemName                 string                             `json:"item_name"`
	ProductKind              string                             `json:"product_kind"`
	Spec                     string                             `json:"spec"`
	Qty                      string                             `json:"qty"`
	Unit                     string                             `json:"unit"`
	UnitPrice                string                             `json:"unit_price"`
	LineTotal                string                             `json:"line_total"`
	BeanListPublicationID    int64                              `json:"bean_list_publication_id"`
	BeanListVersionNo        string                             `json:"bean_list_version_no"`
	MaterialUnitWeightG      *string                            `json:"material_unit_weight_g"`
	MaterialItemWeightG      *string                            `json:"material_item_weight_g"`
	LogisticsUnitWeightG     *string                            `json:"logistics_unit_weight_g"`
	LogisticsItemWeightG     *string                            `json:"logistics_item_weight_g"`
	WeightSnapshotJSON       string                             `json:"weight_snapshot_json"`
}

type DirectShipBatch struct {
	ID          int64  `json:"id"`
	BatchNo     string `json:"batch_no"`
	SourceName  string `json:"source_name"`
	Status      string `json:"status"`
	TotalRows   int    `json:"total_rows"`
	ValidRows   int    `json:"valid_rows"`
	InvalidRows int    `json:"invalid_rows"`
	Note        string `json:"note"`
	CreatedAt   string `json:"created_at"`
}

type InventoryItem struct {
	ID        int64  `json:"id"`
	ItemType  string `json:"item_type"`
	ItemID    int64  `json:"item_id"`
	ItemName  string `json:"item_name"`
	SpecG     int64  `json:"spec_g"`
	Warehouse string `json:"warehouse"`
	QtyG      int64  `json:"qty_g"`
	QtyUnits  int64  `json:"qty_units"`
	Status    string `json:"status"`
	Note      string `json:"note"`
	UpdatedAt string `json:"updated_at"`
}

type ProcessingRequest struct {
	ProcessingPlan         *ProcessingPlan           `json:"processing_plan,omitempty"`
	ReplacesRequestID      int64                     `json:"replaces_request_id,omitempty"`
	ReplacedByRequestID    int64                     `json:"replaced_by_request_id,omitempty"`
	CanReplaceRoast        bool                      `json:"can_replace_roast,omitempty"`
	RoastBatch             *RoastPreview             `json:"roast_batch,omitempty"`
	WorkOrderTypeID        int64                     `json:"work_order_type_id,omitempty"`
	TypeVersionID          int64                     `json:"type_version_id,omitempty"`
	WorkOrderTypeName      string                    `json:"work_order_type_name,omitempty"`
	PricingQuote           *salesapp.ProcessingQuote `json:"pricing_quote,omitempty"`
	ID                     int64                     `json:"id"`
	RequestNo              string                    `json:"request_no"`
	CustomerID             int64                     `json:"customer_id,omitempty"`
	CustomerName           string                    `json:"customer_name,omitempty"`
	InputMaterialID        int64                     `json:"input_material_id"`
	InputMaterialName      string                    `json:"input_material_name"`
	InputQtyG              int64                     `json:"input_qty_g"`
	TargetProductID        int64                     `json:"target_product_id"`
	TargetProductName      string                    `json:"target_product_name"`
	TargetSpecG            int64                     `json:"target_spec_g"`
	TargetQty              float64                   `json:"target_qty"`
	Status                 string                    `json:"status"`
	Note                   string                    `json:"note"`
	ExpectedCompletionDate string                    `json:"expected_completion_date,omitempty"`
	CreatedAt              string                    `json:"created_at"`
	AcceptedAt             string                    `json:"accepted_at"`
	StartedAt              string                    `json:"started_at,omitempty"`
	CompletedAt            string                    `json:"completed_at,omitempty"`
	RequestedQty           float64                   `json:"requested_qty"`
	ActualInboundQty       float64                   `json:"actual_inbound_qty"`
	OutputReservedQty      int64                     `json:"output_reserved_qty"`
	OutputConvertedQty     int64                     `json:"output_converted_qty"`
	OutputReleasedQty      int64                     `json:"output_released_qty"`
	OutputShortfallQty     int64                     `json:"output_shortfall_qty"`
	RemainingReservableQty float64                   `json:"remaining_reservable_qty"`
	LinkedWorkOrderID      int64                     `json:"linked_work_order_id"`
	Items                  []ProcessingRequestItem   `json:"items,omitempty"`
}

type ProcessingReplenishmentPlan struct {
	PlanNo string `json:"plan_no"`
	Status string `json:"status"`
}
type ProcessingSupplyLink struct {
	ReplenishmentPlans  []ProcessingReplenishmentPlan `json:"replenishment_plans,omitempty"`
	ID                  int64                         `json:"id"`
	SourceRequestNo     string                        `json:"source_request_no"`
	ConsumerRequestNo   string                        `json:"consumer_request_no"`
	SourceWarehouse     string                        `json:"source_warehouse"`
	SourceWarehouseName string                        `json:"source_warehouse_name,omitempty"`
	ComponentName       string                        `json:"component_name"`
	Unit                string                        `json:"unit"`
	Required            float64                       `json:"required"`
	Converted           float64                       `json:"converted"`
	Shortfall           float64                       `json:"shortfall"`
	Status              string                        `json:"status"`
}
type ProcessingExecutionStep struct {
	WorkOrderID     int64    `json:"work_order_id"`
	WorkOrderNo     string   `json:"work_order_no"`
	Sequence        int      `json:"sequence"`
	Operation       string   `json:"operation"`
	Status          string   `json:"status"`
	ActualInputQty  *float64 `json:"actual_input_qty"`
	InputUnit       string   `json:"input_unit,omitempty"`
	ActualOutputQty *float64 `json:"actual_output_qty"`
	OutputUnit      string   `json:"output_unit,omitempty"`
}

type ProcessingRequestItem struct {
	ProductionSteps        []ProcessingExecutionStep       `json:"production_steps,omitempty"`
	SupplyReservedQty      float64                         `json:"supply_reserved_qty,omitempty"`
	SupplyLinks            []ProcessingSupplyLink          `json:"supply_links,omitempty"`
	Operations             []salesapp.OrderOperationOption `json:"operations,omitempty"`
	OperationStepIDs       []int64                         `json:"operation_step_ids,omitempty"`
	CanIncrease            bool                            `json:"can_increase"`
	ID                     int64                           `json:"id"`
	LineNo                 int                             `json:"line_no"`
	ProductID              int64                           `json:"product_id"`
	ParentProductID        int64                           `json:"parent_product_id"`
	BomSpecID              int64                           `json:"bom_spec_id,omitempty"`
	BomVariantID           int64                           `json:"bom_variant_id,omitempty"`
	ProductName            string                          `json:"product_name"`
	SpecName               string                          `json:"spec_name,omitempty"`
	InventoryUnit          string                          `json:"inventory_unit,omitempty"`
	SpecG                  int64                           `json:"spec_g"`
	Qty                    float64                         `json:"qty"`
	NeedG                  int64                           `json:"need_g"`
	TargetWarehouse        string                          `json:"target_warehouse"`
	TargetWarehouseName    string                          `json:"target_warehouse_name,omitempty"`
	BomVersionID           int64                           `json:"bom_version_id"`
	BomVersionNo           string                          `json:"bom_version_no"`
	BomSourceProductID     int64                           `json:"bom_source_product_id"`
	BomInherited           bool                            `json:"bom_inherited"`
	MaterialSnapshot       string                          `json:"material_snapshot,omitempty"`
	ProductionPlanID       int64                           `json:"production_plan_id"`
	ProductionPlanItemID   int64                           `json:"production_plan_item_id"`
	LinkedWorkOrderID      int64                           `json:"linked_work_order_id"`
	WorkOrderID            int64                           `json:"work_order_id,omitempty"`
	WorkOrderNo            string                          `json:"work_order_no,omitempty"`
	ActualInboundQty       float64                         `json:"actual_inbound_qty"`
	AcceptedAt             string                          `json:"accepted_at,omitempty"`
	StartedAt              string                          `json:"started_at,omitempty"`
	CompletedAt            string                          `json:"completed_at,omitempty"`
	CurrentOperation       string                          `json:"current_operation,omitempty"`
	MaterialReservedG      int64                           `json:"material_reserved_g"`
	MaterialReservedUnits  int64                           `json:"material_reserved_units"`
	MaterialReservedByUnit map[string]int64                `json:"material_reserved_by_unit,omitempty"`
	OutputReservedQty      int64                           `json:"output_reserved_qty"`
	OutputConvertedQty     int64                           `json:"output_converted_qty"`
	OutputReleasedQty      int64                           `json:"output_released_qty"`
	OutputShortfallQty     int64                           `json:"output_shortfall_qty"`
	RelatedOrders          []ProcessingRelatedOrder        `json:"related_orders,omitempty"`
	Status                 string                          `json:"status"`
	MaxProducibleQty       float64                         `json:"max_producible_qty"`
	Materials              []ProcessingMaterialPreview     `json:"materials,omitempty"`
}

type ProcessingRelatedOrder struct {
	OrderID      int64  `json:"order_id"`
	OrderNo      string `json:"order_no"`
	Status       string `json:"status"`
	ReservedQty  int64  `json:"reserved_qty"`
	ConvertedQty int64  `json:"converted_qty"`
	ReleasedQty  int64  `json:"released_qty"`
	ShortfallQty int64  `json:"shortfall_qty"`
}

type ProcessingReservationRef struct {
	ID        int64  `json:"id"`
	RequestNo string `json:"request_no"`
}

// ProcessingUpstreamPreview keeps projected output separate from customer stock.
// The caller supplies the raw material. OutputG is only the uncovered intermediate.
type ProcessingUpstreamPreview struct {
	ReservedBy   []ProcessingReservationRef `json:"reserved_by,omitempty"`
	ReservedG    int64                      `json:"reserved_g"`
	MaterialID   int64                      `json:"material_id"`
	MaterialName string                     `json:"material_name"`
	RequiredG    int64                      `json:"required_g"`
	AvailableG   int64                      `json:"available_g"`
	ShortageG    int64                      `json:"shortage_g"`
	OutputG      int64                      `json:"output_g"`
}

type ProcessingMaterialPreview struct {
	ReservedBy             []ProcessingReservationRef `json:"reserved_by,omitempty"`
	IsSemiFinished         bool                       `json:"is_semi_finished,omitempty"`
	Upstream               *ProcessingUpstreamPreview `json:"upstream,omitempty"`
	OwnerType              string                     `json:"owner_type,omitempty"`
	RatioPct               float64                    `json:"ratio_pct,omitempty"`
	VirtualAvailableG      int64                      `json:"virtual_available_g,omitempty"`
	VirtualAvailableUnits  int64                      `json:"virtual_available_units,omitempty"`
	MaterialID             int64                      `json:"material_id"`
	MaterialName           string                     `json:"material_name"`
	Unit                   string                     `json:"unit"`
	ComponentType          string                     `json:"component_type"`
	ComponentProductID     int64                      `json:"component_product_id,omitempty"`
	ComponentSpecG         int64                      `json:"component_spec_g,omitempty"`
	RequiredG              int64                      `json:"required_g"`
	RequiredUnits          int64                      `json:"required_units"`
	FactoryInventoryG      int64                      `json:"factory_inventory_g"`
	FactoryInventoryUnits  int64                      `json:"factory_inventory_units"`
	FactoryWIPG            int64                      `json:"factory_wip_g"`
	FactoryWIPUnits        int64                      `json:"factory_wip_units"`
	CustomerInventoryG     int64                      `json:"customer_inventory_g"`
	CustomerInventoryUnits int64                      `json:"customer_inventory_units"`
	CustomerWIPG           int64                      `json:"customer_wip_g"`
	CustomerWIPUnits       int64                      `json:"customer_wip_units"`
	ReservedG              int64                      `json:"reserved_g"`
	ReservedUnits          int64                      `json:"reserved_units"`
	AvailableG             int64                      `json:"available_g"`
	AvailableUnits         int64                      `json:"available_units"`
	ShortageG              int64                      `json:"shortage_g"`
	ShortageUnits          int64                      `json:"shortage_units"`
}

type ProcessingRequestPreview struct {
	ProcessingPlan     *ProcessingPlan              `json:"processing_plan,omitempty"`
	RoastBatch         *RoastPreview                `json:"roast_batch,omitempty"`
	StockInput         *ProcessingStockInputPreview `json:"stock_input,omitempty"`
	PricingQuote       *salesapp.ProcessingQuote    `json:"pricing_quote,omitempty"`
	ConfigurationValid bool                         `json:"configuration_valid"`
	MaterialsReady     bool                         `json:"materials_ready"`
	CanSubmit          bool                         `json:"can_submit"`
	Items              []ProcessingRequestItem      `json:"items"`
	Materials          []ProcessingMaterialPreview  `json:"materials"`
}

type ProcessingMaterialsUnavailableError struct {
	Preview ProcessingRequestPreview
}

func (e *ProcessingMaterialsUnavailableError) Error() string {
	return "processing materials unavailable"
}

type FulfillmentOrder struct {
	OrderID           int64  `json:"order_id"`
	OrderNo           string `json:"order_no"`
	PortalServiceCode string `json:"portal_service_code"`
	SourceWarehouse   string `json:"source_warehouse"`
}

type FeeItem struct {
	ID                int64  `json:"id"`
	SourceType        string `json:"source_type"`
	SourceID          int64  `json:"source_id"`
	FeeType           string `json:"fee_type"`
	Amount            string `json:"amount"`
	Currency          string `json:"currency"`
	OccurredAt        string `json:"occurred_at"`
	SettlementBatchID int64  `json:"settlement_batch_id"`
	Status            string `json:"status"`
	Note              string `json:"note"`
}

type SettlementBatch struct {
	ID           int64  `json:"id"`
	SettlementNo string `json:"settlement_no"`
	PeriodFrom   string `json:"period_from"`
	PeriodTo     string `json:"period_to"`
	Status       string `json:"status"`
	TotalAmount  string `json:"total_amount"`
	ConfirmedAt  string `json:"confirmed_at"`
	PaidAt       string `json:"paid_at"`
	CreatedAt    string `json:"created_at"`
}

type OrderProgressCounts struct {
	Accepted     int `json:"accepted"`
	InProduction int `json:"in_production"`
	Shipped      int `json:"shipped"`
}

type ServicePage struct {
	ProgressCounts        *OrderProgressCounts             `json:"progress_counts,omitempty"`
	Page                  int                              `json:"page"`
	PageSize              int                              `json:"page_size"`
	HasMore               bool                             `json:"has_more"`
	PriceTableOptions     []salesapp.BeanListVersionOption `json:"price_table_options,omitempty"`
	SelectedPriceTableIDs []int64                          `json:"selected_price_table_ids,omitempty"`
	// MiniappEntryMode    string                 `json:"miniapp_entry_mode"`
	Key                 string                  `json:"key"`
	Title               string                  `json:"title"`
	Capability          string                  `json:"capability"`
	ThemeKey            string                  `json:"theme_key"`
	MiniappEntryMode    string                  `json:"miniapp_entry_mode"`
	CurrentCustomerID   int64                   `json:"current_customer_id"`
	CurrentCustomerName string                  `json:"current_customer_name"`
	Summary             []ServiceMetric         `json:"summary"`
	BeanLists           []BeanListSummary       `json:"bean_lists,omitempty"`
	HasBeanListVersions bool                    `json:"has_customer_bean_list_versions"`
	BeanListVersions    []BeanListVersionOption `json:"bean_list_version_options,omitempty"`
	Products            []ProductSummary        `json:"products,omitempty"`
	Orders              []CustomerOrderSummary  `json:"orders,omitempty"`
	DirectShipBatches   []DirectShipBatch       `json:"direct_ship_batches,omitempty"`
	Inventory           []InventoryItem         `json:"inventory,omitempty"`
	ProcessingRequests  []ProcessingRequest     `json:"processing_requests,omitempty"`
	FeeItems            []FeeItem               `json:"fee_items,omitempty"`
	SettlementBatches   []SettlementBatch       `json:"settlement_batches,omitempty"`
}

type ServicePageQuery struct {
	OrderKind             string
	Progress              string
	OrderID               int64
	Offset                int
	SelectedPriceTableIDs []int64
	CustomerID            int64
	Key                   string
	Limit                 int
	Query                 string
	DateFrom              string
	DateTo                string
	ProcessStatus         string
	PayStatus             string
	ShipStatus            string
}

type ServicePageFilter struct {
	OrderKind             string
	Progress              string
	OrderID               int64
	Page                  int
	PageSize              int
	SelectedPriceTableIDs []int64
	Query                 string
	DateFrom              string
	DateTo                string
	ProcessStatus         string
	PayStatus             string
	ShipStatus            string
}

type CreateDirectShipBatchCommand struct {
	Actor               string `json:"-"`
	CustomerID          int64
	CreatedByMiniUserID int64
	SourceName          string
	TotalRows           int
	Note                string
}

// ProcessingWorkOrderInput identifies one published service offered to the customer.
type ProcessingWorkOrderInput struct {
	DynamicProcessing bool                   `json:"dynamic_processing,omitempty"`
	PlanRevision      string                 `json:"plan_revision,omitempty"`
	PendingRequestID  int64                  `json:"pending_request_id,omitempty"`
	ClosePending      bool                   `json:"close_pending,omitempty"`
	ReplacesRequestID int64                  `json:"replaces_request_id,omitempty"`
	RoastBatch        *RoastInput            `json:"roast_batch,omitempty"`
	ProductID         int64                  `json:"product_id,omitempty"`
	BomSpecID         int64                  `json:"bom_spec_id,omitempty"`
	WorkOrderTypeID   int64                  `json:"work_order_type_id,omitempty"`
	TypeVersionID     int64                  `json:"type_version_id,omitempty"`
	StockSource       *ProcessingStockSource `json:"stock_source,omitempty"`
	Qty               float64                `json:"qty,omitempty"`
}

type CreateProcessingRequestCommand struct {
	// Roles are assigned by the authenticated HTTP route, never by the payload.
	FulfillmentOrder   bool `json:"-"`
	ProductionPlanning bool `json:"-"`
	ManageBatches      bool `json:"-"`
	ProcessingWorkOrderInput
	PricingRequestID    int64 `json:"-"`
	CustomerID          int64
	CreatedByMiniUserID int64
	CreatedBy           string
	IdempotencyKey      string
	Items               []ProcessingRequestItemCommand
	// Legacy scalar fields remain for historical repository/read compatibility.
	// New miniapp writes must use Items.
	InputMaterialID        int64
	InputQtyG              int64
	TargetProductID        int64
	TargetSpecG            int64
	TargetQty              int
	Note                   string
	ExpectedCompletionDate string
}

type ProcessingRequestItemCommand struct {
	StockSource      *ProcessingStockSource `json:"stock_source,omitempty"`
	StockAction      string                 `json:"stock_action,omitempty"`
	OperationStepIDs []int64                `json:"operation_step_ids,omitempty"`
	ProductID        int64                  `json:"product_id"`
	BomSpecID        int64                  `json:"bom_spec_id,omitempty"`
	BomVariantID     int64                  `json:"bom_variant_id,omitempty"`
	SpecG            int64                  `json:"spec_g"`
	Qty              float64                `json:"qty"`
}

// ProcessingCatalogTarget is the authoritative selectable output identity for
// customer processing. Legacy products keep spec_g; cutover products use the
// parent product and the current default-published BOM specification.
type ProcessingCatalogTarget struct {
	Operations    []salesapp.OrderOperationOption `json:"operations,omitempty"`
	ProductID     int64                           `json:"product_id"`
	BomSpecID     int64                           `json:"bom_spec_id,omitempty"`
	BomVariantID  int64                           `json:"bom_variant_id,omitempty"`
	SpecG         int64                           `json:"spec_g,omitempty"`
	SpecName      string                          `json:"spec_name,omitempty"`
	InventoryUnit string                          `json:"inventory_unit,omitempty"`
	IsDefault     bool                            `json:"is_default,omitempty"`
	SortOrder     int                             `json:"sort_order,omitempty"`
}

type CreateFulfillmentOrderCommand struct {
	Actor                 string `json:"-"`
	BeanListPublicationID int64
	CustomerID            int64
	CreatedByMiniUserID   int64
	PortalServiceCode     string
	RecipientName         string
	RecipientPhone        string
	RecipientAddress      string
	RecipientCompany      string
	ProductID             int64
	BomSpecID             int64
	BomVariantID          int64
	InventoryUnit         string
	ProductName           string
	SpecG                 int64
	SalesUnit             string
	Qty                   int64
	UnitPrice             float64
	ShippingAmount        float64
	Note                  string
}

type CapabilityOption struct {
	Code        string         `json:"code"`
	Label       string         `json:"label"`
	Description string         `json:"description,omitempty"`
	Enabled     bool           `json:"enabled"`
	Config      map[string]any `json:"config,omitempty"`
}

type SmallBatchPriceRule struct {
	Enabled     bool    `json:"enabled"`
	ThresholdLB float64 `json:"threshold_lb"`
	TierMinLB   float64 `json:"tier_min_lb"`
	TierMaxLB   float64 `json:"tier_max_lb"`
}

type CapabilityTemplate struct {
	Key               string             `json:"key"`
	ParentTemplateKey string             `json:"parent_template_key,omitempty"`
	Label             string             `json:"label"`
	Description       string             `json:"description,omitempty"`
	ThemeKey          string             `json:"theme_key"`
	MiniappEntryMode  string             `json:"miniapp_entry_mode"`
	ERPRoleCodes      []string           `json:"erp_role_codes"`
	ERPPermissions    []string           `json:"erp_permissions"`
	ERPViewKeys       []string           `json:"erp_view_keys"`
	Capabilities      []CapabilityOption `json:"capabilities"`
	Active            bool               `json:"active"`
	SortOrder         int                `json:"sort_order,omitempty"`
	UpdatedAt         string             `json:"updated_at,omitempty"`
	UpdatedBy         string             `json:"updated_by,omitempty"`
}

type PortalAdminCustomerQuery struct {
	Query string
	Limit int
}

var ErrProcessingPriceTemplateInvalid = errors.New("请选择有效的已发布代加工价目模板")

type ProcessingPriceTemplateOption struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Version int    `json:"version"`
}
type PortalAdminCustomer struct {
	ProcessingPriceTemplateID int64               `json:"processing_price_template_id"`
	ID                        int64               `json:"id"`
	Name                      string              `json:"name"`
	CustomerType              string              `json:"customer_type"`
	Phone                     string              `json:"phone"`
	CompanyName               string              `json:"company_name"`
	DisplayName               string              `json:"display_name"`
	DefaultSenderID           int64               `json:"default_sender_id"`
	PortalEnabled             bool                `json:"portal_enabled"`
	PortalStatus              string              `json:"portal_status"`
	ThemeKey                  string              `json:"theme_key"`
	MiniappEntryMode          string              `json:"miniapp_entry_mode"`
	CapabilityTemplateKey     string              `json:"capability_template_key"`
	BindingCount              int                 `json:"binding_count"`
	ERPBinding                *PortalERPBinding   `json:"erp_binding,omitempty"`
	Warehouses                []CustomerWarehouse `json:"warehouses,omitempty"`
}

type CustomerWarehouse struct {
	Code string `json:"code"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type PortalERPBinding struct {
	CustomerID   int64  `json:"customer_id"`
	EmployeeID   int64  `json:"employee_id"`
	EmployeeName string `json:"employee_name"`
	Phone        string `json:"phone"`
	Role         string `json:"role"`
	Status       string `json:"status"`
	UpdatedBy    string `json:"updated_by,omitempty"`
	UpdatedAt    string `json:"updated_at,omitempty"`
}

type PortalUserBinding struct {
	MiniUserID int64  `json:"mini_user_id"`
	OpenID     string `json:"openid,omitempty"`
	Phone      string `json:"phone"`
	Nickname   string `json:"nickname"`
	Role       string `json:"role"`
	Status     string `json:"status"`
	CreatedAt  string `json:"created_at"`
}

type PortalAdminDetail struct {
	ProcessingPriceTemplates []ProcessingPriceTemplateOption `json:"processing_price_templates,omitempty"`
	Customer                 PortalAdminCustomer             `json:"customer"`
	Bindings                 []PortalUserBinding             `json:"bindings"`
	Capabilities             []CapabilityOption              `json:"capabilities"`
}

type UpdatePortalVisibilityCommand struct {
	ProcessingPriceTemplateID *int64
	CustomerID                int64
	DisplayName               string
	DefaultSenderID           int64
	Enabled                   bool
	ThemeKey                  string
	MiniappEntryMode          string
	CapabilityTemplateKey     string
	Template                  CapabilityTemplate
	Capabilities              []CapabilityOption
	UpdatedBy                 string
}

type ApplyCapabilityTemplateCommand struct {
	CustomerID  int64
	TemplateKey string
	Template    CapabilityTemplate
	UpdatedBy   string
}

type SaveCapabilityTemplateCommand struct {
	Template  CapabilityTemplate
	UpdatedBy string
	ActiveSet bool
}

type CopyCapabilityTemplateCommand struct {
	SourceKey string
	NewKey    string
	Label     string
	UpdatedBy string
}

type UpsertPortalERPBindingCommand struct {
	CustomerID int64
	EmployeeID int64
	Status     string
	UpdatedBy  string
}

func (d PortalAdminDetail) HasCapabilityOption(code string) bool {
	code = strings.TrimSpace(code)
	for _, capability := range d.Capabilities {
		if capability.Code == code {
			return true
		}
	}
	return false
}

func (c CurrentContext) HasCapability(code string) bool {
	code = strings.TrimSpace(code)
	for _, capability := range c.Capabilities {
		if capability.Enabled && capability.Code == code {
			return true
		}
	}
	return false
}

func (c CurrentContext) HasAnyCapability(codes []string) bool {
	for _, code := range codes {
		if c.HasCapability(code) {
			return true
		}
	}
	return false
}

type IdentityProvider interface {
	Resolve(ctx context.Context, code string) (MiniIdentity, error)
}

type PhoneNumberResolver interface {
	ResolvePhoneNumber(ctx context.Context, code string) (MiniPhoneNumber, error)
}

type Repository interface {
	CreateLoginSession(ctx context.Context, cmd CreateLoginSessionCommand) (LoginResult, error)
	CreatePhoneVerifiedLoginSession(ctx context.Context, cmd CreatePhoneVerifiedLoginSessionCommand) (LoginResult, error)
	CreatePasswordLoginSession(ctx context.Context, cmd CreatePasswordLoginSessionCommand) (LoginResult, error)
	CurrentContextByToken(ctx context.Context, token string) (CurrentContext, error)
	SwitchCurrentCustomer(ctx context.Context, token string, customerID int64) (CurrentContext, error)
	LoadServicePage(ctx context.Context, query ServicePageQuery) (ServicePage, error)
	LoadBeanListPublication(ctx context.Context, customerID, publicationID int64) (BeanListSummary, error)
	LoadBeanListPublicationAsset(ctx context.Context, publicationID int64, assetType string) (BeanListPublicationAsset, error)
	SaveBeanListPublicationAsset(ctx context.Context, asset BeanListPublicationAsset, actor string) (BeanListPublicationAsset, error)
	AcknowledgeBeanListPublication(ctx context.Context, customerID, publicationID int64, actor string) error
	LoadResaleBeanListPage(ctx context.Context, customerID int64) (ResaleBeanListPage, error)
	LoadCustomerProductsPage(ctx context.Context, customerID int64) (CustomerProductsPage, error)
	CreateCustomerProductCategory(ctx context.Context, cmd CustomerProductCategoryCommand) (CustomerProductCategory, error)
	UpdateCustomerProductCategory(ctx context.Context, cmd CustomerProductCategoryCommand) (CustomerProductCategory, error)
	DeleteCustomerProductCategory(ctx context.Context, customerID, categoryID int64, actor string) error
	MoveCustomerProductCategory(ctx context.Context, cmd CustomerProductCategoryMoveCommand) (CustomerProductCategory, error)
	AssignCustomerProductCategory(ctx context.Context, cmd CustomerProductCategoryAssignmentCommand) (CustomerProductSummary, error)
	LoadResaleBeanListEditor(ctx context.Context, customerID, sourcePublicationID int64) (ResaleBeanListEditor, error)
	LoadResaleBeanListPublication(ctx context.Context, customerID, publicationID int64) (BeanListSummary, error)
	LoadAuthorizedResaleGradientTemplate(ctx context.Context, customerID, templateID int64) (ResaleGradientTemplate, error)
	ListCustomerResaleBeanListVersions(ctx context.Context, customerID int64, limit int) ([]BeanListSummary, error)
	SaveCustomerResaleBeanListPublication(ctx context.Context, cmd SaveCustomerResaleBeanListPublicationCommand) (BeanListSummary, error)
	ListPortalAdminCustomers(ctx context.Context, query PortalAdminCustomerQuery) ([]PortalAdminCustomer, error)
	PortalAdminDetail(ctx context.Context, customerID int64) (PortalAdminDetail, error)
	UpdatePortalVisibility(ctx context.Context, cmd UpdatePortalVisibilityCommand) (PortalAdminDetail, error)
	ListCapabilityTemplates(ctx context.Context) ([]CapabilityTemplate, error)
	SaveCapabilityTemplate(ctx context.Context, cmd SaveCapabilityTemplateCommand) (CapabilityTemplate, error)
	ApplyCapabilityTemplate(ctx context.Context, cmd ApplyCapabilityTemplateCommand) (PortalAdminDetail, error)
	UpsertPortalERPBinding(ctx context.Context, cmd UpsertPortalERPBindingCommand) (PortalAdminDetail, error)
	ListMallProducts(ctx context.Context) ([]MallProduct, []MallProductOption, error)
	SaveMallProduct(ctx context.Context, cmd SaveMallProductCommand) (MallProduct, error)
	UpdateMallProductImage(ctx context.Context, cmd UpdateMallProductImageCommand) (MallProduct, error)
	LoadMallPage(ctx context.Context, customerID int64) (MallPage, error)
	CustomerOwnsOrder(ctx context.Context, customerID, orderID int64) (bool, error)
	CreateMallOrder(ctx context.Context, cmd CreateMallOrderCommand) (FulfillmentOrder, error)
	CreateDirectShipBatch(ctx context.Context, cmd CreateDirectShipBatchCommand) (DirectShipBatch, error)
	CreateProcessingRequest(ctx context.Context, cmd CreateProcessingRequestCommand) (ProcessingRequest, error)
	CreateFulfillmentOrder(ctx context.Context, cmd CreateFulfillmentOrderCommand) (FulfillmentOrder, error)
}

type Service struct {
	repo     Repository
	identity IdentityProvider
	previews previewSessions
}

type processingRequestPreviewRepository interface {
	PreviewProcessingRequest(context.Context, CreateProcessingRequestCommand) (ProcessingRequestPreview, error)
}

type processingRequestReader interface {
	ListProcessingRequests(context.Context, int64, int) ([]ProcessingRequest, error)
	GetProcessingRequest(context.Context, int64, int64) (ProcessingRequest, error)
}

type processingCatalogRepository interface {
	FilterProcessingCatalogProductIDs(context.Context, int64, []int64) ([]int64, error)
}

type processingBOMSpecCatalogRepository interface {
	ListProcessingCatalogTargets(context.Context, int64, []int64) ([]ProcessingCatalogTarget, error)
}

type customerRecipientAddressRepository interface {
	ListCustomerRecipientAddresses(context.Context, int64, string) ([]CustomerRecipientAddress, error)
	SaveCustomerRecipientAddress(context.Context, SaveCustomerRecipientAddressCommand) (CustomerRecipientAddress, error)
	DeleteCustomerRecipientAddress(context.Context, DeleteCustomerRecipientAddressCommand) error
}

func NewService(repo Repository, identity IdentityProvider) *Service {
	return &Service{repo: repo, identity: identity}
}

func (s *Service) Login(ctx context.Context, cmd LoginCommand) (LoginResult, error) {
	code := strings.TrimSpace(cmd.Code)
	if code == "" {
		return LoginResult{}, fmt.Errorf("code required")
	}
	if s.repo == nil {
		return LoginResult{}, fmt.Errorf("repository required")
	}
	if s.identity == nil {
		return LoginResult{}, fmt.Errorf("identity provider required")
	}
	identity, err := s.identity.Resolve(ctx, code)
	if err != nil {
		return LoginResult{}, err
	}
	identity.OpenID = strings.TrimSpace(identity.OpenID)
	if identity.OpenID == "" {
		return LoginResult{}, fmt.Errorf("openid required")
	}
	mode := strings.TrimSpace(cmd.Mode)
	var result LoginResult
	switch mode {
	case "", "wechat":
		result, err = s.repo.CreateLoginSession(ctx, CreateLoginSessionCommand{
			OpenID:   identity.OpenID,
			UnionID:  strings.TrimSpace(identity.UnionID),
			Phone:    strings.TrimSpace(cmd.Phone),
			Nickname: strings.TrimSpace(cmd.Nickname),
		})
	case "phone_verify", "register", "phone_identify":
		if mode == "register" && !ValidRegistrationNickname(cmd.Nickname) {
			return LoginResult{}, fmt.Errorf("请填写 1 至 32 字的昵称")
		}
		phoneResolver, ok := s.identity.(PhoneNumberResolver)
		if !ok {
			return LoginResult{}, fmt.Errorf("phone verification unavailable")
		}
		phoneCode := strings.TrimSpace(cmd.PhoneCode)
		if phoneCode == "" {
			return LoginResult{}, fmt.Errorf("phone_code required")
		}
		var phoneNumber MiniPhoneNumber
		phoneNumber, err = phoneResolver.ResolvePhoneNumber(ctx, phoneCode)
		if err != nil {
			return LoginResult{}, err
		}
		phone := normalizeVerifiedMiniPhone(phoneNumber)
		if phone == "" {
			return LoginResult{}, fmt.Errorf("phone required")
		}
		result, err = s.repo.CreatePhoneVerifiedLoginSession(ctx, CreatePhoneVerifiedLoginSessionCommand{
			Registration: mode == "register" || mode == "phone_identify", Identify: mode == "phone_identify", CredentialHash: PhoneCredentialHash(phoneCode),
			OpenID:   identity.OpenID,
			UnionID:  strings.TrimSpace(identity.UnionID),
			Phone:    phone,
			Nickname: strings.TrimSpace(cmd.Nickname),
		})
	default:
		return LoginResult{}, fmt.Errorf("login mode invalid")
	}
	if err != nil {
		return LoginResult{}, err
	}
	return normalizeLoginResult(result), nil
}

var explicitInternationalPhone = regexp.MustCompile(`^\+[1-9][0-9]{1,14}$`)

// Non-mainland numbers must retain a verified country prefix: a bare national
// number from another country must never match a mainland customer account.
func normalizeVerifiedMiniPhone(number MiniPhoneNumber) string {
	full := strings.TrimSpace(number.PhoneNumber)
	pure := strings.TrimSpace(number.PurePhoneNumber)
	country := strings.TrimPrefix(strings.TrimSpace(number.CountryCode), "+")
	if country == "86" {
		if pure != "" {
			return pure
		}
		return strings.TrimPrefix(full, "+86")
	}
	if country != "" {
		if pure != "" {
			return "+" + country + pure
		}
		if strings.HasPrefix(full, "+"+country) {
			return full
		}
		return ""
	}
	// An absent country code is ambiguous unless the full number itself has
	// an explicit international prefix. Never treat an unqualified number as
	// a local account identifier merely because its digits happen to match.
	if !explicitInternationalPhone.MatchString(full) {
		return ""
	}
	if strings.HasPrefix(full, "+86") && len(full) > len("+86") {
		return strings.TrimPrefix(full, "+86")
	}
	return full
}

func (s *Service) LoginWithPassword(ctx context.Context, cmd PasswordLoginCommand) (LoginResult, error) {
	login := strings.TrimSpace(cmd.Login)
	if login == "" {
		return LoginResult{}, fmt.Errorf("login required")
	}
	password := strings.TrimSpace(cmd.Password)
	if password == "" {
		return LoginResult{}, fmt.Errorf("password required")
	}
	if s.repo == nil {
		return LoginResult{}, fmt.Errorf("repository required")
	}
	result, err := s.repo.CreatePasswordLoginSession(ctx, CreatePasswordLoginSessionCommand{
		Login:    login,
		Password: password,
	})
	if err != nil {
		return LoginResult{}, err
	}
	return normalizeLoginResult(result), nil
}

func (s *Service) Me(ctx context.Context, token string) (CurrentContext, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return CurrentContext{}, fmt.Errorf("mini token required")
	}
	if s.repo == nil {
		return CurrentContext{}, fmt.Errorf("repository required")
	}
	if IsAdminPreviewToken(token) {
		return s.previewContext(ctx, token)
	}
	if s.employeeSessionRevoked(token) {
		return CurrentContext{}, ErrMiniSessionNotFound
	}
	current, err := s.repo.CurrentContextByToken(ctx, token)
	if err != nil {
		return CurrentContext{}, err
	}
	if s.employeeSessionRevoked(token) {
		return CurrentContext{}, ErrMiniSessionNotFound
	}
	if current.CurrentCustomerID > 0 && current.AccountType != "employee" {
		if modes, ok := s.repo.(interface {
			FulfillmentModes(context.Context, int64) ([]string, error)
		}); ok {
			current.FulfillmentModes, err = modes.FulfillmentModes(ctx, current.CurrentCustomerID)
			if err != nil {
				return CurrentContext{}, err
			}
		}
		current.Capabilities = ApplyFulfillmentCapabilityDependencies(current.Capabilities, current.FulfillmentModes)
	}
	return normalizeCurrentContext(current), nil
}

func (s *Service) ListRecipientAddresses(ctx context.Context, token string) ([]CustomerRecipientAddress, error) {
	current, err := s.Me(ctx, token)
	if err != nil {
		return nil, err
	}
	return s.ListRecipientAddressesForCustomer(ctx, current.CurrentCustomerID, "")
}

func (s *Service) SaveRecipientAddress(ctx context.Context, token string, cmd SaveCustomerRecipientAddressCommand) (CustomerRecipientAddress, error) {
	current, err := s.requireCustomerWrite(ctx, token)
	if err != nil {
		return CustomerRecipientAddress{}, err
	}
	cmd.CustomerID = current.CurrentCustomerID
	cmd.Actor = current.CustomerActor(fmt.Sprintf("mini-user:%d", current.MiniUserID))
	return s.SaveRecipientAddressForCustomer(ctx, cmd)
}

func (s *Service) DeleteRecipientAddress(ctx context.Context, token string, addressID, expectedRevision int64) error {
	current, err := s.requireCustomerWrite(ctx, token)
	if err != nil {
		return err
	}
	return s.DeleteRecipientAddressForCustomer(ctx, DeleteCustomerRecipientAddressCommand{ID: addressID, CustomerID: current.CurrentCustomerID, ExpectedRevision: expectedRevision, Actor: current.CustomerActor(fmt.Sprintf("mini-user:%d", current.MiniUserID))})
}

func (s *Service) ListRecipientAddressesForCustomer(ctx context.Context, customerID int64, search string) ([]CustomerRecipientAddress, error) {
	if customerID <= 0 {
		return nil, fmt.Errorf("customer required")
	}
	repo, ok := s.repo.(customerRecipientAddressRepository)
	if !ok {
		return []CustomerRecipientAddress{}, nil
	}
	return repo.ListCustomerRecipientAddresses(ctx, customerID, strings.TrimSpace(search))
}

func (s *Service) SaveRecipientAddressForCustomer(ctx context.Context, cmd SaveCustomerRecipientAddressCommand) (CustomerRecipientAddress, error) {
	cmd.RecipientName = strings.TrimSpace(cmd.RecipientName)
	cmd.Phone = strings.TrimSpace(cmd.Phone)
	cmd.Company = strings.TrimSpace(cmd.Company)
	cmd.Province = strings.TrimSpace(cmd.Province)
	cmd.City = strings.TrimSpace(cmd.City)
	cmd.District = strings.TrimSpace(cmd.District)
	cmd.DetailAddress = strings.TrimSpace(cmd.DetailAddress)
	cmd.Actor = strings.TrimSpace(cmd.Actor)
	if cmd.CustomerID <= 0 {
		return CustomerRecipientAddress{}, fmt.Errorf("customer required")
	}
	if cmd.RecipientName == "" {
		return CustomerRecipientAddress{}, fmt.Errorf("recipient_name required")
	}
	if cmd.Phone == "" {
		return CustomerRecipientAddress{}, fmt.Errorf("phone required")
	}
	if cmd.DetailAddress == "" {
		return CustomerRecipientAddress{}, fmt.Errorf("detail_address required")
	}
	if cmd.Actor == "" {
		return CustomerRecipientAddress{}, fmt.Errorf("actor required")
	}
	if cmd.ID > 0 && cmd.ExpectedRevision <= 0 {
		return CustomerRecipientAddress{}, fmt.Errorf("expected_revision required")
	}
	repo, ok := s.repo.(customerRecipientAddressRepository)
	if !ok {
		return CustomerRecipientAddress{}, fmt.Errorf("recipient address repository required")
	}
	return repo.SaveCustomerRecipientAddress(ctx, cmd)
}

func (s *Service) DeleteRecipientAddressForCustomer(ctx context.Context, cmd DeleteCustomerRecipientAddressCommand) error {
	cmd.Actor = strings.TrimSpace(cmd.Actor)
	if cmd.CustomerID <= 0 || cmd.ID <= 0 {
		return fmt.Errorf("customer and address required")
	}
	if cmd.ExpectedRevision <= 0 {
		return fmt.Errorf("expected_revision required")
	}
	if cmd.Actor == "" {
		return fmt.Errorf("actor required")
	}
	repo, ok := s.repo.(customerRecipientAddressRepository)
	if !ok {
		return fmt.Errorf("recipient address repository required")
	}
	return repo.DeleteCustomerRecipientAddress(ctx, cmd)
}

func (s *Service) SwitchCurrentCustomer(ctx context.Context, token string, customerID int64) (CurrentContext, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return CurrentContext{}, fmt.Errorf("mini token required")
	}
	if customerID <= 0 {
		return CurrentContext{}, fmt.Errorf("customer required")
	}
	if s.repo == nil {
		return CurrentContext{}, fmt.Errorf("repository required")
	}
	if IsAdminPreviewToken(token) {
		return CurrentContext{}, ErrAdminPreviewDenied
	}
	current, err := s.repo.SwitchCurrentCustomer(ctx, token, customerID)
	if err != nil {
		return CurrentContext{}, err
	}
	s.setProcessingPriceTableHint(ctx, &current)
	return normalizeCurrentContext(current), nil
}

func (s *Service) EnsureOrderAccess(ctx context.Context, token string, orderID int64) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return fmt.Errorf("mini token required")
	}
	if orderID <= 0 {
		return fmt.Errorf("order required")
	}
	if s.repo == nil {
		return fmt.Errorf("repository required")
	}
	current, err := s.Me(ctx, token)
	if err != nil {
		return err
	}
	if current.CurrentCustomerID <= 0 {
		return ErrCustomerBindingNotFound
	}
	ok, err := s.repo.CustomerOwnsOrder(ctx, current.CurrentCustomerID, orderID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrCustomerBindingNotFound
	}
	return nil
}

func (s *Service) GetServicePage(ctx context.Context, token, key string, filter ServicePageFilter) (ServicePage, error) {
	def, err := serviceDefinition(key)
	if err != nil {
		return ServicePage{}, err
	}
	current, err := s.Me(ctx, token)
	if err != nil {
		return ServicePage{}, err
	}
	if current.CurrentCustomerID <= 0 {
		return ServicePage{}, ErrCustomerBindingNotFound
	}
	if def.key == ServiceKeyBeanList && (!current.HasCapability(CapabilityProductOrder) || !current.HasCapability(CapabilityBeanList)) {
		return ServicePage{}, ErrCapabilityNotEnabled
	}
	if def.key != ServiceKeyBeanList && !current.HasAnyCapability(def.capabilities) {
		page := emptyServicePage(def, current)
		page.Summary = serviceSummary(page)
		return page, nil
	}
	filter = normalizeServicePageFilter(filter)
	limit := 20
	if def.key == ServiceKeyProductOrder {
		// The spot-order picker has no pagination. A BOM specification group can
		// contain many variants, so the service page must return the complete
		// practical catalog instead of reusing the order-history page size.
		limit = 500
	} else if serviceKeyContainsOrders(def.key) {
		limit = 50
	} else if def.key == ServiceKeySettlement {
		limit = 200
	}
	pageNo := filter.Page
	if pageNo < 1 {
		pageNo = 1
	}
	if pageNo > 100000 {
		return ServicePage{}, fmt.Errorf("page out of range")
	}
	if def.key == ServiceKeyOrders && filter.PageSize > 0 {
		limit = filter.PageSize
		if limit > 50 {
			limit = 50
		}
	}
	offset := 0
	if def.key == ServiceKeyOrders {
		offset = (pageNo - 1) * limit
	}
	page, err := s.repo.LoadServicePage(ctx, ServicePageQuery{
		OrderKind: filter.OrderKind, Progress: filter.Progress,
		OrderID:               filter.OrderID,
		Offset:                offset,
		SelectedPriceTableIDs: filter.SelectedPriceTableIDs,
		CustomerID:            current.CurrentCustomerID,
		Key:                   def.key,
		Limit:                 limit,
		Query:                 filter.Query,
		DateFrom:              filter.DateFrom,
		DateTo:                filter.DateTo,
		ProcessStatus:         filter.ProcessStatus,
		PayStatus:             filter.PayStatus,
		ShipStatus:            filter.ShipStatus,
	})
	if err != nil {
		return ServicePage{}, err
	}
	if def.key == ServiceKeyOrders {
		page.Page = pageNo
		page.PageSize = limit
	}
	page.Key = def.key
	page.Title = def.title
	page.Capability = def.capability
	page.ThemeKey = NormalizePortalThemeKey(current.ThemeKey)
	page.MiniappEntryMode = NormalizeMiniappEntryMode(current.MiniappEntryMode)
	page.CurrentCustomerID = current.CurrentCustomerID
	page.CurrentCustomerName = current.CurrentCustomerName
	page.Summary = serviceSummary(page)
	return page, nil
}

func emptyServicePage(def serviceDef, current CurrentContext) ServicePage {
	return ServicePage{
		Key:                 def.key,
		Title:               def.title,
		Capability:          def.capability,
		ThemeKey:            NormalizePortalThemeKey(current.ThemeKey),
		MiniappEntryMode:    NormalizeMiniappEntryMode(current.MiniappEntryMode),
		CurrentCustomerID:   current.CurrentCustomerID,
		CurrentCustomerName: current.CurrentCustomerName,
	}
}

func (s *Service) GetBeanListPublication(ctx context.Context, token string, publicationID int64) (BeanListSummary, error) {
	row, _, err := s.beanListPublicationContext(ctx, token, publicationID)
	return row, err
}

func (s *Service) beanListPublicationContext(ctx context.Context, token string, publicationID int64) (BeanListSummary, CurrentContext, error) {
	if publicationID <= 0 {
		return BeanListSummary{}, CurrentContext{}, fmt.Errorf("bean_list required")
	}
	current, err := s.requireCustomerProductWorkspace(ctx, token)
	if err != nil {
		return BeanListSummary{}, CurrentContext{}, err
	}
	row, err := s.repo.LoadBeanListPublication(ctx, current.CurrentCustomerID, publicationID)
	return row, current, err
}

func (s *Service) GetBeanListPublicationPDF(ctx context.Context, token string, publicationID int64, render func(BeanListSummary) ([]byte, error)) (BeanListSummary, []byte, error) {
	return s.getBeanListPublicationAsset(ctx, token, publicationID, "pdf", "application/pdf", render)
}

func (s *Service) GetBeanListPublicationPNG(ctx context.Context, token string, publicationID int64, render func(BeanListSummary) ([]byte, error)) (BeanListSummary, []byte, error) {
	return s.getBeanListPublicationAsset(ctx, token, publicationID, "png", "image/png", render)
}

func (s *Service) getBeanListPublicationAsset(ctx context.Context, token string, publicationID int64, assetType, contentType string, render func(BeanListSummary) ([]byte, error)) (BeanListSummary, []byte, error) {
	if render == nil {
		return BeanListSummary{}, nil, fmt.Errorf("bean list renderer required")
	}
	row, current, err := s.beanListPublicationContext(ctx, token, publicationID)
	if err != nil {
		return BeanListSummary{}, nil, err
	}
	if s.repo == nil {
		return BeanListSummary{}, nil, fmt.Errorf("repository required")
	}
	if assetType == "png" && row.SpecPricingGroup {
		assetType = "png-spec-v2"
	}
	if asset, err := s.repo.LoadBeanListPublicationAsset(ctx, row.ID, assetType); err == nil && len(asset.Payload) > 0 && (strings.TrimSpace(asset.CacheKey) == "" || strings.TrimSpace(asset.CacheKey) == row.CacheKey) {
		return row, asset.Payload, nil
	}
	body, err := render(row)
	if err != nil {
		return BeanListSummary{}, nil, err
	}
	if len(body) == 0 {
		return BeanListSummary{}, nil, fmt.Errorf("bean list asset is empty")
	}
	asset, err := s.repo.SaveBeanListPublicationAsset(ctx, BeanListPublicationAsset{
		PublicationID: row.ID,
		AssetType:     assetType,
		ContentType:   contentType,
		CacheKey:      row.CacheKey,
		Payload:       body,
	}, current.CustomerActor("miniapp"))
	if err != nil {
		return BeanListSummary{}, nil, err
	}
	return row, asset.Payload, nil
}

func (s *Service) AcknowledgeBeanListPublication(ctx context.Context, token string, publicationID int64) error {
	if publicationID <= 0 {
		return fmt.Errorf("bean_list required")
	}
	current, err := s.requireCustomerWrite(ctx, token, CapabilityProductOrder, CapabilityBeanList)
	if err != nil {
		return err
	}
	if current.CurrentCustomerID <= 0 {
		return ErrCustomerBindingNotFound
	}
	if s.repo == nil {
		return fmt.Errorf("repository required")
	}
	return s.repo.AcknowledgeBeanListPublication(ctx, current.CurrentCustomerID, publicationID, current.CustomerActor("miniapp"))
}

func (s *Service) GetResaleBeanLists(ctx context.Context, token string) (ResaleBeanListPage, error) {
	current, err := s.requireCustomerProductWorkspace(ctx, token)
	if err != nil {
		return ResaleBeanListPage{}, err
	}
	if s.repo == nil {
		return ResaleBeanListPage{}, fmt.Errorf("repository required")
	}
	page, err := s.repo.LoadResaleBeanListPage(ctx, current.CurrentCustomerID)
	if err != nil {
		return ResaleBeanListPage{}, err
	}
	page.CurrentCustomerID = current.CurrentCustomerID
	page.CurrentCustomerName = current.CurrentCustomerName
	return page, nil
}

func (s *Service) GetCustomerProducts(ctx context.Context, token string) (CustomerProductsPage, error) {
	current, err := s.requireCustomerProductWorkspace(ctx, token)
	if err != nil {
		return CustomerProductsPage{}, err
	}
	if s.repo == nil {
		return CustomerProductsPage{}, fmt.Errorf("repository required")
	}
	page, err := s.repo.LoadCustomerProductsPage(ctx, current.CurrentCustomerID)
	if err != nil {
		return CustomerProductsPage{}, err
	}
	page.CurrentCustomerID = current.CurrentCustomerID
	page.CurrentCustomerName = current.CurrentCustomerName
	return page, nil
}

func (s *Service) CreateCustomerProductCategory(ctx context.Context, token string, cmd CustomerProductCategoryCommand) (CustomerProductCategory, error) {
	current, err := s.requireCustomerWrite(ctx, token, CapabilityProductOrder, CapabilityBeanList)
	if err != nil {
		return CustomerProductCategory{}, err
	}
	if strings.TrimSpace(cmd.Name) == "" {
		return CustomerProductCategory{}, fmt.Errorf("category name required")
	}
	if s.repo == nil {
		return CustomerProductCategory{}, fmt.Errorf("repository required")
	}
	cmd.CustomerID = current.CurrentCustomerID
	cmd.Actor = current.CustomerActor("miniapp")
	return s.repo.CreateCustomerProductCategory(ctx, cmd)
}

func (s *Service) UpdateCustomerProductCategory(ctx context.Context, token string, categoryID int64, cmd CustomerProductCategoryCommand) (CustomerProductCategory, error) {
	if categoryID <= 0 {
		return CustomerProductCategory{}, fmt.Errorf("category required")
	}
	current, err := s.requireCustomerWrite(ctx, token, CapabilityProductOrder, CapabilityBeanList)
	if err != nil {
		return CustomerProductCategory{}, err
	}
	if strings.TrimSpace(cmd.Name) == "" {
		return CustomerProductCategory{}, fmt.Errorf("category name required")
	}
	if s.repo == nil {
		return CustomerProductCategory{}, fmt.Errorf("repository required")
	}
	cmd.ID = categoryID
	cmd.CustomerID = current.CurrentCustomerID
	cmd.Actor = current.CustomerActor("miniapp")
	return s.repo.UpdateCustomerProductCategory(ctx, cmd)
}

func (s *Service) DeleteCustomerProductCategory(ctx context.Context, token string, categoryID int64) error {
	if categoryID <= 0 {
		return fmt.Errorf("category required")
	}
	current, err := s.requireCustomerWrite(ctx, token, CapabilityProductOrder, CapabilityBeanList)
	if err != nil {
		return err
	}
	if s.repo == nil {
		return fmt.Errorf("repository required")
	}
	return s.repo.DeleteCustomerProductCategory(ctx, current.CurrentCustomerID, categoryID, current.CustomerActor("miniapp"))
}

func (s *Service) MoveCustomerProductCategory(ctx context.Context, token string, categoryID int64, cmd CustomerProductCategoryMoveCommand) (CustomerProductCategory, error) {
	if categoryID <= 0 {
		return CustomerProductCategory{}, fmt.Errorf("category required")
	}
	current, err := s.requireCustomerWrite(ctx, token, CapabilityProductOrder, CapabilityBeanList)
	if err != nil {
		return CustomerProductCategory{}, err
	}
	if s.repo == nil {
		return CustomerProductCategory{}, fmt.Errorf("repository required")
	}
	cmd.ID = categoryID
	cmd.CustomerID = current.CurrentCustomerID
	cmd.Actor = current.CustomerActor("miniapp")
	return s.repo.MoveCustomerProductCategory(ctx, cmd)
}

func (s *Service) AssignCustomerProductCategory(ctx context.Context, token string, productID int64, cmd CustomerProductCategoryAssignmentCommand) (CustomerProductSummary, error) {
	if productID <= 0 {
		return CustomerProductSummary{}, fmt.Errorf("product required")
	}
	current, err := s.requireCustomerWrite(ctx, token, CapabilityProductOrder, CapabilityBeanList)
	if err != nil {
		return CustomerProductSummary{}, err
	}
	if s.repo == nil {
		return CustomerProductSummary{}, fmt.Errorf("repository required")
	}
	cmd.ProductID = productID
	cmd.CustomerID = current.CurrentCustomerID
	cmd.Actor = current.CustomerActor("miniapp")
	return s.repo.AssignCustomerProductCategory(ctx, cmd)
}

func (s *Service) GetResaleBeanListEditor(ctx context.Context, token string, sourcePublicationID int64) (ResaleBeanListEditor, error) {
	if sourcePublicationID <= 0 {
		return ResaleBeanListEditor{}, fmt.Errorf("source_publication_id required")
	}
	current, err := s.requireCustomerProductWorkspace(ctx, token)
	if err != nil {
		return ResaleBeanListEditor{}, err
	}
	if s.repo == nil {
		return ResaleBeanListEditor{}, fmt.Errorf("repository required")
	}
	editor, err := s.repo.LoadResaleBeanListEditor(ctx, current.CurrentCustomerID, sourcePublicationID)
	if err != nil {
		return ResaleBeanListEditor{}, err
	}
	if editor.Source.ID <= 0 {
		return ResaleBeanListEditor{}, ErrBeanListPublicationNotFound
	}
	if editor.PriceSource.ID <= 0 {
		editor.PriceSource = editor.Source
	}
	if strings.TrimSpace(editor.CopySourceType) == "" {
		editor.CopySourceType = "factory_supply"
	}
	if strings.TrimSpace(editor.NextVersionNo) == "" {
		versions, err := s.repo.ListCustomerResaleBeanListVersions(ctx, current.CurrentCustomerID, 100)
		if err != nil {
			return ResaleBeanListEditor{}, err
		}
		editor.NextVersionNo = nextResaleBeanListVersion(versions)
	}
	return editor, nil
}

func (s *Service) SaveResaleBeanListDraft(ctx context.Context, token string, cmd ResaleBeanListCommand) (BeanListSummary, error) {
	return s.saveResaleBeanList(ctx, token, cmd, "draft")
}

func (s *Service) PublishResaleBeanList(ctx context.Context, token string, cmd ResaleBeanListCommand) (BeanListSummary, error) {
	return s.saveResaleBeanList(ctx, token, cmd, "published")
}

func (s *Service) saveResaleBeanList(ctx context.Context, token string, cmd ResaleBeanListCommand, status string) (BeanListSummary, error) {
	if cmd.SourcePublicationID <= 0 {
		return BeanListSummary{}, fmt.Errorf("source_publication_id required")
	}
	current, err := s.requireCustomerWrite(ctx, token, CapabilityProductOrder, CapabilityBeanList)
	if err != nil {
		return BeanListSummary{}, err
	}
	if s.repo == nil {
		return BeanListSummary{}, fmt.Errorf("repository required")
	}
	editor, err := s.repo.LoadResaleBeanListEditor(ctx, current.CurrentCustomerID, cmd.SourcePublicationID)
	if err != nil {
		return BeanListSummary{}, err
	}
	source := editor.Source
	if source.ID <= 0 {
		return BeanListSummary{}, ErrBeanListPublicationNotFound
	}
	priceSource := editor.PriceSource
	if priceSource.ID <= 0 {
		priceSource = source
	}
	var template ResaleGradientTemplate
	if cmd.GradientTemplateID > 0 {
		template, err = s.repo.LoadAuthorizedResaleGradientTemplate(ctx, current.CurrentCustomerID, cmd.GradientTemplateID)
		if err != nil {
			return BeanListSummary{}, err
		}
		if template.ID <= 0 {
			return BeanListSummary{}, ErrResaleGradientTemplateNotFound
		}
	}
	version := strings.TrimSpace(cmd.VersionNo)
	if version == "" {
		version = strings.TrimSpace(editor.NextVersionNo)
	}
	if version == "" {
		versions, err := s.repo.ListCustomerResaleBeanListVersions(ctx, current.CurrentCustomerID, 100)
		if err != nil {
			return BeanListSummary{}, err
		}
		version = nextResaleBeanListVersion(versions)
	}
	config := resaleBeanListConfig(source, current, cmd)
	content, err := buildResaleBeanListContent(source, priceSource, cmd, template, config)
	if err != nil {
		return BeanListSummary{}, err
	}
	return s.repo.SaveCustomerResaleBeanListPublication(ctx, SaveCustomerResaleBeanListPublicationCommand{
		PublicationPurpose:       "customer_resale",
		Status:                   normalizeResaleBeanListStatus(status),
		CustomerID:               current.CurrentCustomerID,
		ListType:                 source.ListType,
		VersionNo:                version,
		PriceSourcePublicationID: priceSource.ID,
		StyleSourcePublicationID: source.ID,
		SourceVersionNo:          priceSource.VersionNo,
		Config:                   config,
		Content:                  content,
		Changelog:                strings.TrimSpace(cmd.Changelog),
		Actor:                    current.CustomerActor("miniapp"),
	})
}

func (s *Service) GetResaleBeanListPublicationPDF(ctx context.Context, token string, publicationID int64, render func(BeanListSummary) ([]byte, error)) (BeanListSummary, []byte, error) {
	return s.getResaleBeanListPublicationAsset(ctx, token, publicationID, "pdf", "application/pdf", render)
}

func (s *Service) GetResaleBeanListPublicationPNG(ctx context.Context, token string, publicationID int64, render func(BeanListSummary) ([]byte, error)) (BeanListSummary, []byte, error) {
	return s.getResaleBeanListPublicationAsset(ctx, token, publicationID, "png", "image/png", render)
}

func (s *Service) getResaleBeanListPublicationAsset(ctx context.Context, token string, publicationID int64, assetType, contentType string, render func(BeanListSummary) ([]byte, error)) (BeanListSummary, []byte, error) {
	if publicationID <= 0 {
		return BeanListSummary{}, nil, fmt.Errorf("bean_list required")
	}
	if render == nil {
		return BeanListSummary{}, nil, fmt.Errorf("bean list renderer required")
	}
	current, err := s.requireCustomerProductWorkspace(ctx, token)
	if err != nil {
		return BeanListSummary{}, nil, err
	}
	if s.repo == nil {
		return BeanListSummary{}, nil, fmt.Errorf("repository required")
	}
	row, err := s.repo.LoadResaleBeanListPublication(ctx, current.CurrentCustomerID, publicationID)
	if err != nil {
		return BeanListSummary{}, nil, err
	}
	if asset, err := s.repo.LoadBeanListPublicationAsset(ctx, row.ID, assetType); err == nil && len(asset.Payload) > 0 && (strings.TrimSpace(asset.CacheKey) == "" || strings.TrimSpace(asset.CacheKey) == row.CacheKey) {
		return row, asset.Payload, nil
	}
	body, err := render(row)
	if err != nil {
		return BeanListSummary{}, nil, err
	}
	if len(body) == 0 {
		return BeanListSummary{}, nil, fmt.Errorf("bean list asset is empty")
	}
	asset, err := s.repo.SaveBeanListPublicationAsset(ctx, BeanListPublicationAsset{
		PublicationID: row.ID,
		AssetType:     assetType,
		ContentType:   contentType,
		CacheKey:      row.CacheKey,
		Payload:       body,
	}, current.CustomerActor("miniapp"))
	if err != nil {
		return BeanListSummary{}, nil, err
	}
	return row, asset.Payload, nil
}

func normalizeResaleBeanListStatus(status string) string {
	if strings.TrimSpace(status) == "draft" {
		return "draft"
	}
	return "published"
}

func nextResaleBeanListVersion(rows []BeanListSummary) string {
	maxVersion := 0
	for _, row := range rows {
		text := strings.TrimSpace(row.VersionNo)
		if len(text) >= 2 && (text[0] == 'V' || text[0] == 'v') {
			if n, err := strconv.Atoi(strings.TrimSpace(text[1:])); err == nil && n > maxVersion {
				maxVersion = n
			}
		}
	}
	return fmt.Sprintf("V%d", maxVersion+1)
}

func resaleBeanListConfig(source BeanListSummary, current CurrentContext, cmd ResaleBeanListCommand) map[string]any {
	config := map[string]any{}
	for key, value := range cmd.Config {
		config[key] = value
	}
	brandName := stringValue(config["brandName"])
	if brandName == "" {
		brandName = strings.TrimSpace(source.BrandName)
	}
	if brandName == "" {
		brandName = strings.TrimSpace(current.CurrentCustomerName)
	}
	if brandName == "" {
		brandName = "我的品牌"
	}
	config["brandName"] = brandName
	if stringValue(config["brandIntro"]) == "" && strings.TrimSpace(source.BrandIntro) != "" {
		config["brandIntro"] = strings.TrimSpace(source.BrandIntro)
	}
	if _, ok := config["showVersion"]; !ok {
		config["showVersion"] = true
	}
	if _, ok := config["showChangelog"]; !ok {
		config["showChangelog"] = true
	}
	if _, ok := config["showCategoryNumbers"]; !ok {
		config["showCategoryNumbers"] = source.ShowCategoryNumbers
	}
	if stringValue(config["layoutStyle"]) == "" {
		style := strings.TrimSpace(source.LayoutStyle)
		if style == "" {
			style = "card"
		}
		config["layoutStyle"] = style
	}
	if numberValue(config["cardsPerRow"]) <= 0 && source.CardsPerRow > 0 {
		config["cardsPerRow"] = source.CardsPerRow
	}
	if stringValue(config["backgroundColor"]) == "" && strings.TrimSpace(source.BackgroundColor) != "" {
		config["backgroundColor"] = strings.TrimSpace(source.BackgroundColor)
	}
	if stringValue(config["fontColor"]) == "" && strings.TrimSpace(source.FontColor) != "" {
		config["fontColor"] = strings.TrimSpace(source.FontColor)
	}
	if stringValue(config["backgroundImage"]) == "" && strings.TrimSpace(source.BackgroundImage) != "" {
		config["backgroundImage"] = strings.TrimSpace(source.BackgroundImage)
	}
	if stringValue(config["logoImage"]) == "" && strings.TrimSpace(source.LogoImage) != "" {
		config["logoImage"] = strings.TrimSpace(source.LogoImage)
	}
	if stringValue(config["changelog"]) == "" && strings.TrimSpace(cmd.Changelog) != "" {
		config["changelog"] = strings.TrimSpace(cmd.Changelog)
	}
	return config
}

func buildResaleBeanListContent(source BeanListSummary, priceSource BeanListSummary, cmd ResaleBeanListCommand, template ResaleGradientTemplate, config map[string]any) (map[string]any, error) {
	selected := resaleSelectedItemSet(cmd.SelectedItemCodes)
	overrides := resaleItemOverrides(cmd.ItemOverrides)
	priceItems := resaleBeanListItemsByKey(priceSource)
	brandName := stringValue(config["brandName"])
	content := map[string]any{
		"title":              brandName + "销售豆单",
		"subtitle":           source.Subtitle,
		"source_id":          source.ID,
		"sourceVersion":      source.VersionNo,
		"priceSourceId":      priceSource.ID,
		"priceSourceVersion": priceSource.VersionNo,
	}
	draftGroups := resaleBeanListDraftGroups(source, cmd.CategoryDrafts)
	groups := make([]any, 0, len(draftGroups))
	total := 0
	for _, sourceGroup := range draftGroups {
		group := map[string]any{
			"category":     sourceGroup.Category,
			"showCategory": sourceGroup.ShowCategory,
			"collapsed":    sourceGroup.Collapsed,
		}
		items := make([]any, 0, len(sourceGroup.Items))
		for _, sourceItem := range sourceGroup.Items {
			key := resaleBeanListItemKey(sourceItem)
			if len(selected) > 0 && !selected[key] {
				continue
			}
			itemOverride := overrides[key]
			priceItem := priceItems[key]
			if strings.TrimSpace(resaleBeanListItemKey(priceItem)) == "" {
				priceItem = sourceItem
			}
			item, err := resaleBeanListContentItem(sourceItem, priceItem, itemOverride, cmd.PriceRule, template)
			if err != nil {
				return nil, err
			}
			items = append(items, item)
			total++
		}
		if len(items) > 0 {
			group["items"] = items
			groups = append(groups, group)
		}
	}
	if total == 0 {
		return nil, fmt.Errorf("selected products required")
	}
	content["groups"] = groups
	content["totalItems"] = total
	return content, nil
}

type resaleBeanListDraftGroup struct {
	Category     string
	ShowCategory bool
	Collapsed    bool
	Items        []BeanListProductSummary
}

func resaleBeanListDraftGroups(source BeanListSummary, drafts []ResaleBeanListCategoryDraft) []resaleBeanListDraftGroup {
	if len(drafts) == 0 {
		out := make([]resaleBeanListDraftGroup, 0, len(source.Groups))
		for _, group := range source.Groups {
			out = append(out, resaleBeanListDraftGroup{
				Category:     group.Category,
				ShowCategory: group.ShowCategory,
				Items:        group.Items,
			})
		}
		return out
	}
	sourceItems := resaleBeanListItemsByKey(source)
	sourceGroups := resaleBeanListSourceGroupsByCategory(source)
	out := make([]resaleBeanListDraftGroup, 0, len(drafts)+len(source.Groups))
	seen := map[string]bool{}
	for _, draft := range drafts {
		if draft.Deleted {
			continue
		}
		name := strings.TrimSpace(draft.Name)
		sourceCategory := strings.TrimSpace(draft.SourceCategory)
		if name == "" {
			name = sourceCategory
		}
		if name == "" {
			name = "未分类"
		}
		keys := cleanStringList(draft.ItemCodes)
		if len(keys) == 0 && sourceCategory != "" {
			keys = sourceGroups[sourceCategory]
		}
		items := make([]BeanListProductSummary, 0, len(keys))
		for _, key := range keys {
			item, ok := sourceItems[key]
			if !ok {
				continue
			}
			items = append(items, item)
			seen[key] = true
		}
		out = append(out, resaleBeanListDraftGroup{
			Category:     name,
			ShowCategory: true,
			Collapsed:    draft.Collapsed,
			Items:        items,
		})
	}
	for _, group := range source.Groups {
		items := make([]BeanListProductSummary, 0, len(group.Items))
		for _, item := range group.Items {
			key := resaleBeanListItemKey(item)
			if key == "" || seen[key] {
				continue
			}
			items = append(items, item)
			seen[key] = true
		}
		if len(items) == 0 {
			continue
		}
		out = append(out, resaleBeanListDraftGroup{
			Category:     group.Category,
			ShowCategory: group.ShowCategory,
			Items:        items,
		})
	}
	return out
}

func resaleBeanListItemsByKey(source BeanListSummary) map[string]BeanListProductSummary {
	out := map[string]BeanListProductSummary{}
	for _, group := range source.Groups {
		for _, item := range group.Items {
			if key := resaleBeanListItemKey(item); key != "" {
				out[key] = item
			}
		}
	}
	return out
}

func resaleBeanListSourceGroupsByCategory(source BeanListSummary) map[string][]string {
	out := map[string][]string{}
	for _, group := range source.Groups {
		category := strings.TrimSpace(group.Category)
		for _, item := range group.Items {
			if key := resaleBeanListItemKey(item); key != "" {
				out[category] = append(out[category], key)
			}
		}
	}
	return out
}

func resaleBeanListContentItem(source BeanListProductSummary, priceSource BeanListProductSummary, override ResaleBeanListItemOverride, rule ResaleBeanListPriceRule, template ResaleGradientTemplate) (map[string]any, error) {
	prices, err := resaleBeanListPriceRows(priceSource, override, rule, template)
	if err != nil {
		return nil, err
	}
	badge := source.Badge
	badgeLabel := firstNonEmpty(override.BadgeLabel, source.BadgeLabel)
	if override.ClearBadge {
		badge = ""
		badgeLabel = ""
	}
	item := map[string]any{
		"code":           source.Code,
		"name":           source.Name,
		"badge":          badge,
		"badgeLabel":     badgeLabel,
		"recommendedUse": firstNonEmpty(override.RecommendedUse, source.RecommendedUse),
		"flavor":         source.Flavor,
		"description":    firstNonEmpty(override.Description, source.Description),
		"highlightTerms": resaleHighlightTerms(override, source.HighlightTerms),
		"prices":         prices,
	}
	return item, nil
}

func resaleBeanListPriceRows(source BeanListProductSummary, override ResaleBeanListItemOverride, rule ResaleBeanListPriceRule, template ResaleGradientTemplate) ([]any, error) {
	sourcePrices := make([]resaleSourcePrice, 0, len(source.Prices))
	for _, row := range source.Prices {
		price, err := parseResaleSourcePrice(row)
		if err != nil {
			return nil, fmt.Errorf("%s %s", source.Name, err.Error())
		}
		sourcePrices = append(sourcePrices, price)
	}
	if len(sourcePrices) == 0 {
		return nil, fmt.Errorf("%s missing source prices", source.Name)
	}
	out := make([]any, 0)
	if len(template.Tiers) > 0 {
		for _, tier := range template.Tiers {
			sourcePrice, err := resaleSourcePriceForTier(sourcePrices, tier, template.DisplayUnit)
			if err != nil {
				return nil, fmt.Errorf("%s %s", source.Name, err.Error())
			}
			out = append(out, resalePriceRow(sourcePrice, tier.Label, override, rule))
		}
		return out, nil
	}
	for _, sourcePrice := range sourcePrices {
		out = append(out, resalePriceRow(sourcePrice, sourcePrice.Label, override, rule))
	}
	return out, nil
}

type resaleSourcePrice struct {
	Label      string
	Value      string
	Price      float64
	Unit       string
	MinWeightG float64
	Red        bool
}

var resalePriceValuePattern = regexp.MustCompile(`([0-9]+(?:\.[0-9]+)?)\s*/\s*([^\s]+)`)
var resalePriceLabelWeightPattern = regexp.MustCompile(`(?i)([0-9]+(?:\.[0-9]+)?)\s*(kg|g|lb|磅|公斤|千克)`)

func parseResaleSourcePrice(row BeanListPriceSummary) (resaleSourcePrice, error) {
	price := resaleSourcePrice{Label: strings.TrimSpace(row.Label), Value: strings.TrimSpace(row.Value), Red: row.Red}
	matches := resalePriceValuePattern.FindStringSubmatch(price.Value)
	if len(matches) < 3 {
		return price, fmt.Errorf("price %q is not numeric", row.Value)
	}
	n, err := strconv.ParseFloat(matches[1], 64)
	if err != nil || n <= 0 {
		return price, fmt.Errorf("price %q is invalid", row.Value)
	}
	price.Price = n
	price.Unit = strings.TrimSpace(matches[2])
	price.MinWeightG = resaleLabelMinWeightG(price.Label)
	return price, nil
}

func resaleSourcePriceForTier(rows []resaleSourcePrice, tier ResaleGradientTemplateTier, templateUnit string) (resaleSourcePrice, error) {
	for _, row := range rows {
		if strings.TrimSpace(row.Label) == strings.TrimSpace(tier.Label) && resalePriceUnitMatches(row.Unit, templateUnit) {
			return row, nil
		}
	}
	var best resaleSourcePrice
	for _, row := range rows {
		if !resalePriceUnitMatches(row.Unit, templateUnit) {
			continue
		}
		if row.MinWeightG <= 0 || tier.MinWeightG <= 0 {
			continue
		}
		if row.MinWeightG <= tier.MinWeightG && row.MinWeightG >= best.MinWeightG {
			best = row
		}
	}
	if best.Price > 0 {
		return best, nil
	}
	return resaleSourcePrice{}, fmt.Errorf("missing matched source price for %s", strings.TrimSpace(tier.Label))
}

func resalePriceRow(source resaleSourcePrice, label string, override ResaleBeanListItemOverride, rule ResaleBeanListPriceRule) map[string]any {
	price := finalResalePrice(source.Price, rule)
	value := formatResalePriceValue(price, source.Unit)
	return map[string]any{
		"label": strings.TrimSpace(label),
		"price": price,
		"unit":  source.Unit,
		"value": value,
		"red":   source.Red,
	}
}

func finalResalePrice(sourcePrice float64, rule ResaleBeanListPriceRule) float64 {
	multiplier := rule.Multiplier
	if multiplier <= 0 || math.IsNaN(multiplier) || math.IsInf(multiplier, 0) {
		multiplier = 1
	}
	add := rule.AddAmount
	if math.IsNaN(add) || math.IsInf(add, 0) {
		add = 0
	}
	return roundResalePrice(sourcePrice*multiplier + add)
}

func roundResalePrice(value float64) float64 {
	return math.Round((value+1e-9)*100) / 100
}

func formatResalePriceValue(price float64, unit string) string {
	text := strconv.FormatFloat(price, 'f', 2, 64)
	text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	return text + "/" + strings.TrimSpace(unit)
}

func resaleLabelMinWeightG(label string) float64 {
	matches := resalePriceLabelWeightPattern.FindStringSubmatch(strings.TrimSpace(label))
	if len(matches) < 3 {
		return 0
	}
	n, err := strconv.ParseFloat(matches[1], 64)
	if err != nil {
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(matches[2])) {
	case "kg", "公斤", "千克":
		return n * 1000
	case "lb", "磅":
		return n * 454
	case "g":
		return n
	default:
		return 0
	}
}

func resalePriceUnitMatches(priceUnit, templateUnit string) bool {
	unit := strings.ToLower(strings.TrimSpace(priceUnit))
	templateUnit = strings.ToLower(strings.TrimSpace(templateUnit))
	if templateUnit == "" {
		return true
	}
	switch templateUnit {
	case "kg":
		return unit == "kg" || unit == "公斤" || unit == "千克"
	case "lb":
		return unit == "lb" || unit == "磅"
	case "g100", "g227", "g250":
		return strings.Contains(unit, "g") || strings.Contains(unit, "克")
	default:
		return unit == templateUnit
	}
}

func resaleSelectedItemSet(codes []string) map[string]bool {
	out := map[string]bool{}
	for _, code := range codes {
		if key := strings.TrimSpace(code); key != "" {
			out[key] = true
		}
	}
	return out
}

func resaleItemOverrides(rows []ResaleBeanListItemOverride) map[string]ResaleBeanListItemOverride {
	out := map[string]ResaleBeanListItemOverride{}
	for _, row := range rows {
		key := strings.TrimSpace(row.Code)
		if key == "" {
			continue
		}
		row.Code = key
		row.Label = strings.TrimSpace(row.Label)
		row.BadgeLabel = strings.TrimSpace(row.BadgeLabel)
		row.RecommendedUse = strings.TrimSpace(row.RecommendedUse)
		row.Description = strings.TrimSpace(row.Description)
		out[key] = row
	}
	return out
}

func resaleBeanListItemKey(item BeanListProductSummary) string {
	if key := strings.TrimSpace(item.Code); key != "" {
		return key
	}
	return strings.TrimSpace(item.Name)
}

func resaleHighlightTerms(override ResaleBeanListItemOverride, source []string) []string {
	if override.ClearHighlightTerms {
		return []string{}
	}
	if len(override.HighlightTerms) > 0 {
		return cleanStringList(override.HighlightTerms)
	}
	return cleanStringList(source)
}

func cleanStringList(rows []string) []string {
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		if s := strings.TrimSpace(row); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func stringValue(value any) string {
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v)
	case fmt.Stringer:
		return strings.TrimSpace(v.String())
	case nil:
		return ""
	default:
		text := strings.TrimSpace(fmt.Sprint(v))
		if text == "<nil>" {
			return ""
		}
		return text
	}
}

func numberValue(value any) float64 {
	switch v := value.(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case string:
		n, _ := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return n
	default:
		return 0
	}
}

func (s *Service) ListPortalAdminCustomers(ctx context.Context, query PortalAdminCustomerQuery) ([]PortalAdminCustomer, error) {
	if s.repo == nil {
		return nil, fmt.Errorf("repository required")
	}
	query.Query = strings.TrimSpace(query.Query)
	if query.Limit <= 0 {
		query.Limit = 20
	}
	if query.Limit > 100 {
		query.Limit = 100
	}
	rows, err := s.repo.ListPortalAdminCustomers(ctx, query)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i] = normalizePortalAdminCustomer(rows[i])
	}
	return rows, nil
}

func (s *Service) PortalAdminDetail(ctx context.Context, customerID int64) (PortalAdminDetail, error) {
	if customerID <= 0 {
		return PortalAdminDetail{}, fmt.Errorf("customer required")
	}
	if s.repo == nil {
		return PortalAdminDetail{}, fmt.Errorf("repository required")
	}
	detail, err := s.repo.PortalAdminDetail(ctx, customerID)
	if err != nil {
		return PortalAdminDetail{}, err
	}
	detail.Customer = normalizePortalAdminCustomer(detail.Customer)
	if template, ok := s.capabilityTemplateByKey(ctx, detail.Customer.CapabilityTemplateKey); ok {
		detail.Customer.CapabilityTemplateKey = template.Key
		detail.Customer.ThemeKey = template.ThemeKey
		detail.Customer.MiniappEntryMode = template.MiniappEntryMode
		detail.Capabilities = cloneCapabilityOptions(template.Capabilities)
	}
	detail.Capabilities = completeCapabilityOptions(detail.Capabilities)
	if reader, ok := s.repo.(interface {
		FulfillmentModes(context.Context, int64) ([]string, error)
	}); ok {
		modes, err := reader.FulfillmentModes(ctx, customerID)
		if err != nil {
			return PortalAdminDetail{}, err
		}
		// The live template supplies ordinary configuration; customer-specific
		// fulfillment dependencies must be applied after that projection.
		for i, option := range detail.Capabilities {
			if option.Code != CapabilityProductOrder {
				continue
			}
			effective := ApplyFulfillmentCapabilityDependencies([]Capability{{Code: option.Code, Enabled: option.Enabled, Config: option.Config}}, modes)[0]
			detail.Capabilities[i].Enabled = effective.Enabled
			detail.Capabilities[i].Config = effective.Config
		}
	}
	return detail, nil
}

func (s *Service) UpdatePortalVisibility(ctx context.Context, cmd UpdatePortalVisibilityCommand) (PortalAdminDetail, error) {
	if cmd.CustomerID <= 0 {
		return PortalAdminDetail{}, fmt.Errorf("customer required")
	}
	if s.repo == nil {
		return PortalAdminDetail{}, fmt.Errorf("repository required")
	}
	cmd.DisplayName = strings.TrimSpace(cmd.DisplayName)
	cmd.UpdatedBy = strings.TrimSpace(cmd.UpdatedBy)
	requestedCapabilities := normalizeCapabilityOptions(cmd.Capabilities)
	rawTemplateKey := strings.TrimSpace(cmd.CapabilityTemplateKey)
	cmd.CapabilityTemplateKey = NormalizeCapabilityTemplateKey(cmd.CapabilityTemplateKey)
	if rawTemplateKey != "" && cmd.CapabilityTemplateKey == "" {
		return PortalAdminDetail{}, ErrCapabilityTemplateInvalid
	}
	if cmd.CapabilityTemplateKey != "" {
		template, ok := s.capabilityTemplateByKey(ctx, cmd.CapabilityTemplateKey)
		if !ok {
			return PortalAdminDetail{}, ErrCapabilityTemplateInvalid
		}
		cmd.Template = template
		cmd.ThemeKey = template.ThemeKey
		cmd.MiniappEntryMode = template.MiniappEntryMode
		cmd.Capabilities = cloneCapabilityOptions(template.Capabilities)
		mergeDirectShipPriceTableKeys(cmd.Capabilities, requestedCapabilities)
	} else {
		cmd.ThemeKey = NormalizePortalThemeKey(cmd.ThemeKey)
		cmd.MiniappEntryMode = NormalizeMiniappEntryMode(cmd.MiniappEntryMode)
		cmd.Capabilities = normalizeCapabilityOptions(cmd.Capabilities)
	}
	detail, err := s.repo.UpdatePortalVisibility(ctx, cmd)
	if err != nil {
		return PortalAdminDetail{}, err
	}
	detail.Customer = normalizePortalAdminCustomer(detail.Customer)
	detail.Capabilities = completeCapabilityOptions(detail.Capabilities)
	return detail, nil
}

func mergeDirectShipPriceTableKeys(target, requested []CapabilityOption) {
	var keys any
	for _, capability := range requested {
		if capability.Code == CapabilityDirectShip && capability.Config != nil {
			keys = capability.Config["price_table_keys"]
			break
		}
	}
	if keys == nil {
		return
	}
	for i := range target {
		if target[i].Code != CapabilityDirectShip {
			continue
		}
		if target[i].Config == nil {
			target[i].Config = map[string]any{}
		}
		target[i].Config["price_table_keys"] = keys
		return
	}
}

func (s *Service) ListCapabilityTemplates(ctx context.Context) ([]CapabilityTemplate, error) {
	if s.repo == nil {
		return DefaultCapabilityTemplates(), nil
	}
	rows, err := s.repo.ListCapabilityTemplates(ctx)
	if err != nil {
		return nil, err
	}
	return mergeCapabilityTemplates(rows), nil
}

func (s *Service) SaveCapabilityTemplate(ctx context.Context, cmd SaveCapabilityTemplateCommand) (CapabilityTemplate, error) {
	if s.repo == nil {
		return CapabilityTemplate{}, fmt.Errorf("repository required")
	}
	if !cmd.ActiveSet && !cmd.Template.Active {
		cmd.Template.Active = true
	}
	if err := s.validateCapabilityTemplateParent(ctx, cmd.Template); err != nil {
		return CapabilityTemplate{}, err
	}
	if templateERPWorkbenchDisallowed(cmd.Template) && (hasNonEmptyString(cmd.Template.ERPPermissions) || hasNonEmptyString(cmd.Template.ERPViewKeys)) {
		return CapabilityTemplate{}, ErrCapabilityTemplateERPWorkbenchUnavailable
	}
	template, ok := normalizeCapabilityTemplate(cmd.Template)
	if !ok {
		return CapabilityTemplate{}, ErrCapabilityTemplateInvalid
	}
	cmd.Template = template
	cmd.UpdatedBy = strings.TrimSpace(cmd.UpdatedBy)
	row, err := s.repo.SaveCapabilityTemplate(ctx, cmd)
	if err != nil {
		return CapabilityTemplate{}, err
	}
	normalized, ok := normalizeCapabilityTemplate(row)
	if !ok {
		return CapabilityTemplate{}, ErrCapabilityTemplateInvalid
	}
	return normalized, nil
}

func (s *Service) CopyCapabilityTemplate(ctx context.Context, cmd CopyCapabilityTemplateCommand) (CapabilityTemplate, error) {
	if s.repo == nil {
		return CapabilityTemplate{}, fmt.Errorf("repository required")
	}
	source, ok := s.capabilityTemplateByKey(ctx, cmd.SourceKey)
	if !ok {
		return CapabilityTemplate{}, ErrCapabilityTemplateInvalid
	}
	newKey := NormalizeCapabilityTemplateKey(cmd.NewKey)
	if strings.TrimSpace(cmd.NewKey) != "" && newKey == "" {
		return CapabilityTemplate{}, ErrCapabilityTemplateInvalid
	}
	if newKey == "" {
		newKey = s.nextCapabilityTemplateCopyKey(ctx, source.Key)
	}
	if newKey == "" || newKey == source.Key || s.capabilityTemplateExists(ctx, newKey) {
		return CapabilityTemplate{}, ErrCapabilityTemplateInvalid
	}
	sourceKey := source.Key
	source.Key = newKey
	source.ParentTemplateKey = sourceKey
	source.Label = firstNonEmpty(strings.TrimSpace(cmd.Label), source.Label+" 副本")
	source.Active = true
	source.SortOrder = source.SortOrder + 1
	source.UpdatedAt = ""
	source.UpdatedBy = ""
	return s.SaveCapabilityTemplate(ctx, SaveCapabilityTemplateCommand{
		Template:  source,
		UpdatedBy: cmd.UpdatedBy,
		ActiveSet: true,
	})
}

func (s *Service) nextCapabilityTemplateCopyKey(ctx context.Context, sourceKey string) string {
	sourceKey = NormalizeCapabilityTemplateKey(sourceKey)
	if sourceKey == "" {
		return ""
	}
	rows, err := s.ListCapabilityTemplates(ctx)
	if err != nil {
		return ""
	}
	exists := make(map[string]bool, len(rows))
	for _, row := range rows {
		if key := NormalizeCapabilityTemplateKey(row.Key); key != "" {
			exists[key] = true
		}
	}
	for index := 1; index <= 999; index++ {
		suffix := "_copy"
		if index > 1 {
			suffix = fmt.Sprintf("_copy_%d", index)
		}
		base := sourceKey
		if maxBaseLength := 64 - len(suffix); len(base) > maxBaseLength {
			base = strings.TrimRight(base[:maxBaseLength], "_")
		}
		candidate := NormalizeCapabilityTemplateKey(base + suffix)
		if candidate != "" && !exists[candidate] {
			return candidate
		}
	}
	return ""
}

func (s *Service) ApplyCapabilityTemplate(ctx context.Context, cmd ApplyCapabilityTemplateCommand) (PortalAdminDetail, error) {
	if cmd.CustomerID <= 0 {
		return PortalAdminDetail{}, fmt.Errorf("customer required")
	}
	if s.repo == nil {
		return PortalAdminDetail{}, fmt.Errorf("repository required")
	}
	template, ok := s.capabilityTemplateByKey(ctx, cmd.TemplateKey)
	if !ok {
		return PortalAdminDetail{}, ErrCapabilityTemplateInvalid
	}
	cmd.TemplateKey = template.Key
	cmd.Template = template
	cmd.UpdatedBy = strings.TrimSpace(cmd.UpdatedBy)
	detail, err := s.repo.ApplyCapabilityTemplate(ctx, cmd)
	if err != nil {
		return PortalAdminDetail{}, err
	}
	detail.Customer = normalizePortalAdminCustomer(detail.Customer)
	detail.Capabilities = completeCapabilityOptions(detail.Capabilities)
	return detail, nil
}

func (s *Service) UpsertPortalERPBinding(ctx context.Context, cmd UpsertPortalERPBindingCommand) (PortalAdminDetail, error) {
	if cmd.CustomerID <= 0 {
		return PortalAdminDetail{}, fmt.Errorf("customer required")
	}
	if cmd.EmployeeID <= 0 {
		return PortalAdminDetail{}, fmt.Errorf("employee required")
	}
	if s.repo == nil {
		return PortalAdminDetail{}, fmt.Errorf("repository required")
	}
	cmd.Status = normalizePortalERPBindingStatus(cmd.Status)
	if cmd.Status == "active" {
		detail, err := s.repo.PortalAdminDetail(ctx, cmd.CustomerID)
		if err != nil {
			return PortalAdminDetail{}, err
		}
		template, ok, err := s.capabilityTemplateByKeyStrict(ctx, detail.Customer.CapabilityTemplateKey)
		if err != nil {
			return PortalAdminDetail{}, err
		}
		if strings.TrimSpace(detail.Customer.CapabilityTemplateKey) != "" && !ok {
			return PortalAdminDetail{}, ErrCapabilityTemplateERPWorkbenchUnavailable
		}
		if ok && !template.ExposesERPWorkbench() {
			return PortalAdminDetail{}, ErrCapabilityTemplateERPWorkbenchUnavailable
		}
	}
	cmd.UpdatedBy = strings.TrimSpace(cmd.UpdatedBy)
	detail, err := s.repo.UpsertPortalERPBinding(ctx, cmd)
	if err != nil {
		return PortalAdminDetail{}, err
	}
	detail.Customer = normalizePortalAdminCustomer(detail.Customer)
	detail.Capabilities = completeCapabilityOptions(detail.Capabilities)
	return detail, nil
}

func (s *Service) capabilityTemplateByKey(ctx context.Context, key string) (CapabilityTemplate, bool) {
	key = NormalizeCapabilityTemplateKey(key)
	if key == "" {
		return CapabilityTemplate{}, false
	}
	rows, err := s.ListCapabilityTemplates(ctx)
	if err != nil {
		return CapabilityTemplate{}, false
	}
	for _, template := range rows {
		if template.Key == key && template.Active {
			return template, true
		}
	}
	return CapabilityTemplate{}, false
}

func (s *Service) capabilityTemplateByKeyStrict(ctx context.Context, key string) (CapabilityTemplate, bool, error) {
	key = NormalizeCapabilityTemplateKey(key)
	if key == "" {
		return CapabilityTemplate{}, false, nil
	}
	rows, err := s.ListCapabilityTemplates(ctx)
	if err != nil {
		return CapabilityTemplate{}, false, err
	}
	for _, template := range rows {
		if template.Key == key && template.Active {
			return template, true, nil
		}
	}
	return CapabilityTemplate{}, false, nil
}

func (s *Service) capabilityTemplateExists(ctx context.Context, key string) bool {
	key = NormalizeCapabilityTemplateKey(key)
	if key == "" {
		return false
	}
	rows, err := s.ListCapabilityTemplates(ctx)
	if err != nil {
		return false
	}
	for _, template := range rows {
		if template.Key == key {
			return true
		}
	}
	return false
}

func (s *Service) validateCapabilityTemplateParent(ctx context.Context, template CapabilityTemplate) error {
	key := NormalizeCapabilityTemplateKey(template.Key)
	if key == "" {
		return ErrCapabilityTemplateInvalid
	}
	parentKey := NormalizeCapabilityTemplateKey(template.ParentTemplateKey)
	if strings.TrimSpace(template.ParentTemplateKey) != "" && parentKey == "" {
		return ErrCapabilityTemplateInvalid
	}
	if parentKey == "" {
		return nil
	}
	if parentKey == key {
		return ErrCapabilityTemplateInvalid
	}
	if !s.capabilityTemplateExists(ctx, parentKey) {
		return ErrCapabilityTemplateInvalid
	}
	return nil
}

func (s *Service) ListMallProducts(ctx context.Context) ([]MallProduct, []MallProductOption, error) {
	if s.repo == nil {
		return nil, nil, fmt.Errorf("repository required")
	}
	rows, options, err := s.repo.ListMallProducts(ctx)
	if err != nil {
		return nil, nil, err
	}
	for i := range rows {
		rows[i] = normalizeMallProduct(rows[i])
	}
	if options == nil {
		options = []MallProductOption{}
	}
	return rows, options, nil
}

func (s *Service) SaveMallProduct(ctx context.Context, cmd SaveMallProductCommand) (MallProduct, error) {
	if s.repo == nil {
		return MallProduct{}, fmt.Errorf("repository required")
	}
	cmd = normalizeMallProductCommand(cmd)
	if cmd.ProductID <= 0 {
		return MallProduct{}, fmt.Errorf("product required")
	}
	if cmd.Title == "" {
		return MallProduct{}, fmt.Errorf("title required")
	}
	canonical := cmd.BomSpecID > 0 || cmd.BomVariantID > 0
	if canonical && cmd.BomSpecID <= 0 {
		return MallProduct{}, fmt.Errorf("bom_spec_id required")
	}
	if !canonical && cmd.SpecG <= 0 {
		return MallProduct{}, fmt.Errorf("spec required")
	}
	if cmd.UnitPrice < 0 {
		return MallProduct{}, fmt.Errorf("unit_price invalid")
	}
	row, err := s.repo.SaveMallProduct(ctx, cmd)
	if err != nil {
		return MallProduct{}, err
	}
	return normalizeMallProduct(row), nil
}

func (s *Service) UpdateMallProductImage(ctx context.Context, cmd UpdateMallProductImageCommand) (MallProduct, error) {
	if s.repo == nil {
		return MallProduct{}, fmt.Errorf("repository required")
	}
	cmd.ImageURL = strings.TrimSpace(cmd.ImageURL)
	cmd.Actor = strings.TrimSpace(cmd.Actor)
	if cmd.ID <= 0 {
		return MallProduct{}, fmt.Errorf("mall_product required")
	}
	if cmd.ImageURL == "" {
		return MallProduct{}, fmt.Errorf("image_url required")
	}
	row, err := s.repo.UpdateMallProductImage(ctx, cmd)
	if err != nil {
		return MallProduct{}, err
	}
	return normalizeMallProduct(row), nil
}

func (s *Service) GetMallPage(ctx context.Context, token string) (MallPage, error) {
	current, err := s.requireCustomerCapability(ctx, token, CapabilityMall)
	if err != nil {
		return MallPage{}, err
	}
	page, err := s.repo.LoadMallPage(ctx, current.CurrentCustomerID)
	if err != nil {
		return MallPage{}, err
	}
	page.ThemeKey = NormalizePortalThemeKey(firstNonEmpty(page.ThemeKey, current.ThemeKey))
	page.MiniappEntryMode = NormalizeMiniappEntryMode(firstNonEmpty(page.MiniappEntryMode, current.MiniappEntryMode))
	page.CurrentCustomerID = current.CurrentCustomerID
	page.CurrentCustomerName = firstNonEmpty(page.CurrentCustomerName, current.CurrentCustomerName)
	if page.Products == nil {
		page.Products = []MallProduct{}
	}
	for i := range page.Products {
		page.Products[i] = normalizeMallProduct(page.Products[i])
	}
	return page, nil
}

func (s *Service) CreateMallOrder(ctx context.Context, token string, cmd CreateMallOrderCommand) (FulfillmentOrder, error) {
	current, err := s.requireCustomerWrite(ctx, token, CapabilityMall)
	if err != nil {
		return FulfillmentOrder{}, err
	}
	cmd.CustomerID = current.CurrentCustomerID
	cmd.CreatedByMiniUserID = current.MiniUserID
	cmd.Actor = current.CustomerActor("")
	return s.createMallOrder(ctx, cmd)
}

// ERP callers resolve the bound customer and mall capability before entering here.
func (s *Service) CreateERPMallOrder(ctx context.Context, cmd CreateMallOrderCommand) (FulfillmentOrder, error) {
	if cmd.CustomerID <= 0 {
		return FulfillmentOrder{}, ErrCustomerBindingNotFound
	}
	return s.createMallOrder(ctx, cmd)
}
func (s *Service) GetERPMallPage(ctx context.Context, id int64) (MallPage, error) {
	if id <= 0 {
		return MallPage{}, ErrCustomerBindingNotFound
	}
	page, err := s.repo.LoadMallPage(ctx, id)
	if err != nil {
		return MallPage{}, err
	}
	for i := range page.Products {
		page.Products[i] = normalizeMallProduct(page.Products[i])
	}
	return page, nil
}
func (s *Service) createMallOrder(ctx context.Context, cmd CreateMallOrderCommand) (FulfillmentOrder, error) {
	cmd.RecipientName = strings.TrimSpace(cmd.RecipientName)
	cmd.RecipientPhone = strings.TrimSpace(cmd.RecipientPhone)
	cmd.RecipientAddress = strings.TrimSpace(cmd.RecipientAddress)
	cmd.RecipientCompany = strings.TrimSpace(cmd.RecipientCompany)
	cmd.ShippingAmount = 0
	cmd.Note = strings.TrimSpace(cmd.Note)
	if cmd.RecipientName == "" {
		return FulfillmentOrder{}, fmt.Errorf("recipient_name required")
	}
	if cmd.RecipientPhone == "" {
		return FulfillmentOrder{}, fmt.Errorf("recipient_phone required")
	}
	if cmd.RecipientAddress == "" {
		return FulfillmentOrder{}, fmt.Errorf("recipient_address required")
	}
	if len(cmd.Items) == 0 {
		return FulfillmentOrder{}, fmt.Errorf("items required")
	}
	for i := range cmd.Items {
		if cmd.Items[i].MallProductID <= 0 {
			return FulfillmentOrder{}, fmt.Errorf("mall_product required")
		}
		if cmd.Items[i].Qty <= 0 {
			return FulfillmentOrder{}, fmt.Errorf("qty required")
		}
	}
	return s.repo.CreateMallOrder(ctx, cmd)
}

func (s *Service) CreateDirectShipBatch(ctx context.Context, token string, cmd CreateDirectShipBatchCommand) (DirectShipBatch, error) {
	current, err := s.requireCustomerWrite(ctx, token, CapabilityDirectShip)
	if err != nil {
		return DirectShipBatch{}, err
	}
	cmd.CustomerID = current.CurrentCustomerID
	cmd.CreatedByMiniUserID = current.MiniUserID
	cmd.Actor = current.CustomerActor("")
	cmd.SourceName = strings.TrimSpace(cmd.SourceName)
	cmd.Note = strings.TrimSpace(cmd.Note)
	if cmd.SourceName == "" {
		return DirectShipBatch{}, fmt.Errorf("source_name required")
	}
	if cmd.TotalRows <= 0 {
		return DirectShipBatch{}, fmt.Errorf("total_rows invalid")
	}
	return s.repo.CreateDirectShipBatch(ctx, cmd)
}

func (s *Service) CreateProcessingRequest(ctx context.Context, token string, cmd CreateProcessingRequestCommand) (ProcessingRequest, error) {
	current, err := s.requireCustomerWrite(ctx, token, CapabilityProcessing)
	if err != nil {
		return ProcessingRequest{}, err
	}
	cmd.CustomerID = current.CurrentCustomerID
	cmd.CreatedByMiniUserID = current.MiniUserID
	cmd.CreatedBy = current.CustomerActor("")
	result, err := s.CreateProcessingRequestForCustomer(ctx, cmd)
	visible := current.HasCapability(CapabilitySettlement)
	return result.WithFeeVisibility(visible), ProcessingResultError(err, visible)
}

// CreateProcessingRequestForCustomer is the shared ERP/miniapp write path.
// The caller resolves and authorizes the customer scope; all BOM, inventory,
// locking, idempotency and material-reservation rules remain centralized here.
func (s *Service) CreateProcessingRequestForCustomer(ctx context.Context, cmd CreateProcessingRequestCommand) (ProcessingRequest, error) {
	if cmd.CustomerID <= 0 {
		return ProcessingRequest{}, fmt.Errorf("customer required")
	}
	cmd.IdempotencyKey = strings.TrimSpace(cmd.IdempotencyKey)
	if len(cmd.IdempotencyKey) > 160 {
		return ProcessingRequest{}, fmt.Errorf("idempotency_key too long")
	}
	cmd.Note = strings.TrimSpace(cmd.Note)
	cmd.ExpectedCompletionDate = strings.TrimSpace(cmd.ExpectedCompletionDate)
	if cmd.ExpectedCompletionDate != "" {
		if _, err := time.Parse("2006-01-02", cmd.ExpectedCompletionDate); err != nil {
			return ProcessingRequest{}, fmt.Errorf("expected_completion_date invalid")
		}
	}
	if err := normalizeProcessingTarget(&cmd); err != nil {
		return ProcessingRequest{}, err
	}
	cmd.InputMaterialID = 0
	cmd.InputQtyG = 0
	cmd.TargetProductID = 0
	cmd.TargetSpecG = 0
	cmd.TargetQty = 0
	return s.repo.CreateProcessingRequest(ctx, cmd)
}

func (s *Service) PreviewProcessingRequest(ctx context.Context, token string, cmd CreateProcessingRequestCommand) (ProcessingRequestPreview, error) {
	current, err := s.requireCustomerCapability(ctx, token, CapabilityProcessing)
	if err != nil {
		return ProcessingRequestPreview{}, err
	}
	cmd.CustomerID = current.CurrentCustomerID
	cmd.CreatedByMiniUserID = current.MiniUserID
	cmd.CreatedBy = current.CustomerActor("")
	result, err := s.PreviewProcessingRequestForCustomer(ctx, cmd)
	visible := current.HasCapability(CapabilitySettlement)
	return result.WithFeeVisibility(visible), ProcessingResultError(err, visible)
}

func (s *Service) PreviewProcessingRequestForCustomer(ctx context.Context, cmd CreateProcessingRequestCommand) (ProcessingRequestPreview, error) {
	if cmd.CustomerID <= 0 {
		return ProcessingRequestPreview{}, fmt.Errorf("customer required")
	}
	if err := normalizeProcessingTarget(&cmd); err != nil {
		return ProcessingRequestPreview{}, err
	}
	repo, ok := s.repo.(processingRequestPreviewRepository)
	if !ok {
		return ProcessingRequestPreview{}, fmt.Errorf("processing preview unavailable")
	}
	return repo.PreviewProcessingRequest(ctx, cmd)
}

func (s *Service) ListProcessingRequests(ctx context.Context, token string, limit int) ([]ProcessingRequest, error) {
	current, err := s.requireCustomerCapabilities(ctx, token)
	if err != nil {
		return nil, err
	}
	rows, err := s.ListProcessingRequestsForCustomer(ctx, current.CurrentCustomerID, limit)
	for i := range rows {
		rows[i] = rows[i].WithFeeVisibility(current.HasCapability(CapabilitySettlement))
	}
	return rows, err
}

func (s *Service) ListProcessingRequestsForCustomer(ctx context.Context, customerID int64, limit int) ([]ProcessingRequest, error) {
	if customerID <= 0 {
		return nil, fmt.Errorf("customer required")
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	repo, ok := s.repo.(processingRequestReader)
	if !ok {
		return nil, fmt.Errorf("processing request reader unavailable")
	}
	return repo.ListProcessingRequests(ctx, customerID, limit)
}

func (s *Service) GetProcessingRequest(ctx context.Context, token string, requestID int64) (ProcessingRequest, error) {
	current, err := s.requireCustomerCapabilities(ctx, token)
	if err != nil {
		return ProcessingRequest{}, err
	}
	result, err := s.GetProcessingRequestForCustomer(ctx, current.CurrentCustomerID, requestID)
	visible := current.HasCapability(CapabilitySettlement)
	return result.WithFeeVisibility(visible), ProcessingResultError(err, visible)
}

func (s *Service) ProcessingRequestByWorkOrder(ctx context.Context, customerID, workID int64) (*ProcessingRequest, error) {
	reader, ok := s.repo.(interface {
		ProcessingRequestIDByWorkOrder(context.Context, int64, int64) (int64, error)
	})
	if !ok {
		return nil, fmt.Errorf("processing request reader unavailable")
	}
	id, err := reader.ProcessingRequestIDByWorkOrder(ctx, customerID, workID)
	if err != nil || id == 0 {
		return nil, err
	}
	row, err := s.GetProcessingRequestForCustomer(ctx, customerID, id)
	return &row, err
}

func (s *Service) GetProcessingRequestForCustomer(ctx context.Context, customerID, requestID int64) (ProcessingRequest, error) {
	if customerID <= 0 || requestID <= 0 {
		return ProcessingRequest{}, fmt.Errorf("processing_request required")
	}
	repo, ok := s.repo.(processingRequestReader)
	if !ok {
		return ProcessingRequest{}, fmt.Errorf("processing request reader unavailable")
	}
	row, err := repo.GetProcessingRequest(ctx, customerID, requestID)
	if err != nil {
		return ProcessingRequest{}, err
	}
	if reader, ok := s.repo.(interface {
		LoadProcessingExecutionSteps(context.Context, *ProcessingRequest) error
	}); ok {
		if err = reader.LoadProcessingExecutionSteps(ctx, &row); err != nil {
			return ProcessingRequest{}, err
		}
	}
	return row, nil
}

// FilterProcessingCatalogProductIDs authorizes the customer and applies the
// database-backed customer visibility and usable-BOM filters. Product display,
// category and fuzzy-search metadata continue to come from the employee order
// catalog so both selectors share one contract.
func (s *Service) FilterProcessingCatalogProductIDs(ctx context.Context, token string, productIDs []int64) ([]int64, error) {
	current, err := s.requireCustomerCapability(ctx, token, CapabilityProcessing)
	if err != nil {
		return nil, err
	}
	unique := make([]int64, 0, len(productIDs))
	seen := make(map[int64]bool, len(productIDs))
	for _, productID := range productIDs {
		if productID <= 0 || seen[productID] {
			continue
		}
		seen[productID] = true
		unique = append(unique, productID)
	}
	repo, ok := s.repo.(processingCatalogRepository)
	if !ok {
		return nil, fmt.Errorf("processing catalog unavailable")
	}
	return repo.FilterProcessingCatalogProductIDs(ctx, current.CurrentCustomerID, unique)
}

func (s *Service) ListProcessingCatalogTargets(ctx context.Context, token string, productIDs []int64) ([]ProcessingCatalogTarget, error) {
	current, err := s.requireCustomerCapability(ctx, token, CapabilityProcessing)
	if err != nil {
		return nil, err
	}
	return s.ListProcessingCatalogTargetsForCustomer(ctx, current.CurrentCustomerID, productIDs)
}

func (s *Service) ListProcessingCatalogTargetsForCustomer(ctx context.Context, customerID int64, productIDs []int64) ([]ProcessingCatalogTarget, error) {
	if customerID <= 0 {
		return nil, fmt.Errorf("customer required")
	}
	unique := make([]int64, 0, len(productIDs))
	seen := make(map[int64]bool, len(productIDs))
	for _, productID := range productIDs {
		if productID <= 0 || seen[productID] {
			continue
		}
		seen[productID] = true
		unique = append(unique, productID)
	}
	repo, ok := s.repo.(processingBOMSpecCatalogRepository)
	if !ok {
		return nil, fmt.Errorf("processing catalog unavailable")
	}
	return repo.ListProcessingCatalogTargets(ctx, customerID, unique)
}

func normalizeProcessingTarget(cmd *CreateProcessingRequestCommand) error {
	if cmd.FulfillmentOrder && (cmd.PendingRequestID != 0 || cmd.ClosePending || cmd.CreatedByMiniUserID != 0) {
		return ProcessingQuantityError("请在生产计划核料并安排加工订单")
	}
	if cmd.ProductionPlanning && (cmd.PendingRequestID <= 0 || cmd.ClosePending) {
		return ErrWorkOrderTypeUnavailable
	}
	if cmd.PendingRequestID != 0 || cmd.ClosePending {
		if !cmd.ManageBatches || cmd.PendingRequestID <= 0 || cmd.CreatedByMiniUserID != 0 || cmd.WorkOrderTypeID != 0 || cmd.ProductID != 0 || cmd.BomSpecID != 0 || cmd.StockSource != nil || cmd.RoastBatch != nil || len(cmd.Items) > 0 || cmd.ReplacesRequestID != 0 || cmd.Qty < 0 || math.IsNaN(cmd.Qty) || math.IsInf(cmd.Qty, 0) {
			return ProcessingQuantityError("仅工厂可复核待补料工单")
		}
		return nil
	}
	if (cmd.DynamicProcessing || cmd.PlanRevision != "") && (!cmd.DynamicProcessing || cmd.ProductID <= 0 || cmd.RoastBatch != nil || cmd.ReplacesRequestID != 0 || len(cmd.PlanRevision) > 128) {
		return ErrWorkOrderTypeUnavailable
	}

	if cmd.RoastBatch != nil {
		if cmd.ProductID <= 0 || cmd.BomSpecID <= 0 || cmd.RoastBatch.InputG < 0 || len(cmd.RoastBatch.Lines) > 100 {
			return ProcessingQuantityError("请选择有效的烘焙商品、规格和烘焙量")
		}
		// A batch is allocated by the server. The legacy scalar must never set its quantity.
		cmd.Qty = 1
	}
	if cmd.ProcessingWorkOrderInput != (ProcessingWorkOrderInput{}) {
		if cmd.WorkOrderTypeID <= 0 || cmd.TypeVersionID <= 0 || cmd.Qty <= 0 || math.IsNaN(cmd.Qty) || math.IsInf(cmd.Qty, 0) || len(cmd.Items) > 0 {
			return ProcessingQuantityError("请选择有效工单类型和目标数量")
		}
		if cmd.ProductID != 0 || cmd.BomSpecID != 0 {
			if cmd.ProductID <= 0 || cmd.BomSpecID <= 0 || cmd.StockSource != nil {
				return ProcessingQuantityError("请选择已发布的客户商品和规格")
			}
		} else if cmd.StockSource == nil || cmd.StockSource.ItemID <= 0 {
			return ProcessingQuantityError("请选择客户原料")
		}
		return nil
	}
	items, err := normalizeProcessingRequestItems(cmd.Items)
	cmd.Items = items
	return err
}

func normalizeProcessingRequestItems(items []ProcessingRequestItemCommand) ([]ProcessingRequestItemCommand, error) {
	if len(items) == 0 {
		return nil, fmt.Errorf("items required")
	}
	out := make([]ProcessingRequestItemCommand, 0, len(items))
	byKey := make(map[string]int, len(items))
	for _, item := range items {
		if (item.StockSource != nil || item.StockAction != "") && (len(items) != 1 || item.StockSource == nil || item.StockAction == "") {
			return nil, ErrProcessingStockRouteUnavailable
		}
		if item.ProductID <= 0 {
			return nil, fmt.Errorf("target_product required")
		}
		canonical := item.BomSpecID > 0 || item.BomVariantID > 0
		if canonical {
			if item.BomSpecID <= 0 {
				return nil, fmt.Errorf("bom_spec_id required")
			}
			item.SpecG = 0
		} else if item.SpecG <= 0 {
			return nil, fmt.Errorf("target_spec required")
		}
		if item.Qty <= 0 {
			return nil, fmt.Errorf("target_qty required")
		}
		key := fmt.Sprintf("%d:%d:%d", item.ProductID, item.BomSpecID, item.SpecG)
		if pos, ok := byKey[key]; ok {
			if len(item.OperationStepIDs) > 0 || len(out[pos].OperationStepIDs) > 0 {
				return nil, fmt.Errorf("同一商品规格请选择一行并填写数量")
			}
			if out[pos].BomVariantID > 0 && item.BomVariantID > 0 && out[pos].BomVariantID != item.BomVariantID {
				return nil, fmt.Errorf("bom_variant_id mismatch for BOM spec")
			}
			if out[pos].BomVariantID == 0 {
				out[pos].BomVariantID = item.BomVariantID
			}
			if item.Qty > math.MaxInt64-out[pos].Qty {
				return nil, fmt.Errorf("target_qty invalid")
			}
			out[pos].Qty += item.Qty
			continue
		}
		byKey[key] = len(out)
		out = append(out, item)
	}
	return out, nil
}

func (s *Service) CreateFulfillmentOrder(ctx context.Context, token string, cmd CreateFulfillmentOrderCommand) (FulfillmentOrder, error) {
	capability, serviceCode, err := fulfillmentOrderCapability(cmd.PortalServiceCode)
	if err != nil {
		return FulfillmentOrder{}, err
	}
	current, err := s.requireCustomerWrite(ctx, token, capability)
	if err != nil {
		return FulfillmentOrder{}, err
	}
	cmd.CustomerID = current.CurrentCustomerID
	cmd.CreatedByMiniUserID = current.MiniUserID
	cmd.Actor = current.CustomerActor("")
	cmd.PortalServiceCode = serviceCode
	cmd.RecipientName = strings.TrimSpace(cmd.RecipientName)
	cmd.RecipientPhone = strings.TrimSpace(cmd.RecipientPhone)
	cmd.RecipientAddress = strings.TrimSpace(cmd.RecipientAddress)
	cmd.RecipientCompany = strings.TrimSpace(cmd.RecipientCompany)
	cmd.ProductName = strings.TrimSpace(cmd.ProductName)
	cmd.InventoryUnit = strings.TrimSpace(cmd.InventoryUnit)
	cmd.SalesUnit = normalizePortalSalesUnit(cmd.SalesUnit)
	cmd.ShippingAmount = 0
	cmd.UnitPrice = 0
	cmd.Note = strings.TrimSpace(cmd.Note)
	if cmd.RecipientName == "" {
		return FulfillmentOrder{}, fmt.Errorf("recipient_name required")
	}
	if cmd.RecipientPhone == "" {
		return FulfillmentOrder{}, fmt.Errorf("recipient_phone required")
	}
	if cmd.RecipientAddress == "" {
		return FulfillmentOrder{}, fmt.Errorf("recipient_address required")
	}
	if cmd.ProductID <= 0 {
		return FulfillmentOrder{}, fmt.Errorf("product required")
	}
	canonicalSpec := cmd.BomSpecID > 0 || cmd.BomVariantID > 0
	if canonicalSpec {
		if cmd.BomSpecID <= 0 {
			return FulfillmentOrder{}, fmt.Errorf("bom_spec_id required")
		}
		if cmd.InventoryUnit == "" {
			return FulfillmentOrder{}, fmt.Errorf("inventory_unit required")
		}
		if cmd.SpecG != 0 {
			return FulfillmentOrder{}, fmt.Errorf("BOM spec product must not use spec_g conversion")
		}
	} else if cmd.SpecG <= 0 {
		return FulfillmentOrder{}, fmt.Errorf("spec required")
	}
	if cmd.Qty <= 0 {
		return FulfillmentOrder{}, fmt.Errorf("qty required")
	}
	return s.repo.CreateFulfillmentOrder(ctx, cmd)
}

func normalizePortalSalesUnit(unit string) string {
	switch strings.TrimSpace(strings.ToLower(unit)) {
	case "box":
		return "box"
	case "bag":
		return "bag"
	default:
		return strings.TrimSpace(unit)
	}
}

func fulfillmentOrderCapability(raw string) (string, string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "directship", PortalServiceDirectShip:
		return CapabilityDirectShip, PortalServiceDirectShip, nil
	case "processing", "processingshipment", PortalServiceProcessingShipment:
		return CapabilityProcessing, PortalServiceProcessingShipment, nil
	case "productorder", PortalServiceProductOrder:
		return CapabilityProductOrder, PortalServiceProductOrder, nil
	default:
		return "", "", fmt.Errorf("service_code invalid")
	}
}

func (s *Service) requireCustomerCapability(ctx context.Context, token, capability string) (CurrentContext, error) {
	return s.requireCustomerCapabilities(ctx, token, capability)
}

func (s *Service) requireCustomerProductWorkspace(ctx context.Context, token string) (CurrentContext, error) {
	return s.requireCustomerCapabilities(ctx, token, CapabilityProductOrder, CapabilityBeanList)
}

func (s *Service) requireCustomerCapabilities(ctx context.Context, token string, capabilities ...string) (CurrentContext, error) {
	current, err := s.Me(ctx, token)
	if err != nil {
		return CurrentContext{}, err
	}
	if current.CurrentCustomerID <= 0 {
		return CurrentContext{}, ErrCustomerBindingNotFound
	}
	for _, capability := range capabilities {
		if !current.HasCapability(capability) {
			return CurrentContext{}, ErrCapabilityNotEnabled
		}
	}
	return current, nil
}

type serviceDef struct {
	key          string
	title        string
	capability   string
	capabilities []string
}

func serviceDefinition(key string) (serviceDef, error) {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "beanlist", "bean_list":
		return singleCapabilityServiceDef(ServiceKeyBeanList, "我的豆单", CapabilityBeanList), nil
	case "orders", "order", "myorders", "my_orders":
		return serviceDef{
			key:          ServiceKeyOrders,
			title:        "我的订单",
			capability:   CapabilityProductOrder,
			capabilities: []string{CapabilityProductOrder, CapabilityDirectShip, CapabilityShippingQuery, CapabilityMall},
		}, nil
	case "productorder", "product_order":
		return singleCapabilityServiceDef(ServiceKeyProductOrder, "商品下单", CapabilityProductOrder), nil
	case "directship", "direct_ship":
		return singleCapabilityServiceDef(ServiceKeyDirectShip, "一件代发", CapabilityDirectShip), nil
	case "processing":
		return singleCapabilityServiceDef(ServiceKeyProcessing, "代加工", CapabilityProcessing), nil
	case "inventory", "inventory_custody":
		return singleCapabilityServiceDef(ServiceKeyInventory, "我的库存", CapabilityInventoryCustody), nil
	case "shipping", "shipping_query":
		return singleCapabilityServiceDef(ServiceKeyShipping, "物流查询", CapabilityShippingQuery), nil
	case "settlement":
		return singleCapabilityServiceDef(ServiceKeySettlement, "结算中心", CapabilitySettlement), nil
	default:
		return serviceDef{}, fmt.Errorf("service key invalid")
	}
}

func singleCapabilityServiceDef(key, title, capability string) serviceDef {
	return serviceDef{key: key, title: title, capability: capability, capabilities: []string{capability}}
}

func serviceKeyContainsOrders(key string) bool {
	return key == ServiceKeyOrders
}

func normalizeLoginResult(result LoginResult) LoginResult {
	result.ThemeKey = NormalizePortalThemeKey(result.ThemeKey)
	result.MiniappEntryMode = NormalizeMiniappEntryMode(result.MiniappEntryMode)
	return result
}

func normalizeCurrentContext(current CurrentContext) CurrentContext {
	current.ThemeKey = NormalizePortalThemeKey(current.ThemeKey)
	current.MiniappEntryMode = NormalizeMiniappEntryMode(current.MiniappEntryMode)
	return current
}

func normalizePortalAdminCustomer(customer PortalAdminCustomer) PortalAdminCustomer {
	if strings.TrimSpace(customer.CustomerType) == "" {
		customer.CustomerType = "retail"
	}
	customer.ThemeKey = NormalizePortalThemeKey(customer.ThemeKey)
	customer.MiniappEntryMode = NormalizeMiniappEntryMode(customer.MiniappEntryMode)
	customer.CapabilityTemplateKey = normalizePortalAdminCapabilityTemplateKey(customer.CapabilityTemplateKey)
	if customer.ERPBinding != nil {
		customer.ERPBinding.Role = firstNonEmpty(customer.ERPBinding.Role, "customer")
		customer.ERPBinding.Status = normalizePortalERPBindingStatus(customer.ERPBinding.Status)
	}
	return customer
}

func normalizePortalAdminCapabilityTemplateKey(value string) string {
	raw := strings.TrimSpace(value)
	if raw == "" {
		return ""
	}
	if normalized := NormalizeCapabilityTemplateKey(raw); normalized != "" {
		return normalized
	}
	return raw
}

func normalizePortalERPBindingStatus(value string) string {
	switch strings.TrimSpace(value) {
	case "inactive":
		return "inactive"
	default:
		return "active"
	}
}

func NormalizePortalThemeKey(value string) string {
	switch strings.TrimSpace(value) {
	case PortalThemeCoffeeFactory:
		return PortalThemeCoffeeFactory
	case PortalThemeCleanOps:
		return PortalThemeCleanOps
	case PortalThemePremiumPartner:
		return PortalThemePremiumPartner
	default:
		return PortalThemeCoffeeFactory
	}
}

func NormalizeMiniappEntryMode(value string) string {
	switch strings.TrimSpace(value) {
	case MiniappEntryModeMall:
		return MiniappEntryModeMall
	default:
		return MiniappEntryModeServices
	}
}

func normalizeMallProductCommand(cmd SaveMallProductCommand) SaveMallProductCommand {
	cmd.Title = strings.Join(strings.Fields(strings.TrimSpace(cmd.Title)), " ")
	cmd.Subtitle = strings.Join(strings.Fields(strings.TrimSpace(cmd.Subtitle)), " ")
	cmd.Description = strings.TrimSpace(cmd.Description)
	cmd.ImageURL = strings.TrimSpace(cmd.ImageURL)
	cmd.Actor = strings.TrimSpace(cmd.Actor)
	if cmd.BomSpecID > 0 || cmd.BomVariantID > 0 {
		cmd.SpecG = 0
	} else if cmd.SpecG <= 0 {
		cmd.SpecG = 454
	}
	cmd.TemplateKey = NormalizeMallTemplateKey(cmd.TemplateKey)
	cmd.Status = NormalizeMallProductStatus(cmd.Status)
	return cmd
}

func normalizeMallProduct(row MallProduct) MallProduct {
	row.Title = strings.Join(strings.Fields(strings.TrimSpace(row.Title)), " ")
	row.Subtitle = strings.Join(strings.Fields(strings.TrimSpace(row.Subtitle)), " ")
	row.Description = strings.TrimSpace(row.Description)
	row.ImageURL = strings.TrimSpace(row.ImageURL)
	row.SpecName = strings.Join(strings.Fields(strings.TrimSpace(row.SpecName)), " ")
	row.InventoryUnit = strings.TrimSpace(row.InventoryUnit)
	if row.BomSpecID > 0 || row.BomVariantID > 0 {
		row.SpecG = 0
	} else if row.SpecG <= 0 {
		row.SpecG = 454
	}
	row.TemplateKey = NormalizeMallTemplateKey(row.TemplateKey)
	row.Status = NormalizeMallProductStatus(row.Status)
	if row.ProductKind == "drip_bag" && row.MallPrice <= 0 && row.UnitPrice > 0 {
		row.MallPrice = row.UnitPrice
	}
	return row
}

func NormalizeMallProductStatus(value string) string {
	switch strings.TrimSpace(value) {
	case MallProductStatusPublished:
		return MallProductStatusPublished
	default:
		return MallProductStatusDraft
	}
}

func NormalizeMallTemplateKey(value string) string {
	switch strings.TrimSpace(value) {
	case MallTemplateHero:
		return MallTemplateHero
	case MallTemplateCompact:
		return MallTemplateCompact
	case MallTemplateWide:
		return MallTemplateWide
	default:
		return MallTemplateHero
	}
}

func normalizeServicePageFilter(filter ServicePageFilter) ServicePageFilter {
	out := ServicePageFilter{
		Page: filter.Page, PageSize: filter.PageSize, OrderID: max(0, filter.OrderID), OrderKind: strings.TrimSpace(filter.OrderKind), Progress: strings.TrimSpace(filter.Progress),
		Query:         strings.Join(strings.Fields(strings.TrimSpace(filter.Query)), " "),
		DateFrom:      normalizeDateString(filter.DateFrom),
		DateTo:        normalizeDateString(filter.DateTo),
		ProcessStatus: normalizeStatusFilter(filter.ProcessStatus),
		PayStatus:     normalizeStatusFilter(filter.PayStatus),
		ShipStatus:    normalizeStatusFilter(filter.ShipStatus),
	}
	if out.DateFrom != "" && out.DateTo != "" {
		from, _ := time.Parse("2006-01-02", out.DateFrom)
		to, _ := time.Parse("2006-01-02", out.DateTo)
		if from.After(to) {
			out.DateFrom, out.DateTo = out.DateTo, out.DateFrom
		}
	}
	return out
}

func normalizeStatusFilter(value string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
}

func normalizeDateString(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if _, err := time.Parse("2006-01-02", value); err != nil {
		return ""
	}
	return value
}

func DefaultCapabilityOptions() []CapabilityOption {
	return []CapabilityOption{
		{Code: CapabilityBeanList, Label: "我的豆单", Description: "查看客户专属豆单；没有专属豆单时默认查看系统最新已发布豆单"},
		{Code: CapabilityMall, Label: "商城下单", Description: "面向 C 端客户展示商城、浏览上架商品并提交订单"},
		{Code: CapabilityProductOrder, Label: "商品下单", Description: "查看可下单商品和自己的历史订单"},
		{Code: CapabilityDirectShip, Label: "一件代发", Description: "查看代发批次、订单生产和发货状态"},
		{Code: CapabilityProcessing, Label: "代加工", Description: "查看托管库存并提交加工申请"},
		{Code: CapabilityInventoryCustody, Label: "我的库存", Description: "查看客户托管的生豆、成品和包材库存"},
		{Code: CapabilitySettlement, Label: "结算中心", Description: "查看费用明细和结算单"},
	}
}

func DefaultCapabilityTemplates() []CapabilityTemplate {
	return []CapabilityTemplate{
		{
			Key:              CapabilityTemplateProcessingFulfillment,
			Active:           true,
			SortOrder:        10,
			Label:            "客户代加工履约",
			Description:      "客户登录后查看原料库存、生产进度、成品库存、代发订单、费用和结算，并提交代加工和代发需求",
			ThemeKey:         PortalThemeCoffeeFactory,
			MiniappEntryMode: MiniappEntryModeServices,
			ERPRoleCodes:     []string{},
			ERPPermissions:   []string{"customer_processing.read", "customer_processing.submit"},
			ERPViewKeys:      []string{"customerProcessingPortal"},
			Capabilities: capabilityTemplateOptions(map[string]map[string]any{
				CapabilityDirectShip:       {"customer_sender": true, "external_recipients": true},
				CapabilityProcessing:       {},
				CapabilityInventoryCustody: {},
				CapabilitySettlement:       {},
			}),
		},
		{
			Key:              CapabilityTemplatePublicSKUDirectShip,
			Active:           true,
			SortOrder:        20,
			Label:            "公共 SKU 小批量代发",
			Description:      "客户使用公共 SKU，可维护客户专属 SKU 名称，默认寄件人为客户自己，收件人为客户的终端客户",
			ThemeKey:         PortalThemeCleanOps,
			MiniappEntryMode: MiniappEntryModeServices,
			ERPRoleCodes:     []string{},
			ERPPermissions:   []string{"customer_processing.read", "customer_processing.submit"},
			ERPViewKeys:      []string{"customerProcessingPortal"},
			Capabilities: capabilityTemplateOptions(map[string]map[string]any{
				CapabilityProductOrder: {
					"public_sku_aliases": true,
				},
				CapabilityDirectShip: {
					"public_sku_aliases":  true,
					"customer_sender":     true,
					"external_recipients": true,
					"small_batch_price_rule": map[string]any{
						"enabled":      true,
						"threshold_lb": 14,
						"tier_min_lb":  15,
						"tier_max_lb":  28,
					},
				},
				CapabilitySettlement: {},
			}),
		},
		{
			Key:              CapabilityTemplateChannelDirectShip,
			Active:           true,
			SortOrder:        25,
			Label:            "渠道代发/商品下单",
			Description:      "渠道客户按指定客户价格表提交商品订单，收件人为渠道客户的终端收件人，不新增客户档案",
			ThemeKey:         PortalThemeCleanOps,
			MiniappEntryMode: MiniappEntryModeServices,
			ERPRoleCodes:     []string{},
			ERPPermissions:   []string{"customer_processing.read", "customer_processing.submit"},
			ERPViewKeys:      []string{"customerProcessingPortal"},
			Capabilities: capabilityTemplateOptions(map[string]map[string]any{
				CapabilityProductOrder: {
					"public_sku_aliases": true,
				},
				CapabilityDirectShip: {
					"public_sku_aliases":  true,
					"customer_sender":     true,
					"external_recipients": true,
					"small_batch_price_rule": map[string]any{
						"enabled":      true,
						"threshold_lb": 14,
						"tier_min_lb":  15,
						"tier_max_lb":  28,
					},
				},
				CapabilitySettlement: {},
			}),
		},
		{
			Key:              CapabilityTemplateRetailMall,
			Active:           true,
			SortOrder:        30,
			Label:            "零售商城客户",
			Description:      "零售和电商客户默认进入商城，可在商城下单并查看商城订单记录",
			ThemeKey:         PortalThemeCleanOps,
			MiniappEntryMode: MiniappEntryModeMall,
			ERPRoleCodes:     []string{},
			ERPPermissions:   []string{},
			ERPViewKeys:      []string{},
			Capabilities: capabilityTemplateOptions(map[string]map[string]any{
				CapabilityMall: {},
			}),
		},
	}
}

func CustomerCapabilityTemplateByKey(key string) (CapabilityTemplate, bool) {
	key = NormalizeCapabilityTemplateKey(key)
	if key == "" {
		return CapabilityTemplate{}, false
	}
	for _, template := range DefaultCapabilityTemplates() {
		if template.Key == key {
			return template, true
		}
	}
	return CapabilityTemplate{}, false
}

func mergeCapabilityTemplates(rows []CapabilityTemplate) []CapabilityTemplate {
	out := DefaultCapabilityTemplates()
	positions := make(map[string]int, len(out))
	for i := range out {
		positions[out[i].Key] = i
	}
	for _, row := range rows {
		template, ok := normalizeCapabilityTemplate(row)
		if !ok {
			continue
		}
		if idx, ok := positions[template.Key]; ok {
			out[idx] = template
			continue
		}
		positions[template.Key] = len(out)
		out = append(out, template)
	}
	sortCapabilityTemplatesForTree(out)
	return out
}

func sortCapabilityTemplatesForTree(rows []CapabilityTemplate) {
	indexByKey := make(map[string]int, len(rows))
	for i, row := range rows {
		indexByKey[row.Key] = i
	}
	sort.SliceStable(rows, func(i, j int) bool {
		left := rows[i]
		right := rows[j]
		leftRoot := templateTreeRoot(left, rows, indexByKey)
		rightRoot := templateTreeRoot(right, rows, indexByKey)
		if leftRoot != rightRoot {
			return templateSortValue(leftRoot, rows, indexByKey) < templateSortValue(rightRoot, rows, indexByKey)
		}
		if left.ParentTemplateKey != right.ParentTemplateKey {
			if left.Key == right.ParentTemplateKey {
				return true
			}
			if right.Key == left.ParentTemplateKey {
				return false
			}
			return left.ParentTemplateKey < right.ParentTemplateKey
		}
		if left.SortOrder != right.SortOrder {
			return left.SortOrder < right.SortOrder
		}
		return left.Key < right.Key
	})
}

func templateTreeRoot(row CapabilityTemplate, rows []CapabilityTemplate, indexByKey map[string]int) string {
	seen := map[string]bool{}
	current := row
	for current.ParentTemplateKey != "" && !seen[current.Key] {
		seen[current.Key] = true
		idx, ok := indexByKey[current.ParentTemplateKey]
		if !ok {
			break
		}
		current = rows[idx]
	}
	return current.Key
}

func templateSortValue(key string, rows []CapabilityTemplate, indexByKey map[string]int) int {
	if idx, ok := indexByKey[key]; ok {
		return rows[idx].SortOrder
	}
	return 0
}

func normalizeCapabilityTemplate(input CapabilityTemplate) (CapabilityTemplate, bool) {
	key := NormalizeCapabilityTemplateKey(input.Key)
	if key == "" {
		return CapabilityTemplate{}, false
	}
	parentKey := NormalizeCapabilityTemplateKey(input.ParentTemplateKey)
	if parentKey == key {
		return CapabilityTemplate{}, false
	}
	defaultTemplate, ok := CustomerCapabilityTemplateByKey(key)
	if !ok && parentKey != "" {
		defaultTemplate, ok = CustomerCapabilityTemplateByKey(parentKey)
	}
	if !ok {
		defaultTemplate = CapabilityTemplate{
			Key:              key,
			Label:            key,
			ThemeKey:         PortalThemeCoffeeFactory,
			MiniappEntryMode: MiniappEntryModeServices,
			ERPRoleCodes:     []string{},
			ERPPermissions:   []string{},
			ERPViewKeys:      []string{},
			Capabilities:     capabilityTemplateOptions(map[string]map[string]any{}),
			Active:           true,
		}
	}
	input.Key = key
	input.ParentTemplateKey = parentKey
	input.Label = firstNonEmpty(input.Label, defaultTemplate.Label)
	input.Description = firstNonEmpty(input.Description, defaultTemplate.Description)
	input.ThemeKey = NormalizePortalThemeKey(firstNonEmpty(input.ThemeKey, defaultTemplate.ThemeKey))
	input.MiniappEntryMode = NormalizeMiniappEntryMode(firstNonEmpty(input.MiniappEntryMode, defaultTemplate.MiniappEntryMode))
	input.ERPRoleCodes = []string{}
	if !templateERPWorkbenchDisallowed(input) {
		input.ERPPermissions = normalizedStringListOrDefault(input.ERPPermissions, defaultTemplate.ERPPermissions)
		input.ERPViewKeys = normalizedStringListOrDefault(input.ERPViewKeys, defaultTemplate.ERPViewKeys)
	} else {
		input.ERPPermissions = []string{}
		input.ERPViewKeys = []string{}
	}
	if len(input.Capabilities) == 0 {
		input.Capabilities = cloneCapabilityOptions(defaultTemplate.Capabilities)
	} else {
		input.Capabilities = normalizeTemplateCapabilityOptions(input.Capabilities)
	}
	input.UpdatedAt = strings.TrimSpace(input.UpdatedAt)
	input.UpdatedBy = strings.TrimSpace(input.UpdatedBy)
	return input, true
}

func templateERPWorkbenchDisallowed(template CapabilityTemplate) bool {
	key := NormalizeCapabilityTemplateKey(template.Key)
	if key == "" {
		return false
	}
	defaultTemplate, ok := CustomerCapabilityTemplateByKey(key)
	if ok {
		return !defaultTemplate.ExposesERPWorkbench()
	}
	parentKey := NormalizeCapabilityTemplateKey(template.ParentTemplateKey)
	if parentKey == "" {
		return false
	}
	parentTemplate, ok := CustomerCapabilityTemplateByKey(parentKey)
	return ok && !parentTemplate.ExposesERPWorkbench()
}

func normalizedStringListOrDefault(values, fallback []string) []string {
	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	if len(out) > 0 {
		return out
	}
	return cloneStringList(fallback)
}

func cloneStringList(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			out = append(out, value)
		}
	}
	return out
}

func cloneCapabilityOptions(values []CapabilityOption) []CapabilityOption {
	out := make([]CapabilityOption, 0, len(values))
	for _, value := range values {
		value.Config = copyCapabilityConfig(value.Config)
		out = append(out, value)
	}
	return out
}

func NormalizeCapabilityTemplateKey(value string) string {
	key := strings.TrimSpace(value)
	switch key {
	case CapabilityTemplateProcessingFulfillment:
		return CapabilityTemplateProcessingFulfillment
	case CapabilityTemplatePublicSKUDirectShip:
		return CapabilityTemplatePublicSKUDirectShip
	case CapabilityTemplateChannelDirectShip:
		return CapabilityTemplateChannelDirectShip
	case CapabilityTemplateRetailMall:
		return CapabilityTemplateRetailMall
	}
	if len(key) < 2 || len(key) > 64 {
		return ""
	}
	for _, ch := range key {
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '_' {
			continue
		}
		return ""
	}
	return key
}

func normalizeTemplateCapabilityOptions(input []CapabilityOption) []CapabilityOption {
	out := completeCapabilityOptions(normalizeCapabilityOptions(input))
	for i := range out {
		out[i].Config = normalizeTemplateCapabilityConfig(out[i].Code, out[i].Config)
	}
	return out
}

func normalizeTemplateCapabilityConfig(code string, config map[string]any) map[string]any {
	out := copyCapabilityConfig(config)
	switch code {
	case CapabilityProductOrder:
		out["public_sku_aliases"] = boolFromAny(out["public_sku_aliases"])
	case CapabilityDirectShip:
		out["public_sku_aliases"] = boolFromAny(out["public_sku_aliases"])
		out["customer_sender"] = boolFromAny(out["customer_sender"])
		out["external_recipients"] = boolFromAny(out["external_recipients"])
		out["small_batch_price_rule"] = smallBatchPriceRuleConfig(out["small_batch_price_rule"])
	}
	return out
}

func smallBatchPriceRuleConfig(value any) map[string]any {
	rule := normalizeSmallBatchPriceRule(mapFromAny(value))
	return map[string]any{
		"enabled":      rule.Enabled,
		"threshold_lb": rule.ThresholdLB,
		"tier_min_lb":  rule.TierMinLB,
		"tier_max_lb":  rule.TierMaxLB,
	}
}

func mapFromAny(value any) map[string]any {
	switch got := value.(type) {
	case map[string]any:
		return got
	default:
		return map[string]any{}
	}
}

func capabilityTemplateOptions(enabled map[string]map[string]any) []CapabilityOption {
	out := DefaultCapabilityOptions()
	for i := range out {
		if config, ok := enabled[out[i].Code]; ok {
			out[i].Enabled = true
			out[i].Config = copyCapabilityConfig(config)
		} else {
			out[i].Enabled = false
			out[i].Config = map[string]any{}
		}
	}
	return out
}

func copyCapabilityConfig(config map[string]any) map[string]any {
	if config == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(config))
	for k, v := range config {
		out[k] = v
	}
	return out
}

func (t CapabilityTemplate) HasCapability(code string) bool {
	code = strings.TrimSpace(code)
	for _, capability := range t.Capabilities {
		if capability.Code == code && capability.Enabled {
			return true
		}
	}
	return false
}

func (t CapabilityTemplate) ExposesERPWorkbench() bool {
	return hasNonEmptyString(t.ERPPermissions) || hasNonEmptyString(t.ERPViewKeys)
}

func hasNonEmptyString(values []string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return true
		}
	}
	return false
}

func (t CapabilityTemplate) SmallBatchPriceRule() SmallBatchPriceRule {
	for _, capability := range t.Capabilities {
		if capability.Code != CapabilityDirectShip || !capability.Enabled {
			continue
		}
		raw, _ := capability.Config["small_batch_price_rule"].(map[string]any)
		return normalizeSmallBatchPriceRule(raw)
	}
	return SmallBatchPriceRule{}
}

func normalizeSmallBatchPriceRule(raw map[string]any) SmallBatchPriceRule {
	rule := SmallBatchPriceRule{
		Enabled:     boolFromAny(raw["enabled"]),
		ThresholdLB: floatFromAny(raw["threshold_lb"]),
		TierMinLB:   floatFromAny(raw["tier_min_lb"]),
		TierMaxLB:   floatFromAny(raw["tier_max_lb"]),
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

func boolFromAny(value any) bool {
	got, _ := value.(bool)
	return got
}

func floatFromAny(value any) float64 {
	switch got := value.(type) {
	case int:
		return float64(got)
	case int64:
		return float64(got)
	case float64:
		return got
	case float32:
		return float64(got)
	default:
		return 0
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}

func completeCapabilityOptions(existing []CapabilityOption) []CapabilityOption {
	byCode := map[string]CapabilityOption{}
	for _, item := range existing {
		code := strings.TrimSpace(item.Code)
		if code == "" {
			continue
		}
		item.Code = code
		if item.Config == nil {
			item.Config = map[string]any{}
		}
		byCode[code] = item
	}
	out := DefaultCapabilityOptions()
	for i, item := range out {
		if got, ok := byCode[item.Code]; ok {
			out[i].Enabled = got.Enabled
			out[i].Config = got.Config
			if strings.TrimSpace(got.Label) != "" {
				out[i].Label = strings.TrimSpace(got.Label)
			}
			if strings.TrimSpace(got.Description) != "" {
				out[i].Description = strings.TrimSpace(got.Description)
			}
		}
	}
	return out
}

func normalizeCapabilityOptions(input []CapabilityOption) []CapabilityOption {
	known := map[string]bool{}
	for _, item := range DefaultCapabilityOptions() {
		known[item.Code] = true
	}
	byCode := map[string]CapabilityOption{}
	for _, item := range input {
		code := strings.TrimSpace(item.Code)
		if !known[code] {
			continue
		}
		item.Code = code
		if item.Config == nil {
			item.Config = map[string]any{}
		}
		byCode[code] = item
	}
	out := make([]CapabilityOption, 0, len(byCode))
	for _, item := range DefaultCapabilityOptions() {
		if got, ok := byCode[item.Code]; ok {
			got.Label = item.Label
			got.Description = item.Description
			out = append(out, got)
		}
	}
	return out
}

func serviceSummary(page ServicePage) []ServiceMetric {
	switch page.Key {
	case ServiceKeyBeanList:
		return []ServiceMetric{{Label: "已发布豆单", Value: fmt.Sprintf("%d", len(page.BeanLists))}}
	case ServiceKeyOrders:
		return []ServiceMetric{{Label: "近期订单", Value: fmt.Sprintf("%d", len(page.Orders))}}
	case ServiceKeyProductOrder:
		return []ServiceMetric{{Label: "可见商品", Value: fmt.Sprintf("%d", len(page.Products))}, {Label: "近期订单", Value: fmt.Sprintf("%d", len(page.Orders))}}
	case ServiceKeyDirectShip:
		return []ServiceMetric{{Label: "导入批次", Value: fmt.Sprintf("%d", len(page.DirectShipBatches))}, {Label: "近期订单", Value: fmt.Sprintf("%d", len(page.Orders))}}
	case ServiceKeyProcessing:
		return []ServiceMetric{{Label: "加工申请", Value: fmt.Sprintf("%d", len(page.ProcessingRequests))}, {Label: "托管库存", Value: fmt.Sprintf("%d", len(page.Inventory))}}
	case ServiceKeyInventory:
		return []ServiceMetric{{Label: "库存项目", Value: fmt.Sprintf("%d", len(page.Inventory))}}
	case ServiceKeyShipping:
		return []ServiceMetric{{Label: "订单 / 物流", Value: fmt.Sprintf("%d", len(page.Orders))}}
	case ServiceKeySettlement:
		return settlementAccountingSummary(page.Orders)
	default:
		return []ServiceMetric{}
	}
}

func settlementAccountingSummary(orders []CustomerOrderSummary) []ServiceMetric {
	var total, paid, unpaid float64
	unpaidOrders := 0
	for _, order := range orders {
		amount := parseAccountingAmount(order.GrandTotal)
		total += amount
		if isPaidOrderStatus(order.PayStatus) {
			paid += amount
			continue
		}
		deposit := parseAccountingAmount(order.PrepaymentAmount)
		paid += deposit
		unpaid += math.Max(0, amount-deposit)
		unpaidOrders++
	}
	return []ServiceMetric{
		{Label: "应收总额", Value: formatAccountingAmount(total)},
		{Label: "待结算金额", Value: formatAccountingAmount(unpaid)},
		{Label: "未付款订单", Value: fmt.Sprintf("%d", unpaidOrders)},
		{Label: "已付款金额", Value: formatAccountingAmount(paid)},
	}
}

func parseAccountingAmount(value string) float64 {
	amount, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return 0
	}
	return amount
}

func formatAccountingAmount(value float64) string {
	return fmt.Sprintf("%.2f", value)
}

func isPaidOrderStatus(value string) bool {
	status := strings.ToLower(strings.TrimSpace(value))
	return strings.Contains(status, "已付") || strings.Contains(status, "已收") || strings.Contains(status, "已支付") || strings.Contains(status, "paid")
}
