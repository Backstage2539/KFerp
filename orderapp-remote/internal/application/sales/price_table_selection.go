package sales

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"orderapp/internal/domain/pricepublication"
)

var ErrOrderPriceTableUpdated = errors.New("价格表已更新，请选择当前版本中的价格表")

func OrderPriceTableTypeKey(option BeanListVersionOption) string {
	id := option.ClassificationTemplateID
	if id <= 0 {
		id = option.ProductTypeCategoryID
	}
	if id > 0 {
		return fmt.Sprintf("classification:%d", id)
	}
	listType := strings.TrimSpace(option.ListType)
	if listType == "retail" {
		listType = "commercial"
	}
	return "legacy:" + listType
}

// SQL marks the newest publication in each eligible owner/type as the
// default candidate and orders rows by publication time, then ID. Named tables
// may now span releases. Keep every historical option for explicit bindings.
func ApplyNamedPriceTableDefaults(options []BeanListVersionOption) []BeanListVersionOption {
	rows := append([]BeanListVersionOption(nil), options...)
	type group struct {
		customer  int64
		ownerType string
	}
	groups := make(map[group][]int)
	for i, row := range rows {
		key := group{row.CustomerID, orderPriceTableOwnerTypeKey(row)}
		groups[key] = append(groups[key], i)
	}
	for _, indices := range groups {
		var candidate BeanListVersionOption
		for _, i := range indices {
			if rows[i].IsDefault {
				candidate = rows[i]
				break
			}
		}
		if candidate.ID == 0 {
			continue
		}
		// A complete release supersedes all older tables. Also support callers
		// that supply complete releases outside database order.
		if !candidate.SingleTable {
			for _, i := range indices {
				row := &rows[i]
				row.CurrentTable = row.ID == candidate.ID || candidate.ReleaseID != "" && row.ReleaseID == candidate.ReleaseID
				if candidate.ReleaseID != "" {
					row.IsDefault = row.CurrentTable && row.IsDefaultTable
				}
			}
			continue
		}
		tables := make([]pricepublication.Table, 0, len(indices))
		for _, i := range indices {
			row := rows[i]
			tables = append(tables, pricepublication.Table{ID: row.ID, ReleaseID: row.ReleaseID, TableKey: row.TableKey,
				DefaultTableKey: row.DefaultTableKey, SingleTable: row.SingleTable, IsDefaultTable: row.IsDefaultTable})
		}
		ids, defaultID := pricepublication.CurrentTables(tables)
		current := make(map[int64]bool, len(ids))
		for _, id := range ids {
			current[id] = true
		}
		for _, i := range indices {
			rows[i].IsDefault = rows[i].ID == defaultID
			rows[i].CurrentTable = current[rows[i].ID]
		}
	}
	return rows
}

func isCurrentPriceTable(row, latest BeanListVersionOption) bool {
	if latest.CurrentTable {
		return row.CurrentTable
	}
	// Legacy callers provide only the release and its default.
	return row.ID == latest.ID || row.ReleaseID != "" && row.ReleaseID == latest.ReleaseID
}

// Available tables include the customer's tables and public tables. Public
// rows are normalized to the selected customer only for order selection.
func orderCustomerAndPublicTables(options []BeanListVersionOption, customerID int64) []BeanListVersionOption {
	out := []BeanListVersionOption{}
	seen := map[int64]bool{}
	for _, row := range options {
		if row.ID <= 0 || (row.CustomerID != customerID && !(row.CustomerID == 0 && !row.IsCustomerOwned)) || seen[row.ID] {
			continue
		}
		seen[row.ID] = true
		row.CustomerID = customerID
		out = append(out, row)
	}
	return out
}
func orderPriceTableOwnerTypeKey(row BeanListVersionOption) string {
	return fmt.Sprintf("%t:%s:%s", row.IsCustomerOwned, OrderPriceTableTypeKey(row), row.ListType)
}

