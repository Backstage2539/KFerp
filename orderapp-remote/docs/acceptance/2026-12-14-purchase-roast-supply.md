# PR-793 购豆挂耳补排烘焙

| 开发验收场景 | 验证结果 |
| --- | --- |
| 普通销售需 35.412 kg，挂耳需 0.908 kg 熟豆 | 熟豆现货 0、0.300、0.908 kg 时，烘焙目标分别为 36.320、36.020、35.412 kg |
| 多个磨粉任务、已选批次、在制覆盖 | 仅分配可用数量，每一部分库存只使用一次，按剩余数量烘焙。熟豆缺配方时提示补齐已发布配方 |
| 原草稿预览 | 测试员工在 Chrome 核对烘焙产出、分给磨粉的 0.908 kg、对应订单及生豆投料。预览后数据库仍为 35.412 kg |
| 确认与重复请求 | 同一计划号下更新。两个已确认调拨的来源行和单号保留，失效的预览被拒绝，成功确认重试只写一次操作日志 |
| 领料开工 | 隔离 PostgreSQL 中实际下达烘焙、研磨等工单，烘焙完工后，研磨使用已入库熟豆领料开工。批量调拨预览排除前道覆盖量 |

Chrome 使用测试订单与员工账号。针对性回归位于 customerportal 的 TestPurchaseRoastDraftReview、production 的 TestPurchaseRoastNetDemand 和 TestTwoGrindingRunsShareOnlyUnusedFactoryBeans。[操作手册](../OP_MANUAL_PRODUCTION.md)

开发服务器隔离库通过包含实际入库和领料的 PostgreSQL 测试。全量 Vue 用例 2,151 项通过。
