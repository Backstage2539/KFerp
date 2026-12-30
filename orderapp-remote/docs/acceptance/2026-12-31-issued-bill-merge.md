# PR-874 补单后的履约账单合并

## 验收场景

已出账后发现漏单，补录并出账。内部人员进入「客户履约运营台 → 费用 → 已出账」，同时勾选原单与补单。点击「合并账单」逐项核对，点击「确认合并」后得到一个新的正式单号。原单保留合并时明细及新单去向。新单能继续与下次补单合并。

## 核对结果

- DEV-PR874-MERGE 在隔离 PostgreSQL 中，以原出账 3,444.20 元、冲减 1,032.00 元、未收 2,412.20 元复现。先合两张再补第三张，原单保留，活跃费用行 ID 及收款分配不重复，合计未收仍为 2,412.20 元。一次收清只生成一笔同金额收款，撤销后恢复。另一组测试先收 10 元再合并，收清后撤销最近收款仍保留 10 元。
- 重复同一请求返回原结果，换选单据不能复用操作标识。并发竞争同一来源只有一次能成功。余额变化需要重新预览，审计失败整体回滚。未处理对账异议挡住合并，原客户确认归档，新单不继承确认。排除已收清、加工账单、跨客户、缺失或重复单据。
- DEV-PR874-VIEW 在隔离 Chrome 用 Vue 页面和模拟接口检查桌面及窄屏。表头三态、逐行及跨页选择、合并预览、确认、新单下载入口、保留原单明细、权限限制及重复点击均有测试。客户门户和小程序不提供合并写入口，旧账单不可再导出，客户查看新单不展示内部合并来源。
- 实际渲染 A4 账单、分享图及 Excel。客户文件使用新单号和一套按订单小计。已全额冲减且无收款的库存代发旧货款沿用隐藏规则。未更改渲染缓存。系统公章设置尚未初始化时也能下载新账单。
- 操作手册见 [客户履约手册](../OP_MANUAL_CUSTOMER_FULFILLMENT.md) 的「补单后合并账单」。合并不自动发给客户，不产生新收款。产品验收待 Van 确认。

## 验证依据

初始失败包括 BuildBillMerge 和正式合并方法缺失、接口和勾选入口缺失、未配置公章时下载返回 500。补齐功能后，隔离数据库下的 10 项定向测试和前端 2,481 项测试通过。只使用隔离数据验证写操作。

在 orderapp-remote 下，设置指向独立临时库的 ORDERAPP_TEST_DATABASE_URL 后运行下列命令。

```sh
go test -p 1 -count=1 ./internal/infrastructure/postgres/customerfulfillment -run '^Test(ReadIssuedBills|MergeIssuedBills|IssuedOrderShippingPaymentAndReversal|BillingPartialPaymentHTTP|IssuedBillingCargoHTTP|IssueBillingReleasesDraftSource)'
```

常规测试在仓库根目录运行。

```sh
bash scripts/verify_kferp.sh changed
GOFLAGS=-p=1 bash scripts/verify_kferp.sh backend
bash scripts/verify_kferp.sh frontend
```
