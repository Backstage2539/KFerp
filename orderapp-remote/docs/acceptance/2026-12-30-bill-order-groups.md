# PR-872 按订单核对未出账与导出账单

Van 验收。操作入口见[客户履约手册](../OP_MANUAL_CUSTOMER_FULFILLMENT.md)的「费用 → 未出账」与「导出及公章」。

## 两单四项

同一客户在 2026-12-29 有两笔订单。测试数据先列两笔货款，再列两笔代发服务费。

| 订单号 | 订单款项（元） | 代发服务费（元） | 未收小计（元） |
| --- | ---: | ---: | ---: |
| SO-20261229-0005 | 52.00 | 0.50 | 52.50 |
| SO-20261229-0004 | 255.00 | 1.50 | 256.50 |
| 合计 | 307.00 | 2.00 | 309.00 |

## DEV-PR872-LIST

- 初次打开显示两个收起的订单。单笔或整页展开、收起均保留勾选。选中第一单再取消货款，收起后显示已选 1/2，本次出账 0.50 元。全选显示 2 笔订单、4 项费用和 309.00 元。预览只提交所选费用的原始来源。
- 日期和费用类型先筛选，再按当前客户的关联订单分页。运单号、费用编号及相同的显示名称均不能作为合并依据。加工单继续单独核价，未关联订单的费用独立显示。跨页保留其他页的选择，换客户或筛选条件后清空。
- 隔离库用例 `TestBillingGroupedOrderHTTPPaging` 通过实际未出账路由验证。初始失败时每页 1 条仍将 7 项费用拆为 7 页。启用 `group_orders=1` 应返回 4 组、2 笔订单、7 项费用，前四页依次含 1、1、2、3 项，合计 51.30 元。只筛运费为 3 组、29.30 元。旧请求保留逐费分页。
- 本机使用实际 Vue 组件和模拟接口，在桌面及 390 像素宽度核对排版、展开、勾选和预览。原预览标题把一单两项写为「2 笔」，修正后明确显示「1 笔订单 · 2 项费用」。

## DEV-PR872-DOC

- 客户 PDF 和分享图片用浅绿订单栏汇总订单号、小计、地址和商品。下面逐费列示，账单末尾汇总。48 票运费跨页时保留续页单号，费用和小计各计一次。重复运单测试最初两张运单分别显示 3 次和 2 次，改后各显示一次。核对单页、多页及公章回归。
- Excel 默认打开「按订单汇总」。行分组仅收起订单下的资料及费用，保留小计。另有「费用明细」「订单明细」。45 项长商品清单分行显示。出账前预收与出账后实收分别核算。
- `TestGroupedBillDownloadsKeepLineIdentity` 最初打开「费用明细」且没有「按订单汇总」。验证下载 PDF、打开 Excel 读取两单小计及合计，并核对同一账单 JSON 仍是原 4 条收费来源。客户文件不列内部手工冲减标记或冲减金额。
- 实际渲染两单样张并检查 PDF、图片和工作簿。页面收起状态不会影响正式账单导出。已下载的旧文件需要重新导出。

## 验证与交付边界

合入 develop bb32d564d 后，25 项应用层、PDF、分享图及 Excel 测试和 29 项 HTTP、隔离库及分组测试通过。覆盖服务费锁定、混合订单分摊及撤销、账单历史快照、跨客户运单隔离和旧客户端兼容。前端在更新预览标题后重跑 2,471 项测试和 Vite 构建，全部通过。

在独立测试库设置 `ORDERAPP_TEST_DATABASE_URL` 后，从 orderapp-remote 运行核心回归。全量检查按仓库根目录的 `scripts/verify_kferp.sh` 分别执行 changed、backend 和 frontend。

```sh
go test -p 1 -count=1 -run 'Test(BillingGroupedOrderHTTPPaging|ProcessingGroupBeforePagination|BillingOrderGroups|GroupedBillDownloads|IssuedBillManualCredit|CustomerBill|RenderCustomerBill)' ./internal/infrastructure/postgres/customerfulfillment ./internal/interfaces/http/customerfulfillment ./internal/application/customerfulfillment ./internal/infrastructure/pdf ./internal/infrastructure/excel
cd frontend-vue-shell
node --test src/lib/customer-billing.test.js src/lib/fulfillment-operations-dom.test.js
```

本次只改展示、分组查询及文件生成。保留出账、收款、操作日志和已保存的计价依据。无新增业务写入，不迁移历史账单。开发环境仅更新 ERP，Van 的业务验收单独进行。
