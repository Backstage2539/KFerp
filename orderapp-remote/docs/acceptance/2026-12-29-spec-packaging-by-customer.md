# PR-849 按客户管理规格与包材模板

分支 `codex/bom-spec-customer-1229`，目标 `develop` 和开发环境 ERP。Van 负责业务验收。继续使用模板原有的客户编号和发布版本，不迁移或重新分配历史数据。

## 覆盖范围

- DEV-PR849-SCOPE。在工厂总览搜索归属并按客户新建、复制、核对待替换包材。在客户视图锁定归属。生产 BOM 按产出提供客户及工厂模板，保存、改绑、替代草稿和发布时重核模板及产出，操作日志记录新建归属。
- DEV-PR849-CREATOR。设计时按归属找模板，未固定时在建品表单按商品实际归属选版。保存草稿后进入新建，返回原记录手动选择已发布版本。切换归属不会沿用别人的包材，固定版本不静默替换。
- DEV-PR849-NAME。商品菜单、BOM、商品创建器、规格计价组和手册统一使用「规格与包材模板」。计价组按归属分组，同名客户显示编号。旧销售规格模板、价格计算模板和代加工费用模板保持原有含义。

## 验证过程

- RED。旧页面没有归属选择，工厂总览新建固定写工厂。创建器未按产出请求，缺少带归属新建入口。旧跳转网址保留运行编号及新建标志。规格计价组的同名模板没有归属分组。旧接口可将客户模板改绑给不同货主，部分替代草稿及发布未拦截，创建日志缺少归属编号。
- GREEN。隔离 PostgreSQL 和 HTTP 测试通过。两家客户用同一创建流程分别生成已发布 BOM，断言同名包材的物料编号和归属。另测复制后待替换、同名模板新建及日志、跨客户拒绝及事务回滚、工厂通用、历史已归档来源、手工规格组、稳定规格和默认规格。旧测试夹具补齐自制产出、规格模式及分类表，不放宽业务校验。
- 本地 Chrome 加载 Vue 工作台，接口由模拟数据提供。客户甲选择 10 g 挂耳后带入客户新建 12 g 单袋，填写 16 g 物流重量，选工厂滤袋和甲的外袋。检查整组发布请求中的物料编号，核对切换客户后甲的包材消失。返回原草稿仍选 10 g，12 g 已可选。刷新后核对原运行编号和已选版本。1540、1280、1024、390 像素宽度复查，修复了窄屏物流重量及包材行溢出。
- Vue 2363 项通过，Vite 构建通过。Go 全量默认测试 102 个测试包通过。数据库定向测试用独立临时库运行，未写入任何环境的业务单据。

## 复查命令

在仓库根目录执行 `scripts/verify_kferp.sh changed`、`scripts/verify_kferp.sh backend` 和 `scripts/verify_kferp.sh frontend`。在 `orderapp-remote` 下将 `ORDERAPP_TEST_DATABASE_URL` 指向隔离测试库，再运行以下命令。

```sh
go test -count=1 -run 'TestSpecTemplateOwner|TestCopySpecTemplateCustomerOwnership|TestProductMainInputTemplateBOMPublishPostgres|TestV4SpecTemplateField|TestCreatorPreviewScopes|TestProductBOMTemplatePreview|TestProductBOMOutputRebinding|TestProductCreatorRuntimeSpecTwoCustomerPackaging|TestV5BOMPreview|TestSpecTemplateRolloutAtomicPublish|TestProductionBomDraftWorkspaceReplaces|TestReplacementDraft|TestArchivedPublishedTemplateProvenance|TestManualProductBOMSpecGroupWorksAcross|TestReapplyProductBOMSpecTemplate|TestProductBOMCreationSupports|TestSpecPricingGroup' ./internal/application/productcreator ./internal/interfaces/http/bom ./internal/infrastructure/postgres/bom ./internal/infrastructure/postgres/productcreator ./internal/appmain ./internal/interfaces/http/catalog ./internal/infrastructure/postgres/catalog
```

## 操作手册

- [按客户维护规格与包材模板](../OP_MANUAL_BOM_ORDER_PRICING.md#按客户维护规格与包材模板)
- [为客户选择挂耳包装](../OP_MANUAL_PRODUCT_CREATOR.md#为客户选择挂耳包装)
- [生产手册](../OP_MANUAL_PRODUCTION.md)和[成本核价手册](../OP_MANUAL_COSTING.md)
