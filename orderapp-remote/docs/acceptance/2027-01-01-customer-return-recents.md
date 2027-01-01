# PR-882 客户选择顺序和客户视图寄件回传

Van 验收。目标为 ERP 开发环境。仅对内部员工开放，沿用现有订单权限。未对线上订单执行发货、扣库或运费确认。

## 客户下拉列表 · DEV-PR882-RECENT

1. 在顶部选择「客户」，搜索并依次选择乙、甲、乙。重新打开列表，乙排第一，甲排第二，其他客户保持原序。搜索同名客户时按联系人和电话核对。
2. 刷新后顺序保留。换员工后使用该员工自己的顺序。被阻止的切换不计为选择，停用客户不因曾选过而出现。排序记录仅保存当前浏览器下该员工选过的客户 ID。
3. 原行为将第二页的客户排在下拉前 80 项之外。新增 workspace-customer-recents.test.js 先复现再通过。Chrome 本地模拟 202 名客户，核对分页、名称与电话搜索、同名、重复选择、刷新和账号隔离。

## 回传寄件列表 · DEV-PR882-RETURN

1. 在「客户 → 订单列表 → 顺丰发货」选择顺丰寄件列表并上传。确认标题是当前客户，只显示该客户的候选和已回填订单。上传不发货。全厂共用本次文件，工厂总览仍可查完整明细。
2. 在隔离库导入四行，分别匹配甲、乙、甲乙共同收件人和无人。甲只见两行，歧义行须人工核对。重新匹配后，提交甲、乙和歧义行，只有甲的唯一匹配成功。匹配筛选覆盖甲的已回填和待处理订单。乙不能重试甲的回填。切换客户后不沿用原勾选、对话框或迟到的请求结果。
3. 使用旧格式时按备注订单号直接发货，跳过其他客户。重复上传模板文件时，仅补录当前客户相关行缺失的重量。可在操作日志中检查导入、重匹配和已确认的订单。
4. 原页面隐藏客户上传控件。原接口忽略客户参数，混合文件返回四个候选，跨客户确认成功。原重传会同时补写甲乙的重量。新增 customer-shipping-return-dom.test.js、TestShippingReturnCustomerScope、TestShippingReturnCustomerViewHTTP、TestShippingReturnCustomerReuploadPreservesOtherCustomer 及旧格式 Excel 测试覆盖这些问题。Chrome 本地模拟 1440 和 390 像素宽度核对上传和批量核对，确认时仅提交唯一可批量项。

## 验证与手册

- 本地 PostgreSQL 16 隔离库与 Go 接口定向测试 37 项通过（含子测试），覆盖寄件回传、旧格式上传、权限、跨客户与历史批次、重复确认、库存、运费及更正。执行 go test ./internal/infrastructure/postgres/customerfulfillment ./internal/interfaces/http/sales ./internal/interfaces/http/support -run 'ShippingReturn|TestOrdersShippingTrackingExcelAPI|TestParseShipmentTrackingExcel|TestShippingCorrection' -count=1 -v。
- 在 frontend-vue-shell 使用 node --test 运行客户选择、订单列表、回传及视图切换定向测试，79 项通过。scripts/verify_kferp.sh 的 changed、backend 和 frontend 均通过，含 104 个 Go 测试包、2,522 项前端测试及 Vite 构建。
- 手册入口为「客户履约手册」「订单销售手册」和「回传使用说明」。对应 docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md、docs/OP_MANUAL_WORKSPACE_MODE.md、docs/OP_MANUAL_ORDER_SALES.md 和 docs/OP_MANUAL_SHIPPING_RETURN.md。
