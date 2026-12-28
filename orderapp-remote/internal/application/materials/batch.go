package materials

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

var ErrBatchKeyConflict = errors.New("该提交标识已用于另一批物料，请重新提交")

type BatchInput struct {
	OwnerType               string     `json:"owner_type"`
	OwnerCustomerID         int64      `json:"owner_customer_id"`
	IndustryFieldTemplateID int64      `json:"industry_field_template_id"`
	Rows                    []BatchRow `json:"rows"`
}

type BatchRow struct {
	Name                    string                       `json:"name"`
	Unit                    string                       `json:"unit"`
	BatchNo                 string                       `json:"batch_no"`
	MinLevelQty             float64                      `json:"min_level_qty"`
	SupplyMode              string                       `json:"supply_mode"`
	IndustryFields          []MaterialIndustryFieldValue `json:"industry_fields"`
	GroupID                 int64                        `json:"group_id"`
	GroupItemID             int64                        `json:"group_item_id"`
	UseDefaultMaterialGroup bool                         `json:"use_default_material_group,omitempty"`
	CustomerCatalogNodeID   int64                        `json:"customer_catalog_node_id"`
}

type CreateBatchCommand struct {
	Actor      string
	EmployeeID int64
	RequestKey string
	Input      BatchInput
}

func (s *Service) CreateBatch(ctx context.Context, cmd CreateBatchCommand) ([]Material, error) {
	cmd.RequestKey = strings.TrimSpace(cmd.RequestKey)
	if cmd.RequestKey == "" {
		return nil, errors.New("请提供批量提交标识")
	}
	ownerType, ownerID, err := normalizeOwner(cmd.Input.OwnerType, cmd.Input.OwnerCustomerID)
	if err != nil {
		return nil, err
	}
	cmd.Input.OwnerType, cmd.Input.OwnerCustomerID = ownerType, ownerID
	if len(cmd.Input.Rows) == 0 {
		return nil, errors.New("请至少添加一种物料")
	}
	for i, row := range cmd.Input.Rows {
		var reason string
		switch {
		case strings.TrimSpace(row.Name) == "":
			reason = "请填写物料名称"
		case strings.TrimSpace(row.Unit) == "":
			reason = "请选择库存单位"
		case row.MinLevelQty < 0:
			reason = "警戒线应为非负数"
		case row.GroupID < 0 || row.GroupItemID < 0 || row.CustomerCatalogNodeID < 0 || row.GroupID == 0 && (row.GroupItemID != 0 || row.CustomerCatalogNodeID != 0):
			reason = "请重新选择分组"
		case row.UseDefaultMaterialGroup && (ownerID <= 0 || row.GroupID <= 0 || row.CustomerCatalogNodeID != 0):
			reason = "请重新选择默认物料分组"
		case ownerID > 0 && row.GroupID > 0 && row.CustomerCatalogNodeID == 0 && !row.UseDefaultMaterialGroup:
			reason = "请选择当前客户的分组"
		}
		if reason != "" {
			return nil, fmt.Errorf("第 %d 行：%s", i+1, reason)
		}
	}
	return s.repo.CreateBatch(ctx, cmd)
}
