package customerportal

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

type ProcessingHistoryQuery struct {
	Section, DateFrom, DateTo, Product, Document, Status string
	Page, Limit                                          int
	IncludeFreight, IncludeShipping                      bool
}

func (q *ProcessingHistoryQuery) Normalize() error {
	for _, date := range []string{q.DateFrom, q.DateTo} {
		if date != "" {
			if _, err := time.Parse("2006-01-02", date); err != nil {
				return errors.New("日期无效")
			}
		}
	}
	if q.DateFrom != "" && q.DateTo != "" && q.DateFrom > q.DateTo {
		return errors.New("开始日期不能晚于结束日期")
	}
	if q.Page < 0 || q.Page > 100000000 || q.Limit < 0 || q.Limit > 100 {
		return errors.New("分页参数无效")
	}
	if q.Page == 0 {
		q.Page = 1
	}
	if q.Limit == 0 {
		q.Limit = 25
	}
	q.Product = strings.TrimSpace(q.Product)
	q.Document = strings.TrimSpace(q.Document)
	q.Status = strings.TrimSpace(q.Status)
	return nil
}

type ProcessingHistoryRow struct {
	Cells  []any `json:"cells"`
	BillID int64 `json:"bill_id,omitempty"`
}
type ProcessingHistoryPage struct {
	Key      string                 `json:"key"`
	Title    string                 `json:"title"`
	Columns  []string               `json:"columns"`
	Rows     []ProcessingHistoryRow `json:"rows"`
	Page     int                    `json:"page"`
	Limit    int                    `json:"limit"`
	Total    int                    `json:"total"`
	Sections []string               `json:"sections,omitempty"`
}
type ProcessingHistoryReader interface {
	ProcessingHistory(context.Context, int64, ProcessingHistoryQuery) (ProcessingHistoryPage, error)
	ProcessingHistoryExport(context.Context, int64, ProcessingHistoryQuery, []string) ([]ProcessingHistoryPage, error)
	GetProcessingBillForCustomer(context.Context, int64, int64) (CustomerBillDetail, error)
}

func HistorySections(has func(string) bool, archived ...bool) []string {
	if !has(CapabilityProcessing) {
		if len(archived) == 0 || !archived[0] {
			return nil
		}
		sections := []string{"production", "operations"}
		if has(CapabilitySettlement) {
			sections = append(sections, "fees", "bills")
		}
		return sections
	}
	sections := []string{"inventory", "movements", "production", "operations", "expected"}
	if has(CapabilityDirectShip) {
		sections = append(sections, "shipping")
	}
	if has(CapabilitySettlement) {
		sections = append(sections, "fees", "bills")
	}
	return sections
}
func (s *Service) ProcessingHistory(ctx context.Context, id int64, q ProcessingHistoryQuery) (ProcessingHistoryPage, error) {
	r, ok := s.repo.(interface {
		ProcessingHistory(context.Context, int64, ProcessingHistoryQuery) (ProcessingHistoryPage, error)
	})
	if !ok || id <= 0 {
		return ProcessingHistoryPage{}, fmt.Errorf("客户历史服务不可用")
	}
	return r.ProcessingHistory(ctx, id, q)
}
func (s *Service) ProcessingHistoryExport(ctx context.Context, id int64, q ProcessingHistoryQuery, sections []string) ([]ProcessingHistoryPage, error) {
	r, ok := s.repo.(interface {
		ProcessingHistoryExport(context.Context, int64, ProcessingHistoryQuery, []string) ([]ProcessingHistoryPage, error)
	})
	if !ok || id <= 0 {
		return nil, fmt.Errorf("客户历史服务不可用")
	}
	return r.ProcessingHistoryExport(ctx, id, q, sections)
}
func (s *Service) GetProcessingBillForCustomer(ctx context.Context, id, billID int64) (CustomerBillDetail, error) {
	r, ok := s.repo.(customerProcessingBillRepository)
	if !ok || id <= 0 || billID <= 0 {
		return CustomerBillDetail{}, ErrCustomerBillNotFound
	}
	return r.GetCustomerProcessingBill(ctx, id, billID)
}

var historyStatusNames = map[string]string{
	"submitted": "已提交", "pending": "待处理", "planned": "已计划", "awaiting_schedule": "待排产", "ready": "待开工", "released": "已下达", "running": "生产中", "paused": "已暂停", "partially_completed": "部分完成", "completed": "已完成", "cancelled": "已取消", "confirmed": "已确认", "paid": "已付", "settled": "已结算", "reversed": "已冲销", "unsettled": "待出账", "reserved": "已预留", "converted": "已转实物", "shortfall": "缺口", "partially_converted": "部分转实物", "shipped": "已发货", "draft": "草稿", "open": "待处理",
}

