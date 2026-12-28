package materials

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	catalogapp "orderapp/internal/application/catalog"
)

type BeanProfile struct {
	Origin            string `json:"origin"`
	ProcessingStation string `json:"processing_station"`
	Variety           string `json:"variety"`
	ProcessMethod     string `json:"process_method"`
	Grade             string `json:"grade"`
	Altitude          string `json:"altitude"`
	Flavor            string `json:"flavor"`
	BeanListNote      string `json:"bean_list_note"`
}

type PackProfile struct {
	SizeSpec   string `json:"size_spec"`
	Dimensions string `json:"dimensions"`
	Material   string `json:"material"`
	Capacity   string `json:"capacity"`
	Color      string `json:"color"`
	Note       string `json:"note"`
}

type Material struct {
	ID                         int64                        `json:"id"`
	Code                       string                       `json:"code"`
	Name                       string                       `json:"name"`
	Kind                       string                       `json:"kind"`
	IsSemiFinished             bool                         `json:"is_semi_finished"`
	SupplyMode                 string                       `json:"supply_mode"`
	CanManufacture             bool                         `json:"can_manufacture"`
	Unit                       string                       `json:"unit"`
	CostUnit                   string                       `json:"cost_unit"`
	BatchNo                    string                       `json:"batch_no"`
	PurchasePrice              float64                      `json:"purchase_price"`
	SalePrice                  float64                      `json:"sale_price"`
	OnhandG                    int64                        `json:"onhand_g"`
	OnhandUnits                int64                        `json:"onhand_units"`
	StockQty                   float64                      `json:"stock_qty"`
	MinLevelG                  int64                        `json:"min_level_g"`
	MinLevelUnits              int64                        `json:"min_level_units"`
	MinLevelQty                float64                      `json:"min_level_qty"`
	IndustryFieldTemplateID    int64                        `json:"industry_field_template_id"`
	IndustryFields             []MaterialIndustryFieldValue `json:"industry_fields"`
	ClassificationGroupID      int64                        `json:"classification_group_id"`
	ClassificationGroupName    string                       `json:"classification_group_name"`
	ClassificationCategoryID   int64                        `json:"classification_category_id"`
	ClassificationCategoryName string                       `json:"classification_category_name"`
	BeanProfile                *BeanProfile                 `json:"bean_profile,omitempty"`
	PackProfile                *PackProfile                 `json:"pack_profile,omitempty"`
	UpdatedAt                  string                       `json:"updated_at"`
	DeprecatedAt               string                       `json:"deprecated_at,omitempty"`
	OwnerType                  string                       `json:"owner_type"`
	OwnerCustomerID            int64                        `json:"owner_customer_id"`
	OwnerName                  string                       `json:"owner_name"`
}

const (
	OwnerTypeFactory  = "factory"
	OwnerTypeCustomer = "customer"
)

type MaterialInput struct {
	Code                    string                       `json:"code"`
	Name                    string                       `json:"name"`
	Kind                    string                       `json:"kind"`
	IsSemiFinished          bool                         `json:"is_semi_finished"`
	IsSemiFinishedSet       bool                         `json:"-"`
	SupplyMode              string                       `json:"supply_mode,omitempty"`
	Unit                    string                       `json:"unit"`
	CostUnit                string                       `json:"cost_unit"`
	BatchNo                 string                       `json:"batch_no"`
	PurchasePrice           float64                      `json:"purchase_price"`
	PurchasePriceSet        bool                         `json:"-"`
	SalePrice               float64                      `json:"sale_price"`
	OnhandG                 int64                        `json:"onhand_g"`
	OnhandUnits             int64                        `json:"onhand_units"`
	MinLevelG               int64                        `json:"min_level_g"`
	MinLevelUnits           int64                        `json:"min_level_units"`
	MinLevelQty             float64                      `json:"min_level_qty"`
	IndustryFieldTemplateID int64                        `json:"industry_field_template_id"`
	IndustryFields          []MaterialIndustryFieldValue `json:"industry_fields"`
	BeanProfile             *BeanProfile                 `json:"bean_profile,omitempty"`
	PackProfile             *PackProfile                 `json:"pack_profile,omitempty"`
}

