# PR-885 代加工单下展开库存代发订单与费用

Van 负责业务验收。入口为「客户履约运营台 → 费用 → 未出账」。见[客户履约手册](../OP_MANUAL_CUSTOMER_FULFILLMENT.md#在代加工单下查看库存代发订单)。Vue 手册入口 customerFulfillmentManual 直接加载这份文档。

## DEV-PR885-GROUP 整组分页与费用核对

在隔离 PostgreSQL 通过 HTTP 接口读取同一加工主单的两笔代发，每页限制一组。改动前第一页只有两项费用，另两项在第二页。仅筛运费也会拆页。改动后核对如下。

| 条件 | 结果 |
| --- | --- |
| 跨月，只看两张 SO 所在月份 | 同组返回两笔订单四项费用，合计 24.50 元 |
| 仅运费 | 同组两笔，分别 12.50 元和 8.00 元，合计 20.50 元 |
| 加入未关联订单 | 第二页单列第三张 SO，三张订单五项费用合计 27.50 元 |
| 同一订单两张加工单，分包 12 袋和 8 袋 | 第二张加工单仅有只读引用，保留订单号和实发数量，没有费用源或勾选。运费只计一次 |
| 同一 PJ 同时有待核价和已核价工单 | 各状态仍分行，代发仅随已核价组显示 |
| 没有财务权限、预占未出库、来源客户或规格不符 | 不增加关联，不改变原单收费 |

实际来源只在有权限的内部未出账查询中批量读取。未改订单、库存、计价、结算写入或正式单据，没有新增业务写操作。

在 orderapp-remote 目录，给 ORDERAPP_TEST_DATABASE_URL 指定隔离测试库后执行。19 项含子测试通过，无跳过。

```sh
go test -p 1 ./internal/infrastructure/postgres/customerfulfillment ./internal/interfaces/http/customerfulfillment -run 'TestStockProcessing|TestUnbilledDripRowsRequireFinancialAccessAndBoundCustomer|TestBillingGroupedOrderHTTPPaging|TestProcessingAccessAndSelectionHTTP|TestFreightBillingDisplaysWaybillAndPreservesHistoricalSnapshot|TestStockDispatchBillMode|TestBillingOrderDateFilterAndDraft|TestProcessingGroupBeforePagination|TestFinanceUnbilledCannotExposeGoods|TestBillingFeeOptions|TestManualFreightAPI|TestProcessingChargeOptionsBeforePagination|TestUnbilledExcludesReversedProcessingFromFulfillment' -v -count=1
```

## DEV-PR885-VIEW 展开与勾选

- 改动前同一加工单与代发单分行，混发引用会被全选。新增组件与分组测试先复现上述问题。现在默认显示关联代发列表，外层不再重复显示这些 SO。每个 SO 展示发出数量、代发服务费、运费和代发小计。
- 示例中一张加工单产出 20 袋，加工费 79 元，代发只列运费 12.50 元。另一张加工单三次发出 8、12、10 袋，服务费合计 6 元，运费合计 30.50 元，代发合计 36.50 元。展开明细查看运单、实发批次及原费用。加工费另行勾选和预览。
- 检查加工单、单笔代发、全部展开与收起，保持整单和逐项勾选。验证两笔订单四个费用源进入预览。混发只读引用、仅列代发的加工单标题不参与出账。只筛运费、未关联订单、无写入权限和客户模式保留原有权限与金额范围。
- 在 frontend-vue-shell 目录运行 `node --test src/lib/{customer-billing,fulfillment-operations-dom,processing-fee-groups}.test.js`，115 项通过。本地 Vite 构建的实际表格组件使用模拟数据在 Chrome 1180、850、390 像素宽度检查，展开明细、收起、恢复勾选、混发、仅运费均通过，无页面横向溢出。

仓库验证使用 `scripts/verify_kferp.sh changed`、`scripts/verify_kferp.sh backend` 和 `scripts/verify_kferp.sh frontend`。常规 Go 测试通过 104 个包，Vue 通过 2,532 项，Vite 构建成功。目标为开发环境 ERP，保留小程序产物。
