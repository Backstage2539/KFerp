package greenbatch

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

var cardColors = []string{"#DAECDC", "#F3E5CB", "#ECDFF3", "#DCEAF7", "#F8DFD1", "#F4EABF", "#CFE9E6", "#F5DCE4", "#E0E2F6", "#F4E4D6", "#DBE5C5", "#D6E5ED", "#E8DDCF", "#E8DFEA"}
var builtinCodes = map[string]string{"farmer": "F", "plot": "L", "variety": "V", "fruit_date": "D", "quantity": "Q", "ripeness": "M", "process": "P", "special": "S", "secondary": "T", "drying": "H", "rack": "B", "yard": "Y", "location": "K", "photo": "I"}
var hexColor = regexp.MustCompile("^#[0-9A-Fa-f]{6}$")
var specialName = regexp.MustCompile("^[\\p{Han}A-Za-z0-9_]{1,60}$")

// Historical yard configurations have no explicit mode.
func (f Field) UsesValue() bool {
	return f.Kind == "text" && (f.ValueMode == "value" || (f.ValueMode == "" && f.ID == "yard"))
}

func (f Field) IsRack() bool {
	return f.ID == "rack" && f.Kind == "range"
}

func (f Field) Regular(value string) bool {
	n, err := strconv.Atoi(value)
	return err == nil && strconv.Itoa(n) == value && n >= f.Min && n <= f.Max
}
func (f Field) ValidChoice(value string) bool {
	if f.Regular(value) {
		return true
	}
	if n, err := strconv.Atoi(value); err == nil && strconv.Itoa(n) == value {
		return false
	}
	return specialName.MatchString(value)
}
func (c *Config) UpgradeCards() {
	if c.Groups != nil {
		return
	}
	c.Groups = []string{}
	c.TagFields = slices.DeleteFunc(c.TagFields, func(id string) bool { return id == "rack" })
	// Existing rule codes take priority when the new default for another
	// dimension would collide (for example an older plot already using D).
	reserved := map[string]string{}
	for _, p := range c.Rule {
		if p.Code != "" {
			reserved[p.Code] = p.Field
		}
	}
	for i := range c.Fields {
		f := &c.Fields[i]
		if !slices.Contains(c.Groups, f.Group) {
			c.Groups = append(c.Groups, f.Group)
		}
		f.Code = builtinCodes[f.ID]
		if f.Code == "" {
			f.Code = fmt.Sprintf("F%d", i+1)
		}
		base := f.Code
		for n := 2; reserved[f.Code] != "" && reserved[f.Code] != f.ID; n++ {
			f.Code = fmt.Sprintf("%s%d", base, n)
		}
		f.Color = cardColors[i%len(cardColors)]
		if f.ID == "rack" {
			f.Kind = "range"
			f.Min = 1
			f.Max = 100
		}
		for j, p := range c.Rule {
			if p.Field != f.ID {
				continue
			}
			if p.Code != "" {
				f.Code = p.Code
			}
			c.Rule[j].Code = f.Code
			if f.Kind == "range" {
				c.Rule[j].Kind = "range"
			}
		}
		reserved[f.Code] = f.ID
	}
	if !slices.Contains(c.Groups, "自定义维度") {
		c.Groups = append(c.Groups, "自定义维度")
	}
}
func (c *Config) configureGroup(ch Change) error {
	name := strings.TrimSpace(ch.Name)
	if name == "" || utf8.RuneCountInString(name) > 60 || slices.Contains(c.Groups, name) {
		return invalid("分类名称为空、重复或过长")
	}
	if ch.Action == "add_group" {
		c.Groups = append(c.Groups, name)
		return nil
	}
	i := slices.Index(c.Groups, ch.ID)
	if i < 0 {
		return ErrMissing
	}
	c.Groups[i] = name
	if display, ok := c.GroupDisplays[ch.ID]; ok {
		c.GroupDisplays[name] = display
		delete(c.GroupDisplays, ch.ID)
	}
	for j := range c.Fields {
		if c.Fields[j].Group == ch.ID {
			c.Fields[j].Group = name
		}
	}
	return nil
}
func (c *Config) configureField(ch Change, newID string) error {
	f := Field{ID: newID, Active: true, Kind: ch.Kind, Color: cardColors[len(c.Fields)%len(cardColors)], Code: fmt.Sprintf("F%d", len(c.Fields)+1), Group: c.Groups[len(c.Groups)-1]}
	index := -1
	if ch.Action == "field" {
		index = slices.IndexFunc(c.Fields, func(v Field) bool { return v.ID == ch.ID && v.Active })
		if index < 0 {
			return ErrMissing
		}
		f = c.Fields[index]
	}
	if ch.ScanQR != nil {
		if !f.IsRack() {
			return invalid("只有晒架号支持扫码")
		}
		f.ScanQR = *ch.ScanQR
	}
	if ch.Multiple != nil {
		if *ch.Multiple && (f.Kind != "range" && f.Kind != "text" && f.Kind != "image" || f.ID == "fruit_date") {
			return invalid("仅标签、区间和图片可多选")
		}
		f.Multiple = *ch.Multiple
	}
	if ch.Name != "" || index < 0 {
		f.Name = strings.TrimSpace(ch.Name)
	}
	if ch.Group != "" {
		f.Group = ch.Group
	}
	if ch.ValueMode != "" {
		if f.Kind != "text" || f.ID == "fruit_date" || (ch.ValueMode != "value" && ch.ValueMode != "tag") {
			return invalid("请选择有效的编号方式")
		}
		f.ValueMode = ch.ValueMode
	}
	if ch.Color != "" {
		f.Color = strings.ToUpper(ch.Color)
	}
	if ch.Code != "" {
		code, err := Code(ch.Code)
		if err != nil {
			return err
		}
		f.Code = code
	}
	if !slices.Contains(c.Groups, f.Group) || !hexColor.MatchString(f.Color) || f.Name == "" || utf8.RuneCountInString(f.Name) > 60 || !slices.Contains([]string{"text", "date", "number", "image", "link", "range", "table"}, f.Kind) {
		return invalid("请检查维度名称、分类、颜色和数据类型")
	}
	if slices.ContainsFunc(c.Fields, func(other Field) bool { return other.Active && other.Name == f.Name && other.ID != f.ID }) {
		return invalid("已有同名维度")
	}
	if f.Kind == "range" {
		if index < 0 && (ch.Min == nil || ch.Max == nil) {
			return invalid("请设置数字区间的上下限")
		}
		if ch.Min != nil {
			f.Min = *ch.Min
		}
		if ch.Max != nil {
			f.Max = *ch.Max
		}
		if f.Min < -1000000000 || f.Max > 1000000000 || f.Max < f.Min || f.Max-f.Min >= 10000 {
			return invalid("请设置有效的整数区间，最多 10000 个值")
		}
	}
	if index < 0 {
		c.Fields = append(c.Fields, f)
		if f.Kind == "text" {
			c.TagFields = append(c.TagFields, f.ID)
		}
	} else {
		c.Fields[index] = f
	}
	if f.Multiple && f.Kind == "text" && !slices.Contains(c.TagFields, f.ID) {
		c.TagFields = append(c.TagFields, f.ID)
	}
	if c.Numbered(f.ID) {
		for i, p := range c.Rule {
			if p.Field == f.ID {
				c.Rule[i].Code = f.Code
			}
		}
		if _, err := c.validateRule(c.Rule); err != nil {
			return err
		}
	}
	return nil
}
