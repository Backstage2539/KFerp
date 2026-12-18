package greenbatch

import (
	"regexp"
	"slices"
	"strings"
	"time"
)

type RulePart struct {
	Field string `json:"field"`
	Code  string `json:"code"`
}
type Tag struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Code string `json:"code"`
}
type TagChange struct {
	Field    string `json:"field"`
	Name     string `json:"name"`
	Code     string `json:"code"`
	Previous string `json:"previous"`
}
type IssuedPart struct {
	RulePart
	FieldName string `json:"field_name"`
	Tag       Tag    `json:"tag"`
}
type Correction struct {
	Field  string    `json:"field"`
	Name   string    `json:"name"`
	Before string    `json:"before"`
	After  string    `json:"after"`
	Actor  string    `json:"actor"`
	At     time.Time `json:"at"`
}

var codePattern = regexp.MustCompile(`^[A-Za-z0-9]{1,16}$`)

func Code(value string) (string, error) {
	value = strings.TrimSpace(value)
	if !codePattern.MatchString(value) {
		return "", invalid("代表值需使用 1 至 16 位英文字母或数字")
	}
	return strings.ToUpper(value), nil
}
func (c Config) DefaultTagFields() []string {
	ids := []string{}
	for _, f := range c.Fields {
		if f.Active && f.Group != "自定义维度" && f.Kind == "text" && f.ID != "fruit_date" {
			ids = append(ids, f.ID)
		}
	}
	return ids
}
func (c Config) Numbered(id string) bool {
	return slices.ContainsFunc(c.Rule, func(p RulePart) bool { return p.Field == id })
}
func (c *Config) toggleTags(id string, enabled bool) error {
	f, ok := c.Active(id)
	if !ok || f.Kind != "text" || f.ID == "fruit_date" {
		return invalid("仅文本维度可启用标签")
	}
	if !enabled && c.Numbered(id) {
		return invalid("请先从批次号规则中移除此维度")
	}
	if enabled && !slices.Contains(c.TagFields, id) {
		c.TagFields = append(c.TagFields, id)
	}
	if !enabled {
		c.TagFields = slices.DeleteFunc(c.TagFields, func(x string) bool { return x == id })
	}
	return nil
}
func (c Config) validateRule(parts []RulePart) ([]RulePart, error) {
	if len(parts) == 0 {
		return nil, invalid("请至少选择一个编号维度")
	}
	seenFields, seenCodes := map[string]bool{}, map[string]bool{}
	rule := make([]RulePart, 0, len(parts))
	for _, p := range parts {
		f, ok := c.Active(p.Field)
		if !ok || !slices.Contains(c.TagFields, p.Field) || seenFields[p.Field] {
			return nil, invalid("请选择不同的已启用标签维度")
		}
		code, err := Code(p.Code)
		if err != nil {
			return nil, invalid(f.Name + "的代表值需使用 1 至 16 位英文字母或数字")
		}
		if seenCodes[code] {
			return nil, invalid("编号维度代表值重复：" + code)
		}
		seenFields[p.Field] = true
		seenCodes[code] = true
		rule = append(rule, RulePart{Field: p.Field, Code: code})
	}
	return rule, nil
}
