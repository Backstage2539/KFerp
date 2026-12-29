# PR-860 生产计划可查待补料客户工单

动态工单可以先创建母单，补料后再核料安排。原生产计划只读取产生的生产需求，未安排母单即使按 PJ 编号搜索也找不到。

## 验证

- 在隔离 PostgreSQL 下执行 `go test -count=1 ./internal/interfaces/http/production -run '^TestPendingProcessingRequestsAreReadOnlyInPlanning$'`。接口改动前，200 盒测试母单返回空列表。改动后，普通需求为零时仍可查询母单及缺口。客户、创建日期、状态、子批次、部分安排、关闭、无有效余量和拒绝伪造提交均有覆盖。只展示已有核料快照，不查询价格或将其加入生产需求。
- 在 Vue 目录运行 `node --test src/lib/production-demand-groups.test.js src/lib/production-plan-live-readonly-runtime.test.js`。接入前缺少待补料数据，接入后验证按单号、客户及商品筛选，待补料单不能勾选或计入计划。测试只读角色与有工单权限角色。
- 使用隔离数据核对生产流程内嵌入口与独立生产计划入口，桌面及手机宽度核对缺口说明、跳转权限和来源筛选。真实工单仅用查询接口核对，不在生产重算或安排。
- 使用入口见 [生产流程](../OP_MANUAL_PRODUCTION.md) 与 [客户履约](../OP_MANUAL_CUSTOMER_FULFILLMENT.md)。
