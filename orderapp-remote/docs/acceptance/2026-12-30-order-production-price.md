# PR-863 无库存代发单更正原行单价

适用于有订单编辑权限的内部员工。原商品保留报价来源。新增、换规格仍使用客户授权价，库存代发不重复收取货款。已进入生产的无库存代发单仅能更正原价，保持原有计划、工单、加工和物流记录。

## 验证记录

- 修改前，生产完成待发货的测试单返回「订单已进入生产流程，不能再编辑」。未排产的原商品改价也会被授权价格表校验拒绝。界面测试复现单价只读、入口缺失和小计未更新。
- 使用隔离的 PostgreSQL 数据库设置 `ORDERAPP_TEST_DATABASE_URL`，在 orderapp-remote 执行 `go test -count=1 ./internal/infrastructure/postgres/customerfulfillment -run '^Test(FulfillmentOrderEdit|FulfillmentEdit|FulfillmentProductionPriceState|FulfillmentPriceProtections)'`。29 项通过。员工接口读取、预览、保存和重开核对 4 袋 × 42.35 元得到 169.40 元。核对授权来源、手动价标记、代发申请、旧单据失效、操作日志及费用快照。
- 验证直接请求换品、换规格、改量、增删行、改变加工、修改收件资料和备注都返回冲突。预览后排产不能改数量，预览后改价须重新核算，已对账和货款已出账不能改价。原行有折扣时联系财务。未排产时货款已出账不会阻断不改变商品的收件资料核对。
- Vue 目录执行 `node --test src/lib/fulfillment-order-edit.test.js src/lib/fulfillment-full-edit-dom.test.js`。核对无库存代发编辑入口、只读商品和数量、历史规格、原行优惠、单价精度、货款小计和快递回填。
- 本地 Chrome 在 1440 和 390 像素宽度核对编辑区。列表与表单基础数据使用模拟资料，代发详情、预览和保存连接隔离库的实际 Go 处理器。模拟单 200g × 1 袋，单价 5 元改为 38.65 元，预览和保存均为 200。重读数量仍是 1，货款 3865 分。正式单据仅查询，未参与测试写入。
- 执行 `scripts/verify_kferp.sh changed`、`GOFLAGS=-p=1 scripts/verify_kferp.sh backend` 和 `scripts/verify_kferp.sh frontend`。102 个 Go 测试包和 2,422 项前端测试通过。Vite 构建成功，保留既有大分包提示。开发环境使用 `KFERP_ERP_ONLY=1 ./deploy_orderapp.sh development`，不更新小程序。

操作步骤见[订单销售手册](../OP_MANUAL_ORDER_SALES.md)及[客户购货寄存与代发手册](../OP_MANUAL_CUSTOMER_STOCK_DROPSHIP.md)。Van 业务验收待确认。
