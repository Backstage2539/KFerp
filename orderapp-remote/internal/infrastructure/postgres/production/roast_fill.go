package production

import (
	"context"
	"fmt"
	"strconv"

	app "orderapp/internal/application/customerportal"

	"github.com/jackc/pgx/v5"
)

// A review is a material ceiling, not a new target. Protect all explicit
// quantities (including later ones), then replay fill choices in customer order.
func roastFillReviews(batch app.RoastPreview, actualG int64) map[int]app.RoastFillReview {
	opts := make(map[int64]app.RoastOption, len(batch.Options))
	for _, o := range batch.Options {
		opts[o.TypeID] = o
	}
	free := actualG
	for _, line := range batch.Lines {
		if !line.Fill {
			free -= line.UsedG
		}
	}
	results := map[int]app.RoastFillReview{}
	for i, line := range batch.Lines {
		if !line.Fill {
			continue
		}
		o := opts[line.TypeID]
		limit := app.RoastMax(free, o.ConsumptionG)
		review := app.RoastFillReview{MaxQty: limit, Qty: limit, ShortageG: max(0, line.UsedG-free)}
		note := ""
		switch {
		case o.ConsumptionG <= 0 || o.MinimumQty <= 0:
			note = "请核对原加工规格"
		case free < 0:
			note = fmt.Sprintf("指定数量尚缺 %d g 熟豆，请先核对差额", -free)
		case limit < o.MinimumQty:
			note = fmt.Sprintf("不足最低生产量 %d 袋", o.MinimumQty)
		case line.BoxTypeID > 0:
			box := opts[line.BoxTypeID]
			if box.ParentTypeID != line.TypeID || box.BagsPerBox <= 0 || box.MinimumQty <= 0 {
				note = "请核对原装盒规格"
			} else if limit/box.BagsPerBox < box.MinimumQty {
				note = fmt.Sprintf("不足最低装盒量 %d 盒", box.MinimumQty)
			} else {
				review.BoxQty, review.LooseQty = limit/box.BagsPerBox, limit%box.BagsPerBox
			}
		case o.Kind == "filter":
			review.LooseQty = limit
		}
		review.Message = fmt.Sprintf("装满原计划 %d 袋，按实产熟豆最多 %d 袋", line.Qty, limit)
		if note != "" {
			review.Qty = 0
			review.Message += "，" + note
		} else {
			free -= app.RoastCost(limit, o.ConsumptionG)
			if line.BoxTypeID > 0 {
				review.Message += fmt.Sprintf("（%d 盒、散袋 %d 袋）", review.BoxQty, review.LooseQty)
			}
		}
		review.RemainingG = max(0, free)
		review.Message += fmt.Sprintf("，本行分配后预计余 %d g。", review.RemainingG)
		if review.Qty > line.Qty {
			review.Message += "追加前请核对其他任务、包材和费用。原计划未变。"
		} else if review.Qty < line.Qty {
			review.Message += "请核对少产差额。原计划未变。"
		}
		results[i] = review
	}
	return results
}

// The parent transaction holds the customer request lock. Patch only the
// advisory field. Never alter issued materials, work orders, quotes or receipts.
func refreshRoastFillTx(ctx context.Context, tx pgx.Tx, schema string, requestID, actualOutputG int64) error {
	if requestID <= 0 || actualOutputG <= 0 {
		return nil
	}
	var batch app.RoastPreview
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT roast_batch FROM %s.processing_job_requests WHERE id=$1 AND roast_batch @> '{"lines":[{"fill":true}]}'::jsonb`, schema), requestID).Scan(&batch)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	for i, review := range roastFillReviews(batch, actualOutputG) {
		if prev := batch.Lines[i].FillReview; prev != nil && *prev == review {
			continue
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s.processing_job_requests SET roast_batch=jsonb_set(roast_batch,$2::text[],$3::jsonb) WHERE id=$1`, schema), requestID, []string{"lines", strconv.Itoa(i), "fill_review"}, review); err != nil {
			return err
		}
	}
	return nil
}