func HistoryStatusLabel(value string) string {
	if label, ok := historyStatusNames[value]; ok {
		return label
	}
	return value
}
func HistoryStatusCriteria(input string) []string {
	out := []string{input}
	for code, name := range historyStatusNames {
		if input != "" && strings.Contains(name, input) {
			out = append(out, code)
		}
	}
	return out
}
func billReportNumber(s string) any {
	if s == "" {
		return nil
	}
	value, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return s
	}
	return value
}

// AdjustmentAmount uses the frozen calculation, never a current template.
func (l CustomerBillLine) AdjustmentAmount() string {
	if !l.Manual {
		return ""
	}
	original, err := strconv.ParseFloat(l.CalculatedAmount, 64)
	if err != nil {
		return ""
	}
	final, err := strconv.ParseFloat(l.Amount, 64)
	if err != nil {
		return ""
	}
	cents := int64(math.Round(final*100)) - int64(math.Round(original*100))
	return fmt.Sprintf("%.2f", float64(cents)/100)
}

func BillSheets(b CustomerBillDetail) []ProcessingHistoryPage {
	summary := ProcessingHistoryPage{Title: "账单", Columns: []string{"账单号", "状态", "出账时间", "付款时间", "币种", "金额"}, Rows: []ProcessingHistoryRow{{Cells: []any{b.SettlementNo, HistoryStatusLabel(b.Status), b.ConfirmedAt, b.PaidAt, b.Currency, billReportNumber(b.TotalAmount)}}}}
	lines := ProcessingHistoryPage{Title: "加工费明细", Columns: []string{"工单号", "商品", "工序", "服务项目", "单位", "数量", "阶梯起点", "单价", "金额"}}
	manual := slices.ContainsFunc(b.Lines, func(l CustomerBillLine) bool { return l.Manual })
	if manual {
		lines.Columns[8] = "出账金额"
		lines.Columns = append(lines.Columns, "原试算金额", "调整差额", "计价说明")
	}
	work := map[int64]CustomerBillWorkOrder{}
	for _, w := range b.WorkOrders {
		work[w.WorkOrderID] = w
	}
	for _, l := range b.Lines {
		w := work[l.WorkOrderID]
		cells := []any{w.WorkOrderNo, w.ProductName, l.OperationName, l.FeeName, l.BillingUnit, billReportNumber(l.BaseQuantity), billReportNumber(l.TierMinQuantity), billReportNumber(l.UnitPrice), billReportNumber(l.Amount)}
		if l.Manual {
			cells = append(cells, billReportNumber(l.CalculatedAmount), billReportNumber(l.AdjustmentAmount()), "手动调整")
		} else if manual {
			cells = append(cells, "—", "—", "—")
		}
		lines.Rows = append(lines.Rows, ProcessingHistoryRow{Cells: cells})
	}
	return []ProcessingHistoryPage{summary, lines}
}

// MeWithWorkOrderHistory adds navigation hints for the miniapp home screen.
// Routine stock, order, and fulfillment calls need only Me.
func (s *Service) MeWithWorkOrderHistory(ctx context.Context, token string) (CurrentContext, error) {
	current, err := s.Me(ctx, token)
	if err != nil || current.CurrentCustomerID <= 0 || current.AccountType == "employee" {
		return current, err
	}
	if current.HasCapability(CapabilityProcessing) {
		s.setProcessingPriceTableHint(ctx, &current)
		return current, nil
	}
	if r, ok := s.repo.(interface {
		HasProcessingRequests(context.Context, int64) (bool, error)
	}); ok {
		current.HasProcessingHistory, err = r.HasProcessingRequests(ctx, current.CurrentCustomerID)
	}
	return current, err
}

// Resolve the archived scope from owned work orders on the server. A retired
// customer keeps their production record and permitted statements.
func WorkOrderHistorySections(ctx context.Context, service any, customerID int64, has func(string) bool) ([]string, error) {
	if has(CapabilityProcessing) {
		return HistorySections(has), nil
	}
	if r, ok := service.(interface {
		HasProcessingRequests(context.Context, int64) (bool, error)
	}); ok && customerID > 0 {
		found, err := r.HasProcessingRequests(ctx, customerID)
		if err != nil {
			return nil, err
		}
		return HistorySections(has, found), nil
	}
	return nil, nil
}
func (s *Service) HasProcessingRequests(ctx context.Context, id int64) (bool, error) {
	r, ok := s.repo.(interface {
		HasProcessingRequests(context.Context, int64) (bool, error)
	})
	if !ok || id <= 0 {
		return false, nil
	}
	return r.HasProcessingRequests(ctx, id)
}
