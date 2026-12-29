# PR-865 公共价格表按当前表发布与固定价输入优化

## 首次发布误报

本地 Chrome 使用完整的 Vue 成本页和模拟商品、价格及试算接口。基线为 `66a1d9c5c`。同类两张表，每张 5 行，其中一张自动计价。让试算返回补全的路线和模板编号，并将响应延迟 250 毫秒。

- 原版发布时会依次切换并重新装载每张表。试算回填后请求标识发生变化，触发第二次试算。校验此时读到了待计算的行，提示「平铺价格行存在未完成项目」，未发出发布请求。保持原值再次点击即可发布两张表。
- 修改后只等待本表试算，按试算发起时的标识复用结果。在非默认表直接发布，模拟响应延迟提高到 500 毫秒，首次点击仅试算一次，提交该表，结果为 117 元。
- 让其他表缺价，当前表录入 123.45 后直接发布成功。反过来发布缺价表，4 条实际缺价的行仍有提示，没有发送发布请求。保存全部草稿仍可保存多张表。

## 固定价和发布耗时

同机 Chrome，每张 100 行，同类型 3 张表。选中原值后连续键入 `123.45`，直接点击发布。每版各 3 次，取中位数。接口均为模拟响应，未计入实际服务器网络、落库及同步生成当前表 PDF 的开销。

| 操作 | 修改前 | 修改后 |
| --- | ---: | ---: |
| 连续键入 | 2,034 毫秒 | 43 毫秒 |
| 点击发布至出现成功提示，含失焦提交 | 2,789 毫秒 | 472 毫秒 |
| 录入及发布过程中浏览器草稿写入次数 | 15 | 4 |
| 发布请求内的价格表数量 | 3 | 1 |

两个版本在固定价连续键入时都没有发起网络请求。原版逐键触发表格计算和草稿保存。新版输入框本地保留编辑值，失焦、回车或直接点发布时提交一次。另在 Go 测试中，两张表各有一个规格和三个阶梯时，BOM 查询从 8 次减少到 2 次。不同表独立校验，规格或商品不匹配仍拒绝写入。

## 验证范围

1. 执行 `scripts/verify_kferp.sh all`，差异检查、103 个 Go 测试包、2,437 项 Vue 测试和 Vite 构建通过。保留既有大分包提示。前端回归包括固定价、阶梯价、平铺行、生豆定价、异步试算、编辑恢复及录单选择。
2. 在 orderapp-remote 下为临时 PostgreSQL 设置 `ORDERAPP_TEST_DATABASE_URL` 和 `KF_RUN_POSTGRES_INTEGRATION=1`。执行下列命令，40 项定向测试通过，无跳过。隔离库发布摘要查询的第 95 百分位耗时为 0.972 毫秒，十倍历史数据下为 4.372 毫秒。
3. 覆盖单表发布及操作日志、默认表未参与本次发布、其他表继续录单、旧整批发布边界、旧表身份、客户隔离、归档保护、过期版本拒绝与已绑定订单。发布接口仅在明确指定 `single_table` 时进入单表模式，并校验只提交一张表。保留旧客户端整批调用兼容性。

```sh
go test ./internal/infrastructure/postgres/costing ./internal/infrastructure/postgres/sales ./internal/interfaces/http/sales ./internal/application/sales ./internal/infrastructure/postgres/orderbeans ./internal/application/costing ./internal/interfaces/http/costing ./internal/domain/pricepublication -run 'Test(SingleTable|NamedPriceTableBatch|PublicationSummary|PublicationDelete|NamedPriceTableOrder|NamedOrderTables|IsCurrentDefaultOrder|ResolveOrderBeanListPublication|PublishedOrderCatalogLifecyclePostgres|OrderBeanListPublicationResolverRejects|PublishedPricingUsageOnly|CustomerDefaultAndExplicitPublic|ExactCustomerOrderTables|PublishBatch|BeanListBatch|BeanListPublicationSummary|CurrentTables)' -v -count=1
```

操作见[成本与报价手册](../OP_MANUAL_COSTING.md)。开发环境通过 `KFERP_ERP_ONLY=1 ./deploy_orderapp.sh development` 交付。未使用真实价格表做发布测试，Van 业务验收待确认。
