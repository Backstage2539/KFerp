package customerportal

import (
	"fmt"

	app "orderapp/internal/application/customerportal"
)

// Keep explicit amounts on the form even when they no longer fit. Only fill
// lines are recalculated, in order, against the one shared roasted batch.
func allocateRoast(b *app.RoastPreview, first int64, choices []app.RoastChoice) {
	b.RemainingG = b.OutputG
	index := map[int64]app.RoastOption{}
	for _, o := range b.Options {
		index[o.TypeID] = o
	}
	seen := map[int64]bool{}
	for i, c := range choices {
		o, ok := index[c.TypeID]
		l := app.RoastLine{RoastChoice: c, MaximumQty: app.RoastMax(b.RemainingG, o.ConsumptionG)}
		if c.Fill {
			l.Qty = l.MaximumQty
		}
		switch {
		case !ok || o.Kind == "carton" || seen[c.TypeID] || (i == 0 && c.TypeID != first):
			l.Error = "请选择同批次可生产且未重复的规格"
		case c.Qty < 0 || (l.Qty == 0 && (c.Fill || i != 0 || c.BoxTypeID != 0)):
			l.Error = "余料不足或数量无效，请调整生产数量"
		case l.Qty == 0: // The first bag may be skipped when all beans go to another specification.
		case o.MinimumQty <= 0:
			l.Error = "此规格暂不可生产，请联系工厂"
		case l.Qty > 100000000:
			l.Error = "生产数量过大，请调整"
		case l.Qty > l.MaximumQty:
			l.Error = fmt.Sprintf("最多能做 %d 袋，还差 %d g 熟豆", l.MaximumQty, app.RoastCost(l.Qty, o.ConsumptionG)-b.RemainingG)
		case l.Qty < o.MinimumQty:
			l.Error = fmt.Sprintf("最低生产量为 %d 袋，请调整数量", o.MinimumQty)
		default:
			l.UsedG = app.RoastCost(l.Qty, o.ConsumptionG)
			b.RemainingG -= l.UsedG
			if o.Kind == "filter" {
				l.LooseQty = l.Qty
			}
			if c.BoxTypeID != 0 {
				box := index[c.BoxTypeID]
				if o.Kind != "filter" || box.Kind != "carton" || box.ParentTypeID != c.TypeID || box.BagsPerBox <= 0 || box.MinimumQty <= 0 {
					l.Error = "此装盒规格不适用于当前挂耳"
				} else {
					l.BoxQty, l.LooseQty = l.Qty/box.BagsPerBox, l.Qty%box.BagsPerBox
					if l.BoxQty < box.MinimumQty {
						l.Error = fmt.Sprintf("装盒至少需要 %d 盒，请调整装盒规格", box.MinimumQty)
					}
				}
			}
		}
		seen[c.TypeID] = true
		l.RemainingG = b.RemainingG
		if b.Error == "" {
			b.Error = l.Error
		}
		b.Lines = append(b.Lines, l)
	}
	if b.Error == "" && b.RemainingG == b.OutputG && b.InputG > 0 {
		b.Error = "请分配至少一项产出"
	}
	for i, o := range b.Options {
		b.Options[i].MaximumQty = app.RoastMax(b.RemainingG, o.ConsumptionG)
		if o.Kind == "carton" && o.BagsPerBox > 0 {
			for _, l := range b.Lines {
				if l.TypeID == o.ParentTypeID {
					b.Options[i].MaximumQty = l.Qty / o.BagsPerBox
				}
			}
		}
	}
}
