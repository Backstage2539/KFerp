package customerportal

import (
	"context"
	"errors"
	"fmt"
	"math"
	creator "orderapp/internal/application/productcreator"
	"strings"
)

var ErrWorkOrderTypeConflict = errors.New("工单类型或商品创建器模板已有更新，请刷新后再试")
var ErrWorkOrderTypeUnavailable = errors.New("当前客户不能使用此工单类型或版本，请重新选择")
var ErrProcessingProductDisabled = errors.New("该商品已关闭代加工，请重新选择商品")

type ProcessingWorkOrderSource struct {
	ProcessingStockSource
	Name            string `json:"name"`
	Kind            string `json:"kind"`
	AvailableQtyG   int64  `json:"available_qty_g"`
	SourceRequestNo string `json:"source_request_no,omitempty"`
}
type ProcessingWorkOrderComponent struct {
	IsSemiFinished  bool    `json:"is_semi_finished,omitempty"`
	MaterialID      int64   `json:"material_id"`
	Name            string  `json:"name"`
	OwnerType       string  `json:"owner_type"`
	Unit            string  `json:"unit"`
	QuantityPerUnit float64 `json:"quantity_per_unit"`
	RatioPct        float64 `json:"ratio_pct,omitempty"`
}

type ProcessingWorkOrderType struct {
	DynamicProcessing     bool                           `json:"dynamic_processing,omitempty"`
	RoastRequired         bool                           `json:"roast_required,omitempty"`
	RoastDownstream       bool                           `json:"roast_downstream,omitempty"`
	ProductID             int64                          `json:"product_id,omitempty"`
	BomSpecID             int64                          `json:"bom_spec_id,omitempty"`
	BomVariantID          int64                          `json:"bom_variant_id,omitempty"`
	ProductName           string                         `json:"product_name,omitempty"`
	SpecName              string                         `json:"spec_name,omitempty"`
	BOMComponents         []ProcessingWorkOrderComponent `json:"bom_components,omitempty"`
	ID                    int64                          `json:"id"`
	VersionID             int64                          `json:"version_id,omitempty"`
	Revision              int64                          `json:"revision,omitempty"`
	Name                  string                         `json:"name"`
	Status                string                         `json:"status,omitempty"`
	InputKind             string                         `json:"input_kind"`
	OutputKind            string                         `json:"output_kind"`
	OutputUnit            string                         `json:"output_unit"`
	OutputGrams           int64                          `json:"output_grams"`
	YieldRate             float64                        `json:"yield_rate"`
	RouteID               int64                          `json:"route_id"`
	OperationStepID       int64                          `json:"operation_step_id"`
	GrindRouteID          int64                          `json:"grind_route_id,omitempty"`
	GrindStepID           int64                          `json:"grind_step_id,omitempty"`
	GrindYieldRate        float64                        `json:"grind_yield_rate,omitempty"`
	SpecTemplateVersionID int64                          `json:"spec_template_version_id,omitempty"`
	SpecTemplateVariantID int64                          `json:"spec_template_variant_id,omitempty"`
	CreatorTemplateID     int64                          `json:"creator_template_id,omitempty"`
	CreatorRevision       int64                          `json:"creator_revision,omitempty"`
	CreatorVersionID      int64                          `json:"creator_version_id,omitempty"`
	OutputNodeID          string                         `json:"output_node_id,omitempty"`
	AllCustomers          bool                           `json:"all_customers,omitempty"`
	CustomerIDs           []int64                        `json:"customer_ids,omitempty"`
	CanvasError           string                         `json:"canvas_error,omitempty"`
	Sources               []ProcessingWorkOrderSource    `json:"sources,omitempty"`
}
type WorkOrderConfigOption struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	ParentID int64  `json:"parent_id,omitempty"`
	Unit     string `json:"unit,omitempty"`
	Grams    int64  `json:"grams,omitempty"`
}
type WorkOrderProductOption struct {
	WorkOrderConfigOption
	CustomerID       int64 `json:"customer_id"`
	VariantID        int64 `json:"variant_id"`
	CreatorVersionID int64 `json:"creator_version_id"`
}

type WorkOrderTypeSettings struct {
	CreatorTemplates []WorkOrderConfigOption   `json:"creator_templates"`
	Products         []WorkOrderProductOption  `json:"products"`
	Rows             []ProcessingWorkOrderType `json:"rows"`
	Steps            []WorkOrderConfigOption   `json:"steps"`
	Specs            []WorkOrderConfigOption   `json:"specs"`
	Customers        []WorkOrderConfigOption   `json:"customers"`
}

