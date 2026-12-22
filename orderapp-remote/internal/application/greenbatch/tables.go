package greenbatch

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type Column struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Options []string `json:"options,omitempty"`
	Deleted bool     `json:"deleted,omitempty"`
}
type Table struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Version int      `json:"version"`
	Columns []Column `json:"columns"`
}
type Record struct {
	ID        string                     `json:"id"`
	Version   int                        `json:"version"`
	Values    map[string]json.RawMessage `json:"values"`
	UpdatedAt time.Time                  `json:"updated_at"`
	Actor     string                     `json:"actor"`
}
type RecordSave struct {
	Record
	SchemaVersion int `json:"schema_version"`
}
type TagVisibility struct {
	Field   string `json:"field"`
	ID      int64  `json:"id"`
	Deleted bool   `json:"deleted"`
}
type Binding struct {
	TableID string `json:"table_id"`
	Version int    `json:"version"`
}

var recordID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,100}$`)

func ValidRecordID(id string) bool { return recordID.MatchString(id) }
func validLabel(s string) bool     { return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= 100 }
func (t Table) Validate() error {
	if !ValidRecordID(t.ID) || !validLabel(t.Name) || len(t.Columns) == 0 {
		return invalid("请填写表名并设置列")
	}
	ids := map[string]bool{}
	names := map[string]bool{}
	for _, c := range t.Columns {
		if !ValidRecordID(c.ID) || ids[c.ID] || !validLabel(c.Name) || (!c.Deleted && names[c.Name]) {
			return invalid("请填写有效且不重复的列名，恢复同名列时可先改名")
		}
		ids[c.ID] = true
		if !c.Deleted {
			names[c.Name] = true
		}
		if !slices.Contains([]string{"text", "number", "datetime", "select", "image"}, c.Kind) {
			return invalid("未知列类型")
		}
		if c.Kind == "select" && len(c.Options) == 0 {
			return invalid("请填写单选候选项")
		}
		seen := map[string]bool{}
		for _, opt := range c.Options {
			if c.Kind != "select" || !validLabel(opt) || seen[opt] {
				return invalid("单选候选项无效或重复")
			}
			seen[opt] = true
		}
	}
	return nil
}

func (c Column) ValidateValue(raw json.RawMessage) ([]string, error) {
	if c.Kind == "datetime" || c.Kind == "select" {
		var v string
		if json.Unmarshal(raw, &v) == nil {
			if c.Kind == "select" && slices.Contains(c.Options, v) {
				return nil, nil
			}
			if c.Kind == "datetime" {
				if _, err := time.Parse("2006-01-02T15:04", v); err == nil {
					return nil, nil
				}
			}
		}
		return nil, invalid("请检查「" + c.Name + "」的值")
	}
	return (Field{Name: c.Name, Kind: c.Kind}).Validate(raw)
}
