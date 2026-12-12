# 客户规格模板与创建器选版验收

需求 PR-783-CUSTOMER-SPEC-TEMPLATE，开发项 DEV-PR783-COPY、DEV-PR783-CREATOR。

- 本机隔离 PostgreSQL 验证同一创建器给两个客户分别选择 250 g 规格模板，实际生成并发布商品 BOM，核对同名包材的物料身份和客户归属。跨客户选用模板被拒绝。
- 复制规格模板的客户归属、包材待替换、草稿重开及发布拦截通过真实数据库定向测试。
- 前端定向及全量测试通过，共 2137 项。Vue 构建通过。Go 全包测试通过。
- 同库对比完整 BOM 数据库测试，当前代码与 develop 失败名单相同，详见本机 `/tmp/spec-baseline-test.log` 和 `/tmp/spec-current-test.log`。
- 手册见 `OP_MANUAL_BOM_ORDER_PRICING.md` 和 `OP_MANUAL_PRODUCT_CREATOR.md`。
- 开发环境运行版本 `daafbe9e79e3e38f971901fda389432f200d6f61`。独立客户 #320 和 #321 通过创建器 #14，分别生成 BOM-067051、BOM-067052，包材分别是 CSTM-0000000206 和 CSTM-0000000208。客户二选择客户一模板被拦截。跨客户复制模板 #17/V31 保留用量并标记待替换，发布被拦截，操作日志已核对。临时验收账号已停用。开发环境详细记录在本机 `outputs/customer-spec-template/开发环境验收记录.json`。
- 开发环境页面核对了客户 #321 可选客户专属及本公司模板，创建器运行 #98 的业务预览展示客户包材 CSTM-0000000208。复制草稿重开仍显示待替换。浏览器截图未保存为本地文件。产品验收由 Van 完成。