func preferOrderDefaultTable(row, previous BeanListVersionOption) bool {
	if row.IsCustomerOwned != previous.IsCustomerOwned {
		return row.IsCustomerOwned
	}
	if row.ListType == "commercial" && previous.ListType == "retail" {
		return true
	}
	if row.ListType == "retail" && previous.ListType == "commercial" {
		return false
	}
	if row.PublishedAt != previous.PublishedAt {
		return row.PublishedAt > previous.PublishedAt
	}
	return row.ID > previous.ID
}
func ResolveOrderPriceTableSelection(options []BeanListVersionOption, customerID int64, ids []int64, currentOnly bool) ([]BeanListVersionOption, error) {
	byID := map[int64]BeanListVersionOption{}
	selected := map[string]BeanListVersionOption{}
	current := map[string]BeanListVersionOption{}
	for _, row := range orderCustomerAndPublicTables(options, customerID) {
		byID[row.ID] = row
		if row.IsDefault {
			key := OrderPriceTableTypeKey(row)
			current[orderPriceTableOwnerTypeKey(row)] = row
			previous, ok := selected[key]
			if !ok || preferOrderDefaultTable(row, previous) {
				selected[key] = row
			}
		}
	}
	explicit := map[string]bool{}
	for _, id := range ids {
		row, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("所选价格表不存在或不属于当前客户及公共价格表")
		}
		key := OrderPriceTableTypeKey(row)
		if explicit[key] {
			return nil, fmt.Errorf("同一商品类型只能选择一张价格表")
		}
		explicit[key] = true
		if currentOnly {
			latest, ok := current[orderPriceTableOwnerTypeKey(row)]
			if !ok || !isCurrentPriceTable(row, latest) {
				return nil, ErrOrderPriceTableUpdated
			}
		}
		selected[key] = row
	}
	keys := []string{}
	for key := range selected {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := []BeanListVersionOption{}
	for _, key := range keys {
		row := selected[key]
		row.IsDefault = true
		result = append(result, row)
	}
	return result, nil
}
func CurrentOrderPriceTableOptions(options []BeanListVersionOption, customerID int64) []BeanListVersionOption {
	choices := orderCustomerAndPublicTables(options, customerID)
	current := map[string]BeanListVersionOption{}
	owned := map[string]bool{}
	for _, row := range choices {
		if row.IsDefault {
			current[orderPriceTableOwnerTypeKey(row)] = row
			if row.IsCustomerOwned {
				owned[OrderPriceTableTypeKey(row)] = true
			}
		}
	}
	result := []BeanListVersionOption{}
	selectedDefaults, _ := ResolveOrderPriceTableSelection(options, customerID, nil, true)
	defaultIDs := map[int64]bool{}
	for _, table := range selectedDefaults {
		defaultIDs[table.ID] = true
	}
	for _, row := range choices {
		latest, ok := current[orderPriceTableOwnerTypeKey(row)]
		if ok && isCurrentPriceTable(row, latest) {
			row.IsDefault = defaultIDs[row.ID]
			if !row.IsCustomerOwned && owned[OrderPriceTableTypeKey(row)] {
				row.IsDefault = false
			}
			result = append(result, row)
		}
	}
	return result
}

func FilterOrderProductsForSelectedPublications(products []ProductOption, customerID int64, options []BeanListVersionOption, usages []CustomerPublicUsageOption, ids []int64, retailOrder bool) ([]ProductOption, error) {
	selected, err := ResolveOrderPriceTableSelection(options, customerID, ids, true)
	if err != nil {
		return nil, err
	}
	return FilterOrderProductsForDefaultPublications(products, customerID, selected, usages, retailOrder), nil
}

// FilterOrderProductsForExactCustomerPublications is used by customer-facing
// order entry points whose price-list access is explicitly configured. It does
// not seed defaults or unbound public tables, and it deliberately allows an older
// published version to remain usable while it is still bound.
func FilterOrderProductsForExactCustomerPublications(products []ProductOption, customerID int64, options []BeanListVersionOption, usages []CustomerPublicUsageOption, ids []int64, retailOrder bool) ([]ProductOption, error) {
	selected, err := ResolveExactCustomerOrderPriceTableSelection(options, customerID, ids)
	if err != nil {
		return nil, err
	}
	// Explicit public bindings authorize only their published product/spec rows.
	// Retain customer aliases/references while borrowing the selected public quote.
	visibilityOptions := append([]BeanListVersionOption(nil), selected...)
	hasPublic := false
	for i := range visibilityOptions {
		if !visibilityOptions[i].IsCustomerOwned {
			visibilityOptions[i].CustomerID = 0
			hasPublic = true
		}
	}
	if hasPublic {
		products = FilterOrderProductsForCustomer(products, customerID, visibilityOptions)
		usages = append([]CustomerPublicUsageOption{{CustomerID: customerID, UsePublicSKU: true}}, usages...)
	}
	return FilterOrderProductsForDefaultPublications(products, customerID, selected, usages, retailOrder), nil
}

func ResolveExactCustomerOrderPriceTableSelection(options []BeanListVersionOption, customerID int64, ids []int64) ([]BeanListVersionOption, error) {
	byID := map[int64]BeanListVersionOption{}
	for _, row := range options {
		if row.ID > 0 && ((row.CustomerID == customerID && row.IsCustomerOwned) || (row.CustomerID == 0 && !row.IsCustomerOwned)) {
			row.CustomerID = customerID
			byID[row.ID] = row
		}
	}
	seenIDs := map[int64]bool{}
	seenTypes := map[string]bool{}
	selected := make([]BeanListVersionOption, 0, len(ids))
	for _, id := range ids {
		if seenIDs[id] {
			continue
		}
		row, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("所选价格表不存在或不属于当前客户")
		}
		key := OrderPriceTableTypeKey(row)
		if seenTypes[key] {
			return nil, fmt.Errorf("同一商品类型只能指定一张价格表")
		}
		seenIDs[id] = true
		seenTypes[key] = true
		row.IsDefault = true
		selected = append(selected, row)
	}
	return selected, nil
}
