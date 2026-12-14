package production

import (
	"math"
	"testing"

	domain "orderapp/internal/domain/production"
)

func TestPurchaseRoastNetDemand(t *testing.T) {
	bean := domain.ManufacturingItemRef{Type: "material", ID: 125, Name: "松饼", Unit: "kg"}
	powder := domain.ManufacturingItemRef{Type: "material", ID: 126, Unit: "kg", Scope: "purchase:1"}
	green := domain.ManufacturingItemRef{Type: "material", ID: 127, Unit: "kg"}
	ordinary := domain.ManufacturingItemRef{Type: "product", ID: 128, Unit: "袋"}
	for _, c := range []struct {
		name                               string
		physical, selected, inflight, want float64
	}{
		{"无熟豆", 0, 0, 0, 36.320}, {"部分现货", 0.300, 0, 0, 36.020}, {"足量现货", 1, 0, 0, 35.412}, {"现货及在制", 0.300, 0, 0.200, 35.820}, {"已选现货只使用一次", 0.300, 0.300, 0, 36.020},
	} {
		t.Run(c.name, func(t *testing.T) {
			available := map[string]float64{bean.Key(): c.selected}
			physical := map[string]float64{bean.Key(): c.physical}
			recipe := purchasedBeanComponents(bean, .908, physical, available)
			plan, err := domain.BuildMultilevelManufacturingPlanWithSupply(
				[]domain.ManufacturingDemand{{Item: ordinary, Qty: 1}, {Item: powder, Qty: .908}},
				[]domain.ManufacturingBOM{{Output: ordinary, VersionID: 1, OutputQty: 1, Components: []domain.ManufacturingBOMComponent{{Item: bean, Qty: 35.412}}}, {Output: powder, VersionID: 735, OutputQty: .908, Components: recipe}, {Output: bean, VersionID: 523, OutputQty: 1, Components: []domain.ManufacturingBOMComponent{{Item: green, Qty: 1}}}},
				available, map[string]float64{bean.Key(): c.inflight})
			if err != nil {
				t.Fatal(err)
			}
			for _, n := range plan.Nodes {
				if n.Item.Key() == bean.Key() {
					if math.Abs(n.ShortageQty-c.want) > 1e-8 {
						t.Fatalf("烘焙需求 %v，要 %v", n.ShortageQty, c.want)
					}
					return
				}
			}
			t.Fatal("缺少松饼烘焙")
		})
	}
}

func TestTwoGrindingRunsShareOnlyUnusedFactoryBeans(t *testing.T) {
	bean := domain.ManufacturingItemRef{Type: "material", ID: 125, Unit: "kg"}
	ordinary := map[string]float64{bean.Key(): 0.400}
	physical := map[string]float64{bean.Key(): 1.000}
	first := purchasedBeanComponents(bean, .908, physical, ordinary)
	second := purchasedBeanComponents(bean, .908, physical, ordinary)
	if len(first) != 2 || math.Abs(first[0].Qty-.600) > 1e-8 || len(second) != 1 || second[0].Item.Key() != bean.Key() || second[0].Qty != .908 {
		t.Fatalf("重复分配或侵占原计划选批: %+v %+v", first, second)
	}
	if ordinary[bean.Key()] != .400 {
		t.Fatal("普通订单的已选库存发生变化")
	}
}
