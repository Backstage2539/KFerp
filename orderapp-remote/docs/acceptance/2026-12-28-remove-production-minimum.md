# PR-833 取消代加工最低生产量

验收人 Van。目标为开发环境。所有下单、排产、开工、报工和结算测试使用本机隔离数据。

## 改动范围

- DEV-PR833-STATION 移除工位上的工序默认量、分规格及商品设置，移除配置目录接口和规则字段。保存工位仍校验修改版本、保留人员及工序，并记录操作日志。新库不再创建规则和计划门槛列。旧库中的列和旧订单快照原样保留，应用不再读取其中的门槛或生成新规则。
- DEV-PR833-ROAST 网页和小程序按熟豆用量预览分装、制袋和装盒。按件工序只核对启用的工位、适用工序、按数量产能与单位。实物不足一盒时可取消装盒，选择散袋。保留配方、库存、计费、烘焙档及自定义投料原有校验。
- DEV-PR833-PLAN 从客户申请标识和冻结工艺路线识别末道包装工序。确认数量可拆给适用工位，合计须一致。生产计划、工单、少产调整和装满复算均忽略旧门槛，实际可做数量为零时不能确认调整。

## 复现与验证

| 验证 | 修改前 | 修改后 |
| --- | --- | --- |
| 工位配置 | 配置目录返回 200，旧规则使保存返回 400 | 目录返回 404，旧字段不参与绑定或响应，冲突版本仍拒绝，历史值不改写 |
| 模拟 14 kg 生豆、18% 损耗，标称 227 g，每袋耗豆 230 g | 预估 11,480 g、49 袋，分配为零，提交被拦截 | 分配 11,270 g，余 210 g，能提交 49 袋。停用分装产能后不可提交 |
| 挂耳混装 | 余豆 900 g，只能生产 90 袋，被 100 袋规则阻止 | 每袋 10 g，90 袋可装 9 盒，无余料 |
| 旧工单与实产 | 120 袋拆 1 和 119 袋失败。实际只够 98 袋时无法调整 | 允许整件拆分，合计不足、超量、单位不符仍被拦截。98 袋可确认调整，装 9 盒，余 8 袋，核对费用 |
| 多端 | 工位显示配置表，客户侧缺少小批量选项 | Chrome 以本地组件和模拟接口核对工位勾选、预览及提交按钮。1220 px 和 390 px 视口无横向溢出。小程序组件测试检查混装、装盒及提交防重 |

## 复测方法

1. 运行 `scripts/verify_kferp.sh changed`、`scripts/verify_kferp.sh backend`、`scripts/verify_kferp.sh frontend`。
2. 在 orderapp-remote 设置指向本机独立测试库的 `ORDERAPP_TEST_DATABASE_URL`，运行以下测试。

```bash
go test -p 1 -v -count=1 ./internal/{application,infrastructure/postgres,interfaces/http}/{customerportal,production,manufacturing} -run 'Roast|Test(ProcessingCapacityPostgres|WorkstationNoProcessingThresholdsAPI|ProcessingPiece|ProcessingIncrease|ProcessingMaterialActual|QuantitySplit|QuantityCapacityAPIPersistsExactQuantityAndTime|QuantityCostUnknownPersistsThroughJobCardsAndAnalytics)'
```

3. 在 miniapp 运行 `npm test`、`npm run typecheck` 和 `npm run build:mp-weixin:development`。

## 验证结果

默认 Go 测试 102 个包通过。Vue 2,246 项、小程序 834 项通过，Vue 构建、小程序类型检查和开发版构建通过。开发版清单覆盖 36 个页面、144 个文件。检查编译后的 ERP 及小程序脚本，未发现原规则字段或配置表。

启用隔离 PostgreSQL 的扩展测试串行运行，共 69 项，63 项通过。工位、客户工单、旧快照、混装、排产、实际产出调整、计费及本次改动相关的接口用例均通过。初次并行建表出现的两个工艺路线用例错误已在串行复测中消失。

以下 6 个既有生产 HTTP 用例未通过。在改动前的 develop 提交 `6867c4ad1` 上使用另一个空白测试库复测，失败用例和原因相同，未变更这些用例或对应业务逻辑。

- `TestProducePlanSummaryAPIIncludesRoastRowsAndMaterials` 和 `TestProducePlanSummaryAPIReturnsCompatibilityYieldOneForRoastPlans` 的计划摘要缺少预期烘焙行。
- `TestOperationCompletionRefreshesPublishedRoastingBOMAtomically` 和 `TestOperationCompletionPreviewUsesFrozenRoastingBOMWithoutReservations` 的数据库夹具缺少 `e.closed_qty`。
- `TestRoastingPartialCompletionAPIConsumesOnlyCurrentInput` 和 `TestRoastingPartialCompletionAPIFailureRollsBackAndSameRequestCanRetry` 调用旧的部分完工流程时收到「请逐批填写并完成任务」。

## 使用与交付

参阅[生产手册](../OP_MANUAL_PRODUCTION.md)、[客户履约手册](../OP_MANUAL_CUSTOMER_FULFILLMENT.md)和[操作模式](../OP_MANUAL_OPERATION_MODES.md)。旧版小程序依赖原门槛字段展示混装和装盒选项，正式上线时应配套更新客户端。本次仅构建开发版，未上传微信。真实客户的配方、工位、库存及业务验收另行核对。
