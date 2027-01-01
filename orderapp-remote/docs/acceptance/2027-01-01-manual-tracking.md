# PR-880 代发订单手工回填快递单号及称重成品出库

## 操作核对

1. 用有订单写权限的员工账号打开订单列表，点击已接单、待发货的快递代发订单的订单号进入详情。在「快递信息」中核对收件信息，输入一个或多个真实运单号。整单可编辑与仅可改价的订单都有独立入口。
2. 只有确认实际发货时才点「回填」。提交期间不能重复点。核对列表和详情的单号、已发货状态、操作日志、成品仓批次和库存流水。
3. 库存不足时应保留输入。订单状态、单号和库存均不改变，核对实际入库和其他预留后再处理。已发货代发订单仍使用原更正入口。详见[订单与销售手册](../OP_MANUAL_ORDER_SALES.md)。

## 复现和验证

- DEV-PR880-VIEW 原先代发单可编辑时，详情没有回填控件，代发编辑器也没有快递单号。新增两项 Vue DOM 测试原先均失败。修复后核对整单可编辑、仅可改价、确认状态、暂停、只读、留厂、非快递、部分发货、去重、多次点击和失败后保留输入。Chrome 本地模拟接口核对输入、提交与刷新后的展示。
- DEV-PR880-STOCK 隔离 PostgreSQL 16 还原无库存代发的 3 kg 常规商品，批次为 3,000 g、零件数。原先回填报 HTTP 400（finished stock batch insufficient），归档原版本的按克分配另报 bom_variant_not_current。修复后按冻结库存单位换算，按订单行分配，按批次合并扣减。复核当前版、归档版、两行跨两批次、重复提交和流水。错仓、错货主、错版本、冻结、其他订单及生产预留、超额分配、缺少分配的历史流水或扣减都被拒绝。
- 原有五项回填测试和一项按件库存测试在改动前的 develop 也无法完成。补齐独立测试库的表、货主、收件资料和状态字典，按现行批次码核对余额和流水。按件订单与批次均用同一版本，错版本另验拒绝。
- 使用本地隔离库设置 ORDERAPP_TEST_DATABASE_URL 后运行 Go 定向测试。命令在 orderapp-remote 目录执行。测试客户与运单均为模拟数据。生产订单只读排查，未试填、发货或调整库存。

```sh
go test -count=1 -v -run 'TestOnDemandBulk|TestOrdersShippingTrackingAPI|TestOrderAPICutoverBOMSpecStockAllocatesAndDeductsOneToOneUnits|TestShippingReturnSelectionShipsFrozenVariantHTTP' ./internal/infrastructure/postgres/sales ./internal/interfaces/http/sales ./internal/infrastructure/postgres/customerfulfillment
cd frontend-vue-shell
node --test --test-name-pattern='PR880|无库存代发生产完成|已发货|单独改订单日期|留厂编辑' src/lib/fulfillment-full-edit-dom.test.js src/lib/order-list-inline-runtime.test.js
```

定向 Go 测试及子测试 19 项、定向 Vue 测试 9 项通过。常规 Go 测试 104 个包、前端全部 2,506 项测试、Vite 构建通过。常规 Go 测试未设置数据库连接，需数据库的相关用例以上述隔离库定向结果为准。待 Van 业务验收。
