# PR-867 履约客户费用页统一处理加工账单

分支 `codex/fulfillment-processing-billing`，交付目标为开发环境 ERP。Van 业务验收待确认。

## 操作验收

| 入口 | 操作和预期 |
| --- | --- |
| 财务管理 → 代加工账单 | 搜索客户、翻页，核对已核价工单的未出账金额、另列的待核价张数、已出账待收和已收金额。只从「客户费用」进入明细，返回后保留查询和页码。 |
| 履约客户 → 费用 → 未出账 | 展开加工申请，按工单和批次核对工序顺序、计量和合计。分批加工归属原申请，购豆加工归属原销售明细。递归中间工单不重复收费。 |
| 工序筛选 | 例如 200 盒挂耳，烘焙 266.37 元，制袋装盒 2,100 元。合计 2,366.37 元。筛烘焙时合计 266.37 元，仍显示整单 2,366.37 元及包装明细。预览出账始终包含所选工单全部工序。 |
| 展开 → 修改费用 | 可手调到零，须填写原因。原模板发布新版后可按最新模板预览并保存。仅保存才更新该工单的计费版本，覆盖此前手调，保留原申请快照。无锁价的旧工单需先选已发布模板，按有记录的实际计量核算。 |
| 预览出账 → 确认加工出账 | 同版本可勾选合并，不同版本分别处理。模拟其他操作人改单、申请取消或替换后再确认，过期预览应被拒绝。重复确认不重复记账。履约出账与加工出账分开结算。 |
| 已出账 → 加工账单 | 核对工单、工序和金额，导出 PDF、Excel。手调行可对照原计和最终金额。旧快照保持可读。已出账费用锁定，更正走调整单或冲销。收款单独登记。 |

## 回归证据

- 首次验证全局查询和财务专用查询返回 404。按申请汇总前，分页与工序筛选会拆散明细。Vue 缺少客户页改费、出账和历史账单操作，未锁价工单无法选模板改费。补充接口、查询和页面后由 `TestProcessingOverviewAndRunsHTTP`、`TestProcessingGroupBeforePagination` 及两个账单 DOM 测试文件覆盖。
- 隔离 PostgreSQL 以同一客户多工单、购豆加工、历史冲销、其他货主为样本。更新试算由 81.75 元变为 131.25 元，保存前查询仍为 81.75 元，保存后依次核对未出账、已出账待收、已付款、冲销和操作日志。旧工单选模板后由 9 元改为 5.25 元，正式账单按 5.25 元锁定。
- 初始用例复现同工序按件、按重量并收时漏掉一项仍通过、按件费用跨类别丢阶梯、仅计划量能出账、公斤实绩误按克处理、取消的申请仍能沿用预览。修复后逐项验证。零金额、重复改费、跨模板、跨客户、已出账、旧预览、申请与母单归属、缺实绩均有保护。
- 员工查看加工账单要求财务读权限。财务受限入口只查加工费。历史账单按客户号和结算批次绑定。客户门户只能读取自身有结算权限的数据。改费、确认、付款、调整与冲销仍需财务写权限。
- 导出测试先复现手调信息丢失和中文换行缺字。隔离接口核对 JSON、PDF、Excel、文件头、权限及旧快照。渲染短单及 48 条明细的 6 页长单，检查金额、分页及汉字。沿用原下载路径和私有禁缓存响应。
- 本地 Chrome 核对桌面和 390、320 像素宽布局，展开、改费和预览无页面横向溢出。使用只读投影和模拟预览，所有真实业务写入测试均在隔离库进行。

## 验证命令

本地 103 个 Go 测试包、2,453 项 Vue 测试、93 项含隔离 PostgreSQL 的定向验证通过，定向用例无跳过。Vite 构建通过。

- `scripts/verify_kferp.sh changed`、`scripts/verify_kferp.sh backend`、`scripts/verify_kferp.sh frontend-tests`、`scripts/verify_kferp.sh frontend-build`。
- 在 `orderapp-remote` 指向独立临时 PostgreSQL 实例设置 `ORDERAPP_TEST_DATABASE_URL` 和 `KF_RUN_POSTGRES_INTEGRATION=1`，运行以下定向测试。

```bash
go test ./internal/application/{sales,customerportal} ./internal/infrastructure/postgres/{customerportal,customerfulfillment,sales} ./internal/interfaces/http/{support,customerfulfillment,customerportal,sales} ./internal/infrastructure/{excel,pdf} -run 'UnpricedLegacy|ProcessingReprice|RepriceProcessing|ProcessingOverview|ProcessingFees|Unbilled|ProcessingAccess|ProcessingChargeOptions|BillingOrderDate|BillingDetail|PurchaseProcessing|ProcessingBilling|ProcessingGroup|DynamicProcessing|SharedWorkbench|OnDemandOriginalOrderDrip|CustomerBill|ProcessingBill|ProcessingHistory|EmployeeProcessingReport' -v -count=1
```

额外开启数据库集成模式全跑 HTTP 销售包时，83 项历史测试失败。相同环境的基线 `b920440d0` 失败用例名称逐项一致，涉及旧夹具缺表或缺列，如 `product_bom_spec_authorities` 和 `owner_customer_id`。本次未修改无关的订单测试夹具。
