# PR-857 代加工费用模板的适用商品规格搜索

本地分支 `codex/processing-fee-spec-search` 基于 `ddd3c0fe3`。验证范围为隔离 PostgreSQL、HTTP 处理器、Vue 和本地 Chrome。线上只读核对已发布规格和客户归属，未写入模板、价格或客户配置。未合并、未部署。业务验收人 Van。

## 复现与回归

在「生产管理 → 代加工费用模板 → 编辑模板」勾选「按下单量锁价，分批按实结算」。原生下拉框没有搜索输入，规格接口缺少归属客户，商品名称也不一定带客户名。旧版编辑页的 10 项测试通过。改写并增加交互测试后首次运行 7 项失败，含「适用商品规格应支持输入搜索」。隔离库的归属断言和 GET 的 JSON 字段断言也在修改前失败。

- [x] DEV-PR857-OPTIONS 保持默认已发布 BOM 的有效规格范围。只在查询候选时补充规格编码、商品所属客户和该客户绑定的模板 ID。多客户绑定同一模板时不重复规格。无门户、无归属和其他客户的有效商品都保留。保存仍以商品 ID 和 BOM 规格 ID 配对校验。
- [x] DEV-PR857-SEARCH 每条规则独立搜索，通用价在首位，关联客户排在其他商品前面。改名另存不继承关联标记。按商品、规格、客户和编号搜索支持多个关键词和英文大小写。清空关键词、无匹配、取消搜索和中文输入法确认都不会替换已选项。明确选择通用价才取消指定。旧接口缺少归属时仍能按商品和规格搜索。失效规格保留名称及编号并阻止发布。
- [x] 验证组合工序、单独装盒、阶梯、历史厂供单价和规则提交格式。搜索不发起额外请求，不增加业务写操作。模板发布保留已有操作日志。
- [x] 本地 Chrome 模拟 589 个规格加通用价，验证 1440、1280、390、320 像素宽度。按客户搜索命中 5 项，按商品组合关键词唯一命中盒装。验证展开箭头聚焦、方向键高亮滚动、回车、触摸、Esc、最后一项共享商品和通用价。弹窗内列表可见，无横向溢出。浏览器只接受本地 GET，未发布模板。

## 复查方式

在 `orderapp-remote` 设置 `ORDERAPP_TEST_DATABASE_URL` 指向隔离测试库，运行以下定向检查。测试自行创建独立 schema。

```sh
go test -count=1 -v -run '^(TestDynamicProcessing.*|TestOutsourceTemplateEditorAPI|TestDev338CustomerSelectorClearDropdownSpacing.*|TestProcessingBillingPermissionsSeparateTemplatePreviewAndConfirm)$' ./internal/infrastructure/postgres/sales ./internal/application/sales ./internal/interfaces/http/sales ./internal/interfaces/http/support
cd frontend-vue-shell
node --test src/lib/{processing-template-dom,searchable-select,bom-template-warehouse,bom-owner-picker,operation-manuals,settings-entry-consolidation,work-order-type-settings}.test.js
```

Go 定向 17 项和前端定向 54 项通过。操作说明见[生产手册](../OP_MANUAL_PRODUCTION.md#搜索适用商品规格)。Vue 生产手册入口 `productionManual` 直接读取该文件。

仓库根目录运行 `scripts/verify_kferp.sh changed`、`scripts/verify_kferp.sh backend`、`scripts/verify_kferp.sh frontend`，空白与冲突标记检查、Go 默认 102 个测试包、Vue 2406 项和 Vite 构建均通过。另用 Vue 手册解析器检查了搜索小节、通用价和历史规格说明。
