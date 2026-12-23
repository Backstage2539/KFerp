package greenbatch

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type RulePart struct {
	Field  string `json:"field"`
	Code   string `json:"code,omitempty"`
	Kind   string `json:"kind,omitempty"`
	Name   string `json:"name,omitempty"`
	Format string `json:"format,omitempty"`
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
	Tags []Tag `json:"tags,omitempty"`
	RulePart
	FieldName string `json:"field_name"`
	Tag       *Tag   `json:"tag,omitempty"`
	Value     string `json:"value,omitempty"`
	Segment   string `json:"segment,omitempty"`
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
		if f.Active && builtinCodes[f.ID] != "" && f.ID != "rack" && f.Kind == "text" && f.ID != "fruit_date" {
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
	if !enabled && f.Multiple {
		return invalid("请先关闭多选")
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

var textPartID = regexp.MustCompile(`^text_[A-Za-z0-9_]+$`)
var textPartValue = regexp.MustCompile(`^[\p{Han}A-Za-z0-9]+$`)
var dateLayouts = map[string]string{
	"Y": "06", "M": "01", "D": "02", "YM": "0601", "YD": "0602", "MD": "0102", "YMD": "060102",
}

func (c Config) validateRule(parts []RulePart) ([]RulePart, error) {
	if parts == nil {
		return nil, invalid("请至少添加一个编号组成项")
	}
	seenFields, seenCodes := map[string]bool{}, map[string]bool{}
	rule := make([]RulePart, 0, len(parts))
	for _, p := range parts {
		if seenFields[p.Field] {
			return nil, invalid("编号组成项重复")
		}
		seenFields[p.Field] = true
		switch p.Kind {
		case "", "tag", "range", "number":
			f, ok := c.Active(p.Field)
			if !ok || f.Kind == "table" || (f.Kind != "number" && f.Kind != "range" && !slices.Contains(c.TagFields, p.Field)) || ((p.Kind == "number" || p.Kind == "range") && p.Kind != f.Kind) {
				return nil, invalid("请选择已启用标签的编号维度")
			}
			if f.Kind == "range" || f.Kind == "number" {
				p.Kind = f.Kind
			}
			if p.Code == "" {
				p.Code = f.Code
			}
			code, err := Code(p.Code)
			if err != nil {
				return nil, invalid(f.Name + "的代表值需使用 1 至 16 位英文字母或数字")
			}
			if seenCodes[code] {
				return nil, invalid("编号维度代表值重复：" + code)
			}
			seenCodes[code] = true
			p = RulePart{Kind: p.Kind, Field: p.Field, Code: code}
		case "date":
			f, active := c.Active(p.Field)
			if f.Kind == "table" || p.Field != "fruit_date" || !active || dateLayouts[p.Format] == "" {
				return nil, invalid("请选择鲜果日期和有效的年月日格式")
			}
			p = RulePart{Kind: "date", Field: p.Field, Format: p.Format, Code: f.Code}
			if seenCodes[p.Code] {
				return nil, invalid("编号维度代表值重复：" + p.Code)
			}
			seenCodes[p.Code] = true
		case "text":
			name := strings.TrimSpace(p.Name)
			if !textPartID.MatchString(p.Field) || name == "" || utf8.RuneCountInString(name) > 60 {
				return nil, invalid("请使用有效的手填项标识，名称须为 1 至 60 个字")
			}
			p = RulePart{Kind: "text", Field: p.Field, Name: name}
		default:
			return nil, invalid("未知批次号组成项")
		}
		rule = append(rule, p)
	}
	return rule, nil
}

// InputSegment renders a value for a rule input that does not need a tag lookup.
func (p RulePart) InputSegment(raw string) (string, error) {
	switch p.Kind {
	case "text":
		value := strings.TrimSpace(raw)
		if value == "" || utf8.RuneCountInString(value) > 60 || !textPartValue.MatchString(value) {
			return "", invalid("「" + p.Name + "」请输入 1 至 60 个汉字、英文字母或数字")
		}
		return value, nil
	case "date":
		day, err := time.Parse("2006-01-02", raw)
		layout := dateLayouts[p.Format]
		if err != nil || layout == "" {
			return "", invalid("请选择有效的鲜果日期和编号日期格式")
		}
		return day.Format(layout), nil
	default:
		return "", invalid("未知编号输入项")
	}
}
