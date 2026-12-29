package costing

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// PublicationTableMetadata is frozen inside config_json.publication_batch.
// Legacy rows have no batch metadata and remain independent publications.
type PublicationTableMetadata struct {
	ReleaseID         string `json:"release_id,omitempty"`
	TableKey          string `json:"table_key,omitempty"`
	TableName         string `json:"table_name,omitempty"`
	IsDefaultTable    bool   `json:"is_default_table"`
	SingleTable       bool   `json:"single_table,omitempty"`
	DefaultTableKey   string `json:"default_table_key,omitempty"`
	DirectShipEnabled bool   `json:"direct_ship_enabled"`
	// Copy metadata is an audit/idempotency marker only. It never drives price
	// synchronization or a source-publication relationship.
	CopyRequestID           string `json:"copy_request_id,omitempty"`
	CopyActor               string `json:"copy_actor,omitempty"`
	CopySourcePublicationID int64  `json:"copy_source_publication_id,omitempty"`
	CopySourceVersion       string `json:"copy_source_version,omitempty"`
	CopySourceProductCount  int    `json:"copy_source_product_count,omitempty"`
	CopySourceSpecCount     int    `json:"copy_source_spec_count,omitempty"`
	CopyProductCount        int    `json:"copy_product_count,omitempty"`
	CopySpecCount           int    `json:"copy_spec_count,omitempty"`
	CopySkipProductCount    int    `json:"copy_skip_product_count,omitempty"`
	CopySkipSpecCount       int    `json:"copy_skip_spec_count,omitempty"`
}

type BeanListBatchTable struct {
	Key                      string         `json:"key"`
	Name                     string         `json:"name"`
	DirectShipEnabled        bool           `json:"direct_ship_enabled"`
	Config                   map[string]any `json:"config"`
	Content                  map[string]any `json:"content"`
	PriceSourcePublicationID int64          `json:"price_source_publication_id,omitempty"`
	StyleSourcePublicationID int64          `json:"style_source_publication_id,omitempty"`
	SourceVersion            string         `json:"source_version,omitempty"`
	CopyRequestID            string         `json:"copy_request_id,omitempty"`
	CopyActor                string         `json:"copy_actor,omitempty"`
	CopySourcePublicationID  int64          `json:"copy_source_publication_id,omitempty"`
	CopySourceVersion        string         `json:"copy_source_version,omitempty"`
	CopySourceProductCount   int            `json:"copy_source_product_count,omitempty"`
	CopySourceSpecCount      int            `json:"copy_source_spec_count,omitempty"`
	CopyProductCount         int            `json:"copy_product_count,omitempty"`
	CopySpecCount            int            `json:"copy_spec_count,omitempty"`
	CopySkipProductCount     int            `json:"copy_skip_product_count,omitempty"`
	CopySkipSpecCount        int            `json:"copy_skip_spec_count,omitempty"`
}

type BeanListBatchCommand struct {
	PublishBeanListCommand
	SingleTable     bool                 `json:"single_table,omitempty"`
	DefaultTableKey string               `json:"default_table_key"`
	Tables          []BeanListBatchTable `json:"tables"`
}

type BeanListBatchResult struct {
	ReleaseID string                `json:"release_id"`
	Version   string                `json:"version"`
	Tables    []BeanListPublication `json:"tables"`
	PDFErrors map[int64]string      `json:"pdf_errors,omitempty"`
}

type beanListBatchRepository interface {
	SaveBeanListBatch(context.Context, []PublishBeanListCommand, bool) ([]BeanListPublication, error)
}

func BeanListBatchMetadata(config map[string]any) PublicationTableMetadata {
	meta := PublicationTableMetadata{IsDefaultTable: true}
	if raw, ok := config["publication_batch"]; ok {
		body, err := json.Marshal(raw)
		if err == nil {
			_ = json.Unmarshal(body, &meta)
		}
	}
	return meta
}

