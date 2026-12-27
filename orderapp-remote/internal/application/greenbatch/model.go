package greenbatch

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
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
	ScanQR     bool   `json:"scan_qr,omitempty"`
	Multiple   bool   `json:"multiple,omitempty"`
	ValueMode  string `json:"value_mode,omitempty"`
	TableID    string `json:"table_id,omitempty"` // Read during migration from shared table bindings.
	LegacyKind string `json:"legacy_kind,omitempty"`
	Code       string `json:"code"`
	Color      string `json:"color"`
	Min        int    `json:"min"`
	Max        int    `json:"max"`

	ID     string `json:"id"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Group  string `json:"group"`
	Active bool   `json:"active"`
}
type Config struct {
	QuickFilters        []string `json:"quick_filters"`
	QuickFiltersVersion int      `json:"quick_filters_version"`

	Groups []string `json:"groups"`
	// Missing keys inherit Defaults. An explicit empty list hides the dimension cards.
	GroupDisplays map[string][]string `json:"group_displays,omitempty"`

	TagFields []string   `json:"tag_fields"`
	Rule      []RulePart `json:"rule,omitempty"`
	Version   int        `json:"version"`
	Fields    []Field    `json:"fields"`
	Defaults  []string   `json:"defaults"`
}
type Change struct {
	QuickFiltersVersion int `json:"quick_filters_version,omitempty"`

	ScanQR    *bool  `json:"scan_qr,omitempty"`
	Multiple  *bool  `json:"multiple,omitempty"`
	ValueMode string `json:"value_mode,omitempty"`
	Code      string `json:"code"`
	Color     string `json:"color"`
	Min       *int   `json:"min"`
	Max       *int   `json:"max"`
	Group     string `json:"group"`
	Delta     int    `json:"delta,omitempty"`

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
	UpdatedAt         *time.Time `json:"updated_at,omitempty"`
	Note              string     `json:"note,omitempty"`
	TableFields       []string   `json:"table_fields,omitempty"`
	FilledTableFields []string   `json:"filled_table_fields,omitempty"`
	NumberFields      []string   `json:"-"`

	Issued      []IssuedPart               `json:"issued,omitempty"`
	Corrections []Correction               `json:"corrections,omitempty"`
	No          string                     `json:"no"`
	Version     int                        `json:"version"`
	Values      map[string]json.RawMessage `json:"values"`
	Display     []string                   `json:"display"` // nil inherits, an empty list explicitly shows only the number.
}
type Save struct {
	// Omitted by older clients. An explicit empty note clears the saved text.
	Note   *string               `json:"note,omitempty"`
	Tables map[string]DraftTable `json:"tables,omitempty"`
	Batch
	TextValues    map[string]string `json:"text_values,omitempty"`
	CopyFrom      string            `json:"copy_from,omitempty"`
	RequestID     string            `json:"request_id"`
	ConfigVersion int               `json:"config_version"`
}

func Initial() Config {
	fields := []Field{
		{ID: "farmer", Name: "农户", Kind: "text", Group: "鲜果信息", Active: true}, {ID: "plot", Name: "地块", Kind: "text", Group: "鲜果信息", Active: true},
		{ID: "variety", Name: "品种", Kind: "text", Group: "鲜果信息", Active: true}, {ID: "fruit_date", Name: "鲜果日期", Kind: "date", Group: "鲜果信息", Active: true},
		{ID: "quantity", Name: "鲜果数量", Kind: "number", Group: "鲜果信息", Active: true}, {ID: "ripeness", Name: "成熟度", Kind: "text", Group: "鲜果信息", Active: true},
		{ID: "process", Name: "处理法", Kind: "text", Group: "加工与干燥", Active: true}, {ID: "special", Name: "特殊处理法", Kind: "text", Group: "加工与干燥", Active: true},
		{ID: "secondary", Name: "二次处理法", Kind: "text", Group: "加工与干燥", Active: true}, {ID: "drying", Name: "干燥方式", Kind: "text", Group: "加工与干燥", Active: true},
		{ID: "rack", Name: "晒架号", Kind: "text", Group: "加工与干燥", Active: true}, {ID: "yard", Name: "晒场号", Kind: "text", Group: "加工与干燥", Active: true},
		{ID: "location", Name: "入库位置", Kind: "text", Group: "入库记录", Active: true}, {ID: "photo", Name: "入库照片", Kind: "image", Group: "入库记录", Active: true},
	}
	cfg := Config{Version: 1, Fields: fields, Defaults: []string{"farmer", "plot", "variety", "quantity", "process"}}
	cfg.TagFields = cfg.DefaultTagFields()
	cfg.UpgradeCards()
	cfg.NormalizeQuickFilters()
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
	if len(ids) > 10 {
		return invalid("最多选择十个展示字段")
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
	case "quick_filters":
		// Changing the toolbar must not invalidate batch drafts or consume a field ID.
		return c.setQuickFilters(change)
	case "rule":
		parts, err := c.validateRule(change.Rule)
		if err != nil {
			return err
		}
		c.Rule = parts
		for _, p := range parts {
			if p.Code != "" {
				for i := range c.Fields {
					if c.Fields[i].ID == p.Field {
						c.Fields[i].Code = p.Code
					}
				}
			}
		}
	case "tagging":
		if err := c.toggleTags(change.ID, change.Enabled); err != nil {
			return err
		}
	case "defaults":
		if err := c.Selection(change.Fields); err != nil {
			return err
		}
		c.Defaults = append([]string{}, change.Fields...)
	case "group_display", "reset_group_display":
		if !slices.Contains(c.Groups, change.ID) {
			return ErrMissing
		}
		if change.Action == "reset_group_display" {
			delete(c.GroupDisplays, change.ID)
			break
		}
		if change.Fields == nil {
			return invalid("请指定分类展示字段")
		}
		if err := c.Selection(change.Fields); err != nil {
			return err
		}
		if c.GroupDisplays == nil {
			c.GroupDisplays = make(map[string][]string)
		}
		c.GroupDisplays[change.ID] = slices.Clone(change.Fields)
	case "add", "field":
		if err := c.configureField(change, newID); err != nil {
			return err
		}
	case "move_group":
		i := slices.Index(c.Groups, change.ID)
		if i < 0 {
			return ErrMissing
		}
		j := i + change.Delta
		if (change.Delta != -1 && change.Delta != 1) || j < 0 || j >= len(c.Groups) {
			return invalid("分类只能向上或向下移动一位")
		}
		c.Groups[i], c.Groups[j] = c.Groups[j], c.Groups[i]
	case "rename_group", "add_group":
		if err := c.configureGroup(change); err != nil {
			return err
		}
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
		removed := func(id string) bool { return id == change.ID }
		c.Defaults = slices.DeleteFunc(c.Defaults, removed)
		for name, fields := range c.GroupDisplays {
			c.GroupDisplays[name] = slices.DeleteFunc(fields, removed)
		}
	default:
		return invalid("未知设置操作")
	}
	c.NormalizeQuickFilters()
	c.Version++
	return nil
}

// Older ledgers store the built-in fruit date as a text dimension.
func (f Field) isDate() bool {
	return f.Kind == "date" || (f.Kind == "text" && f.ID == "fruit_date")
}

// References returned here are checked inside the same transaction as the batch.
func (f Field) Validate(raw json.RawMessage) ([]string, error) {
	if f.Kind == "image" && len(raw) > 0 && raw[0] == '[' {
		var ids []string
		if !f.Multiple || json.Unmarshal(raw, &ids) != nil || len(ids) == 0 {
			return nil, invalid(f.Name + "的照片无效")
		}
		seen := make(map[string]bool, len(ids))
		for _, id := range ids {
			if id == "" || seen[id] {
				return nil, invalid(f.Name + "的照片为空或重复")
			}
			seen[id] = true
		}
		return ids, nil
	}
	if f.Multiple && len(raw) > 0 && raw[0] == '[' {
		_, err := f.SelectionValues(raw)
		return nil, err
	}
	switch f.Kind {
	case "number":
		var n float64
		if string(raw) != "null" && json.Unmarshal(raw, &n) == nil && (f.ID != "quantity" || n >= 0) {
			return nil, nil
		}
	case "text", "date", "image", "range":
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
		if f.isDate() {
			if _, err := time.Parse(time.DateOnly, s); err != nil {
				return nil, invalid(f.Name + "需使用有效的年-月-日")
			}
			return nil, nil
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

// SelectionValues accepts historical scalar selections and gives new arrays a
// deterministic order independent of the order of taps in the mini program.
func (f Field) SelectionValues(raw json.RawMessage) ([]string, error) {
	var names []string
	if len(raw) > 0 && raw[0] == '[' {
		if !f.Multiple || json.Unmarshal(raw, &names) != nil || len(names) == 0 || len(names) > 256 {
			return nil, invalid(f.Name + "的多选值无效")
		}
	} else {
		var name string
		if json.Unmarshal(raw, &name) != nil {
			return nil, invalid(f.Name + "的值无效")
		}
		names = []string{name}
	}
	seen := map[string]bool{}
	for i, name := range names {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] || utf8.RuneCountInString(name) > 4000 {
			return nil, invalid(f.Name + "的值为空、过长或重复")
		}
		seen[name] = true
		names[i] = name
	}
	slices.SortFunc(names, func(a, b string) int {
		x, ex := strconv.ParseInt(a, 10, 64)
		y, ey := strconv.ParseInt(b, 10, 64)
		if ex == nil && ey == nil && x != y {
			return cmp.Compare(x, y)
		}
		if ex == nil && ey != nil {
			return -1
		}
		if ex != nil && ey == nil {
			return 1
		}
		return strings.Compare(a, b)
	})
	return names, nil
}

type DateRange struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type BatchQuery struct {
	Stage      string
	DateRanges map[string]DateRange
	Search     string
	Sort       string
	Order      string
	Cursor     string
	Filters    map[string]string
}

type BatchSum struct {
	Total   string `json:"total"`
	Matched int64  `json:"matched"`
	Filled  int64  `json:"filled"`
}

type BatchPage struct {
	Rows []Batch `json:"rows"`
	Next string  `json:"next"`
}
