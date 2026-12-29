# PR-855 规格与包材模板按仓库选物料

分支 `codex/spec-packaging-warehouse-1229`，目标 develop 及开发环境。关联 [PR-849 按客户管理模板](2026-12-29-spec-packaging-by-customer.md)。Van 业务验收。

## 复现和范围

- 一个模板即使名称带有客户名，归属仍可能是「本公司」。此时客户包材不在搜索范围。现有模板可以复制给客户，原归属保持不变。
- 在商品创建器选客户后新建模板，在包材行查找仓库。原界面没有仓库选择器，原物料选择只查有效档案。
- DEV-PR855-OPTIONS。仓库明细只向同时有 BOM 和库存查看权限的内部员工开放。按模板客户筛选原料仓和包材仓，核对仓库绑定、物料编号、物料归属和批次货主。返回仓库信息和物料编号，不返回批次、数量或成本。
- DEV-PR855-PICKER。按行选仓和物料，仅保留物料及配方，选仓不产生写入或预留。清除筛选可配置尚未入库的物料，换仓查找不自动清除已配包材。保存、发布和操作日志沿用模板原流程。

## 测试证据

- RED。浏览器报「物料行缺少仓库选择器」。Vue 测试复现缺少逐行筛选、空仓提示与权限提示。仓库接口返回 405，单独的鉴权测试复现缺少库存权限仍进入处理函数。
- GREEN。隔离 PostgreSQL 和 HTTP 测试使用两家客户及工厂的同名包材。核对本客户专仓、公共仓、同仓多批次合并、零库存、入库前档案、无效物料、空仓、冻结库存、错货主和错批次。校验未登录、缺少任一权限、渠道客户、员工和管理员，以及空、重复、非法归属参数。
- 本地 Chrome 加载 Vue 页面，使用模拟接口。选中客户并保留原建品草稿，为 12 g 挂耳从工厂仓选滤袋、客户仓选外袋。核对空仓没有物料，清除筛选后可见待入库外袋。核对提交的两项包材编号 45 和 46，未写入仓库筛选。切换客户后同名外袋编号为 47，原客户外袋不出现。返回建品草稿并刷新，原选择没有被覆盖。检查 1540、1280、1024 和 390 像素宽度。
- 在 Node 20.20.2 复现工具栏测试组件地址未编码的语法错误。同步 #410 后复查相同用例和相关 172 项测试，均通过。Node 22 和 Node 20.20.2 分别通过 2369 项前端测试和 Vite 构建。Go 默认全量 102 个测试包通过。

## 复查方法

在仓库根目录运行 `scripts/verify_kferp.sh changed`、`scripts/verify_kferp.sh backend` 和 `scripts/verify_kferp.sh frontend`。将 `ORDERAPP_TEST_DATABASE_URL` 指向隔离 PostgreSQL，在 orderapp-remote 下运行以下命令。

```sh
go test -count=1 -run 'TestBOMMaterialWarehouse|TestSpecTemplateOwner' ./internal/interfaces/http/bom ./internal/infrastructure/postgres/bom ./internal/interfaces/http/support
cd frontend-vue-shell
node --test --test-concurrency=1 src/lib/bom*.test.js src/lib/product-creator*.test.js src/lib/searchable-select.test.js src/lib/spec-template-navigation.test.js
```

[按仓库选包材](../OP_MANUAL_BOM_ORDER_PRICING.md#按仓库选包材)和[为客户选择挂耳包装](../OP_MANUAL_PRODUCT_CREATOR.md#为客户选择挂耳包装)介绍配置方法。[生产手册](../OP_MANUAL_PRODUCTION.md)说明计划阶段的领料校验。
