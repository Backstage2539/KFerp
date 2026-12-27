package greenbatch

import (
	"regexp"
	"strings"
)

// ErrNumberTaken shares the HTTP 409 status of a stale edit. Its remedy is
// different: the employee can pick a new label without reloading the batch.
var ErrNumberTaken error = numberTakenError{}

type numberTakenError struct{}

func (numberTakenError) Error() string { return "该批次号已使用，请更换" }
func (numberTakenError) Unwrap() error { return ErrConflict }

// RenumberCommand deliberately carries no dimension values. Regeneration uses
// the saved batch and current rule, not any unsaved fields on the client.
type RenumberCommand struct {
	Version       int               `json:"version"`
	ConfigVersion int               `json:"config_version"`
	Mode          string            `json:"mode"`
	No            string            `json:"no,omitempty"`
	Inputs        map[string]string `json:"inputs,omitempty"`
}

var manualNumberPattern = regexp.MustCompile(`^[\p{Han}A-Za-z0-9_.+-]{1,100}$`)

func (c RenumberCommand) ManualNumber() (string, error) {
	no := strings.TrimSpace(c.No)
	if !manualNumberPattern.MatchString(no) || strings.Trim(no, "_.+-") == "" {
		return "", invalid("批次号限 1 至 100 个汉字、英文字母、数字或 . _ + -，不能只有符号")
	}
	if len(c.Inputs) > 0 {
		return "", invalid("手动改号不能同时提交规则手填项")
	}
	return no, nil
}

// Omitted text fields inherit their last printed value only when the same
// rule component still exists. An explicit empty string omits that segment.
func (c RenumberCommand) Regeneration(cfg Config, b Batch) (Save, error) {
	if c.No != "" {
		return Save{}, invalid("按规则重新生成时不能指定批次号")
	}
	values := make(map[string]string, len(c.Inputs))
	for _, p := range cfg.Rule {
		if p.Kind != "text" {
			continue
		}
		for _, previous := range b.Issued {
			if previous.Kind == "text" && previous.Field == p.Field {
				values[p.Field] = previous.Value
				break
			}
		}
	}
	for key, v := range c.Inputs {
		values[key] = v
	}
	return Save{Batch: b, TextValues: values, ConfigVersion: cfg.Version}, nil
}
