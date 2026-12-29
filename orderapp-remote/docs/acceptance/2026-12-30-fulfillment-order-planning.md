# PR-862 履约提交加工订单，生产计划核料排产

## 业务验收

| 场景 | 可验证的结果 |
| --- | --- |
| 履约下单 | 网页客户或有权限的员工从「我的商品」选择规格，填写总量，试算后点「确认下单」。零库存、部分齐料、全部齐料都保留完整目标。在「加工订单」看到 PJ 订单号，下单不生成生产批次、生产需求、生产工单或预留。 |
| 生产核料 | 从「生产计划 → 选需求 → 待安排客户订单」查 PJ，待计划和全部可查。上次缺口只供参考，点「核对物料」读取最新可用量，缺料时可补料后重核。 |
| 安排生产 | 动态配方支持分批，固定配方、烘焙多规格整批安排。确认安排时复查库存，只有确认量可占用。已下达批次在计划记录中跟进，提示待计划时按该批 PJ 勾选需求并提交计划。 |
| 原有订单 | 旧待补料母单沿用原预订及计价规则，核料不持久释放原预留。分批生产按实际合格入库重算未安排量。200 盒完工入库 198 盒只补做 2 盒，结束余量后不再展示。 |
| 权限与审计 | 生产操作权限由服务器校验。履约端不能直接安排。生产核料不返回报价或客户备注。提交加工订单、安排生产批次、结束剩余需求在操作日志按对应入口标记。 |

## 验证记录

- 在隔离 PostgreSQL 和真实 HTTP 处理器上先复现。齐料的 10 盒提交后已下达，645 包少 1 g 熟豆即无法提交。
- 改后验证了齐料与缺料订单、下单前库存变化、同一批库存的并发争用、分批上限、过时核料、重复确认、错客户、错仓、质检冻结、整单调整与旧单补做。生产核料仅在确认安排时提交事务。
- 主要用例为 TestFulfillmentPlanningHTTP、TestPrivateProcessingCustomerUpstream、TestFulfillmentRoastOnlyHoldsWhenArranged、TestFulfillmentReplacesPendingRoast、TestFulfillmentConcurrentOrdersCompeteOnlyInProduction、TestPublishedTypeCreatesCustomerRecipeOnlyOnSuccessfulSubmission、TestPendingProcessingRequestsAreReadOnlyInPlanning 和 TestProcessingOrderAuditSeparatesPlacementAndScheduling。
- 本地运行 scripts/verify_kferp.sh 的 changed、backend、frontend-tests 和 frontend-build。常规 Go 测试 102 个包通过，Vue 测试 2,420 项通过，构建仍有大于 500 kB 的分包提示。另用隔离库串行验证业务接口。Chrome 桌面和 390 像素宽度均使用模拟接口，覆盖可做 0 盒时提交 200 盒、重核可做 80 盒后安排 42 盒、显示余量 158 盒。
- 额外测试 TestRoastingPartialCompletionAPIConsumesOnlyCurrentInput 与 TestRoastingPartialCompletionAPIFailureRollsBackAndSameRequestCanRetry 在基线 e7795dc43 和本分支均收到「请逐批填写并完成任务」。本次保留原报工规则。
- 网页操作说明已同步客户履约、客户门户和生产手册。小程序下单策略沿用原规则。未迁移历史数据，未用真实业务单执行写入。产品验收由 Van 完成。
