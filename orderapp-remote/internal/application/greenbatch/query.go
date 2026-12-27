package greenbatch

import "time"

func (q BatchQuery) ValidateDates(cfg Config) error {
	for id, interval := range q.DateRanges {
		field, ok := cfg.Active(id)
		if !ok || !field.isDate() {
			return invalid("请选择已启用的时间维度")
		}
		if _, exact := q.Filters[id]; exact {
			return invalid("同一维度只能选择单日或日期区间")
		}
		from, startErr := time.Parse(time.DateOnly, interval.From)
		to, endErr := time.Parse(time.DateOnly, interval.To)
		if startErr != nil || endErr != nil || to.Before(from) {
			return invalid("请选择有效的起止日期，结束日期不能早于开始日期")
		}
	}
	return nil
}

// StageRanks follows the current milestone order, including groups that older
// ledgers only name on individual fields. Retired fields never advance a batch.
type StageRanks struct {
	Values   map[string]int
	Tables   map[string]int
	Selected int
}

func (c Config) StageRanks(stage string) (StageRanks, error) {
	ranks := StageRanks{Values: make(map[string]int), Tables: make(map[string]int)}
	groups := make(map[string]int)
	for _, name := range c.Groups {
		if groups[name] == 0 {
			groups[name] = len(groups) + 1
		}
	}
	for _, field := range c.Fields {
		if groups[field.Group] == 0 {
			groups[field.Group] = len(groups) + 1
		}
		if !field.Active {
			continue
		}
		rank := groups[field.Group]
		if field.Group == stage {
			ranks.Selected = rank
		}
		if field.Kind == "table" {
			ranks.Tables[field.ID] = rank
		} else {
			ranks.Values[field.ID] = rank
		}
	}
	if ranks.Selected == 0 {
		return ranks, invalid("当前状态已失效，请重新筛选")
	}
	return ranks, nil
}
