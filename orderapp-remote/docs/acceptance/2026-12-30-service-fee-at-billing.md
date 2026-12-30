# PR-871 代发服务费在确认出账时定价

Van 验收。适用现做现发及库存代发。

## 验收口径

- DEV-PR871-RATE 服务费未出账时，客户与共享默认设置在保存事务中同步更新自动收费金额。设置为 0 时不再显示为待收，零转正使用同一笔费用。手动调价、已冲减、已处置、已关闭、强锁账期及已出账记录受保护。保留运费依据、销售价格和实收。
- DEV-PR871-ISSUE 出账预览使用同一次读取的金额及规则。版本或金额变化时重新预览，确认出账才在结算单行保存服务费依据。已出账的明细按确认时读取，旧账单不补套新规则。
- DEV-PR871-VIEW 未出账展示现行设置、人工调整或历史依据。设置保存后刷新费用，失效预览需重新选择。见[客户履约手册](../OP_MANUAL_CUSTOMER_FULFILLMENT.md)。

## 回归证据

用隔离 PostgreSQL 和实际 HTTP 路由验证。修复前，设置改成免费后仍出现 50 分的待收行，提交订单时已写入计价字段，同价版本变更未使预览失效。Vue 旧预览仍能继续操作。

- [x] 旧单 1 份 × 50 分，现行固定费为 0，重算后待收为 0，重复执行不重复记录。其他来源及运费保持原值。
- [x] 下单只保存物流上下文和可调整的应收金额。客户自定与共享费率分别生效，手动免收后改数量仍为零。
- [x] 手调、结账月份、冲减、订单处置、作废与关闭不改，未确认草稿可更新。
- [x] HTTP 50 → 0 → 50 分，两次以过期预览确认均返回 409。重新预览出账后再设置免费，已出账金额及原版本不变。核对汇总、订单费用、操作日志。
- [x] 混合运费出账、重复提交、无计价依据的旧账单及已出账来源状态异常不重复收取。
- [x] 前端回归覆盖设置、费用、预览、正式账单和手册入口。
- [ ] Van 在开发环境确认业务效果。正式环境另行发布。

## 上线及历史数据

应用启动时检查仍未出账且原计价可识别的旧代发服务费。仅在现行费率有效、金额有变化且未受财务保护时更正暂估金额。每笔变动在操作日志保留订单、费用、前后金额与配置版本。旧单原始资料保留供核查。无需人工重新保存设置。单笔免收请在订单费用中填写 0 和调整原因。

## 合并前复验

同步 develop 8847c599f，保留历史销售转库存代发原运费保护。29 项定向验证全部通过，包括 PostgreSQL 库、运费与 HTTP 路由。脚本 `GOFLAGS=-p=1 scripts/verify_kferp.sh all` 通过差异检查、104 个 Go 测试包、2466 项 Vue 测试及 Vite 构建。前端交互用组件 DOM 回归，未用真实订单做写入验收。

在独立空库配置 ORDERAPP_TEST_DATABASE_URL 后，从 orderapp-remote 运行核心回归。

```sh
go test -p 1 -count=1 -run 'Test(PendingServiceFee|LegacyServiceFee|BillingServiceFee|DirectShipServiceFeeAtBillingHTTP|FulfillmentOrderEditConvertedSale|StockConversionKeepsOriginalFreight)' ./internal/infrastructure/postgres/customerfulfillment ./internal/infrastructure/postgres/freight ./internal/interfaces/http/customerfulfillment
```
