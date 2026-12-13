package productcreator

import (
	"strings"

	bomapp "orderapp/internal/application/bom"
	creatorapp "orderapp/internal/application/productcreator"
)

// An absent selection preserves older runs. An explicit empty selection is invalid.
func selectCreatorTemplateVariants(nodeID string, variants []bomapp.ProductionBomSpecTemplateVariant, values map[string]any) ([]bomapp.ProductionBomSpecTemplateVariant, bool, []creatorapp.ValidationIssue) {
	raw, explicit := values["selected_spec_keys"]
	if !explicit {
		if boolValue(values["spec_selection_pending"]) {
			return nil, true, []creatorapp.ValidationIssue{{NodeID: nodeID, Field: "selected_spec_keys", Code: "spec_selection_required", Message: "请至少选择一个商品规格"}}
		}
		return variants, false, nil
	}
	invalid := func(field, code, message string) ([]bomapp.ProductionBomSpecTemplateVariant, bool, []creatorapp.ValidationIssue) {
		return nil, true, []creatorapp.ValidationIssue{{NodeID: nodeID, Field: field, Code: code, Message: message}}
	}
	var selectedKeys []string
	switch rows := raw.(type) {
	case []string:
		selectedKeys = rows
	case []any:
		for _, row := range rows {
			key, ok := row.(string)
			if !ok {
				return invalid("selected_spec_keys", "invalid_spec_selection", "请选择有效的商品规格")
			}
			selectedKeys = append(selectedKeys, key)
		}
	default:
		return invalid("selected_spec_keys", "invalid_spec_selection", "请选择有效的商品规格")
	}
	if len(selectedKeys) == 0 {
		return invalid("selected_spec_keys", "spec_selection_required", "请至少选择一个商品规格")
	}
	keys := make(map[string]bool, len(selectedKeys))
	for _, key := range selectedKeys {
		if strings.TrimSpace(key) == "" || keys[key] {
			return invalid("selected_spec_keys", "invalid_spec_selection", "规格选择有重复或无效内容，请重新选择")
		}
		keys[key] = true
	}
	selected := make([]bomapp.ProductionBomSpecTemplateVariant, 0, len(keys))
	templateDefault := ""
	for _, variant := range variants {
		if keys[variant.SpecKey] {
			selected = append(selected, variant)
			if variant.IsDefault {
				templateDefault = variant.SpecKey
			}
		}
	}
	if len(selected) != len(keys) {
		return invalid("selected_spec_keys", "spec_selection_invalid", "所选规格已失效，请重新选择")
	}
	defaultKey := strings.TrimSpace(stringValue(values["default_spec_key"]))
	if defaultKey != "" && !keys[defaultKey] {
		return invalid("default_spec_key", "default_spec_invalid", "默认规格必须是已选规格")
	}
	if defaultKey == "" {
		defaultKey = templateDefault
		if defaultKey == "" {
			defaultKey = selected[0].SpecKey
		}
	}
	for i := range selected {
		selected[i].IsDefault = selected[i].SpecKey == defaultKey
	}
	return selected, true, nil
}

func creatorSelectedSpecKeys(values map[string]any) []string {
	raw, exists := values["selected_spec_keys"]
	if !exists {
		return nil
	}
	switch rows := raw.(type) {
	case []string:
		return append([]string{}, rows...)
	case []any:
		result := make([]string, 0, len(rows))
		for _, row := range rows {
			result = append(result, stringValue(row))
		}
		return result
	}
	return []string{}
}
