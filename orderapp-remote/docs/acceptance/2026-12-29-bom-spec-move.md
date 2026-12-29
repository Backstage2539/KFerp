# PR-853 商品 BOM 规格上移与下移

分支 `codex/bom-spec-move`，目标为开发环境 ERP，Van 负责业务验收。

## DEV-PR853-MOVE 逐项操作

- 在生产配置 → 生产 BOM，手工新建商品规格或打开已有商品草稿。在每项旁点“上移”或“下移”，每次移动一位。首项禁用上移，末项禁用下移，只有一个规格时两个方向都禁用。已发布版本只可查看。
- 点击未选中的规格旁的移动按钮，当前编辑内容不变。上下移动后可点对应规格标签右上角的 ×，被移除的是该标签对应的规格。删除默认项时仍以剩余的第一项为默认。
- Chrome 使用本地 Vue 组件及模拟接口。检查 320、390、768、1024、1101、1440 像素的新增与编辑页，另测编辑页 601、901 像素。核对长名称换行、各行操作对齐、标签选择、移动、删除和保存。320 像素时移动按钮另起一行，规格区无水平溢出。

## DEV-PR853-ORDER 保存和回读

- 保留原序号间隔，按显示位置重新分配序号。旧数据有相同序号时，移动后按显示次序递增。没有移动时不改写原序号。
- 在本地从单袋装、10 袋礼盒、20 袋家庭分享装开始。选中礼盒，将单袋装下移，家庭装上移。保存前无写入，点击“保存 BOM 草稿”时一次 `PUT /api/production-boms/11/draft-workspace`。礼盒、家庭装、单袋装依次对应 10、20、30，单袋装仍是默认，礼盒保持选中。沿用草稿保存的操作日志及单独发布流程。
- 隔离 PostgreSQL 16 的回归测试只交换两个排序值，保持请求数组次序不变，独立读取结果。条装排在默认盒装前面，稳定规格 ID、规格键、条码、主料及每份 1 条和 10 条的用量均与原规格对应。未修改业务数据库。

## 验证记录

1. 初次运行新测试共 4 项失败，覆盖新建、编辑、相邻交换、重复序号。增加模拟接口返回新版本行 ID 的情形后，又复现两项保存后选中项回到默认的问题。按稳定规格键恢复选择后，`node --test src/lib/bom-spec-tabs.test.js src/lib/bom.test.js src/lib/bom-owner-picker.test.js` 66 项通过。
2. 在 orderapp-remote 下运行 `go test -count=1 ./internal/interfaces/http/bom -run 'TestProductionBomDraftWorkspace|TestCreateProductionBomAPIRejectsSingleProductAndForwardsManualSpecificationDraft|TestProductionBomReplacementDraftAPI'`，5 项通过。
3. 将 ORDERAPP_TEST_DATABASE_URL 指向独立临时 PostgreSQL，运行 `go test -count=1 ./internal/infrastructure/postgres/bom -run '^TestProductBOMDraftReordersSpecificationsPostgres$'`，通过。
4. [生产手册的商品 BOM 统一规格组](../OP_MANUAL_PRODUCTION.md#商品-bom-统一规格组pr-622取代-pr-608pr-619-迁移期口径)在 Vue 的 productionManual 入口可查。规格组同时展示移动和保存说明。
5. 用 Node 20.20.2 执行 `node --test src/lib/bom*.test.js src/lib/operation-manuals.test.js src/lib/product-bom-spec-authority.test.js`。原新建与复制测试的模拟环境缺少当前规格，补齐并增加“再次保存无错误”断言后，92 项通过。Vite 构建及 `scripts/verify_kferp.sh changed` 通过。
6. Node 20.20.2 运行前端全量测试，2372 项通过，无跳过。并行运行后端测试时两项账单图片生成被终止，单独复跑两项通过，随后以 `GOFLAGS=-p=1 scripts/verify_kferp.sh backend` 串行跑完全量，102 个测试包通过。
7. 同步 develop 的规格标签删除和规格与包材模板选仓改动（49366c8ab）后，Node 20 的 BOM 和手册定向 103 项、接口 5 项、Go 102 个测试包、Vue 全量 2383 项及 Vite 构建通过。再次在 Chrome 核对新增、移动、删除及保存，规格区各测试宽度均无溢出。
