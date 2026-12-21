package greenbatch

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const Write = "green_batches.write"
const Configure = "green_batches.configure"

var ErrInvalid = errors.New("批次数据无效")
var ErrConflict = errors.New("记录已更新，请刷新后重试")
var ErrReferenced = errors.New("其他批次仍引用此批次")
var ErrMissing = errors.New("记录不存在")

type Field struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Group  string `json:"group"`
	Active bool   `json:"active"`
}
type Config struct {
	TagFields []string   `json:"tag_fields"`
	Rule      []RulePart `json:"rule,omitempty"`
	Version   int        `json:"version"`
	Fields    []Field    `json:"fields"`
	Defaults  []string   `json:"defaults"`
}
type Change struct {
	Enabled bool       `json:"enabled"`
	Rule    []RulePart `json:"rule"`
	Version int        `json:"version"`
	Action  string     `json:"action"`
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Kind    string     `json:"kind"`
	Fields  []string   `json:"fields"`
}
type Batch struct {
	Issued      []IssuedPart               `json:"issued,omitempty"`
	Corrections []Correction               `json:"corrections,omitempty"`
	No          string                     `json:"no"`
	Version     int                        `json:"version"`
	Values      map[string]json.RawMessage `json:"values"`
	Display     []string                   `json:"display"` // nil inherits, an empty list explicitly shows only the number.
}
type Save struct {
	Batch
	TextValues    map[string]string `json:"text_values,omitempty"`
	CopyFrom      string            `json:"copy_from,omitempty"`
	RequestID     string            `json:"request_id"`
	ConfigVersion int               `json:"config_version"`
}

func Initial() Config {
	fields := []Field{
		{"farmer", "农户", "text", "鲜果信息", true}, {"plot", "地块", "text", "鲜果信息", true},
		{"variety", "品种", "text", "鲜果信息", true}, {"fruit_date", "鲜果日期", "text", "鲜果信息", true},
		{"quantity", "鲜果数量", "number", "鲜果信息", true}, {"ripeness", "成熟度", "text", "鲜果信息", true},
		{"process", "处理法", "text", "加工与干燥", true}, {"special", "特殊处理法", "text", "加工与干燥", true},
		{"secondary", "二次处理法", "text", "加工与干燥", true}, {"drying", "干燥方式", "text", "加工与干燥", true},
		{"rack", "晒架号", "text", "加工与干燥", true}, {"yard", "晒场号", "text", "加工与干燥", true},
		{"location", "入库位置", "text", "入库记录", true}, {"photo", "入库照片", "image", "入库记录", true},
	}
	cfg := Config{Version: 1, Fields: fields, Defaults: []string{"farmer", "plot", "variety", "quantity", "process"}}
	cfg.TagFields = cfg.DefaultTagFields()
	return cfg
}
func invalid(s string) error { return fmt.Errorf("%w：%s", ErrInvalid, s) }
func (c Config) Active(id string) (Field, bool) {
	for _, f := range c.Fields {
		if f.ID == id && f.Active {
			return f, true
		}
	}
	return Field{}, false
}
func (c Config) Selection(ids []string) error {
	if len(ids) > 5 {
		return invalid("最多选择五个展示字段")
	}
	for i, id := range ids {
		if _, ok := c.Active(id); !ok || slices.Contains(ids[:i], id) {
			return invalid("展示字段重复或已移除")
		}
	}
	return nil
}
func (c *Config) Apply(change Change, newID string) error {
	if change.Version != c.Version {
		return ErrConflict
	}
	switch change.Action {
	case "rule":
		parts, err := c.validateRule(change.Rule)
		if err != nil {
			return err
		}
		c.Rule = parts
	case "tagging":
		if err := c.toggleTags(change.ID, change.Enabled); err != nil {
			return err
		}
	case "defaults":
		if err := c.Selection(change.Fields); err != nil {
			return err
		}
		c.Defaults = append([]string{}, change.Fields...)
	case "add":
		name := strings.TrimSpace(change.Name)
		if name == "" || utf8.RuneCountInString(name) > 60 || !slices.Contains([]string{"text", "number", "image", "link"}, change.Kind) {
			return invalid("请检查维度名称和类型")
		}
		for _, f := range c.Fields {
			if f.Active && f.Name == name {
				return invalid("已有同名维度")
			}
		}
		c.Fields = append(c.Fields, Field{newID, name, change.Kind, "自定义维度", true})
	case "remove":
		if c.Numbered(change.ID) {
			return invalid("请先从批次号规则中移除此维度")
		}
		c.TagFields = slices.DeleteFunc(c.TagFields, func(id string) bool { return id == change.ID })
		if _, ok := c.Active(change.ID); !ok {
			return ErrMissing
		}
		for i, f := range c.Fields {
			if f.ID == change.ID {
				c.Fields[i].Active = false
				break
			}
		}
		c.Defaults = slices.DeleteFunc(c.Defaults, func(id string) bool { return id == change.ID })
	default:
		return invalid("未知设置操作")
	}
	c.Version++
	return nil
}

// References returned here are checked inside the same transaction as the batch.
func (f Field) Validate(raw json.RawMessage) ([]string, error) {
	switch f.Kind {
	case "number":
		var n float64
		if string(raw) != "null" && json.Unmarshal(raw, &n) == nil && (f.ID != "quantity" || n >= 0) {
			return nil, nil
		}
	case "text", "image":
		var s string
		if string(raw) == "null" || json.Unmarshal(raw, &s) != nil {
			break
		}
		if f.Kind == "image" {
			if s != "" {
				return []string{s}, nil
			}
			break
		}
		if f.ID == "fruit_date" {
			if _, err := time.Parse("2006-01-02", s); err != nil {
				break
			}
		}
		if utf8.RuneCountInString(s) <= 4000 {
			return nil, nil
		}
	case "link":
		var links []string
		if json.Unmarshal(raw, &links) == nil && links != nil {
			for i, no := range links {
				if no == "" || slices.Contains(links[:i], no) {
					return nil, invalid("关联批次为空或重复")
				}
			}
			return links, nil
		}
	}
	return nil, invalid(f.Name + "的值无效")
}
