# PR-834 客户仓成品盘点

## 复现和修复

- 成品下拉曾读取库存分页明细 `rows`。明细只有商品编号、商品名称快照及单条库存，选择器需要商品目录 `products` 的 `id`、`name` 和 `bom_specs`。在空页、跨仓重复行、当前页无目标商品三种场景搜索都返回 0 项。改用目录后各返回 1 项。
- 前端空对象曾发起写请求，BOM 件数未传或传 null 时接口也返回成功。现在空对象和空件数在页面拦截，接口要求明确填写 BOM 件数，允许 0。切换仓库、商品或规格后清空件数。计重 BOM 不能按件写入。
- 隔离库里历史转入 7 件，盘亏至 5 后盘盈至 9，原版客户名下新增批次余额为 0，归属正确的流水和操作日志为 0 组。修复后旧批次 5、新批次 4、客户汇总 9、两组流水和日志均归客户，工厂余量不变。
- 旧销售出库可能未记录货主。用转入 22 袋、发出 12 和 3 袋的样本复现。只有同一仓库、商品、规格、原版本和批次的入库记录可佐证归属。模拟实盘 6 袋时原批次剩 6。更改入库货主后拒绝盘点。测试不补写历史流水。
- 货主与现有批次、流水或非空汇总不一致时回滚。盘亏按可扣减余额先入先出。覆盖已发货部分、预留中的订单、不同规格、同规格无批次、代加工预留与工单交接，保留批次先于汇总加锁的顺序。

## 验证

- `scripts/verify_kferp.sh changed`、`scripts/verify_kferp.sh backend`、`scripts/verify_kferp.sh frontend`。Go 102 包、Vue 2,251 项及生产模式构建通过。
- 本地设置 `ORDERAPP_TEST_DATABASE_URL` 指向隔离 PostgreSQL，在 orderapp-remote 执行 `go test -count=1 -v ./internal/interfaces/http/stock ./internal/infrastructure/postgres/stock ./internal/application/stock`。195 项通过，其中 HTTP 22 项、仓储 142 项、应用 31 项，覆盖批次、货主、并发与回滚。首次扩展检查中 3 个并发测试未识别到被截断的长查询。分开锁定批次与核对来源后，原测试全部通过。
- Chrome 以模拟接口验证 1170 × 520 和 390 × 844 两种视口。选择商品、将 227g 切换为 454g 袋装，空数量无请求，填写 6 后各提交一次。请求仅带所选商品、稳定规格、单位、仓库、实盘总数和原因等盘点字段。无控件重叠或横向溢出。
- 扩展运行另一组旧版 `POST /api/products/inventory` 测试时，`TestFinishedInventoryAdjustAPIWritesLedgerAndAudit` 缺少商品 BOM 授权配置，`TestFinishedInventoryBOMSpecAdjustmentPersistsCanonicalIdentityAndWholeUnits` 的批次测试表缺少 remaining_g。在修复前的 `6867c4ad1` 上两项同样失败。本次未修改该旧写入接口。盘点使用 `POST /api/stock/adjustments`。
- [库存作业手册](../OP_MANUAL_STOCK.md#客户仓成品盘点)已同步。正式环境仅核对库存、目录和历史流水，未提交调整或变更客户权益。待 Van 业务验收。