func SetBeanListBatchMetadata(config map[string]any, meta PublicationTableMetadata) {
	batch := map[string]any{
		"release_id": meta.ReleaseID, "table_key": meta.TableKey, "table_name": meta.TableName,
		"is_default_table": meta.IsDefaultTable, "direct_ship_enabled": meta.DirectShipEnabled,
		"copy_request_id": meta.CopyRequestID, "copy_actor": meta.CopyActor,
		"copy_source_publication_id": meta.CopySourcePublicationID, "copy_source_version": meta.CopySourceVersion,
		"copy_source_product_count": meta.CopySourceProductCount, "copy_source_spec_count": meta.CopySourceSpecCount,
		"copy_product_count": meta.CopyProductCount, "copy_spec_count": meta.CopySpecCount,
		"copy_skip_product_count": meta.CopySkipProductCount, "copy_skip_spec_count": meta.CopySkipSpecCount,
	}
	if meta.SingleTable {
		batch["single_table"] = true
		batch["default_table_key"] = meta.DefaultTableKey
	}
	config["publication_batch"] = batch
}

func copyBeanListMap(source map[string]any) (map[string]any, error) {
	if source == nil {
		return map[string]any{}, nil
	}
	body, err := json.Marshal(source)
	if err != nil {
		return nil, err
	}
	var target map[string]any
	err = json.Unmarshal(body, &target)
	return target, err
}

func (s *Service) PublishBeanListBatch(ctx context.Context, cmd BeanListBatchCommand) (*BeanListBatchResult, error) {
	return s.saveBeanListBatch(ctx, cmd, true)
}

func (s *Service) SaveBeanListDraftBatch(ctx context.Context, cmd BeanListBatchCommand) (*BeanListBatchResult, error) {
	return s.saveBeanListBatch(ctx, cmd, false)
}

func (s *Service) saveBeanListBatch(ctx context.Context, cmd BeanListBatchCommand, publish bool) (*BeanListBatchResult, error) {
	repo, ok := s.repo.(beanListBatchRepository)
	if !ok {
		return nil, fmt.Errorf("batch publication repository required")
	}
	if len(cmd.Tables) == 0 {
		return nil, fmt.Errorf("至少保留一张价格表")
	}
	if cmd.SingleTable && (!publish || len(cmd.Tables) != 1) {
		return nil, fmt.Errorf("单表发布只能提交当前一张价格表")
	}
	defaultKey := strings.TrimSpace(cmd.DefaultTableKey)
	keys, names := map[string]bool{}, map[string]bool{}
	for _, table := range cmd.Tables {
		key, name := strings.TrimSpace(table.Key), strings.TrimSpace(table.Name)
		if key == "" || keys[key] {
			return nil, fmt.Errorf("价格表标识为空或重复")
		}
		if name == "" || names[name] {
			return nil, fmt.Errorf("价格表名称不能为空或重复：%s", name)
		}
		keys[key], names[name] = true, true
	}
	if defaultKey == "" || (!cmd.SingleTable && !keys[defaultKey]) {
		return nil, fmt.Errorf("请选择本版本的默认价格表")
	}
	commands := make([]PublishBeanListCommand, 0, len(cmd.Tables))
	for _, table := range cmd.Tables {
		item := cmd.PublishBeanListCommand
		var err error
		item.Config, err = copyBeanListMap(table.Config)
		if err != nil {
			return nil, err
		}
		item.Content, err = copyBeanListMap(table.Content)
		if err != nil {
			return nil, err
		}
		delete(item.Config, "publication_batch")
		item.PriceSourcePublicationID = table.PriceSourcePublicationID
		item.StyleSourcePublicationID = table.StyleSourcePublicationID
		item.SourceVersion = table.SourceVersion
		name := strings.TrimSpace(table.Name)
		item.Content["title"] = name
		item.Config["version"] = cmd.Version
		item.Config["changelog"] = cmd.Changelog
		var specs beanListBOMSpecCache
		if publish {
			specs = make(beanListBOMSpecCache)
		}
		item, err = normalizeBeanListCommand(item)
		if err == nil {
			err = s.validateProductSpecSelectionsWithCache(ctx, &item, specs)
		}
		if err == nil && publish {
			err = s.ValidateSpecPricingGroups(ctx, &item)
		}
		if err == nil && !beanListUsesConcreteProductSpecSelections(&item) {
			err = s.validatePriceTierTemplateUnitCompatibility(ctx, &item)
		}
		if err == nil {
			err = s.applyProductSalesUnitSnapshotsWithCache(ctx, &item, specs)
		}
		if err == nil && publish {
			if !beanListBatchHasContent(item.Content) {
				err = fmt.Errorf("请选择商品和规格，价格表不能为空")
			}
			if err == nil {
				err = validateBeanListBatchPrices(item)
				if err == nil {
					err = validateBeanListFinalPriceSnapshots(item)
				}
			}
		}
		if err == nil && publish {
			err = s.ValidateBeanListOrderability(ctx, item)
		}
		if err != nil {
			return nil, fmt.Errorf("价格表「%s」：%w", name, err)
		}
		SetBeanListBatchMetadata(item.Config, PublicationTableMetadata{
			TableKey: strings.TrimSpace(table.Key), TableName: name,
			SingleTable: cmd.SingleTable, DefaultTableKey: defaultKey,
			IsDefaultTable: strings.TrimSpace(table.Key) == defaultKey, DirectShipEnabled: table.DirectShipEnabled,
			CopyRequestID: table.CopyRequestID, CopyActor: table.CopyActor,
			CopySourcePublicationID: table.CopySourcePublicationID, CopySourceVersion: table.CopySourceVersion,
			CopySourceProductCount: table.CopySourceProductCount, CopySourceSpecCount: table.CopySourceSpecCount,
			CopyProductCount: table.CopyProductCount, CopySpecCount: table.CopySpecCount,
			CopySkipProductCount: table.CopySkipProductCount, CopySkipSpecCount: table.CopySkipSpecCount,
		})
		commands = append(commands, item)
	}
	rows, err := repo.SaveBeanListBatch(ctx, commands, publish)
	if err != nil {
		return nil, err
	}
	if len(rows) != len(commands) {
		return nil, fmt.Errorf("价格表发布结果不完整")
	}
	for i := range rows {
		rows[i].PublicationTableMetadata = BeanListBatchMetadata(rows[i].Config)
	}
	return &BeanListBatchResult{ReleaseID: rows[0].ReleaseID, Version: rows[0].Version, Tables: rows}, nil
}

