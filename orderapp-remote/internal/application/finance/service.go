package finance

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	domain "orderapp/internal/domain/finance"
)

const (
	AllocationPeriodExpense = "period_expense"
	AllocationMainCost      = "main_cost"
)

type SettingsSnapshot struct {
	domain.Settings
	CloseModeAdminUsers []string `json:"close_mode_admin_users,omitempty"`
	CanManageCloseMode  bool     `json:"can_manage_close_mode"`
}

type Expense struct {
	ID            int64        `json:"id"`
	Date          string       `json:"date"`
	Month         string       `json:"month"`
	Category      string       `json:"category"`
	Amount        domain.Money `json:"amount"`
	Allocation    string       `json:"allocation"`
	EmployeeID    int64        `json:"employee_id,omitempty"`
	EmployeeName  string       `json:"employee_name,omitempty"`
	OrderID       int64        `json:"order_id,omitempty"`
	CustomerID    int64        `json:"customer_id,omitempty"`
	ProductID     int64        `json:"product_id,omitempty"`
	BatchNo       string       `json:"batch_no,omitempty"`
	DimensionNote string       `json:"dimension_note,omitempty"`
	Payment       string       `json:"payment,omitempty"`
	Note          string       `json:"note,omitempty"`
	Actor         string       `json:"actor,omitempty"`
	CreatedAt     string       `json:"created_at,omitempty"`
}

type CreateExpenseCommand struct {
	Date          string       `json:"date"`
	Month         string       `json:"month,omitempty"`
	Category      string       `json:"category"`
	Amount        domain.Money `json:"amount"`
	Allocation    string       `json:"allocation"`
	EmployeeID    int64        `json:"employee_id,omitempty"`
	OrderID       int64        `json:"order_id,omitempty"`
	CustomerID    int64        `json:"customer_id,omitempty"`
	ProductID     int64        `json:"product_id,omitempty"`
	BatchNo       string       `json:"batch_no,omitempty"`
	DimensionNote string       `json:"dimension_note,omitempty"`
	Payment       string       `json:"payment,omitempty"`
	Note          string       `json:"note,omitempty"`
	Actor         string       `json:"-"`
}

type ExpenseFilter struct {
	Month      string `json:"month"`
	EmployeeID int64  `json:"employee_id,omitempty"`
	CustomerID int64  `json:"customer_id,omitempty"`
}

type ReportFilter struct {
	Month      string `json:"month"`
	CustomerID int64  `json:"customer_id,omitempty"`
}

type ExpenseEmployee struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

type Exception struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Count   int    `json:"count,omitempty"`
}

type ClosingReview struct {
	Month string             `json:"month"`
	Items []ClosingCheckItem `json:"items"`
}

func (r ClosingReview) HasCode(code string) bool {
	for _, item := range r.Items {
		if item.Code == code {
			return true
		}
	}
	return false
}

