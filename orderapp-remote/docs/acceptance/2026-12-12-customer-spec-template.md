# 客户规格模板与创建器选版验收

需求 PR-783-CUSTOMER-SPEC-TEMPLATE，开发项 DEV-PR783-COPY、DEV-PR783-CREATOR。

- 本机隔离 PostgreSQL 验证同一创建器给两个客户分别选择 250 g 规格模板，实际生成并发布商品 BOM，核对同名包材的物料身份和客户归属。跨客户选用模板被拒绝。
- 复制规格模板的客户归属、包材待替换、草稿重开及发布拦截通过真实数据库定向测试。
- 前端定向及全量测试通过，共 2137 项。Vue 构建通过。Go 全包测试通过。
- 同库对比完整 BOM 数据库测试，当前代码与 develop 失败名单相同，详见本机 `/tmp/spec-baseline-test.log` 和 `/tmp/spec-current-test.log`。
- 手册见 `OP_MANUAL_BOM_ORDER_PRICING.md` 和 `OP_MANUAL_PRODUCT_CREATOR.md`。
- 开发环境页面、两客户实际操作和截图待部署后验收。产品验收由 Van 完成。
