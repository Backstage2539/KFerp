# PR-835 客户物料的默认分组

对应 DEV-PR835-SOURCE、DEV-PR835-ASSIGN。Van 验收。

## 复现

在 Chrome 中用模拟客户重现。物料档案启用了「咖啡生豆」，客户只有商品目录「烘焙豆」。选择客户后列表展示烘焙豆，点击「维护客户分组」发出到商品档案的跳转，物料页没有分组选择。隔离 PostgreSQL 的批量建档接口给有效物料模板返回 400，提示「第 1 行：请选择当前客户的分组」。新增的 Vue、接口和日志测试先失败，修复后通过。

## 结果

- 未设置来源时，已归入客户专属节点且该分组不在启用物料模板中的物料沿用客户目录。其余客户默认读取物料档案的启用模板。商品目录有内容本身不触发切换。员工可保存当前自动选择，也可在两种来源之间切换。GET 不写设置。
- Chrome 模拟接口验证了工厂选择客户和锁定客户工作台、默认选择保存、刷新、改选、取消、403 保持原值、客户切换以及桌面和手机宽度。新建、同货主复制及移动按来源提交正确的模板和分类或客户节点。手册入口为「库存物料手册」，源文件为 docs/OP_MANUAL_INVENTORY_MATERIALS.md。
- 隔离数据库验证 GET、PUT /api/materials/customer-classifications、批量建档及移动。覆盖真实货主、无节点的默认模板、专属节点、根分组、失效及保留模板、跨客户、权限、旧页面来源冲突、重复提交及整批回滚。保存设置写入操作日志，审计失败时回滚。未迁移原归类，未修改客户商品、BOM 或库存。
- 前端 customer-catalog、material-batch、materials-ui、feature-group-selection-ui 42 项通过。scripts/verify_kferp.sh changed、backend、frontend 通过，Go 102 个有测试的包，Vue 2,255 项通过并完成构建。
- 指向本机隔离 PostgreSQL 的 9 个定向用例通过，包含 TestMaterialClassificationReadNodesOnlyAndBoundScope、TestCustomerDefaultMaterialGroupBatchAndMove、TestMaterialAssignmentPermissionAndOwner。额外执行带数据库的物料 HTTP 全包时，TestMaterialsAPISemiFinishedCanManufacture、TestMaterialsAPIAutoZeroesSemiFinishedPriceAndAuditsTogglePostgres 两项半成品历史用例失败，在 46dc10baa 基线同样复现。

## 发布范围

仅更新生产 ERP。新增 customer_material_classification_settings 表，按客户单独记录所选来源。生产验证只读，不代客户保存设置或创建物料。保留小程序产物。回退旧版应用时可保留该独立表。
