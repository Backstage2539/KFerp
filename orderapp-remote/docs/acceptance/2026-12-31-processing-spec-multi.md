# PR-879 代加工费用规则多选商品规格

## 操作与验收

- 从「生产管理 → 代加工费用模板」编辑锁价模板。用商品、客户或规格搜索，连续勾选多个规格，切换搜索词后核对勾选状态。取消一次编辑，确认没有修改已发布规则。
- 将两个同价规格放入同一条规则。保存后展开列表，核对一条规则和全部规格。再编辑时，移除其中一个，另一个仍保留。移除全部后必须明确选择通用价或新规格才能发布。
- 已失效的规格显示原始名称和编号，未移除前不能发布。组合价所选的每个规格需要匹配单独装盒或通用装盒价。切换到厂供净用量时只保存一条物料规则。
- [生产手册](../OP_MANUAL_PRODUCTION.md#搜索适用商品规格)和[手册索引](../OPERATION_MANUALS.md)同步更新。使用 Vue 的 productionManual 入口解析核对。Van 负责业务验收。

## 验证记录

原界面 15 项通过，追加 5 项多选测试均失败。原接口丢失分组，也接受同组不同阶梯。改造后另发现列表展开时点击标签移除会先收起列表，按钮移位导致点击失败。补充按下时列表不收起的回归用例。鼠标勾选后同步高亮，已有指定规格时清空搜索或重新展开列表再按回车，不会误选通用价。

- DEV-PR879-VIEW 在 processing-template-dom.test.js 验证鼠标与键盘连续选择、跨商品与同商品多规格、搜索与已选项分离、通用价、移除、取消、已下架规格、两条规则分别覆盖组合价、发布与再编辑。历史同名单价相同的独立规则不会合并。Chrome 以模拟接口提供 589 个规格，检查 1280 像素鼠标和 390、320 像素触摸，展开列表与收起后分别移除，验证提交内容及无横向溢出。
- DEV-PR879-SCOPE 复用原有发布接口和操作日志。报价参数 JSON 中的 spec_group 只在同一模板版本内标识同组规则。每个商品与 BOM 规格仍有独立的计费规则 ID，无数据库结构变更。TestDynamicProcessingTemplateAPI 验证有效分组与通用价共存，重复项、不同工序或阶梯、错误分组被拒绝。隔离 PostgreSQL 16 的 TestDynamicProcessingPublishedSpecsAndSingleProduct 核对发布后组号和规格，错误配对整次回滚，原版本保持不变。
- TestDynamicProcessingSpecGroupPricesEachSpecSeparately 验证 60 袋按 2 元、100 袋按 1 元、未指定规格的 10 袋按通用价 3 元，合计 250 元。分批生产第二个规格的 20 袋仍按 1 元计费。
- 初次本地接口复测因磁盘空间不足中断。处理可再生编译缓存后串行重跑。隔离库定向运行 TestDynamicProcessing、TestDynamicRoastedBags、TestOutsourceTemplateEditorAPI、TestDev338CustomerSelectorClearDropdownSpacing 和模板权限测试，共 19 项通过，无跳过。测试未使用业务数据库或修改客户报价。

## 本地复核

- 根目录运行 scripts/verify_kferp.sh 的 changed、backend 与 frontend。全量 Go 编译曾受磁盘空间限制而中断，清理临时编译产物后以单并发重跑，最终 104 个 Go 测试包通过。全量未连接业务数据库，数据库结果以上述独立测试为准。
- 运行 node --test 检查模板编辑、定价、通用选择框、设置入口及操作手册，75 项通过。全量前端 2,504 项通过，Vite 构建成功。
- 复测时可在 orderapp-remote 为 ORDERAPP_TEST_DATABASE_URL 指定隔离测试库，运行以下命令。

```sh
go test -p 1 -count=1 -v -run '^(TestDynamicProcessing.*|TestDynamicRoastedBags.*|TestOutsourceTemplateEditorAPI|TestDev338CustomerSelectorClearDropdownSpacing.*|TestProcessingBillingPermissionsSeparateTemplatePreviewAndConfirm)$' ./internal/application/sales ./internal/interfaces/http/sales ./internal/infrastructure/postgres/sales ./internal/interfaces/http/support
cd frontend-vue-shell
node --test src/lib/{processing-template-dom,searchable-select,bom-template-warehouse,bom-owner-picker,operation-manuals,settings-entry-consolidation,work-order-type-settings,processing-tier-ui,processing-billing,finance-ui}.test.js
```
