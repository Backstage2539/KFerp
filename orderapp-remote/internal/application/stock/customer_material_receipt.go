package stock

import (
	"context"
	"fmt"
	"strings"
)

type CustomerMaterialReceipt struct {
	CustomerID int64  `json:"customer_id"`
	MaterialID int64  `json:"material_id"`
	Warehouse  string `json:"warehouse"`
	LotNo      string `json:"lot_no"`
	Unit       string `json:"unit"`
	QtyG       int64  `json:"qty_g"`
	QtyUnits   int64  `json:"qty_units"`
	RequestKey string `json:"request_key"`
}

func (s *Service) ReceiveCustomerMaterial(ctx context.Context, in CustomerMaterialReceipt, actor string) (StockDocumentDetail, error) {
	in.LotNo = strings.TrimSpace(in.LotNo)
	in.RequestKey = strings.TrimSpace(in.RequestKey)
	if in.CustomerID <= 0 || in.MaterialID <= 0 || strings.TrimSpace(in.Warehouse) == "" || in.LotNo == "" || len(in.LotNo) > 200 || in.RequestKey == "" || len(in.RequestKey) > 128 || strings.TrimSpace(in.Unit) == "" {
		return StockDocumentDetail{}, fmt.Errorf("请选择客户物料和仓库，填写来料批号和库存单位")
	}
	if (in.QtyG > 0) == (in.QtyUnits > 0) || in.QtyG < 0 || in.QtyUnits < 0 {
		return StockDocumentDetail{}, fmt.Errorf("实收重量或件数必须大于零")
	}
	return s.CreateAndSubmitStockDocument(ctx, StockDocumentCommand{
		Purpose: PurposeCustomerReceipt, SourceType: "customer_material_delivery", CustomerID: in.CustomerID,
		IdempotencyKey: fmt.Sprintf("customer-material:%d:%s", in.CustomerID, in.RequestKey), Note: "客户来料批号 " + in.LotNo, Operator: actor,
		Items: []StockDocumentItemCommand{{MaterialID: in.MaterialID, ItemType: "material", ToWarehouse: in.Warehouse, InventoryUnit: in.Unit, QtyG: in.QtyG, QtyUnits: in.QtyUnits}},
	})
}
