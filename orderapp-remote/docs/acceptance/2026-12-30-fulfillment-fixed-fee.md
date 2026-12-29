# PR-861 简化代发设置，服务费按单收取

## 验收要点

- 从门户客户配置或客户履约运营台打开履约设置。库存代发和现做现发各自只保留启用与客户包邮两个复选框。直接选择运费模板、修改每票固定附加运费、每单固定服务费或包邮，未改的继承项仍跟随共享默认。免费可填 0，未填时报错。已有共享默认时，“全部恢复默认”只恢复该场景四项规则，保留客户仓和业务开关。
- 客户与共享默认配置均没有包装件服务费。旧规则含每单 3 元、每件 0.50 元时，新发 12 件仍只计 3 元服务费，运费按原规则预估。历史订单保留原快照，编辑时仍按原单计费依据执行。
- 配置继续统一保存，检查版本冲突、错误仓库回滚与操作日志。未批量更新客户或订单。小程序仅同步接口类型和首页占位数据，生产部署同步构建包，微信平台发布单独进行。

## 验证记录

- 修改前，Vue 实测每个场景有 7 个复选框，共享默认仍有按件输入框。旧数据在隔离 PostgreSQL 试算 12 件收取 900 分，客户与默认设置接口回显旧字段。移除旧字段后，原小程序类型检查提示缺少该字段。
- 修改后，Vue 运行时和表单测试覆盖两场景联存、继承、自定义 0 和不包邮、恢复与旧字段过滤。Chrome 使用本地模拟接口在 320、390、620、1250 像素宽度核对两张表单的排版、修改、恢复及保存请求。门户配置未设共享默认时，保存每票附加运费 3 元和每单服务费 0 元，核对请求中的金额与空继承列表。小程序通过类型检查、库存代发相关 9 项和全量 891 项测试，生产配置构建校验 36 页。
- Go 单元和 HTTP 定向测试 7 项，隔离 PostgreSQL 定向测试 14 项。覆盖带旧字段的配置不重存即可按新规则报价，12 件计 300 分，入账一次，运费预估不变，原单继续校验历史快照。另核对共享默认更新、报价失效、仓库范围、原子回滚和操作日志。
- 手册见[客户履约](../OP_MANUAL_CUSTOMER_FULFILLMENT.md)、[客户购货寄存与代发](../OP_MANUAL_CUSTOMER_STOCK_DROPSHIP.md)、[设置与审计](../OP_MANUAL_SETTINGS_AUDIT.md)。产品由 Van 验收。

使用独立编译缓存复跑，Go 常规测试 102 个包通过。合并 develop 的订单改价、员工订单列表和待出账改动后，含改价与账单的隔离库回归共 42 项通过。网页定向 118 项、全量 2,427 项及 Vite 构建通过。构建仍提示部分分包大于 500 kB。

## 复核命令

在 orderapp-remote 执行以下 Go 定向验证，数据库用例使用独立测试库的 ORDERAPP_TEST_DATABASE_URL。

```sh
go test -count=1 ./internal/application/customerfulfillment ./internal/interfaces/http/customerfulfillment -run 'Test(CalculateFulfillment|Fulfillment(FixedFee|Settings|Defaults|Fees))'
go test -p 1 -count=1 ./internal/infrastructure/postgres/customerfulfillment ./internal/infrastructure/postgres/sales -run 'Test(UnbilledProcessingWork|ProcessingChargeOptionsBeforePagination|UnbilledOptionsAndServiceSnapshotHTTP|ProcessingAccessAndSelectionHTTP|AtomicFulfillmentSettings|SharedFulfillmentDefaults|Fulfillment(SettingsPersist|SettingsHTTP|StockWeight|DefaultsAPI|OrderEdit|Edit|ProductionPriceState|PriceProtections)|PR703(RetainedSaleReserves|OnDemandRealService))'
(cd frontend-vue-shell && node --test src/lib/fulfillment-settings*.test.js src/lib/fulfillment-operations*.test.js src/lib/operation-manuals.test.js src/lib/fulfillment-full-edit-dom.test.js src/lib/fulfillment-order-edit.test.js)
(cd ../miniapp && npm run typecheck && npm test -- src/utils/stockOrderExperience.test.ts src/utils/customerStockDropship.test.ts)
```
