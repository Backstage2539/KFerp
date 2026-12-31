# PR-877 袋装熟豆下单与产品规格

## 复现

独立袋装熟豆与挂耳装盒共用包装工序。按成品目标输入 20 袋时，原接口返回 409，要求把袋换算成盒。按烘焙批次打开档位时，原接口返回 400，提示模板已更新。单规格商品进入成品目标时直接显示数量，未显示规格。

## 验证范围

- DEV-PR877-FEE 使用隔离 PostgreSQL 和员工履约 HTTP 接口。测试配方每袋投入 230g 熟豆，烘焙损耗 20%，无可抵扣熟豆。「227g 袋装」下单 20 袋，需熟豆 4.60 kg、生豆 5.75 kg。只计烘焙费，提交后 20 袋待安排。切换批次能读取档位，以自定义 6 kg 试算 20 袋，按 6 kg 计烘焙费。模拟发布新版本后拒绝旧报价，重新试算后可按整批提交。普通目标请求遗漏动态试算标识仍被拒绝。
- 同一工序的通用盒价及其他规格专属盒价不影响独立袋装。显式绑定该规格的错误盒价仍报错。有明确袋盒换算时保留换算。按实结算时仍按实际烘焙投入计算。真实装盒的现货抵扣、组合费、缺价拦截及原单锁价均需通过原回归测试。
- 按烘焙批次分装两种熟豆规格只收一次整批烘焙费。固定批次分行结算不能套用匹配的制袋装盒组合价时，明确提示改用盒装商品的成品目标，避免按两条单价代替组合价。
- DEV-PR877-VIEW 使用 Vue 组件交互测试和本地 Chrome 模拟接口，在 800 和 390 像素宽度核对数量上方显示「产品规格 227g袋装」。多规格切换后原试算失效，重新试算使用所选规格 ID。规格名缺失时显示「未记录规格」，不拿配方耗用量代替规格名。

## 核查入口

- Go 测试包括 TestDynamicRoastedBagsExcludeGenericBoxCharge、TestFulfillmentRoastedBagsWithBoxPricingHTTP、TestRoastBatchWithSharedPackagingAndDynamicPrices、TestPrivateProcessingBoxQuote 和 TestDynamicProcessingBillingActualReceiptsAndLockedParent。
- Vue 测试位于 frontend-vue-shell/src/lib/fulfillment-operations-dom.test.js。前端手册入口沿用 customerFulfillmentManual 和 customerPortalManual。见[客户履约手册](../OP_MANUAL_CUSTOMER_FULFILLMENT.md)和[客户门户手册](../OP_MANUAL_CUSTOMER_PORTAL.md)。
- 沿用加工订单原有提交及操作日志。未新增写接口、修改实际订单或发布价格。价格和用量测试使用隔离数据。业务验收由 Van 确认。

## 本地结果

34 项定向 Go 测试全部通过，含隔离 PostgreSQL 16 和 HTTP 验证，无跳过。另运行 scripts/verify_kferp.sh 的 changed、backend、frontend。常规 Go 测试有 104 个包通过，未提供数据库连接，数据库验证以独立定向测试为准。Vue 2,486 项通过，Vite 构建通过。Chrome 模拟接口检查两种宽度下 20 袋试算的商品规格、请求参数和确认按钮。
