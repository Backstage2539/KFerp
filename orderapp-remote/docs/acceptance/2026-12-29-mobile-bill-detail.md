# PR-847 手机查看账单费用明细

分支 `codex/bill-mobile-1229`，目标 `develop`。产品验收人 Van。

## 验收步骤

1. 用有结算权限的测试客户在履约运营台查看未出账、预览和已出账费用。每笔关联订单的费用分两行。核对第一行日期与金额、第二行订单与收货地址。确认同一笔金额只出现一组，普通订单和从客户仓发出的订单都保留该单地址。
2. 对照留厂订单、旧账单和多票运费。留厂订单显示“留厂库存”，无发货时显示“—”。其他缺失信息显示“未记录”。已出账金额和订单日期不变，每票时间和重量与实际运单对应。缺明细的旧账单使用原单当前信息时标注来源。
3. 小程序进入费用并展开账单，确认长地址能完整阅读。PDF 和分享图按每笔两行对齐，换页不重复出账金额。Excel 费用明细逐笔筛选订单、收货地址和发货时间，多票在同一费用行内分行。
4. 复核账单未新增收费、未改变实物库存和收款规则。现有出账及保存公章仍走原操作日志，查看与下载不触发新业务写入。

## 复现与验证

- DEV-PR847-ADDRESS 原测试中留厂订单显示旧仓库地址，旧代发来源没有关联明细，发货时间变更后仍可按旧预览确认。增加明确的配送方式、归属核对及预览校验。只读补显历史数据，不回写旧账单。隔离 PostgreSQL 的 HTTP、预览和出账用例覆盖跨客户、错误原单、发货时间、历史及新快照。
- DEV-PR847-TABLE 原网页每笔的明细挤在小字单元格，窄屏会截断，旧小程序缺少两行结构。组件和 DOM 用例先失败后通过。合成数据在 Chromium 320、390、768、1280 像素宽检查网页，未发现横向溢出。手机正文 16px。小程序组件模拟 320、390 像素，明细 30rpx，金额 34rpx。微信真机与发布另行验收。
- DEV-PR847-EXPORT 旧 PDF 8 磅，明细在框外，运单和来源重复。字号与字段断言先失败。新版明细 22 磅、金额常规 24 磅，大额按格宽适配。保留横向 A4、公章页码与坐标系。对照生成的 390 像素样张检查长地址、多票、留厂、商品和合计。极长单笔跨页仍保留末行和合计。76 笔分享图曾超出旧页数上限，按原像素预算自适应后完整生成。超过 48 页仍提示下载 PDF。ERP 和小程序按请求生成文件，无持久化文件缓存键需要更新。Excel 原 K 至 M 列缺失，已补齐，检查多票和筛选区。
- `scripts/verify_kferp.sh backend`、`scripts/verify_kferp.sh frontend`，Go 102 个测试包、网页 2348 个用例及构建。小程序 `npm test` 835 个用例、`npm run typecheck`、`npm run build:mp-weixin:development`。
- 另设隔离库 `ORDERAPP_TEST_DATABASE_URL`，在 orderapp-remote 执行下方测试。6 个包 64 项通过，补入旧代发来源后再次验证 3 项地址和 HTTP 用例。

```sh
go test -count=1 -run '^Test(.*Billing|.*CustomerBill|CreateSettlement|IssuedBills|ShippingReturnGroup|AccountUnpaid|.*OrderDate|.*Drip.*Unbilled|FreightUnbilled|MiniIssuedBill|IssuedBillingPNG)' \
  ./internal/infrastructure/postgres/customerfulfillment ./internal/interfaces/http/customerfulfillment \
  ./internal/application/customerfulfillment ./internal/infrastructure/pdf ./internal/infrastructure/excel ./internal/interfaces/http/customerportal
go test -count=1 -run '^TestBilling(Retained|AddressSnapshot)' ./internal/infrastructure/postgres/customerfulfillment
```

手册见 [客户履约运营台](../OP_MANUAL_CUSTOMER_FULFILLMENT.md) 的费用、客户小程序账单和已出账账单章节。
