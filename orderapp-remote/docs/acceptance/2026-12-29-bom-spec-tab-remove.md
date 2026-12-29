# PR-851 BOM 配置按标签删除规格

分支 `codex/bom-spec-tab-remove`，目标为开发环境 ERP，Van 负责业务验收。

## 操作验证

- DEV-PR851-TABS。在生产配置 → 生产 BOM 打开商品草稿，选中 500g，修改名称，再点 100g 默认规格右上角的 ×。100g 立即消失，227g 成为默认，500g 仍选中并保留编辑。删除当前项后选中相邻项，临时新增的多个规格可以分别移除。只剩一个规格时 × 禁用，已发布版本没有 ×。
- DEV-PR851-FORM。规格组保留添加规格、规格编码、名称、库存单位、物流重量和默认规格。顶部不再显示删除按钮，表单不再显示“新条码”和“排序”。移除末尾规格并在同一次编辑中新增时，保留载入时的规格键供去重，新增项排在剩余规格之后。
- 删除时没有弹窗和写请求。保存时只发一次 `PUT /api/production-boms/11/draft-workspace`，仅提交保留项，检查规格身份、条码、顺序、默认值及配方物料。沿用保存时的操作日志及发布保护，未改业务接口和数据库结构。

## 测试记录

1. 修改前，Vue 测试有 6 项失败。旧版只支持删除当前选中的规格，标签没有 ×，仍有新条码和排序字段。
2. 修改后，在 `orderapp-remote/frontend-vue-shell` 运行 `node --test src/lib/bom*.test.js src/lib/product-bom-spec-authority.test.js src/lib/operation-manuals.test.js`，87 项通过。
3. 在 `orderapp-remote` 运行 `go test -count=1 ./internal/interfaces/http/bom -run 'TestProductionBomDraftWorkspaceAPI|TestPR706BOMDraftAPI'`，草稿接口保留剩余规格的身份、条码、顺序和默认值，物流重量验证通过。
4. 将 `ORDERAPP_TEST_DATABASE_URL` 指向独立的本机 PostgreSQL 后，运行 `go test -count=1 ./internal/infrastructure/postgres/bom -run 'TestProductionBomSpecChangesWriteFieldAuditsInSameTransactionPostgres|TestPublishProductBOMVersionGuardsOnlyRemovedSpecsPostgres|TestProductionBomDraftWorkspaceReplaces'`。原发布保护测试的临时表缺少当前规格模式等字段，补全测试表和示例数据后原断言通过。3 项通过，包括移出草稿的审计记录和发布时对已移除规格的引用检查。
5. 在本地 Chrome 用模拟接口加载实际 Vue 组件，检查 1440、1024、930、768、390 像素宽度。调整中等宽度的编码显示和手机上的添加按钮，复查 × 位置、规格组布局、删除和保存请求，未写入真实 BOM。
6. 仓库根目录的 `scripts/verify_kferp.sh changed`、`scripts/verify_kferp.sh backend` 和 `scripts/verify_kferp.sh frontend` 通过。Go 默认测试共 102 个测试包，Vue 共 2367 项及 Vite 构建。同步 #410 的测试兼容修复后，使用服务器同版 Node 20.20.2 再跑 87 项 BOM 相关测试，全部通过。

在 Vue 工作台的“生产手册”中查看[商品 BOM 统一规格组](../OP_MANUAL_PRODUCTION.md#商品-bom-统一规格组pr-622取代-pr-608pr-619-迁移期口径)。
