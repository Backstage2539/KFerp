# PR-870 客户对账单与库存代发核对

## 导出

- 修改前，七笔费用样例的 PDF 两次输出冲减文字，同一个金额出现三次。Excel 汇总和明细都列出手工冲减。下载接口用部分冲减样例复现了相同问题。
- 修改后，PDF 的同一金额仅在原出账列保留一次，当前应收及未收仍按调整后的金额显示。分享图沿用同一 PDF。Excel 筛选区域止于订单货物列。下载文件实时生成，无需切换缓存版本。
- `TestCustomerBillCreditDoesNotLookLikePayment`、`TestRenderCustomerBillCreditKeepsOriginalAmountAndCash`、`TestIssuedBillManualCreditStaysInternal` 验证全额和部分冲减。内部 JSON 保留冲减数据，订单处理与收款记录不变。检查竖版 A4 的商品、地址、费用、末行合计与页码。七笔明细一页，另测多页公章和 PNG 下载。
- 运行导出、HTTP 与独立 PostgreSQL 定向测试共 31 项，均通过。运行 `scripts/verify_kferp.sh` 的 changed、backend、frontend-tests 和 frontend-build，103 个 Go 测试包、2458 项 Vue 测试、Vite 构建均通过。

## 库存代发

- 库存代发使用已有留厂购货权益。先区分已占用待入库与实际批次库存。核对客户、仓库、商品规格、批次和数量，补足原预订后再校验新代发单的来源和费用。
- 隔离库通过 `TestFulfillmentExplicitPhysicalReplenishment`、`TestPR703RetainedSaleReservesConvertsAndBlocksShipment`、`TestStockShipBillGoodsOnlyCredit`。验证切换现货时原预订释放，未收货不得重复实扣，冲减不作为收款。已处理单的金额和货权保护保持生效。
- 生产单据更正单独核对并记录在操作日志。代码发布不执行客户数据修复。业务验收待 Van 确认。

## 历史库存代发保留原运费

- 隔离库用已有销售金额、全额商品冲减和原运费快照构造历史单。修复前，打开代发单返回 HTTP 400。实际运费导入预览按成本和附加费计算，会多出 9.10 元。
- `TestFulfillmentOrderEditConvertedSaleKeepsFreight` 验证查看返回 200，商品应收为零，原应收运费为 27.10 元，原销售明细不变。预览、保存和收件人修改均返回 409。部分冲减不能复用例外。
- `TestStockConversionKeepsOriginalFreight` 和 `TestActualReceivableKeepsConvertedStockFreight` 验证导入预览、确认、组合运单和重复提交只记成本，原运费不变。覆盖客户、订单、协议及金额不一致、旧库和普通销售等对照情形。线上仅回读业务数据，未为验收创建运单。
- [运费手册](../OP_MANUAL_FREIGHT.md#库存代发保留原运费)与[库存代发手册](../OP_MANUAL_CUSTOMER_STOCK_DROPSHIP.md)说明核对方法。

见[履约结算单导出](../OP_MANUAL_CUSTOMER_FULFILLMENT.md#导出及公章)、[客户门户](../OP_MANUAL_CUSTOMER_PORTAL.md)、[财务手册](../OP_MANUAL_FINANCE.md)及[库存来源核对](../OP_MANUAL_SHIPPING_RETURN.md#客户有现货但本单仍占用待入库权益)。