type ClosingCheckItem struct {
	Code     string `json:"code"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
	Count    int    `json:"count,omitempty"`
}

type OrderSaleItem struct {
	Name      string   `json:"name"`
	Spec      string   `json:"spec,omitempty"`
	Quantity  float64  `json:"quantity"`
	Unit      string   `json:"unit"`
	UnitPrice *float64 `json:"unit_price"`
	LineTotal *float64 `json:"line_total"`
}

type SourceDetail struct {
	Items                  []OrderSaleItem `json:"items,omitempty"`
	Quantity               float64         `json:"quantity,omitempty"`
	Unit                   string          `json:"unit,omitempty"`
	CostSource             string          `json:"cost_source,omitempty"`
	PendingReason          string          `json:"pending_reason,omitempty"`
	CostUnavailable        bool            `json:"cost_unavailable"`
	Section                string          `json:"section"`
	SourceType             string          `json:"source_type"`
	SourceID               int64           `json:"source_id,omitempty"`
	Date                   string          `json:"date,omitempty"`
	Name                   string          `json:"name"`
	Category               string          `json:"category,omitempty"`
	Counterparty           string          `json:"counterparty,omitempty"`
	PaymentMethod          string          `json:"payment_method,omitempty"`
	PaymentVoucherFilename string          `json:"payment_voucher_filename,omitempty"`
	PaymentVoucherURL      string          `json:"payment_voucher_url,omitempty"`
	Amount                 domain.Money    `json:"amount"`
	Link                   string          `json:"link,omitempty"`
}

type DrilldownSection struct {
	CostUnavailable bool           `json:"cost_unavailable"`
	Section         string         `json:"section"`
	Title           string         `json:"title"`
	Total           domain.Money   `json:"total"`
	Rows            []SourceDetail `json:"rows"`
}

func (r SourceDetail) MarshalJSON() ([]byte, error) {
	type plain SourceDetail
	raw, err := json.Marshal(plain(r))
	if err != nil || !r.CostUnavailable {
		return raw, err
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	fields["amount"] = json.RawMessage("null")
	return json.Marshal(fields)
}
func (r DrilldownSection) MarshalJSON() ([]byte, error) {
	type plain DrilldownSection
	raw, err := json.Marshal(plain(r))
	if err != nil || !r.CostUnavailable {
		return raw, err
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	fields["total"] = json.RawMessage("null")
	return json.Marshal(fields)
}

type ReportDrilldown struct {
	Month               string             `json:"month"`
	Sections            []DrilldownSection `json:"sections"`
	SnapshotUnavailable bool               `json:"snapshot_unavailable,omitempty"`
}

func (d ReportDrilldown) SectionTotal(section string) domain.Money {
	for _, row := range d.Sections {
		if row.Section == section {
			return row.Total
		}
	}
	return 0
}

type TaxLedgerEntry struct {
	ID           int64        `json:"id"`
	Month        string       `json:"month"`
	Kind         string       `json:"kind"`
	InvoiceNo    string       `json:"invoice_no,omitempty"`
	Counterparty string       `json:"counterparty,omitempty"`
	TotalAmount  domain.Money `json:"total_amount"`
	TaxAmount    domain.Money `json:"tax_amount"`
	Status       string       `json:"status"`
	Note         string       `json:"note,omitempty"`
	Actor        string       `json:"actor,omitempty"`
	CreatedAt    string       `json:"created_at,omitempty"`
}

type CreateTaxLedgerCommand struct {
	Month        string       `json:"month"`
	Kind         string       `json:"kind"`
	InvoiceNo    string       `json:"invoice_no,omitempty"`
	Counterparty string       `json:"counterparty,omitempty"`
	TotalAmount  domain.Money `json:"total_amount"`
	TaxAmount    domain.Money `json:"tax_amount"`
	Status       string       `json:"status"`
	Note         string       `json:"note,omitempty"`
	Actor        string       `json:"-"`
}

type VoucherDraft struct {
	Summary string       `json:"summary"`
	Debit   string       `json:"debit"`
	Credit  string       `json:"credit"`
	Amount  domain.Money `json:"amount"`
	Source  string       `json:"source,omitempty"`
}

type AccountantHandoff struct {
	Month         string               `json:"month"`
	Report        domain.MonthlyReport `json:"report"`
	Checklist     []ClosingCheckItem   `json:"checklist"`
	Drilldown     ReportDrilldown      `json:"drilldown"`
	TaxLedger     []TaxLedgerEntry     `json:"tax_ledger"`
	VoucherDrafts []VoucherDraft       `json:"voucher_drafts"`
}

type Dashboard struct {
	Settings   SettingsSnapshot     `json:"settings"`
	Report     domain.MonthlyReport `json:"report"`
	Exceptions []Exception          `json:"exceptions"`
	Daily      DailySummary         `json:"daily"`
}

type CloseMonthCommand struct {
	Month string `json:"month"`
	Actor string `json:"-"`
}

type SwitchClosingModeCommand struct {
	Mode  string `json:"mode"`
	Actor string `json:"-"`
}

type CreateAdjustmentCommand struct {
	Month  string       `json:"month"`
	Type   string       `json:"type"`
	Amount domain.Money `json:"amount"`
	Reason string       `json:"reason"`
	Note   string       `json:"note,omitempty"`
	Actor  string       `json:"-"`
}

type AdjustmentRecord struct {
	ID        int64        `json:"id"`
	Month     string       `json:"month"`
	Type      string       `json:"type"`
	Amount    domain.Money `json:"amount"`
	Reason    string       `json:"reason"`
	Note      string       `json:"note,omitempty"`
	Actor     string       `json:"actor,omitempty"`
	CreatedAt string       `json:"created_at,omitempty"`
}

type Repository interface {
	LoadSettings(ctx context.Context) (SettingsSnapshot, error)
	SaveSettings(ctx context.Context, snapshot SettingsSnapshot, actor string) (SettingsSnapshot, error)
	MonthlySourceTotals(ctx context.Context, filter ReportFilter) (domain.MonthlySourceTotals, []Exception, error)
	ListAdjustments(ctx context.Context, month string) ([]AdjustmentRecord, error)
	CreateExpense(ctx context.Context, cmd CreateExpenseCommand) (Expense, error)
	ListExpenses(ctx context.Context, filter ExpenseFilter) ([]Expense, error)
	ListExpenseEmployees(ctx context.Context) ([]ExpenseEmployee, error)
	FinanceSourceDetails(ctx context.Context, filter ReportFilter) ([]SourceDetail, error)
	ListTaxLedger(ctx context.Context, month string) ([]TaxLedgerEntry, error)
	CreateTaxLedgerEntry(ctx context.Context, cmd CreateTaxLedgerCommand) (TaxLedgerEntry, error)
	SaveMonthlyReport(ctx context.Context, report domain.MonthlyReport, actor string) (domain.MonthlyReport, error)
	MonthlyReportStatus(ctx context.Context, month string) (string, error)
	CreateAdjustment(ctx context.Context, cmd CreateAdjustmentCommand) (AdjustmentRecord, error)
}

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Settings(ctx context.Context, actor string) (SettingsSnapshot, error) {
	snapshot, err := s.loadSettings(ctx)
	if err != nil {
		return SettingsSnapshot{}, err
	}
	snapshot.CanManageCloseMode = canManageCloseMode(snapshot.CloseModeAdminUsers, actor)
	return snapshot, nil
}

func (s *Service) SaveSettings(ctx context.Context, snapshot SettingsSnapshot, actor string) (SettingsSnapshot, error) {
	if s.repo == nil {
		return SettingsSnapshot{}, fmt.Errorf("repository required")
	}
	current, err := s.loadSettings(ctx)
	if err != nil {
		return SettingsSnapshot{}, err
	}
	snapshot.Settings = domain.NormalizeSettings(snapshot.Settings)
	canManageMode := canManageCloseMode(current.CloseModeAdminUsers, actor)
	if snapshot.ClosingMode != current.ClosingMode && !canManageMode {
		return SettingsSnapshot{}, fmt.Errorf("closing mode switch requires whitelist")
	}
	if !canManageMode || len(snapshot.CloseModeAdminUsers) == 0 {
		snapshot.CloseModeAdminUsers = current.CloseModeAdminUsers
	}
	saved, err := s.repo.SaveSettings(ctx, snapshot, actor)
	if err != nil {
		return SettingsSnapshot{}, err
	}
	saved.CanManageCloseMode = canManageCloseMode(saved.CloseModeAdminUsers, actor)
	return saved, nil
}

func (s *Service) SwitchClosingMode(ctx context.Context, cmd SwitchClosingModeCommand) (SettingsSnapshot, error) {
	if cmd.Mode != domain.ClosingModeStrongLock && cmd.Mode != domain.ClosingModeLightConfirmation {
		return SettingsSnapshot{}, fmt.Errorf("invalid closing mode")
	}
	current, err := s.loadSettings(ctx)
	if err != nil {
		return SettingsSnapshot{}, err
	}
	if !canManageCloseMode(current.CloseModeAdminUsers, cmd.Actor) {
		return SettingsSnapshot{}, fmt.Errorf("closing mode switch requires whitelist")
	}
	current.ClosingMode = cmd.Mode
	return s.SaveSettings(ctx, current, cmd.Actor)
}

func (s *Service) Dashboard(ctx context.Context, month string) (Dashboard, error) {
	return s.DashboardForScope(ctx, ReportFilter{Month: month})
}

func (s *Service) DashboardForScope(ctx context.Context, filter ReportFilter) (Dashboard, error) {
	filter, err := normalizeReportFilter(filter)
	if err != nil {
		return Dashboard{}, err
	}
	settings, err := s.loadSettings(ctx)
	if err != nil {
		return Dashboard{}, err
	}
	if report, found, err := s.closedReportSnapshot(ctx, filter); err != nil {
		return Dashboard{}, err
	} else if found {
		daily, err := s.dailyData(ctx, filter, report)
		if err != nil {
			return Dashboard{}, err
		}
		// The report itself must remain readable if current source records
		// become unavailable. Preserve live late-cost warnings when possible.
		_, exceptions, sourceErr := s.loadTotals(ctx, filter)
		if sourceErr != nil {
			exceptions = []Exception{{Code: "closed_source_check_unavailable", Message: "已结账快照可查看，但当前来源异常检查暂不可用"}}
		} else if !report.CostUnavailable {
			filtered := exceptions[:0]
			for _, item := range exceptions {
				if item.Code != "production_cost_unavailable" {
					filtered = append(filtered, item)
				}
			}
			exceptions = filtered
		}
		return Dashboard{Settings: settings, Report: report, Exceptions: exceptions, Daily: daily.Summary}, nil
	}
	totals, exceptions, err := s.loadTotals(ctx, filter)
	if err != nil {
		return Dashboard{}, err
	}
	report, err := s.reportFromTotals(ctx, settings.Settings, totals, filter)
	if err != nil {
		return Dashboard{}, err
	}
	if !report.CostUnavailable && totals.CostUnavailable {
		filtered := exceptions[:0]
		for _, item := range exceptions {
			if item.Code != "production_cost_unavailable" {
				filtered = append(filtered, item)
			}
		}
		exceptions = filtered
	}
	daily, err := s.dailyData(ctx, filter, report)
	if err != nil {
		return Dashboard{}, err
	}
	return Dashboard{Settings: settings, Report: report, Exceptions: exceptions, Daily: daily.Summary}, nil
}

func (s *Service) DraftReport(ctx context.Context, filter ReportFilter) (domain.MonthlyReport, error) {
	normalized, err := normalizeReportFilter(filter)
	if err != nil {
		return domain.MonthlyReport{}, err
	}
	if report, found, err := s.closedReportSnapshot(ctx, normalized); err != nil || found {
		return report, err
	}
	settings, err := s.loadSettings(ctx)
	if err != nil {
		return domain.MonthlyReport{}, err
	}
	totals, _, err := s.loadTotals(ctx, normalized)
	if err != nil {
		return domain.MonthlyReport{}, err
	}
	return s.reportFromTotals(ctx, settings.Settings, totals, normalized)
}

// Closed factory reports use the saved accounting snapshot, not live source
// rows which may have changed or become unavailable after the month was closed.
func (s *Service) closedReportSnapshot(ctx context.Context, filter ReportFilter) (domain.MonthlyReport, bool, error) {
	if s.repo == nil {
		return domain.MonthlyReport{}, false, nil
	}
	status, err := s.repo.MonthlyReportStatus(ctx, filter.Month)
	if err != nil {
		return domain.MonthlyReport{}, false, err
	}
	if status != domain.MonthStatusClosed && status != domain.MonthStatusAdjusted {
		return domain.MonthlyReport{}, false, nil
	}
	if filter.CustomerID != 0 {
		if loader, ok := s.repo.(customerSnapshotLoader); ok {
			customer, found, err := loader.LoadCustomerSnapshot(ctx, filter.Month, filter.CustomerID)
			if err != nil {
				return domain.MonthlyReport{}, false, err
			}
			if found {
				customer.Report.Status = status
				return customer.Report, true, nil
			}
		}
		return domain.MonthlyReport{}, false, fmt.Errorf("客户已结账快照不可用，无法可靠查看该客户历史报表")
	}
	loader, ok := s.repo.(interface {
		LoadMonthlyReportSnapshot(context.Context, string) (domain.MonthlyReport, bool, error)
	})
	if !ok {
		return domain.MonthlyReport{}, false, nil
	}
	snapshot, found, err := loader.LoadMonthlyReportSnapshot(ctx, filter.Month)
	if err != nil || !found {
		return domain.MonthlyReport{}, false, err
	}
	rows, err := s.repo.ListAdjustments(ctx, filter.Month)
	if err != nil {
		return domain.MonthlyReport{}, false, err
	}
	adjustments := make([]domain.Adjustment, 0, len(rows))
	for _, row := range rows {
		adjustments = append(adjustments, domain.Adjustment{Type: row.Type, Amount: row.Amount})
	}
	snapshot.AppliedAdjustments = nil
	snapshot.AdjustedTaxExclusiveRevenue = snapshot.TaxExclusiveRevenue
	snapshot.AdjustedMainBusinessCost = snapshot.MainBusinessCost
	snapshot.AdjustedPeriodExpenses = snapshot.PeriodExpenses
	snapshot.AdjustedTaxTotal = snapshot.Tax.TotalTax
	snapshot.Status = status
	return domain.ApplyAdjustments(snapshot, adjustments), true, nil
}

func (s *Service) CloseMonth(ctx context.Context, cmd CloseMonthCommand) (domain.MonthlyReport, error) {
	if err := validateMonth(cmd.Month); err != nil {
		return domain.MonthlyReport{}, err
	}
	if atomic, ok := s.repo.(interface {
		CloseMonthAtomic(context.Context, CloseMonthCommand) (domain.MonthlyReport, error)
	}); ok {
		return atomic.CloseMonthAtomic(ctx, cmd)
	}
	report, err := s.DraftReport(ctx, ReportFilter{Month: cmd.Month})
	if err != nil {
		return domain.MonthlyReport{}, err
	}
	if report.CostUnavailable {
		return domain.MonthlyReport{}, fmt.Errorf("生产成本待核算，暂不能结账")
	}
	if report.Status != domain.MonthStatusAdjusted {
		report.Status = domain.MonthStatusClosed
	}
	if s.repo == nil {
		return report, nil
	}
	return s.repo.SaveMonthlyReport(ctx, report, strings.TrimSpace(cmd.Actor))
}

func (s *Service) CreateExpense(ctx context.Context, cmd CreateExpenseCommand) (Expense, error) {
	if s.repo == nil {
		return Expense{}, fmt.Errorf("repository required")
	}
	normalized, err := normalizeExpenseCommand(cmd)
	if err != nil {
		return Expense{}, err
	}
	settings, err := s.loadSettings(ctx)
	if err != nil {
		return Expense{}, err
	}
	status, err := s.repo.MonthlyReportStatus(ctx, normalized.Month)
	if err != nil {
		return Expense{}, err
	}
	if !domain.CanEditSourceDocument(settings.Settings, status) {
		return Expense{}, fmt.Errorf("month is closed by strong lock")
	}
	if err := s.ensureActiveExpenseEmployee(ctx, normalized.EmployeeID); err != nil {
		return Expense{}, err
	}
	return s.repo.CreateExpense(ctx, normalized)
}

func (s *Service) ensureActiveExpenseEmployee(ctx context.Context, employeeID int64) error {
	if employeeID <= 0 {
		return nil
	}
	rows, err := s.repo.ListExpenseEmployees(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.ID != employeeID {
			continue
		}
		if !row.Active {
			return fmt.Errorf("employee inactive")
		}
		return nil
	}
	return fmt.Errorf("employee not found")
}

func (s *Service) ListExpenses(ctx context.Context, filter ExpenseFilter) ([]Expense, error) {
	normalized, err := normalizeExpenseFilter(filter)
	if err != nil {
		return nil, err
	}
	if s.repo == nil {
		return []Expense{}, nil
	}
	return s.repo.ListExpenses(ctx, normalized)
}

func (s *Service) ListExpenseEmployees(ctx context.Context) ([]ExpenseEmployee, error) {
	if s.repo == nil {
		return []ExpenseEmployee{}, nil
	}
	return s.repo.ListExpenseEmployees(ctx)
}

func (s *Service) ClosingReview(ctx context.Context, filter ReportFilter) (ClosingReview, error) {
	normalized, err := normalizeReportFilter(filter)
	if err != nil {
		return ClosingReview{}, err
	}
	if normalized.CustomerID > 0 {
		report, err := s.DraftReport(ctx, normalized)
		if err != nil {
			return ClosingReview{}, err
		}
		drilldown, err := s.ReportDrilldown(ctx, normalized)
		if err != nil {
			return ClosingReview{}, err
		}
		items := []ClosingCheckItem{
			{
				Code:     "customer_source_drilldown",
				Title:    "客户来源明细",
				Status:   statusFromCount(emptyDrilldownSections(drilldown)),
				Severity: severityFromCount(emptyDrilldownSections(drilldown)),
				Message:  drilldownMessage(drilldown),
				Count:    len(drilldown.Sections),
			},
			{
				Code:     "customer_cost_matching",
				Title:    "客户成本配比",
				Status:   costMatchingStatus(report),
				Severity: costMatchingSeverity(report),
				Message:  costMatchingMessage(report),
			},
			{
				Code:     "customer_month_status",
				Title:    "客户账期状态",
				Status:   "ok",
				Severity: "info",
				Message:  "客户账户只展示当前客户相关收入、费用和工厂账期状态，不执行结账动作。",
			},
		}
		return ClosingReview{Month: normalized.Month, Items: items}, nil
	}
	dashboard, err := s.Dashboard(ctx, normalized.Month)
	if err != nil {
		return ClosingReview{}, err
	}
	ledger, err := s.ListTaxLedger(ctx, normalized.Month)
	if err != nil {
		return ClosingReview{}, err
	}
	drilldown, err := s.ReportDrilldown(ctx, normalized)
	if err != nil {
		return ClosingReview{}, err
	}
	items := []ClosingCheckItem{
		{
			Code:     "source_exceptions",
			Title:    "来源异常",
			Status:   statusFromCount(len(dashboard.Exceptions)),
			Severity: severityFromCount(len(dashboard.Exceptions)),
			Message:  sourceExceptionMessage(len(dashboard.Exceptions)),
			Count:    len(dashboard.Exceptions),
		},
		{
			Code:     "source_drilldown",
			Title:    "报表来源明细",
			Status:   statusFromCount(emptyDrilldownSections(drilldown)),
			Severity: severityFromCount(emptyDrilldownSections(drilldown)),
			Message:  drilldownMessage(drilldown),
			Count:    len(drilldown.Sections),
		},
		{
			Code:     "tax_ledger",
			Title:    "票税台账",
			Status:   statusFromCount(emptyTaxLedgerCount(ledger)),
			Severity: severityFromCount(emptyTaxLedgerCount(ledger)),
			Message:  taxLedgerMessage(ledger),
			Count:    len(ledger),
		},
		{
			Code:     "cost_matching",
			Title:    "成本配比",
			Status:   costMatchingStatus(dashboard.Report),
			Severity: costMatchingSeverity(dashboard.Report),
			Message:  costMatchingMessage(dashboard.Report),
		},
		{
			Code:     "accountant_handoff",
			Title:    "会计交接",
			Status:   "ok",
			Severity: "info",
			Message:  "可导出会计交接 Excel，包含结账检查、来源明细、票税台账和凭证草稿。",
		},
	}
	return ClosingReview{Month: normalized.Month, Items: items}, nil
}

func (s *Service) ReportDrilldown(ctx context.Context, filter ReportFilter) (ReportDrilldown, error) {
	normalized, err := normalizeReportFilter(filter)
	if err != nil {
		return ReportDrilldown{}, err
	}
	if s.repo == nil {
		return ReportDrilldown{Month: normalized.Month}, nil
	}
	status, err := s.repo.MonthlyReportStatus(ctx, normalized.Month)
	if err != nil {
		return ReportDrilldown{}, err
	}
	if normalized.CustomerID > 0 && (status == domain.MonthStatusClosed || status == domain.MonthStatusAdjusted) {
		if loader, ok := s.repo.(customerSnapshotLoader); ok {
			customer, found, err := loader.LoadCustomerSnapshot(ctx, normalized.Month, normalized.CustomerID)
			if err != nil {
				return ReportDrilldown{}, err
			}
			if found {
				return drilldownFromDetails(normalized.Month, customer.Daily.SourceRows), nil
			}
		}
		return ReportDrilldown{}, fmt.Errorf("客户已结账快照不可用，无法可靠查看该客户历史明细")
	}
	if normalized.CustomerID == 0 && (status == domain.MonthStatusClosed || status == domain.MonthStatusAdjusted) {
		if loader, ok := s.repo.(interface {
			LoadDailySnapshot(context.Context, string) (DailySnapshot, bool, error)
		}); ok {
			snapshot, found, err := loader.LoadDailySnapshot(ctx, normalized.Month)
			if err != nil {
				return ReportDrilldown{}, err
			}
			if found {
				return drilldownFromDetails(normalized.Month, snapshot.SourceRows), nil
			}
			return ReportDrilldown{Month: normalized.Month, Sections: []DrilldownSection{}, SnapshotUnavailable: true}, nil
		}
	}
	rows, err := s.repo.FinanceSourceDetails(ctx, normalized)
	if err != nil {
		return ReportDrilldown{}, err
	}
	totals, _, err := s.loadTotals(ctx, normalized)
	if err != nil {
		return ReportDrilldown{}, err
	}
	if totals.CostUnavailable {
		for i := range rows {
			if rows[i].SourceType == "production_cost" {
				rows[i].CostUnavailable = true
			}
		}
	}
	out := drilldownFromDetails(normalized.Month, rows)
	if totals.CostUnavailable && normalized.CustomerID > 0 {
		// Production costs cannot yet be attributed reliably by customer. Do
		// not turn an absent customer production row into a confirmed zero.
		found := false
		for i := range out.Sections {
			if out.Sections[i].Section == "main_cost" {
				out.Sections[i].CostUnavailable = true
				found = true
			}
		}
		if !found {
			out.Sections = append(out.Sections, DrilldownSection{Section: "main_cost", Title: titleForDrilldownSection("main_cost"), CostUnavailable: true, Rows: []SourceDetail{}})
		}
	}
	return out, nil
}

func (s *Service) ListTaxLedger(ctx context.Context, month string) ([]TaxLedgerEntry, error) {
	if err := validateMonth(month); err != nil {
		return nil, err
	}
	if s.repo == nil {
		return []TaxLedgerEntry{}, nil
	}
	return s.repo.ListTaxLedger(ctx, month)
}

func (s *Service) CreateTaxLedgerEntry(ctx context.Context, cmd CreateTaxLedgerCommand) (TaxLedgerEntry, error) {
	if s.repo == nil {
		return TaxLedgerEntry{}, fmt.Errorf("repository required")
	}
	normalized, err := normalizeTaxLedgerCommand(cmd)
	if err != nil {
		return TaxLedgerEntry{}, err
	}
	settings, err := s.loadSettings(ctx)
	if err != nil {
		return TaxLedgerEntry{}, err
	}
	status, err := s.repo.MonthlyReportStatus(ctx, normalized.Month)
	if err != nil {
		return TaxLedgerEntry{}, err
	}
	if !domain.CanEditSourceDocument(settings.Settings, status) {
		return TaxLedgerEntry{}, fmt.Errorf("month is closed by strong lock")
	}
	return s.repo.CreateTaxLedgerEntry(ctx, normalized)
}

func (s *Service) AccountantHandoff(ctx context.Context, filter ReportFilter) (AccountantHandoff, error) {
	normalized, err := normalizeReportFilter(filter)
	if err != nil {
		return AccountantHandoff{}, err
	}
	report, err := s.DraftReport(ctx, normalized)
	if err != nil {
		return AccountantHandoff{}, err
	}
	if report.CostUnavailable {
		return AccountantHandoff{}, fmt.Errorf("生产成本待核算，暂不能生成会计交接")
	}
	review, err := s.ClosingReview(ctx, normalized)
	if err != nil {
		return AccountantHandoff{}, err
	}
	drilldown, err := s.ReportDrilldown(ctx, normalized)
	if err != nil {
		return AccountantHandoff{}, err
	}
	if drilldown.SnapshotUnavailable {
		return AccountantHandoff{}, fmt.Errorf("已结账历史来源明细不可用，暂不能生成会计交接")
	}
	ledger := []TaxLedgerEntry{}
	if normalized.CustomerID == 0 {
		ledger, err = s.ListTaxLedger(ctx, normalized.Month)
		if err != nil {
			return AccountantHandoff{}, err
		}
	}
	return AccountantHandoff{
		Month:         normalized.Month,
		Report:        report,
		Checklist:     review.Items,
		Drilldown:     drilldown,
		TaxLedger:     ledger,
		VoucherDrafts: voucherDraftsFromReport(report),
	}, nil
}

func (s *Service) CreateAdjustment(ctx context.Context, cmd CreateAdjustmentCommand) (AdjustmentRecord, error) {
	if s.repo == nil {
		return AdjustmentRecord{}, fmt.Errorf("repository required")
	}
	normalized, err := normalizeAdjustmentCommand(cmd)
	if err != nil {
		return AdjustmentRecord{}, err
	}
	status, err := s.repo.MonthlyReportStatus(ctx, normalized.Month)
	if err != nil {
		return AdjustmentRecord{}, err
	}
	if status != domain.MonthStatusClosed && status != domain.MonthStatusAdjusted {
		return AdjustmentRecord{}, fmt.Errorf("month must be closed before adjustment")
	}
	return s.repo.CreateAdjustment(ctx, normalized)
}

func (s *Service) loadSettings(ctx context.Context) (SettingsSnapshot, error) {
	if s.repo == nil {
		return SettingsSnapshot{Settings: domain.DefaultSettings()}, nil
	}
	snapshot, err := s.repo.LoadSettings(ctx)
	if err != nil {
		return SettingsSnapshot{}, err
	}
	snapshot.Settings = domain.NormalizeSettings(snapshot.Settings)
	return snapshot, nil
}

func (s *Service) loadTotals(ctx context.Context, filter ReportFilter) (domain.MonthlySourceTotals, []Exception, error) {
	if s.repo == nil {
		return domain.MonthlySourceTotals{Month: filter.Month}, nil, nil
	}
	totals, exceptions, err := s.repo.MonthlySourceTotals(ctx, filter)
	if err != nil {
		return domain.MonthlySourceTotals{}, nil, err
	}
	totals.Month = filter.Month
	return totals, exceptions, nil
}

func (s *Service) reportFromTotals(ctx context.Context, settings domain.Settings, totals domain.MonthlySourceTotals, filter ReportFilter) (domain.MonthlyReport, error) {
	report := domain.BuildMonthlyReport(settings, totals)
	adjustments := []domain.Adjustment{}
	if s.repo == nil {
		return report, nil
	}
	if filter.CustomerID == 0 {
		rows, err := s.repo.ListAdjustments(ctx, totals.Month)
		if err != nil {
			return domain.MonthlyReport{}, err
		}
		adjustments = make([]domain.Adjustment, 0, len(rows))
		for _, row := range rows {
			adjustments = append(adjustments, domain.Adjustment{Type: row.Type, Amount: row.Amount})
		}
		report = domain.ApplyAdjustments(report, adjustments)
	}
	status, err := s.repo.MonthlyReportStatus(ctx, totals.Month)
	if err != nil {
		return domain.MonthlyReport{}, err
	}
	report.Status = status
	if filter.CustomerID == 0 && (status == domain.MonthStatusClosed || status == domain.MonthStatusAdjusted) {
		if loader, ok := s.repo.(interface {
			LoadMonthlyReportSnapshot(context.Context, string) (domain.MonthlyReport, bool, error)
		}); ok {
			snapshot, found, err := loader.LoadMonthlyReportSnapshot(ctx, totals.Month)
			if err != nil {
				return domain.MonthlyReport{}, err
			}
			if found {
				// The snapshot owns the frozen base; adjustments may be added
				// after it was saved, so always apply the current list exactly once.
				snapshot.AppliedAdjustments = nil
				snapshot.AdjustedTaxExclusiveRevenue = snapshot.TaxExclusiveRevenue
				snapshot.AdjustedMainBusinessCost = snapshot.MainBusinessCost
				snapshot.AdjustedPeriodExpenses = snapshot.PeriodExpenses
				snapshot.AdjustedTaxTotal = snapshot.Tax.TotalTax
				snapshot.Status = status
				return domain.ApplyAdjustments(snapshot, adjustments), nil
			}
		}
	}
	return report, nil
}

func normalizeExpenseCommand(cmd CreateExpenseCommand) (CreateExpenseCommand, error) {
	cmd.Date = strings.TrimSpace(cmd.Date)
	if _, err := time.Parse("2006-01-02", cmd.Date); err != nil {
		return CreateExpenseCommand{}, fmt.Errorf("invalid date")
	}
	cmd.Category = strings.TrimSpace(cmd.Category)
	if cmd.Category == "" {
		return CreateExpenseCommand{}, fmt.Errorf("category required")
	}
	if cmd.Amount <= 0 {
		return CreateExpenseCommand{}, fmt.Errorf("amount must be > 0")
	}
	if cmd.EmployeeID < 0 {
		return CreateExpenseCommand{}, fmt.Errorf("invalid employee_id")
	}
	if cmd.OrderID < 0 {
		return CreateExpenseCommand{}, fmt.Errorf("invalid order_id")
	}
	if cmd.CustomerID < 0 {
		return CreateExpenseCommand{}, fmt.Errorf("invalid customer_id")
	}
	if cmd.ProductID < 0 {
		return CreateExpenseCommand{}, fmt.Errorf("invalid product_id")
	}
	cmd.BatchNo = strings.TrimSpace(cmd.BatchNo)
	cmd.DimensionNote = strings.TrimSpace(cmd.DimensionNote)
	cmd.Payment = strings.TrimSpace(cmd.Payment)
	cmd.Note = strings.TrimSpace(cmd.Note)
	cmd.Actor = strings.TrimSpace(cmd.Actor)
	cmd.Allocation = strings.TrimSpace(cmd.Allocation)
	if cmd.Allocation == "" {
		cmd.Allocation = AllocationPeriodExpense
	}
	if cmd.Allocation != AllocationPeriodExpense && cmd.Allocation != AllocationMainCost {
		return CreateExpenseCommand{}, fmt.Errorf("invalid allocation")
	}
	cmd.Month = monthFromDate(cmd.Date)
	return cmd, nil
}

func normalizeTaxLedgerCommand(cmd CreateTaxLedgerCommand) (CreateTaxLedgerCommand, error) {
	cmd.Month = strings.TrimSpace(cmd.Month)
	if err := validateMonth(cmd.Month); err != nil {
		return CreateTaxLedgerCommand{}, err
	}
	cmd.Kind = strings.TrimSpace(cmd.Kind)
	switch cmd.Kind {
	case "sales_invoice", "purchase_invoice", "tax_payment", "other":
	default:
		return CreateTaxLedgerCommand{}, fmt.Errorf("invalid tax ledger kind")
	}
	cmd.InvoiceNo = strings.TrimSpace(cmd.InvoiceNo)
	cmd.Counterparty = strings.TrimSpace(cmd.Counterparty)
	if cmd.TotalAmount <= 0 {
		return CreateTaxLedgerCommand{}, fmt.Errorf("total amount must be > 0")
	}
	if cmd.TaxAmount < 0 {
		return CreateTaxLedgerCommand{}, fmt.Errorf("tax amount must be >= 0")
	}
	if cmd.TaxAmount > cmd.TotalAmount {
		return CreateTaxLedgerCommand{}, fmt.Errorf("tax amount exceeds total amount")
	}
	cmd.Status = strings.TrimSpace(cmd.Status)
	if cmd.Status == "" {
		cmd.Status = "pending"
	}
	switch cmd.Status {
	case "pending", "confirmed", "matched":
	default:
		return CreateTaxLedgerCommand{}, fmt.Errorf("invalid tax ledger status")
	}
	cmd.Note = strings.TrimSpace(cmd.Note)
	cmd.Actor = strings.TrimSpace(cmd.Actor)
	return cmd, nil
}

func drilldownFromDetails(month string, rows []SourceDetail) ReportDrilldown {
	order := []string{"revenue", "main_cost", "period_expense", "tax"}
	seen := map[string]*DrilldownSection{}
	for _, row := range rows {
		row.Section = strings.TrimSpace(row.Section)
		if row.Section == "" {
			row.Section = "other"
		}
		if _, ok := seen[row.Section]; !ok {
			seen[row.Section] = &DrilldownSection{Section: row.Section, Title: titleForDrilldownSection(row.Section)}
			if !containsString(order, row.Section) {
				order = append(order, row.Section)
			}
		}
		section := seen[row.Section]
		section.CostUnavailable = section.CostUnavailable || row.CostUnavailable
		section.Total += row.Amount
		section.Rows = append(section.Rows, row)
	}
	sections := make([]DrilldownSection, 0, len(seen))
	for _, key := range order {
		if section, ok := seen[key]; ok {
			sections = append(sections, *section)
		}
	}
	return ReportDrilldown{Month: month, Sections: sections}
}

func titleForDrilldownSection(section string) string {
	switch section {
	case "revenue":
		return "收入来源"
	case "main_cost":
		return "主营成本来源"
	case "period_expense":
		return "期间费用来源"
	case "tax":
		return "票税来源"
	default:
		return "其他来源"
	}
}

func containsString(rows []string, want string) bool {
	for _, row := range rows {
		if row == want {
			return true
		}
	}
	return false
}

func statusFromCount(count int) string {
	if count > 0 {
		return "warn"
	}
	return "ok"
}

func severityFromCount(count int) string {
	if count > 0 {
		return "warning"
	}
	return "info"
}

func sourceExceptionMessage(count int) string {
	if count > 0 {
		return fmt.Sprintf("发现 %d 项来源异常，结账前建议处理。", count)
	}
	return "未发现来源异常。"
}

func emptyDrilldownSections(drilldown ReportDrilldown) int {
	if len(drilldown.Sections) == 0 {
		return 1
	}
	return 0
}

func drilldownMessage(drilldown ReportDrilldown) string {
	if len(drilldown.Sections) == 0 {
		return "本月暂未归集到可钻取来源。"
	}
	return "收入、成本、费用来源明细已生成，可在经营报告中钻取查看。"
}

func emptyTaxLedgerCount(rows []TaxLedgerEntry) int {
	if len(rows) == 0 {
		return 1
	}
	return 0
}

func taxLedgerMessage(rows []TaxLedgerEntry) string {
	if len(rows) == 0 {
		return "本月暂无票税台账记录，结账前建议补齐发票、税款或未取票说明。"
	}
	return fmt.Sprintf("本月已有 %d 条票税台账记录。", len(rows))
}

func costMatchingStatus(report domain.MonthlyReport) string {
	if report.CostUnavailable {
		return "warn"
	}
	if report.RevenueTaxInclusive > 0 && report.MainBusinessCost <= 0 {
		return "warn"
	}
	return "ok"
}

func costMatchingSeverity(report domain.MonthlyReport) string {
	if costMatchingStatus(report) == "warn" {
		return "warning"
	}
	return "info"
}

func costMatchingMessage(report domain.MonthlyReport) string {
	if report.CostUnavailable {
		return "生产成本待核算，暂无法计算毛利与所得税。"
	}
	if costMatchingStatus(report) == "warn" {
		return "本月有收入但未匹配主营成本，需确认生产成本、进货成本或主营成本费用归集。"
	}
	return "主营成本已参与毛利测算。"
}

func voucherDraftsFromReport(report domain.MonthlyReport) []VoucherDraft {
	rows := []VoucherDraft{
		{Summary: report.Month + " 收入结转", Debit: "应收账款/银行存款", Credit: "主营业务收入", Amount: report.TaxExclusiveRevenue, Source: "finance_report.revenue"},
		{Summary: report.Month + " 主营成本结转", Debit: "主营业务成本", Credit: "库存商品/生产成本", Amount: report.MainBusinessCost, Source: "finance_report.main_cost"},
		{Summary: report.Month + " 期间费用归集", Debit: "销售费用/管理费用", Credit: "银行存款/应付账款", Amount: report.PeriodExpenses, Source: "finance_report.expense"},
		{Summary: report.Month + " 增值税估算", Debit: "应交税费-应交增值税", Credit: "应交税费-未交增值税", Amount: report.Tax.VATPayable, Source: "finance_report.tax"},
		{Summary: report.Month + " 附加税估算", Debit: "税金及附加", Credit: "应交税费-附加税", Amount: report.Tax.Surtax, Source: "finance_report.tax"},
		{Summary: report.Month + " 企业所得税估算", Debit: "所得税费用", Credit: "应交税费-企业所得税", Amount: report.Tax.CITPayable, Source: "finance_report.tax"},
		{Summary: report.Month + " 本年利润结转", Debit: "主营业务收入", Credit: "本年利润", Amount: report.AdjustedNetProfit, Source: "finance_report.net_profit"},
	}
	out := make([]VoucherDraft, 0, len(rows))
	for _, row := range rows {
		if row.Amount < 0 {
			row.Amount = -row.Amount
		}
		out = append(out, row)
	}
	return out
}

func normalizeExpenseFilter(filter ExpenseFilter) (ExpenseFilter, error) {
	filter.Month = strings.TrimSpace(filter.Month)
	if err := validateMonth(filter.Month); err != nil {
		return ExpenseFilter{}, err
	}
	if filter.EmployeeID < 0 {
		return ExpenseFilter{}, fmt.Errorf("invalid employee_id")
	}
	if filter.CustomerID < 0 {
		return ExpenseFilter{}, fmt.Errorf("invalid customer_id")
	}
	return filter, nil
}

func normalizeReportFilter(filter ReportFilter) (ReportFilter, error) {
	filter.Month = strings.TrimSpace(filter.Month)
	if err := validateMonth(filter.Month); err != nil {
		return ReportFilter{}, err
	}
	if filter.CustomerID < 0 {
		return ReportFilter{}, fmt.Errorf("invalid customer_id")
	}
	return filter, nil
}

func normalizeAdjustmentCommand(cmd CreateAdjustmentCommand) (CreateAdjustmentCommand, error) {
	cmd.Month = strings.TrimSpace(cmd.Month)
	if err := validateMonth(cmd.Month); err != nil {
		return CreateAdjustmentCommand{}, err
	}
	cmd.Type = strings.TrimSpace(cmd.Type)
	switch cmd.Type {
	case domain.AdjustmentRevenue, domain.AdjustmentMainCost, domain.AdjustmentExpense, domain.AdjustmentTax, domain.AdjustmentOther:
	default:
		return CreateAdjustmentCommand{}, fmt.Errorf("invalid adjustment type")
	}
	if cmd.Amount == 0 {
		return CreateAdjustmentCommand{}, fmt.Errorf("amount required")
	}
	cmd.Reason = strings.TrimSpace(cmd.Reason)
	if cmd.Reason == "" {
		return CreateAdjustmentCommand{}, fmt.Errorf("reason required")
	}
	return cmd, nil
}

func validateMonth(month string) error {
	month = strings.TrimSpace(month)
	if _, err := time.Parse("2006-01", month); err != nil {
		return fmt.Errorf("invalid month")
	}
	return nil
}

func monthFromDate(date string) string {
	if len(date) >= 7 {
		return date[:7]
	}
	return ""
}

func canManageCloseMode(users []string, actor string) bool {
	actor = strings.TrimSpace(actor)
	if actor == "" {
		return false
	}
	for _, user := range closeModeAdminCandidates(users) {
		if strings.EqualFold(strings.TrimSpace(user), actor) {
			return true
		}
	}
	return false
}

func closeModeAdminCandidates(users []string) []string {
	out := append([]string{}, users...)
	for _, part := range strings.FieldsFunc(os.Getenv("FINANCE_CLOSE_MODE_ADMIN_USERS"), func(r rune) bool {
		return r == ',' || r == ';' || r == '\n'
	}) {
		if value := strings.TrimSpace(part); value != "" {
			out = append(out, value)
		}
	}
	return out
}
