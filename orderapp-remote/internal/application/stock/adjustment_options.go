package stock

import (
	"context"
	"fmt"
	"strings"
)

type AdjustmentOptionsQuery struct {
	ItemType, Warehouse string
}

type AdjustmentOption struct {
	Warehouse       string  `json:"warehouse"`
	OwnerCustomerID int64   `json:"owner_customer_id"`
	ItemType        string  `json:"item_type"`
	ItemID          int64   `json:"item_id"`
	ItemCode        string  `json:"item_code"`
	ItemName        string  `json:"item_name"`
	BomSpecID       int64   `json:"bom_spec_id"`
	BomVariantID    int64   `json:"bom_variant_id"`
	BomSpecName     string  `json:"bom_spec_name"`
	IsDefault       bool    `json:"is_default"`
	SpecG           int64   `json:"spec_g"`
	UnitCode        string  `json:"unit_code"`
	IsWeight        bool    `json:"is_weight"`
	BookQty         float64 `json:"book_qty"`
	AvailableQty    float64 `json:"available_qty"`
	FrozenQty       float64 `json:"frozen_qty"`
	BookG           int64   `json:"book_g"`
	BookUnits       int64   `json:"book_units"`
	LooseG          int64   `json:"loose_g"`
	BlockedReason   string  `json:"blocked_reason"`
}

type AdjustmentOptionsRepository interface {
	ListAdjustmentOptions(context.Context, AdjustmentOptionsQuery) ([]AdjustmentOption, error)
}

func (s *Service) ListAdjustmentOptions(ctx context.Context, q AdjustmentOptionsQuery) ([]AdjustmentOption, error) {
	q.ItemType = strings.TrimSpace(q.ItemType)
	q.Warehouse = normalizeWarehouse(q.Warehouse)
	if q.ItemType != itemTypeMaterial && q.ItemType != itemTypeFinishedProduct {
		return nil, fmt.Errorf("请选择物料或成品")
	}
	if q.Warehouse == "" {
		return nil, fmt.Errorf("请选择盘点仓库")
	}
	repo, ok := s.repo.(AdjustmentOptionsRepository)
	if !ok {
		return nil, fmt.Errorf("盘点库存查询不可用")
	}
	return repo.ListAdjustmentOptions(ctx, q)
}
