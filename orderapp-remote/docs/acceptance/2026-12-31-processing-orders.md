# PR-878 代加工订单与复制生产信息

## 复现

在隔离 PostgreSQL 16 中使用 4 张有效销售单、2 张有效加工原单、1 张分批子单、1 张取消单和 1 张被替换的单。原接口即使指定全部类型也只返回 4 张销售单。原页面没有加工单类型和复制入口。补充窄屏用例时，复制入口原本在表格最右侧，390 像素宽度下需横滚 1089 像素。已结束的单也曾显示无效按钮。

## 验证结果

- DEV-PR878-LIST 的 TestProcessingOrderListHTTP 检查混合列表共 6 张有效单、2 个客户，按日期统一分页。验证同号销售单与加工单、负责人变更、按客户与规格查询、作废筛选、停用档案、权限和客户隔离。销售金额、实付及待结算保持不变。按原接口不传类型仍只读销售订单。
- DEV-PR878-COPY 的 TestFulfillmentRoastedBagsWithBoxPricingHTTP 在隔离库用员工接口提交两张测试申请，再从订单列表读回生产信息。按成品目标 227g × 20 袋，测试配方需生豆 5.75kg。按同批烘焙投入 6kg，预计熟豆 4.8kg、余料 200g。两者均带出烘焙、色选、熟豆分装。TestProcessingOrderText 系列覆盖原材料和工序快照、装盒和散袋、分批、旧单与不可复制的状态。只列生产相关资料，未取销售价格及付款资料。
- DEV-PR878-VIEW 的 fulfillment-full-edit-dom.test.js 和 url-state.test.js 验证筛选、复制前重新读取、身份不符或失效时拦截、浏览器剪贴板失败时手动复制、同号行与销售操作隔离。独立 Chrome 加载实际 Vue 组件并模拟接口及剪贴板，1536、1024、390 像素下均能直接点加工单号下方的按钮，文字逐字匹配，表格横向滚动量为 0。

## 范围

员工 ERP 沿用订单及库存查看权限。新增的查询与复制均只读，未增加业务写入或对外发送动作。隔离测试没有改动真实订单和库存。[订单销售手册](../OP_MANUAL_ORDER_SALES.md)与[客户履约手册](../OP_MANUAL_CUSTOMER_FULFILLMENT.md)沿用 Vue 的 orderSalesManual 和 customerFulfillmentManual 入口。开发环境业务验收由 Van 确认。

## 本地检查

隔离库运行 14 项 sales 定向测试和 customerportal 的目标及批次 HTTP 测试，均通过，无跳过。前端 88 项定向测试通过。全量检查首次因磁盘保护中止，清理 Go 编译缓存后重跑，发现销售搜索提示回归。恢复原提示后重跑 scripts/verify_kferp.sh 的 changed、backend、frontend 均通过，含 104 个 Go 测试包、2,498 项前端测试和 Vite 构建。全量 Go 检查未连接业务数据库。

开发服务器的 Node 20 环境未提供全局 navigator，复制测试首次执行报错。关闭本机 Node 的全局 navigator 后同样复现。测试已独立注入剪贴板并在结束后还原全局属性，使用 --no-experimental-global-navigator 重跑 PR878 的 11 项用例均通过。此调整只涉及测试环境。
