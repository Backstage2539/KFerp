# PR-884 库存代发追溯代加工订单

Van 负责业务验收。入口为「客户履约运营台 → 费用 → 未出账」。见[客户履约手册](../OP_MANUAL_CUSTOMER_FULFILLMENT.md#在代加工单下查看库存代发订单)。当前交互见 [PR-885](2027-01-01-processing-dispatch-groups.md)。

## DEV-PR884-TRACE 实际出库来源

- 接口测试初次读取一笔 12.50 元实际运费，未返回实发来源。增加只读查询后，隔离 PostgreSQL 中同单的运费和服务费均能追溯 20 袋成品的加工主单、生产子单、批次与规格。加工日期早于筛选起日，按运费筛选时仍可追溯。两项费用合计 14.50 元，选择范围和归属保持不变。
- 覆盖工序完工、库存作业完工入库和同货主成品转仓。第二轮测试发现库存作业用入库明细编号，按明细与制造用途补齐，验证错明细不会命中。分包的 12 袋和 8 袋分别关联两张加工单，整单扣库汇总不重复计数。
- 只预订未出库、货主或规格版本不符、撤销入库、其他客户的主单或子单、无库存代发、缺少财务查看权限均不显示错误关联。混发时保留可确认来源和未追溯部分。接口仅面向内部未出账分组视图，客户门户不附带内部来源。无新增写操作、计费或账单快照变更。
- 只读核对现场指定订单的扣库、成品入库、工单与加工申请。主单和生产子单各一张，实发 20 袋。未操作真实发货、改费或出账。

在 orderapp-remote 目录下给 ORDERAPP_TEST_DATABASE_URL 指定隔离测试库后运行以下命令。14 项含子测试通过，无跳过。

```sh
go test -p 1 ./internal/infrastructure/postgres/customerfulfillment ./internal/interfaces/http/customerfulfillment -run 'TestStockProcessing|TestUnbilledDripRowsRequireFinancialAccessAndBoundCustomer|TestBillingGroupedOrderHTTPPaging|TestProcessingAccessAndSelectionHTTP|TestFreightBillingDisplaysWaybillAndPreservesHistoricalSnapshot|TestStockDispatchBillMode|TestBillingOrderDateFilterAndDraft|TestProcessingGroupBeforePagination|TestFinanceUnbilledCannotExposeGoods|TestBillingFeeOptions|TestManualFreightAPI|TestProcessingChargeOptionsBeforePagination|TestUnbilledExcludesReversedProcessingFromFulfillment' -v -count=1
```

## DEV-PR884-VIEW 对照订单

1. 费用列表里的库存代发 SO 行会列出不同的 PJ 主单号。同一张 SO 即使有多个费用项，展开也只列一份实际出库明细。
2. 点同页 PJ 号查看关联加工行。点「本页代发」的 SO 号回看出库明细。确认勾选仍保持原状，原订单按钮仍可用。跨页仅显示 PJ 号。
3. 展开核对品名、规格、实发数量、生产子单、库存批次及已记录的分包运单。按原流程分别选择加工费和履约费用。预览和已出账不增加来源字段。

新增分组和 DOM 用例先因缺失来源及定位入口失败。实现后在 frontend-vue-shell 目录执行 `node --test src/lib/{customer-billing,fulfillment-operations-dom,processing-fee-groups}.test.js`，112 项通过。用本地 Vite 构建的表格组件和模拟明细在 Chrome 的 1180 和 390 像素宽度核对定位、回看、勾选和收起，无横向溢出。Vue 手册入口 customerFulfillmentManual 直接加载同一份文档。

仓库检查通过 `scripts/verify_kferp.sh changed`、`scripts/verify_kferp.sh backend` 和 `scripts/verify_kferp.sh frontend`。Go 常规测试通过 104 个包，Vue 通过 2,529 项，Vite 构建成功。开发环境仅部署 ERP，保留小程序产物。业务验收待 Van 确认。
