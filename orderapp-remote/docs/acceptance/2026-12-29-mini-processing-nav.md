# PR-848 代加工客户底部导航

分支 `codex/daya-mini-nav`，目标 `develop` 与开发环境。Van 验收。没有业务写入、数据迁移或权限调整。

## 复现和验收

1. 在微信开发者工具使用已登录的代加工、库存代发和结算客户查看底栏。改前五项，点“价格表”提示商品下单尚未指定价格表。首页仍以价格表为引导。
2. 在没有适用价格表绑定时，首页、我的订单、费用和我的共用四项导航。无结算权限时为三项。切换到有绑定的兼营客户后恢复价格表，访客及普通客户入口保持原样。员工工作台仍不显示客户底栏。
3. 确认库存代发依赖的订货能力仍然有效。只读预览及代客操作均按当前客户判断。旧链接和订单中的历史报价不变。实际价格的发布状态与查看权限继续由原查价接口验证。
4. 用户操作说明见 [客户履约手册](../OP_MANUAL_CUSTOMER_FULFILLMENT.md)、[客户门户手册](../OP_MANUAL_CUSTOMER_PORTAL.md#小程序底部导航与豆单入口) 和 [价格表中心](../OP_MANUAL_BEAN_LIST_CENTER.md)。ERP 手册页沿用客户履约手册入口。

## 自动验证

- DEV-PR848-CONTEXT 在隔离 PostgreSQL 16 实跑 GET /api/mini/me 与 POST /api/mini/current-customer。旧实现缺少绑定标志，新实现核对客户与用途，覆盖有无绑定、切换、错误用途、其他客户、员工预览与代客。常规业务请求不新增查询。数据库测试须指定独立的 ORDERAPP_TEST_DATABASE_URL。
- DEV-PR848-NAV 改前单元与首页渲染测试均多出“价格表”，改后定向 91 项通过，额外核对四个导航点击目标与客户切换。新客户端连接旧服务器时，通过代发依赖标记区分自动开通和单独订货。兼营客户精确判断需配套接口。
- 小程序 npm test 838 项、npm run typecheck、npm run build:mp-weixin:development 通过。scripts/verify_kferp.sh changed、backend、frontend 通过，包含 Go 102 个测试包及网页 2348 项与构建。
- 额外隔离库检查中 TestSwitchCurrentCustomerSurvivesBenignProjectedProfileEdits/phone_verify 期望更换已认证号码后仍能使用旧会话，基线 767e9f1d8 同样失败。本次未改会话验证。
- 原包在开发者工具只读排查，客户截图与问题清单另存本机。新导航已通过 Vue 组件交互测试。开发环境验证、微信真机、上传、发布与业务验收分开记录。

```sh
cd orderapp-remote
go test ./internal/application/customerportal ./internal/infrastructure/postgres/customerportal -run '^(TestProcessingPriceTableOnlyOnNavigation|TestMiniMeProcessingPriceTableBinding)$' -count=1 -v
cd ../miniapp
npm test -- src/utils/{beanCenter,mainTabs,homeNavigationRuntime,customerNavigationRuntime,customerPriceUsages,customerNavigation}.test.ts src/stores/session.test.ts
```
