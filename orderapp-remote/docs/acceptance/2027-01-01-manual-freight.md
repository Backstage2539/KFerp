# PR-883 订单详情手工录入实际运费

Van 负责业务验收。功能用于已发货、只关联一票且尚未确认实际运费的普通快递和代发订单。内部员工需有物流设置写权限。验证使用本地隔离数据，未对真实运单入账。

## DEV-PR883-VIEW 录入和确认

1. 在订单列表打开详情。回填单号并发货后，或直接打开已发货订单，在「快递信息」点「填写实际运费」。金额默认空白，不能将预估运费直接提交。
2. 输入 12.34 元，点「预览费用」。核对客户、订单、承运商、运单、成本、附加费、最终应收和差额。修改输入后，必须重新预览。仅预览或取消不产生费用。
3. 确认后查看已录金额、订单费用。重新打开不重复提供录入按钮。客户账号和无权限员工看不到入口。切换订单、客户或关闭表单后，旧响应不能更新新订单。

原订单详情没有录入按钮，前四项 DOM 测试失败。新增组件后运行 `node --test src/lib/{order-manual-freight-dom,order-list-inline-runtime,customer-shipping-return-dom,fulfillment-full-edit-dom,shipping-return-runtime,order-shipping}.test.js`，74 项通过。Chrome 以本地构建的订单组件和模拟接口，在 1440 和 390 像素宽度验证预览、修改、确认、关闭和重开。表单无横向溢出。

## DEV-PR883-FEE 实际运费与履约待出账

- 首次调用预览接口返回 404。补齐接口后，测试暴露原运费已出账或已冲减时仍可预览的问题。两种状态均已拦截，只有货款已出账时仍可补录运费。操作日志区分预览和手工确认。
- 在 PostgreSQL 16 隔离库通过 HTTP 为库存代发单录入 12.34 元，原附加费 3 元，产生一笔 15.34 元未出账运费。核对来源运单、订单日期、原单金额、发货记录、库存、操作日志。重复提交、并发确认和后续同额 Excel 导入没有重复收费。
- 包邮只记成本。零元可录，附加费仍按原规则计算。错客、错票、已作废、未发货、自提、多票、新旧预览不一致均不得入账。普通订单保留原运费，只核算差额。
- 既有三场景运费测试在开发基线 47e125201 和本分支均因未指定商品 BOM 规格而失败。测试改用同一商品已发布的 1 kg 规格和对应库存，保留原运费与 Excel 导入断言。隔离库并行建表期间一次旧测试报关系不存在，停止并行建表后按包串行完整复测，31 项含子测试通过，无跳过。

在 orderapp-remote 下设置隔离测试数据库 ORDERAPP_TEST_DATABASE_URL 后执行

```sh
go test -p 1 ./internal/domain/freight ./internal/infrastructure/postgres/freight ./internal/interfaces/http/{freight,support} ./internal/infrastructure/postgres/customerfulfillment -run 'ManualFreight|TestFreightActualDeferred|TestFreightImportFree|TestFreightThreeScene|TestFreightBilling|TestOrderFreightV2|TestShippingReturnGroupFreight|TestShippingCorrectionFreight|TestFreightAuthorization|TestActualReceivable|TestStockConversionKeepsOriginalFreight' -v -count=1
```

常规验证使用 scripts/verify_kferp.sh 的 changed、backend、frontend。104 个 Go 测试包与 2,527 项 Vue 测试通过，Vite 构建成功。手册见[实际运费](../OP_MANUAL_FREIGHT.md)、[订单销售](../OP_MANUAL_ORDER_SALES.md)和[客户履约](../OP_MANUAL_CUSTOMER_FULFILLMENT.md)。