func (p ProcessingWorkOrderType) ValidatePublication() error {
	if strings.TrimSpace(p.Name) == "" || p.OperationStepID <= 0 || p.RouteID <= 0 {
		return fmt.Errorf("请填写工单类型名称并选择有效工艺和工序")
	}
	validYield := func(v float64) bool { return !math.IsNaN(v) && v > 0 && v <= 1 }
	if !validYield(p.YieldRate) || p.OutputGrams <= 0 {
		return fmt.Errorf("请填写有效的出成率和单位净重")
	}
	switch p.OutputKind {
	case "bulk_roasted":
		if p.InputKind != "green" || p.OutputUnit != "kg" || p.OutputGrams != 1000 || p.SpecTemplateVariantID <= 0 || p.SpecTemplateVersionID <= 0 {
			return fmt.Errorf("散装熟豆须使用生豆原料并按公斤入库")
		}
	case "drip", "bagged":
		if p.OutputUnit == "" || p.SpecTemplateVersionID <= 0 || p.SpecTemplateVariantID <= 0 {
			return fmt.Errorf("请选择产成品的已发布规格与包材模板和规格")
		}
		if p.OutputKind == "bagged" && p.InputKind != "roasted" {
			return fmt.Errorf("袋装豆须使用熟豆原料")
		}
		if p.OutputKind == "drip" && p.InputKind != "powder" && p.InputKind != "roasted_or_powder" && p.InputKind != "roasted" {
			return fmt.Errorf("请选择挂耳可用的熟豆或咖啡粉")
		}
		if p.OutputKind == "drip" && p.InputKind != "powder" && (p.GrindRouteID <= 0 || p.GrindStepID <= 0 || !validYield(p.GrindYieldRate)) {
			return fmt.Errorf("熟豆制作挂耳需要研磨工艺和出成率")
		}
	default:
		return fmt.Errorf("请选择产出形态")
	}
	return nil
}
func (p ProcessingWorkOrderType) CreatorWorkflow() creator.Workflow {
	w := creator.Workflow{Version: 8}
	node := func(id, name string, kind creator.ModuleKind, x, y float64, c map[string]any) {
		w.Nodes = append(w.Nodes, creator.Node{ID: id, Name: name, Kind: kind, X: x, Y: y, Config: c})
	}
	link := func(a, port, b, target string) {
		w.Edges = append(w.Edges, creator.Edge{ID: a + "-" + b, Source: a, SourceHandle: port, Target: b, TargetHandle: target, Kind: creator.EdgeData})
	}
	node("input", "客户原料", creator.ModuleMaterial, 50, 160, map[string]any{"data_role": "input", "supply_mode": "purchase", "object_action": "reuse", "owner": "customer"})
	input := "input"
	if p.OutputKind == "drip" && p.InputKind != "powder" {
		node("grind-route", "研磨工艺", creator.ModuleProcess, 50, 320, map[string]any{"route_id": p.GrindRouteID})
		node("grinding", "研磨 BOM", creator.ModuleBOM, 300, 160, map[string]any{"output_type": "material", "output_qty": 1, "output_unit": "kg", "material_loss_rate": (1 - p.GrindYieldRate)})
		node("powder", "咖啡粉", creator.ModuleMaterial, 530, 160, map[string]any{"data_role": "output", "supply_mode": "manufacture", "owner": "customer"})
		link("grind-route", "route", "grinding", "route")
		link("input", "material", "grinding", "components")
		link("grinding", "assembly", "powder", "from_bom")
		input = "powder"
	}
	node("route", "预选工艺", creator.ModuleProcess, 530, 360, map[string]any{"route_id": p.RouteID})
	bom := map[string]any{"output_type": "product", "spec_template_version_id": p.SpecTemplateVersionID}
	outputConfig := map[string]any{"data_role": "output", "owner": "customer", "product_kind": "drip_bag"}
	if p.OutputKind == "bulk_roasted" || p.OutputKind == "bagged" {
		outputConfig["product_kind"] = "roasted_bean"
	}
	node("bom", "加工 BOM", creator.ModuleBOM, 790, 160, bom)
	node("output", p.Name+"产出", creator.ModuleProduct, 1020, 160, outputConfig)
	link(input, "material", "bom", "components")
	link("route", "route", "bom", "route")
	link("bom", "assembly", "output", "from_bom")
	return w
}

type processingTypeRepo interface {
	WorkOrderTypeSettings(context.Context) (WorkOrderTypeSettings, error)
	SaveWorkOrderType(context.Context, ProcessingWorkOrderType, bool, string) (ProcessingWorkOrderType, error)
	ListProcessingWorkOrderTypesForCustomer(context.Context, int64) ([]ProcessingWorkOrderType, error)
}

func (s *Service) WorkOrderTypeSettings(ctx context.Context) (WorkOrderTypeSettings, error) {
	r, ok := s.repo.(processingTypeRepo)
	if !ok {
		return WorkOrderTypeSettings{}, fmt.Errorf("工单配置服务不可用")
	}
	return r.WorkOrderTypeSettings(ctx)
}
func (s *Service) SaveWorkOrderType(ctx context.Context, p ProcessingWorkOrderType, publish bool, actor string) (ProcessingWorkOrderType, error) {
	r, ok := s.repo.(processingTypeRepo)
	if !ok {
		return ProcessingWorkOrderType{}, fmt.Errorf("工单配置服务不可用")
	}
	return r.SaveWorkOrderType(ctx, p, publish, actor)
}
func (s *Service) ListProcessingWorkOrderTypesForCustomer(ctx context.Context, id int64) ([]ProcessingWorkOrderType, error) {
	r, ok := s.repo.(processingTypeRepo)
	if !ok {
		return nil, fmt.Errorf("工单配置服务不可用")
	}
	return r.ListProcessingWorkOrderTypesForCustomer(ctx, id)
}

// ERP orders can name a depleted customer source. The miniapp keeps its
// existing positive-stock catalogue through ListProcessingWorkOrderTypesForCustomer.
func (s *Service) ListFulfillmentWorkOrderTypesForCustomer(ctx context.Context, id int64) ([]ProcessingWorkOrderType, error) {
	r, ok := s.repo.(interface {
		ListFulfillmentWorkOrderTypesForCustomer(context.Context, int64) ([]ProcessingWorkOrderType, error)
	})
	if !ok {
		return nil, fmt.Errorf("工单配置服务不可用")
	}
	return r.ListFulfillmentWorkOrderTypesForCustomer(ctx, id)
}