func (in *MaterialInput) UnmarshalJSON(data []byte) error {
	type materialInputAlias MaterialInput
	var payload struct {
		*materialInputAlias
		IsSemiFinished *bool    `json:"is_semi_finished"`
		SupplyMode     *string  `json:"supply_mode"`
		PurchasePrice  *float64 `json:"purchase_price"`
	}
	payload.materialInputAlias = (*materialInputAlias)(in)
	if err := json.Unmarshal(data, &payload); err != nil {
		return err
	}
	if payload.IsSemiFinished != nil {
		in.IsSemiFinished = *payload.IsSemiFinished
		in.IsSemiFinishedSet = true
	}
	if payload.SupplyMode != nil {
		in.SupplyMode = *payload.SupplyMode
	}
	if payload.PurchasePrice != nil {
		in.PurchasePrice = *payload.PurchasePrice
		in.PurchasePriceSet = true
	}
	return nil
}

type MaterialIndustryFieldValue struct {
	FieldKey  string `json:"field_key"`
	ValueText string `json:"value_text"`
}

type MaterialClassificationCategory struct {
	ID        int64  `json:"id"`
	GroupID   int64  `json:"group_id"`
	Name      string `json:"name"`
	SortOrder int    `json:"sort_order"`
}

type MaterialClassificationGroup struct {
	ID         int64                            `json:"id"`
	Name       string                           `json:"name"`
	SortOrder  int                              `json:"sort_order"`
	Categories []MaterialClassificationCategory `json:"categories"`
}

type ListCommand struct {
	Query             string
	Active            string
	Limit             int
	Offset            int
	IncludeDeprecated bool
	CustomerID        int64
	OwnerType         string
}

type CreateCommand struct {
	Actor                string
	Input                MaterialInput
	OwnerType            string
	OwnerCustomerID      int64
	CopiedFromMaterialID int64
}

type ChangeOwnerCommand struct {
	Actor           string
	ID              int64
	OwnerType       string
	OwnerCustomerID int64
}

type UpdateCommand struct {
	Actor string
	ID    int64
	Input MaterialInput
}

type DeprecateCommand struct {
	Actor string
	ID    int64
}

type SaveClassificationGroupCommand struct {
	Actor     string
	ID        int64
	Name      string
	SortOrder int
}

type DeleteClassificationGroupCommand struct {
	Actor string
	ID    int64
}

type SaveClassificationCategoryCommand struct {
	Actor     string
	ID        int64
	GroupID   int64
	Name      string
	SortOrder int
}

type DeleteClassificationCategoryCommand struct {
	Actor string
	ID    int64
}

type AssignClassificationCommand struct {
	Actor       string
	MaterialIDs []int64
	GroupID     int64
	CategoryID  int64
}

var (
	ErrClassificationCustomer = errors.New("客户不存在或已停用")
	ErrClassificationMode     = errors.New("请选择默认物料分组或客户分组")
)

type Repository interface {
	CustomerClassificationMode(ctx context.Context, customerID int64) (string, bool, error)
	SaveCustomerClassificationMode(ctx context.Context, customerID int64, mode, actor string) error
	CustomerCatalogNodes(context.Context, int64) ([]catalogapp.CustomerCatalogNode, error)
	CreateBatch(ctx context.Context, cmd CreateBatchCommand) ([]Material, error)
	List(ctx context.Context, cmd ListCommand) ([]Material, error)
	Create(ctx context.Context, cmd CreateCommand) (Material, error)
	Update(ctx context.Context, cmd UpdateCommand) (Material, error)
	Deprecate(ctx context.Context, cmd DeprecateCommand) (Material, error)
	ListClassificationGroups(ctx context.Context) ([]MaterialClassificationGroup, error)
	SaveClassificationGroup(ctx context.Context, cmd SaveClassificationGroupCommand) (MaterialClassificationGroup, error)
	DeleteClassificationGroup(ctx context.Context, cmd DeleteClassificationGroupCommand) error
	SaveClassificationCategory(ctx context.Context, cmd SaveClassificationCategoryCommand) (MaterialClassificationCategory, error)
	DeleteClassificationCategory(ctx context.Context, cmd DeleteClassificationCategoryCommand) error
	AssignClassification(ctx context.Context, cmd AssignClassificationCommand) error
	ChangeOwner(ctx context.Context, cmd ChangeOwnerCommand) (Material, error)
	ResolveBoundCustomerID(ctx context.Context, employeeID int64) (int64, error)
}

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) List(ctx context.Context, cmd ListCommand) ([]Material, error) {
	return s.repo.List(ctx, cmd)
}

