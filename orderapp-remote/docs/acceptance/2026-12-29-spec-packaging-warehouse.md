# PR-855 规格与包材模板按仓库直接选择对象

分支 `codex/spec-packaging-warehouse-1229`，目标 develop 及开发环境。关联 [PR-849 按客户管理模板](2026-12-29-spec-packaging-by-customer.md)。Van 业务验收。

## 复现和范围

- 原界面只查档案。即使模板名称里写了客户名，只要归属仍是「本公司」，就搜不到客户专用包材。原模板可复制给客户，历史归属保持不变。
- DEV-PR855-OPTIONS。仓库查询只向同时有 BOM 和库存查看权限的内部员工开放。核对模板客户、仓库绑定、物料及批次货主、商品和稳定规格编号。接口返回仓库和候选对象，不返回成本、库存数量或批次明细。
- DEV-PR855-PICKER。每行先选仓，再选仓内对象。取消物料和商品类型下拉。清除仓库筛选仍能从档案配置未入库的对象。换仓查找不替换原绑定。保存、发布及操作日志沿用原流程，仓库筛选不写入配方、不产生库存预留。

## 测试证据

- RED。起初物料行没有仓库选择器，仓库接口返回 405。鉴权测试复现缺少库存权限仍可到达处理函数。补充需求后，浏览器复现仍需手动选类型，仓库查询没有成品规格。
- 仓库范围。隔离 PostgreSQL 和 HTTP 测试覆盖客户甲、客户乙和工厂。核对同名包材、客户专仓、公共仓、同仓多批次合并、零库存、未入库、无效物料、空仓、冻结库存、错货主及错批次。校验未登录、缺任一权限、渠道客户、员工、管理员，以及空、重复、非法归属参数。
- 成品仓。核对转仓后的最新位置、实际库存货主、客户持有的工厂商品、历史汇总和默认已发布 BOM。无明确规格时不按克重推算。隔离库调用创建、保存草稿、整组发布、查询详情接口，读回物料 1、商品 101 的规格 501 和商品 103 的规格 503，与提交完全一致。
- 本地 Chrome 使用模拟接口从商品创建记录带入客户并新建模板。核对组件行没有类型选择，先后从工厂包材仓、客户包材仓和客户成品仓选滤袋 45、外袋 46、商品 46 的水洗 10 g 规格 702。核对同为 10 g 的日晒规格 701 未被带入。同名外袋换客户后只显示另一编号。清除空仓筛选可选未入库档案，发布请求无仓库字段。返回建品草稿刷新后保留原选择。检查 1540、1280、1024、390 像素四种宽度。
- 最终前端 Node 20.20.2 共 2374 项及构建通过，Go 默认全量 102 个测试包通过。测试未修改真实业务记录。
- 兼容性。同步 #410 前在 Node 20.20.2 复现工具栏测试组件地址未编码的语法错误。同步后复查通过。

## 复查方法

在仓库根目录运行 `scripts/verify_kferp.sh changed`、`scripts/verify_kferp.sh backend` 和 `scripts/verify_kferp.sh frontend`。将 `ORDERAPP_TEST_DATABASE_URL` 指向隔离 PostgreSQL，在 orderapp-remote 下运行以下命令。

```sh
go test -count=1 -run 'TestBOMMaterialWarehouse|TestSpecTemplateOwner|TestCopySpecTemplate|TestPublishProductionBomSpecTemplateVersionValidates|TestRejectedProductionBomSpecTemplateVersion' ./internal/application/bom ./internal/interfaces/http/bom ./internal/infrastructure/postgres/bom ./internal/interfaces/http/support
cd frontend-vue-shell
node --test --test-concurrency=1 src/lib/bom*.test.js src/lib/product-creator*.test.js src/lib/searchable-select.test.js src/lib/spec-template-navigation.test.js
```

[按仓库选择包材或商品规格](../OP_MANUAL_BOM_ORDER_PRICING.md#按仓库选择包材或商品规格)和[为客户选择挂耳包装](../OP_MANUAL_PRODUCT_CREATOR.md#为客户选择挂耳包装)介绍配置方法。[生产手册](../OP_MANUAL_PRODUCTION.md)说明计划阶段的领料校验。
