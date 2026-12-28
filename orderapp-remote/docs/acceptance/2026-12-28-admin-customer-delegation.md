# PR-831 管理员代客操作范围

在 PR-830 基础上调整员工代办范围。Van 验收。分支 `codex/admin-customer-delegation-1228`，目标为开发环境。

## DEV-PR831-AUTH

- 修复前，管理员查询他人负责和未分配负责人的有效门户客户时，目录都返回 `can_act_for_customer=false`。服务层和 PostgreSQL 专项都能复现管理员进入被拒绝。
- `TestCustomerDelegationDirectoryAndExplicitEntry` 检查目录逐行授权、停用与未开通客户过滤、代办请求、伪造员工与角色字段、旧版预览入口。
- `TestCustomerDelegationAdminScopeAndRoleRevocation` 验证管理员可代办其他负责人或无负责人客户，只能使用该客户已开通的功能。代客身份不携带管理员权限。撤权后不能沿用原会话。
- `TestCustomerDelegationPostgresAdminScopeAuditAndRevocation` 通过隔离库验证管理员手机号登录、跨负责人和未分配客户、代办保存地址、地址簿隔离、经办员工日志、撤权后写入与重新进入被拒绝。恢复角色后旧会话仍失效。
- 普通员工仍限本人负责的客户。复测负责人变更、员工退出、旧只读会话和无库存代发阶梯价预览提交。未在生产创建订单或改动客户。

## DEV-PR831-ENTRY

原小程序在管理员身份下仍显示「你负责的客户」。修改后按员工角色提示范围，按钮及提交继续受服务端授权控制。旧只读会话不自动升级。

小程序页面运行测试覆盖管理员、普通员工和未提供代办授权的旧接口。Vue 手册测试覆盖 `miniappEmployeeManual` 和 `customerFulfillmentManual`。员工小程序、客户门户、客户履约、寄存代发和豆单中心手册均已更新。

## 检查记录

- `scripts/verify_kferp.sh changed`、`backend`、`frontend`。Go 101 个包，Vue 2,243 项及构建通过。
- `cd miniapp && npm test` 通过 834 项。未做微信真机验收。
- 在 orderapp-remote 使用隔离库 `ORDERAPP_TEST_DATABASE_URL` 执行 `go test -p 1 -count=1 -v ./internal/infrastructure/postgres/customerportal ./internal/infrastructure/postgres/customerfulfillment -run '^Test(CustomerDelegationPostgres.*|WechatAdminPreviewSecurity|AdminPreviewCustomerContextAndAudit|DirectShipQuantityTiersPreviewAndSubmitAcrossChannels)$'`，5 项通过。
