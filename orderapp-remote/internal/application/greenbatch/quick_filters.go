package greenbatch

import "slices"

func (c Config) filterable(id string) bool {
	field, ok := c.Active(id)
	return ok && (field.isDate() || field.Kind == "range" || (field.Kind == "text" && slices.Contains(c.TagFields, id)))
}

// NormalizeQuickFilters upgrades legacy ledgers and drops shortcuts that have
// lost their filter capability. An explicitly empty list must stay empty.
func (c *Config) NormalizeQuickFilters() {
	if c.QuickFiltersVersion == 0 {
		c.QuickFiltersVersion = 1
	}
	before := c.QuickFilters
	if before == nil {
		c.QuickFilters = []string{"variety", "process", "rack"}
	}
	c.QuickFilters = slices.DeleteFunc(c.QuickFilters, func(id string) bool { return !c.filterable(id) })
	if before != nil && len(c.QuickFilters) != len(before) {
		c.QuickFiltersVersion++
	}
}

func (c *Config) setQuickFilters(change Change) error {
	c.NormalizeQuickFilters()
	if change.QuickFiltersVersion != c.QuickFiltersVersion {
		return ErrConflict
	}
	if change.Fields == nil || len(change.Fields) > 3 {
		return invalid("请提交快捷筛选列表，最多选择三个维度")
	}
	for i, id := range change.Fields {
		if !c.filterable(id) || slices.Contains(change.Fields[:i], id) {
			return invalid("快捷筛选维度重复或不可筛选")
		}
	}
	c.QuickFilters = slices.Clone(change.Fields)
	c.QuickFiltersVersion++
	return nil
}