func (s *Service) Create(ctx context.Context, cmd CreateCommand) (Material, error) {
	if cmd.Input.PurchasePrice != 0 {
		return Material{}, fmt.Errorf("新建物料不能设置采购价，请在采购入库或盘点调整中维护成本")
	}
	ownerType, ownerCustomerID, err := normalizeOwner(cmd.OwnerType, cmd.OwnerCustomerID)
	if err != nil {
		return Material{}, err
	}
	cmd.OwnerType = ownerType
	cmd.OwnerCustomerID = ownerCustomerID
	if cmd.CopiedFromMaterialID < 0 {
		return Material{}, fmt.Errorf("invalid copied material id")
	}
	return s.repo.Create(ctx, cmd)
}

func (s *Service) ChangeOwner(ctx context.Context, cmd ChangeOwnerCommand) (Material, error) {
	if cmd.ID <= 0 {
		return Material{}, fmt.Errorf("invalid material id")
	}
	ownerType, ownerCustomerID, err := normalizeOwner(cmd.OwnerType, cmd.OwnerCustomerID)
	if err != nil {
		return Material{}, err
	}
	cmd.Actor = strings.TrimSpace(cmd.Actor)
	cmd.OwnerType = ownerType
	cmd.OwnerCustomerID = ownerCustomerID
	return s.repo.ChangeOwner(ctx, cmd)
}

func (s *Service) CustomerClassificationMode(ctx context.Context, customerID int64) (string, bool, error) {
	return s.repo.CustomerClassificationMode(ctx, customerID)
}

func (s *Service) SaveCustomerClassificationMode(ctx context.Context, customerID int64, mode, actor string) error {
	if mode != "default" && mode != "customer" {
		return ErrClassificationMode
	}
	return s.repo.SaveCustomerClassificationMode(ctx, customerID, mode, actor)
}

func (s *Service) CustomerCatalogNodes(ctx context.Context, customerID int64) ([]catalogapp.CustomerCatalogNode, error) {
	return s.repo.CustomerCatalogNodes(ctx, customerID)
}

func (s *Service) ResolveBoundCustomerID(ctx context.Context, employeeID int64) (int64, error) {
	if employeeID <= 0 {
		return 0, nil
	}
	return s.repo.ResolveBoundCustomerID(ctx, employeeID)
}

func normalizeOwner(ownerType string, ownerCustomerID int64) (string, int64, error) {
	switch strings.ToLower(strings.TrimSpace(ownerType)) {
	case OwnerTypeFactory:
		if ownerCustomerID != 0 {
			return "", 0, fmt.Errorf("本公司物料不能设置归属客户")
		}
		return OwnerTypeFactory, 0, nil
	case OwnerTypeCustomer:
		if ownerCustomerID <= 0 {
			return "", 0, fmt.Errorf("客户物料必须选择一个归属客户")
		}
		return OwnerTypeCustomer, ownerCustomerID, nil
	default:
		return "", 0, fmt.Errorf("请选择物料归属：本公司或客户")
	}
}

func (s *Service) Update(ctx context.Context, cmd UpdateCommand) (Material, error) {
	return s.repo.Update(ctx, cmd)
}

func (s *Service) Deprecate(ctx context.Context, cmd DeprecateCommand) (Material, error) {
	return s.repo.Deprecate(ctx, cmd)
}

func (s *Service) ListClassificationGroups(ctx context.Context) ([]MaterialClassificationGroup, error) {
	return s.repo.ListClassificationGroups(ctx)
}

func (s *Service) SaveClassificationGroup(ctx context.Context, cmd SaveClassificationGroupCommand) (MaterialClassificationGroup, error) {
	return s.repo.SaveClassificationGroup(ctx, cmd)
}

func (s *Service) DeleteClassificationGroup(ctx context.Context, cmd DeleteClassificationGroupCommand) error {
	return s.repo.DeleteClassificationGroup(ctx, cmd)
}

func (s *Service) SaveClassificationCategory(ctx context.Context, cmd SaveClassificationCategoryCommand) (MaterialClassificationCategory, error) {
	return s.repo.SaveClassificationCategory(ctx, cmd)
}

func (s *Service) DeleteClassificationCategory(ctx context.Context, cmd DeleteClassificationCategoryCommand) error {
	return s.repo.DeleteClassificationCategory(ctx, cmd)
}

func (s *Service) AssignClassification(ctx context.Context, cmd AssignClassificationCommand) error {
	return s.repo.AssignClassification(ctx, cmd)
}
