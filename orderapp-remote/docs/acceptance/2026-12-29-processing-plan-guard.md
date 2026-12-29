# PR-858 代加工需求防重复排产与库存预留保护

本地分支 `codex/processing-plan-reservation-guard`，基线 `d1b156ca3`。Van 验收。仅检查线上数据，验证写入全部使用临时 PostgreSQL 16。未部署、未合并、未推送。历史数据处理方案单独确认，本次不提供自动清理或更新生产记录的脚本。

## 复现及定位

- DEV-PR858-DEMAND。按袋计数的代加工需求可有有效 BOM 规格而旧克重为零。旧需求匹配跳过零克重，已下达任务仍在待计划列表中。按申请明细直接查计划及工单，优先显示原工单。已完工、已排、撤回、取消及同规格不同明细分别断言。重试旧规格键曾把另一条刚出现的申请排入计划，返回 200。现在拒绝有歧义的选择，保留唯一有效旧键兼容，按明细精确选择正常。
- DEV-PR858-BIND。在隔离夹具中下达每袋 227 g 的两袋需求，旧页面两次重放原先均返回 200，454 g 预留的计划、计划行、工单从 1/1/1 变成 3/3/1。旧草稿的取消、编辑均返回 200，提交仅报供应变化或缺料。现在按明细锁定并核对有效计划、原工单和预留。模拟旧数据已错位，提交、取消、编辑均返回明确的代加工冲突。三次操作逐一比对 17 张表的完整快照，其他需求、工单、已确认调拨、批次、流水和余额均不变。合法撤回只释放选中明细的计划关联，取消本工单后允许关联替代计划。
- DEV-PR858-STOCK。旧草稿曾允许将冲突预留调拨，刷新可改变其他草稿的来源仓，前道绑定可覆盖已有工单。手选半成品的两条需求原先分到 1000/0 g。修复后冲突行不可选、不可手选调拨、待确认单也无法过账。手选批次按 0/1000 g 分配，正常任务可用。独立来源可生成和确认调拨，已确认单再次提交不重复扣库。
- 通过阻塞申请需求行，确保两次创建均在对方提交前读到同一需求。并发请求仅一笔创建成功，另一笔明确拒绝。含后续历史冲突校验的 HTTP 用例连续运行三次通过。

## 验证范围

在仓库根目录运行 `bash scripts/verify_kferp.sh changed`。不设置测试库连接，`GOFLAGS=-p=2 bash scripts/verify_kferp.sh backend` 通过 102 个测试包。在 `orderapp-remote/frontend-vue-shell` 运行 `node --test src/lib/operation-manuals.test.js` 通过 4 项。生产手册继续由现有 Vue 手册入口读取。

在 `orderapp-remote` 设置 `ORDERAPP_TEST_DATABASE_URL` 指向隔离测试库。第一条命令的 10 项核心回归通过。第二条为扩大检查，63 项中 62 项通过，普通订单并发用例出现一次以下所述的 409。

```sh
go test -p 1 -count=1 ./internal/infrastructure/postgres/production ./internal/interfaces/http/production ./internal/infrastructure/postgres/stock -run '^Test(ProcessingPlanOwnership|ProcessingDemandTracksExactRequestItem|ProcessingDemandKeepsOwnStatusAlongsideLegacyDripSales|ProjectSemiFinishedBatchesSkipsOnlyConflictingHold|PlanPostedCoffeeIsHeldInWIPBeforeAndAfterWorkBinding|ProcessingBOMSpecCannotReplanReleasedRequest|ProcessingDraftCannotTransferAnotherPlansReservedMaterial|CustomerProcessingBOMSpecDemandFreezesOneToOneIdentityIntoPlan|ProcessingPlanTransfersItsOwnReservedCoffeeAcrossTwoBatches|ProcessingPlanTransferAndActualConsumptionRetainOwnerAndSourceBatch)$' -v
go test -p 1 -count=1 ./internal/infrastructure/postgres/production ./internal/interfaces/http/production ./internal/infrastructure/postgres/customerportal ./internal/infrastructure/postgres/stock -run 'Test(ProjectSemiFinishedBatches|NormalizeSelectedSemiFinished|SelectedSemiFinishedTransfer|ProcessingPlanOwnership|ProcessingDemandTracks|ProcessingBOMSpecCannot|ProcessingDraftCannot|CustomerProcessingBOMSpec|.*Processing.*(Transfer|AutoPlan|Upstream|Physical|Reserved|Replan|WorkOrder)|.*(ProductionPlan|ProductionReplan).*(Concurrent|Cancel|Replan|Demand|Processing)|RecursiveProcessing|DynamicProcessing|MergeDripPlanRows|ProcessingDemandKeeps|PlanPostedCoffee|PlanTransferConcurrent|ProductionReplanPreview|SubmittedUnstartedTyped|PrivateProcessingCustomerUpstream|MiniProcessingCustomerUpstream|CustomerProcessingPlanAndWorkOrder|PlanMaterialTransfer|ProductionPlanMaterialTransfer|ProcessingTransfer|CustomerProcessingIncrease|.*Processing.*Drip)' -v
```

## 基线对照和限制

在未修改的同一提交上也观察到以下问题。未调整这些用例的期望、夹具或对应业务逻辑。

- `TestProductionPlanSubmitAndDraftCancelAreSerialized` 使用普通订单，在提交与取消竞争时偶发返回 409「供应已变化」。单项运行 8 次，基线 3 次失败，本分支复跑 8 次通过，不能据此认定该问题已消除。
- 另行检查 `TestProductionPlanUsesBomSpecIdentityWithoutSalesUnitConversion` 时，测试库缺少 `product_bom_spec_authorities`，出现 SQLSTATE 42P01。
- 另行检查 `TestProducePlanSummaryAPIDripBagBoxCreatesDripDemandAndUpstreamShortage` 时，旧销售挂耳盒用例未返回预期的 `upstream_product_id` 值 2。

数据库及 API 测试验证防重和冲突保护，未对线上历史草稿执行撤回、重排或过账，未验证实际批次是否为同一批实物。无新增用户写操作，沿用原有业务操作日志。
