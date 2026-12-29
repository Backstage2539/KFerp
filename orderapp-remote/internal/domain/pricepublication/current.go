// Package pricepublication resolves active price tables for editors and orders.
package pricepublication

import "strconv"

type Table struct {
	ID              int64  `json:"id"`
	ReleaseID       string `json:"release_id"`
	TableKey        string `json:"table_key"`
	DefaultTableKey string `json:"default_table_key"`
	SingleTable     bool   `json:"single_table"`
	IsDefaultTable  bool   `json:"is_default_table"`
}

func (t Table) key() string {
	if t.TableKey != "" {
		return t.TableKey
	}
	return "legacy:" + strconv.FormatInt(t.ID, 10)
}

// CurrentTables expects published rows from one owner, purpose and product type,
// ordered newest first (published_at then id). Single-table releases replace
// just their own key. A full release defines the base set, including removals.
func CurrentTables(rows []Table) (ids []int64, defaultID int64) {
	byKey := make(map[string]int64)
	var base *Table
	for i, row := range rows {
		if base != nil && (base.ReleaseID == "" || row.ReleaseID != base.ReleaseID) {
			rows = rows[:i]
			break
		}
		if !row.SingleTable {
			base = &rows[i]
		}
		key := row.key()
		if byKey[key] == 0 {
			byKey[key] = row.ID
			ids = append(ids, row.ID)
		}
	}
	// A configured default can point to an unpublished draft. Keep the last
	// valid choice and resolve it to the latest snapshot for that key.
	for _, row := range rows {
		if row.SingleTable {
			if id := byKey[row.DefaultTableKey]; id > 0 {
				return ids, id
			}
		} else if row.IsDefaultTable {
			return ids, byKey[row.key()]
		}
	}
	if len(ids) > 0 {
		defaultID = ids[0]
	}
	return ids, defaultID
}