// NextBeanListPublicationVersion is also used under the repository scope lock.
func NextBeanListPublicationVersion(requested string, rows []BeanListPublication) string {
	return nextBeanListPublicationVersion(requested, rows)
}

func beanListBatchHasRows(value any) bool { rows, ok := value.([]any); return ok && len(rows) > 0 }

func beanListBatchHasContent(content map[string]any) bool {
	if beanListBatchHasRows(content["price_rows"]) {
		return true
	}
	groups, _ := content["groups"].([]any)
	for _, raw := range groups {
		if group, ok := raw.(map[string]any); ok && beanListBatchHasRows(group["items"]) {
			return true
		}
	}
	return false
}

// BeanListPublicationHasContent reports whether a saved publication contains
// at least one price row that can be rendered or downloaded.
func BeanListPublicationHasContent(content map[string]any) bool {
	return beanListBatchHasContent(content)
}

func validateBeanListBatchPrices(cmd PublishBeanListCommand) error {
	if rows, ok := cmd.Content["price_rows"].([]any); ok && len(rows) > 0 {
		for i, raw := range rows {
			row, ok := raw.(map[string]any)
			if !ok || numberValue(row["final_unit_price"]) <= 0 {
				return fmt.Errorf("第%d个价格行缺少有效最终价，请重新生成预览", i+1)
			}
			if numberValue(row["product_id"]) <= 0 && numberValue(row["sku_id"]) <= 0 {
				return fmt.Errorf("第%d个价格行缺少商品身份", i+1)
			}
		}
		return nil
	}
	groups, _ := cmd.Content["groups"].([]any)
	for _, rawGroup := range groups {
		group, _ := rawGroup.(map[string]any)
		items, _ := group["items"].([]any)
		for i, raw := range items {
			item, _ := raw.(map[string]any)
			hasPrice := false
			for _, key := range []string{"commercial_wholesale_tiers", "green_bean_sale_tiers", "retail_bean_tiers", "drip_wholesale_tiers"} {
				tiers, _ := item[key].([]any)
				for _, rawTier := range tiers {
					tier, _ := rawTier.(map[string]any)
					hasPrice = hasPrice || numberValue(tier["final_unit_price"]) > 0
				}
			}
			if !hasPrice {
				return fmt.Errorf("商品「%s」（第%d项）缺少发布报价，请重新生成预览", stringValue(item["name"]), i+1)
			}
		}
	}
	return nil
}
