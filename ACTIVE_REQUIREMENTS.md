### PR-885-PROCESSING-DISPATCH-GROUPS

- 分支 codex/processing-dispatch-groups，Van 验收。未出账按代加工单展开库存代发订单，外层不重复展示。
- DEV-PR885-GROUP 关联后整组分页，保留原始费用和筛选。DEV-PR885-VIEW 加工单下查看每张代发单数量、服务费、运费和小计。
- 通过隔离库及接口定向 19 项、Go 104 个包、Vue 2,532 项、Vite 构建及 Chrome 三种宽度模拟。验证见 orderapp-remote/docs/acceptance/2027-01-01-processing-dispatch-groups.md。仅部署开发环境 ERP，保留小程序，待 Van 验收。

### PR-884-STOCK-PROCESSING-TRACE

- 分支 codex/billing-fulfillment-processing-trace，Van 验收。客户履约费用未出账中按库存代发实际出库批次追溯加工申请。
- DEV-PR884-TRACE 已出库批次到加工主单、生产子单，校验客户与商品规格。DEV-PR884-VIEW 按订单展示来源与发货明细，保留费用和勾选。
- 隔离库及接口定向 14 项、常规 Go 104 个包、Vue 2,529 项、Vite 构建及 Chrome 双宽度模拟通过。命令与手册见 orderapp-remote/docs/acceptance/2027-01-01-stock-processing-trace.md。
- 开发环境已部署 b7ad04c83（功能 6b190f253），保留原小程序。履约页、手册及 PR/DEV 接口均为 200，未登录费用接口为 401。核对两笔库存代发，分包 300 袋与 200 袋、整单 20 袋的主单与批次均吻合。备份 /opt/stacks/erp/orderapp.backup.deploy-20270101213134-b7ad04c83b3a。待 Van 验收。

### PR-883-MANUAL-FREIGHT

- 分支 codex/manual-freight-0101，Van 验收。快递单在订单详情按运单手填实际运费，核对附加费与应收后确认。
- DEV-PR883-FEE 复用实际运费入账规则，按订单、客户和运单校验首录，防止重复入账。DEV-PR883-VIEW 订单详情预览、确认和回显。
- 已通过 31 项运费定向验证（含隔离 PostgreSQL、HTTP 和子测试）、104 个 Go 测试包、2,527 项 Vue 测试、Vite 构建及本地 Chrome 双宽度模拟。目标为开发环境 ERP，保留小程序，待 Van 验收。命令及手册见 orderapp-remote/docs/acceptance/2027-01-01-manual-freight.md。

### PR-882-CUSTOMER-RETURN-RECENTS

- 分支 codex/customer-return-recents-0101，Van 验收。员工按最近选择切换客户，在当前客户下回传寄件列表。
- DEV-PR882-RECENT 客户下拉按员工最近选择排序，保留搜索和原有可见范围。DEV-PR882-RETURN 上传、匹配、核对和回填限定当前客户，保留既有发货权限和跨客户冲突校验。
- 隔离库及接口定向 37 项、常规 Go 测试 104 个包、Vue 测试 2,522 项、Vite 构建与 Chrome 模拟交互通过。见 orderapp-remote/docs/acceptance/2027-01-01-customer-return-recents.md。目标为开发环境 ERP，保留小程序，待 Van 验收。

### PR-881-LEGACY-PROCESSING-FLOW

- 分支 codex/legacy-processing-flow，Van 验收。统一旧加工申请的成品流程展示和出账前改费。
- DEV-PR881-FLOW 按原申请明细核对工单归属，整组试算、保存和记录调整。DEV-PR881-VIEW 成品工序、免费包装、修改费用与出账。
- 隔离 PostgreSQL 接口与 Go 定向 33 项、常规 Go 104 个包、Vue 2,512 项、Vite 构建及 Chrome 双宽度模拟验证通过。见 orderapp-remote/docs/acceptance/2027-01-01-legacy-processing-flow.md。目标为开发环境 ERP，保留小程序，待 Van 验收。

### PR-880-MANUAL-TRACKING

- 分支 codex/manual-tracking-weight-0101，Van 验收。已接单待发货代发快递单在详情手工回填单号。
- DEV-PR880-VIEW 恢复独立回填并保留权限及更正限制。DEV-PR880-STOCK 无库存代发的称重成品按同规格版本的实际可用克数出库。
- 隔离库定向 Go 测试及子测试 19 项、常规 Go 测试 104 个包、Vue 测试 2,506 项、Vite 构建与 Chrome 模拟回填通过。见 orderapp-remote/docs/acceptance/2027-01-01-manual-tracking.md。目标为开发环境 ERP，保留小程序，待 Van 验收。

### PR-879-PROCESSING-SPEC-MULTI

- 分支 codex/processing-spec-multi，Van 验收。代加工一条费用规则可勾选多项商品规格，发布后仍可统一维护。
- DEV-PR879-SCOPE 保存同组标识，核对重复收费、逐规格定档与通用价。DEV-PR879-VIEW 连续勾选、移除、列表和编辑回显。
- 19 项定向 Go 测试含隔离 PostgreSQL 与 HTTP、75 项定向 Vue 测试、104 个 Go 测试包、2,504 项前端测试和 Vite 构建通过。Chrome 已核对桌面与手机交互。验证命令及手册见 orderapp-remote/docs/acceptance/2026-12-31-processing-spec-multi.md。目标为开发环境 ERP，保留小程序，待 Van 验收。

### PR-878-PROCESSING-ORDERS

- 分支 codex/processing-orders-1231，Van 验收。员工订单列表显示代加工订单，支持直接复制生产信息。
- DEV-PR878-LIST 统一列表分页、查询、权限和销售金额隔离。DEV-PR878-COPY 按保存的加工信息生成生产文字。DEV-PR878-VIEW 展示代加工并隔离销售操作。
- 隔离 PostgreSQL 16、员工接口、客户权限、88 项定向 Vue 交互、104 个 Go 测试包、2,498 项 Vue 测试、Vite 构建、三种宽度 Chrome 模拟接口和手册检查通过。目标为开发环境 ERP，保留小程序。见 orderapp-remote/docs/acceptance/2026-12-31-processing-orders.md。待 Van 验收。

### PR-877-PROCESSING-BAG-SPEC

- 分支 codex/processing-bag-1231，Van 验收。排查 227g 袋装成品目标及烘焙批次试算，展示实际产品规格。
- DEV-PR877-FEE 核对适用工序、换算和计费版本，保护挂耳装盒等原有计费。DEV-PR877-VIEW 成品目标核对规格和目标单位。
- 通过 34 项定向测试（含隔离 PostgreSQL 及员工 HTTP）、104 个 Go 测试包、2,486 项 Vue 测试、Vite 构建和本地 Chrome 双宽度核对。运行 scripts/verify_kferp.sh 的 changed、backend、frontend。目标为开发环境 ERP，保留小程序。见 orderapp-remote/docs/acceptance/2026-12-31-processing-bag-spec.md。待 Van 验收。

### PR-876-MINI-BILL-NET

- 分支 codex/mini-bill-net-1231，Van 验收。小程序费用中心的应付总额按实际应付展示，省略内部调整。代发只显示应收费用及收货地址和货物名称、规格。
- DEV-PR876-API 验证客户账单接口、兼容旧版和下载隔离。DEV-PR876-VIEW 验证已付与部分收款、合并账单、库存代发及同额留厂购货。正式 ERP 发布并生成正式小程序包，微信上传由 Van 操作。
- 本地通过 901 项小程序、2,483 项 Vue、104 个 Go 测试包及小程序类型检查和构建。已核对客户接口响应和手机宽度预览。详见 orderapp-remote/docs/acceptance/2026-12-31-mini-bill-net.md。

### PR-875-PROCESSING-OUTPUTS

- 分支 codex/fulfillment-package-outputs-1231，Van 验收。客户费用未出账的加工申请要列出包装成品、规格和实际数量，包装未单独收费也能核对。
- DEV-PR875-OUTPUT 按原加工申请和已完工工单核对产出，保持原费用、筛选及出账对象。DEV-PR875-VIEW 在主行和明细区分成品与计费依据。
- 34 项定向测试含隔离 PostgreSQL 与 HTTP、104 个 Go 测试包、2,483 项 Vue 测试及 Vite 构建通过。主行、展开和预览对象已在本地 Chrome 核对。目标为开发环境 ERP，保留小程序，待 Van 验收。见 orderapp-remote/docs/acceptance/2026-12-31-processing-outputs.md。

### PR-874-ISSUED-BILL-MERGE

- 分支 codex/issued-bill-merge-1231，Van 验收。在客户履约的已出账列表勾选多张同客户履约结算单，合并为新正式账单并导出，保留每张账单的收款及冲减。
- DEV-PR874-MERGE 按原账单快照和实时余额核对，隔离不同客户。DEV-PR874-VIEW 统一勾选、确认、原单追溯和导出。
- 隔离 PostgreSQL 10 项、Vue 2,481 项及构建通过。合并后收款及撤销、再次补单、原单历史和客户下载见 orderapp-remote/docs/acceptance/2026-12-31-issued-bill-merge.md。使用 scripts/verify_kferp.sh changed、backend、frontend 验证。交付目标为开发环境 ERP，保留小程序。产品待 Van 验收。

### PR-873-STOCK-BILL-FREIGHT

- 分支 codex/bill-dispatch-details-1231，Van 验收。库存代发的费用展开和导出只展示收货地址、订单货物名称及规格，原单已计运费只收一次。
- DEV-PR873-DISPLAY 验证库存代发、现做现发、留厂、历史快照与导出。DEV-PR873-FREIGHT 验证订单运费的账单收款和撤销。
- 验证 TestStockDispatchBillDocument、TestStockDispatchBillMode、TestIssuedOrderShippingPaymentAndReversal、账单下载接口和 Vue 费用展开。目标为正式 ERP，保留微信小程序。见 orderapp-remote/docs/acceptance/2026-12-31-stock-bill-freight.md。
- 已通过独立 PostgreSQL 的 13 项账单与收款测试、2,476 项 Vue 测试及 Vite 构建。正式更正前后核对原运费、收款、分类合计和客户文件。

### PR-872-BILL-ORDER-GROUPS

- 分支 codex/bill-order-groups-1230，Van 验收。按确认的交互原型归集履约未出账及账单导出。
- DEV-PR872-LIST 按订单分页和展开、整单及逐项勾选。DEV-PR872-DOC 按订单展示客户 PDF、分享图片及 Excel，逐费核对与小计。
- 同步 develop bb32d564d 后通过 54 项 Go 定向验证，含隔离 PostgreSQL、HTTP 分页及下载。2,471 项 Vue 测试和 Vite 构建通过。已核对实际页面与导出样张。见 orderapp-remote/docs/acceptance/2026-12-30-bill-order-groups.md。
- 核验命令为 scripts/verify_kferp.sh changed、backend、frontend。目标为 develop 及开发环境 ERP，保留现有小程序。产品需求待 Van 验收。

### PR-871-SERVICE-FEE-AT-BILLING

- 分支 codex/service-fee-at-billing，Van 验收。现做现发及库存代发自动服务费随有效设置，确认出账时冻结。保护人工调整、已出账、财务处置和订单运费。
- DEV-PR871-RATE 同步暂估及旧单，DEV-PR871-ISSUE 预览校验与出账依据，DEV-PR871-VIEW 页面与手册。已在 8847c599f 上合并验证，29 项定向测试、104 个 Go 测试包、2466 项 Vue 测试与 Vite 构建通过。目标为 ERP 开发环境，保留小程序。见 orderapp-remote/docs/acceptance/2026-12-30-service-fee-at-billing.md。

### PR-870-CUSTOMER-BILL-EXPORT

- 分支 codex/customer-bill-external-1230，Van 验收。客户对账单导出省略内部手工冲减标记与金额，保留实际账务及原出账依据。
- DEV-PR870-EXPORT 核对 PDF、分享图片和 Excel。DEV-PR870-STOCK 核对已购留厂货物的库存代发、原始货权和实物批次，避免重复计价。
- 已通过 31 项定向、103 个 Go 包、2458 项前端测试和 Vite 构建。导出改动通过 #418 合并开发分支 cab6129b2。见 orderapp-remote/docs/acceptance/2026-12-30-customer-bill-export.md。
- DEV-PR870-FREIGHT 分支 codex/retained-dispatch-fixed-freight。历史库存代发只读核对，原运费固定，单票、多票和运费导入只记实际成本。验证 TestFulfillmentOrderEditConvertedSaleKeepsFreight 与 TestStockConversionKeepsOriginalFreight。正式环境仅发布导出和运费兼容两项，保留小程序。

### PR-869-ON-DEMAND-CONFIRMATION

- 分支 codex/dropship-confirm-speed-1230，Van 验收。缩短无库存代发提交到继续录单和查看新单的等待。
- DEV-PR869-QUOTE 仅在需要选择加工路线时加载选项，按绑定价表核价并在计费后读取一次订单。DEV-PR869-VIEW 无库存代发保留目录，列表与概览同时刷新。
- 验证使用隔离 PostgreSQL、真实 API、Vue 和本机浏览器。目标为 ERP 开发及生产环境，保留小程序包。生产发布以 PR-867/868 完成且运行版本与 main 一致为前提，业务验收待确认。见 orderapp-remote/docs/acceptance/2026-12-30-on-demand-confirmation.md。

### PR-868-ISSUED-BILL-A4

- 分支 codex/issued-bill-a4-1230，Van 验收。已出账账单按订单日期核对，代发可查货物，导出大字 A4 账单。
- DEV-PR868-VIEW 账单列表和明细正倒序、主行和展开明细。DEV-PR868-GOODS 代发货物来源和货款核对。DEV-PR868-EXPORT 竖版账单、保存的公章与导出顺序。
- 58 项定向测试含隔离 PostgreSQL，103 个 Go 测试包、2,456 项前端测试和 Vite 构建通过。已在桌面及窄屏验证正倒序和展开明细。目标为 develop 和开发环境 ERP，Van 业务验收待确认。验证详见 orderapp-remote/docs/acceptance/2026-12-30-issued-bill-a4.md。

### PR-867-FULFILLMENT-PROCESSING-BILLING

- 分支 codex/fulfillment-processing-billing，Van 验收。按客户在履约费用页核价、出账与查询历史，全局账单按客户汇总。
- DEV-PR867-OVERVIEW 全局概览。DEV-PR867-GROUP 按申请聚合工序。DEV-PR867-PRICE 出账前更新模板及改费留痕。DEV-PR867-BILL 客户费用页预览、出账、查账。
- 本地已通过 scripts/verify_kferp.sh 的 changed、backend、frontend-tests、frontend-build。103 个 Go 测试包、2,453 项前端测试、93 项含隔离 PostgreSQL 的定向测试通过。桌面及手机布局和账单导出已核对。额外启用数据库的销售 HTTP 全包有 83 项与基线相同的失败。目标为 develop 与开发环境 ERP，Van 业务验收待确认。详见 orderapp-remote/docs/acceptance/2026-12-30-fulfillment-processing-billing.md。

### PR-866-CUSTOMER-ORDER-HISTORY

- 分支 codex/customer-order-history-read，Van 验收。销售可查看现负责客户的历史订单，保留订单归属及原操作权限。
- DEV-PR866-SCOPE 按原订单负责人或当前客户负责人筛选列表、统计和详情。DEV-PR866-ACCESS 保护写入、文件及凭证权限。DEV-PR866-VIEW 标明客户历史订单只读并更新手册。
- 隔离 PostgreSQL 及接口 58 项通过。scripts/verify_kferp.sh 的 changed、backend、frontend-tests、frontend-build 通过，103 个 Go 测试包和 2,442 项 Vue 测试通过。小程序类型检查、899 项测试和开发构建通过。Van 业务验收待确认。详见 orderapp-remote/docs/acceptance/2026-12-30-customer-order-history.md。
- 2026-12-30 已推送功能分支并快进远端 develop 到 b920440d0。执行 `./deploy_orderapp.sh development`，当时开发服务和本地开发包均为该提交。回滚源码 `/opt/stacks/erp/orderapp.backup.deploy-20261230102459-b920440d0a99`，镜像 `kferp-orderapp-rollback:development-20261230102459-b920440d0a99`。
- 开发环境登录页及认证后网页返回 200。匿名首页经 303、302 进入网页框架，网页与员工小程序订单列表和详情 API 均返回 401。PR-866 为 review，三个 DEV 均为 done。两份手册已可读。开发包 36 页、144 个清单文件、只读标记和开发 API 校验通过。
- 2026-12-30 功能已合入远端 develop 和 main。14:54 按 Van 要求在小程序测试阶段停止本轮正式发布，正式服务和正式包均未更新，未上传微信。后续等统一安排部署。

### PR-865-PUBLIC-PRICE-LIST

- 分支 codex/public-price-list-publish，Van 验收。公共价格表按当前表发布与固定价输入优化。
- DEV-PR865-PUBLISH 等待本表试算完成并仅提交当前表，保留其他表的草稿与发布记录。DEV-PR865-CATALOG 兼容整批历史版本，录单及恢复按表保留有效报价。DEV-PR865-INPUT 固定价连续输入时避免逐键整表计算。
- Chrome 已复现并验证修复。40 项定向测试、103 个 Go 测试包、2,437 项 Vue 测试及构建通过。目标为 develop 和开发环境 ERP，Van 业务验收待确认。见 orderapp-remote/docs/acceptance/2026-12-30-public-price-list.md。

### PR-864-PENDING-PROCESSING-FEES

- 分支 codex/pending-processing-fees，Van 验收。待出账逐项核对加工费用和代发服务费，区分可出账金额与预计费用。
- DEV-PR864-LEDGER 核对加工工单计费来源与权限。DEV-PR864-FILTER 从实际账目生成费用类型及工序选项。DEV-PR864-VIEW 突出主账目，展开查看计费依据。
- 隔离 PostgreSQL 和 HTTP 定向 27 项、Vue 实际挂载、Chrome 桌面及窄屏核对通过。常规检查用 scripts/verify_kferp.sh 的 changed、backend、frontend-tests、frontend-build。见 orderapp-remote/docs/acceptance/2026-12-30-pending-processing-fees.md。目标为 develop 的 ERP 开发环境。

### PR-863-ORDER-PRICE-PRODUCTION

- 分支 codex/order-unit-price-production，Van 验收。内部员工可更正未发货、未对账无库存代发订单原行单价，已排产仅可改价，生产数量、规格和加工安排不变。
- DEV-PR863-PRICE 预览保存复核原行及收款、更新金额和操作日志。DEV-PR863-EDITOR 编辑入口及行金额联动，锁定生产相关字段。
- 29 项隔离库与接口回归、102 个 Go 测试包、2,422 项 Vue 测试、构建和 Chrome 桌面与手机宽度通过。交付目标为 develop 和开发环境 ERP，Van 业务验收待确认。命令及操作证据见 orderapp-remote/docs/acceptance/2026-12-30-order-production-price.md。

### PR-862-FULFILLMENT-ORDER-PLANNING

- 分支 codex/fulfillment-order-planning，Van 验收。ERP 履约接单时库存只提示缺口，齐料和缺料均不自动生成生产批次、工单或物料预留。由生产计划复核并明确安排，兼容原待补料记录。
- DEV-PR862-ORDER 分离履约下单和生产安排，保留配方、报价和权限校验。DEV-PR862-PLAN 生产计划核料、按可做量安排并防重复。DEV-PR862-VIEW 更新履约和生产入口及操作手册。
- 已通过常规 Go、Vue 测试和构建，另用隔离库与浏览器验证。目标为 develop 的 ERP 开发环境，生产与小程序不发布。详见 orderapp-remote/docs/acceptance/2026-12-30-fulfillment-order-planning.md。

### PR-861-FULFILLMENT-FIXED-FEE

- 分支 codex/fulfillment-fixed-fee，按 Van 追加要求，与最新 develop 合并后同步 main 并发布生产环境，业务验收由 Van 确认。
- DEV-PR861-FORM 库存代发和现做现发直接改值，保留未改字段继承和全部恢复默认。DEV-PR861-FEE 客户和共享默认移除按包装件服务费，新单只按每单固定费计算，保留历史快照。
- Go 单元及 HTTP 7 项、隔离数据库及相关订单回归 42 项、常规 102 个 Go 测试包，Vue 2,427 项及构建、Chrome 四种宽度、小程序类型检查及 891 项、生产配置 36 页包校验通过。微信不上传或发布。见 orderapp-remote/docs/acceptance/2026-12-30-fulfillment-fixed-fee.md。

### PR-860-PENDING-PROCESSING

- 分支 codex/pending-processing-discovery，Van 验收。在生产计划与生产流程的选需求页查询已提交但缺料未安排的客户加工母单，单独列出未安排数量及上次核料缺口，防止误排。
- DEV-PR860-QUERY 按权限、客户与日期查询待补料母单，不生成排产需求。DEV-PR860-VIEW 支持 PJ 编号搜索、原单核料入口和返回生产计划。
- 验证方法及交付范围见 orderapp-remote/docs/acceptance/2026-12-30-pending-processing.md。

### PR-859-PIECE-WEIGHT-START

- 分支 codex/packaging-kg-start-balance，Van 验收。首道按件报工的包装任务使用本工位分配的产出数量确认开工，实领原料仍按冻结 BOM 结转。
- DEV-PR859-QTY 统一包装开工与完成的数量单位。DEV-PR859-LEDGER 验证投入余额、超额拦截与重复报工。
- 验证方法及交付范围见 orderapp-remote/docs/acceptance/2026-12-30-piece-weight-start.md。

### PR-858-PROCESSING-PLAN-GUARD

- 分支 codex/processing-plan-reservation-guard，Van 验收。仅本地修复和隔离验证，生产计划及已确认调拨不变，线上处置另行确认。
- DEV-PR858-DEMAND 按申请明细识别已排任务，保留同规格其他需求。DEV-PR858-BIND 校验创建、提交、取消与重排的计划、工单和预留归属。DEV-PR858-STOCK 防止冲突任务借用预留或调拨。
- 隔离数据库和 HTTP 核心回归 10 项、Go 默认 102 个测试包、手册入口 4 项通过。扩大回归 62/63，普通订单并发偶发 409 在基线同样出现。验证记录及其他基线问题见 orderapp-remote/docs/acceptance/2026-12-29-processing-plan-guard.md。

### PR-857-PROCESSING-SPEC-SEARCH

- 分支 codex/processing-fee-spec-search，仅在隔离工作区修改及验证。Van 验收。线上只读核对规格，不配置价格、不发布模板。
- DEV-PR857-OPTIONS 补充商品归属和费用模板关联信息，保留全部有效规格。DEV-PR857-SEARCH 支持逐规则搜索，关联客户优先，保留通用价、历史选择与发布校验。
- 定向 Go 17 项含隔离 PostgreSQL 和 HTTP、Vue 定向 54 项、Go 默认 102 个测试包、Vue 全量 2406 项、Vite 构建和本地 Chrome 四种宽度通过。未合并、未部署。命令和证据见 orderapp-remote/docs/acceptance/2026-12-29-processing-spec-search.md。

### PR-856-PROCESSING-BATCHES

- 分支 codex/daya-box-price-1229。客户按成品规格提交，按已发布 BOM 逐层抵扣可用库存并安排缺口工序。缺料可分批，组合价按实际新制占比分摊。按商品锁定阶梯单价，按实际产出与耗用结算。履约平台和小程序同步。Van 验收。
- DEV-PR856-BOM 按真实规格、货主和可用量展开配方并复核报价。DEV-PR856-BATCH 预订可用量、齐料分批与前道生产衔接。DEV-PR856-FEE 工序、组合价、厂供用料与分批锁价结算。DEV-PR856-PORTAL 员工履约台与小程序试算、批次和进度。
- 交付范围为 develop、main 及生产，达雅 V5 保持不变，正式费率由 Van 另行配置。验收命令和证据见 orderapp-remote/docs/acceptance/2026-12-29-processing-batches.md。Go 102 个测试包、Vue 2401 项和构建、小程序 890 项和类型检查通过，隔离数据库验证生产至出账，Chrome 使用本地模拟数据验收。合并与生产部署以远端提交和发布记录为准，微信发布和业务验收单独确认。

### PR-854-MINI-PROCESSING-FIXES

- 分支 codex/daya-mini-fixes，目标 develop 和开发环境。Van 验收。处理代加工小程序检查第 2 至 10 项，保留现有豆袋价格设置。
- DEV-PR854-SUPPLY 说明半成品的前道加工、实物抵扣和已占用量。DEV-PR854-PROGRESS 区分留厂入库和物流，工单显示仓库、工序和计量单位。DEV-PR854-STOCK 识别包材和代发商品分类，逐规格区分现货和预订。DEV-PR854-DRAFT 隔离新增与编辑地址，继续下单前保护已有草稿。DEV-PR854-REPORT 重置日期并确保报表下载与查询一致。
- 小程序 879 项、类型检查、36 页微信开发构建、网页 2363 项和构建、Go 102 个测试包通过。隔离 PostgreSQL 及小程序接口通过，见 orderapp-remote/docs/acceptance/2026-12-29-mini-processing-fixes.md。待合并与部署开发环境。

### PR-855-SPEC-PACKAGING-WAREHOUSE

- 分支 codex/spec-packaging-warehouse-1229，目标 develop 和开发环境 ERP。Van 业务验收。
- DEV-PR855-OPTIONS 根据模板归属查可选仓库、仓内物料和已发布商品规格。DEV-PR855-PICKER 取消类型下拉，选仓后逐行直选对象，保留不按仓查档案的用法。
- 隔离 PostgreSQL、实际 HTTP 发布和回读、权限及本地 Chrome 模拟建品通过。scripts/verify_kferp.sh changed、backend（102 个测试包）、frontend（2374 项及构建）通过。详见 orderapp-remote/docs/acceptance/2026-12-29-spec-packaging-warehouse.md。待合并和开发部署。

### PR-853-BOM-SPEC-MOVE

- 分支 codex/bom-spec-move，目标 develop 和开发环境 ERP。Codex 开发，Van 验收。
- DEV-PR853-MOVE 在新建和编辑商品 BOM 草稿时，每个规格可上移或下移一位，首尾和只读状态受保护。DEV-PR853-ORDER 保存后按新顺序展示，保留默认规格、条码和对应配方。
- 隔离 PostgreSQL 回读、5 项接口、103 项 BOM 与手册、Vue 全量 2383 项及 Vite 构建通过。Chrome 已检查新建、编辑、保存及 320 到 1440 像素宽度。scripts/verify_kferp.sh changed、backend（102 个测试包）、frontend-build 均通过。合并请求 #415 待合并及开发环境 ERP 部署。详见 orderapp-remote/docs/acceptance/2026-12-29-bom-spec-move.md。

### PR-851-BOM-SPEC-TAB-REMOVE

- 分支 codex/bom-spec-tab-remove，目标 develop 及开发环境 ERP，Van 验收。
- DEV-PR851-TABS 按标签直接移除对应规格，保留至少一个及唯一默认规格。DEV-PR851-FORM 精简规格组表单，保留已有条码和排序。
- Vue 2367 项和构建、Node 20.20.2 定向 87 项、Go 默认测试 102 包、草稿保存接口、隔离 PostgreSQL 3 项和 Chrome 五种宽度验证通过。手册及复查命令见 orderapp-remote/docs/acceptance/2026-12-29-bom-spec-tab-remove.md。待合并及开发部署。

### PR-850-RETAIL-CUSTOMER-DEFAULTS

- 分支 codex/retail-customer-defaults-1229，目标 develop 与开发环境。Codex 开发，Van 验收。
- DEV-PR850-NAME 新建零售客户时按收件人填写可编辑的客户名称。DEV-PR850-DEFAULTS 来源优先微信，负责人默认当前员工。
- 小程序 844 项、类型检查、36 页构建，网页 2363 项与构建，Go 102 个测试包和单独 16 项接口、权限、操作日志等验证通过。验收记录见 orderapp-remote/docs/acceptance/2026-12-29-retail-customer-defaults.md。待合并和开发部署。

### PR-849-SPEC-PACKAGING-BY-CUSTOMER

- 分支 codex/bom-spec-customer-1229，目标 develop 及开发环境 ERP。Van 业务验收。
- DEV-PR849-SCOPE 按归属管理模板及校验。DEV-PR849-CREATOR 创建器按客户选用与新建。DEV-PR849-NAME 统一模板名称和手册，计价选择区分归属。
- 隔离 PostgreSQL、HTTP、Chrome 模拟建品和模板往返通过。scripts/verify_kferp.sh changed、backend（102 个测试包）、frontend（2363 项及构建）通过。记录见 orderapp-remote/docs/acceptance/2026-12-29-spec-packaging-by-customer.md。已由 #408 合入 develop 的 b80b42591，已随开发版本 732b2044c 发布并通过只读检查。

### PR-848-MINI-PROCESSING-NAV

- codex/daya-mini-nav → develop → 开发环境。Van 验收。
- DEV-PR848-CONTEXT 核对当前代加工客户是否绑定适用的价格表。DEV-PR848-NAV 无表时隐藏底部价格表，核对首页说明、兼营客户与切换客户。
- 隔离 PostgreSQL 与小程序接口通过。小程序 838 项、类型检查、开发构建，网页 2348 项、构建及 Go 102 个测试包通过。详见 orderapp-remote/docs/acceptance/2026-12-29-mini-processing-nav.md。待合并及开发部署，未发布微信。

### PR-847-MOBILE-BILL-DETAIL

- codex/bill-mobile-1229 → develop → 开发环境。Van 验收。
- DEV-PR847-ADDRESS 核对留厂库存、普通寄送及历史快照。DEV-PR847-TABLE 将网页和小程序每笔费用分两行。DEV-PR847-EXPORT 放大账单和分享图文字，在表内核对订单、收货地址和物流。
- 已验证隔离数据库、接口、手机宽度、文档分页和公章。Go 102 包、网页 2348 项、小程序 835 项和开发构建通过。待合并及开发环境部署。命令与证据见 orderapp-remote/docs/acceptance/2026-12-29-mobile-bill-detail.md。

### PR-846-CUSTOMER-UPSTREAM

- codex/customer-upstream → develop → 开发环境 ERP。Van 验收。
- DEV-PR846-PLAN 关闭独立备货的预览和新建，保留历史和按订单生产。DEV-PR846-SUPPLY 按实际货主、可用量和已发布配方折算客供原料。DEV-PR846-WORK 生成前道工单并匹配工位，后道等待产出。DEV-PR846-VIEW 说明原料需求和前道加工数量。
- 隔离 PostgreSQL 客户加工接口、自动排产、调拨、开工、成品入库通过。Vue 2347 项与 Vite 构建通过，Go 全量 102 个测试包通过。额外生产回归 75/76，旧选仓用例在基线上同样失败。
- 详见 orderapp-remote/docs/acceptance/2026-12-29-customer-upstream.md。待合并及开发环境 ERP 部署，保留小程序。

### PR-845-CREATOR-CUSTOMER-MATERIAL

- 分支 codex/creator-customer-roast，目标 develop 与开发环境 ERP，Van 验收。
- DEV-PR845-REUSE 从本客户已有来料继续加工，跳过该物料的上游，核对货主与预览快照。DEV-PR845-VIEW 运行页区分客户送料和自制来源。
- 隔离 PostgreSQL 与建品接口等 86 项通过。scripts/verify_kferp.sh changed、backend、frontend 通过，Go 102 个测试包，Vue 2345 项及 Vite 构建。
- 记录见 orderapp-remote/docs/acceptance/2026-12-29-creator-customer-material.md。待合并与部署开发环境 ERP，保留小程序。

### PR-844-FACTORY-CUSTOMER-INVENTORY

- codex/factory-customer-inventory → develop → 开发环境 ERP。Van 验收。
- DEV-PR844-VIEW 从客户履约库存移除来料和托管调整，保留查询、明细和履约业务。
- DEV-PR844-STOCK 工厂「库存作业 → 库存单据」并列放置客户来料入库和调整库存，核对货主、权限、操作日志。
- 已整合 develop 的客户视图，保留客户单据筛选和只读明细。通过 scripts/verify_kferp.sh changed、backend 和 frontend-build，含 Go 102 个测试包、Vite 构建。Vue 定向 75 项、全量 2,337 项、隔离 PostgreSQL 和 API 等定向 11 项、本地 Chrome 桌面和窄屏模拟通过。
- 详见 orderapp-remote/docs/acceptance/2026-12-28-factory-customer-inventory.md。待合并与开发环境 ERP 部署，保留小程序。

### PR-842-PROCESSING-TEMPLATE-LIST

- 分支 codex/processing-template-list-1228，开发 Codex，验收 Van。目标 develop 与开发环境 ERP。
- DEV-PR842-LIST 模板列表与规则展开。DEV-PR842-DIALOG 新增和编辑弹窗、校验及发布后刷新。
- 已同步 develop 的工厂库存作业，scripts/verify_kferp.sh changed、backend、frontend 通过。Go 102 个测试包、Vue 2344 项、Vite 构建、隔离数据库和接口回归 20 项、Chrome 桌面和手机模拟通过。
- 生产手册与财务手册已更新。见 orderapp-remote/docs/acceptance/2026-12-29-processing-template-list.md。待合并与部署开发环境 ERP，保留小程序。

### PR-841-OWNER-VIEW

- 分支 codex/owner-view-1228，开发 Codex，验收 Van。目标 develop 与开发环境。
- DEV-PR841-PICKER 商品建档、复制、物料、BOM 及创建器归属直接搜索，按选中的客户编号提交。DEV-PR841-VIEW 菜单、视图切换和客户业务过滤。DEV-PR841-STOCK 库存与批次。DEV-PR841-PRODUCTION 生产业务归属。
- 已整合 develop 的 BOM 新建抽屉与草稿反馈。Go 102 个测试包、Vue 2,335 项、Vite 构建、隔离数据库与浏览器模拟通过。额外旧样品转单用例受物流重量与运费协议影响，未修改转单流程。
- 验收记录见 orderapp-remote/docs/acceptance/2026-12-28-owner-view.md。待合并并部署开发环境 ERP，保留小程序。

### PR-840-BILL-ORDER-DATE

- 分支 codex/bill-order-date-1228，目标 develop 及开发环境，Van 验收。
- DEV-PR840-SOURCE 核对客户归属和原订单日期，使未出账筛选、预览和出账期间一致，验证旧预览失效及历史快照。
- DEV-PR840-DISPLAY 客户履约费用列表、出账预览、账单详情及 Excel、PDF、图片使用订单日期。
- scripts/verify_kferp.sh changed、backend、frontend，Go 102 个测试包、Vue 2,274 项及构建，隔离数据库与日期、出账、导出等相关回归 59 项通过。
- 已核对桌面和手机视口，Excel、PDF 和图片。见 orderapp-remote/docs/acceptance/2026-12-28-bill-order-date.md。待合并及开发环境 ERP 部署，未操作真实账单。

### PR-839-ORDER-DETAIL-DATE

- 分支 codex/order-detail-date-1228，目标 develop 和开发环境，Van 验收。
- DEV-PR839-DATE 单独更正订单日期，保留单据日期、履约和费用，校验对账状态及月份。DEV-PR839-DRAWER 精简详情、合并快递信息、常用操作置顶。
- Go 102 个测试包、隔离数据库与接口回归 37 项、Vue 2,272 项、Vite 构建及桌面和手机模拟检查通过。
- 手册及验收记录见 orderapp-remote/docs/acceptance/2026-12-28-order-detail-date.md。待合并并部署开发环境 ERP，未修改真实订单。

### PR-838-DIRECT-SHIP-CURRENT-RETURN

- 分支 codex/ship-current-return-1228。目标 develop / 开发环境，Van 验收。
- DEV-PR838-WAREHOUSE 代发订单展示所绑仓库真实名称及虚拟仓标识和代号。DEV-PR838-CURRENT 最新成功回传决定运单匹配、重匹配与发货确认范围。DEV-PR838-PICKER 订单和核对弹窗仅处理本次回传。
- 合并 PR-837 后全量 Go 102 个测试包、隔离数据库与接口定向 47 项、Vue 2,269 项、Vite 构建及桌面和手机模拟通过。
- 操作手册与验收记录见 orderapp-remote/docs/acceptance/2026-12-28-current-shipping-return.md。待合并并部署开发环境 ERP，未处理真实订单。

### PR-837-SHIPPING-CORRECTION

- 分支 codex/order-shipping-correction，开发环境，Van 验收。
- DEV-PR837-RETURN 核对单票回填来源、费用状态和订单版本，解除错误关联并记录操作。DEV-PR837-RECIPIENT 从订单详情更正本单收件信息，支持重新选择运单。
- scripts/verify_kferp.sh changed、backend、frontend 通过。Go 102 包，Vue 2,260 项及构建。隔离 PostgreSQL 及接口定向回归 28 项通过，桌面和手机 Chrome 模拟通过。
- 证据见 orderapp-remote/docs/acceptance/2026-12-28-shipping-correction.md。待合入 develop 后仅部署开发环境 ERP，未操作生产订单。

### PR-836-STOCK-ADJUST-WAREHOUSE

- 分支 codex/stock-adjust-warehouse-1228，目标 develop 及开发环境，Van 验收。
- DEV-PR836-SCOPE 按类型、仓库加载盘点对象并在提交时核对库存归属。DEV-PR836-BALANCE 按对象和规格显示当前库存，切换仓库清空上次选择。
- scripts/verify_kferp.sh changed、backend、frontend 通过。Go 102 包、Vue 2,257 项及构建、隔离 PostgreSQL 库存三包 199 项、Chrome 模拟桌面与手机通过。
- 验收见 orderapp-remote/docs/acceptance/2026-12-28-stock-adjust-warehouse.md。待合入 develop 和部署开发环境。

### PR-835-MATERIAL-CUSTOMER-DEFAULT

- 分支 codex/material-customer-default-1228，Van 验收。目标 develop、main 和生产 ERP。
- DEV-PR835-SOURCE 在物料档案就地选择默认物料分组或客户目录，保留已有归类并记录操作。DEV-PR835-ASSIGN 校验归属、物料模板与客户节点，统一列表、新建、复制和移动。
- scripts/verify_kferp.sh changed、backend、frontend 均通过。Go 102 个有测试的包、Vue 2255 项及构建、9 个定向接口和日志用例、Chrome 模拟桌面和手机交互通过。额外数据库整包的两项半成品历史失败在 46dc10baa 复现。
- 手册与验证证据见 orderapp-remote/docs/acceptance/2026-12-28-material-customer-default.md。待合并后以 KFERP_ERP_ONLY=1 ./deploy_orderapp.sh production 发布。

### PR-834-FINISHED-ADJUSTMENT

- 分支 codex/stock-adjust-owner-1228，目标 develop / 开发环境，Van 验收。
- DEV-PR834-SELECT 成品选择使用商品目录和当前 BOM 规格。DEV-PR834-OWNER 按仓库核对成品货主、批次、调整流水及操作日志。
- `scripts/verify_kferp.sh changed`、`backend`、`frontend` 通过。Go 102 包，Vue 2,251 项及构建，库存三包隔离 PostgreSQL 195 项通过。Chrome 桌面和手机使用模拟接口验证。
- 验收和另两项旧库存接口既有失败见 orderapp-remote/docs/acceptance/2026-12-28-finished-adjustment.md。
- [#392](https://github.com/Backstage2539/KFerp/pull/392) 已合并。2026-12-28 20:28 以 `KFERP_ERP_ONLY=1 ./deploy_orderapp.sh development` 部署 `origin/develop d2d147ceda71eb589ea17ccd8a8b479ccbe95ca9`。小程序开发包保留 `ade9fd71f`。未发布正式环境，未更改真实库存。
- 开发环境未登录根路径 303、登录页 200、未认证仓库接口 401。已授权盘点入口、商品目录、仓库接口均 200。PR/DEV 三条可查，操作手册与运行文件已核对。StockOperationsView-C6Owpckr.js 在本地、服务器、容器、外网 SHA-256 均为 `81346ddbab9fb1da36564505c18239c9ecbbeea3d1cc97de68e3a190499481a0`。
- 开发环境回退源码 `/opt/stacks/erp/orderapp.backup.deploy-20261228201539-d2d147ceda71`，原镜像 `kferp-orderapp-rollback:development-20261228201539-d2d147ceda71`。待 Van 业务验收。
- 正式发布准备使用 codex/reconcile-main-1228 对齐历史。已核对正式分支的 PR-832 与开发分支内容一致，随完整 develop 一起发布 PR-831、PR-833、PR-834，微信正式包需单独上传、审核和发布。

### PR-833-REMOVE-PRODUCTION-MINIMUM

- 分支 codex/remove-production-minimum，目标 develop 及开发环境，Van 验收。
- DEV-PR833-STATION 工位和接口，DEV-PR833-ROAST ERP 及小程序工单，DEV-PR833-PLAN 排产与实产调整。
- 默认 Go 102 包、Vue 2,246 项、小程序 834 项及构建通过。隔离库扩展测试 63 项通过、6 项既有失败在 6867c4ad1 复现。Chrome 组件预览检查 14 kg 分配和工位设置。
- 验证命令、手册及证据见 orderapp-remote/docs/acceptance/2026-12-28-remove-production-minimum.md。待合并 develop 并执行开发部署，未发布生产或微信。

### PR-832-PRODUCTION-CREDIT

- 分支 codex/production-credit-1228，目标 develop / 开发环境，Van 验收。
- DEV-PR832-PLAN 核对排产需求与同版本实物。DEV-PR832-CREDIT 共享完工按剩余量分摊。DEV-PR832-SHIP 历史核查与顺丰发货校验。
- 变更检查、默认 Go 门禁、Vue 2,245 项与构建、隔离 PostgreSQL 及 HTTP 37 项、三种视口和历史只读复核。扩展 PostgreSQL 的 6 个基线用例另列。
- 证据见 orderapp-remote/docs/acceptance/2026-12-28-production-credit.md。待合入 develop 并部署开发环境。

### PR-831-ADMIN-CUSTOMER-DELEGATION

- 分支 codex/admin-customer-delegation-1228，目标 develop / 开发环境，Van 验收。
- DEV-PR831-AUTH 管理员可代办所有启用门户的有效客户，普通员工仅本人负责的客户。DEV-PR831-ENTRY 小程序入口提示与手册。
- 变更检查、Go 后端、Vue 2,243 项及构建、小程序 834 项、隔离 PostgreSQL 专项 5 项均通过。覆盖目录、进入、逐请求授权、撤权、客户隔离、操作日志和旧会话。
- 证据见 orderapp-remote/docs/acceptance/2026-12-28-admin-customer-delegation.md。待合入 develop 并部署开发环境。

### PR-830-CUSTOMER-DELEGATION

- 分支 codex/customer-delegation-1227，目标 develop / 开发环境，Van 验收。
- DEV-PR830-PRICE 无库存代发阶梯报价与提示。DEV-PR830-ACT 客户负责人代客操作、权限与日志。DEV-PR830-GOODS 小程序可用商品弹窗。
- 验证 scripts/verify_kferp.sh changed、backend、frontend，隔离 PostgreSQL 专项 9 项通过。Vue 2,243 项、小程序 833 项通过，类型检查与开发构建通过。浏览器使用隔离数据核对 390 × 844 弹窗。另有 3 项旧测试数据在基线也未通过。
- 证据见 orderapp-remote/docs/acceptance/2026-12-27-customer-delegation.md。待合入 develop 并部署开发环境，未改生产数据，微信上传和业务验收待确认。

### PR-829-SF-REVIEW

- 分支 `codex/sf-review-1227`，基于 develop 82b0848a2，目标开发环境，Van 验收。
- DEV-PR829-MATCH 按寄件下单日期匹配。DEV-PR829-CONFIRM 批量逐单复查。DEV-PR829-REVIEW 订单与快递收件资料对照。
- 已验证。运行 `scripts/verify_kferp.sh changed`、`backend`、`frontend`。隔离 PostgreSQL 14 项通过，Vue 界面用 120 条模拟运单验证跨页选择和逐单结果。手册见 OP_MANUAL_SHIPPING_RETURN.md，证据见 docs/acceptance/2026-12-27-sf-review.md。
- #385 已合入 develop 并上线 main 19d54d91d。DEV-PR829-FIFO 修复分支 `codex/sf-return-fifo-1227`。隔离 PostgreSQL 测试和历史快照重放覆盖原订单版本选批、缺货提示、逐单提交和幂等。仅核验生产数据，未代为发货。详见 docs/acceptance/2026-12-27-sf-review.md。

### PR-828-ORDER-DETAIL-PERF

- 分支 `codex/order-detail-perf-1227`，目标 develop / 开发环境，Van 验收。
- DEV-PR828-DETAIL 两处展开订单与收件信息，DEV-PR828-PERF 列表分页和详情按需读取，DEV-PR828-BILL 代发账单状态及行色。
- `scripts/verify_kferp.sh changed`、`backend`、`frontend` 通过，Vue 2,237 项及构建通过。隔离 PostgreSQL 列表、详情、结账和权限共 24 项通过。Chrome 使用模拟订单验证桌面与手机布局，未改动业务记录。
- 隔离库 1,004 单每页 20 笔，三次 ListOrders 中位数 2.99 秒降到 39 毫秒。五行商品、258 个规格的明细查询由 51 次降为 11 次，响应由 113,419 字节降为 10,929 字节，商品与收件快照相同。
- 扩展测试 7 项在基线上也失败，涉及旧履约筛选预期、测试库缺表或缺列、无效历史规格。未扩大权限或改动写入规则。本次发布范围仅限开发环境。
- 第一轮 #383 已合入 develop 6e63dc75d。开发服务器两处页面文件与运行容器一致，订单与履约入口核对同一客户的 5 笔库存代发状态一致。10 笔首屏接口三次中位数 9.99 秒降至 1.39 秒，轻量详情 0.37 秒降至 0.12 秒。回退源码位于 `/opt/stacks/erp/orderapp.backup.deploy-20261227132847-6e63dc75df09`。
- DEV-PR828-PERF 后续分支 `codex/order-progress-perf-1227`。开发库对同一页的履约进度只读查询耗时 1,339 毫秒，关闭本次查询的即时编译后约 6 毫秒。验证 TestOrderProgressJITScopePostgres 的单连接复用、空页、异常回滚及会话级设置不变。

### PR-827-ORDER-PROOF-SEARCH-FILTERS

- 分支 `codex/order-proof-search-filters`，目标开发环境，Van 验收。DEV-PR827-PROOF 订单凭证预览及访问范围，DEV-PR827-SEARCH 收件信息和金额搜索，DEV-PR827-FILTER 员工小程序组合筛选。
- 本地 `scripts/verify_kferp.sh backend`、隔离 PostgreSQL 销售包 199 项、凭证和列表接口、ERP 2225 项、小程序合并后 816 项、两端构建及小程序类型检查通过。Chrome 与微信开发者工具通过模拟订单验证列表、详情、筛选和预览，微信下载和预览回调使用模拟数据。真实账号、真机和业务验收待确认。
- 扩展检查中两个内部履约订单旧绑定测试在原版也失败，涉及历史客户工作台和停用登录绑定。保留现有履约范围。手册见订单销售、员工小程序及财务管理。按开发环境流程交付，未申请正式发布。

### PR-826-GREEN-DISPLAY-RENUMBER

- 分支 `codex/green-display-renumber`，目标开发环境，Van 验收。DEV-PR826-DISPLAY 分类展示策略与继承。DEV-PR826-NUMBER 手动修改和按规则重新生成批次号、引用与历史。
- Go 全量、隔离 PostgreSQL 相关三包 279 项、小程序 802 项、类型检查、构建、36 页产物和 ERP 构建通过。微信开发者工具模拟数据验证分类继承、自定义覆盖、手动改号、按规则重发、发号明细和两次更正记录。待 Van 业务验收。

### PR-825-GREEN-STAGE-SUM

- 分支 `codex/green-stage-sum`，开发环境，Van 验收。DEV-PR825-QUERY 统一批次列表与全量汇总条件，DEV-PR825-UI 当前状态、时间区间及数字求和。
- Go 全量测试通过，隔离 PostgreSQL 相关三包 272 项通过，覆盖状态回退、跨页精确求和、区间边界、权限与外部台账隔离。小程序 791 项、类型检查、构建和 36 页产物校验通过。微信开发者工具用模拟数据验证发酵和日期区间组合筛选，首屏 10 条，12 条匹配中有 11 条填写鲜果数量，合计 1324 kg。真实业务验收待 Van 确认。

### PR-824-ORDER-FINANCE-RECONCILIATION

- DEV-PR824-STARTUP 修复开发环境启动时历史代发重算与月结保护冲突。隔离 PostgreSQL 重现 SQLSTATE P0001 后验证三条回填路径，保留财务保护，跳过已锁定订单。核对过连续两次启动、单据日期为空和已有待处理更正的历史单。
- 分支 `codex/order-finance-reconciliation-1227`，目标开发环境，待 Van 验收。DEV-PR824-ORDER 对账前整单编辑，DEV-PR824-REVIEW 财务核实与更正，DEV-PR824-UI 员工小程序和 ERP。
- Go 全量测试通过，隔离 PostgreSQL 销售包 194 项通过，HTTP 覆盖包邮、拒绝与重新申请、复核、月结保护及独立调整。ERP 2217 项、小程序 779 项测试及两端构建通过。Chrome 和微信开发者工具以模拟单核对 106 元改 100 元。手册已同步，真实业务验收待 Van 确认。

### PR-822-GREEN-DATE-DIMENSIONS

- 分支 `codex/green-date-dimensions`，目标开发环境，验收人 Van。
- DEV-PR822-DATE 支持时间维度的设置、日期录入、批次详情和按日筛选。验证覆盖旧鲜果日期、快捷筛选及组合条件。
- 小程序 769 项测试、类型检查、36 页开发构建、Go 全量和隔离 PostgreSQL 的 268 项用例通过。ERP 手册测试与前端构建通过。微信开发者工具用模拟批次核对按指定日期筛出一条记录、选闰日并保存批次。真机业务验收待 Van 确认。

### PR-821-MINIAPP-ORDER-EDIT

- 分支 `codex/employee-order-edit-freight-1226`，目标开发环境，Van 验收。
- DEV-PR821-COPY 员工复制订单详情带已保存订单备注。DEV-PR821-FREIGHT 编辑补选包邮及金额回显。DEV-PR821-EDIT 一次进入完整编辑页和窄屏操作区。
- 开发验证通过。Go 全量、复制接口和隔离 PostgreSQL 运费测试、Vue 测试与构建、小程序测试与类型检查、微信 36 页构建通过。手册见 orderapp-remote/docs/OP_MANUAL_MINIAPP_EMPLOYEE_ERP.md。
- 微信开发者工具模拟订单复现了旧版点击保存时付款凭证校验异常。修复后从详情点一次进入完整表单，补选包邮，应收从 61.10 元变为 53 元，提交请求保留原行、规格和单价。独立数据库测试保存重开核对金额，过期报价被拒绝。真机与业务验收待确认，未发布微信正式版。

### PR-818-GREEN-QUICK-TOOLBAR

- 分支 `codex/green-quick-toolbar`，目标开发环境。DEV-PR818-QUICK，管理员按台账配置快捷筛选，DEV-PR818-LIST，生豆首页查询和管理。Van 验收。
- 开发验证通过，目标为 develop 开发栈。小程序类型检查、752 项 Vitest、开发构建与 36 页产物校验通过。Go 全量测试通过，隔离 PostgreSQL 的生豆业务、仓储和小程序接口测试共 261 项通过。ERP 构建及手册测试通过。
- 微信开发者工具使用模拟数据核对首页与设置样式、品种筛选、扫码 0001、最近更新排序和农户上移后保存。真机扫码、窄屏操作及业务验收待确认。手册见 orderapp-remote/docs/OP_MANUAL_GREEN_BATCHES.md。

### PR-817-GREEN-MILESTONES

- 分支 `codex/green-milestones`，DEV-PR817-MILESTONES。分类顺序、跨分类拖动和按本批次实填内容计算的里程碑。目标开发环境，验收人 Van。
- 验证通过 `scripts/verify_kferp.sh` 的 changed、backend、frontend-build，隔离 PostgreSQL 与 HTTP，小程序 728 项测试、类型检查、开发构建和 36 页微信产物校验。
- 微信开发者工具使用模拟批次，验证了把晒架拖入空分类、分类上移、里程碑重算和进度线上左滑展开、右滑收起。真机长按拖动与跨屏滚动待验收。

### PR-816-CUSTOMER-STOCK-PHYSICAL-PENDING

- 分支 `codex/customer-stock-physical-and-pending`，目标开发环境，业务验收人 Van。
- DEV-PR816-INVENTORY 实物与购货待入库分开；DEV-PR816-RECEIPT 分批实收和预订分配；DEV-PR816-TRANSFER 同货主生豆改记原料、重试与撤销；DEV-PR816-UI 两端查看和直接代发。

- 回归覆盖 20 个一磅规格提前代发、两次实收、60 kg 客户生豆整转及分转、重试、撤销与商品创建器检索。[验收用例](orderapp-remote/docs/acceptance/2026-12-25-customer-stock-transfer.md)

### PR-815-GREEN-NOTES-PHOTOS

- 分支 `codex/green-notes-photos`，DEV-PR815-NOTES-PHOTOS。生豆备注、图片多选、列表更新时间、十个展示维度及编号维度选择页，开发环境验收人 Van。
- 验证覆盖 Go、隔离 PostgreSQL、HTTP、小程序全量测试和微信开发者工具模拟相册与上传的编辑流程。真机相册及拍照待验收。

### PR-814-GREEN-RACK-QR

- 分支 `codex/green-rack-qr`。DEV-PR814-RACK-SCAN：晒架扫码录入、候选事务保存和精确筛选。
- 验证：Go 全量、隔离 PostgreSQL、扫码设置 API、小程序 708 项测试及构建。开发者工具以模拟扫码结果验证实际列表筛选和多选卡片追加。部署目标为开发环境，真实贴纸和手机相机待 Van 验收。

### PR-813-GREEN-EXTERNAL-LEDGERS

- Branch: codex/green-external-ledgers
- DEV-PR813-LEDGERS：外部身份与台账隔离、多选编号、分页筛选及工作簿。
- 验证：Go 数据库与 HTTP 测试、小程序交互测试及编译、ERP 前端构建。
- 验收人：Van；业务验收待确认。

### PR-800-INTERMEDIATE-SUPPLY

- 分支 `codex/pp37-intermediate-supply`，目标开发环境，验收人 Van。
- DEV-PR800-01 自制中间产物数量、草稿前道供应复核。
- DEV-PR800-02 前道实际少产后的计划内确认补产。
- 验证通过：190 袋净重、历史草稿校正、补产并发重试、货权隔离、商品半成品和库存变化重核。桌面 1440 px、手机 390 px 已验证交互，待 Van 在开发环境验收。

## PR-797 客户工序图文备注

分支 `codex/customer-operation-notes`，验收人 Van。DEV-PR797-01 客户档案图文原子保存与权限。DEV-PR797-02 工位、合并开工及工单历史。数据库与 HTTP 验证见 `TestCustomerOperationNotesAcrossArchiveAndWorkstation`，手册见 `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`。

### PR-795-PLAN-TRANSFER-RETURN

- 分支 `codex/plan-transfer-return`，目标开发环境，验收人 Van。
- DEV-PR795-01 从备料行打开对应库存单据，过账后返回原计划查看最新状态及 WIP。
- 验证：备料入口、库存单据返回、调拨过账接口、桌面和手机往返。

### PR-794-WORKSTATION-REPORT-DRAWER

- 分支 `codex/workstation-report-drawer`，目标开发环境，验收人 Van。
- DEV-PR794-01 工序数量差异和色选废料说明选填，零产出批次需备注。
- DEV-PR794-02 工位完工抽屉、分批报工及桌面与手机验证。

### PR-790-BEAN-PURCHASE-PROCESSING

- 分支 `codex/bean-purchase-processing`，目标 develop，负责人 Codex。
- DEV-PR790-01 来料加工回归。
- DEV-PR790-02 客户授权与费用模板。
- DEV-PR790-03 工厂同源 BOM 匹配。
- DEV-PR790-04 购豆加工试算及快照。
- DEV-PR790-05 客户与员工录单。
- DEV-PR790-06 销售交付拆分和生产。
- DEV-PR790-07 加工结算与实际发货。
- DEV-PR790-08 隔离验收与操作手册。
- DEV-PR790-09 现做现发原单加工与合并发货。分支 `codex/ondemand-drip-edit`。隔离验收见 `TestOnDemandOriginalOrderDripThroughShipping`。
- 本地 PostgreSQL 走通生产、实收、发货、退货及重复提交。ERP 与小程序构建通过。开发环境已部署 `f8017c7b3`，已验证公开登录页、购豆加工接口、录单组件和导入包。生产发布跟踪见 GitHub PR #355。
- 验证记录见 `orderapp-remote/docs/acceptance/2026-12-14-purchase-processing.md`。

### PR-789-PRODUCT-ARCHIVE-FEEDBACK

- 分支 `codex/product-archive-feedback-1213`，负责人 Codex，业务验收人 Van。
- DEV-PR789-ARCHIVE 客户专属档案改名后回显、已发布规格试算、代加工开关待保存提示。
- 实现已合入 develop（548e4e8b9）并以 main 的 18920c522 发布生产。Chrome 回归、线上页面资源、档案与材料缺价试算均已核实。见 `orderapp-remote/docs/acceptance/2026-12-13-product-archive-feedback.md`。

### PR-788-DROPSHIP-BILLING-SPEED

- 分支 `codex/fulfillment-billing-speed-1213`。负责人 Codex，业务验收人 Van。
- DEV-PR788-BILLING-SPEED 现做现发逐单核对未收货款。运营台及客户小程序按当前客户和指定发布版本读取报价。
- 实现 `6ca718e82` 已合入 develop，生产 `7175a6172`。线上三行试算中位数 125 ms，截图日期范围核对 9 笔、5,449 元。客户设备真实提交耗时待业务使用验证。详见 `orderapp-remote/docs/acceptance/2026-12-13-dropship-billing-speed.md`。

### PR-786-DROPSHIP-QUANTITY-PRICING

- 分支 `codex/dropship-tier-1213`，负责人 Codex，验收人 Van。
- DEV-PR786-TIERS 员工和客户无库存代发按每行数量匹配授权价格表。
- 两端 HTTP 预览和提交、数量边界、旧表重叠和订单价格快照已通过。生产 `b4ca023e1` 已发布，目标客户代发绑定 V3.0.78，线上报价复核通过，客户真机业务验收待 Van 确认。
- 定向命令 `ORDERAPP_TEST_DATABASE_URL=<本地测试库> go test ./internal/application/customerfulfillment ./internal/infrastructure/postgres/customerfulfillment -run TestDirectShipQuantity`。详见 `orderapp-remote/docs/acceptance/2026-12-13-dropship-quantity-pricing.md`。

### PR-785-CUSTOMER-PRODUCT-PRODUCTION

- 分支 `codex/customer-product-production-entry`，负责人 Codex，验收人 Van。
- DEV-PR785-RECEIPT 客户来料免单价入库与计费核对。
- DEV-PR785-WEB、DEV-PR785-MINI 按商品展示及选择规格生产。
- DEV-PR785-ACCEPT 自动化验证、手册和开发环境验收。
- 状态：开发及验证中，目标开发环境。

### PR-783-CUSTOMER-SPEC-TEMPLATE

- 分支 `codex/customer-spec-template`，负责人 Codex，验收人 Van。
- DEV-PR783-COPY 客户规格模板复制、包材归属和发布校验。
- DEV-PR783-CREATOR 创建器设计时留空，建品时选择规格模板并核对包材。
- 状态：开发及验证中，目标开发环境。

### PR-780-CUSTOMER-PRODUCT-PROCESSING-CONTROLS

- 分支 `codex/customer-product-processing-controls`。负责人 Codex，验收人 Van。
- DEV-PR780-SWITCH 从商品创建器和客户商品档案维护同一个代加工开关。
- DEV-PR780-CLASSIFICATION 本次建品归属、BOM 与产出共享客户分类。
- DEV-PR780-ACCEPT 独立客户 A/B、历史工单和库存代发开发环境验收。
- 验证详见 `orderapp-remote/docs/acceptance/2026-12-07-customer-product-processing-controls.md`。

### PR-779-CUSTOMER-OWNED-PRODUCT-PROCESSING

- 分支 `codex/customer-owned-product-processing`。负责人 Codex，验收人 Van。
- DEV-PR779-CONFIG 从已发布的商品创建器模板绑定客户专属商品和规格。
- DEV-PR779-PRODUCTION 客供和厂供混合拼配的试算、预留、排产和实物入库。
- DEV-PR779-FEES 工厂料按净领用及冻结的约定单价计费。
- DEV-PR779-WEB 客户网页和员工工作台的客户商品、生产和发货。
- DEV-PR779-MINI 小程序客户商品、BOM、生产和发货。
- DEV-PR779-ACCEPT 独立开发客户的生产 50 件、发货 20 件、库存和费用验收。

### PR-778-FULFILLMENT-WORK-ORDER-TYPES

- 分支 `codex/fulfillment-work-order-types`，开发环境，负责人 Codex，验收人 Van。
- 核验类型发布、首单生成及次单复用、隔离、库存预订、完工入库、三端真实入口与开发包。
- DEV-PR778-CONFIG 代加工配置、费用模板、工艺选择及版本发布
- DEV-PR778-ENGINE 客户专属 BOM 生成复用、试算预订和并发提交
- DEV-PR778-WEB 员工履约及客户网页工单入口和历史追溯
- DEV-PR778-MINI 微信工单选类型、选原料、试算和库存快捷入口
- DEV-PR778-ACCEPT 开发环境三端实单、库存、计价及开发包验收

- 12 月 5 日开发环境实单。客户网页烘焙 PJ-0000000014、预计熟豆做挂耳 PJ-0000000016；员工分装 PJ-0000000015，实收 8 袋 SE-0000000383，正式账单 CPB-313-00000007（3.60 元）。微信开发包烘焙 PJ-0000000017；模板换版后新工单 PJ-0000000018 使用新 BOM，旧单保留原版本。详见 `orderapp-remote/docs/acceptance/2026-12-05-fulfillment-work-order-types.md`。

### PR-774-EMPLOYEE-CUSTOMER-CONTACT

- 2026-11-26 已合入 main 并部署生产，运行提交 `1f5ada4cf65cd7d382efee3496eed41953de1331`。 生产后台创建接口逐项拒绝空白联系人、联系电话和联系地址。

- 员工新增客户三项联系方式必填。负责人 Codex，验收人 Van；与 PR-771 共用分支 `codex/sf-return-batch-selection` 并发布开发环境。
- DEV-PR774-VALIDATE、DEV-PR774-UI。已与 PR-771 合入 develop 并部署开发环境，运行版本 `0c70d178839b43b679064ea5c155defb601c438e`，待 Van 业务验收。开发接口逐项拦截空白，导出小程序包校验通过。见 `orderapp-remote/docs/acceptance/2026-11-25-employee-customer-contact.md`。

### PR-771-SHIPPING-RETURN-BATCH-SELECTION

- 2026-11-26 已合入 main 并部署生产，运行提交 `1f5ada4cf65cd7d382efee3496eed41953de1331`。 生产批次 6 有 11 行，其中 8 行未匹配、2 行待选择、1 行跳过。
- 分支 `codex/sf-return-batch-selection`，负责人 Codex。已与 PR-774 合入 develop 并部署开发环境，运行版本 `0c70d178839b43b679064ea5c155defb601c438e`，待 Van 业务验收。开发库当前无历史回传批次。同批两票、发货与扣库、跨页筛选已在隔离数据库与 Chrome 验证。发布与回滚记录见 `orderapp-remote/docs/acceptance/2026-11-25-shipping-return-batch.md`。
- DEV-PR771-READ、DEV-PR771-CONFIRM、DEV-PR771-UI。

### PR-773-MINI-ORDER-CANCEL

- 分支 `codex/mini-order-cancel-20261125`。负责人 Codex，业务验收人 Van。
- DEV-PR773-CANCEL 完成快速取消事务、权限和审计。DEV-PR773-MINI 完成员工详情原因选择、刷新和手册。
- 已合入 develop 并部署开发环境，运行提交 `22ea1e18498bd2e65d92b260d74cfada86b65810`。员工取消接口、手册和需求表已核对，开发包 `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev` 已验证。待员工真机验收。证据见 `orderapp-remote/docs/acceptance/2026-11-25-mini-order-cancel.md`。

### PR-770-MINIAPP-PRIVACY
- 分支 `codex/miniapp-privacy-review`，负责人 Codex。小程序 576 项测试、类型检查与开发构建通过。员工和客户手机验收已获 Van 确认，正式候选包的 572 项测试通过。微信复审待取得平台版本记录。
- DEV-PR770-LOGIN 统一登录前主动同意并验证旧会话。DEV-PR770-ADDRESS 收件授权、撤回、真机验证及微信复审。
- 验收覆盖账号密码、微信手机号、分享寄样、员工代录及拒绝后继续浏览。

### PR-WORKSTATION-START-SIMPLIFY-20261113
- Branch: `codex/workstation-streamline-start-20261113`；base: `origin/main`。
- Scope: 删除工位中“确认本批开工用料”区域，保留批次预览及必要的库存校验和缺料入口。
- DEV: `DEV-WORKSTATION-START-UI-20261113`、`DEV-WORKSTATION-START-VERIFY-20261113`。
- Status: 已合入 main、发布正式 ERP 并合入 develop；待用户业务验收。正式业务工单未操作。
- Verifier: TDD；隔离 PostgreSQL/HTTP 验证开工扣料、精度、缺料、并发及回滚；前端 2070 项、Vue 构建、Go 全包及桌面/窄屏隔离页面验证通过。见 `orderapp-remote/docs/acceptance/2026-11-13-workstation-direct-start.md`。
- Delivery: 正式运行 `97f9c9dfb1bb3f30eb211fe686df29cb430ede87`；应用运行且重启 0、数据库健康，登录 200、匿名接口 401，页面资源与容器内一致；小程序包保留。数据库备份 `/opt/stacks/erp-production/backups/pre-workstation-direct-start-20261113140844.dump`，源码回滚 `/opt/stacks/erp-production/orderapp.backup.deploy-20261113140934-97f9c9dfb1bb`，镜像回滚 `kferp-orderapp-rollback:production-20261113140934-97f9c9dfb1bb`。

### PR-WIP-COMPONENT-TOPUP-20261113
- Branch: `codex/workstation-wip-component-20261113`；base: `origin/develop`。
- Scope: 已开工工单在实际组件缺口处直接选择并使用 WIP 可用批次；不增加包装件数，不重复扣料；遵循批次、货主、成本、权限及占用保护。
- DEV: `DEV-WIP-TOPUP-API`、`DEV-WIP-TOPUP-UI`、`DEV-WIP-TOPUP-VERIFY`。
- Status: 实现与隔离验证通过，已合入 main/develop 并发布正式 ERP，待用户验收；正式工单仅作只读核查，未代领料或完工。
- Verifier: RED/GREEN、隔离 PostgreSQL HTTP 验证 0.4 kg 已投与 0.6 kg 追加、选批及占用控制、双权限、幂等和事务回滚；前端 2058 项、构建、后端 Go 全包、手册及桌面/窄屏检查通过。证据见 `orderapp-remote/docs/acceptance/2026-11-13-workstation-wip-component-topup.md`。
- Delivery: 正式运行 `ed15433e25ac06481fc2ff405caae7bf06e0724d`，保留小程序包及回滚备份；正式工位入口和候选批次只读核对通过。

### PR-PACKAGING-REMAINDER-20261113
- Branch: `codex/packaging-remainder-plan-20261113`；base: `origin/main`。
- Scope: 包装逐单报工，按生产计划和产品统一处理余料；冻结工时默认值；保留来源批次、货主及成本。
- DEV: `DEV-PACKAGING-REMAINDER-COMPLETION`、`DEV-PACKAGING-REMAINDER-GROUP`、`DEV-PACKAGING-REMAINDER-UI`、`DEV-PACKAGING-REMAINDER-VERIFY`。
- Status: 实现及隔离验证通过，已合入 main 和 develop 并发布正式 ERP；待用户验收。正式环境现有工单未操作。
- Verifier: 前端全量 2040 项、Vue 构建、无业务数据库 Go 全包、隔离 PostgreSQL/API（逐单、库存、成本、并发、重核及差额）通过；桌面与窄屏模拟 API 验证及生产手册见 `orderapp-remote/docs/acceptance/2026-11-13-packaging-remainder.md`。
- Delivery: 正式运行 `c1e0d8282a9ae25a2c9a8225403d7a000966d62f`；保留现有小程序包，数据库备份、源码和镜像回滚点见验收记录。

### 简单 BUG：小程序首页库存代发已接单统计
- Branch: `codex/dropship-home-count-20261112`; base: `origin/develop`.
- Scope: 修复首页“已接单”统计与对应订单筛选遗漏库存待发货代发订单；订单状态、库存和其他业务规则保持不变。
- Reproduction: 生产只读现场已确认存在 `accepted / stock / direct_ship / 库存待发货` 的有效订单，而首页“已接单”计数为 0；不记录真实客户或订单标识。
- Status: 已修复共用 `orderProgressSQL` 进度条件遗漏“库存待发货”；真实 PostgreSQL 定向 RED/GREEN、无业务数据库 Go 全包及静态检查通过；已合入 develop/main 并发布生产，线上 API 与 DevTools 首页/筛选列表均验证通过。
- Verifier: `TestOrderProgressIncludesAcceptedStockDropshipAwaitingShipment`：RED 得到 accepted=0（应为 2）；GREEN 连同分页统计、隐藏订单回归 3 项通过，覆盖 14 种状态边界、首页统计与筛选一致性。日志 `/tmp/dropship-home-red.log`、`/tmp/dropship-home-green.log`。
- Delivery: 实现 `444a64c97b30850e4d59e019d76a12b5ab77c0ac`；develop 集成 `f6f92fba5`；生产运行 `bfc6d2f28b06df4ae410a0a11e2fd006be83117b`。`KFERP_ERP_ONLY=1 ./deploy_orderapp.sh production` 于 2026-11-12 成功，沿用现有小程序包，无需微信重新发布；本轮未部署开发服务。
- Production verification: 2012 项页面测试、Vue 构建、服务器和镜像内 Go 测试通过。应用运行、重启 0，数据库 healthy；登录 200、匿名受保护接口 401；首页及 accepted 筛选 API 200，数量与实际待发订单一致，DevTools 返回首页及已接单列表复核成功。发布代码文件本地/服务器 SHA256 一致；日志 `/tmp/dropship-home-production-deploy.log`，合并后回归 `/tmp/dropship-home-merged-green.log`。
- Rollback: 数据库备份 `/opt/stacks/erp-production/backups/pre-dropship-home-20261112213759.dump`（目录校验通过）；源码 `/opt/stacks/erp-production/orderapp.backup.deploy-20261112213845-bfc6d2f28b06`；镜像 `kferp-orderapp-rollback:production-20261112213845-bfc6d2f28b06`。
- Manual: 无新增入口、字段或操作流程，恢复既有统计与筛选口径，无需修改手册；按简单 BUG 流程不新增 PR/DEV 编号或完整验收文档。

### PR-765-DROPSHIP-PRODUCED-BATCH
- Branch: `codex/dropship-submit-fix-20261112`; base: `origin/develop`.
- Scope: 修复客户自有历史生产批次用于同规格新代发时，被当前配方版本保护误拦截的问题；保留原批次配方、货权及数量。
- DEV: `DEV-PR765-01` 精确生产入库来源及分配保护；`DEV-PR765-02` 隔离数据库 HTTP 回归、反例与交付证据。
- Status: 定向 RED/GREEN、50 个负例、历史转仓/发货回归及无业务数据库 Go 全包通过，独立静态审查通过；两项同基线数据库缺表夹具失败仍单独记录。已合入 main 并发布生产，服务与数据库健康，实际数据库规则和现场批次来源只读核验通过；原库存与订单保持不变，用户真实提交验收待完成。
- Delivery: GitHub PR [#337](https://github.com/Backstage2539/KFerp/pull/337) 已合入 develop；2026-11-12 main/生产运行版本 `48b2dacec0244a32c965f9976606aead70bbe04f`，`KFERP_ERP_ONLY=1 ./deploy_orderapp.sh production` 成功。1991 前端测试、Vue 构建、服务器及镜像内 Go 测试通过；保留原小程序。备份、回滚源及检查见验收记录。
- Verifier: `TestMiniDirectShipProducedHistoricalBatchWithCurrentOrderVariantHTTP` 与 `TestDirectShipHistoricalOwnedBatchesWithCurrentOrderVariantHTTP`；`env -u DATABASE_URL -u ORDERAPP_TEST_DATABASE_URL go test ./...`。覆盖当前版本订单与历史自有批次、客户及仓库隔离、数量/来源校验、幂等与事务回滚；命令与结果见验收记录。
- Manual: 操作入口、字段、价格、计费及提交步骤不变，修复恢复现有库存代发行为；无手册修改。
- Evidence: `orderapp-remote/docs/acceptance/2026-11-12-dropship-produced-batch.md`。
### PR-766-WORKSTATION-BATCH-START-NOTES
- Branch: `codex/workstation-batch-start-notes-20261112`；Status: 已发布正式 ERP，用户业务验收待完成。
- Scope: 工位批次预览、实际缺口补料、跨规格合并开工和订单工序备注。
- DEV: `DEV-PR766-BATCH`、`DEV-PR766-REPLENISHMENT`、`DEV-PR766-START`、`DEV-PR766-ORDER-NOTES`、`DEV-PR766-VERIFY`。
- Verifier: 单元/API RED/GREEN、隔离数据库、桌面和窄屏、构建及手册；正式业务只读。
- Deployment: 正式 ERP `ed9181a172f66655e33078e2cfd5fbcdf1f234d0`；main、develop 均包含本次提交，保留小程序包。证据：`orderapp-remote/docs/acceptance/2026-11-12-workstation-batch-start-notes.md`。

### PR-764-PLAN-MATERIAL-FLEXIBLE-TRANSFER
- Branch: `codex/plan-transfer-flexible-20261112`；Status: 已发布开发及正式环境，用户验收待完成。
- Scope: 生产计划物料可按实际可用库存超需求调拨，排查仓库提交 WIP 异常；历史单据不代用户处理。
- DEV: `DEV-PR764-01` 调拨库存与预留；`DEV-PR764-02` 数量输入和异常提示；`DEV-PR764-03` 隔离验证和交付。
- Verifier: 定向 RED/GREEN，超额及不足、草稿、占用、质检、并发与事务，仓库过账和预留分配；生产仅只读。
- Evidence: `orderapp-remote/docs/acceptance/2026-11-12-plan-material-flexible-transfer.md`；用户验收待完成。
- Deployment: 尚未部署。

### PR-763-SEMI-LOSS-INCOMING-PRECISION
- Branch: `codex/incoming-subgram-handoff-20261111`；Status: 已部署开发及正式环境，用户验收待完成。
- Scope: 半成品库存选择及刷新保留冻结 BOM 损耗；色选承接亚克精度。
- DEV: `DEV-PR763-01` 冻结配方重算；`DEV-PR763-02` 精确交接；`DEV-PR763-03` 隔离接口验证及交付。
- Verifier: 重算前后各库存选择的损耗、投入及工序；亚克交接、成本和库存守恒；已开工历史记录不改写。
- Evidence: `orderapp-remote/docs/acceptance/2026-11-11-semi-loss-incoming-precision.md`。
- Deployment: development `c81fbee3218e0cf1815c7cc83f7bf2421376a162`；production `3a2f16be55aa6e19149fa0b78b9dcb0bfd4bb9f6`。正式环境色选开工预览准确返回 59.961751 kg，工单和余额未变；服务健康，小程序包不变。

### PR-PRICE-LIST-COST-AVAILABILITY-20261111
- Branch: `codex/price-list-cost-availability-fix-20261111`；Status: 测试通过，待集成及用户验收。
- Scope: 修正历史规格工序成本档位误判，保留异常商品规格资料，纠正规格勾选警告和成本来源提示。
- DEV: `DEV-PRICE-LIST-COST-QUERY-20261111`、`DEV-PRICE-LIST-SPEC-IDENTITY-20261111`、`DEV-PRICE-LIST-COST-VERIFY-20261111`。
- Verifier: 定向 RED/GREEN、隔离 PostgreSQL、API、前端测试和构建；生产数据只读。
- Evidence: `orderapp-remote/docs/acceptance/2026-11-11-price-list-cost-availability.md`。
- Deployment: 不自动部署正式环境。

### PR-762-WORKSTATION-INLINE-BATCH
- Branch: `codex/workstation-batch-inline-20261111`；Status: 已部署正式环境，用户验收待完成。
- Scope: 工位任务直接展开全部批次，计划默认值、单批及原子完成全部。
- DEV: `DEV-PR762-01` 冻结批次默认值；`DEV-PR762-02` 原子批量报工；`DEV-PR762-03` 工位交互；`DEV-PR762-04` 验证及手册。
- Verifier: 先记录 RED，再验证单测、API、隔离数据库、前端构建与桌面/窄屏；正式环境只读。
- Evidence: `orderapp-remote/docs/acceptance/2026-11-11-workstation-inline-batches.md`；用户验收待完成。
- Deployment: develop `f436d83967f3aaa3ef77f7696497065c5f1ac16a`，正式运行 `cfa8174a060304c4677deebb9cc2aea919741c7a`；服务运行、数据库健康、页面资源一致、小程序包哈希不变；清理旧回滚镜像及发布副本后可用约 37 GB。详见验收记录。

### PR-761-WORKSTATION-BATCH-WIP- Branch: `codex/semi-finished-direct-wip-20261111`；Status: 已部署正式环境，用户验收待完成。
- DEV: `DEV-PR761-01` 逐批事务；`DEV-PR761-02` 补料草稿和确认；`DEV-PR761-03` 工位页面和产能口径；`DEV-PR761-04` 手册、验证及交付。
- Verifier: RED/GREEN；隔离数据库及 HTTP 验证批次、库存、成本、幂等、权限、回滚及补料到逐批完成；前端 1935 项、构建和桌面/窄屏模拟页面通过。生产业务数据仅只读检查。
- Deployment: develop `070a329165aa0ab804e45328575691521d7d2132`；正式运行 `9f7f58a4710943bd091f3a1fbff8b9e494627130`，服务运行、数据库健康、工位资源公网与容器一致；保留原小程序包。回滚与验收证据见 `orderapp-remote/docs/acceptance/2026-11-11-workstation-batch-wip.md`。

### PR-760-SEMI-FINISHED-DIRECT-WIP

- Branch: `codex/semi-finished-direct-wip-20261111`；Owner: Codex；Status: 开发中，待用户验收。
- Scope: 半成品单次确认、产能页直接调入 WIP、同批次实际仓位校验及精简报工核对。
- DEV: `DEV-PR760-01` 同批 WIP 覆盖；`DEV-PR760-02` 原子调拨及权限；`DEV-PR760-03` 页面；`DEV-PR760-04` 手册与交付。
- Verifier: 定向 RED/GREEN；隔离 PostgreSQL 和真实 HTTP 选批转仓工单链、多订单共享与并发外部入 WIP 通过；前端 1922 项及构建、桌面和窄屏模拟页面检查通过；详见验收记录。
- Deployment: develop `470dcddd21a515a8d3b624cfad87904ca0ac0fec`；正式运行 `c739b3d82438f18e84ef5e5c8aa2485b0d95d303`，应用运行且重启 0、数据库健康、登录 200、匿名计划 API 401、管理员计划 API 200，页面资源公网与部署源码哈希一致。生产小程序包已构建导出，微信上传与发布待办；不操作真实业务计划。

### PR-MINIAPP-INVENTORY-SUMMARY-20261111

- Branch: `codex/miniapp-inventory-summary-20261111`；DEV: `DEV-MINIAPP-INVENTORY-SUMMARY-20261111`。
- Scope: 客户小程序代发库存摘要只显示现货可用与待入库已预订，保留库存计算及补购行为。
- Status: 定向 RED/GREEN 36 项、小程序全量 527 项、类型检查及 support Go 测试通过；develop `1810efe62961` 和 main 已合并，正式服务 `ac608e456555` 已部署，DevTools 喜沁客户页核对通过；开发服务未部署本次变更，用户验收待完成。

### PR-MINIAPP-CUSTOMER-ACCESS-20261111

- Branch: `codex/miniapp-customer-access-repair-20261111`；DEV: `DEV-MINIAPP-ACCESS-PASSWORD`、`DEV-MINIAPP-ACCESS-PREVIEW`、`DEV-MINIAPP-ACCESS-DELIVERY`。
- Scope: ERP 可控密码入口；客户代发完整只读预览、库存与补购入口；生产验证不提交真实订单。
- Status: 定向 RED/GREEN、小程序 524 项、Vue 1917 项、构建、Go 全包和隔离数据库购货/代发验证通过；库存目录一项既有夹具缺表未通过。开发 `276ad7e85835`、正式 `ad45edcb80df` 已部署；DevTools 真实客户账号及只读预览已核对，未提交生产订单。Van 验收和微信发布待完成。

### PR-759-SEMI-FINISHED-STOCK-SELECTION
- Branch: `codex/semi-finished-stock-selection`；Owner: Codex；Status: 已部署开发与正式环境，待用户实际操作验收。
- Scope: 订单计划手动选择半成品批次、预览并重算生产和产能，保留历史草稿及批次追溯。
- DEV: `DEV-PR759-01` 供应策略、预览与重算；`DEV-PR759-02` 批次、库存与工单一致性；`DEV-PR759-03` 物料及产能页面；`DEV-PR759-04` 验证、手册与交付。
- Verifier: 前端 1917 项及构建、无数据库 Go 全量、隔离数据库关键 API、库存/调拨及并发测试通过；开发服务器部署源码及开发数据库独立 schema 中的选批→调拨→入 WIP→提交→批次占用通过，生产接口全量分组的既有失败与基线逐项对照，详见验收文档。
- Deployment: ERP-only development `bdc074cb5dcd2b1ad79dd53f75c1273464c71f94`；应用运行且重启次数 0、数据库健康、匿名身份 API 401、管理员身份 API 200、需求记录及前端资源标记可见，外部登录页 200；沿用原小程序包。回滚源 `/opt/stacks/erp/orderapp.backup.deploy-20261111154241-bdc074cb5dcd`。Van 验收待完成。
- Production: ERP-only `8bf331c2c5068c2d5ece18487e8b01b09d48bb87`；应用运行、重启次数 0、数据库健康、匿名身份 API 401、管理员身份 API 200、外部登录 200、PR-759 及新接口可见，策略列及两张表已建立；计划 26 只读复核仍为 draft、revision 2、库存覆盖 15 kg、新生产 45.112 kg。保留原小程序包 `23ef40134e8bf4066f86aa4cd8a71afcc3abe9c5`；数据库备份 `/opt/stacks/erp-production/backups/pre-pr759-20261111161744.dump`，源码回滚源 `/opt/stacks/erp-production/orderapp.backup.deploy-20261111161827-8bf331c2c506`。

### PR-MINIAPP-PREVIEW-DROPSHIP-20261111

- Scope: 管理员只读预览按所选客户已开通场景显示「一件代发」「无库存代发」入口，查看客户商品、规格和收件地址；不可下单、修改地址或读取/覆盖客户草稿。
- Branch: `codex/customer-preview-dropship-20261111`；DEV: `DEV-MINIAPP-PREVIEW-DROPSHIP-UI`、`DEV-MINIAPP-PREVIEW-DROPSHIP-ACCESS`。
- Verification: 小程序全量 510 项、类型检查及开发包构建通过；客户门户与权限接口测试通过，覆盖客户归属和写操作拒绝；服务器 Go 和镜像测试通过。用户业务验收待完成。
- Development: `640d7d6dc0f5b68c884af79acf6cf3807cfa0fa7`；应用运行、数据库健康、匿名需求接口 401、登录 200、需求记录可见；开发小程序包 `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev`，旧包备份及服务回滚源见验收记录。
- Production: `23ef40134e8bf4066f86aa4cd8a71afcc3abe9c5`；应用运行、数据库健康，登录 200、匿名接口 401、认证需求记录可见；新生产小程序包 `/Users/yiiiple-work/KFerp-miniapp-mp-weixin` 已核对。数据库及服务回滚源见验收记录；微信上传、审核、发布和喜沁真机业务验收未执行。

### PR-758-UPSTREAM-WAIT
- Branch: `codex/production-upstream-preparation-20261111`; base: `origin/develop`.
- Scope: 物料准备区区分前道待生产与需现货调拨的数量，并核对单项及批量调拨保护。
- DEV: `DEV-PR758-UPSTREAM-01` 页面提示及调拨入口；`DEV-PR758-UPSTREAM-02` 隔离接口回归、手册和验收。
- Status: RED/GREEN、历史只读兼容、隔离接口、1884 项前端测试、构建及桌面/窄屏模拟页面检查通过；开发与正式环境已发布，用户业务验收待完成。
- Development: ERP-only `a4112c102fa2eefa15017328b2018c8f96ee035c`，登录 200、未登录计划接口 401，应用运行、数据库健康，页面资源含等待前道提示；保留原小程序。回滚源 `/opt/stacks/erp/orderapp.backup.deploy-20261111095407-a4112c102fa2`。
- Production: ERP-only `1cae6999937e78f24ff6a2d4a3a7769afae7a03a`；登录 200、未登录计划接口 401，应用运行、数据库健康，页面资源含等待前道提示；保留原小程序。数据库备份与回滚点见 `orderapp-remote/docs/acceptance/2026-11-11-production-upstream-wait.md`。

### PR-757-PRODUCTION-CAPACITY-FLEXIBLE
- Branch: `codex/production-capacity-flexible-20261110`; base: `origin/develop`.
- Scope: 允许产能超排或不足；本次自定义批量、建议批数及自选加入工位预定义产能。
- DEV: `DEV-PR757-01` 产能拆分及快照；`DEV-PR757-02` 预定义创建与审计；`DEV-PR757-03` 页面、手册、验证及开发交付。
- Status: RED/GREEN、后端全量、隔离数据库 API、前端 1833 项及构建、模拟页面交互通过；用户验收待完成。
- Deployment: development `93f6e90ed0abecdc34dc888a49832c959c39313b` 已验证；正式环境已获授权，准备发布。
- Notes: 需求编号预留脚本在 macOS 上因 awk 多行参数失败，已核对编号并手动登记。

### PR-MINIAPP-PHONE-IDENTITY-20261110
- Branch: `codex/miniapp-wechat-phone-login-20261110`; base: `origin/develop`.
- Scope: 先通过微信验证手机号，识别员工、已授权客户与访客；移除小程序密码登录；管理员可只读查看选定客户界面。
- DEV: `DEV-MINIAPP-PHONE-IDENTITY` 身份校验与撤销；`DEV-MINIAPP-PHONE-ROUTING` 页面分流；`DEV-MINIAPP-ADMIN-CUSTOMER-READ` 管理员客户只读查看；`DEV-MINIAPP-PHONE-VERIFY` 手册与验收。
- Status: 自动化、隔离数据库和开发／正式部署技术检查通过；管理员微信手机号登录及客户只读预览真机验收通过；喜沁客户本人手机号直登待验收。生产保持旧版密码兼容。
- Deployment: 开发 `23f15a7f54e4b256bb1cb8b07d39d032da295cf3`；正式及生产小程序包 `1613c632b867de80b0ac8446ed29a99e40df7871`。备份与检查见 `orderapp-remote/docs/acceptance/2026-11-10-miniapp-phone-identity.md`。

### PR-758-PRODUCTION-MATERIAL-PREPARATION
- Branch: `codex/production-material-preparation-20261110`; original base: `origin/develop` 23f15a7f54e4b256bb1cb8b07d39d032da295cf3; merged `origin/develop` 71a798b93bed49f10c2131df50163d8b7dd06e18 before verification.
- Scope: 物料准备与产能安排两步、单项及批量调拨草稿、仓库确认和工单提交校验；正式发布不在本次范围。
- DEV: `DEV-PR758-01` 页面与步骤；`DEV-PR758-02` 调拨关联及保护；`DEV-PR758-03` 抽屉及验收。
- Status: 开发和正式环境已发布，用户业务验收待完成；WIP、待确认调拨提交保护、1.001 kg 数量精度及单项调拨响应丢失重试已记录 RED/GREEN，隔离数据库定向接口、库存、生产及并发回归通过；前端全量 1848 项、构建及无数据库 Go 全量通过。隔离数据库生产接口全量仍有 21 项失败，原 develop 基线有 25 项且本分支无新增失败；生产仓储套件另有 1 个相同基线夹具失败，两套均未全绿。桌面/窄窗口在模拟接口页面检查，尚非真实业务接口端到端验收。详见 `orderapp-remote/docs/acceptance/2026-11-10-production-material-preparation.md`。
- Development: ERP-only `352b1d700cf9d9cee2ec41dc7ee7b772857c0b40`；登录 200，物料库存接口未登录 401，应用运行、数据库健康，页面资源公网/服务器/容器一致；保留原小程序包。回滚源 `orderapp.backup.deploy-20261111002519-352b1d700cf9`。
- Production: ERP-only `3fc77b5c7fb944aa3689b9bb5f394cabf8358511`；登录 200、未登录调拨候选接口 401，应用运行、数据库健康，两张调拨关联表及页面资源已只读核对；保留原小程序包。备份和证据见验收记录。
- Note: `reserve_req_id.sh --claim` 在 macOS awk 因换行报错；已查重并后续发现 PR-757 已被并行工作占用，重新核对并手工登记 PR-758。

### PR-756-PRODUCTION-LIVE-SUPPLY
- Branch: `codex/production-live-supply-20261110`; base: `origin/develop`.
- Scope: 草稿按冻结配方和实时供应增量更新上游工序，保护人工安排并在提交时复核；已提交工单保留快照。
- DEV: `DEV-PR756-01` 差异同步；`DEV-PR756-02` 提交与并发保护；`DEV-PR756-03` 页面、手册及验收。
- Status: RED/GREEN、隔离数据库、前端及构建验证通过；已发布开发与正式 ERP，用户验收待完成。PP24 按 Van 明确选择通过接口同步，未提交工单。
- Deployment: 开发 `96359d3940c2b3d35261478f333507e0c6ff68e1`；正式 `edb6cf3bff92e8c109e626f64c1f61d44fbb34af`；回滚及 PP24 操作日志见 `orderapp-remote/docs/acceptance/2026-11-10-production-live-supply.md`。
- Notes: macOS 预留脚本因 awk 报错未写入，已核对 PR 编号并登记。

### PR-755-FULFILLMENT-ORDER-RESERVATION-LABEL
- Branch: `codex/fulfillment-pending-orders-label-20261110`.
- Scope: 成品库存表将现货占用改名为待发订单占用，数量计算保持不变；原料、包材、半成品仍使用现货占用。
- DEV-PR755-01: 类型区分与用户手册；目标 DOM 回归测试和 Vue 构建。
- Status: targeted frontend tests, Vue build and support API tests passed; user acceptance pending.
- Development: ERP-only `a84eede23cda9c3c5adad6ca04397fc4d8205fd2`; login HTTP 200, PR-755 API visible, Vue bundle/manual marker present, application running and database healthy. Backup `/opt/stacks/erp/orderapp.backup.deploy-20261110105725-a84eede23cda`; user acceptance pending.
- Production: ERP-only `a778e8f79f752deffe6b8ead66e8c1457a84d499`; login HTTP 200, PR-755 API and frontend/manual marker present, application running and database healthy. Backup `/opt/stacks/erp-production/orderapp.backup.deploy-20261110112521-a778e8f79f75`; user acceptance pending.

### PR-754-OPERATION-REPORTING-MODES
- Branch: `codex/production-operation-modes-20261109`; base: `origin/develop`.
- Status: 已合入 main、发布正式 ERP；自动及隔离数据库回归通过，用户验收待完成。
- Scope: 烘焙、来料加工、按件包装的数量安排、报工及余料结算。
- DEV: `DEV-PR754-01` 排产与产能；`DEV-PR754-02` 色选报工；`DEV-PR754-03` 包装余料；`DEV-PR754-04` 手册与验证。
- Verifier: RED/GREEN 前端、接口、数据库与库存成本回归，Vue 构建及桌面/窄屏验收。
- Deployment: 开发 ERP 运行版本 `dabda990b70f7aae159f6dfffea435f93e41c9ff`；保留既有小程序包。备份 `/opt/stacks/erp/orderapp.backup.deploy-20261110015307-dabda990b70f`。
- Production: 正式 ERP 运行版本 `c308ebbb58c89da5ad9a639c8f9b5c6f5bf12d15`；原小程序包保持不变。源码备份 `/opt/stacks/erp-production/orderapp.backup.deploy-20261110104503-c308ebbb58c8`；回滚镜像 `kferp-orderapp-rollback:production-20261110104503-c308ebbb58c8`。
- Notes: macOS `reserve_req_id.sh --claim` 因 awk 多行参数失败，已核对编号并手动登记；页面验收误停用开发工位 #6 后已恢复，详见验收记录。

### PR-PRODUCTION-FOUR-FIXES-20261109
- Branch: `codex/production-workstation-four-fixes-20261109`; base: `origin/develop`.
- Scope: 包装组工位补料、待计划异常布局、移除库存充足提示区、标准分钟非负整数校验。
- Status: 前端全量 1779 项、后端、Vue 构建及隔离 PostgreSQL 三工单 44 件补料/重试/日志验证通过；用户验收待完成，不部署，不修改真实业务数据。
- DEV: `DEV-PRODUCTION-FOUR-FIXES-01` / `02` / `03`；验收证据见 `orderapp-remote/docs/acceptance/2026-11-09-production-four-fixes.md`。

### PR-753-FULFILLMENT-SHIPPING-ADDRESS
- Branch: `codex/fulfillment-shipping-address-20261109`
- Status: implementation and isolated verification passed; user acceptance pending.
- Scope: 展示费用出账相关运费的订单收货地址、寄件结算重量，严格隔离客户并区分历史快照与当前订单信息。
- DEV-PR753-01: 订单收货地址安全读取、出账冻结及历史只读回显。
- DEV-PR753-02: 待出账、预览、已出账及导出显示地址和寄件重量。
- DEV-PR753-03: 手册、API和用户流程验证及环境交付。
- Production business action: 已按用户授权重传4个原文件，仅补录7条重量，留有操作日志，未重复发货扣费。

### PR-752-FULFILLMENT-FREIGHT-DETAILS
- Branch: `codex/fulfillment-freight-details-20261109`
- Status: implementation and isolated verification passed; Van acceptance pending.
- Scope: 运费出账清单名称、单号及寄件回传重量；历史数据以原始文件和实际来源为准，不改变账单金额或重复发货。
- DEV-PR752-01: 费用清单、历史账单及导出展示准确运费名称与单号。
- DEV-PR752-02: 寄件表 P 列结算重量兼容实际表头，并安全处理历史文件重传。
- DEV-PR752-03: 隔离测试、页面及输出验证、操作手册与交付。
- Verifier: PostgreSQL/API import and billing regression; 23 frontend tests; Go full suite without business DB; Vue build; Excel/PDF tests and rendered PDF; manuals and acceptance document.
- Deployment: development ERP-only `668d6eb2e1cf79003e9fe52173bfb3f9c6f0c7c7`; login 200, PR-752 API visible, app running, Postgres healthy. Backup `/opt/stacks/erp/orderapp.backup.deploy-20261109203613-668d6eb2e1cf`. Production not deployed and no production business data written.

### PR-751-SHIPPING-RETURN-CANDIDATES
- 2026-11-09 follow-up completed: 按 Van 明确选择完成公司转喜沁 4 袋（SE-0000000149），两张运单已分别回填至订单 190/173 并扣减 14/12 袋。喜沁余量 17 袋，对应旧单 165/167 的 12/5 袋占用，未挪用其他订单。转仓、显式分配、实际运费和回填均有日志。
- Follow-up verifier: `TestShippingReturnSharedBatchExcludesAlreadyDeductedOrders` RED 复现首单出库后第二单被误拦；隔离数据库候选/历史库存/共享批次回归及全包后端 GREEN，验证两单依次通过 HTTP 回填、重复提交不重扣、不超配和分配历史保留。修复已随功能提交 `d38be8ff8` 集成发布。
- Branch: `codex/shipping-return-correct-candidates`; base `origin/develop` 79df1f424.
- Scope: 实时收件信息候选与发货条件分开；显式客户现货补足待入库预订，保留原购货/批次/货权和历史数量；预览后保存，再选择运单。
- DEV-PR751-01: 候选实时查询、未就绪原因、自动唯一匹配防误配。
- DEV-PR751-02: 原单显式现货补足、预览来源、锁定复核和日志回滚。
- DEV-PR751-03: Vue 操作、手册、隔离 API/组件验证及开发交付。
- Verifier: targeted PostgreSQL `TestShippingReturn|TestFulfillmentOrderEdit|TestFulfillmentExplicitPhysicalReplenishment`; frontend shipping-return-runtime/fulfillment-full-edit-dom; backend and frontend build.
- RED: 候选为空；显式补足后 StockReady=false；禁用候选仍触发提交。证据 `/tmp/kferp-return-verification`。
- Status: implementation, isolated API verification, 1767 Vue tests and build passed. Latest development runtime `9e49202b386445f0157218223c894e259d132a16`; production runtime `d9a9f5dd95f0a34d8d7b2e7cfd3e6b3a9b8fe9f9`, both ERP-only releases verified. Authorized production matching and shipment operations completed; PR/DEV remain review pending Van acceptance.
- Production: service running with 0 restarts, Postgres healthy, login 200; order-progress source SHA256 matches tested code. Browser and database show both returns applied to the confirmed orders, both shipped with one set of deductions. Receipt-only commits after deployment do not change the stated runtime version. Detailed rollback and business evidence: `orderapp-remote/docs/acceptance/2026-11-08-shipping-return-candidates.md`.
- Note: macOS reserve_req_id.sh awk failed before write; reserved PR-751 manually after inspecting next id.

### PR-749-ORDER-RESOLUTION 订单取消、关闭与更正
- 状态：已验证的三批业务能力已实施、合入 develop/main 并部署开发及正式 ERP；等待 Van 现场业务验收。PR/DEV 保持待验收，未代用户接受产品需求。
- Branch：`codex/order-resolution-20261106`；最后功能 e7d4cd58b，验证 54c7be454，开发发布 03e5e0091b3e5a79ee9616b7bf6b9ff8e7767d1f，正式发布 2657ca8e2e9f1b15762b7c8155315a39c7efc1a4。发布后只补充验收文档，不改变此运行版本。
- DEV-PR749-FOUNDATION：普通销售、留厂购货、代发的统一处理单、草稿、显式原因和范围、暂停/恢复、关闭/重开、取消/修订、版本/幂等及原子操作日志已验证并发布，旧失效入口不能绕过。
- DEV-PR749-INVENTORY：逐行数量、取消未开工计划、继续公司备货、逐包裹取消、待入库及混合实物货源切换、原批次预留释放/成品转配、实物退货/客户货权退回、在制停工、批准报损和明确生产转供已验证并发布。
- DEV-PR749-FINANCE：费用保留/减免/协商、应收冲减、人工退款登记、客户余额、指定抵扣、历史账期审批及快照、独立失败记录/重试已验证并发布；钱、货和应收分别记账，重新开启不撤销已发生事实。
- DEV-PR749-UI：订单列表/详情/履约客户运营台共用 Vue 抽屉，业务选项初始为空；适用条件、禁用原因、岗位确认、策略配置、关联单据和原工单返回入口、处理凭据及单一源手册已同步。
- DEV-PR749-DELIVERY：所有功能从已推送分支集成至干净当前 develop/main 后发布；两环境 ERP-only，保留原小程序包。最后正式镜像 6b32575caf79348bb6391017638736132681e431c16c2f1669de3dda13a6c32c，入口 main-YdwMQe4H.js；服务运行、Postgres healthy、认证/API/手册/PR 200、未授权 API 401、核心源码及页面文件一致。
- 最后验证：完整无数据库 Go；前端 1759/1759 和 Vite build；订单处理/留厂关闭 PostgreSQL 回归 189.244s；真实开工→转供→完工接口 3.093s；历史 BOM 1.741s；空选项、权限、过期批准、重复/并发、冻结历史、目标重复安排、审计回滚、重启及兼容回滚均通过。各批证据见下方验收文档，不把无关既有数据库样本失败记为全库通过。
- 适用范围：已验证按冻结库存单位核对的批次；转供当前限可完整核对的单计划/单工单、非共享、公司货权、无成品产出，目标已审核且完整数量/规格/单位/仓库匹配。共享、部分已产出、专属加工、上下游依赖或不明换算须先通过对应业务拆分/核对，系统不自动决定；未接通支付渠道不显示自动退款。
- 正式订单 SO-20261031-0003 仅只读核查：正常、未暂停、2160 元未收款、冲减 0、处理记录 0；两个代发已取消、PP-19 已完成共享生产保留。可用路径为关闭剩余履约，原因、范围、库存处置和账期由现场明确选择，未提交真实预览、草稿或业务操作。
- 正式备份：`/opt/stacks/erp-production/orderapp.backup.deploy-20261108164456-2657ca8e2e9f`；回滚镜像 `kferp-orderapp-rollback:production-20261108164456-2657ca8e2e9f`；开发备份 `/opt/stacks/erp/orderapp.backup.deploy-20261108163305-03e5e0091b3e`。
- 手册：`orderapp-remote/docs/OP_MANUAL_ORDER_RESOLUTION.md`（Vue 订单处理手册入口）。验收及各批发布回执：`orderapp-remote/docs/acceptance/2026-11-07-order-resolution.md`。

### PR-ORDER-DATE-SAVE-20261104 留厂及代发订单日期保存
- 正式发布：按 Van 明确要求完整合并 develop，运行版本 `d48ad618d27d69cd099c3df4e921ce24fc19a110`，正式服务、认证订单表单及手册核对通过；SO-20261104-0006 只读检查仍为原日期，现场修改日期验收待完成。发布后回执只更新文档，不改变运行版本。
- 2026-11-08 跟进 SO-20261104-0006：原单历史生产版本与当前目录不同，编辑页面自动更新规格和报价导致日期保存被关联保护拦截。分支 `codex/retained-order-date-snapshot`；隔离组件复现 RED，修复后保留原版本与报价，显式换表仍按新选择；隔离 PostgreSQL 原日期保存/实际修改保护回归及前端 1765 项通过。已合入 develop 并部署开发环境 `8c270204cde1cacb7659d86e28240759797c9fb0`；服务健康，登录页面/表单/手册/需求 API 与源码核对通过。正式订单只读核查，未修改；现场验收待完成。
- Branch: `codex/order-date-save-20261104`; base `origin/main` 873ab8a41。
- 留厂销售已有代发、生产或入库关联时，保存未更改的商品明细；历史代发地址与冻结运费地区一致时，修改日期沿用原有费用依据。
- 验证：隔离 PostgreSQL 与员工 API 先 RED 后 GREEN，检查日期、商品身份、库存权益、运费快照、操作日志及真实变更限制；不改动正式订单。
- 状态：隔离数据库 API 回归通过，已完成开发及正式环境部署；现场验收待完成。

### PR-DIRECTSHIP-HISTORICAL-STOCK-20261104 代发历史批次分配
- Branch: `codex/directship-frozen-variant-20261104`; base `origin/develop` 6566b26f。
- 喜沁客户仓中旧 BOM 版本批次分配给新代发订单时触发 `bom_variant_not_current`；新订单使用当前版本，批次保留实际冻结版本，严格核对客户、仓库、商品规格、批次与数量。
- 验证：真实数据库身份守卫及代发 API RED/GREEN、混合批次/幂等/事务回滚/错误身份拒绝；禁止代用户提交真实订单或修改库存。
- 状态：真实转仓来源链隔离 RED/GREEN、双批分配与负向/并发回归完成；待合并部署及现场验收。

### PR-DIRECTSHIP-REGION-20261104 代发地址行政区识别
- Branch: `codex/directship-region-fix-20261104`; base `origin/develop` 5d906745。
- 生产喜沁咖啡地址簿旧数据将县级市放入市级字段；按唯一且无冲突的行政区划安全规范化，并保留实际收件地址中的地名。
- DEV: 旧地址兼容和报价/提交一致性、地址编辑时明确选择省市区、验证与手册；禁止代用户提交订单或更改正式地址。
- 状态：RED/GREEN、两种代发模式隔离 API、前端全量测试及隔离浏览器验收通过；待合并部署及现场确认。

### PR-748 工位待开工补料修复
- Branch: `codex/workstation-start-replenishment-20261104`; base `origin/develop` 66c6b929; DEV-PR748-WORKSTATION-REPLENISH、DEV-PR748-OLD-SHELL-REFRESH。
- 为实际 WIP 缺料提供单任务补料并重新核对开工预览；旧页面提示刷新，新版提示更新；未确认领料保留原请求并重试。
- 验证：隔离 PostgreSQL 领料、开工、完工及幂等；Vue 行为和构建；手册 `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`，验收 `orderapp-remote/docs/acceptance/2026-11-04-workstation-start-replenishment.md`。
- 状态：验证和集成中；正式工单及库存未改，部署和现场业务验收待完成。

### PR-747-TRANSFER-FROZEN-OWNER
- Branch: `codex/transfer-frozen-bom-20261104`; DEV-PR747-01/02.
- 历史批次身份保持，真实批次、货主、库存和预留校验不绕过；公司成品进入客户绑定仓时明确确认目标货主。
- RED: 隔离 PostgreSQL 重现 `bom_variant_not_current`；GREEN: 历史批次、客户货权、重复提交及撤销 API、前端测试。
- 手册 `orderapp-remote/docs/OP_MANUAL_STOCK.md`；生产发布及 Van 业务验收待完成。
- PR 编号预留脚本在 macOS awk 因多行字符串报错，手工记录。

### PR-ORDER-COPY-AMOUNTS-20261103 付款金额口径更正
- Branch: `codex/order-copy-paid-amount-20261103`; DEV-ORDER-COPY-PAID-20261103.
- 未付款为零，预付款显示已收部分，已付款显示订单已付总额；沿用订单列表付款口径，不改动真实订单。
- RED: 应用层、HTTP 复制测试在未付款和预付款场景失败。GREEN: 应用层、HTTP、小程序接口和隔离 PostgreSQL 订单快照回归。
- 操作手册：`orderapp-remote/docs/OP_MANUAL_ORDER_SALES.md` 等复制详情入口；生产发布及 Van 验收待完成。

### PR-STOCK-TRANSFER-BATCH-SELECTION（进行中）
- Branch: `codex/stock-transfer-batch-spec`, based on `origin/develop`.
- DEV-STOCK-TRANSFER-BATCH-API: transfer options, selected-batch posting, ownership, quality, reservations, historical specification identity and trace.
- DEV-STOCK-TRANSFER-BATCH-UI: source warehouse, actual specification, mandatory batch, one quantity and book/available balances; isolated browser fixture inspected.
- DEV-STOCK-TRANSFER-BATCH-RELEASE: manual, acceptance evidence, full verification and development deployment.
- RED/GREEN: source batch, legacy draft, historical BOM, reserved and unbound reserved stock, mismatch, duplicate lines, concurrency, and idempotency use isolated PostgreSQL. Manual: `orderapp-remote/docs/OP_MANUAL_STOCK.md`.
- Development deployment and Van's business acceptance pending. No production business writes.

### PR-745-MINIAPP-FEES-PRICE-PHONE
- Branch: codex/miniapp-customer-fees-login; base origin/develop a3084c508.
- Status: implementation and targeted checks complete; development integration/deployment and developer-tool/device acceptance pending. Production and WeChat publication deferred.
- Scope: customer order fees, customer-specific pricing, no-nickname verified phone login and compact fee filters.
- RED: /private/tmp/kferp-pr745-red.log, /private/tmp/kferp-pr745-api-red.log, /private/tmp/kferp-pr745-phone-red.log, /private/tmp/kferp-pr745-price-red.log.
- DEV: DEV-PR745-01..04. Relevant unit, API, PostgreSQL, miniapp build and manual acceptance pending.
- Note: macOS awk fails when claiming ID; PR-745 recorded here and in requirement seeds.

### PR-738-ORDER-PROGRESS-SHIPPING-REMATCH
- Branch: codex/order-progress-shipping-rematch; base origin/develop 7eb69b040.
- Status: ERP production release and row 2/4 rematch complete; Mini Program 20261027.1156 uploaded, formal release deferred by Van. Follow-up historical-variant shipment confirmation fix is locally verified and awaiting release; Van acceptance pending.
- Scope: unified retained-stock/stock-dropship status across ERP and miniapp; pending shipping-return rematch without shipment, freight or inventory writes.
- DEV: DEV-PR738-01 status projection; DEV-PR738-02 rematch transaction/API; DEV-PR738-03 UI/manuals/releases; DEV-PR738-04 frozen batch shipment identity and rollback.
- Verifier: RED/GREEN Go/PostgreSQL/API, Vue/miniapp runtime, builds, development and production readonly verification plus batch 1 rows 2/4 rematch.
- Authorization: release both environments and miniapp; only production rematch, no shipment or financial posting.
- Notes: reservation script macOS awk fails before changing file; PR-738 reserved here.
- First release: develop 4c494c94d373; production ad478d0ca95e. Rematch audit 8674 confirms only batch 1 rows 2/4 refreshed; all business hashes unchanged. User's later failed confirmation also rolled back completely.
- Follow-up RED: real guarded HTTP confirmation returns bom_variant_not_current for a V1 batch allocated to a same-spec V2 order. GREEN: exact historical outbound trace, rejection of wrong batch/order/warehouse/owner/quantity, late transaction rollback, replay and concurrent confirmation. Runtime evidence: ../evidence/pr738/frozen-shipment-*.log.

### PR-729-PRODUCTION-RECOVERY-AND-WORK-ORDER-CLOSEOUT
- Branch: codex/production-direct-receipt; base origin/develop b6a226a1; original recovery PR #299 merged.
- Owner/session: Codex / production recovery and packaging closeout.
- Scope: fix warehouse API 404s; prevent startup ghost warehouse balances; auditable duplicate-location repair; expose work-order source, route progress, direct next-step actions and old-record closeout; support partial completion events; prepare shortage-linked replenishment without duplicate demand; preserve per-work-order inventory, cost and audit history.
- Authorization: implement the supplied remediation plan. Production verification is read-only. No guessed actual bag counts or warehouse positions; site staff must supply them before any real data correction or receipt.
- DEV: DEV-PR729-01 WIP and warehouse location integrity; DEV-PR729-02 old packed orders and partial completion; DEV-PR729-03 work-order navigation and records; DEV-PR729-04 shortage-linked replenishment; DEV-PR729-05 verification, manuals and release.
- Verifier: RED/GREEN Go, PostgreSQL and Vue tests; isolated fixture stock ledger, linked shortage allocation and idempotency; front-end production build; development runtime with isolated data; clean-main integration and read-only production runtime/static asset proof.
- Status: technical delivery complete. PR #299/#301 merged develop; clean-main PR #300 merged. Development runtime fb0f39f744f2 and production runtime 65ce9df6fbf4 verified. Browser order-to-shipment test received/shipped 24 bags with final batch/warehouse balances 0; 17 production business-table snapshots unchanged. PR-729/DEV-878 business acceptance remains with Van and site staff. Evidence: orderapp-remote/docs/acceptance/2026-10-25-production-recovery.md; sibling evidence/pr729-browser and evidence/pr729-release.
- RED evidence: operation completion, location backfill, warehouse UI and linked replenishment tests. First linked API run found aggregate NULL scanning and missing optional customer-processing reservation table handling; both are fixed and covered by serial tests. A broad DB-enabled full-suite run reports legacy fixture/schema failures in unrelated packages and was stopped while the full production package continued; targeted production DB/API checks are green.
- Follow-up: Van rejected the receipt navigation and requires direct inline receipt from the work-order list. Remove the drawer receipt button and reconciliation module; preserve explicit actual quantities and atomic/idempotent posting. Branch codex/production-direct-receipt from develop b6a226a1. Browser acceptance now must click through order, plan, roasting, roast receipt, packaging, product receipt and shipment in an isolated database; browser acceptance and both releases passed, including final stock/ledger reconciliation and actual /app page checks.
- Last update: 2026-10-25

### PR-727-DEFAULT-SPEC-INITIAL-ONLY
- Branch: codex/default-spec-initial-only; base origin/develop c0c8da28.
- Scope: default specification is initial selection and badge only; refresh valid BOM identities without confirmation, preserve quotes, retain actual selection validation.
- DEV: DEV-866 selection and restore; DEV-867 publication validation; DEV-868 manuals and development delivery.
- Status: development and production delivery complete; PR #291/#293 merged; PR-727 review, DEV-866/867/868 done; Vue1578/all Go/build/changed and isolated DOM/browser checks pass; Van acceptance pending.
- Verifier: selection/refresh/editor regressions, costing service and HTTP tests, Vue tests/build, backend gates, isolated UI verification.
- Deployment: feature face99a8 -> develop/runtime e7ae6c61b4d43be327016d219d12d3521542931d; KFERP_SKIP_MINIAPP_EXPORT=1 ./deploy_orderapp.sh development from clean release clone. Source backup /opt/stacks/erp/orderapp.backup.deploy-20261024114208-e7ae6c61b4d4; rollback kferp-orderapp-rollback:development-20261024114208-e7ae6c61b4d4. Containers/API/manual/static identity readonly smoke PASS. Receipt-only follow-up updates evidence and requirement state; no business implementation change. Production delivery is recorded below. Evidence: orderapp-remote/docs/acceptance/2026-10-24-default-spec-initial-only.md; ../evidence/default-spec.
- Notes: reservation script --claim fails on macOS awk newline handling; PR-727 reserved here.
- Production: PR #293 merged; release branch codex/default-spec-production candidate d63222bd -> main/runtime 612dffd0894fb39c2bc2d305d71ad13269cb9769. Clean-clone deployment and full gates PASS; authenticated routes/API/manual and public/container/source asset identity PASS; 179 publications, 108 orders and 190 order items unchanged. Backup /opt/stacks/erp-production/orderapp.backup.deploy-20261024124341-612dffd0894f; rollback kferp-orderapp-rollback:production-20261024124341-612dffd0894f. Production-only main fixes retained. Final receipt only changes documentation; WeChat upload/publication and Van business acceptance not performed.

### PR-718-RETAINED-STOCK-FOLLOWUP
- Branch: codex/retained-stock-order-display; base origin/develop@470018f9.
- Scope: web retained production/receipt status, conditional recipient/courier UI, stable Teleport draft mode synchronization, whole-order receipt status preservation. No migration, API expansion, miniapp change or production data repair.
- DEV: DEV-718-05 UI/status; DEV-718-06 persistence/API guards. PR review and Van acceptance pending.
- Authorization: implement approved plan, integrate develop/main, deploy production and read-only verify SO-20261022-0002/0001.
- Verifier: actual Vue DOM and save runtime, isolated PostgreSQL/HTTP receipt paths and queue exclusion, full frontend/backend/build, local layout and release gates.
- RED: retained list/editor UI exposed shipping; received frozen-order save reset delivery_status to pending_receipt.
- Evidence: orderapp-remote/docs/acceptance/2026-10-23-retained-stock-display.md; sibling evidence/retained-stock-display.
- Status: technical delivery complete; PR #254/#255 merged develop/main, development runtime11ef3744 and production runtime81f60248. All gates and readonly order snapshot comparison PASS; Van acceptance pending.
- Production rollback: /opt/stacks/erp-production/orderapp.backup.deploy-20261023111846-81f602482493; kferp-orderapp-rollback:production-20261023111846-81f602482493. Receipt-only commits do not change runtime.

### PR-718-FULFILLMENT-OPERATIONS
- Production authorization: Van requested “合入main，部署生产环境” on 2026-10-23. Release branch codex/fulfillment-operations-production merges verified develop@470018f9 into main@d5edc418, preserving production-only safeguards. Production delivered at main/runtime 5f218156324b183e2e3ba315608304ebcb79dc84 via GitHub PR #252; no customer business-setting writes or WeChat publication.
- Branch: codex/fulfillment-operations-redesign; base origin/develop 0ebb0a0a.
- Scope: customer todo home, five stable modules, Product Creator styling, internal historical read access, shared mode defaults with explicit per-field customer overrides and safe legacy preservation.
- DEV: DEV-718-01 defaults/resolver/audit; DEV-718-02 server workbench/history; DEV-718-03 Vue operations/settings; DEV-718-04 verification/manual/development delivery.
- Status: technical verification, development (#250, runtime13a185db) and production (#252, runtime5f218156) delivery complete; Van business acceptance pending.
- Verifier: Go resolver + isolated PostgreSQL/API authorization/concurrency; Vue helpers and actual component interaction; frontend build; changed gates; visual layout; development/production runtime smoke.
- Deployment: KFERP_SKIP_MINIAPP_EXPORT=1 ./deploy_orderapp.sh development passed; backup /opt/stacks/erp/orderapp.backup.deploy-20261023023741-13a185db1af1. App running/restarts0, DB healthy, protected API401, authenticated shell/defaults/manual200, public/source/container bundle hash identical. Production: KFERP_SKIP_MINIAPP_EXPORT=1 ./deploy_orderapp.sh production passed; backup /opt/stacks/erp-production/orderapp.backup.deploy-20261023095037-5f218156324b; tagged rollback retained. App/DB healthy, source/container/public hashes identical, selected customer overview and five queues pass read-only consistency checks.
- Evidence: orderapp-remote/docs/acceptance/2026-10-23-fulfillment-operations.md; sibling evidence/fulfillment-operations. Server Vue1517/mini426/fullGo twice/types/builds passed. Receipt-only follow-up does not change deployed binary.
- Notes: reserve_req_id.sh selected PR-718; --claim failed on macOS awk newline handling, reservation written here manually.

### ORDER-PAYMENT-ACCEPTANCE-FOLLOWUP-20261022
- Branch: codex/order-payment-acceptance-followup; base origin/main@9cfc97c0006f90c96ff5d4aabf54fe44d7a237b6, preserving PR714 complete fulfillment editing. Initial acceptance base was 1ab751876.
- Authorization: Van initially requested “继续修复” within the isolated local branch and test database. Van subsequently explicitly authorized “合入develop/main，不做部署了” (Sentinel_3c74d2ed4f9c8191ac6cd7ed884c6c9b), then “继续” (Sentinel_4fbad8a6172081918ed69508f6198e4d). Scope now includes normal push/integration of this patch into both remote branches; deployment, production writes and existing workspace/draft changes remain excluded.
- Root causes: the ordinary full-form freight lock and receipt protection depended on the incoming freight protocol; a locked webpage omitted that protocol. Ordinary embedded saves also retained pre-save payment fields and order/freight revisions. Ordinary manual zero-price fixture was invalid under existing rules.
- Fix: enforce actual-freight lock independently of request protocol, protect collections whenever the order has a stored freight snapshot, refresh authoritative ordinary form state after success, and block stale resubmission if read-back fails. No zero-price relaxation; use full discount for ordinary zero receivable.
- Verification: HTTP RED on latest main accepted both protocol-less reductions; Vue RED retained old revision. GREEN targeted15/44, freight+PR714 repository compatibility28/22, targeted Vue173 including manuals and voucher hydration, actual local HTTP rollback/repeat/split/legal-zero/frozen/independent-status paths. Source manuals updated through existing Vue routes.
- Status: local code and API verification complete; actual browser retest blocked because the current session has no supported browser/screen control tool. Original UI evidence is preserved and is not post-fix evidence. Supplemental free-sample confirmation diagnostics fail on both current/base code (old fixture missing weight; after supplying weight, confirmation omits required freight protocol); not expanded into a sample workflow fix.
- Evidence: ../evidence/followup; acceptance document orderapp-remote/docs/acceptance/2026-10-22-order-payment-acceptance-followup.md. Current source, failure boundaries and cleanup are recorded there at delivery.
- Authorized integration: apply the original 90662ac77 patch separately to develop@c7daa39f and main@08a352704, preserving the later order-drawer cleanup and main-only safeguards. Develop candidate b1b5788e passes targeted49/78, Vue173 and build/changed checks; full backend has195 top-level plus19 subtest failures in15 packages, exactly matching the pristine develop failure set. No added failures, no full-green claim. Final remote SHAs, actual CI records and cleanup are recorded in ../evidence/integration and the task delivery; actual UI retest and missing-jsdom DOM checks remain incomplete. No deployment.

### ORDER-PAYMENT-FREIGHT-REGRESSION-20261022
- Branch: codex/order-payment-freight-regression; initial reproduction base 7684c047ea245c033750ce8b764deecd03ff73c7; integration bases develop11139d4b/main e64779b8.
- Scope: regression fix for SaveOrder freight receipt protection, historical zero grand totals, explicit settlement and deposit preservation. Van subsequently authorized commit/push/integration of this fix into develop and main (Sentinel_10a4690679888191a07f9aa08221f504); deployment and production data access remain excluded.
- Root causes: missing historical total fallback; payment-only edits treated as receivable changes; unconditional replacement of the original deposit.
- Verification: isolated local PostgreSQL RED/GREEN at repository and HTTP levels, independent UpdateOrderStatus and freight-v2/legacy CREATE regressions, payment presentation tests, repository changed/backend checks. Full backend check and pristine develop comparison both have the same 200 failing tests in 15 packages; no new failure names.
- Manuals: orderapp-remote/docs/OP_MANUAL_FREIGHT.md and OP_MANUAL_ORDER_SALES.md, available through existing Vue manual routes.
- Status: implementation complete after business confirmation; both integrated candidates passed targeted15/subtests42, freight integration5, payment presentation3, manual mapping3 and changed checks. Both full backend runs finished with199 failures/15 packages, identical sets and no new failures versus historical baseline200/15; latest original sales packages have the same87 failures. Fix commits: eedae7cf (develop base), efe489dc (main base), identical patch. Root deployment docs separate push/merge from manual deployment; this delivery is code integration only, with no deployment or production writes. Van's Mac/browser acceptance remains pending. Final remote SHAs and CI are recorded in the task delivery report. Evidence: orderapp-remote/docs/acceptance/2026-10-22-order-payment-freight-regression.md.
- Business rules confirmed by Van (2026-10-22, Sentinel_9206b4bb65708191a520edd75e869389): “1、累计收款；2、分开保存”. Voucher amounts are cumulative collection; mixed receivable/payment changes require separate saves. Explicit legacy 已付款 still acknowledges receipt of the balance. This business confirmation applies only to this task; the later integration authorization is recorded above and still excludes deployment/production access.

### 2026-10-26 开发工位逐项点击后续修复
- Branch: `codex/workstation-clickthrough-final`, based on latest `origin/develop@896b4f8ca133bc7594dacc914df0a852d4ae65e2`.
- Scope: 修复包装旧冻结变体入库身份校验与挂耳包装齐套需求低估；按用户要求先逐工位点击收集问题，修复后再部署开发。
- Evidence: `orderapp-remote/docs/acceptance/2026-10-26-development-workstation-clickthrough.md`。
- RED/GREEN: 两个定向隔离 PostgreSQL 回归用例均先失败后通过；`production`、`productspecmigration` Go 包通过；`go build ./...`、`git diff --check` 通过。全量 Go 测试有 7 个 appmain 既有 fixture 错误（缺 `logistics_weight_g`），运行因本机空间不足中止，不记全绿。
- Status: 实施与定向验证完成；等待分支推送、合入最新 `develop`、开发部署及部署后逐卡点验。未触及生产。
- 本轮补充修复：历史包装完工库存身份由精确来源工序事件关联至冻结工单变体；挂耳旧单 WIP 需求按冻结 `planned_inventory_qty`/库存单位计算；开工时为缺少批次关联的本单预留锁定实物库存并留操作日志。三处均有先失败后通过的隔离 PostgreSQL 回归。
- 验证更新：隔离 `production`、`productspecmigration` 与完成 API 定向测试通过；最新 `scripts/verify_kferp.sh backend` 全部 Go 包通过；前端无代码变更，基线 Vue 1626 项和 Vite 构建已通过。开发部署后按钮验收仍待执行；真实未分配工位卡57的13.327kg WIP缺口、工位/排班信息须现场处理。
- 当前分支尚未集成或部署，生产环境仍只读；最终状态以部署后逐卡单据及库存/操作日志只读核对为准。


### PR-713-FULFILLMENT-RECIPIENT-EDIT
- Branch: codex/order-address-spec-validation-20261022; production baseline origin/main@6ce86299.
- Owner/session: Codex / 2026-10-22.
- Status: technical delivery complete; feature/develop e33675e1 pushed; production runtime db427e4d deployed and verified on 2026-10-22. Vue1482/client425/full Go on server and image, isolated PostgreSQL recipient/canonical pricing API and independent review passed. Van business acceptance pending.
- Scope: stock/on-demand direct-ship recipient-only editing preserves original merchandise, pricing, fulfillment, inventory reservations and fees; stable BOM-spec customer quote matching survives manufacturing revision changes without admitting unlisted specifications.
- DEV: DEV-832-RECIPIENT-TRANSACTION; DEV-833-RECIPIENT-EDITOR; DEV-834-QUOTE-SPEC-IDENTITY.
- Verifier: actual Vue setup and API calls, isolated PostgreSQL HTTP/audit/concurrency assertions, scoped/full Vue/Go checks and Vue production build; source manual and acceptance evidence.
- Deployment: KFERP_SKIP_MINIAPP_EXPORT=1 ./deploy_orderapp.sh production passed; source backup orderapp.backup.deploy-20261022130428-db427e4d0c68 and rollback image production-20261022130428-db427e4d0c68 retained. App running/restarts0, DB healthy, protected recipient PATCH401, source/container/public bundle identical. Production order117 data and freight template1/V2 unchanged. Live UI shows dedicated recipient save with original 2x4 bag lines; actual address remains for Van to save.
- Evidence: orderapp-remote/docs/acceptance/2026-10-22-fulfillment-recipient-edit.md; local outputs/order-address-spec-validation-20261022 (raw production reads excluded from commits).
- Notes: reserve_req_id.sh returned PR-713; reserved here to avoid known macOS awk claim failure. Van business acceptance remains pending.

### PR-712-MINIAPP-NAVIGATION-DEDUP
- Branch: codex/miniapp-navigation-dedup-20261022; base origin/develop@7684c047.
- Owner/session: Codex / 2026-10-22.
- Status: technical delivery complete; feature f693f290 pushed, GitHub PR #239 delivered develop/runtime aca709f6; GitHub PR #240 delivered main/production/runtime/package b080846f1f2dc29adef269adfc3cd62ac2f06847 on 2026-10-22. Production preserves main-only guards; receipt update is documentation only. Van business acceptance remains pending.
- Scope: remove duplicate home summaries and price banner, keep one logout; retain processing shipping inside My Orders; fix contextual order links, bottom-tab navigation and effective visibility.
- DEV: DEV-829-HOME-DEDUP; DEV-830-NAVIGATION; DEV-831-NAVIGATION-DELIVERY.
- Verifier: actual Vue rendering/click RED-GREEN, capability/role/theme matrix, existing scoped API authorization tests, full miniapp tests/type/build, Vue manual build, server release gates and DevTools verification.
- Manual: orderapp-remote/docs/OP_MANUAL_CUSTOMER_PORTAL.md and OP_MANUAL_CUSTOMER_FULFILLMENT.md; served by customerPortalManual/customerFulfillmentManual.
- Evidence: orderapp-remote/docs/acceptance/2026-10-22-miniapp-navigation-dedup.md.
- Checks: local mini425, Vue1478, scoped Go API/support, typecheck, production mini/Vue builds and independent review passed. RED/GREEN and runtime baseline captured.
- Delivery: ./deploy_orderapp.sh development and production passed Vue1478/mini425/type/build/fullGo on host+image. Production app restarts0/DB healthy, login200/protected401/manuals+PR-DEV visible; image e48d8364b3a5 matches running tag, container/static doc hashes match promoted source. Source backup orderapp.backup.deploy-20261022115811-b080846f1f2d and rollback image retained. Final export/DevTools/ZIP identical: 24 pages/96 page files/239 runtime files, CRC and SHA256 verified.
- Boundary: no new schema or business-data changes; WeChat upload/review/publication and Van business acceptance are separate.

### PR-708-MINIAPP-ORDER-STATUS-TOP
- Branch: codex/miniapp-order-status-top-20261021; base origin/develop e6d30fc0.
- Owner/session: Codex / 2026-10-21.
- Status: delivered to development a8fe07ba and production dce7b37c on 2026-10-21; automated/local UI/runtime/artifact checks passed; Van product acceptance pending.
- Scope: employee miniapp order detail starts with order/payment/shipping status and a dedicated status editor. Payment after production/shipping must not require editing the whole order or recalculating its frozen lines.
- DEV: DEV-813-STATUS-API; DEV-814-STATUS-TOP; DEV-815-STATUS-DELIVERY.
- Verifier: targeted RED/GREEN miniapp interaction/client and Go service/HTTP tests, isolated database transactions and audit checks, miniapp type/build, full remote deployment gates; employee and sales manuals.
- Deployment: development delivered; Van authorized main integration, production deployment and the formal miniapp package on 2026-10-21. Production branch codex/miniapp-order-status-production-20261021 starts at current main 2efe9bf3 and merges verified develop 5bd6a43c, retaining main-only BOM migration protections. WeChat upload/review/publication remains separate.
- Evidence: orderapp-remote/docs/acceptance/2026-10-21-miniapp-order-status-top.md (technical delivery complete; Van acceptance pending).
- Delivery: feature b47b1aac, runtime/package a8fe07ba618f2b9c0510fa587d0e2129d3b4ff46; source backup /opt/stacks/erp/orderapp.backup.deploy-20261021131604-a8fe07ba618f; rollback image retained. Go/Vue1459/mini389/type/build, isolated PostgreSQL, app running/DB healthy, protected APIs401, manuals/PR+DEV200, 24 pages/96 page files/238 total files and ZIP CRC passed. Final receipt update is documentation-only.
- Production delivery: main/runtime/formal package dce7b37cd6e69f1968864a1110a8fe0efcaa1588; Vue1461/mini393/fullGo/isolated production BOM guards and status API passed. DB backup /opt/stacks/erp-production/backups/pr708-before-status-20261021152313.dump; source backup /opt/stacks/erp-production/orderapp.backup.deploy-20261021152828-dce7b37cd6e6; rollback kferp-orderapp-rollback:production-20261021152828-dce7b37cd6e6; production app running/DB healthy, docs+PR/DEV200 and protected APIs401, 24 pages/96 page files/239 files and ZIP CRC passed. WeChat upload/review/publication pending.
- Notes: reserve_req_id.sh returned PR-708; reserved manually to avoid the known macOS awk multiline-string claim failure.

### PRICE-TABLE-DRAFT-QUOTA-20261021
- Branch: codex/price-table-draft-quota-20261021; production baseline origin/main@973d5481.
- Scope: local bounded regression, user reports production latest-publication load and publish blocked by named batch localStorage quota. No schema, business write or price semantics change.
- Root cause: prior c591b765 protects the old-table backup only; subsequent named batch write still throws outside publish request handling.
- Fix: durable async named-batch storage, legacy draft read compatibility, ordered snapshots and current-scope checks; avoid duplicate standalone cache writes after named hydration.
- Verification: targeted RED/GREEN, full Vue suite/build and existing publication-batch handler checks; production deployment requested by reported environment.
- Manual: orderapp-remote/docs/OP_MANUAL_COSTING.md, served by existing costingManual Vue entry.
- Status: delivered to production b6efdd71 on 2026-10-21; runtime asset, manual and authenticated read-only HTTP checks passed. Targeted54/fullVue1454, mini371/typecheck/build, fullGo on host+image all GREEN; native browser real-quota/save/reload GREEN. No production business publications performed.
- Delivery: feature2b946de6; develop4d03e0cd (Vue1457/build verified after separate integration); main/runtime b6efdd71. Production command KFERP_SKIP_MINIAPP_EXPORT=1 ./deploy_orderapp.sh production. Rollback source orderapp.backup.deploy-20261021112612-b6efdd71d202; rollback image retained. Production excludes the independent PR-707 change. Evidence: docs/acceptance/2026-10-21-price-table-draft-quota.md.

### PR-707-PUBLISHED-ORDER-CATALOG-CONSISTENCY
- Branch: codex/published-order-catalog-consistency-20261021; base origin/develop c591b765.
- Owner/session: Codex / 2026-10-21.
- Status: core production delivery be6f46bc verified (43 families/46 specs); historical frozen/sample compatibility follow-up passed targeted RED/GREEN, final integration/release in progress; Van acceptance pending.
- Scope: diagnose production read-only, unify authoritative selected-publication catalog semantics for ERP/employee miniapp and save validation; preserve exact table/spec/customer boundaries. Prevent recurring publish-to-order visibility regressions through service/API/cross-client fixtures.
- DEV: DEV-810-PUBLICATION-CATALOG-AUTHORITY; DEV-811-CLIENT-CATALOG-CONSISTENCY; DEV-812-PUBLISH-ORDER-REGRESSION-DELIVERY.
- Verifier: targeted RED/GREEN service and HTTP tests, real isolated PostgreSQL publish/order catalog cases, Vue/miniapp tests and builds, full Go and deployment gates; source manuals and acceptance receipt.
- Deployment: integrate verified feature into develop, then main while preserving production safeguards; this thread owns the user-requested production deployment and miniapp package. WeChat upload/review/publication remains separate.
- Evidence: Huangyan (customer487) read-only replay restores43 families/46 specs from5 green-only families; Vue1444/mini372, typecheck/builds/fullGo, isolated PostgreSQL lifecycle and API save guards passed. Acceptance: docs/acceptance/2026-10-21-published-order-catalog-consistency.md.
- Notes: scripts/reserve_req_id.sh reports PR-707; --claim hit known macOS awk multiline-string failure, reserved manually here. Production runtime currently main 973d5481.

### PRICE-TABLE-DRAFT-QUOTA-20261021
- Branch: codex/price-table-draft-quota-20261021; production baseline origin/main@973d5481.
- Scope: local bounded regression, user reports production latest-publication load and publish blocked by named batch localStorage quota. No schema, business write or price semantics change.
- Root cause: prior c591b765 protects the old-table backup only; subsequent named batch write still throws outside publish request handling.
- Fix: durable async named-batch storage, legacy draft read compatibility, ordered snapshots and current-scope checks; avoid duplicate standalone cache writes after named hydration.
- Verification: targeted RED/GREEN, full Vue suite/build and existing publication-batch handler checks; production deployment requested by reported environment.
- Manual: orderapp-remote/docs/OP_MANUAL_COSTING.md, served by existing costingManual Vue entry.
- Status: delivered to production b6efdd71 on 2026-10-21; runtime asset, manual and authenticated read-only HTTP checks passed. Targeted54/fullVue1454, mini371/typecheck/build, fullGo on host+image all GREEN; native browser real-quota/save/reload GREEN. No production business publications performed.
- Delivery: feature2b946de6; develop4d03e0cd (Vue1457/build verified after separate integration); main/runtime b6efdd71. Production command KFERP_SKIP_MINIAPP_EXPORT=1 ./deploy_orderapp.sh production. Rollback source orderapp.backup.deploy-20261021112612-b6efdd71d202; rollback image retained. Production excludes the independent PR-707 change. Evidence: docs/acceptance/2026-10-21-price-table-draft-quota.md.

### PR-704-MINIAPP-STOCK-ORDER-EXPERIENCE
- Branch: codex/miniapp-stock-order-experience-20261019; base origin/develop@758a2f50.
- Status: review; implemented and customer UI/API verified in development; Van product acceptance pending. Development delivery complete at be7338a1; subsequent receipt commit is documentation only.
- DEV: DEV-800 stock purchase/return/draft flow; DEV-801 inventory overview and separate entries; DEV-802 price-session reuse and development delivery.
- Verifier: targeted RED/GREEN (async refresh, drafts, stock aggregation, address normalization, price access), real isolated PostgreSQL/API, full miniapp tests/typecheck/build, Vue tests/build, Go checks, customer UI and development runtime checks.
- Manual: customer portal and price center source manuals; acceptance docs/acceptance/2026-10-19-miniapp-stock-order-experience.md.
- Evidence: miniapp364, Vue1420, Go and isolated PostgreSQL passed; real customer20→22(top-up2)→12 reservation shows10, fees/production and cleanup verified.
- Delivery: development/runtime/package be7338a1, 24 pages/96 page files; 223 code files match the UI-tested project; button 商品下单 auto-saves drafts and stays enabled at zero inventory. Backup/command/runtime evidence in the acceptance receipt.
- Boundary: development only; independent acceptance fixtures; preserve existing Xiqin orders/inventory/drafts; no production or WeChat publication.
- Acceptance correction (2026-10-19): PR-703 left customer307 bindings137/138; PR-704 had mistakenly treated them as pre-existing configuration. Cleared only these unchanged revision1 rows through audited save API (10147/10148). Bindings now empty; on-demand catalog/preview/submit reject missing configuration; current revision2 settings, stock and bill3126 unchanged. Customer mini page re-entry check remains unverified due DevTools input failure. Receipt: docs/acceptance/2026-10-19-xiqin-acceptance-price-bindings.md. Configuration/docs only; runtime/package remains be7338a1.
- Production delivery subsequently authorized by Van: PR #220 merged verified develop into main; production runtime/package0a12b998. Vue1420/mini364/fullGo/isolated PostgreSQL and production API/runtime/artifact checks passed. SSH output timed out but server completed; recovery verified actual deployment and exported matching227-file production artifact. Source/image/DB backups retained, development unchanged; no WeChat upload or final business-acceptance claim. Receipt: docs/acceptance/2026-10-19-customer-stock-production-release.md.

### PR-702-MINIAPP-LOGIN-ENTRY
- Branch: codex/fix-miniapp-login-entry-20261019; base origin/develop@65f915db.
- Status: reproduced in WeChat DevTools, fixed, verified, merged into develop/main and deployed to both environments; WeChat upload and Van business acceptance pending.
- Scope: homepage account login opens password form; explicit logout blocks silent WeChat identity restoration, including late responses and app restart. Normal token expiry recovery remains available.
- DEV: DEV-793-MINIAPP-LOGIN-ENTRY.
- Evidence: docs/acceptance/2026-10-19-miniapp-login-entry.md; targeted RED/GREEN, 338 miniapp tests, typecheck/build and actual DevTools form/logout checks.
- Delivery authorization: Van requested develop then main integration and production deployment on 2026-10-19; WeChat upload/review/publication separate.
- Production integration: codex/release-login-order-copy-20261019 combines origin/main@34a311d1 with verified origin/develop@ab573007; preserves production-only BOM material-output backfill protection and historical delivery receipts.
- Delivery: development ab573007; production c815fb99. Vue1404, miniapp338/typecheck/build, Go/targeted DB, runtime/API/docs/progress and both 24-page artifacts passed. Packages and evidence: /Users/yiiiple-work/KFerp-login-fix-delivery-20261019. Backup and rollback details in the acceptance receipt; production-only BOM backfill protection preserved.

### PR-701-ORDER-DETAILS-COPY
- Branch: codex/order-details-copy-20261018; base origin/develop@491c4655.
- Status: implemented, verified and deployed; development updated to ab573007 and production c815fb99 on 2026-10-19 with the login fix. Van business acceptance and WeChat publication pending.
- Scope: ERP/customer web and employee/customer miniapp list/detail copy saved order text; exclude customer shipping center.
- DEV: DEV-790-ORDER-COPY-API; DEV-791-ORDER-COPY-CLIENTS; DEV-792-ORDER-COPY-DELIVERY.
- Verifier: Go formatter/scoped HTTP/isolated PostgreSQL; Vue and miniapp async clipboard tests, full gates/typecheck/build.
- Manual: existing sales/customer/employee miniapp manuals and help.
- Delivery: pushed feature 1c6f9e11; development c223255bef6949f00ca91ae08e8fef1ca8417547. Service running, DB healthy, shell200, anonymous copy APIs401, invalid ID400. Backup orderapp.backup.deploy-20261018232849-c223255bef69. 24-page/96-file development miniapp exported to /Users/yiiiple-work/KFerp-order-copy-delivery-20261018. Receipt: orderapp-remote/docs/acceptance/2026-10-18-order-details-copy.md.
- Notes: reservation helper returned PR-701; macOS awk claim failed, reserved here.

### PR-697-RESTORE-PRICE-TABLE-SCOPE
- Branch: codex/restore-price-table-order-scope-20261018; base origin/develop@43de729d.
- Status: verified, PR #210/#211 merged and development deployed at 94dca9cf; Van business acceptance pending.
- Scope: 撤回 PR-694/695/696 录单扩展；ERP/员工小程序仅用当前价格表商品规格，临时换规格入口关闭。历史冻结、换算配置与 fa98f276 的价格表中心/样品流程保留。
- DEV: DEV-784-SCOPE-ROLLBACK; DEV-785-SCOPE-HISTORY; DEV-786-SCOPE-DELIVERY.
- RED: /tmp/kferp-scope-red-{api,vue,mini}.log; old API returned 3 BOM specs, both clients offered conversion, copy retained conversion selection.
- Verifier: scoped PostgreSQL HTTP, sample lifecycle regression, full Go/Vue/miniapp tests and builds, local UI, development technical smoke/package.
- ID: scripts/reserve_req_id.sh returned PR-697; recorded here.
- Delivery: development 94dca9cf; healthy app/DB, retired quote HTTP410, docs/PR marker, 24-page/96-file dev package. Backup orderapp.backup.deploy-20261018201622-94dca9cf4934. Receipt docs/acceptance/2026-10-18-price-table-order-scope.md; no production/WeChat upload.

### PR-696-LEGACY-BOM-TIER-TEMPLATE
- Superseded: PR-697 withdraws this order-entry workflow; evidence below is historical.
- Branch: codex/legacy-bom-tier-template-20261017; base origin/develop@a3fe77aa.
- Status: verified, merged and development deployed; Van acceptance pending.
- Scope: 旧表明确关联且未变化的模板直接计算；变化/无法确认时显式确认当前模板；订单冻结真实依据，ERP和员工小程序一致。
- DEV: DEV-781-LEGACY-TEMPLATE; DEV-782-TEMPLATE-CONFIRMATION; DEV-783-LEGACY-DELIVERY.
- Verifier: Go/PostgreSQL HTTP legacy/changed/stale/frozen/copy/security; Vue and miniapp confirmation state/stale responses; full tests/typecheck/build; development smoke/package.
- No migration or published price-table mutation. Keep conversion groups and customer scope unchanged.
- Delivery: PR #208 merged; runtime a892ab5e6b6d911a0f2d81d205b59875394c85a6; Go/isolated DB, Vue1378, miniapp340/typecheck/build passed. Healthy development app/DB, docs and PR marker; 24-page/96-file dev package at /Users/yiiiple-work/KFerp-legacy-tier-delivery-20261017. Receipt: docs/acceptance/2026-10-17-legacy-bom-tier-template.md. No production/WeChat upload/business acceptance.
- ID reservation helper identified PR-696; macOS awk claim failure recorded here.

### PR-695-DEFAULT-SPEC-AUTO-TIER
- Superseded: PR-697 withdraws this order-entry workflow; evidence below is historical.
- Branch: `codex/default-spec-auto-tier-20261017`; base `origin/develop@f9ec1da6`.
- Status: implemented, verified and development deployed; Van acceptance pending.
- Scope: 默认规格按数量自动匹配；非默认规格每次切换后手动选档；历史冻结和换算组保留。
- DEV: DEV-778-BOM-TIER-RANGES; DEV-779-BOM-TIER-CLIENTS; DEV-780-BOM-TIER-DELIVERY.
- Verifier: Go/isolated PostgreSQL HTTP; Vue and miniapp state transitions, stale quotes, history/copy; typecheck/build; local UI; development smoke/package.
- Delivery: PR #206 merged, development runtime `3b5e8639ac0af3835112db3c46f7ce88d2e9359a`; Go/DB, Vue1375 and miniapp337/typecheck/build GREEN. Backup `orderapp.backup.deploy-20261017212055-3b5e8639ac0a`; app running/DB healthy; login200/docs+PR marker OK/anonymous quote401. 24-page/96-file DEV package in `/Users/yiiiple-work/KFerp-auto-tier-delivery-20261017`; receipt `docs/acceptance/2026-10-17-default-spec-auto-tier.md`. Old build-cache cleanup resolved full disk; about1GB remains. No production or WeChat upload.
- Notes: reserve_req_id.sh identified PR-695 but macOS awk rejected claim; recorded here.

### PR-692-PRICE-CENTER-SAMPLES
- Branch: `codex/price-center-samples-20261015`; base `origin/develop@25b377af`.
- Status: implemented, verified and deployed to development on 2026-10-16; Van product acceptance pending.
- Scope: price center employee access and server registration restore; sample application, assignment, atomic sales order, follow-up and shared notifications.
- DEV: DEV-765-PRICE-ACCESS; DEV-766-SAMPLE-DATA; DEV-767-SAMPLE-ORDER; DEV-768-SAMPLE-CLIENTS; DEV-769-SAMPLE-REMINDERS; DEV-770-SAMPLE-DELIVERY.
- Verifier: Go unit/HTTP/isolated PostgreSQL lifecycle and transaction tests; Vue helpers/build; miniapp tests/typecheck/development build.
- Tracking: PR/DEV/UT/API/REV seeds maintained per this request; manual OP_MANUAL_SAMPLES.md.
- Deployment: `fa98f2762b0435662b06d7a77c296b4adecba5fe` deployed via `./deploy_orderapp.sh development`; backup `/opt/stacks/erp/orderapp.backup.deploy-20261016103453-fa98f2762b04`. Runtime/API/five-table checks passed. No production or WeChat publication.
- Evidence: `orderapp-remote/docs/acceptance/2026-10-15-price-center-samples.md`.
- Notes: reservation helper failed on macOS awk; next ID inspected and reserved here.

### PR-691-MINIAPP-PRICE-SEARCH
- Branch: `codex/miniapp-price-search-20261014`; base `origin/develop@c38c8e3b`.
- Owner/session: Codex / Van / 2026-10-14.
- Status: implementation, RED/GREEN, Go/Vue/miniapp gates and 375px component UI verification complete; integration and deployment in progress; Van product acceptance pending.
- Scope: current-table full-text search, dynamic multi-select industry/tag facets, frozen industry-field display, adjacent badges, shared miniapp surfaces and cache upgrade.
- DEV: DEV-761-PRICE-SNAPSHOT; DEV-762-PRICE-FILTERS; DEV-763-PRICE-SURFACES; DEV-764-PRICE-DELIVERY.
- Verifier: Go parser and PostgreSQL/HTTP access tests; miniapp search/cache tests, typecheck/build; Vue full suite/build; DevTools compilation and narrow-screen fixture.
- Manual: OP_MANUAL_BEAN_LIST_CENTER.md, OP_MANUAL_COSTING.md, OP_MANUAL_PAGE_ENTRIES.md.
- Deployment: authorized development then production via feature PR/develop and release PR/main; production miniapp artifact and DevTools import; Van uploads/reviews/publishes.
- Notes: claim helper failed on macOS awk multiline argument; identifier inspected and reserved here without altering the helper.

### PR-690-WECHAT-MENU-ENCODING
- Branch: `codex/wechat-menu-encoding-20261013`; base `origin/develop@b954a388`.
- Scope: preserve UTF-8 and literal URL separators in WeChat menu requests; correct error 40033 guidance; preserve the selected menu and preview protections.
- TDD: literal and stored escaped menus failed before the fix and pass afterward; HTTP tests assert the exact outgoing menu semantics. Official-account Go application and adapter tests pass.
- Records: DEV-760, UT-690, API-690, REV-690; Van phone acceptance pending. Production deployment and real menu readback tracked in `orderapp-remote/docs/acceptance/2026-10-13-wechat-menu-encoding.md`.

### PR-687-UNIFIED-PAGE-ENTRIES
- Branch: `codex/unified-page-entries-20261009`; base `origin/develop@df9c83ba`.
- Status: implementation, tests, PR #190 integration and development deployment complete; Van product acceptance and real WeChat OAuth remain pending.
- Scope: manual page registry; price/function/article targets; draft/publish; miniapp and H5; WeChat OAuth/password; legacy compatibility.
- DEV: DEV-749-PAGE-DATA; DEV-750-PAGE-ADMIN; DEV-751-PAGE-CLIENTS; DEV-752-PAGE-WEB-AUTH; DEV-753-PAGE-DELIVERY.
- Verifier: full Go/Vue suite (1,346 tests), miniapp 268 tests/typecheck/development build; isolated PostgreSQL API race tests; desktop/mobile fixture UI and manual return check. Evidence: `orderapp-remote/docs/acceptance/2026-10-09-unified-page-entries.md`.
- Deployment: `./deploy_orderapp.sh development` deployed `69a53e657df165611fdf14c9134b96e42972de30` on 2026-10-09. Source backup `/opt/stacks/erp/orderapp.backup.deploy-20261009022737-69a53e657df1`; rollback image `kferp-orderapp-rollback:development-20261009022737-69a53e657df1`. Runtime, route/API boundaries and manual smoke passed. Manual entries 0; 46 historical entries have identical before/after hashes; automatic trigger count 0. Official-account, menu publish and web OAuth switches remain 0. Development miniapp exported to `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev`, not uploaded.

### PR-686-PRICE-TEMPLATE-EDITOR-TRIAL
- Branch: `codex/price-template-editor-trial-20261008`; PR #188 merged into `develop` as `57c5b29970c1630f644010067bb6c30bb8276300`.
- Owner/session: Codex / Van / 2026-10-08.
- Status: implementation, review fixes, full gates, develop integration, and development/production deployments complete; Van business acceptance pending.
- Scope: current price-table product/spec selection, unsaved full-template auto trial, isolated results, existing save and publication semantics.
- DEV: DEV-746-PRICE-RULE-DRAFT; DEV-747-PRICE-EDITOR-TRIAL; DEV-748-PRICE-EDITOR-DELIVERY.
- Verifier: `./scripts/verify_kferp.sh all` passed after review fixes; Go full suite, Vue tests including 9/9 targeted editor-trial tests, Vue/Vite production build, and `git diff --check`.
- Manual: `orderapp-remote/docs/OP_MANUAL_COSTING.md` and Vue drawer help.
- Evidence: `orderapp-remote/docs/acceptance/2026-10-08-price-template-editor-trial.md`.
- Deployment: development `57c5b29970c1630f644010067bb6c30bb8276300` deployed 2026-10-09. Backup: `/opt/stacks/erp/orderapp.backup.deploy-20261009004710-57c5b29970c1`; rollback image: `kferp-orderapp-rollback:development-20261009004710-57c5b29970c1`. Go/Vue/miniapp tests and builds passed on the server; `erp_orderapp` and PostgreSQL are running, PostgreSQL is healthy, and `https://dev.qacoohee.com/app/login` returned HTTP 200. Production `aefe1567103c68e4297ab5457a70d8473191489f` deployed 2026-10-09 after integrating verified `develop` (`b390c2b6`) and the BOM startup compatibility fix (`5217b6f4`). Production backup: `/opt/stacks/erp-production/orderapp.backup.deploy-20261009021555-aefe1567103c`; rollback image: `kferp-orderapp-rollback:production-20261009021555-aefe1567103c`. `erp_prod_orderapp` is running, PostgreSQL is healthy, and `https://erp.qacoohee.com/app/login` returned HTTP 200. Server Vue/Vite, Go, and miniapp tests/builds passed (267 miniapp tests, typecheck, and 19-page validation). The miniapp artifact was generated but not uploaded or published to WeChat. Van business acceptance pending.

### PR-685-WECHAT-PRICE-ENTRIES-BY-TYPE
- Owner/session: Codex / Van / 2026-10-08.
- Branch: `codex/wechat-price-entry-types-20261008`; base `origin/develop@49bc988c22f390bff174e56d31b4fad2a9e93839`.
- Status: implementation and review in progress; development deployment pending; Van business acceptance pending.
- Scope: move 公众号管理 to the System Settings tab; create two stable price-list entries per product type (批发 / 一件代发), each manually mapped to one same-type publication version; preserve old paths without exposing them to the new menu selector.
- DEV: DEV-742-WECHAT-TYPE-ENTRY-DATA; DEV-743-WECHAT-SYSTEM-SETTINGS; DEV-744-WECHAT-LEGACY-MENU-COMPAT; DEV-745-WECHAT-DOCS-DELIVERY.
- Verifier:
  - Unit: product-type grouping and independent use slots; old keys excluded from canonical grouping.
  - API/DB: three product types create six unconfigured entries; new tables, versions and owners do not multiply entries; same-type version switch succeeds; cross-type and private-public violations fail.
  - Frontend/build: System Settings tab, price-table shortcut, menu selector and historic path preservation; Vue tests and build.
  - Manual: WeChat, System Settings, Customer Portal and Costing guides updated.
  - Review/acceptance: review the five requirement tables; Van confirms development workflow and responsive UI.
- Deployment: after feature-branch push and clean integration with latest origin/develop, deploy development only. Do not enable the real official account or publish its menu.
- Evidence: `docs/acceptance/2026-10-08-wechat-entry-by-type.md`.

### PR-683-AUTHENTICATED-CONTRACT-DOWNLOAD
- Owner/session: Codex / Van / 2026-10-06.
- Branch: `codex/auth-download-login-path-20261006`; base `develop@c66fc707`.
- DEV: DEV-734-AUTH-LOGIN-ENTRY; DEV-735-CONTRACT-FILE-AUTH; DEV-736-CONTRACT-DOWNLOAD-UX.
- Scope: make `/app/login` explicitly public, prevent protected contract files from advertising Basic challenges, and download stamped PDFs with the app Bearer token plus clear 401/403 messages.
- Verifier: `go test ./...`; `scripts/verify_kferp.sh frontend-tests`; `scripts/verify_kferp.sh frontend-build`; `scripts/verify_kferp.sh changed`.
- Delivery: PR #182 merged into develop as `f248c9b30d93acae0c4011cd064bd99eef69b7e6`; PR #183 merged into main as `aae5afef5548a20cc684bb1e177f8fb49aa4d52e`.
- Status: production ERP deployment is explicitly authorized and pending; this workspace has no authorized Mac SSH key/agent, so the production release script cannot run here.
- Evidence: `orderapp-remote/docs/acceptance/2026-10-06-authenticated-contract-download.md`.

## PR-680 商品创建器 V8 引用产出停用上游（2026-10-02）
- Branch: `codex/product-creator-v8-reuse-20261002`; base `origin/develop@c07697e2`.
- DEV: DEV-728-PC-V8-EXECUTION; DEV-729-PC-V8-RUNTIME; DEV-730-PC-V8-DELIVERY; DEV-731-PC-V8-STARTUP.
- Scope: 物料/商品选择已有后停用专用上游；保留共享依赖；统一校验及事务执行。
- Verifier: Go unit/API/PostgreSQL; Node helpers/runtime; Vue build; browser; full verifier.
- Delivery: PR #177 merged to develop `efb2a2eb8371e2ec4199de2b565b615f5157be81`, deployed development; backup `/opt/stacks/erp/orderapp.backup.deploy-20261002203637-efb2a2eb8371`.
- Live acceptance: template #6 V1 `PR-680 V8 挂耳复用验收-20261002`; runs #63/#64 committed; products #1144/#1145/#1146, BOM #51613/#51614/#51615. Material count unchanged (94); only 3 downstream products/BOM created. Logs contain execution_plan. Source template #5 preserved.
- Status: 1,310 frontend tests, Go/API/PostgreSQL transaction tests, Vite build and browser passed. PR #178/read-only product-input permission deployed as `2f3f411bd344e6579b05a05a467bda1cc796905e`. PR #179 startup backfill guard passed targeted RED/GREEN, merged and deployed with final development source `780d5a1c85b2a1b85bd3bc64d7ddbb74d2b2c10e`; restart verification confirmed no duplicate active BOMs. PR #180 merged to main as `a20a5911a8eab243615545adccdf6d8eb22d8d8b` and deployed to production; release and smoke evidence is recorded in `orderapp-remote/docs/acceptance/2026-10-02-product-creator-v8-reuse.md`. Van business acceptance pending.

## PR-679 商品规格作为 BOM 配方来源的连线提示（2026-10-02）
- Branch: `codex/product-creator-product-component-20261002`; base `origin/develop@1d0042e09871bbb9c9e107eaa2d7718295297fb2`.
- DEV: DEV-727-PC-PRODUCT-SPEC-RECIPE-CONNECTION.
- Scope: 商品节点的档案对象口不能作为配方行；画布标注所有输出口，并在误连档案对象时提示改连商品规格口。商品规格仍可作为配方来源，运行时选择具体规格。
- Verifier:
  - Unit: `product BOM components require and accept the product specification output`，RED 复现为 `incompatible_data_type`，GREEN 为指定错误码且规格口连接通过。
  - API: 不涉及 API 或服务端合同；继续沿用 `item.specs`。
  - Frontend/build: Vue shell 1,306/1,306 tests passed; `npm run build` passed (Vite 8.0.10, 6,650 modules); `git diff --check` passed.
  - Manual: `orderapp-remote/docs/OP_MANUAL_PRODUCT_CREATOR.md` 已补充商品档案口与商品规格口的区别。
  - Review/acceptance: development and production login smoke both returned HTTP 200; Van's hang-ear template business acceptance pending.
- Status: implementation, automated verification, develop/main integration, and development/production deployments complete; Van acceptance pending.
- Deployment: development `c07697e2bc5f4bc6277990994e21ec63c0975321`, backup `/opt/stacks/erp/orderapp.backup.deploy-20261002145234-c07697e2bc5f`, rollback image `kferp-orderapp-rollback:development-20261002145234-c07697e2bc5f`; production `adb8a691cda64d4aa37a887342c5f9dcb13ff8b8`, backup `/opt/stacks/erp-production/orderapp.backup.deploy-20261002150237-adb8a691cda6`, rollback image `kferp-orderapp-rollback:production-20261002150237-adb8a691cda6`. Both `/app/login` smoke checks returned HTTP 200. WeChat Mini Program was not uploaded or published.
- Last update: 2026-10-02.

## PR-678 商品创建器物料角色与命名简化（2026-10-02）
- Branch: `codex/product-creator-material-roles-20261002`; base `origin/develop@2e642b73b63afd335329a57aeeeed3541c561147`.
- Follow-up branch: `codex/product-creator-v7-runtime-followup`; repairs the pre-existing V6 runtime variable label rendering error exposed by browser checks.
- DEV: DEV-724-PC-MATERIAL-ROLE; DEV-725-PC-SIMPLE-NAME; DEV-726-PC-V7-DELIVERY.
- Scope: fix implicit manufactured output publication; V7 removes input presets, chooses existing inputs by default; node-top acquisition mode controls BOM input; ordered text/variable editor.
- Evidence: development template 4 revision 37 has an output without supply_mode, matching the failing regression. No live template/business writes performed.
- Verifier: targeted RED/GREEN graph/resolver/component tests; API lifecycle; PostgreSQL actual material mode; Vue build; `scripts/verify_kferp.sh all`.
- Delivery: PR #172 and #173 merged into `develop`; development source `d7cbf53516c4af4595936dfad0eda29d63fd4d83` deployed on 2026-10-02. PR #175 merged the V6 dependency and V7 release into `main` as `3aa6c8c00a597a3c4334b0c2df7e94310f8a284b`; production deployed from that exact commit the same day. Production backup `/opt/stacks/erp-production/orderapp.backup.deploy-20261002110555-3aa6c8c00a59`; rollback image `kferp-orderapp-rollback:production-20261002110555-3aa6c8c00a59`.
- Status: targeted tests, isolated PostgreSQL, 1305 frontend tests/build, standard full verifier and both remote release gates passed. Production services are healthy; login HTTP 200 and unauthenticated app HTTP 401. Startup added nullable `materials.estimated_unit_price` as required by V6. No production template, product, material or BOM records were edited; WeChat Mini Program was not uploaded/published. Authenticated development browser confirmed the named template editor and validation changed from `valid:false` to `valid:true`, with revision 37/published V13 unchanged. PR-678 is review; DEV-724/725/726 are done. Van acceptance pending.

## PR-677 商品创建器 V6 物料预设、分类与暂估成本（2026-10-02）
- Branch: `codex/product-creator-v6-20261001`; base `origin/develop@16bee722f3aee71c2cb0d4a38f8e847e4b87af4c`.
- DEV: DEV-719-PC-V6-GRAPH-MATERIAL-PRESETS; DEV-720-PC-V6-NAMING; DEV-721-PC-V6-CLASSIFICATION; DEV-722-PC-ESTIMATED-MATERIAL-COST; DEV-723-PC-V6-DOCS-DELIVERY.
- Scope: remove purchase action from V6; support editable multi-row material defaults, ordered variable names, current classifications for newly created objects, and temporary purchased-material cost replaced by receipt cost.
- Verifier: `scripts/verify_kferp.sh all` passed before and after integration; focused product-creator tests 38/38 passed; deployment ran Go/Vue/miniapp tests, typecheck and builds; API module-catalog assertions pass. `ORDERAPP_TEST_DATABASE_URL` is not configured, so separate local PostgreSQL transaction coverage remains unrun.
- Delivery: PR #170 merged into `develop` as `79a17628ddd665c7bdb833595d07105827f6b20b`; deployed to development on 2026-10-02. Backup source `/opt/stacks/erp/orderapp.backup.deploy-20261002003406-79a17628ddd6`; rollback image `kferp-orderapp-rollback:development-20261002003406-79a17628ddd6`; login smoke HTTP 200. No production changes and no WeChat upload.
- Status: implementation, automated verification, merge, and development deployment complete; authenticated browser walkthrough and V6 acceptance template/product run remain because this session has no authenticated browser controls; Van business acceptance pending.

## PR-676 商品创建器物料与零价成本修复（2026-10-01）
- Branch: `codex/product-creator-material-cost-fix-20261001`; base `084c1c26`.
- DEV: DEV-715-PC-RESULT-IDENTITY; DEV-716-PC-MANUFACTURING-SOURCE; DEV-717-ZERO-PURCHASE-COST; DEV-718-PC-CHERRY-REPAIR-DELIVERY.
- Scope: unique current-object results, consumed manufactured-input validation, zero purchased cost, audited correction material 166, template #1 new version.
- Verifier: focused Go/API/PostgreSQL and Node RED/GREEN; `scripts/verify_kferp.sh all`; browser result/default-spec trial.
- Delivery: implementation in progress; development then main/production explicitly authorized; no business data changed yet; Van acceptance pending.

# ACTIVE_REQUIREMENTS

### PR-CUSTOMER-FIXED-QUOTE-RELOAD
- Branch: `codex/customer-fixed-quote`；修复客户固定价输入在发布前恢复草稿时清空。
- Verifier: customer-price-draft、price-table-editor-loading、相关价格表回归、发布 API 与前端构建；见 `orderapp-remote/docs/acceptance/2026-11-03-customer-fixed-quote.md`。
- Deployment: Van 明确要求合入 main 并部署生产；生产价格表和客户报价只读核验，不代为填写或发布。

### PR-676-PRODUCT-CREATOR-BOM-SPEC-TEMPLATE
- Implementation: PR #164 merged into `develop`; deployed integration head `892d99bc9284643f712271ae822a09793bdb0bdb` includes PR #164 and #165. Live acceptance evidence follow-up branch `codex/product-creator-v4-live-acceptance-20260930`, based on current `origin/develop`.
- Owner/session: Codex / Van / 2026-09-30.
- Status: implementation, automated verification, merge, development deployment and successful template-driven product creation complete; Van business acceptance pending.
- Scope: V4 商品创建器将已发布 BOM 规格模板固定配置在商品产出 BOM；运行时从已连接物料/商品规格中选择规格主体，整组复制模板规格、包材、工艺及损耗。
- DEV: DEV-707-PC-BOM-SPEC-TEMPLATE; DEV-708-PC-TEMPLATE-EXECUTION; DEV-709-PC-TEMPLATE-UI-DOCS-DELIVERY.
- Verifier:
  - Unit: productcreator graph/run validation and workflow migration tests.
  - API/DB: product creator V4 publication and template-backed BOM transaction integration.
  - Frontend/build: product creator template selection/preview/runtime tests, Vue shell build, browser verification.
  - Manual: `orderapp-remote/docs/OP_MANUAL_PRODUCT_CREATOR.md`; `orderapp-remote/docs/OPERATION_MANUALS.md`.
  - Review/acceptance: `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-09-30-product-creator-bom-spec-template.md`.
- Deployment: development `892d99bc9284643f712271ae822a09793bdb0bdb` deployed 2026-09-30; backup `/opt/stacks/erp/orderapp.backup.deploy-20260930143701-892d99bc9284`; development login HTTP 200, remote Go/Vue gates and health checks passed. Production and WeChat publication excluded.
- Browser acceptance: template `PR-676 V4 商品规格模板验收-半成品到成品-20260930` published as V2; run #14 committed successfully. Created raw material `PC-MAT-1EE470478F767445`, semi-finished material `PC-MAT-985659443B0AC62C` with default BOM 49999, product 1099 with default BOM 50000/version 3320 and three BOM specs 420–422. Operation log records configuration commit, BOM publication and defaults. Van acceptance pending.
- Last update: 2026-09-30.
- Notes: existing V1–V3 workflows and published versions retain their behavior; Van business acceptance remains pending after development deployment.

### PR-675-PRODUCT-CREATOR-VARIABLES-INPUTS
- Integration: follow-up PRs #159 and #160; final development commit `7ebfbe2a154c6ecd3045f0efd0e041d5d5accef9`.
- Owner/session: Codex / Van / 2026-09-29.
- Status: implementation, automated verification, development deployment, and template-driven product creation complete; Van business acceptance pending.
- Scope: template-scoped naming variables, editable runtime defaults, dynamic multiple BOM recipe inputs, neutral unclassified objects, and responsive/consistent creator forms.
- DEV: DEV-675-PC-GRAPH-V3; DEV-675-PC-NAME-VARIABLES; DEV-675-PC-BOM-INPUTS; DEV-675-PC-RUN-UX; DEV-675-PC-DOCS-DELIVERY.
- Verifier: RED/GREEN Go application/repository/API and Vue graph/variable tests; PostgreSQL persistence tests; 1,281 Vue shell tests; Vite build; full development deployment gates; browser template run, product/material archive and operation-log checks. The specified 1440/1024/768 viewport sweep remains for acceptance.
- Manuals: `orderapp-remote/docs/OP_MANUAL_PRODUCT_CREATOR.md`; `orderapp-remote/docs/OPERATION_MANUALS.md`.
- Deployment: development `7ebfbe2a154c6ecd3045f0efd0e041d5d5accef9` from PR #160 deployed 2026-09-30; production and WeChat publication excluded.
- Example: template #3 V1, `商品创建器V3验收模板-变量多物料-20260930`; run #12 created product 1097 / SKU-001097, materials PC-MAT-CBA341FD5EE2C51A, PC-MAT-E809A09BADB913E9, PC-MAT-10D47433BE655671, and published BOMs 49660/49661. Business acceptance remains with Van.
- Last update: 2026-09-30.

### PR-674-PRICE-TABLE-EDITOR-TABS
- Branch: `codex/price-table-tabs-20260929`; base `origin/develop@7d12711d`.
- Owner/session: Codex / Van / 2026-09-29.
- Status: implementation, automated verification, browser check and development deployment complete; Van business acceptance pending.
- Scope: replace the current named price table selector with keyboard accessible horizontal tabs, keep the configuration action pinned at the right, and move table count/version/copy details below the tabs.
- DEV: DEV-674-NAMED-TABLE-TABS; DEV-674-DOCS-DELIVERY.
- Verifier: frontend RED/GREEN and 96 focused Node tests; focused costing/sales/support Go API regression; Vue build and `verify_kferp.sh changed`; full remote Node/Vue, miniapp, TypeScript, Go and binary gates during development deploy. Desktop/390px browser checks, single/multi-table state, fixed config action and draft restoration verified.
- Manuals: `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-09-29-price-table-editor-tabs.md`.
- Deployment: development `c53fe2ee7b29498d74246c8f20b615de13cea17b` deployed 2026-09-29; backup `/opt/stacks/erp/orderapp.backup.deploy-20260929233908-c53fe2ee7b29`; login HTTP 200. Production and WeChat upload/publication excluded.
- Acceptance: browser keyboard ArrowLeft/ArrowRight and independent table draft restoration verified; Home/End and publish-in-progress disabled state remain for Van’s acceptance. Development business acceptance pending.
- Last update: 2026-09-30.

### PR-672-PRODUCT-CREATOR-WORKFLOW
- Branch: `codex/product-creator-workflow`; base `origin/develop@b2a7729a`.
- Owner/session: Codex / Van / 2026-09-27.
- Status: implementation, automated verification and development deployment complete; Van product acceptance pending.
- Scope: versioned reusable business templates, typed Vue Flow designer, generated run form, validation/preview, safe business configuration commit, and separately resumable purchase/receipt/pricing steps.
- DEV: DEV-672-PC-GRAPH; DEV-672-PC-TEMPLATE-RUN; DEV-672-PC-CONFIG-EXECUTION; DEV-672-PC-TRADE-STEPS; DEV-672-PC-UI-DOCS-DELIVERY.
- Verifier: Go application/repository/API RED/GREEN and PostgreSQL transaction/idempotence tests; Vue unit tests and build; browser canvas/run flow; three business acceptance paths and failure recovery.
- Manuals: `orderapp-remote/docs/OP_MANUAL_PRODUCT_CREATOR.md`, `orderapp-remote/docs/OPERATION_MANUALS.md`.
- Deployment: development `fff9e9534cf2ff2526255b168dbfb67c4463fd43` (PR #146/#147); orderapp running, PostgreSQL healthy, login HTTP 200; production not authorized.
- Evidence: `orderapp-remote/docs/acceptance/2026-09-27-product-creator-workflow.md`; Van still needs the three business-template acceptance paths and remaining browser/recovery checks.
- Last update: 2026-09-29.

### PR-671-PRICE-TABLE-COPY-TIER-CHOICE
- Branch: `codex/price-table-copy-tier-choice-20260924`; PR #141; feature commit `e6bec3ba`; merged to `develop` as `b4f5ad6b1693480c5c7735eb2d4e528a3f253a9f`. Deployment status PR #142; post-deployment evidence updates PR #143/#144.
- Owner/session: Codex / Van / 2026-09-24.
- Status: implementation, automated verification, and development deployment complete; awaiting Van business acceptance.
- Scope: product archive-owner display; grouped industry fields across Vue/share/PDF snapshots; full published price-table copy filtered by current customer product/spec identities; employee auto/manual published-tier selection in ERP and miniapp, preserving customer self-order auto-pricing.
- DEV: DEV-671-01-PRICE-TABLE-COPY; DEV-671-02-PUBLISHED-TIER-VALIDATION; DEV-671-03-ERP-TIER-SELECTION; DEV-671-04-MINIAPP-TIER-SELECTION; DEV-671-05-INDUSTRY-SNAPSHOT-PDF; DEV-671-06-DOCS-DELIVERY.
- Verifier: targeted RED/GREEN Go/API/Vue/miniapp tests; affected Go packages; Vue and miniapp typecheck/build; snapshot/PDF tests; relevant full gates and development acceptance.
- Manuals: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`, `OP_MANUAL_COSTING.md`, `OP_MANUAL_ORDER_SALES.md`, `OP_MANUAL_CUSTOMER_PORTAL.md`.
- Deployment: final development source `f50d51e492a5c2587cf04f84910d5e8ec1e319d1` deployed 2026-09-24 03:23 Asia/Shanghai; previous source `/opt/stacks/erp/orderapp.backup.deploy-20260924031554-f50d51e492a5`; rollback image `kferp-orderapp-rollback:development-20260924031554-f50d51e492a5`.
- Runtime evidence: `erp_orderapp` and `erp_docconvert` running, PostgreSQL healthy; development login HTTP 200; authenticated Vue shell and product/development requirement APIs HTTP 200; PR-671 is `review`, DEV-671-01 through DEV-671-06 are `done`.
- Miniapp: development artifact synced to `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev`; previous artifact retained at `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev.backup-20260924032319-f50d51e492a5`. Production deployment and WeChat upload/review/publication excluded.
- Last update: 2026-09-24.

### PR-668-PR667-COMPLETE-UI-FLOW
- Branch: `codex/pr667-complete-ui-flow-20260916`; baseline `origin/develop@8584038f`.
- Owner/session: Codex / Van / 2026-09-16.
- Status: implementation in progress; Van business acceptance pending.
- Scope: 补齐 PR-667 的 8 个 ERP/小程序界面、共享详情数据、跨页跳转、完整 454g × 100 件生产与 20 件提前预订验收、双环境发布和生产小程序包。
- DEV: DEV-694-SHARED-PROCESSING-DETAIL; DEV-695-ERP-CUSTOMER-PROCESSING-UI; DEV-696-ERP-PRODUCTION-TRACE-UI; DEV-697-MINIAPP-PROCESSING-UI; DEV-698-MINIAPP-ORDER-INVENTORY-UI; DEV-699-VISUAL-FLOW-DELIVERY.
- Verifier: targeted RED/GREEN Go/API/Vue/miniapp tests; PostgreSQL quantity/status invariants; complete verifier; 8 reference-image comparisons; development full-flow and device validation before main/production.
- Manual: `orderapp-remote/docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md`, `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`, `orderapp-remote/docs/OP_MANUAL_STOCK.md`.
- Evidence: `orderapp-remote/docs/acceptance/2026-09-16-pr667-complete-ui-flow.md`.
- Delivery: feature -> develop -> development acceptance -> main -> production; production miniapp artifact and device validation, excluding WeChat review/publication.

### PR-667-CUSTOMER-PROCESSING-RESERVATION-FULFILLMENT
- Branch: `codex/customer-processing-reservations-20260915`; baseline `origin/develop@d111908e`.
- Owner/session: Codex / Van / 2026-09-15.
- Status: implementation, full verification, develop/development/main/production delivery and Codex functional acceptance complete; Van business acceptance pending.
- Scope: 客户代加工按发布 BOM 预览并原子预订物料；一件代发先占客户成品库存、再按申请 FIFO 预订在制产出；不足整单拦截；完工入库自动转为订单批次占用；取消、减产、跨客户和历史兼容按方案处理。
- DEV: DEV-689-PROCESSING-MATERIAL-RESERVATION; DEV-690-PROCESSING-OUTPUT-ALLOCATION; DEV-691-FULFILLMENT-RECEIPT-STATUS; DEV-692-ERP-MINIAPP-UI; DEV-693-DELIVERY.
- Verifier: targeted RED/GREEN Go, PostgreSQL atomicity/concurrency/ownership, API contracts, Vue/miniapp tests and builds, development functional acceptance, production read-only/write-isolated smoke.
- Manual: `orderapp-remote/docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md`, `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`, `orderapp-remote/docs/OP_MANUAL_STOCK.md`, `orderapp-remote/docs/OPERATION_MANUALS.md`.
- Evidence: `orderapp-remote/docs/acceptance/2026-09-15-customer-processing-reservation-fulfillment.md`.
- Delivery: feature -> develop -> development -> main -> production; production explicitly authorized by Van.
- Deployment: development `e0ec50ad18f7a8e2a1a77c29710fe17cb55ea4e8`，previous source `/opt/stacks/erp/orderapp.backup.deploy-20260915233405-e0ec50ad18f7`，rollback image `kferp-orderapp-rollback:development-20260915233405-e0ec50ad18f7`；production `0fb6d24e5b67f27c39f0f9a7523fc0fb3e97c4ba`，previous source `/opt/stacks/erp-production/orderapp.backup.deploy-20260916000423-0fb6d24e5b67`，rollback image `kferp-orderapp-rollback:production-20260916000423-0fb6d24e5b67`。两环境容器与数据库健康、登录页 HTTP 200；微信上传、审核和发布未执行。

### PR-664-CUSTOMER-ORDER-PRICE-BINDINGS
- Branch: `codex/customer-price-bindings-addressbook-20260914`; base `origin/develop@31eb729a`.
- Owner/session: Codex / Van / 2026-09-14.
- Status: implementation in progress; development and production release authorized; Van business acceptance pending.
- Scope: bind one-piece direct ship and product order independently by customer, product type and exact published price-list version; remove portal-side price-list selection; rename product order; add shared ERP/miniapp customer recipient address book.
- DEV: DEV-682-PRICE-BINDINGS; DEV-683-PRODUCT-ORDER; DEV-684-RECIPIENT-ADDRESS-BOOK; DEV-685-DELIVERY.
- Verifier: exact-publication catalog and submit guards; archive/delete binding guard; address ownership/default/concurrency; Go/API/Vue/miniapp targeted RED-GREEN and builds.
- Manual: `orderapp-remote/docs/OP_MANUAL_COSTING.md`, `orderapp-remote/docs/OP_MANUAL_CUSTOMER_PORTAL.md`, `orderapp-remote/docs/OP_MANUAL_ORDER_SALES.md`.
- Delivery: feature -> develop -> development -> main -> production; generate production miniapp package; WeChat upload/review/publication excluded.
- Evidence: `orderapp-remote/docs/acceptance/2026-09-14-customer-order-price-bindings-addressbook.md`.

### PR-663-PUBLICATIONS-SUMMARY-CLEANUP
- Branch: codex/publications-summary-cleanup-20260914
- Owner/session: Codex / Van
- Status: implementation, full gates, development and production final delivery, read-only performance and page verification complete; Van business acceptance pending
- Scope: 发布记录摘要分页、按需详情、请求去重；单张/批量/当前归属类型归档永久清理，保留必要版本标识与审计。
- Verifier: PostgreSQL RED/GREEN、API/权限/原子删除/失效确认、Vue 实际加载流程、完整 backend/frontend、当前及十倍规模真实接口、20 次性能采样。
- Manual: orderapp-remote/docs/OP_MANUAL_COSTING.md
- DEV: DEV-676-PUBLICATION-SUMMARY; DEV-677-PUBLICATION-DELETE; DEV-678-PUBLICATION-UI; DEV-679-PUBLICATION-DELIVERY.
- Deployment: develop → development → main → production；先保留支持 deleted 状态的兼容回滚版本，生产只读验收，不清理真实归档。
- Last update: 2026-09-14
- Evidence: orderapp-remote/docs/acceptance/2026-09-14-publication-summary-cleanup.md
- Notes: 功能版 development `e8fcb782`，production 兼容基础版 `2580b99e`，production 最终功能版 `bc960916`；验收状态同步 development `5c48f4e8`、production `55413e93`。生产回滚镜像 `kferp-orderapp-rollback:production-20260914170318-55413e934237`，兼容基础回滚 `kferp-orderapp-rollback:production-20260914163145-bc960916a136`；生产只读验收未删除归档。每张价格表为独立快照，来源 ID 不构成删除阻断。原工作区保留。reserve_req_id.sh 在 macOS awk 因多行 -v 失败，手动登记其计算结果 PR-663。

Purpose: short-lived coordination for Codex workflows. Keep active requirement ids, branches, verifier commands, deployment ownership, and unresolved blockers here so future sessions do not have to recover this from chat history.

This is not long-term memory. Move durable product/deployment decisions to `MEMORY.md` or source docs, then remove stale entries from this file.

### Simple BUG：财务首页空入账日期报错
- Branch: `codex/finance-dashboard-empty-date-20261112`; base: `origin/develop`.
- Scope: 空白的历史订单处理入账日期按缺失值处理，避免其文本转日期时令财务首页加载失败；不修写业务数据。
- Reproduction: 生产财务首页返回 `SQLSTATE 22007`；生产只读 SQL 重放确认空日期文本触发相同数据库错误。
- Status: 回归测试 RED/GREEN；财务 API handler tests、finance PostgreSQL package tests 和 Go 全量通过；待推送并合入 `develop`、`main`，随后按用户要求发布生产。
- Verifier: `TestMonthlySourceTotalsIgnoresAppliedRequestsWithBlankPostingDates`; `go test ./internal/interfaces/http/finance -count=1`; `scripts/verify_kferp.sh backend`; `scripts/verify_kferp.sh changed`。
- Manual: 没有新增入口、字段或操作步骤；财务手册无需更新。
- Deployment: production pending.

## Active


### PR-MINI-RETAINED-STOCK-VISIBILITY-20261129
- Branch: codex/mini-virtual-stock-display-20261129
- Status: implementation and automated verification complete; DevTools customer/preview verification pending an isolated development login; merge and development deployment pending.
- Scope: show pending unreserved retained inventory in mini-program stock dispatch overview and read-only preview.
- Verifier: miniapp customerCatalogInventoryRuntime, stockOrderExperience and customerClosedLoopPages tests; miniapp full tests, typecheck, build; isolated retained-sale and dispatch API tests; WeChat DevTools.
- Production: Xi Qin order SO-20261129-0004 already has 24 pending units; no production business writes.
- Last update: 2026-11-29 Asia/Shanghai.

### PR-737-WAREHOUSE-BATCH-STOCK-ADJUSTMENT
- Branch: `codex/warehouse-batch-stock-adjustment`, based on `origin/develop@d1877487c`, in managed worktree `/Users/yiiiple-work/.codex/worktrees/warehouse-batch-stock-adjustment/KFerp`; PR #312 targets develop and PR #311 targets production main. Final implementation commit: `27db9456b0b7739414a109d04bfc9a868cac8dab`.
- Scope: 按吴国宏仓真实成品批次余额修正初晓、曜石2.0的 454g/227g 库存；保留生产历史、同步汇总和操作日志；规格 0 遗留库存仅可清零。
- Status: service/API/database RED/GREEN complete. PR #312 merged to develop at `7eb69b040cdfcd70ba8283a3f7f994b0ca191457`; PR #311 merged to main at `d5cd5b66c6bee6854feeca72a6ac1920e0efff9a`. Final production preflight passed on that main commit; production deployment and formal stock corrections are complete. Van business acceptance remains open. The full Go suite without external DB, all stock PostgreSQL tests, operation-manual tests (3/3), `scripts/verify_kferp.sh changed`, diff checks, exact-main preflight, API-level production adjustment calls and read-only reconciliation all passed. The broader sales PostgreSQL run still has unrelated shared `EnsureSchema` fixture errors (`orders.is_void`/`ship_status_id` and a missing canonical order item); targeted sales regressions pass. User-authorized cleanup removed 50 unused rollback tags and 21.25GB build cache; root disk is now 51% used with 28GB free. Services and data volumes were preserved during cleanup.
- DEV: DEV-880-FINISHED-BATCH-ADJUSTMENT; DEV-881-WAREHOUSE-CORRECTION-DELIVERY.
- Verifier: `env -u ORDERAPP_TEST_DATABASE_URL -u DATABASE_URL go test ./...` passed; with temporary local PostgreSQL, full `go test ./internal/infrastructure/postgres/stock -count=1` passed; targeted sales regressions `TestShipmentTrackingPrelocksOrdersBeforeFinishedIdentities`, `TestMultiOrderShipmentIdentityLocksAreOrderIndependent`, `TestSourceWarehouseShipmentDeductsBatchAndSummaryTogether`, and `TestSalesShipmentLocksFinishedIdentityBeforeBatchAndSummary` passed; stock HTTP/application tests, `node --test frontend-vue-shell/src/lib/operation-manuals.test.js` (3/3), and `./scripts/verify_kferp.sh changed` passed. New RED evidence: `TestLegacyFinishedTransferSourceOpeningBalanceIsWarehouseScoped` was rejected when another warehouse had a positive batch; the shipment prelock test initially failed to compile because the order-first lock helper was absent. Both regressions pass after fixes.
- Manual: `orderapp-remote/docs/OP_MANUAL_STOCK.md`; frontend manual entry `stockManual` maps to that document in `orderapp-remote/frontend-vue-shell/src/lib/operation-manuals.js`.
- Evidence: `orderapp-remote/docs/acceptance/2026-10-27-wuguohong-warehouse-correction.md`.
- Deployment: production `main@d5cd5b66c6bee6854feeca72a6ac1920e0efff9a` deployed at 2026-10-27 10:32 CST using `KFERP_SKIP_MINIAPP_EXPORT=1 ./deploy_orderapp.sh production`; login smoke HTTP 200. Backup `/opt/stacks/erp-production/orderapp.backup.deploy-20261027103203-d5cd5b66c6be`; rollback image `kferp-orderapp-rollback:production-20261027103203-d5cd5b66c6be`. Formal adjustments 19/20 corrected 初晓 454g 14→1 and 227g 14→4; 曜石2.0 was already at 1/4 and was left unchanged. Final API returned exactly four rows, and read-only database verification matched summary, batch allocations, ledger (211/212), audit logs (8672/8673) and operation logs (256249/256267). Both adjustment reasons contain the submitted text “吴国宏仓库存更正”, missing one “库” compared with the planned wording; the API has no submitted-adjustment reason edit endpoint. No Mini Program package export/upload/publication.
- Last update: 2026-10-27; implementation and production data correction complete, Van business acceptance pending.

### PR-736-FROZEN-RECEIPT-ALLOCATION
- Branches: `codex/production-followup-live-blockers` and `codex/production-frozen-dropship-allocation`; follow-up based on `origin/develop@1acd4452`.
- Scope: user-reported recorded-output receipt and legacy packaging completion blocked at retained-stock allocation; single-card legacy buttons still shown.
- Status: first patch deployed at 21:58 but four newer-variant reservations still failed. The follow-up reproduces those exact failures in isolated PostgreSQL/API tests and is deployed to development; production release is in progress. Van business acceptance pending.
- Integration: first patch develop `1acd4452`; follow-up develop/runtime `78560416ddb53ec5576ed18a201d51f02a8dd9ab`; production main/runtime remains `fc96f6720f67a474e2ba6893e0f27ab5163534dd` until this follow-up release completes.
- Deployment: development runtime `78560416ddb53ec5576ed18a201d51f02a8dd9ab`, login HTTP 200, app running with restart count 0 and PostgreSQL healthy. Source backup `/opt/stacks/erp/orderapp.backup.deploy-20261026223246-78560416ddb5`; rollback image `kferp-orderapp-rollback:development-20261026223246-78560416ddb5`.
- Verification: `TestFrozenProductionReceiptConvertsRetainedSupplyAfterBOMRepublish`, current variant guard, adjacent legacy receipt tests, `workstation-legacy-packaging-runtime.test.js`; full Go, Vue 1,630, miniapp 432, typecheck and 24-page build passed. Production business rows remain read-only.
- DEV: DEV-PR736-01-ALLOCATION; DEV-PR736-02-PACKAGING-UI; DEV-PR736-03-REPUBLISHED-RESERVATION.
- Evidence: `orderapp-remote/docs/acceptance/2026-10-26-frozen-receipt-allocation.md`.
- Last update: 2026-10-26.

### PR-735-PRODUCTION-FOLLOWUP
- Branch: `codex/production-followup-20261026`; base `origin/main@001c65b0`; source remainder `origin/develop@692f09b8`.
- Owner/session: this production follow-up release; only this workflow owns its integration and deployment.
- Authorization: implement approved plan, fix incremental roasting, integrate remaining three features, complete isolated acceptance, merge main and deploy production. Production business records remain read-only.
- Status: released production ac663d9a with readonly runtime proof; user blockers fixed and released in PR-736 at fc96f672. PR-734 already existed on develop; PR-735 reserved manually. Van business acceptance remains pending.
- DEV: DEV-PR735-01 incremental roasting and accounting; DEV-PR735-02 remaining feature integration; DEV-PR735-03 isolated acceptance and release; DEV-PR735-04 bulk weight receipt ledger consistency.
- Verifier: unit/API RED then GREEN; dedicated local PostgreSQL database; Vue tests/build; BOM refresh and multi-source packaging browser acceptance; final server release gates and readonly runtime evidence.
- Evidence: `orderapp-remote/docs/acceptance/2026-10-26-production-followup-release.md`.
- Development integration: PR #306/#307/#308; origin/develop dd603e05083cecbcaab76d506cf983b9fb9c6525; no development deployment.
- Deployment: production ac663d9a on 2026-10-26 21:14 CST; backup/rollback deploy-20261026210439-ac663d9a505a. Main BOM output backfill protections and accepted requirement states preserved.
- Last update: 2026-10-26.


### PR-730-PACKAGING-GROUPED-EXECUTION
- Branch: `codex/packaging-grouped-execution-20261025`; base `origin/develop` 4457e1e536c23a36596869594707428eab7b6c82.
- Owner/session: Codex / 2026-10-25.
- Status: implementation and development click-through completed; merged to `main` and production app deployed at `d064197308c5c98561df2a6ead04d2bc8639784a` on 2026-10-26. Production checks were read-only; no work-order completion, receipt, or inventory-location repair was performed. Site operation and Van business acceptance remain pending.
- Scope: group equivalent packaging tasks, show unique WIP/source availability, fix old singleton task quantity resolution and duplicate issue controls, atomic grouped completion, remove workstation replan action, repair confirmed batch locations and reservation warehouses.
- DEV: DEV-PR730-01 grouping/readiness and old task quantity; DEV-PR730-02 grouped issue/completion; DEV-PR730-03 audited location correction and reservation migration; DEV-PR730-04 browser, manuals, release evidence.
- Verifier: baseline RED captured at `/tmp/kferp-pr730-red`; targeted real-PostgreSQL HTTP completion/replay tests pass. Release candidate `scripts/verify_kferp.sh all` passed (Go suite, Vue 1,613/1,613, Vite build); production server preflight/deploy passed Vue 1,613, miniapp 432 plus typecheck/build, full Go suite, image build, and HTTPS smoke. Production authenticated shell and workstation asset returned 200; see `orderapp-remote/docs/acceptance/2026-10-26-production-workstation-release.md`.
- Deployment: clean-main release commit `d064197308c5c98561df2a6ead04d2bc8639784a`; production image `sha256:6431817fb3d6468dfd4732836fbf86e11c260143449c4ac054df13f1d6b9ce69`, app restart count 0, PostgreSQL healthy, 12 GB free. Source backup `/opt/stacks/erp-production/orderapp.backup.deploy-20261026181159-d064197308c5`; rollback image `kferp-orderapp-rollback:production-20261026181159-d064197308c5`. Miniapp artifact synced locally but not uploaded/published to WeChat. Real work-order completion and inventory corrections remain for site staff.
- Last update: 2026-10-26

### ORDER-DRAWER-CLEANUP-20261022
- Production follow-up: PR #244 merged, main/runtime 08a352704fcc9f3704345cdc0d312e0e18d638e9 deployed 2026-10-22 20:58 Asia/Shanghai via KFERP_SKIP_MINIAPP_EXPORT=1 ./deploy_orderapp.sh production, exit0. Full server Vue1498/mini425/typecheck/build/Go/image-Go gates passed. Image sha256:ec163a32f6f47111ff334bbb17ecc237ac9ee573753067105fccae1864e71a01, restart_count0. Public bundles and manuals match container; protected anonymous API401, authenticated shell/requirements/docs200; DEV row visible. Real order117 read-only UI confirms sender, one A fee card and one bottom save. Orders115/117 snapshot hashes unchanged; development app start unchanged, both databases healthy. Backup /opt/stacks/erp-production/orderapp.backup.deploy-20261022205007-08a352704fcc; rollback image kferp-orderapp-rollback:production-20261022205007-08a352704fcc. No local miniapp export or WeChat upload; Van business acceptance pending. Release logs/production-runtime-smoke.json/production-bottom-save.png in evidence directory.
- Branch: codex/order-drawer-cleanup-20261022; base origin/develop b28d91c7.
- Scope: refresh-safe sender display, one bottom save button, one fulfillment fee summary in area A including recalculation. PR-714 follow-up; DEV-ORDER-DRAWER-CLEANUP.
- Status: PR #242 merged and development deployed 05692ae0da240383f1f9fe6cd45d6fca8b1fdbdd at 2026-10-22 20:35 Asia/Shanghai. DOM 8/8, frontend 1498/1498, full Go and HTTP passed; server frontend/miniapp 1498/425, typecheck/build and image Go gates passed. Local browser checked; runtime smoke passed. Production excluded; Van business acceptance pending.
- Verifiers: node --test src/lib/fulfillment-full-edit-dom.test.js; frontend suite/build; existing fulfillment HTTP tests; local browser fixture.
- Evidence: outputs/order-drawer-cleanup-20261022/. Production release authorized in this follow-up; production business orders stay read-only.
- Delivery: KFERP_SKIP_MINIAPP_EXPORT=1 ./deploy_orderapp.sh development; image sha256:a9606dd940cb8e60651cf640e8167d29b0ee8fb71cd04229d2dbe6553faaf013. Public main/Orders/OrderEntry bundles match container, docs/API200 and anonymous protected API401, DEV-ORDER-DRAWER-CLEANUP visible. Source backup /opt/stacks/erp/orderapp.backup.deploy-20261022202604-05692ae0da24; rollback image kferp-orderapp-rollback:development-20261022202604-05692ae0da24. Production app start/image unchanged, both databases healthy; no local miniapp export or WeChat upload.

### PR-681-PRODUCT-CREATOR-CATEGORY-ROOT-OPTIONS
- Branch: `codex/product-creator-category-root-options-20261002`; base `origin/develop@780d5a1c`
- Owner/session: Codex / Van / 2026-10-03
- Status: implementation, full gates, development deployment, and production deployment complete; Van business acceptance pending
- Scope: show selected classification template names (large categories) alongside nested categories in the creator drawer; permit a new object to be assigned directly to an enabled template root and display it under that heading.
- DEV: DEV-732-PC-CATEGORY-ROOT-OPTIONS
- Verifier:
  - Unit: business-group root options/search, root assignment display, price-list scope, and service validation.
  - API: `POST /api/business-group-assignments` accepts root assignment; creator transaction persists it with audit.
  - Frontend/build: 43 targeted Vue tests; 1,313 full Vue tests and Vite build passed on the production candidate; Go full suite passed. Deployment script passed miniapp tests (264), type-check/build, container Go tests, and HTTPS login smoke in both environments.
  - Manual: `orderapp-remote/docs/OP_MANUAL_PRODUCT_CREATOR.md`.
  - Review/acceptance: `orderapp-remote/docs/acceptance/2026-10-03-product-creator-category-root-options.md`; Van business acceptance pending.
- Deployment: `develop` `5c34c51e2b4af63c95714b59be7bddd1e57c0196` deployed; source backup `/opt/stacks/erp/orderapp.backup.deploy-20261003005453-5c34c51e2b4a`. `main` `e5fcd41439be0ae7f078cd8edc533b40f4d6f286` deployed; source backup `/opt/stacks/erp-production/orderapp.backup.deploy-20261003011601-e5fcd41439be`, rollback image `kferp-orderapp-rollback:production-20261003011601-e5fcd41439be`. Both public login smoke checks returned HTTP 200.
- Last update: 2026-10-03.
- Notes: preserve existing object classifications and child-category behavior; root assignments use group_item_id=0.

### PR-676 商品创建器 V5 后续：工艺接线与命名即时预览
- Branches: V5 PR #167 and ordinary-preview fix PR #168 merged into `develop`; evidence follow-up branch `codex/product-creator-v5-acceptance-evidence-20261001`.
- Owner/session: Codex / Van / 2026-10-01.
- Status: implementation, RED/GREEN/API/UI checks, development and production code deployment, and V12 run #19 product creation complete; PR-676 remains `review` pending Van business acceptance.
- Scope: V5 material/product BOMs each accept one connected process route; shared routes, independent per-BOM run override, per-spec route preview/results/audit, and live name composition preview with non-persistent examples; V1–V4 releases/runs remain unchanged.
- DEV: DEV-710-PC-V5-ROUTE-CONNECTION; DEV-711-PC-V5-ROUTE-OVERRIDE; DEV-712-PC-NAME-LIVE-PREVIEW; DEV-713-PC-V5-DOCS-DELIVERY; DEV-714-PC-V5-PREVIEW-ROUTE-LOOKUP.
- Verifier: `scripts/verify_kferp.sh all` passed (Vue 1,293 tests and Vite build); V5 PostgreSQL preview/commit tests and Go all passed; targeted regression reproduced and fixed ordinary preview without a transaction. Browser preview succeeded, created records were verified in 操作日志, and product specs/default BOM were verified in 商品档案. Additional PostgreSQL BOM-package legacy failures are recorded in the acceptance file.
- Manuals/evidence: `orderapp-remote/docs/OP_MANUAL_PRODUCT_CREATOR.md`; `orderapp-remote/docs/OPERATION_MANUALS.md`; `orderapp-remote/docs/acceptance/2026-09-30-product-creator-v5-process-preview.md`.
- Development: V5 PR #167 and fix PR #168 merged; final commit `25889c3304eadf4c330942dae80c46cfb2b6c033` deployed with login HTTP 200; backup `/opt/stacks/erp/orderapp.backup.deploy-20261001002453-25889c3304ea`; rollback image `kferp-orderapp-rollback:development-20261001002453-25889c3304ea`. Template V12 run #19 committed product `SKU-001101`, semi-finished material, two BOMs and three specs; operation logs verified. Production and WeChat publication were excluded from that development-stage delivery.
- Production: Van authorized release on 2026-10-01; `develop` merged into `main` at `96e87fe84575bbbd1ce63b4f618a76325fe7757d` and deployed. `erp_prod_orderapp` is running with restart count 0; PostgreSQL is healthy; external login HTTP 200 and unauthenticated `/app/` HTTP 401. Source backup `/opt/stacks/erp-production/orderapp.backup.deploy-20261001024102-96e87fe84575`; rollback image `kferp-orderapp-rollback:production-20261001024102-96e87fe84575`. The mini-program was not synced to the local DevTools directory, uploaded, reviewed, or published.
- PR-676 remains `review` until Van accepts the business behavior.
- Last update: 2026-10-01.

### PR-673-PRODUCT-CREATOR-BOM-TEMPLATE
- Branch: `codex/product-creator-bom-template-20260928`; base `origin/develop@26150f1b`.
- Owner/session: Codex / Van / 2026-09-29.
- Status: implementation and automated verification in progress; development delivery authorized; Van acceptance pending.
- Scope: simplify module catalog to material/product/process data and BOM assembly/purchase actions; support BOM-centric generated outputs and configurable defaults while keeping material single-spec and product BOM multi-spec; hide conditions/pricing in new templates and preserve legacy runs.
- DEV: DEV-703-PC-GRAPH-CONTRACT; DEV-704-PC-BOM-EXECUTION; DEV-705-PC-RUN-UI; DEV-706-PC-DOCS-DELIVERY.
- Verifier: targeted Go application/repository/API and PostgreSQL transaction tests; Vue graph/API/form tests and build; development browser creation of a two-BOM, two-route product workflow.
- Manuals: `orderapp-remote/docs/OP_MANUAL_PRODUCT_CREATOR.md`, `orderapp-remote/docs/OPERATION_MANUALS.md`.
- Deployment: authorized to merge to `develop` and deploy development; production not authorized.
- Last update: 2026-09-29.

### PR-662-BEAN-LIST-PERFORMANCE
- Branch: `codex/bean-list-performance-20260914`; base `origin/develop@6ad5b11a`.
- Owner/session: Codex / 2026-09-14.
- Status: implementation, PostgreSQL performance verification, development deployment `a59a8741` and production deployment `47cb515b` complete; Van business acceptance pending.
- Scope: locally disable JIT for the expensive price-list read transaction, materialize BOM unit-cost aggregation once, and scope BOM-spec projection to returned parent products without changing API or UI behavior.
- DEV: DEV-674-COSTING-QUERY; DEV-675-COSTING-PERFORMANCE-DELIVERY.
- Verifier: targeted RED/GREEN; costing repository/application/API packages; real PostgreSQL single-connection failure/cancel/concurrency; production-data read-only 20-run customer/public P95; full backend gate before integration.
- Manual: no update required because the existing refresh controls and user workflow are unchanged.
- Evidence: `orderapp-remote/docs/acceptance/2026-09-14-bean-list-performance.md`.

### PR-661-PRODUCTION-LOG-WORKSPACE
- Branch: `codex/production-log-workspace-20260913`; base `origin/develop@0fc27ba5`.
- Owner: Codex; acceptance Van pending.
- Scope: 生产日志统一白底浅绿摘要、紧凑列表与右侧详情；明确查询、真实分页、数量单位及批次追溯；只读历史记录。
- DEV: DEV-671-LOG-QUERY; DEV-672-LOG-WORKSPACE; DEV-673-LOG-DELIVERY.
- Verifier: targeted RED/GREEN, Go/API and isolated PostgreSQL paging/date/context tests, Vue interaction/unit tests and build, desktop/narrow browser evidence.
- Delivery: 用户授权 develop 开发环境 → develop 合入 main → 正式环境；保留各环境配置与业务数据，使用干净克隆，不发布微信。
- Status: 已完成双环境发布与技术/页面验收。development `2f5625ae172454093a9942dde5a57300ae03b316`；production `b263fe746d066057da8090f695a4b7e2444f441d`。Go全包、Vue1236、真实PostgreSQL、构建与截图通过；Van业务验收待进行。
- Evidence: orderapp-remote/docs/acceptance/2026-09-13-production-log-workspace.md.
- Coordination: 原本地预留 659 与并行已合入需求撞号，改用 PR-661 / DEV-671–673；测试隔离数据与证据目录沿用 659 标识。

### PR-660-PRICE-TIER-FIXED-ORDER-CATEGORY
- Branch: `codex/price-tier-fixed-order-category-20260913`; base `0fc27ba5`.
- Owner/session: Codex / 2026-09-13
- Status: implementation, full verification, development and production deployment, and read-only browser acceptance complete; Van business acceptance pending.
- Scope: mixed pricing-rule/fixed-price tiers with stable tier identity; spec-tier fixed-price draft and publication snapshots; row override/revert; order entry categories sourced from selected published price lists.
- DEV: DEV-667-PRICE-TIER-MODE; DEV-668-SPEC-TIER-FIXED-PRICE; DEV-669-ORDER-PUBLISHED-CATEGORY; DEV-670-PRICE-TIER-DELIVERY.
- Verifier: targeted Go/Vue RED-GREEN; published-row validation and old snapshot compatibility; full Go/Vue/build; development browser acceptance; production read-only smoke.
- Manual: `orderapp-remote/docs/OP_MANUAL_COSTING.md` and `orderapp-remote/docs/OP_MANUAL_ORDER_SALES.md`.
- Acceptance: `orderapp-remote/docs/acceptance/2026-09-13-price-tier-fixed-order-category.md`.
- Development: runtime `6304bc91059352a6ca2810ed2592fd6ac713536f`; source backup `/opt/stacks/erp/orderapp.backup.deploy-20260913232913-6304bc910593`; rollback image `kferp-orderapp-rollback:development-20260913232913-6304bc910593`; application running with restart count 0.
- Production: runtime `d1db829aeca709435129a3a37b3a84eab575ef3a`; source backup `/opt/stacks/erp-production/orderapp.backup.deploy-20260913233941-d1db829aeca7`; rollback image `kferp-orderapp-rollback:production-20260913233941-d1db829aeca7`; application running with restart count 0 and PostgreSQL healthy. Existing published price lists were read only during browser smoke; no order or price data was saved.
- Notes: reservation helper initially selected PR-659 but its macOS awk multiline placeholder failed; concurrent development claimed PR-659 and DEV-664 through DEV-666 before integration, so this requirement moved to the next free IDs.

### PR-659-MINIAPP-SHARE-SCOPE
- Branch: `codex/miniapp-production-share-20260913`, base `0fc27ba5767ad93547ec9433f684a4c20d5b1e37`.
- Owner/session: Codex / 2026-09-13
- Status: implementation complete; targeted RED/GREEN, Go full package test, Vue full gate, miniapp 246/246, typecheck and production-mode build passed. DevTools follow-up found the global mixin did not emit page share lifecycles; all 14 declared pages now register them directly and the artifact verifier rejects the old broken package. Initial integration reached `develop` at `f9a54f8e` and `main` at `ffb6926d`; follow-up integration, production ERP deployment and package regeneration are in progress. WeChat upload, review and publication remain pending.
- Scope: restore WeChat page sharing and let an employee administrator choose admin-only, employee, or everyone scope. Default employee; shared cards open the safe miniapp home without business identifiers.
- DEV: DEV-664-MINIAPP-SHARE-POLICY; DEV-665-MINIAPP-SHARE-UI; DEV-666-MINIAPP-SHARE-DELIVERY.
- Verifier: share policy API roles/defaults/validation; transactional readable audit setting; miniapp share-menu visibility, API helpers, every declared page's source and built lifecycle registration, profile source contract, typecheck and production-mode build.
- Manual: `orderapp-remote/docs/OP_MANUAL_MINIAPP_EMPLOYEE_ERP.md`.
- Acceptance: `orderapp-remote/docs/acceptance/2026-09-13-miniapp-share-scope.md`.
- Release: fixed package `/Users/yiiiple-work/KFerp-miniapp-mp-weixin`; previous production package retained as a timestamped sibling backup. Rebuild the package after this evidence commit reaches the final `main`, then verify `RELEASE_INFO` matches that commit.
- Notes: reservation helper selected PR-659 but its existing macOS awk multiline placeholder failed; PR-659 was confirmed unused and reserved here manually.

### PR-658-PRODUCTION-ROSTER-RELIEF
- Branch: `codex/production-roster-relief-20260913`; base `cdd6768c`.
- Owner/session: Codex / 2026-09-13
- Status: 已合入 develop 并部署 development，技术与隔离页面验收完成；Van 业务验收待进行。RED/GREEN、Go 全包、Vue 1225/1225、针对性真实 PostgreSQL、构建通过。扩大 PostgreSQL 17 项失败与未修改 develop 基线一致，无新增。
- Scope: reliable ordered backup selection, live roster preview, daily manual owner and bulk replacement, leave relief.
- DEV: DEV-661-ROSTER-RELIEF; DEV-662-ROSTER-ADJUSTMENT-UI; DEV-663-ROSTER-RELIEF-DELIVERY.
- Verifier: resolver and edit unit tests; PostgreSQL API lifecycle, conflict, replay and rollback; Vue interaction tests and build; isolated browser writes and screenshots.
- Deployment ownership: Codex PR-658 / 2026-09-13; feature `ae3c240c16bacf03a07d9a7821e2ec3af75b3c9e` pushed, GitHub PR #120 merged as `9e143dd5542e9d105e944eada59a51763452b84a`; clean-clone `KFERP_SKIP_MINIAPP_EXPORT=1 ./deploy_orderapp.sh development` completed. Release metadata, feature/UI/manual hashes and external API checks agree; application restart count 0. Evidence follow-up branch: `codex/production-roster-relief-delivery-20260913` (docs only).
- Rollback: source `/opt/stacks/erp/orderapp.backup.deploy-20260913205817-9e143dd5542e`; image `kferp-orderapp-rollback:development-20260913205817-9e143dd5542e`.
- Real data: 已按核实关系为智烘 id3 补存刘祎泊 id10 为替补，主负责人段其晶 id6 及其他配置不变；周二/四/六返回 backup=10。出勤、临时安排、排班 V3 与原未保存页面保留；操作日志 2026-09-13 21:07:08 可查。其他工位没有推测补人。
- Manual: orderapp-remote/docs/OP_MANUAL_PRODUCTION.md
- Acceptance: orderapp-remote/docs/acceptance/2026-09-13-production-roster-relief.md

### PR-657-PRODUCTION-ROSTER-AUTO-DISPATCH
- Branches/PRs: main implementation #114; partial replan #115; initial roster copy #116; personal empty state #117; factory empty state and replan units #118; final evidence on `codex/production-roster-acceptance-evidence-20260913`.
- Owner/session: Codex / 2026-09-13
- Status: implementation, `develop` integration, development deployment and read-only browser acceptance complete; awaiting Van business acceptance; production excluded.
- Scope: weekly employee attendance, workstation primary/ordered backup ownership, automatic task dispatch, workstation handover, and atomic unstarted-demand replan.
- DEV: DEV-657-PRODUCTION-ROSTER-DATA; DEV-658-PRODUCTION-ROSTER-UI; DEV-659-PRODUCTION-AUTO-DISPATCH-HANDOVER; DEV-660-PRODUCTION-DEMAND-REPLAN.
- Verifier: roster/owner unit tests; handler and isolated PostgreSQL lifecycle; automatic job-card start guards; replan transaction/idempotency/shared-upstream tests; full Go/Vue/build; development screenshots.
- Manual: `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md` and Vue page help.
- Acceptance: `orderapp-remote/docs/acceptance/2026-09-13-production-roster-auto-dispatch.md`.
- Deployment: development application `e82904f84693b68a8b1cd40383cb7913a3e3c736`; backup `/opt/stacks/erp/orderapp.backup.deploy-20260913165023-e82904f84693`; rollback image `kferp-orderapp-rollback:development-20260913165023-e82904f84693`.
- Evidence: Go all packages; Vue 1218/1218; miniapp 238/238; Vite build; isolated PostgreSQL roster, dispatch, handover and replan lifecycles; development desktop and 430px screenshots in `/private/tmp/kferp-pr657-acceptance/`. Login page and Vue shell return 200; orderapp is Up and PostgreSQL healthy.
- Last update: 2026-09-13 Asia/Shanghai

### PR-656-WORKSTATION-SINGLE-OWNER-FIXES
- Branch: `codex/workstation-single-owner-fixes-20260913`, base `9b99b00e`.
- Owner/session: Codex / 2026-09-13
- Status: implementation, `develop` integration, development deployment and read-only browser acceptance complete; awaiting Van business acceptance; production excluded.
- Scope: unify workstation task state, batch quantities, WIP readiness, picking actions and start validation; remove collaborator assignment and use one eligible default responsible employee.
- DEV: DEV-656-TASK-STATE-QUANTITY; DEV-656-START-PICKING; DEV-656-SINGLE-OWNER; DEV-656-DELIVERY.
- Verifier:
  - Unit: task filtering, conserved batch allocation, single-owner validation and start identity tests.
  - API: workstation overview, scheduling compatibility, stock preview states and isolated PostgreSQL lifecycle.
  - Frontend/build: workstation/config/scheduling tests, full Vue tests and Vite build.
  - Manual: production and inventory source manuals plus Vue help.
  - Review/acceptance: isolated writes; listed real work orders remain read-only; desktop and narrow screenshots.
- Deployment: development `ad106d4df8295d8c646817039601d6e1694fd32f`; backup `/opt/stacks/erp/orderapp.backup.deploy-20260913014827-ad106d4df829`; rollback `kferp-orderapp-rollback:development-20260913014827-ad106d4df829`.
- Last update: 2026-09-13 Asia/Shanghai
- Evidence: Go all packages, Vue 1209/1209, miniapp 238/238, Vite build and isolated PostgreSQL batch/start/staff lifecycle pass. Development login 200, requirement APIs 200, application running with restart count 0, PostgreSQL healthy and recent production execution error scan 0. PR-656, four DEV records and one REV record are visible. Screenshots: `/private/tmp/kferp-pr656-acceptance/`.
- Notes: reservation helper selected PR-656 but its multiline awk placeholder failed; the unused id was reserved here manually.

### PR-654-PRODUCTION-EXECUTION-BUS
- Branch: `codex/production-execution-bus-20260912`, base `e380b7ec`.
- Owner/session: Codex / 2026-09-12
- Status: implementation, `develop` integration, development deployment and read-only browser acceptance complete; awaiting Van business acceptance; production excluded.
- Scope: simplify work-order list; turn work-order detail into assignment/status bus; execute, pick, report and hand off by workstation task batch; merge job-card records into work-order detail; redesign quality and finished receipt workflows.
- DEV: DEV-654-WORK-ORDER-READMODEL; DEV-654-TASK-EXECUTION; DEV-654-QUALITY-RECEIPT; DEV-654-EXECUTION-UI; DEV-654-DELIVERY.
- Verifier: targeted Go/API/Vue RED-GREEN; isolated PostgreSQL task-batch concurrency and WIP allocation; full backend/frontend/build gates; desktop/tablet/narrow screenshots.
- Manual: `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`, inventory manual, Vue help, and acceptance evidence.
- Deployment: feature/develop/runtime `56f2ca1833964b92ca34cb5585d41f3c7f8a5b37`; backup `/opt/stacks/erp/orderapp.backup.deploy-20260912174636-56f2ca183396`; rollback `kferp-orderapp-rollback:development-20260912174636-56f2ca183396`; production unchanged.
- Evidence: frontend 1199/1199, miniapp 238/238, Go all packages and Vite build pass; PostgreSQL healthy, orderapp restart count 0, Vue shell 200, PR-654 visible; screenshots `/private/tmp/kferp-pr654-acceptance/` cover six pages plus desktop/tablet/narrow layouts.
- Notes: `scripts/reserve_req_id.sh --claim production-execution-bus` selected PR-654 but the local awk rejected its multiline placeholder; PR-654 was confirmed unused and reserved here manually. The first final rollout stopped when rebuild cache filled the development host disk; 22GB of rebuildable Docker cache was removed, PostgreSQL recovered, the prior app was restored, and the same commit then deployed cleanly without business-data changes.


### PR-653-PRODUCTION-AUTO-PICKING
- Branch: `codex/production-auto-picking-20260911`, base `1ef28cdb`.
- Owner/session: Codex / 2026-09-11
- Status: merged and deployed to development; full automated gates and isolated browser workflow pass; awaiting Van business acceptance.
- Scope: WIP-first same-owner multi-warehouse picking suggestions; supply reservation versus WIP readiness; partial transfer; compact material preparation UI.
- DEV: DEV-653-ALLOCATION; DEV-653-WIP-TRANSFER; DEV-653-PREPARATION-UI; DEV-653-DELIVERY.
- Verifier: isolated PostgreSQL API/concurrency/ownership/partial-transfer tests; allocation unit tests; Vue render tests; backend/frontend/build gates.
- Manual: production and inventory source manuals plus Vue help.
- Deployment: application `52e625721b46e0338bdd5e31ba254ca8986b9e47`; source backup `/opt/stacks/erp/orderapp.backup.deploy-20260912003654-52e625721b46`; rollback `kferp-orderapp-rollback:development-20260912003654-52e625721b46`; production unchanged.
- Notes: reservation script selected PR-652 but macOS awk rejected multiline placeholder; reserved here manually, then reassigned to PR-653 after concurrent PR-652 integration. Other worktrees are untouched.

- Evidence: orderapp-remote/docs/acceptance/2026-09-11-production-auto-picking.md; screenshots /private/tmp/kferp-pr653-acceptance/.
- Last update: 2026-09-12 Asia/Shanghai. PR review, all four DEV done; status writes audited.

### PR-652-PRODUCTION-PLAN-UNIFIED-DRAFT
- Branch: codex/production-plan-unified-draft-20260911
- Status: implementation, isolated acceptance, develop integration, and development deployment complete; awaiting Van product acceptance. Deployment ownership released.
- Scope: 创建前两步、统一草稿详情、撤销重建、地址恢复、保存与离开保护、桌面与窄屏 UI。
- DEV: DEV-652-UNIFIED-DRAFT; DEV-652-CREATION-UI; DEV-652-RECOVERY; DEV-652-DELIVERY.
- Verifier: actual Vue handlers; isolated PostgreSQL/API lifecycle; Go/Vue tests and build; screenshots.
- Manual: orderapp-remote/docs/OP_MANUAL_PRODUCTION.md
- Evidence: orderapp-remote/docs/acceptance/2026-09-11-production-plan-unified-draft.md
- Boundaries: PP-0000000113 read-only; writes only to isolated test data; development only.
- Delivery: feature 09c605851376f68354a1fd85d42665803cdf10da -> develop/runtime 4ac8514978470bb8f012c67f4a8fa8464727a222, deployed 2026-09-12 00:14 Asia/Shanghai. Subsequent evidence commit changes documentation only.
- Rollback: /opt/stacks/erp/orderapp.backup.deploy-20260912000655-4ac851497847; image kferp-orderapp-rollback:development-20260912000655-4ac851497847.
- Smoke: release exit 0, authenticated shell 200, login 200, unauthenticated app 303; PR-652 review and four DEV-652 done; live two-step preview and draft/cancelled detail verified read-only. PP-113 status/revision/cancelled_at unchanged.
- Evidence artifacts: /private/tmp/kferp-pr652-acceptance/01-select.png through 09-development-draft-readonly.png; isolated schema cleaned up.


### PR-651-PRODUCTION-PLAN-CAPACITY-WORKSPACE
- Branch: `codex/production-plan-capacity-ui-20260911`, base `6ce1c5b6`.
- Owner/session: Codex / 2026-09-11
- Status: implementation, dependency-aware ordering revision, develop integration, development deployment, and live browser acceptance complete; awaiting Van product acceptance.
- Scope: group capacity splits by the production plan's actual operation names, preserve task/specification/quantity/order traceability, show task-level coverage in native units, and separate save-draft from readiness confirmation.
- DEV: DEV-651-OPERATION-GROUPING; DEV-651-TASK-COVERAGE; DEV-651-CAPACITY-WORKSPACE; DEV-651-DEVELOPMENT-DELIVERY.
- Verifier:
  - Unit: production-plan capacity grouping/readiness frontend tests and native-unit preview Go tests.
  - API: production-plan split preview/save contract, draft-only guard, validation, and audit tests.
  - Frontend/build: targeted Vue tests, frontend test gate, Vite build, browser interaction, desktop screenshots, and design QA.
  - Manual: `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md` and Vue manual surface.
  - Review/acceptance: development flow with isolated test data; PP-0000000109 stays read-only.
- Deployment: development `455b3df8ed1eb1e2b46ad151dd19a52f18963698`; rollback source `/opt/stacks/erp/orderapp.backup.deploy-20260911211634-455b3df8ed1e`; production excluded.
- Evidence: `orderapp-remote/docs/acceptance/2026-09-11-production-plan-capacity-workspace.md`; final screenshots `/private/tmp/kferp-pr651-acceptance/pp109-capacity-roast.png` and `/private/tmp/kferp-pr651-acceptance/pp109-capacity-package.png`.
- Last update: 2026-09-11 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh --claim production-plan-capacity-ui` selected PR-651 but failed while updating `ACTIVE_REQUIREMENTS.md` because the local awk implementation rejected its multiline program; the id was reserved manually after confirming no existing PR-651/DEV-651 records.

### PR-650-PRODUCTION-PLAN-DETAIL-WORKSPACE
- Branch: `codex/production-plan-detail-ux-20260911`, base `3d272faa`.
- Owner/session: Codex / 2026-09-11
- Status: implementation and latest-develop conflict resolution complete; full merged verification and first deployment passed. Browser acceptance caught and fixed the material-summary field mismatch; revision deployment and screenshots in progress. Van approved the UI target and development delivery.
- Scope: unify frozen production-plan quantities, expose submit readiness, save the draft atomically, and replace the detail drawer with a staged Vue workspace.
- DEV: DEV-650-QUANTITY-AUTHORITY; DEV-650-DRAFT-READINESS-API; DEV-650-DETAIL-WORKSPACE; DEV-650-DEVELOPMENT-DELIVERY.
- Verifier:
  - Unit: production quantity/material/readiness Go tests and produce-plan frontend helper tests.
  - API: production plan detail, atomic draft save, conflict, validation, audit, and submit parity tests.
  - Frontend/build: targeted Vue tests, frontend test gate, Vite build, browser interaction and responsive screenshots.
  - Manual: `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md` and Vue manual surface.
  - Review/acceptance: development flow with isolated test data; PP-0000000109 stays read-only.
- Deployment: development after branch integration; production excluded.
- Evidence: `orderapp-remote/docs/acceptance/2026-09-11-production-plan-detail-workspace.md`; full Go, Vue 1175/1175 and Vite build pass after merging latest develop.
- Last update: 2026-09-11 Asia/Shanghai
- Notes: the initial local reservation selected PR-649, but concurrent integration claimed that id first; this requirement was moved to the next id, PR-650.

### PR-649-PRODUCTION-PLANNING-WORKSPACE
- Branch: `codex/production-planning-workspace-20260910`, base `3d272faa`.
- Owner/session: Codex / 2026-09-11
- Status: implementation and full repository verification complete; integration, development deployment, and browser screenshots in progress.
- Scope: three-step planning workspace, business-first product/material gap review, actionable blockers, editable/recalculable draft, consistent preview/detail quantities, responsive acceptance screenshots.
- DEV: DEV-649-DEMAND-SELECT; DEV-649-GAP-REVIEW; DEV-649-DRAFT-RECALCULATE; DEV-649-SCHEDULE-DELIVERY.
- Verifier: targeted Vue 74/74 and draft-recalculation API GREEN; full Go packages, frontend 1172/1172, changed-file checks, and Vue production build GREEN. Development browser acceptance remains.
- Deployment: development authorized after complete verification; production excluded.
- Evidence: `orderapp-remote/docs/acceptance/2026-09-11-production-planning-workspace.md`.
- Notes: PR-649 is the next available requirement id. Van retains final business acceptance.

### PR-648-PRODUCTION-PLANNING-MULTILEVEL
- Branch: `codex/production-planning-multilevel-20260910`, base `2bd15db4`.
- Status: demand blocking-reason follow-up in progress; branch `codex/production-demand-blocking-reasons-20260910` from `950963ca`. Show the exact blocker outside collapsed order details; keep known sales quantities despite BOM errors. Targeted RED (2 failures) then GREEN (69 tests); development deploy ownership held by this thread. Original page initialization regression remains verified; Van full business acceptance pending.
- Scope: demand preview crash, product/spec/order grouping, standalone material production, cross-plan supply allocation, partial material receipts and quantity-based downstream release.
- DEV: DEV-648-DEMAND; DEV-648-STOCK-PLAN; DEV-648-SUPPLY; DEV-648-PARTIAL-RECEIPT; DEV-648-DELIVERY.
- Verifier: targeted Vue render/helper RED/GREEN, isolated PostgreSQL API/concurrency/cost tests, full Go and Vue/build gates.
- Deployment: development `5f69aed128799fc39778084c40880bbb0cdb8f83` via regression PR #111 (original delivery PR #107 / #108 / #109); script exit 0, frontend 1165/1165 and actual browser verification passed; production excluded.
- Evidence: `orderapp-remote/docs/acceptance/2026-09-10-production-planning-multilevel.md`; 30 isolated API cases, 1164 frontend tests, full Go/build gates.
- Deploy ownership: released. Initialization regression branch `codex/production-plan-initialization-20260910`, base `afa92065`, pushed fix `7b96622c`. Previous demand query: 5 products / 9 rows, 3 selectable / 6 configuration-blocked; both selected GET and unified POST previews succeed. Current rollback source `/opt/stacks/erp/orderapp.backup.deploy-20260910232420-5f69aed12879`. Existing development authentication bypass is unchanged; details in acceptance evidence.
- Notes: reservation script selected PR-648 but macOS awk rejected its multiline placeholder; reserved here instead.


### PR-646-PRICE-TABLE-REFRESH
- Branch: `codex/price-table-refresh-20260909`, base `4c3de319`.
- Status: implementation and automated/local Vue verification complete; Van product acceptance pending.
- Scope: independently refresh product/BOM specification candidates and current price table template calculations without restoring the entire draft.
- DEV: DEV-646-SELECTION-REFRESH; DEV-646-PRICE-REFRESH.
- Verifier: 12 refresh regression tests and 13 HTTP tests pass (0 skip); frontend 1148/1148 and build; full backend and repository checks pass. Local desktop/390px interactions verified with fixture APIs.
- Evidence: `orderapp-remote/docs/acceptance/2026-09-09-price-table-refresh.md`.
- Deployment: merge to develop only; no application deployment or business price publication.

### PR-645-MATERIAL-STOCK-BOM-MOVE
- Branch: `codex/material-stock-bom-move-20260909`, base `32279ff6`.
- Status: implementation and verification complete; development/production orphan inventory cleanup complete (12/23 materials, remaining 0/0); Van product acceptance pending.
- Scope: block material deprecation until all inventory is zero; fix BOM move selection after category collapse; remove inventory remnants of absent/deprecated materials in development and production with backup and audit.
- DEV: DEV-645-STOCK-GUARD; DEV-645-BOM-MOVE; DEV-645-ORPHAN-STOCK-CLEANUP.
- Verifier: real PostgreSQL focused 3 top-level / 6 stock subcases pass, 0 skip; frontend 1136/1136 and build; standard Go gate. Extra real DB materials packages have 2 independently reproduced baseline failures.
- Evidence: `orderapp-remote/docs/acceptance/2026-09-09-material-stock-bom-move.md`.
- Deployment: code integration to develop; this request explicitly authorizes development and production data cleanup. No application deployment requested.

### PR-644-BOM-CATEGORY-FEEDBACK
- Branch: `codex/bom-category-fixes-20260909`
- Status: implemented and verified on latest develop `76c12328`; feature `dd479663`, integration `91ab44e2`; Van business acceptance pending
- Scope: category move feedback, draft response atomicity, template-owned spec identities.
- Deployment: explicitly disabled by Van; merge to develop only.
- DEV: DEV-644-CATEGORY; DEV-644-DRAFT; DEV-644-TEMPLATE
- Verifier: real PostgreSQL focused 6 top-level tests / 0 skips; frontend 1133/1133 and build; backend standard gate; changed checks. Extra DB package has 11 pre-existing failures (baseline 14) and 2 explicitly excluded migration skips.
- Evidence: `orderapp-remote/docs/acceptance/2026-09-09-bom-category-feedback.md`. No production data changes; no deployment.

### PR-639-MATERIAL-UNIQUE-OWNERSHIP
- Branch: `codex/material-unique-ownership-20260908`
- Owner/session: Codex / 2026-09-08
- Status: implementation, integration, development deployment and customer-inventory split complete; awaiting Van product acceptance
- Scope: 物料档案唯一归属本公司或一个客户；取消多客户关联；BOM、库存和客户视图按物料归属隔离；拆分历史客户库存。
- DEV: DEV-639-MATERIAL-OWNER; DEV-639-BOM-STOCK-OWNER-GUARDS; DEV-639-MATERIAL-OWNER-UX; DEV-639-MIGRATION-DELIVERY
- Verifier: targeted Go/API/PostgreSQL and Vue RED/GREEN, full backend/frontend build, migration preflight/apply/rollback evidence, development deployment smoke.
- Deployment: development `715bc7260ef4cfd953ada43a00c0bebd87e958fa`; database backup `/opt/stacks/erp/backups/pr639-material-owner-predeploy-20260908161659-33661519.dump`; migration manifest `3195bc2f1cb80e33`, mappings 8→77 and 66→78, candidates/conflicts now 0; full Go/Vue/build, focused real-PostgreSQL ownership/cutover tests, desktop/390px layout and live API checks passed. Production untouched.
- Last update: 2026-09-08 Asia/Shanghai
- Notes: reservation script failed on macOS awk multiline value; PR-639 manually reserved. Product requirement remains review until Van completes page acceptance.

### PR-638-PRICE-TABLE-ORDERABILITY
- Branch: `codex/price-table-orderability-20260908` (development implementation); `codex/price-table-orderability-production-20260908` (production backport); `codex/pr638-delivery-evidence` (delivery records)
- Owner/session: Codex / 2026-09-08
- Status: implementation, RED/GREEN, production deployment and read-only verification complete; awaiting Van configuration/business acceptance
- Scope: 价格表生成与发布必须符合录单当前 BOM 规格、启用状态及客户范围；历史发布/PDF不回算。
- DEV: DEV-638-ORDERABILITY-GUARD; DEV-638-GENERATION-FEEDBACK; DEV-638-DELIVERY
- Verifier: service/API RED/GREEN, real PostgreSQL authority projection, Vue tests/build and synthetic browser warning/blocking.
- Production evidence: original ce58d4ec; publication #39 V3.0.8 咖啡生豆, 7 parent products/14 prices. After deployment, read-only preflight returns HTTP 400 naming all 7 invalid products; order form remains HTTP 200 with zero green products pending configuration. Historical PDF is HTTP 200 and publication/config/content/PDF hashes are unchanged.
- Deployment: production `a9dd129ef41119d1cd7e82630440c62e4660df98` via `./deploy_orderapp.sh production`, GitHub PR #78; development implementation merged via PR #77 at `5201c0a9b3ec2d8eb1d0e2ce2b1ea7c4905bf3b9`, not deployed in this follow-up. No business data repair, BOM creation or history rewriting.
- Rollback: `/opt/stacks/erp-production/orderapp.backup.deploy-20260908134451-a9dd129ef411`; image `kferp-orderapp-rollback:production-20260908134451-a9dd129ef411`.
- Gates/artifact: full Go, production Vue 1084 tests/build, miniapp 235 tests/typecheck/production build; real PostgreSQL and service/API checks. Production artifact `/Users/yiiiple-work/KFerp-miniapp-mp-weixin`, 14 pages/56 files, release SHA matches; not uploaded to WeChat.
- Evidence: `orderapp-remote/docs/acceptance/2026-09-08-price-table-orderability.md`; local logs `/private/tmp/kferp-pr638-evidence`.
- Notes: reservation script macOS awk error; PR-638 manually reserved here.

### PR-635-NAMED-PRICE-TABLE-BATCHES
- Branch: `codex/named-price-table-batches-20260907`
- Owner/session: Codex / 2026-09-07
- Status: delivered to development; awaiting Van acceptance; deploy ownership released
- Scope: 同商品类型同版本多张命名价格表、默认表、整组发布及 ERP/小程序按表下单。
- DEV: DEV-635-BATCH; DEV-635-EDITOR; DEV-635-ORDER-SELECTION; DEV-635-DELIVERY
- Verifier: targeted Go/API/PostgreSQL and Vue/miniapp RED/GREEN, full backend/frontend/miniapp checks, named PDF rendering and development delivery.
- Deployment: development deployed a29f9178ab700af58a45a3fd4be70bdb38a73213 via GitHub PR #75; script exit 0; API 401/200; source/miniapp fingerprints verified.
- Notes: Evidence: orderapp-remote/docs/acceptance/2026-09-07-named-price-table-batches.md; miniapp /Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev; backup /opt/stacks/erp/orderapp.backup.deploy-20260907230044-a29f9178ab70. Existing optional legacy API fixture failures documented separately.

### PR-631-QUICK-PRICING-MARKUP-ADJUSTMENT
- Branch: `codex/quick-pricing-markup-20260907`
- Owner/session: Codex / 2026-09-07
- Status: implementation and development delivery in progress
- Scope: 商品价格管理的价格计算模板表增加可编辑“快速调整加价率”列，按百分比输入，变更后直接 PUT 保存并立即更新当前模板；失效或旧价格方式模板保持禁用并提示走新建加价率模板。
- DEV: DEV-631-QUICK-MARKUP-COLUMN; DEV-631-IMMEDIATE-SAVE-AND-VALIDATION; DEV-631-DEVELOPMENT-DELIVERY
- Verifier: product-settings RED/GREEN, full Vue tests/build, backend unaffected, development page/API smoke and database/API response verification.
- Deployment: pending; production remains unchanged for this follow-up.
- Last update: 2026-09-07 Asia/Shanghai

### PR-630-MINIAPP-ORDER-COPY-AND-SAVE-REGRESSION
- Branch: `codex/prod-order-save-copy-20260906`
- Owner/session: Codex / 2026-09-06
- Status: implementation and dual-environment delivery in progress
- Scope: 修复生产环境小程序录单保存因订单明细 INSERT 参数错位导致的 `internal error`；在员工小程序订单详情增加“复制订单”，复制客户、商品规格、数量、成交单价、运费、优惠、收件信息和备注到新订单，重置付款/发货状态。
- DEV: DEV-630-ORDER-SAVE-INSERT-REGRESSION; DEV-630-MINIAPP-ORDER-COPY; DEV-630-DUAL-ENV-DELIVERY
- Verifier: targeted Go RED/GREEN, miniapp unit/page contracts, typecheck/build, full release gates, development and production smoke plus saved-order/copy acceptance.
- Deployment: pending; production currently contains the regression and has not been changed in this work.
- Last update: 2026-09-06 Asia/Shanghai

### PR-629-PRODUCT-CATALOG-WAREHOUSE-SOURCE
- Branch: `codex/pr629-acceptance-evidence`（业务代码已通过 PR #63-#69 合并）
- Owner/session: Codex / 2026-09-05
- Status: implementation, guarded migration, development deployment and live acceptance complete; awaiting Van review
- Scope: 商品与物料归属改为客户名称可搜索和“复制到客户”交互；移除商品供料方式；生产计划逐 BOM 组件选择并冻结来源仓与货主；旧客户供料需求迁入统一流程。
- DEV: DEV-629-CATALOG-OWNERSHIP-UX; DEV-629-WAREHOUSE-COMPONENT-SOURCES; DEV-629-LEGACY-SOURCE-CUTOVER; DEV-629-DEVELOPMENT-ACCEPTANCE
- Verifier:
  - Unit/API: component-source helper RED (2 failures) -> full Go GREEN; fulfillment option PostgreSQL RED `p.code` -> GREEN `p.sku_code`
  - Frontend/build: Vue 1077/1077, Vite 6597 modules, miniapp 220/220, typecheck and development build GREEN
  - Manual: orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md; orderapp-remote/docs/OP_MANUAL_PRODUCTION.md; orderapp-remote/docs/OP_MANUAL_ORDER_SALES.md
  - Review/acceptance: development page/API/PostgreSQL production-flow acceptance GREEN; evidence in orderapp-remote/docs/acceptance/2026-09-05-product-catalog-warehouse-source.md
- Deployment: development `04ef34b0ad5b92ae34a9d4ad3c9493ad4494d4eb`; backup `/opt/stacks/erp/orderapp.backup.deploy-20260905221431-04ef34b0ad5b`; rollback image `kferp-orderapp-rollback:development-20260905221431-04ef34b0ad5b`; production untouched.
- Last update: 2026-09-05 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh --claim` failed before writing because the local awk rejects a multiline `-v` value; PR-629 was the next free id and is claimed here directly.

### PR-628-EXPLICIT-CUSTOMER-CATALOG-LINKS
- Branch: `codex/explicit-customer-catalog-links`
- Owner/session: Codex / 2026-09-05
- Status: implementation, development deployment and automated/manual development acceptance complete; awaiting Van review
- Scope: 工厂／客户视图只负责筛选；商品建档显式选择工厂或客户归属；公共商品和物料显式关联一个或多个客户；客户名称标题与跨客户隔离。
- DEV: DEV-628-VIEW-CONTEXT-SEPARATION; DEV-628-PRODUCT-EXPLICIT-OWNERSHIP; DEV-628-MATERIAL-CUSTOMER-REFERENCES; DEV-628-DEVELOPMENT-REPAIR-ACCEPTANCE
- Verifier:
  - Unit/API: full Go GREEN; frontend 1072/1072 GREEN; miniapp 220/220 GREEN
  - Frontend/build: Vite build GREEN
  - Manual: orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md
  - Review/acceptance: development API, PostgreSQL and real-page acceptance GREEN; evidence in `orderapp-remote/docs/acceptance/2026-09-05-explicit-customer-catalog-links.md`
- Deployment: development deployed; guarded repair of products 1073/1074 complete; production untouched.
- Last update: 2026-09-05 Asia/Shanghai

### PR-627-CUSTOMER-FULFILLMENT-MULTI-TENANT
- Branch: `codex/customer-fulfillment-multi-tenant`
- Owner/session: Codex / 2026-09-04
- Status: implementation in progress
- Scope: 履约客户独立商品、客户引用商品、客户供料/工厂供料混合订单、客户仓库存归属与履约工作台价格/库存隔离。
- DEV: DEV-627-CUSTOMER-PRODUCT-REFERENCE; DEV-627-MIXED-SOURCE-ORDER; DEV-627-CUSTOMER-INVENTORY-WAREHOUSE; DEV-627-DEVELOPMENT-ACCEPTANCE
- Verifier:
  - Unit: pending
  - API: pending
  - Frontend/build: pending
  - Manual: orderapp-remote/docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md
  - Review/acceptance: pending
- Deployment: development deployment and scenario acceptance authorized; production untouched.
- Last update: 2026-09-04 Asia/Shanghai
- Notes: Implementation starts from origin/develop@b34a3fd20.

### PR-625-MANUAL-BOM-AND-ORDER-TIER-FIX
- Branch: `codex/pr625-manual-bom-spec-publish`
- Owner/session: Codex / 2026-09-03
- Status: implementation and targeted database/frontend verification complete; full gates, `develop/main` integration and dual-environment deployment in progress; Van page acceptance pending
- Scope: 手工商品 BOM 规格组无需规格模板来源即可发布；ERP 录单兼容价格表 API 的 `min_qty/max_qty`，50 袋正确命中 48+ 档并按所选 BOM 规格库存单位显示。
- DEV: DEV-625-MANUAL-BOM-PUBLISH; DEV-625-ORDER-TIER-API-FIELDS; DEV-625-DUAL-ENV-DELIVERY
- Verifier: production read-only diagnosis; Vue RED first-tier mismatch -> 134/134 GREEN; real PostgreSQL 5/5 focused publish/provenance tests GREEN; isolated production snapshot mini order API returned 201 at 47/袋 without writing production data.
- Deployment: authorized for development and production after full gates; code deployment must not modify BOM, price-list or order business data; Van will perform ERP/miniapp business acceptance.
- Last update: 2026-09-03 Asia/Shanghai

### PR-624-ORDER-BOM-SPEC-PRICE-UNIT-CONSISTENCY
- Branch: `codex/pr624-order-bom-spec-unit-consistency`
- Owner/session: Codex / 2026-09-03
- Status: implementation, full verification, `develop/main` integration and production deployment complete; Van production page acceptance pending
- Scope: 录单按所选 BOM 规格而不是主商品 ID 命中同规格阶梯价；件数阶梯直接使用发布最终价；ERP、小程序及订单快照统一使用 BOM 规格库存单位。
- DEV: DEV-624-BOM-SPEC-TIER-RESOLUTION; DEV-624-ORDER-UNIT-SNAPSHOT; DEV-624-VERIFICATION-INTEGRATION
- Verifier: production `曲奇 / 2Kg袋装 / 13袋` maps to publication 17 V3.0.15 at 162.30/袋; Vue RED 3 failures -> 133/133 GREEN; Vue full 1054/1054; miniapp 219/219 and development build GREEN; backend/full verifier and real PostgreSQL BOM-spec order save/read GREEN.
- Deployment: merged to `origin/develop@b5a480f51675c7bed3db9d0ae4c3c9296291459a` and released through `main@0be05290e709a138f1f4845176430662ef573ed2`. Production source backup `/opt/stacks/erp-production/orderapp.backup.deploy-20260903191546-0be05290e709`; rollback image `kferp-orderapp-rollback:production-20260903191546-0be05290e709`; container healthy with restart count 0, external login HTTP 200, and deployed key-source fingerprints matching the release. No production business data or existing order price was rewritten.
- Last update: 2026-09-03 Asia/Shanghai

### PR-623-LEGACY-PRODUCT-BOM-TEMPLATE-REAPPLY
- Branch: `codex/pr623-legacy-bom-template-reapply`
- Owner/session: Codex / 2026-09-03
- Status: production reproduced; local and real-PostgreSQL GREEN; branch integration and dual-environment release pending
- Scope: 历史单一产出商品 BOM 在规格权威切换尚未完成时，页面点击“重新套用模板”应自动创建保留来源历史的规格组替代草稿，不再泄漏英文多规格校验错误。
- DEV: DEV-623-LEGACY-REAPPLY-ROUTING; DEV-623-TEMPLATE-REPLACEMENT-COPY; DEV-623-PRODUCTION-REGRESSION-DELIVERY
- Verifier: Vue RED missing strategy export -> 45/45 GREEN; replacement-template PostgreSQL transaction GREEN against temporary schema; replacement API GREEN; `scripts/verify_kferp.sh all` GREEN with Go, Vue 1051/1051 and Vite build.
- Deployment: production regression belongs to the current PR-622 release; feature branch must merge through `develop` and `main` before production deployment. No production BOM business data is auto-mutated by deployment.
- Last update: 2026-09-03 Asia/Shanghai

### PR-622-PRODUCT-BOM-SPEC-AUTHORITY
- Branch: `codex/pr622-product-bom-spec-authority`
- Owner/session: Codex / 2026-09-01
- Status: verifying locally; dual-environment release pending
- Scope: 商品档案只保留商品身份；商品规格、条码、库存单位及配方全部收敛到默认已发布生产 BOM 规格，移除历史子 SKU 与 BOM 规格迁移功能，并通过双环境锁定清单完成一次性清理。
- DEV: DEV-622-PRODUCT-BOM-SPEC-ONLY; DEV-622-UNCONFIGURED-PRODUCT-GUARD; DEV-622-LEGACY-SPEC-CLEANUP; DEV-622-DEVELOPMENT-PRODUCTION-DELIVERY
- Verifier:
  - Unit: BOM/product/catalog/runtime authority and cleanup manifest RED/GREEN targeted suites pass.
  - API: product single mode 409, retired product specification routes 404, sanitized product payloads and unconfigured guards pass targeted handler tests.
  - Frontend/build: PR-622 Vue source contracts pass; Vite build GREEN with existing chunk-size warning.
  - Manual: production, inventory/material, costing and order manuals updated to PR-622 current behavior.
  - Review/acceptance: `orderapp-remote/docs/acceptance/2026-09-02-product-bom-spec-authority.md`; full gates and environment reports pending.
- Deployment: pending; development code/data first, then production code/data, followed by removal of one-time cleanup compatibility.
- Last update: 2026-09-02 Asia/Shanghai
- Notes: clean isolated branch from `origin/develop@bf85e0a5b6cc28fed1a8865b91d72ff3bdcdb305`; original dirty worktree is untouched.

### PR-621-DIRECT-PRODUCT-ORDER-STOCK-UNITS
- Branch: `codex/direct-product-order-stock-20260901`
- Owner/session: Codex / 2026-09-01
- Status: development and production delivered; automated three-product production acceptance complete; Van page acceptance pending
- Scope: 直接商品身份订单按商品库存单位预览、预占和发货扣减成品库存，固定使用 `product_id` 与零 BOM 规格字段；旧 SKU 克数库存和 BOM 规格单位库存保持原逻辑。
- DEV: DEV-621-DIRECT-PRODUCT-STOCK-PREVIEW; DEV-621-DIRECT-PRODUCT-SHIPMENT-DEDUCTION; DEV-621-DOCS-PRODUCTION-DELIVERY
- Verifier:
  - RED: direct-product stock preview returned HTTP 400 `spec required`; after preview repair, save still rejected the row as a legacy SKU without weight conversion.
  - GREEN: real-PostgreSQL API test covers preview, reservation, order save, allocated shipment and no-allocation fallback shipment; legacy gram and BOM-spec unit regression cases also pass.
  - RELEASE: full development and production gates passed; development login and production login both returned HTTP 200.
- Deployment: `develop@2d86f7ca` and `main@e9ae4c99` deployed. Production orders `SO-20260901-0001` / `0002` / `0003` used publication `14 / V3.0.5`, shipped with direct-product unit deductions, and left products `924` / `927` / `930` at zero inventory. Development backup: `/opt/stacks/erp/orderapp.backup.deploy-20260901161226-2d86f7cad0b7`; production backup: `/opt/stacks/erp-production/orderapp.backup.deploy-20260901162757-e9ae4c994b24`.
- Last update: 2026-09-01 Asia/Shanghai

### PR-620-ORDER-ENTRY-PRODUCT-CUSTOMER-REFERENCE
- Branch: `codex/order-entry-product-customer-reference-20260901`
- Owner/session: Codex / 2026-09-01
- Status: development and production delivered; production order-form API acceptance complete
- Scope: 录单商品目录识别商品档案的有效客户引用，使客户专属已发布工厂供货价格表可向该客户商品行附加阶梯价；客户显示名和客户货号进入搜索/展示，旧客户商品别名保持优先且不产生重复商品。
- DEV: DEV-620-CUSTOMER-REFERENCE-ORDER-PROJECTION; DEV-620-LEGACY-ALIAS-PRECEDENCE; DEV-620-DOCS-PRODUCTION-DELIVERY
- Verifier:
  - RED: `TestOrderAPIFormUsesProductCustomerReferenceForCustomerPublicationTiers` returned only `customer_id=0`, so customer publication tiers were absent.
  - GREEN: targeted real-PostgreSQL order API test passes for direct-product customer reference, customer display/code, publication tier and legacy alias precedence.
  - Broader Go/release gates and production preflight: GREEN.
- Deployment: `develop@199ef42b` and `main@e9f6d46c` deployed; production order form exposes `生豆-萨其姆-水洗-2026` with publication `12 / V3.0.7` tiers. The active three-product order/shipment goal continues separately.
- Last update: 2026-09-01 Asia/Shanghai

### PR-619-PRODUCT-BOM-SINGLE-OUTPUT
- Branch: `codex/product-bom-single-output-mode-20260830`
- Owner/session: Codex / 2026-08-30
- Status: development-delivered; Van page acceptance pending
- Scope: 商品 BOM 支持“单一产出”和“多规格产出”；单一产出直接使用商品身份、产出数量/单位与普通配方组件，不创建隐藏规格，并贯通成本、生产、库存、价格与订单。
- DEV: DEV-619-BOM-SPECIFICATION-MODE; DEV-619-DIRECT-PRODUCT-IDENTITY; DEV-619-VUE-SINGLE-OUTPUT; DEV-619-MULTILEVEL-E2E; DEV-619-DOCS-DEVELOPMENT-DELIVERY
- Verifier:
  - Unit: RED captured; targeted and full Go GREEN
  - API: RED captured; create/update/publish/default identity coverage GREEN
  - Frontend/build: RED captured; 1044 Vue tests and Vite build GREEN
  - Manual: production/costing/order manuals updated
  - Review/acceptance: unified verifier GREEN; development sample confirmed BOM 22002, cost recursion, plan 92, direct-product inventory, price publication and order 1590; Van page acceptance pending
- Deployment: development `origin/develop@4da005b95254a6cceee6c691c3b358fede4f0e94`; login smoke HTTP 200; backup `/opt/stacks/erp/orderapp.backup.deploy-20260830024922-4da005b95254`; rollback image `kferp-orderapp-rollback:development-20260830024922-4da005b95254`; production untouched
- Last update: 2026-08-30 Asia/Shanghai
- Notes: requested PR-618 was already occupied on latest `origin/develop`; reserved the next free id PR-619.

### PR-618-BOM-ROUTE-CAPACITY-ERROR-DETAIL
- Branch: `codex/bom-route-capacity-error-detail-20260830`; follow-up `codex/pr618-final-acceptance`
- Owner/session: Codex / 2026-08-30
- Status: development-delivered; Van page acceptance pending.
- Scope: 生产 BOM 或工艺路线发布遇到失效标准成本产能档时，错误必须指出工艺路线、工序顺序与名称、产能档、工位，并区分未选择、产能档停用/不存在、工位停用/不存在、工位不适用当前工序；不再返回无法定位对象的笼统提示。
- Verifier:
  - RED: `go test ./internal/infrastructure/postgres -run TestStandardCostCapacityIssueError -count=1 -v` failed because `StandardCostCapacityIssue` did not exist.
  - Unit/API: targeted helper/API/contract tests, `go test ./... -count=1`, `scripts/verify_kferp.sh changed`, and `scripts/verify_kferp.sh backend` GREEN.
  - Manual: `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`.
  - Review/acceptance: `orderapp-remote/docs/acceptance/2026-08-30-bom-route-capacity-error-detail.md`.
- Deployment: behavior merged and deployed at `develop@b33637fcb1600123e5addd68f7b46ee6a0e4c647`; external login smoke HTTP 200, container healthy, authenticated requirement API exposed PR-618, and deployed diagnostic source SHA-256 matched `origin/develop`. Source backup `/opt/stacks/erp/orderapp.backup.deploy-20260830005734-b33637fcb160`; rollback image `kferp-orderapp-rollback:development-20260830005734-b33637fcb160`. `main` and production were not operated.
- Last update: 2026-08-30 Asia/Shanghai

### PR-617-PRODUCTION-BOM-DEPRECATED-MATERIAL-GUARD
- Branch: `codex/pr617-bom-deprecated-output`; follow-up `codex/pr617-development-acceptance`
- Owner/session: Codex / 2026-08-30
- Status: development-delivered; Van page acceptance pending
- Scope: 生产 BOM 的物料选项只返回未失效档案；旧页面或过期请求提交失效产出物料时返回明确中文错误，不再泄漏 `no rows in result set`。
- DEV: DEV-617-ACTIVE-MATERIAL-OPTIONS; DEV-617-STABLE-OUTPUT-MATERIAL-ERROR; DEV-617-DOCS-DEVELOPMENT-DELIVERY
- Verifier: PostgreSQL repository RED→GREEN; handler/API error contract; Go/support/release gates; development authenticated API smoke
- Deployment: behavior merged and deployed at `develop@50d07c54fc12d6e9aad8561bfe3ff23efac863fd`; authenticated smoke proved material 72 present, deprecated material 74 absent, stale create HTTP 400 with no persisted BOM/version. Source backup `/opt/stacks/erp/orderapp.backup.deploy-20260830003214-50d07c54fc12`; rollback image `kferp-orderapp-rollback:development-20260830003214-50d07c54fc12`. `main` and production were not operated.

### PR-616-DRIP-MULTISTAGE-MANUFACTURING-FLOW
- Branch: `codex/pr616-drip-multistage-flow`; follow-ups `codex/pr616-multilevel-plan-scope`, `codex/pr616-material-count-capacity`, `codex/pr616-final-acceptance`
- Owner/session: Codex / 2026-08-29
- Status: development-delivered; Van page acceptance pending
- Scope: 修复商品价格表“编辑价格模板”掉到页面底部的问题；在 development 复用初晓烘焙半成品与挂耳商品，补齐咖啡粉、挂耳包两个中间物料及研磨、挂耳包装、盒装包装 BOM，发布价格表并完成真实录单验收。
- DEV: DEV-616-PRICING-RULE-RIGHT-DRAWER; DEV-616-DRIP-MULTISTAGE-BOM-CONFIG; DEV-616-DRIP-PRICE-LIST-ORDER-E2E; DEV-616-DOCS-DEVELOPMENT-DELIVERY
- Verifier: targeted Vue RED→GREEN; multilevel production domain/API; real development BOM graph, costing, price-list publication, saved order and submitted-plan/work-order dependency queries; Go/Vue/Vite and `scripts/verify_kferp.sh all`
- Deployment: development only. Initial feature and blockers were delivered through `develop@03319a7b`, `develop@fbf50822` and `develop@6e78df0a`; the final viewport-exact drawer/docs release is included in the current development delivery. Price publication `#111` (`V3.0.21`), order `#1589` (`SO-20260828-0001`), plan `#90` and work orders `#48–51` form the accepted chain. `main` and production were not operated.

### PR-615-PRICING-TRIAL-PERFORMANCE-DISPLAY-EDITOR
- Branch: `codex/price-list-decimal-display`
- Owner/session: Codex / 2026-08-28
- Status: development-delivered; Van page acceptance pending
- Scope: 商品价格表批量试算按本次商品范围加载并去重同一成本上下文；价格展示统一为整数不补零、小数固定两位；平铺价格行新增价格模板编辑抽屉，保存后仅重算当前草稿中引用该模板的价格行。
- DEV: DEV-615-SCOPED-TRIAL-LOAD; DEV-615-PRICE-DISPLAY; DEV-615-PRICING-RULE-EDITOR-REFRESH; DEV-615-DOCS-DEVELOPMENT-DELIVERY
- Verifier: targeted Go/Vue RED→GREEN; public price API/page; full Go/Vue/Vite and `scripts/verify_kferp.sh all`
- Deployment: merged to `develop@b437c743439e2062062d7fcba227ec33834b9c33` and deployed development; real one-product/four-tier trial completed in `0.134899s` with 4/4 positive results; production is out of scope

### PR-614-CURRENT-PRICE-CATALOG-BOM-SPEC-PROJECTION
- Branch: `codex/mini-current-price-catalog-sync`
- Owner/session: Codex / 2026-08-27
- Status: implementation and development delivery in progress
- Scope: 开发环境录单只使用当前启用商品分组对应的已发布价格表，排除已被替换但仍各自标记为默认的旧分类价格表；BOM 规格已切换商品直接以主商品读取发布价，并按 `bom_spec_id/bom_variant_id` 精确投影，避免无旧子 SKU 映射时 ERP 商品为空。
- DEV: DEV-614-CURRENT-PRICE-CATALOG-AUTHORITY; DEV-614-CUTOVER-BOM-SPEC-PRICE-PROJECTION; DEV-614-DOCS-DEVELOPMENT-DELIVERY
- Verifier: targeted repository/API RED→GREEN; Go/Vue/miniapp and release gates pending
- Deployment: development only; production and formal miniapp upload are out of scope

### PR-613-MINI-LATEST-CATALOG-TIER-PRICE-SYNC
- Branch: `codex/mini-latest-price-sync`
- Owner/session: Codex / 2026-08-27
- Status: development-delivered
- Scope: 小程序员工录单在进入页面、回到前台和打开商品选择器前重新读取当前客户最新已发布工厂供货豆单，禁止旧目录缓存；阶梯模板商品选择规格后先等待有效数量，数量与对应阶梯单价原子同步，匹配或取价失败时不接受新数量。
- DEV: DEV-613-LATEST-PUBLISHED-CATALOG; DEV-613-ATOMIC-TIER-QUANTITY-PRICE; DEV-613-MINIAPP-DOCS-DELIVERY
- Verifier: targeted Go/miniapp RED→GREEN; miniapp typecheck/build; `scripts/verify_kferp.sh changed`; development API/package smoke
- Deployment: full Go/Vue/miniapp gates passed; merged to `develop` and deployed to development with the fixed development miniapp package. Production business data was only inspected read-only: latest `V3.0.11` contains only 曲奇 while prior `V3.0.10` contains 19 products. WeChat DevTools upload/review and production remain separate.

### PR-612-PRICE-LIST-RUNTIME-SPEC-UNIT-PUBLISH
- Branch: `codex/price-list-sku7-runtime-fix`
- Owner/session: Codex / 2026-08-27
- Status: development live publish accepted; production release pending
- Scope: 修复真实运行态价格行把 BOM 规格 ID 写入 legacy `sku_id` 后仍提示“SKU 7 未在规格选择中”；发布时若试算已给出相同价格/库存单位（如“袋→袋”），固化 1:1 快照而不再要求旧商品档案提供无关换算。不同单位缺少换算仍严格阻断。
- DEV: DEV-612-BOM-SPEC-PSEUDO-SKU; DEV-612-IDENTITY-UOM-SNAPSHOT; DEV-612-DEVELOPMENT-LIVE-PUBLISH
- Verifier: exact production/development error RED; Go all GREEN; Vue 1040/1040 GREEN; Vite 6594 modules GREEN; `scripts/verify_kferp.sh all` GREEN
- Deployment: merged to `develop@d81e022b` and deployed development. Browser live publish created coffee price list `V3.0.20` / publication `#109` at 2026-08-27 00:48; operation log records the publish and PDF asset. Production code release pending; production price-list data unchanged.

### PR-611-PRICE-LIST-BOM-SPEC-IDENTITY-UNIT
- Branch: `codex/price-list-bom-spec-unit-fix`; merged through PR #55
- Owner/session: Codex / 2026-08-26
- Status: merged and deployed; runtime follow-up tracked by PR-612
- Scope: 修复旧价格表草稿把父商品写入 `product_id/sku_id` 导致开发环境发布提示 SKU 7 未选择；BOM 规格行按唯一选中规格归一身份，并让历史 `1Kg` 等展示单位自动服从 BOM 规格库存单位“袋”，打通价格试算、发布快照与录单单位。
- DEV: DEV-611-STALE-PARENT-IDENTITY; DEV-611-BOM-SPEC-UNIT; DEV-611-PRICE-LIST-PUBLISH-ORDER-FLOW
- Verifier: targeted/full Go/Vue/Vite and release gates GREEN
- Deployment: merged to `develop@4bc548b1` and `main@7974d319`; development and production code deployed. Production business data unchanged.

### RELEASE-20260824-PR604-PRODUCTION
- Branch: `codex/release-main-pr604-20260824`; evidence branch `codex/release-main-pr604-evidence-20260824`
- Owner/session: Codex / 2026-08-24
- Status: `develop@4fc0b364` merged without conflicts into `main`; production deployed `5e4c8ebde14fb4c5bb480f9d0c9257da883c4b65`.
- Scope: promote the current verified development line, including PR-604 BOM-spec pricing fixes, to the formal production ERP and produce separate development/production mp-weixin packages.
- Verifier: production preflight and deployment gates GREEN; Vue 1026/1026 across 4 suites, Vite 6594 modules, miniapp 217/217 + typecheck + production mp-weixin build, Go full suite, isolated/pre-release Docker builds and 56-file miniapp manifests GREEN.
- Deployment: `./deploy_orderapp.sh production`; source backup `/opt/stacks/erp-production/orderapp.backup.deploy-20260824110316-5e4c8ebde14f`; rollback image `kferp-orderapp-rollback:production-20260824110316-5e4c8ebde14f`; `erp_prod_orderapp` running/restart 0, PostgreSQL healthy, production login HTTP 200, unauthenticated `/app/` HTTP 401.
- Miniapp: development package commit `37caf135ea0092e2a249554a19b176d2a8f4b17d` targets `https://dev.qacoohee.com/app`; production package commit `5e4c8ebde14fb4c5bb480f9d0c9257da883c4b65` targets `https://erp.qacoohee.com/app`. Packages are generated only; WeChat upload/review/publication remains separate.
- Manual: Van production and miniapp acceptance pending.

### PR-610-PRICE-LIST-PARENT-ROW-IDENTITY
- Branch: `codex/price-list-publish-spec-fix`
- Owner/session: Codex / 2026-08-26
- Status: merged and deployed; BOM-spec identity/unit follow-up tracked by PR-611
- Scope: 修复商品价格表发布时旧平铺快照仍携带父商品 SKU（如 SKU 7）而规格选择已指向具体子规格的问题。对可唯一确定的单规格旧行在前后端统一归一到具体 SKU；多规格、BOM 规格和真正未选择规格继续严格拦截。保持价格试算、发布快照和小程序订单规格身份一致。
- DEV: DEV-610-PRICE-LIST-PARENT-ROW-NORMALIZATION; DEV-610-PRICE-LIST-PUBLISH-ORDER-FLOW; DEV-610-DOCS-RELEASE-ACCEPTANCE
- Verifier: targeted RED/GREEN; Go costing/API; Vue selection/costing workflow; full `scripts/verify_kferp.sh all` pending
- Deployment: merged to `develop@f55fa38f` and `main@69fcb976`; development and production code deployed with read-only order-form/price-list health checks. Production business data unchanged.

### PR-609-PRICE-LIST-BOM-SPEC-UNIT
- Branch: `codex/price-list-spec-unit-fix`
- Owner/session: Codex / 2026-08-26
- Status: implementation complete; merged to develop `8ffd9584` and production release pending
- Scope: 历史子 SKU 平铺价格行按重量匹配已发布 BOM 规格，阻断无映射时静默回退默认规格；试算最终价保持商品档案单位，简化快照文案。
- DEV: DEV-609-LEGACY-SKU-BOM-SPEC-MATCH; DEV-609-PRICE-LIST-UNIT-SNAPSHOT; DEV-609-DOCS-RELEASE-ACCEPTANCE
- Verifier: targeted RED/GREEN; Go `./...`; frontend targeted 275/275; Vite 6594-module build GREEN; `scripts/verify_kferp.sh all` GREEN; `git diff --check` GREEN.
- Deployment: development deployed from `origin/develop@8ffd9584add463068f83d2ccfc64c06c85739c34`; source backup `/opt/stacks/erp/orderapp.backup.deploy-20260826021018-8ffd9584add4`; rollback image `kferp-orderapp-rollback:development-20260826021018-8ffd9584add4`; external login HTTP 200. Production data unchanged. Current production `曲奇` BOM 891/V001 has 18g/36g/80g/100g/227g/454g/2.5kg and no 1kg BOM specification; code will report a missing mapping instead of pricing 1kg as 18g until a 1kg BOM spec is published.

### PR-608-PRODUCT-BOM-SPEC-AUTHORITY
- Branch: `codex/pr608-bom-spec-authority-upgrade-20260825`
- Owner/session: Codex / 2026-08-25
- Status: implementation complete; development release and data-upgrade preview/prepare GREEN; Van business acceptance and BOM readiness completion pending
- Scope: 默认已发布商品 BOM 规格成为价格试算、价格表、商品档案及后续库存/生产的唯一规格权威；退役销售规格模板/默认子 SKU 写入口；提供全量 `product-bom-spec-authority-upgrade` preview/prepare/apply/rollback，保留历史快照并在映射确认后物理删除旧规格子商品。
- DEV: DEV-608-AUTHORITY-UPGRADE-COMMAND; DEV-608-TRIAL-PRICE-LIST-AUTHORITY; DEV-608-LEGACY-CATALOG-RETIREMENT; DEV-608-DOCS-DEVELOPMENT-DELIVERY
- Verifier: `go test ./...`; `node --test frontend-vue-shell/src/lib/*.test.js`; `npm run build`; `scripts/verify_kferp.sh changed`; `scripts/verify_kferp.sh backend`; `git diff --check` all GREEN.
- Deployment: merged to `origin/develop` at `4ff2e4c22502e916203aef2c0284a88a524a3cea` and deployed to development only. Source backup `/opt/stacks/erp/orderapp.backup.deploy-20260825124043-4ff2e4c22502`; rollback image `kferp-orderapp-rollback:development-20260825124043-4ff2e4c22502`; external login HTTP 200, protected API unauthenticated HTTP 401, PostgreSQL healthy. Production was not touched.
- Data upgrade evidence: `preview` and `prepare` completed with manifest `PR-608-065a0bb111f0699b`; 79 enabled main products, 1 ready and 78 blocked; 365 legacy child rows; 79 `*-PR608` draft BOM versions created, migration states `preparing=80`, and one authority-upgrade audit row. `apply` and physical child-product deletion were intentionally not run because every enabled product must first have a complete default published BOM specification.

### PR-607-PRODUCT-BOM-PACKAGING
- Branch: `codex/pr607-product-bom-packaging`; production release `codex/release-main-pr607-product-packaging-20260825`; evidence `codex/pr607-production-evidence`
- Owner/session: Codex / 2026-08-25
- Status: implementation, development/production release, verified backup, single-transaction production cutover, restart and automated production acceptance complete; Van page acceptance pending
- Scope: 基于 PR-606 的 31 组半成品建立同名商品分装 BOM；复制“标准咖啡熟豆规格80g-2.5kg”V001 的 7 个规格，以对应半成品为主料并保留包装物料。26 个发布并设商品默认 BOM，5 个保留待补草稿。
- DEV:
  - DEV-607-PRODUCT-BOM-MIGRATION（done，targeted/full/clone GREEN）
  - DEV-607-STARTUP-BINDING-PROTECTION（done，source/real-PostgreSQL/clone GREEN）
  - DEV-607-DOCS-RELEASE-ACCEPTANCE（done，development/production/data evidence GREEN）
- Verifier: targeted RED captured；targeted Go/support GREEN；restored-production-clone preview/apply/idempotency/two startup backfills/rollback/dependency abort GREEN；`scripts/verify_kferp.sh all` GREEN（Go 全量、Vue 1033/1033、Vite 6594 modules）；development/production remote preflight and release gates GREEN。
- Deployment: 第一阶段最新 `develop` 已单独发布 `main@c627260b` 且未改业务数据。PR-607 已部署 development `12787fb48f32dbd1ec81561f49a4929bcc0dbe8e`（源码备份 `/opt/stacks/erp/orderapp.backup.deploy-20260825003648-12787fb48f32`，回滚镜像 `kferp-orderapp-rollback:development-20260825003648-12787fb48f32`）；经 PR #41 发布 production `7c8dec3a05e0124f588d7d69fa763d4dffd68a93`（源码备份 `/opt/stacks/erp-production/orderapp.backup.deploy-20260825005556-7c8dec3a05e0`，回滚镜像 `kferp-orderapp-rollback:production-20260825005556-7c8dec3a05e0`）。两环境登录 HTTP 200，生产 PostgreSQL healthy、受保护 API 未认证 401。
- Production data: 最终锁定 preview 为 `ready`、依赖 0；正式 custom-format 备份 `/opt/stacks/erp-production/backups/pr607-pre-cutover-20260825010308.dump` 为 2,284,242 bytes / 1,963 restore items / SHA-256 `e33efcac11ca7daf99ffb66e405375afe9ad39c660c9411673c4201bcfcbcacc`，已恢复到临时库并读取 201 个原有生产 BOM 后清理。单事务 apply 后为 31 个启用商品 BOM、217 规格、434 组件、26 发布默认、5 待补草稿；31 个商品名与 BOM 名一致并使用 31 个唯一半成品主料，原 31 个商品产出 BOM 全部保持失效。分类单品 22 / 拼配 9；操作日志为建 BOM 31、发布 26、设默认 26、重新启用 11、改名 3、apply 1。重启后 preview 仍为 applied，两次重复 apply 均无新写入。
- Last update: 2026-08-25 Asia/Shanghai

### PR-605-MATERIAL-STOCK-COST-CONVERGENCE
- Branch: codex/pr605-material-stock-cost-20260824
- Owner/session: Codex / 2026-08-24
- Status: automated verification and remote release gates GREEN; development deployed `776d8d1f`; Van acceptance pending
- Scope: 修复物料档案复选框与行业字段展示；库存作业展示来源仓实时余额；盘点调整按仓库和批次执行并支持重量/离散单位；采购收货成为正式采购成本唯一过账入口，普通原料入库退役；历史单据与库存流水保持只读兼容。
- DEV:
  - DEV-605-MATERIAL-ARCHIVE-READONLY-COST（done，local GREEN）：物料列表标准复选框、独立行业字段列、最近采购入库价只读及直接改价门禁。
  - DEV-605-WAREHOUSE-BALANCE-ADJUSTMENT（done，local GREEN）：批量仓库余额、库存动作实时库存、单仓盘点、FIFO 批次分配与离散成本调整。
  - DEV-605-PURCHASE-RECEIPT-POSTING（done，local GREEN）：采购统一库存单位、收货确认、原子过账、普通原料入库退役与操作日志。
-  - DEV-605-DOCS-DEVELOPMENT-DELIVERY（done，development delivered）：需求、验收、物料/库存/采购手册、PR/DEV/REV、远端 preflight 与 development 交付证据已完成。
- Verifier: RED evidence captured；targeted Vue 28/28 GREEN；Go `./...` GREEN；frontend 1030/1030 GREEN；`scripts/verify_kferp.sh all` exit 0；Vite 6594 modules GREEN（existing chunk warning only）；real PostgreSQL purchase 2.422s、stock 18.149s、materials 1.840s GREEN；最终 `a392d3bf` feature preflight 与合并树 `776d8d1f` release gates GREEN（miniapp 217/217）。
- Manual: Van development business acceptance after delivery.
- Deployment: `develop@776d8d1fddc48edd26e2a64fe59dffc1718e38f8` 已部署 development；源码备份 `/opt/stacks/erp/orderapp.backup.deploy-20260824134103-776d8d1fddc4`，回滚镜像 `kferp-orderapp-rollback:development-20260824134103-776d8d1fddc4`，外部登录页 HTTP 200；固定开发小程序包已同步。`main` 和 production 未操作。
- Last update: 2026-08-24 Asia/Shanghai

### PR-606-PRODUCTION-BOM-SEMI-FINISHED-CUTOVER
- Branch: `codex/bom-material-output-replacement-20260824`; isolated production release `codex/release-main-pr606-bom-cutover-20260824`
- Owner/session: Codex / 2026-08-24
- Status: implementation, development/production release, production backup, single-transaction cutover and automated production acceptance complete; Van page acceptance pending
- Scope: 修复生产 BOM 草稿保存反馈、统一草稿标准化和损耗实时重算；新增保留历史的替代草稿；将“烘焙豆-半成品”31 个源 BOM 切换为物料产出 BOM。
- DEV:
  - DEV-606-BOM-DRAFT-EDITOR-RELIABILITY
  - DEV-606-PUBLISHED-OUTPUT-REPLACEMENT-DRAFT
  - DEV-606-SEMI-FINISHED-CUTOVER-MIGRATION
  - DEV-606-DOCS-RELEASE-ACCEPTANCE
- Verifier:
  - Unit/API: targeted RED/GREEN and full Go suite GREEN
  - Frontend/build: targeted GREEN; latest-develop Vue 1033/1033 and isolated-main/production Vue 1029/1029; Vite 6594-module builds GREEN
  - Manual: production BOM manual and Vue manual surface updated
  - Review/acceptance: restored-production-clone apply/idempotency/rollback/dependency-abort GREEN; live production 31/30/1/31/26/5 counts, special recipes, old-binding removal, audit trace and idempotency GREEN; both startup compatibility paths are guarded and a second production restart retained zero old bindings; Van acceptance remains pending
- Deployment: development runs the final guard at `develop@663c563088d23fc9f0c45afd477fed1f60b4a5f5` with source backup `/opt/stacks/erp/orderapp.backup.deploy-20260824152409-663c563088d2` and rollback image `kferp-orderapp-rollback:development-20260824152409-663c563088d2`; production runs it at `main@c2fb95cd1393b5f661f2e5a1d72e3b0ec4aa488f` with source backup `/opt/stacks/erp-production/orderapp.backup.deploy-20260824151259-c2fb95cd1393` and rollback image `kferp-orderapp-rollback:production-20260824151259-c2fb95cd1393`. Both login smokes returned HTTP 200 and production protected API returned 401 without credentials.
- Production data: locked preview was `ready` with zero unfinished dependencies; verified custom-format backup `/opt/stacks/erp-production/backups/pr606-pre-cutover-20260824143425.dump` (2,256,127 bytes, 1,955 restore-list items, SHA-256 `81c881dee5bef781fa484962ad8748f5a58eae41eaf3848eb42913dad5d27642`) preceded the single-transaction apply. Final state after audited compatibility cleanup and a second restart is 31 valid semi-finished materials/replacement BOMs, 26 published defaults/can-manufacture and 5 empty drafts; all 31 source BOMs are inactive and old product bindings/output bindings/configs are zero. Reapply wrote no changes, the apply audit count remains one, and the exact 24-row restart reconciliation has one audit.
- Last update: 2026-08-24 Asia/Shanghai
- Notes: 保持统一 BOM 模型；已发布 BOM 的产出身份不可原位修改，改为创建替代草稿并保留源 BOM/版本追溯。已停用旧组件 42/67 锁定映射到启用同业务物料 7/27，不恢复失效档案。生产服务器根盘恢复后切换前可用空间 9.4GB，数据库、当前运行镜像、回滚镜像及业务备份均保留。
- Restart guard: production acceptance-record restart exposed 24 legacy product bindings recreated by startup compatibility backfills. Real-PostgreSQL and source-contract RED/GREEN now require both PR-403 repair and the system library backfill to select only active target BOMs. Both guards are deployed; the 24 rows were removed in one count-asserted transaction with `repair_restart_reintroduced_bindings` audit, and a subsequent production restart kept all three old binding surfaces at zero.

### PR-604-MATERIAL-COST-BOM-EDITOR
- Branch: codex/pr604-bom-unit-delete-20260823 (integrated into develop); follow-ups `codex/pr604-price-preview-20260823`, current `codex/pr604-price-trial-product-not-found-20260823`
- Owner/session: Codex / 2026-08-21
- Status: development deployed `4e610d981467697f19ff82ee5ee91c8e5e02f496`; Van acceptance pending
- Scope: 物料成本试算、物料取得方式互斥、BOM 本地草稿一次保存、商品配方组件与编辑体验整改。
- DEV:
  - DEV-604-MATERIAL-SUPPLY-MODE
  - DEV-604-MATERIAL-COST-TRIAL
  - DEV-604-MATERIAL-COST-DETAILS
  - DEV-604-BOM-DRAFT-WORKSPACE
  - DEV-604-BOM-EDITOR-UX
- Verifier:
  - Unit/API: targeted and full Go repository suite GREEN
- Frontend/build: prior 1023/1023 frontend tests; follow-up targeted BOM-spec preview RED→GREEN, local full frontend 1024/1024, server full frontend 1024/1024, and Vite 6594-module build GREEN (existing chunk-size warning only)
- `scripts/verify_kferp.sh changed`: GREEN; `git diff --check`: GREEN
- Server release gates: Vue 1024/1024, miniapp 217/217 + typecheck + mp-weixin build, Go full suite, Docker image build GREEN
  - Manual: Van development acceptance
  - Review/acceptance: pending
- Deployment: development deployed `4e610d981467697f19ff82ee5ee91c8e5e02f496` via `./deploy_orderapp.sh development`; source backup `/opt/stacks/erp/orderapp.backup.deploy-20260823124932-4e610d981467`; rollback image `kferp-orderapp-rollback:development-20260823124932-4e610d981467`; `erp_orderapp` running, PostgreSQL healthy, unauthenticated requirement API HTTP 401, authenticated `https://dev.qacoohee.com/app/login` HTTP 200, `/app/` HTTP 303 as configured, and authenticated requirement API HTTP 200 contains PR-604. Miniapp artifact synced to `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev`; main/production out of scope.
- Last update: 2026-08-23 Asia/Shanghai
- Notes: compatibility mapping reuses is_semi_finished; no database column migration planned. Follow-up fixes price preview filtering by matching parent product, SKU, and BOM specification IDs; development acceptance is pending with Van.

### PR-604-PRICE-TRIAL-PRODUCT-IDENTITY
- Branch: codex/pr604-price-trial-product-not-found-20260823
- Owner/session: Codex / 2026-08-23
- Status: development deployed `0ef19e12093dfe1586c5388170ae364203176bac`; Van acceptance pending
- Scope: price-list pricing-rule trial must submit the parent product ID together with the selected BOM/version/spec/variant identity; preserve that identity through the PDF preview projection.
- Verifier: targeted frontend RED→GREEN for BOM-spec trial payload and PDF projection; local related frontend 286/286 GREEN; remote Vue 1025/1025, Vite 6594 modules, miniapp 217/217 + typecheck + mp-weixin build, and Go full suite GREEN; `git diff --check` GREEN.
- Manual: Van development acceptance
- Deployment: development deployed with `./deploy_orderapp.sh development`; source backup `/opt/stacks/erp/orderapp.backup.deploy-20260823131942-0ef19e12093d`; rollback image `kferp-orderapp-rollback:development-20260823131942-0ef19e12093d`; external login smoke HTTP 200; `erp_orderapp`/`erp_docconvert` running and PostgreSQL healthy; miniapp artifact synced to `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev`; main/production out of scope.

### PR-604-PRICE-TRIAL-RESULT-APPLICATION
- Branch: codex/pr604-price-trial-apply-bom-result-20260823
- Owner/session: Codex / 2026-08-23
- Status: development deployed `37caf135ea0092e2a249554a19b176d2a8f4b17d`; Van acceptance pending
- Scope: apply pricing-rule trial results to BOM-spec price-list rows by matching the parent product identity while preserving ordinary product-row matching.
- Verifier: targeted RED→GREEN for BOM-spec trial result application; remote Vue 1026/1026 across 4 suites, Vite 6594 modules, miniapp 217/217 + typecheck + mp-weixin build, and Go full suite GREEN; `git diff --check` GREEN.
- Manual: Van development acceptance
- Deployment: development deployed with `./deploy_orderapp.sh development`; source backup `/opt/stacks/erp/orderapp.backup.deploy-20260823133716-37caf135ea00`; rollback image `kferp-orderapp-rollback:development-20260823133716-37caf135ea00`; external login smoke HTTP 200; `erp_orderapp`/`erp_docconvert` running and PostgreSQL healthy; miniapp artifact synced to `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev`; main/production out of scope.

### PR-600-BOM-SPEC-GROUP-MANUFACTURE-ONLY-SEMI-FINISHED
- Branch: codex/pr600-bom-spec-groups
- Owner/session: Codex / 2026-08-17
- Status: final stable-tree automated verification and independent release gate GREEN；功能发布已合入 `develop@c80a46ea` 并交付 development；Van 人工验收 pending
- Scope: 统一 BOM 配方消耗模式；半成品改为制造专供；商品规格从派生子 SKU 迁到 BOM 专属规格组，并按商品逐个切换新业务身份。
- DEV:
  - DEV-600-BOM-RECIPE-MODE（done，Vue/application/PostgreSQL GREEN）：单一组件列表、比例/固定模式互斥、发布校验与历史版本兼容。
  - DEV-600-SEMI-FINISHED-MANUFACTURE-ONLY（done，PostgreSQL/API GREEN）：采购价归零、采购/入库阻断、递归成本、并发串行化与操作日志。
  - DEV-600-BOM-SPEC-TEMPLATE-GROUP（done，PostgreSQL/API/Vue GREEN）：版本化规格模板、主投入占位符、BOM 专属规格和整组原子发布。
  - DEV-600-BOM-SPEC-BUSINESS-IDENTITY（done，cross-module PostgreSQL/Vue/miniapp GREEN）：价格、订单、库存、生产、履约与小程序改用父商品 + BOM 规格。
  - DEV-600-PER-PRODUCT-MIGRATION（done，PostgreSQL/API GREEN）：旧子 SKU 映射、手工配方重建工作台、迁移门禁与逐商品切换。
  - DEV-600-VUE-DOCS-DEVELOPMENT-DELIVERY（done，development delivered）：BOM 布局、商品/物料工作流、手册和验收已同步；最终对齐修复 `3839b332` 经远端全门禁后合入功能发布 `develop@c80a46ea`，仅交付 development。
- Verifier:
  - Final stable-tree GREEN：`scripts/verify_kferp.sh all` exit 0；Go 全量 GREEN；Vue 1013/1013；Vite 6594 modules / 2.04s；miniapp 217/217、typecheck 与 development mp-weixin build GREEN；`git diff --check` GREEN。
  - Final real PostgreSQL GREEN：app bootstrap、BOM、catalog、materials、purchase、stock、inventory、production、productspecmigration、costing、sales、customerportal 与 customerfulfillment 关键仓储/API 套件串行通过；production HTTP 73.778s，customerportal 39.645s，customerfulfillment 34.437s。覆盖十规格原子发布、跨版本冻结执行、逐商品迁移、半成品入库门禁、规格库存隔离及 100 袋精确耗用。
  - Manual：需求、验收及 BOM/物料/成本/订单/库存/生产/客户履约/客户门户/员工小程序手册已同步。
  - Review/acceptance：独立最终只读发布门禁为 0 P0 / 0 P1，P2 无新增；Van development 人工验收保持 pending。
- Deployment: 包含 PR-600 与 BOM 表单对齐修复的功能发布 `develop@c80a46ea` 已交付 development；固定开发小程序包同步；`main@53cee821` 与 production 未操作。部署前数据库快照 `/opt/stacks/erp/backups/pr600-pre-bom-spec-groups-20260816T222807Z-2309674f.dump` 已完成临时库恢复校验；部署不自动 cutover 任何商品。
- Last update: 2026-08-17 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh --claim` 在当前 macOS awk 上因多行字符串失败；`scripts/reserve_req_id.sh` 已确认下一可用编号为 PR-600，按既有流程手工登记。

### PR-599-MATERIAL-INVENTORY-PRICE-UNIT-UNIFICATION
- Branch: codex/pr599-development-evidence-20260814（feature: codex/material-unit-unification-20260814）
- Owner/session: Codex / 2026-08-14
- Status: development deployed `3c632d86`；本地、真实 PostgreSQL、远端构建、迁移与发布健康验证 GREEN；Van 页面验收 pending
- Scope: 物料档案只保留一个库存单位，并由同一单位解释采购价、批次单位成本和 BOM 成本试算中的物料单价；重量物料主档只允许 kg，g/lb/oz 仅保留为 BOM 等业务用量换算。兼容字段 `cost_unit` 继续读写但必须与 `unit` 相同。历史 `unit=g/lb/... + cost_unit=kg` 重量物料升级为 `kg/kg`，规范克库存余额仍保留同一重量，既有批次成本、已发布 BOM、工单、价格表和订单快照不改写。BOM 仍可用 `227g` 等用量，经单位换算后扣减 `0.227kg` 并按元/kg计价。
- DEV:
  - DEV-599-MATERIAL-UNIT-INVARIANT（done，PostgreSQL/API GREEN）：物料 API 新建、更新与兼容响应保证 `cost_unit=unit`；重量主档仅 kg，自定义重量单位也被拒绝；单位锁定和操作日志合同保持。
  - DEV-599-LEGACY-WEIGHT-MIGRATION（done，PostgreSQL GREEN）：历史重量物料在锁表单一事务内幂等迁移到 `kg/kg`，未知不一致整体回滚；不改规范克库存、批次成本与冻结业务快照，历史 g/lb/oz 冻结执行继续兼容。
  - DEV-599-BOM-COST-CONVERSION（done，PostgreSQL/production GREEN）：BOM 用量单位继续独立换算，`227g × 288元/kg = 65.376元`；`600g/700g` 精确扣减，不向上取整为 1kg。
  - DEV-599-VUE-DOCS-DEVELOPMENT-DELIVERY（done，development delivered）：物料档案删除独立成本单位字段，采购价标签跟随库存单位；原料入库与库存调整锁主档单位；需求、验收、手册与支持合同已同步并部署 development。
- Verifier:
  - RED frontend：`node --test src/lib/materials-ui.test.js` 为 17/18，通过项外仅新“库存单位也是采购/成本单位”合同失败。
  - RED support：`TestDev599MaterialInventoryPriceUnitUnificationContracts` 因 PR-599 种子尚未登记失败；PR-538 / PR-561 / PR-593 陈旧合同随后准确暴露被新口径替代的守卫。
  - GREEN frontend/support：`materials-ui.test.js` 19/19；frontend `src/lib` 963/963；完整发现集 984/984；Vite 6589 modules / 2.15s；PR-538 / 561 / 593 / 599 定向与 support 全包 GREEN。
  - GREEN backend/PostgreSQL：materials、costing、stock、production 的 domain/application/repository/HTTP 真实 PostgreSQL 套件通过；production HTTP 70.269s。覆盖原子迁移、自定义重量、审计、227g 成本、600/700g 精确扣减、入库/调整单位锁和历史冻结执行兼容。
  - GREEN full gate：`scripts/verify_kferp.sh all` 通过；`git diff --check` 通过。
- Deployment: feature `0be4c32d` 已正常合入 `develop@3c632d86` 并部署 development；备份 `/opt/stacks/erp/backups/pr599-pre-unit-unification-20260813T191702Z-698413d9.dump` 已完成恢复验证。`erp_orderapp` running/restart=0，开发登录与物料页 HTTP 200；59 条重量物料为 kg/kg、单位不一致 0、约束 validated，部署前后业务字段/批次/BOM/工单指纹一致。`main@53cee821` 与 production 未操作。
- Review: REV-599-MATERIAL-INVENTORY-PRICE-UNIT-UNIFICATION（todo，Van development acceptance）。
- Last update: 2026-08-14 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh --claim` 在当前 macOS awk 上因多行字符串报错；按下一可用编号手工登记 PR-599。远端 preflight 与 deployment 均通过 Vue 984/984、miniapp 205/205、typecheck、Go 全量、Vite/miniapp/Docker 构建；固定开发小程序产物同步到 `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev`。自动化/发布健康不代替 Van 页面业务验收。

### PR-598-MATERIAL-OUTPUT-MULTILEVEL-MANUFACTURING
- Branch: codex/pr598-delivery-evidence-20260812（feature source: codex/pr598-material-output-multilevel-manufacturing）
- Owner/session: Codex / 2026-08-11
- Status: feature 与兼容修复均已合入，development 已部署 `11cc8231` 且 HTTP 200；自动化与远端门禁 GREEN；手工浏览器验收 pending
- Scope: 物料档案增加仅用于标识、筛选和展示的半成品属性；`can_manufacture` 只由默认已发布产出 BOM 计算。普通生产 BOM 统一支持产出任意有效物料或商品；生产计划按库存净缺口递归展开任意层 BOM，提交后生成依赖工单，物料工单完工进入目标仓库和可追溯批次。
- DEV:
  - DEV-598-MATERIAL-SEMI-FINISHED-CAPABILITY（done，targeted GREEN）：半成品只作业务标识；可制造能力只读且来自默认已发布产出 BOM。
  - DEV-598-TYPED-BOM-OUTPUT（done，targeted GREEN）：普通 BOM typed 产出支持商品或任意有效物料并兼容旧商品合同。
  - DEV-598-BOM-GRAPH-DEFAULTS-VALIDATION（done，PostgreSQL / integrated GREEN）：商品 / 物料默认已发布 BOM、发布校验和循环防护。
  - DEV-598-MULTILEVEL-NET-REQUIREMENTS（done，targeted GREEN）：递归总需求、库存覆盖、净缺口、需求合并和计划冻结。
  - DEV-598-WORKORDER-DEPENDENCIES（done，targeted GREEN）：工单依赖、上游阻断原因 / 编号和放行。
  - DEV-598-MATERIAL-MANUFACTURE-STOCK（done，PostgreSQL / integrated GREEN）：物料完工数量、目标仓库、批次与幂等库存；商品 / 物料 typed StockOperations 统一走工单完成链。
  - DEV-598-RECURSIVE-COSTING（done，PostgreSQL / integrated GREEN）：各层冻结 BOM 递归成本与历史兼容。
  - DEV-598-VUE-MANUFACTURING-WORKFLOW（done，targeted GREEN）：物料、BOM、计划、工单、执行和库存手册 Vue 工作流。
  - DEV-598-AUDIT-COMPAT-DOCS-DELIVERY（done，development delivered）：操作日志 / 旧商品兼容、需求验收、四本手册、PR/DEV/REV、独立验收记录与最终交付证据。
- Verifier:
  - RED frontend：定向 142 项中 130 通过、12 失败；缺失 typed 产出、物料能力 / 往返、递归图、上游阻断和库存手册入口。
  - RED support：`TestDev598MaterialOutputMultilevelManufacturingContracts` 因 PR-598 seed / 文档合同缺失失败。
  - GREEN frontend/docs：7 个定向文件 143/143；`scripts/verify_kferp.sh all` 使用 `find` 发现的 frontend 全量 983/983；PR-598 support contract GREEN；Vite 2.08s GREEN（仅既有 chunk warning）；`git diff --check` GREEN。
  - API fallback RED/GREEN：production 当前 typed `items[] + supply_gaps[]` fallback 首跑 51/53，实施后 `produce-plan.test.js` 53/53；计划详情无需等待 `manufacturing_plan` 即可展示递归产出 / 缺口，补充 Vite build 与 diff-check GREEN。
  - GREEN full verifier：`scripts/verify_kferp.sh all` exit 0，Go 全包、frontend find 全量 983/983 与 Vite 2.08s 全绿。
  - GREEN production：真实 PostgreSQL 下 domain / application / repository 分别 0.236s / 0.471s / 1.825s；production HTTP 真实 PostgreSQL 全包 86.736s。
  - BOM / material / catalog / costing / stock 真实 PostgreSQL GREEN：五包分别 2.829s / 2.930s / 2.041s / 1.348s / 8.092s。
  - 默认切换循环 / 旧库 repair GREEN：`TestPR598DefaultBindingSwitchRejectsTypedGraphCyclesPostgres` 与 `TestRepairLegacyProductionBomBindingsPostgresOnce` 通过。
  - direct product complete / partial / multi / cancel GREEN：直接商品完工原子入库、部分与多规格完成、活动 typed 工单取消及 reservation / WIP / demand 一致性测试通过。
  - 最终审计原子回滚 / 取消 Note GREEN：最终入库或 running audit 失败时库存、预留、先前审计全部回滚；取消原因同时写入两个原子审计。
  - Core: 100 × 227g SKU、10kg 可用熟豆时预留一次并仅生成 12.7kg 上游缺口。
- Delivery chain:
  - rollback PR #22 / 69908dd7：撤回 PR-597 两段式方案；merge `137c74ca` 保留 PR-596 分组模板改进。
  - feature PR #23 / 629436ad：PR-598 typed-output 多级制造合入 `develop`。
  - 首次 development 部署因约束失败并自动回滚，失败镜像未成为运行版本。
  - 只读审计确认 4 条 inactive 无身份孤儿；审计过程未写业务数据，兼容修复保留这些无法映射的历史 BOM 行。
  - bugfix PR #24 / 11cc8231：旧 BOM 无法映射行兼容修复合入 `develop`。
  - development 已部署 11cc8231，外部登录页 smoke HTTP 200。
  - 远端门禁 frontend 983/983、小程序 205/205、Go 全量与镜像 GREEN。
- Acceptance boundary: 手工浏览器验收仍 pending，`REV-598` 保持 todo；production 环境不在范围内且未部署。
- Review: REV-598-MATERIAL-OUTPUT-MULTILEVEL-MANUFACTURING（todo，Van development acceptance）。
- Last update: 2026-08-12 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh --claim` 在当前 macOS awk 上因多行字符串报错；按用户锁定编号手工登记 PR-598。PR-597 由 `69908dd7` 回退后，PR-598 与后续 legacy 兼容修复分别通过 PR #23、PR #24 交付；HTTP 200 和远端门禁只证明 development 发布健康，不代替 Van 的页面业务验收。

### PR-596-INLINE-CATEGORY-LISTS
- Branch: codex/pr596-final-evidence-20260810（business code deployed from `8e0aa8bf`）
- Owner/session: Codex / 2026-08-10
- Status: review; code, icons, unit tests, builds, Go full suite, browser read-only QA and development delivery complete at `8e0aa8bf`; REV remains todo for Van acceptance
- Scope: 物料档案、生产 BOM、商品档案和选中具体仓库且非客户库存上下文的仓内物品取消分类树与列表的左右分栏，把模板、分类标题和业务列表合并为一条内联层级；每个展开分类都重复自己的列表表头并维护互不影响的分类内分页。四页保留各自搜索、状态/类型过滤、对象身份和移动 API；点击名称通过临时右侧抽屉维护详情，生产 BOM 抽屉完整承载基础信息、版本、配方、工艺和损耗配置。
- DEV:
  - DEV-596-SHARED-INLINE-GROUP-WORKSPACE（done）：共享内联分类、折叠/移动状态、父类直属对象不丢失及按 group key 独立分页。
  - DEV-596-MATERIAL-PRODUCT-LISTS（done）：物料、商品按分类重复表头和独立分页；名称打开原详情/配置抽屉。
  - DEV-596-BOM-SETTINGS-DRAWER（done）：BOM 内联分类列表与完整设置抽屉，移除常驻右侧详情。
  - DEV-596-WAREHOUSE-INVENTORY-LISTS（done）：保留外层仓库选择及精确 item/spec 归类，在具体仓库内拉齐筛选结果后只使用分类独立分页。
  - DEV-596-DOCS-DEVELOPMENT-DELIVERY（done）：需求、验收、操作手册、support 合同和设计 QA 已同步；最终业务代码 `8e0aa8bf` 已部署 development 且 HTTP 200，production 未部署。
- Verifier: frontend server 964/964 GREEN；miniapp 205/205 GREEN；Vite production build GREEN；`go test -count=1 ./...` Go 全包 GREEN；support 全包 GREEN；图标与 `design-qa.md` GREEN；浏览器四页只读 QA 完成；`git diff --check` GREEN。
- Deployment: `eac3d213` 曾在镜像内部测试阶段因 Docker 上下文根路径缺少 `ACTIVE_REQUIREMENTS.md` 失败，容器未替换；`8b1d187` 修复 Docker-safe support 合同，随后最终业务代码提交 `8e0aa8bfe86e26e4d0009603231752afb95d4ef2` 成功部署 development，HTTP 200；production 未部署。
- Design QA: [`design-qa.md`](design-qa.md) 最终 `passed`，四页参考图、development 实现图、对比图及两轮问题分级均已留证。
- Review: REV-596-INLINE-CATEGORY-LISTS（todo）：自动化与只读 QA 已完成，等待 Van 在 development 做最终业务验收。
- Last update: 2026-08-10 Asia/Shanghai

### PR-594-PRICING-BOM-DEBUG-WORKFLOW
- Branch: codex/pricing-bom-debug-workflow-20260810
- Owner/session: Codex / 2026-08-10
- Status: development deployed; automated verification complete; awaiting Van acceptance
- Scope: 价格计算模板试算计入 BOM 中无损耗固定用量物料；BOM 配方区改名为“有损耗的配方 / 无损耗的配方”；试算可跳转当前 BOM 配置并临时返回；试算临时参数可由用户主动更新到当前价格计算模板。
- DEV:
  - DEV-594-PRICING-FIXED-BOM-COST（done）：单次价格试算可显式选择含组件的 BOM 草稿，固定用量包材按离散库存数量和匹配成本单位进入 BOM 物料成本；批量价格计算与正式发布仍只使用已发布 BOM。
  - DEV-594-PRICING-BOM-ROUNDTRIP（done）：价格试算与对应 BOM 配置支持前端内存中的一次性临时返回，刷新不持久化试算上下文。
  - DEV-594-PRICING-RULE-UPDATE（done）：用户可主动把临时加价率、已填写的临时税率和其他成本更新到当前价格计算模板，复用既有保存接口与操作日志。
  - DEV-594-BOM-LOSS-LABELS（done）：配方区域统一为“有损耗的配方 / 无损耗的配方”，底层损耗逻辑不变。
- Verifier: costing application/repository/API/catalog packages GREEN；support full package GREEN；pricing/BOM targeted Vue 219/219 and frontend `src/lib` full suite GREEN；Vite build GREEN（397 modules，existing chunk warning only）。
- Deployment: development 已部署 `aa22bf9bf772968117684080e9a0fe8bbe8e3352`；备份 `/opt/stacks/erp/orderapp.backup.deploy-20260810145325-aa22bf9bf772`，回滚镜像 `kferp-orderapp-rollback:development-20260810145325-aa22bf9bf772`；`erp_orderapp` 运行中，外部登录页 HTTP 200，需求 API 可见 PR-594；未做浏览器、API 业务流或人工验证，production 未操作。
- Last update: 2026-08-10 Asia/Shanghai

### PR-593-BOM-LOSS-PACKAGING-UNITS
- Branch: codex/bom-packaging-consumption-units-20260810
- Owner/session: Codex / 2026-08-10
- Status: review; implementation, automated verification and development delivery complete; Van manual acceptance todo
- Scope: 开启 BOM 版本级原料损耗后，配方编辑明确分为“有损耗的配方”和“无损耗的配方”。比例原料继续应用唯一 BOM 损耗；包材、固定数量物料和商品组件按其档案库存单位使用个、件、袋、盒等固定用量且损耗为 0。两类组件可在同一 BOM 共存，不新增字段、不迁移历史数据。
- DEV:
  - DEV-593-BOM-MIXED-CONSUMPTION（done）：应用、仓储和生产需求保留与组件库存单位一致的非空单位代码为固定用量，BOM 损耗只写入物料比例行。
  - DEV-593-BOM-LOSS-ZONES（done）：Vue/Vite 在损耗开启时提供两个交互区域并按相同明细字段分区展示，非损耗区选中组件后锁定其库存单位。
  - DEV-593-BOM-PACKAGING-COST（done）：个、件、袋、盒等包材固定用量按匹配的物料成本单位计入 BOM 单位成本和标准制造成本。
  - DEV-593-DOCS-DEVELOPMENT-DELIVERY（done）：需求、验收、生产/物料手册和自动合同已同步，并仅交付 development。
- Verifier: application BOM 混合行、BOM PostgreSQL 仓储合同、生产固定包材需求、HTTP draft API、Vue BOM 定向测试和 PR-593 support 合同。
- Deployment: development 通过轻量部署脚本交付；production 不在范围，人工验收由 Van 完成。
- Last update: 2026-08-10 Asia/Shanghai

### PR-592-BOM-LOSS-GROSS-INPUT
- Branch: codex/fix-chuxiao-bom-loss-denominator-20260810
- Owner/session: Codex / 2026-08-10
- Status: review; TDD implementation, automated verification and development deployment complete at `bae5c748fc08`; Van manual acceptance todo
- Scope: BOM `material_loss_rate` 仍是当前业务唯一损耗来源，但含义按 Van 最新确认修正为“损耗占总投料比例”；成本、价格试算和新生产需求统一使用 `净用量 ÷ (1 - 损耗率)`。初晓哥伦比亚净配方25%、损耗19.5%、78元/kg时，损耗后用量31.0559%，折算成本24.22元。整体产出率与商品预期损耗继续中性化；历史冻结快照、价格表、订单、工单和库存流水不回算。
- DEV:
  - DEV-592-COSTING-GROSS-INPUT-LOSS（done）：成本领域、SQL、价格试算明细和Vue展示统一分母公式。
  - DEV-592-PRODUCTION-GROSS-INPUT-LOSS（done）：新计划、组件需求、WIP、领料和工单统一分母公式；新快照写 `yield_denominator`，旧 additive/无标记快照冻结兼容。
  - DEV-592-DOCS-DEVELOPMENT-DELIVERY（done）：需求、验收、成本/生产/物料手册和自动门禁已完成，随 `develop@bae5c748fc08` 部署 development。
- Verifier:
  - RED: 初晓哥伦比亚当前为 `25% × 1.195 × 78 = 23.3025元`；目标 `25% ÷ 0.805 × 78 = 24.2236元`。生产领域 6356g、18% 当前得到7501g，目标整克向上取整7752g。
  - Unit/build: costing、production、HTTP support、Vue定向与全量单元测试及Vite build。
- Deployment: `develop@bae5c748fc0839560db3c7e1e8cb0101f0748f0e` 已部署 development；源码备份 `/opt/stacks/erp/orderapp.backup.deploy-20260810105436-bae5c748fc08`，回滚镜像 `kferp-orderapp-rollback:development-20260810105436-bae5c748fc08`，外部 smoke HTTP 200。未做浏览器/API/业务验证；main 与 production 未操作。
- Last update: 2026-08-10 Asia/Shanghai

### PR-591-MINI-PULL-BRAND-SELF-LOGIN-GUARD
- Branch: codex/mini-pull-brand-elastic-reveal-20260810
- Owner/session: Codex / 2026-08-10
- Status: review；Van 第二轮 development 验收发现上拉展示后松手仍可停留在大块空白尾页。松手回弹互动、自动门禁、合入与 development 部署均已完成；PR 保持 review，REV 保持 todo，等待 Van 真机验收
- Scope: 小程序除瞬时启动路由外的 13 个实际业务页面，底标尾舱平时为零高度且不增加滚动区；只有在真实内容底部继续以竖直向上为主拉动时，才临时展开 `Drived By` 和透明银灰棵凡四字字标；`touchend` / `touchcancel` / `onHide` 后约 220ms 自动回弹隐藏，松手不能停留空白尾页。13 页使用普通冒泡触摸事件，不用 prevent/stop，不把全页改为 scroll-view。ERP 自停用防护保持不变。本轮验证后合入 `develop` 并部署 development；production 代码、微信上传、提审和发布不在范围。
- DEV:
  - DEV-591-MINI-PULL-UP-BRAND（done）：13 个实际业务页面已接入 `usePullUpBrandGesture` 和四个普通冒泡触摸处理；底标尾舱休眠时 `max-height: 0`，只在真实底部上拉手势期间展开，松手、取消或离开页面后自动回弹隐藏。透明银灰“棵凡咖啡”使用 420×124、9,009 bytes PNG。
  - DEV-591-SELF-LOGIN-DISABLE-GUARD（done）：API 已拒绝当前员工停用自身；BasicAuth 仍可恢复任意内部员工，其他管理员仍可启停他人；员工维护已禁用当前行开关并提示原因，真实隔离 PostgreSQL 状态/审计测试、Vue 928/928 和构建通过。
  - DEV-591-DOCS-DEVELOPMENT-DELIVERY（done）：第二轮松手回弹需求、验收、三份相关手册、种子和支持合同已同步；自动门禁、合入、development 部署和固定开发包同步均完成。
- Verifier:
  - RED: `go test ./internal/interfaces/http/support -run TestDev591MiniPullBrandSelfLoginGuardContracts -count=1` 首次因缺少 PR-591 种子失败。
  - Miniapp: `miniapp/src/utils/pullUpBrandFooter.test.ts`、miniapp 全量测试、类型检查和 development 构建。
  - Second follow-up RED/GREEN: 定向合同先因缺少手势 reducer、13 页 `usePullUpBrandGesture` 接线和可收回尾舱失败；修正后定向 10/10、miniapp 全量 205/205、类型检查、development mp-weixin 构建、13 页编译 WXML、PR-591 support、后端全包和差异检查均通过。
  - Auth: account-state handler 定向测试、CompanyStaffView 定向测试、前端 build 和 PR-591 支持合同。
  - Deploy gates: 服务器 Vue 928/928、miniapp 205/205、类型检查、development 构建、Go 全包、镜像内 Go 全包和外部 smoke 全部通过；固定开发包已同步。production 不操作。
- Manual: `orderapp-remote/docs/OP_MANUAL_MINIAPP_EMPLOYEE_ERP.md`; `orderapp-remote/docs/OP_MANUAL_CUSTOMER_PORTAL.md`; `orderapp-remote/docs/OP_MANUAL_SETTINGS_AUDIT.md`; `orderapp-remote/docs/acceptance/2026-08-10-mini-pull-brand-self-login-guard.md`。
- Deployment: `develop@bae5c748fc0839560db3c7e1e8cb0101f0748f0e` 已部署 development；源码备份 `/opt/stacks/erp/orderapp.backup.deploy-20260810105436-bae5c748fc08`，回滚镜像 `kferp-orderapp-rollback:development-20260810105436-bae5c748fc08`，外部 smoke HTTP 200。服务器小程序产物位于 `/opt/stacks/erp/orderapp/miniapp/dist/build/mp-weixin`；本机固定开发包 `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev` 已更新，旧包备份 `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev.backup-20260810110039-bae5c748fc08`。微信上传、提审、发布及 production 代码部署均未执行。
- Review: `REV-591-MINI-PULL-BRAND-SELF-LOGIN-GUARD` todo，等待 Van 在 development 人工验收上拉品牌显示与当前账号防自停用。
- Last update: 2026-08-10 Asia/Shanghai

### PR-590-MINIAPP-BLANK-TRACKING-SUBMIT
- Branch: codex/fix-miniapp-draft-submit-null-tracking-20260810
- Owner/session: Codex / 2026-08-10
- Status: review；订单非空文本字段兼容修复与草稿事务/审计合同已实现并通过自动化门禁，已依次交付 development 与 production，等待 Van 人工重试保留的 production 草稿
- Scope: 修复 production 员工小程序从服务器草稿正式提交订单时，空物流信息、备注和明细单位/规格被转换为 SQL `NULL` 并触发 `orders` / `order_items` 非空文本列约束的问题。`SaveOrder` 新建/完整更新与 `updateOrderHeader` 的 `ship_method`、`ship_tracking_no`、`notes`、`express_fee` 统一保存空字符串，订单明细 `unit` / `spec` 的空指针也规范化为空字符串；`VoidMany` 的空 `void_reason` 和行内更新清空 `notes` 同样不得写 SQL `NULL`。正式提交只有在订单、明细、草稿清理和原有操作日志同一事务完整提交成功后才清除员工草稿，任一失败继续保留草稿。操作日志沿用订单与 `employee_order_draft` 原合同，不新增日志类型。完成验证后依次交付 development 和 production；不修改小程序请求字段或微信端代码。
- DEV:
  - DEV-590-ORDER-NOT-NULL-TEXT-COMPAT（done）：订单新建、完整更新、订单头更新、订单明细、批量失效和行内备注更新统一遵守数据库非空文本合同，空值写入空字符串，不再写 SQL `NULL`。
  - DEV-590-DRAFT-TRANSACTION-AUDIT-COMPAT（done）：正式订单与草稿清理继续处于同一事务，提交失败保留草稿；订单创建和草稿删除沿用既有操作日志合同。
  - DEV-590-DUAL-ENVIRONMENT-DELIVERY（done）：需求、验收、小程序员工 ERP 手册与支持合同已同步；验证后按 develop/development → main/production 顺序完成双环境交付。
- Verifier:
  - Repository: `go test ./internal/infrastructure/postgres/sales -run 'TestOrderWritesKeepBlankNotNullTextFieldsNonNull|TestFormalOrderSaveClearsDraftInsideOrderTransaction' -count=1`。
  - Support: `go test ./internal/interfaces/http/support -run TestDev590MiniappBlankTrackingSubmitContracts -count=1`。
  - Delivery gates: `scripts/verify_kferp.sh changed` 通过；development 与 production 均通过服务器 Vue 925/925、小程序 195/195、类型检查/构建、完整 Go、镜像内 Go、容器健康和外部登录 smoke。
- Manual: `orderapp-remote/docs/OP_MANUAL_MINIAPP_EMPLOYEE_ERP.md`; `orderapp-remote/docs/acceptance/2026-08-10-miniapp-blank-tracking-submit.md`。
- Deployment: feature `fa173c24fd65fd76c12d824cfda2bda307d471d6` merged to `develop` as `062c9be73bc3f1a5376316ab4dd402dce581c05a` and deployed to development；source backup `/opt/stacks/erp/orderapp.backup.deploy-20260810011606-062c9be73bc3`，rollback image `kferp-orderapp-rollback:development-20260810011606-062c9be73bc3`，external smoke HTTP 200。已验证 develop 通过 production preflight 后合入 `main` as `91cda66ad15141dfca3746f65380d7ce264557d6` 并部署 production；source backup `/opt/stacks/erp-production/orderapp.backup.deploy-20260810013030-91cda66ad151`，rollback image `kferp-orderapp-rollback:production-20260810013030-91cda66ad151`，external smoke HTTP 200。两次部署均设置 `KFERP_SKIP_MINIAPP_EXPORT=1`，服务器仍完成小程序 production/development 构建验证，但未替换本机固定包，也未上传、提审或发布微信版本。未替 Van 重提 production 草稿，业务验收仍由 Van 完成。
- Last update: 2026-08-10 Asia/Shanghai

### PR-589-PRICING-TRIAL-PRODUCT-SPECS
- Branch: codex/pricing-trial-product-specs-20260810
- Owner/session: Codex / 2026-08-10
- Status: done；implemented, verified, merged to develop, deployed to development and accepted by Van on 2026-08-10
- Scope: 价格试算先按 PR-588 选择主商品，再从该父商品 active 且派生状态为空或 `active` 的具体子 SKU 中选择销售规格；同单位不同 SKU 不合并，默认 `default_sku_id`，没有有效子规格时与价格表一致回退有效主商品自身。单次试算沿用现有 `product_id + quote_unit` 提交所选具体 SKU 及其权威销售单位，并沿用后端 SKU → 父商品 BOM 回退；切换选择会立即作废旧的异步试算，使同规格结果可与商品价格表对账。
- DEV:
  - DEV-589-TRIAL-SPEC-CANDIDATES（done）：销售规格只来自当前主商品有效具体 SKU；同单位不同 SKU 独立，默认规格和历史商品回退明确。
  - DEV-589-CONCRETE-SKU-TRIAL（done）：单次试算提交具体 SKU `product_id` 和该 SKU 权威 `quote_unit`，不新增 API 字段或独立防伪/跨父校验。
  - DEV-589-DOCS-DEVELOPMENT-DELIVERY（done）：需求、验收、成本手册与支持合同已同步；TDD、API、Vue/Vite 构建门禁通过后已合入并部署 development。
- Verifier:
  - RED: `go test ./internal/interfaces/http/support -run TestDev589PricingTrialProductSpecsContracts -count=1` 在缺少 PR/DEV 种子和文档合同时失败。
  - GREEN: `product-settings.test.js` 191/191、frontend 全量 925/925、costing application/API/repository、support 全包、PR-589 合同、Vite build 和 `scripts/verify_kferp.sh changed` 均通过。
  - Deploy gates: 服务器 Vue 925/925、小程序 195/195、类型检查/development 构建、完整 Go 测试、镜像内 Go 测试、容器启动和脚本内置外部 smoke 均通过。
  - Manual: `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-08-10-pricing-trial-product-specs.md`。
- Deployment: feature `d3ae9d29` merged to `develop` as `4341a8eb9683f37c2d4fe6bf4978cbfdbb703816` and deployed to development with `KFERP_SKIP_MINIAPP_EXPORT=1 ./deploy_orderapp.sh development`; source backup `/opt/stacks/erp/orderapp.backup.deploy-20260810004102-4341a8eb9683`; rollback image `kferp-orderapp-rollback:development-20260810004102-4341a8eb9683`; built-in external smoke returned HTTP 200. Van confirmed the previous issue was verified on 2026-08-10; PR-589 and REV-589 are closed. `main` and production remained untouched by PR-589.
- Last update: 2026-08-10 Asia/Shanghai

### PR-588-PRICING-TRIAL-PARENT-PICKER-BOM-ACCORDION
- Branch: codex/price-trial-bom-list-compact-20260809
- Owner/session: Codex / 2026-08-09
- Status: implemented, verified, merged to develop and deployed to development; Van manual acceptance todo
- Scope: 商品价格管理的价格试算只选择启用主商品，不单列销售规格子 SKU；商品候选按录单相同的全部/熟豆/挂耳/生豆/速溶咖啡点击方式过滤。生产 BOM 删除列表标题下重复描述，分组相关操作压缩为桌面一行、窄屏最多两行；模板与全局未分类采用单展开手风琴，分页只服务当前展开组的 BOM 行，无模板时平铺分页。
- DEV:
  - DEV-588-TRIAL-PARENT-PRODUCTS（done）：价格试算只保留 active 且无父商品的主商品候选，子 SKU 搜索命中仍归并到主商品。
  - DEV-588-TRIAL-PRODUCT-KIND-FILTER（done）：价格试算商品选择复用录单的动态商品类型按钮、关键词组合过滤和点击选中交互。
  - DEV-588-BOM-COMPACT-GROUP-ACTIONS（done）：删除生产 BOM 列表描述，分组维护/移动/设置工具栏压缩到一行或最多两行。
  - DEV-588-BOM-SINGLE-EXPANDED-PAGINATION（done）：第一顶层组默认展开，模板与未分类互斥切换；分页只统计展开组 BOM，切组/状态/搜索回第一页。
  - DEV-588-DOCS-DEVELOPMENT-DELIVERY（done）：文档与支持合同已同步；已合入 develop 并最轻量部署 development，不做浏览器或业务验证。
- Verifier:
  - RED: product-settings/searchable-select 合同先因缺少主商品 helper、类型筛选插槽与交互失败；bom 合同先因旧描述、可多组展开且缺少当前组分页失败。
  - GREEN: frontend-vue-shell 全量测试 901/901 passed；PR-588 主商品/类型筛选与 BOM 手风琴分页定向测试通过。
  - Build safety: frontend-vue-shell Vite build passed；不做浏览器或 development 业务验证，由 Van 人工验收。
  - Contract: `TestDev588PricingTrialParentPickerBomAccordionContracts` 与 `TestDev588BomListRemovesVerboseDescription` GREEN。
  - Deploy gates: 服务器 Vue 测试 922/922、小程序测试 195/195、类型检查/构建、完整 Go 测试与镜像内 Go 测试均通过。
- Deployment: feature `f2f25a57` merged to `develop` as `7c96e62ef4e71d06c603ca5213a0937927ae56d8` and deployed to development with `KFERP_SKIP_MINIAPP_EXPORT=1 ./deploy_orderapp.sh development`; source backup `/opt/stacks/erp/orderapp.backup.deploy-20260809225406-7c96e62ef4e7`; rollback image `kferp-orderapp-rollback:development-20260809225406-7c96e62ef4e7`; built-in external smoke returned HTTP 200. Browser/API business acceptance was not run and remains with Van. `main` and production untouched.
- Last update: 2026-08-09 Asia/Shanghai

### PR-595-UNIFIED-CATEGORY-MOVE-INTERACTION
- Branch: codex/four-list-category-move-20260810
- Owner/session: Codex / 2026-08-10
- Status: development deployed; automated verification complete; awaiting Van acceptance
- Scope: 物料档案、生产 BOM、商品档案和选中具体仓库且非客户上下文的仓库内部列表统一采用“移动到分类”状态交互：勾选对象后点击按钮，右侧列表置灰；左侧分类树提示选择目标、自动展开并可滚动；点击允许的分类立即移动且不二次确认；完成或取消后恢复此前展开节点、当前分类和滚动位置。四页继续保留各自既有搜索、筛选、分组层级和分页语义；无模板时左树仅显示 `全部分类`、右侧平铺、移动禁用且底部设置入口保留。
- DEV:
  - DEV-595-SHARED-MOVE-STATE：抽取或复用可测试的移动状态与分类树快照/恢复逻辑，覆盖进入、目标选择、成功、失败和取消。
  - DEV-595-MATERIAL-ARCHIVE：适配物料档案分类树与现有物料搜索筛选。
  - DEV-595-PRODUCT-BOM：适配商品档案与生产 BOM，并保留各自分组内分页及 BOM 搜索筛选。
  - DEV-595-WAREHOUSE-INVENTORY：适配选中仓库内物品列表，使用 `warehouse_inventory_item` 与精确 `<warehouse code>:<item_type>:<item_id>:<spec_g>` identity；warehouse code 仅作命名空间。分类只过滤 stock API 当前服务端页，不发送 `group_id/group_item_id`，保持 `total/page/limit`；全部仓库/客户上下文仅分类层面平铺且不可移动，既有 WIP/追溯不变，PR-442/458 查询只作历史兼容。
  - DEV-595-DOCS-ACCEPTANCE：同步单一来源操作手册、需求种子和自动化验收证据。
- Verifier:
  - Unit: 最新 `origin/develop` 基线下 frontend-vue-shell 全量 946/946 GREEN，合并树定向 260/260 GREEN；`scripts/verify_kferp.sh backend` Go 全包 GREEN
  - API: Go HTTP/support 全包 GREEN；开发环境只读需求 API HTTP 200 并可见 PR-595，未执行业务数据写入或浏览器业务流
  - Frontend/build: 本地及服务器 Vite build GREEN（400 modules）；服务器 miniapp 205/205、typecheck、development mp-weixin build GREEN
  - Manual: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`
  - Review/acceptance: 自动化证据写入 `orderapp-remote/docs/acceptance/2026-08-10-unified-category-move-interaction.md`; 页面业务验收由 Van 后续执行
- Deployment: feature `8c32c89e6a381d3493f31604cbb0d497d9a7b830` pushed and merged to `develop` as `8c182a4cbf86a05a0bf55cae06fea34fbbc88c5f`；development 已部署该提交。备份 `/opt/stacks/erp/orderapp.backup.deploy-20260810154836-8c182a4cbf86`，回滚镜像 `kferp-orderapp-rollback:development-20260810154836-8c182a4cbf86`；`erp_orderapp` 运行中且 restart count 0，开发登录 HTTP 200、认证应用 HTTP 303、需求 API HTTP 200 并可见 PR-595、近期 error 0。production、`main` 未操作，浏览器/业务人工验收仍由 Van 执行。
- Last update: 2026-08-10 15:56 Asia/Shanghai
- Notes: 功能最初基于 `develop` `fb4aea5c` 使用草案编号 PR-588；同步后 `origin/develop` 已由 PR-588～594 占用。重放到最新 `origin/develop` `99239638` 后以 `scripts/reserve_req_id.sh` 确认并改用下一可用编号 PR-595，未改写上游历史需求。原任务要求不合并/不部署，Van 在 2026-08-10 后续明确要求合并 `develop` 并部署 development，当前记录按该最新指令闭环。

### PR-587-PRICE-LIST-BOM-FIXES
- Branch: codex/price-list-bom-fixes-20260809
- Owner/session: Codex / 2026-08-09
- Status: 1a/3/4 + 1b implemented, verified, merged to develop and deployed to development; 1c/2 root-caused, in progress
- Scope: Van 2026-08-09 四项问题。(1a) 录单"选择价格表"抽屉标题与提示文案由"豆单"改为"价格表"。(3) 商品价格表平铺价格行新增"撤销人工修改"，删除人工覆盖价恢复系统计算价。(4) 生产 BOM 分组工具栏紧凑单行 + 列表窗口加高与详情齐平（沿用 fcccaffd）。(1b) 价格表类型按商品档案分类模板动态化、删除硬编码"咖啡熟豆"——动态分组基础设施已存在(beanListVersionGroupIdentity/buildClassificationPriceListTypeOptions)，但录单 syncBeanListVersionForCustomer 仍用硬编码 orderBeanListTypes，且"咖啡熟豆"非硬编码 UI 文案（仅测试分类名），需 Van 澄清具体所见选项。(1c) 生产新版本价格表发布后录单仍用旧版——前后端默认逻辑均取最新(is_default=group_rank=1)，public_fallback 按组给客户自定义版本优先；需生产数据确认(客户自定义优先 或 group_key/分类不匹配)。(2) 价格试算 50/磅 vs 价格表 51——两条路径用不同成本模型：ExplainCommercialPrice(梯度/生豆成本+参数) vs calculatePricingRuleTrial(完整 BOM+工艺路线+工位成本)，自然分叉，需产品决策对齐口径。
- Verifier:
  - Unit: node --test src/lib/costing-price-list-workflow.test.js src/lib/bom.test.js src/lib/costing-bean-list-version-ui.test.js src/lib/order-entry.test.js src/lib/product-price-list-selection.test.js src/lib/product-price-list-types.test.js -> 97+151 GREEN
  - Frontend/build: npm run build GREEN（仅既有 chunk-size warning）
  - Manual: 价格表选择抽屉改名、平铺价格行撤销人工修改需同步 orderapp-remote/docs 手册（待 1b/1c 落定后一起更新）
- Evidence: commit 245af582(1a+3) + fcccaffd(4); canRevertPriceListFlatRow/revertPriceListFlatRowOverride TDD RED->GREEN
- Evidence(1b): commit 72682319 on codex/order-price-list-type-filter-fix-20260809 -> merged 23ccd9b8; filterBeanListVersionOptionsToCurrentTypes 改用 publicationTypeIdentityForPriceListType 解析 classificationTemplateID(8e15+groupID) 匹配，修复旧实现用负哨兵 type.id 导致 .filter(id>0) 清空、抽屉隐藏全部价格表的回归；TDD RED(3 用例,真实负id类型)->GREEN(129/129); 真实 dev 数据验证: 录单抽屉仅 pub 108(咖啡豆,8e15+1532) 5 个历史遗留类型隐藏(customer 0/122 均只留 108); 商品仅曜石(80 族->1)
- Deployment(1b): ./deploy_orderapp.sh development -> origin/develop=23ccd9b8a3acb81dddae72ac563c455da82e86ef (2026-08-09); backup /opt/stacks/erp/orderapp.backup.deploy-20260809190344-23ccd9b8a3ac; rollback kferp-orderapp-rollback:development-20260809190344-23ccd9b8a3ac; smoke https://dev.qacoohee.com/app/login HTTP 200; 部署源码 grep publicationTypeIdentityForPriceListType=2(导入+使用); erp_orderapp Up, erp_postgres healthy
- Deployment(1a/3/4): origin/develop=cd8c8baba0c8a68922facb75a869c9b1db8e9f63; backup /opt/stacks/erp/orderapp.backup.deploy-20260809163322-cd8c8baba0c8; rollback kferp-orderapp-rollback:development-20260809163322-cd8c8baba0c8; dev_289 合约已跟进'价格表版本'改名
- Last update: 2026-08-09 Asia/Shanghai

### PR-586-BOM-GROUP-CONFIG-DRAWER
- Branch: codex/bom-group-config-drawer-20260809
- Owner/session: Codex / 2026-08-09
- Status: implementation + automated verification complete; merged to develop and included in a later development deployment
- Scope: 生产 BOM 分组模板配置改为与仓库库存一致的弹窗模式--不再把分组模板选择（checkbox+保存）平铺在列表顶部，改为点击"设置分组模板"打开抽屉选择；BusinessGroupControls 紧凑展示并在 extra-actions 放"设置分组模板"入口；未选模板时给出紧凑空状态+设置/维护按钮。低频操作收进抽屉，列表顶部占用更少空间。
- Verifier:
  - Frontend: node --test src/lib/bom.test.js + feature-group-selection-ui.test.js; npm run build
  - Manual: orderapp-remote/docs BOM 分组手册同步"设置分组模板抽屉"交互
- Evidence: bom.test.js 新增抽屉契约 RED->GREEN; 全量前端 908/908; build 通过; Go TestDev450/453/458 通过; 手册 OP_MANUAL_PRODUCTION.md 已更新; acceptance 2026-08-09-bom-group-config-drawer.md
- Deployment: commit e46a2c84 is an ancestor of development commit 23ccd9b8 and was included when PR-587 was deployed to development on 2026-08-09; no separate PR-586 deployment is pending.
- Last update: 2026-08-09 Asia/Shanghai

### PR-GROUP-TEMPLATE-THREE-PAGE-UNIFICATION
- Branches: codex/group-template-parent-level (商品档案, merged), codex/bom-group-template-parent-level (BOM, merged), codex/warehouse-inside-grouping (仓库, merged)
- Status: implemented, verified, merged to develop and deployed to development. All on develop=67afba8a.
- Scope:
  - 商品档案: 分组模板作为大类之上可展开收缩的父级大分组(template_label右侧标签→模板表头行+template_total)。
  - 生产BOM: 与商品档案一致的三层分组(模板>大类>小类),单数分组→复数,折叠模板表头隐藏其下所有BOM。
  - 仓库库存: 删除左侧仓库外分组,改为每个仓库内独立分组。选中仓库后顶部设置分组模板+移动到分组,库存表按模板>大类>小类三层展示,同一物品多批次归在同一组下。模板共用(feature_key=warehouse_inventory),每仓独立分配;object_key=warehouse_inventory_item,object_ref=warehouse:item_type:item_id:spec_g。
- Verifier: 前端 885/885 通过; npm run build 通过; Go support+stock 包通过; 部署后 /app/vue-shell/?view=warehouseInventory 认证 200,JS bundle 含 warehouse_inventory_item 标记。
- Deployment: ./deploy_orderapp.sh development → origin/develop=67afba8a18f4ea37be0ccb923b985d0a0807bc62; backup /opt/stacks/erp/orderapp.backup.deploy-20260809105048-67afba8a18f4; rollback kferp-orderapp-rollback:development-20260809105048-67afba8a18f4. erp_orderapp Up, erp_postgres healthy.
- Workflow convention: 开发分支做完验证通过后,自动合入 develop 并部署到开发环境(用户 2026-08-09 确认)。
- Last update: 2026-08-09 Asia/Shanghai


### PR-585-BOM-SINGLE-MATERIAL-LOSS
- Branch: codex/fix-cookie-bom-cost-20260807
- Owner/session: Codex / 2026-08-07
- Status: superseded by PR-592 for loss math; BOM naming and removal of overall yield remain complete
- Scope: 删除当前 BOM 的整体产出率/整体预期损耗业务概念；生产 BOM 的当前名称统一去掉编号、`生产 BOM` 和版本号等结构性前后缀，只保留业务名。PR-585 当时采用的加法损耗公式已由 PR-592 更正为 `净配方 ÷ (1 - BOM原料损耗率)`；历史工单、库存流水和价格快照不回算。
- DEV:
  - DEV-585-SINGLE-LOSS-MATH：历史交付的加法损耗公式已由 PR-592 替代；当前曲奇 1kg 的 BOM 物料成本为 `64.6875元/kg`，冻结工序后标准制造成本为 `67.2942元/kg`。
  - DEV-585-REMOVE-OVERALL-YIELD：Vue/Vite BOM 与商品生产配置不再展示或提交整体产出率/整体预期损耗；当前业务 API 和计算不再读取旧 `yield_rate/expected_loss_rate` 放大结果。
  - DEV-585-HISTORY-COMPATIBILITY：旧字段仅保留历史读取兼容，已冻结工单、历史库存流水、已发布价格表和订单快照不重算。
  - DEV-585-BOM-NAME-NORMALIZATION：BOM 列表、详情及新建/修改/复制写入口幂等清洗 `BOM-000659`/`BOM000643`、`生产 BOM / V001` 等结构性前后缀；开发和生产现有名称通过业务 API 修复并保留状态。
  - DEV-585-DOCS-ACCEPTANCE：同步生产、成本、商品物料手册、需求和验收证据。
- Verifier:
  - RED: 曲奇 `54×75% + 45×25%` 在 20% 原料损耗下当前按除法和旧 80% 产出率得到 `83.47`，而非唯一加耗口径；BOM 详情标签仍可拼出编号、后缀和版本。
  - Unit/API: costing、production、BOM application/repository/API 定向测试及相关全量 Go 测试。
  - Frontend/build: Vue BOM/商品配置源测试、全量前端测试和 Vite build。
  - Manual: `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`。
  - Review/acceptance: `orderapp-remote/docs/acceptance/2026-08-07-bom-single-material-loss.md`; deployment 后由 Van 人工验收。
- Environment data: development 通过现有 API 清洗 128 条名称，production 清洗 149 条；两个环境残留均为 0，BOM 总数及启用/停用状态不变，操作日志分别新增 128/149 条。回滚映射分别位于 `/opt/stacks/erp/backups/bom-name-normalization-20260807T235317.json` 和 `/opt/stacks/erp-production/backups/bom-name-normalization-20260807T235348.json`。
- Deployment: development only with the lightweight ERP path; production application deployment is explicitly out of scope.
- Last update: 2026-08-08 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh --claim` 因本机 awk 多行字符串兼容问题未写入；按脚本返回的 PR-585 手工登记。实际生产损耗报表可继续记录真实投入/产出，但不得作为 BOM 计划或标准成本的第二层配置参数。

### PR-584-PRODUCT-MULTI-GROUP-TEMPLATES
- Branch: codex/pr584-feature-owned-group-selection-20260807
- Owner/session: Codex / 2026-08-07
- Status: corrected implementation and targeted GREEN complete; previous development delivery used the reversed ownership model and is being superseded; minimal development redeploy pending; PR in review; Van acceptance todo
- Scope: 分组模板只维护模板与分类树，由商品档案多选自己使用的分组模板；商品档案按所选模板分类和收纳，商品价格表直接继承同一组模板作为商品类型；修复父级大类收起时子类仍保持展开的问题。
- DEV:
  - DEV-584-INDUSTRY-FIELD-MULTI-TEMPLATE：商品配置多模板引用、旧标量兼容、字段并集清理和原子审计。
  - DEV-584-GROUP-USAGE-MULTI-REFERENCE：各功能页面维护自己选用的分组模板；分组模板页不再选择功能，功能选择原子保存并写操作日志。
  - DEV-584-PRODUCT-GROUP-UNION-COLLAPSE：商品档案多选并合并展示全部已选模板、单一未分类、无选择平铺和父级折叠隐藏全部后代。
  - DEV-584-PRICE-LIST-INHERIT-PRODUCT-GROUPS：商品价格表不维护独立分组引用，按商品档案所选模板生成一一对应的商品类型并忽略历史 `price_list` 引用。
  - DEV-584-DOCS-ACCEPTANCE-DEPLOY：同步手册与验收证据，验证后合入 develop 并部署 development。
- Verifier:
  - RED correction contract: `go test ./internal/interfaces/http/support -run TestDev584ProductMultiGroupTemplatesDeliveryContracts -count=1` failed because `DEV-584-PRICE-LIST-INHERIT-PRODUCT-GROUPS` and corrected feature-owned documentation were absent.
  - Unit/API: catalog application/repository/HTTP、costing 定向包、PostgreSQL 16.13 隔离库与场景脚本 GREEN。
  - Frontend/build: corrected full frontend run 900/900；终审新增的同价目类型模板刷新回归定向 51/51 GREEN；合并前保留最小构建门禁。
  - Manual: product archive、material/BOM/warehouse feature selection、group-template settings and inherited price-list types synchronized.
  - Review/acceptance: `orderapp-remote/docs/acceptance/2026-08-07-product-multi-group-templates.md`; review P1/P2 findings closed. Van requested no browser/development business verification and will manually accept after deployment.
- Deployment: previous implementation `eb553559` was merged as `bb6a3504` and deployed to development, but its template-owned “功能引用” model does not satisfy the corrected acceptance contract. Corrective branch merge and development redeploy are pending. `main`, production, the local miniapp export, WeChat upload/review/release remain untouched.
- Last update: 2026-08-07 Asia/Shanghai
- Notes: 原脏工作区不动；本次修正从 `origin/develop@f62f686f` 的独立工作区实施。权威关系改为功能侧有序选择：商品、物料、生产 BOM、仓库库存分别通过 `/api/business-group-feature-selections/{feature_key}` 读写；模板保存不得反向覆盖选择；商品价格表不得拥有独立 `price_list` 选择。旧单行业模板标量继续兼容。按 Van 2026-08-08 指示，只做 development 最轻量部署，不做浏览器或业务验证。

### PR-583-RECIPIENT-COMPACT-ADDRESS-DIRECT-SHIP-PICKER
- Branch: codex/pr583-recipient-directship-20260807
- Owner/session: Codex / 2026-08-07
- Status: implementation and verification complete; merged to develop and ERP development deployed; DevTools and Van acceptance todo
- Scope: 修复无分隔收货地址把整段误作姓名并清空地址的问题；一件代发商品明细改为与员工录单一致的“商品、规格、数量”常驻行和融合搜索/分类商品弹层。
- DEV:
  - DEV-583-COMPACT-RECIPIENT-PARSE：共享 `POST /api/customer-recipient/parse` 保守识别完整行政区地址末尾紧邻手机号的 2–4 字姓名；低置信度时保留地址并让姓名为空。
  - DEV-583-SHARED-PRODUCT-PICKER：员工录单与一件代发共用商品族底部弹层，统一分类、名称、拼音、首字母、编码、SKU 与规格搜索。
  - DEV-583-DIRECT-SHIP-LINES：一件代发初始和提交后保留空商品行，商品/规格/数量始终显示，默认规格和数量沿用员工录单，多行与有效行归并后提交。
  - DEV-583-DOCS-ACCEPTANCE-DEPLOY：同步需求、验收、客户门户手册，完成验证、develop 合并、development ERP 部署和小程序开发版导入。
- Verifier:
  - Unit: shared recipient parser exact/compact/safety tests；direct ship row/default spec/payload helper tests。
  - API: ERP、员工小程序和客户代发会话共用解析 API，结果一致且不回显原文；代发目录隔离与库存重验回归。
  - Frontend/build: miniapp targeted/full tests、typecheck 与 development mp-weixin build GREEN；微信开发者工具交互验收待办。
  - Manual: `orderapp-remote/docs/OP_MANUAL_CUSTOMER_PORTAL.md`。
  - Review/acceptance: `orderapp-remote/docs/acceptance/2026-08-07-recipient-direct-ship-picker.md`；Van development 业务验收待办。
- Deployment: feature merged to `develop` as `35cbe1a8`; the shared development deployment of `bb6a3504` included its ERP and server-built development miniapp sources. Source backup `/opt/stacks/erp/orderapp.backup.deploy-20260807231446-bb6a35041965`; rollback image `kferp-orderapp-rollback:development-20260807231446-bb6a35041965`. Local miniapp export was intentionally skipped, so DevTools import/preview remains pending; production/main/WeChat upload-review-release were not touched.
- Last update: 2026-08-07 Asia/Shanghai
- Notes: 原脏工作区不动；解析和商品选择本身只读，不新增日志类型，发货提交/取消继续使用现有审计。RED/GREEN、独立复审、全量 Go、miniapp 195 项、typecheck、development 构建、develop 合并和 ERP development 部署已完成；等待 DevTools 与 Van 验收。

### PR-582-MINI-FULFILLMENT-LIST-INVENTORY-NAVIGATION
- Branch: codex/mini-fulfillment-search-inventory-multiselect-20260807
- Owner/session: Codex / 2026-08-07
- Status: implementation RED/GREEN、integration and development delivery complete; PR in review; Van acceptance todo
- Scope: 优化代加工客户小程序发货中心和我的库存：发货条目以目的地与收件人为主标题，支持包裹有效发货时间与客户/电话/目的地搜索；库存详情改为独立页面，列表支持商品搜索和多选后一次预填生产工单。
- DEV:
  - DEV-582-DIRECT-SHIP-LIST：发货中心按包裹有效发货时间提供当天、三天内、一周内、当月和自定义范围筛选；按收件客户/收件公司、收件人、电话和目的地服务端模糊搜索，并返回标准分页元数据。有效时间优先真实 `shipped_at`，历史/订单抽屉物流缺少该时间时兼容使用首条物流录入时间。
  - DEV-582-INVENTORY-DETAIL：库存卡片进入独立详情页，使用微信原生导航栈返回；详情展示汇总与批次追溯并可添加生产工单。
  - DEV-582-INVENTORY-MULTI-PREFILL：库存列表支持商品名称服务端搜索、分页和跨搜索/跨页多选且选中项不丢失；多项通过一次性内存上下文进入生产工单并分别填数量，未配置可用 BOM 的商品明确提示。
  - DEV-582-DOCS-ACCEPTANCE-DEPLOY：同步需求、验收、客户门户/履约/库存手册，完成测试、开发构建、develop 合并与 development 部署。
- Verifier:
  - RED: 发货卡片仍显示 `DSR-*`，列表 API 无有效发货时间/关键词/分页参数；库存详情内嵌且生产预填只支持单项并可能重复消费。
  - Unit/API: customer fulfillment 应用、HTTP、PostgreSQL筛选分页测试；miniapp 发货筛选、库存导航、多选和一次性预填测试。
  - Frontend/build: miniapp targeted/full tests、typecheck、development mp-weixin build、页面清单与微信开发者工具交互验收。
  - Manual: `orderapp-remote/docs/OP_MANUAL_CUSTOMER_PORTAL.md`; `orderapp-remote/docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md`; `orderapp-remote/docs/OP_MANUAL_STOCK.md`。
- Deployment: first development delivery used `origin/develop` commit `6fa32c00c344f0be3d3495fcf342f32bfc691b1f` with `./deploy_orderapp.sh development`; server source backup `/opt/stacks/erp/orderapp.backup.deploy-20260807175731-6fa32c00c344`, local miniapp backup `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev.backup-20260807180326-6fa32c00c344`. Development containers are healthy and `https://dev.qacoohee.com/app/login` returned HTTP 200. WeChat DevTools re-imported the fixed development directory `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev`; UI smoke covered shipment filters/search and the independent inventory list/detail flow. `main`, production and WeChat upload/review were not touched.
- Last update: 2026-08-07 Asia/Shanghai
- Notes: 每个包裹优先取最新非空 `order_shipment_orders.shipped_at`；历史/订单抽屉物流没有真实时间时取最早 `order_shipping_trackings.created_at` 作为兼容有效时间。任一包裹按 Asia/Shanghai 自然日命中即返回整张申请及全部包裹；启用时间筛选时无有效时间的记录不命中。新增筛选、导航和预填只读交互不新增操作日志类型；最终生产申请继续沿用既有审计写接口。

### PR-581-MINI-CUSTOMER-FULFILLMENT-CLOSED-LOOP
- Branch: codex/mini-customer-fulfillment-closed-loop-20260806
- Owner/session: Codex / 2026-08-06
- Status: implementation and independent review complete; merged to develop and deployed to development at `b6431f01`; API DEV-E2E and DevTools visual acceptance complete; awaiting Van business confirmation
- Scope: 重构代加工客户小程序的一件代发、生产工单、客户库存、发货中心与费用中心；复用 ERP 地址解析、商品选择、生产 BOM、中央库存和真实工单链路，补齐工单费用模板与账单闭环，并部署开发环境。
- DEV:
  - DEV-581-DIRECT-SHIP：客户仓库存目录、多商品发货、FIFO/跨仓拆单、幂等预留及内部代发唯一写入。
  - DEV-581-PROCESSING-WORK-ORDERS：多商品生产申请、BOM 物料预览、WIP/库存校验预留、客户目标仓与真实工单状态联动。
  - DEV-581-CUSTOMER-INVENTORY：客户绑定成品仓中央库存列表、批次详情及库存到生产工单预填。
  - DEV-581-PROCESSING-BILLING：版本化代加工费用模板、完工工单费用预览/账单快照和小程序账单详情。
  - DEV-581-MINIAPP-UX：入口改名、发货中心、表单精简、共享商品选择、能力隐藏和账单/库存详情。
  - DEV-581-DOCS-ACCEPTANCE-DEPLOY：需求、验收、客户门户/履约/生产/库存手册、开发测试数据、develop 合并和 development 部署。
- Verifier:
  - Command: `./scripts/verify_pr581_customer_closed_loop.sh` (targeted Go/API + full Vue tests/build + full miniapp tests/typecheck/development build/artifact manifest).
  - Unit: full Go `go test ./...` GREEN；miniapp 173/173 GREEN；ERP Vue 881/881 GREEN。
  - API: shared recipient parser、direct ship、processing、inventory、billing lifecycle and permissions GREEN；customerfulfillment/customerportal/production/sales 真实 PostgreSQL 回归 GREEN。
  - Frontend/build: Vue/Vite build、miniapp typecheck、development mp-weixin build、13-page/52-file artifact manifest GREEN。
  - Remote preflight: feature、schema upgrade-order、authentication 和 customer completion warehouse hotfix 均通过远端发布前检查；Go 测试、ERP Vue 881 项和 miniapp 173 项均 GREEN。
  - Manual: customer portal、fulfillment、production、stock、finance、requirements and acceptance single-source docs synchronized.
  - Review/acceptance: independent contract review found and closed billing menu/permission split; final review has no open P0/P1; eight new routes returned the expected authentication response and the shared recipient parser returned one JSON document; Codex API DEV-E2E and visual acceptance are complete, with Van business confirmation pending.
- DEV-E2E: shared address parsing passed; cross-warehouse FIFO direct ship created two packages and passed idempotency/cancellation; production request `3` flowed through plan `86`, work orders `42`/`43` and process cards `65`/`66` to completion in the customer frozen warehouse, producing 4 units of 227g and 3 units of 454g (454g customer inventory total 5 after production); batch `FP-48` exposes production date/inbound time and legacy batches expose the history marker; bill `CPB-19-00000001` contains 2 work orders, 6 lines and total `91.00`, charges customer-owned materials at `0`, and passed idempotency; required operation logs have no gaps.
- Deployment: feature `6d31cebc` merged to develop as `0f32b5e7`; legacy-schema startup order was corrected by hotfix `5772daa9` / merge `32dac811`, authentication compatibility by hotfix `633d1573` / merge `b6bf1670`, and omitted customer completion warehouse by hotfix `37def50a` / PR `#17` / merge `b6431f01`. Final `origin/develop@b6431f01` is deployed to development. Source backup `/opt/stacks/erp/orderapp.backup.deploy-20260807151012-b6431f013acf`; rollback image `kferp-orderapp-rollback:development-20260807151012-b6431f013acf`; application container is healthy.
- DevTools: latest fixed development package contains all 52 manifest files; the project was reopened, showing 0 errors and 0 warnings. Home page, fulfillment center, production, inventory batch, bill detail and profile entry hiding passed visual inspection. No WeChat upload, review or release was performed.
- Last update: 2026-08-07 Asia/Shanghai
- Notes: 原脏工作区不动；实现从最新 origin/develop 的干净隔离分支进行。测试账号凭据不写入源码、文档或日志。Codex DEV-E2E 只通过正常 ERP/API 执行并已全部通过；测试数据 `DEV-E2E-PR581-20260807` 保留至 Van 确认后再清理。Van 业务确认仍待；`main`、production 和微信上传/审核均未操作。

### PR-580-CUSTOMER-PORTAL-EXTERNAL-USER-CAPABILITY-TEMPLATE
- Branch: codex/miniapp-address-portal-fix-20260804
- Owner/session: Codex / 2026-08-04
- Status: merged to develop/main; development and production deployed; automated/read-only smoke complete; awaiting Van acceptance
- Scope: 客户门户配置新增或设置外部用户密码时，不再把外部账号关联误当成 ERP 工作台授权；无 ERP 工作台能力的模板仍可维护门户登录账号，显式 ERP 工作台绑定继续受能力模板限制。
- DEV:
  - DEV-580-EXTERNAL-ACCOUNT-WORKBENCH-SEPARATION：active 且门户启用的非工作台/空模板客户可维护外部账号、改密码并登录客户小程序；门户关闭时拒绝创建、重置和启用但仍可禁用；工作台上下文继续拒绝，显式工作台绑定门禁不变。
  - DEV-580-ERP-SESSION-GATE：ERP 密码登录和既有 Bearer 会话实时复用工作台资格判定；密码、账号、员工、客户、门户、模板、角色或绑定发生安全变化时旧 token 永久失效，普通姓名、地址、显示与模板文案修改不误退登录；短信兼容登录只允许既有 active 内部员工。
  - DEV-580-AUTH-BOOTSTRAP-HARDENING：停用匿名按手机号设密码；无真实短信通道时发送接口 fail closed 且不回显/落库/建员；管理员账号维护仅限内部员工。
  - DEV-580-EXTERNAL-USER-PERMISSION：外部用户列表和写接口使用 `customers.read/write`，其他客户履约接口保持 `stock.read/write`。
  - DEV-580-EXTERNAL-USER-AUDIT：外部账号创建、密码重置、登录启停在同一事务写 `customer_external_user` 业务审计，操作者只取已认证身份，不记录密码或哈希，并在操作日志显示可读业务归类。
  - DEV-580-MINI-SESSION-REVOCATION：外部账号投影和内部员工的小程序会话实时校验账号、active 关联、客户、门户与角色；安全状态恢复后旧 token 不自动复活，普通资料编辑不误退登录。
  - DEV-580-ACTIVE-BINDING-MUTATION：历史 inactive 外部账号只读保留，旧客户不能修改新客户当前账号。
  - DEV-580-DOCS-ACCEPTANCE：同步客户门户、客户履约手册、需求验收、PR/DEV/REV 和合并证据。
- Verifier:
  - Unit: full Go PASS; support full PASS; miniapp 157/157 PASS; Vue 876/876 PASS.
  - API: isolated PostgreSQL password/SMS/session/portal-disabled matrix, 9 类 ERP 永久撤销、20 项 mini 安全/良性矩阵及 external-user audit/rollback PASS。
  - Frontend/build: Vue build, miniapp typecheck, development mp-weixin build and 13-page manifest PASS.
  - Manual: customer portal, fulfillment, requirements and acceptance synchronized.
  - Review/acceptance: 终审发现的公开认证、ERP/mini 旧会话复活、良性资料误退登录和 inactive 绑定绕过均已完成 RED→GREEN；独立复审确认无剩余 P1/P2，Van development business acceptance pending.
- Deployment: `origin/develop@49489cbd3a7c205dbb033d4690d1d9672faf149c` deployed to development；release merge `a06aa95ebe38d7b91806cd234032c0cc3bb62a7e` merged to `main` and deployed to production；production database backup `/opt/stacks/erp-production/backups/pre-deploy-20260805232757-a06aa95ebe38.dump` passed list and isolated restore verification；source backup `/opt/stacks/erp-production/orderapp.backup.deploy-20260805233037-a06aa95ebe38`；rollback image `kferp-orderapp-rollback:production-20260805233037-a06aa95ebe38`；external login HTTP 200, application restart count 0, PostgreSQL healthy, critical log marker count 0.
- Last update: 2026-08-05 Asia/Shanghai
- Notes: 同步校正外部用户接口权限为 customers.read/write；新增现有 `audit_logs` 上的业务审计记录但不新增 schema；验证不修改真实客户数据。
- Evidence: `orderapp-remote/docs/acceptance/2026-08-04-miniapp-customer-address-portal-external-user.md`；feature `0bb882f3`，develop merge `6e3b4daf`，development deploy `49489cbd`。

### PR-579-MINIAPP-CUSTOMER-ADDRESS-PASTE
- Branch: codex/miniapp-address-portal-fix-20260804
- Owner/session: Codex / 2026-08-04
- Status: merged to develop/main; development and production deployed; automated/read-only smoke complete; awaiting Van acceptance
- Scope: 员工小程序新增或维护客户时可粘贴整段收货信息，并通过 ERP 客户档案同一地址解析接口自动填入联系人、电话和联系地址；解析规则只保留一份。
- DEV:
  - DEV-579-SHARED-RECIPIENT-PARSE-API：ERP 与员工小程序共用 `POST /api/customer-recipient/parse` 和唯一服务端解析器，解析只读且不记录原文。
  - DEV-579-MINIAPP-CUSTOMER-PASTE：共享客户编辑器覆盖客户维护与录单内客户维护，处理失败、重复请求和迟到响应；ERP 兼容小程序 phone-only 客户并防止再次保存清空电话。
  - DEV-579-DOCS-ACCEPTANCE：同步员工小程序、订单销售手册、需求验收、PR/DEV/REV 和合并证据。
- Verifier:
  - Unit: server parser/API tests PASS; miniapp 157/157 PASS; Vue 876/876 PASS.
  - API: ERP actor and employee mini token share one parse API; permission/input/privacy cases PASS.
  - Frontend/build: Vue build, miniapp typecheck, development mp-weixin build and 13-page manifest PASS.
  - Manual: miniapp, order sales, requirements and acceptance synchronized.
  - Review/acceptance: customer-name、手改竞争、phone-only 跨端兼容和迟到失败审查项已完成 RED→GREEN；无已知 P1/P2，Van development business acceptance pending.
- Deployment: `origin/develop@49489cbd3a7c205dbb033d4690d1d9672faf149c` deployed to development；release merge `a06aa95ebe38d7b91806cd234032c0cc3bb62a7e` merged to `main` and deployed to production；production mp-weixin artifact synced to `/Users/yiiiple-work/KFerp-miniapp-mp-weixin` with prior package `/Users/yiiiple-work/KFerp-miniapp-mp-weixin.backup-20260805233618-a06aa95ebe38`；deliverable `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-production-a06aa95e.zip` passed manifest and ZIP integrity checks；WeChat upload/review/release not authorized or performed.
- Last update: 2026-08-05 Asia/Shanghai
- Notes: 地址解析只读且不记录原文；最终客户保存继续沿用现有客户变更操作日志。
- Evidence: `orderapp-remote/docs/acceptance/2026-08-04-miniapp-customer-address-portal-external-user.md`；feature `0bb882f3`，develop merge `6e3b4daf`，development deploy `49489cbd`。

### PR-578-GREEN-BEAN-BOM-PICKER-MISSING-BOM-DIAGNOSTIC
- Branch: codex/fix-green-bom-picker-diagnostic-20260804
- Owner/session: Codex / 2026-08-04
- Status: merged to develop/main / development and production deployed / awaiting Van business acceptance
- Scope: 当价格计算模板所选商品没有可用于试算的已发布生产 BOM 时，阻断 0 元结果并明确引导新增或发布 BOM；生产 BOM 新建抽屉的产出商品允许选择启用的生豆父商品和具体 SKU，成品组件候选范围保持不变。
- DEV:
  - DEV-578-MISSING-PUBLISHED-BOM-DIAGNOSTIC：单次试算返回 4xx、批量试算返回行级错误，明确提示未配置可用于试算的已发布生产 BOM及 `生产管理 → 生产 BOM` 入口；正数临时基础成本和正数工序成本继续允许。
  - DEV-578-GREEN-BEAN-OUTPUT-CANDIDATE：`/api/bom/products` 返回启用生豆商品；Vue 新建生产 BOM 的产出商品候选使用独立启用状态过滤，商品组件继续使用原有非生豆范围。
  - DEV-578-DOCS-ACCEPTANCE-DEPLOY：同步成本、生产、生豆手册、需求、验收与 PR/DEV，完成完整回归、浏览器验收、develop 合并及 development 部署。
- Verifier:
  - RED: 无已发布 BOM 的试算返回 HTTP 200、0 元和笼统警告；BOM 服务/API/产出下拉共同过滤启用生豆。
  - Focused GREEN: costing service/API 单次与批量、BOM service/API、Vue BOM helper/source tests 通过。
  - Full GREEN: `go test ./... -count=1`、Vue 871 项完整测试、Vue BOM 18 项定向测试、Vite build、`scripts/verify_kferp.sh changed` 与 `git diff --check` 通过。
  - Independent review: 旧 BOM 状态/陈旧版本绕过、跨商品版本成本、并发发布工序快照与旧需求文档冲突均已修复；最终复核无阻断项。
  - Development data: 启用的“萨琪姆 生豆”父商品和 Kg 规格均存在且没有 production BOM；只读核验，未修改业务数据。
- Deployment: deployed to development through `origin/develop@49489cbd3a7c205dbb033d4690d1d9672faf149c`; release merge `a06aa95ebe38d7b91806cd234032c0cc3bb62a7e` merged to `main` and deployed to production. Production release performed no BOM create/publish/bind or price-table writes; external login HTTP 200, PostgreSQL healthy and critical log marker count 0.
- Last update: 2026-08-05 Asia/Shanghai

### PR-577-GREEN-BEAN-PRICING-EMPTY-PUBLISHED-BOM
- Branch: codex/fix-green-price-sack-zero-20260803
- Owner/session: Codex / 2026-08-04
- Status: merged to develop/main / development and production deployed / awaiting Van acceptance
- Scope: 修复价格计算模板试算把系统遗留的空已发布生产 BOM 静默计算为 0；阻止旧 BOM 绑定修复再次发布无组件版本，并在存在非空草稿时明确提示先正式发布对应版本。绝不自动读取或发布草稿，不回退到不可追溯旧汇总成本。
- DEV:
  - DEV-577-EMPTY-PUBLISHED-BOM-DIAGNOSTIC：价格试算读取已发布 BOM 的组件数；选中版本无组件时阻断单次和批量试算，若同 BOM 存在非空草稿则显示已发布版本、草稿版本和正式发布指引。
  - DEV-577-LEGACY-BINDING-GUARD：PR-403 旧 BOM 绑定修复只在存在真实可迁移组件或已有非空已发布生产版本时创建发布版本及绑定，不再仅凭空 product_bom / bom_versions 壳数据生成空 V001。
  - DEV-577-COST-SOURCE-SAFETY：继续只使用 active production BOM 的 published 版本和可追溯组件成本；不读取 V002 等未发布草稿，不恢复 ProductInput/历史售价汇总兜底，价格表仍拒绝 0 价。
  - DEV-577-DOCS-ACCEPTANCE-DEPLOY：同步需求、验收、成本与生产手册、PR/DEV 种子和独立证据；合入最新 develop 后部署 development 并完成只读/API 冒烟。
- Verifier:
  - RED: published V001 component_count=0 时当前单次/批量试算返回 0；PR-403 repair 仅凭空 legacy BOM 壳仍可生成 published V001 和 binding。
  - Focused GREEN: costing application/repository/API、BOM backfill/repair、support 合同全部通过；覆盖归一化计件成本、负数覆盖校验和单次/批量错误。
  - PostgreSQL GREEN: development 临时 schema 中真实执行 pricing option 查询/Scan 与 PR-403 repair；version、items、binding 同一次调用完成，重复和两个并发调用仍只有一份组件/绑定，空来源不迁移，测试 schema 全部删除。
  - Full GREEN: `go test ./... -count=1`、Vue/Vite build、`scripts/verify_kferp.sh changed/backend`、`git diff --check` 通过。
  - Independent review: 首轮发现的 CTE 快照、并发幂等、计件归一化、参数错误优先级、特殊属性空复制和固定历史版本回落问题均已修复；第二轮复核无阻断项。
- Deployment: feature commits `07f374c8` / `28d4ff45` were pushed and merged to `develop` as `a16d5d6ad85a997e067b47d525eeeb3f7ebecd0c`; development deployed from that commit with source backup `/opt/stacks/erp/orderapp.backup.deploy-20260804005441-a16d5d6ad85a` and rollback image `kferp-orderapp-rollback:development-20260804005441-a16d5d6ad85a`. Release merge `a06aa95ebe38d7b91806cd234032c0cc3bb62a7e` merged to `main` and deployed to production with database backup `/opt/stacks/erp-production/backups/pre-deploy-20260805232757-a06aa95ebe38.dump`, source backup `/opt/stacks/erp-production/orderapp.backup.deploy-20260805233037-a06aa95ebe38` and rollback image `kferp-orderapp-rollback:production-20260805233037-a06aa95ebe38`. Deployment performed no BOM publish/bind or price-table writes.
- Last update: 2026-08-05 Asia/Shanghai

### PR-576-SERIAL-SEQUENCE-DRIFT-REPAIR
- Branch: codex/fix-serial-sequence-drift-20260803
- Owner/session: Codex / 2026-08-03
- Status: merged to develop/main / development and production deployed / awaiting Van manual acceptance
- Scope: 修复主数据迁移显式写入 `id` 后未同步自增序列，导致生产环境新建价格计算模板触发 `product_pricing_rules_pkey` / `SQLSTATE 23505`；在所有模块建表完成后统一校准当前 schema 内由 `id` 字段拥有的 serial/identity 序列，并且只前移、不回退。
- DEV:
  - DEV-576-ROOT-CAUSE：生产只读检查确认 `product_pricing_rules` 最大 ID 为 14、序列仍为 7；同批迁移后另有客户、物料、价格、BOM、工艺路线和分类模板等表存在同类漂移。
  - DEV-576-GENERIC-SEQUENCE-GUARD：从 PostgreSQL 依赖关系发现所有 `id` 自增序列；逐表短暂加锁，在一致状态下比较 `MAX(id)` 与 `last_value`，只把落后的序列校准为 `MAX(id)+1`，空表和已领先序列保持不变。
  - DEV-576-STARTUP-ORDER：通用校准作为应用 schema 初始化的最后一步执行，覆盖所有模块和未来新增的 serial/identity `id` 表。
- Verifier:
  - RED: `serialSequenceRepairValue` 未实现，schema 启动流程未接入最终校准步骤。
  - Focused GREEN: `go test ./internal/infrastructure/postgres ./internal/appmain -count=1`。
  - Full GREEN: `go test ./...`。
- Deployment: development merge `ee77f730f9e39f7c9a869bbf7404defcc90d8329` deployed with source backup `/opt/stacks/erp/orderapp.backup.deploy-20260803223935-ee77f730f9e3` and rollback image `kferp-orderapp-rollback:development-20260803223935-ee77f730f9e3`; production merge `7cdd71e82d8b653c8ab541b741e05df90fabfcde` deployed with source backup `/opt/stacks/erp-production/orderapp.backup.deploy-20260803224716-7cdd71e82d8b` and rollback image `kferp-orderapp-rollback:production-20260803224716-7cdd71e82d8b`. Both release-script external login checks returned HTTP 200. The release script did not create a database dump; no separate business/API acceptance was run because Van delegated manual verification.
- Last update: 2026-08-03 Asia/Shanghai

### PR-575-MINIAPP-SHARE-IMAGE-ENTRANCE-SETTING
- Branch: codex/miniapp-share-image-no-entrance-20260803
- Owner/session: Codex / 2026-08-03
- Status: product review / merged to develop/main and deployed to development/production / Van acceptance todo
- Scope: 将员工小程序销售单、发货单图片消息是否携带小程序入口改为全局系统开关；只有员工管理员可在个人中心查看和修改，所有合法员工分享图片时读取当前全局值；权限和审计由后端强制执行。
- DEV:
  - DEV-575-SHARE-ENTRANCE-SETTING-API-AUDIT：复用 `app_config` 保存全局开关，员工可读、管理员且具备设置权限才可写；配置更新与旧值/新值操作日志同事务提交。
  - DEV-575-ADMIN-PROFILE-SETTING：员工管理员个人中心显示“分享图片时携带小程序入口”开关，读取失败不误保存，保存失败恢复服务端旧值；普通销售和客户账号不显示。
  - DEV-575-IMAGE-SHARE-RUNTIME：每次 PNG 分享前读取当前全局值并传入微信 `needShowEntrance`；读取失败时安全回落为不携带入口，PDF 和图片内容不变。
  - DEV-575-DOCS-ACCEPTANCE：同步需求、验收、员工小程序手册、设置审计手册、PR/DEV 种子和独立验收证据。
- Verifier:
  - RED: 图片分享只支持单一硬编码值；个人中心没有管理员开关；小程序设置 API 不存在；`app_config` 与审计不是同一事务。
  - Unit/API: customerportal 权限矩阵、默认值/双态保存、原子审计、可读操作日志和 Miniapp API/页面/分享定向测试 GREEN。
  - Frontend/build: miniapp 21 files / 152 tests、类型检查、development mp-weixin 构建、编译产物静态验收及 ERP Vue/Vite 构建 GREEN。
  - Manual: `orderapp-remote/docs/OP_MANUAL_MINIAPP_EMPLOYEE_ERP.md`; `orderapp-remote/docs/OP_MANUAL_SETTINGS_AUDIT.md`。
  - Review/acceptance: 后端与小程序前端独立复核无开放 P0-P2；`orderapp-remote/docs/acceptance/2026-08-03-miniapp-share-image-entrance-setting.md`。
- Deployment: latest `origin/develop` `ee77f730`（包含 PR-575 集成 `53de06fb`）已部署 development；release merge `a06aa95ebe38d7b91806cd234032c0cc3bb62a7e` merged to `main` and deployed to production. Production source backup `/opt/stacks/erp-production/orderapp.backup.deploy-20260805233037-a06aa95ebe38`, rollback image `kferp-orderapp-rollback:production-20260805233037-a06aa95ebe38`; 52-file production package synced to `/Users/yiiiple-work/KFerp-miniapp-mp-weixin`, previous package retained at `/Users/yiiiple-work/KFerp-miniapp-mp-weixin.backup-20260805233618-a06aa95ebe38`. WeChat DevTools upload/review/release not performed.
- Last update: 2026-08-05 Asia/Shanghai
- Notes: 配置不存在时保持升级前行为（携带入口）；管理员关闭后所有员工后续直接图片分享不携带入口。历史已发送图片消息不可追溯修改；低版本微信回退图片预览时，入口由微信客户端控制。发布后生产服务器磁盘使用率约 63%，剩余约 22GB。

### PR-572-MINIAPP-ORDER-DETAIL-DOCUMENT-SHARE
- Branch: codex/pr572-share-panel-top-20260802 (follow-up)
- Owner/session: Codex / 2026-08-02
- Status: merged to develop/main / development and production deployed / awaiting user formal-miniapp acceptance
- Scope: 小程序订单中心从概要列表进入完整订单详情，展示网页版订单详情已有的订单、客户、收货、商品、金额、物流、状态及来源信息；可导出销售单和发货单的 PDF/图片，并使用微信原生文件能力转发给客户；录单页“新增商品”按钮固定在商品明细列表末尾。
- DEV:
  - DEV-572-EMPLOYEE-ORDER-DETAIL：新增员工订单完整详情接口和小程序独立详情页，管理员/销售范围由服务端校验。
  - DEV-572-EMPLOYEE-ORDER-DOCUMENT-OUTPUT：销售单 PDF/PNG 沿用既有逻辑，出库单新正式版本按同一快照原子生成 PDF/PNG。
  - DEV-572-MINIAPP-WECHAT-FILE-SHARE：小程序下载鉴权真实文件后使用微信文件/图片分享，低版本回退打开文档或图片预览。
  - DEV-572-DOCUMENT-SHARE-PANEL-TOP：把“导出并微信分享”完整区块移动到详情加载成功后的顶部，保持四类单据逻辑不变。
  - DEV-572-ORDER-ENTRY-ADD-ITEM-POSITION：把录单页“新增商品”入口移动到商品明细最后一行下方并保持多行交互。
  - DEV-572-DOCS-ACCEPTANCE-DELIVERY：同步 PR/DEV、操作手册、前端手册入口与验收证据，完成开发环境集成发布。
- Verifier:
  - Unit/API: `go test ./... -count=1`、customerportal/sales/support/应用/PDF/Postgres 定向套件 GREEN。
  - Frontend/build: miniapp Vitest 21 files / 132 tests、`vue-tsc --noEmit`、development mp-weixin build GREEN；新详情页四类产物齐全；“导出并微信分享”在编译 WXML 中只出现一次并排在订单概要之前；订单卡片使用原生 `navigator` 进入完整订单详情。
  - Output: 代表性出库单 PNG 为 2480×9440，长地址、36 行商品、长备注、页尾与留白视觉检查通过。
  - Database integration: development 数据库唯一临时测试 schema 中 5 项文件回滚、成对 PDF/PNG、历史兼容和字段幂等用例全部通过；测试 schema 自动删除，真实订单数据未写入。
  - Manual: miniapp employee ERP、order-sales、总索引和联调手册已同步。
  - Review/acceptance: 两轮独立复核发现的鉴权状态透传、缺文件自愈、快递费文本、寄件人展示、图片下载路由与 Echo 路由冲突均已关闭；无开放 P0-P2。
- Development deployment: feature `a543c2dd3412f2d49f9dde86b8dacce8c2ff40bb` passed development remote preflight without environment mutation. `origin/develop` merge `6e257b17cb96948c592a02a602f7e41494cb3f64` deployed to development; source backup `/opt/stacks/erp/orderapp.backup.deploy-20260801221451-6e257b17cb96`, rollback image `kferp-orderapp-rollback:development-20260801221451-6e257b17cb96`, external login smoke HTTP 200. Development miniapp fixed directory `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev` verified 52 manifest files with backup `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev.backup-20260801222026-6e257b17cb96`. Follow-up click fix feature `0c619ee76472b8d53ef5524c89801e8c6d589209` passed development remote preflight without mutation; merge `6b36639578d05c884bccbb7e9c24330c3b8d9a0a` deployed to development with source backup `/opt/stacks/erp/orderapp.backup.deploy-20260802001425-6b36639578d0`, rollback image `kferp-orderapp-rollback:development-20260802001425-6b36639578d0`, fixed miniapp backup `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev.backup-20260802002008-6b36639578d0`, manifest 52 files, external login smoke HTTP 200, unauthenticated order API HTTP 401, healthy development database and application container.
- Production deployment: release branch `118482a59670376d4a0bfd7e8ef6a623a2aebf47` passed production remote preflight without mutation, then merged to and deployed from `origin/main`. Database backup `/opt/stacks/erp-production/backups/pre-deploy-20260802003801-118482a59670.dump` passed checksum and `pg_restore` list validation. Source backup `/opt/stacks/erp-production/orderapp.backup.deploy-20260802003901-118482a59670`, rollback image `kferp-orderapp-rollback:production-20260802003901-118482a59670`, fixed miniapp backup `/Users/yiiiple-work/KFerp-miniapp-mp-weixin.backup-20260802004432-118482a59670`. External login HTTP 200; authenticated Vue shell/materials HTTP 200; unauthenticated miniapp order detail/document APIs HTTP 401; `delivery_note_documents.image_asset_id` and its foreign key verified; application restart count 0 and PostgreSQL healthy. Follow-up share-panel placement shipped with PR-573 release commit `86f7854458c8ab23ca406fac4a7c8a136b37894d`; production application restart count remained 0, PostgreSQL stayed healthy, and the production fixed miniapp package passed its 52-file manifest check. Production miniapp artifacts were synced locally but not uploaded or published to WeChat.
- Last update: 2026-08-03 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh --claim` still fails on its multiline awk string; PR-572 was manually reserved after `scripts/reserve_req_id.sh` returned PR-572.

### PR-571-MINIAPP-DEVTOOLS-PREVIEW-SYNC
- Branch: codex/miniapp-devtools-preview-sync-20260801
- Owner/session: Codex / 2026-08-01
- Status: merged to develop/main / development and production deployed / awaiting user DevTools re-import and automatic-preview acceptance
- Scope: 修复固定小程序目录更新后微信开发者工具自动预览仍使用旧上传清单并报 `800059 ... employee-customers.js, file not found`；补齐逐页产物完整性门禁和项目刷新指引。
- DEV:
  - DEV-571-ARTIFACT-CLOSURE：服务器构建后解析 `app.json`、逐页校验并生成 `PAGE_FILE_MANIFEST`；固定包下载后按清单复验全部页面文件。
  - DEV-571-DEVTOOLS-REFRESH：保留完整目录替换和上一包回滚点，发布完成明确提示关闭并重新导入已打开的 DevTools 项目。
  - DEV-571-DOCS-DELIVERY：同步发布/测试说明、PR/DEV 种子和验收证据；双环境合并部署由本需求整体交付步骤记录。
- Verifier:
  - RED/GREEN: `go test ./internal/interfaces/http/support -run TestDev571MiniappArtifactValidationAndDevToolsRefreshContract -count=1`。
  - Artifact: 开发/生产固定包逐页闭包校验；缺失客户维护页 `.js` 的夹具必须失败。
  - Quality: full `go test ./... -count=1`, `scripts/verify_kferp.sh changed`, Shell/Node syntax and fault-injected swap recovery GREEN; backend/frontend/docs final reviews have no open P0-P2.
  - Release: feature `f14468c8` development/production 远程预检通过；develop `668a2a80` 与 main `4a08b58b` 已分别部署，两个固定包均按 `PAGE_FILE_MANIFEST` 复验 48 个文件。
- Deployment: development `668a2a80` and production `4a08b58b` deployed; both external login smokes returned HTTP 200; previous server sources, rollback images and fixed miniapp packages retained. No database or business-data change.
- Last update: 2026-08-01 19:49 Asia/Shanghai
- Notes: 根因是 production 项目在固定目录替换前已打开，DevTools 最后成功上传清单仍为旧版本。正式固定目录已更新为完整新包；命令行服务端口关闭，未改安全设置，也未上传/审核/发布微信版本。Van 验收前需手动关闭项目并重新导入 `/Users/yiiiple-work/KFerp-miniapp-mp-weixin`。

### PR-570-ORDER-ENTRY-PRICE-SPECS-ORDER-DETAIL
- Branch: codex/order-entry-price-specs-20260801
- Owner/session: Codex / 2026-08-01
- Status: merged to develop/main / development and production deployed / awaiting user business acceptance
- Scope: ERP 录单的新建、复制和主动切换价格表只提供当前已选已发布价格表中有价的具体规格；历史订单保持冻结规格只读兼容；修复订单详情查询误读不存在的 `order_items.price_override` 字段。
- DEV:
  - DEV-570-PRICE-TABLE-SPEC-SCOPE：规格候选、默认规格和商品候选规格计数统一按当前发布价格表过滤；默认规格无价时选择该价格表第一项，当前规格切换后无价则清空并要求重选。
  - DEV-570-ORDER-DETAIL-SCHEMA-COMPAT：订单详情 SQL 读取数据库权威 `price_overridden`，应用和 JSON 继续使用 `PriceOverride` / `price_override`，不新增字段、不迁移数据。
  - DEV-570-HISTORY-DOCS-DELIVERY：历史编辑保留冻结规格，复制订单使用当前价格表规则；同步需求、验收、销售手册，合入 develop/main 并部署 development/production。
- Verifier:
  - RED: Vue 规格测试复现 publication 91 错误暴露 701/702/703 且默认无价 702；Go 查询测试复现缺少权威 SQL helper / 旧字段错误。
  - Focused GREEN: Vue `order-entry.test.js` 125/125；Go 查询、销售 HTTP 和 PR-570 支持合同相关包 PASS；两轮独立审查清零 P0-P2。
  - Full gates: Vue 854 tests、miniapp 113 tests、miniapp typecheck/development+production builds、Go full suite、隔离 Docker build 与 development/production 远程预检全部通过。
  - Runtime: development 既有订单的列表、详情和编辑表单认证只读链路返回 200 且明细保留 `price_override`；production 当前订单与明细均为 0，改以真实生产表列合同/只读 SQL 编译、空白录单 API、需求合同和容器日志验收，全部通过且零写入。
- Deployment: development deployed commit `34513324c909748a611c1c0915812486f38c0d85`; production deployed commit `5adb44b858f36b8d8b73435643fde8d4d636290e`; no schema migration and no test-order writes
- Last update: 2026-08-01 Asia/Shanghai

### PR-569-MINIAPP-CUSTOMER-DRAFTS-MULTI-ITEM
- Branch: codex/miniapp-customer-maintenance-drafts-20260801
- Owner/session: Codex / 2026-08-01
- Status: merged to develop/main / development and production deployed / awaiting user business acceptance
- Scope: 小程序员工端新增客户档案维护，销售只能维护本人负责客户、管理员可维护全部客户；录单选择客户后可快捷维护；录单支持服务器草稿和一单多商品明细。
- DEV:
  - DEV-569-CUSTOMER-PERMISSION：新增小程序客户新增/编辑 API，后端强制校验负责人范围，管理员可编辑和分配全部客户。
  - DEV-569-ORDER-CUSTOMER-QUICK-EDIT：录单页选择客户后可直接打开客户编辑，保存后刷新客户及收货默认信息。
  - DEV-569-ORDER-DRAFT：订单草稿按当前员工隔离保存、恢复和删除，完整保留客户、收货、备注及所有商品行。
  - DEV-569-MULTI-ITEM：录单页支持连续添加、编辑和删除多个商品规格明细，并一次提交同一订单。
  - DEV-569-AUDIT-DOCS-DELIVERY：客户及草稿业务写入操作日志，同步需求、验收与小程序员工手册，合并 develop/main 并部署 development/production。
- Verifier:
  - Unit: full `go test ./... -count=1` GREEN; customer permission, employee draft repository/service, multi-item alias identity and draft serialization regressions included.
  - API: mini employee customer permission matrix, safe validation/internal-error boundary, customer option referential guard, customer/draft audit and multi-item order payload tests GREEN.
  - Frontend/build: miniapp 19 files / 113 tests, `vue-tsc --noEmit` and environment-gated development/production `uni build -p mp-weixin` GREEN; Vue shell 853 tests and production build GREEN.
  - Manual: orderapp-remote/docs/OP_MANUAL_MINIAPP_EMPLOYEE_ERP.md; OP_MANUAL_ORDER_SALES.md; OP_MANUAL_CUSTOMER_FULFILLMENT.md.
  - Review/acceptance: independent backend/frontend/docs reviews have no open P0-P2; orderapp-remote/docs/acceptance/2026-08-01-miniapp-customer-drafts-multi-item.md.
- Deployment: feature `05828bc3b448dd97fdd8006c20f704b43b040936` passed development/production remote preflight without mutating either environment. `origin/develop` application commit `fb792ead8db7fb6d985ea9d0dc3655a240e3836f` was deployed to development; source backup `/opt/stacks/erp/orderapp.backup.deploy-20260801172738-fb792ead8db7`, rollback image `kferp-orderapp-rollback:development-20260801172738-fb792ead8db7`, external smoke `https://dev.qacoohee.com/app/login` HTTP 200, development miniapp synced to `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev` with backup `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev.backup-20260801173306-fb792ead8db7`. `origin/main` application commit `77477e3e8a9fc3d2116b1cf33e328c523538e61a` was deployed to production; source backup `/opt/stacks/erp-production/orderapp.backup.deploy-20260801173547-77477e3e8a9f`, rollback image `kferp-orderapp-rollback:production-20260801173547-77477e3e8a9f`, external smoke `https://erp.qacoohee.com/app/login` HTTP 200, formal miniapp synced to `/Users/yiiiple-work/KFerp-miniapp-mp-weixin` with backup `/Users/yiiiple-work/KFerp-miniapp-mp-weixin.backup-20260801174114-77477e3e8a9f`. Only the target application container was restarted in each deployment; databases, gateway, and the other environment were untouched. User will perform business acceptance; formal miniapp upload/review/publish remains a manual WeChat DevTools step.
- Last update: 2026-08-01 Asia/Shanghai
- Notes: 开始实施时 `scripts/reserve_req_id.sh` 返回 PR-568，但共享 `develop` 随后先合入另一项 PR-568；合并前重新检查后按当前下一编号顺延为 PR-569，避免需求与验收证据冲突。`--claim` 的既有 awk 多行错误仍未在本需求内处理。
### PR-568-MINIAPP-ENVIRONMENT-SEPARATION
- Branch: codex/miniapp-env-routing-20260801
- Owner/session: Codex / 2026-08-01
- Status: merged to develop / development deployed / production untouched
- Scope: 同一微信 AppID 下隔离 development/production API、令牌、缓存和固定构建目录；开发包显示环境标识并禁止误发正式版，缺失环境配置时不回退生产。
- DEV:
  - DEV-568-CLIENT-ENVIRONMENT-GUARD：构建环境与 API 地址显式绑定，开发包正式发布时阻断请求，开发页面显示环境标识，合法域名校验默认启用。
  - DEV-568-STORAGE-BOUNDARY：登录令牌与豆单缓存按 development/production 分区，旧无环境令牌不迁移。
  - DEV-568-FIXED-ARTIFACTS：开发和生产产物分别同步到固定目录，按提交、环境和 API 地址校验 `RELEASE_INFO` 后原子替换。
  - DEV-568-DOCS-ACCEPTANCE：同步小程序测试/员工手册、部署说明、PR/DEV/UT/API/REV 和验收证据。
- Verifier:
  - RED/GREEN miniapp: 环境配置、正式版阻断、存储命名空间、动态下载域名、全页面开发标识。
  - Release contract: shell/Go 合同覆盖双构建变量、单域名产物、双固定目录、`RELEASE_INFO` 和 `urlCheck`。
  - Remote: feature branch 分别执行 development/production 隔离预检；合入 develop 后部署 development 并核对开发固定目录和只读 API。
  - Manual: `orderapp-remote/docs/OP_MANUAL_MINIAPP_EMPLOYEE_ERP.md`; `orderapp-remote/docs/customer-portal-miniapp-test.md`; `DEPLOYMENT.md`。
  - Review/acceptance: `orderapp-remote/docs/acceptance/2026-08-01-miniapp-environment-separation.md`。
- Deployment: development application and development mp-weixin artifact deployed from `a939a85249f6fced320d756663243bfdf44e2180`; production preflight only and explicitly not deployed
- Last update: 2026-08-01 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh --claim miniapp-env-routing` 因现有 awk 多行字符串错误失败，已按下一可用编号 PR-568 手工登记。服务器只读检查确认两套 AppID/AppSecret 均已配置且 AppID 相同；未读取或输出 Secret。功能提交 `1a3d4c4f` 分别通过 development/production 远程隔离预检；两次均未提升源码、重启容器或同步固定目录。最终开发部署的 Vue 852 项、小程序 97 项、类型检查、完整 Go 测试、Docker 构建和严格 TLS smoke 均通过；开发需求 API 返回 PR-568，固定开发包 `RELEASE_INFO`、单域名、`urlCheck=true` 和 11 页开发标识验收通过。生产容器、源码及正式固定包保持原版本 `3250dd2c`。

### PR-567-DEVELOPMENT-PUBLIC-DOMAIN
- Branch: codex/dev-domain-20260801
- Owner/session: Codex / 2026-08-01
- Status: merged to develop / development deployed
- Scope: 开发环境公网入口统一改为 `dev.qacoohee.com`，构建期 API、发布探针和 Caddy 路由使用新域名；生产环境继续使用 `erp.qacoohee.com`，不重启生产应用或数据库。
- DEV:
  - DEV-567-DEVELOPMENT-URL：开发构建和发布地址固定为 `https://dev.qacoohee.com/app`，生产地址保持不变。
  - DEV-567-PUBLIC-INGRESS：唯一公网 Caddy 使用公开证书，把 `dev.qacoohee.com` 转发到 `erp_orderapp:8080`，把 `erp.qacoohee.com` 继续转发到 `erp_prod_orderapp:8080`。
  - DEV-567-DEPLOYMENT-GUARD：发布脚本校验、备份并热加载入口配置，严格校验证书和双环境 HTTP 路由。
- Verifier:
  - Unit: Go 支持合同验证双域名、目标容器、公开 TLS、严格 curl 和旧域名清理。
  - API: 开发与生产登录入口通过各自 SNI/Host 返回有效 HTTP，且指向各自容器。
  - Frontend/build: 服务器串行完成 Vue、小程序、Go 和 Docker 预检及 development 发布。
  - Manual: `DEPLOYMENT.md` 与开发域名验收证据。
  - Review/acceptance: `orderapp-remote/docs/acceptance/2026-08-01-development-public-domain.md`。
- Deployment: feature `225884eb0eddc6c40a3d040063629b9fd472527c` merged as `cb46d61dcb2f3bf0229a23586351e147bc7b54a4` and deployed development. Caddy backup `/opt/stacks/erp-production/Caddyfile.backup.domain-20260801121058`; development source backup `/opt/stacks/erp/orderapp.backup.deploy-20260801120816-cb46d61dcb2f`; rollback image `kferp-orderapp-rollback:development-20260801120816-cb46d61dcb2f`.
- Last update: 2026-08-01 Asia/Shanghai
- Notes: DNS 由服务器解析为 `1.12.242.58`。严格 TLS、双域名 HTTP、容器路由、开发小程序 API 地址和 Chrome 登录页均通过；production 分支未由本需求部署。发布排队期间另一独立 production 发布先完成，故以其完成后的新基线验证本需求未重启生产应用、数据库和网关。

### PR-566-MINIAPP-ORDER-ENTRY-CLOSURE
- Branch: codex/pr566-mini-order-closure
- Owner/session: Codex / 2026-07-31
- Status: implementing
- Scope: 修复员工小程序录单的商品族/规格契约、客户与商品搜索、收货快照、错误状态和鉴权控制流；ERP 网页复用同一商品族逻辑；把重型测试、构建和双环境发布永久迁移到开发服务器串行执行，并将正式小程序产物同步到固定目录后上传发布。
- DEV:
  - DEV-566-SHARED-PRODUCT-FAMILIES：销售应用层统一构建网页与小程序商品族，保留旧 `products` 兼容字段并补齐搜索、分类、SKU、价格和单位元数据。
  - DEV-566-MINIAPP-SEARCH-RECEIVER：小程序提供上海当天日期、固定字段标签、客户/商品模糊搜索与商品分类过滤、规格联动和客户收货快照整体覆盖。
  - DEV-566-MINIAPP-AUTH-COMPAT：员工鉴权验证与 HTTP 响应分离，未授权请求立即停止且不泄露订单主数据；加载失败、重试和登录失效有明确状态。
  - DEV-566-REMOTE-BUILD-RELEASE：Mac 不运行重型构建；开发服务器持锁、限资源、串行完成测试/双环境构建和 Docker 发布，并同步固定 `mp-weixin` 目录、记录版本与回滚点。
- Verifier:
  - Unit: 客户中文/拼音搜索、商品搜索与分类、商品族去重/客户隔离/默认规格、日期与收货信息覆盖。
  - API: 新旧商品字段兼容、“乌拉嘎”单一商品族与完整规格、无令牌纯 401 且服务未调用、销售/管理员权限矩阵。
  - Frontend/build: 开发服务器串行执行小程序测试/类型检查/development+production 构建、Vue 测试/构建、Go `-p 1` 和 Docker 构建。
  - Manual: `orderapp-remote/docs/OP_MANUAL_MINIAPP_EMPLOYEE_ERP.md`; `orderapp-remote/docs/customer-portal-miniapp-test.md`; 小程序导入/发布说明。
  - Review/acceptance: `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-07-31-miniapp-order-entry-closure.md`。
- Deployment: pending development and production; production miniapp artifact target `/Users/yiiiple-work/KFerp-miniapp-mp-weixin`
- Last update: 2026-07-31 Asia/Shanghai
- Notes: 不做数据库迁移，不修改订单、库存、价格表或客户主数据。微信扫码、审核或平台人工确认是唯一允许等待用户的发布门槛。

### PR-563-WORKSTATION-PIECE-COST
- Branch: codex/workstation-piece-cost
- Owner/session: Codex / 2026-07-30
- Status: merged to develop / development deployed; production release branch `codex/release-main-20260730` is validating
- Scope: 工位产能新增 `按工时 / 按计件` 成本方式。按工时沿用工位小时成本、标准分钟和批次数；按计件以具体 SKU 销售规格件为唯一费率口径，并按计划销售规格件数或实际产出件数计费。标准成本、生产计划、工单、工序卡和成本追溯按工序分别冻结并展示烘焙、色选、包装成本。
- DEV:
  - DEV-563-CAPACITY-COST-METHOD：工位产能新增 `cost_method=time|piece` 和按销售规格件计价的 `piece_rate`；历史和缺省数据按 `time` 读取，新计件产能单位固定为 `件`，保存/修改/停用继续写操作日志。
  - DEV-563-STANDARD-COST-SNAPSHOT：工艺路线标准成本产能档和 BOM 发布快照冻结成本方式、计件费率、费率单位及折算关系；按计件标准成本通过商品/SKU 权威单位换算折算到 BOM 库存单位，不从 `227g` 等显示名称解析数量。
  - DEV-563-PLAN-ACTUAL-PIECE-COST：计划计件成本按 `计划数量 × 计件费率`，实际计件成本按 `实际产出数量 × 冻结计件费率`；按工时路径保持现有批次数/分钟公式，工单和工序卡逐工序冻结并汇总。
  - DEV-563-UI-AUDIT：工位产能表单按成本方式显示对应字段和公式；生产计划、工单、工序卡、执行枢纽与成本追溯分列展示烘焙/色选/包装成本，主数据写操作和执行状态操作可审计。
  - DEV-563-DOCS-ACCEPTANCE：同步需求、验收、生产/成本手册和验收证据；以初晓拼配227g具体 SKU 的100个销售规格件验证包装 `100件 × 0.5元/销售规格件 = 50元`，并验证烘焙、色选、包装三项成本独立且合计正确。
- Verifier:
  - RED/GREEN backend: manufacturing schema/service/repository/API, BOM operation cost snapshot, production plan/work order/job card freeze, actual cost aggregation and support contracts.
  - RED/GREEN frontend: workstation capacity cost-method form, production split/cost detail, workstation completion and cost breakdown tests.
  - Database/API: temporary PostgreSQL verifies historical default `time`, count-unit validation, snapshots, operation logs and the 100-bag planned/actual cost scenario.
  - Build/review: affected Go packages, Vue Node tests, Vite production build, `scripts/verify_kferp.sh changed`, `git diff --check`.
  - Manual/acceptance: `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-07-30-workstation-piece-cost.md`.
- Deployment: merge `a3706ce2f3680ecbaa92787803ba72e2370a9afd` 已推送 `origin/develop` 并部署 development；候选镜像 `sha256:61c263bb8808cec3484d6208d1be489539d1126d6550f2ef416f002c4572cdb0`；数据库备份 `/opt/stacks/erp/backups/pre-pr563-20260730184251.dump`；源码备份 `/opt/stacks/erp/orderapp.backup.deploy-20260730184251`；回滚镜像 `erp-orderapp:rollback-pr563-20260730184251`。完整 Docker `go test ./...`、临时 PostgreSQL、Vue/小程序构建、容器和外部静态/API冒烟通过；应用内浏览器因 `ERR_CERT_AUTHORITY_INVALID` 未完成登录态视觉验收。Van 已于 2026-07-30 授权将累计 `develop` 发布到 production；发布前需完成 release 分支全量门禁、生产备份与回滚点。
- Last update: 2026-07-30 Asia/Shanghai
- Notes: 生产发布审计补齐旧 `POST /api/produce/start` 的销售规格件数、单位换算和计划产出冻结；计件路线缺失有效件数时中文拒绝，不再生成零计件成本工序卡。旧客户工作区源码静态断言已按当前 helper/菜单架构更新，完整 Vue 测试恢复为 `847/847`。

### PR-562-PRODUCTION-EXECUTION-JOB-CARD-CONSOLIDATION
- Branch: codex/pr562-production-execution-entry
- Owner/session: Codex / 2026-07-29
- Status: merged to develop / development deployed; read-only API and static smoke passed, awaiting logged-in browser acceptance
- Scope: 工单级操作统一进入生产执行枢纽；工序卡收敛为只读执行记录；工序开始、暂停、继续、完成及实际数据统一在工位视图执行。
- DEV:
  - DEV-562-WORKORDER-EXECUTION-HUB-COMMAND：工单列表删除直接开工和完工入库；执行枢纽开始生产改为受 readiness 控制的原地命令，成功刷新、失败中文提示并防重复提交。
  - DEV-562-JOB-CARD-READONLY-PROJECTION：工序卡删除状态按钮、编辑框和保存实际，展示冻结工序要求、实际记录、时间与操作人，并提供进入工位和执行枢纽。
  - DEV-562-WORKSTATION-STATE-ACTUALS：工位严格按服务端 available_actions 执行状态闭环；完成本工序一次提交实际分钟、投入产出、余料、损耗与异常信息。
  - DEV-562-DOCS-DELIVERY：更新生产手册、需求、验收、PR/DEV 记录，完成测试、合并、development 部署与只读冒烟。
- Verifier:
  - RED frontend: `node --test src/lib/production-execution-hub.test.js src/lib/production-workstation.test.js src/lib/work-orders.test.js src/lib/manufacturing-execution.test.js`.
  - RED backend/support: `go test ./internal/application/production ./internal/interfaces/http/support -run 'TestPR562|TestDev562' -count=1`.
  - GREEN/API: production application, HTTP production and support packages; temporary PostgreSQL job-card state and audit closure.
  - GREEN frontend/build: focused Node tests, full frontend suite and Vite production build.
- Deployment: merge `ac21a5964f0cf24e098c19105d112b5b0c856e1a` 已推送 `origin/develop` 并部署 development；备份 `/opt/stacks/erp/orderapp.backup.deploy-20260730001320`；容器、需求记录、指定工单执行枢纽/工序卡只读 API、工位动作合同和 `index-DYYLfyWR.js` 通过；production forbidden
- Last update: 2026-07-29 Asia/Shanghai
- Notes: 指定真实工单 `WO-PP-0000000083-0000000051` 只做只读冒烟，确认当前为部分完成、唯一工序卡已完成且不再出现在可执行工位队列；未执行开工、暂停、继续、完成或库存写入。公网浏览器仍被 `ERR_CERT_AUTHORITY_INVALID` 拦截，未绕过证书。

### PR-561-WIP-BULK-MATERIAL-ISSUE
- Branch: codex/pr561-wip-bulk-issue
- Owner/session: Codex / 2026-07-28
- Status: merged to develop / development deployed; read-only API smoke passed, awaiting logged-in browser acceptance
- Scope: 工单生产领料的 WIP 缺口改为建议领用量，不再作为原料仓到 WIP 的硬上限；支持按 60Kg 等实际标准批量领料，保留真实原料仓合格 FIFO/指定批次库存校验和原子过账。
- DEV:
  - DEV-561-WIP-SHORTAGE-AS-SUGGESTION：生产领料保留工单物料归属和库存单位校验，但提交数量不再受当前 WIP 缺口限制。
  - DEV-561-BULK-DRAFT-PRESERVATION：已有批量草稿恢复时保留原数量，只刷新当前建议量；当前缺口为 0 时仍允许填写标准批量。
  - DEV-561-CONSUMPTION-BOUNDARY：生产消耗按工单冻结需求减去统一/历史已耗数量限制，批量领入的多余 WIP 不误记为本工单消耗。
  - DEV-561-DRAFT-IDENTITY-QUANTITY-SAFETY：从列表按具体 Stock Entry ID 恢复草稿；过滤零数量行并拒绝负数量和重量/计数口径错用。
  - DEV-561-ISSUE-UX-MANUAL：移除前端数量 max/保存阻断，增加“超出部分保留为可用 WIP、生产消耗另记”的紧凑说明并更新操作手册。
  - DEV-561-DOCS-DELIVERY：同步需求、验收、支持合同，完成测试、集成和 development 部署。
- Verifier:
  - RED: application/API tests reproduced 8000g draft being reduced to 7751g and zero-shortage rows being removed; frontend contract reproduced HTML max and save-time hard rejection.
  - GREEN: temporary PostgreSQL verifies one `SE-*` can issue three 60000g material rows above 1974g/1974g/3948g suggestions, real raw-stock shortage remains Chinese and atomic, production consumption stays capped to frozen remaining demand, historical consumed quantities and count materials remain valid, and an exact draft ID cannot open another draft.
  - GREEN: full Go suite passes; focused frontend tests pass 14/14; Vite build passes. Full frontend remains at the same 815/823 baseline as clean `origin/develop` with no new failure.
- Deployment: merge `3227a0a1b3d745df4c5400b9c5eda533c86f5bb7` 已推送 `origin/develop` 并部署 development；备份 `/opt/stacks/erp/orderapp.backup.deploy-20260729010445`；容器、认证页面、`index-CJz3ddQX.js` 和指定工单只读预览通过；公网浏览器因 `ERR_CERT_AUTHORITY_INVALID` 未通过；production 未部署
- Last update: 2026-07-29 Asia/Shanghai
- Notes: 指定真实工单只做只读预览和接口冒烟；预览前后库存单据列表一致，不自动提交 60Kg 领料，不改变真实库存。实时诊断确认 BOM 物料 `哥伦比亚`（ID 14）无原料仓批次，不能自动借用另一物料 `哥伦比亚EP`（ID 2）的库存。

### PR-560-PRODUCTION-ISSUE-COMPACT-DIAGNOSTICS
- Branch: codex/pr560-production-issue-compact-diagnostics
- Owner/session: Codex / 2026-07-28
- Status: merged to develop / development deployed; awaiting logged-in browser acceptance
- Scope: 工单生产领料多物料明细压缩为对齐的行式布局；原料仓库存不足和超出当前 WIP 缺口改为中文、逐物料可诊断错误；核对预览、草稿和提交的库存与缺口口径。
- DEV:
  - DEV-560-COMPACT-MATERIAL-ROWS：生产领料多物料行紧凑对齐，桌面单页可连续查看 10 条，移动端保持可用。
  - DEV-560-RAW-STOCK-DIAGNOSTIC：FIFO 原料仓库存不足按物料返回中文的需要、可用、仓库和库存单位。
  - DEV-560-WIP-SHORTAGE-CONSISTENCY：预览、已存草稿和提交统一当前 WIP 剩余缺口口径，过期草稿明确提示并可恢复到当前可领数量。
  - DEV-560-DOCS-DELIVERY：同步生产/库存手册、需求、验收资料，完成测试、集成和开发环境交付。
- Verifier:
  - Unit: `scripts/verify_kferp.sh backend` PASS；Kg/lb权威克数、零缺口草稿过滤和过期草稿收敛PASS。
  - API/PostgreSQL: HTTP草稿刷新PASS；临时PostgreSQL 16的多物料FIFO回滚、质检/总量不足区分、工单冻结批次封顶和并发旧草稿提交校验PASS；指定development工单只读诊断PASS。
  - Frontend/build: PR-560及相邻生产执行10/10 PASS；Vite生产构建PASS。完整前端816/823，7项均为`origin/develop`已有的客户工作区/视图上下文陈旧断言。
  - Manual: orderapp-remote/docs/OP_MANUAL_PRODUCTION.md; orderapp-remote/docs/OP_MANUAL_STOCK.md
  - Review/acceptance: 独立审查P0/P1/P2已清零；development真实API与静态资源只读冒烟通过。公网浏览器被`ERR_CERT_AUTHORITY_INVALID`阻断，本地只读隧道到达系统登录页且控制台无错误，未绕过证书或借用业务账号；10条同屏仍待登录态手工验收。证据：orderapp-remote/docs/acceptance/2026-07-28-production-issue-compact-diagnostics.md
- Deployment: merge `0f8d3645` 已推送`origin/develop`并部署development；备份`/opt/stacks/erp/orderapp.backup.deploy-20260728165344`；production未部署
- Last update: 2026-07-28 Asia/Shanghai
- Notes: 指定工单只做只读 API/数据库诊断，不保存或提交真实库存单据，不开始生产。

### PR-559-PRODUCTION-CONFIG-WIP-ISSUE-UX
- Branch: codex/pr559-production-config-wip-issue-ux
- Owner/session: Codex / 2026-07-27
- Status: merged to develop and deployed to development; automated/API/read-only smoke complete, awaiting user acceptance
- Scope: 将生产 BOM 合并为生产配置第 4 个 Tab；以工单冻结物料快照统一计算 WIP 覆盖并在执行枢纽阻断提示；工单生产领料改为显示真实工单号、自动带出全部短缺物料的单数量多物料 Stock Entry。
- DEV:
  - DEV-559-PRODUCTION-CONFIG-BOM-TAB：移除独立生产 BOM 主菜单，保留旧链接并规范到 `productionConfig&tab=bom`；保持 BOM 只读/写入权限边界。
  - DEV-559-WIP-COVERAGE：统一 released/running 工单的重量和计数物料 WIP 覆盖计算，供执行枢纽、生产视图、开工校验和领料预览复用。
  - DEV-559-MULTI-MATERIAL-ISSUE：工单生产领料显示真实工单号，隐藏内部 ID/工序卡/生产中输入，自动预填全部短缺物料、单数量与库存单位，并支持分批数量记忆。
  - DEV-559-DOCS-DELIVERY：同步生产/库存手册、需求、验收资料，完成测试、合并、开发环境部署和只读冒烟。
- Verifier:
  - RED: conversion test exposed 1g versus 1000g; stock-document test exposed the missing `work_order_no` join; application test exposed invalid purpose/work-order binding; final review tests exposed historical start using live BOM, historical over-issue, and purpose/item-type mixing.
  - Unit: `go test ./... -count=1` PASS; production/stock application and repository contract tests PASS.
  - API/PostgreSQL: temporary PostgreSQL PASS for released/no-reservation WIP coverage, historical reservation fallback through display/issue/start, weight/count materials, stock-document work-order number, guarded snapshot/legacy issue, purpose-item type validation, and `released -> issue -> WIP ready -> start`.
  - Frontend/build: PR-559 production/menu tests PASS; `scripts/verify_kferp.sh frontend-build` PASS. Full frontend is 812/819; all 7 failures reproduce unchanged on clean `origin/develop` and are unrelated stale customer workspace/view-context assertions.
  - Changed: `scripts/verify_kferp.sh changed` PASS.
  - Manual: orderapp-remote/docs/OP_MANUAL_PRODUCTION.md; orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md
  - Review/acceptance: orderapp-remote/docs/acceptance/2026-07-27-production-config-wip-issue-ux.md
- Deployment: development deployed from `1c1d04f90d5c72749b00999537dc83a082a2bc49`; backup `/opt/stacks/erp/orderapp.backup.deploy-20260728004632`; containers running, recent error count 0; `/app/` 303, Vue shell 200, `index-DEeHJ0vK.js` 200, PR-559 API 200.
- Last update: 2026-07-28 00:58 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh --claim` confirmed next id PR-559 but hit the known awk multiline-string bug; seeded manually. Work order `WO-PP-0000000080-0000000050` detail and production-issue preview returned 200 with true work-order number, WIP shortage material and one canonical quantity/unit; no stock document was saved/submitted and production was not started. In-app browser was blocked by the development certificate chain (`ERR_CERT_AUTHORITY_INVALID`) and Chrome control was unavailable; the certificate warning was not bypassed. Production was not deployed.

### PR-558-PRODUCTION-PLAN-PREVIEW-PARENT-BOM-NO-LOSS
- Branch: codex/pr558-production-plan-bom-fallback-no-loss
- Owner/session: Codex / 2026-07-27
- Status: merged to develop and deployed to development; automated and read-only API/page smoke complete, awaiting user acceptance
- Scope: 生产计划预览只汇总本次选中的精确 `unplanned` 需求，排除同一具体 SKU 已进入旧生产计划的订单；预览阶段允许父商品已发布 BOM 暂缺工艺路线，仍展示该 BOM 的物料与原料损耗并给出路线警告；正式生成草稿继续要求工艺路线完整。BOM 原料损耗为 0 时，14件454g的6356g需求保持6356g，不读取旧产出率或商品 legacy 损耗。
- DEV:
  - DEV-558-EXACT-UNPLANNED-DEMAND-SCOPE：PlanSummary 与 MaterialPlan 使用同一组本次预览精确需求键，只计算 `unplanned` 订单，不能把同 SKU 已排产旧订单重新计入物料需求。
  - DEV-558-PREVIEW-BOM-ROUTE-DECOUPLING：预览解析父商品当前已发布 BOM 时把“可读取 BOM 物料/损耗”和“工艺路线完整”分开；缺路线时保留 BOM 摘要、组件需求和 `bom_summary_error` 路线警告。
  - DEV-558-FORMAL-CREATE-ROUTE-GUARD：正式创建生产计划仍使用严格 BOM 解析，缺少工艺路线时返回明确错误并确保事务无写入。
  - DEV-558-DOCS-DELIVERY：同步生产手册、需求、验收资料、PR/DEV 支持合同，验证后合并 `develop` 并部署 development。
- Verifier:
  - RED: 如目达摩454g新订单选择预览时返回 `product BOM not configured`；初晓14件454g无 BOM 原料损耗时，6356g需求被旧产出率/历史损耗或同 SKU 旧计划放大为9932g。
  - GREEN: 临时 PostgreSQL 验证同 SKU 已排产旧单被排除；缺路线父 BOM 仍返回三条真实组件且合计6356g、损耗0、路线警告可见；正式创建返回缺路线错误且不产生草稿。历史 `product_bom` 库存建议继续有效；显式无效 formal BOM 不会静默使用替代配方。
  - PASS: `ORDERAPP_TEST_DATABASE_URL=postgres://... go test ./internal/domain/production ./internal/application/production ./internal/infrastructure/postgres/production ./internal/interfaces/http/production ./internal/interfaces/http/support -count=1`; `scripts/verify_kferp.sh changed`; `scripts/verify_kferp.sh backend`; independent review P0/P1/P2/P3 none.
- Deployment: development deployed from `c1c61ccde7a233951b73d2e372a12c8663c7ebe8`; backup `/opt/stacks/erp/orderapp.backup.deploy-20260727214503`; `/app/`303, Vue shell200, `index-Bkc2703T.js`200, orderapp healthy, PR-558 requirements API200. 如目达摩789-454只读预览200且仅含 `SO-20260727-0001`、投入/克重物料6356g；初晓765-454只读预览200、投入/三条克重物料6356g并保留缺路线警告。交互式浏览器被 development 证书链 `ERR_CERT_AUTHORITY_INVALID` 阻止，未绕过安全提示；production未部署。
- Last update: 2026-07-27 22:08 Asia/Shanghai
- Notes: 本需求不修改订单、BOM、历史计划、工单、库存或生产日志；预览放宽只用于读取和提示，不能绕过正式排产的工艺路线校验。

### PR-557-PRODUCTION-PLAN-BOM-LOSS-DEMAND
- Branch: codex/production-plan-bom-loss-demand-fix
- Owner/session: Codex / 2026-07-27
- Status: merged into `develop` and deployed to development
- Scope: 生产计划预览和新草稿统一使用具体 SKU/父商品解析到的同一已发布 BOM 版本；理论物料需求按 BOM 原料损耗计算一次，不再叠加旧产出率、商品 legacy 损耗或设备整批取整；当前计划预览删除计划投料列。
- DEV:
  - DEV-557-RESOLVED-BOM-LOSS-INPUT：父商品 BOM 回退后按 `成品需求 ÷ (1 - BOM原料损耗)` 计算计划投入，忽略旧 `yield_rate` 与商品 `expected_loss_rate`。
  - DEV-557-MATERIAL-DEMAND-SINGLE-LOSS：预览、草稿、WIP 需求和物料汇总使用同一冻结 BOM 物料快照，损耗只应用一次，设备整批只影响拆分产能。
  - DEV-557-PREVIEW-DOCS：当前计划预览删除计划投料列并同步生产手册、需求、验收和支持合同。
- Verifier:
  - RED: 如目达摩父 BOM V004 场景预览得到 8000g、草稿得到 7945g，带损耗快照的草稿物料汇总二次放大为 9453g。
  - GREEN: 临时 PostgreSQL 中 14件 × 454g、已发布父 BOM 损耗18%得到计划/生豆需求7751g；设备4kg整批不改变理论物料需求；同一 SKU 不同冻结父商品使用各自 BOM 版本和物料；前端预览无计划投料列。
- Deployment: feature commit `bd08360b` merged by integration commit `dbed1beb`; development deployed from `origin/develop=f2aa10c0` with `./deploy_orderapp.sh development`; backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260727152034`; production unchanged
- Last update: 2026-07-27 Asia/Shanghai
- Notes: 开发库只读核对显示 V003 为 published 且损耗0，V004 为 draft 且实际损耗18%；现有 PP-0000000077 冻结 V003，不自动重写。V004 发布并撤销旧草稿后，新计划才会使用 V004。合并态 production Go 包、HTTP production 包、支持合同、前端定向46/46和 changed verifier 通过。部署构建通过Vue、小程序类型检查/构建和镜像内完整`go test ./...`；开发容器健康、最近日志错误数0，认证应用/外壳为303/200，需求API为200并暴露PR-557，服务器源码损耗计算标记存在。

### BUG-20260727-ORDER-PRICE-CONVERSION-SNAPSHOT
- Branch: codex/order-entry-price-conversion-conflict
- Owner/session: Codex / 2026-07-27
- Status: fixed, merged to `develop`, deployed to development, automated API/source smoke complete
- Scope: 修复录单读取具体 SKU 已发布价格时，把价格行当前销售规格换算子集与 `effective_sales_spec` 完整换算图误判为冲突的问题；保持真实库存单位、换算因子和别名歧义拦截。
- Verifier:
  - RED: `TestInspectPublishedProductSpecAllowsPriceRowConversionSubsetOfEffectiveSpecAuthority` 复现“价格表有效销售规格库存换算与价格行库存换算冲突”。
  - GREEN: `orderbeans`、销售 repository/API 定向测试和完整 `go test ./... -count=1` 通过；独立复审无 P0/P1/P2。
  - Live read-only: 开发发布快照中如目达摩具体规格为 `454g -> 0.454kg/件`，价格行选中边与嵌套权威边一致；嵌套额外携带标准重量换算图，无需改商品或重新发布价格表。
- Deployment: feature `e1165542` pushed；merged to `develop` as `2ecd7444`；development backup `/opt/stacks/erp/orderapp.backup.deploy-20260727125324`；production unchanged
- Last update: 2026-07-27 Asia/Shanghai
- Notes: 部署后 `erp_orderapp` running、重启次数 0、PostgreSQL healthy、近 10 分钟致命错误标记 0；认证录单页与 `/app/api/order/form` 返回 200；服务器目标回归测试通过。未创建订单、未修改价格表或商品数据。

### PR-556-PRODUCTION-PLAN-DRAFT-SPLIT-UX
- Branch: codex/pr556-production-plan-draft-split-ux
- Owner/session: Codex / 2026-07-27
- Status: merged to `develop`, deployed to development, automated API/browser smoke complete; awaiting Van visual acceptance
- Scope: 生产计划 BOM 摘要移除已废弃的预期产出率，仅在存在预期损耗时展示预期损耗；生成草稿成功后立即打开现有拆分产能抽屉；删除当前计划区重复的“创建生产计划”按钮。
- DEV:
  - DEV-556-BOM-LOSS-SUMMARY：生产计划预览使用预期损耗业务口径，不再展示预期产出率；无损耗时不追加损耗说明。
  - DEV-556-DRAFT-TO-SPLIT：步骤条“生成草稿”成功后自动进入同一份拆分产能编辑抽屉，仍保持草稿不自动提交工单。
  - DEV-556-REMOVE-DUPLICATE-CREATE：删除当前计划区底部重复创建入口，创建动作只保留在顶部生产流程步骤条。
  - DEV-556-DOCS-DELIVERY：同步生产手册、需求、验收资料和 PR/DEV 可见数据，验证后合并并部署开发环境。
- Verifier:
  - Unit: `go test ./... -count=1` passed; production loss classification, no-loss, parent-BOM inheritance, and draft-to-split contracts passed.
  - API: disposable PostgreSQL 16 ran the no-BOM warning, valid no-loss BOM, and child-SKU inherited parent-BOM 20% loss `/api/produce/unproduced` cases successfully.
  - Frontend/build: `node --test src/lib/produce-plan.test.js` 46/46 passed; Vue/Vite production build passed; full frontend produced the same 8 failure reports (7 existing assertions plus suite summary) as clean `origin/develop`.
  - Manual: `docs/OP_MANUAL_PRODUCTION.md` documents BOM loss/error summary, automatic draft-to-split transition, unsaved split state, and the single top create action.
  - Review/acceptance: independent final review found no P0/P1/P2 blockers; `scripts/verify_kferp.sh changed` and `git diff --check` passed.
- Deployment: feature `db9448e8` pushed; merged to `develop` as `f29e24fd` and deployed to development; backup `/opt/stacks/erp/orderapp.backup.deploy-20260727114607`; production excluded
- Last update: 2026-07-27 Asia/Shanghai
- Notes: 最新 `origin/develop` 中 `scripts/reserve_req_id.sh` 返回 PR-556；实现从独立工作树开始，不修改用户现有脏工作区。BOM 配置类错误作为行级“BOM 配置待完善”，数据库/连接/事务错误直接由接口返回；未保存的自动拆分不会提前推进步骤。部署后 `erp_orderapp` 重启次数 0、PostgreSQL healthy、Vue/REQ/生产需求只读 API 均返回成功，现场计划预览包含 `bom_material_loss_rate`；应用内浏览器确认页面无“预期产出率”和重复“创建生产计划”，顶部“生成草稿”唯一存在且控制台无错误。未点击生成草稿、未创建或提交真实生产计划。

### PR-555-PRODUCTION-PLAN-DRAFT-CANCEL
- Branch: codex/pr555-production-plan-draft-cancel
- Owner/session: Codex / 2026-07-26
- Status: merged to `develop`, deployed to development, automated API/PostgreSQL smoke complete; awaiting Van visual acceptance
- Scope: 生产计划生成草稿后支持正式“撤销草稿”；仅草稿可撤销，计划单据与冻结快照保留为已取消，关联订单商品重新回到待生产需求，不生成或回滚不存在的工单、WIP 或库存记录。
- DEV:
  - DEV-555-DRAFT-CANCEL-LIFECYCLE：新增 `POST /api/production-plans/{id}/cancel`，以计划行锁原子完成 `draft -> cancelled`，重复撤销幂等，非草稿或已有下游工单时拒绝。
  - DEV-555-DEMAND-RETURN-AUDIT：取消后沿既有派生查询恢复 `unplanned` 可选需求，保留计划行、BOM/规格/工艺拆分快照，并同事务写可读操作日志。
  - DEV-555-PRODUCTION-PLAN-UI：当前计划、计划单据列表和详情抽屉提供“撤销草稿”，二次确认后清理旧预览并刷新待生产需求和计划列表。
  - DEV-555-DOCS-DELIVERY：同步生产手册、需求、验收资料、PR/DEV 种子与开发环境交付证据。
- Verifier:
  - RED: `node --test src/lib/produce-plan.test.js` 因缺少 `productionPlanCancelEndpoint` 和“撤销草稿”交互失败；`go test ./internal/interfaces/http/production -run TestProductionPlanDraftCancelRouteReturnsCancelledPlan -count=1` 因路由返回 404 失败。
  - GREEN: 生产计划取消路由、应用服务、操作日志可读性和前端 `produce-plan` 43/43 通过；合并前后 `go test ./... -count=1`、Vue/Vite production build、`scripts/verify_kferp.sh changed` 通过。开发服务器临时 PostgreSQL schema 中，需求回流、拆分快照保留、非草稿和异常工单拒绝、并发双撤销、提交/撤销竞争及审计失败回滚全部通过。完整前端 806/813，7 个失败与既有 customer/workspace 契约基线一致且不涉及 PR-555 改动；独立复审无合并阻断。
- Deployment: feature `33fa9d1d` pushed；merged to `develop` as `a67bc0b7` and deployed to development；backup `/opt/stacks/erp/orderapp.backup.deploy-20260726234857`；production 明确不部署。
- Last update: 2026-07-26 Asia/Shanghai
- Notes: 部署后 `erp_orderapp` 正常启动、PostgreSQL healthy、日志仅有正常监听信息；`/vue-shell?view=producePlan` 和生产计划只读 API 返回 200，REQ 数据存在 PR-555，服务器源码存在 cancel 路由。应用内浏览器被 development 本地 CA 的 `ERR_CERT_AUTHORITY_INVALID` 安全页拦截且未绕过；未撤销任何真实草稿、未写业务订单或库存数据。撤销采用软取消并保留 PP 单据快照；已提交/生产中计划的整单撤销不在本需求范围内，继续按工单取消业务处理。

### PR-554-PRODUCTION-SUMMARY-CONVERSION-ISOLATION
- Branch: codex/pr554-production-summary-conversion-isolation
- Owner/session: Codex / 2026-07-26
- Status: merged to `develop`, deployed to development, automated API smoke complete; awaiting Van visual acceptance
- Scope: 修复一条停用商品或无有效销售规格到库存单位换算的历史订单拖垮整页生产需求的问题；停用商品不进入新生产需求，启用但换算无效的商品保留为可见且不可选择的“资料待完善”行，其他有效需求继续加载。
- DEV:
  - DEV-554-INACTIVE-PRODUCT-ISOLATION：未生产订单和代加工需求查询只纳入启用商品，停用历史测试商品不再进入新的生产需求。
  - DEV-554-CONVERSION-BLOCKING-ROW：启用商品的具体 SKU 换算缺失时返回行级 `blocking_reason`，禁止选择和生成计划；不得猜测 `1件 = 1盒`。
  - DEV-554-PRODUCTION-DEMAND-UI：生产计划页面展示“资料待完善”和具体修复原因，置灰复选框并保留其他有效需求。
  - DEV-554-DOCS-DELIVERY：同步生产手册、需求、验收资料和 support contract，并交付 development 只读冒烟。
- Verifier:
  - RED: 真实 PostgreSQL API 用例中，有效 454g 需求与无换算的启用商品同时存在时 `GET /api/produce/unproduced` 返回 500；前端定向测试显示阻塞行仍可选择且页面没有“资料待完善”说明。
  - GREEN: 真实 PostgreSQL production repository/HTTP 两包通过；`go test ./internal/interfaces/http/production -run '^TestProducePlanSummaryKeepsValidDemandWhenAnotherOrderHasInvalidInventoryConversion$' -count=1` 通过；`node --test src/lib/produce-plan.test.js` 40/40 通过；support contract、完整后端、Vue/Vite build、changed 与 diff-check 通过；独立只读复核无阻断发现。
- Deployment: feature `b1a65ab4` pushed；merged to `develop` as `b775375a` and deployed to development；backup `/opt/stacks/erp/orderapp.backup.deploy-20260726145520`；production 明确不部署。
- Last update: 2026-07-26 Asia/Shanghai
- Notes: development 现场 `CDS-20260526-1186 / Codex测试速溶盒装 10条/盒` 对应停用历史测试商品，订单销售单位为“件”、商品库存单位为“盒”，且不存在权威件到盒换算。部署后 `/api/produce/unproduced` 返回 200 和 6 条有效可选需求，该停用测试订单不存在于结果；容器重启数 0、数据库 healthy、部署后日志错误标记 0。应用内浏览器被 development 本地 CA 的 `ERR_CERT_AUTHORITY_INVALID` 拦截，未绕过安全页；未修补历史订单、未创建生产计划、未写业务数据。

### PR-553-PRODUCTION-PLAN-PARENT-BOM-UNIT-CONVERSION
- Branch: codex/pr553-production-plan-parent-bom-unit-conversion
- Owner/session: Codex / 2026-07-25
- Status: merged to `develop` and deployed to development; controlled data correction blocked pending route confirmation
- Scope: 生产计划按订单冻结的销售规格到库存单位换算计算计划数量；具体 SKU BOM 优先、完全未配置时继承父商品当前有效 BOM；计划与工单冻结规格换算及 BOM 来源，历史数据保持兼容。
- DEV:
  - DEV-553-ORDER-CONVERSION-SNAPSHOT：订单统一冻结具体 SKU、父商品、销售规格、库存单位和每件库存数量；生产计划禁止从规格名称提取数字。
  - DEV-553-PARENT-BOM-RESOLUTION：统一解析具体 SKU BOM 与父商品 BOM，物料和工艺路线使用同一版本；错误子 BOM 不静默回退。
  - DEV-553-PRODUCTION-FREEZE：计划与工单冻结规格件数、每件库存数量、计划库存数量、父商品及 BOM 来源，同时保留历史克数投影。
  - DEV-553-DOCS-DATA-DELIVERY：同步生产手册、需求、验收和操作日志契约；开发环境受控纠正如目达摩损耗配置与新 BOM 版本。
- Verifier:
  - RED: `node --test src/lib/produce-plan.test.js` 因规格数量/BOM 来源展示辅助函数缺失失败；`go test ./internal/interfaces/http/support -run '^TestDev553' -count=1` 因需求合同缺失且正式生产需求仍读取旧规格路径失败。
  - GREEN: 订单四个写入模块定向 Go 测试通过；production domain/application/repository 通过；真实 PostgreSQL `internal/interfaces/http/production` 全包通过；同 SKU 多冻结快照闭环通过；并发创建测试 10 轮稳定只生成一个计划；迁移定向测试重复执行两次通过；前端定向 40/40、Vite build、完整 Go 测试通过。完整前端 804/811，7 个失败与干净 `origin/develop` 基线完全一致。
- Deployment: feature `2803c0d7` merged to `develop` as `e7a5cbdb` and deployed to development；backup `/opt/stacks/erp/orderapp.backup.deploy-20260726013435`；production 明确不部署；未自动为 SO-20260725-0001 创建生产计划。
- Last update: 2026-07-26 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh` 返回 PR-553；`--claim production-plan-parent-bom-unit-conversion` 命中既有 awk multiline bug，因此手工登记。部署后容器、Vue 页面、REQ、未生产需求与生产计划只读 API 均通过，真实订单需求只读返回 `4件 × 0.454Kg/件 = 1.816Kg`。开发数据预检发现如目达摩当前 V002 未绑定工艺路线；未获得路线选择前不猜测创建纠错版本、不清零损耗配置。

### PR-552-STOCK-ENTRY-CONVERGENCE
- Branch: codex/pr552-stock-entry-convergence
- Owner/session: Codex / 2026-07-25
- Status: merged to `develop`, deployed to development, automated database/API/static smoke complete; awaiting Van visual acceptance
- Scope: 库存作业收敛为统一 Stock Entry 生命周期与独立盘点调整；生产领料、补料、退料、消耗和完工从工单预填同一库存单据；旧库存写接口转发统一服务，历史记录只读兼容。
- DEV:
  - DEV-552-STOCK-DOCUMENT-LIFECYCLE：实现 Stock Entry 草稿、修改、提交、取消、幂等和退料规范化。
  - DEV-552-AUTHORITATIVE-POSTING：提交在同一事务更新批次位置、余额、实际流水、工单统计和操作日志；取消按冻结分配反向过账。
  - DEV-552-LEGACY-COMPATIBILITY：旧原料入库、WIP 转移、成品转仓和 `/api/stock-entries` 写入口转发统一服务并返回 `SE-*`，历史单据不重放。
  - DEV-552-WORKORDER-PREVIEW：工单领料、补料、退料、消耗、完工生成统一 Stock Entry 预填并校验工单上下文。
  - DEV-552-INVENTORY-UI：库存作业只保留库存单据和盘点调整；工单快捷动作打开统一抽屉；仓库库存提供 WIP 默认过滤入口。
  - DEV-552-DOCS-DELIVERY：同步库存、生产、工单手册、需求、验收、差异报告和开发环境交付证据。
- Verifier:
  - RED: `go test ./internal/application/stock -run TestCreateStockDocumentNormalizesLegacyReturnPurpose -count=1` 在统一 Stock Document 类型尚未实现时编译失败（`undefined: StockDocumentCommand` 等）。
  - GREEN: 完整 `go test ./... -count=1`；真实 development PostgreSQL 临时 schema 中 6 个统一库存事务测试；Stock Document HTTP 生命周期、工单预填、PR-552 支持合同；生产/工单定向前端 65/65；Vue/Vite production build；`scripts/verify_kferp.sh changed` 与 `git diff --check`。
- Deployment: feature commits `df6275d0` / `a6e932ab` pushed; merged to `develop` as `8647ce5a` / migration hotfix `e6b8fa9f2117c1e6623b3b568f001a96fe6dfb3d`; development deployed; production explicitly unchanged
- Last update: 2026-07-25 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh` 返回 PR-552；`--claim stock-entry-convergence` 命中既有 awk multiline bug，因此手工登记。本次不重写历史 MT/FT/SE/调整单，不自动修复库存差异，不部署 production。开发库迁移前后只读差异报告均得到物料主档/批次 8 条、批次/仓位 7 条、最新流水/仓位 37 条待核对差异；保留历史原料入库 11 条、物料转仓 20 条、成品转仓 0 条；部署后统一 SE 缺流水为 0。首次部署暴露旧表先建 idempotency 索引的迁移顺序错误，真实旧表回归后以 `a6e932ab` 修复并重新部署；最终备份 `/opt/stacks/erp/orderapp.backup.deploy-20260725105659`，容器重启数 0，日志错误标记 0。API 和部署资产通过；Chrome/应用内浏览器均被开发域证书 `ERR_CERT_AUTHORITY_INVALID` 拦截，未创建开发业务单据，页面视觉待 Van 验收。

### PR-551-REMOVE-SALES-ORDER-TRACE
- Branch: codex/pr551-remove-sales-order-trace
- Owner/session: Codex / 2026-07-24
- Status: merged to `develop`, deployed to development, automated API/browser smoke complete; awaiting Van acceptance
- Scope: 从销售单页面和抽屉删除“销售单追溯”区块及刷新追溯请求；订单详情继续保留报价来源和生产来源追溯。
- DEV:
  - DEV-551-REMOVE-TRACE-UI：删除销售单追溯面板、报价来源/生产来源展示、刷新按钮和专用样式。
  - DEV-551-REMOVE-TRACE-REQUEST：销售单初始化不再请求订单详情追溯接口；订单详情页原追溯能力和接口保持不变。
  - DEV-551-DOCS-DELIVERY：同步订单手册、需求、验收资料和 Vue 支持合同。
- Verifier:
  - RED: `order-entry.test.js` 在旧 `SalesOrderView.vue` 中仍发现“销售单追溯”、追溯状态/格式化函数和 `/api/orders/{id}/detail` 请求。
  - GREEN: `order-entry.test.js` 119/119 通过，确认销售单组件不含追溯区块/追溯请求且订单详情继续保留两类追溯；订单详情 API 追溯回归、PR-551 支持合同和完整后端测试通过；Vue/Vite production build 通过（402 modules）；`scripts/verify_kferp.sh changed` 与 `git diff --check` 通过。
- Deployment: feature commit `23151d30` pushed to `origin/codex/pr551-remove-sales-order-trace`; merged to `develop` as `9d3fc26ba390b565ee4660cac4da85e18e15e181` and deployed to development with `./deploy_orderapp.sh development`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260724215239`. Production unchanged.
- Last update: 2026-07-24 21:57 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh` 返回 PR-551；`--claim` 命中既有 awk multiline bug，因此手工登记。无数据库、API 或业务写操作变更。Docker 构建内完整 Go 测试通过；`erp_orderapp` 与 `erp_postgres` 正常运行、数据库 healthy、应用重启计数为 0，部署后日志无 panic/fatal/conn busy/error。认证入口和订单页返回 200，需求 API 可见 PR-551。浏览器打开单张销售单抽屉：销售单追溯、刷新追溯、报价来源和生产来源计数均为 0，销售单预览正常可见，控制台无错误。

### PR-550-SALES-SPEC-ORDER-OUTPUT-FIX
- Branch: codex/pr550-sales-spec-order-output-fix
- Owner/session: Codex / 2026-07-24
- Status: merged to `develop`, deployed to development, automated API/browser smoke complete; awaiting Van acceptance
- Scope: 修复销售规格明细新增规格时报 `conn busy`；修复销售单预览/PDF中规格重复、数量粘连库存单位、商品行备注缺字和不可换行。
- DEV:
  - DEV-550-SALES-SPEC-CONNECTION：新增销售规格必须串行完成同一连接上的数据库读写，避免连接忙错误，同时保持默认规格、SKU归属和操作日志语义。
  - DEV-550-ORDER-SPEC-QUANTITY：销售单规格只显示具体销售规格（如 `1Kg`），数量只显示销售规格件数（如 `30`），不得拼成 `1Kg/1Kg` 或 `301Kg`。
  - DEV-550-LINE-NOTE：订单级备注只读取订单备注；商品行备注完整保留原文并支持换行，不把商品行备注重复汇总成订单备注。
  - DEV-550-PDF-CACHE-DOCS：同步销售单 PDF/PNG 缓存版本、测试、手册和验收证据。
- Verifier:
  - RED: pgxmock 证明销售规格同步在父商品/子 SKU 查询结果集仍打开时进入嵌套读写并失败；销售单单元格测试得到 `1Kg/1Kg`、`301Kg`，中文备注换行后丢失末尾 `袋`，结算区仍重复生成 `订单明细备注`。
  - GREEN: 两层同步结果集先缓冲关闭再继续读写；一次性 PostgreSQL 16 内完整保存链路、仓储快照和 HTTP API 3/3 通过；销售单 `sales_spec_count` 快照输出 `1Kg`、`30`，历史缺少标记的快照继续旧兼容；rune-safe 换行和真实订单备注测试通过；合成 PDF/PNG 视觉检查无丢字、遮挡或重复备注；完整后端、132 条定向前端测试、Vue/Vite build、changed 与 diff-check 通过。全量前端 802/809 的 7 条既有 customer workspace 静态合同失败与本分支无 frontend 差异。
- Deployment: feature commit `2c535e3f` pushed to `origin/codex/pr550-sales-spec-order-output-fix`; merged to `develop` as `e16ae404b3a3ba48c6d85d0dc475f79f3d6eab60` and deployed to development with `./deploy_orderapp.sh development`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260724184521`. Production unchanged.
- Last update: 2026-07-24 19:14 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh` 返回 PR-550；本需求未保存截图对应开发订单、未生成正式销售单，也未改生产数据。部署镜像构建中的完整 Go 测试通过；`erp_orderapp` 与 `erp_postgres` 正常运行且应用重启计数为 0，部署后日志未出现 `conn busy`、panic、fatal 或 ERROR。开发环境需求 API 可见 PR-550；截图对应开发订单的只读预览快照核验为规格 `1Kg`、数量 `30`、`quantity_basis=sales_spec_count`、完整商品备注及空订单备注，PDF 返回 A4 单页；浏览器打开销售单抽屉并完成 PDF 加载，全程未保存或生成业务数据。

### PR-549-PRICE-LIST-TOP-ACTIONS
- Branch: codex/pr549-price-list-top-actions
- Owner/session: Codex / 2026-07-23
- Status: merged to `develop`, deployed to development, automated API/browser smoke complete; awaiting Van acceptance
- Scope: 商品价格表顶部统一放置管理阶梯模板、计价模式规则和价格表配置三个入口；商品数与价格表归属卡片等高；删除顶部刷新按钮。
- DEV:
  - DEV-549-TOP-ACTION-GROUP：三个价格表管理入口在顶部右侧成组排列，生成价格表说明区不再重复放置入口。
  - DEV-549-EQUAL-HEIGHT-SUMMARY：商品数和价格表归属卡片使用一致固定高度，桌面端同行且窄屏安全换行。
  - DEV-549-REMOVE-REFRESH：删除商品价格表顶部刷新按钮，继续沿用页面进入和选择变化的自动加载。
  - DEV-549-DOCS-DELIVERY：同步需求、成本手册、验收资料和支持合同。
- Verifier:
  - RED: `costing-bean-list-version-ui.test.js` 因顶部仍有刷新且两个管理入口仍在生成区失败；PR-549 支持合同因缺少需求种子和交付文档失败。
  - GREEN: 价格表相关前端测试 65/65；PR-547/548/549 支持合同、完整后端测试、Vue/Vite production build、`scripts/verify_kferp.sh changed` 与 `git diff --check` 通过；独立复核发现并关闭中等宽度按钮裁切问题，最终无 P0-P3。
- Deployment: feature `74e744ad` merged to `develop` as `31b7d19092aeda01d715f56b7eb297bc6763effd` and deployed to development; backup `/opt/stacks/erp/orderapp.backup.deploy-20260723145039`; production unchanged
- Last update: 2026-07-23 15:12 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh` 返回 PR-549；`--claim price-list-top-actions` 命中已知 macOS awk 多行字符串错误，故手工登记。本需求不新增业务写操作或操作日志。首次 Vue 构建因新工作树尚未安装依赖返回 `vite: command not found`，按锁文件 `npm ci --no-audit --no-fund` 后构建通过。开发部署的 Docker build 内完整 `go test ./...` 通过；`erp_orderapp` 正常、重启数 0，`erp_postgres` healthy，JS/CSS 和需求 API 返回 200，PR-549 marker 可读。浏览器在 1470px 宽度确认商品数与价格表归属均为 82px 高、三个顶部按钮顺序正确、无顶部刷新和横向溢出，三个原有界面均可打开并关闭；没有保存或修改业务数据。

### PR-548-PRICE-LIST-SCOPE-MEMORY
- Branch: codex/pr548-price-list-scope-memory
- Owner/session: Codex / 2026-07-23
- Status: merged to `develop`, deployed to development, automated smoke complete; awaiting Van acceptance
- Scope: 商品价格表顶部把商品数、价格表归属选择和管理阶梯模板压缩到同一行；浏览器记住普通价格表页面最后选择的价格表归属和商品类型，下次进入自动恢复。
- DEV:
  - DEV-548-COMPACT-TOP-TOOLBAR：合并顶部商品数、价格表归属和阶梯模板入口，并保持窄屏单列回退。
  - DEV-548-BROWSER-SELECTION-MEMORY：用浏览器本地偏好恢复归属和商品类型；无效客户或类型自动回退，客户工作区锁定归属不覆盖普通页面偏好。
  - DEV-548-DOCS-DELIVERY：同步需求、成本手册、验收和支持合同。
- Verifier:
  - RED: 前端测试因缺少 `price-list-top-toolbar`、浏览器偏好 helper 和页面接入失败；支持合同因缺少 PR-548 种子失败。
  - GREEN: 页面/偏好/价格表回归前端测试 64/64；支持合同包与完整 `scripts/verify_kferp.sh backend` 通过；Vue/Vite production build 通过（402 modules）；`scripts/verify_kferp.sh changed` 与 `git diff --check` 通过。
- Deployment: development `ee22949f3d3e80f8a91dc90695026a52f7b2ba82`; backup `/opt/stacks/erp/orderapp.backup.deploy-20260723115210`; production unchanged
- Last update: 2026-07-23 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh` 返回 PR-548；`--claim price-list-toolbar-scope-memory` 命中已知 macOS awk 多行字符串错误，故手工登记。本需求只写浏览器本地偏好，不新增业务写操作或操作日志。第一次部署在小程序 `npm ci` 完成 postinstall 后卡在在线审计，服务器同步尚未开始，安全中止后用 `npm_config_audit=false ./deploy_orderapp.sh development` 重跑成功；类型检查、小程序构建、Docker 内完整 Go 测试均未跳过。开发栈正常、数据库 healthy；公开入口未认证 401、BasicAuth shell 200；数据库存在 PR-548，服务器源码、helper 和 dist 标记均存在。

### PR-547-PRICE-LIST-PAGE-TOOLBAR-UX
- Branch: codex/pr547-price-list-page-toolbar-ux
- Owner/session: Codex / 2026-07-22
- Status: merged to `develop`, deployed to development, automated smoke complete; awaiting Van acceptance
- Scope: 商品价格表顶部删除“模型”；生成规则标题改为“计价规则”；已发布价格表删除说明与“刷新版本”，把上下双箭头收起/展开按钮放到标题左侧，并把商品类型过滤放到搜索左侧且统一控件高度。
- DEV:
  - DEV-547-PRICE-LIST-LABEL-CLEANUP：删除顶部模型指标，将 Price List / Item Price 生成规则改为计价规则。
  - DEV-547-PUBLISHED-LIST-TOOLBAR：重排已发布价格表标题、收起按钮、商品类型和搜索控件，删除冗余说明及刷新版本入口。
  - DEV-547-DOCS-ACCEPTANCE：同步成本手册、需求、验收和 Vue 源码合同测试。
- Verifier:
  - RED: `node --test src/lib/costing-bean-list-version-ui.test.js` 因顶部仍存在“模型”失败；`go test ./internal/interfaces/http/support -run '^TestDev547PriceListPageToolbarUXContracts$' -count=1` 因缺少 PR-547 需求种子失败。
  - GREEN: `costing-bean-list-version-ui.test.js` + `product-bean-list-split.test.js` 59/59；支持合同包与完整 `scripts/verify_kferp.sh backend` 通过；Vue/Vite production build 通过（401 modules）；`scripts/verify_kferp.sh changed` 与 `git diff --check` 通过。
- Deployment: development `ac61d4d4af5667a5316a6da00187529bf628115c`; backup `/opt/stacks/erp/orderapp.backup.deploy-20260722233552`; production unchanged
- Last update: 2026-07-22 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh` 返回 PR-547；`--claim price-list-page-toolbar-ux` 命中已知 macOS awk 多行字符串错误，故手工登记。开发部署 Docker build 内完整 Go 测试通过，`erp_orderapp` 正常、`erp_postgres` healthy；公开入口未认证 401、BasicAuth shell 200；开发数据库存在 PR-547，服务器源码与 dist 均包含收起按钮标记。浏览器到达系统登录页，未使用或索取业务账号绕过登录，最终布局待 Van 手工确认。

### PR-546-ORDER-PRODUCT-CATEGORY-FILTER
- Branch: codex/pr546-order-product-category-filter
- Owner/session: Codex / 2026-07-22
- Status: done / closed; merged to `develop`, deployed to development, automated smoke passed, and Van manually accepted on 2026-07-22
- Scope: 录单商品选择下拉只基于当前客户和当前启用价格表的可选父商品生成分类过滤项；分类沿用商品候选现有“熟豆 / 挂耳 / 生豆 / 速溶咖啡”标签，名称/拼音搜索与分类条件叠加。点击商品下拉外任意区域自动收起，多行切换时只保留当前行菜单。
- DEV:
  - DEV-546-PRODUCT-CATEGORY-FILTER：在商品下拉顶部显示当前作用域实际存在的分类，支持“全部”和按分类过滤，不改变 publication、SKU、规格或定价逻辑。
  - DEV-546-DROPDOWN-OUTSIDE-DISMISS：通过 document pointerdown 判断当前商品组合框，点击外部关闭全部、点击另一行关闭旧行且不打断菜单内分类/候选点击。
  - DEV-546-DOCS-DELIVERY：同步需求、订单手册、验收与页面内帮助，完成 RED/GREEN、前端构建、功能分支推送、develop 合并和开发环境部署。
- Verifier:
  - RED: `node --test src/lib/order-entry.test.js` 因缺少分类过滤和菜单关闭 helper 失败；`go test ./internal/interfaces/http/support -run TestDev546OrderProductCategoryFilterContracts -count=1` 因缺少 PR-546 种子失败。
  - GREEN: `order-entry.test.js` 119/119；`form-draft-cache.test.js` 3/3；支持合同、订单表单 API 与 PostgreSQL 查询合同通过；Vue/Vite production build 通过；完整前端 796/802，和最新 `origin/develop` 基线 793/799 的同 6 个 workspace-context 既有失败完全一致，新增 3 个测试全部通过。
- Deployment: feature baseline deployed from `origin/develop` `f574d991aaa5e403bb6867040dc1dc4f2d58ae68`; manual-acceptance closure deployed from `origin/develop` `8967d7053d65f4240854d2321879a7a20a9d4cd1`; latest backup `/opt/stacks/erp/orderapp.backup.deploy-20260722225950`; `erp_orderapp` and PostgreSQL healthy; unauthenticated `/app/` returns 303 and BasicAuth follows to 200; database confirms PR-546 and REV-546 are `done`; production unchanged
- Last update: 2026-07-22 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh` 返回 PR-546；`--claim order-product-category-filter` 命中已知 macOS awk 多行字符串错误，故手工记录本条。首次 Docker build 暴露 PR-340 单行源码断言，`75f0a48f` 改为独立标记后本机及镜像内 `go test ./...` 全通过。自动浏览器因开发域 `ERR_CERT_AUTHORITY_INVALID` 未执行；Van 已在开发环境手工验证分类过滤与点击外部收起均通过，REV-546 和 PR-546 关闭。

### PR-545-ORDER-PRICE-LIST-CATALOG-SCOPE
- Branch: codex/pr545-order-price-list-catalog-scope
- Owner/session: Codex / 2026-07-22
- Status: implementation, independent review, develop integration, development deployment and read-only browser smoke complete; awaiting Van review
- Scope: 录单按已发布产品价格表的权威分类模板选择版本；新订单和复制订单只展示当前自动启用或用户明确启用价格表中的商品/规格，旧价格表继续供历史订单冻结快照与显式历史选择使用，不再自动把旧多规格 SKU 混入新订单。
- DEV:
  - DEV-545-CLASSIFICATION-VERSION-IDENTITY：录单价格表版本接口返回分类模板 ID/名称，并按有效分类身份计算每组最新版本及客户/公共兜底。
  - DEV-545-ACTIVE-PUBLICATION-FILTER：前端按分类模板分组；存在权威分类组时不自动启用旧分类名组，商品候选只匹配当前启用的具体 publication。
  - DEV-545-HISTORY-COMPAT：历史订单编辑保留冻结 SKU、publication 和价格；旧版本仅在历史恢复或用户明确选择时启用，复制订单按当前价格表重新选品。
  - DEV-545-DOCS-DEPLOY：同步订单手册、需求与验收证据，完成 RED/GREEN、全量验证、develop 合并、开发部署和录单冒烟。
- Verifier:
  - Unit/API GREEN: complete `go test ./...`; targeted sales/application/repository/API/support packages; four classification, customer fallback, line-publication and multi-classification header cases passed against a temporary schema on the real development PostgreSQL.
  - Frontend/build GREEN: `order-entry.test.js` 116/116; Vue/Vite build passed with 401 modules. Full frontend is 793/799 with the same six unrelated workspace-context failures reproduced on clean `origin/develop` (783/789).
  - Manual: requirements, acceptance checklist, order-sales single-source manual and Vue in-page help updated; historical-only environments remain compatible.
  - Review/acceptance: independent backend/frontend final reviews addressed customer/public scope separation, retail/drip/green exact publication filtering, restored-draft revalidation, frozen historical hydration, classification-scoped stale warnings, source-list-type headers and single/multi-publication order headers; no remaining P0/P1. Development browser smoke explicitly selected V3.0.19 and returned exactly 果皮茶、白月光瑰夏、风味孟连、黑巧炸弹 four 熟豆 candidates; V3.0.18 remains a default-disabled historical compatibility choice.
- Deployment: behavior merged to `develop` as `7f8775468a31cd040996aa0b5ae845261390e9bb` and deployed to development from a clean integration tree matching `origin/develop`; backup `/opt/stacks/erp/orderapp.backup.deploy-20260722192649`. `erp_orderapp` is running, `erp_postgres` was healthy during deployment, HTTPS and authenticated Vue smoke passed, deployed classification source markers are present, and recent application error markers are 0. Production was not deployed.
- Last update: 2026-07-22 Asia/Shanghai
- Notes: no order was saved and no price table was withdrawn, saved or republished during verification/deployment; no production write or deployment was performed. V3.0.21 became the current 熟豆 version before live smoke, so V3.0.19 was selected explicitly in a separate blank order form for the four-product regression check without changing server data.

### PR-544-PARENT-PRICING-ORDER-PRICE-LIST-SPECS
- Branch: codex/pr544-parent-pricing-order-specs
- Owner/session: Codex / 2026-07-21
- Status: implementation, independent review, develop merge, development deployment and read-only smoke complete; awaiting Van review
- Scope: 商品价格表每个父商品只选择一次计价类型及阶梯/价格计算模板，选中规格统一继承，固定价金额仍按具体 SKU 分别录入；录单商品按父商品展示，规格只允许选择当前已选已发布价格表中存在的具体 SKU，不再叠加全局克数或把规格拼入商品名。
- DEV:
  - DEV-544-PARENT-PRICING：移除规格级计价类型/模板入口，父商品统一配置并向所有选中规格继承；固定价在同一商品计价面板按规格分别填写，草稿兼容旧规格覆盖。
  - DEV-544-PUBLISH-GUARD：新草稿/发布快照标记父商品统一计价范围，后端拒绝同父商品混用计价类型或模板，并保留历史发布兼容。
  - DEV-544-ORDER-PRICE-LIST-SPECS：录单商品按父商品聚合；规格候选和值来自当前适用价格表具体 SKU，切换规格同步 SKU/价格快照，后端拒绝 SKU、规格与发布版本错配。
  - DEV-544-DOCS-DEPLOY：同步需求、验收、成本及订单手册，完成 RED/GREEN、完整验证、develop 合并、开发部署和 API/浏览器冒烟。
- Verifier:
  - Unit/API GREEN: Costing shared-parent marker and mixed-config rejection; order application/repository/API concrete SKU, parent/spec/publication validation; concrete + legacy publication merge and empty-snapshot coverage; support contract.
  - Frontend GREEN: seven targeted price-list/order files 395/395; pricing-only subset 252/252; order-entry 106/106 after RED reproduced legacy SKU aggregation and missing publication-mode handling.
  - Full verification: `changed`, complete Go suite and Vite build (401 modules) pass. Full frontend is 783/789; the same six workspace-context assertions fail on clean `origin/develop` (whose baseline also has an extra contract-stamp failure), so there is no PR-544 regression.
  - Manual: costing/order single-source manuals and Vue in-page help updated.
  - Review/acceptance: independent post-fix review found and verified the concrete/legacy publication, pure-legacy identity, version-switch reset, public-parent filtering and explicit-publication bypass fixes; final result has no remaining P0/P1. Development container/API smoke passed; browser navigation stopped at the development local-CA certificate error without bypassing it.
- Deployment: behavior merged as `b4e78be463c4e20adec4e8abbb63fc16644e2902` and deployed to development; backup `/opt/stacks/erp/orderapp.backup.deploy-20260722113846`. `erp_orderapp` is running, `erp_postgres` is healthy, authenticated requirement/order-form APIs return 200, PR-544 and deployed source/manual markers are present, and recent error markers are 0. Existing development publications remained historical compatibility rows and were not republished; production was untouched.
- Last update: 2026-07-22 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh` reported PR-544; `--claim parent-pricing-order-specs` hit the known macOS awk multiline-string error, so this entry was recorded with apply_patch.

### PR-543-PRICE-LIST-PIECE-TIER-LABEL
- Branch: codex/pr543-price-list-piece-label
- Owner/session: Codex / 2026-07-21
- Status: implementation, verification, develop merge and development deployment complete; awaiting Van review
- Scope: 新 `quantity_basis=sales_spec_count` 价格行的阶梯数量只显示件数范围，例如 `2-13件`，销售规格继续作为独立属性；预览、新草稿、新发布、公开页和 PDF 不把规格拼入商品名，无客户别名时服务端规范化为父商品名，有真实客户别名时保留别名但仍不追加规格。
- DEV:
  - DEV-543-PIECE-TIER-LABEL：平铺价格行、预览、新发布快照、公开页和 PDF 对销售规格件数档位统一显示 `1件`、`2-13件`、`14件+`，不显示 `个227g` 等规格拼接文案。
  - DEV-543-SERVER-NAME-NORMALIZATION：新草稿和新发布由服务端统一规范商品名；无客户别名时使用父商品名，真实客户别名继续有效，规格仅写入独立 `sales_spec / 规格` 属性。
  - DEV-543-DOCS-DEPLOY：同步需求、验收和成本手册，完成 RED/GREEN、开发环境部署及页面/PDF 冒烟；不部署生产环境，不自动重新发布现有价格表。
- Verifier: frontend RED failed 2/63 on the missing generic-piece helper and old spec-concatenating UI call; backend RED first failed on the missing publication-name normalizer, then the hardened real HTTP→Service test exposed stale `2-13个227g` persistence; support RED failed on missing PR-543 seeds. GREEN: targeted frontend 208/208 before server hardening and 125/125 after it; targeted Costing application/PostgreSQL repository/real HTTP API/support; full `go test ./... -count=1`; Vite build (401 modules); changed verifier; server PDF overlay render and PNG inspection.
- Deployment: merged as `00c4c20b5f69f84301fad968dd30c7c5a60e0536` and deployed to development; backup `/opt/stacks/erp/orderapp.backup.deploy-20260721010754`. Container, HTTPS GET, deployed source/manual markers and server PDF smoke passed. Chrome page smoke was attempted but stopped at the development local-CA certificate error without bypassing it. Production was not deployed or written, and no price table was republished.
- Last update: 2026-07-21 Asia/Shanghai

### PR-542-PRICE-LIST-INLINE-SPEC-DISPLAY
- Branch: codex/pr542-price-list-inline-spec-display
- Owner/session: Codex / 2026-07-20
- Status: implementation, verification, develop merge and development deployment complete; awaiting Van review
- Scope: 商品价格表“选择分类和产品”将同一父商品的规格改为横向紧凑排列；平铺价格行、计价面板、预览、新草稿、新发布、公开页和 PDF 保持父商品名或客户显示名不变，销售规格作为独立属性展示，具体 SKU 与计价快照继续隔离。
- DEV:
  - DEV-542-INLINE-SPEC-PICKER：规格选择横向排列并自动换行，规格项内保留勾选、默认标识和计价入口，活动计价面板在规格行下方全宽展开。
  - DEV-542-NAME-SPEC-SNAPSHOT：商品名与规格在平铺行、预览、发布快照、公开页和 PDF 中分离；名称不追加规格，规格以 `sales_spec / 规格` 属性展示，具体 SKU 字段保持不变。
  - DEV-542-DOCS-DEPLOY：同步需求、验收和成本手册，完成测试、构建、开发环境部署以及浏览器/PDF 冒烟。
- Verifier:
  - RED: support contract first failed on the missing `PR-542-PRICE-LIST-INLINE-SPEC-DISPLAY` seed; UI/workflow target suite failed 6/62 on the old vertical/concatenated-name behavior; selection/PDF target suite failed 2/48 because the child SKU name was still projected as the product name.
  - Browser RED/GREEN: the first development smoke exposed a blank-priority label falling back to `SKU-000884`, and the second exposed a generated child display name overriding the parent preview title; each received a focused RED regression before the final related frontend suites passed 112/112.
  - GREEN: `go test ./... -count=1`; Vite build (401 modules); server PDF overlay render and PNG inspection. Full frontend suite is 739/745 with the same six workspace failures reproduced on clean `origin/develop` b4553da0 (734/740).
- Deployment: behavior merged through `775694ebba637a01ff5ad4396bd9111e3e4f5db5` and deployed to development; browser smoke verified the 227g/454g picker, pricing panels, flat rows and preview. Production was not deployed or written, and existing price tables were not republished.
- Last update: 2026-07-20 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh` reported PR-542; `--claim price-list-inline-spec-display` hit the known macOS awk multiline-string error, so this placeholder was recorded with apply_patch.

### PR-541-PRICE-LIST-PRODUCT-SPEC-SELECTION
- Branch: codex/price-list-product-spec-selection-20260720
- Owner/session: Codex / 2026-07-20
- Status: implementation, verification, develop merge and development deployment complete; server/API/browser smoke complete; awaiting Van review
- Scope: 商品档案为每个父商品维护一个具体默认规格；商品价格表按父商品展示并允许勾选一个或多个具体销售规格，分类/商品首次选中只带入默认规格。阶梯模板只定义销售规格件数，价格模板、固定价、发布快照、PDF 和订单取价全部绑定具体 SKU 及其销售规格。
- DEV:
  - DEV-541-PRODUCT-DEFAULT-SKU：父商品保存权威 `default_sku_id`，商品档案可切换默认规格；迁移、模板同步和正式 API 保证归属、启用状态、唯一性及操作日志。
  - DEV-541-PRICE-LIST-SPEC-SELECTION：价格表选品按父商品聚合，支持默认规格和额外规格勾选，草稿保存父商品到具体 SKU 的选择及来源，固定价按规格隔离。
  - DEV-541-SALES-SPEC-TIER-SNAPSHOT：新阶梯档位按销售规格件数解释，发布行冻结具体 SKU、有效销售规格和数量口径；订单/PDF 精确匹配具体 SKU，历史快照继续兼容。
  - DEV-541-DOCS-DEPLOY：同步需求、验收、商品/成本/订单手册，完成测试、构建、合并 develop、开发部署和浏览器/API 冒烟。
- Verifier:
  - RED support contract: `go test ./internal/interfaces/http/support -run TestDev541PriceListProductSpecSelectionContracts -count=1` failed because PR-541/DEV/REV seeds and the new default-SKU/spec-selection/sales-spec-count contracts were absent.
  - RED product UI: `node --test src/lib/product-settings.test.js` failed 2 new tests because the parent row was still forced to `is_default_sku=true`, the concrete child was not projected from `default_sku_id`, and 商品档案 lacked `设为默认规格` plus the default-SKU API action.
  - RED feature tests: catalog default-SKU projection/API, parent/spec selection, open-ended quantity tiers, exact-SKU snapshots, count-basis order totals and fixed-price isolation all failed before their production paths existed; the focused tests now preserve those regressions.
  - Unit/API GREEN: `go test ./... -count=1` passed, including catalog API, Costing selection/snapshot hardening, explicit-empty selection rejection, exact-SKU order matching and count-basis discounts. Development startup ran the default-SKU backfill twice; all 533 parent products retained exactly one valid default SKU and all invalid-pointer/projection-mismatch counts remained zero.
  - Frontend/build GREEN: focused PR-541 suites passed 384/384 across product settings, selection/draft/workflow/PDF/order entry and UI contracts; full frontend is 734/740 with only the same six pre-existing clean-`origin/develop` workspace/customer-context failures; `npm run build` passed (401 modules).
  - Manual/review: requirements, acceptance and the inventory/costing/order manuals are updated; independent money-integrity review findings were fixed before integration. Development browser smoke confirmed parent aggregation, default-only initial selection, multi-spec selection/counts and independent SKU units/price rows with no console errors.
  - Deployment regression: the first live load exposed duplicate PostgreSQL alias `parent_product` (`SQLSTATE 42712`); a RED repository regression test reproduced it, the single effective-parent JOIN fix passed targeted/full Go tests, and browser reload confirmed 386 SKU candidates load normally.
- Deployment: behavior merged through `96478bd19c57dae40776969d6b4159a2563a8ea0` and deployed to development on 2026-07-20; latest behavior backup `/opt/stacks/erp/orderapp.backup.deploy-20260720193327`; production was not deployed or written, and existing price tables were not republished.
- Last update: 2026-07-20 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh` reported PR-541; `--claim` hit the known macOS awk multiline-string error, so the placeholder was recorded with apply_patch.

### PR-540-PRICE-TIER-UNIT-COMPATIBILITY
- Branch: codex/price-list-template-unit-compat-20260719
- Owner/session: Codex / 2026-07-19
- Status: implementation, focused/full verification and build complete; develop merge and development deployment in progress
- Scope: 商品价格表使用阶梯模板时，商品当前默认销售规格必须与阶梯档位数量单位严格同类；`磅/lb/lbs` 与 `kg/公斤/千克` 分属不同单位，不因可换算而兼容。直接选择不可用模板时禁用并提示；继承来的不兼容配置在具体商品和平铺价格行阻断，预览/PDF 不显示旧价；保存草稿和发布由后端按当前商品、客户别名和模板主数据重复校验。
- DEV:
  - DEV-540-TIER-UNIT-COMPATIBILITY：统一单位同义词规范化，商品级不兼容模板禁用，继承配置在具体商品行显示精确错误，并停止价格试算和旧价格回填。
  - DEV-540-PUBLISH-UNIT-GUARD：保存草稿和发布前从数据库解析当前商品默认销售规格及阶梯模板有效档位单位，拒绝客户端伪造或手工改价绕过。
  - DEV-540-DOCS-DEPLOY：同步需求、验收和成本手册，完成全量验证、合并 develop、开发部署及“初晓”浏览器烟测。
- Verifier:
  - RED: 前端缺少 `priceTierTemplateUnitCompatibility`，不兼容行没有错误且仍可试算/预览；应用层和 HTTP 发布/草稿接口对“初晓=磅、咖啡熟豆=kg”仍返回成功；PR-540 支持合同缺少需求种子。
  - GREEN focused/full: frontend unit/workflow/PDF/UI tests 253/253；Costing application/PostgreSQL/HTTP/support 定向 Go 包和完整 `go test ./...` 全部通过；Vue/Vite 构建通过（401 modules）；当前全量前端 731/737，干净 `origin/develop=fe849630` 为 725/731，失败的是同 6 个既有工作区上下文合同，本需求新增 6 个测试全部通过。
- Deployment: merged to `origin/develop=4ac8766ad544d19ba4e40d42221ed06b105412de` and deployed to development on 2026-07-20; backup `/opt/stacks/erp/orderapp.backup.deploy-20260720103433`; production is out of scope. Container rebuild and Go test gate passed; external authenticated browser smoke was unavailable because the development DNS endpoint was not reachable from the server.
- Last update: 2026-07-19 Asia/Shanghai

### PR-539-PRICING-MARKUP-DRAWER
- Branch: codex/pricing-markup-drawer-20260717
- Owner/session: Codex / 2026-07-17
- Status: development deployed; authenticated API, live browser and audit smoke complete; awaiting Van review
- Scope: 价格计算模板只使用加价率口径，成本 100、加价率 80% 的税前价为 180；实际毛利率继续作为试算结果和最低毛利预警。点击模板名称、新建或复制模板时，使用右侧抽屉编辑，不再在列表下方展开表单；历史发布价格和订单快照不回算。
- DEV:
  - DEV-539-MARKUP-ONLY：模板保存、读取兼容、试算和价格表新生成统一按 `成本基数 × (1 + 加价率)` 得到税前价，最终售价再计算税额和取整；旧百分数数据先规范到小数比例，已发布快照不回改。历史 `fixed_add` 等隔离模板不可复制或直接保存，必须新建加价率模板。
  - DEV-539-PRICING-RULE-DRAWER：模板名称、新建和复制入口打开右侧编辑抽屉，列表只保留模板行和动作。
  - DEV-539-DOCS-DEPLOY：同步需求、验收和成本手册，完成定向/全量验证、合并 develop、部署开发环境及 API/UI 烟测。
- Verifier:
  - RED: catalog tests showed legacy gross/missing/whole-percent methods stayed unchanged and fixed-add still saved; costing tests showed cost 100 with gross_margin=0.8 still produced 500 and fixed-add still trialed; HTTP returned gross_margin/80 unchanged; schema lacked the bounded PR-539 migration. Frontend RED was 157/160 before markup-only payload normalization and the editor drawer.
  - GREEN backend/API: pricing-rule Catalog/Costing/API/schema targeted tests pass; `./scripts/verify_kferp.sh backend` passes in full. Local PostgreSQL 16 migration ran twice with gross/missing/whole-percent/fixed-add and malformed JSON samples: second run changed 0 rows and frozen price 88.500000 stayed unchanged.
  - GREEN frontend/build: `node --test src/lib/product-settings.test.js` passed 161/161; `npm run build` passed (401 modules, existing large-chunk warning only). Full frontend verifier remains at the same six unrelated failures reproduced on a clean `origin/develop` baseline; PR-539 adds no frontend failure.
  - Manual/review/acceptance: root/docs requirements and acceptance are mirrored; `OP_MANUAL_COSTING.md`, PR-539 acceptance evidence and requirement seeds are updated; full Go support contracts and final review pass. Development API/UI/browser/audit smoke is green.
- Deployment: feature `15d63614`, behavior merge `8e241ff9`, deploy-gate fix `db27ab6c`, and final deployed `origin/develop=c1e767231364a86d885723ff25c23087ec3ec720`; development app backup `/opt/stacks/erp/orderapp.backup.deploy-20260718144532`. The first build attempt stopped before container replacement because the PR-539 support test read short-lived `ACTIVE_REQUIREMENTS.md` outside the Docker context; the minimal fix removed only that transient-file assertion, then container-internal `go test ./...`, Vue build, miniapp build and restart passed. `erp_orderapp` is up, PostgreSQL is healthy, unauthenticated `/app/` returns 303, authenticated Vue/requirement/pricing APIs return 200, raw database pricing rules are markup-only, and the read-only trial returns cost 100 + markup 80 = pre-tax/final 180 with actual gross margin 44.44%. Live Chrome rendered the markup-only list and right editor drawer; template-name and new-template entry points open the drawer, Esc closes it and restores focus, console errors are zero. Development smoke template id 13 was created then immediately deactivated; `/api/audit` contains two `product_pricing_rule/save_product_pricing_rule` rows and raw operation logs contain the matching POST/PUT rows. Production was not deployed, written or switched.
- Last update: 2026-07-18 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh` returned PR-539; placeholder recorded with apply_patch to preserve workspace editing rules.

### PR-538-MATERIAL-COST-UNIT-LOSS
- Branch: codex/material-cost-unit-loss-20260716
- Owner/session: Codex / 2026-07-17
- Status: development deployed; 榛巧拼配 V004 data repair and authenticated live API acceptance complete; visual browser smoke blocked by the development certificate; awaiting Van review
- Scope: 物料库存单位与成本计价单位分离；重量物料成本统一按元/kg，价格试算展示真实成本单位；新建生产 BOM 不再隐式默认 20% 整体损耗，原料损耗与整体预期损耗同时存在时明确警告；修复开发环境榛巧拼配为仅保留 20% 原料损耗。
- DEV:
  - DEV-538-MATERIAL-COST-UNIT：物料档案/API/数据库新增锁定的成本计价单位，历史重量物料回填 kg，计件物料回填库存单位，采购价和相关录入界面显示元/成本单位。
  - DEV-538-BOM-DEFAULT-LOSS：新生产 BOM 默认整体预期损耗为 0（yield_rate=1），不再生成隐藏的 80% 产出率；历史显式双损耗仍按既有连续放大口径兼容。
  - DEV-538-TRIAL-COST-LOSS-CLARITY：标准制造成本试算使用物料成本计价单位；双损耗时返回明确警告，开发环境榛巧拼配修复后验证物料成本80.50、工序2.04、标准制造成本82.54。
  - DEV-538-DOCS-DEPLOY：同步物料/成本手册、需求与验收证据，合并 develop 并部署开发环境。
- Verifier:
  - RED: materials repository/API did not compile because `CostUnit` was absent; schema/source contracts lacked `cost_unit`; costing SQL still read `m.unit`; BOM default test found `yieldRate := 0.8`; combined-loss warning and materials UI contracts failed.
  - GREEN backend: `go test ./...` passed, including materials schema/normalization/lock/API, BOM default `yield_rate=1`, costing `cost_unit`, combined-loss warning and exact 榛巧 calculation `80.50 + 2.04 = 82.54`.
  - GREEN frontend/build: `node --test src/lib/materials-ui.test.js` passed 12/12; Vue/Vite build passed (401 modules, existing large-chunk warning only). Independent review follow-up limits legacy purchase orders and batch-cost adjustment to weight materials so discrete units cannot form `qty_g + 元/个` records.
  - GREEN workflow: `go test ./internal/interfaces/http/support -run TestDev538MaterialCostUnitLossContracts -count=1`, `scripts/verify_kferp.sh changed`, and `git diff --check` passed.
  - API/live: the original screenshot captured V003 as `cost_unit=g`, material `100.64`, operation `2.04`, base `102.68`. After code deployment and before data repair, authenticated V003 trial still returned `102.68` for compatibility, but displayed `cost_unit=kg` and returned the combined-loss warning. Audited repair published V004/1400 with overall loss 0, material loss 20% and route 4, then bound product 658 to it; the default trial now returns material `80.50`, operation `2.04`, standard manufacturing `82.54`, with three `cost_unit=kg` rows.
  - Manual: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`.
  - Review/acceptance: `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-07-16-material-cost-unit-loss.md`.
- Deployment: feature `9e5a8c48`, merged/deployed development `05badaa3`; development DB backup `/opt/stacks/erp/backups/kferp-dev-before-pr538-20260717-112234.dump` and app backup `/opt/stacks/erp/orderapp.backup.deploy-20260717112508`; Docker full Go suite, Vue, miniapp and containers green. Chrome and in-app Browser both reject `https://dev.erp.qacoohee.com/vue-shell?view=productPriceManagement` with `ERR_CERT_AUTHORITY_INVALID`, so no unsafe bypass or screenshot was taken. Production was not deployed, written or switched.
- Last update: 2026-07-17 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh --claim MATERIAL-COST-UNIT-LOSS` hit the known macOS awk multiline-string error; PR-538 was reserved manually after the script reported it as next id.

### PR-537-KMM-PRICING-ORDER-COMPAT
- Branch: codex/kmm-pricing-order-fix-20260715
- Owner/session: Codex / 2026-07-15
- Status: development deployed; KMM data import and API/order/finance acceptance complete; awaiting Van review
- Scope: 修复 PR-415 后挂耳已进入通用 commercial 商品价格表、但录单仍强制读取旧 drip 发布类型的回归；保留旧 drip 快照只读兼容，并为 KMM BOM/阶梯售价开发环境配置提供可验证录单链路。
- DEV:
  - DEV-537-DRIP-COMMERCIAL-ORDER：挂耳派生袋/盒 SKU 按通用 commercial 平铺价格行录单，新价格表优先。
  - DEV-537-LEGACY-DRIP-FALLBACK：找不到新 commercial 价格时，只读回退旧 drip 发布快照，不新增旧挂耳模板。
  - DEV-537-KMM-DATA-ACCEPTANCE：开发环境备份后逐条导入 KMM 物料、BOM、价格计算模板、阶梯模板和发布价格表，并验证熟豆/挂耳录单与财务收入快照。
- Verifier:
  - RED backend: focused tests failed because derived drip SKUs were excluded from commercial order tiers, order save forced `list_type=drip`, and custom bag/box price units became `lb`.
  - RED frontend: `node --test src/lib/order-entry.test.js` failed because `productBeanListType({product_kind:'drip_bag'})` returned `drip` instead of `commercial`.
  - GREEN backend: `go test ./internal/infrastructure/postgres/orderbeans ./internal/infrastructure/postgres/sales ./internal/infrastructure/postgres/customerportal ./internal/infrastructure/postgres/customerfulfillment -count=1` passed. Sales uses item-level commercial snapshots first and legacy drip only when no applicable commercial publication exists; the shared portal helper keeps the historical drip mapping.
  - GREEN frontend: `node --test src/lib/order-entry.test.js` passed 83/83, including derived bag/box min/max quantities, price units, default box selection and 100g/10-bag payload metadata.
  - GREEN full Go: `go test ./...` passed.
  - Frontend baseline: `node --test src/lib/*.test.js` passed 683/689; the same six pre-existing workspace-context failures remain (`vue shell remounts...`, customer portal account refresh, current view context, BOM customer context, customer workspace menu, routed workspace mode). PR-537 focused tests are all green and introduce no new failure.
  - GREEN build: `npm run build` passed (401 modules; existing large-chunk warning only).
  - GREEN support/manual: `go test ./internal/interfaces/http/support -run TestDev537KMMCommercialOrderContracts -count=1` passed; manual and acceptance evidence are under `orderapp-remote/docs`.
  - Follow-up RED 2026-07-16: backend contracts first exposed commercial publications merging the same SKU across history, `customer_resale` entering ERP resolvers, legal-range misses falling through to the last tier, and explicit box-tier misses falling back to bag tiers; frontend contracts exposed the same below/above/gap guessing and box fallback. The old PR-339 support contract also failed after the strict message replaced its obsolete `低于最低梯度` marker.
  - Follow-up GREEN 2026-07-16: `go test ./internal/infrastructure/postgres/orderbeans -count=1`, `go test ./internal/infrastructure/postgres/sales -count=1`, the related PostgreSQL/HTTP/support package set, `go test ./...`, and both PR-339/PR-537 support contracts passed. Commercial history now resolves newest-first per derived SKU `product_id`, newest blank coverage blocks older prices, and every ERP resolver is restricted to `factory_supply`.
  - Follow-up GREEN frontend 2026-07-16: `node --test src/lib/order-entry.test.js` passed 86/86; `node --test src/lib/*.test.js` passed 686/692 with the same six pre-existing workspace-context failures and no PR-537 regression; `npm run build` passed (401 modules, existing large-chunk warning only).
  - Follow-up review GREEN 2026-07-16: additional RED contracts reproduced green order-form `customer_resale` leakage, top-level `price_rows`/derived `sku_id` omission, flat weight-bound projection, stale drip/draft price state, and blank/invalid/zero/negative manual-price bypass. The minimal fix makes valid `sku_id` authoritative over parent `product_id`, prefers valid flat rows without duplicating mirrored nested tiers, reprices hydrated non-manual rows, and rejects every non-positive or invalid manual price in both HTTP mapping and repository. Target Go/HTTP/support tests, frontend 86/86, full `go test ./...`, `npm run build`, and `git diff --check` passed.
  - Derived quote-unit RED/GREEN 2026-07-16: real development trial exposed `盒（10袋）` retaining the per-bag BOM cost. `TestPricingRuleTrialScalesPerUnitCostsForDerivedBoxQuoteUnit` failed at `1.34/1.10/0.24` versus `13.40/11.00/2.40`, then passed after non-mass unit conversion was applied; existing 227g and bag conversions stayed green and `go test ./... -count=1` passed.
  - Behavior-code deploy GREEN: pricing/order behavior commit `ef72910221c38bf73189346285eb0bc8a9ba96ca` was deployed by `./deploy_orderapp.sh development`; Docker `go test ./...`, Vue build, miniapp typecheck/build and container startup passed. Previous app backup: `/opt/stacks/erp/orderapp.backup.deploy-20260716012948`. The final evidence/status commit is deployed separately and its exact develop commit/backup is recorded in the delivery report and deployment log, avoiding describing this behavior commit as the final deployment tip.
  - KMM data GREEN: pre-apply database backup `/opt/stacks/erp/backups/kferp-dev-kmm-preapply-20260716010537.dump`, SHA256 `67416924cd041380131ee6992607bcc6b2f59fa457199487894e2229ba3119a8`, validated by `pg_restore -l`. Import created/reused 56 published BOM versions and bindings, one Pricing Rule, four tier templates and official `factory_supply` publication `90 / V3.0.18` with 996 price rows for 240 SKU items. Post-deploy dry-run completed with 2 preflight successes, 107 skips, 0 failures and 0 planned writes.
  - Live API GREEN: SKU-887 quantity 50 was rejected with `缺少商品价格表价格` and no order row. `SO-20260715-0001` used SKU-884 ×5 at 189.77, SKU-670 ×100 at 3.43 and SKU-671 ×10 at 36.30, total 1654.85; every line froze publication 90 / `V3.0.18`, tier/unit conversion and BOM source. Finance showed order revenue 1654.85 and COGS 0 before production consumption; official void returned finance to 0 while preserving create/void audit records.
- Deployment: behavior code deployed at `ef72910221c38bf73189346285eb0bc8a9ba96ca`; final evidence/status commit is deployed after integration and verified through the requirement API; production not deployed or written
- Last update: 2026-07-16 Asia/Shanghai

### PR-536-PRODUCT-INDUSTRY-TEMPLATE-ONLY
- Branch: codex/product-industry-template-only-20260714
- Owner/session: Codex / 2026-07-14
- Status: deployed to development; awaiting Van acceptance
- Scope: 商品行业字段只允许来自商品明确引用的行业字段模板；清除无模板和模板外历史字段，停止旧 `roast_level` / `special_attrs_json` 自动生成商品行业字段。
- DEV:
  - DEV-536-FRONTEND-TEMPLATE-PROJECTION：商品列表抽屉模板切换和保存只投影当前行业字段模板。
  - DEV-536-BACKEND-TEMPLATE-CONSTRAINT：应用服务无模板时先清空字段，仓储为直接调用方重复防御并校验所选模板成员；复制商品不制造孤立字段。
  - DEV-536-LEGACY-FIELD-CLEANUP：停止旧属性字段回填并幂等清理无模板孤儿和模板外字段。
  - DEV-536-DOCS-ACCEPTANCE：同步商品行业字段需求验收操作手册和交付证据。
- Verifier:
  - RED frontend: `node --test src/lib/product-settings.test.js` 的新增断言先后暴露无模板仍保留字段、仅显示名错误匹配、旧异步请求覆盖当前商品/模板投影。
  - RED backend: `go test ./internal/application/catalog ./internal/interfaces/http/catalog ./internal/infrastructure/postgres/catalog -count=1` 的新增断言先后暴露模板 ID 为 0 仍接收字段、复制商品制造孤立字段、旧字段回填和清理缺口。
  - RED support: `go test ./internal/interfaces/http/support -run TestDev536ProductIndustryTemplateOnlyContracts -count=1` 退出码 1，缺少手册标记 `取消行业字段模板会清空商品行业字段`。
  - RED support follow-up: 强化六条 PR/DEV/REV 状态、当前复制边界和双手册证据合同后，同一命令退出码 1，暴露 `DEV-536-DOCS-ACCEPTANCE` 缺少 `OP_MANUAL_COSTING.md` 证据。
  - RED support K20 follow-up: 增加 K20 历史口径覆盖及模板字段删除/改名后即时清理合同后，同一命令退出码 1，暴露 `docs/REQUIREMENTS.md` 缺少该当前口径。
  - RED concurrency: 模板保存与商品生产配置保存并发时，商品保存可能先读取旧模板定义，并在模板事务清理完成后仍成功回写已删除的旧字段键。
  - GREEN frontend: `node --test src/lib/product-settings.test.js` passed 159/159.
  - GREEN application/API/repository: `go test ./internal/application/catalog -count=1`; `go test ./internal/interfaces/http/catalog -count=1`; `go test ./internal/infrastructure/postgres/catalog -count=1` passed.
  - GREEN cleanup SQL: disposable LOCAL PostgreSQL matrix passed first run, second-run idempotence, orphan/no-template/template-external cleanup and first-boot missing-template-table safety; development and production were not touched.
  - GREEN support: focused PR-536 contract and `go test ./internal/interfaces/http/support -count=1` passed；PR-409 支持测试不再绑定仓储内部 Go 返回字面量，`fields` 的非 nil 空切片和 HTTP `[]` 语义由应用、API、仓储行为测试负责；合同固定 K20 已被 K78 / PR-536 覆盖，模板字段删除/改名后只即时清理当前商品配置，不改历史业务快照。
  - GREEN concurrency: `SaveIndustryTemplate` 在同一事务内按新定义立即清理引用商品的模板外字段，并在审计元数据记录 `removed_product_field_count`；`SaveProductProductionConfig` 在读取字段定义前使用 `FOR SHARE`，与模板写锁串行化。一次性 LOCAL PostgreSQL 的 catalog 与 manufacturing 完整测试通过，真实验证商品保存等待模板锁，并在模板提交后拒绝 `old-key`；development 和 production 未触碰。
  - GREEN Task 7 after `ccfb36cf`: `go test ./...` passed；frontend `node --test src/lib/product-settings.test.js` passed 159/159；`npm run build` passed with only the existing Vite chunk-size warning；`scripts/verify_kferp.sh changed` exited 0；`git diff --check` passed。
  - GREEN development deploy: `./deploy_orderapp.sh development` deployed `origin/develop=207436b9d1dc1066f8afb9bb35e07d2b0ebe0c4a`; Docker build `go test ./...`, Vue build, miniapp typecheck/build passed. `erp_orderapp`/`erp_postgres` running, internal authenticated product settings/requirements/Vue shell returned 200, and PR-536 is exposed by the requirement API. Development cleanup changed orphan/no-template/template-external/total field counts from `0/799/6/811` to `0/0/0/6`; 498 production configs returned no `fields:null` (`492` empty arrays, `6` non-empty). `dev.erp.qacoohee.com` remained HTTP `000` because only `erp_prod_caddy` owns the public entrypoint; production Caddy/stack was not switched or deployed.
  - Manual: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`.
  - Review/acceptance: `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-07-14-product-industry-template-only.md`.
- Deployment: development deployed at `207436b9d1dc1066f8afb9bb35e07d2b0ebe0c4a`; database backup `/opt/stacks/erp/backups/kferp-dev-pr536-industry-fields-predeploy-20260715121952.dump`; previous app backup `/opt/stacks/erp/orderapp.backup.deploy-20260715122139`; production not deployed
- Last update: 2026-07-15 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh --claim` 命中已知 macOS awk 多行字符串错误；按脚本给出的下一个编号手工登记 PR-536。清理只删除 `product_production_config_fields`，保留行业字段模板、`products.roast_level`、`products.special_attrs_json` 和历史业务快照。编辑模板并删除或改名字段后，保存模板立即清理引用商品当前配置中的模板外字段；不改历史订单、工单或价格表快照。当前仍为 PR review、REV todo、K78 未验收；开发环境已部署并完成服务器/API/数据库烟测，生产环境未部署。

### PR-535-REMOVE-OBSOLETE-COST-PARAMETERS
- Branch: codex/cost-parameters-pricing-tabs-20260712
- Owner/session: Codex / 2026-07-12
- Status: merged to develop/main; development and production deployed and smoke verified
- Scope: 删除已经过时的成本参数设置：商品价格管理不再显示成本参数 Tab，商品价格表不再显示参数设置/快捷抽屉，旧 `costingSettings` 页面和对应 Vue 组件、前端 helper 一并删除。
- DEV:
  - DEV-535-REMOVE-COST-PARAMETER-UI：删除商品价格管理、商品价格表和旧直达页的全部成本参数维护入口及前端实现。
  - DEV-535-COMPAT-DOCS-DEPLOY：保留底层历史参数数据/API 兼容，更新手册验收，覆盖 develop 并重新部署开发环境。
- Verifier:
  - RED frontend: obsolete-cost-parameters contract 0/3 passed；商品价格、商品价格表、旧路由和组件均仍存在。
  - GREEN frontend: `node --test src/lib/obsolete-cost-parameters.test.js src/lib/settings-entry-consolidation.test.js src/lib/product-settings.test.js` passed 160/160.
  - Pricing boundary: compared with pre-PR-535 commit `cab7b5b2`; `ProductSettingsView.vue` net diff only removes `CostingSettingsPanel` markup/import/style. Pricing Rule list, trial, create, edit, copy, deactivate and save logic are unchanged.
  - Support: PR-535/PR-531/DEV-271 source contracts passed.
  - Build: Vue/Vite production build passed; 401 modules transformed after obsolete UI removal.
  - Full frontend: 695/701 passed with the same six workspace-context baseline failures and no new failure.
  - `scripts/verify_kferp.sh changed` and `git diff --check` passed.
  - Development deploy: `origin/develop=1d988ca8a653a0465ed8c81742aaa39e5e9752dd`; Docker build gate `go test ./...` passed; backup `/opt/stacks/erp/orderapp.backup.deploy-20260713000119`.
  - Server smoke: `erp_orderapp` running, `erp_postgres` healthy; authenticated product price management shell and requirement API returned 200; PR-535 marker and Pricing Rule list/trial/form source markers present; cost parameter UI/route markers absent; recent error lines 0.
  - Browser limitation: development hostname currently stops at `ERR_CERT_AUTHORITY_INVALID`; no certificate warning bypass was used. Server-side authenticated page/API and deployed-source smoke provide the deployment evidence.
  - Production deploy: `origin/main=57f01fed48e74e3c88df45a8aa6a30c17061c5dd`; Docker build gate `go test ./...` passed; backup `/opt/stacks/erp-production/orderapp.backup.deploy-20260713002103`.
  - Production smoke: `erp_prod_orderapp` running, `erp_prod_postgres` healthy, production Caddy owns public 443; unauthenticated app returned 401 and authenticated product price management returned 200. Deployed source retains Pricing Rule list/trial/form markers and contains no obsolete cost-parameter UI/route markers; recent error lines 0.
  - Production browser: 商品价格管理显示价格计算模板、价格试算和新建价格计算模板且不显示成本参数；商品价格表没有参数设置按钮或快速成本参数区域；console errors 0.
- Last update: 2026-07-13 Asia/Shanghai
- Notes: 不删除数据库中的历史参数值，也不改变旧成本记录或后台兼容 API；删除的是所有用户可操作入口和已无用途的前端实现。

### PR-534-PRODUCT-GENERIC-GROUP-TEMPLATE-OPTIONS
- Branch: codex/product-group-template-options-prod-20260712
- Owner/session: Codex / 2026-07-12
- Status: merged to develop/main; development and production deployed and smoke verified
- Scope: 修复独立分组模板保存后没有旧用途绑定时，商品档案和商品价格表把该通用模板过滤掉的问题；保留带明确其他用途的历史专用模板隔离规则。
- DEV:
  - DEV-534-GENERIC-TEMPLATE-COMPAT：`businessGroupRowsForUsage` 在用途筛选时同时接纳没有任何启用用途绑定的通用模板。
  - DEV-534-REGRESSION-DEPLOY：补回归测试，合并 develop/main，并部署开发与生产环境。
- Verifier:
  - Production reproduction: `商品-咖啡豆` 模板 active、含 2 个分类，但 `business_group_usages` 为空；商品档案严格要求 `product_catalog`，因此模板候选为空。
  - RED: `node --test src/lib/business-grouping.test.js` 5/6 passed；缺少旧用途绑定的通用模板未进入商品模板候选。
  - GREEN targeted: `business-grouping.test.js` + `product-settings.test.js` passed 159/159.
  - GREEN broader: support package, `scripts/verify_kferp.sh backend`, frontend build and `scripts/verify_kferp.sh changed` passed. Full frontend 696/702 passed with the same six workspace-context baseline failures and no new failure.
  - Integration: feature/develop commit `eca87ee6a341b5b800cf2c8dd5e3118ca25b3b90`; production main merge commit `65eaf66694ff64992c2e693eed831272bb233fad`.
  - Development deployment: `origin/develop=eca87ee6a341b5b800cf2c8dd5e3118ca25b3b90`; backup `/opt/stacks/erp/orderapp.backup.deploy-20260712224356`; productMaster、product-settings、PR-534 API and recent-error smoke passed.
  - Production deployment: `origin/main=65eaf66694ff64992c2e693eed831272bb233fad`; backup `/opt/stacks/erp-production/orderapp.backup.deploy-20260712225746`; containers healthy, productMaster HTTP 200 and recent error lines 0.
  - Production browser: 商品档案“选择分组模板”包含并选中 `商品-咖啡豆`；`金色山脉` 显示为 1 个商品、4 个规格 SKU；控制台错误 0。
  - Manual impact: 无；恢复现有“分组模板可供商品档案选择”流程，不新增字段或步骤。
  - Review/acceptance: `orderapp-remote/docs/acceptance/2026-07-12-product-generic-group-template-options.md`.
- Last update: 2026-07-12 Asia/Shanghai
- Notes: 不修改生产模板或商品归类数据，不为模板补写用途；前端兼容新版通用模板语义。部署后的代码与数据验收均完成。

### PR-533-PRODUCTION-FLOW-PAGE
- Branch: codex/production-flow-page-20260712
- Owner/session: Codex / 2026-07-12
- Status: merged to develop; development deployed and smoke verified
- Scope: 生产管理新增生产流程页面，用 Tab 集中生产计划、生产工单、工序卡、生产质检、生产验收；五项从侧栏和生产顶部导航独立入口移除；生产手册移动到生产管理菜单最底部。
- DEV:
  - DEV-533-PRODUCTION-FLOW-TABS：新增生产流程五 Tab 页面，并复用现有 Vue 功能组件。
  - DEV-533-NAVIGATION-CONSOLIDATION：侧栏和生产顶部导航收敛为生产流程，生产手册排在生产管理末尾。
  - DEV-533-LEGACY-ROUTE-COMPAT：保留五项旧直达路由、页面能力和既有数据/API。
  - DEV-533-DOCS-DEPLOY：同步权限、审计、需求验收和生产手册，合并 develop 并部署 development。
- Verifier:
  - RED: `node --test src/lib/production-flow-page.test.js` 0/5 passed：生产流程页面/路由缺失，五项仍是独立菜单，生产顶部导航未收敛，嵌入页面会重复显示模块导航。
  - GREEN targeted: production flow/menu/top-nav/plan/work-order/quality tests passed 83/83; authz and support contract tests passed; `npm run build` passed.
  - Browser regression guard: 首次开发环境验收发现嵌入生产计划会把地址栏回写为旧 `producePlan`；新增 RED 合同后修复为嵌入模式保留 `productionFlow`，相关测试 44/44 和前端构建通过。
  - GREEN broader: `scripts/verify_kferp.sh changed`, `scripts/verify_kferp.sh backend`, support package and `git diff --check` passed.
  - Full frontend baseline: 695/701 passed; the same six workspace-context contract failures remain unchanged from clean `origin/develop`.
  - Manual: `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`.
  - Review/acceptance: `orderapp-remote/docs/acceptance/2026-07-12-production-flow-page.md`.
- Deployment: application commit `ab04691e15c2e077796628c19cd741845e06ae53` merged to `develop` and deployed with `./deploy_orderapp.sh development`; backup `/opt/stacks/erp/orderapp.backup.deploy-20260712165510`. `erp_orderapp` up、`erp_postgres` healthy；生产流程、旧生产计划、旧生产验收和 PR-533 API 返回 200，recent error lines 0。浏览器确认生产管理只显示一个生产流程入口，五个 Tab 可切换并读取既有数据，生产手册位于菜单最后，生产顶部导航已收敛，地址稳定保留 `view=productionFlow`，console errors 0。
- Last update: 2026-07-12 Asia/Shanghai
- Notes: 本需求只整合入口和页面容器，不修改计划、工单、工序卡、质检或验收的业务规则；旧路由继续兼容。

### PR-532-PRODUCTION-SYSTEM-MENU-CONSOLIDATION
- Branch: codex/production-system-menu-consolidation-20260712
- Owner/session: Codex / 2026-07-12
- Status: merged to develop; development deployed and smoke verified
- Scope: 系统设置从设置栏移动到系统栏；生产管理新增生产配置三 Tab，归并工艺路线、工序、工位/设备；移除生产成本的常规菜单和顶部切换入口；生产计划/开始生产改名为生产计划。
- DEV:
  - DEV-532-SYSTEM-SETTINGS-MENU：系统设置归入系统栏。
  - DEV-532-PRODUCTION-CONFIG-TABS：新增生产配置页面并组合三项制造主数据。
  - DEV-532-PRODUCTION-MENU-CLEANUP：移除生产成本常规入口并精简生产计划名称，保留旧路由和数据/API 兼容。
  - DEV-532-DOCS-DEPLOY：同步权限、需求、验收和操作手册，合并 develop 并部署 development。
- Verifier:
  - RED: `node --test src/lib/production-system-menu-consolidation.test.js` 0/5 passed：系统设置仍在设置栏，生产配置页面/路由缺失，三个制造主档和生产成本仍是独立菜单，生产计划仍使用旧名称。
  - GREEN targeted: production menu/config/workstation/process tests passed 34/34; authz and support contract tests passed; `npm run build` passed.
  - GREEN broader: `scripts/verify_kferp.sh changed`, `scripts/verify_kferp.sh backend`, support package and `git diff --check` passed.
  - Full frontend baseline: 669/675 passed; the same six workspace-context contract failures remain unchanged from clean `origin/develop`.
  - Manual: `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/OP_MANUAL_SETTINGS_AUDIT.md`.
  - Review/acceptance: `orderapp-remote/docs/acceptance/2026-07-12-production-system-menu-consolidation.md`.
- Deployment: application commit `1559f1f8322c8f8f05fa5e3258c3c310d5f5ce47` merged to `develop` and deployed with `./deploy_orderapp.sh development`; backup `/opt/stacks/erp/orderapp.backup.deploy-20260712160355`. `erp_orderapp` up、`erp_postgres` healthy；生产配置、系统设置、旧生产成本路由和 PR-532 API 返回 200，recent error lines 0。浏览器确认系统设置只在系统栏，生产配置三个 Tab 均可切换并读取既有数据，生产菜单显示生产计划且无三个独立配置或生产成本入口，生产顶部切换条无成本入口。
- Last update: 2026-07-12 Asia/Shanghai
- Notes: 本需求删除的是常规导航入口，不删除生产成本记录、API 或工单追溯中的上下文查看能力；旧制造主档和生产成本直达路由继续兼容。

### PR-531-SETTINGS-ENTRY-CONSOLIDATION
- Branch: codex/settings-entry-consolidation-20260712
- Owner/session: Codex / 2026-07-12
- Status: merged to develop; development deployed and smoke verified
- Scope: 公章设置并入公司设置；代加工模板设置从主菜单删除；成本参数设置曾并入商品价格管理，后续由 PR-535 直接移除。保留历史数据/API。
- DEV:
  - DEV-531-COMPANY-SEAL-SETTINGS：公司设置组合共享公章资产设置。
  - DEV-531-COSTING-SETTINGS-IN-PRICE-MANAGEMENT：商品价格管理组合成本参数设置。
  - DEV-531-REMOVE-OUTSOURCE-MENU：主菜单移除代加工模板和独立成本参数入口，保留历史直达路由。
  - DEV-531-AUDIT-DOCS-DEPLOY：更新审计归属、需求验收和手册，合并 develop 并部署 development。
- Verifier:
  - RED: `node --test src/lib/settings-entry-consolidation.test.js` 3/4 failed：旧菜单仍显示成本参数与代加工模板，公司设置未组合公章，商品价格管理未组合成本参数。
  - GREEN targeted: settings-entry/menu/product tests passed 172/172; support package and audit contract tests passed; `npm run build` passed.
  - GREEN broader: `scripts/verify_kferp.sh changed`, `scripts/verify_kferp.sh backend` and `git diff --check` passed.
  - Full frontend baseline: 664/670 passed; the six workspace-context contract failures are the unchanged baseline already reproduced on clean `origin/develop` for PR-530.
  - Manual: `orderapp-remote/docs/OP_MANUAL_SETTINGS_AUDIT.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`.
- Review/acceptance: `orderapp-remote/docs/acceptance/2026-07-12-settings-entry-consolidation.md`.
- Deployment: application commit `25563b1dcc9b5e7bad23663b23d8e900b134375a` merged to `develop` and deployed with `./deploy_orderapp.sh development`; backup `/opt/stacks/erp/orderapp.backup.deploy-20260712150950`. `erp_orderapp` up、`erp_postgres` healthy；公司设置、商品价格管理和 PR-531 API 返回 200，recent error lines 0。浏览器确认公司设置同页显示公章且无无效关闭按钮，商品价格管理同页显示成本参数和价格计算模板，主菜单无独立成本参数或代加工模板入口。
- Last update: 2026-07-12 Asia/Shanghai
- Notes: 本需求整理入口与页面组合，不删除代加工模板数据/API；旧 `outsourceSettings` 地址继续兼容，`costingSettings` 已由 PR-535 移除。

### PR-530-BUSINESS-SETTINGS-IA
- Branch: codex/business-settings-ia-20260712
- Owner/session: Codex / 2026-07-12
- Status: merged to develop; development deployed and smoke verified
- Scope: 左侧 `商品与配方` 改名为 `商品`；新增 `业务设置` 页面，以 Tab 集中销售单设置、物流设置、发货人设置、分组模板和全局单位字典；通知设置进入系统设置 Tab；设备产能配置从主菜单删除。
- DEV:
  - DEV-530-PRODUCT-MENU-RENAME：商品一级菜单改名且保留商品档案、价格管理和价格表入口。
  - DEV-530-BUSINESS-SETTINGS-TABS：新增业务设置五 Tab 页面并从主菜单移除五个分散入口。
  - DEV-530-SYSTEM-NOTIFICATION-TAB：系统设置增加通知设置 Tab，并把全局单位字典迁到业务设置。
  - DEV-530-MENU-CLEANUP-COMPAT：删除设备产能主菜单入口，保留既有设置直达路由以兼容历史链接。
  - DEV-530-DOCS-DEPLOY：同步需求、验收和操作手册，合并 develop 并部署 development。
- Verifier:
  - RED: `node --test src/lib/business-settings-ia.test.js` 4/4 failed：旧商品菜单名、业务设置页面和全局单位组件缺失，App 未注册业务设置路由。
  - GREEN targeted: business settings/menu/group/product/BOM/material/manual frontend tests passed 230/230; `npm run build` passed.
  - GREEN backend/support: `go test ./internal/interfaces/http/support -count=1`, `scripts/verify_kferp.sh changed`, `scripts/verify_kferp.sh backend` and `git diff --check` passed.
  - Full frontend baseline: 681/687 passed; the same six workspace-context contract failures reproduce unchanged on clean `origin/develop` (`dde51bc1`).
  - Manual: `orderapp-remote/docs/OP_MANUAL_SETTINGS_AUDIT.md`
  - Review/acceptance: `orderapp-remote/docs/acceptance/2026-07-12-business-settings-ia.md`
- Deployment: application commit `f5b4421e06095c82a6d150fe9af94bda68e9c317` merged to `develop` and deployed with `./deploy_orderapp.sh development`; backup `/opt/stacks/erp/orderapp.backup.deploy-20260712143617`. `erp_orderapp` up、`erp_postgres` healthy；开发地址未认证返回 303，认证业务设置、系统设置、auth/me 和 PR API 返回 200，PR-530 marker 存在，recent error lines 0。浏览器确认 `商品`、业务设置五个 Tab、系统设置通知 Tab 正常，主菜单无分散子设置和设备产能配置，console errors 0。
- Last update: 2026-07-12 Asia/Shanghai
- Notes: 本次只整理入口和页面组合，不删除设备产能数据/API；历史设置路由继续可访问。

### PR-529-GROUP-TEMPLATE-CATEGORY-DELETE
- Branch: codex/group-template-category-delete-20260712
- Owner/session: Codex / 2026-07-12
- Status: merged to develop; development deployed and smoke verified
- Scope: 分组模板的大类、小类统一使用删除，不提供分类启用/停用；删除小类时删除该分类，删除大类时递归删除其全部小类，所有引用受影响分类的商品、BOM、仓库、物料等业务对象自动回到当前模板的 `未分类`。
- DEV:
  - DEV-529-CATEGORY-DELETE-UI：大类和小类提供明确删除入口、影响提示和删除结果，移除分类启用开关及停用文案。
  - DEV-529-CATEGORY-DELETE-REPOSITORY：事务内递归定位分类树，把引用归类改为 `group_item_id=0` 后物理删除分类行，并写操作日志。
  - DEV-529-DOCS-DEPLOY：同步需求、验收、操作手册，合并 develop 并部署 development。
- Verifier:
  - RED frontend: `node --test src/lib/group-template-category-delete.test.js` 因页面仍包含 `确认停用分类`、分类启用开关且小类无删除入口失败。
  - RED repository: `go test ./internal/infrastructure/postgres/catalog -run TestDeleteBusinessGroupItemPhysicallyDeletesTreeAndUncategorizesAssignments -count=1` 因仓储仍使用 `active=false` 且缺少物理删除失败。
  - RED support: `go test ./internal/interfaces/http/support -run TestDev529GroupTemplateCategory -count=1` 因 PR/DEV/文档和删除合同标记缺失失败。
  - GREEN frontend: `node --test src/lib/group-template-category-delete.test.js src/lib/group-settings-separation.test.js src/lib/business-grouping.test.js src/lib/product-settings.test.js src/lib/bom.test.js src/lib/materials-ui.test.js` passed 189/189.
  - GREEN repository/API: catalog application, handler, PostgreSQL repository and support packages passed; `TestDeleteBusinessGroupItemPhysicallyDeletesTreeAndUncategorizesAssignments` confirms physical delete plus assignment fallback.
  - GREEN build/backend: `npm run build`, `scripts/verify_kferp.sh changed`, `scripts/verify_kferp.sh backend` and `git diff --check` passed.
  - Manual: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`
  - Review/acceptance: `orderapp-remote/docs/acceptance/2026-07-12-group-template-category-delete.md`
- Deployment: application commit `2ad8c14c3d1435461ed446cf20c367bd2b95f621` merged to `develop` and deployed with `./deploy_orderapp.sh development`; backup `/opt/stacks/erp/orderapp.backup.deploy-20260712135112`. Containers healthy; unauthenticated dev app returned 303, authenticated group/requirement APIs returned 200, PR-529 marker present, recent error lines 0. Real API/database smoke passed small-category delete, recursive primary-category delete, three assignment fallbacks to `group_item_id=0`, two audit rows, and complete test-data cleanup. Browser showed delete actions for both levels, no activation checkbox or enable/deactivate text, console errors 0.
- Last update: 2026-07-12 Asia/Shanghai
- Notes: 不删除业务对象、不改变库存、BOM、价格表快照或历史单据；只删除当前分类主数据并把实时归类关系回到未分类。

### PR-528-SEPARATE-GROUP-TEMPLATE-SYSTEM-SETTINGS
- Branch: codex/separate-group-template-system-settings-20260711
- Owner/session: Codex / 2026-07-11
- Status: verifying
- Scope: 分组模板与系统设置拆成两个独立 Vue 页面；分组模板只维护模板和大类/小类，系统设置只维护全局系统配置与单位字典。
- DEV:
  - DEV-528-INDEPENDENT-VIEWS：新增独立分组模板页面并从系统设置移除分组模板界面、状态与 API。
  - DEV-528-ROUTE-COMPATIBILITY：主路由 `groupTemplates` 和旧兼容路由 `groupManagement` 指向分组模板页，`uiSettings` 只指向系统设置页。
  - DEV-528-DOCS-DEPLOY：更新需求、验收、设置手册，并依次部署 development 和 production。
- Verifier:
  - RED: `node --test src/lib/group-settings-separation.test.js` 因缺少 `GroupTemplatesView.vue` 失败；support 文档契约因缺少 PR-528 标记失败。
  - GREEN frontend: 分离契约及关联测试通过 196/196；`npm run build` 通过。
  - GREEN support: `go test ./internal/interfaces/http/support -count=1` 通过，旧 PR-440/453/455/506/513 契约已迁移到独立页面口径。
  - GREEN repository: `scripts/verify_kferp.sh changed` 与 `git diff --check` 通过。
  - API: 复用现有 `/api/business-groups*` 与 `/api/ui-settings`，不修改 API 合约。
  - Browser: 待 development / production 部署后只读验证三个路由。
  - Manual: `orderapp-remote/docs/OP_MANUAL_SETTINGS_AUDIT.md`
  - Review/acceptance: `orderapp-remote/docs/acceptance/2026-07-11-group-template-system-settings-separation.md`
- Deployment: requested for development and production; local verification complete, awaiting integration.
- Last update: 2026-07-11 Asia/Shanghai
- Notes: 不改变分组模板数据、商品/BOM/仓库归类关系或历史路由可访问性。

### PR-527-REMOVE-INDUSTRY-CALCULATION-PREVIEW
- Branch: codex/remove-industry-calculation-preview-20260711
- Owner/session: Codex / 2026-07-11
- Status: verified; ready for integration and deployment
- Scope: 删除 `设置 → 行业设置 → 行业字段模板` 编辑页中的独立“计算预览”区域，包括业务预设、计算输入、预览按钮和结果展示；保留模板名称、状态、说明、字段定义、新增字段、保存与停用流程。
- DEV:
  - DEV-527-REMOVE-PREVIEW-UI：删除计算预览面板、业务预设、计算输入、前端预览请求和专用样式。
  - DEV-527-PRESERVE-TEMPLATE-EDITOR：保留行业字段模板列表、字段定义、新增字段、保存与停用流程。
- Verifier:
  - RED: `node --test src/lib/industry-field-templates.test.js` 因页面仍包含 `calculator-panel` 失败。
  - GREEN targeted: `node --test src/lib/industry-field-templates.test.js` passed 1/1。
  - GREEN support: `go test ./internal/interfaces/http/support -run 'TestDev527|TestDev480To484' -count=1` passed.
  - GREEN backend/support: `scripts/verify_kferp.sh backend` passed, including full Go suite and support contracts.
  - GREEN frontend/build: `npm run build` passed; `scripts/verify_kferp.sh changed` passed; `git diff --check` passed.
  - Manual: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`
  - Review/acceptance: `orderapp-remote/docs/acceptance/2026-07-11-remove-industry-calculation-preview.md`
- Deployment: requested for development and production; pending integration.
- Last update: 2026-07-11 Asia/Shanghai
- Notes: 本次只移除页面入口，不修改行业字段模板 API、已有模板数据或历史兼容计算接口。

### PR-526-PRODUCT-MASTER-PARENT-SKU-LIST
- Branch: codex/product-master-group-spec-skus-20260711
- Owner/session: Codex / 2026-07-11
- Status: merged to develop; not deployed
- Scope: 商品档案列表只按父商品展示；销售规格模板派生的子 SKU 收进父商品行内的规格明细，不再作为同级商品占用列表、分页和批量选择。搜索子 SKU 名称、规格或编号仍返回父商品。
- DEV:
  - DEV-526-PARENT-ROW-GROUPING：按 `parent_product_id` 聚合商品档案列表，只保留父商品为主行并附带有效子 SKU。
  - DEV-526-INLINE-SKU-DETAIL：父商品名称下提供可展开规格 SKU 明细，可点击具体子 SKU 进入原配置抽屉。
  - DEV-526-SEARCH-PAGINATION：分页、统计和批量选择按父商品计算；搜索覆盖子 SKU 名称、规格和编号。
- Verifier:
  - RED: `node --test src/lib/product-settings.test.js` 因缺少 `productArchiveRowsWithSkus` 导出失败。
  - GREEN targeted: `node --test src/lib/product-settings.test.js` passed 153/153。
  - GREEN support/API contract: `go test ./internal/interfaces/http/support -count=1` passed.
  - GREEN frontend/build: `node --test src/lib/product-settings.test.js` passed 153/153; `npm run build` passed; `scripts/verify_kferp.sh changed` passed.
  - Full frontend baseline: `scripts/verify_kferp.sh frontend-tests` returned 675/681 with 6 pre-existing customer-workspace contract failures; the same affected test set fails on clean `origin/develop` commit `69a742df`.
  - Browser reproduction: production page rendered 5 peer rows: 金色山脉、100g袋装、227g袋装、Kg、磅. Fixed browser result not run because deployment was not requested.
  - Manual: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`
  - Review/acceptance: `orderapp-remote/docs/acceptance/2026-07-11-product-master-parent-sku-list.md`
- Integration: feature commit `b46e18d4`; merge verified with targeted frontend 153/153, support tests, frontend build and `scripts/verify_kferp.sh changed`.
- Deployment: not requested; production browser remains on the pre-fix build.
- Last update: 2026-07-11 Asia/Shanghai merged to develop
- Notes: 不修改产品/SKU 数据模型和 API；后端继续以子 SKU 作为库存、价格、BOM 和订单对象。

### PR-525-ORDERLIST-CUSTOMER-TYPE-REFINEMENT
- Branch: codex/orderlist-customer-type-review-20260711
- Owner/session: Codex / 2026-07-11
- Status: merged to develop; final workbook generated; development deployed and smoke verified
- Scope: 按历史 Excel 备注列重新提炼客户身份和客户类型：备注为空时按收件人生成零售客户；备注中包含客户名称时以备注客户为主体，同一主体只有一个收件地址判定批发客户，存在多个收件地址判定渠道客户。保留最近手机号、历史号码、收件地址样本和判定依据，重新生成客户导入审核表，不写正式客户表。
- DEV:
  - DEV-525-REMARK-CUSTOMER-IDENTITY：清理备注业务后缀，提取批发/渠道客户主体；备注为空时从收件信息提取零售客户，并隔离两类身份范围。
  - DEV-525-CUSTOMER-TYPE-INFERENCE：按备注主体的规范收件地址数量判定 wholesale/channel，并与 retail 明确隔离。
  - DEV-525-CUSTOMER-REVIEW-WORKBOOK：客户审核 Sheet 增加推断客户类型、类型依据、收件地址数、地址样本和备注证据。
- Verifier:
  - RED: 备注客户/零售收件人/地址类型和导出字段测试先失败；真实数据首轮渲染暴露包装、标签、发货等操作备注误识别后新增样例测试并修复
  - Unit: `go test ./internal/migration/orderliststaging ./cmd/orderlist-staging ./internal/interfaces/http/support -count=1`
  - API/integration: 真实 18 个月数据重跑得到 1,121 个候选（retail 604 / wholesale 451 / channel 66）；生产客户表只读复核仍为 6
  - Frontend/build: artifact_tool inspect 确认 12 Sheets；公式错误 0；全部工作表及客户审核字段区/类型证据区渲染通过
  - Manual: `orderapp-remote/docs/OP_MANUAL_ORDERLIST_STAGING.md`
  - Review/acceptance: `orderapp-remote/docs/acceptance/2026-07-11-orderlist-customer-type-refinement.md`
- Deployment: merged application commit `40bcd37f4d14d6c8a57e03ecadddf89fb81f1c1e`; development deployed with backup `/opt/stacks/erp/orderapp.backup.deploy-20260711180222`. Smoke: development containers running, unauthenticated dev shell 303, authenticated shell 200, requirement API exposes PR-525, source/workbook markers present, recent app errors none. No formal customer import; production customer count remains 6.
- Last update: 2026-07-11 Asia/Shanghai postdeploy verified
- Notes: 客户类型为历史数据推断结果，正式导入前仍需人工审核。

### PR-524-ORDERLIST-CUSTOMER-IMPORT-REVIEW
- Branch: codex/orderlist-customer-review-20260711
- Owner/session: Codex / 2026-07-11
- Status: merged to develop; customer review workbook generated; development deployed and smoke verified
- Scope: 在 PR-523 历史销售清洗结果上再次提炼客户；可靠识别为同一客户且存在多个手机号时使用最近订单记录中的有效号码，保留全部历史号码和合并证据；生成包含 KFerp 客户新增/更新 API 全字段的 `客户导入审核` Sheet，供人工审核后再正式导入。本需求不写正式客户表。
- DEV:
  - DEV-524-CUSTOMER-IDENTITY：按生产 ERP 匹配、开发 ERP 匹配和可靠规范名称聚合跨号码客户，短姓名/泛称不自动跨号码合并。
  - DEV-524-LATEST-PHONE：按订单日期、工作表月份和物理行位置选择最近有效号码，保留历史号码、日期和来源订单证据。
  - DEV-524-ERP-FIELD-CONTRACT：读取生产 ERP 客户及客户类型、来源、订单类型、负责人和能力模板选项，生成完整客户字段候选。
  - DEV-524-REVIEW-WORKBOOK：在现有审核工作簿新增 `客户导入审核` Sheet 和 CSV，并完成渲染与公式错误检查。
- Verifier:
  - RED: 新增跨号码、最近号码、生产 ERP 全字段和审核 Sheet 测试后因缺少 `BuildCustomerImportRows/CustomerImportRow/客户导入审核` 失败；无手机号误合并、收货人标签残留、空日期较新工作表和唯一来源误猜测试均先失败。
  - Unit: `go test ./internal/migration/orderliststaging ./cmd/orderlist-staging ./internal/interfaces/http/support -count=1` passed
  - API/integration: 只读导出生产 ERP 6 个客户及客户类型/来源/订单类型/负责人选项；重跑后正式客户数仍为 6，零写入
  - Frontend/build: artifact_tool inspect 确认 12 Sheets、`客户导入审核` 38 列；公式错误 0；字段区和历史证据区渲染通过
  - Manual: `orderapp-remote/docs/OP_MANUAL_ORDERLIST_STAGING.md`
  - Review/acceptance: `orderapp-remote/docs/acceptance/2026-07-11-orderlist-customer-import-review.md`
- Deployment: merged application commit `f579a88c208dd38858ccba17ff454dd540ab2b23`; development deployed with backup `/opt/stacks/erp/orderapp.backup.deploy-20260711124818`. Smoke: dev shell 200, requirement API 200 with PR-524, manual/source markers present, recent app errors none. No formal customer import; production customer count remains 6.
- Last update: 2026-07-11 Asia/Shanghai
- Notes: 源数据、生产客户只读快照和生成的含个人信息工作簿仅保存在受保护的 git 外目录。

### PR-523-ORDERLIST-STAGING-CLEANUP
- Branch: codex/orderlist-staging-20260710
- Owner/session: Codex / 2026-07-10
- Status: merged to develop; production isolated staging database loaded; development deployed and smoke verified
- Scope: 清洗 `/data/orderlist.xlsx` 中 2025-01 至 2026-06 的月度咖啡销售记录；按 `工作表名 + A列有效序号` 建立稳定来源键，重复序号追加一位后缀；规范客户、父商品、SKU、订单与订单明细，并写入生产 PostgreSQL 实例的独立临时库 `kferp_orderlist_staging`。正式 `nocodb` 业务表保持零写入。
- DEV:
  - DEV-523-ORDERLIST-ETL：解析多版本月度表头、稳定来源键、客户手机号归并、商品/SKU和订单字段清洗。
  - DEV-523-STAGING-DATABASE：提供独立临时库DDL、幂等装载、修订记录和正式库隔离校验。
  - DEV-523-REVIEW-WORKBOOK：生成包含汇总、序号映射、客户、商品/SKU、订单、明细和问题清单的审核工作簿。
  - DEV-523-DOCS-ACCEPTANCE：同步需求、验收记录和临时库操作手册。
- Verifier:
  - Unit: `go test ./internal/migration/orderliststaging -count=1`
  - API/integration: staging PostgreSQL schema/load/reload/count queries; production `nocodb` before/after row-count comparison
  - Workbook: artifact_tool inspect, formula-error scan, and render pass for every review sheet
  - Manual: `orderapp-remote/docs/OP_MANUAL_ORDERLIST_STAGING.md`
  - Review/acceptance: `orderapp-remote/docs/acceptance/2026-07-10-orderlist-staging-cleanup.md`
- Deployment: production isolated staging database loaded without application restart; development deployed from origin/develop `0ae2c0d887ec2f65042928ac087fda00a6e7b7f1`, backup `/opt/stacks/erp/orderapp.backup.deploy-20260711001530`; login=200, req_product=200 with PR-523, manual present. No production application deployment.
- Last update: 2026-07-11 Asia/Shanghai merged/deployed/smoke verified
- Notes: Source workbook and generated PII-bearing artifacts must remain outside git.

### PR-522-PRODUCTION-CUSTOMER-ASSETS-SCHEMA
- Branch: codex/customer-assets-schema-20260710
- Owner/session: Codex / 2026-07-10
- Status: merged to develop/main and deployed to production; smoke verified.
- Scope: 新环境启动时由 customer PostgreSQL 模块幂等创建 `customer_assets` 及客户索引；初始化顺序固定为 core customers -> customer assets -> customer portal，避免新增客户写入成功后因详情回读缺表返回 500。
- Verifier:
  - Reproduction: production customer create/detail returned `relation p2rms15pepb5ciz.customer_assets does not exist` while development already had the historical table.
  - RED: targeted customer/appmain tests failed with `undefined: EnsureSchema` and missing `Name: "customer"` schema step.
  - Production repair: idempotent `CREATE TABLE IF NOT EXISTS ... customer_assets` and index completed; authenticated `GET /app/api/customers/4` returned 200 with `assets: []`.
  - GREEN targeted: `go test ./internal/infrastructure/postgres/customer ./internal/appmain -run 'TestCustomer(SchemaDefinesCustomerAssets|EnsureSchemaCreatesCustomerAssets)|TestSchemaSetupInitializesCoreCustomerAndCompanyDependenciesInOrder' -count=1 -v` passed, with the DB-backed test skipped locally when no test DSN was configured.
  - GREEN touched: `go test ./internal/infrastructure/postgres/customer ./internal/interfaces/http/customer ./internal/appmain -count=1` passed; `git diff --check` passed.
- Deployment: merged/pushed to `origin/develop=041d0c95e2e148fed3e4fb2c6aee274d3965ef29` and `origin/main=041d0c95e2e148fed3e4fb2c6aee274d3965ef29`; production deployed with backup `/opt/stacks/erp-production/orderapp.backup.deploy-20260710170031`. Smoke verified `erp_prod_orderapp` running, `customer_assets` present, authenticated customer detail IDs 2/3/4 all return 200 with empty assets, WeChat miniapp variables remain injected, and recent logs contain no missing-relation error.
- Last update: 2026-07-10 Asia/Shanghai postdeploy verified

### PR-521-MINIAPP-PRODUCTION-LOGIN
- Branch: codex/miniapp-production-login-20260710
- Owner/session: Codex / 2026-07-10
- Status: production login incident diagnosed; deployment env injection fix verified; production customer-data baseline pending.
- Scope: 小程序生产构建固定请求 `https://erp.qacoohee.com/app`；部署脚本必须把目标环境 `.env` 的 `WECHAT_MINI_APP_ID/WECHAT_MINI_APP_SECRET` 注入 orderapp，避免生产快捷登录返回 `mini login disabled`。生产客户账号和门户绑定必须来自生产库，不跨环境实时读取开发库。
- Verifier:
  - Reproduction: production `POST /app/api/mini/login` returned `503 {"error":"mini login disabled"}`; production container lacked both WeChat variables although `/opt/stacks/erp-production/.env` contained the keys.
  - Data diagnosis: production had 0 channel-customer accounts, 0 ERP customer bindings and 0 portal profiles; development had 13 active channel-customer accounts, 17 ERP bindings and 18 portal profiles.
  - RED: `go test ./internal/interfaces/http/support -run TestDeployScriptTargetsIsolatedReleaseBranchesAndVueShell -count=1 -v` failed because `deploy_orderapp.sh` did not inject the WeChat variables.
  - GREEN: the same targeted test passed after adding the runtime Compose environment mapping; `git diff --check` passed.
- Deployment: pending integration into `develop/main`, production orderapp recreate, API smoke, and an explicit production customer-data baseline decision.
- Last update: 2026-07-10 Asia/Shanghai diagnosed

### PR-520-INVENTORY-UNIT-LOCK
- Branch: codex/lock-inventory-unit-after-create-20260706
- Owner/session: Codex / 2026-07-06
- Status: implemented on feature branch; verification in progress.
- Scope: 物料档案库存单位和销售规格模板库存单位一经保存不可修改；新建时可从全局单位字典选择，编辑已有记录时 UI 只读展示，后端拒绝绕过前端提交的库存单位变化。单位选错时创建新物料档案或新销售规格模板并通过库存调整、入库或商品引用切换迁移，不回改历史库存、BOM、价格表、订单、工单和库存流水。
- DEV:
  - DEV-520-MATERIAL-INVENTORY-UNIT-LOCK：物料档案详情锁定库存单位，更新接口和仓储层拒绝 `materials.unit` 变更，其他基础字段仍可正常保存并写操作日志。
  - DEV-520-SALES-SPEC-TEMPLATE-INVENTORY-UNIT-LOCK：销售规格模板锁定 `inventory_unit`，已有模板保存时保留原库存单位，仓储层拒绝修改库存单位。
  - DEV-520-UI-DOCS-ACCEPTANCE：物料档案和销售规格模板页面增加只读提示，同步需求、验收、库存物料手册、成本手册和验收证据。
- Verifier:
  - RED: `go test ./internal/infrastructure/postgres/catalog -run TestProductUnitTemplateInventoryUnitIsLockedAfterCreate -count=1` failed before the template inventory-unit lock marker/helper existed.
  - RED: `go test ./internal/infrastructure/postgres/materials -run TestMaterialInventoryUnitIsLockedAfterCreate -count=1` failed before the material inventory-unit lock helper existed.
  - RED: `node --test src/lib/materials-ui.test.js src/lib/product-settings.test.js` failed before frontend lock markers and disabled selects existed.
  - GREEN targeted: `go test ./internal/infrastructure/postgres/materials ./internal/infrastructure/postgres/catalog -run 'TestMaterialInventoryUnitIsLockedAfterCreate|TestProductUnitTemplateInventoryUnitIsLockedAfterCreate' -count=1` passed.
  - GREEN materials API: `go test ./internal/interfaces/http/materials -run 'TestMaterialsAPIUpdateAllowsBaseFieldsAndWritesAudit|TestMaterialsAPIUpdateRejectsInventoryUnitChange|TestMaterialsAPIUpdateAllowsOmittedInventoryUnit|TestMaterialsAPIUpdateRejectsInlineStockChange' -count=1` passed.
  - GREEN touched backend: `go test ./internal/infrastructure/postgres/materials ./internal/interfaces/http/materials ./internal/infrastructure/postgres/catalog ./internal/interfaces/http/catalog ./internal/application/catalog -count=1` passed.
  - GREEN frontend targeted: `node --test src/lib/materials-ui.test.js src/lib/product-settings.test.js` passed.
  - GREEN frontend/build: first `npm run build` failed because fresh worktree lacked `vite`; `npm ci` succeeded, then `npm run build` passed with the existing Vite large-chunk warning.
  - GREEN review: `scripts/verify_kferp.sh changed` and `git diff --check` passed.
- Deployment: pending merge and development deploy decision.
- Last update: 2026-07-06 Asia/Shanghai verified

### PR-519-PRODUCTION-PLAN-SPLIT-DEMAND-GAP
- Branch: codex/produce-plan-split-demand-gap-20260705
- Owner/session: Codex / 2026-07-05
- Status: implemented on feature branch; verification and development deployment in progress.
- Scope: 生产计划 `工序产能拆分` 抽屉顶部展示 `产能安排总览` 和 `用料需求差距`，按计划行 planned_g 对比当前拆分已安排产量，用颜色区分 matched/short/over/missing；新增只读 preview API，不改变拆分保存和提交工单覆盖校验。
- DEV:
  - DEV-519-SPLIT-PREVIEW-API：新增 `POST /api/production-plans/:id/operation-splits/preview`，复用保存拆分 payload 计算 coverage/material preview，不写库、不写操作日志。
  - DEV-519-SPLIT-PREVIEW-CALCULATION：预览复用后端产能快照和 BOM 用料聚合；多工序同一计划行按最小工序覆盖量折算物料，避免重复叠加。
  - DEV-519-SPLIT-PREVIEW-UI：生产计划拆分抽屉显示总览、工序覆盖和用料差距；拆分行变化 250ms debounce 请求 preview，并丢弃过期响应。
  - DEV-519-DOCS-ACCEPTANCE：同步需求、验收、生产手册和 acceptance evidence。
- Verifier:
  - RED: `go test ./internal/application/production -run TestPreviewProductionPlanOperationSplitsIsReadOnlyAndRequiresPositiveQuantity -count=1` failed before service preview types/method existed.
  - RED: `go test ./internal/interfaces/http/production -run TestProductionPlanOperationSplitPreviewAPIReturnsDemandGapWithoutSaving -count=1` failed before preview API DTO/route existed.
  - RED: `go test ./internal/infrastructure/postgres/production -run TestPreviewProductionPlanOperationSplits -count=1` failed before repository preview calculation existed.
  - RED: `node --test src/lib/produce-plan.test.js` failed before preview endpoint/status helpers and UI markers existed.
  - GREEN targeted: `go test ./internal/application/production ./internal/interfaces/http/production ./internal/infrastructure/postgres/production -run 'TestPreviewProductionPlanOperationSplits|TestProductionPlanOperationSplitPreviewAPIReturnsDemandGapWithoutSaving' -count=1` passed.
  - GREEN frontend targeted: `node --test src/lib/produce-plan.test.js` passed.
  - GREEN full touched backend/support: `go test ./internal/application/production ./internal/interfaces/http/production ./internal/infrastructure/postgres/production ./internal/interfaces/http/support -count=1` passed.
  - GREEN frontend/build: `node --test src/lib/produce-plan.test.js` passed with 38 tests; `npm run build` passed with the existing Vite large-chunk warning.
  - GREEN review: `scripts/verify_kferp.sh changed` and `git diff --check` passed.
- Deployment: pending verification, merge to develop, and development deploy.
- Last update: 2026-07-05 Asia/Shanghai verified predeploy

### PR-518-MULTI-CAPACITY-OPERATION-COST
- Branch: codex/multi-capacity-operation-cost-20260703
- Owner/session: Codex / 2026-07-03
- Status: merged to develop and deployed to development; smoke verified.
- Scope: 一个工序可以有多个候选工序单位成本，但价格/BOM 成本不能自动猜；工位产能档作为候选成本能力，工艺路线工序显式选择 `标准成本产能档`，发布 BOM 版本时冻结工序成本快照，商品价格管理和商品价格表读取 BOM 冻结快照。
- DEV:
  - DEV-518-WORKSTATION-CAPACITY-CANDIDATE-COST：工位产能档展示候选单位成本，仍只作为候选成本能力。
  - DEV-518-ROUTE-STANDARD-COST-CAPACITY：工艺路线工序保存并校验 `standard_cost_capacity_id`，候选只来自启用工位、工位适用当前工序和启用产能档。
  - DEV-518-BOM-OPERATION-COST-SNAPSHOT：发布 BOM 版本时冻结工序、工位、产能档、小时费率、标准分钟、标准批量和折算后的 `元/库存单位` 工序成本快照。
  - DEV-518-PRICING-BOM-SNAPSHOT-COST：商品价格管理试算读取 BOM 工序成本快照；缺少快照时返回警告，商品价格表发布拦截。
  - DEV-518-DOCS-ACCEPTANCE：同步需求、验收、生产/成本手册、PR/DEV/API/REV 种子和验收证据。
- Verifier:
  - RED: `go test ./internal/application/manufacturing ./internal/infrastructure/postgres/manufacturing ./internal/infrastructure/postgres/bom ./internal/infrastructure/postgres/costing -count=1` failed before implementation because route save cleared `standard_cost_capacity_id`, BOM lacked operation cost snapshot storage, and costing still did not read BOM operation snapshots.
  - RED: `go test ./internal/application/costing -run TestPublishBeanListBlocksMissingBomOperationCostSnapshot -count=1` failed before publish guard because price list publish allowed rows with `bom_operation_snapshot_missing`.
  - GREEN targeted: `go test ./internal/application/manufacturing ./internal/infrastructure/postgres/manufacturing ./internal/infrastructure/postgres/bom ./internal/infrastructure/postgres/costing -count=1` passed.
  - GREEN targeted: `go test ./internal/application/costing -run 'TestPublishBeanListBlocksMissingBomOperationCostSnapshot|TestPublishBeanListDoesNotBlockRetiredStandardCostDefaultCapacityWarning' -count=1` passed.
  - GREEN targeted: `go test ./internal/application/costing ./internal/interfaces/http/costing ./internal/infrastructure/postgres/costing -count=1` passed.
  - GREEN frontend targeted: `node --test src/lib/process-routes.test.js src/lib/product-settings.test.js` passed.
  - GREEN support contracts: `go test ./internal/interfaces/http/support -run 'TestDev515StandardManufacturingCostPricingContracts|TestDev517OperationStandardCostMasterContracts|TestDev518MultiCapacityOperationCostContracts' -count=1` passed.
  - GREEN full touched backend/support: `go test ./internal/application/manufacturing ./internal/interfaces/http/manufacturing ./internal/infrastructure/postgres/manufacturing ./internal/application/bom ./internal/interfaces/http/bom ./internal/infrastructure/postgres/bom ./internal/application/costing ./internal/interfaces/http/costing ./internal/infrastructure/postgres/costing ./internal/interfaces/http/support -count=1` passed.
  - GREEN frontend/build: `node --test src/lib/process-routes.test.js src/lib/product-settings.test.js` passed with 157 tests; first `npm run build` failed because fresh worktree lacked `vite`, then `npm ci` succeeded and `npm run build` passed with existing large-chunk warning.
  - GREEN review: `scripts/verify_kferp.sh changed` and `git diff --check` passed.
- Deployment: merged/pushed to `origin/develop=47b4075dda3ac9971d07cd731d63af9d860bb1db`; deployment script completed on development stack with backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260703223502`; smoke verified `erp_orderapp` running, unauthenticated `/app/` GET 303, authenticated `/app/vue-shell?view=processTemplates` GET 200, `/api/req/product` exposes `PR-518-MULTI-CAPACITY-OPERATION-COST`, `/api/req/dev` exposes `DEV-518-*`, and server source contains `production_bom_version_operation_costs` / `standard_cost_capacity_id`.
- Last update: 2026-07-03 Asia/Shanghai postdeploy

### PR-517-OPERATION-STANDARD-COST-MASTER
- Branch: codex/operation-cost-master-20260702
- Owner/session: Codex / 2026-07-02
- Status: merged to develop and deployed to development.
- Scope: 用户调整 PR-516 口径：工序列表的每个工序直接维护 `标准工序成本（元/库存单位）`；工位/设备统一维护 `适用工序`；工位产能只维护标准批量、单位、标准分钟和状态；工艺路线不再设置 `标准成本默认产能`，只维护工序顺序、损耗记录和质检项。
- DEV:
  - DEV-517-OPERATION-STANDARD-COST-MASTER：`manufacturing_operations.standard_operation_cost` 支持 API/DB/审计和 Vue 工序列表维护，价格试算按工序主数据读取标准工序成本。
  - DEV-517-WORKSTATION-APPLICABLE-OPERATIONS：新增 `manufacturing_workstation_operations`，工位/设备维护适用工序；工位产能保存忽略旧 `applicable_operation_ids`，列表可继承工位适用工序供生产计划自动拆分兼容使用。
  - DEV-517-ROUTE-CAPACITY-REMOVAL：工艺路线页面移除 `标准成本默认产能` 和工位产能查询；后端保存路线时清空旧 `standard_cost_capacity_id`，不再按产能多候选警告或阻断价格表发布。
  - DEV-517-PRICING-STANDARD-OPERATION-COST：商品价格管理试算明细把工序成本来源显示为 `工序列表`，`per_inventory_unit` 成本按试算单位换算，发布价格表不再检查路线默认产能警告。
  - DEV-517-DOCS-ACCEPTANCE：同步需求、验收、生产/成本手册、PR/DEV/API/REV 台账和验收证据。
- Verifier:
  - RED: targeted tests failed before correction because PR-516 contract still required route `标准成本默认产能`, costing repository still expected capacity-selection warnings, and workstation capacity owned applicable operations.
  - GREEN targeted: `go test ./internal/application/manufacturing ./internal/interfaces/http/manufacturing ./internal/infrastructure/postgres/manufacturing ./internal/application/costing ./internal/infrastructure/postgres/costing -run 'TestSaveManufacturingOperationKeepsStandardOperationCost|TestSaveManufacturingWorkstationNormalizesApplicableOperationIDs|TestSaveWorkstationCapacityIgnoresApplicableOperationIDs|TestSaveProcessRouteClearsStandardCostDefaultCapacity|TestManufacturingOperationAPISavesStandardOperationCost|TestPricingRuleTrialUsesOperationMasterStandardCost|TestPublishBeanListDoesNotBlockRetiredStandardCostDefaultCapacityWarning|TestPricingRuleTrialDetailsDeriveStandardOperationCostFromOperationMaster|TestPricingRuleTrialDetailsDoNotUseRouteStandardCostDefaultCapacity|TestManufacturingRepositoryKeepsOperationCostAndWorkstationApplicability' -count=1` passed.
  - GREEN targeted frontend: `node --test src/lib/process-routes.test.js src/lib/product-settings.test.js` passed.
  - GREEN full touched backend/support: `go test ./internal/application/manufacturing ./internal/interfaces/http/manufacturing ./internal/infrastructure/postgres/manufacturing ./internal/application/costing ./internal/interfaces/http/costing ./internal/infrastructure/postgres/costing ./internal/interfaces/http/support -count=1` passed.
  - GREEN frontend/build: `node --test src/lib/process-routes.test.js src/lib/product-settings.test.js src/lib/produce-plan.test.js` passed with 192 tests; first `npm run build` failed because fresh worktree lacked `vite`, then `npm ci` succeeded and `npm run build` passed with the existing large-chunk warning.
  - GREEN review: `git diff --check` and `scripts/verify_kferp.sh changed` passed.
- Deployment: development deployed from `origin/develop=639eca596b941979a47974b598f777378f915c77`; server backup `/opt/stacks/erp/orderapp.backup.deploy-20260703130010`; Docker build gate ran `go test ./...` inside the orderapp image and passed; containers `erp_orderapp`, `erp_postgres`, `erp_caddy`, and `erp_docconvert` running; unauthenticated `GET /app/` returned `303`; authenticated `GET /app/vue-shell?view=manufacturingOperations`, `manufacturingWorkstations`, `processRoutes`, and `productPriceManagement` returned `200`; `/app/api/req/product?limit=1000` exposed `PR-517-OPERATION-STANDARD-COST-MASTER`; `/app/api/req/dev?limit=1200` exposed `DEV-517-OPERATION-STANDARD-COST-MASTER`; deployed source contains `standard_operation_cost` and PR-517 route-removal marker.
- Last update: 2026-07-03 Asia/Shanghai
- Notes: PR-516 保留为历史部署记录；当前新业务以 PR-517 为准。

### PR-516-STANDARD-COST-DEFAULT-CAPACITY
- Branch: codex/standard-cost-default-capacity-20260702
- Owner/session: Codex / 2026-07-02
- Status: merged to develop and deployed to development; superseded by PR-517-OPERATION-STANDARD-COST-MASTER.
- Scope: 工艺路线工序显式选择 `标准成本默认产能`，只用于标准制造成本和价格试算；生产计划/工单仍在执行阶段选择真实工位产能和批次。多条启用适用产能未设置默认时，价格试算返回警告，价格表发布拦截不确定成本。
- DEV:
  - DEV-516-ROUTE-STANDARD-CAPACITY：`process_route_operations.standard_cost_capacity_id` 持久化、读取和审计；工艺路线保存校验默认产能存在、启用且适用于当前工序。
  - DEV-516-PRICING-STANDARD-CAPACITY：标准工序成本优先读取路线工序默认产能；唯一匹配产能可自动兜底并标注，多候选未设置默认返回 `请为工艺路线工序设置标准成本默认产能` 并阻断价格表发布。
  - DEV-516-UI-DOCS-ACCEPTANCE：工艺路线页面显示 `标准成本默认产能` 和折算说明；商品价格管理试算明细显示产能来源；同步生产/成本手册、需求和验收证据。
- Verifier:
  - RED: targeted Go/Node tests failed before implementation because route operations lacked `standard_cost_capacity_id`, repository still silently selected the first matching capacity, and route UI lacked `标准成本默认产能`.
  - GREEN Unit/API: `go test ./internal/application/manufacturing ./internal/interfaces/http/manufacturing ./internal/infrastructure/postgres/manufacturing ./internal/application/costing ./internal/interfaces/http/costing ./internal/infrastructure/postgres/costing ./internal/interfaces/http/support -count=1` passed.
  - GREEN Frontend/build: `node --test src/lib/process-routes.test.js src/lib/product-settings.test.js` passed; first `npm run build` failed because fresh worktree lacked `vite`, then `npm ci` succeeded and `npm run build` passed with the existing large-chunk warning.
  - GREEN Review/acceptance: `scripts/verify_kferp.sh changed` and `git diff --check` passed; docs updated in root and `orderapp-remote/docs`, including production/costing manuals and `docs/acceptance/2026-07-02-standard-cost-default-capacity.md`.
- Deployment: development deployed from `origin/develop=0bc7579d53d6b8e4a5f1e378ea118bda6eeaf7fb`; server backup `/opt/stacks/erp/orderapp.backup.deploy-20260702123634`; smoke passed: containers `erp_orderapp`, `erp_postgres`, `erp_caddy`, and `erp_docconvert` running; unauthenticated `GET /app/` returned `303`; authenticated `GET /app/vue-shell?view=processRoutes` and `GET /app/vue-shell?view=productPriceManagement` returned `200`; `/app/api/req/product?limit=800` exposed `PR-516-STANDARD-COST-DEFAULT-CAPACITY`; `/app/api/req/dev?limit=1000` exposed `DEV-516-ROUTE-STANDARD-CAPACITY`; deployed source contains `standard_cost_capacity_id` and `请为工艺路线工序设置标准成本默认产能`.
- Last update: 2026-07-02 Asia/Shanghai
- Notes: 该字段是标准成本模板配置，不代表生产计划实际选择；旧数据不自动回填，只有唯一匹配产能时才允许试算兜底。2026-07-02 后被 PR-517 取代：工序列表维护标准工序成本，工位维护适用工序，工艺路线不再维护默认产能。

### PR-515-STANDARD-MANUFACTURING-COST-PRICING
- Branch: codex/standard-manufacturing-cost-pricing-20260701
- Owner/session: Codex / 2026-07-01
- Status: merged to develop and deployed to development.
- Scope: 价格试算和价格表主流程收敛到标准制造成本：BOM 负责物料成本和原料损耗，工位维护机器/人工/其他小时成本，标准制造成本按 BOM + 工艺路线工序匹配的标准工位产能折算为元/库存单位；价格计算模板只做利润、税率和取整，生产计划/工单的真实产能批次不回写历史价格。
- DEV:
  - DEV-515-STANDARD-MANUFACTURING-COST-API：价格试算返回 `material_unit_cost`、`operation_unit_cost`、`standard_manufacturing_unit_cost`、成本来源和 BOM/工艺/工位成本快照。
  - DEV-515-STANDARD-OPERATION-COST：历史口径为仓储层从工艺路线工序匹配启用的工位产能折算标准工序单位成本；PR-517 后改为直接读取工序列表的 `标准工序成本（元/库存单位）`。
  - DEV-515-PRICING-UI-DOCS：商品价格管理展示标准制造成本来源；价格表不要求产能/批次数；同步成本/生产手册、需求和验收证据。
- Verifier:
  - RED: `go test ./internal/application/costing ./internal/infrastructure/postgres/costing ./internal/interfaces/http/support -run 'TestPricingRuleTrialUsesBomCostTemplateFormula|TestPricingRuleTrialDetailsDeriveStandardOperationCostFromRouteCapacity|TestDev515StandardManufacturingCostPricingContracts' -count=1` failed before implementation with missing standard-cost API fields/repository markers/docs markers; `node --test src/lib/product-settings.test.js` failed before implementation because `标准制造成本` UI marker was absent.
  - GREEN Unit/API: `go test ./internal/application/costing ./internal/interfaces/http/costing ./internal/infrastructure/postgres/costing ./internal/application/production ./internal/interfaces/http/production -count=1` passed; `go test ./internal/interfaces/http/support -run TestDev515StandardManufacturingCostPricingContracts -count=1` passed.
  - GREEN Frontend/build: `node --test src/lib/product-settings.test.js src/lib/process-routes.test.js` passed; first `npm run build` failed because fresh worktree lacked `vite`, then `npm ci` succeeded and `npm run build` passed.
  - GREEN Review/acceptance: `scripts/verify_kferp.sh changed` passed; `git diff --check` passed; Docker build gate ran `go test ./...` inside the orderapp image and passed.
- Deployment: development deployed from `origin/develop=7d1c33dbf109081f137b825cc6330a5d08d86696`; server backup `/opt/stacks/erp/orderapp.backup.deploy-20260702013242`; smoke passed: containers running, authenticated `vue-shell?view=productPriceManagement` returned 200, `/app/api/req/product?limit=700` exposed `PR-515-STANDARD-MANUFACTURING-COST-PRICING`, deployed bundle contains `标准制造成本` and `BOM物料成本`.
- Last update: 2026-07-01 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh --claim` 在 macOS awk 多行字符串处失败，已手工登记同等占位。

### PR-514-WORKSTATION-COST-COMPONENTS
- Branch: codex/route-capacity-boundary-20260701
- Owner/session: Codex / 2026-07-01
- Status: verified, pending merge/deploy.
- Scope: 工位/设备维护机器、人工和其他小时成本；工位产能只维护标准批量、库存单位和标准分钟；工艺路线只维护工序顺序和质检/损耗模板，不选择工位产能。生产计划草稿/未开工工单的工序产能拆分选择工位产能并折算计划工序成本，提交后冻结到工单和工序卡。
- DEV:
  - DEV-514-WORKSTATION-COST-COMPONENTS：工位/设备 API 和 UI 支持 `machine_hourly_cost/labor_hourly_cost/overhead_hourly_cost`，总小时成本由三项相加，写操作日志。
  - DEV-514-CAPACITY-BATCH-TIME-ONLY：工位产能 API 和 UI 不再维护小时费率，只维护标准批量/单位、标准分钟/批和状态；历史 `hourly_rate` 只做兼容兜底。PR-517 后适用工序改由工位/设备统一维护。
  - DEV-514-PLAN-SPLIT-DERIVED-OPERATION-COST：生产计划/未开工工单拆分选择工位产能后按 `小时成本 × 标准分钟/60 × 批次数` 折算计划工序成本；工艺路线保存和新工单路线快照都会清空工位产能和成本字段，价格试算不从路线模板读取工序成本。
  - DEV-514-DOCS-ACCEPTANCE：同步需求、验收、生产/成本手册和开发证据，部署后完成 API/browser smoke。
- Verifier:
  - RED: follow-up tests failed before correction because `ProcessTemplatesView.vue` still exposed `/api/manufacturing-workstation-capacities` / `工位产能`, route save still accepted old capacity/cost payloads, pricing trial still read `process_route_operations.planned_operation_cost`, and production work order route snapshot still queried old route capacity/cost fields.
  - GREEN Unit/API: `go test ./internal/application/manufacturing ./internal/interfaces/http/manufacturing ./internal/infrastructure/postgres/production ./internal/application/production ./internal/interfaces/http/production ./internal/interfaces/http/support ./internal/infrastructure/postgres/costing ./internal/application/costing ./internal/interfaces/http/costing -count=1` passed.
  - GREEN Frontend/build: `node --test src/lib/process-routes.test.js src/lib/product-settings.test.js` passed with 157 tests; `cd orderapp-remote/frontend-vue-shell && npm run build` passed with the existing large-chunk warning.
  - GREEN Review/acceptance: docs corrected in `REQUIREMENTS.md`, `ACCEPTANCE_TESTS.md`, `orderapp-remote/docs/REQUIREMENTS.md`, `orderapp-remote/docs/ACCEPTANCE_TESTS.md`, `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`, `orderapp-remote/docs/OP_MANUAL_COSTING.md`, and related acceptance records; `scripts/verify_kferp.sh changed` and `git diff --check` passed.
- Deployment: pending.
- Last update: 2026-07-01 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh --claim` 在 macOS awk 多行字符串处失败，已手工登记同等占位。

### PR-513-MATERIAL-CLASSIFICATION-TEMPLATE
- Branch: codex/material-classification-template-20260701
- Owner/session: Codex / 2026-07-01
- Status: merged to `develop` and deployed to development.
- Scope: 物料档案分类改用系统分组模板，交互参考商品档案；物料归类写入通用 `business_group_assignments`，不再维护物料页本地分类大类/小类。
- Verifier:
  - RED: `node --test src/lib/materials-ui.test.js` failed before implementation because `MaterialsView.vue` still used local `classification-row`/`增加分类`; `go test ./internal/infrastructure/postgres/catalog -run TestMaterialClassificationMigratesToBusinessGroupAssignments -count=1` failed because legacy material classification migration was missing; `go test ./internal/interfaces/http/support -run TestDev513MaterialClassificationTemplateContracts -count=1` failed before PR/DEV/API/REV markers existed.
  - GREEN Unit/API: `cd orderapp-remote && go test ./internal/infrastructure/postgres/catalog ./internal/interfaces/http/support ./internal/interfaces/http/materials ./internal/application/materials ./internal/infrastructure/postgres/materials -count=1`.
  - GREEN Frontend/build: `cd orderapp-remote/frontend-vue-shell && node --test src/lib/materials-ui.test.js src/lib/business-grouping.test.js`; `scripts/verify_kferp.sh frontend-build` passed with the existing Vite large-chunk warning.
  - GREEN Review/acceptance: `scripts/verify_kferp.sh changed`; `git diff --check`; docs updated in `REQUIREMENTS.md`, `ACCEPTANCE_TESTS.md`, `orderapp-remote/docs/REQUIREMENTS.md`, `orderapp-remote/docs/ACCEPTANCE_TESTS.md`, `OP_MANUAL_INVENTORY_MATERIALS.md`, and `docs/acceptance/2026-07-01-material-classification-template.md`.
- Merge/deploy GREEN: feature branch pushed to `origin/codex/material-classification-template-20260701`; fast-forwarded into `develop` at application commit `579b00dfbae6b9d8f074d38bc0303566d8ed2f1c`; clean deploy clone `/private/tmp/kferp-pr513-develop-deploy-clone-20260701` ran `./deploy_orderapp.sh`; Vue shell build passed with the existing large-chunk warning, miniapp typecheck/build passed with existing npm audit warnings, Docker build ran `go test ./...` successfully, and `erp_orderapp` restarted.
- Development smoke GREEN: containers `erp_orderapp`, `erp_postgres`, `erp_caddy`, and `erp_docconvert` running; authenticated `GET /app/vue-shell?view=materials`, `GET /app/api/business-groups`, and `GET /app/api/business-group-assignments?usage_key=material_catalog&object_key=material` returned `200`; `/app/api/req/product?limit=1000` exposed `PR-513-MATERIAL-CLASSIFICATION-TEMPLATE`; `/app/api/req/dev?limit=1000` exposed `DEV-513-MATERIAL-GROUP-TEMPLATE-UI`; deployed source contains `data-pr513-material-business-groups` and `material_catalog_migrated`; browser smoke confirmed the material archive group-template toolbar is visible, old local category actions are absent, and console error count is `0`.
- Deployment: feature branch pushed and fast-forwarded into `develop`; development stack deployed from clean clone `/private/tmp/kferp-pr513-develop-deploy-clone-20260701` via `./deploy_orderapp.sh`.
- Last update: 2026-07-01 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh --claim` 在 macOS awk 多行字符串处失败，已手工登记同等占位。

### PR-512-PRICING-TRIAL-SOURCE-COST
- Branch: codex/pricing-trial-source-cost
- Owner/session: Codex / 2026-07-01
- Status: merged to `develop` and deployed to development.
- Scope: 商品价格管理价格试算修正来源说明和成本配置：BOM 成本已含原料损耗时不默认二次计算损耗；税额默认读取财务设置全局税率；取整来源显示为价格计算模板；工艺路线只作为路线模板选择，不从路线模板读取或维护计划工序成本。
- DEV:
  - DEV-512-TRIAL-LOSS-TAX-ROUNDING：价格试算按显式临时损耗才计算 `损耗增加`；税率来源按临时覆盖、价格计算模板、财务设置解析；取整来源写入试算结果。
  - DEV-512-TRIAL-PROCESS-ROUTE-COST：价格试算请求/响应支持 `process_route_id`，默认按 BOM 版本/商品生产配置选择工艺路线；路线模板不参与计划工序成本计算。
  - DEV-512-TRIAL-UI-DOCS：商品价格管理试算抽屉更新来源提示和条件瀑布卡片；工艺路线页只维护路线工序模板；同步成本/生产手册和验收文档。
- Verifier:
  - RED: targeted Go failed before implementation because `PricingRuleTrialDefaultTaxRate` / tax and route response fields were missing; targeted frontend tests failed because price trial still used old operation-template semantics.
  - GREEN Unit/API: `go test ./internal/application/costing ./internal/interfaces/http/costing ./internal/infrastructure/postgres/costing ./internal/application/manufacturing ./internal/interfaces/http/manufacturing ./internal/application/production ./internal/interfaces/http/production ./internal/infrastructure/postgres/production -count=1`; `go test ./internal/interfaces/http/support -count=1`.
  - GREEN Frontend/build: `node --test orderapp-remote/frontend-vue-shell/src/lib/product-settings.test.js orderapp-remote/frontend-vue-shell/src/lib/process-routes.test.js`; `cd orderapp-remote/frontend-vue-shell && npm ci`; `npm run build` passed with existing large-chunk warning.
  - GREEN Review/acceptance: `scripts/verify_kferp.sh changed`; `git diff --check`; docs updated in `REQUIREMENTS.md`, `ACCEPTANCE_TESTS.md`, `orderapp-remote/docs/REQUIREMENTS.md`, `orderapp-remote/docs/ACCEPTANCE_TESTS.md`, `OP_MANUAL_COSTING.md`, `OP_MANUAL_PRODUCTION.md`, and `docs/acceptance/2026-07-01-pricing-rule-trial-source-cost.md`.
- Merge/deploy GREEN: feature branch pushed to `origin/codex/pricing-trial-source-cost` and fast-forwarded into `develop` at application commit `5cf74a710b2ed4b3f2502ec665a9a34418ec5250`; clean deploy checkout `/private/tmp/kferp-pr512-develop-deploy-20260701` ran `./deploy_orderapp.sh`; Vue shell build passed with the existing large-chunk warning, miniapp typecheck/build passed with existing npm audit warnings, Docker build ran `go test ./...` successfully, and `erp_orderapp` restarted.
- Development smoke GREEN: containers `erp_orderapp`, `erp_postgres`, `erp_caddy`, and `erp_docconvert` running; unauthenticated `GET /app/vue-shell?view=productPriceManagement` and `GET /app/vue-shell?view=processRoutes` returned `200`; authenticated `GET /app/api/product-settings?limit=1`, `GET /app/api/production-boms?status=all&limit=1`, and `GET /app/api/product-pricing-rules` returned `200`; invalid authenticated `POST /app/api/costing/pricing-rule-trial` returned `400`; `/app/api/req/product?limit=1000` exposed `PR-512-PRICING-RULE-TRIAL-SOURCE-COST`; `/app/api/req/dev?limit=1000` exposed all three `DEV-512` rows; deployed docs/source contain `tax_rate_source` and PR-512 markers.
- Deployment: feature branch pushed and fast-forwarded into `develop`; development stack deployed from clean clone `/private/tmp/kferp-pr512-develop-deploy-20260701` via `./deploy_orderapp.sh`. Backup from successful deploy: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260701125927`.
- Last update: 2026-07-01 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh --claim` 在 macOS awk 多行字符串处失败，已手工登记同等占位。

### PR-511-BOM-MATERIAL-LOSS-BOM-LEVEL
- Branch: codex/bom-material-loss-bom-level-20260630
- Owner/session: Codex / 2026-06-30
- Status: merged to `develop` and deployed to development.
- Scope: 生产 BOM 的 `原料损耗比` 从组件行级控件收敛为 BOM 版本级配置。开启后组件消耗单位只能使用 `比例 %`，版本保存 `production_bom_versions.material_loss_rate`；物料比例组件继续把该版本级损耗率写成运行明细快照供生产、库存和成本使用。
- DEV:
  - DEV-511-BOM-LEVEL-MATERIAL-LOSS：`production_bom_versions.material_loss_rate` 持久化，草稿保存、版本复制、详情 API 和操作日志按版本级损耗率执行；开启损耗后后端拒绝非 `比例 %` 组件。
  - DEV-511-BOM-LEVEL-MATERIAL-LOSS-UI：`BomView.vue` 在版本设置区显示 `原料损耗比` 开关、`损耗比例 %` 输入和 `开启后组件消耗单位只能使用比例 %` 说明，组件行不再展示行级损耗控件。
  - DEV-511-DOCS-ACCEPTANCE：同步需求、验收清单、生产/库存/成本手册、PR/DEV/API/REV 种子和 PR-511 验收记录。
- Verifier:
  - RED: `go test ./internal/application/bom ./internal/infrastructure/postgres/bom -count=1` failed before implementation because version-level `MaterialLossRate` command and persistence markers were missing; `node --test src/lib/bom.test.js` failed because `versionMaterialLossRateEnabled` and ratio-only BOM-level UI were missing.
  - GREEN targeted: `go test ./internal/application/bom ./internal/interfaces/http/bom ./internal/infrastructure/postgres/bom -count=1`; `node --test src/lib/bom.test.js`.
  - GREEN broader: `go test ./internal/application/bom ./internal/interfaces/http/bom ./internal/infrastructure/postgres/bom ./internal/infrastructure/postgres/production ./internal/interfaces/http/production ./internal/application/costing ./internal/infrastructure/postgres/costing ./internal/interfaces/http/costing ./internal/interfaces/http/support -count=1`; `node --test src/lib/bom.test.js src/lib/produce-plan.test.js src/lib/product-settings.test.js`.
  - GREEN build/check: `npm ci`; `npm run build` passed with the existing Vite large-chunk warning; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - Development deploy GREEN: `./deploy_orderapp.sh` from clean clone `/private/tmp/kferp-pr511-develop-merge-deploy-20260630` deployed `origin/develop=7f8086b410b3acfdcf5e9e6e78d454cc80e0f996`; Vue shell build passed with the existing large-chunk warning, miniapp typecheck/build passed with existing npm audit warnings, Docker build ran `go test ./...` successfully, and `erp_orderapp` restarted.
  - Development smoke GREEN: `erp_orderapp`, `erp_postgres`, `erp_caddy`, and `erp_docconvert` running; authenticated `GET /app/vue-shell?view=bom&production_bom_id=5008` returned `200`; authenticated `GET /app/api/production-boms?status=all&limit=1` and `GET /app/api/production-boms/5008` returned `200`; `/app/api/req/product?limit=1000` exposed `PR-511-BOM-MATERIAL-LOSS-BOM-LEVEL`; deployed source and Vue bundle contain `versionMaterialLossRateEnabled` and `开启后组件消耗单位只能使用比例 %`; BOM detail API exposes `material_loss_rate`.
- Manual/docs: `REQUIREMENTS.md`; `ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-06-30-bom-material-loss-bom-level.md`.
- Deployment: feature branch pushed and fast-forwarded into `develop`; development stack deployed from `/private/tmp/kferp-pr511-develop-merge-deploy-20260630` via `./deploy_orderapp.sh` at `origin/develop=7f8086b410b3acfdcf5e9e6e78d454cc80e0f996`. Backup from successful deploy: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260630181502`.
- Last update: 2026-06-30 Asia/Shanghai.

### PR-510-PRICING-RULE-TRIAL-WATERFALL-EXPLANATIONS
- Branch: codex/pricing-rule-trial-waterfall-explanations-20260630
- Owner/session: Codex / 2026-06-30
- Status: merged to `develop` and deployed to development.
- Scope: 商品价格管理价格试算结果区中，`BOM+工序成本`、`其他成本`、`加价增加` 三张瀑布卡片可点击打开只读 `试算说明` 面板；后端返回 `other_cost_details` 和 `profit_explanation` 解释字段；前端展示 BOM 行级用量/单位成本/金额、其他成本来源/设置位置和利润方式/公式。该需求不改变成本公式、单位换算、Pricing Rule 保存结构、商品价格表、订单或发布快照。
- DEV:
  - DEV-510-TRIAL-EXPLANATION-API：`PricingRuleTrialResult` 增加 `other_cost_details` 和 `profit_explanation`，覆盖模板其他成本、临时其他成本覆盖、空其他成本、毛利率、加价率、固定加价和 supplier tier markup。
  - DEV-510-TRIAL-EXPLANATION-UI：`ProductSettingsView.vue` 将 `BOM+工序成本`、`其他成本`、`加价增加` 瀑布卡片改为可点击入口，在瀑布下方展示只读说明面板。
  - DEV-510-DOCS-ACCEPTANCE：同步需求、验收清单、成本手册、PR/DEV/API/REV 种子和 PR-510 验收记录。
- Verifier:
  - RED: `go test ./internal/application/costing -run 'TestPricingRuleTrial' -count=1` and `go test ./internal/interfaces/http/costing -run 'TestPricingRuleTrial' -count=1` failed before implementation because `other_cost_details` / `profit_explanation` were missing; `node --test src/lib/product-settings.test.js` failed before UI markers and explanation panel existed; `go test ./internal/interfaces/http/support -run TestDev510PricingRuleTrialWaterfallExplanationsContracts -count=1` failed before PR-510 docs/seed markers existed.
  - GREEN targeted: `go test ./internal/application/costing -run 'TestPricingRuleTrial' -count=1`; `go test ./internal/interfaces/http/costing -run 'TestPricingRuleTrial' -count=1`; `go test ./internal/interfaces/http/support -run TestDev510PricingRuleTrialWaterfallExplanationsContracts -count=1`; `go test ./internal/application/costing ./internal/interfaces/http/costing ./internal/interfaces/http/support -count=1`; `node --test src/lib/product-settings.test.js`; `scripts/verify_kferp.sh frontend-build`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - Development deploy GREEN: `./deploy_orderapp.sh` from `/private/tmp/kferp-pr508-develop-merge-20260630` deployed `origin/develop=9cc2b0de5cbe06d52209f43d42b29f0b060aa7cf`; Vue shell build passed with the existing large-chunk warning, miniapp typecheck/build passed with existing npm audit warnings, Docker build ran `go test ./...` successfully, and `erp_orderapp` restarted.
  - Development smoke GREEN: `erp_orderapp`, `erp_postgres`, `erp_caddy`, and `erp_docconvert` running; unauthenticated `GET /app/` returned `303`; authenticated `GET /app/vue-shell?view=productPriceManagement` returned `200`; `/app/api/req/product?limit=1000` exposed `PR-510-PRICING-RULE-TRIAL-WATERFALL-EXPLANATIONS`; deployed source and Vue bundle contain `other_cost_details` / `profit_explanation` / `试算说明` markers. Live pricing trial API for `SKU-000573` returned `164.51/kg` and `37.35/袋` BOM costs, with row-level material amount changing from `40.82/kg` to `9.27/袋`. Browser smoke clicked `BOM+工序成本`, `其他成本`, and `加价增加`; all opened readable explanation panels with no console errors, and a `599x752` viewport check found no panel text overflow.
- Manual/docs: `REQUIREMENTS.md`; `ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-06-30-pricing-rule-trial-waterfall-explanations.md`.
- Deployment: feature branch pushed and fast-forwarded into `develop`; development stack deployed from `/private/tmp/kferp-pr508-develop-merge-20260630` via `./deploy_orderapp.sh` at `origin/develop=9cc2b0de5cbe06d52209f43d42b29f0b060aa7cf`. Backup from successful deploy: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260630173352`.
- Last update: 2026-06-30 Asia/Shanghai

### PR-508-BOM-MATERIAL-LOSS-RATIO
- Branch: codex/bom-material-loss-ratio-20260630
- Owner/session: Codex / 2026-06-30
- Status: merged to `develop` and deployed to development.
- Scope: 生产 BOM 的 `组件来源=物料` 且 `消耗单位=比例 %` 明细支持 `原料损耗比`。关闭时损耗为 0，现有 BOM 行行为不变；打开后按 `实际原料需求 = 计划投料基准 / (1 - 原料损耗比) × 配方比例` 计算生产计划、工单、WIP 占用、扣料和 BOM 成本。商品组件和非比例物料行后端强制归零。
- DEV:
  - DEV-508-BOM-MATERIAL-LOSS-DATA：`production_bom_version_items.material_loss_rate` 持久化，BOM 草稿保存/发布/复制/legacy backfill 和详情 API 读写该字段，非物料比例行强制为 0。
  - DEV-508-PRODUCTION-COSTING-MATERIAL-LOSS：生产计划物料快照、工单物料需求、开始生产扣料、WIP 占用/完工消耗和 BOM 成本按 `ratio / (1 - material_loss_rate)` 使用有效比例。
  - DEV-508-BOM-MATERIAL-LOSS-UI-DOCS：`BomView.vue` 在 `比例 %` 行显示 `原料损耗比` 开关、损耗比例输入和折算说明；`合计比例` 文案标明不含原料损耗；同步需求、验收和生产/库存/成本手册。
- Verifier:
  - RED: `go test ./internal/application/bom ./internal/infrastructure/postgres/bom ./internal/infrastructure/postgres/production ./internal/infrastructure/postgres/costing -count=1` failed before implementation because `MaterialLossRate` and loss-adjusted material/cost helpers were missing; `node --test src/lib/bom.test.js` failed because BOM UI/payload did not expose `原料损耗比`.
  - GREEN targeted: `go test ./internal/application/bom ./internal/interfaces/http/bom ./internal/infrastructure/postgres/bom ./internal/infrastructure/postgres/production ./internal/interfaces/http/production ./internal/application/costing ./internal/infrastructure/postgres/costing ./internal/interfaces/http/costing ./internal/interfaces/http/support -count=1`; `node --test src/lib/bom.test.js src/lib/produce-plan.test.js src/lib/product-settings.test.js`.
  - GREEN build/check: `npm ci`; `npm run build` passed with the existing Vite large-chunk warning; `scripts/verify_kferp.sh changed`; `git diff --check`.
- Manual/docs: `REQUIREMENTS.md`; `ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-06-30-bom-material-loss-ratio.md`.
- Deployment: feature branch pushed and fast-forwarded into `develop`; development stack deployed from clean clone `/private/tmp/kferp-pr508-deploy-20260630133636` via `./deploy_orderapp.sh` at `origin/develop=c4641c60d4a5bcce2ff3271c8dc4798a7c62a071`. Backup from successful deploy: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260630133752`. Docker build ran `go test ./...` successfully, Vue shell build passed with the existing large-chunk warning, miniapp typecheck/build passed with existing npm audit warnings, and `erp_orderapp` restarted. Smoke: `erp_orderapp`, `erp_postgres`, `erp_caddy`, and `erp_docconvert` running; authenticated `GET /app/vue-shell?view=bom` returned `200`; authenticated `GET /app/api/production-boms?status=all&limit=1` returned `200`; `/app/api/req/product?limit=1000` exposed `PR-508-BOM-MATERIAL-LOSS-RATIO`; deployed source contains `material_loss_rate`; deployed Vue bundle contains `原料损耗比`.
- Last update: 2026-06-30 Asia/Shanghai

### PR-509-E2E-RAW-MATERIAL-ORDER-PRODUCTION-FLOW
- Branch: codex/e2e-raw-material-order-production-flow-20260630
- Owner/session: Codex goal / 2026-06-30
- Status: merged to `develop` and deployed to development; requirement id bumped from the reserved PR-508 draft to PR-509 because `origin/develop` already owns and deployed `PR-508-BOM-MATERIAL-LOSS-RATIO`.
- Scope: 使用浏览器和 API 走通主链路：原料建档/入库 -> 商品 / SKU 和生产 BOM -> 下单 -> 生产计划 -> 生产工单/工序卡 -> 领料/完工入库 -> 库存、订单和操作日志追溯。过程中发现的阻断必须先复现、再修复、再用 RED/GREEN 和浏览器证据确认。
- DEV:
  - DEV-509-E2E-FLOW-MAP：整理原料、商品、BOM、录单、生产、库存作业和操作日志的页面/API/手册入口。
  - DEV-509-BROWSER-AUDIT：在 ERP 浏览器中使用 PR508 测试数据完成端到端流程，并记录对象 ID、截图/接口证据和阻断点。
  - DEV-509-BLOCKER-FIXES：对浏览器或 API 主链路阻断按最小 TDD 闭环修复。
  - DEV-509-DOCS-ACCEPTANCE：同步需求、验收清单、操作手册、PR/DEV 种子和 PR-509 验收记录。
- Verifier:
  - Baseline backend GREEN: `go test ./internal/interfaces/http/stock ./internal/interfaces/http/materials ./internal/interfaces/http/bom ./internal/interfaces/http/catalog ./internal/interfaces/http/sales ./internal/interfaces/http/production ./internal/application/production ./internal/application/materials ./internal/application/stock -count=1`; `go test ./internal/interfaces/http/support -run 'TestDev50[0-7]|TestOperation|TestAudit' -count=1`.
  - Baseline frontend GREEN: `node --test src/lib/material-receipts.test.js src/lib/materials-ui.test.js src/lib/product-settings.test.js src/lib/bom.test.js src/lib/order-entry.test.js src/lib/produce-plan.test.js src/lib/work-orders.test.js src/lib/produce-running.test.js src/lib/manufacturing-execution.test.js src/lib/production-execution-hub.test.js src/lib/production-workstation.test.js src/lib/production-logs.test.js src/lib/production-costs.test.js src/lib/quality-inspections.test.js src/lib/operation-manuals.test.js` passed 337/337 after `npm ci`.
  - RED docs/seed contract: `go test ./internal/interfaces/http/support -run TestDev509 -count=1 -v` failed before PR-509 markers were added.
  - Merge/rename GREEN: `go test ./internal/interfaces/http/support -run TestDev509 -count=1 -v`; `go test ./internal/interfaces/http/support -count=1`; `go test ./internal/application/bom ./internal/interfaces/http/bom ./internal/infrastructure/postgres/bom ./internal/infrastructure/postgres/production ./internal/interfaces/http/production ./internal/application/costing ./internal/infrastructure/postgres/costing ./internal/interfaces/http/costing -count=1`; `node --test src/lib/bom.test.js src/lib/produce-plan.test.js src/lib/product-settings.test.js`; `git diff --check`.
  - Browser/API E2E GREEN: live ERP browser completed `原料 -> 商品 / SKU -> 生产 BOM -> 下单 -> 生产计划 -> 工单/WIP -> 工序卡 -> 完工入库 -> 成品库存 -> 顺丰发货录单 -> 快递回填 -> 出库单 PDF -> 出库日志 -> 操作日志` on 2026-06-30 Asia/Shanghai. Key objects: material `PR508原料-20260630051716` / receipt `MB-0000000011`; product `PR508商品-20260630051716`, SKUs `SKU-000581/000582/000583`, BOM `BOM-006578 V001`; order `SO-20260630-0001` (`order_id=1555`), plan `PP-0000000058`, work order `WO-PP-0000000058-0000000041` (`work_order_id=36`), job cards `#55/#56`, WIP transfer `MT-0000000020`, finished batch `FP-0000000045`, shipment `SHIP-20260630-0001`, tracking `SFPR508202606300001`, delivery note `V1`.
  - Development deploy GREEN: `./deploy_orderapp.sh` from clean clone `/private/tmp/kferp-pr509-deploy-20260630` deployed `origin/develop=515a73808661aa13127f5470892c1b538420499d`; Vue shell build passed with existing large-chunk warning; miniapp typecheck/build passed with existing npm audit warnings; Docker build ran `go test ./...` successfully and restarted `erp_orderapp`.
  - Development smoke GREEN: containers `erp_orderapp`, `erp_postgres`, `erp_caddy`, and `erp_docconvert` running; unauthenticated `GET /app/` returned `303` to `/app/orders`; `GET /app/vue-shell?view=orders&q=SO-20260630-0001` returned `200`; unauthenticated `GET /app/api/production-boms?status=all&limit=1` returned `200`; deployed server files contain `PR-509-E2E-RAW-MATERIAL-ORDER-PRODUCTION-FLOW`; in-app browser verified order `SO-20260630-0001` still shows `发货：已发货 / 生产：生产完成`; in-app browser verified live `产品需求表` shows both `PR-509-E2E-RAW-MATERIAL-ORDER-PRODUCTION-FLOW` and `PR-508-BOM-MATERIAL-LOSS-RATIO`.
  - Browser/API noted blocker: newly created E2E product could not be ordered through the public price-list path because publishing the shared public price table is blocked by existing unrelated incomplete rows. The order/production/fulfillment portion used already published `榛巧拼配`; see PR-509 acceptance doc for exact row errors.
- Manual/docs: `REQUIREMENTS.md`; `ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_ORDER_SALES.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/OP_MANUAL_STOCK.md`; `orderapp-remote/docs/acceptance/2026-06-30-e2e-raw-material-order-production-flow.md`.
- Deployment: feature branch pushed, fast-forwarded into `develop`, and development stack deployed from clean clone `/private/tmp/kferp-pr509-deploy-20260630` via `./deploy_orderapp.sh` at `origin/develop=515a73808661aa13127f5470892c1b538420499d`. Backup from successful deploy: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260630160234`.
- Last update: 2026-06-30 Asia/Shanghai

### PR-507-PRICING-RULE-TRIAL-RESOLVABLE-UOM
- Branch: codex/pricing-rule-trial-uom-candidates-20260630
- Owner/session: Codex / 2026-06-30
- Status: merged to `develop` and deployed to development.
- Scope: 商品价格管理的价格计算模板试算中，`销售单位` 候选只能来自当前商品可解析的单位换算；不可解析的 `袋/盒/条` 等单位不能出现在候选中，也不能被 API 试算静默按 kg 兜底。
- DEV:
  - DEV-507-TRIAL-UOM-CANDIDATES：前端试算抽屉按商品库存单位、销售规格/单位换算和可解析的标准重量单位生成销售单位候选，过滤没有换算的全局单位。
  - DEV-507-TRIAL-UOM-VALIDATION：后端 pricing-rule-trial 校验传入销售单位，缺少可解析换算时返回明确错误，不再按 kg 兜底。
  - DEV-507-DOCS-ACCEPTANCE：同步成本手册、需求/验收清单和验收记录。
- Verifier:
  - RED: `node --test src/lib/product-settings.test.js` failed before implementation because the trial sales-unit dropdown still returned global `kg/g/盒/袋/磅/条`; `go test ./internal/application/costing -run 'TestPricingRuleTrialRejectsUnresolvableQuoteUnit' -count=1 -v` failed because `quote_unit=盒` without conversion was accepted and calculated as kg.
  - GREEN targeted: `node --test src/lib/product-settings.test.js src/lib/costing-bean-list-version-ui.test.js src/lib/costing-price-list-workflow.test.js`; `go test ./internal/application/costing ./internal/interfaces/http/costing ./internal/infrastructure/postgres/costing ./internal/interfaces/http/support -count=1`.
  - GREEN build/check: `npm ci`; `npm run build` passed with the existing Vite large-chunk warning; `scripts/verify_kferp.sh changed`; `git diff --check`.
- Manual/docs: `REQUIREMENTS.md`; `ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-06-30-pricing-rule-trial-resolvable-uom.md`.
- Deployment: feature branch pushed and fast-forwarded into `develop`; development stack deployed from clean clone `/private/tmp/kferp-pr507-deploy` via `./deploy_orderapp.sh`. Backup from successful deploy: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260630113654`. Docker build ran `go test ./...` successfully, Vue shell build passed with the existing large-chunk warning, miniapp typecheck/build passed with existing npm audit warnings, and `erp_orderapp` restarted. Smoke: `erp_orderapp`, `erp_postgres`, `erp_caddy`, and `erp_docconvert` running; unauthenticated `GET /app/` returned `303` to `/app/orders`; authenticated `GET /app/vue-shell?view=productPriceManagement` returned `200`; `/app/api/req/product?limit=1000` exposed `PR-507-PRICING-RULE-TRIAL-RESOLVABLE-UOM`; deployed source contains `pricingRuleTrialQuoteUnitResolvable`; live `POST /app/api/costing/pricing-rule-trial` with `quote_unit=盒` on a product without `盒` conversion returned `400` and the Chinese sales-unit conversion error.
- Last update: 2026-06-30 Asia/Shanghai

### PR-506-PRICE-LIST-SPEC-DEFAULT-ROW-ERRORS
- Branch: codex/price-list-spec-default-20260629
- Owner/session: Codex / 2026-06-29
- Status: merged to `develop` and deployed to development after follow-up; final smoke passed with default sales spec resolving to `227g袋装 -> kg 0.227`.
- Scope: 产品价格表平铺价格行显示具体子 SKU / 销售规格，避免只看到 `/袋` 不知道规格；价格表发布校验错误下沉到对应平铺价格行；销售规格模板恢复可选 `默认规格`，保存时默认销售单位和历史兼容字段使用选中规格名称。
- DEV:
  - DEV-506-FLAT-PRICE-SPEC-ROW-ERRORS：`CostingView.vue` 平铺价格行标题和单位使用 `sku_snapshot/sku_name/spec_label/net_content` 展示规格；发布 readiness 复用 `priceListFlatRowErrors`，错误列表直接显示到问题价格行；旧 `price-list-publish-guard` 顶部通用提示移除。
  - DEV-506-SALES-SPEC-DEFAULT：销售规格模板行增加 `默认规格` 按钮；`product-settings.js` 和后端 catalog service 保留选中默认行，并将 `sales_unit/default_sales_unit/quote_unit/order_unit` 归一为规格名称。
  - DEV-506-COSTING-SPEC-TEMPLATE-FLOW：成本价格表输入和发布校验从商品直接绑定的销售规格模板 `sales_specs_json` 读取当前默认规格，生成 `默认规格 -> 库存单位` 换算，并把 `sku_name/default_sales_unit/unit_conversion_json` 保留到 PDF 分组和平铺价格行。
  - DEV-506-DOCS-ACCEPTANCE：同步 PR/DEV 种子、成本/库存手册、需求/验收清单和 PR-506 验收记录。
- Verifier:
  - RED: `node --test src/lib/costing-price-list-workflow.test.js src/lib/product-settings.test.js` failed before implementation because flat-row title/error helpers, row-level UI errors and default-spec controls were missing; targeted Go service/API tests failed because saving sales spec templates still preserved `袋` as the default sales unit.
  - GREEN targeted: `node --test src/lib/costing-price-list-workflow.test.js src/lib/costing-bean-list-version-ui.test.js src/lib/product-settings.test.js`; `go test ./internal/application/catalog -run 'TestServiceSavesSalesSpecTemplateWithoutInventoryConversion|TestServiceSavesSelectedDefaultSalesSpecTemplate' -count=1`; `go test ./internal/interfaces/http/catalog -run TestProductSettingsAPISavesSalesSpecTemplateContract -count=1`; `go test ./internal/interfaces/http/support -count=1`.
  - GREEN release-local after merging `origin/develop`: `go test ./internal/application/catalog ./internal/interfaces/http/catalog ./internal/infrastructure/postgres/catalog ./internal/application/costing ./internal/interfaces/http/costing ./internal/infrastructure/postgres/costing ./internal/interfaces/http/support -count=1`; `node --test src/lib/costing-price-list-workflow.test.js src/lib/costing-bean-list-version-ui.test.js src/lib/product-settings.test.js`; `npm run build`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - RED follow-up from browser smoke: live `/vue-shell?view=costing` still showed `榛巧拼配` as `/袋` with missing `袋 -> g` conversion because costing inputs did not read unit-template default `sales_specs_json` and PDF grouping dropped SKU/unit fields.
  - GREEN follow-up local: `node --test src/lib/costing-price-list-workflow.test.js src/lib/bean-list-pdf.test.js` after RED; `go test ./internal/infrastructure/postgres/costing -run TestProductSalesUnitResolversPreferProductDirectUnitTemplateBeforeLegacyTemplateChain -count=1` after RED; broader `go test ./internal/application/costing ./internal/interfaces/http/costing ./internal/infrastructure/postgres/costing ./internal/interfaces/http/support -count=1`; broader frontend `node --test src/lib/costing-price-list-workflow.test.js src/lib/bean-list-pdf.test.js src/lib/costing-bean-list-version-ui.test.js src/lib/product-settings.test.js`; `npm run build`; `scripts/verify_kferp.sh changed`; `git diff --check`.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/acceptance/2026-06-29-price-list-spec-default.md`.
- Deployment: first deploy reached development at `f09054ea382c199a585374177803028ec1a3b27b`, but browser smoke found the default-spec costing data gap above. Follow-up commits were merged and deployed to development; Docker build ran `go test ./...` successfully, Vue and miniapp builds passed with existing npm audit/chunk warnings, `erp_orderapp` restarted, public `/app/` redirected to the Vue shell and `/app/vue-shell?view=costing` returned `200`. Server smoke verified deployed repository markers and DB default-spec resolution for `榛巧拼配`: `sku_name=227g袋装`, `sales_unit=227g袋装`, `unit_conversion_json={"227g袋装":{"kg":0.227}}`.
- Last update: 2026-06-29 Asia/Shanghai.

### PR-505-SALES-SPEC-TEMPLATE-DERIVED-SKU
- Branch: codex/sales-spec-template-derived-sku-20260628
- Owner/session: Codex / 2026-06-28
- Status: historical SKU display/filter follow-up merged to `develop` and deployed to development. Current follow-up GREEN: targeted catalog/BOM/costing/sales/production/inventory Go packages, targeted frontend helper/source tests, frontend build, changed verifier, diff check, Docker build `go test ./...`, API smoke, and deployed Vue bundle marker checks passed.
- Scope: 原 `单位模板` 改名并改义为 `销售规格模板`。销售规格模板维护唯一库存单位和多条销售规格换算；规格名称就是销售/下单使用的规格，明细直接表达为 `1 规格名称 = 库存数量 库存单位`。模板 UI 不再展示独立销售单位、默认规格或启用/禁用控件；父 SKU/商品档案只选择销售规格模板，不再单独维护库存单位；父 SKU 保存或模板变更后自动派生子 SKU，子 SKU 不手工新增、不配置库存单位，库存单位实时继承销售规格模板。
- DEV:
  - DEV-505-SALES-SPEC-TEMPLATE：`product_unit_templates.sales_specs_json` 保存销售规格行；API 对外返回 `sales_specs/default_sales_unit/sales_units`，旧 `quote_unit/order_unit/unit_conversion_json` 继续兼容；保存时以第一条规格作为默认规格并强制 `active=true`。
  - DEV-505-DERIVED-SKU-SYNC：`products` 增加自动派生 SKU 元数据；父 SKU 创建/更新和销售规格模板保存时按稳定 `spec_key` 创建或更新子 SKU，规格移除只标记状态不删除历史 SKU。
  - DEV-505-TEMPLATE-INVENTORY-UOM：销售规格模板保存 `inventory_unit`；商品档案新增/配置只读展示 `库存单位：来自销售规格模板`，子 SKU、BOM、价格表、录单和生产查询读取子 SKU 销售规格 + 模板有效库存单位。
  - DEV-505-PRODUCT-MASTER-UI：商品档案页面显示 `销售规格模板` 维护入口、模板规格明细和只读派生子 SKU 列表；普通 UI 不显示高级单位覆盖、直接库存单位换算、独立销售单位配置或手动新增子 SKU 表单。
  - DEV-505-HISTORICAL-SKU-FILTER：商品档案配置删除重复 `销售规格 / SKU` 区块，`销售规格模板明细` 默认只展示当前模板规格；`template_removed` 历史 SKU 通过 `显示历史规格` 开关查看，新建价格表/BOM/录单/生产日志/库存调整候选默认过滤。
- Verifier:
  - RED: catalog service/API/schema/static tests failed before implementation because `ProductSalesSpec/SalesSpecs` and derived SKU sync markers were missing; `node --test src/lib/product-settings.test.js` failed because sales spec row normalization was missing.
  - GREEN so far: `go test ./internal/application/catalog ./internal/interfaces/http/catalog ./internal/infrastructure/postgres/catalog -count=1`; `go test ./internal/application/bom ./internal/interfaces/http/bom ./internal/infrastructure/postgres/bom -count=1`; `go test ./internal/application/costing ./internal/interfaces/http/costing ./internal/infrastructure/postgres/costing -count=1`; `go test ./internal/application/sales ./internal/interfaces/http/sales ./internal/infrastructure/postgres/sales ./internal/application/production ./internal/interfaces/http/production ./internal/infrastructure/postgres/production -count=1`; post-review full target `go test ./internal/application/catalog ./internal/interfaces/http/catalog ./internal/infrastructure/postgres/catalog ./internal/application/costing ./internal/interfaces/http/costing ./internal/infrastructure/postgres/costing ./internal/application/sales ./internal/interfaces/http/sales ./internal/infrastructure/postgres/sales ./internal/application/production ./internal/interfaces/http/production ./internal/infrastructure/postgres/production ./internal/application/bom ./internal/interfaces/http/bom ./internal/infrastructure/postgres/bom -count=1`; `node --test src/lib/product-settings.test.js src/lib/costing-price-list-workflow.test.js src/lib/order-entry.test.js src/lib/produce-plan.test.js src/lib/bom.test.js`; `npm run build` passed with existing Vite large-chunk warning; `go test ./internal/interfaces/http/support -count=1`; `go test ./...`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - RED follow-up: `node --test src/lib/product-settings.test.js` failed on missing sales spec template inventory payload, product drawer direct inventory-unit fields, and product config override writes; `go test ./internal/infrastructure/postgres/catalog -count=1` failed on effective inventory-unit priority still preferring product override before direct sales spec template.
  - GREEN follow-up local: `go test ./internal/application/catalog ./internal/interfaces/http/catalog ./internal/infrastructure/postgres/catalog ./internal/application/bom ./internal/interfaces/http/bom ./internal/infrastructure/postgres/bom ./internal/application/costing ./internal/interfaces/http/costing ./internal/infrastructure/postgres/costing ./internal/application/sales ./internal/interfaces/http/sales ./internal/infrastructure/postgres/sales ./internal/application/production ./internal/interfaces/http/production ./internal/infrastructure/postgres/production -count=1`; `node --test src/lib/product-settings.test.js src/lib/bom.test.js src/lib/costing-price-list-workflow.test.js src/lib/order-entry.test.js src/lib/produce-plan.test.js`; `npm run build`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - RED UI follow-up: `node --test src/lib/product-settings.test.js` failed while sales-spec-template payload still used independent `sales_unit`/`net_content_unit`, the template form still rendered default spec / sales unit / enable controls, and the old 7-column row CSS remained.
  - GREEN UI follow-up local: `node --test src/lib/product-settings.test.js` passed 146/146; `npm run build` passed with existing Vite large-chunk warning; `scripts/verify_kferp.sh changed`; `git diff --check`. Browser acceptance against a local mock at `1203x544` verified no request failure, one inventory-unit select only, zero row selects/radio/checkbox controls, rows displaying `227g袋装` and `100g袋装` as `1 规格 = 数量 kg`, no child overlaps, left list `max-height: none`, and save success message.
  - RED historical SKU follow-up: `node --test src/lib/product-settings.test.js` failed while the duplicate `销售规格 / SKU` block and missing `显示历史规格` toggle were still present; static Go tests for BOM/sales/costing candidates failed before filtering; production/inventory follow-up tests failed on missing helper/SQL filter.
  - GREEN historical SKU follow-up local: `go test ./internal/application/catalog ./internal/interfaces/http/catalog ./internal/infrastructure/postgres/catalog ./internal/application/bom ./internal/interfaces/http/bom ./internal/infrastructure/postgres/bom ./internal/application/costing ./internal/interfaces/http/costing ./internal/infrastructure/postgres/costing ./internal/application/sales ./internal/interfaces/http/sales ./internal/infrastructure/postgres/sales ./internal/application/production ./internal/interfaces/http/production ./internal/infrastructure/postgres/production ./internal/application/inventory ./internal/interfaces/http/inventory ./internal/infrastructure/postgres/inventory -count=1`; `node --test src/lib/product-settings.test.js src/lib/costing-price-list-workflow.test.js src/lib/order-entry.test.js src/lib/produce-plan.test.js src/lib/bom.test.js`; `npm run build`; `scripts/verify_kferp.sh changed`; `git diff --check`.
- Deployment: feature branch pushed and fast-forwarded into `develop` at `fe55bcff921528e410a01233147995e8f1e3b5a1`; development stack deployed from clean temp checkout `/tmp/kferp-pr505-deploy` via `deploy_orderapp.sh`. Backup from successful deploy: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260628113551`. Docker build ran `go test ./...` successfully, Vue build passed with the existing large-chunk warning, miniapp typecheck/build passed, and `erp_orderapp` restarted. Smoke: `erp_orderapp`, `erp_postgres`, `erp_caddy`, and `erp_docconvert` running; authenticated `GET /app/vue-shell?view=productMaster`, `/app/api/product-settings`, `/app/api/bom/products`, and `/app/api/production-boms?status=all` returned `200`, while `/app/` returned `303`. Write smoke created sales spec template `PR505验收销售规格20260628114412` and parent SKU `PR505验收父SKU20260628114412`; two derived child SKUs (`227g袋装`, `100g袋装`) inherited parent inventory unit `kg`, sales unit `袋`, unit rule source `derived_sales_spec`, and `/api/bom/products` returned `kg` for both. Browser smoke on `/vue-shell?view=productMaster` showed `销售规格模板`、`库存单位`、`派生子 SKU`、`销售规格`; old `不引用单位模板`、`高级单位覆盖`、`销售单位换算` text was absent and console errors were 0.
- Deployment follow-up: historical SKU filter commit `75075618306ae3e261589c9bd46d45a9b99f1494` fast-forwarded into `develop` from clean temp checkout `/tmp/kferp-pr505-history-deploy-hQ9uaI`; development stack deployed via `./deploy_orderapp.sh`. Backup from first follow-up deploy: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260629150245`. Docker build ran `go test ./...` successfully, Vue shell build passed with the existing large-chunk warning, miniapp typecheck/build passed, and `erp_orderapp` restarted. Smoke: `erp_orderapp`, `erp_postgres`, `erp_caddy`, and `erp_docconvert` running; authenticated `GET /app/vue-shell?view=productMaster`, `/app/api/product-settings?limit=1`, `/app/api/bom/products`, and `/app/api/production-boms?status=all&limit=1` returned `200`. Deployed Vue asset contains `显示历史规格` and `历史 SKU 保留用于历史单据，不参与新建业务`; old duplicate `商品档案维护商品族；价格、BOM、库存和订单使用具体子 SKU` copy is absent.
- Last update: 2026-06-29 Asia/Shanghai.

### PR-504-PARENT-PRODUCT-CHILD-SKU-UOM
- Branch: codex/parent-product-sku-uom-20260628
- Owner/session: Codex / 2026-06-28
- Status: merged to develop and deployed to development; RED/GREEN targeted catalog/costing/BOM and frontend helper/UI tests, broader API packages, frontend build, changed verifier, diff check, Docker build tests, API smoke and ERP browser acceptance passed.
- Scope: 商品档案收敛为父商品入口，子 SKU 表达具体销售/库存规格；`袋/227g` 不再作为销售单位，而是子 SKU 规格。价格表、BOM、库存、订单和生产后续都以具体子 SKU 为业务对象，父商品用于商品族归类和默认单位模板；单位模板只表达库存单位、销售单位和包装层级换算，不表达克重规格。
- DEV:
  - DEV-504-CATALOG-SKU-CONTRACT：`products` 增加父商品/子 SKU 元数据，历史商品默认视为自己的默认 SKU；`/api/product-settings` 返回 `sku_id/parent_product_id/sku_name/sku_code/barcode/spec_label/net_content_qty/net_content_unit/is_default_sku`。
  - DEV-504-PRODUCT-ARCHIVE-SKU-UI：商品档案配置抽屉新增 `销售规格 / SKU` 区块，可查看同一父商品下的默认 SKU 和子 SKU，并新增子 SKU；子 SKU 必须选择单位模板，不直接维护销售单位换算。
  - DEV-504-PRICE-SKU-SNAPSHOT：商品价格表平铺价格行优先以 `sku_id` 作为唯一业务行身份；costing 商品输入返回子 SKU 元数据；发布快照补 `sku_id/parent_product_id/sku_snapshot`，同时继续按 `product_id + price_unit` 兼容解析单位模板换算。
- Verifier:
  - RED captured for catalog service/API child SKU command contract, costing flat row SKU snapshot, frontend child SKU payload/grouping, and price-list flat-row de-dupe by `sku_id`.
  - GREEN targeted: `go test ./internal/application/catalog ./internal/interfaces/http/catalog ./internal/infrastructure/postgres/catalog ./internal/application/costing ./internal/application/bom -count=1`; `node --test src/lib/product-settings.test.js src/lib/costing-price-list-workflow.test.js src/lib/bom.test.js`.
  - GREEN broader: `go test ./internal/application/catalog ./internal/interfaces/http/catalog ./internal/infrastructure/postgres/catalog ./internal/domain/costing ./internal/application/costing ./internal/interfaces/http/costing ./internal/infrastructure/postgres/costing ./internal/application/sales ./internal/interfaces/http/sales ./internal/infrastructure/postgres/sales ./internal/application/production ./internal/interfaces/http/production ./internal/application/bom -count=1`; `node --test src/lib/product-settings.test.js src/lib/costing-price-list-workflow.test.js src/lib/bean-list-pdf.test.js src/lib/order-entry.test.js src/lib/produce-plan.test.js src/lib/bom.test.js`.
  - GREEN build/check: `npm ci`; `npm run build` passed with existing Vite large-chunk warning; `scripts/verify_kferp.sh changed`; `git diff --check`; deploy marker fix `go test ./internal/interfaces/http/support -count=1` passed before final deploy.
- Deployment: feature branch pushed and application code fast-forwarded into `develop` at `52abebf72e40b776e34407e453a113a5dfa8fbeb`; this ACTIVE evidence entry was pushed after deployment as status-only coordination data. Development stack deployed manually because the existing checked-out `develop` worktree was dirty and local disk had insufficient space for deploy-script `npm ci`. Final Docker build ran `go test ./...` successfully and restarted `erp_orderapp`. Backup from final deploy: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260628020931`. Smoke: `erp_orderapp`, `erp_postgres`, `erp_caddy`, and `erp_docconvert` running; unauthenticated `GET /app/` returned `303`; authenticated `GET /app/vue-shell?view=productMaster` returned `200`; authenticated `/app/api/product-settings`, `/app/api/bom/products`, and `/app/api/production-boms?status=all` returned `200`. Browser acceptance opened 商品档案配置 and verified `销售规格 / SKU`、`SKU 名称`、`规格净含量`、`单位模板`、`新增子 SKU`; browser console had no errors.
- Last update: 2026-06-28 Asia/Shanghai.

### PR-503-PRODUCT-UNIT-TEMPLATE-MULTI-SALES-UOM
- Branch: codex/unit-template-multi-sales-uom-20260627
- Owner/session: Codex / 2026-06-27
- Status: locally verified; pending merge/development deploy smoke.
- Scope: 商品单位模板改成一个库存单位、一个默认销售单位、多个可销售单位到库存单位换算；商品档案继续强制引用单位模板，价格表发布按商品单位模板重读换算并固化快照，BOM/生产/库存继续只使用库存单位。
- Verifier:
  - Unit/API: `TMPDIR=$PWD/.tmp-go go test ./internal/application/catalog ./internal/interfaces/http/catalog ./internal/infrastructure/postgres/catalog ./internal/application/costing ./internal/interfaces/http/costing ./internal/infrastructure/postgres/costing ./internal/application/sales ./internal/interfaces/http/sales ./internal/infrastructure/postgres/sales ./internal/application/production ./internal/interfaces/http/production -count=1` passed.
  - Frontend/build: `node --test src/lib/product-settings.test.js src/lib/order-entry.test.js src/lib/produce-plan.test.js` and `npm run build` passed.
  - Manual: updated `orderapp-remote/docs/OP_MANUAL_COSTING.md`, `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`, `orderapp-remote/docs/OP_MANUAL_STOCK.md`.
  - Review/acceptance: updated requirements/acceptance docs and `orderapp-remote/docs/acceptance/2026-06-27-product-unit-template-multi-sales-uom.md`; `scripts/verify_kferp.sh changed`, `scripts/verify_kferp.sh backend`, and `git diff --check` passed.
- Deployment: pending.
- Last update: 2026-06-27 Asia/Shanghai

### PR-502-PRODUCT-UNIT-TEMPLATE-REFERENCE
- Branch: codex/product-unit-template-reference-20260627
- Owner/session: Codex / 2026-06-27
- Status: merged to develop and deployed to development; targeted backend/API and frontend tests, frontend build, changed verifier, diff check, Docker build tests and authenticated API smoke passed.
- Scope: 单位模板成为普通商品 UOM 主数据模板；商品档案必须通过 `products.unit_template_id` 引用单位模板，普通 UI 不再展示商品级高级覆盖、库存单位、整数库存或销售单位换算直填入口；历史商品级覆盖继续兼容读取 `products.unit_rule_override_json`；价格层只选择和固化价格单位，不定义单位换算；BOM 和生产链路只读取商品有效库存单位。
- DEV:
  - DEV-502-PRODUCT-UNIT-TEMPLATE-MASTER：商品新增/配置抽屉必须选择单位模板，显示有效库存单位/默认销售单位；商品列表支持批量 `设置单位模板`；普通 UI 删除 `不引用单位模板`、高级单位覆盖、库存单位、整数库存和销售单位换算直填入口。
  - DEV-502-EFFECTIVE-UOM-RESOLUTION：`/api/product-settings` 返回 `unit_template_id/unit_template_name/unit_rule_source` 和有效单位字段；catalog/costing/sales/BOM 查询优先按商品覆盖、商品直接单位模板、历史兼容链路、默认 `kg` 解析。
  - DEV-502-PRICE-BOM-BOUNDARY：价格模板/阶梯价模板不定义单位换算；商品价格表发布按 `product_id + price_unit` 重新读取商品有效单位规则并固化快照；BOM 产出单位读取商品有效库存单位。
- Verifier:
  - RED evidence captured for catalog read/API contract, costing UOM resolver, sales order form UOM fields, BOM product candidate UOM source, and product-settings UI/payload.
  - GREEN backend/API: `go test ./internal/application/catalog ./internal/interfaces/http/catalog ./internal/infrastructure/postgres/catalog ./internal/application/bom ./internal/interfaces/http/bom ./internal/infrastructure/postgres/bom ./internal/application/costing ./internal/interfaces/http/costing ./internal/infrastructure/postgres/costing ./internal/application/sales ./internal/interfaces/http/sales ./internal/infrastructure/postgres/sales ./internal/application/production ./internal/interfaces/http/production -count=1`.
  - GREEN frontend: `node --test src/lib/product-settings.test.js src/lib/costing-price-list-workflow.test.js src/lib/order-entry.test.js src/lib/produce-plan.test.js`.
  - GREEN build/verifier: `npm ci`; `npm run build` passed with existing large-chunk warning; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - Review: `codex review --uncommitted` found two P2; fixed default-template create drawer override reset and costing product-input unit priority, then reran targeted Go/Node/build/verifier/diff check.
- Manual/docs: updated `orderapp-remote/docs/REQUIREMENTS.md`, `ACCEPTANCE_TESTS.md`, inventory/costing/order/production manuals, root requirement summaries, and `orderapp-remote/docs/acceptance/2026-06-27-product-unit-template-reference.md`.
- Deployment: feature branch pushed and fast-forwarded into `develop`; development stack deployed with Docker build `go test ./...` passing. Backup from deploy: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260627202730`. Smoke: `erp_orderapp`, `erp_postgres`, `erp_caddy`, and `erp_docconvert` running; unauthenticated `/app/` returned `303`; unauthenticated protected `/app/api/product-settings?limit=1` and `/app/api/bom/products` returned `401`; authenticated `/app/api/product-settings?limit=1`, `/app/api/bom/products`, `/app/api/production-boms?status=all&limit=1`, `/app/api/costing/bean-list`, `/app/vue-shell/?view=productSettings`, and `/app/vue-shell/?view=costing` returned `200`; deployed `/api/product-settings` exposes `unit_template_id`, `unit_rule_source`, `inventory_unit`, `default_sales_unit`, and `unit_conversion_json`; deployed `/api/bom/products` exposes `inventory_unit` and `inventory_unit_explicit`.
- Last update: 2026-06-27 Asia/Shanghai.

### PR-501-PRODUCT-UOM-SALES-CONVERSION
- Branch: codex/product-uom-sales-conversion-20260627
- Owner/session: Codex / 2026-06-27
- Status: merged to develop and deployed to development; targeted backend/frontend checks, frontend build, changed verifier, Docker build tests, API smoke and read-only browser smoke passed.
- Scope: 商品档案成为 UOM 主数据入口，维护库存单位、默认销售单位、销售单位到库存单位换算和整数销售规则；商品价格管理只维护 Pricing Rule / 价格计算模板，不维护单位换算；商品价格表按商品档案可销售单位生成价格单位候选，发布时后端重新读取商品单位换算并固化到价格表快照；录单和生产计划使用已发布价格表/订单快照中的价格单位和库存换算，BOM 产出单位继续只取商品库存单位。
- DEV:
  - DEV-501-PRODUCT-UOM-MASTER：创建商品档案和商品档案配置抽屉新增默认销售单位、销售单位换算和整数销售单位，继续写入 `products.unit_rule_override_json` 并保留历史键。
  - DEV-501-PRICE-LIST-UOM-SNAPSHOT：商品价格表平铺价格行从商品档案读取可销售单位、库存单位和换算；发布时后端不信任前端换算，按 `product_id + price_unit` 重新解析并固化快照，缺少换算时拒绝发布。
  - DEV-501-ORDER-PRODUCTION-UOM-FLOW：录单商品选项只返回商品档案有效换算；订单保存继续冻结价格表快照中的 `price_unit/inventory_unit/inventory_conversion_json`，生产计划从订单快照换算库存单位需求，不从商品价格管理或 BOM 重新推导销售单位。
- Verifier:
  - RED evidence captured for catalog audit fields, costing UOM resolver, sales order form unit JSON, production plan snapshot conversion, product settings UI/payload, and price-list row unit summary.
  - GREEN backend/API: `go test ./internal/application/catalog ./internal/interfaces/http/catalog ./internal/infrastructure/postgres/catalog ./internal/application/costing ./internal/interfaces/http/costing ./internal/infrastructure/postgres/costing ./internal/application/sales ./internal/interfaces/http/sales ./internal/infrastructure/postgres/sales ./internal/application/production ./internal/interfaces/http/production ./internal/infrastructure/postgres/production -count=1`.
  - GREEN frontend/build: `node --test src/lib/product-settings.test.js src/lib/costing-price-list-workflow.test.js src/lib/bom.test.js src/lib/order-entry.test.js src/lib/produce-plan.test.js`; `npm ci`; `npm run build` passed with existing large-chunk warning.
  - GREEN verifier: `scripts/verify_kferp.sh changed`; `git diff --check`.
- Manual/docs: updated `orderapp-remote/docs/REQUIREMENTS.md`, `ACCEPTANCE_TESTS.md`, costing/order/production/inventory manuals, root requirement summaries, and `orderapp-remote/docs/acceptance/2026-06-27-product-uom-sales-conversion.md`.
- Deployment: feature branch pushed and fast-forwarded into `develop`; development stack deployed with Docker build `go test ./...` passing. Smoke: `erp_orderapp`, `erp_postgres`, `erp_caddy`, and `erp_docconvert` running; unauth/auth `/app/` returned `303`; authenticated `/app/vue-shell/?view=productSettings` and `/app/vue-shell/?view=productPriceLists` returned `200`; authenticated `/api/product-settings`, `/api/bom/products`, `/api/production-boms?status=all`, `/api/order/form`, `/api/costing/bean-list`, `/api/costing/bean-list/publications`, and `/api/produce/unproduced` returned `200`; deployed `/api/product-settings` exposes `inventory_unit`, `default_sales_unit`, `unit_conversion_json`, and `sales_unit_rules`; deployed `/api/bom/products` exposes `inventory_unit`; browser smoke opened the 商品档案新增抽屉 and verified `库存单位`、`整数库存`、`默认销售单位`、`销售单位换算`、`整数销售单位`.
- Last update: 2026-06-27 Asia/Shanghai.

### PR-500-UNIT-MODEL-CONSOLIDATION
- Branch: codex/product-inventory-unit-bom-20260627
- Owner/session: Codex / 2026-06-27
- Status: merged to develop and deployed to development; API/write smoke passed.
- Scope: 在已部署单位模型基础上补齐商品档案库存单位入口：商品新增/编辑可维护库存单位和整数库存，写入 `products.unit_rule_override_json`；`/api/bom/products` 返回有效库存单位和显式设置标记；生产 BOM 新建/编辑的产出单位只读并由产出商品有效库存单位驱动，后端忽略前端传入的旧 `output_unit`。
- DEV:
  - DEV-500-UNIT-LANGUAGE-CONTRACT：全局单位字典、单位模板、商品/物料/BOM/库存页面和手册统一使用库存单位、销售单位、单位转换口径，旧字段只作为兼容说明。
  - DEV-500-STOCK-UNIT-FLOWS：原料入库、库存补录和库存调整优先提交数量+单位，后端按库存单位归一化并保留旧 qty_g/target_g/target_units 兼容。
  - DEV-500-BOM-UNIT-DERIVATION：生产 BOM 产出单位取产出商品库存单位；组件消耗单位取组件库存单位，页面不再手填产出单位。
  - DEV-500-SALES-UNIT-COMPAT：单位模板新 UI 暴露销售单位语义，新保存继续双写旧 quote_unit/order_unit 兼容字段。
  - DEV-500-PRODUCT-INVENTORY-UNIT-MASTER：创建商品档案和商品档案配置抽屉维护库存单位/整数库存；更新商品时保留 `unit_rule_override_json` 其他历史键并写操作日志。
- Verifier:
- Unit/API: `go test ./internal/application/catalog ./internal/interfaces/http/catalog ./internal/infrastructure/postgres/catalog ./internal/application/bom ./internal/interfaces/http/bom ./internal/infrastructure/postgres/bom -count=1` passed.
- Frontend/build: `node --test src/lib/product-settings.test.js src/lib/bom.test.js` passed; `npm ci` restored Vue dependencies; `npm run build` passed with existing large-chunk warning; `scripts/verify_kferp.sh changed` and `git diff --check` passed.
- Manual: updated `orderapp-remote/docs/REQUIREMENTS.md`, `ACCEPTANCE_TESTS.md`, `OP_MANUAL_INVENTORY_MATERIALS.md`, `OP_MANUAL_PRODUCTION.md`, `OP_MANUAL_COSTING.md`, and `docs/acceptance/2026-06-26-unit-model-consolidation.md`.
- Review/acceptance: RED evidence added for product inventory unit API/payload and BOM output unit derivation; GREEN targeted Go, node, frontend build, changed verifier, and diff check passed locally.
- Deployment: feature branch pushed and fast-forwarded into `develop` at `91658fca0e16d12d14ff7c3ba69ac4dc55ed9823`; development stack deployed with Docker build `go test ./...` passing. Backup from deploy: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260627010939`. Smoke: `erp_orderapp` running; unauth/auth `/app/` returned `303`; authenticated `/app/api/product-settings?limit=1`, `/app/api/bom/products`, `/app/api/production-boms?status=all&limit=1` returned `200`; BOM detail exposes version `output_unit`; write smoke created product `558` with `inventory_unit=盒`, `integer_inventory_unit=true`, and BOM `5736` saved version `output_unit=盒` even though create request sent `output_unit=kg`.
- Last update: 2026-06-27 Asia/Shanghai.
- Notes: Follow-up does not add a `products.inventory_unit` column and does not backfill historical BOM versions, work orders, inventory ledgers, or price snapshots.

### PR-499-PRODUCTION-EXECUTION-HUB-PHASE2
- Branch: codex/production-execution-hub-phase2-20260617
- Owner/session: Codex goal / 2026-06-18
- Status: merged to develop and deployed to development; RED/GREEN targeted service/API/frontend checks, broader tests, frontend build, changed verifier, server smoke and ERP browser acceptance passed.
- Scope: 生产管理高频视图优化二期。基于 PR-496/PR-497 已合入并部署的生产顶部切换条、生产视图、工位视图、生产计划步骤条、生产中完成面板和 WIP 上下文，新增统一工单执行枢纽和结构化 readiness，让生产负责人和工位操作员围绕同一工单查看 WIP、质检、工序卡、库存作业、完工入库、成本和追溯时间线。
- DEV:
  - DEV-499-WORKORDER-EXECUTION-HUB：扩展 `/api/produce/work-orders/:id`，返回 `execution_hub`，包含工单头、BOM/路线摘要、工序进度、工位分配、WIP 状态、质检状态、Stock Entry、完工入库状态、成本摘要、追溯 timeline 和上下文动作。
  - DEV-499-TASK-READINESS-READMODEL：扩展 overview/read model 和工单详情 readiness，返回 `can_start`、`can_complete`、`blocking_reasons`、`next_handler`、`suggested_action`、`severity`、`related_links`，覆盖 WIP 不足、质检冻结、上道工序未完成、未分配工位、工单状态不允许、完成/取消、超时/排程风险。
  - DEV-499-PRODUCTION-HUB-LINKS：生产视图、工位视图、生产工单和工序卡统一打开 `ProductionExecutionHubDrawer`；从枢纽打开库存作业、质检、成本和日志时携带 `work_order_id`、`job_card_id`、`running_item_id`、`material_id`、`shortage_g`、`batch_id` 等上下文。
  - DEV-499-WORKSTATION-LOAD-TIMELINE：生产视图/工位视图展示队列数量、阻塞数量、预计分钟和负载状态；执行枢纽 timeline 支持全部、工序、库存、质检、成本、日志过滤，不替代原日志/成本/库存页面。
- Verifier:
  - RED frontend: `node --test src/lib/production-execution-hub.test.js` failed before implementation because `production-execution-hub.js` and shared drawer/page hooks were missing.
  - RED backend/API: targeted production tests failed before implementation because `WorkOrderDetail.ExecutionHub`、`ProductionExecutionReadiness`、enhanced workstation load fields and API JSON contract were missing.
  - GREEN targeted frontend: `node --test src/lib/production-execution-hub.test.js src/lib/production-workstation.test.js src/lib/view-routing.test.js` passed 21/21.
  - GREEN targeted backend/API: `go test ./internal/application/production ./internal/interfaces/http/production -run 'TestWorkOrderExecutionHubReadModelAndTraceTimeline|TestProductionWorkstationOverviewAnswersProductionAndStationQuestions|TestWorkOrderProducePathOwnsInventoryActionsAndDetail' -count=1`.
  - GREEN release-local after merging `origin/develop=12e2fb70`: `go test ./internal/application/production ./internal/interfaces/http/production ./internal/infrastructure/postgres/production ./internal/interfaces/http/support -count=1`; `go test ./...`; `node --test src/lib/production-execution-hub.test.js src/lib/production-workstation.test.js src/lib/produce-plan.test.js src/lib/produce-running.test.js src/lib/menu-ia.test.js src/lib/view-routing.test.js src/lib/work-orders.test.js src/lib/quality-inspections.test.js src/lib/production-costs.test.js src/lib/production-logs.test.js` passed 100/100; `npm run build` passed after `npm ci` with existing Vite chunk-size warning; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - GREEN integration/deploy: feature branch pushed; application code fast-forwarded to `origin/develop` at `96ac56800772651a30caeca8573f7eaad9bd648b`; development deployed from the same application commit; PR-499 evidence docs were synced to the development docs directory after browser acceptance; latest `origin/develop` updates from other workflows were merged back into this branch before final integration. Docker build ran `go test ./...`; server smoke passed for `/app/`, six production Vue routes and `/app/api/production/workstation-overview`.
  - GREEN ERP browser acceptance: rendered 生产视图、工位视图、生产计划、生产中、生产工单、工序卡、库存作业、生产质检、生产成本、生产日志; production top nav order/active/badges passed; production overview, workstation view, work orders and job cards opened the same execution hub; hub showed readiness, WIP, quality, operation progress, cost, actions and trace timeline; WIP action navigated to `stockOperations&tab=wip&work_order_id=34&job_card_id=51`; app console errors after filtering browser-extension warnings: 0.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/acceptance/2026-06-26-production-execution-hub-phase2.md`; root `REQUIREMENTS.md`; root `ACCEPTANCE_TESTS.md`.
- Deployment: application code pushed and deployed from `96ac56800772651a30caeca8573f7eaad9bd648b`; PR-499 final docs/evidence were synced to development docs after browser acceptance, then latest `origin/develop` updates from other workflows were merged into this branch before final integration. Development stack deployed manually because the clean `develop` worktree was dirty from another workflow and `deploy_orderapp.sh` enforces branch guards. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260626214842`. Smoke: `erp_orderapp` listening on `:8080`; unauthenticated `/app/` returned `303`; authenticated `/app/vue-shell?view=productionOverview`, `workstationView`, `producePlan`, `produceRunning`, `workOrders`, `jobCards` and `/app/api/production/workstation-overview` returned `200`; requirement API exposes `PR-499-PRODUCTION-EXECUTION-HUB-PHASE2`.
- Last update: 2026-06-26 Asia/Shanghai.

### PR-498-ERP-E2E-AUDIT-FIXES
- Branch: codex/erp-e2e-audit-fixes-20260616
- Owner/session: Codex goal / 2026-06-16
- Status: implementing; targeted unit/API checks passing, browser re-verification pending.
- Scope: 浏览器从录单、生产计划、工单、质检、库存/批次追溯、生产日志、生产成本到客户/发货链路发现的交互和业务逻辑修复。重点包括本地日期默认值、隐藏/未知路由、收款凭证校验、客户收件信息粘贴解析、可发货订单过滤、待计划生产状态展示、生产计划默认筛选、非重量物料建议数量、工序产能自动拆分空结果提示、工单预计产出、质检中文提示、追溯空行过滤和生产/库存批次证据展示。
- DEV:
  - DEV-498-ORDER-ENTRY-SHIPPING-ROUTING：录单日期使用本地日期；已付款/已支付只强制收款方式，已收款才强制金额/凭证；客户粘贴姓名/电话/地址优先识别手机号；订单可发货过滤排除已发货；商城设置隐藏路由可访问，未知视图不再回落录单。
  - DEV-498-PRODUCTION-PLAN-WORKORDER-QA：订单列表为空生产状态且存在可生产明细时派生显示待计划；生产计划默认展示待计划需求，切换全部时标题不误导；非重量物料按件数显示可用/采购建议；自动拆分无可用产能时提示原因；工单预计产出从 planned_g/spec_g 派生兜底；质检状态和必填错误中文化。
  - DEV-498-TRACE-COST-LOGS：生产成本追溯过滤空证据行；生产日志显示成品批次和消耗物料批次；成品批次追溯在消耗日志缺批次号时从同生产运行库存流水补原料批次。
  - DEV-498-SCHEMA-BROWSER-SMOKE：修复空数据库启动时 BOM schema 先读取 `product_production_bom_bindings` 再建表导致 ERP 无法启动的问题，支持本地浏览器验收可从空库 bootstrap。
- Verifier:
  - GREEN frontend targeted: `node --test src/lib/order-entry.test.js src/lib/customer-recipient.test.js src/lib/order-shipping.test.js src/lib/local-date.test.js src/lib/view-routing.test.js`; `node --test src/lib/quality-inspections.test.js src/lib/work-orders.test.js src/lib/production-costs.test.js src/lib/produce-plan.test.js src/lib/production-logs.test.js`.
  - GREEN backend targeted: `go test ./internal/interfaces/http/sales -run 'TestOrdersShippingExcelAPIAcceptsNoProductionShipReadyOrders|TestOrderAPIShipReadyExcludesAlreadyShippedOrders' -count=1`; `go test ./internal/infrastructure/postgres/production -run 'TestMergeMaterialAvailabilityFallsBackToNonWeightPurchaseQuantity|TestProductionTraceAnalyticsOmitsEmptyTraceRows|TestListProductionLogsIncludesFinishedBatchCode' -count=1`; `go test ./internal/infrastructure/postgres/sales -run TestOrderProcessStatusExprDerivesUnplannedProductionDemand -count=1`; `go test ./internal/infrastructure/postgres/stock -run TestGetStockTraceBackfillsBlankMaterialBatchFromLedger -count=1`.
  - GREEN blank schema: `ORDERAPP_TEST_DATABASE_URL=<temp-postgres> go test ./internal/appmain -run TestEnsureAppSchemaBootstrapsEmptyDatabase -count=1`.
  - Pending release-local: broader targeted package tests, `npm run build`, `scripts/verify_kferp.sh changed`, `git diff --check`, browser/API re-verification.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_ORDER_SALES.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/acceptance/2026-06-16-erp-e2e-audit-fixes.md`; root `REQUIREMENTS.md`; root `ACCEPTANCE_TESTS.md`.
- Deployment: pending merge to develop and serialized deployment.
- Last update: 2026-06-16 Asia/Shanghai.

### PR-497-WORKORDER-INVENTORY-CONTROL
- Branch: codex/workorder-inventory-control-20260614
- Owner/session: Codex goal / 2026-06-14
- Status: merged to develop and deployed to development.
- Scope: 工单作为从生产计划到完工入库的生产库存主控；工单详情聚合物料、工序卡、库存单据、库存流水、生产日志和成本；库存单据对外使用单据目的 `purpose`；左侧生产主菜单可弱化 `生产中`，但 PR-496 要求顶部生产切换条继续保留 `生产中` 兼容入口。
- DEV:
  - DEV-497-WORKORDER-DETAIL-ACTIONS：新增 `/api/produce/work-orders/:id` 详情聚合，并提供工单维度开始生产、生产领料、完工入库和取消入口。
  - DEV-497-STOCK-DOCUMENT-PURPOSE：新增 `/api/stock-documents` 兼容库存单据入口；库存作业以 `purpose` 表达生产领料、生产退料、生产消耗、完工入库、库存调整，继续兼容旧 `entry_type`。
  - DEV-497-PRODUCTION-NAV-RUNNING-COMPAT：生产左侧主菜单弱化 `生产中`，工单成为库存主控；PR-496 顶部生产切换条仍保留 `生产中`，旧 `produceRunning` 视图继续可通过顶部切换条打开。
- Verifier:
  - RED service/API: targeted tests failed before implementation because work-order detail/actions, stock-document purpose aliases and repository contracts were missing.
  - RED frontend: `node --test src/lib/manufacturing-execution.test.js src/lib/production-workstation.test.js src/lib/menu-ia.test.js src/lib/work-orders.test.js` failed before implementation because stock-document endpoint/purpose helpers, new work-order action endpoints and top-nav compatibility expectations were missing.
  - GREEN targeted service: `go test ./internal/application/production -run 'TestServiceOwnsWorkOrderInventoryControlWithStockDocumentPurpose|TestServiceOwnsManufacturingPhase2StockEntriesAndExecutionActions' -count=1`.
  - GREEN targeted API: `go test ./internal/interfaces/http/production -run 'TestStockDocumentPurposeAliasesUseERPNextFlowLanguage|TestWorkOrderProducePathOwnsInventoryActionsAndDetail|TestManufacturingPhase2StockEntryAndExecutionAPIs|TestWorkOrderStartAPIStartsReleasedWorkOrder' -count=1`.
  - GREEN targeted frontend: `node --test src/lib/manufacturing-execution.test.js src/lib/production-workstation.test.js src/lib/menu-ia.test.js src/lib/work-orders.test.js` passed 34/34.
  - GREEN release-local: `go test ./internal/application/production ./internal/interfaces/http/production ./internal/infrastructure/postgres/production ./internal/interfaces/http/support -count=1`; `go test ./...`; `node --test src/lib/manufacturing-execution.test.js src/lib/production-workstation.test.js src/lib/menu-ia.test.js src/lib/work-orders.test.js src/lib/view-routing.test.js` passed 44/44; `npm run build`; `scripts/verify_kferp.sh changed`; `git diff --check`.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/acceptance/2026-06-14-workorder-inventory-control.md`.
- Deployment: deployed to development on 2026-06-15 Asia/Shanghai with code commit `dfa575d2`; original app backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260615001312`; failed pre-fix source backup `root@1.12.242.58:/opt/stacks/erp/orderapp.failed.deploy-20260615001833`. Smoke: `erp_orderapp`, `erp_postgres`, `erp_caddy`, `erp_docconvert` running; unauthenticated `GET /app/` returned 303; authenticated `GET /app/vue-shell?view=workOrders` returned 200; authenticated `GET /app/api/stock-documents?limit=1` returned 200; req API exposed `PR-497-WORKORDER-INVENTORY-CONTROL`.
- Last update: 2026-06-15 Asia/Shanghai.

### PR-496-PRODUCTION-FLOW-PHASE1-OPTIMIZATION
- Branch: codex/production-flow-phase1-20260614
- Owner/session: Codex goal / 2026-06-14
- Status: merged to develop and deployed to development; targeted RED/GREEN, package tests, frontend build, changed verifier, server smoke and ERP browser acceptance passed.
- Scope: 生产管理高频视图优化一期。保持现有生产计划、生产中、工单、工序卡、质检、日志和成本页面，同时通过 sticky 顶部生产切换条、生产视图、工位视图、生产计划步骤条、生产中统一完成面板和库存作业 WIP 上下文，把负责人调度和现场工位的高频判断串起来。
- DEV:
  - DEV-496-PRODUCTION-NAV-BADGES-READMODEL：扩展 `/api/production/workstation-overview`，返回 `today_summary`、`nav_badges`、任务 readiness/阻塞原因/下一处理人；顶部生产切换条 sticky 展示生产视图、工位视图和生产中 badge。
  - DEV-496-PRODUCTION-PLAN-STEPPER-NEXT：生产计划页增加 `选需求 -> 生成草稿 -> 拆分产能 -> 提交工单 -> 开始生产` 步骤条、sticky 下一步按钮和提交成功后的下一步面板。
  - DEV-496-RUNNING-COMPLETION-PANEL-WIP-CONTEXT：生产中列表收敛为扫描字段和主动作，完成/部分完成进入统一完成面板；WIP 不足和质检冻结在行内/面板内显示原因、影响对象和动作入口。
  - DEV-496-STOCK-WIP-PREFILL：从生产视图或生产中打开库存作业时带入 WIP tab、work_order_id、job_card_id、running_item_id、material_id 和缺口数量上下文。
- Verifier:
  - RED frontend: `node --test src/lib/production-workstation.test.js src/lib/produce-plan.test.js src/lib/produce-running.test.js` failed before implementation because nav badge, production plan stepper, completion panel and WIP context helpers were missing.
  - RED backend/API: targeted production service/API tests failed before implementation because overview read model did not expose `today_summary`、`nav_badges`、`readiness`。
  - GREEN targeted frontend: `node --test src/lib/production-workstation.test.js src/lib/produce-plan.test.js src/lib/produce-running.test.js` passed 43/43.
  - GREEN targeted backend/API: `go test ./internal/application/production -run TestProductionWorkstationOverviewAnswersProductionAndStationQuestions -count=1`; `go test ./internal/interfaces/http/production -run TestProductionWorkstationOverviewAPIAndStationActions -count=1`.
  - GREEN release-local: `go test ./internal/application/production ./internal/interfaces/http/production ./internal/infrastructure/postgres/production ./internal/interfaces/http/support -count=1`; `node --test src/lib/production-workstation.test.js src/lib/produce-plan.test.js src/lib/produce-running.test.js src/lib/menu-ia.test.js src/lib/view-routing.test.js`; `npm run build`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - GREEN post-PR497 regression: deployment browser check found `生产中` missing from top nav; `production-workstation.test.js` was tightened to fail on the missing item, then `produceRunning` was restored to `productionTopNavItems` and frontend tests passed 69/69.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/acceptance/2026-06-14-production-flow-phase1-optimization.md`.
- Deployment: feature branch pushed; PR-496 application code initially deployed from `061af4b234f28c211ffaf61a80489b363ced8831` to `root@1.12.242.58:/opt/stacks/erp` with backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260614231948`. After concurrent develop updates, PR-496 verification reran on latest develop; final deployment uses no-cache Docker build to `root@1.12.242.58:/opt/stacks/erp` and keeps timestamped `orderapp.backup.deploy-*` backups. Smoke so far: `erp_orderapp` listening on `:8080`; production overview, workstation view, production plan, production running, work orders and job cards returned 200; overview API returned `nav_badges`、`today_summary`、`readiness`、`workstation_load`; browser acceptance verified 6 ERP pages, sticky production nav order/badges/active state and 0 console/runtime errors.
- Last update: 2026-06-15 Asia/Shanghai.

### PR-495-PRODUCTION-WORKSTATION-OVERVIEW
- Branch: codex/production-workstation-overview-20260613
- Owner/session: Codex goal / 2026-06-13
- Status: implementing; targeted backend/frontend/build checks passed, docs updated, merge/deploy pending.
- Scope: 生产管理新增模块内顶部切换条、生产视图和工位视图。生产视图回答今日整体进度如何、哪里卡住、下一步谁处理；工位视图回答当前工位现在要做什么、下一件做什么、为什么不能做。
- DEV:
  - DEV-495-PRODUCTION-TOP-NAV：生产计划、生产中、生产工单、工序卡、生产质检、生产日志和生产成本挂统一 ProductionTopNav，新增 productionOverview/workstationView Vue shell 入口。
  - DEV-495-WORKSTATION-READMODEL-ACTIONS：新增 `/api/production/workstation-overview` 聚合工序卡和工单，按工位、状态、阻塞原因和优先级输出任务，并提供报异常和呼叫补料动作。
- Verifier:
  - RED service/API/frontend: targeted tests failed before implementation because overview service/read model, API route, frontend helper/menu/App routing were missing.
  - GREEN targeted: `go test ./internal/application/production -run TestProductionWorkstationOverviewAnswersProductionAndStationQuestions -count=1`; `go test ./internal/interfaces/http/production -run TestProductionWorkstationOverviewAPIAndStationActions -count=1`; `node --test src/lib/production-workstation.test.js src/lib/menu-ia.test.js src/lib/view-routing.test.js`.
  - GREEN build/backend: `go test ./internal/application/production ./internal/interfaces/http/production ./internal/infrastructure/postgres/production`; `npm ci`; `npm run build`.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/acceptance/2026-06-13-production-workstation-overview.md`.
- Deployment: pending.
- Last update: 2026-06-13 Asia/Shanghai.

### PR-494-CAPACITY-OPERATION-AUTO-SPLIT
- Branch: codex/capacity-operation-auto-split-20260613
- Owner/session: Codex / 2026-06-13
- Status: verifying; targeted backend/frontend/build checks passed, merge/deploy pending.
- Scope: 工位产能新增适用工序配置；生产计划草稿当前拆分区、草稿计划编辑抽屉和 released 工单拆分抽屉支持按当前工序自动拆分，并支持每行一键分配剩余产量。旧未配置适用工序的产能仍可手工选择，但不参与自动拆分。
- DEV:
  - DEV-494-CAPACITY-APPLICABLE-OPERATIONS：工位产能保存 `applicable_operation_ids`，列表返回适用工序名称；保存/停用继续写操作日志。
  - DEV-494-PLAN-WORKORDER-AUTO-SPLIT：生产计划和工单拆分按当前工序的 active 适用产能自动分配；例如 23kg 可自动拆成布勒 10kg 承担 20kg、智烘 3kg 承担 3kg。
  - DEV-494-COUNT-UNIT-SPLIT：包装类产能按 `planned_g/spec_g` 将 `件/袋/盒/个` 换算为计划数量，保存后后端按规格换算回计划克数。
- Verifier:
  - RED frontend: `node --test src/lib/produce-plan.test.js src/lib/work-orders.test.js src/lib/process-routes.test.js` failed because auto split helpers, applicable operation UI, and drawer markers were missing.
  - RED backend: targeted Go tests failed because manufacturing capacity applicable operation fields/schema were missing and production split metrics did not accept `spec_g`.
  - GREEN targeted: `node --test src/lib/produce-plan.test.js src/lib/work-orders.test.js src/lib/process-routes.test.js`; `go test ./internal/infrastructure/postgres/manufacturing -run TestManufacturingSchemaAddsWorkstationCapacitiesAndRouteCostSnapshots -count=1`; `go test ./internal/interfaces/http/manufacturing -run TestWorkstationCapacityAPIListSaveAndDeactivate -count=1`; `go test ./internal/application/manufacturing -run TestSaveWorkstationCapacityNormalizesApplicableOperationIDs -count=1`; `go test ./internal/infrastructure/postgres/production -run TestPlannedCapacitySplitMetricsDerivesCountUnitQuantityFromSpec -count=1`.
  - GREEN release: `go test ./internal/application/manufacturing ./internal/infrastructure/postgres/manufacturing ./internal/interfaces/http/manufacturing ./internal/infrastructure/postgres/production ./internal/interfaces/http/support -count=1`; `node --test src/lib/produce-plan.test.js src/lib/work-orders.test.js src/lib/process-routes.test.js`; `npm run build` after `npm ci` in frontend-vue-shell; `scripts/verify_kferp.sh changed`; `git diff --check`.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/acceptance/2026-06-13-capacity-operation-auto-split.md`.
- Deployment: pending.
- Last update: 2026-06-13 Asia/Shanghai.

### PR-493-PLAN-WORKORDER-SPLIT-EDIT
- Branch: codex/plan-workorder-split-edit-20260613
- Owner/session: Codex / 2026-06-13
- Status: merged to develop and deployed to development.
- Scope: 修复工序主数据改名后新建生产计划/工单仍显示旧路线行工序名；草稿生产计划支持从单据列表/详情重新载入当前计划工作台编辑工序产能拆分；已生成但尚未开工的 released 工单支持编辑拆分并重建 pending 工序卡。
- DEV:
  - DEV-493-ROUTE-OPERATION-MASTER-NAME：新建生产计划/工单加载工艺路线快照时，按 `operation_id` 回查最新 `manufacturing_operations.name`。
  - DEV-493-DRAFT-PLAN-SPLIT-EDITOR：生产计划单据列表和详情中的草稿计划提供 `编辑拆分`，可重新载入当前计划编辑区继续维护拆分。
  - DEV-493-RELEASED-WORKORDER-SPLIT-EDITOR：新增 `POST /api/work-orders/:id/operation-splits`，仅允许 released 且工序卡全 pending 的工单保存拆分，保存后重建工序卡和操作日志；生产工单页提供对应抽屉。
- Verifier:
  - RED backend: `go test ./internal/infrastructure/postgres/production -run 'TestProcessRouteSnapshotUsesLatestOperationMasterNames|TestProductionPlanOperationSplitsOwnCapacityBatchPlanning'` failed because route snapshots did not join `manufacturing_operations`.
  - RED API: `go test ./internal/interfaces/http/production -run TestWorkOrderOperationSplitAPISavesReleasedWorkOrderCapacitySplits` failed because work-order split command/API did not exist.
  - RED frontend: `node --test src/lib/produce-plan.test.js src/lib/work-orders.test.js` failed because work-order split exports/UI markers did not exist.
  - GREEN targeted: `go test ./internal/infrastructure/postgres/production -run 'TestProcessRouteSnapshotUsesLatestOperationMasterNames|TestProductionPlanOperationSplitsOwnCapacityBatchPlanning'`; `go test ./internal/interfaces/http/production -run TestWorkOrderOperationSplitAPISavesReleasedWorkOrderCapacitySplits`; `go test ./internal/application/production -run 'TestServiceRejectsInvalidProductionPlanAndWorkOrderCommands|TestServiceOwnsFormalProductionPlanWorkOrderLifecycle'`; `node --test src/lib/produce-plan.test.js src/lib/work-orders.test.js`.
  - GREEN release: `go test ./...`; `go test ./internal/application/production ./internal/infrastructure/postgres/production ./internal/interfaces/http/production ./internal/interfaces/http/support -count=1`; `node --test src/lib/produce-plan.test.js src/lib/work-orders.test.js src/lib/operation-manuals.test.js`; `npm run build`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - Browser/local: mock API + headless Chrome verified draft production plan `编辑拆分` reloads the split editor with `色选` / `布勒 18kg` / `自动批次数 4` / 4 batch cards; released work order `编辑拆分` opens the drawer, selects `布勒 18kg`, and renders 4 batch cards.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/acceptance/2026-06-13-plan-workorder-split-edit.md`.
- Deployment: deployed 2026-06-13 Asia/Shanghai with PR code commit `7fd311edc6e5b21eac9b5fab5a88cd6713748692`; backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260613130230`. Smoke: `erp_orderapp`, `erp_postgres`, `erp_caddy`, and `erp_docconvert` running; `GET /app/` returned 303; unauthenticated `GET /app/api/auth/me` returned 401; authenticated `GET /app/api/req/product?limit=1` returned 200; req API and deployed docs expose `PR-493-PLAN-WORKORDER-SPLIT-EDIT`.
- Last update: 2026-06-13 Asia/Shanghai.

### PR-492-PRODUCTION-DEMAND-ADDON-ORDER-SPLIT
- Branch: codex/demand-addition-visible-20260613
- Owner/session: Codex / 2026-06-13
- Status: implementing; targeted backend/frontend tests passed, merge/deploy pending.
- Scope: 修复同商品同规格已有订单进入生产计划后，后续加单订单被整行判为生产中而不可选的问题。待生产需求按订单是否已进入生产计划拆分状态；已计划订单继续显示生产中，未计划加单订单保持待计划、可勾选，并只按未计划订单数量计算加单缺口。
- DEV:
  - DEV-492-DEMAND-ORDER-SPLIT：待生产需求从订单级判断生产计划覆盖关系，同 SKU 混合已计划/未计划订单时拆成生产中行和待计划加单行。
  - DEV-492-DEMAND-SELECTION-KEY：生产计划页行渲染 key 与提交选择 key 分离，允许同商品规格同时显示生产中行和待计划加单行。
- Verifier:
  - RED/API intent: `TestProducePlanSummaryAPILeavesAddOnOrdersSelectableWhenOlderOrdersPlanned` documents the failing scenario; local DB-backed production API tests skip without `ORDERAPP_TEST_DATABASE_URL`.
  - GREEN unit/frontend: `go test ./internal/infrastructure/postgres/production -run TestSplitProductionDemandRowByPartsKeepsAddOnSelectable -count=1 -v`; `node --test src/lib/produce-plan.test.js`.
  - GREEN targeted packages: `go test ./internal/infrastructure/postgres/production ./internal/interfaces/http/production -count=1`.
  - SQL/live data check: development DB query shows `SO-20260612-0004/0005` match existing `PP-0000000040`, while `SO-20260613-0001/0003` for `榛巧拼配` have no plan and must remain add-on demand.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/acceptance/2026-06-13-production-demand-addon-order-split.md`.
- Deployment: pending merge and development deployment.
- Last update: 2026-06-13 Asia/Shanghai.

### PR-491-PRODUCTION-DEMAND-STATUS-JOBCARD-CONTEXT
- Branch: codex/production-demand-status-jobcard-context-20260613
- Owner/session: Codex goal / 2026-06-13
- Status: merged to develop and deployed to development.
- Scope: 生产计划页待生产需求增加状态和过滤；已进入生产计划的待生产需求不可再选择生成计划；待生产需求、当前生产计划、库存充足提示和生产计划单据列表的内层滚动到底后继续让页面滚动；工序卡展示商品、BOM/配方上下文，并把工单显示为可点击链接，右侧抽屉查看工单详情。
- DEV:
  - DEV-491-DEMAND-STATUS-FILTER：待生产需求按生产计划/工单状态展示待计划、生产中、生产完成，并支持状态过滤。
  - DEV-491-DEMAND-PLAN-GUARD：已进入生产计划或生产中的待生产需求不再可勾选，不会重复生成计划。
  - DEV-491-NESTED-SCROLL-PROPAGATION：生产计划页四类内层列表滚动到底或到顶时释放滚动给页面。
  - DEV-491-JOB-CARD-CONTEXT-DRAWER：工序卡主表展示商品、规格、BOM/配方，并提供工单链接打开右侧抽屉。
- Verifier:
  - RED frontend: `node --test src/lib/produce-plan.test.js src/lib/work-orders.test.js` failed before implementation because production demand status helpers and job-card product/BOM drawer markers were missing.
  - RED backend/API: `go test ./internal/interfaces/http/production -run 'TestParseUnprodSummaryQueryIncludesDemandStatusFilter|TestProducePlanSummaryAPIMarksPlannedDemandAsInProductionAndFiltersIt|TestJobCardAPIIncludesActualLossFields' -count=1 -v` failed before implementation because `DemandStatus` and job-card context fields were missing.
  - RED support/docs: `go test ./internal/interfaces/http/support -run TestDev491ProductionDemandStatusJobCardContextContracts -count=1 -v` failed before PR-491 docs/seed markers existed.
  - GREEN frontend: `node --test src/lib/produce-plan.test.js src/lib/work-orders.test.js` passed 33/33.
  - GREEN backend/API: `go test ./internal/interfaces/http/production -run 'TestParseUnprodSummaryQueryIncludesDemandStatusFilter|TestProducePlanSummaryAPIMarksPlannedDemandAsInProductionAndFiltersIt|TestJobCardAPIIncludesActualLossFields' -count=1 -v` passed with the database-backed scenario skipped when DB env was not configured.
  - GREEN targeted/broader: `go test ./internal/application/production ./internal/infrastructure/postgres/production ./internal/interfaces/http/production ./internal/interfaces/http/support -count=1`; `go test ./...`; `npm run build`; `scripts/verify_kferp.sh changed`; `git diff --check` passed.
  - Browser/local: production Vue build + mock API + headless Chrome verified demand status filter/status text, non-repeatable planned/completed demand checkboxes, `overscroll-behavior: auto`, job-card product/BOM columns, and work-order detail drawer with material snapshot.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/acceptance/2026-06-13-production-demand-status-jobcard-context.md`.
- Deployment: deployed 2026-06-13 Asia/Shanghai with `origin/develop=c8f27a053b11e576fbe4a8a5f98f743de311947b`; backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260613005126`. Smoke: `erp_orderapp` rebuilt and restarted, `/app/vue-shell?view=producePlan` and `/app/vue-shell?view=jobCards` returned 200 under auth, `/app/api/production-plans?limit=1`, `/app/api/produce/unproduced?limit=1&demand_status=unplanned`, and `/app/api/produce/job-cards?limit=1` returned 200, req API exposed `PR-491-PRODUCTION-DEMAND-STATUS-JOBCARD-CONTEXT`, deployed Vue asset contains `demand_status`, `job-card-work-order-drawer`, and `已进入生产计划的需求不可重复生成计划`.
- Last update: 2026-06-13 Asia/Shanghai.

### PR-490-JOB-CARD-BATCH-CARDS
- Branch: codex/job-card-batch-cards-20260612
- Owner/session: Codex / 2026-06-12
- Status: verified locally; pending merge and development deployment.
- Scope: 生产计划 `工序产能拆分` 保持一条拆分记录，但按自动批次数渲染 `第N批` 批次卡片；工序卡主表下线 `计划投入 / 实际投入 / 实际产出` 这三个咖啡投料出品字段，后端字段和保存接口兼容保留。
- DEV:
  - DEV-490-SPLIT-BATCH-CARDS：拆分行按 `planned_batch_count` 渲染批次卡片，展示工位产能、单批标准、本批计划数量、计划分钟和不足标准批量提示。
  - DEV-490-JOB-CARD-GENERIC-ACTUALS：工序卡主表只保留工序、工位、工位产能、状态、计划/实际分钟、计划/实际工序成本、实际损耗、损耗原因、异常原因和动作按钮；保存实际 payload 继续带旧投入/产出兼容字段。
- Verifier:
  - RED frontend: `node --test src/lib/produce-plan.test.js src/lib/work-orders.test.js` failed before implementation because `productionPlanSplitBatchCards` did not exist and JobCardsView still exposed the hidden fields.
  - GREEN frontend: `node --test src/lib/produce-plan.test.js src/lib/work-orders.test.js` passed after implementation.
  - RED support/docs: `go test ./internal/interfaces/http/support -run TestDev490JobCardBatchCardsContracts -count=1 -v` failed before PR-490 docs/seed markers were added.
  - GREEN targeted: `node --test src/lib/produce-plan.test.js src/lib/work-orders.test.js src/lib/manufacturing-execution.test.js src/lib/operation-manuals.test.js`; `go test ./internal/interfaces/http/support -count=1`; `go test ./...`; `npm run build`; `scripts/verify_kferp.sh changed`; `git diff --check` passed.
  - Browser acceptance: local mock at `http://127.0.0.1:5189/vue-shell/?view=producePlan` showed `布勒 18kg` 承担 72kg as 4 batch cards, 20kg as 2 cards with `不足标准批量`; `?view=jobCards` showed no `计划投入 / 实际投入 / 实际产出` headers and retained actual minutes/cost/loss controls.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/acceptance/2026-06-12-job-card-batch-cards.md`.
- Deployment: not deployed.
- Last update: 2026-06-12 Asia/Shanghai.

### PR-489-PRODUCTION-PLAN-PREVIEW-LAYOUT
- Branch: codex/produce-plan-preview-layout-20260612
- Owner/session: Codex / 2026-06-12
- Status: implementing; frontend RED/GREEN complete, docs/support checks in progress.
- Scope: 生产计划页当前计划工作台布局修正。待生产需求和当前生产计划左右两栏支持收起/展开；待生产需求、计划预览、物料需求、生产计划单据等宽表支持鼠标拖拽横向滚动；未创建草稿前在计划预览区明确提示 `工序产能拆分` 需要先创建草稿生产计划后填写。
- DEV:
  - DEV-489-PREVIEW-TABLE-DRAG-COLLAPSE：生产计划工作台左右面板支持收起/展开，表格容器支持横向拖拽查看超出列。
  - DEV-489-SPLIT-VISIBILITY-HINT：在还没有 draft 生产计划时展示 `创建草稿生产计划后可填写工序产能拆分`，创建草稿后继续展示实际拆分编辑器。
- Verifier:
  - RED frontend: `node --test src/lib/produce-plan.test.js` failed before implementation because layout collapse, drag scroll and split visibility hint markers were missing.
  - GREEN frontend: `node --test src/lib/produce-plan.test.js` passed after implementation.
  - RED support/docs: `go test ./internal/interfaces/http/support -run TestDev489ProductionPlanPreviewLayoutContracts -count=1 -v` failed before docs/seed markers were added.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/acceptance/2026-06-12-production-plan-preview-layout.md`.
- Deployment: not deployed.
- Last update: 2026-06-12 Asia/Shanghai.

### PR-488-PRODUCTION-PLAN-SPLIT-QTY-AUTOBATCH
- Branch: codex/production-plan-split-qty-autobatch-20260612
- Owner/session: Codex goal / 2026-06-12
- Status: implementation verified locally; pending merge and development deployment.
- Scope: 更正 PR-487 拆分行输入口径。生产计划 `工序产能拆分` 不再手工填写批次数；用户填写某个工位产能承担的产量，系统按该工位产能标准批量自动计算计划批次数，并据此计算计划分钟和计划工序成本。计划数量保持等于承担产量，不因最后一批不满批而放大。
- DEV:
  - DEV-488-SPLIT-QTY-INPUT：生产计划页面把拆分行 `批次数` 输入改为 `承担产量` 输入，展示 `自动批次数`，选择工位产能后默认填入该工序剩余未覆盖计划数量。
  - DEV-488-AUTOBATCH-FREEZE：`POST /api/production-plans/:id/operation-splits` 保存 `planned_qty`；后端按 `ceil(planned_qty / batch_size_qty)` 计算并冻结计划批次数、计划分钟和计划工序成本。
- Verifier:
  - RED frontend: `node --test src/lib/produce-plan.test.js` failed before implementation because helper ignored `planned_qty` and page still displayed manual `批次数`.
  - RED backend/API: targeted service, repository and API tests failed before implementation with `planned_batch_count required` and `PlannedBatchCount=0, want 2`.
  - GREEN targeted: `node --test src/lib/produce-plan.test.js`; `go test ./internal/application/production -run TestSaveProductionPlanOperationSplitsAcceptsPlannedQtyInput -count=1`; `go test ./internal/infrastructure/postgres/production -run TestPlannedCapacitySplitMetricsDerivesBatchCountFromPlannedQty -count=1`; `go test ./internal/interfaces/http/production -run TestProductionPlanOperationSplitAPIReadsAndSavesDraftCapacitySplits -count=1` passed.
  - GREEN touched packages: `node --test src/lib/produce-plan.test.js src/lib/process-routes.test.js src/lib/operation-manuals.test.js`; `go test ./internal/application/production ./internal/infrastructure/postgres/production ./internal/interfaces/http/production ./internal/interfaces/http/support -count=1`; `go test ./...` passed.
  - GREEN build/check: `npm run build` in `frontend-vue-shell` passed with existing chunk-size warning; `scripts/verify_kferp.sh changed`; `git diff --check` passed.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/acceptance/2026-06-12-production-plan-split-qty-autobatch.md`.
- Deployment: pending merge and development deployment.
- Last update: 2026-06-12 Asia/Shanghai.

### PR-487-PRODUCTION-PLAN-CAPACITY-SPLITS
- Branch: codex/production-plan-capacity-splits-20260612
- Owner/session: Codex goal / 2026-06-12
- Status: merged to `develop` and deployed to development; superseded in split input details by PR-488.
- Scope: 更正 PR-486 旧口径。工艺路线只维护工序顺序，不保存工位、工位产能、单批标准、费率或计划成本；工位产能继续作为工位下单批标准主数据；生产计划草稿新增工序产能拆分，按计划行和工序选择工位产能并填写批次数，提交生产计划时冻结拆分到工单/工序卡。
- DEV:
  - DEV-487-ROUTE-SEQUENCE-ONLY：工艺路线页面和服务保存路径下线工位/工位产能/批量/工时/费率/计划成本字段；旧 DB 字段保留但新保存写空值，路线快照读取时清理旧字段。
  - DEV-487-PRODUCTION-PLAN-SPLITS：新增 `production_plan_operation_splits` 表、`GET/POST /api/production-plans/:id/operation-splits`，保存草稿计划的工序产能拆分并写操作日志。
  - DEV-487-JOBCARD-FREEZE：提交生产计划时读取拆分行，生成并冻结工序卡的工位产能、标准批量、计划批次数、计划投入、计划分钟、小时费率和计划工序成本；未配置拆分的工序保留普通工序卡兼容。
- Verifier:
  - RED/GREEN frontend: `node --test src/lib/process-routes.test.js src/lib/produce-plan.test.js` passed 26/26 on 2026-06-12 CST.
  - RED/GREEN backend: `go test ./internal/infrastructure/postgres/production ./internal/interfaces/http/production ./internal/application/production ./internal/application/manufacturing -run 'TestProductionPlanSchemaCreatesOperationCapacitySplitTable|TestProductionPlanOperationSplitsOwnCapacityBatchPlanning|TestProductionPlanOperationSplitAPIReadsAndSavesDraftCapacitySplits|TestSaveProcessRouteDropsWorkstationCapacityBatchTimeRateOwnership|TestSaveProcessRouteIgnoresCapacityWorkstationMismatch|TestSaveWorkstationCapacityNormalizesReusablePreset|TestProductionPlanCreateAndSubmitCreatesDraftThenReleasedWorkOrder' -count=1` passed.
  - Targeted packages: `go test ./internal/infrastructure/postgres/production ./internal/interfaces/http/production ./internal/application/production ./internal/application/manufacturing ./internal/infrastructure/postgres/manufacturing -count=1` passed.
  - Support contracts: `go test ./internal/interfaces/http/support -run TestDev487ProductionPlanCapacitySplitContracts -count=1` passed.
  - Full backend: `go test ./...` passed after updating affected fake repository and superseded PR-471/486 support contracts.
  - Frontend build: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing chunk-size warning.
  - Repository verifier: `scripts/verify_kferp.sh changed` exited 0.
  - Browser note: local Vite at `http://127.0.0.1:5177/vue-shell/?view=producePlan` loads but cannot render authenticated ERP view without a local backend session; browser-only acceptance is still needed after merge/deploy.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`.
- Deployment: deployed to development at `origin/develop=dad7a1938e7787179b2a7f42d45657dac171b489`; backup `/opt/stacks/erp/orderapp.backup.deploy-20260612205101`.
- Last update: 2026-06-12 Asia/Shanghai.

### PR-486-WORKSTATION-CAPACITY-ROUTE-COST
- Branch: codex/workstation-capacity-route-cost-20260612
- Owner/session: Codex / 2026-06-12
- Status: superseded by PR-487 ownership correction; PR-486 kept the workstation capacity master data and freeze-field groundwork.
- Scope: 旧口径曾把工艺路线工序行作为计划工时、批量、费率和工序成本的权威位置；PR-487 已更正为工艺路线只管工序顺序，生产计划草稿的工序产能拆分决定本次批次数并冻结到工单/工序卡。
- DEV:
  - DEV-486-WORKSTATION-CAPACITY-MASTER：新增 `manufacturing_workstation_capacities`、API 和 Vue 工位产能维护，保存/停用写操作日志。
  - DEV-486-ROUTE-OPERATION-COST-SNAPSHOT：旧路线工序行成本快照已由 PR-487 下线，新保存路径清空路线工位/产能/成本字段。
  - DEV-486-JOB-CARD-TIME-COST-FREEZE：工序卡冻结字段保留；冻结来源已由 PR-487 改为生产计划工序产能拆分。
- Verifier:
  - RED backend/API/schema/support tests added for workstation capacity service/API/schema, route operation snapshots, job card freeze fields, work order freeze markers, and docs/seed markers.
  - RED frontend tests added for 工位产能 route row, hidden 默认分钟, 工单/工序卡 frozen plan cost display, and production cost markers.
  - Targeted GREEN: `go test ./internal/application/manufacturing ./internal/interfaces/http/manufacturing ./internal/infrastructure/postgres/manufacturing ./internal/infrastructure/postgres/production ./internal/application/production ./internal/interfaces/http/support -run 'TestSaveWorkstationCapacityNormalizesReusablePreset|TestSaveProcessRouteSnapshotsWorkstationCapacityValues|TestSaveProcessRouteRejectsCapacityFromDifferentWorkstation|TestWorkstationCapacityAPIListSaveAndDeactivate|TestManufacturingSchemaAddsWorkstationCapacitiesAndRouteCostSnapshots|TestJobCardsSchemaFreezesRouteOperationTimeAndCost|TestWorkOrderFreezesRouteCapacityTimeAndCostIntoJobCards|TestDev486WorkstationCapacityRouteCostContracts' -count=1` passed on 2026-06-12 CST.
  - Frontend GREEN: `node --test src/lib/process-routes.test.js src/lib/work-orders.test.js src/lib/production-costs.test.js` passed 15/15 on 2026-06-12 CST.
  - Full check: `go test ./...`, `npm run build`, `git diff --check`, and `scripts/verify_kferp.sh changed` passed on 2026-06-12 CST.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`.
- Deployment: historical entry; current correction follows PR-487.
- Last update: 2026-06-12 Asia/Shanghai.

### PR-485-BOM-VERSION-ROUTE-DEFAULT
- Branch: codex/bom-version-route-20260612
- Owner/session: Codex / 2026-06-12
- Status: merged to develop and deployed to development.
- Scope: BOM 选择产出商品，商品档案只设置默认 BOM；BOM 版本绑定工艺路线；生产计划/工单只使用默认 BOM 的最新可用版本并冻结路线快照，旧版本只作为历史快照，不做商品配置路线或旧模板 fallback。
- DEV:
  - DEV-485-BOM-VERSION-ROUTE-SCHEMA：`production_bom_versions` 增加路线绑定，发布新版本时旧 published 版本归档，同一 BOM 只保留一个最新可用版本。
  - DEV-485-DEFAULT-BOM-API：商品档案默认 BOM 只保存 BOM 主记录语义，旧 `product_production_bom_bindings` 仅作兼容存储，不再定义“可生产该商品的 BOM”关系。
  - DEV-485-PRODUCTION-PLAN-RESOLUTION：创建生产计划按 商品 -> 默认/唯一 active 产出 BOM -> 最新 published BOM 版本 -> 版本路线 解析，缺失路线直接报错且不 fallback。
  - DEV-485-VUE-BOM-PRODUCT-ROUTE：生产 BOM 版本区选择路线并显示版本/路线；商品档案只展示产出该商品的 BOM 并允许设默认；工艺路线页面移除 SKU/BOM 绑定；排程 payload 不含 BOM/路线覆盖。
  - DEV-485-DOCS-ACCEPTANCE：同步需求、验收清单、生产/物料手册和 PR/DEV 证据。
- Verifier:
  - RED backend: added targeted failing coverage for BOM version route ownership, single published version, default BOM output validation, production plan latest-version route resolution, and no route fallback.
  - RED frontend: added targeted failing coverage for BOM route selector/default BOM payload, route-only 工艺路线 page, 工序/工位设备 pages, and schedule payload without BOM/route override.
  - Unit/API: `go test ./internal/infrastructure/postgres/bom ./internal/infrastructure/postgres/production ./internal/interfaces/http/bom ./internal/interfaces/http/manufacturing -count=1` passed on 2026-06-12 16:09 CST.
  - Frontend/build: `node --test src/lib/bom.test.js src/lib/product-settings.test.js src/lib/production-schedule.test.js src/lib/process-routes.test.js src/lib/menu-ia.test.js` passed 165/165 on 2026-06-12 16:09 CST; `npm run build` passed.
  - Deploy build: `./deploy_orderapp.sh` on temporary clean `develop` clone built Vue shell, miniapp mp-weixin, and Docker image; Docker build ran `go test ./...` successfully on 2026-06-12 16:27 CST.
  - Manual: updated `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`, `orderapp-remote/docs/REQUIREMENTS.md`, `orderapp-remote/docs/ACCEPTANCE_TESTS.md`.
  - Review/acceptance: added `orderapp-remote/docs/acceptance/2026-06-12-bom-version-route-default.md`.
- Deployment: deployed development stack at `origin/develop=d661072a667717e452399379bea30e9b84f056eb`; backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260612162535`.
- Last update: 2026-06-12 16:28 CST; smoke passed: `erp_orderapp` running, unauth API 401, authenticated `/vue-shell?view=bom` 200, authenticated req API 200, deployed docs/source contain PR-485 and `process_route_id` markers.
- Notes: `scripts/reserve_req_id.sh` returned PR-485 but `--claim` hit the known awk multiline bug, so this entry was seeded manually.

### PR-480-MANUFACTURING-PHASE3-SCHEDULE-CAPACITY
- Branch: codex/manufacturing-phase3-20260612
- Owner/session: Codex goal / 2026-06-12
- Status: full local verification passed; pending merge and development deployment.
- Scope: 制造三期 PR-A。建立生产排程基础字段和工作中心/工位产能日历，支撑人工排程、班次、负责人、优先级、计划开始/结束时间和容量冲突提示；不做全自动排程。
- DEV:
  - DEV-480-SCHEDULE-FIELDS：工单和工序卡增加计划开始/结束、班次、负责人、优先级和排程备注。
  - DEV-480-CAPACITY-CALENDAR：新增工作中心/工位产能日历，记录日期、班次、可用分钟、停机分钟和备注。
  - DEV-480-SCHEDULE-API：新增排程查询、工单/工序卡排程保存和产能日历保存 API，所有用户写入记录操作日志。
- Verifier:
  - Unit/API: RED/GREEN 覆盖排程字段校验、容量冲突提示、排程 API 和操作日志。
  - Frontend/build: 三期排程 helper/page contract 测试、Vue build。
  - Manual/review: 更新生产手册、需求和验收清单。
- Deployment: pending merge and development deployment
- Last update: 2026-06-12 Asia/Shanghai

### PR-481-MANUFACTURING-PHASE3-SCHEDULING-WORKBENCH
- Branch: codex/manufacturing-phase3-20260612
- Owner/session: Codex goal / 2026-06-12
- Status: full local verification passed; pending merge and development deployment.
- Scope: 制造三期 PR-B。新增生产排程工作台，提供列表/日历/甘特式时间轴和工位负载视图；先做人工排程和冲突提示，不做自动优化算法。
- DEV:
  - DEV-481-SCHEDULE-WORKBENCH-UI：新增 Vue/Vite 生产排程工作台入口，展示待排/已排工单、工序卡、工位负载和冲突。
  - DEV-481-SCHEDULE-INTERACTIONS：支持修改计划时间、班次、工位、负责人、优先级并刷新冲突提示。
  - DEV-481-NAV-MANUAL：生产管理菜单、前端手册入口和生产手册同步排程工作台。
- Verifier:
  - Frontend/API: RED/GREEN 覆盖菜单入口、API 参数、按钮状态和冲突展示。
  - Build/browser: Vue build 和本地/开发环境浏览器验收。
- Deployment: pending merge and development deployment
- Last update: 2026-06-12 Asia/Shanghai

### PR-482-MANUFACTURING-PHASE3-MRP-SUGGESTIONS
- Branch: codex/manufacturing-phase3-20260612
- Owner/session: Codex goal / 2026-06-12
- Status: full local verification passed; pending merge and development deployment.
- Scope: 制造三期 PR-C。基于生产计划、工单、BOM、库存、WIP 占用和在途采购生成 MRP 物料缺口建议；三期只生成采购/调拨建议，不自动生成采购单。
- DEV:
  - DEV-482-MRP-ENGINE：新增 MRP 缺口计算，汇总需求、库存、WIP、预留、在途和净缺口。
  - DEV-482-MRP-API：新增 MRP 建议 API，支持时间范围、计划状态、工单状态和物料过滤。
  - DEV-482-MRP-UI：排程工作台或库存作业展示采购建议/调拨建议和追溯来源。
- Verifier:
  - Unit/API: RED/GREEN 覆盖净需求计算、无缺口、不足库存、在途抵扣和建议类型。
  - Frontend/build/manual: Vue helper/page 测试、构建和库存/生产手册更新。
- Deployment: pending merge and development deployment
- Last update: 2026-06-12 Asia/Shanghai

### PR-483-MANUFACTURING-PHASE3-INDUSTRY-CALCULATORS
- Branch: codex/manufacturing-phase3-20260612
- Owner/session: Codex goal / 2026-06-12
- Status: full local verification passed; pending merge and development deployment.
- Scope: 制造三期 PR-D。把行业字段模板升级为可配置行业参数/计算器预览，支持咖啡、包装盒、童装配置，不把行业逻辑写死进通用制造主流程。
- DEV:
  - DEV-483-CALCULATOR-CONFIG：行业字段模板支持计算器配置/预设，字段仍以模板和 JSON 参数表达。
  - DEV-483-CALCULATOR-API：新增行业计算器预览 API，按模板和输入参数返回计划投入、预计产出、损耗或工艺参数建议。
  - DEV-483-CALCULATOR-UI：行业设置页面展示计算器配置和预览，不改变生产计划创建主链路。
- Verifier:
  - Unit/API: RED/GREEN 覆盖咖啡/包装盒/童装示例、非法配置和通用模板 fallback。
  - Frontend/build/manual: 行业设置页面测试、Vue build、生产/库存手册更新。
- Deployment: pending merge and development deployment
- Last update: 2026-06-12 Asia/Shanghai

### PR-484-MANUFACTURING-PHASE3-TRACEABILITY-ANALYTICS
- Branch: codex/manufacturing-phase3-20260612
- Owner/session: Codex goal / 2026-06-12
- Status: full local verification passed; pending merge and development deployment.
- Scope: 制造三期 PR-E。补齐批次追溯、成本差异和异常损耗分析看板，从成品批次串到工单、工序卡、Stock Entry、原料批次和成本记录。
- DEV:
  - DEV-484-TRACE-DASHBOARD-API：新增生产追溯/异常分析 API，聚合成品批次、Stock Entry、工序卡、物料批次、计划/实际成本和损耗。
  - DEV-484-COST-VARIANCE：生产成本页展示计划成本 vs 实际成本、异常损耗原因和工序/工位维度差异。
  - DEV-484-TRACE-UI：生产成本或追溯入口展示批次链路、异常原因和可跳转的关联单据。
- Verifier:
  - Unit/API: RED/GREEN 覆盖追溯链路、成本差异、异常损耗聚合和空数据。
  - Frontend/build/browser/manual: Vue 测试、构建、浏览器验收、生产/库存/成本手册更新。
- Deployment: pending merge and development deployment
- Last update: 2026-06-12 Asia/Shanghai

### PR-478-PRODUCTION-PLAN-DOCUMENT-DETAIL
- Branch: codex/production-plan-detail-drawer-20260612
- Owner/session: Codex / 2026-06-12
- Status: merged to `develop` and deployed to development. Feature code deployed at `origin/develop=a4d0fdbd7ea3b18e851f06fbf1ebbaf9284ee4b5`; targeted tests, package tests, full Go tests, Vue build, browser harness, changed verifier, diff check, deploy build and live ERP browser smoke passed. PR id was assigned as PR-478 because latest develop already uses PR-476/PR-477 for architecture remediation.
- Scope: 增强 `生产计划单据` 明细，不改创建流程、不重做批量提交、不新增路由或产能排程。历史列表保持紧凑，点击计划号或 `详情` 打开同页生产计划单据详情抽屉，集中展示单据头、计划行、BOM/工艺路线、物料需求汇总、工艺参数/商品生产配置快照和生成工单结果。
- DEV:
  - DEV-478-PRODUCTION-PLAN-DETAIL-API：`GET /api/production-plans/:id` 保持兼容并新增 `material_summary`、`related_work_orders` 和 `job_card_count` 只读派生字段，后端从计划行物料快照、工单和工序卡聚合，不新增表。
  - DEV-478-PRODUCTION-PLAN-DETAIL-DRAWER：生产计划单据列表新增计划号/详情入口；详情抽屉显示单据头、计划行、物料需求汇总、工艺路线摘要、工艺参数/商品生产配置快照和生成结果。
  - DEV-478-DOCS-ACCEPTANCE：同步需求、验收清单、生产手册、PR/DEV/UT/API/REV 种子和 PR-478 验收记录。
- Verifier:
  - RED frontend: `node --test src/lib/produce-plan.test.js` failed before implementation because `productionPlanDetailEndpoint` and the detail drawer markers were missing.
  - RED backend/API: `go test ./internal/interfaces/http/production -run TestProductionPlanAPIDetailIncludesDocumentSummary -count=1 -v` failed before implementation because production plan detail lacked material summary, related work orders and job card count fields.
  - RED repository: `go test ./internal/infrastructure/postgres/production -run 'TestAggregateProductionPlanMaterialSummary' -count=1 -v` failed before implementation because the material snapshot aggregation helper did not exist.
  - RED support/docs: `go test ./internal/interfaces/http/support -run TestDev478ProductionPlanDetailDrawerContracts -count=1 -v` failed before docs/seed implementation because PR-478 markers were missing.
  - GREEN targeted: `node --test src/lib/produce-plan.test.js src/lib/work-orders.test.js` passed 22/22; `go test ./internal/application/production ./internal/interfaces/http/production ./internal/infrastructure/postgres/production ./internal/interfaces/http/support ./internal/architecture -count=1` passed.
  - GREEN full/build/check: `go test ./...`; `npm run build` in `frontend-vue-shell` passed with the existing Vite chunk-size warning; `scripts/verify_kferp.sh changed` and `git diff --check` passed.
  - GREEN browser/local: local production Vue build + mock API at `http://127.0.0.1:5192/vue-shell/?view=producePlan` rendered the production plan page. The compact `生产计划单据` list showed plan number and `详情`; clicking `PP-PR478-SUBMITTED` opened the detail drawer with `单据头`、`计划行`、`物料需求汇总`、`工艺路线摘要`、`工艺参数 / 商品生产配置快照`、`生成结果`、`WO-PR478-001` and `工序卡 4 张`. Page text did not contain `生产建议/推荐机器/每锅数量/锅数/预计成品`. Mobile viewport 390x844 kept drawer width equal to viewport with no page-level horizontal overflow.
  - GREEN deploy build: `./deploy_orderapp.sh` from a clean temporary `develop` clone completed Vue shell build, miniapp typecheck/build, Docker build and container-internal `go test ./...`; `erp_orderapp` restarted successfully. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260612124538`.
  - GREEN deploy smoke: `erp_orderapp`、`erp_postgres`、`erp_caddy`、`erp_docconvert` running; `docker logs --tail=120 erp_orderapp` showed startup only; unauthenticated `/app/api/req/product?limit=1` returned 401; authenticated `/app/vue-shell/?view=producePlan` returned 200; authenticated `/app/api/production-plans?status=draft&time_field=created_at&limit=1` returned 200; REQ API exposed `PR-478-PRODUCTION-PLAN-DOCUMENT-DETAIL`; remote source/assets contain `production-plan-detail-drawer`、`material_summary` and `单据头`.
  - GREEN live browser: `https://erp.qacoohee.com/app/vue-shell/?view=producePlan` rendered production plan data; clicking `PP-0000000013` opened the detail drawer with `单据头`、`计划行`、`物料需求汇总`、`工艺路线摘要`、`工艺参数 / 商品生产配置快照`、`生成结果`、`WO-PP-0000000013-0000000005` and `工序卡 1 张`. Page text did not contain `生产建议/推荐机器/每锅数量/锅数/预计成品`.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/acceptance/2026-06-12-production-plan-document-detail.md`.

### PR-479-MANUFACTURING-PHASE2-EXECUTION-COST-CLOSED-LOOP
- Branch: codex/manufacturing-phase2-execution-20260612
- Owner/session: Codex / 2026-06-12
- Status: merged to `develop` and deployed to development at `origin/develop=48e1e650197e1e592b0d615bd67d7051df19f45e`; PR id renumbered from PR-478 to PR-479 after latest develop landed and deployed `PR-478-PRODUCTION-PLAN-DOCUMENT-DETAIL`.
- Scope: 制造二期生产执行与库存成本闭环，不包含甘特图、自动产能排程、MRP 自动采购建议或行业计算器插件化。把一期 `生产计划 -> 工单 -> 工序卡 -> 开始生产` 升级为 `Stock Entry 单据 -> 工序执行 -> 工单完工入库 -> 成本/追溯` 的执行链。
- DEV:
  - DEV-479-STOCK-ENTRY-DOCUMENTS：新增 Stock Entry 业务层、schema、仓储和 API，覆盖 `领料到WIP`、`WIP退料`、`工单消耗`、`完工入库`、`报废/损耗`。
  - DEV-479-JOB-CARD-EXECUTION：工序卡扩展 `pending/ready/running/paused/completed/cancelled`，提供开始、暂停、继续、完成和保存实际动作，记录实际投入、产出、损耗和损耗原因。
  - DEV-479-WORK-ORDER-COMPLETION：新增 `POST /api/work-orders/:id/complete`，工单完工校验工序状态，生成成品/半成品入库、生产日志、成本记录和 finished_receipt Stock Entry。
  - DEV-479-PRODUCTION-EXECUTION-UI：生产工单页展示已领料、已消耗、可退料、工序进度和成本汇总；工序卡页提供执行按钮；库存作业新增 `Stock Entry单据`。
  - DEV-479-COST-TRACEABILITY：按工单维度串联 Stock Entry、工序卡、生产日志、生产成本和批次追溯入口。
  - DEV-479-DOCS-ACCEPTANCE：同步需求、验收清单、生产手册、库存手册、PR/DEV/UT/API/REV 种子和 PR-479 验收记录。
- Verifier:
  - RED service/API/schema/frontend/support tests were added before implementation for Stock Entry DTO/API/schema, job-card actions, work-order completion, Vue helper/page contracts and docs/seed markers.
  - GREEN targeted: `go test ./internal/application/production ./internal/interfaces/http/production ./internal/infrastructure/postgres/production ./internal/interfaces/http/support -run 'TestServiceOwnsManufacturingPhase2StockEntriesAndExecutionActions|TestServiceRejectsInvalidManufacturingPhase2ExecutionCommands|TestManufacturingPhase2StockEntryAndExecutionAPIs|TestManufacturingPhase2SchemaCreatesStockEntriesAndExecutionColumns|TestDev479ManufacturingPhase2ExecutionContracts' -count=1 -v`.
  - GREEN touched packages: `go test ./internal/application/production ./internal/interfaces/http/production ./internal/infrastructure/postgres/production ./internal/interfaces/http/support -count=1`.
  - GREEN frontend targeted: `node --test src/lib/manufacturing-execution.test.js src/lib/work-orders.test.js src/lib/produce-plan.test.js src/lib/produce-running.test.js`.
  - GREEN full/build/check: `go test ./...`; `npm run build` in `frontend-vue-shell` after `npm ci`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - GREEN browser/local: built Vue assets served by a local Mock API at `http://127.0.0.1:5194/vue-shell/`. Browser verified `生产工单` contains `已领料`、`已消耗`、`可退料`、`工序进度`、`成本汇总`、`完工入库` and `WO-PR479-001` with no request failure; `工序卡` contains `开始`、`暂停`、`继续`、`完成`、`保存实际`、`损耗原因` and `loss_reason=边角料损耗` with no request failure; `库存作业 / Stock Entry单据` contains `领料到WIP`、`WIP退料`、`工单消耗`、`完工入库`、`报废/损耗` and row `SE-0000009301`.
  - GREEN deploy build: `./deploy_orderapp.sh` from a clean temporary `develop` clone completed Vue shell build, miniapp typecheck/build, Docker build and container-internal `go test ./...`; `erp_orderapp` restarted successfully. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260612130951`.
  - GREEN deploy smoke: `erp_orderapp`、`erp_postgres`、`erp_caddy`、`erp_docconvert` running; `docker logs --tail=160 erp_orderapp` showed startup only; unauthenticated `/app/api/req/product?limit=1` returned 401; authenticated `/app/vue-shell/?view=workOrders` returned 200; authenticated `/app/api/req/product?limit=500` returned 200 and exposed `PR-479-MANUFACTURING-PHASE2-EXECUTION-COST-CLOSED-LOOP`; authenticated `/app/api/stock-entries?limit=1` returned 200 with `{"rows":[]}`; deployed docs/assets contain `Stock Entry单据` and PR-479 markers.
  - GREEN live browser: `https://erp.qacoohee.com/app/vue-shell/?view=workOrders` rendered `生产工单` with `领退料/WIP占用`、`已领料`、`已消耗`、`可退料`、`工序进度`、`成本汇总`; `?view=jobCards` rendered `工序卡` with `开始`、`暂停`、`继续`、`完成`、`保存实际`、`损耗原因`; `?view=stockOperations` tab `Stock Entry单据` rendered `新建 Stock Entry`、`领料到WIP`、`WIP退料`、`工单消耗`、`完工入库`、`报废/损耗` with no request failure.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/OP_MANUAL_STOCK.md`; `orderapp-remote/docs/acceptance/2026-06-12-manufacturing-phase2-execution-cost-closed-loop.md`.
- Deployment: deployed 2026-06-12 Asia/Shanghai at `origin/develop=48e1e650197e1e592b0d615bd67d7051df19f45e`; backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260612130951`.
- Last update: 2026-06-12 Asia/Shanghai

### PR-477-P2-ARCHITECTURE-REMEDIATION
- Branch: codex/p1-architecture-remediation-20260612
- Owner/session: Codex goal / 2026-06-12
- Status: merged to `develop` and deployed to development; targeted tests, full Go tests, Vue build, miniapp tests/typecheck/build, changed verifier, Docker build tests and smoke passed.
- Scope: 继续处理代码架构审查 P2 三项治理，保持业务语义、API 路径、用户流程和现有 `EnsureSchema` bootstrap 不变：ERP Vue view-context API 调用出页面；Costing 价格表试算请求筛选出 helper；miniapp 服务页默认表单出页面；Postgres 增加 migration ledger 架构骨架和 guard。
- DEV:
  - DEV-477-ERP-VUE-BOUNDARY-HELPERS：新增 `frontend-vue-shell/src/api/view-context.js`，`App.vue` 不再直接拥有 view-context endpoint/fallback 细节；新增 frontend architecture guard 防止回流。
  - DEV-477-COSTING-PRICE-LIST-WORKFLOW-HELPER：新增 `frontend-vue-shell/src/lib/costing-price-list-workflow.js`，`CostingView.vue` 只传入当前 customer/cache/payload helpers，PR-465 静态 guard 更新到 helper 边界。
  - DEV-477-MINIAPP-SERVICE-FORM-BOUNDARY：新增 `miniapp/src/utils/serviceForms.ts`，服务页直发、加工、发货、订单筛选默认表单统一由工厂创建，避免大页面内重复对象字面量。
  - DEV-477-POSTGRES-MIGRATION-LEDGER：新增 `internal/infrastructure/postgres/migrations.go`、`docs/migrations/README.md` 和 architecture tests，为未来有序 migration 提供 `schema_migrations` 账本入口；不执行数据迁移。
- Verifier:
  - RED frontend: `node --test src/api/view-context.test.js src/lib/frontend-architecture.test.js src/lib/costing-price-list-workflow.test.js` failed before implementation because view-context/costing helpers were missing and pages still owned those boundaries.
  - RED miniapp: `npm test -- --run src/utils/serviceForms.test.ts src/utils/servicePage.test.ts` initially could not run before `npm ci` because this worktree lacked `node_modules`; after dependencies were installed, the tests guard the extracted service form factories and service page import boundary.
  - RED backend: `go test ./internal/infrastructure/postgres -run 'TestMigration' -count=1` failed before implementation because migration ledger APIs were undefined.
  - GREEN targeted: frontend node tests passed; miniapp service form/page tests passed; `go test ./internal/infrastructure/postgres -run 'TestMigration|TestValidateMigrations' -count=1`; `go test ./internal/architecture -run TestPostgresMigrationLedgerExists -count=1`; `go test ./internal/interfaces/http/support ./internal/interfaces/http/catalog ./internal/application/catalog ./internal/infrastructure/postgres -count=1` passed.
  - GREEN full/build/check: `go test ./internal/architecture -count=1`; `go test ./...`; `npm run build --prefix frontend-vue-shell`; `npm test`, `npm run typecheck` and `npm run build:mp-weixin` in `miniapp`; `scripts/verify_kferp.sh changed`; `git diff --check` passed. Vue build kept the existing large chunk warning.
- Manual/docs: no user workflow, button, field, permission, import/export or operation-log behavior changed; no operation manual update needed. Implementation plan recorded in `docs/superpowers/plans/2026-06-12-p2-architecture-remediation.md`.
- Deployment: deployed 2026-06-12 Asia/Shanghai at `origin/develop=3904bffd45dc7fe5d3330b131aaf4e78c29510ee`; backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260612122308`. Smoke: `erp_orderapp` rebuilt and restarted, container logs show startup only, unauthenticated `/app/api/req/product?limit=1` returned 401, authenticated `/app/vue-shell/?view=costing` returned 200, authenticated `/app/api/req/product?limit=5` returned 200, remote source markers exist for `migrations.go`, `view-context.js`, `costing-price-list-workflow.js`, and `miniapp/src/utils/serviceForms.ts`; live Browser rendered `商品价格表` with 已发布价格表、生成价格表 and 平铺价格行 content and no loading failure text.
- Last update: 2026-06-12 Asia/Shanghai

### PR-476-P1-ARCHITECTURE-REMEDIATION
- Branch: codex/p1-architecture-remediation-20260612
- Owner/session: Codex goal / 2026-06-12
- Status: merged to `develop` and deployed to development; architecture/touched package tests, full Go tests, Vite build, changed verifier, Docker build tests and smoke passed.
- Scope: 处理代码架构审查 P1 三项问题，保持业务行为、API 路径、数据库 schema 和用户流程不变：审计/操作日志写入收敛到单一实现；`interfaces/http/support` 的注册与建表编排拆成 focused submodules；catalog 商品/价格/分组/分类边界先拆 repository port 和 route registration 文件，后续再继续拆 service/repository 内部方法。
- DEV:
  - DEV-476-AUDIT-LOG-SINGLE-SOURCE：`support.AuditInsert` / `AuditInsertTx` / `AuditService` 保留兼容门面，实际委托 `internal/infrastructure/postgres/audit.go`，防止操作日志写入逻辑双源漂移。
  - DEV-476-SUPPORT-FOCUSED-SUBMODULES：新增 auth、REQ、view-context support module 文件，`support/module.go` 只做顶层编排，不再直接串起所有 focused concern 的内部 register/ensure 调用。
  - DEV-476-CATALOG-BOUNDARY-GUARDS：`catalog.Repository` port 移到 `repository_ports.go`；business group、pricing、classification route registration 拆出独立文件；新增 architecture tests 防止回流。
- Verifier:
  - RED architecture: `go test ./internal/architecture -run 'TestAuditLogImplementationHasSingleSource|TestSupportModuleUsesFocusedSubmodules|TestCatalogBoundaryHasFocusedPortsAndRouteFiles' -count=1` failed before implementation on duplicate support audit implementation and missing focused files.
  - GREEN architecture/touched packages: same architecture test passed; `go test ./internal/interfaces/http/support ./internal/interfaces/http/catalog ./internal/application/catalog -count=1` passed.
  - GREEN full/build/check: `go test ./internal/architecture -count=1`; `go test ./...`; `npm run build --prefix frontend-vue-shell` passed with existing large chunk warning; `scripts/verify_kferp.sh changed` passed; `git diff --check` passed.
- Manual/docs: no user workflow, button, field, permission, import/export or operation-log behavior changed; no operation manual update needed. Implementation plan recorded in `docs/superpowers/plans/2026-06-12-p1-architecture-remediation.md`.
- Deployment: deployed 2026-06-12 Asia/Shanghai at `origin/develop=3904bffd45dc7fe5d3330b131aaf4e78c29510ee`; backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260612122308`. Smoke shared with PR-477: `erp_orderapp` rebuilt and restarted, container logs show startup only, unauthenticated `/app/api/req/product?limit=1` returned 401, authenticated `/app/vue-shell/?view=costing` returned 200, authenticated `/app/api/req/product?limit=5` returned 200, remote source markers exist for focused support/catalog architecture files and migration/frontend/miniapp helpers; live Browser rendered `商品价格表` with 已发布价格表、生成价格表 and 平铺价格行 content and no loading failure text.
- Last update: 2026-06-12 Asia/Shanghai

### PR-475-PRODUCTION-PLAN-ERPNEXT-WORKBENCH
- Branch: codex/production-plan-erpnext-workbench-20260612
- Owner/session: Codex / 2026-06-12
- Status: merged to `develop` and deployed to development.
- Scope: 按 ERPNext 风格优化生产计划页主交互。顶部只保留筛选和刷新；主区左侧为 `待生产需求`，右侧为 `当前生产计划`，选中库存不足商品后自动生成计划预览、BOM/工艺路线摘要和物料需求汇总；`创建生产计划` 和 `提交当前计划生成工单` 都在当前计划区完成。历史 `生产计划单据` 列表继续保留 PR-474 的状态/时间过滤、草稿复选框和批量提交能力。
- DEV:
  - DEV-475-PRODUCTION-PLAN-WORKBENCH-UI：重排 `ProducePlanView.vue` 为当前生产计划工作台；选择库存不足商品后自动调用 `/api/produce/unproduced?plan=1&selected=...` 刷新预览。
  - DEV-475-CURRENT-PLAN-SUBMIT：当前草稿计划提供 `提交当前计划生成工单`，复用 `POST /api/production-plans/submit`，payload 为 `{ ids: [currentPlan.id] }`；非草稿状态按钮置灰。
  - DEV-475-DOCS-ACCEPTANCE：同步需求、验收清单、生产手册、PR/DEV/UT/API/REV 种子和 PR-475 验收记录。
- Verifier:
  - RED frontend: `node --test src/lib/produce-plan.test.js` failed before implementation because `buildCurrentProductionPlanSubmitPayload`、`planning-workbench`、`当前生产计划`、自动预览函数和 `提交当前计划生成工单` were missing.
  - GREEN frontend targeted: `node --test src/lib/produce-plan.test.js` passed 15/15 after implementing the current plan workspace, automatic preview and current-plan submit payload.
  - RED support/docs: `go test ./internal/interfaces/http/support -run TestDev475ProductionPlanERPNextWorkbenchContracts -count=1 -v` failed before docs/seed implementation because PR-475 markers were missing.
  - GREEN support/docs: `go test ./internal/interfaces/http/support -run TestDev475ProductionPlanERPNextWorkbenchContracts -count=1 -v` passed after PR/DEV/UT/API/REV seed and docs/manual updates.
  - GREEN targeted packages: `node --test src/lib/produce-plan.test.js src/lib/work-orders.test.js` passed 20/20; `go test ./internal/application/production ./internal/interfaces/http/production ./internal/infrastructure/postgres/production ./internal/interfaces/http/support -count=1` passed.
  - GREEN full/build/check: `go test ./...` passed; `npm run build` passed with existing Vite chunk-size warning; `scripts/verify_kferp.sh changed` passed; `git diff --check` passed.
  - GREEN browser/local: local production Vue build + mock API at `http://127.0.0.1:5191/vue-shell/?view=producePlan` rendered the ERPNext-style workbench. Initial page showed top filters/refresh only, left `待生产需求`, right `当前生产计划`, lower `库存充足（只提示）` and lower `生产计划单据`; no `创建生产计划` before the workbench and no `生产建议/推荐机器/每锅数量/锅数/预计成品`. Selecting `539-454` automatically requested `/api/produce/unproduced?plan=1&selected=539-454` and displayed plan preview plus material summary. Creating draft showed `PP-PR475-001` / `草稿`; clicking `提交当前计划生成工单` called `POST /api/production-plans/submit`, changed state to `已提交工单`, and disabled the current submit button. History status/time filters and batch `提交生成工单` remained visible. Mobile viewport 390x844 stacked demand and current-plan panels without page-level horizontal overflow.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/acceptance/2026-06-12-production-plan-erpnext-workbench.md`.
- Deployment: deployed 2026-06-12 Asia/Shanghai at `origin/develop=93c67fcf0625072385bd7417db32df5cf37ab6af`; backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260612114628`. Smoke: `erp_orderapp` rebuilt and restarted, container logs show startup only, unauthenticated `/app/api/req/product?limit=1` returned 401, authenticated `/app/vue-shell/?view=producePlan` returned 200, authenticated `/app/api/production-plans?status=draft&time_field=created_at&limit=1` returned 200 with plan rows, authenticated `/app/api/produce/unproduced?plan=1&selected=539-454` returned 200 with 1 `plan_rows` and no error, PR/DEV/UT/API/REV-475 markers are visible through req APIs, deployed Vue assets contain `当前生产计划` / `待生产需求` / `提交当前计划生成工单`. Live Browser: `https://erp.qacoohee.com/app/vue-shell/?view=producePlan` rendered the workbench; selecting `PR439-20260606182321 工厂量单商品` showed plan preview and material summary in `当前生产计划`, no `input_g required` error, and no `生产建议/推荐机器/每锅数量/锅数/预计成品` in page text.
- Last update: 2026-06-12 Asia/Shanghai

### PR-474-PRODUCTION-PLAN-BULK-SUBMIT-FILTER
- Branch: codex/production-plan-bulk-submit-filter-20260611
- Owner/session: Codex / 2026-06-11
- Status: merged to `develop` and deployed to development. PR id collision with PR-473 generic manufacturing abstraction resolved as PR-474.
- Scope: 生产计划列表提交与过滤改造。`创建生产计划` 保持只创建 draft 计划；删除旧 `生成计划` 入口和行内 `提交`；生产计划列表支持状态/时间过滤、草稿计划复选框、表头三态、批量 `提交生成工单`，批量提交只处理 draft 并生成 released 工单和 pending 工序卡。通用制造抽象、BOM、工艺路线、工序、工位、旧 `/api/produce/start` 不在本需求内。
- DEV:
  - DEV-474-PRODUCTION-PLAN-FILTER-API：`GET /api/production-plans` 支持 `status`、`time_field=created_at|submitted_at|completed_at`、`from`、`to`、`limit`，默认最近 50 条并按创建时间倒序。
  - DEV-474-PRODUCTION-PLAN-BULK-SUBMIT：新增 `POST /api/production-plans/submit`，请求 `{ "ids": [...] }`，返回成功计划、失败计划和生成工单/工序卡数量；只允许 draft，非草稿和重复 ID 返回失败明细，不重复生成工单，每个成功计划沿用提交操作日志。
  - DEV-474-VUE-PLAN-SELECTION-FILTERS：Vue 生产计划列表新增过滤区、草稿复选框、表头三态和顶部批量 `提交生成工单`；删除旧 `生成计划` 和行内 `提交`；状态中文化并按颜色区分。
  - DEV-474-DOCS-ACCEPTANCE：同步需求、验收清单、生产手册、PR/DEV/UT/API/REV 种子和 PR-474 验收记录。
- Verifier:
  - RED frontend: `node --test src/lib/produce-plan.test.js` failed before implementation because `buildProductionPlanListQuery`、状态中文/颜色 helper、草稿选择三态 helper、批量提交 endpoint/payload helper 不存在，且 `ProducePlanView.vue` 仍有旧 `生成计划`、行内 `提交` 和单条提交入口。
  - RED service/API/repository: `go test ./internal/application/production -run 'TestListProductionPlansNormalizesFiltersAndDefaultLimit|TestSubmitProductionPlansBatchesDraftPlansAndReportsFailures|TestServiceRejectsInvalidProductionPlanAndWorkOrderCommands' -count=1 -v` failed before implementation because `ProductionPlanQuery.TimeField/From/To` and `SubmitProductionPlans` were missing; `go test ./internal/interfaces/http/production -run 'TestProductionPlanAPIListAcceptsStatusAndTimeFilters|TestProductionPlanAPIBatchSubmitReportsPartialResults' -count=1 -v` failed for the same API contract gap; `go test ./internal/infrastructure/postgres/production -run TestProductionPlanListSupportsStatusAndTimeFilters -count=1 -v` failed because list SQL lacked `productionPlanTimeFieldColumn` and completed-time fields.
  - RED support/docs: `go test ./internal/interfaces/http/support -run TestDev474ProductionPlanBulkSubmitFilterContracts -count=1 -v` failed before implementation because the PR-474 API, Vue and docs markers were missing.
  - GREEN targeted frontend: `node --test src/lib/produce-plan.test.js` passed 16/16.
  - GREEN targeted backend/support: `go test ./internal/application/production -run 'TestListProductionPlansNormalizesFiltersAndDefaultLimit|TestSubmitProductionPlansBatchesDraftPlansAndReportsFailures|TestServiceRejectsInvalidProductionPlanAndWorkOrderCommands' -count=1 -v`; `go test ./internal/interfaces/http/production -run 'TestProductionPlanAPIListAcceptsStatusAndTimeFilters|TestProductionPlanAPIBatchSubmitReportsPartialResults' -count=1 -v`; `go test ./internal/infrastructure/postgres/production -run TestProductionPlanListSupportsStatusAndTimeFilters -count=1 -v`; `go test ./internal/interfaces/http/support -run TestDev474ProductionPlanBulkSubmitFilterContracts -count=1 -v` passed.
  - GREEN packages/build/check: `go test ./internal/application/production ./internal/interfaces/http/production ./internal/infrastructure/postgres/production ./internal/interfaces/http/support -count=1` passed; `go test ./...` passed; `npm run build` passed with existing Vite chunk-size warning; `scripts/verify_kferp.sh changed` passed; `git diff --check` passed.
  - GREEN browser/local: local production Vue build + mock API at `http://127.0.0.1:5188/vue-shell/?view=producePlan` rendered production plan page with `创建生产计划` and `提交生成工单`, no old `生成计划` button, no row-level `提交`; filter labels `状态/时间类型/开始日期/结束日期` visible; draft row `草稿` class `status-draft` selectable, submitted row `已提交工单` class `status-submitted` disabled; selecting draft enabled batch button; clicking batch submitted via `POST /api/production-plans/submit`, refreshed row to `已提交工单` and disabled checkbox; status filter sent `?status=submitted&time_field=created_at&limit=50`.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/acceptance/2026-06-11-production-plan-bulk-submit-filter.md`.
- Deployment: deployed 2026-06-12 Asia/Shanghai at `origin/develop=0165e5aac8b88f35bb385e5e9193ce73a417a8d4`; backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260612012449`. Smoke: `erp_orderapp` up, unauthenticated `/app/api/req/product?limit=1` returned 401, authenticated `/?view=producePlan` returned 200, authenticated `/api/production-plans?status=draft&time_field=created_at&limit=1` returned draft plan rows, REQ API exposed PR/DEV-474 markers, deployed Vue assets contain `创建生产计划` / `提交生成工单` / `时间类型` / `已提交工单`. In-app Browser live navigation was blocked by the client before page load, so live page acceptance used authenticated curl plus deployed asset markers.
- Last update: 2026-06-12 Asia/Shanghai

### PR-473-GENERIC-MANUFACTURING-ABSTRACTION
- Branch: codex/generic-manufacturing-abstraction-20260612
- Owner/session: Codex / 2026-06-12
- Status: merged to `develop` and deployed to development; revalidated together with PR-474 production plan list changes.
- Scope: 剥离生产计划和工单主流程里的咖啡烘焙排产表达，按 ERPNext-style 通用制造口径展示需求、库存缺口、BOM、物料需求和工艺路线摘要。生产计划创建继续生成 draft 单据，但前端不再编辑设备、单批投入、锅数或提交 `input_by_key`；后端保留旧 `roast_plans`、`RoastMachine`、`roast_machines` 和 `/api/produce/machines` 兼容，不做数据库迁移。生产计划列表批量提交、状态过滤和提交按钮由其他 worktree 负责，本需求只做去咖啡化兼容。
- DEV:
  - DEV-473-PRODUCE-PLAN-GENERIC-UI：生产计划页移除 `生产建议` 区块、设备/锅数/最终投料编辑和 `/api/produce/machines` 请求；计划预览保留商品、订单、规格、需求、库存、缺口、BOM 预期、计划投料、物料需求和工艺路线摘要。
  - DEV-473-PRODUCTION-PLAN-CREATE-PAYLOAD：`创建生产计划` 前端只提交 `from`、`to`、`customer_id`、`selected`、`source_type`；不再由前端组装 `input_by_key`，后端继续按默认 BOM/损耗率/缺口计算计划投料和物料快照。
  - DEV-473-WORK-ORDER-GENERIC-MAIN-COLUMNS：生产工单页主列改成工单、商品、BOM/工艺路线、工序摘要、计划数量、实际损耗、WIP、状态；历史 `roast_level` 兼容字段只作为 `工艺参数 / 商品生产配置快照` 展示，不作为咖啡烘焙主列。
  - DEV-473-DOCS-ACCEPTANCE：同步需求、验收清单、生产手册、PR/DEV 种子和 PR-473 验收记录，明确咖啡、包装盒、童装作为配置示例。
- Verifier:
  - RED frontend: `node --test src/lib/produce-plan.test.js src/lib/work-orders.test.js` failed before implementation because `buildProductionPlanCreatePayload` still emitted `input_by_key`, `ProducePlanView.vue` still displayed `生产建议/推荐机器/每锅数量/锅数/预计成品`, and `WorkOrdersView.vue` still displayed `工艺建议/建议设备/建议锅次`.
  - RED support/docs: `go test ./internal/interfaces/http/support -run 'TestDev473GenericManufacturingAbstractionContracts|TestProducePlanCapacitySuggestionCompatibilitySourceGuard' -count=1` failed before implementation because production plan page still consumed roast capacity suggestions and PR-473 docs/manual markers were missing.
  - GREEN frontend: `node --test src/lib/produce-plan.test.js src/lib/work-orders.test.js` passed 12/12 after removing roast suggestion UI/data flow and changing work-order main columns to generic manufacturing.
  - GREEN API/backend: `go test ./internal/application/production ./internal/infrastructure/postgres/production ./internal/interfaces/http/production -count=1` passed; `go test ./internal/interfaces/http/support -count=1` passed; `go test ./...` passed.
  - Build/check: `npm run build` passed with existing Vite chunk-size warning; `scripts/verify_kferp.sh changed` passed; `git diff --check` passed.
  - Browser: local Vite + mock API at `http://127.0.0.1:5183/vue-shell/` passed. Production plan page rendered stock shortage, material summary, `BOM摘要`, `计划投料(g)`, `工艺路线摘要`, and did not show roast suggestion words. Captured `POST /api/production-plans` body was `{"from":"","to":"","customer_id":0,"selected":["539-454"],"source_type":"erp_order"}` with no `input_by_key`. Work orders page rendered `BOM/工艺路线`, `工序摘要`, `工艺参数`, `商品生产配置快照`, packaging route operations, and did not show `工艺建议/建议设备/建议锅次`.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/acceptance/2026-06-12-generic-manufacturing-abstraction.md`.
- Deployment: deployed with `origin/develop=0165e5aac8b88f35bb385e5e9193ce73a417a8d4`; backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260612012449`. Smoke shared with PR-474: production plan page route 200 under BasicAuth, production plan API readable, PR-473/PR-474 docs and req markers present, container logs clean after restart.
- Last update: 2026-06-12 Asia/Shanghai

### PR-471-MANUFACTURING-PHASE1-COMPLETION
- Branch: codex/manufacturing-phase1-complete-20260611-v2
- Owner/session: Codex / 2026-06-11
- Status: implemented locally; targeted tests, full Go tests, frontend build, changed verifier and local CDP browser acceptance passed. Not merged or deployed.
- Scope: 按 ERPNext 风格补完制造 Phase 1 最小闭环：商品档案按商品设置默认生产 BOM；工序和工作中心成为主数据；工艺路线/模板操作行引用主数据并保留名称快照；价格试算、生产计划和新工单统一默认 BOM 优先级；新工单冻结 BOM 版本、工艺路线、工序和工作中心。
- DEV:
  - DEV-471-DEFAULT-PRODUCTION-BOM：新增 `PUT /api/products/:id/default-production-bom`，商品档案拆分 `可生产该商品的 BOM` 与 `作为组件被哪些 BOM 使用`，设默认写 `product_production_configs` 并同步 legacy binding，操作日志 action 为 `set_default_production_bom`。
  - DEV-471-ROUTING-MASTER-DATA：新增 `manufacturing_operations`、`manufacturing_workstations`，工艺模板/路线行增加 `operation_id`、`workstation_id`，前端从主数据选择并保存名称快照。
  - DEV-471-WORK-ORDER-FREEZE：成本试算、生产计划和工单创建统一使用 `商品生产配置默认 BOM > legacy binding > 最新 published 产出 BOM fallback`；新工单优先冻结商品生产配置绑定的工艺路线。
- Verifier:
  - RED support: `go test ./internal/interfaces/http/support -run TestDev471ManufacturingPhase1CompletionContracts -count=1` failed before implementation because PR-471 markers/default BOM/API/route freeze markers were missing.
  - RED backend source: `go test ./internal/infrastructure/postgres/manufacturing ./internal/infrastructure/postgres/production ./internal/infrastructure/postgres/costing -run 'TestManufacturingSchemaAddsOperationAndWorkstationMasterData|TestWorkOrderFreezesProcessRouteAndUsesDefaultBomPriority|TestPricingRuleTrialProductionCostUsesProductDefaultBomBeforeOutputFallback' -count=1` failed before implementation.
  - RED frontend: `node --test src/lib/product-settings.test.js` failed before implementation because 商品档案配置抽屉 still only showed `被哪些 BOM 使用`.
  - GREEN support/backend source: the same support and backend source tests passed after implementation.
  - GREEN backend packages: `go test ./internal/application/bom ./internal/infrastructure/postgres/bom ./internal/interfaces/http/bom -count=1`; `go test ./internal/application/manufacturing ./internal/infrastructure/postgres/manufacturing ./internal/interfaces/http/manufacturing -count=1`; `go test ./internal/infrastructure/postgres/costing ./internal/infrastructure/postgres/production -count=1`; `go test ./...` passed.
  - GREEN frontend/build/check: `node --test src/lib/work-orders.test.js src/lib/product-settings.test.js src/lib/bom.test.js src/lib/menu-ia.test.js` passed 160/160; `npm run build` passed with existing Vite chunk-size warning; `scripts/verify_kferp.sh changed` passed.
  - GREEN browser/local: production Vue build + mock API + Chrome DevTools Protocol rendered 商品档案、工艺模板、生产工单；商品档案配置抽屉显示 `可生产该商品的 BOM` / `作为组件被哪些 BOM 使用`，点击 `设为默认` sent `PUT /api/products/1/default-production-bom` with `production_bom_id` and `production_bom_version_id`; 工艺模板页显示工序/工作中心主数据计数和快照字段；生产工单页显示冻结 BOM、`工艺路线 #30` and frozen operation/workstation text.
  - RED bugfix: `go test ./internal/application/production -run TestStartDefaultsSelectedNeedInputWhenPlanRowHasNoEditableRoastInput -count=1 -v` failed because selected `539-454` without explicit `input_by_key` still returned `投料数必须大于0`.
  - GREEN bugfix: the same application test passed after `Start` stopped requiring every selected row to submit explicit `input_g` and allowed repository default input calculation.
  - RED follow-up bugfix: deployed API `POST /app/api/production-plans` with selected `539-454` and empty `input_by_key` returned `{"error":"input_g required for 539-454"}`; `node --test src/lib/produce-plan.test.js` failed because `创建生产计划` was disabled by `!planReady`; `go test ./internal/infrastructure/postgres/production -run TestProductionPlanCreateAllowsDefaultInputForSelectedRows -count=1 -v` failed on the same `input_g required` guard.
  - GREEN follow-up bugfix: frontend `创建生产计划` stays actionable after selecting rows and auto-generates the plan if needed; formal production plan creation now delegates missing explicit input to the default input calculation. Targeted frontend/backend tests passed.
  - RED follow-up service guard: after deploy, live `POST /app/api/production-plans` still returned `input_g required for 539-454`; `go test ./internal/application/production -run TestCreateProductionPlanDefaultsSelectedNeedInputWhenPlanRowHasNoEditableRoastInput -count=1 -v` reproduced the remaining service-layer guard.
  - GREEN follow-up service guard: service-layer `CreateProductionPlan` now only verifies that at least one row is selected and lets missing `input_by_key` continue to repository default input calculation; the new service test passed.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-11-manufacturing-phase1-completion.md`.

### PR-472-MANUFACTURING-PRODUCTION-PLAN-WORKORDER-LIFECYCLE
- Branch: codex/manufacturing-production-plan-workorder-lifecycle-20260611
- Owner/session: Codex / 2026-06-11
- Status: implementing with TDD; original plan used PR-471, but latest develop already owns `PR-471-MANUFACTURING-PHASE1-COMPLETION`; `scripts/reserve_req_id.sh` now returns `PR-472`, so this lifecycle requirement is renumbered to keep PR/DEV/UT/API/REV tables unique.
- Scope: 一期生产链路，把现有“生产计划/开始生产”前移为正式 `生产计划 -> 生产工单 -> 工序卡 -> 开始生产` 单据链。新增 production_plans / production_plan_items，计划提交生成 released 工单和 pending 工序卡，工单开始生产后才创建 produce_running_items、WIP 占用并进入 running。保留旧 `/api/produce/start` 兼容入口。二期/三期内容不做：Stock Entry 单据化、甘特图、产能排程、班组计时、工序暂停。
- DEV:
  - DEV-472-PRODUCTION-PLAN-SCHEMA-REPOSITORY：新增生产计划/计划行 schema、仓储和快照字段；调整 work_orders.running_item_id 为未开工可空/默认 0，并以 running_item_id > 0 partial unique 保持已开工唯一约束。
  - DEV-472-PLAN-SUBMIT-WORKORDER-JOBCARDS：计划提交生成 released 工单，冻结商品/BOM/工艺路线/组件需求/生产配置/客户商品快照，并按冻结工艺路线生成 pending 工序卡。
  - DEV-472-WORKORDER-START-LIFECYCLE：新增 `POST /api/work-orders/:id/start`，只允许 released 工单开始；开始后复用现有 WIP/生产中/完工链路，创建 running item、WIP 占用并把工单置为 running，重复开始 fail-closed。
  - DEV-472-LEGACY-PRODUCE-START-COMPAT：保留旧 `POST /api/produce/start`，内部走临时计划 -> 工单 -> 开始生产，旧页面和测试语义不断裂。
  - DEV-472-VUE-PRODUCTION-PLAN-WORKORDERS：Vue 生产计划页提供计划列表、新建计划、计划详情、提交生成工单；生产工单页支持 draft/released/running/completed/cancelled 筛选和 released 工单“开始生产”动作。
  - DEV-472-DOCS-ACCEPTANCE：同步需求、验收清单、生产/成本手册、PR/DEV 种子和 PR-472 验收记录。
- Verifier:
  - RED schema: `go test ./internal/infrastructure/postgres/production -run 'TestProductionPlanSchemaCreatesFormalPlanTables|TestWorkOrderSchemaAllowsReleasedOrdersBeforeRunningItem' -count=1` failed before implementation because `production_plans` / `production_plan_items` were missing and `work_orders.running_item_id` was still `BIGINT NOT NULL UNIQUE`.
  - RED service: `go test ./internal/application/production -run 'TestServiceOwnsFormalProductionPlanWorkOrderLifecycle|TestServiceRejectsInvalidProductionPlanAndWorkOrderCommands' -count=1` failed before implementation because plan/work-order command DTOs were undefined.
  - RED API: `go test ./internal/interfaces/http/production -run 'TestProductionPlanAPICreatesListsAndSubmitsFormalPlan|TestWorkOrderStartAPIStartsReleasedWorkOrder|TestProductionPlanRepositoryCreatesSubmitsAndStartsFormalLifecycle|TestLegacyProduceStartAPIUsesTemporaryPlanAndStillStartsProduction' -count=1` failed before implementation because the formal plan and work-order start application/API contracts were missing.
  - RED frontend: `node --test src/lib/produce-plan.test.js src/lib/work-orders.test.js` failed before implementation because `buildProductionPlanCreatePayload` was missing and `src/lib/work-orders.js` did not exist.
  - RED support/docs: `go test ./internal/interfaces/http/support -run TestDev472ManufacturingProductionPlanLifecycleContracts -count=1` failed because PR-472 manual/docs markers were not wired.
  - GREEN targeted backend: `go test ./internal/application/production -count=1`; `go test ./internal/infrastructure/postgres/production -count=1`; `go test ./internal/interfaces/http/production -count=1` passed.
  - GREEN targeted frontend: `node --test src/lib/produce-plan.test.js src/lib/work-orders.test.js` passed 15/15.
  - GREEN support/docs: `go test ./internal/interfaces/http/support -run TestDev472ManufacturingProductionPlanLifecycleContracts -count=1` passed.
  - GREEN full/build/check: `go test ./...` passed; `npm run build` passed with existing Vite plugin-timing and chunk-size warnings; `scripts/verify_kferp.sh changed` exited 0; `git diff --check` passed.
  - Browser: local Vue shell + mocked API at `http://127.0.0.1:5177/vue-shell/?view=producePlan` passed: created `PP-0000000001`, submitted to released `WO-PP-0000000001-0000000001`, started via `POST /api/work-orders/77/start` into `PB-PR472-001`, did not call `/api/produce/start` from new UI, and job cards showed coffee `烘焙/包装`, packaging `印刷/模切/糊盒`, clothing `裁剪/缝制/质检`. Screenshots: `/tmp/kferp-pr472-browser-evidence/01-production-plan-created.png`; `/tmp/kferp-pr472-browser-evidence/02-work-order-started.png`; `/tmp/kferp-pr472-browser-evidence/03-job-cards-routes.png`.
  - Manual: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-06-11-manufacturing-production-plan-workorder-lifecycle.md`.
  - Review/acceptance: `REV-472-MANUFACTURING-PRODUCTION-PLAN-WORKORDER-LIFECYCLE` seeded; Van review pending.
- Deployment:
- Last update: 2026-06-11 Asia/Shanghai

### PR-469-PRICE-LIST-PUBLISH-NO-RESPONSE
- Branch: codex/price-list-publish-no-response-20260611
- Owner/session: Codex / 2026-06-11
- Status: implementing follow-up from browser QA; local product-row BOM warning fix verified, pending full checks, merge, deploy and live browser acceptance.
- Scope: 商品价格表 `发布价格表` 按钮在不可发布状态下必须反馈阻断原因，修复存在 `BOM已失效` 等提示时点击发布没有任何反馈的问题。BOM失效不在顶部汇总提示，必须下沉到具体商品行，提示去商品档案重新选择可用 BOM，并说明失效 BOM 不能重新启用、只能复制成新 BOM 后选择。发布快照和后端发布接口不改。
- DEV:
  - DEV-469-PRICE-LIST-PUBLISH-BLOCKED-REASON：发布按钮仅发布中禁用；点击时统一校验空预览、版本号、客户、BOM 已失效和平铺价格行完整性。BOM失效时滚动定位到具体商品行提示，并提供商品档案跳转；其他阻断原因显示在按钮附近和页面错误提示。
  - DEV-469-DOCS-ACCEPTANCE：同步需求、验收清单、成本手册、PR/DEV 种子和 PR-469 验收记录。
- Verifier:
  - RED browser: deployed `https://erp.qacoohee.com/app/vue-shell/?view=costing&pr468=1` 存在 `BOM已失效：1 款产品依赖的 BOM 已失效...`，`发布价格表` 按钮 enabled；点击后无 `.error`、无 `.ok`、无弹窗、console error 0。
  - RED frontend: `node --test src/lib/costing-bean-list-version-ui.test.js` failed because `CostingView.vue` lacked `priceListPublishBlockedReason`.
  - RED support: `go test ./internal/interfaces/http/support -run TestDev469PriceListPublishNoResponseContracts -count=1` failed because PR-469 docs/markers were missing.
  - RED browser follow-up: deployed `https://erp.qacoohee.com/app/vue-shell/?view=costing&pr469=1` still displayed top banner `BOM已失效：1 款产品依赖的 BOM 已失效，发布价格表前请先重新启用 BOM。`; Van要求 BOM失效不要在顶部提示，要在具体商品下提示重新选择 BOM，并跳转商品档案；BOM 不支持启用，只支持复制成新 BOM 使用。
  - RED frontend follow-up: `node --test src/lib/costing-bean-list-version-ui.test.js` failed while the page still used top-level `inactiveBomWarningCount` and old `重新启用 BOM` wording.
  - RED support follow-up: `go test ./internal/interfaces/http/support -run TestDev469PriceListPublishNoResponseContracts -count=1` failed because docs did not include product-row BOM warning and 商品档案 jump behavior.
  - GREEN frontend: `node --test src/lib/costing-bean-list-version-ui.test.js` passed 26/26.
  - GREEN frontend combined: `node --test src/lib/product-settings.test.js src/lib/costing-bean-list-version-ui.test.js src/lib/product-bean-list-split.test.js` passed 174/174.
  - GREEN support: `go test ./internal/interfaces/http/support -run TestDev469PriceListPublishNoResponseContracts -count=1` and `go test ./internal/interfaces/http/support -count=1` passed.
  - GREEN backend/build/check: `go test ./...` passed; `npm run build` passed with existing Vite chunk-size warning; `scripts/verify_kferp.sh changed` exited 0; `git diff --check` passed.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-06-11-price-list-publish-no-response.md`.

### PR-468-PRICING-RULE-LIST-ACTIONS-UX
- Branch: codex/pricing-rule-list-actions-ux-20260611
- Owner/session: Codex / 2026-06-11
- Status: locally verified; pending merge to develop, deploy and live smoke.
- Scope: 商品价格管理模板列表操作调整。价格试算从每行按钮移到顶部 `价格试算`，位于 `新建价格计算模板` 左侧；试算抽屉内选择启用的价格计算模板。模板行不再显示独立 `编辑模板`，点击模板名称进入编辑。停用模板置灰，复制按钮不置灰，复制后生成启用的新模板。
- DEV:
  - DEV-468-PRICING-RULE-TRIAL-LAUNCHER：顶部 `价格试算` 打开试算抽屉，抽屉内用 `试算模板` 下拉选择启用模板，移除行内 `试算`。
  - DEV-468-PRICING-RULE-NAME-EDIT-COPY-INACTIVE：模板名称作为编辑入口；新增行内 `复制`；停用行置灰但复制按钮保持可用；复制走现有 pricing rule 创建 API 并生成启用模板。
  - DEV-468-DOCS-ACCEPTANCE：同步需求、验收清单、成本手册、PR/DEV 种子和 PR-468 验收记录。
- Verifier:
  - RED frontend: `node --test src/lib/product-settings.test.js` failed before implementation because `buildPricingRuleCopyPayload` did not exist and the ProductSettings pricing rule pane still used row-level `试算/编辑模板`.
  - RED support: `go test ./internal/interfaces/http/support -run TestDev468PricingRuleListActionsUXContracts -count=1` failed before implementation because PR-468 docs/markers were missing.
  - GREEN frontend: `node --test src/lib/product-settings.test.js` passed 130/130.
  - GREEN support: `go test ./internal/interfaces/http/support -run TestDev468PricingRuleListActionsUXContracts -count=1` passed.
  - GREEN support compatibility: `go test ./internal/interfaces/http/support -count=1` passed after updating the older PR-444 contract from the removed row-level `编辑模板` label to the template-name edit marker.
  - GREEN API contract: `go test ./internal/interfaces/http/catalog -run TestProductPricingRuleAPICopyCreateActivatesCopiedTemplate -count=1` passed, confirming copied pricing-rule creation returns active templates through `POST /api/product-pricing-rules`.
  - GREEN backend/unit: `go test ./...` in `orderapp-remote` passed.
  - GREEN build/check: `npm run build` passed with existing Vite chunk-size warning; `scripts/verify_kferp.sh changed` passed; `git diff --check` passed.
  - GREEN browser/local: production Vue build + mock API + Chrome DevTools Protocol rendered 商品价格管理 with top `价格试算`, no row-level `试算/编辑模板`, visible `复制`, inactive row opacity `0.42`, inactive copy button opacity `1`, and trial selector containing only active pricing templates.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-06-11-pricing-rule-list-actions-ux.md`.

### PR-467-PRICE-LIST-GENERATION-PERSISTENCE-PREVIEW-GROUP-FIX
- Branch: codex/price-list-pricing-rule-id-positive-fallback-20260611 (current follow-up); previous branches codex/price-list-trial-product-key-fallback-20260611, codex/price-list-pricing-rule-inherited-preview-20260611, codex/price-list-flat-row-product-id-fix-20260610, codex/price-list-product-override-trial-refresh-20260610, codex/price-list-persistence-preview-group-fix-20260610 and codex/price-list-redrock-trial-request-fix-20260610
- Owner/session: Codex / 2026-06-11
- Status: sixth follow-up fixed locally after CDP browser validation showed the page did not send any `pricing-rule-trial` request for `熟豆-红岩拼配`; targeted tests and build/check passed. Pending commit, push, merge, redeploy and live browser acceptance.
- Scope: 修复商品价格表生成区回归：`熟豆-红岩拼配` 选择按价格模板或按阶梯价模板计价后，价格表预览必须显示价格；修改计价方式和模板后刷新界面不能回退；商品档案中把 `熟豆-红岩拼配` 放到 `咖啡熟豆 / 意式拼配豆` 后，重新部署或刷新商品价格表不能又显示到未分类。
- DEV:
  - DEV-467-PRICE-LIST-DRAFT-PERSISTENCE：商品价格表生成草稿按工作台、归属客户和商品类型 key 保存计价方式、默认模板、分类覆盖、商品覆盖和手工价格覆盖，切换类型或刷新后恢复。
  - DEV-467-PRICE-LIST-TIER-TRIAL-APPLY：平铺价格行在 `pricing_rule` 和 `tier_template` 两种模式下都回填 pricing-rule-trial 成功结果，避免阶梯模板试算价生成了但预览仍为空。
  - DEV-467-PRICE-LIST-PRODUCT-GROUP-TEMPLATE：商品价格表和商品档案只使用 `product_catalog` 用途的商品分组模板，并优先选择有商品归类的模板，避免错选系统默认/非商品模板导致商品看起来回到未分类。
  - DEV-467-DOCS-ACCEPTANCE：同步需求、验收清单、成本手册、PR/DEV 种子和 PR-467 验收记录。
- Verifier:
  - FOLLOW-UP RED browser/API: 线上页面只向 `/app/api/costing/pricing-rule-trial` 发送 `product_id=539` 请求；直接 API 请求 `product_id=550` + `pricing_rule_id=11` 返回 `kg=92.03`、`lb=42.64`，说明红岩缺价是页面 trial 请求队列漏触发。
  - FOLLOW-UP RED frontend: `node --test src/lib/costing-bean-list-version-ui.test.js` failed because `CostingView.vue` lacked `priceListPricingRuleTrialRequestsForRows` / `watch(priceListFlatRows)` post/immediate guard.
  - FOLLOW-UP GREEN frontend: `node --test src/lib/costing-bean-list-version-ui.test.js src/lib/product-settings.test.js` passed 150/150 after adding the flat-row watcher.
  - FOLLOW-UP 2 RED browser/API: `node /private/tmp/kferp-pr467-pricing-rule-draft-check.mjs` against deployed development restored the `熟豆-红岩拼配` product override UI but only sent pricing-rule-trial for `product_id=539`; the redrock flat row stayed `0`.
  - FOLLOW-UP 2 RED frontend: `node --test src/lib/costing-bean-list-version-ui.test.js` failed because restored product template overrides had no explicit post-render pricing-rule trial refresh scheduler.
  - FOLLOW-UP 2 GREEN frontend: `node --test src/lib/costing-bean-list-version-ui.test.js` passed 22/22 after adding `schedulePriceListPricingRuleTrialRefresh()` and calling it from draft restore/product/category/default pricing setters.
  - FOLLOW-UP 2 GREEN frontend combined: `node --test src/lib/costing-bean-list-version-ui.test.js src/lib/product-settings.test.js` passed 151/151.
  - FOLLOW-UP 2 GREEN build/check: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with the existing Vite chunk-size warning; `git diff --check` passed.
  - FOLLOW-UP 2 DEPLOYED BUT FAILED browser: deployed `origin/develop=f935e0cb86f2b9f574615d6dbb8b46cca91b6c50`; post-deploy browser scripts still showed only `product_id=539` trial requests and redrock flat row `0`.
  - FOLLOW-UP 3 RED frontend: `node --test src/lib/costing-bean-list-version-ui.test.js` failed because `priceListFlatRowsFromGroups` did not use `item.id` as the product id fallback, so restored product overrides could be visible in the picker but not match preview flat rows.
  - FOLLOW-UP 3 GREEN frontend: `node --test src/lib/costing-bean-list-version-ui.test.js` passed 22/22 after flat rows use `item.id` fallback and `itemProductID` also recognizes `productId`.
  - FOLLOW-UP 4 POSITIVE API: `POST /api/costing/pricing-rule-trial` with `pricing_rule_id=11`, `product_id=550` returned `熟豆-红岩拼配`, default BOM `BOM-004014 / V002 / 723`, `lb=42.64` and `kg=92.03`, proving `咖啡熟豆磅装模板` and 红岩产出 BOM can calculate.
  - FOLLOW-UP 4 BROWSER READ: current deployed 商品价格表 DOM showed 红岩平铺行 already resolved to `按价格计算模板计算：价格表` + `咖啡熟豆磅装模板` + `/kg`, but final price remained empty; inheritance reached the flat row and the missing piece is trial result recovery/backfill.
  - FOLLOW-UP 4 RED frontend: `node --test orderapp-remote/frontend-vue-shell/src/lib/costing-bean-list-version-ui.test.js` failed because current-row pricing-rule trial error cache could not be cleared on user pricing changes, and flat-row price unit did not include product-level `quote_unit`/`price_unit` before package fallback.
  - FOLLOW-UP 4 GREEN frontend: `node --test orderapp-remote/frontend-vue-shell/src/lib/costing-bean-list-version-ui.test.js` passed 24/24 after scheduled pricing-rule trial refresh clears current-row error cache and flat rows derive units from product-level quote/price/inventory unit before `spec_g` fallback.
  - FOLLOW-UP 4 DEPLOYED BUT FAILED browser: deployed `origin/develop=f88b43ba735eaaf1c4ba80663eb64ad7d9d8f148`; post-deploy browser read still showed 红岩 flat row input `0` while PR439 flat row used existing snapshot `39.9`, so pricing-rule trial was still not applied to redrock.
  - FOLLOW-UP 5 RED frontend: `node --test orderapp-remote/frontend-vue-shell/src/lib/product-settings.test.js orderapp-remote/frontend-vue-shell/src/lib/costing-bean-list-version-ui.test.js` failed because `priceTablePricingRuleTrialPayload` treated `product_id: 0` as terminal and did not fall back to numeric `product_key: "550"`.
  - FOLLOW-UP 5 GREEN frontend: `node --test orderapp-remote/frontend-vue-shell/src/lib/product-settings.test.js orderapp-remote/frontend-vue-shell/src/lib/costing-bean-list-version-ui.test.js` passed 155/155 after pricing-rule trial payload and flat-row product ids fall back to numeric product keys.
  - FOLLOW-UP 5 GREEN build/check: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with the existing Vite chunk-size warning; `git diff --check` passed.
  - FOLLOW-UP 6 ROOT CAUSE: independent Chrome DevTools Protocol browser reproduction with the same `按价格计算模板计算 / 咖啡熟豆磅装模板` state showed zero `/api/costing/pricing-rule-trial` requests. The flat row carried `pricing_rule_id=11` but also `tier_pricing_rule_id=0`; `priceTablePricingRuleTrialPayload` used nullish fallback for pricing-rule id, treated `0` as terminal, returned `null`, and skipped the request queue.
  - FOLLOW-UP 6 RED frontend: `node --test orderapp-remote/frontend-vue-shell/src/lib/product-settings.test.js` failed because a `pricing_rule` row with `tier_pricing_rule_id: 0` returned `null` instead of falling back to `pricing_rule_id`.
  - FOLLOW-UP 6 GREEN frontend: `node --test orderapp-remote/frontend-vue-shell/src/lib/product-settings.test.js` passed 131/131 after pricing-rule id selection changed to first positive id fallback.
  - FOLLOW-UP 6 GREEN frontend combined: `node --test orderapp-remote/frontend-vue-shell/src/lib/costing-bean-list-version-ui.test.js orderapp-remote/frontend-vue-shell/src/lib/bean-list-pdf.test.js` passed 51/51.
  - FOLLOW-UP 6 GREEN build/check: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with the existing Vite chunk-size warning; `scripts/verify_kferp.sh changed` passed; `git diff --check` passed.
  - RED support: `go test ./internal/interfaces/http/support -run TestDev467PriceListGenerationPersistencePreviewGroupFixContracts -count=1` failed because `req_store.go` lacked `PR-467-PRICE-LIST-GENERATION-PERSISTENCE-PREVIEW-GROUP-FIX`.
  - GREEN frontend: `node --test src/lib/product-price-list-draft.test.js src/lib/costing-bean-list-version-ui.test.js` passed 22/22.
  - GREEN frontend: `node --test src/lib/product-price-list-selection.test.js src/lib/product-price-list-types.test.js src/lib/business-grouping.test.js src/lib/product-settings.test.js` passed 145/145.
  - GREEN support/API contract: `go test ./internal/interfaces/http/support -run TestDev467PriceListGenerationPersistencePreviewGroupFixContracts -count=1` passed.
  - GREEN backend/unit: `go test ./...` in `orderapp-remote` passed.
  - GREEN build/check: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing Vite chunk-size/plugin timing warnings; `scripts/verify_kferp.sh changed` and `git diff --check` passed.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-06-10-price-list-generation-persistence-preview-group-fix.md`.
- Last update: 2026-06-11 Asia/Shanghai

### PR-466-PRICE-LIST-TIER-TEMPLATE-TRIAL-PREVIEW
- Branch: codex/price-list-tier-template-trial-preview-20260610
- Owner/session: Codex / 2026-06-10
- Status: ready for integration; local RED/GREEN frontend unit test, support contract, Go unit tests, Vue build and changed verifier passed. Browser/system acceptance intentionally skipped per Van request; Van will validate deployed UI.
- Scope: 修复商品价格表预览：商品使用 `按阶梯模板价计算` 时，阶梯模板的每个档位如果引用价格计算模板，也必须调用商品价格管理同一套价格计算模板试算接口。`红岩拼配` 引用 `咖啡熟豆` 阶梯价模板，两个阶梯都引用 `咖啡熟豆磅装模板` 时，两个阶梯都应显示试算单价；当前模板公式相同时两个阶梯单价一致。
- DEV:
  - DEV-466-TIER-TEMPLATE-TRIAL-PAYLOAD：`tier_template` 平铺价格行使用 `tier_pricing_rule_id/pricing_rule_id` 构造 pricing-rule-trial 请求。
  - DEV-466-TIER-TEMPLATE-TRIAL-APPLY：试算成功后把最终价、报价单位和库存换算回填到该阶梯行。
- Verifier:
  - RED frontend: `node --test src/lib/product-settings.test.js` failed because `priceTablePricingRuleTrialPayload` returned `null` for `pricing_mode=tier_template`.
  - GREEN frontend: `node --test src/lib/product-settings.test.js` passed 129/129.
  - GREEN frontend combined: `node --test src/lib/product-settings.test.js src/lib/bean-list-pdf.test.js src/lib/costing-bean-list-version-ui.test.js` passed 176/176.
  - GREEN support: `go test ./internal/interfaces/http/support -run 'TestDev46[56]' -count=1` passed.
  - GREEN backend/unit: `go test ./...` in `orderapp-remote` passed.
  - GREEN build/check: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing chunk-size/plugin timing warnings; `scripts/verify_kferp.sh changed` and `git diff --check` passed.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-06-10-price-list-tier-template-trial-preview.md`.
- Last update: 2026-06-10 Asia/Shanghai

### PR-465-PRICE-LIST-PRICING-RULE-PREVIEW
- Branch: codex/price-list-pricing-rule-preview-fix-20260610
- Owner/session: Codex / 2026-06-10
- Status: ready for integration; local RED/GREEN frontend unit tests, Go support contract, Go unit tests, Vue build and changed verifier passed. Browser/system acceptance intentionally skipped per Van request; Van will validate deployed UI.
- Scope: 修复商品价格表预览：商品行选择 `按价格模板计算` / `按价格计算模板计算` 时，价格表平铺价格行必须调用与商品价格管理模板 `试算` 相同的 `/api/costing/pricing-rule-trial`，把试算出的最终价、报价单位、库存单位/换算和成本来源快照写回预览与 PDF 数据。`熟豆-红岩拼配` 选择 `咖啡熟豆磅装模板` 后，价格表预览应显示该模板试算出的价格，不再因为没有旧来源档位价而显示为空或 0。
- DEV:
  - DEV-465-PRICE-LIST-PRICING-RULE-TRIAL：价格表平铺价格行从 `pricing_rule_id/product_id/customer_id/bom_version_id/operation_template_id/quote_unit` 构造试算请求，并缓存成功/失败结果，失败不循环重试。
  - DEV-465-PRICE-LIST-PREVIEW-FLAT-ROWS：预览和 PDF 从平铺价格行回填商品价格列表，让按价格模板计算出的基础价进入 `item.prices` 和价格快照。
  - DEV-465-DOCS-ACCEPTANCE：同步需求、验收清单、成本手册和 PR-465 验收记录。
- Verifier:
  - RED frontend: `node --test src/lib/product-settings.test.js` initially failed because `applyPricingRuleTrialToPriceTableRow` export was missing.
  - RED frontend: `node --test src/lib/bean-list-pdf.test.js` initially failed because `applyPriceListFlatRowsToBeanListPdfGroups` export was missing.
  - RED frontend follow-up: `node --test src/lib/costing-bean-list-version-ui.test.js` failed before failed trial requests were cached as terminal error states.
  - GREEN targeted frontend: `node --test src/lib/product-settings.test.js`; `node --test src/lib/bean-list-pdf.test.js`; `node --test src/lib/costing-bean-list-version-ui.test.js` passed.
  - GREEN frontend combined: `node --test src/lib/product-settings.test.js src/lib/bean-list-pdf.test.js src/lib/costing-bean-list-version-ui.test.js` passed 175/175.
  - GREEN support: `go test ./internal/interfaces/http/support -run 'TestDev46[345]' -count=1` passed.
  - GREEN backend/unit: `go test ./...` in `orderapp-remote` passed.
  - GREEN build/check: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing chunk-size/plugin timing warnings; `scripts/verify_kferp.sh changed` and `git diff --check` passed.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-06-10-price-list-pricing-rule-preview.md`.
- Last update: 2026-06-10 Asia/Shanghai

### PR-464-PRICE-LIST-PICKER-SELECTION-PREVIEW-FIX
- Branch: codex/price-list-selection-preview-fix-20260610
- Owner/session: Codex / 2026-06-10
- Status: implementing; local RED/GREEN frontend unit tests captured. Browser/system acceptance intentionally skipped per Van request; Van will validate deployed UI.
- Scope: 修复商品价格表生成区：顶部选择商品类型后，选品状态使用该 product_catalog 类型自己的 key 默认全选当前类型商品；`选择分类和产品` 只展示当前类型相关分类/商品，不展示其他类型空分类；勾选父类会包含子类商品并驱动预览动态更新；收起父类时子类分类行一起隐藏。
- DEV:
  - DEV-464-PRICE-LIST-SELECTION-KEY：product_catalog 顶层类型使用 `product-catalog:*` 选择状态 key，避免默认全选写到旧 `legacy:commercial` 后预览为空。
  - DEV-464-PRICE-LIST-PICKER-SCOPE：选品树过滤掉当前类型外的空分类，同时保留有商品子类的父类。
  - DEV-464-PRICE-LIST-CASCADE-SELECTION-COLLAPSE：父类勾选统计包含子类商品；预览按实际选中子类分类动态更新；父类收起时隐藏子类行。
- Verifier:
  - RED frontend: `node --test src/lib/product-price-list-types.test.js` initially failed because `priceListSelectionStateKey` was missing.
  - RED frontend: `node --test src/lib/product-price-list-selection.test.js` initially failed because picker selection helper module was missing.
  - RED frontend: `node --test src/lib/costing-bean-list-version-ui.test.js` initially failed because `CostingView.vue` did not use product-catalog selection/cascade helpers.
  - GREEN frontend: `node --test src/lib/product-price-list-types.test.js src/lib/product-price-list-selection.test.js src/lib/costing-bean-list-version-ui.test.js src/lib/bean-list-pdf.test.js` passed 58/58.
  - GREEN support: `go test ./internal/interfaces/http/support -run 'TestDev46[34]' -count=1` passed.
  - GREEN build: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing chunk-size warning.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-06-10-price-list-picker-selection-preview-fix.md`.
- Last update: 2026-06-10 Asia/Shanghai

### PR-463-PRICE-LIST-PRODUCT-CATALOG-USAGE-CLEANUP
- Branch: codex/price-list-product-usage-cleanup-20260610
- Owner/session: Codex / 2026-06-10
- Status: ready for integration; local unit verification passed. Browser/system acceptance intentionally skipped per Van request; Van will validate deployed UI.
- Scope: 商品价格表顶部商品类型优先按商品档案 `product_catalog` 商品分组顶层大类生成；归在 `咖啡熟豆 / 意式拼配豆` 的 `熟豆-红岩拼配` 必须在商品价格表中可见，不再被旧 `熟豆 / 默认熟豆` 分类藏到其他入口。ERP 商品价格表版本列表删除用途筛选和用途列，固定查询 `factory_supply` 供货版本；`customer_resale` 保留后台/小程序分享语义，不进入 ERP 录单默认价格。
- DEV:
  - DEV-463-PRICE-LIST-TYPE-PRODUCT-CATALOG：商品价格表类型优先使用 `product_catalog/product` 归组的顶层大类，子类归组商品通过父类入口匹配。
  - DEV-463-PRICE-LIST-HIDE-PURPOSE-UI：ERP 商品价格表版本列表隐藏用途筛选、用途列和 `工厂供货价格表 / 客户转售价格表` 标签，固定按 `factory_supply` 加载。
  - DEV-463-DOCS-ACCEPTANCE：同步需求、验收清单、成本手册、PR-431 客户转售验收记录和 PR-463 验收记录。
- Verifier:
  - RED frontend: `node --test src/lib/product-price-list-types.test.js` initially failed because flat `business_group_items` child assignment for `熟豆-红岩拼配` produced no `咖啡熟豆` price-list type.
  - RED frontend: `node --test src/lib/costing-bean-list-version-ui.test.js` initially failed before the version list removed purpose filter/column.
  - GREEN targeted frontend: `node --test src/lib/product-price-list-types.test.js src/lib/costing-bean-list-version-ui.test.js` passed 27/27.
  - GREEN backend/unit: `go test ./...` in `orderapp-remote` passed.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-06-10-price-list-product-catalog-usage-cleanup.md`; `orderapp-remote/docs/acceptance/2026-06-06-customer-resale-bean-list.md`.
- Last update: 2026-06-10 Asia/Shanghai

### PR-462-PRICING-RULE-TRIAL-OUTPUT-BOM-OPERATION-SELECT
- Branch: codex/pricing-rule-trial-waterfall-bom-detail
- Owner/session: Codex / 2026-06-08
- Status: merged to develop and deployed to development; automated verification, deploy smoke, API smoke and browser acceptance passed.
- Scope: 商品价格管理价格计算模板试算支持选择 `试算BOM版本` 和 `工序`。BOM 版本只按 `production_boms.output_product_id` 查找产出当前商品的 active BOM / published 版本，默认最新发布版本；试算明细和试算基数删除商品绑定 BOM、旧 `product_bom_sources`、旧 `product_bom_items` 兜底。缺产出 BOM 明细时 `BOM+工序成本` 为 0 和警告。
- DEV:
  - DEV-462-TRIAL-OUTPUT-BOM-OPTIONS：试算 API 返回产出当前商品的 BOM 版本选项，默认最新发布版本，支持选择其他 active/published 版本。
  - DEV-462-TRIAL-NO-PRODUCT-BOM-FALLBACK：试算明细 SQL 和服务层基数不再读取商品绑定 BOM、`product_bom_sources` 或 `product_bom_items`；无产出 BOM 明细时不从旧商品汇总成本试算。
  - DEV-462-TRIAL-OPERATION-OPTIONS：试算 API 返回 active 工序模板选项并支持 `operation_template_id` 只读试算。
  - DEV-462-TRIAL-SELECTION-UI：商品价格管理试算抽屉显示 `试算BOM版本` 和 `工序` 下拉，payload 提交 `bom_version_id` / `operation_template_id`。
  - DEV-462-DOCS-ACCEPTANCE：同步需求、验收清单、成本手册、PR/DEV 种子和验收记录。
- Verifier:
  - RED backend/service: `go test ./internal/application/costing -run 'TestPricingRuleTrialUsesSelectedOutputBomVersionAndOperationTemplate' -count=1` initially failed before new result fields/options and selection logic existed.
  - RED repository: `go test ./internal/infrastructure/postgres/costing -run TestPricingRuleTrialProductionCostUsesOutputProductBomOnly -count=1` initially failed before production option lookup existed.
  - RED frontend: `node --test src/lib/product-settings.test.js` initially failed because trial payload/drawer lacked BOM version and operation selection.
  - GREEN targeted: `go test ./internal/application/costing -run 'TestPricingRuleTrial(UsesBomCostTemplateFormula|DoesNotInferCostFromPublishedPriceSnapshotWhenBomCostMissing|IgnoresLegacySummaryCostWithoutOutputBomDetails|UsesBaseCostDetailsWhenProductInputSummaryMissing|UsesSelectedOutputBomVersionAndOperationTemplate|MatchesExcelSupplierPriceSamples|SupportsOverridesAndMinimumMarginWarning|SupportsMarkupTaxExcludedAndYuanRounding|ValidatesRuleAndProduct)' -count=1`; `go test ./internal/infrastructure/postgres/costing -run 'TestPricingRuleTrialProductionCostUsesOutputProductBomOnly|TestPricingRuleTrialDetailsUseProductionBomOutputProductFallback' -count=1`.
  - GREEN frontend: `node --test src/lib/product-settings.test.js`; `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing Vite chunk-size/plugin timing warnings.
  - GREEN broader before merge: `go test ./internal/application/costing ./internal/interfaces/http/costing ./internal/infrastructure/postgres/costing ./internal/interfaces/http/support -run 'TestPricingRuleTrial|TestDev45(2|4|6|7|9)|TestDev462|TestLoadProductInputs' -count=1`; `go test ./...`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - GREEN post-merge verification: `go test ./internal/application/costing ./internal/interfaces/http/costing ./internal/infrastructure/postgres/costing ./internal/interfaces/http/support -run 'TestPricingRuleTrial|TestDev4(5(2|4|6|7|9)|60|61|62)|TestDev(449|461|462)|TestLoadProductInputs|TestPricingRuleTrialPermissionIsReadOnly' -count=1`; `node --test src/lib/costing-bean-list-version-ui.test.js src/lib/product-bean-list-split.test.js src/lib/product-settings.test.js src/lib/bean-list-pdf.test.js`; `go test ./...`; `npm run build`; `scripts/verify_kferp.sh changed`; `git diff --check`.
- Deployment:
  - GREEN merge/deploy: feature branch pushed at `e76e667bc64a5448098c63dd37c182dca511df6f`, fast-forward merged to `develop`, pushed to `origin/develop=e76e667bc64a5448098c63dd37c182dca511df6f`, and deployed to development.
  - GREEN deploy evidence: backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260608233336`; deploy ran Vue shell build, miniapp typecheck/build, miniapp `build:mp-weixin`, Docker build and container-internal `go test ./...`.
  - GREEN smoke/markers: `erp_orderapp`, `erp_docconvert`, `erp_caddy` up; `erp_postgres` healthy; authenticated `/app/` returned 303 to `/app/orders`; authenticated `/app/vue-shell/?view=productPriceManagement&pr462=1` returned 200; `/app/api/req/product?limit=500` exposed `PR-462-PRICING-RULE-TRIAL-OUTPUT-BOM-OPERATION-SELECT` and `PR-460-PRICING-RULE-TRIAL-WATERFALL-BOM-DETAIL`.
  - GREEN PR439 API smoke: `POST /app/api/costing/pricing-rule-trial` with `pricing_rule_id=1`, `product_id=539`, `quote_unit=kg` returned `bom_version_id=696`, `bom_version_no=V002`, `base_cost=54`, `bom_cost_total=54`, `final_unit_price=94.17`, two `bom_version_options` for `BOM-000539 V002/V001`, and no published-price reverse inference.
  - GREEN browser acceptance: 商品价格管理试算抽屉 for `PR439-20260606182321 工厂量单商品` displayed `试算BOM版本`, `工序`, default `BOM-000539 / V002`, price waterfall with `54/kg + 0/kg + 12.67/kg + 16.67/kg + 10.83/kg + 0/kg = 94.17/kg`, material detail `孟连水洗A`, no `product_production_config`/`missing`/`发布售价快照反推`, and console errors `0`. Switching to `V001` displayed `0/kg` with warning, then switching back to `V002` restored `54/kg`.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-06-08-pricing-rule-trial-output-bom-operation-select.md`.
- Last update: 2026-06-08 Asia/Shanghai

### PR-461-PRICE-LIST-PICKER-TREE-PRICING-POPOVER
- Branch: codex/price-list-picker-tree-pricing-popover-20260608
- Owner/session: Codex / 2026-06-08
- Status: merged to develop and deployed to development; automated verification, deploy smoke and system PR marker checks passed; live browser/product acceptance is assigned to Van.
- Scope: 商品价格表“选择分类和产品”改成清晰树形选品，父类、子类、商品逐级缩进；分类支持收缩/展开且只影响当前前端显示。分类和商品 `计价` 摘要改为按钮附近轻量菜单，四项为 `继承分类`、`按阶梯模板价计算`、`按价格模板计算`、`固定价`；商品 `展示` 仍走原展示弹窗。分类计价写入按目标层级拆分：父类按钮写父类选择，子类按钮写子类选择，商品按钮写商品覆盖；预览和生成 PDF 使用与选品树同源的分类行和商品行，避免旧 bean-list 分类把同一选品分类拆散；发布解析仍为 `商品 > 子类 > 父类 > 价格表`。
- DEV:
  - DEV-461-PRICE-LIST-PICKER-TREE：选品区按商品分组模板深度渲染父类/子类/商品缩进，分类标题增加收缩/展开按钮并保留选中数。
  - DEV-461-PRICE-LIST-PRICING-POPOVER：分类/商品计价摘要打开按钮附近 popover，支持继承、阶梯模板、价格模板和固定价，并移除右下角计价弹窗。
  - DEV-461-PRICE-LIST-CATEGORY-TARGET：新增分类计价目标 helper，父类、子类和商品覆盖分别写入对应 map，保持发布快照输入语义。
  - DEV-461-PRICE-LIST-PREVIEW-PICKER-GROUPS：预览和生成 PDF 从 `categoryProductGroups` 显式分类行构建，分类标题、分类过滤和商品归属保持与“选择分类和产品”一致。
  - DEV-461-DOCS-ACCEPTANCE：同步需求、验收清单、成本手册、PR/DEV 种子和验收记录。
- Verifier:
  - RED frontend: `node --test src/lib/costing-bean-list-version-ui.test.js` failed before implementation because tree indentation/collapse, anchored pricing popover and category target helper markers were missing.
  - RED support: `go test ./internal/interfaces/http/support -run TestDev461 -count=1` failed before implementation because PR-461 seeds/docs were missing.
  - RED preview follow-up: `node --test src/lib/bean-list-pdf.test.js` failed because `buildBeanListPdfGroupsFromCategoryRows` was not exported; `node --test src/lib/costing-bean-list-version-ui.test.js` failed because `pdfGroups` still used legacy PDF category mapping.
  - GREEN frontend targeted: `node --test src/lib/costing-bean-list-version-ui.test.js src/lib/product-bean-list-split.test.js src/lib/product-settings.test.js` passed 163/163 before preview follow-up; `node --test src/lib/bean-list-pdf.test.js src/lib/costing-bean-list-version-ui.test.js` passed after preview follow-up.
  - GREEN support/contracts: `go test ./internal/interfaces/http/support -run TestDev461 -count=1`; `go test ./internal/interfaces/http/support -run 'TestDev(449|461)' -count=1` passed.
  - GREEN build/check: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing Vite chunk-size warning; `git diff --check` passed.
  - Browser: local Vite served at `http://127.0.0.1:5196/vue-shell/`; bundled Playwright initially lacked browser binary, then used `/Applications/Google Chrome.app`. Mocked local API page did not render `.product-picker-category` within timeout, so no local browser acceptance is claimed. Deployed ERP business browser acceptance is assigned to Van.
  - GREEN post-merge verification: `node --test src/lib/costing-bean-list-version-ui.test.js src/lib/product-bean-list-split.test.js src/lib/product-settings.test.js` passed 163/163; `go test ./internal/interfaces/http/support -count=1`; `go test ./...`; `npm run build`; `scripts/verify_kferp.sh changed`; `git diff --check`.
- Deployment:
  - GREEN merge/deploy: merged into `develop`, pushed to `origin/develop=47d90a37590c92d439fffdbcfc48873aca99f2ff`, and deployed to development.
  - GREEN deploy evidence: backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260608213219`; deploy ran Vue shell build, miniapp typecheck/build, miniapp `build:mp-weixin`, Docker build and container-internal `go test ./...`.
  - GREEN smoke/markers: `erp_orderapp`, `erp_docconvert` and `erp_caddy` up; `erp_postgres` healthy; `/app/` returned 303 to `/app/orders`; authenticated `/app/vue-shell/?view=costing&merge=pricing-20260608` returned 200; `/app/api/req/product?limit=500` exposed `PR-461-PRICE-LIST-PICKER-TREE-PRICING-POPOVER` with status `review` and assignee `VA`.
  - Manual acceptance: Van will validate the deployed 商品价格表 selection tree, collapse behavior and pricing popover in the browser.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-06-08-price-list-picker-tree-pricing-popover.md`.
- Last update: 2026-06-08 Asia/Shanghai

### PR-459-PRICE-LIST-FOLLOW-PRODUCT-GROUP
- Branch: codex/price-list-follow-product-group-20260608
- Owner/session: Codex / 2026-06-08
- Status: merged to develop and deployed to development; automated verification, smoke and deployment marker checks passed
- Scope: 商品档案选择的 `商品分组` 必须同步影响商品价格表。商品价格表进入时优先读取商品档案页面草稿中的 `selectedProductGroupTemplateID`，再按该分组模板加载 `product_catalog/product` 归类，使用共享 `business-grouping` 生成选品分类、空分类和 `未分类`；平铺价格行快照使用 `group_source=product_catalog`。价格表覆盖分组仍只写入价格表版本快照，不回写商品档案归类。
- DEV:
  - DEV-459-PRICE-LIST-PRODUCT-GROUP-LOAD：商品价格表读取 `business_groups` 和 `business_group_assignments?usage_key=product_catalog&object_key=product`，用 `groupRowsByBusinessGroupTemplate` 组织商品选品分类。
  - DEV-459-PRODUCT-GROUP-DRAFT-BRIDGE：商品档案所选分组模板写入现有页面草稿，商品价格表进入时优先使用该模板；无草稿时回退启用模板。
  - DEV-459-DOCS-ACCEPTANCE：同步需求、验收清单、成本手册、PR/DEV 种子和验收记录。
- Verifier:
  - GREEN targeted before merge: `go test ./internal/interfaces/http/costing -run TestCostingViewFollowsProductCatalogBusinessGroupTemplate -count=1`; `go test ./internal/interfaces/http/costing -count=1`; `node --test src/lib/product-settings.test.js`; `node --test src/lib/business-grouping.test.js`; `node --test src/lib/bean-list-pdf.test.js`; `node --test src/lib/costing-bean-list-version-ui.test.js src/lib/product-bean-list-split.test.js src/lib/product-price-list-types.test.js`; `npm run build`; `git diff --check`.
  - GREEN PR/DEV contract: `go test ./internal/interfaces/http/support -run TestDev459PriceListFollowProductGroupContracts -count=1` passed.
  - GREEN broader pre-merge: `go test ./internal/interfaces/http/support -run 'TestDev45(3|5|8|9)' -count=1`; `go test ./...`; `scripts/verify_kferp.sh changed` passed. Vue build passed with existing Vite chunk-size warning.
  - Local Browser: Vite opened `http://127.0.0.1:5173/vue-shell/?view=costing` but local auth/backend redirected to `/login`; no local browser business acceptance was claimed. Deploy acceptance must verify on HTTPS development ERP.
- Deployment:
  - GREEN merge/deploy: feature commit `40c023adaab60100fa04d37f6571bb5eb0a892af` fast-forward merged to `develop`, pushed to `origin/develop`, and deployed to development.
  - GREEN deploy evidence: backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260608202931`; deploy ran Vue shell build, miniapp typecheck/build, Docker build and container-internal `go test ./...`.
  - GREEN smoke/markers: `erp_orderapp` up and `erp_postgres` healthy; `/app/` returned 303; authenticated `/app/vue-shell/?view=costing&pr459=1` returned 200; requirement API exposed `PR-459-PRICE-LIST-FOLLOW-PRODUCT-GROUP`; deployed source/docs contained `selectedProductCatalogGroupTemplate` and `business-group-unclassified`.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-06-08-price-list-follow-product-group.md`.
- Last update: 2026-06-08 Asia/Shanghai

### PR-460-PRICING-RULE-TRIAL-WATERFALL-BOM-DETAIL
- Branch: codex/pricing-rule-trial-waterfall-bom-detail
- Owner/session: Codex / 2026-06-08
- Status: merged to develop and deployed to development; automated verification, deploy smoke and system PR marker checks passed; live browser/product acceptance is assigned to Van.
- Scope: 商品价格管理价格计算模板试算结果展示价格瀑布和 `BOM+工序成本明细`。价格瀑布按 `BOM+工序成本 + 其他成本 + 损耗增加 + 加价增加 + 税额 + 取整调整 = 试算单价` 展示金额节点；BOM+工序成本展开物料成本明细和工序成本明细。生产 BOM 通过 `production_boms.output_product_id` 声明产出当前商品时也作为试算成本来源，覆盖 `PR439-20260606182321 工厂量单商品` / `BOM-000539 V002` 这类无旧绑定场景。缺 BOM/工序成本时显示 0、感叹号和警告，不再按发布售价快照反推。
- DEV:
  - DEV-460-TRIAL-WATERFALL-API：`POST /api/costing/pricing-rule-trial` 返回 `bom_cost_total`、`operation_cost_total`、`base_cost_details`、`cost_base_total`、`yield_loss_amount`、`profit_markup_amount`、`tax_in_price_amount`、`final_before_rounding`、`rounding_adjustment`。
  - DEV-460-TRIAL-BOM-OPERATION-DETAILS：costing 仓储只读读取有效 BOM 物料/组件行和 `operation_template_steps` 工序行；无旧商品 BOM 绑定时，通过 `production_boms.output_product_id` 读取产出当前商品的已发布生产 BOM 版本，服务层按报价单位换算明细金额并可由明细反填成本基数。
  - DEV-460-TRIAL-WATERFALL-UI：商品价格管理试算抽屉用加号/等号展示价格瀑布，展示物料成本明细和工序成本明细，删除英文来源/状态和反推文案。
  - DEV-460-DOCS-ACCEPTANCE：同步需求、验收清单、成本手册、PR/DEV 种子和验收记录。
- Verifier:
  - RED backend/API: `go test ./internal/application/costing -run 'TestPricingRuleTrial(UsesBomCostTemplateFormula|DoesNotInferCostFromPublishedPriceSnapshotWhenBomCostMissing)' -count=1` and `go test ./internal/interfaces/http/costing -run TestPricingRuleTrialAPI -count=1` failed before implementation because `PricingRuleTrialBaseCostDetail`, `base_cost_details`, `yield_loss_amount`, `profit_markup_amount` and related result fields were missing.
  - RED frontend: `node --test src/lib/product-settings.test.js` failed before implementation because ProductSettingsView lacked `BOM+工序成本明细`, `损耗增加`, `加价增加`, `pricing-rule-trial-waterfall` and `pricing-rule-trial-operator`.
  - RED PR439 factory product regression: `go test ./internal/application/costing -run 'TestPricingRuleTrialUsesBaseCostDetailsWhenProductInputSummaryMissing' -count=1` failed with detail rows `42+8` but `base_cost=0`; `go test ./internal/infrastructure/postgres/costing -run 'TestLoadProductInputsUsesProductionBomOutputProductFallback|TestPricingRuleTrialDetailsUseProductionBomOutputProductFallback' -count=1` failed because `production_boms.output_product_id` fallback was missing.
  - GREEN targeted before merge: `go test ./internal/application/costing -run 'TestPricingRuleTrial' -count=1`; `go test ./internal/interfaces/http/costing -run 'TestPricingRuleTrialAPI|TestPricingRuleTrialPermissionIsReadOnly' -count=1`; `go test ./internal/interfaces/http/support -run 'TestDev4(5(4|6|7)|60)' -count=1`; `node --test src/lib/product-settings.test.js`.
  - GREEN targeted after output-product follow-up: `go test ./internal/application/costing -run 'TestPricingRuleTrial' -count=1`; `go test ./internal/infrastructure/postgres/costing -run 'TestLoadProductInputsUsesProductionBomOutputProductFallback|TestPricingRuleTrialDetailsUseProductionBomOutputProductFallback' -count=1`; `go test ./internal/interfaces/http/costing -run 'TestPricingRuleTrialAPI|TestPricingRuleTrialPermissionIsReadOnly' -count=1`; `go test ./internal/interfaces/http/support -run 'TestDev45(4|6|7|9)' -count=1`; `node --test src/lib/product-settings.test.js`.
  - GREEN broader before merge: `go test ./internal/application/costing ./internal/interfaces/http/costing ./internal/infrastructure/postgres/costing ./internal/interfaces/http/support -run 'TestPricingRuleTrial|TestDev4(5(2|4|6|7)|60)|TestLoadProductInputs' -count=1`; `npm run build`; `go test ./...`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - GREEN post-merge verification: `go test ./internal/application/costing ./internal/interfaces/http/costing ./internal/infrastructure/postgres/costing ./internal/interfaces/http/support -run 'TestPricingRuleTrial|TestDev4(5(2|4|6|7|9)|60|61)|TestDev(449|461)|TestLoadProductInputs|TestPricingRuleTrialPermissionIsReadOnly' -count=1`; `node --test src/lib/costing-bean-list-version-ui.test.js src/lib/product-bean-list-split.test.js src/lib/product-settings.test.js`; `go test ./...`; `npm run build`; `scripts/verify_kferp.sh changed`; `git diff --check`.
- Deployment:
  - GREEN merge/deploy: merged into `develop`, pushed to `origin/develop=47d90a37590c92d439fffdbcfc48873aca99f2ff`, and deployed to development.
  - GREEN deploy evidence: backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260608213219`; deploy ran Vue shell build, miniapp typecheck/build, miniapp `build:mp-weixin`, Docker build and container-internal `go test ./...`.
  - GREEN smoke/markers: `erp_orderapp`, `erp_docconvert` and `erp_caddy` up; `erp_postgres` healthy; `/app/` returned 303 to `/app/orders`; authenticated `/app/vue-shell/?view=productPriceManagement&merge=pricing-20260608` returned 200; `/app/api/req/product?limit=500` exposed `PR-460-PRICING-RULE-TRIAL-WATERFALL-BOM-DETAIL` with status `review` and assignee `VA`.
  - Manual acceptance: Van will validate the deployed 商品价格管理试算瀑布、BOM+工序成本明细、缺 BOM 不反推和只读性 in the browser.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-06-08-pricing-rule-trial-waterfall-bom-detail.md`.
- Last update: 2026-06-08 Asia/Shanghai

### PR-458-GROUP-TEMPLATE-BUSINESS-LISTING
- Branch: codex/group-template-business-listing-20260608
- Owner/session: Codex / 2026-06-08
- Status: merged to develop and deployed to development; automated verification, smoke and live ERP browser acceptance passed
- Scope: 分组模板驱动业务列表整理。商品档案、生产 BOM、仓库库存统一选择 `分组模板` 后，业务列表按该模板完整大类/小类树自动整理展示，空大类/小类也显示，未归类对象进入 `未分类`；三处业务页共用 `BusinessGroupControls` 和 `business-grouping` helper，通过同一套 `移动到分类` 写 `business_group_assignments`。删除商品/BOM 分类过滤 Tab，删除商品列表 `分类` 列；仓库库存删除 `普通仓库` / `客户仓库` 固定分段，仓库按模板作为可归类对象展示。
- DEV:
  - DEV-458-GROUPING-HELPER-CONTROL：抽出 `business-grouping` helper 和 `BusinessGroupControls`，统一模板选项、移动分类选项、完整分类树、未分类分组、缩进样式和移动 payload。
  - DEV-458-PRODUCT-LIST-TEMPLATE-TREE：商品档案选择商品分组模板后，列表按模板大类/小类展示空分类和未分类，移除分类过滤 Tab 与商品表格 `分类` 列。
  - DEV-458-BOM-LIST-TEMPLATE-TREE：生产 BOM 选择分组模板后按模板大类/小类展示空分类和未分类，移除 `全部分类 / 未分类 / 分类项` Tab，保留状态、搜索、批量失效和批量移动。
  - DEV-458-WAREHOUSE-LIST-TEMPLATE-TREE：仓库库存按库存分组模板整理仓库列表，仓库行支持选择和批量移动；仓库类型、客户绑定只作行内信息，不再作为页面分段逻辑。
  - DEV-458-DOCS-ACCEPTANCE：同步需求、验收清单、操作手册、PR/DEV 种子和验收记录。
- Verifier:
  - RED frontend: `node --test orderapp-remote/frontend-vue-shell/src/lib/business-grouping.test.js orderapp-remote/frontend-vue-shell/src/lib/product-settings.test.js orderapp-remote/frontend-vue-shell/src/lib/bom.test.js orderapp-remote/frontend-vue-shell/src/lib/materials-ui.test.js` failed before implementation because共享 helper/control、完整模板分类树、商品/BOM去 Tab、仓库去固定分段 marker 缺失。
  - GREEN frontend targeted: `node --test orderapp-remote/frontend-vue-shell/src/lib/business-grouping.test.js orderapp-remote/frontend-vue-shell/src/lib/product-settings.test.js orderapp-remote/frontend-vue-shell/src/lib/bom.test.js orderapp-remote/frontend-vue-shell/src/lib/materials-ui.test.js` passed 151/151.
  - GREEN support/API contracts: `go test ./internal/interfaces/http/support -run 'TestDev45(3|5|6|7|8)' -count=1` passed; `go test ./internal/interfaces/http/support -count=1` passed before merging latest `origin/develop`.
  - GREEN build/backend pre-merge: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing Vite chunk-size warning; `go test ./...` in `orderapp-remote` passed; `scripts/verify_kferp.sh changed` passed; `git diff --check` passed.
  - Local Browser: mocked Vue shell URL `http://127.0.0.1:5197/vue-shell` was blocked by Browser Use URL policy, so browser acceptance must run against deployed HTTPS development ERP after deploy.
  - GREEN post-merge frontend/support: `node --test src/lib/business-grouping.test.js src/lib/product-settings.test.js src/lib/bom.test.js src/lib/materials-ui.test.js` passed 151/151 in `orderapp-remote/frontend-vue-shell`; `go test ./internal/interfaces/http/support -run 'TestDev45(3|5|6|7|8)' -count=1` passed; `go test ./internal/interfaces/http/support -count=1` passed.
  - GREEN post-merge build/backend: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing Vite chunk-size warning; `go test ./...` in `orderapp-remote` passed; `scripts/verify_kferp.sh changed` passed; `git diff --check` passed.
  - GREEN deploy build: `./deploy_orderapp.sh` completed from local `develop` at `origin/develop=dab12f2433c23eab9bfa9706d02d46a03f7baa5b`; Vue shell build, miniapp typecheck/build, Docker build and container-internal `go test ./...` passed.
- Deployment:
  - GREEN deploy: development deploy completed. Previous app backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260608195032`.
  - GREEN smoke: `erp_orderapp` up, `erp_postgres` healthy; unauthenticated `/app/` returned `303` to `/app/orders`; authenticated `/app/vue-shell/?view=productSettings&pr458=1`, `bom`, `warehouseInventory` returned `200`; `/app/api/business-groups?usage_key=product_catalog` returned `200`; `/app/api/req/product?limit=500` exposed `PR-458-GROUP-TEMPLATE-BUSINESS-LISTING`.
  - GREEN browser: deployed 商品档案 selected `商品分组`, showed shared controls, `移动到分类`, `咖啡熟豆`, `挂耳咖啡`, `未分类`, no classification filter tabs and no standalone `分类` table column; 生产 BOM showed shared controls, template tree, `移动到分类`, `咖啡熟豆`, `挂耳咖啡`, `未分类`, no `使用分组` and no `全部分类 / 未分类 / 分类项` tabs; 仓库库存 showed shared controls, template tree, `移动到分类`, `咖啡熟豆`, `挂耳咖啡`, `未分类`, no `普通仓库` / `客户仓库` fixed sections; console errors 0 on all three pages. Browser acceptance was read-only: move targets were verified without changing live business assignments.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/acceptance/2026-06-08-group-template-business-listing.md`.
- Last update: 2026-06-08 Asia/Shanghai

### PR-457-PRICING-RULE-TRIAL-FORMULA-EXPRESSION
- Branch: codex/pricing-rule-trial-formula-expression-20260608
- Owner/session: Codex / 2026-06-08
- Status: deployed to development; automated verification, API smoke and live ERP browser acceptance passed
- Scope: 商品价格管理价格计算模板试算结果必须展示可读的完整计算公式。选择商品试算后，抽屉在公式步骤表前显示 `计算公式`，包含 `最终售价 = (BOM+工序成本 + 其他成本) / 损耗 / 利润 * 税费 -> 取整 = 售价` 以及逐节点公式行；PR439 发布售价快照 fallback 要展示 `发布售价快照反推` 和 `最终售价 = 88.5/kg`。结果仍只读，不保存到模板、商品价格表、发布快照或订单。
- DEV:
  - DEV-457-TRIAL-FORMULA-API：`POST /api/costing/pricing-rule-trial` 返回 `formula_expression` 和 `formula_expression_lines`，覆盖标准模板、发布售价快照反推和 Excel 供应售价兼容口径。
  - DEV-457-TRIAL-FORMULA-UI：商品价格管理试算抽屉在公式步骤表前展示 `计算公式` 和节点行，保留全局单位字典下拉、自动试算、无 `重新试算` / `售价后附加成本`。
  - DEV-457-DOCS-ACCEPTANCE：同步成本手册、需求/验收清单、PR/DEV UI 种子和本次公式展示验收记录。
- Verifier:
  - RED backend: `go test ./internal/application/costing -run 'TestPricingRuleTrial(UsesBomCostTemplateFormula|InfersCostFromPublishedPriceSnapshotWhenBomCostMissing)' -count=1` failed before implementation because `PricingRuleTrialResult` lacked `FormulaExpression` / `FormulaExpressionLines`.
  - RED frontend: `node --test src/lib/product-settings.test.js` failed before implementation because ProductSettingsView lacked `计算公式` / `formula_expression_lines` markers.
  - GREEN targeted: `go test ./internal/application/costing -run 'TestPricingRuleTrial(UsesBomCostTemplateFormula|InfersCostFromPublishedPriceSnapshotWhenBomCostMissing)' -count=1`; `go test ./internal/interfaces/http/costing -run TestPricingRuleTrialAPI -count=1`; `go test ./internal/interfaces/http/support -run TestDev457PricingRuleTrialFormulaExpressionContracts -count=1`; `node --test src/lib/product-settings.test.js`.
  - GREEN broader: `go test ./internal/application/costing ./internal/interfaces/http/costing ./internal/interfaces/http/support -run 'TestPricingRuleTrial|TestDev45(2|4|6|7)|TestPricingRuleTrialPermissionIsReadOnly' -count=1`; `npm run build`; `go test ./...`; `scripts/verify_kferp.sh changed`; `git diff --check`.
- Deployment:
  - GREEN deploy: development deploy completed from `origin/develop=a1eaf2535fac1fe66483b80c61237061a68bb3d2`; Vue shell build, miniapp typecheck/build, miniapp `build:mp-weixin`, Docker build and container-internal `go test ./...` passed. Previous app backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260608191229`.
  - GREEN smoke: `erp_orderapp` up and `erp_postgres` healthy; unauthenticated `/app/` returned `303` to `/app/orders`; authenticated `/app/vue-shell/?view=productPriceManagement&pr457=1` returned `200`; `/app/api/req/product?limit=500` exposed `PR-457-PRICING-RULE-TRIAL-FORMULA-EXPRESSION`.
  - GREEN API: `POST /app/api/costing/pricing-rule-trial` with `pricing_rule_id=1`, `product_id=538`, `quote_unit=kg` returned `88.5/kg`, `formula_expression` containing `发布售价快照反推` and `最终售价 = 88.5/kg`, 6 formula lines and the expected fallback warnings.
  - GREEN browser: deployed 商品价格管理 opened the first template `试算`; selected `PR439-20260606182321 熟豆下单商品`, quote unit auto-selected `kg`, UI showed `88.5/kg`, `计算公式`, formula main line,逐节点公式行, `发布售价快照反推`, formula steps, no `重新试算` / `售价后附加成本`, and console errors 0. Screenshot: `/tmp/pr457-deployed-pricing-rule-formula.png`.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-08-pricing-rule-trial-formula-expression.md`.
- Last update: 2026-06-08 Asia/Shanghai

### PR-456-PRICING-RULE-TRIAL-PR439-UNIT
- Branch: codex/pricing-rule-trial-pr439-unit-20260608
- Owner/session: Codex / 2026-06-08
- Status: deployed to development; automated verification, API smoke, read-only check and live ERP browser acceptance passed
- Scope: 商品价格管理价格计算模板试算跟进。抽屉删除 `重新试算` 按钮和 `售价后附加成本`；报价单位来自全局单位字典下拉；选择 `PR439-20260606182321 熟豆下单商品` 时，即使当前商品没有 BOM/工序成本，也可利用已发布 `88.5/kg` 发布售价快照按模板公式反推成本基数并展示公式节点，试算仍只读不保存。
- DEV:
  - DEV-456-TRIAL-AUTO-UNIT-UI：试算抽屉改为选择商品/报价单位/临时输入后自动试算，报价单位下拉读取全局单位字典，移除 `重新试算` 和 `售价后附加成本` UI/payload。
  - DEV-456-TRIAL-PUBLISHED-SNAPSHOT-FALLBACK：后端试算在无 BOM/工序成本但存在已发布价格快照时，按模板公式反推成本基数，返回 `发布售价快照` 节点和明确预警。
  - DEV-456-DOCS-ACCEPTANCE：同步成本手册、需求/验收清单、PR/DEV UI 种子和本次验收记录。
- Verifier:
  - RED frontend: `node --test src/lib/product-settings.test.js` failed before implementation because trial payload still sent `post_markup_costs` and ProductSettingsView lacked `pricingRuleTrialQuoteUnitOptions` / auto trial markers.
  - RED backend: `go test ./internal/application/costing -run 'TestPricingRuleTrial(UsesBomCostTemplateFormula|InfersCostFromPublishedPriceSnapshotWhenBomCostMissing)' -count=1` failed before implementation with `product cost required`.
  - GREEN targeted: `node --test src/lib/product-settings.test.js` passed 126/126; `go test ./internal/application/costing -run 'TestPricingRuleTrial(UsesBomCostTemplateFormula|InfersCostFromPublishedPriceSnapshotWhenBomCostMissing)' -count=1` passed.
  - GREEN support/API: `go test ./internal/application/costing ./internal/interfaces/http/costing ./internal/interfaces/http/support -run 'TestPricingRuleTrial|TestDev45(2|4|5)|TestPricingRuleTrialPermissionIsReadOnly' -count=1` passed.
  - GREEN broader: `go test ./...` in `orderapp-remote` passed; `npm run build` in `frontend-vue-shell` passed after `npm ci`, with existing Vite chunk-size/plugin timing warnings.
  - GREEN verifier: `scripts/verify_kferp.sh changed` passed; `git diff --check` passed.
  - GREEN post-merge with `origin/develop=645c9712`: `node --test src/lib/product-settings.test.js src/lib/materials-ui.test.js src/lib/bom.test.js src/lib/menu-ia.test.js src/lib/product-bean-list-split.test.js` passed 176/176; `go test ./internal/application/costing ./internal/interfaces/http/costing ./internal/interfaces/http/support ./internal/interfaces/http/catalog ./internal/application/catalog ./internal/infrastructure/postgres/catalog -run 'TestPricingRuleTrial|TestDev45(2|4|5|6)|TestBusinessGroupsAPIDeletesTemplate|TestBusinessGroupItemsAPIWritesGenericGroupItems|TestPricingRuleTrialPermissionIsReadOnly' -count=1` passed; `go test ./...` passed; `npm run build` passed with existing Vite chunk-size/plugin timing warnings; `scripts/verify_kferp.sh changed`; `git diff --check`.
- Deployment:
  - GREEN deploy: development deploy completed from `origin/develop=3e83ab9ea33b239d20cd2ffe80f070c695b7a44e`; Vue shell build, miniapp typecheck/build, miniapp `build:mp-weixin`, Docker build and container-internal `go test ./...` passed. Previous app backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260608175237`.
  - GREEN smoke: `erp_orderapp` up and `erp_postgres` healthy; unauthenticated `/app/` returned `303` to `/app/orders`; authenticated `/app/vue-shell/?view=productPriceManagement&pr456=1` returned `200`; `/app/api/req/product?limit=500` exposed `PR-456-PRICING-RULE-TRIAL-PR439-UNIT`.
  - GREEN API: `POST /app/api/costing/pricing-rule-trial` with `pricing_rule_id=1`, `product_id=538`, `quote_unit=kg` returned `88.5/kg`, `base_cost=50.12/kg`, warning `未找到BOM/工序成本，已按发布售价快照反推成本基数`, and `published_price_snapshot` formula step.
  - GREEN read-only: repeating the trial kept counts unchanged for `product_price_records`, `product_price_tiers`, `bean_list_publications`, `orders`, `order_items`, and `order_audit_logs`.
  - GREEN browser: deployed 商品价格管理 displayed 10 template rows with `试算`; drawer selected `PR439-20260606182321 熟豆下单商品`, quote unit global dictionary select showed `条/盒/袋/g/kg/磅` and value `kg`; UI hid `重新试算` and `售价后附加成本`, showed `88.5/kg`, `发布售价快照`, formula steps, read-only note, and console errors 0. Screenshot: `/tmp/pr456-deployed-pricing-rule-trial-pr439.png`.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-08-pricing-rule-trial-pr439-unit.md`.
- Last update: 2026-06-08 Asia/Shanghai

### PR-455-GROUP-TEMPLATE-DELETE
- Branch: codex/group-template-delete-20260608
- Owner/session: Codex / 2026-06-08
- Status: merged to develop and deployed to development; automated verification, local browser acceptance and development smoke passed
- Scope: 系统设置里的分组模板不再提供模板启用/停用；编辑已有模板时提供 `删除模板`。删除模板物理删除该模板、分类项、用途和对象归类并写操作日志；删除后商品档案、生产 BOM、仓库库存和商品价格表不再能选择该模板。
- DEV:
  - DEV-455-GROUP-TEMPLATE-DELETE-UI：系统设置分组模板表单移除模板启用勾选和列表启停状态展示，编辑已有模板时显示 `删除模板`。
  - DEV-455-GROUP-TEMPLATE-DELETE-API：新增 `DELETE /api/business-groups/:id`，清理 `business_group_assignments`、`business_group_usages`、`business_group_items` 和 `business_groups`，并写操作日志。
  - DEV-455-GROUP-TEMPLATE-DELETE-DOCS：同步需求、验收清单、操作手册和 PR-455 验收记录。
- Verifier:
  - RED frontend: `node --test src/lib/materials-ui.test.js` failed before implementation because系统设置分组模板页缺少 `删除模板`，且仍有模板 `启用/停用` 状态。
  - RED API: `go test ./internal/interfaces/http/catalog -run TestBusinessGroupsAPIDeletesTemplate -count=1` failed before implementation because `DeleteBusinessGroupCommand` / delete API were missing.
  - RED support: `go test ./internal/interfaces/http/support -run TestDev455GroupTemplate -count=1` failed before implementation because PR-455 seeds/docs/API/UI markers were missing.
  - GREEN targeted: `node --test src/lib/materials-ui.test.js`; `go test ./internal/interfaces/http/catalog -run 'TestBusinessGroupsAPIDeletesTemplate|TestBusinessGroupItemsAPIWritesGenericGroupItems' -count=1`; `go test ./internal/interfaces/http/support -run TestDev455GroupTemplate -count=1`.
  - GREEN broader: `node --test src/lib/materials-ui.test.js src/lib/product-settings.test.js src/lib/bom.test.js src/lib/menu-ia.test.js src/lib/product-bean-list-split.test.js` passed 176/176; `npm run build` passed with existing Vite chunk-size warning; `go test ./...` passed; `scripts/verify_kferp.sh changed` passed; `git diff --check` passed.
  - GREEN local browser: mocked Vue shell rendered `系统设置 / 分组模板` with `删除模板`, no template `启用/停用` status and no object move controls. Clicking `删除模板` sent DELETE, then template chip count, category editor count and delete button count were all 0; console errors 0.
- Deployment:
  - GREEN deploy: development deploy completed from `origin/develop`; Vue shell build, miniapp typecheck/build, miniapp `build:mp-weixin`, Docker build and container-internal `go test ./...` passed.
  - GREEN smoke: `erp_orderapp` up and `erp_postgres` healthy; unauthenticated `/app/` returned `303` to `/app/orders`; `/app/vue-shell/?view=groupTemplates` returned `200`; deployed docs/source expose `PR-455-GROUP-TEMPLATE-DELETE` and binary/source marker `delete_business_group`; authenticated product requirement page shows `PR-455-GROUP-TEMPLATE-DELETE`.
  - GREEN deployed browser: `系统设置 / 分组模板` rendered without login redirect, no template `启用/停用` status, no object `移动到分类`, and console errors 0. Current development data had no user template, so deployed delete-click flow was not run against real data; local browser mock covered the actual delete click.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/acceptance/2026-06-08-group-template-delete.md`.
- Last update: 2026-06-08 Asia/Shanghai

### PR-453-GROUP-TEMPLATE-SYSTEM-SETTINGS
- Branch: codex/group-template-system-settings-20260608
- Owner/session: Codex / 2026-06-08
- Status: deployed to development; automated verification and live ERP browser acceptance passed
- Scope: 分组模板作为系统级基础资料移入 `系统设置 / 分组模板`；模板只维护模板名、大类、小类，不维护商品、BOM、仓库等对象。商品档案、生产 BOM、仓库库存先选择分组模板，再显示分类 Tab 和 `移动到分类`；生产 BOM 取消 `使用分组`。对象归类仍写入 `business_group_assignments`。
- DEV:
  - DEV-453-GROUP-TEMPLATE-SETTINGS-UI：系统设置增加分组模板区块，管理模板和大类/小类；商品模块普通菜单移除分组管理，旧 `groupManagement` 路由兼容打开系统设置分组模板区块。
  - DEV-453-GROUP-TEMPLATE-CONSUMER-PAGES：商品档案、生产 BOM、仓库库存改为先选分组模板，再移动到 `未分类`、大类或小类；模板页不反向管理对象。
  - DEV-453-GROUP-TEMPLATE-DOWNSTREAM：商品价格表、BOM/工单选择和仓库选择继续读取同一套分组模板/归类数据；浏览器验收覆盖商品价格表配置入口、仓库库存分组模板和分类候选。
  - DEV-453-GROUP-TEMPLATE-DOCS：同步需求、验收清单和操作手册，用户可见文案统一为 `分组模板`、`大类`、`小类`、`移动到分类`。
- Verifier:
  - RED frontend: `node --test src/lib/menu-ia.test.js src/lib/product-bean-list-split.test.js src/lib/product-settings.test.js src/lib/bom.test.js src/lib/materials-ui.test.js` failed before implementation because菜单/页面仍缺少系统设置分组模板和模板先选流程。
  - GREEN frontend targeted: `node --test src/lib/menu-ia.test.js src/lib/product-bean-list-split.test.js src/lib/product-settings.test.js src/lib/bom.test.js src/lib/materials-ui.test.js` passed 176/176.
  - GREEN build: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing Vite chunk-size warning.
  - GREEN support/API contracts: `go test ./internal/interfaces/http/support -run 'TestDev453|TestDev442|TestDev450|TestDev451' -count=1` passed.
  - GREEN support suite: `go test ./internal/interfaces/http/support -count=1` passed.
  - GREEN backend: `go test ./...` passed.
  - GREEN verifier: `scripts/verify_kferp.sh changed` passed.
  - GREEN diff: `git diff --check` passed.
  - Local Browser: Vite `http://127.0.0.1:5194/vue-shell/?view=groupTemplates` redirected to `/login`; no local API/auth proxy is available, so live ERP browser acceptance must run after development deploy.
- Deployment:
  - GREEN deploy: `origin/develop=56d44772b45223c5deb8339761ea77019c5b0cf2` deployed to development. Latest backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260608161536`.
  - GREEN smoke: `erp_orderapp` up, `erp_postgres` healthy; unauthenticated `/app/` returned `303` to `/app/orders`; authenticated `/app/vue-shell/?view=groupTemplates`, `productSettings`, `bom`, `warehouseInventory` returned `200`; `/app/api/req/product?limit=500` exposed `PR-453-GROUP-TEMPLATE-SYSTEM-SETTINGS`; `/app/api/business-groups` returned `200`.
  - GREEN browser: deployed `groupTemplates` and legacy `groupManagement` route render the system 分组模板 section with no object list/move words; 商品档案 shows `选择分组模板` then `移动到分类` and no `目标分组`; 生产 BOM shows `选择分组模板` / `移动到分类` and no `使用分组`; 仓库库存 shows `库存分组模板`, category candidates without template-name prefix, and no old move wording; 商品价格表 shows `价格表配置` and `计价模式规则` dialog button, with no `模板继承规则`.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-06-08-group-template-system-settings.md`.
- Last update: 2026-06-08 Asia/Shanghai

### PR-454-PRICING-RULE-TRIAL-EXCEL-PARITY
- Branch: codex/pricing-rule-trial-excel-parity-20260608
- Owner/session: Codex / 2026-06-08
- Status: deployed to development as part of `origin/develop=56d44772`; pending live ERP Excel-data acceptance
- Scope: 商品价格管理的价格计算模板试算按 Van 提供的 `刘豪-成本核算3(已自动还原).xlsx` 对齐 Excel 成本核算；从 `物料成本`、`生产项目` 和供应售价档位中抽 2 个产品 × 2 个档位，要求试算售价与 Excel 一致，并在试算结果中展示完整公式节点。
- DEV:
  - DEV-454-EXCEL-PARITY-ANALYSIS：解析 Excel 中原料成本、生产项目其他成本、供应售价档位和公式口径，固化 2 个产品 × 2 个档位样本。
  - DEV-454-TRIAL-FORMULA-PARITY：补齐后端试算公式/输入结构，使模板内临时录入口可表达 Excel 生产项目成本和档位供应售价口径。
  - DEV-454-TRIAL-FORMULA-NODES：商品价格管理试算抽屉展示从物料成本、生产项目成本、损耗/利润/税费/取整到供应售价的公式节点。
  - DEV-454-DOCS-ACCEPTANCE：更新成本手册、需求/验收文档和本次 Excel 对账验收记录。
- Verifier:
  - RED support: `go test ./internal/interfaces/http/support -run TestDev454PricingRuleTrialExcelParityContracts -count=1` failed before docs/acceptance updates because `docs/REQUIREMENTS.md` lacked `PR-454-PRICING-RULE-TRIAL-EXCEL-PARITY`.
  - RED frontend: `node --test src/lib/product-settings.test.js` failed before implementation because `buildPricingRuleTrialPayload` did not include `post_markup_costs` and `ProductSettingsView.vue` did not expose `售价后附加成本` / `加价后价格`.
  - RED backend: `go test ./internal/application/costing -run TestPricingRuleTrialMatchesExcelSupplierPriceSamples -count=1` failed before implementation because `PricingRuleTrialOverrides.PostMarkupCosts` and supplier formula result fields were missing.
  - GREEN targeted: `go test ./internal/application/costing -run 'TestPricingRuleTrial(MatchesExcelSupplierPriceSamples|UsesBomCostTemplateFormula|SupportsOverridesAndMinimumMarginWarning|SupportsMarkupTaxExcludedAndYuanRounding|ValidatesRuleAndProduct)' -count=1`; `go test ./internal/interfaces/http/costing -run 'TestPricingRuleTrialAPI|TestPricingRuleTrialAPIReturnsBadRequestOnServiceError' -count=1`; `go test ./internal/interfaces/http/support -run 'TestDev45(2|4)PricingRuleTrial|TestPricingRuleTrialPermissionIsReadOnly' -count=1`; `node --test src/lib/product-settings.test.js`.
  - GREEN broader: `go test ./...` in `orderapp-remote`; `npm run build` in `frontend-vue-shell` after `npm ci` installed missing worktree deps, with existing Vite chunk-size/plugin timing warnings; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - GREEN post-merge with `origin/develop=71adae31`: `node --test src/lib/product-settings.test.js src/lib/bom.test.js src/lib/materials-ui.test.js src/lib/menu-ia.test.js src/lib/product-bean-list-split.test.js` passed 176/176; `go test ./internal/application/costing ./internal/interfaces/http/costing ./internal/interfaces/http/support -run 'TestPricingRuleTrial|TestDev45(2|3|4)|TestPricingRuleTrialPermissionIsReadOnly' -count=1` passed; `go test ./...` passed; `npm run build` passed with existing Vite chunk-size/plugin timing warnings; `scripts/verify_kferp.sh changed`; `git diff --cached --check`.
  - Browser/local: local production Vue build served at `http://127.0.0.1:55191/app/vue-shell?view=productPriceManagement&pr454=1` with mocked API. 商品价格管理 showed `Excel供应售价模板` row `试算`; drawer selected product `测试用`, sent payload `{pricing_rule_id:453, product_id:45301, quote_unit:"kg", overrides:{margin_rate, tax_rate, other_costs, post_markup_costs}}`; result showed `加价后价格`, `售价后附加成本`, `公式步骤`, `物料/BOM成本`, `生产项目成本`, `档位利润率/加价率`, `试算单价 116.71/kg`; console errors 0; non-trial write requests 0. Screenshot: `/tmp/pr454-pricing-rule-trial-excel-parity.png`.
- Deployment:
  - Deployed with PR-453 final development deploy at `origin/develop=56d44772b45223c5deb8339761ea77019c5b0cf2`; live PR-454 Excel-data acceptance still pending.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-08-pricing-rule-trial-excel-parity.md`.
- Last update: 2026-06-08 Asia/Shanghai
- Notes: 当前 `scripts/reserve_req_id.sh --claim` 在本 worktree 因 awk 多行变量报错；本条由 Codex 手工登记后因 `origin/develop` 已占用 PR-453，合并时顺延为 PR-454。后端在模板显式 `supplier_tier_markup` 或本次试算带 `post_markup_costs` 时使用 Excel 供应售价口径，未录入售价后附加成本的标准模板不受影响。

### PR-452-PRICING-RULE-TRIAL
- Branch: codex/pricing-rule-trial-20260608
- Owner/session: Codex / 2026-06-08
- Status: implemented locally; automated verification passed; local mocked browser acceptance passed; pending integration/deploy and real ERP BOM-data acceptance
- Scope: 商品价格管理在每个价格计算模板 / Pricing Rule 行增加 `试算`，选择商品读取当前生产 BOM/工序成本，按模板公式和临时录入口计算试算单价；试算只读，不保存到模板、商品价格表、发布快照或订单。
- DEV:
  - DEV-452-PRICING-RULE-TRIAL-API：新增 `POST /api/costing/pricing-rule-trial`，读取 Pricing Rule 和商品成本输入，返回公式步骤、试算单价、BOM/工序成本、警告和只读结果。
  - DEV-452-PRICING-RULE-TRIAL-UI：商品价格管理模板行增加 `试算`，打开右侧抽屉选择商品、报价单位和临时覆盖项并展示试算结果。
  - DEV-452-PRICING-RULE-TRIAL-DOCS：同步商品价格管理/产品价格表边界、试算入口、异常处理和验收证据。
- Verifier:
  - RED frontend: `node --test src/lib/product-settings.test.js` failed before implementation because `buildPricingRuleTrialPayload`、模板行 `试算`、试算抽屉和 `/api/costing/pricing-rule-trial` wiring were missing.
  - RED backend/API: `go test ./internal/application/costing -run 'TestPricingRuleTrial' -count=1` and `go test ./internal/interfaces/http/costing -run TestPricingRuleTrialAPI -count=1` failed before implementation because Pricing Rule trial service/API contracts were missing.
  - RED support/authz: `go test ./internal/interfaces/http/support -run TestDev452PricingRuleTrialContracts -count=1` failed before docs/API/UI markers existed; `go test ./internal/interfaces/http/support -run TestPricingRuleTrialPermissionIsReadOnly -count=1` failed because `POST /api/costing/pricing-rule-trial` was mapped to `costing.write`.
  - GREEN targeted: `node --test src/lib/product-settings.test.js` passed 126/126; `go test ./internal/application/costing -run 'TestPricingRuleTrial' -count=1` passed; `go test ./internal/interfaces/http/costing -run TestPricingRuleTrialAPI -count=1` passed; `go test ./internal/interfaces/http/support -run 'TestDev452PricingRuleTrialContracts|TestPricingRuleTrialPermissionIsReadOnly' -count=1` passed.
  - GREEN broader: `go test ./internal/application/costing ./internal/interfaces/http/costing ./internal/infrastructure/postgres/costing ./internal/interfaces/http/support -count=1` passed; `go test ./...` in `orderapp-remote` passed; `npm run build` in `frontend-vue-shell` passed with the existing Vite chunk-size warning; `scripts/verify_kferp.sh changed` passed; `git diff --check` passed.
  - Browser/local: local mock ERP served the current Vue production build at `http://127.0.0.1:5192/vue-shell?view=productPriceManagement`; 商品价格管理 showed template row `试算`; drawer selected `真实BOM试算商品`, auto-filled `kg`, posted only `{pricing_rule_id, product_id, customer_id, quote_unit, overrides}` to `/api/costing/pricing-rule-trial`; result showed BOM+工序成本 `48.85/kg`, 其他成本 `10/kg`, 损耗后成本 `66.88/kg`, 试算单价 `94.52/kg`, BOM版本 `v3`, 公式步骤 and warning; console errors 0.
- Deployment:
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-08-pricing-rule-trial.md`.
- Last update: 2026-06-08 Asia/Shanghai
- Notes: Existing uncommitted row-indent changes in `ProductSettingsView.vue` and `product-settings.test.js` are preserved as separate adjacent work.

### PR-451-PRODUCT-MASTER-SUBCATEGORY-HEADERS
- Branch: codex/product-master-subcategory-headers-20260608
- Owner/session: Codex / 2026-06-08
- Status: merged to develop and deployed to development; follow-up browser acceptance passed; pending Van product acceptance
- Scope: Van 浏览器验收反馈。商品档案列表使用 `product_catalog` 业务分组时，父组和子组都要作为分类标题展示；子组标题独立成行、缩进显示，只显示子组名，完整父/子路径作为上下文；商品行跟随所在父组/子组缩进；`目标分组` 候选支持父组和子组，普通业务标签不显示“商品分组 /”分组集名称前缀，支持把商品移动到具体子类里面。
- DEV:
  - DEV-451-PRODUCT-GROUP-SUBCATEGORY-HEADERS：商品档案分组列表读取分组项层级，父组、子组分别生成分组标题，子组标题用缩进和完整路径 title 表达层级。
  - DEV-451-PRODUCT-GROUP-MOVE-SUBCATEGORY：`目标分组` 下拉列出父组和子组，移动候选显示父组 / 子组路径但不显示分组集名称。
  - DEV-451-PRODUCT-GROUP-ITEM-INDENT：商品档案商品行使用所在分组 depth 计算缩进，连续商品行都跟随父组/子组缩进，不再只缩进紧跟标题的第一行。
- Verifier:
  - RED frontend: `node --test src/lib/product-settings.test.js` failed before implementation because `businessGroupItemMoveOptions(..., { includeGroupName: false })` did not expose child depth/parent metadata and 商品档案分组标题没有子组层级信息。
  - RED follow-up frontend: `node --test src/lib/product-settings.test.js` failed before implementation because 商品行缺少 `classificationItemIndentStyle(group)`，CSS 仍只靠紧邻分组标题的固定缩进。
  - GREEN follow-up targeted: `node --test src/lib/product-settings.test.js` passed 124/124.
  - GREEN follow-up broader: `node --test src/lib/product-settings.test.js src/lib/bom.test.js` passed 137/137; `go test ./internal/interfaces/http/support -run TestDev451ProductMasterSubcategoryHeadersContracts -count=1` passed; `npm run build` in `frontend-vue-shell` passed with existing Vite chunk-size warning; `go test ./...` in `orderapp-remote` passed; `scripts/verify_kferp.sh changed` passed.
  - GREEN follow-up deploy: feature branch `codex/product-group-row-indent-20260608` pushed and fast-forward merged; implementation commit `origin/develop=d95e3b50c34bc4b8ae3b236c2bfddd0d5721f0f3` deployed to development. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260608141222`. Deploy script ran Vue shell build, miniapp typecheck/build, miniapp `build:mp-weixin`, Docker build, and container-internal `go test ./...`.
  - GREEN follow-up smoke/browser: `erp_orderapp` Up, `erp_postgres` healthy, unauthenticated `/app/` returned 303 to `/app/orders`, authenticated `/app/vue-shell/?view=productMaster&pr451_indent_smoke=1` returned 200, support API exposed `DEV-451-PRODUCT-GROUP-ITEM-INDENT`, server docs exposed `商品行跟随所在父组/子组缩进`. Browser `商品档案` console errors 0; child group `意式拼配豆` header had `--classification-group-indent: 40px` and its product row had `--classification-item-indent: 42px` / computed padding `42px`; parent group `BOM-咖啡熟豆` header had `--classification-group-indent: 16px` and its product row had `--classification-item-indent: 18px` / computed padding `18px`. Screenshot: `/tmp/pr451-deployed-product-indent.png`.
  - GREEN targeted: `node --test src/lib/product-settings.test.js src/lib/bom.test.js` passed 137/137; `go test ./internal/interfaces/http/support -run 'TestDev451ProductMasterSubcategoryHeadersContracts|TestDev450BomGroupUsageSelectionContracts' -count=1` passed.
  - GREEN broader: `go test ./internal/interfaces/http/support -count=1` passed; `go test ./...` in `orderapp-remote` passed; `npm run build` in `frontend-vue-shell` passed with existing Vite chunk-size warning; `scripts/verify_kferp.sh changed` passed; `git diff --check` passed.
  - GREEN post-merge: after merging latest `origin/develop=d7f93748`, `node --test src/lib/product-settings.test.js src/lib/bom.test.js` passed 137/137; targeted support tests passed; `scripts/verify_kferp.sh changed` passed; `npm run build` passed with existing Vite chunk-size warning; `go test ./...` passed; `git diff --check` passed.
  - GREEN deploy: feature branch pushed and merged; implementation commit `origin/develop=f4cebbeb6a00ba20736c2293c6ce5f3cdf7083b9` deployed to development. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260608134526`. Deploy script ran Vue shell build, miniapp typecheck/build, miniapp `build:mp-weixin`, Docker build, and container-internal `go test ./...`.
  - GREEN smoke/browser: `erp_orderapp` Up, `erp_postgres` healthy, unauthenticated `/app/` returned 303 to `/app/orders`, authenticated `/app/vue-shell/?view=productMaster` returned 200, support API exposed `PR-451-PRODUCT-MASTER-SUBCATEGORY-HEADERS`, deployed docs/source exposed PR-451 markers. Browser `商品档案` showed parent header `商品-咖啡熟豆` with 16px indent and child header `意式拼配豆` with `classification-subgroup-row`, title `商品-咖啡熟豆 / 意式拼配豆`, 40px indent, target group option `商品-咖啡熟豆 / 意式拼配豆`, no `商品分组 /` prefix in headers/options, and console errors 0. Browser screenshot capture timed out in the in-app Browser after DOM/console acceptance.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-08-product-master-subcategory-headers.md`.
- Last update: 2026-06-08 Asia/Shanghai

### PR-450-BOM-GROUP-USAGE-SELECTION
- Branch: codex/bom-group-list-layout-followup-20260608
- Owner/session: Codex / 2026-06-08
- Status: merged to develop and deployed to development; browser acceptance passed; pending Van product acceptance
- Scope: Van 浏览器验收反馈。生产 BOM 功能先通过 `使用分组` 启用某套通用分组，`目标分组` 下拉展示已启用用途的可移动分组项；顶部分组 Tab 只展示当前 BOM 列表中已经被 BOM 实际归组使用的分组项，没被 BOM 使用的分组项不展示；业务标签去掉“商品分组 /”这类分组集名称前缀；表格不再单独展示“分组”列，分组分类由 Tab/列表范围体现。
- DEV:
  - DEV-450-BOM-GROUP-USAGE-ENABLE：新增 `POST /api/business-groups/:id/usages`，幂等启用通用分组用途并写操作日志。
  - DEV-450-BOM-GROUP-USED-TABS：生产 BOM 顶部 Tab 只从已有 BOM 归组派生，目标分组只列出已启用 `production_bom` 用途的分组项。
  - DEV-450-BOM-GROUP-LABELS：生产 BOM 分组标签只显示父组 / 子组路径，不显示分组集名称。
  - DEV-450-BOM-GROUP-LIST-LAYOUT：`使用分组` 放在可用分组选择左侧；`移动到分组` 放在目标分组选择左侧并位于使用分组下一行；分组 Tab 位于分组操作区下方、列表过滤区上方；生产 BOM 表格删除独立“分组”列。
- Verifier:
  - RED frontend: `node --test src/lib/product-settings.test.js src/lib/bom.test.js` failed before implementation because BOM 页面缺少 `使用分组` 入口，Tab 和目标分组仍共用所有分组选项，标签仍带分组集前缀。
  - RED API: `go test ./internal/interfaces/http/catalog -run 'TestBusinessGroup(ItemsAPIWritesGenericGroupItems|UsageAPIEnablesGenericGroupForProductionBOM)$' -count=1` failed because `POST /api/business-groups/:id/usages` returned 405.
  - RED follow-up frontend: `node --test src/lib/bom.test.js` failed because分组 Tab 仍在操作区上方、仍从可移动分组候选派生，并且表格仍展示独立“分组”列。
  - GREEN follow-up frontend: `node --test src/lib/bom.test.js` passed 13/13.
  - GREEN follow-up broader: `node --test src/lib/bom.test.js src/lib/product-settings.test.js` passed 137/137; `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing Vite chunk-size warning; `go test ./internal/interfaces/http/support -count=1` passed; `go test ./...` in `orderapp-remote` passed; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - GREEN targeted: `node --test src/lib/product-settings.test.js src/lib/bom.test.js` passed 137/137; `go test ./internal/application/catalog ./internal/interfaces/http/catalog ./internal/infrastructure/postgres/catalog ./internal/interfaces/http/support -count=1` passed.
  - GREEN broader: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing Vite chunk-size warning; `go test ./...` in `orderapp-remote` passed; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - GREEN deploy/browser: feature branch pushed and merged; development deploy ran from `origin/develop=a78f927a9fe1a7105d4360e80eb3b85bfc14ceaa` before this evidence note. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260608131152`. Deploy script ran Vue shell build, miniapp typecheck/build, miniapp `build:mp-weixin`, Docker image build, and container-internal `go test ./...`.
  - GREEN smoke/browser: `erp_orderapp` Up, `erp_postgres` healthy, unauthenticated `/app/` returned 303 to `/app/orders`, authenticated `/app/vue-shell/?view=bom` returned 200, support API exposed `PR-450-BOM-GROUP-USAGE-SELECTION` and `DEV-450-BOM-GROUP-LIST-LAYOUT`, deployed source exposed `productionBomUsedGroupOptions` and `bom-group-use-row`. Browser 生产 BOM page showed tabs `全部分组 / 未分类 / BOM-咖啡熟豆`, no `商品分组 /` prefix, toolbar order checks true, table headers omitted `分组`, console logs empty. Screenshots: `/tmp/pr450-deployed-bom-group-toolbar.png`, `/tmp/pr450-deployed-bom-group-table.png`.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-08-production-bom-group-usage-selection.md`.
- Last update: 2026-06-08 Asia/Shanghai

### PR-449-PRICE-LIST-SELECTION-FEEDBACK
- Branch: codex/price-list-selection-feedback-20260608
- Owner/session: Codex / 2026-06-08
- Status: merged to develop and deployed to development; follow-up deployed browser acceptance passed; pending Van product acceptance
- Scope: 商品价格表生成/配置区继续降噪：主页面删除旧价格表预览卡，直接展示 `Price List / Item Price 生成规则`、选品、平铺价格行、预览和发布/PDF 动作；顶部按钮改为 `价格表配置`，只维护版本、样式、归属和来源配置；`模板继承规则` 改名 `计价模式规则` 并改为按钮弹窗。分类/商品行摘要不再展示“父类/子类”层级字样，继承态统一显示“继承分类”；不继承时直接显示实际计价模板或方式；点击摘要后用弹窗编辑计价或展示配置。没有生成价格行时隐藏“平铺价格行”块；预览必须按当前勾选商品生成，不能因为当前已发布版本内容为空而显示空封面。
- DEV:
  - DEV-449-PRICE-LIST-SUMMARY-DIALOG：A/B 位置只显示摘要和覆盖状态，分类计价、商品计价、商品展示统一进入弹窗编辑。
  - DEV-449-PRICE-LIST-PREVIEW-CURRENT-SELECTION：生成抽屉预览使用当前选品；仅下载历史发布快照时复用该发布版本内容；空平铺价格行不显示。
  - DEV-449-PRICE-LIST-PAGE-CONFIG：旧价格表预览卡下线，生成规则、选品、平铺价格行和预览外提到主页面；`计价模式规则` 用按钮弹窗展示。
- Verifier:
  - Frontend RED: `node --test src/lib/costing-bean-list-version-ui.test.js` failed before implementation because config dialog, inherited summary and current-selection preview behavior were missing.
  - Frontend GREEN: `node --test src/lib/costing-bean-list-version-ui.test.js` passed 16/16; `node --test src/lib/costing-bean-list-version-ui.test.js src/lib/bean-list-pdf.test.js src/lib/product-settings.test.js` passed 165/165.
  - Follow-up frontend RED: `node --test src/lib/costing-bean-list-version-ui.test.js` failed because `price-list-page-config` and `计价模式规则` modal behavior were missing.
  - Follow-up frontend GREEN: `node --test src/lib/costing-bean-list-version-ui.test.js` passed 17/17; `node --test src/lib/costing-bean-list-version-ui.test.js src/lib/bean-list-pdf.test.js src/lib/product-settings.test.js` passed 166/166; `npm run build` in `frontend-vue-shell` passed with existing Vite chunk-size warning.
  - Support/API contract: `go test ./internal/interfaces/http/support -run 'TestDev449PriceListSelectionFeedbackContracts|TestDev447PriceListSelectionCompactContracts|TestDev445PriceListInlineSelectionConfigContracts|TestDev309BeanListVersionDownloadDocsAndWiring' -count=1` passed; `go test ./internal/interfaces/http/support -count=1` passed.
  - Build/browser: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing Vite chunk-size warning. Local browser `http://127.0.0.1:5185/vue-shell/?view=costing` loaded current branch with development API; 生成价格表抽屉 showed 2 category summaries and 2 product summaries, no inline config panels, no `父类/子类` wording in selection summaries, no empty flat-row block, preview showed 2 products, category/product/display dialogs opened, console errors for the verification URL were 0. Screenshot: `/tmp/pr448-local-price-list-selection-feedback.png`.
  - Follow-up browser: mocked local Vue shell on `http://127.0.0.1:5187/vue-shell/?view=costing` at 599x752 rendered main-page `price-list-page-config=1`, old `.collapsible-bean-section=0`, `.price-list-model-panel=0`; `价格表配置` opened the renamed config drawer without duplicate generation rules; `计价模式规则` opened a modal with `商品 > 子类 > 父类 > 价格表` and `group_source=price_list`; page text no longer contained `模板继承规则`; console errors 0. Screenshot: `/tmp/pr449-price-list-page-config-followup.png`.
  - Follow-up post-merge: after merging latest `origin/develop`, `node --test src/lib/costing-bean-list-version-ui.test.js src/lib/bean-list-pdf.test.js src/lib/product-settings.test.js` passed 166/166; `go test ./internal/interfaces/http/support -count=1` passed; `scripts/verify_kferp.sh changed` passed; `scripts/verify_kferp.sh frontend-build` passed with existing Vite chunk-size warning; `git diff --check` passed.
  - Deploy hardening: first follow-up deploy build failed inside Docker `go test ./...` because `internal/interfaces/http/costing` still expected old `productPriceListPreviewSections` / `.collapsible-bean-section` markers. Updated those source contracts to `price-list-page-config` and current inline configuration markers; `go test ./internal/interfaces/http/costing -count=1`, `go test ./internal/interfaces/http/support -count=1`, and local `go test ./...` passed.
  - Follow-up deploy: browser-comment follow-up was pushed through `develop`; `origin/develop=e1a1b7f15f65b0b66de4fefd498841173863bee6` deployed to development. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260608121235`. Deploy script ran Vue shell build, miniapp typecheck/build, miniapp `build:mp-weixin`, Docker image build, and container-internal `go test ./...`.
  - Follow-up smoke/browser: `erp_orderapp` Up, `erp_postgres` healthy, unauthenticated `/app/` returned 303 to `/app/orders`, authenticated `/app/vue-shell/?view=costing` returned 200, support API exposed `PR-449-PRICE-LIST-SELECTION-FEEDBACK`, deployed source exposed `price-list-page-config` / `price-list-rules-dialog` / `价格表配置` / `DEV-449-PRICE-LIST-PAGE-CONFIG`. Browser `https://erp.qacoohee.com/vue-shell?view=costing&pr449_followup=1` at 599x752 rendered 商品数 2 and `选择分类和产品 2/2 款`; main page had `price-list-page-config=1`, old `.collapsible-bean-section=0`, `.price-list-model-panel=0`; `价格表配置` opened the renamed drawer without duplicate generation rules; `计价模式规则` opened the modal with `商品 > 子类 > 父类 > 价格表` and `group_source=price_list`; `模板继承规则` absent; console errors 0. Screenshot: `/tmp/pr449-deployed-price-list-page-config-followup.png`.
  - Previous deploy before browser-comment follow-up: feature branch pushed; `origin/develop=f15d99508044c0b90dc85c4ef3c272f039a61644` deployed to development. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260608113859`. Deployed browser 商品价格表生成抽屉 showed compact summaries, no `父类/子类` wording, no empty `平铺价格行` block, preview rendered 2 selected products, dialogs opened, console errors 0. Screenshot: `/tmp/pr449-deployed-price-list-selection-feedback.png`.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`.
- Last update: 2026-06-08 Asia/Shanghai

### PR-448-PRODUCTION-BOM-GROUP-OPTIONS-STATUS
- Branch: codex/production-bom-group-options-status
- Owner/session: Codex / 2026-06-08
- Status: merged to develop and deployed to development; browser acceptance passed; pending Van product acceptance
- Scope: 修复生产 BOM 批量移动时“目标分组”只剩“未分组”、选不到分组管理里已有业务分组的问题；商品档案配置抽屉的“被哪些 BOM 使用”增加 `BOM状态`，区分 `默认状态`、`启用状态`、`失效状态`。
- DEV:
  - DEV-448-BOM-GROUP-TARGET-OPTIONS：生产 BOM 页面加载全部可用业务分组，目标分组选项不再被 `production_bom` 用途预过滤；保存归组时若分组尚未声明 `production_bom` 用途，自动补充用途并写操作日志。
  - DEV-448-PRODUCT-BOM-USAGE-STATUS：生产 BOM 使用查询返回 `bom_status` 和 `is_default`，商品档案只读 BOM 使用列表展示默认/启用/失效状态。
- Verifier:
  - RED frontend: `node --test src/lib/product-settings.test.js` 曾失败，因为 `businessGroupItemMoveOptions(..., 'production_bom', { includeGroupsWithoutUsage: true })` 对已有非 BOM 用途分组返回空，并且商品档案抽屉没有 `BOM状态` / `bomUsageStatusLabel`。
  - RED API: `go test ./internal/interfaces/http/bom -run TestProductionBomProductUsageAPIReturnsOutputAndComponentBoms -count=1` 曾因 `ProductionBomUsedByBom` 缺少 `BomStatus` / `IsDefault` 编译失败。
  - RED repository marker: `go test ./internal/infrastructure/postgres/catalog -run TestBusinessGroupAssignmentsSupportStringObjectRefsAndAudit -count=1` 曾因缺少 assignment 保存时补用途逻辑失败。
  - GREEN targeted: `node --test src/lib/product-settings.test.js` passed 124/124; `go test ./internal/interfaces/http/bom -run TestProductionBomProductUsageAPIReturnsOutputAndComponentBoms -count=1`; `go test ./internal/infrastructure/postgres/catalog -run TestBusinessGroupAssignmentsSupportStringObjectRefsAndAudit -count=1`.
  - GREEN broader: `node --test src/lib/bom.test.js src/lib/product-settings.test.js` passed 137/137; `go test ./internal/interfaces/http/bom ./internal/infrastructure/postgres/bom ./internal/infrastructure/postgres/catalog ./internal/interfaces/http/catalog ./internal/interfaces/http/support -count=1`; `npm run build` in `frontend-vue-shell`; `go test ./...` in `orderapp-remote`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - GREEN post-merge: after merging latest `origin/develop`, `node --test src/lib/bom.test.js src/lib/product-settings.test.js` passed 137/137; related Go package tests passed; `npm run build` passed with existing Vite chunk-size warning; `scripts/verify_kferp.sh changed` passed.
  - GREEN deploy: feature branch pushed; `origin/develop=49ca2224c7ae4d166e3573a050f1455c7578a1cf` deployed to development. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260608112250`. Deploy script ran Vue shell build, miniapp typecheck/build, miniapp `build:mp-weixin`, Docker build, and container-internal `go test ./...`.
  - GREEN smoke/browser: `erp_orderapp` Up, `erp_postgres` healthy, unauthenticated `/app/` returned 303 to `/app/orders`, authenticated `/app/vue-shell/?view=bom` returned 200. Deployed docs/source expose `PR-448`, `BOM状态`, and `apiGet('/api/business-groups')`. Browser 生产 BOM 页面目标分组选项 included `商品分组 / 商品-咖啡熟豆`, `商品分组 / BOM-咖啡熟豆`, `商品分组 / BOM1`; 商品档案配置抽屉 for product `539` showed `BOM状态：默认状态`; console errors 0. Screenshots: `/tmp/pr448-bom-target-group.png`, `/tmp/pr448-product-bom-status.png`.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/acceptance/2026-06-08-production-bom-group-options-status.md`.
- Last update: 2026-06-08 Asia/Shanghai

### PR-447-PRICE-LIST-SELECTION-COMPACT
- Branch: codex/price-list-selection-compact
- Owner/session: Codex / 2026-06-08
- Status: merged to develop and deployed to development; pending Van product acceptance
- Scope: PR-445 验收反馈。商品价格表生成抽屉的“选择分类和产品”区域继续保留 A/B 位置，但默认只显示勾选、名称、款数和计价/展示状态摘要；父类/子类计价、商品行计价、标签和标红词改为按需展开编辑，避免选品区看起来像配置表。
- DEV:
  - DEV-447-PRICE-LIST-CATEGORY-COMPACT：分类头默认显示父类/子类计价摘要和覆盖状态，点开“计价”后才展示父类计价、子类计价下拉。
  - DEV-447-PRICE-LIST-PRODUCT-COMPACT：商品行默认显示商品行计价和展示摘要，点开“计价”后才展示商品行计价下拉，点开“展示”后才展示标签和标红词。
- Verifier:
  - Frontend RED: `node --test src/lib/costing-bean-list-version-ui.test.js` failed before implementation because `category-pricing-summary` was missing.
  - Frontend GREEN: `node --test src/lib/costing-bean-list-version-ui.test.js` passed 15/15; `node --test src/lib/costing-bean-list-version-ui.test.js src/lib/bean-list-pdf.test.js src/lib/product-settings.test.js` passed 164/164.
  - Support/API contract: `go test ./internal/interfaces/http/support -run TestDev447PriceListSelectionCompactContracts -count=1` passed; `go test ./internal/interfaces/http/support -run 'TestDev44(5|7)PriceList' -count=1` passed.
  - Build: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing Vite chunk-size warning; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - Browser: local mocked Vue shell `http://127.0.0.1:5182/vue-shell/?view=costing` rendered 商品价格表生成抽屉; default state showed 1 category summary and 1 product summary with 0 category/product pricing/display config panels; clicking category `计价` showed 父类计价/子类计价; clicking product `计价` showed 商品行计价; clicking product `展示` showed label and 标红词 input; browser console errors 0. Screenshot: `/tmp/pr447-price-list-selection-compact.png`.
  - Deployment smoke: development stack deployed and rendered `https://erp.qacoohee.com/app/vue-shell/?view=costing`; deployed drawer default state showed category/product summaries with 0 pricing/display config panels, interaction opened category `计价`, product `计价`, and product `展示`, browser console errors 0. Screenshot: `/tmp/pr447-deployed-price-list-selection-compact.png`.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`.
- Last update: 2026-06-08 Asia/Shanghai

### PR-446-GROUP-DEFAULT-LABEL-HIDE-FOLLOWUP
- Branch: codex/group-assignment-display-move
- Owner/session: Codex / 2026-06-07
- Status: implementation complete locally; pending full verification, merge to develop, deploy, and browser acceptance
- Scope: 商品档案、生产 BOM、仓库库存普通页面使用泛化分组时，不再把迁移兼容用的“商品默认分组 / 生产 BOM 默认分组 / 仓库库存默认分组”作为业务选项或列表标签展示。商品档案按业务分组路径展示商品，勾选商品后通过“目标分组”移动到已有分组项；仓库库存和 BOM 使用相同的默认容器隐藏规则。
- DEV:
  - DEV-446-BUSINESS-GROUP-LABELS：抽出通用分组显示 helper，系统默认分组集名称隐藏，只显示父组/子组路径或“未分组”。
  - DEV-446-PRODUCT-GROUPED-MOVE：商品档案分组展示和移动选项复用通用 helper，工具栏文案改为“目标分组”，不再出现“分组集 / 父组 / 子组”或“商品默认分组”。
  - DEV-446-WAREHOUSE-BOM-LABELS：仓库库存和生产 BOM 展示层复用默认容器隐藏规则，旧专用 BOM 分组写入口测试口径收敛到“到分组管理维护”。
- Verifier:
  - RED product helper/UI: `node --test src/lib/product-settings.test.js` failed before implementation because `businessGroupDisplayGroups` export缺失；追加文案测试后同命令 failed because Vue 仍显示“分组集 / 父组 / 子组”。
  - RED BOM/warehouse: `node --test src/lib/materials-ui.test.js` and `node --test src/lib/bom.test.js` failed before implementation because仓库库存仍手拼 `group.name / 父组 / 子组`，BOM 未接入 `isSystemDefaultBusinessGroup`，且旧测试仍要求已下线的专用分组写 API/旧文案。
  - GREEN targeted: `node --test src/lib/product-settings.test.js` passed 124/124; `node --test src/lib/materials-ui.test.js` passed 5/5; `node --test src/lib/bom.test.js` passed 13/13.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/acceptance/2026-06-07-business-group-object-unification.md`.
- Last update: 2026-06-07 Asia/Shanghai

### PR-445-PRICE-LIST-INLINE-SELECTION-CONFIG
- Branch: codex/price-list-config-inline-selection
- Owner/session: Codex / 2026-06-07
- Status: local verified; merge/deploy pending
- Scope: 商品价格表生成抽屉的计价配置挪位。旧的独立父类计价配置、子类计价配置和商品行覆盖配置表下线；父类/子类配置直接放到“选择分类和产品”的分类头 A 位置，商品覆盖配置直接放到商品勾选行 B 位置；继承解析仍是 `商品 > 子类 > 父类 > 价格表`。
- DEV:
  - DEV-445-PRICE-LIST-CATEGORY-INLINE-CONFIG：分类头 A 位置直接维护父类计价和子类计价，继续写入原有父类/子类选择状态。
  - DEV-445-PRICE-LIST-PRODUCT-INLINE-CONFIG：商品勾选行 B 位置直接维护商品计价覆盖，继续写入原有商品覆盖状态。
- Verifier:
  - RED frontend: `node --test src/lib/costing-bean-list-version-ui.test.js` failed before implementation because old standalone pricing config still appeared in the builder and A/B positions had no pricing controls.
  - GREEN frontend: `node --test src/lib/costing-bean-list-version-ui.test.js` passed 14/14; `node --test src/lib/costing-bean-list-version-ui.test.js src/lib/bean-list-pdf.test.js src/lib/product-settings.test.js` passed 163/163.
  - GREEN support/API contract: `go test ./internal/interfaces/http/support -run TestDev445PriceListInlineSelectionConfigContracts -count=1`; `go test ./internal/interfaces/http/support -count=1`.
  - GREEN build: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing Vite chunk-size warning.
  - GREEN local browser: mocked local Vue shell on `http://127.0.0.1:5178/vue-shell/?view=costing` rendered 商品价格表; 生成抽屉 `Price List / Item Price 生成规则` no longer contained independent 父类计价配置/子类计价配置/product-override-row; 分类头 A 位置 showed 父类计价 and 子类计价; 商品勾选行 B 位置 showed 商品行计价; no console/page errors. Screenshot: `/tmp/pr445-price-list-inline-selection-config.png`.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-06-07-price-list-inline-selection-config.md`.
- Last update: 2026-06-07 Asia/Shanghai

### PR-444-PRICING-RULE-COST-SOURCE-UX
- Branch: codex/pricing-rule-cost-source-ux
- Owner/session: Codex / 2026-06-07
- Status: merged to develop and deployed to development; pending Van product acceptance
- Scope: 商品价格管理的 Pricing Rule 成本配置修正版。基础成本固定为 `生产 BOM 成本（物料+工序）`；删除商品成本上下文、成本取数口径、库存成本、手工成本和最近采购成本配置；其他成本通过 KV 输入；价格计算模板支持编辑和失效。
- DEV:
  - DEV-444-PRICING-RULE-COST-SOURCE：旧 `product_cost_context/inventory_cost/manual_cost/last_purchase_cost` 保存时归一为 `bom_current_cost`，前端只显示 `生产 BOM 成本（物料+工序）`。
  - DEV-444-PRICING-RULE-OTHER-COSTS：`calculation_json` 不再保存 `cost_components`，改为保存 `other_costs` KV。
  - DEV-444-PRICING-RULE-EDIT-DEACTIVATE：商品价格管理模板列表支持 `编辑模板` 和 `失效`。
- Verifier:
  - RED frontend: `node --test src/lib/product-settings.test.js` failed before implementation because Pricing Rule payload still returned `product_cost_context/cost_components` and 商品价格管理 UI still exposed旧成本来源/成本项配置 while lacking 其他成本、编辑、失效。
  - RED API: `go test ./internal/interfaces/http/catalog -run 'TestProductPricingRuleAPI(ReplacesFinalPriceRecordMasterData|SavesCalculationTemplateWithoutQuantityTiers|CanDeactivateExistingTemplate)' -count=1` failed before implementation because API defaulted to `product_cost_context` and response kept `cost_components`.
  - GREEN targeted: `node --test src/lib/product-settings.test.js` passed 123/123; `go test ./internal/interfaces/http/catalog -run 'TestProductPricingRuleAPI(ReplacesFinalPriceRecordMasterData|SavesCalculationTemplateWithoutQuantityTiers|CanDeactivateExistingTemplate|RejectsQuantityTierFieldsInsideCalculationTemplate)' -count=1`; `go test ./internal/application/catalog -run 'TestPricingRuleAndPriceTierTemplateServicesUseNewPriceListModel' -count=1`.
  - GREEN support/broader: `go test ./internal/interfaces/http/support -run 'TestDev443PricingRuleCalculationTemplateContracts|TestDev444PricingRuleCostSourceUXContracts' -count=1`; `go test ./internal/application/catalog ./internal/interfaces/http/catalog ./internal/interfaces/http/support -count=1`; `go test ./...` in `orderapp-remote`; `npm run build` in `frontend-vue-shell`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - GREEN local browser: mocked read-only API smoke rendered 商品价格管理 with `基础成本`、`生产 BOM 成本（物料+工序）`、`其他成本`、`全局币种配置`、`编辑模板`、`失效`; removed markers were absent; console errors `0`; screenshot `/tmp/pr444-pricing-rule-cost-source-ux.png`.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-06-07-pricing-rule-cost-source-ux.md`.
- Last update: 2026-06-07 Asia/Shanghai

### PR-443-PRICING-RULE-CALCULATION-TEMPLATE
- Branch: codex/pricing-rule-calculation-template
- Owner/session: Codex / 2026-06-07
- Status: merged to develop and deployed to development; follow-up API scenario, smoke, cleanup verification, and browser acceptance passed; pending Van product acceptance
- Scope: 商品价格管理的 Pricing Rule 从薄利润/税率模板升级为通用价格计算模板；Pricing Rule 只保存公式配置和公式版本，不保存数量档位、每档最终价或客户专属档位。商品价格表生成平铺价格行时冻结 Pricing Rule 公式快照，数量档位继续属于阶梯模板或价格表生成上下文。
- DEV:
  - DEV-443-PRICING-RULE-SCHEMA：`product_pricing_rules` 增加 `calculation_json` 和 `formula_version`；API 保存前拒绝把数量档位字段写入 Pricing Rule。
  - DEV-443-PRICING-RULE-UI：商品价格管理表单展示基础成本、其他成本、损耗/出率、利润方式、税费方式、最低毛利、取整、公式版本和试算说明。
  - DEV-443-PRICE-LIST-FORMULA-SNAPSHOT：商品价格表平铺价格行冻结 Pricing Rule 公式版本和公式配置，档位上下文仍只保存在价格行和阶梯模板中。
- Verifier:
  - RED frontend: `node --test src/lib/product-settings.test.js` failed before implementation because Pricing Rule payload and 商品价格管理 UI lacked `calculation_json/formula_version` and formula fields.
  - RED API: `go test ./internal/interfaces/http/catalog -run 'TestProductPricingRuleAPI(ReplacesFinalPriceRecordMasterData|SavesCalculationTemplateWithoutQuantityTiers)' -count=1` failed before implementation because API response missed `formula_version`.
  - RED support: `go test ./internal/interfaces/http/support -run TestDev443PricingRuleCalculationTemplateContracts -count=1` failed before implementation because schema/docs/UI contract markers were absent.
  - GREEN targeted: `node --test src/lib/product-settings.test.js` passed 123/123; `go test ./internal/interfaces/http/catalog -run 'TestProductPricingRuleAPI(ReplacesFinalPriceRecordMasterData|SavesCalculationTemplateWithoutQuantityTiers|RejectsQuantityTierFieldsInsideCalculationTemplate)' -count=1`; `go test ./internal/interfaces/http/support -run TestDev443PricingRuleCalculationTemplateContracts -count=1`.
  - GREEN broader: `go test ./internal/application/catalog ./internal/infrastructure/postgres/catalog ./internal/interfaces/http/catalog ./internal/interfaces/http/support ./internal/application/costing -count=1`; `npm run build` in `frontend-vue-shell`; `git diff --check`; `scripts/verify_kferp.sh changed`; `go test ./...` in `orderapp-remote`.
  - GREEN local browser: Vite dev server `http://127.0.0.1:5173/vue-shell/` with mocked auth/API rendered 商品价格管理 and showed formula fields plus formula version `v2` with no console/page errors. Screenshot: `/tmp/pr443-price-management-local.png`.
  - GREEN deploy gate: feature branch pushed; `origin/develop=c08b0aa88aaddea2a5dd724590998a7242ba3e74` deployed to development. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260607214343`. Deploy script ran Vue shell build, miniapp typecheck/build, Docker build, and container-internal `go test ./...`.
  - GREEN smoke: `erp_orderapp` Up, `erp_postgres` healthy, unauthenticated `/app/` returned 303, authenticated `/app/vue-shell/?view=productPriceManagement` returned 200, deployed docs/schema expose `PR-443`/`calculation_json`/`formula_version`, deployed `/api/product-settings` returns Pricing Rules with `formula_version` and `calculation_json`, and invalid Pricing Rule `calculation_json.min_qty` was rejected with 400.
  - GREEN follow-up local: `node --test src/lib/product-settings.test.js` passed 123/123; `PYTHONPYCACHEPREFIX=/tmp/kferp_pycache python3 -m unittest scripts.scenario_acceptance_test -v`; `PYTHONPYCACHEPREFIX=/tmp/kferp_pycache python3 scripts/scenario_acceptance.py --dry-run`; `go test ./internal/interfaces/http/support -count=1`; `go test ./...`; `npm run build` in `frontend-vue-shell`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - GREEN follow-up deploy: feature branch pushed and merged; `origin/develop=d152c48843d504d1e56e0bdb13879ff1e6c53ea9` deployed to development. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260607224119`. Deploy script ran Vue shell build, miniapp typecheck/build, miniapp `build:mp-weixin`, Docker build, and container-internal `go test ./...`.
  - GREEN follow-up smoke: `erp_orderapp` Up, `erp_postgres` healthy, unauthenticated `/app/` returned 303, authenticated `/app/vue-shell/?view=productConfigTemplates` returned 200, deployed scenario script contains miniapp settlement-order assertion, and deployed docs require post-deploy scenario to create/login miniapp account, read customer products and settlement service, then disable miniapp/portal/template access during cleanup.
  - GREEN follow-up scenario: `python3 scripts/scenario_acceptance.py --base-url https://erp.qacoohee.com/app --basic-auth <redacted> --allow-writes` passed with run `PR442-SCENARIO-20260607-KKWZDW`; created customer `179`, material `55`, product `549`, business group `91`, assignments `20858/20860/20861`, production BOM `3315`, Pricing Rule `10`, tier template `10`, customer reference `10`, price-list publication `66`, order `1533`; miniapp customer-products and settlement service both returned 200 and settlement exposed generated order `1533`.
  - GREEN follow-up cleanup/browser: scenario cleanup voided order `1533`, withdrew publication `66`, disabled generated miniapp login/portal/template access, deleted generated group assignments, deactivated generated group/BOM/product/customer/Pricing Rule/tier/customer reference, and deprecated material `55`; `/api/stock/warehouse-inventory?q=PR442-SCENARIO-20260607-KKWZDW` returned `total=0`. Browser 商品配置模板 no longer shows `分类模板`; 浏览器 分组管理 exposes `新增大类`, saved temporary item `PR443-BROWSER-20260607` through `/api/business-group-items`, showed no `classification write APIs are legacy readonly`, then item `2700` was soft-deleted and no longer appears. Screenshot: `/tmp/pr443-followup-group-management.png`.
  - Known unrelated baseline: `scripts/verify_kferp.sh frontend-tests` currently fails 8 historical Vue tests on both `origin/develop=50011b74` and this feature branch, in BOM/workspace/customer-portal/warehouse surfaces not touched by PR-443; PR-443 targeted frontend test and build passed.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-06-07-pricing-rule-calculation-template.md`.
- Last update: 2026-06-07 Asia/Shanghai

### PR-442-BUSINESS-GROUP-OBJECT-UNIFICATION
- Branch: codex/business-group-object-unification
- Owner/session: Codex / 2026-06-07
- Status: merged to develop and deployed to development; post-deploy self-cleaning API scenario, smoke, cleanup verification, and browser acceptance passed; pending Van product acceptance
- Scope: 商品管理、生产 BOM、仓库库存的分类/分组统一收敛到泛化 `分组管理` 和 `business_group_assignments`；商品、BOM、仓库使用通用归组 API，旧商品分类模板、商品分类写入、生产 BOM 专用大组/组内分类普通写入口下线；商品价格表默认读取商品档案分组，价格表覆盖只固化到价格表版本快照。
- DEV:
  - DEV-442-GENERIC-GROUP-ASSIGNMENTS：补齐通用对象归组 schema/service/API，支持数字对象 id 和仓库 code 字符串对象引用，写操作留操作日志。
  - DEV-442-PRODUCT-GROUP-ASSIGNMENT：商品档案列表、保存、移动和展示改用 `business_group_assignments`，不再写 `product_category_id` 或 `classification_template_id`。
  - DEV-442-BOM-GROUP-ASSIGNMENT：生产 BOM 列表、保存、复制和移动改用泛化分组，旧 `production_bom_groups/group_categories` 写入口下线。
  - DEV-442-WAREHOUSE-GROUP-ASSIGNMENT：仓库库存按仓库 code 归组，仓库列表返回分组，库存查询可按分组过滤仓库。
  - DEV-442-PRICE-LIST-GROUP-SNAPSHOT：商品价格表默认读取商品档案分组，价格表覆盖固化到发布快照且不回写商品档案。
- Verifier:
  - RED targeted: `go test ./internal/infrastructure/postgres/catalog -run 'TestBusinessGroupAssignmentsSupportStringObjectRefsAndAudit|TestProductWritesUseBusinessGroupAssignmentsInsteadOfLegacyCategoryColumns' -count=1`; `go test ./internal/infrastructure/postgres/bom -run 'TestProductionBomGroupingUsesBusinessGroupAssignments|TestProductionBomLegacyGroupWritesAreReadonlyCompatibility' -count=1`; `go test ./internal/infrastructure/postgres/stock -run TestWarehouseInventoryGroupingUsesWarehouseBusinessGroupAssignments -count=1`; `go test ./internal/interfaces/http/support -run TestDev442 -count=1`; `node --test src/lib/product-settings.test.js` initially failed before implementation on missing PR-442 source/docs/API markers or legacy grouping expectations.
  - GREEN targeted: `go test ./internal/infrastructure/postgres/catalog -run 'TestBusinessGroupAssignmentsSupportStringObjectRefsAndAudit|TestProductWritesUseBusinessGroupAssignmentsInsteadOfLegacyCategoryColumns' -count=1`; `go test ./internal/infrastructure/postgres/bom -run 'TestProductionBomGroupingUsesBusinessGroupAssignments|TestProductionBomLegacyGroupWritesAreReadonlyCompatibility' -count=1`; `go test ./internal/infrastructure/postgres/stock -run TestWarehouseInventoryGroupingUsesWarehouseBusinessGroupAssignments -count=1`; `go test ./internal/interfaces/http/support -run TestDev442 -count=1`; `go test ./internal/interfaces/http/catalog ./internal/interfaces/http/bom ./internal/interfaces/http/stock ./internal/interfaces/http/support -count=1`; `node --test src/lib/product-settings.test.js src/lib/bean-list-pdf.test.js src/lib/product-bean-list-split.test.js src/lib/costing-bean-list-version-ui.test.js` passed 178/178.
  - GREEN scenario dry-run: `python3 -m py_compile scripts/scenario_acceptance.py`; `python3 scripts/scenario_acceptance.py --dry-run` prints `POST_DEPLOY_ACCEPTANCE_SCENARIOS` with `PR442-SCENARIO`, product_catalog / production_bom / warehouse_inventory assignments, price-list group_source, generated BOM, price list, order, cleanup.
  - GREEN full local: `npm run build` in `frontend-vue-shell`; `go test ./...` in `orderapp-remote`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - GREEN final deploy: feature branch pushed; `origin/develop=627c1befccfaad0de9a7592ff2fa09d00d80423c` deployed to development. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260607205547`. Deploy script ran Vue shell build, miniapp typecheck/build, Docker build, and container-internal `go test ./...`.
  - GREEN smoke: `erp_orderapp` Up, `erp_postgres` healthy, unauthenticated `/app/` returned 303, authenticated `/app/vue-shell/?view=warehouseInventory` returned 200.
  - GREEN post-deploy scenario: `python3 orderapp-remote/scripts/scenario_acceptance.py --base-url https://erp.qacoohee.com/app --basic-auth <redacted> --allow-writes` passed with run `PR442-SCENARIO-20260607-BNQEZR`; created customer `177`, material `53`, product `547`, business group `77`, assignments `19439/19441/19442`, production BOM `3262`, Pricing Rule `8`, tier template `8`, customer reference `8`, price-list publication `64`, order `1531`.
  - GREEN cleanup evidence: scenario cleanup voided order `1531`, withdrew publication `64`, deleted product/BOM/warehouse assignments, deactivated generated group/BOM/product/customer/Pricing Rule/tier/customer reference, and deprecated material `53`; database and API checks confirmed material `53` has `onhand_g=0` and batch location sum `0`, `/api/stock/warehouse-inventory?q=PR442-SCENARIO-20260607-BNQEZR` returns `0` rows, and `/api/business-groups?usage_key=warehouse_inventory` returns no `PR442-SCENARIO` group.
  - GREEN data repair: earlier PR-440/PR-442 scenario material batch locations with generated codes were reset to zero in a scoped transaction and audit logs were inserted (`locations_cleaned=6`, `batches_cleaned=6`, `materials_cleaned=7`, `audit_logs_inserted=19`). The scenario script now creates generated materials with `onhand_g=0` to avoid future warehouse inventory residue.
  - GREEN browser acceptance: deployed Vue shell loaded 商品档案、分组管理、生产 BOM (`view=bom`, PR-442分组 marker)、仓库库存、商品价格表和录单 with no console errors or SQL/TypeError/加载失败 text. PR-445 follow-up later hides system default group-set names from ordinary business labels.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-06-07-business-group-object-unification.md`.
- Last update: 2026-06-07 Asia/Shanghai

### PR-441-PRICE-LIST-TIER-TEMPLATE-MODES
- Branch: codex/price-list-tier-template-modes
- Owner/session: Codex / 2026-06-07
- Status: merged to develop and deployed to development; post-deploy self-cleaning API scenario, smoke, and browser acceptance passed; pending Van product acceptance
- Scope: “阶梯价模板”改名为“阶梯模板”并移动到商品价格表；商品价格管理只维护价格计算模板。商品价格表默认、父类、子类、商品行支持三种计价模式：按阶梯模板计算、按价格计算模板计算、固定价；继承顺序固定为 `商品 > 子类 > 父类 > 价格表`。
- DEV:
  - DEV-441-TIER-TEMPLATE-DRAWER：商品价格表新增阶梯模板抽屉，支持新增、查看、编辑、软删除；每个档位引用一个价格计算模板。
  - DEV-441-THREE-PRICE-LIST-MODES：价格表、父类、子类、商品行可设置计价模式，并按 `商品 > 子类 > 父类 > 价格表` 继承。
  - DEV-441-PRICE-LIST-SNAPSHOT-MODES：发布快照固化计价模式、来源、模板档位、档位 Pricing Rule 版本、固定价、最终价、价格单位和库存换算；固定价模式不强制 Pricing Rule。
- Verifier:
  - RED frontend: `node --test src/lib/product-settings.test.js src/lib/bean-list-pdf.test.js` failed before implementation because阶梯模板档位未携带 `pricing_rule_id`，价格表未解析三种计价模式，商品价格管理仍维护阶梯价模板，商品价格表没有阶梯模板抽屉。
  - RED API/support: `go test ./internal/application/catalog ./internal/application/costing ./internal/interfaces/http/catalog ./internal/interfaces/http/support -run 'TestPricingRuleAndPriceTierTemplateServicesUseNewPriceListModel|TestPublishBeanListAcceptsPricingRuleAndFixedPriceModes|TestPublishBeanListRequiresPR440PriceListSnapshotMetadata|TestPriceTierTemplateAPIUsesReusableQuantityTiers|TestPriceTierTemplateAPISoftDeletesTemplate|TestDev441' -count=1` failed before implementation because后端缺少档位 Pricing Rule 字段、删除 API、模式化发布校验和 PR-441 文档/种子。
  - GREEN targeted frontend: `node --test src/lib/product-settings.test.js src/lib/bean-list-pdf.test.js` passed 147/147; broader `node --test src/lib/product-settings.test.js src/lib/bean-list-pdf.test.js src/lib/product-bean-list-split.test.js src/lib/costing-bean-list-version-ui.test.js` passed 177/177.
  - GREEN targeted backend/support: `go test ./internal/application/catalog ./internal/application/costing ./internal/interfaces/http/catalog ./internal/interfaces/http/support -run 'TestPricingRuleAndPriceTierTemplateServicesUseNewPriceListModel|TestPublishBeanListAcceptsPricingRuleAndFixedPriceModes|TestPublishBeanListRequiresPR440PriceListSnapshotMetadata|TestPriceTierTemplateAPIUsesReusableQuantityTiers|TestPriceTierTemplateAPISoftDeletesTemplate|TestDev441' -count=1`; broader `go test ./internal/application/catalog ./internal/application/costing ./internal/interfaces/http/catalog ./internal/interfaces/http/support -count=1`; `go test ./internal/interfaces/http/support -count=1`.
  - GREEN scenario dry-run: `python3 scripts/scenario_acceptance.py --dry-run` prints the bounded `POST_DEPLOY_ACCEPTANCE_SCENARIOS` with generated customer/material/product/group/Pricing Rule/阶梯模板/customer-reference/price-list/order data and cleanup.
  - GREEN full local: `npm run build` in `frontend-vue-shell`; `go test ./...` in `orderapp-remote`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - GREEN integration/deploy: feature branch pushed; `origin/develop=1e08dccc401c9a4d7c4f450e463eba2133c1134b` deployed to development. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260607164915`. Deploy script ran Vue build, miniapp typecheck/build, Docker image build, and container-internal `go test ./...`.
  - GREEN smoke/docs: `erp_orderapp` Up, `erp_postgres` healthy, `/app/` returned 303, authenticated `/app/vue-shell/?view=costing` returned 200, deployed docs expose `PR-441-PRICE-LIST-TIER-TEMPLATE-MODES`.
  - GREEN post-deploy scenario: `python3 scripts/scenario_acceptance.py --base-url https://erp.qacoohee.com/app --basic-auth <redacted> --allow-writes` passed with run `PR440-SCENARIO-20260607-OYCLY6`; created customer `174`, material `50`, product `544`, group `5`, Pricing Rule `5`, tier template `5`, customer reference `5`, price-list publication `61`, order `1528`.
  - GREEN cleanup evidence: database check confirmed order `1528` voided, publication `61` withdrawn, product `544` inactive, customer `174` inactive, material `50` deprecated, group/Pricing Rule/tier template/customer reference `5` inactive, and temporary `pr441-browser-*` login sessions count is `0`.
  - GREEN browser acceptance: deployed Vue shell shows 商品价格管理 only has `价格计算模板 / Pricing Rule`; 商品价格表 generation drawer exposes `按阶梯模板计算`、`按价格计算模板计算`、`固定价` and `商品 > 子类 > 父类 > 价格表`; `管理阶梯模板` drawer supports new/save/delete and tier Pricing Rule selection; 录单 shows price-list entry; 销售单 `order_id=1528` shows `报价来源` and `生产来源`. Screenshots: `/tmp/pr441-price-management.png`, `/tmp/pr441-price-list.png`, `/tmp/pr441-price-list-tier-drawer.png`, `/tmp/pr441-order-entry.png`, `/tmp/pr441-sales-order.png`.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-06-07-price-list-tier-template-modes.md`.
- Last update: 2026-06-07 Asia/Shanghai

### PR-440-PRODUCT-GROUP-PRICE-REMODEL
- Branch: codex/product-group-price-remodel-20260607
- Owner/session: Codex / 2026-06-07
- Status: merged to develop and deployed to development; post-deploy self-cleaning API scenario, smoke, browser/API acceptance passed; pending Van product acceptance
- Scope: 商品、分组、价格模型按 ERPNext 口径二次修正。商品档案是 Item；系统不再有独立客户商品主数据；客户差异进入商品档案的客户引用子表；分类管理改为泛化分组管理；商品价格管理改为价格计算模板 / Pricing Rule；商品价格表改为 Price List / Item Price 平铺价格行。
- Product Design:
  - Brief: Product Design preflight found no saved KFerp context. This PR uses the existing KFerp Vue backend style: dense tables, focused filters, right-side drawers, no marketing/hero surfaces.
  - Locked UI language: `分组管理` replaces `商品分类管理`; left menu must not show `客户商品`; product archive drawer shows `客户引用`; 商品价格管理 shows `价格计算模板 / Pricing Rule` and 新版 `阶梯价模板`; 商品价格表 generation resolves templates by `商品 > 子组 > 父组 > 默认`.
- DEV:
  - DEV-440-GENERIC-GROUP-MANAGEMENT：新增泛化分组 API/schema/UI 入口，分组包含分组项树、使用功能、排序、启停和备注；不在分组表写死商品、物料或 BOM 对象。
  - DEV-440-PRODUCT-CUSTOMER-REFERENCES：商品档案增加客户引用子表；旧客户商品写接口下线或只读兼容；客户引用只影响展示、搜索、打印和客户侧识别。
  - DEV-440-PRICING-RULES：商品价格管理改为 Pricing Rule 管理和试算；模板不绑定商品、不维护阶梯档位、不保存最终成交价。
  - DEV-440-PRICE-TIER-TEMPLATES：新版阶梯价模板只定义数量档位结构，属于商品价格表模块；不保存商品、最终价或成本公式。
  - DEV-440-PRICE-LIST-FLAT-ROWS：商品价格表作为 Price List 平铺价格行，支持默认、父组、子组、商品行设置阶梯价模板和 Pricing Rule；发布快照固化价格、单位、分组、模板来源、Pricing Rule 版本、成本来源和客户引用展示快照。
- Verifier:
  - RED frontend: `node --test src/lib/product-settings.test.js` failed before implementation because ProductSettings helpers did not export PR-440 customer-reference, Pricing Rule, tier-template, and price-list inheritance builders.
  - RED support: `go test ./internal/interfaces/http/support -run TestDev440 -count=1` failed before implementation because PR-440 seeds, schema/service contracts, menu markers, and docs markers were absent.
  - RED deeper frontend/API: `node --test src/lib/bean-list-pdf.test.js src/lib/order-entry.test.js` failed before implementation because the price-list generation snapshot helper and order/sales trace markers were missing; `go test ./internal/application/costing -run TestPublishBeanListRequiresPR440PriceListSnapshotMetadata -count=1` failed because publishing did not reject incomplete PR-440 flat price rows; `go test ./internal/interfaces/http/sales -run TestOrderAPIDetailAllowsCustomerWorkbenchBoundOrder -count=1` failed because order detail API did not return quote/production trace blocks; `go test ./internal/interfaces/http/support -run TestDev440ProductGroupPriceRemodelFrontendAndDocs -count=1` failed because the post-deploy scenario script was absent.
  - GREEN frontend targeted: `node --test src/lib/bean-list-pdf.test.js src/lib/order-entry.test.js src/lib/menu-ia.test.js src/lib/product-settings.test.js src/lib/product-bean-list-split.test.js src/lib/costing-bean-list-version-ui.test.js` passed 268/268.
  - GREEN deeper frontend/API: `node --test src/lib/bean-list-pdf.test.js src/lib/order-entry.test.js` passed; `go test ./internal/application/costing -run TestPublishBeanListRequiresPR440PriceListSnapshotMetadata -count=1` passed; `go test ./internal/interfaces/http/sales -run TestOrderAPIDetailAllowsCustomerWorkbenchBoundOrder -count=1` passed; `go test ./internal/interfaces/http/support -run TestDev440ProductGroupPriceRemodelFrontendAndDocs -count=1` passed.
  - GREEN scenario script: `python3 scripts/scenario_acceptance.py --dry-run` passed and prints the bounded `POST_DEPLOY_ACCEPTANCE_SCENARIOS` plan for self-created material/product/customer/group/Pricing Rule/tier/customer-reference/price-list/order data and automatic cleanup; `python3 -m py_compile scripts/scenario_acceptance.py` passed.
  - GREEN build: `npm run build` in `frontend-vue-shell` passed with existing chunk-size and plugin timing warnings.
  - GREEN backend targeted/full: `go test ./internal/interfaces/http/support -count=1`; `go test ./...` in `orderapp-remote`.
  - GREEN repository verifier: `git diff --check`; `scripts/verify_kferp.sh changed`.
  - Local browser note: Vite dev server opened on `http://127.0.0.1:5177/vue-shell/`, but without a local API/auth backend the shell remained in `请求失败`; do not count local browser as PR-440 acceptance. Browser/API acceptance must run after deployment against the development stack.
  - RED post-deploy scenario: first live `scripts/scenario_acceptance.py --allow-writes` run created data and cleaned it up, but failed publishing because the old customer price-list public SKU guard rejected PR-440 public product archive rows. Added `TestBeanListProductScopeAllowsPR440CustomerPriceRowsForPublicProducts`, then deployed `f08a806596887e210930534fb00aaeb4085e4dcc`.
  - RED post-deploy scenario 2: publishing succeeded, but live order creation still failed with `缺少商品价格表价格` because order pricing read legacy `commercial_wholesale_tiers` and did not parse PR-440 `price_rows`. Added `TestPublishedPricingMatchesPR440FlatPriceRows` and `TestOrderAPICreatesCommercialOrderFromPR440FlatPriceRows`; GREEN targeted `go test ./internal/infrastructure/postgres/orderbeans ./internal/infrastructure/postgres/sales ./internal/interfaces/http/sales ./internal/infrastructure/postgres/customerfulfillment ./internal/infrastructure/postgres/customerportal -count=1`.
  - GREEN final local: `go test ./...`; `npm run build` in `frontend-vue-shell`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - GREEN final deploy: feature branch pushed; `origin/develop=64837101570b60e9d10730cf6e9b03554eb58649` deployed to development. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260607151119`. Deploy script ran Vue build, miniapp typecheck/build, Docker build, and container-internal `go test ./...`.
  - GREEN smoke/API: `erp_orderapp` Up, `erp_postgres` healthy, `/app/` returned 303, authenticated `/app/vue-shell/?view=costing` returned 200, deployed docs expose PR-440 and deployed script exposes `POST_DEPLOY_ACCEPTANCE_SCENARIOS`.
  - GREEN post-deploy scenario: `python3 scripts/scenario_acceptance.py --base-url https://erp.qacoohee.com/app --basic-auth <redacted> --allow-writes` passed with run `PR440-SCENARIO-20260607-5HR4C6`; created customer `172`, material `48`, product `542`, group `3`, Pricing Rule `3`, tier template `3`, customer reference `3`, price-list publication `59`, order `1526`; all cleanup actions returned 200.
  - GREEN cleanup evidence: database check confirmed order `1526` voided, publication `59` withdrawn, product `542` inactive, customer `172` inactive, material `48` deprecated, group/Pricing Rule/tier template/customer reference `3` inactive.
  - GREEN browser acceptance: Browser opened deployed Vue shell with no console errors or `请求失败` on 商品档案, 分组管理, 商品价格管理, 商品价格表, 录单, and 销售单 `order_id=1526`; 商品价格管理 shows Pricing Rule/阶梯价模板; 商品价格表 shows Price List/平铺价格行; 销售单 shows 报价来源 and 生产来源 with version `PR440-SCENARIO-20260607-5HR4C6-PRICE`, final price `88/kg`, tier `1kg+`, Pricing Rule version `PR440-SCENARIO-20260607-5HR4C6-v1`.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-06-07-product-group-price-remodel.md`.
- Last update: 2026-06-07 Asia/Shanghai

### PR-439-PRODUCT-PRICE-MASTER-REMODEL
- Branch: codex/product-price-master-remodel-20260606
- Owner/session: Codex / 2026-06-06
- Status: merged to develop and deployed to development; PR-439 follow-up browser acceptance passed on 商品档案、商品分类管理、商品价格表、客户价格表、ERP 订单、渠道履约订单和客户侧结算金额；latest follow-up hides old template menu entries and stops startup backfill from category templates
- Scope: 商品档案和客户商品从旧模板价格模型切到主数据/展示关系；价格、报价单位、录单单位进入商品价格管理和已发布商品价格表快照；旧模板表保留历史兼容，不再作为普通商品/客户商品新写入来源。
- Product Design:
  - Brief: 采用现有 KFerp 后台密集表格 + 右侧抽屉；商品档案、客户商品、商品分类管理、商品价格管理、商品价格表、录单取价入口关系按 Van 提供计划锁定。
  - Implementation source: 当前 Product Design 没有保存的 KFerp 上下文，本轮以现有 Vue 后台视觉和 Van 的字段文案作为确认稿。
- DEV:
  - DEV-439-PRODUCT-ARCHIVE-MASTER-DATA：商品档案普通 UI 删除商品配置模板、利润率覆盖等旧价格字段，展示库存单位、整数库存、BOM 使用摘要和价格摘要。
  - DEV-439-CUSTOMER-PRODUCT-SNAPSHOT-SUMMARY：客户商品保存只维护客户、绑定商品、展示名、排序、启停、备注和是否进入价格表；价格摘要来自商品价格表快照。
  - DEV-439-LEGACY-TEMPLATE-WRITE-CUTOFF：普通商品和客户商品保存不再写入旧模板字段，旧字段只保留历史兼容读取和迁移报告。
  - DEV-439-COPY-NO-PRICE-BOM：复制为商品档案只复制基础资料和行业字段，不复制 BOM、价格、价格表快照或客户商品关系。
  - DEV-439-PRICE-MASTER-DATA：商品价格管理维护最终价格记录、价格单位、币种、价格分组、库存单位和库存换算。
  - DEV-439-TIER-SCHEME-FINAL-PRICE-REFERENCE：阶梯价格方案每档引用最终价格记录，保存档位时固化最终价且不二次计算。
  - DEV-439-PRICE-LIST-SNAPSHOT-ENFORCEMENT：商品价格表发布价格档必须固化最终价、价格单位、来源价格记录、库存单位和库存换算。
  - DEV-439-COSTING-DIRECT-CATEGORY-FINAL-PRICE-TIERS：商品价格表候选按商品档案/客户商品直接分类生成商品类型；已发布最终价记录和阶梯方案投影成可发布价格档，不再把已有最终价的商品提示到旧商品配置模板。
  - DEV-439-PRICE-LIST-PUBLICATION-LEGACY-CATEGORY-FALLBACK：按直接分类查看商品价格表时，优先读取同分类发布版本；历史 `product_type_category_id=0` 且 `list_type=commercial` 的已发布版本仍作为兼容版本展示和读取。
  - DEV-439-LEGACY-TEMPLATE-MENU-RETIREMENT：普通主菜单和客户工作区隐藏旧 `商品配置和分类模板`、`阶梯价模板`、`单位模板` 入口；历史 view key 只保留直达兼容。
  - DEV-439-STARTUP-BACKFILL-CUTOFF：启动 schema 不再从商品分类历史 `product_config_template_id` 回填商品档案旧模板字段。
  - DEV-439-ORDER-SNAPSHOT-PRICING：ERP 录单只按已发布商品价格表快照取价取单位，不再从商品档案、客户商品或旧阶梯模板兜底。
  - DEV-439-CHANNEL-CUSTOMER-SNAPSHOT-PRICING：渠道客户履约下单、订单行价格来源和结算金额只按已发布商品价格表快照生成。
  - DEV-439-MINIAPP-SNAPSHOT-PRICING：小程序服务页不展示默认价，履约订单后端只按已发布商品价格表快照生成 ERP 订单行和结算数据。
- Verifier:
  - RED frontend: `node --test src/lib/product-settings.test.js` failed on customer alias still submitting `product_config_template_id`, normal UI missing price-summary markers, and old margin/template assertions.
  - RED API/repository: targeted catalog API failed on customer/product save still passing旧模板字段；repository guard failed because `CopyProduct` still copied `product_config_template_id`, `product_price_tiers`, `product_production_configs`, and BOM bindings.
  - GREEN targeted frontend: `node --test src/lib/product-settings.test.js` passed 117/117.
  - GREEN targeted API/repository: `go test ./internal/interfaces/http/catalog -run 'TestCustomerProductAliasAPIsListSaveAndDisableCustomerNames|TestProductSettingsAPIUpdatesProductIndustryFieldsWithoutLegacyTemplateWrites|TestProductSettingsAPICreatesPublicProduct'`; `go test ./internal/infrastructure/postgres/catalog -run TestCopyProductArchiveCopiesOnlyMasterDataNotPriceOrBomTemplates`.
  - GREEN broader: `npm run build` in `frontend-vue-shell`; `go test ./...` in `orderapp-remote`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - GREEN browser smoke: local Vue shell with mocked API on `http://127.0.0.1:5173/vue-shell/?view=productSettings` rendered 商品档案; visible markers included `商品档案只维护商品资料`, `价格摘要`, `库存单位`, `整数库存`, `暂无价格表价格`; no visible `利润率覆盖` or customer 商品配置模板 marker; no console errors.
  - RED second slice: price master data tests failed on missing price record/tier scheme application types, API routes, schema/repository markers, Vue helpers, and DEV seed entries.
  - GREEN second slice targeted: product price record/final tier scheme application tests, catalog API tests, postgres schema guard, support wiring, and `node --test src/lib/product-settings.test.js` all passed.
  - GREEN second slice broader: `npm run build` in `frontend-vue-shell` passed with existing chunk-size warning; `go test ./...` in `orderapp-remote` passed; `scripts/verify_kferp.sh changed` passed; `git diff --check` passed.
  - GREEN second slice browser smoke: local Vue shell with mocked API on `http://127.0.0.1:5173/vue-shell/?view=productPriceManagement` rendered the independent 商品价格管理 menu/page; visible markers included `商品价格记录`, `常规批发 · CNY 88/kg`, `阶梯价格方案`, and `引用价格记录`; the pane did not expose `利润率` or `成本加成`; screenshot `/tmp/pr439-product-price-management-smoke.png`.
  - RED third slice: costing/orderbeans/sales/customerfulfillment/customerportal/miniapp tests failed before implementation because price table tiers did not carry final snapshot metadata, ERP/channel/miniapp could still fall back to legacy product prices or product tiers, and miniapp service copy still showed default price wording.
  - GREEN third slice targeted: `go test ./internal/application/costing -run TestPublishBeanListRequiresFinalPriceSnapshotOnPriceTiers -count=1`; `go test ./internal/infrastructure/postgres/orderbeans -run TestPublishedPricingCarriesFinalPriceSnapshotMetadata -count=1`; `go test ./internal/infrastructure/postgres/sales -run 'TestOrderFormProductsUsePublishedPriceSnapshotsOnly|TestOrderSaveRequiresPublishedPriceSnapshotInsteadOfLegacyTierFallback' -count=1`; `go test ./internal/infrastructure/postgres/customerfulfillment -run 'TestCustomerDirectShipPricingUsesPublishedSnapshotsOnly|TestCustomerFulfillmentPublishedPriceUnitTotals|TestSubmitCustomerDirectShipOrderUsesPublishedPriceSnapshot|TestSubmitCustomerDirectShipOrderRejectsLegacyPriceFallbackWithoutSnapshot' -count=1`; `go test ./internal/infrastructure/postgres/customerportal -run 'TestCustomerPortalFulfillmentPricingUsesPublishedSnapshotsOnly|TestCreateFulfillmentOrder|TestPortalMallLinePricingUsesBagQuoteForDripBoxOrders' -count=1`; `npm test -- src/utils/mall.test.ts src/utils/servicePage.test.ts`.
  - GREEN full local: `npm run build` in `frontend-vue-shell` passed with existing chunk-size warning; `npm test -- src/utils/mall.test.ts src/utils/servicePage.test.ts`, `npm run typecheck`, and `npm run build:mp-weixin` in `miniapp` passed; `go test ./...` in `orderapp-remote` passed; `scripts/verify_kferp.sh changed` passed; `git diff --check` passed.
  - RED final deploy acceptance: live miniapp direct-ship order `1524 / SO-20260606-0022` exposed `order_items.unit='件'` while the published snapshot was `88.5/kg`; `go test ./internal/infrastructure/postgres/customerportal -run TestCustomerPortalFulfillmentOrderLineUnitComesFromPublishedPriceUnit -count=1` failed before the fix.
  - GREEN final local: `go test ./internal/infrastructure/postgres/customerportal ./internal/interfaces/http/customerportal ./internal/application/customerportal -count=1`; `go test ./internal/infrastructure/postgres/customerfulfillment ./internal/interfaces/http/customerfulfillment ./internal/application/customerfulfillment -count=1`; `go test ./internal/infrastructure/postgres/sales ./internal/interfaces/http/sales ./internal/application/sales -count=1`; `go test ./...`; `node --test src/lib/product-settings.test.js` (118/118); `npm run build` in `frontend-vue-shell`; `npm test -- src/utils/mall.test.ts src/utils/servicePage.test.ts`; `npm run typecheck`; `npm run build:mp-weixin`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - GREEN deploy: feature branch `codex/product-price-master-remodel-20260606` pushed; code deployment base `3cfe484e851ae91552ce73cfe5dc3f6667de90ef` deployed to development. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260607033448`. Deploy script ran Vue build, miniapp typecheck/build, Docker image build, and container-internal `go test ./...`.
  - GREEN smoke/live: containers running; `/app/` returned 303; deployed docs expose PR-439. Product settings API shows products `538/539` with old template fields cleared and price summaries from official publication `57`; customer aliases `82/83` show old template fields cleared and price summaries from Karen `56` / channel `55`; product price records `1/2` are final prices with `kg` and `lb` inventory conversions. ERP order `1523 / SO-20260607-0001` and miniapp direct-ship order `1525 / SO-20260606-0023` both use published snapshots; miniapp order `1525` writes `unit=kg`, `unit_price=88.50`, `line_total=177.00`, `bean_list_publication_id=55`, `source_price_record_id=1`, `inventory_conversion_json={"kg":{"kg":1}}`; miniapp orders and settlement pages both return `177.00`.
  - RED browser follow-up: deployed 商品价格表 page still grouped PR-439 products under `未分类商品`, 已发布价格表 showed `暂无`, preview cards warned `未设置计价方式。请到 商品与配方 → 商品配置和分类模板...` even though商品档案价格摘要 and 商品价格管理 already had final price records/snapshots.
  - RED follow-up tests: `node --test src/lib/product-price-list-types.test.js` failed before direct `product_category_id` fallback; `go test ./internal/domain/costing -run TestProductPriceSnapshotsPublishCommercialTiersWithoutLegacyTemplate -count=1` failed before final price snapshots could produce publishable tiers; `go test ./internal/infrastructure/postgres/costing -run TestLoadProductInputsReadsFinalPriceTierSchemes -count=1` failed before costing projected tier price schemes.
  - GREEN follow-up local: `node --test src/lib/product-price-list-types.test.js`; `node --test src/lib/product-bean-list-split.test.js src/lib/bean-list-pdf.test.js src/lib/product-price-list-types.test.js`; `go test ./internal/domain/costing ./internal/application/costing ./internal/infrastructure/postgres/costing -count=1`.
  - RED browser follow-up 2: deployed 商品价格表已按直接分类展示 `咖啡烘焙豆` 和最终价档，但已发布版本查询仍只按分类 id 查找，历史 PR-439 发布行 `product_type_category_id=0` 导致 `当前发布 暂无`、版本数为 0。
  - GREEN follow-up 2 local: `go test ./internal/infrastructure/postgres/costing ./internal/application/costing ./internal/interfaces/http/costing -count=1`; `go test ./...`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - RED browser follow-up 3: 后端已返回历史 `product_type_category_id=0` 发布行后，前端 `matchesPublicationProductType` 仍按当前分类二次过滤，导致公共 `PR439-20260606182321-OFFICIAL` 版本没有进入已发布版本区。
  - GREEN follow-up 3 frontend: `node --test src/lib/product-price-list-types.test.js`; `node --test src/lib/product-bean-list-split.test.js src/lib/bean-list-pdf.test.js src/lib/product-price-list-types.test.js`; `npm run build` in `frontend-vue-shell`; `go test ./...`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - RED browser follow-up 4: 公共 `PR439-20260606182321-OFFICIAL` 兼容版本已进入 `咖啡烘焙豆` 筛选，但版本表“类型”列仍显示历史 `未分类商品`，容易误导为商品仍被归到未分类。
  - GREEN follow-up 4 frontend: `node --test src/lib/costing-bean-list-version-ui.test.js`; `node --test src/lib/product-bean-list-split.test.js src/lib/bean-list-pdf.test.js src/lib/product-price-list-types.test.js src/lib/costing-bean-list-version-ui.test.js`; `npm run build` in `frontend-vue-shell`; `go test ./...`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - GREEN final deploy: feature branch pushed; `origin/develop=22577913175a4f76ce387cc6b7d1a8900cd5ccdf` deployed to development. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260607043416`. Deploy script ran Vue build, miniapp typecheck/build, Docker image build, and container-internal `go test ./...`.
  - GREEN final smoke/browser: `erp_orderapp` Up, `erp_postgres` healthy, `/app/` returned 303. Browser 商品价格表 loaded `index-B7GjMOL8.js`; 公共豆单 shows `咖啡烘焙豆（2款）`, current `PR439-20260606182321-OFFICIAL`, no old missing-pricing warning, version type column `咖啡烘焙豆`; customer scopes show `PR439-20260606182321-KAREN` and `PR439-20260606182321-CHANNEL`.
  - GREEN final live data: products `538/539` are directly categorized as `精品意式拼配` / `工厂量单` with `product_config_template_id=0`, `classification_template_id=0`, `gradient_template_id_override=0`; customer aliases `82/83` old template fields are 0. ERP order `1523` and channel/miniapp direct-ship order `1525` both use `kg`, `88.5`, total `177`, source price record `1`, and customer publication snapshots `56` / `55`. Customer fulfillment and customer processing portal pages show order `SO-20260606-0023` and `177.00`.
  - RED final follow-up 5: live product `539` legacy `product_config_template_id` was cleared but restarted/deployed back to `4`; root cause was startup schema backfilling `products.product_config_template_id` from `product_categories.product_config_template_id`.
  - GREEN final follow-up 5: `go test ./internal/infrastructure/postgres/catalog -run 'TestProductConfigTemplateDoesNotBackfillFromCategoryOnStartup|TestUpdateProductBasicsClearsLegacyTemplateColumns|TestProductConfigOverridesRemainReadableButProductUpdateDoesNotWrite' -count=1`; `go test ./internal/infrastructure/postgres/catalog ./internal/interfaces/http/catalog -count=1`; `go test ./...`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - Data repair: after the startup backfill fix, live product `539` legacy `product_config_template_id` was cleared from `4` to `0`; operation log `4740` records `product_config_template_id 4 -> 0` with PR-439 cleanup metadata. Restart proof: after `docker compose restart orderapp`, products `538/539` stayed at `product_config_template_id=0`, while category `7` still retained historical `product_config_template_id=4` without rehydrating the product.
  - RED final follow-up 6: browser 商品档案 page still showed old menu entries `商品配置和分类模板`、`阶梯价模板`、`单位模板` in 商品与配方.
  - GREEN final follow-up 6: `node --test src/lib/menu-ia.test.js src/lib/workspace-mode.test.js src/lib/product-bean-list-split.test.js src/lib/product-settings.test.js` passed 155/155 after RED; broader `node --test src/lib/menu-ia.test.js src/lib/workspace-mode.test.js src/lib/product-bean-list-split.test.js src/lib/product-settings.test.js src/lib/product-price-list-types.test.js src/lib/costing-bean-list-version-ui.test.js` passed 174/174; `npm run build` passed with existing chunk-size warning; `go test ./...` and `scripts/verify_kferp.sh changed` passed.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/OP_MANUAL_ORDER_SALES.md`; `orderapp-remote/docs/OP_MANUAL_CUSTOMER_PORTAL.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-06-product-price-master-remodel.md`.
- Last update: 2026-06-07 Asia/Shanghai

### PR-438-PRODUCT-TEMPLATE-DELETE-PRICE-LIST-UI
- Branch: codex/product-settings-delete-price-list-ui-20260606
- Owner/session: Codex / 2026-06-06
- Status: merged to develop and deployed to development; smoke and browser acceptance passed
- Scope: 已发布价格表支持分页、搜索和收缩；全局单位字典、单位模板、分类模板和商品配置模板删除后不再按失效项展示；生产 BOM 产出商品选择过滤失效商品；阶梯价模板展示单位来自全局单位字典；商品配置模板停用不得报 `unit template inactive`。
- DEV:
  - DEV-438-PRICE-LIST-PUBLICATION-UI：已发布价格表列表增加搜索、分页和收缩状态。
  - DEV-438-DELETED-TEMPLATE-HIDDEN：全局单位字典、单位模板、分类模板和商品配置模板删除走删除动作并从可见列表/候选中隐藏，和停用语义分开。
  - DEV-438-BOM-ACTIVE-OUTPUT-PRODUCTS：生产 BOM 新建/编辑产出商品候选继续过滤失效商品，后端和前端双层保护。
  - DEV-438-GRADIENT-UNIT-DICTIONARY：阶梯价模板展示单位不再依赖单位模板，单位候选来自全局单位字典。
  - DEV-438-CONFIG-TEMPLATE-DELETE-DEACTIVATE：商品配置模板支持删除；停用商品配置模板不再因引用的单位模板已删除/停用而失败。
- Verifier:
  - RED frontend: `node --test src/lib/product-price-list-types.test.js src/lib/product-settings.test.js src/lib/bom.test.js` failed before implementation on missing `publicationVersionListState` and `visibleNonDeletedRows`.
  - RED API/repository/support: catalog API failed before `DeleteProductConfigTemplateCommand`; repository/support guards failed before delete-state schema/query/docs markers.
  - GREEN frontend: `node --test src/lib/product-price-list-types.test.js src/lib/product-settings.test.js src/lib/bom.test.js` passed 132/132.
  - GREEN targeted: `go test ./internal/interfaces/http/catalog -run 'TestProductSettingsAPIDeletesProductConfigTemplate|TestProductSettingsAPIDeletesGlobalUnitsAndUnitTemplates' -count=1`; `go test ./internal/infrastructure/postgres/catalog -run 'TestTemplateDeletesUseDeletedStateAndHideFromLists|TestProductUnitDeletesSoftDisableAndAudit' -count=1`; `go test ./internal/interfaces/http/support -run TestDev438ProductTemplateDeletePriceListUI -count=1`.
  - GREEN broader: `npm run build` in `frontend-vue-shell`; `go test ./...` in `orderapp-remote`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - GREEN merge/deploy: feature branch pushed; `develop` fast-forwarded to `580c670d6b6dffcb5769bc63e6ad99d03a24c6d3` and pushed; `./deploy_orderapp.sh development` deployed the same commit. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260606220848`.
  - GREEN smoke/browser: Docker build ran `go test ./...`; `erp_orderapp` restarted and is running; unauthenticated `/app/` returned 303; authenticated `/app/vue-shell/?view=costing` returned 200; requirement API exposes PR-438; browser 商品价格表 page supports 已发布价格表 search, pagination and collapse; browser 商品配置模板 page shows `停用配置` and `删除配置`; browser 阶梯价模板 visible form has `展示单位` from global units and no visible unit-template selector; `/api/bom/products` returned 20 candidate rows with `inactive_rows=0`.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_SETTINGS_AUDIT.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-06-product-template-delete-price-list-ui.md`.
- Last update: 2026-06-06 Asia/Shanghai

### PR-437-PRICE-LIST-EMPTY-PRODUCTS
- Branch: codex/price-table-empty-products-20260606
- Owner/session: Codex / 2026-06-06
- Status: merged to develop and deployed to development; smoke and browser acceptance passed
- Scope: 商品价格表当前归属或分类没有可用商品时不得报 `products required`；价格表候选接口返回空 items 和参数，发布/生成仍由空内容禁用逻辑保护。
- DEV:
  - DEV-437-BEAN-LIST-EMPTY-CATALOG：`BeanList` 在商品目录为空时返回空 `items`，不复用通用成本试算的空 products 错误。
- Verifier:
  - RED service: `go test ./internal/application/costing -run TestBeanListAllowsEmptyProductCatalog -count=1` failed with `BeanList() error = products required, want empty response`.
  - GREEN service: `go test ./internal/application/costing -run 'TestBeanListAllowsEmptyProductCatalog|TestCalculateRejectsEmptyProducts|TestBeanListPreservesCustomerAliasAndProductSnapshots' -count=1`.
  - GREEN API: `go test ./internal/interfaces/http/costing -run TestBeanListAPIReturnsEmptyItemsWhenCatalogHasNoProducts -count=1`.
  - GREEN support: `go test ./internal/interfaces/http/support -run TestDev437PriceListEmptyProducts -count=1`.
  - GREEN broader: `go test ./internal/application/costing ./internal/interfaces/http/costing ./internal/interfaces/http/support -count=1`; `go test ./...` in `orderapp-remote`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - GREEN merge/deploy: after merging latest `origin/develop`, `node --test src/lib/bom.test.js src/lib/product-settings.test.js`, `npm run build`, `go test ./...`, `scripts/verify_kferp.sh changed`, and deployment Docker `go test ./...` passed.
  - GREEN smoke/browser: `erp_orderapp` running; authenticated Vue shell 200; requirement API exposes `PR-437-PRICE-LIST-EMPTY-PRODUCTS`; `/api/costing/bean-list` returns 200 without `products required`; browser 商品价格表 page has no error alert and empty-content publish action remains disabled.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-06-price-list-empty-products.md`.
- Last update: 2026-06-06 Asia/Shanghai

### PR-436-BOM-UNIT-DELETION-POLISH
- Branch: codex/bom-units-delete-20260606
- Owner/session: Codex / 2026-06-06
- Status: merged to develop and deployed to development; smoke passed; pending Van product acceptance
- Scope: 生产 BOM 支持大分组和组内小分类删除入口；`移动到分组`、`移动到小分类` 按钮放到目标选择左边；BOM 产出商品选择器过滤失效商品；单位模板和全局单位字典支持删除。
- DEV:
  - DEV-436-BOM-GROUP-DELETE-AND-MOVE-LAYOUT：生产 BOM 大组/组内小分类删除入口中文化，并调整移动按钮与目标选择器顺序。
  - DEV-436-BOM-ACTIVE-OUTPUT-PRODUCTS：BOM 产出商品和商品组件候选过滤失效商品，不影响历史 BOM 展示。
  - DEV-436-UNIT-TEMPLATE-DELETE：单位模板增加删除 API 和 Vue 删除按钮，删除走软失效并写操作日志。
  - DEV-436-GLOBAL-UNIT-DICTIONARY-DELETE：全局单位字典增加删除 API，并在全局设置与 SKU 设置抽屉提供删除入口，删除走软失效并写操作日志。
- Verifier:
  - RED frontend: `node --test src/lib/bom.test.js src/lib/product-settings.test.js` failed before implementation on inactive BOM output products and missing unit delete UI.
  - RED API: `go test ./internal/interfaces/http/catalog -run 'TestProductSettingsAPIDeletesGlobalUnitsAndUnitTemplates|TestProductSettingsAPISupportsGlobalUnitDefinitionsAndTemplates' -count=1` failed before delete commands existed.
  - RED repository: `go test ./internal/infrastructure/postgres/catalog -run TestProductUnitDeletesSoftDisableAndAudit -count=1` failed before delete persistence existed.
  - RED support: `go test ./internal/interfaces/http/support -run TestDev436BomUnitDeletionPolish -count=1` failed before PR-436 seeds/docs/source markers.
  - GREEN frontend: `node --test src/lib/bom.test.js src/lib/product-settings.test.js` passed 124/124.
  - GREEN targeted: `go test ./internal/interfaces/http/catalog -run 'TestProductSettingsAPIDeletesGlobalUnitsAndUnitTemplates|TestProductSettingsAPISupportsGlobalUnitDefinitionsAndTemplates' -count=1`; `go test ./internal/infrastructure/postgres/catalog -run TestProductUnitDeletesSoftDisableAndAudit -count=1`; `go test ./internal/interfaces/http/support -run TestDev436BomUnitDeletionPolish -count=1`.
  - GREEN broader: `go test ./internal/application/catalog ./internal/interfaces/http/catalog ./internal/infrastructure/postgres/catalog ./internal/interfaces/http/support -count=1`; `go test ./...`; `npm run build`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - Browser harness acceptance: real Vue SFCs mounted with read-only mock APIs confirmed 生产 BOM `移动到小分类` is left of `目标小分类`, small-category and big-group delete entries are visible, inactive output product is absent from new BOM candidate UI, 单位模板 delete is visible, and 全局单位字典 delete is visible in both SKU 设置 drawer and 全局设置.
  - GREEN deploy: feature branch pushed at `a79262b06ba9481180bd3684d94c988ef01d899d`; `develop` fast-forwarded and pushed; `./deploy_orderapp.sh` deployed `origin/develop=a79262b06ba9481180bd3684d94c988ef01d899d` to development. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260606202820`.
  - GREEN smoke: Docker build ran `go test ./...`; `erp_orderapp` restarted and is running; unauthenticated `/app/` returned 303; authenticated `/app/vue-shell/` returned 200; requirement API exposed `PR-436-BOM-UNIT-DELETION-POLISH`; deployed source contains `delete_product_unit_template` and PR-436 docs/source markers.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_SETTINGS_AUDIT.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-06-bom-unit-deletion-polish.md`.
- Last update: 2026-06-06 Asia/Shanghai

### PR-435-PRICE-LIST-CATEGORY-ALIGNMENT
- Branch: codex/price-table-category-align-20260606
- Owner/session: Codex / 2026-06-06
- Status: merged to develop and deployed to development; browser acceptance passed
- Scope: 商品价格表商品类型和商品档案当前分类 Tab 对齐；只读取当前 `classification_template_id/name` 作为价格表分类，旧 `product_type_category_id/product_type_name` 不再生成价格表分类，未归类商品统一合并为 `未分类商品`，避免多个“其他”。
- DEV:
  - DEV-435-PRICE-LIST-CURRENT-CLASSIFICATION：价格表分类 helper 只读取当前商品档案分类字段，不再把旧产品类型字段当作当前分类。
  - DEV-435-PRICE-LIST-UNCLASSIFIED-MERGE：缺少当前分类的商品统一进入 `未分类商品`，预览卡片按单个商品渲染生豆/零售/普通价格行。
- Verifier:
  - RED frontend: `node --test src/lib/product-price-list-types.test.js` failed before helper existed.
  - RED support: `go test ./internal/interfaces/http/support -run TestDev435PriceListCategoryAlignment -count=1` failed before PR-435 seeds/docs.
  - GREEN frontend: `node --test src/lib/product-price-list-types.test.js src/lib/costing-bean-list-version-ui.test.js src/lib/product-bean-list-split.test.js src/lib/product-settings.test.js` passed 143/143.
  - GREEN support: `go test ./internal/interfaces/http/support -run TestDev435PriceListCategoryAlignment -count=1`.
  - GREEN broader: `npm run build` in `orderapp-remote/frontend-vue-shell`; `go test ./...` in `orderapp-remote`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - GREEN deploy: deployed `origin/develop=f5ce3d7f0c6f44d5bff9523d30a32498da02aa04`; Docker build ran `go test ./...`; containers running; `/app/` 303; authenticated `/app/vue-shell/` 200; PR-435 req marker, source marker and copy marker present on server.
  - GREEN browser: 工厂总览 / 商品价格表 page showed published version type rows as `未分类商品`, `otherInVersionTypes=0`, and visible copy `未归类统一进入未分类商品`.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-06-price-list-category-alignment.md`.
- Last update: 2026-06-06 Asia/Shanghai

### PR-433-MINIAPP-CUSTOMER-PRODUCTS-PRICE-LISTS
- Branch: codex/miniapp-customer-products-price-lists-20260606
- Owner/session: Codex / 2026-06-06
- Status: merged to develop and deployed to development; pending Van product acceptance
- Scope: 小程序首页不放“我的商品”，个人中心进入“我的商品”；“我的商品”管理客户自己的商品、商品分类、工厂给客户的商品价格表和客户自己发布的商品价格表。商品价格表按 `list_type/list_type_label` 分组，客户发布版本在“我的价格表”折叠展示；编辑器移到“我的价格表设置”，去掉覆盖档位和单品价，保留统一加价/倍率加价、品牌、说明、样式、背景、标签和 PDF/长图预览。
- DEV:
  - DEV-433-MINIAPP-CUSTOMER-PRODUCTS-API：新增 `/api/mini/customer-products` 和客户商品分类 CRUD/移动/归类接口，写操作校验 mini token、当前客户绑定、`bean_list` 能力并写操作日志。
  - DEV-433-CUSTOMER-CATEGORY-TEMPLATE-MINI：小程序编辑分类时自动派生客户专属商品分类模板，不污染公共模板；ERP 后台仍可看到并复制客户模板。
  - DEV-433-PRICE-TABLE-GROUPED-UI：小程序“我的商品”按 `list_type/list_type_label` 展示商品价格表分组，工厂价格表和客户发布价格表分开追溯。
  - DEV-433-RESALE-EDITOR-SIMPLIFY-PRICE-STYLE：编辑器移到“我的价格表设置”，去掉覆盖档位/单品价，后端忽略旧 payload 的单品 label/price 覆盖；颜色改预设色板，每行卡片数改 1/2/3 按钮。
  - DEV-433-MINIAPP-OUTPUT-PREVIEW：发布版本操作改为“预览 PDF”和“预览长图”，PDF 使用 `uni.openDocument({ showMenu: true })`，长图使用 `uni.previewImage`。
  - DEV-433-MINIAPP-BUILD-DEPLOY：部署脚本在部署前执行小程序 `npm ci`、`npm run typecheck`、`npm run build:mp-weixin`，并同步 `miniapp/dist/build/mp-weixin` 到远端。
- Verifier:
  - RED captured: Go/API、miniapp、部署脚本和手册守卫先失败于缺失客户商品接口、分类编辑、miniapp 构建门禁和新页面文案。
  - GREEN local: `go test ./...` in `orderapp-remote`; `npm test` in `miniapp`; `npm run typecheck` in `miniapp`; `npm run build:mp-weixin` in `miniapp`; `npm run build` in `orderapp-remote/frontend-vue-shell`; `git diff --check`.
  - GREEN deploy: `./deploy_orderapp.sh` completed; script ran Vue shell build, miniapp `npm ci`/`typecheck`/`build:mp-weixin`, Docker `go test ./...`, and restarted `erp_orderapp`.
  - GREEN smoke: containers running; `/opt/stacks/erp/orderapp/miniapp/dist/build/mp-weixin` exists; deployed docs contain PR-433; authenticated `/app/vue-shell/` and `/app/api/req/product?limit=500` return 200; `/app/api/mini/customer-products` without mini token returns 401.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_CUSTOMER_PORTAL.md`; `orderapp-remote/docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/customer-portal-miniapp-test.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-06-miniapp-customer-products-price-lists.md`.
- Last update: 2026-06-06 Asia/Shanghai

### PR-432-NOTIFICATION-CENTER-SCROLL-CLEAR
- Branch: codex/notification-center-scroll-clear-20260606
- Owner/session: Codex / 2026-06-06
- Status: local fix verified; pending merge, development deploy, and browser acceptance
- Scope: ERP 顶部通知不能只让用户看到前 3 条；通知区域需要可用上下箭头浏览当前未读通知队列，并提供一键清空，清空后轮询或刷新页面不再把已清空通知重新弹出。
- DEV:
  - DEV-432-NOTIFICATION-WINDOW-CONTROLS：Vue 壳层保留 3 条紧凑展示窗口，但增加全部通知队列、上下箭头窗口移动、计数提示和一键清空按钮。
  - DEV-432-NOTIFICATION-CLEAR-READ-SYNC：清空通知时本地记录所有后端通知 dismissed id，并逐条调用服务端已读接口；本地临时通知同步清除。
- Verifier:
  - RED frontend: `node --test src/lib/global-notifications.test.js` failed before implementation because `clampNotificationWindowStart` was not exported.
  - RED support: `go test ./internal/interfaces/http/support -run TestDev432NotificationCenterScrollClear -count=1` failed before PR-432 seeds/App wiring/docs.
  - GREEN frontend: `node --test src/lib/global-notifications.test.js` passed 8/8.
  - GREEN targeted: `node --test src/lib/global-notifications.test.js src/lib/order-entry.test.js` passed 85/85; `go test ./internal/interfaces/http/support -count=1`; `go test ./...`; `npm run build`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - Pending: merge to `develop`, development deploy, smoke and browser acceptance.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_NOTIFICATIONS.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `docs/acceptance/2026-06-06-notification-center-scroll-clear.md`.
- Last update: 2026-06-06 Asia/Shanghai

### PR-431-CUSTOMER-RESALE-BEAN-LIST
- Branch: codex/customer-resale-bean-list-20260606
- Owner/session: Codex / 2026-06-06
- Status: merged to `develop`, deployed to development, smoke verified; pending Van product acceptance with a bound mini customer token
- Scope: 小程序客户可基于自己可见的工厂供货豆单制作“客户转售豆单”，选择商品、授权阶梯价模板、统一加价/倍率加价/单品覆盖，编辑版本号、品牌名、豆单说明、样式、背景和标签，发布后生成 PDF 和服务端长图 PNG；客户转售豆单只用于对外分享，不参与向工厂下单、结算或履约计价。
- DEV:
  - DEV-431-BEAN-LIST-PURPOSE-SNAPSHOT：`bean_list_publications` 增加 `publication_purpose`，现有记录默认 `factory_supply`，小程序客户发布保存为 `customer_resale` 并记录来源供货豆单版本。
  - DEV-431-GRADIENT-TEMPLATE-AUTHORIZATION：阶梯价模板增加“允许客户转售豆单使用”开关，小程序只返回 active 且授权模板。
  - DEV-431-MINI-RESALE-BEAN-LIST-API：新增小程序转售豆单列表、编辑器草稿、草稿保存、发布、PDF 和 PNG 输出接口，所有写操作校验 mini token、当前客户绑定、`bean_list` 能力并写操作日志。
  - DEV-431-RESALE-PRICE-CALCULATION：客户转售价格只基于客户可见工厂供货快照，按授权模板档位匹配来源价格后应用统一加价、倍率和单品覆盖；单位不一致或缺少可匹配价格时拒绝发布。
  - DEV-431-MINIAPP-LIGHT-EDITOR：小程序“我的豆单”页增加轻量编辑面板，支持来源豆单、模板、商品勾选、品牌/说明、样式/背景、标签、草稿、发布和 PDF/长图分享。
  - DEV-431-COSTING-PURPOSE-FILTER：`bean_list_publications` 保留用途字段；PR-463 后 ERP 商品价格表版本列表固定显示 `factory_supply` 供货版本，`customer_resale` 仅用于客户小程序转售分享和后台来源追溯。
- Verifier:
  - RED local: added failing Go/API/PDF/frontend/miniapp tests before implementation for resale publication calculation, Mini API routes, repository purpose filtering, PNG renderer, costing purpose filter, gradient template authorization, and miniapp editor helpers/UI anchors.
  - GREEN local targeted: `go test ./internal/application/customerportal -run 'TestPublishResaleBeanList' -count=1`; `go test ./internal/interfaces/http/customerportal -run 'TestMiniResaleBeanList|TestMiniBeanListPDF' -count=1`; `go test ./internal/interfaces/http/costing -run 'TestBeanListPublicationAPISupportsPurposeFilter|TestBeanListPublicationAPI' -count=1`; `go test ./internal/infrastructure/postgres/customerportal -run TestResaleBeanListPageSeparatesFactorySupplySnapshotsAndAuthorizedTemplates -count=1`; `go test ./internal/infrastructure/pdf -run TestBeanListRendererRenderPNGProducesLongShareImage -count=1`; `node --test src/lib/gradient-templates.test.js src/lib/costing-bean-list-version-ui.test.js`; `npm test -- src/utils/mainTabs.test.ts src/utils/resaleBeanList.test.ts`; `npm run typecheck` in miniapp.
  - GREEN local broader: `go test ./internal/application/customerportal ./internal/interfaces/http/customerportal ./internal/interfaces/http/costing ./internal/infrastructure/postgres/customerportal ./internal/infrastructure/pdf ./internal/interfaces/http/support ./internal/application/catalog ./internal/interfaces/http/catalog ./internal/infrastructure/postgres/catalog ./internal/infrastructure/postgres/costing -count=1`; `npm run build` in `orderapp-remote/frontend-vue-shell`; `scripts/verify_kferp.sh frontend-build`; `npm run build:mp-weixin` in `miniapp`.
  - Visual artifacts: rendered `../customer-resale-bean-list-artifacts/customer-resale-bean-list.pdf`, `../customer-resale-bean-list-artifacts/customer-resale-bean-list.pdf.png`, and `../customer-resale-bean-list-artifacts/customer-resale-bean-list.png`; Quick Look PDF screenshot and long PNG show version, brand/intro, recommendation tag, price and changelog without overlap.
  - GREEN integration/deploy: merged via `1eb60a84` into `develop`; feature branch pushed to `origin/codex/customer-resale-bean-list-20260606`; development stack later advanced to `b3306afb` and still contains PR-431 markers.
  - GREEN deploy smoke: `/app/` returned 303 to `/app/orders`; `/app/vue-shell/` returned 200 with BasicAuth; unauthenticated `GET /app/api/mini/resale-bean-lists`, `.pdf`, and `.png` returned 401; `erp_orderapp` container is up; deployed source contains `PR-431-CUSTOMER-RESALE-BEAN-LIST`.
  - Pending: Van product acceptance with real customer binding/mini token on 产品价格表、阶梯价模板、小程序“我的豆单”和操作日志.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md`; `orderapp-remote/docs/OP_MANUAL_CUSTOMER_PORTAL.md`; `orderapp-remote/docs/customer-portal-miniapp-test.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-06-customer-resale-bean-list.md`.
- Last update: 2026-06-06 Asia/Shanghai

### PR-430-BOM-USAGE-CURRENT-VERSION
- Branch: codex/bom-usage-component-strict-20260606
- Owner/session: Codex / 2026-06-06
- Status: local fix verified; pending merge, development deploy, and live GoalE2E data repair/acceptance
- Scope: 商品档案和生产 BOM 详情的组件反查只读取每个生产 BOM 当前有效版本，避免旧发布版本的组件行继续污染“被哪些 BOM 使用”。用户指出 `GoalE2E-0605-234447 咖啡熟豆` 不应显示 `BOM-001435 GoalE2E-0605-234447 咖啡挂耳 BOM · 作为组件`。
- DEV:
  - DEV-430-BOM-USAGE-CURRENT-VERSION：`listProductionBomUsageByProduct` 和 `listProductionBomComponentUsedByBoms` 先选 current draft/latest published version，再匹配 `production_bom_version_items` 商品组件。
- Verifier:
  - RED live: development DB confirmed `BOM-001435` V001 item `61` had `component_type=product` and `component_product_id=532`, causing product `532` reverse lookup to show the挂耳 BOM as component usage.
  - RED local: `go test ./internal/infrastructure/postgres/bom -run TestProductionBomUsageLookupsUseCurrentVersionOnly -count=1` failed before implementation because `current_usage_versions` was missing.
  - RED support: `go test ./internal/interfaces/http/support -run TestDev430BomUsageCurrentVersion -count=1` failed before requirement seed/docs were added.
  - GREEN targeted: `go test ./internal/infrastructure/postgres/bom -run 'TestProductionBomUsageLookupsUseCurrentVersionOnly|TestProductionBomOutputProductAndMultiLevelPublishValidationMarkers' -count=1`.
  - GREEN support: `go test ./internal/interfaces/http/support -run TestDev430BomUsageCurrentVersion -count=1`.
  - GREEN broader: `go test ./internal/infrastructure/postgres/bom ./internal/interfaces/http/bom ./internal/interfaces/http/support -count=1`; `go test ./...`; `npm run build`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - Pending: merge to `develop`, development deploy, create/repair GoalE2E current挂耳 BOM version, and browser/API acceptance.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `docs/acceptance/2026-06-06-bom-usage-current-version.md`.
- Last update: 2026-06-06 Asia/Shanghai

### PR-429-PRODUCT-ARCHIVE-LIST-NOTICE-CLEANUP
- Branch: codex/product-archive-list-notice-cleanup-20260606
- Owner/session: Codex / 2026-06-06
- Status: merged and deployed to development; browser 商品档案/notification acceptance passed
- Scope: 商品档案列表删除独立 `BOM 使用` 列、行内“查看使用关系”按钮、挂耳 `每袋克重` / `每盒袋数` 行内编辑；顶部新订单通知关闭后在当前浏览器本地兜底过滤，避免轮询重新弹出同一通知。
- DEV:
  - DEV-429-PRODUCT-ARCHIVE-LIST-NO-HARDCODED-FIELDS：`ProductSettingsView.vue` 删除商品档案列表硬编码 BOM 使用列和挂耳包装字段；`product-settings.js` 不再提交 `drip_bag_grams` / `drip_box_bag_count` 默认值。
  - DEV-429-NOTIFICATION-DISMISS-PERSISTENCE：`App.vue` 关闭后记录本地 dismissed notification id，并继续调用服务端已读接口；轮询和展示都过滤已关闭通知。
- Verifier:
  - RED local: `node --test src/lib/global-notifications.test.js src/lib/product-settings.test.js` failed before implementation because notification dismissal helper was missing, product payload still emitted drip package fields, and 商品档案 table still rendered `BOM 使用` / `查看使用关系`.
  - GREEN local: `node --test src/lib/global-notifications.test.js src/lib/product-settings.test.js` passed 115/115 after implementation.
  - GREEN support: `go test ./internal/interfaces/http/support -run 'TestProductArchiveListNoticeCleanup' -count=1`.
  - GREEN broader: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing chunk-size/plugin timing warning; `go test ./internal/interfaces/http/support -count=1`; `go test ./...`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - Deploy/live smoke: deployed `origin/develop=7b4e113ec910cb2ce41fed860e7842717899ee17`; backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260606131523`; `/vue-shell?view=productMaster&view_context=customer&workspace=customer&customer_id=169` returned 200; `erp_orderapp` restarted healthy.
  - Browser acceptance: 商品档案表头为 `商品名/商品编号/当前归类/行业字段/归属/新增动作/预期损耗率/利润率覆盖/商品状态/处理/备注`，不含 `BOM 使用`；页面不含 `查看使用关系`、`每袋克重/每袋克数`、`每盒袋数`；点击商品名仍打开配置抽屉并显示“被哪些 BOM 使用”；关闭 `SO-20260606-0013` 新订单通知后等过轮询未重新出现。
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_NOTIFICATIONS.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `docs/acceptance/2026-06-06-product-archive-list-notice-cleanup.md`.
- Last update: 2026-06-06 Asia/Shanghai

### PR-428-PRODUCT-ARCHIVE-NO-GREEN-BEAN-BINDING
- Branch: codex/product-archive-remove-green-bind-20260606
- Owner/session: Codex / 2026-06-06
- Status: local fix verified; pending merge and development deploy
- Scope: 商品档案列表去掉“生豆属性”和“绑定熟豆”两个功能，不再在前端写死单品/拼配枚举或绑定熟豆候选；旧 `green_bean_type`、`green_bean_bom_product_id` 后端字段保留历史兼容，不做破坏性删除。
- DEV:
  - DEV-428-PRODUCT-ARCHIVE-NO-GREEN-BEAN-BINDING：`ProductSettingsView.vue` 删除生豆行详情里的“生豆属性”“绑定熟豆”控件；商品创建、客户商品创建和基础信息保存 payload 不再提交 `green_bean_type` / `green_bean_bom_product_id`。
- Verifier:
  - RED local: `node --test src/lib/product-settings.test.js` failed before implementation because green bean payload still emitted `green_bean_type` / `green_bean_bom_product_id` and the Vue view still exposed the removed controls.
  - GREEN local: `node --test src/lib/product-settings.test.js` passed 108/108 after implementation; `go test ./internal/interfaces/http/support -run 'TestProductArchiveNoGreenBeanBindingRequirementSeedsExist|TestProductArchiveNoLongerExposesGreenBeanBindingEditors|TestGreenBeanSalesWiringAndManuals' -count=1`; `go test ./internal/interfaces/http/support ./internal/interfaces/http/catalog -run 'TestProductArchiveNoGreenBeanBindingRequirementSeedsExist|TestProductArchiveNoLongerExposesGreenBeanBindingEditors|TestGreenBeanSalesWiringAndManuals|TestProductSettingsAPI' -count=1`; `go test ./...`; `npm run build` in `orderapp-remote/frontend-vue-shell`; `git diff --check`.
  - Pending: changed verifier, merge to `develop`, development deploy and browser 商品档案 acceptance.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_GREEN_BEAN_SALES.md`; `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `docs/acceptance/2026-06-06-product-archive-no-green-binding.md`.
- Last update: 2026-06-06 Asia/Shanghai

### PR-427-MINIAPP-BILLING-DEFAULT-ALL-PENDING
- Branch: codex/miniapp-settlement-all-pending
- Owner/session: Codex / 2026-06-06
- Status: local fix verified; pending merge/deploy or miniapp package publish decision
- Scope: 曹杰渠道客户小程序费用中心默认汇总必须包含历史未付款订单；`SO-20260513-0001` 不能因为费用中心默认“本月”账期而从待结算汇总里消失。费用中心默认展示全部未失效订单账单和待结算金额，用户仍可手动切换本周/本月/本年或自定义账期。
- DEV:
  - DEV-427-MINIAPP-SETTLEMENT-NO-DEFAULT-MONTH：小程序费用中心进入页面和重置筛选时不自动写入本月 `date_from/date_to`；账期快捷按钮保持手动筛选。
- Verifier:
  - RED live/API: 曹杰 mini settlement 无筛选返回 3 单待结算 7422.00，6 月账期只返回 2 单 4085.00，5 月订单 `SO-20260513-0001` 被默认本月账期排除。
  - RED local: `npm test -- src/utils/servicePage.test.ts` failed before implementation because `service.vue` still contained `applyBillingDefaultPeriod`.
  - GREEN local: `npm test -- src/utils/servicePage.test.ts`; `npm test -- src/utils/orderFilters.test.ts src/utils/servicePage.test.ts`; `npm test`; `npm run typecheck`; `npm run build:mp-weixin`; `git diff --check`.
  - GREEN live/API: 曹杰 mini settlement 无筛选返回 `SO-20260603-0001`、`SO-20260601-0001`、`SO-20260513-0001`，应收/待结算 7422.00；6 月账期返回前两单 4085.00；按 `SO-20260513-0001` 查询返回 3337.00。
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_CUSTOMER_PORTAL.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`.
- Last update: 2026-06-06 Asia/Shanghai

### PR-426-CHANNEL-CUSTOMER-E2E-SETTLEMENT-STATUS
- Branch: codex/channel-customer-e2e-20260606
- Owner/session: Codex goal channel customer E2E / 2026-06-06
- Status: in progress; local RED/GREEN done, pending build/changed verifier/development deploy/live E2E
- Scope: 跑通测试渠道客户从客户工作台/小程序给 10 个终端收件人下单、进入生产、发货和客户侧查看状态的 E2E；客户侧订单列表必须能看到生产状态、发货状态和待结算金额。
- DEV:
  - DEV-426-ORDER-SUMMARY-PENDING-SETTLEMENT：履约订单 summary 增加待结算金额，客户侧工作台显示“待结算金额”；小程序费用中心用同一口径展示。
  - DEV-426-CUSTOMER-SKU-ALIAS-DIRECT-SHIP：客户工作台下单保留 `customer_product_alias_id` 和客户商品快照；客户商品选项按 alias 去重，允许同一商品档案下多个客户 SKU 同时出现。
  - DEV-426-DRIP-PRODUCTION-BOM-COMPAT：客户工作台/小程序挂耳商品下单识别新 `production_boms` 模型，不再只检查旧 `product_bom`。
- Verifier:
  - RED local: `go test ./internal/infrastructure/postgres/sales ./internal/application/customerportal -run 'TestOrdersSummaryExposesPendingSettlementAmount|TestGetSettlementServicePageSummaryShowsReceivableLedger' -count=1`; `node --test src/lib/customer-portal-theme.test.js`; `go test ./internal/infrastructure/postgres/customerfulfillment -run TestCustomerFulfillmentOptionsUseCustomerProductAliases -count=1`; `go test ./internal/interfaces/http/catalog -run TestCustomerProductAliasAPIsListSaveAndDisableCustomerNames -count=1`.
  - RED live/local blocker: development 客户工作台提交挂耳客户 SKU 返回 `product BOM not configured`; `go test ./internal/interfaces/http/support -run TestDev426DripCustomerOrderAcceptsProductionBOMModel -count=1` failed before implementation.
  - GREEN local: targeted commands above passed after implementation.
  - GREEN blocker fix: `go test ./internal/interfaces/http/support -run TestDev426DripCustomerOrderAcceptsProductionBOMModel -count=1`; `go test ./internal/infrastructure/postgres/customerfulfillment ./internal/infrastructure/postgres/customerportal -count=1`.
  - GREEN broader: `go test ./internal/interfaces/http/catalog ./internal/infrastructure/postgres/customerfulfillment ./internal/infrastructure/postgres/sales ./internal/application/customerportal ./internal/interfaces/http/support -count=1`; `go test ./...`; `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing chunk-size warning; `scripts/verify_kferp.sh changed`; `git diff --check`.
- Manual/docs: REQUIREMENTS.md, ACCEPTANCE_TESTS.md, OP_MANUAL_CUSTOMER_FULFILLMENT.md, docs/acceptance/2026-06-06-channel-customer-e2e-settlement-status.md.
- Last update: 2026-06-06 Asia/Shanghai

### PR-425-SHIPPING-DEDUCT-PRODUCED-STOCK-BATCHES
- Branch: codex/shipment-deduct-produced-stock-batches-20260606
- Owner/session: Codex goal E2E / 2026-06-06
- Status: merged and deployed to development; live GoalE2E batch-stock replay passed
- Scope: 生产完成订单发货时必须扣减仓库库存页展示的 `stock_batches` 成品批次库存；默认成品仓无分配订单应优先用 FIFO 成品批次扣减，只有没有批次库存时才回退旧 `finished_inventory`。
- DEV:
  - DEV-425-SHIPPING-NO-ALLOCATION-BATCH-FIFO：发货无分配兜底复用 `previewOrderStockBatches` 和 `deductFinishedBatchAllocationTx`，默认 `finished_goods` 优先扣成品批次。
- Verifier:
  - RED browser/live: PR-424 部署后，GoalE2E 订单 `SO-20260605-0001` 的 `finished_inventory` 已扣减且 `sales_order_shipment` 流水存在，但内置浏览器 `仓库库存` 仍显示成品批次 `FP-0000000031/32/33/34` 保持原数量。
  - RED local: `go test ./internal/interfaces/http/support -run TestDev425ShippingNoAllocationFallbackDeductsFinishedBatches -count=1` failed before implementation because no-allocation fallback had no `previewOrderStockBatches` / `deductFinishedBatchAllocationTx` path.
  - GREEN local: `go test ./internal/interfaces/http/support -run 'TestDev425ShippingNoAllocationFallbackDeductsFinishedBatches|TestDev424ShippingDeductsDefaultFinishedInventoryWithoutAllocation' -count=1` passed.
  - API behavior test: `TestOrdersShippingTrackingAPIDeductsDefaultFinishedBatchWithoutAllocation` is present but skips locally without `ORDERAPP_TEST_DATABASE_URL`.
  - Deploy/live: origin/develop `33e6ceb98901de79284a2c765d7118a451d37673`; backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260606005514`; repaired the PR-424 legacy summary replay with audited SQL, reran `/api/orders/1487/shipping-tracking`, and verified `stock_batches` now show熟豆 227g/1 remaining, 生豆/挂耳/速溶 0, duplicate replay no double-deduct; browser `仓库库存` search only shows the remaining熟豆批次.
- Manual/docs: no user workflow change; no operation manual update required. Requirement and acceptance notes updated.
- Last update: 2026-06-06 Asia/Shanghai

### PR-424-SHIPPING-DEDUCT-PRODUCED-FINISHED-STOCK
- Branch: codex/shipment-deduct-produced-finished-stock-20260606
- Owner/session: Codex goal E2E / 2026-06-06
- Status: merged and deployed to development; live GoalE2E legacy-summary replay passed, followed by PR-425 for batch-stock UI consistency
- Scope: 生产完成订单回填快递单号并标记已发货时，即使没有 `order_stock_batch_allocations` 分配记录，只要来源仓是默认 `finished_goods`，也必须按订单行扣成品库存并写 `sales_order_shipment` 流水。
- DEV:
  - DEV-424-SHIPPING-NO-ALLOCATION-FALLBACK：发货扣库存无分配兜底逻辑覆盖默认 `finished_goods`，不再只处理非默认来源仓。
- Verifier:
  - RED live: GoalE2E 订单 `SO-20260605-0001` 调用 `/api/orders/1487/shipping-tracking` 成功后变为 `已发货` 且快递号为 `SF-0605234447`，但 `finished_inventory` 未扣减，`order_stock_deductions` 和 `sales_order_shipment` 流水均为 0。
  - RED local: `go test ./internal/interfaces/http/support -run TestDev424ShippingDeductsDefaultFinishedInventoryWithoutAllocation -count=1` failed because `order_stock_deductions.go` skipped `finished_goods` no-allocation orders.
  - GREEN local: `go test ./internal/interfaces/http/support -run TestDev424ShippingDeductsDefaultFinishedInventoryWithoutAllocation -count=1` passed.
  - API behavior test: `TestOrdersShippingTrackingAPIDeductsDefaultFinishedInventoryWithoutAllocation` is present but skips locally without `ORDERAPP_TEST_DATABASE_URL`.
  - Deploy/live: origin/develop `149cb31d41741f745d89bc0279af50baa6a7449e`; backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260606004238`; replay on `SO-20260605-0001` created four `sales_order_shipment` rows and deducted `finished_inventory`, duplicate replay did not double-deduct.
- Manual/docs: no user workflow change; no operation manual update required. Requirement and acceptance notes updated.
- Last update: 2026-06-06 Asia/Shanghai

### PR-423-PRODUCTION-BOM-PRODUCT-COMPONENT-CONSUMPTION
- Branch: codex/production-bom-product-component-consumption-20260606
- Owner/session: Codex goal E2E / 2026-06-06
- Status: merged and deployed to development; live GoalE2E drip production replay passed
- Scope: 新生产 BOM 明细使用 `component_type=product` 表示商品组件；生产启动和完工扣减必须把它当作旧 `finished_product` 成品组件处理，支持挂耳消耗已生产熟豆。
- DEV:
  - DEV-423-PRODUCTION-BOM-PRODUCT-COMPONENT-NORMALIZE：生产计划和生产消耗层统一把 BOM `product` 组件归一化为成品组件扣减路径。
- Verifier:
  - RED live: GoalE2E 挂耳 `534-10` 已在生产计划中出现，但 `/api/produce/start` 返回 `product BOM not configured: GoalE2E-0605-234447 咖啡挂耳`。
  - RED local: `go test ./internal/infrastructure/postgres/production -run TestNormalizeBomComponentTypeAcceptsProductionBomProductComponents -count=1` failed because `product` normalized to `material`.
  - GREEN targeted: `go test ./internal/infrastructure/postgres/production -run 'TestNormalizeBomComponentTypeAcceptsProductionBomProductComponents|TestCurrentMaterialNeedsDeductsFinishedProductComponent' -count=1` passed.
  - GREEN production packages: `go test ./internal/infrastructure/postgres/production ./internal/interfaces/http/production -count=1` passed.
  - Deploy/live: origin/develop `6d86f5ee581966813407425a7593ea99b036c1d1`; backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260606002758`; GoalE2E batch `A20260605-163043-0f` completed挂耳 product `534`, production log id `13` consumed熟豆 product `532` as finished-product component.
- Manual/docs: no user workflow change; no operation manual update required. Requirement and acceptance notes updated.
- Last update: 2026-06-06 Asia/Shanghai

### PR-422-PRODUCTION-PLAN-IN-PROGRESS-REMAINING
- Branch: codex/production-plan-include-in-progress-20260606
- Owner/session: Codex goal E2E / 2026-06-06
- Status: merged and deployed to development; live GoalE2E remaining-plan replay passed
- Scope: 部分商品开始或完工后，订单状态会进入 `生产中`；生产计划必须继续列出该订单里尚未生产完成的剩余商品，包括挂耳等需要后续生产的商品。
- DEV:
  - DEV-422-PRODUCTION-PLAN-OPEN-STATUS：生产计划主缺口查询和挂耳专用缺口查询共用生产计划开放状态过滤器，纳入空状态、`待处理`、`待生产` 和 `生产中`。
- Verifier:
  - RED live: GoalE2E 订单 `SO-20260605-0001` 完成熟豆/生豆/速溶后仍缺挂耳，`/api/produce/unproduced` 返回 0 行，直接启动 `534-10` 返回 `没有可开始生产的数据`。
  - RED local: `go test ./internal/interfaces/http/support -run TestDev422ProductionPlanIncludesInProgressOrders -count=1` failed before fix because plan queries did not use a shared filter including `生产中`.
  - GREEN local: `go test ./internal/interfaces/http/support -run TestDev422ProductionPlanIncludesInProgressOrders -count=1` passed.
  - Integration behavior test: `go test ./internal/interfaces/http/production -run TestProducePlanIncludesInProgressOrdersWithRemainingItems -count=1 -v` is present but skips without `ORDERAPP_TEST_DATABASE_URL`.
  - Deploy/live: origin/develop `c3acd2c2894927deda34d1d8203019d246e45e6b`; backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260606001849`; GoalE2E 订单进入 `生产中` 后 `/api/produce/unproduced` 返回剩余挂耳 `534-10`。
- Manual/docs: no user workflow change; no operation manual update required. Requirement and acceptance notes updated.
- Last update: 2026-06-06 Asia/Shanghai

### PR-421-ORDER-RECEIVER-COMPANY-EMPTY
- Branch: codex/order-receiver-company-empty-20260605
- Owner/session: Codex goal E2E / 2026-06-05
- Status: merged and deployed to development; live GoalE2E order replay passed
- Scope: 录单时收货单位可为空；订单保存不得把 `receiver_company` 等 NOT NULL 收货字段写成 NULL，也不得向前端暴露原始 SQL not-null 错误。
- DEV:
  - DEV-421-ORDER-RECEIVER-NONNULL：新建订单保存时 `receiver_name/receiver_phone/receiver_address/receiver_company` 统一写入 trim 后字符串，空值落库为空字符串。
- Verifier:
  - RED: GoalE2E 线上 API 保存四类商品订单，`receiver_company` 为空时返回 `null value in column "receiver_company" ... SQLSTATE 23502`。
  - RED local: `go test ./internal/infrastructure/postgres/sales -run TestSaveOrderReceiverFieldsUseNonNullText -count=1` failed before fix because receiver fields used `nullText`。
  - GREEN targeted: `go test ./internal/infrastructure/postgres/sales -run TestSaveOrderReceiverFieldsUseNonNullText -count=1` passed.
  - GREEN targeted API: `go test ./internal/interfaces/http/sales -run 'TestOrderAPI' -count=1` passed.
  - GREEN sales packages: `go test ./internal/infrastructure/postgres/sales ./internal/interfaces/http/sales -count=1` passed.
  - GREEN full Go: `go test ./...` in `orderapp-remote` passed.
  - GREEN build: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing chunk-size warning.
  - GREEN changed verifier: `scripts/verify_kferp.sh changed` exited 0.
  - GREEN diff check: `git diff --check` exited 0.
  - Deploy/live: origin/develop `fd047465bbb194563fcc4a9d0b79e01d7310ef52`; `./deploy_orderapp.sh`; backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260606000050`; live `/api/order` created `SO-20260605-0001` with blank `receiver_company`.
- Manual/docs: no user workflow change; no operation manual update required. Requirement and acceptance notes updated.
- Last update: 2026-06-06 Asia/Shanghai

### PR-419-BOM-USAGE-LOOKUP-CLEANUP
- Branch: codex/bom-usage-main-followup-20260605
- Owner/session: Codex / 2026-06-05
- Status: merged to origin/develop; PR-420 follow-up restores product archive output relation after server RED
- Scope: 清理生产 BOM 列表交互和 BOM 详情上层使用关系：BOM 详情 `used_by_boms` 只展示把当前产出商品作为组件消耗的上层生产 BOM，避免自引用；生产 BOM 列表删除“编辑”按钮，点击 BOM 名称直接打开设置抽屉。商品档案“被哪些 BOM 使用”由 PR-420 恢复为 output/component 两类关系。
- DEV:
  - DEV-419-BOM-USAGE-BACKEND-COMPONENT-ONLY：BOM 详情 `used_by_boms` 使用组件反查，过滤失效商品/失效上层 BOM，排除自引用并按上层 BOM 去重。
  - DEV-419-BOM-USAGE-UI-CLEANUP：生产 BOM 列表去掉行内“编辑”按钮，BOM 名称作为设置抽屉入口；商品档案 output/component 关系由 PR-420 展示。
  - DEV-419-MANUAL-DOCS-PROGRESS：更新需求 seed、操作手册、验收清单和 acceptance 记录，让 Van 能在前端需求表看到当前 PR/DEV/UT/API/REV 进度。
- Verifier:
  - RED: remote deployed `/api/production-bom-product-usage/518` returned output rows including `BOM-000518 初晓 生产 BOM` and `BOM-000884 初晓拼配`; remote `/api/production-boms/884` `used_by_boms` also included self/output rows.
  - GREEN targeted frontend: `node --test src/lib/bom.test.js src/lib/product-settings.test.js` in `orderapp-remote/frontend-vue-shell` passed 120/120.
  - GREEN targeted Go/API: `go test ./internal/application/bom ./internal/infrastructure/postgres/bom ./internal/interfaces/http/bom ./internal/interfaces/http/support -count=1` passed.
  - GREEN full Go: `go test ./...` in `orderapp-remote` passed.
  - GREEN build: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing chunk-size/plugin timing warnings.
  - GREEN changed verifier: `scripts/verify_kferp.sh changed` exited 0.
  - GREEN diff check: `git diff --check` exited 0.
  - Browser QA: pending development deploy.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-05-bom-usage-lookup-cleanup.md`.
- Integration: merged to `origin/develop=d3197c3bf50f03122f86c5c1da23f6dc42e33759`.
- Last update: 2026-06-05 Asia/Shanghai

### PR-420-BOM-PRODUCT-SKU-SELECTOR
- Branch: codex/bom-output-product-sku-label-20260605
- Owner/session: Codex / 2026-06-05
- Status: server RED found after first development deploy; implementing output relation follow-up before final deploy
- Scope: 继续处理 Van 对 `BOM-000884 初晓拼配 / V002` 和 `SKU-000518 初晓` 的反馈：BOM 编辑/新建抽屉的产出商品和商品组件候选显示 SKU 编号，避免同名“初晓”无法区分；商品档案 `SKU-000518 初晓` 的“被哪些 BOM 使用”必须显示产出该商品的 `BOM-000884 初晓拼配`，并区分 `output/component` 关系。
- DEV:
  - DEV-420-BOM-PRODUCT-SKU-LABEL：`/api/bom/products` 返回 `product_code`；`BomView.vue` 的产出商品和商品组件 `SearchableSelect` 主标签显示 `SKU编号 商品名`，无显式编号时按商品 id 生成 `SKU-000xxx` 兜底。
  - DEV-420-PRODUCT-USAGE-OUTPUT-LOOKUP：`/api/production-bom-product-usage/:product_id` 给商品档案返回产出该商品的 `output` BOM 和消耗该商品的 `component` BOM；BOM 详情继续只用组件反查，避免自引用。
  - DEV-420-MANUAL-DOCS-PROGRESS：更新需求 seed、生产手册、验收清单和 acceptance 记录。
- Verifier:
  - RED frontend: `node --test src/lib/bom.test.js` failed because `bomProductOptionLabel` was not exported.
  - RED API: `go test ./internal/interfaces/http/bom -run TestBomListAndProductsExposeCustomerID -count=1` failed because `Option` lacked `ProductCode`.
  - RED copy: `node --test src/lib/product-settings.test.js` failed because the drawer still said `产出或消耗`.
  - RED server: after first development deploy `origin/develop=d37f9bf76887971a63841edf31386d5a4b36b855`, `/api/production-bom-product-usage/518` returned `[]`; direct server SQL confirmed `BOM-000884.output_product_id=518` and V002 only has material components.
  - GREEN frontend: `node --test src/lib/bom.test.js` passed 12/12.
  - GREEN product settings: `node --test src/lib/product-settings.test.js` passed 109/109.
  - GREEN API: `go test ./internal/interfaces/http/bom -run TestBomListAndProductsExposeCustomerID -count=1` passed.
  - GREEN targeted frontend: `node --test src/lib/bom.test.js src/lib/product-settings.test.js` passed 121/121.
  - GREEN targeted Go/API: `go test ./internal/application/bom ./internal/infrastructure/postgres/bom ./internal/interfaces/http/bom ./internal/interfaces/http/support -count=1` passed.
  - GREEN full Go: `go test ./...` in `orderapp-remote` passed.
  - GREEN build: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing chunk-size/plugin timing warnings.
  - GREEN changed verifier: `scripts/verify_kferp.sh changed` exited 0.
  - GREEN diff check: `git diff --check` exited 0.
  - Browser QA: pending development deploy.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-05-bom-product-sku-selector.md`.
- First deploy/server RED: `origin/develop=d37f9bf76887971a63841edf31386d5a4b36b855`; backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260606013535`.
- Last update: 2026-06-06 Asia/Shanghai

### PR-418-BOM-FOLLOWUP-USAGE-UNITS
- Branch: codex/bom-followup-usage-units-20260605
- Owner/session: Codex / 2026-06-05
- Status: merged and deployed to development
- Scope: 修复 PR-417 后续验收问题：商品档案配置抽屉删除“生产反查/可生产 BOM”分区，只保留“被哪些 BOM 使用”，并把 BOM 产出该商品与 BOM 作为组件消耗该商品合并到同一只读列表；BOM 编辑抽屉展示并允许草稿版本维护产出数量/单位；BOM 明细删除全局规格袋材映射 UI；配方明细消耗单位下拉改读全局设置的单位字典；修复 `BOM-001369 卡布奇诺条装 / V001` 产出商品 `卡布奇诺速溶条装` 在商品档案看不到使用关系的问题。
- DEV:
  - DEV-418-PRODUCT-BOM-USAGE-LOOKUP：`/api/production-bom-product-usage/:product_id` 返回 `output/component` 关系；商品档案配置抽屉只展示“被哪些 BOM 使用”，不再展示“可生产 BOM”。
  - DEV-418-BOM-OUTPUT-BASIS-UNITS：生产 BOM 编辑抽屉展示产出数量/单位，草稿版本保存时同步 `production_bom_versions.output_qty/output_unit`；组件消耗单位从 `/api/product-settings/units` 读取。
  - DEV-418-BOM-DETAIL-CLEANUP：生产 BOM 明细删除全局规格袋材映射区域和前端保存/删除入口，后端历史兼容接口暂保留给已有计算链路读取。
  - DEV-418-MANUAL-DOCS：更新商品档案、生产 BOM、需求、验收和 support requirement seed。
- Verifier:
  - RED: `node --test src/lib/bom.test.js src/lib/product-settings.test.js` failed on old UI markers; `go test ./internal/interfaces/http/bom ./internal/infrastructure/postgres/bom ./internal/interfaces/http/catalog -count=1` failed because usage result lacked `relation_type` and `/api/product-settings/units` GET returned 405.
  - GREEN frontend: `node --test src/lib/bom.test.js src/lib/product-settings.test.js` passed 119/119.
  - GREEN targeted Go/API: `go test ./internal/interfaces/http/bom ./internal/infrastructure/postgres/bom ./internal/interfaces/http/catalog ./internal/interfaces/http/support -count=1` passed.
  - GREEN full Go: `go test ./...` in `orderapp-remote` passed.
  - GREEN build: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing chunk-size/plugin timing warnings.
  - GREEN changed verifier: `scripts/verify_kferp.sh changed` exited 0.
  - Browser QA: local build + mock API verified BOM detail unit dictionary, BOM edit output quantity/unit, product archive usage drawer for `BOM-001369 卡布奇诺条装 / V001`; screenshots saved under `/tmp/kferp-pr418-bom-followup-qa/`.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-05-bom-followup-usage-units.md`.
- Integration: feature commit `60efcc23` pushed to `origin/codex/bom-followup-usage-units-20260605` and fast-forward merged/pushed to `origin/develop=60efcc23733f8826cac7ee2c9ea5dd35d10448d2`.
- Deploy/smoke: development stack deployed with `./deploy_orderapp.sh development` at `origin/develop=60efcc23733f8826cac7ee2c9ea5dd35d10448d2`; backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260605215233`. Docker build ran `go test ./...` successfully. Smoke: `erp_orderapp`, `erp_postgres`, `erp_caddy`, `erp_docconvert` running; unauthenticated `/app/` returned 303 to `/app/orders`; authenticated `/app/vue-shell/` returned 200; authenticated `/app/api/production-boms?status=all` returned 200; authenticated `/app/api/product-settings/units` returned 200; requirement API exposes `PR-418-BOM-FOLLOWUP-USAGE-UNITS`; authenticated `/app/api/production-bom-product-usage/530` returned `BOM-001369` with `relation_type=output`; remote source contains `bomUsageRelationLabel` and `/api/product-settings/units`, and no longer contains `全局规格袋材映射` in `BomView.vue`.
- Last update: 2026-06-05 Asia/Shanghai

### PR-417-MULTILEVEL-MANUFACTURING-BOM
- Branch: codex/multilevel-manufacturing-bom-20260605
- Owner/session: Codex / 2026-06-05
- Status: merged and deployed to development
- Scope: 把生产 BOM 改为制造主档，BOM 声明产出商品、产出数量和组件清单；组件支持物料和商品/半成品；商品档案只做库存/销售/价格/行业字段和只读 BOM 使用关系，不再编辑或绑定 BOM；生产工单页提供按 BOM 预览生产需求和多层展开策略。
- DEV:
  - DEV-417-BOM-OUTPUT-PRODUCT-SCHEMA：`production_boms.output_product_id`、BOM 版本产出数量/单位、组件 `material/product` 支持，旧 `finished_product` 兼容读取。
  - DEV-417-BOM-PUBLISH-MULTILEVEL-VALIDATION：BOM 发布校验产出商品、组件非空、商品组件用量和循环引用；已发布版本只读，复制新版草稿后编辑。
  - DEV-417-PRODUCT-REVERSE-BOM-LOOKUP：商品档案配置抽屉只读展示“被哪些 BOM 使用”，删除 BOM 绑定/维护入口。
  - DEV-417-WORKORDER-BOM-DEMAND-PREVIEW：生产工单页按 BOM 预览产出基准、组件需求、多层展开策略和下层 BOM 提示。
  - DEV-417-MANUAL-DOCS：更新生产 BOM、商品档案、成本、工单、库存相关手册、需求、验收和 acceptance 记录。
- Verifier:
  - Frontend: `node --test src/lib/bom.test.js src/lib/product-settings.test.js` passed 119/119.
  - Targeted Go/API: `go test ./internal/application/bom ./internal/interfaces/http/bom ./internal/infrastructure/postgres/bom ./internal/infrastructure/postgres/production ./internal/interfaces/http/support -count=1` passed.
  - Full Go: `go test ./...` in `orderapp-remote` passed.
  - Build: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing chunk-size warning.
  - Changed verifier: `scripts/verify_kferp.sh changed` exited 0.
  - Browser QA: local Vite + Chrome headless with mock API; screenshots saved under `/tmp/kferp-pr417-browser-qa/` for BOM list/detail, product archive reverse lookup drawer, and work-order BOM demand preview.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-05-multilevel-manufacturing-bom.md`
- Integration: feature commit `9e75f10e` pushed to `origin/codex/multilevel-manufacturing-bom-20260605`; merge commit `227711a5` pushed to `origin/develop`.
- Deploy/smoke: development stack deployed with `./deploy_orderapp.sh development` at `origin/develop=227711a5d1d52c2d3deeecad4102ddbc720e57e8`; backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260605023848`. Docker build ran `go test ./...` successfully. Smoke: `erp_orderapp`, `erp_postgres`, `erp_caddy`, `erp_docconvert` running; unauthenticated `/app/` returned 303 to `/app/orders`; authenticated `/app/vue-shell` returned 200; authenticated `/app/api/production-boms?status=all` returned 200; requirement API exposes `PR-417-MULTILEVEL-MANUFACTURING-BOM`; remote source/docs contain `output_product_id` and `生产 BOM（制造主档）`.
- Last update: 2026-06-05 Asia/Shanghai

### PR-416-MATERIALS-LIST-LAYOUT-BATCH-DEPRECATE
- Branches: codex/materials-list-layout-batch-deprecate-20260605; codex/materials-list-table-scroll-style-20260605
- Owner/session: Codex / 2026-06-05
- Status: deployed to development; smoke and browser check passed
- Scope: 物料档案列表去掉 `物料类型` 列，未分类物料通过 `未分类` Tab/组展示；搜索和启停过滤移动到 `物料列表` 上方；表格左侧支持全选复选框；勾选多个物料后通过 `批量失效` 逐条调用现有失效接口并保留操作日志；列表设置横向滚动和更宽列宽，避免状态列和行内容挤压。
- DEV:
  - DEV-416-MATERIALS-LIST-LAYOUT：`MaterialsView.vue` 把搜索、状态、查询、新建物料、批量失效收敛到物料列表工具栏，删除物料类型列，增加表头全选和横向滚动。
  - DEV-416-MATERIALS-BATCH-DEPRECATE：批量失效读取列表勾选物料，逐条调用 `/api/materials/:id/deprecate`，继续复用原操作日志链路。
  - DEV-416-MANUAL-DOCS：更新物料档案操作手册、需求、验收和 requirement seed。
- Verifier:
  - RED: `node --test src/lib/materials-ui.test.js` failed because old view had no `批量失效` and still kept filters in the top card; `go test ./internal/interfaces/http/materials -run 'TestMaterialsViewUsesClassificationAndIndustryFields|TestMaterialsViewListLayoutSupportsBulkSelection' -count=1` failed on missing `deprecateSelectedMaterials` and `material-list-toolbar`.
  - GREEN: `node --test src/lib/materials-ui.test.js` passed 4/4; `node --test src/lib/materials-ui.test.js src/lib/menu-ia.test.js` passed 18/18; `go test ./internal/interfaces/http/materials -run 'TestMaterialsViewUsesClassificationAndIndustryFields|TestMaterialsViewListLayoutSupportsBulkSelection' -count=1` passed; `go test ./internal/interfaces/http/materials ./internal/application/materials ./internal/infrastructure/postgres/materials ./internal/interfaces/http/support -count=1` passed; `npm run build` passed with existing chunk-size warning; `scripts/verify_kferp.sh changed` exited 0. Browser check after deploy: `/app/vue-shell?view=materials` has headers `物料名称 / 单位 / 库存数量 / 状态`, no `物料类型`, has `批量失效`, has `全选物料`, table min-width `920px`, overflow-x `auto`.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-05-materials-list-layout-batch-deprecate.md`; requirement seed updated in `orderapp-remote/internal/interfaces/http/support/req_store.go`.
- Deploy/smoke: merged to `origin/develop=b9bf889d8312f55b45b2c3f2eb19cb5783f15bbe`; development deploy passed Docker build `go test ./...`; backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260605013954`; containers running; unauthenticated `/app/` 303 to `/app/orders`; authenticated `/app/vue-shell?view=materials` 200; authenticated `/app/api/materials?limit=5` 200; requirement API exposes `PR-416-MATERIALS-LIST-LAYOUT-BATCH-DEPRECATE`.
- Last update: 2026-06-05 Asia/Shanghai

### PR-415-PRODUCT-PRICE-LIST-NO-DRIP-TEMPLATE
- Branches: codex/price-list-drip-template-source-20260605; codex/remove-drip-template-active-api-20260605
- Owner/session: Codex / 2026-06-05
- Status: deployed to development; smoke passed
- Scope: 商品价格表下线挂耳专用模板和 `drip` 专用枚举推断；分类名包含“挂耳/drip”或 `product_kind=drip_bag` 不再切换到 `drip_wholesale_tiers`，挂耳商品按普通商品配置模板、阶梯价模板、固定单价或成本加成生成报价；`/api/drip-price-templates` 和 `/api/costing/drip-price-explanation` 不再注册，成本 schema 不再 seed 默认挂耳供应价；旧 `drip` 发布快照/PDF 仅作为历史兼容读取。
- DEV:
  - DEV-415-COSTING-VIEW-NO-DRIP-INFERENCE：`CostingView.vue` 不再根据挂耳分类名或 `drip_bag` 生成 `drip` 类型，也不调用挂耳供应价模板或挂耳价格解释接口。
  - DEV-415-REMOVE-DRIP-TEMPLATE-ACTIVE-API：HTTP 层下线挂耳模板和挂耳价格解释接口；商品价格表候选不再加载默认挂耳模板，不再默认生成 `drip_wholesale_tiers`。
  - DEV-415-LEGACY-DRIP-PDF-COMPAT：PDF helper 保留旧 `drip` 快照读取兼容；新商品价格表对挂耳命名商品按普通 `commercial_wholesale_tiers` 展示。
  - DEV-415-MANUAL-DOCS：更新成本手册、需求、验收和 requirement seed。
- Verifier:
  - RED: `node --test src/lib/product-bean-list-split.test.js src/lib/bean-list-pdf.test.js src/lib/costing-bean-list-version-ui.test.js` failed because `CostingView.vue` still had `categoryHint.includes('挂耳')`, `kind === 'drip_bag'`, and `section.listType === 'drip'`.
  - GREEN: `node --test src/lib/product-bean-list-split.test.js src/lib/bean-list-pdf.test.js src/lib/costing-bean-list-version-ui.test.js` passed 51/51; `go test ./internal/domain/costing ./internal/application/costing ./internal/infrastructure/postgres/costing ./internal/interfaces/http/costing ./internal/interfaces/http/support -count=1` passed; `go test ./internal/interfaces/http/support -run TestDev415 -count=1` passed; `npm run build` passed with existing chunk-size warning; `scripts/verify_kferp.sh changed` exited 0.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-05-product-price-list-no-drip-template.md`; requirement seed updated in `orderapp-remote/internal/interfaces/http/support/req_store.go`.
- Deploy/smoke: merged to `origin/develop`; development deploy passed Docker build `go test ./...`; `/app/vue-shell` authenticated GET 200; `/api/drip-price-templates` and `/api/costing/drip-price-explanation` authenticated checks return 404; `/api/costing/bean-list` shows `甜香茶韵挂耳` and `黑巧炸弹挂耳` with commercial tiers `100盒-499盒` / `10-99盒` and `drip_wholesale_tiers` count 0.
- Last update: 2026-06-05 Asia/Shanghai

### PR-414-MATERIALS-CLASSIFICATION-INDUSTRY-SETTINGS
- Branch: codex/materials-classification-industry-settings-20260604
- Owner/session: Codex / 2026-06-04
- Status: merged and deployed to development
- Scope: 商品价格表候选不再因旧豆单 metadata code 缺失隐藏挂耳/速溶等商品；普通仓库也可打开仓库设置并显示空状态；物料档案支持分类大类/小类、新建、编辑、失效、全局单位字典、单数量库存补录；咖啡生豆硬编码属性改由行业字段模板承接，行业字段模板移动到 设置 / 行业设置。
- DEV:
  - DEV-414-PRICE-LIST-METADATA-CANDIDATES：商品价格表候选、预览和 PDF 选择不再用旧 bean-list code 作为可见门槛，无计价方式只提示不隐藏。
  - DEV-414-WAREHOUSE-SETTINGS-EMPTY：普通仓库可打开仓库设置抽屉，无配置项时展示空状态；客户上下文仍隐藏内部设置入口。
  - DEV-414-MATERIALS-CLASSIFICATION-CRUD：物料分类大类/组内分类 schema/API/Vue 交互，物料支持新建、编辑、失效和操作日志。
  - DEV-414-MATERIALS-UNIT-STOCK-QTY：物料单位来自全局单位字典，物料补录和库存调整新前端只写 `target_qty/unit_code`，旧 `target_g/target_units` 兼容。
  - DEV-414-MATERIALS-INDUSTRY-FIELDS：物料绑定行业字段模板并保存字段值，旧咖啡生豆属性保留兼容 fallback。
- Verifier:
  - RED: targeted frontend/materials and Go materials tests initially failed on missing menu move, material classification schema/API and single quantity support.
- GREEN: `node --test src/lib/materials-ui.test.js src/lib/menu-ia.test.js src/lib/product-bean-list-split.test.js` passed 33/33; targeted Go materials/stock/costing/support packages passed; `go test ./...` passed; `npm run build` passed with existing chunk-size warning; `scripts/verify_kferp.sh changed` exited 0.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-04-materials-classification-industry-settings.md`; requirement seed updated in `orderapp-remote/internal/interfaces/http/support/req_store.go`.
- Integration: feature commit `0649aa30` pushed to `origin/codex/materials-classification-industry-settings-20260604`; feature and deployment-evidence commits were fast-forward merged and pushed to `develop`.
- Deployment: development stack deployed with `./deploy_orderapp.sh development`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260604232739`.
- Smoke: containers running (`erp_orderapp`, `erp_caddy`, `erp_postgres`, `erp_docconvert`); unauthenticated GET `/app/` returned 303 to `/app/orders`; GET `/app/vue-shell` returned 200; protected `/app/api/materials` and `/app/api/req/product` returned 401 without login; deployed docs/source contain `PR-414-MATERIALS-CLASSIFICATION-INDUSTRY-SETTINGS`, `行业设置`, `当前仓库暂无可配置项`, `target_qty`; development DB has `material_classification_groups`, `material_classification_assignments`, `material_industry_field_values`, and `materials.industry_field_template_id`.
- Last update: 2026-06-04 Asia/Shanghai

### FIX-20260604-BEAN-LIST-UNCATEGORIZED-DISPLAY
- Branch: codex/bom-group-tabs-industry-layout-20260603
- Owner/session: Codex / 2026-06-04
- Status: fixing (not yet merged/deployed)
- Scope: 商品价格表对未匹配硬编码豆单元数据且无产品分类的商品（如速溶咖啡、挂耳咖啡）也生成默认豆单展示（未分类 + product_id 编号），避免 Vue 前端因 `beanMeta.code` 为空将其过滤掉。
- Root cause: `CalculateProduct` 中的 `hasSkuCategoryBeanListMetadata` 门控导致没有产品分类的商品无法回退到 `customerCategoryBeanListDisplay` 生成默认展示码。
- Fix: 将 `else if hasSkuCategoryBeanListMetadata(in)` 改为 `else`，使所有无硬编码元数据的商品都通过 `customerCategoryBeanListDisplay` 生成回退展示（该函数本身就支持无分类场景：`categoryName == ""` 时生成"未分类"分组和 `product_category_position.product_id` 格式编号）。
- DEV:
  - DEV-FIX-BEAN-LIST-UNCATEGORIZED：`CalculateProduct` 中移除 `hasSkuCategoryBeanListMetadata` 门控，始终为无硬编码元数据的商品回退到 `customerCategoryBeanListDisplay`。
- Verifier:
  - RED: `go test ./internal/domain/costing -run TestCalculateProductGeneratesDefaultBeanListDisplayForUncategorizedProducts -count=1` — 修复前 `CommercialBeanList.Code` 和 `DripBeanList.Code` 为空。
  - GREEN: `go test ./internal/domain/costing -count=1` passed (incl. new test); `go test ./internal/domain/costing ./internal/application/costing ./internal/interfaces/http/costing ./internal/interfaces/http/support -count=1` passed.
  - Frontend: unaffected (Vue 端已有基于 `beanMeta.code` 的过滤逻辑，后端提供码后即可展示)。
  - Changed verifier: `scripts/verify_kferp.sh changed` exited 0.
- Manual/docs: 无用户流程变化；无需更新操作手册。
- Last update: 2026-06-04 Asia/Shanghai

### PR-413-PRODUCT-CREATE-NULL-PRODUCTION-CONFIG
- Branch: codex/product-create-null-production-config-20260604
- Owner/session: Codex / 2026-06-04
- Status: merged and deployed to development
- Scope: 修复新建商品档案成功后自动打开“商品档案配置”抽屉时，商品尚无 `product_production_configs` 行导致前端读取 `expected_loss_rate` 空值崩溃的问题。
- DEV:
  - DEV-413-PRODUCT-CREATE-NULL-CONFIG-GUARD：把商品生产配置表单构造逻辑抽为可测试 helper，并兼容 `null`/缺失生产配置行；新商品仍使用商品档案行默认值打开配置抽屉。
- Verifier:
  - RED: `node --test src/lib/product-settings.test.js` failed because `buildProductProductionConfigForm` was not exported and null config was not guarded.
  - Frontend: `node --test src/lib/product-settings.test.js` passed 109/109.
  - API/backend: `go test ./internal/interfaces/http/support -run 'TestDev413|TestDev408' -count=1` passed.
  - Frontend/build: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing chunk-size warning.
  - Changed verifier: `scripts/verify_kferp.sh changed` exited 0.
- Manual/docs: no workflow change; update requirements, acceptance record, and requirement seed only.
- Integration: feature commit `6a0acc49` pushed to `origin/codex/product-create-null-production-config-20260604` and fast-forward merged/pushed to `origin/develop=6a0acc4979f787f6b95de5524fac69a7ae0b7165`.
- Deployment: development stack deployed with `./deploy_orderapp.sh development`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260604212529`.
- Smoke: containers running (`erp_orderapp`, `erp_caddy`, `erp_postgres`, `erp_docconvert`); unauthenticated GET `/app/` returned 303 to `/app/orders`; GET `/app/vue-shell/` returned 200; authenticated requirement API returned 200 and exposes `PR-413-PRODUCT-CREATE-NULL-PRODUCTION-CONFIG`; remote source/docs contain `buildProductProductionConfigForm` and the PR-413 acceptance record.
- Last update: 2026-06-04 Asia/Shanghai

### PR-412-CLASSIFICATION-CONFIG-TEMPLATE-INHERITANCE
- Branch: codex/classification-config-template-inheritance-20260604
- Owner/session: Codex / 2026-06-04
- Status: merged and deployed to development
- Scope: 分类模板和分类项不再直接引用阶梯价模板和单位模板，改为引用商品配置模板；商品价格表/成本输入按 `商品引用模板 > 子类引用模板 > 大类引用模板 > 旧兼容字段` 读取计价、单位和价格表规则。
- DEV:
  - DEV-412-CLASSIFICATION-TEMPLATE-CONFIG-REFERENCE：分类模板和分类项 schema/API/repository/Vue 表单支持 `product_config_template_id`，新 UI 下线分类直接阶梯价/单位模板引用，并提示商品配置模板可以被商品覆盖。
  - DEV-412-PRICE-LIST-CONFIG-INHERITANCE：商品价格表和成本输入读取分类项/分类模板引用的商品配置模板，放在商品/客户商品配置模板之后、旧直接字段之前。
  - DEV-412-MANUAL-DOCS：更新商品配置和分类模板、商品价格表手册、需求、验收和 acceptance 记录。
- Verifier:
  - RED: `node --test src/lib/product-settings.test.js` failed on old classification gradient/unit UI and old warning helper; targeted Go tests failed on missing `ProductConfigTemplateID`, missing classification config SQL join, and missing PR-412 seed.
  - Frontend: `node --test src/lib/product-settings.test.js` passed 108/108; broader target `node --test src/lib/bom.test.js src/lib/product-settings.test.js src/lib/bean-list-pdf.test.js src/lib/view-routing.test.js src/lib/menu-ia.test.js src/lib/product-bean-list-split.test.js` passed 178/178.
  - API/backend: targeted catalog/costing/support tests passed; `go test ./...` passed.
  - Frontend/build: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing chunk-size warning.
  - Changed verifier: `scripts/verify_kferp.sh changed` exited 0.
  - Manual/docs: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-04-classification-config-template-inheritance.md`
- Integration: feature commit `f4d4ef4c` pushed to `origin/codex/classification-config-template-inheritance-20260604` and fast-forward merged/pushed to `origin/develop=f4d4ef4c26e899fc1112a24b69c353c6b8361a4a`.
- Deployment: development stack deployed with `./deploy_orderapp.sh development`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260604210721`.
- Smoke: containers running (`erp_orderapp`, `erp_caddy`, `erp_postgres`, `erp_docconvert`); unauthenticated GET `/app/` returned 303 to `/app/orders`; GET `/app/vue-shell/` returned 200; protected `/app/api/req/product` and `/app/api/product-settings` returned 401 without login; deployed docs contain `PR-412-CLASSIFICATION-CONFIG-TEMPLATE-INHERITANCE`; deployed Vue bundle contains `模板默认商品配置模板`, `分类项商品配置模板`, and `product_config_template_id`.
- Last update: 2026-06-04 Asia/Shanghai

### PR-411-CUSTOMER-PRODUCT-CONFIG-TEMPLATE-PRICING
- Branch: codex/customer-product-config-template-pricing-20260604
- Owner/session: Codex / 2026-06-04
- Status: merged and deployed to development
- Scope: 客户商品名统一更名为客户商品；客户商品配置不再直接维护阶梯价模板和单位模板，只选择商品配置模板，默认继承绑定商品档案的商品配置模板；商品配置模板中删除独立阶梯价模板配置，只在价格表生成规则选择“按阶梯价模板”时展示和保存阶梯价模板。
- DEV:
  - DEV-411-CUSTOMER-PRODUCT-RENAME：商品与配方菜单、客户商品列表、抽屉、提示和手册统一使用“客户商品”。
  - DEV-411-ALIAS-CONFIG-TEMPLATE：客户商品 API/仓储/前端新增 `product_config_template_id`，新 UI 停止写客户商品直接 `gradient_template_id` / `unit_template_id`。
  - DEV-411-PRICE-LIST-CONFIG-TEMPLATE-SOURCE：客户范围商品价格表取价顺序改为客户商品配置模板 → 商品档案配置模板 → 旧直接字段/旧规则 fallback。
  - DEV-411-PRODUCT-CONFIG-PRICING-RULE：商品配置模板只在计价方式为“按阶梯价模板”时选择阶梯价模板，固定单价/成本加成保存时清空阶梯价模板。
  - DEV-411-MANUAL-DOCS：更新商品、客户商品和商品价格表手册、需求、验收和 acceptance 记录。
- Verifier:
  - RED: `node --test src/lib/product-settings.test.js` failed because `productConfigTemplateNeedsGradientTemplate` was missing; targeted Go tests failed because customer product aliases lacked `product_config_template_id`, costing SQL still prioritized direct alias templates, and PR-411 seed was absent.
- GREEN: `node --test src/lib/product-settings.test.js` passed 108/108; broader frontend target `node --test src/lib/bom.test.js src/lib/product-settings.test.js src/lib/bean-list-pdf.test.js src/lib/view-routing.test.js src/lib/menu-ia.test.js src/lib/product-bean-list-split.test.js` passed 178/178.
- API/backend: `go test ./internal/application/catalog ./internal/interfaces/http/catalog ./internal/infrastructure/postgres/catalog ./internal/infrastructure/postgres/costing ./internal/interfaces/http/support -count=1` passed.
- Full backend: `go test ./...` in `orderapp-remote` passed.
- Frontend/build: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing chunk-size warning.
- Changed verifier: `scripts/verify_kferp.sh changed` exited 0.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-04-customer-product-config-template-pricing.md`
- Integration: feature commit `e357adeb` pushed to `origin/codex/customer-product-config-template-pricing-20260604` and fast-forward merged/pushed to `origin/develop=e357adebaa31d6db790dd931925cabe2edf1b8d5`.
- Deployment: first attempts were blocked by SSH closing connections before key exchange; retried successfully and deployed development stack with `./deploy_orderapp.sh` at `origin/develop=06dd6c9f627fc11705b8a94b1790f8d196cae69e`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260604202755`.
- Smoke: containers running (`erp_orderapp`, `erp_caddy`, `erp_postgres`, `erp_docconvert`); unauthenticated GET `/app/` returned 303 to `/app/orders`; authenticated `/app/vue-shell/` returned 200; requirement API exposes `PR-411-CUSTOMER-PRODUCT-CONFIG-TEMPLATE-PRICING`; authenticated `/app/api/product-settings` and `/app/api/customer-product-aliases?active=all&q=` returned 200; remote source contains `product_config_template_id`, `客户商品`, and `productConfigTemplateNeedsGradientTemplate`.
- Last update: 2026-06-04 Asia/Shanghai

### PR-410-CUSTOMER-ALIAS-RENAME-PRICE-DISPLAY
- Branch: codex/customer-alias-rename-price-display-20260604
- Owner/session: Codex / 2026-06-04
- Status: merged and deployed to development
- Scope: 客户商品名配置中把旧“品牌名”改为“重命名”；客户商品名列表和客户商品价格表都优先展示重命名后的名称；客户商品名列表删除品牌名列；商品档案列表展示稳定商品编号而不是列表序号。
- DEV:
  - DEV-410-ALIAS-RENAME-UI：客户商品名列表删除品牌名列，编辑抽屉字段改为“重命名”，列表名称显示 `重命名 > 客户商品名`。
  - DEV-410-PRICE-LIST-RENAME-SOURCE：客户范围商品价格表候选和 PDF/发布内容优先使用客户商品名重命名值。
  - DEV-410-PRODUCT-CODE-DISPLAY：商品档案列表显示 `product_code/SKU-000xxx` 稳定商品编号，不再显示分类内序号。
  - DEV-410-MANUAL-DOCS：更新商品档案、客户商品名和商品价格表手册、需求、验收记录。
- Verifier:
  - RED: `node --test src/lib/product-settings.test.js` failed before `customerAliasEffectiveDisplayName/productCodeLabel` existed; `go test ./internal/infrastructure/postgres/costing -run TestLoadProductInputsUsesCustomerAliasRenameAsCustomerDisplayName -count=1` failed before costing SQL used rename first.
- GREEN: `node --test src/lib/product-settings.test.js src/lib/bean-list-pdf.test.js` passed 128/128; broader frontend target `node --test src/lib/bom.test.js src/lib/product-settings.test.js src/lib/bean-list-pdf.test.js src/lib/view-routing.test.js` passed 147/147.
- API/backend: `go test ./internal/application/catalog ./internal/interfaces/http/catalog ./internal/infrastructure/postgres/costing ./internal/interfaces/http/support -count=1` passed.
- Frontend/build: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing chunk-size warning.
- Changed verifier: `scripts/verify_kferp.sh changed` exited 0.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-04-customer-alias-rename-price-display.md`
- Deployment: feature commit `79f53f17` pushed to `origin/codex/customer-alias-rename-price-display-20260604` and fast-forward merged to `origin/develop`; development stack deployed with `./deploy_orderapp.sh development`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260604192223`.
- Smoke: containers running; unauthenticated GET `/app/` returned 303 to `/app/orders`; authenticated `/app/vue-shell` 200; requirement API exposes `PR-410-CUSTOMER-ALIAS-RENAME-PRICE-DISPLAY`; authenticated `/app/api/product-settings` and `/app/api/customer-product-aliases?active=all&q=` returned 200; remote Vue bundle contains `重命名` and `customerAliasEffectiveDisplayName`.
- Last update: 2026-06-04 Asia/Shanghai

### PR-409-CUSTOMER-ALIAS-PRICING-BOM-CONFIG
- Branch: codex/customer-alias-pricing-bom-config-20260604
- Owner/session: Codex / 2026-06-04
- Status: merged and deployed to development
- Scope: 客户商品名支持客户侧阶梯价模板和单位模板覆盖；商品档案配置绑定生产 BOM 时只显示有效 BOM、可按 BOM 编号/名称模糊搜索并显示最新版本号；修复商品档案修改 BOM 时旧行业字段触发 `industry_field_template_id required for product information fields` 的保存错误。
- DEV:
  - DEV-409-CUSTOMER-ALIAS-PRICING-UNIT：客户商品名 API、仓储、前端抽屉和列表增加阶梯价模板/单位模板覆盖字段，操作日志记录模板选择。
  - DEV-409-PRICE-LIST-ALIAS-OVERRIDE：商品价格表/成本输入在客户范围优先读取客户商品名覆盖的阶梯价模板和单位模板，再回退商品档案配置。
  - DEV-409-PRODUCT-BOM-SELECTOR：商品档案配置抽屉的生产 BOM 选择器改为可搜索有效 BOM，并在选项中显示 BOM 编号、名称和版本号。
  - DEV-409-INDUSTRY-FIELD-LEGACY-SAVE：无行业字段模板时允许旧商品生产配置字段原样保存，避免仅修改 BOM 绑定时报错。
  - DEV-409-MANUAL-DOCS：更新商品档案、客户商品名、商品价格表相关手册、需求、验收和 acceptance 记录。
- Verifier:
  - RED: `node --test src/lib/product-settings.test.js` failed before active BOM SearchableSelect/version markers existed; `go test ./internal/infrastructure/postgres/catalog ./internal/infrastructure/postgres/costing -count=1` failed before alias pricing/unit persistence and price-list source markers existed.
  - GREEN: `node --test src/lib/product-settings.test.js` passed 104/104; `node --test src/lib/bom.test.js src/lib/product-settings.test.js src/lib/view-routing.test.js` passed 123/123.
  - API/backend: `go test ./internal/application/catalog ./internal/interfaces/http/catalog ./internal/infrastructure/postgres/catalog ./internal/infrastructure/postgres/costing ./internal/interfaces/http/support -count=1` passed.
  - Frontend/build: `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing chunk-size warning.
  - Changed verifier: `scripts/verify_kferp.sh changed` exited 0.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-04-customer-alias-pricing-bom-config.md`
- Deployment: feature commit `47bbcdac` pushed to `origin/codex/customer-alias-pricing-bom-config-20260604` and fast-forward merged to `origin/develop`; development stack deployed with `./deploy_orderapp.sh development`. Initial backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260604183505`.
- Smoke: containers running; unauthenticated GET `/app/` returned 303 to `/app/orders`; authenticated `/app/vue-shell` returned 200; requirement API exposes `PR-409-CUSTOMER-ALIAS-PRICING-BOM-CONFIG`; authenticated `/app/api/product-settings`、`/app/api/customer-product-aliases?active=all&q=`、`/app/api/production-boms?status=all` returned 200.
- Last update: 2026-06-04 Asia/Shanghai

### PR-408-PRODUCT-CREATE-CONFIG-DRAWER
- Branch: codex/product-create-config-drawer-20260604
- Owner/session: Codex / 2026-06-04
- Status: merged and deployed to development
- Scope: 修复新增商品档案后配置入口断掉的问题。创建商品档案成功后，前端使用 `/api/product-settings/skus` 返回值和重载后的商品列表定位新商品，并自动打开“商品档案配置”抽屉；后续点击商品名仍进入同一配置入口。
- DEV:
  - DEV-408-PRODUCT-CREATE-OPEN-CONFIG：新增 `resolveCreatedProductForConfig` helper，`createSku` 成功后重载列表并打开新商品配置抽屉。
  - DEV-408-MANUAL-DOCS：更新商品档案手册、需求、验收和 acceptance 记录。
- Verifier:
  - RED: `node --test src/lib/product-settings.test.js` failed because `resolveCreatedProductForConfig` was not exported and `createSku` did not use the create response to open the config drawer.
  - GREEN so far: `node --test src/lib/product-settings.test.js` passed 102/102.
  - Broader GREEN: `node --test src/lib/bom.test.js src/lib/product-settings.test.js src/lib/view-routing.test.js` passed 121/121; `go test ./internal/interfaces/http/catalog -run TestProductSettingsAPICreatesUnifiedSKUWithoutLegacyFields -count=1` passed; `npm run build` in `orderapp-remote/frontend-vue-shell` passed with existing chunk-size warning; `scripts/verify_kferp.sh changed` exited 0.
  - Seed follow-up GREEN: `go test ./internal/interfaces/http/support -run TestDev408 -count=1` passed; `go test ./internal/interfaces/http/support -count=1` passed; `scripts/verify_kferp.sh changed` exited 0.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-04-product-create-config-drawer.md`
- Deployment: feature commit `471a2df3` and seed follow-up `57f660d9` pushed to `origin/codex/product-create-config-drawer-20260604`; fast-forward merged to `origin/develop=57f660d94ff9c905d3c2beb2d3f2d6eee349b27e`; development stack deployed with `./deploy_orderapp.sh development`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260604175632`.
- Smoke: containers running; unauthenticated GET `/app/` returned 303; authenticated `/app/vue-shell` returned 200; authenticated `/app/api/product-settings` returned 200; requirement API exposes `PR-408-PRODUCT-CREATE-CONFIG-DRAWER`; remote source contains `resolveCreatedProductForConfig`.
- Last update: 2026-06-04 Asia/Shanghai

### PR-407-PRODUCTION-BOM-GROUP-CATEGORIES-VERSION-EDIT
- Branch: codex/production-bom-categories-version-edit-20260604
- Owner/session: Codex / 2026-06-04
- Status: merged and deployed to development
- Scope: 生产 BOM 分组 Tab 作为大组，自定义大组内增加组内分类；BOM 同时只能属于一个大组和一个组内分类，跨大组移动清空小分类；配方比例和物料编辑归属 BOM 版本，新建 BOM 默认生成 V001 草稿，已发布版本只读，复制为新版草稿后编辑。
- DEV:
  - DEV-407-BOM-GROUP-CATEGORIES-DATA-API：新增 `production_bom_group_categories` 和 `production_boms.group_category_id`，补组内分类 CRUD、删除分类回组内未分类、跨大组清空小分类和操作日志。
  - DEV-407-BOM-VERSION-DRAFT-RECIPE：新建生产 BOM 初始版本改为 `V001 draft`，空初始已发布版本安全修复为草稿；`GET /api/production-boms/:id?version_id=...` 按选中版本返回配方明细。
  - DEV-407-BOM-VUE-GROUP-CATEGORY-UX：生产 BOM 自定义大组 Tab 下按组内分类分组展示，支持新增/改名/删除小分类，勾选 BOM 移动到小分类；BOM 抽屉显示大组和组内分类。
  - DEV-407-BOM-VUE-VERSION-RECIPE-UX：BOM 版本区下方展示配方明细、合计比例和保存组件；草稿可编辑，已发布版本显示只读提示，复制新版草稿后自动选中。
  - DEV-407-MANUAL-DOCS：更新生产 BOM 手册、需求、验收和 acceptance 证据。
- Verifier:
  - RED: `node --test src/lib/bom.test.js` failed on missing group category/version recipe markers; `go test ./internal/interfaces/http/bom ./internal/infrastructure/postgres/bom -count=1` failed before new category types/schema existed.
  - GREEN so far: `node --test src/lib/bom.test.js` passed 10/10; `go test ./internal/application/bom ./internal/interfaces/http/bom ./internal/infrastructure/postgres/bom -count=1` passed; `npm run build` passed with existing chunk-size warning.
  - Broader GREEN: `node --test src/lib/bom.test.js src/lib/product-settings.test.js src/lib/view-routing.test.js` passed 120/120; `go test ./internal/application/bom ./internal/interfaces/http/bom ./internal/infrastructure/postgres/bom ./internal/interfaces/http/support -count=1` passed; `go test ./...` in `orderapp-remote` passed; `npm run build` in `frontend-vue-shell` passed with existing chunk-size warning; `scripts/verify_kferp.sh changed` exited 0.
  - Seed follow-up GREEN: `go test ./internal/interfaces/http/support -run 'TestDev407|TestDev271|TestDev389' -count=1` passed; `go test ./internal/interfaces/http/support -count=1` passed; `scripts/verify_kferp.sh changed` exited 0.
- Manual/docs: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-04-production-bom-group-categories-version-edit.md`
- Deployment: feature commit `a56fe8f5` pushed to `origin/codex/production-bom-categories-version-edit-20260604` and fast-forward merged to `develop`; seed/evidence follow-up `912fa6d3` pushed to `origin/develop=912fa6d31bd1092408200142546486d7066f7270`; development stack deployed with `./deploy_orderapp.sh development`. Runtime backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260604150219`.
- Smoke: containers running; unauthenticated GET `/app/` returned 303 to `/app/orders`; authenticated `/app/vue-shell` 200; authenticated `/app/api/production-boms?status=all` 200; authenticated `/app/api/production-bom-groups` 200; requirement API exposes `PR-407-PRODUCTION-BOM-GROUP-CATEGORIES-VERSION-EDIT`; remote source/docs contain `production_bom_group_categories`, `groupProductionBomRowsByInnerCategory`, and `V001 草稿`.
- Last update: 2026-06-04 Asia/Shanghai

### PR-406-BOM-PRODUCT-ALIAS-LAYOUT
- Branch: codex/bom-product-alias-layout-20260603
- Follow-up branch: codex/unbound-production-bom-recipe-detail-20260604
- Current follow-up branch: codex/production-bom-independent-list-20260604
- Detail-return follow-up branch: codex/bom-detail-product-return-20260604
- Owner/session: Codex / 2026-06-03
- Status: merged and deployed to development
- Scope: 生产 BOM 删除顶部 SKU归属/商品选择并统一为生产 BOM 独立配方库；商品档案和客户商品名删除旧 SKU归属/旧客户 SKU 收敛检查，分类操作收敛为 Tab 行右侧“增加分类 / 移动到分类”可搜索下拉；客户商品名新建改为抽屉并对绑定商品失效标红。本轮 follow-up 修复：生产 BOM 列表不能再混入商品档案行，列表只展示生产 BOM，商品引用只在 BOM 详情展示；点击任意 BOM 名称都能进入右侧配方明细。
- Current follow-up scope: 撤销上一轮“缺 BOM 商品行在生产 BOM 列表创建BOM”的列表逻辑。生产 BOM 页面只读 `/api/production-boms?status=all`；去掉商品列、商品过滤、`无生产 BOM / 未维护` 商品行和 `创建BOM` 操作；商品档案配置跳转改传 `production_bom_id`。
- Detail-return follow-up scope: BOM 详情的“引用商品”显示商品档案商品名并可跳转到商品档案配置，商品档案左上角可返回 BOM 编辑；`BOM版本` 移入 BOM 编辑详情，不再作为列表行抽屉入口；Vue 开发规范新增跨页面跳转必须携带临时 `returnNavigation` 的规则。
- DEV:
  - DEV-406-BOM-INDEPENDENT-LIST：BOM 页面只使用 `/api/production-boms?status=all` 展示独立生产 BOM 档案，行 key 使用 `bom:{production_bom_id}`，不再合并 `/api/bom/list` 商品行。
  - DEV-406-BOM-DETAIL-REFERENCED-PRODUCTS：`/api/production-boms/:id` 返回 `referenced_products`，右侧配方明细展示引用商品；商品引用不参与列表行。
  - DEV-406-PRODUCT-BOM-NAV-ID：商品档案配置的“维护当前 BOM 明细”通过 `production_bom_id` 跳转生产 BOM，不再传商品筛选参数。
  - DEV-406-BOM-DETAIL-INLINE-VERSIONS-MAPPINGS：BOM 编辑详情内展示和维护 BOM 版本、复制新版草稿和发布草稿；列表行删除 BOM版本抽屉入口。
  - DEV-406-BOM-REFERENCED-PRODUCT-RETURN：BOM 详情引用商品按钮跳转商品档案配置，并通过 `returnNavigation` 提供左上角返回 BOM 编辑；`.agents/skills/kferp-vue-change` 固化跨页面跳转返回规则。
  - DEV-406-PRODUCT-ARCHIVE-LAYOUT：商品档案页压缩顶部说明、删除 `SKU归属`，过滤行右侧放创建/失效，反馈走 `kferp:notify`。
  - DEV-406-ALIAS-DRAWER-BATCH-DISABLE：客户商品名页删除旧收敛检查，新建客户商品抽屉包含单个/批量模式，过滤行右侧放新建/批量失效，绑定商品失效标红。
  - DEV-406-CLASSIFICATION-DROPDOWNS：商品档案和客户商品名分类操作改为 Tab 行右侧两个可搜索下拉，选择后确认执行并允许覆盖旧归类。
  - DEV-406-MANUAL-DOCS：更新商品/BOM/客户履约手册、需求、验收和 acceptance 证据。
- Verifier:
  - RED: `node --test src/lib/bom.test.js src/lib/product-settings.test.js src/lib/view-routing.test.js`
  - Follow-up RED: `node --test src/lib/bom.test.js` failed because `productionBomDetailAsRecipeDetail` was not exported and unbound BOM selection still cleared detail.
  - Current follow-up RED: `node --test src/lib/bom.test.js` failed because `defaultProductionBomNameForProduct` / missing-row helper were not exported and the Vue page lacked the create-and-bind path.
  - Independent-list RED: `node --test src/lib/bom.test.js` failed because production BOM label did not read independent `code/name/latest_version_no` and BomView still contained `商品 BOM列表` / `商品过滤` / `mergeProductionBomRows`; targeted Go test failed because `ProductionBomDetail` did not expose `referenced_products`.
  - Follow-up frontend: `node --test src/lib/bom.test.js` passed 9/9; `node --test src/lib/bom.test.js src/lib/product-settings.test.js src/lib/view-routing.test.js` passed 118/118; `npm run build` passed.
  - Current follow-up frontend: `node --test src/lib/bom.test.js` passed 10/10; `node --test src/lib/bom.test.js src/lib/product-settings.test.js src/lib/view-routing.test.js` passed 119/119; `npm run build` passed; `scripts/verify_kferp.sh changed` passed.
  - Independent-list frontend/API: `node --test src/lib/bom.test.js` passed 8/8; `node --test src/lib/product-settings.test.js src/lib/view-routing.test.js` passed 109/109; `go test ./internal/interfaces/http/bom ./internal/infrastructure/postgres/bom ./internal/interfaces/http/support -count=1` passed.
  - Detail-return RED: `node --test src/lib/bom.test.js` failed because BOM 详情还没有引用商品跳转和详情内版本/袋材映射；`node --test src/lib/view-routing.test.js` failed because Vue 开发规范还没有 `returnNavigation` 规则。
  - Detail-return GREEN: `node --test src/lib/bom.test.js src/lib/product-settings.test.js src/lib/view-routing.test.js` passed 119/119; `go test ./internal/interfaces/http/bom ./internal/interfaces/http/support -count=1` passed; `npm run build` passed; `scripts/verify_kferp.sh changed` passed.
  - Follow-up changed verifier: `scripts/verify_kferp.sh changed` passed.
  - Frontend: `node --test src/lib/bom.test.js src/lib/product-settings.test.js src/lib/view-routing.test.js src/lib/product-bean-list-split.test.js src/lib/workspace-context-pages.test.js` passed 139/139; `npm run build` passed in `orderapp-remote/frontend-vue-shell`
  - API/backend: `go test ./internal/interfaces/http/catalog ./internal/interfaces/http/support -count=1` passed
  - Changed verifier: `scripts/verify_kferp.sh changed` passed
  - Manual/docs: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md`
  - Review/acceptance: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-03-bom-product-alias-layout.md`
- Deployment: follow-up commit `67f09bfc` pushed to feature branch and fast-forward merged to `develop`; `origin/develop=67f09bfc9fd412fd316852178d69e2c66b0b91ad` deployed to development with `./deploy_orderapp.sh development`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260604104002`.
- Last update: 2026-06-04 Asia/Shanghai
- Follow-up deployment: `e5cbda1d` pushed to `origin/develop=e5cbda1d580a1b3edaf53bf8660082f7836038d6` and deployed to development with `./deploy_orderapp.sh development`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260604114317`.
- Last update: 2026-06-04 Asia/Shanghai
- Current follow-up deployment: `22f674af` pushed to `origin/develop=22f674afb730804b6834236fcdbf80ff51b835e9` and deployed to development with `./deploy_orderapp.sh development`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260604122816`.
- Last update: 2026-06-04 Asia/Shanghai
- Independent-list deployment: feature commit `4011bbfb` pushed to `origin/codex/production-bom-independent-list-20260604`; merged to `develop` with `origin/develop=757decf7ccfcd397d66c8726921986ae47e66cf7`; deployed to development with `./deploy_orderapp.sh development`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260604130904`.
- Last update: 2026-06-04 Asia/Shanghai
- Detail-return deployment: feature commit `c04916b8` pushed to `origin/codex/bom-detail-product-return-20260604`; merged to `develop` with `origin/develop=189fed6972c2953e913b0c6dcdab2bb619b59d34`; deployed to development with `./deploy_orderapp.sh development`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260604133129`.
- Last update: 2026-06-04 Asia/Shanghai
- Notes: Follow-up RED evidence added for BOM name click restoring recipe detail, customer alias move-to-unclassified sentinel handling, hidden price-list switches, batch search placement, and unbound production BOM detail projection. Follow-up GREEN evidence: frontend target/source-marker tests passed 139/139 before earlier merge; develop branch spot checks passed 109/109 for `bom.test.js` + `product-settings.test.js`; catalog/support Go tests passed; Vue build passed; changed verifier passed. Unbound BOM follow-up evidence: `node --test src/lib/bom.test.js` passed 9/9; `node --test src/lib/bom.test.js src/lib/product-settings.test.js src/lib/view-routing.test.js` passed 118/118; Vue build passed; changed verifier passed. Deploy evidence: Docker build ran `go test ./...`; containers running; unauthenticated GET `/app/` returned 303 to `/app/orders`; authenticated GET `/app/vue-shell` returned 200; requirement API exposes `PR-406-BOM-PRODUCT-ALIAS-LAYOUT`; authenticated `/app/api/bom/list`, `/app/api/customer-product-aliases?active=all&q=`, and `/app/api/production-boms?status=all` returned 200; remote source includes `openBomRowPrimary`, `alias-batch-list-filters`, and `productionBomDetailAsRecipeDetail`. Browser/manual验收 per current convention not executed.
- Superseded follow-up notes: 上一轮曾把 `/api/bom/list` 返回的缺 BOM 商品档案行改为 `创建BOM`，但 Van 进一步确认生产 BOM 列表不应包含商品列表。本轮撤销该列表逻辑：生产 BOM 页面只展示 `/api/production-boms?status=all` 的独立配方档案；商品引用只在详情展示，商品档案侧通过 `production_bom_id` 跳转。
- Independent-list GREEN evidence: `node --test src/lib/bom.test.js src/lib/product-settings.test.js src/lib/view-routing.test.js` passed 117/117; `go test ./internal/interfaces/http/bom ./internal/infrastructure/postgres/bom ./internal/interfaces/http/support -count=1` passed; `go test ./...` passed; Vue build passed with existing chunk-size warning; `scripts/verify_kferp.sh changed` passed. Deploy smoke: containers running; unauthenticated `/app/` returned 303 to `/app/orders`; `/app/vue-shell` returned 200; `/app/api/production-boms?status=all` returned 200; orderapp logs show normal startup on `:8080`; remote source contains `生产 BOM列表` and no longer contains `商品过滤`.

### PR-405-PRODUCTION-BOM-BATCH-DEACTIVATE
- Branch: codex/bom-batch-deactivate-20260603
- Owner/session: Codex / 2026-06-03
- Status: merged and deployed to development
- Scope: 生产 BOM 页面去掉单独“失效当前 BOM”入口，商品 BOM列表新增勾选后的“批量失效”；行内失效和批量失效都直接执行，不弹确认框；生产 BOM 失效不再因启用商品引用被后端拒绝，商品侧继续提示 BOM 已失效。
- DEV:
  - DEV-405-BOM-BATCH-DEACTIVATE-UI：商品 BOM列表保留单行失效并新增批量失效卡片，删除单独“失效当前 BOM”按钮和确认弹窗。
  - DEV-405-BOM-DEACTIVATE-API：生产 BOM 更新为已失效时不再检查启用商品引用，继续写操作日志。
  - DEV-405-MANUAL-DOCS：更新需求、验收和库存物料手册。
- Verifier:
  - RED: `node --test src/lib/bom.test.js`; `go test ./internal/infrastructure/postgres/bom ./internal/interfaces/http/support -run 'TestProductionBomCanDeactivateWhenActiveProductsReferenceIt|TestDev167VueShowsProductMultiDeactivateAndBomInactiveWarnings' -count=1`
  - Frontend: `node --test src/lib/bom.test.js`; `npm run build` in `orderapp-remote/frontend-vue-shell`
  - API/backend: `go test ./internal/infrastructure/postgres/bom ./internal/interfaces/http/bom ./internal/interfaces/http/support -count=1`
  - Changed verifier: `scripts/verify_kferp.sh changed`
  - Manual/docs: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`
  - Review/acceptance: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-03-production-bom-batch-deactivate.md`
- Deployment: feature branch pushed with `42fc561c`; fast-forward merged to `develop`, then deployment evidence commit pushed to `origin/develop=5a96e1cff12e44a1e4205c8bfb482c39d4c96cf8`; development stack deployed with `./deploy_orderapp.sh development`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260603220704`.
- Last update: 2026-06-03 Asia/Shanghai
- Notes: RED evidence captured: frontend BOM test failed because page still had `失效当前 BOM` and confirm; backend repository test failed because `UpdateProductionBom` still blocked active product references. GREEN evidence: `node --test src/lib/bom.test.js` passed; `go test ./internal/infrastructure/postgres/bom ./internal/interfaces/http/bom ./internal/interfaces/http/support -count=1` passed; `go test ./...` passed; Vue build passed with existing chunk-size/plugin timing warnings; `scripts/verify_kferp.sh changed` exited 0. Deploy evidence: Docker build ran `go test ./...`; containers running; unauthenticated GET `/app/` returned 303 to `/app/orders`; authenticated GET `/app/vue-shell` returned 200; requirement API exposes `PR-405-PRODUCTION-BOM-BATCH-DEACTIVATE`; authenticated `/app/api/production-boms?status=all` returned 200 with BOM data.

### PR-404-PRICE-WARNING-BOM-DRAWERS
- Branch: codex/price-warning-bom-drawers-20260603
- Owner/session: Codex / 2026-06-03
- Status: merged and deployed to development
- Scope: 商品价格表 warning 改为短 `未设置计价方式` + 感叹号 hover/focus tooltip；缺计价方式 warning 不再按 `green_bean/drip_bag` 商品形态豁免；生产 BOM 页面重排列表工具区，并把 BOM 版本改为列表行按钮打开抽屉；袋材映射入口已在 PR-418 下线。
- DEV:
  - DEV-404-PRICE-LIST-WARNING-ICON：成本引擎使用 `MissingPricingMethodWarning`，固定单价、成本加成和有效阶梯价模板都视为有效计价方式；Vue 商品价格表用感叹号图标和 tooltip 展示 warning。
  - DEV-404-BOM-LAYOUT-DRAWERS：生产 BOM 新建按钮右上角展示，列表标题下方放状态过滤/搜索，移动分组卡片位于分组 Tab 上方；BOM 行提供 `BOM版本` 与 `规格袋材映射` 抽屉入口。
  - DEV-404-MANUAL-DOCS：更新需求、验收、成本手册和库存物料手册。
- Verifier:
  - RED: `go test ./internal/domain/costing ./internal/application/costing ./internal/interfaces/http/costing -run 'Test(ProductWithoutPricingMethodDoesNotPublishCommercialTiers|ProductWithGradientTemplateDoesNotWarnMissingPricingMethod|PricingMethodWarningDoesNotExemptProductKind|ConfiguredFixedPriceAndCostPlusDoNotWarnMissingPricingMethod|BeanListRequiresExplicitGradientTemplateForCommercialTiers|CostingCalculateAPIRequiresGradientTemplateForCommercialTiers)' -count=1`; `node --test src/lib/bom.test.js src/lib/product-bean-list-split.test.js`
  - Frontend: `node --test src/lib/bom.test.js src/lib/product-bean-list-split.test.js`; `npm run build` in `orderapp-remote/frontend-vue-shell`
  - API/backend: `go test ./internal/domain/costing ./internal/application/costing ./internal/interfaces/http/costing -count=1`
  - Changed verifier: `scripts/verify_kferp.sh changed`
  - Manual/docs: `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`
  - Review/acceptance: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-03-price-warning-bom-drawers.md`
- Deployment: feature branch pushed with `567df568`; fast-forward merged to `develop` and pushed to `origin/develop=567df568c22d8c5b7d7c86d7a1183885185d0fc1`; development stack deployed with `./deploy_orderapp.sh development`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260603214445`.
- Last update: 2026-06-03 Asia/Shanghai
- Notes: RED evidence captured: Go tests failed because new `MissingPricingMethodWarning` did not exist and old生豆/挂耳分支仍豁免；frontend tests failed because warning 仍是文本 chip，BOM 版本/规格袋材映射仍是底部 panel。GREEN evidence: `go test ./internal/domain/costing ./internal/application/costing ./internal/interfaces/http/costing ./internal/interfaces/http/support -count=1` passed; `node --test src/lib/bom.test.js src/lib/product-bean-list-split.test.js` passed; Vue build passed with existing chunk-size warning; `scripts/verify_kferp.sh changed` exited 0. Deploy evidence: Docker build ran `go test ./...`; containers running; unauthenticated GET `/app/` returned 303 to `/app/orders`; authenticated GET `/app/vue-shell` returned 200; requirement API exposes `PR-404-PRICE-WARNING-BOM-DRAWERS`.

### PR-403-BOM-PRICE-INDUSTRY-POLISH
- Branch: codex/bom-price-industry-polish-20260603
- Owner/session: Codex / 2026-06-03
- Status: merged and deployed to development
- Scope: 优化商品价格表缺少计价方式提示；行业字段模板改为左侧列表搜索/状态过滤、右侧编辑；生产 BOM 操作区移到列表和详情共同顶部，列表独立滚动；修复 `Codex测试豆` 这类旧 BOM 有明细但无生产 BOM 绑定导致不能勾选移动分组的问题。
- DEV:
  - DEV-403-PRICE-LIST-PRICING-METHOD-WARNING：把“未配置阶梯价模板”改为“未设置计价方式”，并在提示中写清主菜单路径 `商品与配方 → 商品配置和分类模板 → 商品配置模板 → 计价方式`。
  - DEV-403-INDUSTRY-TEMPLATE-LIST-EDITOR：行业字段模板左侧列表支持搜索模板名和启用/停用/全部过滤，点击模板后在右侧编辑，新建模板也在右侧编辑。
  - DEV-403-BOM-GROUP-ACTION-LAYOUT：生产 BOM 的新建、状态过滤、搜索、分组 Tab 和移动分组卡片放在 BOM 列表与编辑详情共同顶部；BOM 列表保持独立滚动窗口。
  - DEV-403-LEGACY-BOM-BINDING-REPAIR：BOM 列表/详情加载时幂等修复旧 `product_bom` / `product_bom_items` 有数据但缺少 `production_boms` 和商品绑定的记录，使旧 BOM 行可被勾选移动分组。
- Verifier:
  - RED: `go test ./internal/domain/costing -run TestProductWithoutGradientTemplateDoesNotPublishCommercialTiers -count=1`; `go test ./internal/infrastructure/postgres/bom -run TestProductionBomBackfillRepairsLegacyItemsWithoutBindings -count=1`; `node --test src/lib/bom.test.js src/lib/product-bean-list-split.test.js`
  - Frontend: `node --test src/lib/bom.test.js src/lib/product-bean-list-split.test.js`; `npm run build` in `orderapp-remote/frontend-vue-shell`
  - API/backend: `go test ./internal/domain/costing ./internal/infrastructure/postgres/bom ./internal/interfaces/http/bom ./internal/interfaces/http/manufacturing ./internal/interfaces/http/support -count=1`
  - Full backend: `go test ./...` in `orderapp-remote`
  - Changed verifier: `scripts/verify_kferp.sh changed`
  - Manual/docs: `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`
  - Review/acceptance: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-03-bom-price-industry-polish.md`
- Deployment: feature branch pushed with `6ef54131`; fast-forward merged to `develop` and pushed to `origin/develop=6ef5413121796d4b5a732dffa5193ac0c7b2ba23`; development stack deployed with `./deploy_orderapp.sh development`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260603210236`.
- Last update: 2026-06-03 Asia/Shanghai
- Notes: `Codex测试豆` 的根因是旧 BOM 行有 `item_count=1` 和 legacy `product_bom_items`，但 `production_bom_id=0`，前端按新模型禁止移动未绑定生产 BOM 的行。PR-403 不把前端限制放宽，而是在 BOM 读路径修复 legacy 绑定，保证旧 BOM 也进入生产 BOM 配方库后再移动分组。GREEN evidence: frontend target tests passed 22/22; targeted Go packages passed; `go test ./...` passed; Vue build passed with existing chunk-size warning; `scripts/verify_kferp.sh changed` exited 0. Deploy evidence: Docker build ran `go test ./...`; containers running; unauthenticated `/app/` returned 303 to `/app/orders`; authenticated `/app/vue-shell` returned 200; requirement API exposes `PR-403-BOM-PRICE-INDUSTRY-POLISH`; authenticated BOM list API returned `Codex测试豆 production_bom_id=604 version=V001 group=0`.

### PR-402-PRODUCTION-BOM-GROUP-TABS
- Branch: codex/production-bom-group-tabs-20260603
- Owner/session: Codex / 2026-06-03
- Status: merged and deployed to development
- Scope: 生产 BOM 分组去掉默认分组；生产 BOM 页面只保留商品 BOM列表作为主列表，在列表上方展示全部分组、未分类和用户新增分组 Tab，并支持勾选 BOM 批量移动到分组。
- DEV:
  - DEV-402-BOM-GROUP-TABS-UI：移除独立“生产 BOM 档案”列表，把新建、状态过滤、搜索、分组 Tab、批量移动分组和 BOM 名称编辑入口集中到商品 BOM列表。
  - DEV-402-BOM-GROUP-UNCLASSIFIED：后端不再创建默认分组；旧默认分组迁回 `group_id=0` 未分类；删除分组时 BOM 回到未分类。
  - DEV-402-MANUAL-DOCS：更新需求、验收和 BOM 操作手册。
- Verifier:
  - RED: `node --test src/lib/bom.test.js`; `go test ./internal/infrastructure/postgres/bom -run TestProductionBomGroupsArePureUIFoldersWithDeleteAndSort -count=1`
  - Frontend: `node --test src/lib/bom.test.js`; `npm run build` in `orderapp-remote/frontend-vue-shell`
  - API/backend: `go test ./internal/infrastructure/postgres/bom ./internal/interfaces/http/bom ./internal/application/bom -count=1`
  - Full backend: `go test ./...` in `orderapp-remote`
  - Changed verifier: `scripts/verify_kferp.sh changed`
  - Manual: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`
  - Review/acceptance: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-03-production-bom-group-tabs.md`
- Deployment: feature branch pushed with `af9015f4`; merged to `develop` with `88dc3043ba9c0839d3bd7d01ff1c75c4d8c72f4b`; evidence commit `68a00a6ebe997d88c4b5be8e0e899104e8c40dcb`; development stack final-deployed with `./deploy_orderapp.sh development`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260603204052`.
- Last update: 2026-06-03 Asia/Shanghai
- Notes: RED evidence captured: frontend BOM test failed because page still rendered 独立“生产 BOM 档案”、`group-tree` and default group wording; backend repository marker test failed because delete group still moved BOM to default group. GREEN evidence: `node --test src/lib/bom.test.js`, targeted BOM/support Go packages, Vue build, `go test ./...`, and `scripts/verify_kferp.sh changed` passed. Deploy evidence: Vue shell build passed with existing chunk-size warning; Docker build ran `go test ./...` successfully; containers running; unauthenticated `/app/` returned 303 to `/app/orders`; authenticated `/app/vue-shell` returned 200; requirement API exposes `PR-402-PRODUCTION-BOM-GROUP-TABS`; authenticated production BOM groups API returned 200 with default group count 0; authenticated BOM list API returned 200.

### PR-401-PRICE-LIST-MISSING-GRADIENT-WARNING
- Branch: codex/price-list-missing-gradient-warning-20260603
- Owner/session: Codex / 2026-06-03
- Status: merged and deployed to development
- Scope: 商品价格表中，像 `初晓2.5kg装` 这类没有配置阶梯价模板且不会生成商业阶梯价的商品，要显示“未配置阶梯价模板”提示，避免报价卡片静默空白。
- DEV:
  - DEV-401-MISSING-GRADIENT-WARNING：成本引擎为需要商业报价但没有有效阶梯价模板的商品追加 warning；绑定模板商品、生豆直接销售和挂耳商品不误提示。
  - DEV-401-MANUAL-DOCS：更新成本手册、需求、验收和需求管理种子。
- Verifier:
  - RED: `go test ./internal/domain/costing -run 'TestProductWithoutGradientTemplateDoesNotPublishCommercialTiers|TestProductWithGradientTemplateDoesNotWarnMissingGradientTemplate' -count=1`; `go test ./internal/application/costing -run TestBeanListRequiresExplicitGradientTemplateForCommercialTiers -count=1`
  - API/backend: `go test ./internal/domain/costing ./internal/application/costing ./internal/interfaces/http/costing ./internal/interfaces/http/support -count=1`
  - Full backend: `go test ./...` in `orderapp-remote`
  - Changed verifier: `scripts/verify_kferp.sh changed`
  - Manual: `orderapp-remote/docs/OP_MANUAL_COSTING.md`
  - Review/acceptance: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-03-price-list-missing-gradient-warning.md`
- Deployment: feature branch pushed with `61b96cfa`; merged to `develop` with `577e821444d08f4f72878ec9a010d490514be44a`; development stack deployed with `./deploy_orderapp.sh development`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260603201536`.
- Last update: 2026-06-03 Asia/Shanghai
- Notes: RED evidence captured: domain and BeanList service tests failed because no-template products returned empty `warnings`. GREEN evidence: targeted costing/API/support packages passed, `go test ./...` passed, and `scripts/verify_kferp.sh changed` exited 0. Deploy evidence: Vue shell build passed with existing chunk-size warning; Docker build ran `go test ./...` successfully; containers running; unauthenticated `/app/` returned 303 to `/app/orders`; authenticated `/app/vue-shell` returned 200; requirement API exposes `PR-401-PRICE-LIST-MISSING-GRADIENT-WARNING`; live Karen price-list API returned `初晓2.5kg装 tiers 0` and warning `未配置阶梯价模板`.

### PR-400-PRICE-LIST-EXPLICIT-GRADIENT-TIERS
- Branch: codex/price-list-explicit-gradient-tiers-20260603
- Owner/session: Codex / 2026-06-03
- Status: merged and deployed to development
- Scope: 修复商品价格表在商品没有任何明确阶梯价模板时仍由成本引擎或发布保存逻辑自动生成默认 4 档阶梯价的问题；例如“初晓2.5kg装”未绑定阶梯价模板时，商品价格表不应出现阶梯价。
- DEV:
  - DEV-400-COSTING-ENGINE-EXPLICIT-GRADIENT：成本引擎只在 `ProductInput.GradientTemplate` 有效时输出 `CommercialWholesaleTiers`，无模板时保留基础 kg/lb 成本价但不发布商业阶梯。
  - DEV-400-PUBLISH-NO-DEFAULT-TIERS：发布保存 `product_price_tiers` 时只保存结果中的显式商业阶梯价，不再根据 `WholesaleKgPrices/WholesaleLbPrices` 补默认 4 档。
  - DEV-400-MANUAL-DOCS：更新成本手册、需求和验收记录，明确“无明确阶梯价模板 = 不展示/不发布阶梯价”。
- Verifier:
  - RED: `go test ./internal/domain/costing -run TestProductWithoutGradientTemplateDoesNotPublishCommercialTiers -count=1`; `go test ./internal/infrastructure/postgres/costing -run TestCommercialTiersForPublishDoesNotInventDefaultTiers -count=1`
  - API/backend: `go test ./internal/domain/costing ./internal/application/costing ./internal/infrastructure/postgres/costing -count=1`
  - Full backend: `go test ./...` in `orderapp-remote`
  - Changed verifier: `scripts/verify_kferp.sh changed`
  - Manual: `orderapp-remote/docs/OP_MANUAL_COSTING.md`
  - Review/acceptance: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-03-price-list-explicit-gradient-tiers.md`
- Deployment: feature branch pushed with `5e00e073`; merged to `develop` with `9d7d3e5dfcdbd84b574c72ef0d493e291924b432`; development stack deployed with `./deploy_orderapp.sh development`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260603190857`.
- Last update: 2026-06-03 Asia/Shanghai
- Notes: RED evidence captured: engine test failed because `初晓2.5kg装` with no `GradientTemplate` still produced `2包-13包` through `48包+`; repository publish test failed because `commercialTiersForPublish` re-created the same defaults from kg/lb base prices. GREEN evidence: targeted costing/support packages passed, `go test ./...` passed, and `scripts/verify_kferp.sh changed` exited 0. Deploy evidence: Vue build passed with existing chunk-size warning; Docker build ran `go test ./...` successfully; containers running; unauthenticated `/app/` returned 303 to `/app/orders`; authenticated `/app/vue-shell` returned 200; requirement API exposes `PR-400-PRICE-LIST-EXPLICIT-GRADIENT-TIERS`; live read-only price list API for Karen returned `初晓2.5kg装 tiers 0 gradient_template False`.

### PR-399-PRICE-LIST-GRADIENT-SOURCE-FIX
- Branch: codex/price-list-unbound-gradient-fix-20260603
- Owner/session: Codex / 2026-06-03
- Status: merged and deployed to development
- Scope: 修复商品价格表候选把旧分类/父分类阶梯价模板当作商品实际阶梯价来源的问题；商品未绑定商品配置模板/阶梯价模板时，不应仅因归类或分类模板引用而显示阶梯价。
- DEV:
  - DEV-399-PRICE-LIST-GRADIENT-SOURCE：`LoadProductInputs` 只从客户规则、客户规则模板、商品级覆盖和商品配置模板解析实际阶梯价模板，不再从旧产品分类或父分类兜底。
  - DEV-399-MANUAL-DOCS：更新成本手册、需求和验收记录，明确分类模板/分类项引用阶梯价只用于归类口径、默认检查和不一致提示，不参与实际价格计算。
- Verifier:
  - API/backend: `go test ./internal/infrastructure/postgres/costing -run 'TestLoadProductInputsDoesNotFallbackToCategoryGradientTemplates|TestLoadProductInputsResolvesCustomerProductRuleTemplates' -count=1`; `go test ./internal/application/costing ./internal/interfaces/http/costing -count=1`
  - Full backend: `go test ./...` in `orderapp-remote`
  - Changed verifier: `scripts/verify_kferp.sh changed`
  - Manual: `orderapp-remote/docs/OP_MANUAL_COSTING.md`
  - Review/acceptance: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-03-price-list-gradient-source-fix.md`
- Deployment: feature branch pushed; merged to `develop` with `c48919181250f266d842b962f39f9e75473f5c17`; development stack deployed with `./deploy_orderapp.sh development` at `c48919181250f266d842b962f39f9e75473f5c17`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260603143627`.
- Last update: 2026-06-03 Asia/Shanghai
- Notes: RED evidence: `go test ./internal/infrastructure/postgres/costing -run TestLoadProductInputsDoesNotFallbackToCategoryGradientTemplates -count=1` failed because `effective_gradient_template_id` still contained `NULLIF(pc.gradient_template_id,0)`. GREEN evidence on feature branch and merged develop: targeted costing repository/application/http/support tests passed after removing category fallback from actual gradient source; `go test ./...` in `orderapp-remote` passed; `scripts/verify_kferp.sh changed` exited 0. Deploy evidence: Vue build passed with existing chunk-size warning; Docker build ran `go test ./...` successfully; containers running; unauthenticated `/app/` returned 303; authenticated `/vue-shell` and `/app/vue-shell` returned 200; requirement API exposes `PR-399-PRICE-LIST-GRADIENT-SOURCE-FIX`; deployed docs contain `2026-06-03-price-list-gradient-source-fix.md`.

### PR-398-BOM-INDUSTRY-TEMPLATE-REFINE
- Branch: codex/bom-industry-template-refine-20260603
- Owner/session: Codex / 2026-06-03
- Status: merged and deployed to development
- Scope: 生产 BOM 档案支持新建、编辑、失效、复制、启用/失效/全部过滤和名称/编号搜索；行业字段模板去掉行业键、显示名、单位和必填入口，字段键即显示名，文本/下拉用类型右侧输入框维护。
- DEV:
  - DEV-398-PRODUCTION-BOM-CATALOG-CRUD：生产 BOM 页面新增“生产 BOM 档案”管理区，支持新建、编辑、失效、复制失效 BOM、状态过滤和名称/编号搜索。
  - DEV-398-INDUSTRY-TEMPLATE-KEY-ONLY：行业字段模板改为字段键 key-only，文本默认值和下拉选项在类型右侧输入，未传行业键默认 `general`。
  - DEV-398-MANUAL-DOCS：更新需求、验收、商品/生产/成本手册和 acceptance 证据。
- Verifier:
  - Frontend: `node --test orderapp-remote/frontend-vue-shell/src/lib/bom.test.js orderapp-remote/frontend-vue-shell/src/lib/product-bean-list-split.test.js`
  - API/backend: `go test ./internal/infrastructure/postgres/bom ./internal/interfaces/http/bom ./internal/interfaces/http/manufacturing ./internal/interfaces/http/support -count=1`; `go test ./...` in `orderapp-remote`
  - Build: `npm run build` in `orderapp-remote/frontend-vue-shell`
  - Changed verifier: `scripts/verify_kferp.sh changed`
  - Manual: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/OPERATION_MANUALS.md`
  - Review/acceptance: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-03-bom-industry-template-refine.md`
- Deployment: feature branch pushed; merged to `develop` with `fa0e83789e9eca81ea1034fbce9ff3ebfa531b59`; deployment status commit `a684b41365073d11c09de0d3c0e57582b09daa87` pushed to `origin/develop`; development stack deployed with `./deploy_orderapp.sh development` at `a684b41365073d11c09de0d3c0e57582b09daa87`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260603134559`.
- Last update: 2026-06-03 Asia/Shanghai
- Notes: Van requested no browser/manual验收 for current workflow; use code/docs/unit/API/build verification. RED evidence: frontend target tests failed on missing `filterProductionBomCatalog` and old industry field UI markers; manufacturing API test failed because `label` was required; repository RED guard failed until production BOM deactivation checked active product bindings. GREEN evidence: frontend target tests passed 124/124; targeted BOM/manufacturing/support Go API tests passed; repository guard package passed; Vue build passed with existing chunk-size warning; `scripts/verify_kferp.sh changed` exited 0; `go test ./...` passed. Merge-gate evidence on `develop`: frontend target tests passed 124/124; targeted Go packages passed; `go test ./...` passed; Vue build passed with existing chunk-size warning; `scripts/verify_kferp.sh changed` exited 0. Deploy evidence: Docker build ran `go test ./...` successfully; containers running; unauthenticated `/app/` returned 303 to `/app/orders`; authenticated `/app/vue-shell`, `/app/api/product-settings`, `/app/api/production-boms`, and `/app/api/industry-field-templates` returned 200; requirement API exposes `PR-398-BOM-INDUSTRY-TEMPLATE-REFINE`.

### PR-397-PRODUCT-CLASSIFICATION-INDUSTRY-FIELDS
- Branch: codex/product-classification-industry-fields-20260603
- Owner/session: Codex / 2026-06-03
- Status: merged and deployed to development
- Scope: 分类交互拆为增加分类和移动分类两张卡片；客户商品名补齐搜索、启停过滤、批量停用和客户行业字段覆盖；商品价格表 SQL 修复 `classification_template_id` 歧义；分类模板编辑优化；生产 BOM 移到生产管理；行业字段模板改成左列表右编辑、文本/下拉字段。
- DEV:
  - DEV-397-CLASSIFICATION-ACTION-CARDS：商品档案和客户商品名分类工具区拆成两张 action card，分类模板保存/删除在底部，分类项阶梯价/单位模板并排。
  - DEV-397-CUSTOMER-ALIAS-FILTER-BATCH-DISABLE：`GET /api/customer-product-aliases` 支持 `active/q`，新增 `/api/customer-product-aliases/batch-disable`，客户商品名列表共享过滤和批量停用。
  - DEV-397-PRICE-LIST-SQL-CLASSIFICATION：商品价格表候选查询使用 current classification 字段，客户范围优先读取客户商品行业字段覆盖值。
  - DEV-397-INDUSTRY-FIELD-TEMPLATE-SIMPLE-UI：行业字段模板改为左列表右编辑，新增字段只用文本/下拉，下拉预设用逗号；客户商品行业字段保存到覆盖表。
  - DEV-397-PRODUCTION-BOM-MENU：生产 BOM 菜单移到生产管理，route key 保持 `bom`。
  - DEV-397-MANUAL-DOCS：更新需求、验收、商品/成本/生产/履约手册和 acceptance 证据。
- Verifier:
  - Frontend: `node --test orderapp-remote/frontend-vue-shell/src/lib/product-settings.test.js orderapp-remote/frontend-vue-shell/src/lib/product-bean-list-split.test.js orderapp-remote/frontend-vue-shell/src/lib/menu-ia.test.js`
  - API/backend: `go test ./internal/interfaces/http/catalog ./internal/infrastructure/postgres/catalog ./internal/infrastructure/postgres/costing ./internal/interfaces/http/manufacturing ./internal/interfaces/http/support -count=1`; `go test ./...` in `orderapp-remote`
  - Build: `npm run build` in `orderapp-remote/frontend-vue-shell`
  - Changed verifier: `scripts/verify_kferp.sh changed`
  - Manual: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md`; `orderapp-remote/docs/OPERATION_MANUALS.md`
  - Review/acceptance: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-03-product-classification-industry-fields.md`
- Deployment: feature branch pushed; merged to `develop` with `fa0b3241d3edda505fe77e0e1602513fd4d58701`; full Go test fake fix merged with `ba0da7e4011170efd67e5d9651060a93d1cfa13a`; development stack deployed with `./deploy_orderapp.sh development`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260603012742`.
- Last update: 2026-06-03 Asia/Shanghai
- Notes: Van requested no browser/manual验收; use code/docs/unit/API/build verification only. Evidence: frontend target tests passed 130/130; targeted catalog/costing/manufacturing/support Go tests passed; `go test ./...` passed locally and inside Docker build; Vue build passed with existing chunk-size warning; `scripts/verify_kferp.sh changed` exited 0. Smoke: containers running; unauthenticated `/app/` returned 303 to `/app/orders`; authenticated `/app/vue-shell`, `/app/api/product-settings`, and `/app/api/customer-product-aliases?active=all&q=` returned 200; requirement API exposes `PR-397-PRODUCT-CLASSIFICATION-INDUSTRY-FIELDS`.

### PR-396-PRODUCT-CLASSIFICATION-COPY-FIXES
- Branch: codex/product-classification-copy-fixes-20260602
- Owner/session: Codex / 2026-06-02
- Status: merged and deployed to development
- Scope: 商品档案复制改为真正复制商品档案配置；下线历史 SKU 复制入口/API；商品档案和客户商品名分类交互改为“增加分类 / 移动到分类 / 移动到子类”；客户商品编号由系统生成；商品价格表候选按当前分类 assignment 生成。
- DEV:
  - DEV-396-PRODUCT-COPY：新增 `POST /api/product-settings/products/:id/copy`，复制商品基础信息、商品配置模板、生产配置、生产 BOM 绑定、生产配置字段和价格阶梯，并写操作日志。
  - DEV-396-LEGACY-SKU-COPY-REMOVAL：删除历史 SKU 复制前端入口、服务层/仓储旧路径和旧路由，旧 HTTP 路由不可用。
  - DEV-396-CLASSIFICATION-UX：商品档案和客户商品名固定未分类 Tab，`增加分类` 启用模板，移动归类直接覆盖旧归类，当前子类重复移动置灰。
  - DEV-396-CUSTOMER-ALIAS-CODE：客户商品名单个/批量新增不提交客户商品编号，后端自动生成编号。
  - DEV-396-PRICE-LIST-CLASSIFICATION：商品价格表候选从商品/客户商品当前分类 assignment 读取，未归类为“其他”。
  - DEV-396-MANUAL-DOCS：更新需求、验收、商品/成本/履约手册和 acceptance 证据。
- Verifier:
  - Frontend: `node --test orderapp-remote/frontend-vue-shell/src/lib/product-settings.test.js orderapp-remote/frontend-vue-shell/src/lib/product-bean-list-split.test.js`
  - API/backend: `go test ./internal/application/catalog ./internal/interfaces/http/catalog ./internal/infrastructure/postgres/catalog ./internal/application/bom ./internal/interfaces/http/bom ./internal/infrastructure/postgres/bom ./internal/domain/costing ./internal/infrastructure/postgres/costing ./internal/interfaces/http/costing ./internal/interfaces/http/support`
  - Build: `npm run build` in `orderapp-remote/frontend-vue-shell`
  - Changed verifier: `scripts/verify_kferp.sh changed`
  - Manual: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md`
  - Review/acceptance: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-02-product-classification-copy-fixes.md`
- Deployment: feature branch pushed; merged to `develop` with `679bdfffb30a5925152814221401f2d07c105f82`; PR/DEV req_store evidence commit `27b281f0a0f499984edd71bcc867d45051c8bf83` pushed to `origin/develop`; development stack deployed with `./deploy_orderapp.sh development`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260603001306`.
- Last update: 2026-06-03 Asia/Shanghai
- Notes: Van requested no browser/manual验收; use code/docs/unit/API/build verification. Feature-branch and merge-gate evidence: frontend target tests passed 110/110; targeted catalog/bom/costing/support Go tests passed; Vue build passed with existing chunk-size warning; `scripts/verify_kferp.sh changed` exited 0. Deploy evidence: Docker build ran `go test ./...` and succeeded; containers running; unauthenticated `/app/` returned 303 to `/app/orders`; authenticated `/app/vue-shell` returned 200; authenticated `/app/api/product-settings` returned 200; requirement API exposes `PR-396-PRODUCT-CLASSIFICATION-COPY-FIXES`.

### PR-395-PRODUCT-PRICE-CLASSIFICATION
- Branch: codex/product-price-classification-20260602
- Owner/session: Codex / 2026-06-02
- Status: merged and deployed to development
- Scope: 商品配置模板更名为“商品配置和分类模板”；阶梯价模板、单位模板拆成商品与配方独立菜单；产品价格表更名为商品价格表；商品档案和客户商品名单归类；分类模板/分类项可引用阶梯价模板和单位模板；商品价格表类型来自当前归类分类模板，未归类为“其他”。
- DEV:
  - DEV-395-MENU-PAGES：调整商品与配方菜单、App sectionMode 和 ProductSettingsView 页面呈现。
  - DEV-395-CLASSIFICATION-TEMPLATE-REFS：分类模板/分类项新增阶梯价模板、单位模板引用字段/API/schema/repository。
  - DEV-395-SINGLE-CLASSIFICATION：商品档案和客户商品名保存归类时前后端拒绝重复归类，全部 Tab 展示当前归类。
  - DEV-395-CUSTOMER-ALIAS-CLEANUP：客户商品名列表删除无效编辑和生产/BOM 操作，保留停用。
  - DEV-395-PRODUCT-PRICE-LIST：商品价格表使用 classification 字段优先，发布快照保存分类模板/分类项字段，旧 product_type 字段兼容。
  - DEV-395-MANUAL-DOCS：更新商品、成本、履约手册、需求和验收文档。
- Verifier:
  - Frontend: `node --test src/lib/product-settings.test.js src/lib/costing-bean-list-version-ui.test.js src/lib/menu-ia.test.js`
  - API/backend: `go test ./internal/interfaces/http/catalog ./internal/application/catalog ./internal/infrastructure/postgres/catalog ./internal/interfaces/http/costing ./internal/application/costing ./internal/infrastructure/postgres/costing -count=1`
  - Build: `npm run build` in `orderapp-remote/frontend-vue-shell`
  - Changed verifier: `scripts/verify_kferp.sh changed`
  - Manual: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md`; `orderapp-remote/docs/OPERATION_MANUALS.md`
  - Review/acceptance: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-02-product-price-classification.md`
- Deployment: feature branch pushed; merged to `develop` with `e70131af2fcb4b8f578d7ba0706618576939d165`; support marker fix `cff0021b957ce6df1cbf1d20db6639dca57d067b` pushed to `origin/develop`; development stack deployed with `./deploy_orderapp.sh development`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260602224205`.
- Last update: 2026-06-02 22:45 Asia/Shanghai
- Notes: Van requested no browser/manual验收 for this round; use code/docs/unit/API/build verification only. Local and merge-gate evidence: frontend target tests passed 124/124; targeted catalog/costing Go tests passed; Vue build passed with existing chunk-size warning; `scripts/verify_kferp.sh changed` exited 0. Deploy evidence: Docker build ran `go test ./...` and succeeded after support marker tests were updated to the PR-395 terminology; containers running; unauthenticated `/app/` returned 303 to `/app/orders`; authenticated `/app/vue-shell` returned 200; authenticated `/app/api/product-settings` returned 200; deployed docs contain `PR-395-PRODUCT-PRICE-CLASSIFICATION`.

### PR-394-PRODUCT-CLASSIFICATION-VIEW-TABS
- Branch: codex/product-classification-view-tabs-20260602
- Owner/session: Codex / 2026-06-02
- Status: merged and deployed to development
- Scope: 商品档案和客户商品名不再直接引用分类模板；分类模板作为列表页面启用的分类视图，一个模板一个 Tab。分类模板页面只维护分类结构；商品档案页和客户商品名页分别启用模板、按分类分组展示、用列表勾选做对象归类。客户商品名层删除生产/BOM 操作入口；生产 BOM 返回商品档案配置改为公共临时返回导航。
- DEV:
  - DEV-394-CLASSIFICATION-USAGE-API：新增商品档案/客户商品名分类模板启用 API，保留旧字段兼容，新写入不再把模板挂到对象本身。
  - DEV-394-PRODUCT-CLASSIFICATION-TABS：商品档案页使用“启用模板 Tab + 分类分组 + 勾选归类”，创建和配置抽屉不再选择分类模板或旧产品类型/子类型。
  - DEV-394-ALIAS-CLASSIFICATION-TABS：客户商品名页使用客户级启用模板 Tab，单个/批量新增不选模板，删除展示分类和生产/BOM 操作。
  - DEV-394-CLASSIFICATION-TEMPLATE-STRUCTURE：分类模板页只维护模板和分类项结构，不再配置客户和对象归类。
  - DEV-394-TRANSIENT-RETURN-NAV-DOCS：生产 BOM 返回商品档案配置使用前端内存态公共返回导航，刷新后消失，并更新手册/需求/验收文档。
- Verifier:
  - Frontend: `node --test src/lib/product-settings.test.js src/lib/bom.test.js src/lib/view-routing.test.js`
  - API/backend: `go test ./internal/application/catalog ./internal/infrastructure/postgres/catalog ./internal/interfaces/http/catalog ./internal/interfaces/http/support -count=1`
  - Build: `npm run build` in `orderapp-remote/frontend-vue-shell`
  - Changed verifier: `scripts/verify_kferp.sh changed`
  - Manual: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`
  - Review/acceptance: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-02-product-classification-view-tabs.md`
- Deployment: feature branch pushed; merged to `develop` with `c6351ffabcf510cf2c2d0311846ac800269220f6`; status evidence commit `95a6d530cc39c21ca03dfcb5f76c0b1f912b8415` pushed to `origin/develop`; development stack deployed with `./deploy_orderapp.sh development` at `95a6d530cc39c21ca03dfcb5f76c0b1f912b8415`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260602184905`.
- Last update: 2026-06-02 Asia/Shanghai
- Notes: Van requested no browser/manual验收; use code/docs/unit/API/build verification. RED evidence: frontend tests initially failed on missing classification template usage helpers, page-level tabs and BOM return navigation; catalog API tests initially failed because batch customer aliases still accepted `classification_template_id`, classification templates retained customer ownership, and product/customer classification-template usage APIs were missing; support marker tests caught stale PR-393 wording. GREEN evidence before merge and on merged `develop`: `node --test src/lib/product-settings.test.js src/lib/bom.test.js src/lib/view-routing.test.js` passed 110/110; `go test ./internal/application/catalog ./internal/infrastructure/postgres/catalog ./internal/interfaces/http/catalog ./internal/interfaces/http/support -count=1` passed; `npm run build` in Vue shell passed with existing chunk-size warning; `scripts/verify_kferp.sh changed` exited 0. Deploy evidence: Docker build ran `go test ./...` and succeeded; containers `erp_orderapp`, `erp_caddy`, `erp_postgres`, `erp_docconvert` running; unauthenticated `GET /app/` returned `303`; authenticated `GET /app/vue-shell` returned `200`; authenticated `/app/api/product-settings` and `/app/api/product-classification-template-usages/products` returned `200`; deployed source/dist contain `PR-394-PRODUCT-CLASSIFICATION-VIEW-TABS` and product classification usage markers. Initial deploy was temporarily blocked by SSH closing before banner, then recovered and succeeded.

### PR-393-PRODUCT-CLASSIFICATION-TEMPLATES
- Branch: codex/product-classification-template-drawers-20260602
- Owner/session: Codex / 2026-06-02
- Status: merged and deployed to development
- Scope: 商品分类从商品档案表单里的直接分类下拉和旧拖拽分类树，收敛为“分类模板 + 配置分类抽屉”。商品档案和客户商品名只保存 `classification_template_id`；分类项和商品/客户商品名归属在可叠加、可收起的分类配置抽屉中维护。客户商品名批量添加商品档案时可选择分类模板，不选则默认复制/复用来源商品档案分类模板到客户侧并按同名分类映射。行业字段只能来自行业字段模板定义；生产 BOM 支持返回商品档案配置。
- DEV:
  - DEV-393-CLASSIFICATION-SCHEMA-API：新增分类模板、分类项、商品档案归属和客户商品名归属表/API，扩展商品档案和客户商品名 `classification_template_id`，写操作日志。
  - DEV-393-PRODUCT-ALIAS-CLASSIFICATION：客户商品名单个/批量创建支持分类模板；批量不选时复制/复用来源模板并映射同名分类。
  - DEV-393-DRAWER-STACK-BOM-RETURN：商品档案配置和分类配置支持多层抽屉、收起/展开/关闭；生产 BOM 页面提供“返回商品档案配置”。
  - DEV-393-INDUSTRY-FIELD-TEMPLATE-LOCK：商品生产配置字段保存必须来自行业字段模板，不允许商品档案里临时新增/删除字段定义。
  - DEV-393-MANUAL-DOCS：更新需求、验收、商品/BOM/成本/生产/履约手册。
- Verifier:
  - Frontend: `node --test src/lib/product-settings.test.js src/lib/bom.test.js`
  - API/backend: `go test ./internal/application/catalog ./internal/infrastructure/postgres/catalog ./internal/interfaces/http/catalog ./internal/interfaces/http/support -count=1`
  - Build: `npm run build` in `orderapp-remote/frontend-vue-shell`
  - Changed verifier: `scripts/verify_kferp.sh changed`
  - Manual: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md`
  - Review/acceptance: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-02-product-classification-template-drawers.md`
- Deployment: feature branch pushed; merged to `develop` with `e7d10ef3f49c98b126a55c991c51ca6e7ce40f94`; development stack deployed with `./deploy_orderapp.sh development`. Backup from first deployment: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260602130506`.
- Last update: 2026-06-02 Asia/Shanghai
- Notes: Van requested no browser/manual验收 for this round; use code/docs/unit/API/build verification only. RED evidence: frontend/support tests initially failed on missing classification template drawer/API markers and stale industry-field add behavior. GREEN evidence before merge: `node --test src/lib/product-settings.test.js src/lib/bom.test.js` passed 102/102; `go test ./internal/application/catalog ./internal/infrastructure/postgres/catalog ./internal/interfaces/http/catalog ./internal/interfaces/http/support -count=1` passed; `npm run build` in Vue shell passed with existing chunk-size warning; `scripts/verify_kferp.sh changed` exited 0. Merge-gate evidence after `origin/develop` merge: frontend target passed 102/102; targeted Go packages passed; Vue build passed with existing chunk-size warning; `scripts/verify_kferp.sh changed` and `scripts/verify_kferp.sh backend` exited 0. Deploy evidence: Docker build ran `go test ./...` and succeeded; containers running; unauthenticated `/app/` returned 303 to `/app/orders`; authenticated `/app/vue-shell` returned 200; authenticated `/app/api/product-settings` and `/app/api/product-classification-templates` returned 200; requirement API exposes `PR-393-PRODUCT-CLASSIFICATION-TEMPLATES`; server source contains `classification-config-drawer`.

### PR-392-PRODUCT-CONFIG-ENTRY-TEMPLATE-ALIAS
- Branch: codex/product-config-entry-template-alias-20260602
- Owner/session: Codex / 2026-06-02
- Status: merged and deployed to development
- Scope: 商品档案列表以商品名作为唯一商品档案配置入口；商品档案配置抽屉维护基础信息、商品配置模板、生产 BOM、工艺路线、预期损耗率、行业字段模板和值，并以内页跳转维护当前 BOM 明细。商品配置模板由商品档案引用，分类只负责归类；客户商品名支持批量从商品档案创建；生产 BOM 跳转不刷新左侧菜单。
- DEV:
  - DEV-392-PRODUCT-ARCHIVE-CONFIG-DRAWER：商品档案列表删除生产配置/更换生产 BOM/维护 BOM/BOM 重复按钮，点击商品名打开商品档案配置抽屉。
  - DEV-392-PRODUCT-TEMPLATE-OWNERSHIP：新增 `products.product_config_template_id`，商品创建、商品基础信息、成本/价格/生产读取优先商品档案模板，旧分类模板 legacy fallback。
  - DEV-392-INDUSTRY-FIELDS-IN-PRODUCT-CONFIG：商品生产配置保存 `industry_field_template_id` 和字段快照，行业字段模板在商品档案配置抽屉中以普通表单使用。
  - DEV-392-CUSTOMER-ALIAS-BATCH：新增 `/api/customer-product-aliases/batch` 和客户商品名批量添加抽屉，重复绑定跳过并写操作日志。
  - DEV-392-SPA-BOM-NAV-DOCS：生产 BOM 明细入口使用 `kferp:navigate-view` SPA 导航，更新手册、需求和验收文档。
- Verifier:
  - Frontend: `node --test src/lib/product-settings.test.js src/lib/view-routing.test.js`
  - API/backend: `go test ./internal/application/catalog ./internal/interfaces/http/catalog ./internal/infrastructure/postgres/catalog ./internal/infrastructure/postgres/costing ./internal/infrastructure/postgres/sales ./internal/infrastructure/postgres/production ./internal/interfaces/http/support -count=1`
  - Build: `npm run build` in `orderapp-remote/frontend-vue-shell`
  - Changed verifier: `scripts/verify_kferp.sh changed`
  - Manual: `orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`; `orderapp-remote/docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md`
  - Review/acceptance: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/acceptance/2026-06-02-product-config-entry-template-alias.md`
- Deployment: feature branch pushed, merged to `develop` with `fffe159ec3315937cdb5577481c6676bacb85f07`, pushed to `origin/develop`, and deployed to development with `./deploy_orderapp.sh`. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260602110207`.
- Last update: 2026-06-02 11:05 Asia/Shanghai
- Notes: Van requested no browser/manual验收 for this round; use code/docs/unit/API/build verification only. RED evidence captured in acceptance doc: frontend tests initially failed on missing batch alias payload/product-name config entry/SPA BOM jump; catalog API tests initially failed on missing batch alias and product/industry field contracts. GREEN evidence before merge: `node --test src/lib/product-settings.test.js src/lib/view-routing.test.js` passed 100/100; targeted catalog/costing/sales/production/support Go tests passed; `npm run build` passed with existing Vite chunk-size warning; `scripts/verify_kferp.sh changed` exited 0. Merge-gate evidence on `develop`: frontend target tests passed 100/100; targeted Go/API packages passed; `scripts/verify_kferp.sh changed` passed; `scripts/verify_kferp.sh backend` passed; Vue build passed with existing chunk-size warning. Deploy evidence: Docker build ran `go test ./...` and succeeded; containers `erp_orderapp`, `erp_caddy`, `erp_postgres`, `erp_docconvert` running; unauthenticated `GET /app/` returned `303` to `/app/orders`; authenticated `GET /app/vue-shell` returned `200`; authenticated `GET /app/api/product-settings` returned `200` and includes `product_config_template_id`; requirement API exposes `PR-392-PRODUCT-CONFIG-ENTRY-TEMPLATE-ALIAS`; server source contains `批量添加商品档案`.

### PR-391-PRODUCT-PRODUCTION-CONFIG-UI-FIX
- Branch: codex/product-production-config-ui-fix-20260601
- Owner/session: Codex / 2026-06-01
- Status: merged and deployed to development
- Scope: 修复 PR-390 后商品档案页看不到“商品生产配置”可编辑入口的问题。商品行新增“生产配置”按钮，抽屉中可维护生产 BOM、BOM 已发布版本、工艺路线、预期损耗率和产品信息字段；产品信息字段用普通表单行维护，不要求用户写 JSON。
- DEV:
  - DEV-391-VUE-PRODUCTION-CONFIG-DRAWER：商品档案列表新增“生产配置”入口和抽屉，保存到 `/api/product-production-configs/:product_id`。
  - DEV-391-PROCESS-ROUTE-OPTIONS：抽屉加载 `/api/process-routes?status=published` 作为工艺路线选项。
  - DEV-391-LANGUAGE-CLEANUP：更换生产 BOM 抽屉不再展示“兼容产出因子/预期产出率”。
  - DEV-391-MANUAL-DOCS：更新商品/BOM/成本手册，明确商品档案 → 生产配置的操作位置。
- Verifier:
  - Unit/frontend: node --test src/lib/menu-ia.test.js src/lib/product-settings.test.js src/lib/bom.test.js src/lib/product-bean-list-split.test.js
  - API/backend: go test ./internal/interfaces/http/catalog ./internal/application/catalog -count=1
  - Frontend/build: npm run build in orderapp-remote/frontend-vue-shell
  - Changed verifier: scripts/verify_kferp.sh changed
  - Manual: orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md; orderapp-remote/docs/OP_MANUAL_COSTING.md
- Deployment: feature branch pushed, merged to `develop` with `acb9331921f6dea84ed758d1ead738016a715c76`, followed by doc marker fix `a7a15156e9ce3e410d6881f64dd7e09a243f89f9`, and deployed to development. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260601234922`.
- Last update: 2026-06-01 23:53 Asia/Shanghai
- Notes: RED evidence: `node --test src/lib/product-settings.test.js` initially failed because `openProductProductionConfig(row)` and the drawer save/field controls were absent. GREEN evidence: targeted frontend tests passed 118/118; Vue build passed with existing chunk-size warning; changed verifier exited 0; catalog Go API/application tests passed. Deploy evidence: Docker build ran `go test ./...`; containers running; unauthenticated `/app/` returned `303` to `/app/orders`; BasicAuth `/app/vue-shell/` returned `200`; BasicAuth `/app/api/product-production-configs` and `/app/api/process-routes` returned `200`; deployed source contains `保存商品生产配置`. One deploy attempt failed before restart because the first handoff removed historical PR-374/PR-389 doc markers used by support tests; markers were restored and build passed. A second attempt hit transient Docker registry TLS timeout for `golang:1.22-alpine`; manual retry of compose build succeeded.

### PR-390-PRODUCT-PRODUCTION-CONFIG-OVERHAUL
- Branch: codex/product-production-config-overhaul-20260531
- Owner/session: Codex / 2026-05-31
- Status: merged and deployed to development
- Scope: 一次性把商品/BOM/工艺/价格/生产口径改为“BOM 只做配方库；商品档案承载生产配置和商品分类；客户商品名独立维护销售展示；商品配置模板独立维护模板规则；工艺路线只管工序；预期产出率下线，系统主口径改为预期损耗率”。
- DEV:
  - DEV-390-SCHEMA-BACKFILL：新增商品生产配置、生产配置字段和工艺路线结构，回填旧 BOM 绑定、yield_rate 和特殊属性。
  - DEV-390-API-SERVICE：新增商品生产配置和工艺路线 API，调整 BOM 分组增删改名排序，成本/价格表/录单/生产计划/工单改读商品生产配置。
  - DEV-390-VUE-PRODUCT-PAGES：拆分商品档案、客户商品名、商品配置模板页面入口，商品档案右侧承载生产配置和商品分类。
  - DEV-390-VUE-BOM-LIBRARY：生产 BOM 页面改为分组树，BOM 详情只维护版本和配方明细，下线特殊属性、预期损耗、预期产出率。
  - DEV-390-SNAPSHOT-COMPAT：价格表、订单行和工单冻结商品生产配置快照，历史数据继续 legacy fallback。
  - DEV-390-MANUAL-DOCS：更新需求、验收、操作手册和活动需求记录。
- Verifier:
  - Unit/API/backend: targeted Go tests for catalog, bom, costing, sales, production, support packages; final go test ./...
  - Frontend: targeted node tests for menu, product pages, BOM, price/order display helpers.
  - Build: npm --prefix orderapp-remote/frontend-vue-shell run build.
  - Changed verifier: scripts/verify_kferp.sh changed.
  - Manual: orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md; orderapp-remote/docs/OP_MANUAL_COSTING.md; orderapp-remote/docs/OP_MANUAL_PRODUCTION.md; orderapp-remote/docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md; orderapp-remote/docs/OPERATION_MANUALS.md.
  - Review/acceptance: REQUIREMENTS.md; ACCEPTANCE_TESTS.md; orderapp-remote/docs/REQUIREMENTS.md; orderapp-remote/docs/ACCEPTANCE_TESTS.md; orderapp-remote/docs/acceptance/2026-05-31-product-production-config-overhaul.md.
- Deployment: merged to `develop` with `e0072e59641a6f81da101f3a01206acb27a8e3d6` and deployed to development. Backup: `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260601000753`.
- Last update: 2026-06-01 00:18 Asia/Shanghai
- Notes: Van requested no browser/manual验收 for this round; use code/docs/unit/API/build verification only. RED evidence: frontend targeted tests initially failed on missing split pages/BOM tree/product production config markers and later caught stale `special_attrs_json` payload assertions; backend targeted tests initially failed on missing product production config, process route, BOM group delete/sort and snapshot fields. Final local verification passed: `node --test src/lib/menu-ia.test.js src/lib/bom.test.js src/lib/product-settings.test.js src/lib/product-bean-list-split.test.js src/lib/workspace-mode.test.js src/lib/customer-management-source.test.js`; `go test ./...`; `npm run build` in `orderapp-remote/frontend-vue-shell` (existing chunk-size warning only); `scripts/verify_kferp.sh changed`.

### PR-389-BOM-GROUP-SPECIAL-ATTRS
- Branch: codex/bom-version-special-attrs-20260531
- Owner/session: Codex / 2026-05-31
- Status: merged and deployed to development
- Scope: BOM 分组补齐维护入口；特殊属性从 SKU/商品配置模板迁入生产 BOM 版本。生产 BOM 版本携带配方明细、预期损耗率、特殊属性字段和值；SKU 管理不再编辑特殊属性；价格表、成本、生产计划和工单优先读取绑定 BOM 版本特殊属性，旧 SKU 字段仅作兼容 fallback。
- DEV:
  - DEV-389-BOM-GROUP-CRUD：扩展 BOM 分组查询/编辑/停用 API、操作日志和 Vue 分组管理入口。
  - DEV-389-BOM-VERSION-SPECIAL-ATTRS：扩展 production_bom_versions schema/service/API，草稿可编辑特殊属性，已发布只读。
  - DEV-389-MIGRATION-BACKFILL：旧 SKU 特殊属性迁入 BOM 版本；同一 BOM 版本属性冲突时自动复制 BOM/版本并重新绑定商品。
  - DEV-389-COST-PRODUCTION-INTEGRATION：价格表/成本/生产/工单优先读取 BOM 版本特殊属性，fallback 旧 SKU 字段。
  - DEV-389-VUE-UI：SKU 管理移除特殊属性编辑，商品配置模板移除特殊属性定义，BOM 页面增加分组管理和版本特殊属性区。
  - DEV-389-MANUAL-DOCS：更新需求、验收和操作手册。
- Verifier:
  - Unit/API/backend: go test ./... plus targeted BOM/catalog/costing/production/support packages.
  - Frontend: node --test src/lib/bom.test.js src/lib/product-settings.test.js and targeted helpers.
  - Build: npm --prefix orderapp-remote/frontend-vue-shell run build.
  - Changed verifier: scripts/verify_kferp.sh changed.
  - Manual: orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md; orderapp-remote/docs/OP_MANUAL_COSTING.md; orderapp-remote/docs/OP_MANUAL_PRODUCTION.md; orderapp-remote/docs/OPERATION_MANUALS.md.
  - Review/acceptance: orderapp-remote/docs/REQUIREMENTS.md; orderapp-remote/docs/ACCEPTANCE_TESTS.md; orderapp-remote/docs/acceptance/2026-05-31-bom-version-special-attrs.md.
- Deployment: merged to `develop` with `52e824892770f73b8f68b1bcdf2a8f1fdd3e9643` and deployed to development via `./deploy_orderapp.sh`.
- Last update: 2026-05-31 21:19 Asia/Shanghai; RED tests were added before implementation. Final local verification passed: `go test ./...`; `node --test src/lib/bom.test.js src/lib/product-settings.test.js`; `npm run build` in `orderapp-remote/frontend-vue-shell`; `scripts/verify_kferp.sh changed`. Docker build also ran `go test ./...` during deployment.
- Deploy evidence: backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260531211432`; containers running; `/app/` GET returned `303` to `/app/orders`; authenticated `/app/vue-shell/` returned `200`; authenticated `/app/api/production-bom-groups?include_inactive=1` returned `200` with default group data; requirement API includes `PR-389-BOM-GROUP-SPECIAL-ATTRS`.
- Notes: `scripts/reserve_req_id.sh` returned PR-389; entry seeded manually. Van requested no browser/manual验收 for this round to save tokens.

### PR-388-PRODUCTION-BOM-LIBRARY
- Branch: codex/production-bom-library-20260531
- Owner/session: Codex / 2026-05-31
- Status: merged and deployed to development
- Scope: 把“商品内嵌 BOM + 继承/锁定/派生来源”收敛为独立生产 BOM 配方库、BOM 分组、BOM 版本和商品档案默认生产 BOM 版本绑定。客户商品名不产生 BOM；多个商品档案可复用同一个 BOM 版本；商品绑定旧版本只提示非最新版，不再叫锁定版本。
- DEV:
  - DEV-388-SCHEMA-SERVICE-API：新增生产 BOM 分组、BOM、版本、版本明细和商品绑定表，补服务/API/操作日志。
  - DEV-388-LEGACY-BACKFILL：旧 `owned/derived_owned/inherit_current/inherit_version` 兼容回填到商品生产 BOM 绑定，不回改历史业务数据。
  - DEV-388-VUE-BOM-LIBRARY：BOM 页面改为生产 BOM 配方库和分组/版本口径，下线继承/锁定/派生文案。
  - DEV-388-PRODUCT-BINDING：商品管理展示生产 BOM 编号、版本号和非最新版提示，提供更换生产 BOM 入口。
  - DEV-388-COST-PRODUCTION-INTEGRATION：成本核算、产品价格表、生产计划、物料需求和工单优先读取绑定 BOM 版本。
  - DEV-388-MANUAL-DOCS：更新需求、验收和操作手册。
- Verifier:
  - Unit/frontend: node --test src/lib/bom.test.js src/lib/product-settings.test.js
  - API/backend: go test ./internal/interfaces/http/catalog ./internal/interfaces/http/bom ./internal/interfaces/http/support ./internal/infrastructure/postgres/catalog ./internal/infrastructure/postgres/bom ./internal/infrastructure/postgres/production ./internal/infrastructure/postgres/costing -count=1
  - Frontend/build: npm --prefix orderapp-remote/frontend-vue-shell run build
  - Changed verifier: scripts/verify_kferp.sh changed
  - Manual: orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md; orderapp-remote/docs/OP_MANUAL_COSTING.md; orderapp-remote/docs/OP_MANUAL_PRODUCTION.md; orderapp-remote/docs/OPERATION_MANUALS.md
  - Review/acceptance: orderapp-remote/docs/REQUIREMENTS.md; orderapp-remote/docs/ACCEPTANCE_TESTS.md; orderapp-remote/docs/acceptance/2026-05-31-production-bom-library.md
- Deployment: merged to `develop` with `a6418c6958cb9a8862b2a59dfaeb9a3e0dbc9605`; follow-up test fake fix `36eeb93596185c3b85f7087e6e1ef0d4573d60e7` deployed to development via `./deploy_orderapp.sh development`.
- Last update: 2026-05-31 Asia/Shanghai; targeted Go, frontend node tests, Vue build, changed verifier, local `go test ./...`, Docker build `go test ./...`, and development smoke passed.
- Deploy evidence: backup `root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260531201304`; containers running; `/app/` GET returned 303; authenticated `/app/vue-shell/` returned 200; `/app/api/production-bom-groups` returned 200; requirement API includes `PR-388-PRODUCTION-BOM-LIBRARY`.
- Notes: `scripts/reserve_req_id.sh` returned PR-388; `--claim production-bom-library` hit the known awk multiline bug, so this entry was seeded manually.

### PR-387-VIEW-CONTEXT
- Branch: codex/view-context-20260531
- Owner/session: Codex / 2026-05-31
- Status: deployed
- Scope: 把“工厂总览 / 客户账户”升级为统一“视图上下文”。顶部显示当前视图并支持工厂、客户、订单和外部客户固定视图；视图只负责菜单呈现、默认过滤、URL 保留和跨页面参数传递，不替代后端权限。结合 PR-386 商品模型，客户视图使用客户商品名，执行侧仍使用商品档案、生产 BOM 和价格表快照。
- DEV:
  - DEV-387-PHASE1-FRONTEND-CONTEXT：新增 Vue/Vite `view-context` 抽象，兼容旧 `workspace=customer&customer_id=...` URL 和旧 workspace-mode API。
  - DEV-387-PHASE2-PAGE-ADAPTERS：商品管理、产品价格表、BOM、录单、订单列表、仓库库存、费用管理接入客户/订单上下文。
  - DEV-387-PHASE3-OPTIONS-API：新增视图上下文客户/订单选项 API，并复用客户/订单权限边界。
  - DEV-387-PHASE4-PRESET-CRUD：新增保存视图表和 CRUD API，保存/修改/停用写操作日志。
  - DEV-387-PHASE5-MANUAL-ACCEPTANCE-DEPLOY：更新手册、验收文档，合入 develop 并部署 development stack。
- Verifier:
  - Unit/frontend: node --test src/lib/view-context.test.js src/lib/workspace-mode.test.js and targeted page tests touched by adapters.
  - API/backend: go test ./internal/interfaces/http/support -run 'TestViewContext' -count=1 plus targeted affected packages.
  - Frontend/build: npm --prefix orderapp-remote/frontend-vue-shell run build.
  - Changed verifier: scripts/verify_kferp.sh changed.
  - Manual: orderapp-remote/docs/OP_MANUAL_WORKSPACE_MODE.md; orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md; orderapp-remote/docs/OP_MANUAL_COSTING.md; orderapp-remote/docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md; orderapp-remote/docs/OP_MANUAL_PRODUCTION.md; orderapp-remote/docs/OPERATION_MANUALS.md.
  - Review/acceptance: orderapp-remote/docs/REQUIREMENTS.md; orderapp-remote/docs/ACCEPTANCE_TESTS.md; orderapp-remote/docs/acceptance/2026-05-31-view-context.md.
- Deployment: development deployed at origin/develop 4f4e2c87a960779ca7fda4f58c56e41f6851dd67; backup root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260531160343.
- Last update: 2026-05-31 16:10 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh --claim view-context` hit the known awk multiline bug; `scripts/reserve_req_id.sh` returned PR-387 and this entry was seeded manually. Final evidence before merge: `scripts/verify_kferp.sh changed` exited 0; frontend target `node --test src/lib/view-context.test.js src/lib/workspace-mode.test.js src/lib/operation-manuals.test.js src/lib/menu-ia.test.js` passed 28/28; API/backend `go test ./internal/interfaces/http/support ./internal/interfaces/http/sales -count=1` passed; `npm run build` passed with existing chunk-size warning. Merge/deploy evidence: feature branch pushed, local develop merge commit 4f4e2c87 pushed, deploy script rebuilt image and ran Docker build `go test ./...`; containers running, authenticated `/vue-shell/` returned 200, `/api/view-context/options?type=customer&limit=3` returned 200, PR-387 marker found in requirement API. Van explicitly stopped browser/manual验收 to save tokens; temporary smoke login session was removed.

### PR-386-PRODUCT-MODEL-OVERHAUL
- Branch: codex/product-model-overhaul-20260531
- Owner/session: Codex / 2026-05-31
- Status: deployed
- Scope: 五期统一商品模型改造。商品档案承载库存、BOM、成本、生产和成品批次；客户商品名承载客户侧对外名称、编号、品牌和展示分类并绑定商品档案；工厂自营作为内置客户-like 归属；生产 BOM 作为商品档案制造定义；产品价格表按价格表归属客户下启用的客户商品名生成和发布快照；旧客户 SKU 保持兼容并提供安全收敛检查。
- DEV:
  - DEV-386-PHASE1-LANGUAGE-MANUAL：商品管理/商品档案/生产 BOM/价格表归属口径替换，手册场景和前端测试。
  - DEV-386-PHASE2-CUSTOMER-ALIAS：新增客户商品名模型、API 和商品管理页客户商品名工作区。
  - DEV-386-PHASE3-PRICE-LIST：产品价格表读取客户商品名并发布 alias/product 双快照。
  - DEV-386-PHASE4-ORDER-PORTAL-PRODUCTION：录单、门户、履约、生产计划和工单接入客户商品名展示与商品档案执行链路。
  - DEV-386-PHASE5-LEGACY-SKU-CONVERGENCE：旧客户 SKU 只读收敛检查和新增动作分流。
- Verifier:
  - Unit/frontend: node --test src/lib/bom.test.js src/lib/product-bean-list-split.test.js src/lib/product-settings.test.js src/lib/costing-bean-list-version-ui.test.js; later add alias/price/order tests as implemented.
  - API/backend: targeted Go tests for catalog/customer alias/costing/sales/portal/production/support packages as each phase lands.
  - Frontend/build: npm --prefix orderapp-remote/frontend-vue-shell run build.
  - Changed verifier: scripts/verify_kferp.sh changed.
  - Manual: orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md; orderapp-remote/docs/OP_MANUAL_COSTING.md; orderapp-remote/docs/OP_MANUAL_PRODUCTION.md; orderapp-remote/docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md; orderapp-remote/docs/OPERATION_MANUALS.md.
  - Review/acceptance: orderapp-remote/docs/REQUIREMENTS.md; orderapp-remote/docs/ACCEPTANCE_TESTS.md; orderapp-remote/docs/acceptance/2026-05-31-product-model-overhaul.md.
- Deployment: development deployed at origin/develop ea0ea54f62f8b16993980f51b4b315697ef65eea; backup root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260531150702.
- Last update: 2026-05-31 15:16 Asia/Shanghai
- Notes: Phase 1-5 complete and deployed to development. Final evidence before merge: frontend target `node --test` 211/211 passed; targeted Go packages passed; `npm run build` passed with existing Vite chunk-size warning; `scripts/verify_kferp.sh changed` exited 0; browser flow passed for 商品管理、客户商品名、产品价格表、录单、客户履约、生产计划、生产工单、操作日志. Merge/deploy evidence: feature branch pushed; develop merge commit ea0ea54f pushed; deployment script rebuilt image and ran Docker build `go test ./...`; containers healthy/running; unauthenticated API returned 401; authenticated API returned 200; `/app/` returned 303 then authenticated follow returned 200; PR-386 marker found in requirement API and synced acceptance doc. Van stopped additional browser UI smoke after deployment; temporary smoke login session was removed.

### PR-385-SKU-BOM-INHERITANCE
- Branch: codex/sku-bom-inheritance-20260529
- Owner/session: Codex / 2026-05-29
- Status: deployed
- Scope: SKU复制默认继承来源 SKU 有效 BOM；BOM 维护页支持派生自有 BOM 并快照来源 SKU/BOM 编号、名称和版本；SKU/BOM 页面展示 BOM 来源；成本、生产计划和客户履约按有效 BOM 解析。支持 BOM 版本锁定（inherit_current / inherit_version）。
- Fix (2026-05-30): 补全 SetBomSource API 端点 POST /api/bom/:product_id/source，修正 Repository 写入 product_bom_sources 表，新增 Service 层方法。
- Verifier:
  - Unit: go test ./internal/infrastructure/postgres/bom ./internal/infrastructure/postgres/catalog ./internal/application/bom -count=1; node --test src/lib/bom.test.js src/lib/product-settings.test.js
  - API: go test ./internal/interfaces/http/bom ./internal/interfaces/http/catalog ./internal/interfaces/http/production ./internal/interfaces/http/costing ./internal/interfaces/http/customerfulfillment ./internal/interfaces/http/support -count=1
  - Frontend/build: npm --prefix orderapp-remote/frontend-vue-shell run build
  - Manual: orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md; orderapp-remote/docs/OP_MANUAL_COSTING.md; orderapp-remote/docs/OP_MANUAL_PRODUCTION.md
  - Review/acceptance: orderapp-remote/docs/ACCEPTANCE_TESTS.md; orderapp-remote/docs/acceptance/2026-05-29-sku-bom-inheritance.md
- Deployment: development deployed at origin/develop 38e393864b2e89e0b8c9a4082f99165ede59e81e; backup root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260529225513
- Last update: 2026-05-30 00:53 Asia/Shanghai
- Notes: reserve_req_id.sh indicated PR-385 but --claim hit the known awk multiline bug; using manual PR-385 seed/update. Browser verified on development with target SKU 497: inherited source SKU 496 / BOM V001 was read-only, UI derive changed it to derived_owned, edited derived BOM ratio to 90 while source BOM stayed 100; audit logs include inherit_current id 3889, copy_sku id 3890, derive_owned id 3895, item save id 3897. 2026-05-30 bugfix: SetBomSource 之前未在 Repository 接口注册、缺少 API 端点和 Service 方法、SQL 错误写入 products 表不存在的列；现已修正并重新部署。

### PR-375-PROCESS-BOM-WORKORDER-SKU-MODEL
- Branch: codex/process-bom-workorder-sku-model
- Owner/session: Codex / 2026-05-26
- Status: deployed
- Scope: 通用制造模型一期，BOM 预期损耗率优先并兼容 yield_rate；工序卡记录实际投入、实际产出、实际损耗；工单展示冻结预期损耗和工序实际损耗汇总。
- Verifier:
  - Unit: go test ./internal/domain/production ./internal/application/bom -count=1
  - API: go test ./internal/interfaces/http/bom ./internal/interfaces/http/production ./internal/interfaces/http/support -count=1
  - Frontend/build: npm --prefix orderapp-remote/frontend-vue-shell run build
  - Manual: orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md; orderapp-remote/docs/OP_MANUAL_PRODUCTION.md; orderapp-remote/docs/OP_MANUAL_COSTING.md
  - Review/acceptance: docs/superpowers/specs/2026-05-26-process-bom-workorder-sku-model-design.md; docs/superpowers/plans/2026-05-26-process-bom-workorder-sku-model.md; docs/acceptance/2026-05-26-process-bom-workorder-sku-model.md
- Deployment: development deployed; feature merge commit ecf45a767d826a8b39d33aa99948f94b83174304, evidence-sync commit f397532f554c392502f64e0c208c43820b3f3000; latest app backup root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260526131856
- Last update: 2026-05-26 13:20 Asia/Shanghai
- Notes: reserve_req_id.sh --claim hit the existing awk multiline bug after indicating PR-375; continued with manual PR-375 seed/update. Browser verified on development: BOM saved expected loss for Codex测试速溶盒装 10条/盒, job card #10 saved 100 input / 92 output / 8% actual loss, work order WO-0000000029 showed expected loss and actual loss summary, 操作日志 showed save_expected_loss_rate and update_actuals.

### PR-372-PRODUCT-CONFIG-DISPLAY-UNIT
- Branch: codex/product-config-display-unit-20260525
- Owner/session: Codex / 2026-05-25
- Status: deployed
- Scope: SKU设置商品配置模板移除固定展示方式，改为价格表展示单位并继承单位模板报价单位。
- Verifier:
  - Unit: node --test src/lib/product-settings.test.js
  - API: go test ./internal/interfaces/http/catalog -run TestProductSettingsAPIExposesSavesAndDerivesProductConfigTemplates -count=1; go test ./internal/interfaces/http/support -run TestDev372 -count=1
  - Frontend/build: npm --prefix orderapp-remote/frontend-vue-shell run build
  - Manual: orderapp-remote/docs/OP_MANUAL_COSTING.md
  - Review/acceptance: orderapp-remote/docs/ACCEPTANCE_TESTS.md; orderapp-remote/docs/acceptance/2026-05-25-product-config-display-unit.md
- Deployment: development deployed at origin/develop 2865b7c9891607c453d7bbf38b20295bed212fd8
- Last update: 2026-05-25 22:34 Asia/Shanghai
- Notes: reserve_req_id.sh --claim failed on awk multiline string; claimed manually to avoid PR-371 WIP collision. Local Vite renders request failure without a同源后端；deployment后在 development 环境做浏览器复验。

### PR-373-PRODUCT-CONFIG-UI-POLISH
- Branch: codex/product-config-ui-polish-20260525
- Owner/session: Codex / 2026-05-25
- Status: verified
- Scope: 商品配置模板列表改成明确列表行；价格表生成规则三个下拉框三列对齐，说明改为感叹号弹出提示。
- Verifier:
  - Unit: node --test src/lib/product-settings.test.js
  - API: go test ./internal/interfaces/http/support -run TestDev373 -count=1
  - Frontend/build: npm --prefix orderapp-remote/frontend-vue-shell run build
  - Manual: orderapp-remote/docs/OP_MANUAL_COSTING.md
  - Review/acceptance: orderapp-remote/docs/ACCEPTANCE_TESTS.md; orderapp-remote/docs/acceptance/2026-05-25-product-config-ui-polish.md
- Deployment: pending
- Last update: 2026-05-25 22:58 Asia/Shanghai
- Notes: Browser feedback from Van on product settings page: template row did not look like a list; price rule dropdowns were not aligned; inline note should become exclamation tooltip.

### PR-374-COMPOSABLE-PRODUCT-PRICING
- Branch: codex/composable-product-pricing-20260525
- Owner/session: Codex / 2026-05-25
- Status: verifying
- Scope: 打通商品配置组合式计价，不新增 cost_model 枚举；速溶盒装按 BOM 每盒 10 条原料成本 + 阶梯利润率生成元/盒，价格表/PDF/录单保留自定义单位。
- Verifier:
  - Unit: go test ./internal/domain/costing -run 'TestComposableProductPricingUsesBomUnitCostAndCustomQuoteUnit|TestCustomGradientDisplayUnitDoesNotFallbackToLb' -count=1; node --test src/lib/bean-list-pdf.test.js src/lib/order-entry.test.js
  - API: go test ./internal/infrastructure/postgres/costing -run TestLoadProductInputsReadsComposablePriceRulesAndBomUnitCosts -count=1; go test ./internal/interfaces/http/support -run TestDev374 -count=1
  - Frontend/build: npm --prefix orderapp-remote/frontend-vue-shell run build
  - Manual: orderapp-remote/docs/OP_MANUAL_COSTING.md; orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md
  - Review/acceptance: orderapp-remote/docs/ACCEPTANCE_TESTS.md; orderapp-remote/docs/acceptance/2026-05-25-composable-product-pricing.md
- Deployment: pending
- Last update: 2026-05-25 23:35 Asia/Shanghai
- Notes: Van 要求完成后调用浏览器，用测试数据打通测试；部署后需在 development smoke 中覆盖 SKU设置/产品价格表/录单链路。

### PR-434-MINIAPP-FACTORY-PRODUCT-TABLES-SPLIT
- Branch: codex/factory-product-tables-my-products-20260606
- Owner/session: Codex / 2026-06-06
- Status: deployed
- Scope: 小程序个人中心拆分 `工厂商品表` 和 `我的商品`；工厂商品表只读展示当前客户可见的最新工厂商品价格表并支持 PDF/长图；我的商品只展示客户自发商品价格表摘要和折叠版本，价格表设置独立成页，支持从工厂价格表或本人已发布版本复制后编辑分类、标签、标红词、品牌、说明、加价和样式。
- Verifier:
  - Unit: npm test -- src/utils/mainTabs.test.ts src/api/customerPortal.test.ts
  - API: go test ./internal/application/customerportal -run TestPublishResaleBeanListCopiedFromCustomerVersionKeepsFactoryPriceSource -count=1; go test ./internal/interfaces/http/customerportal -run TestMiniBeanListPNGAPIReturnsFactoryLongImage -count=1; go test ./internal/interfaces/http/support -run TestDev434MiniappFactoryProductTablesSplit -count=1
  - Frontend/build: npm --prefix miniapp run typecheck; npm --prefix miniapp run build:mp-weixin; npm --prefix orderapp-remote/frontend-vue-shell run build
  - Manual: orderapp-remote/docs/OP_MANUAL_CUSTOMER_PORTAL.md; orderapp-remote/docs/customer-portal-miniapp-test.md
  - Review/acceptance: orderapp-remote/docs/ACCEPTANCE_TESTS.md; orderapp-remote/docs/acceptance/2026-06-06-miniapp-factory-product-tables-split.md
- Deployment: development deployed at origin/develop aba635303ee0a0cbb04232c30a8e9fc93c9cc292; backup root@1.12.242.58:/opt/stacks/erp/orderapp.backup.deploy-20260606181028
- Last update: 2026-06-06 18:13 Asia/Shanghai
- Notes: 必须在部署阶段构建小程序；发布客户价格表时若复制来源是本人旧 customer_resale 版本，价格来源仍追溯原 factory_supply，避免重复加价。Smoke: erp_orderapp up, /app/ GET 303, /app/vue-shell/ 200 with BasicAuth, PR-434 req marker visible, /api/mini/customer-products and /api/mini/bean-lists/1.png without mini token return 401, remote miniapp/dist/build/mp-weixin app.json/app.js exists.

### PR-573-MINIAPP-ORDER-CATALOG-EDIT
- Branch: codex/pr573-main-release-20260803
- Owner/session: Codex / 2026-08-02
- Status: deployed / awaiting Van acceptance
- Scope: 开发环境员工小程序录单商品必须与 ERP 当前已发布价格表可售商品/规格一致；生产开始前支持在小程序编辑订单商品、费用和收件/物流资料，并复用 ERP 状态、权限、审计与价格校验。
- Verifier:
  - Unit: full `go test ./... -count=1` GREEN; current-publication, editability, edit-revision, audit, order-number lock, legacy-batch lock and shipment lock/revision tests GREEN; affected-package `go vet` GREEN.
  - API: mini employee order-form/detail/create/update permission, catalog rejection, negative amount, 409 conflict and safe-error tests GREEN; shipping Excel unique-file/revision/cleanup tests GREEN.
  - Frontend/build: miniapp 21 files / 147 tests, `vue-tsc --noEmit`, development mp-weixin build GREEN; Vue shell 854 tests and production build GREEN.
  - Manual: orderapp-remote/docs/OP_MANUAL_MINIAPP_EMPLOYEE_ERP.md; orderapp-remote/docs/OP_MANUAL_ORDER_SALES.md
  - Review/acceptance: independent backend and frontend reviews have no open P0-P2; `scripts/verify_kferp.sh changed` and `git diff --check` GREEN; evidence in orderapp-remote/docs/acceptance/2026-08-02-miniapp-order-catalog-edit.md.
- Deployment: development `origin/develop` deployed at `0274ee9edd2a2b3831881d20cfb6bf2fe11f26c3`; previous source `/opt/stacks/erp/orderapp.backup.deploy-20260803000425-0274ee9edd2a`; rollback image `kferp-orderapp-rollback:development-20260803000425-0274ee9edd2a`; fixed miniapp package `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev`. Release candidate `86f7854458c8ab23ca406fac4a7c8a136b37894d` passed production remote preflight, merged to `main`, and deployed to production. Database backup `/opt/stacks/erp-production/backups/pre-deploy-20260803135437-86f7854458c8.dump` passed checksum and `pg_restore -l`; previous source `/opt/stacks/erp-production/orderapp.backup.deploy-20260803152408-86f7854458c8`; rollback image `kferp-orderapp-rollback:production-20260803152408-86f7854458c8`; formal package `/Users/yiiiple-work/KFerp-miniapp-mp-weixin` with previous package `/Users/yiiiple-work/KFerp-miniapp-mp-weixin.backup-20260803152953-86f7854458c8`.
- Last update: 2026-08-03 16:02 Asia/Shanghai
- Notes: `scripts/reserve_req_id.sh --claim` failed on the local awk implementation before writing; PR-573 was the reported next id and is reserved here manually. Both environments have application restart count 0, healthy PostgreSQL, login HTTP 200, unauthenticated mini order-form HTTP 401, and clear recent error scans. Formal package is `production`, API base `https://erp.qacoohee.com/app`, manifest 52 files, and contains no `dev.qacoohee.com`. Phone `15302787466` is an active internal employee with admin/sales and order read/write permissions; the reported customer-only home came from a retained customer-persona token. The operator must switch user and use the password-based `员工 / 客户账号` entry; phone quick login intentionally remains a customer login. The formal package still requires manual DevTools upload, review, and WeChat publication.

### PR-574-PRICE-LIST-FIXED-INHERITANCE-GREEN-TEMPLATE
- Branch: codex/price-list-fixed-inheritance-20260803
- Owner/session: Codex / 2026-08-03
- Status: product review / development done / Van acceptance todo
- Scope: 商品价格表计价方式和模板按商品所在分类的完整祖先链向上继承；商品计价只选择或继承本层计价方式/模板，继承固定价方式时在每个已勾选具体规格行旁分别录入金额；精确迁移旧平铺固定价；删除生豆分类必须挂生豆模板的生成限制和过时提示，并修正父类已有计价方式时仍提示“未设置计价方式”的问题。
- DEV:
  - DEV-574-ANCESTOR-PRICING-INHERITANCE：计价方式、阶梯模板和价格计算模板按 `商品 > 当前分类 > 逐级祖先分类（由近到远） > 价格表` 解析；已解析到方式后不再显示“未设置计价方式”，缺少模板或固定金额时显示具体阻断原因。
  - DEV-574-SKU-FIXED-PRICE-MIGRATION：商品计价只选择或继承本层计价方式/模板；固定价金额在每个已勾选具体规格行旁直接录入且只属于该 SKU。旧平铺键仅在能精确解析为 `${sku_id}:fixed_price` 时一对一回填同一 SKU，已有 SKU 固定价优先，不猜测、不跨兄弟规格复制。
  - DEV-574-GREEN-BEAN-GENERIC-PRICING：生豆使用通用价格表三种计价方式，不再要求分类挂生豆模板，也不再显示“未挂到带生豆模板的分类”；未完成草稿可继续保留，正式发布仍要求每条平铺价格行最终价大于 0。
  - DEV-574-DOCS-ACCEPTANCE：同步根目录与线上需求/验收、PR/DEV 种子、成本核算和生豆销售手册及独立验收记录。
- Verifier:
  - Unit: 前端 resolver、草稿迁移、固定价校验、警告和工作流定向套件 273/273 GREEN；`go test ./internal/domain/costing ./internal/application/catalog ./internal/application/costing ./internal/interfaces/http/costing ./internal/interfaces/http/support -count=1` GREEN。
  - API/full backend: 成本引擎及豆单 API 不再返回旧 `missing_green_bean_template`；明确固定价为 0 的平铺行继续拒绝发布；`scripts/verify_kferp.sh backend` GREEN。
  - Frontend/build: `npm run build` GREEN（仅既有 chunk-size warning）；`scripts/verify_kferp.sh changed` 与 `git diff --check` GREEN。
  - Browser: 本地 mock Vue 页面完成四级分类继承、227g/454g 独立固定价、刷新恢复、旧生豆模板提示消失和缺固定价阻止发布复验；控制台无 warning/error。未使用或改写真实业务数据。
  - Manual: orderapp-remote/docs/OP_MANUAL_COSTING.md; orderapp-remote/docs/OP_MANUAL_GREEN_BEAN_SALES.md.
  - Review/acceptance: REQUIREMENTS.md; ACCEPTANCE_TESTS.md; orderapp-remote/docs/REQUIREMENTS.md; orderapp-remote/docs/ACCEPTANCE_TESTS.md; orderapp-remote/docs/acceptance/2026-08-03-price-list-fixed-inheritance-green-template.md.
- Deployment: not requested and not performed; development and production remain unchanged.
- Last update: 2026-08-03 Asia/Shanghai
- Notes: 本需求不新增 schema 或操作日志类型，不迁移或重算历史已发布价格表、PDF、订单和财务快照。旧平铺固定价仅在当前可编辑配置恢复时按精确 SKU 键迁移；无法精确匹配的旧值留待人工修正。

## Template

```markdown
### PR-000-SHORT-SLUG
- Branch:
- Owner/session:
- Status: planned | red | implementing | verifying | pushed | merged | deployed | blocked
- Scope:
- Verifier:
  - Unit:
  - API:
  - Frontend/build:
  - Manual:
  - Review/acceptance:
- Deployment:
- Last update:
- Notes:
```

### PR-470-PRICE-LIST-ARCHIVE-WARNING-FALLBACK
- Branch: codex/price-list-archive-warning-20260611
- Owner/session: Codex / 2026-06-11
- Status: second follow-up locally verified after live browser unarchive cache gap; pending commit, merge to `develop`, redeploy, smoke and live browser acceptance.
- Scope: 商品价格表商品行 `未设置计价方式` 按价格表最终解析结果过滤；价格表默认计价模式托底有效时不误报。已发布价格表版本支持多选归档，归档版本不再展示在默认列表，归档列表支持移出归档。
- DEV:
  - DEV-470-PRICE-LIST-WARNING-FALLBACK：商品行 warning 按 `商品 > 子类 > 父类 > 价格表` 解析最终计价方式；有效阶梯模板、价格计算模板或固定价托底时隐藏 `未设置计价方式`。
  - DEV-470-PRICE-LIST-PUBLICATION-ARCHIVE：已发布价格表版本列表支持多选归档；归档状态写入 `bean_list_publications.status` 和操作日志；归档列表支持移出归档。
  - DEV-470-DOCS-ACCEPTANCE：同步需求、验收清单、成本手册、PR/DEV 种子和 PR-471 验收记录。
- Verifier:
  - RED frontend: `node --test src/lib/costing-bean-list-version-ui.test.js` failed because `visibleItemWarnings` and publication archive UI were missing.
  - RED API: `go test ./internal/interfaces/http/costing -run TestBeanListPublicationArchiveAPI -count=1` failed because `ArchiveBeanListPublicationsCommand` was missing.
  - RED service: `go test ./internal/application/costing -run TestArchiveBeanListPublicationsValidatesIDsAndOwner -count=1` failed because archive service methods were missing.
  - RED repository: `go test ./internal/infrastructure/postgres/costing -run TestBeanListPublicationArchiveWritesStatusAndAudit -count=1` failed because archive/unarchive repository functions were missing.
  - RED support: `go test ./internal/interfaces/http/support -run TestDev470PriceListArchiveWarningContracts -count=1` failed because PR-471 markers were missing.
  - GREEN frontend: `node --test src/lib/costing-bean-list-version-ui.test.js src/lib/product-settings.test.js src/lib/product-price-list-types.test.js src/lib/product-price-list-selection.test.js src/lib/bean-list-pdf.test.js` passed 198/198.
  - GREEN backend/unit/API: `go test ./...` in `orderapp-remote` passed.
  - GREEN build/check: `npm run build` passed with existing Vite chunk-size warning; `scripts/verify_kferp.sh changed` and `git diff --check` passed.
  - FOLLOW-UP RED browser: deployed `c48536f4` allowed archiving `V3.0.7 #51`; row moved out of default list and success message appeared, but `归档列表` stayed `(0)` because archive refresh did not update the current visible product-type cache key.
  - FOLLOW-UP RED frontend: `node --test src/lib/costing-bean-list-version-ui.test.js` failed because `publicationArchiveRefreshProductTypeIDs` was missing.
  - FOLLOW-UP GREEN frontend: `node --test src/lib/costing-bean-list-version-ui.test.js` passed 28/28 after archive/unarchive refreshes both the row snapshot key and current visible product-type key.
  - FOLLOW-UP GREEN full local: `go test ./...`; `node --test src/lib/costing-bean-list-version-ui.test.js src/lib/product-settings.test.js src/lib/product-price-list-types.test.js src/lib/product-price-list-selection.test.js src/lib/bean-list-pdf.test.js` passed 198/198; `npm run build`; `scripts/verify_kferp.sh changed`; `git diff --check`.
  - FOLLOW-UP 2 RED browser: deployed `1bd2ef90` showed `归档列表 (1)` correctly after archive, but clicking `移出归档` showed success while the default list did not immediately restore `V3.0.7 #51`; API confirmed the backend status was already restored to `published`.
  - FOLLOW-UP 2 RED frontend: `node --test src/lib/costing-bean-list-version-ui.test.js` failed because `setBeanListPublicationStatusInCache` was missing.
  - FOLLOW-UP 2 GREEN frontend/build: `node --test src/lib/costing-bean-list-version-ui.test.js` passed 28/28; targeted frontend with product/work-order tests passed 160/160; support/API contracts passed; `npm run build`, `scripts/verify_kferp.sh changed`, and `git diff --check` passed.
- Manual/docs: `orderapp-remote/docs/REQUIREMENTS.md`; `orderapp-remote/docs/ACCEPTANCE_TESTS.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`; `orderapp-remote/docs/acceptance/2026-06-11-price-list-archive-warning-fallback.md`.

### PR-601-BOM-SPEC-UI-POLISH BOM 规格模板 UI 打磨（2026-08-18）
- Branch: codex/bom-spec-ui-polish-20260817
- Owner/session: Codex
- Status: review（待 Van 在 development 人工验收）
- Scope: 稳定规格键隐藏改内部 spec-N 生成；默认规格复选框缩小；损耗比例删除只支持用量；主投入用量改名规格用量、主投入物料改名规格主体物料；物料名去 SKU- 前缀（前端 label + 后端补 materials.code）；规格组选择器与自动回填表单对齐。
- Verifier:
  - Frontend: `node --test src/lib/*.test.js` 997/996 全绿（bom.test.js 含 PR-601 新合同 4 项）
  - Backend: `go test ./...` 74 包全绿；TestDev601BomSpecUiPolishContracts / TestDev601MaterialOptionLabelNeverFabricatesSkuPrefix
  - Build: `vite build` ✓
  - Manual: docs/OP_MANUAL_PRODUCTION.md（PR-600 章节同步 PR-601 口径）
- Deployment: development 5ff4c16f7b1dc5704fe175cfd33303659be028e7；smoke 200；backup /opt/stacks/erp/orderapp.backup.deploy-20260818225614-5ff4c16f7b1d；rollback kferp-orderapp-rollback:development-20260818225614-5ff4c16f7b1d
- Last update: 2026-08-18
- Notes: 历史比例配方与损耗只读兼容；ratio_pct/material_loss_rate 列与成本逻辑零改动；PR-593/594/600 旧合同标记同步更新。

### PR-602-PRICING-TRIAL-DEFAULT-SPEC-FALLBACK 价格试算默认规格回退（2026-08-18）
- Branch: codex/pricing-trial-unit-cost-bug-20260818
- Owner/session: Codex
- Status: review（待 Van 验收；需先维护"孟连水洗5T批次"成本）
- Scope: 带规格组 BOM 版本的默认规格成本以商品键暴露（versionDefaultSpecKeys 别名），无 spec 上下文的价格试算按默认规格解析；试算报错细分零单价与单位不匹配具体原因。
- Verifier:
  - RED->GREEN: TestResolvedBomCostsExposeDefaultSpecificationAsProductFallbackPostgres / TestResolveProductionBomTrialItemCostReportsSpecificReasons
  - Backend: costing 包真实 PG 95/95 全绿（含 PR-600 半成品 fail-closed 守卫）；`go test ./...` 无新增失败
  - Manual: docs/OP_MANUAL_COSTING.md PR-602 章节
- Deployment: development 5ff4c16f7b1dc5704fe175cfd33303659be028e7（与 PR-601 同批）
- Last update: 2026-08-18
- Notes: 根因=初晓(619)默认版本 V007 带规格组删 product 节点 + 半成品物料(71)兜底零价。数据缺口：材料 1"孟连水洗5T批次"采购价与批次成本均为 0，Van 维护后初晓试算即可按默认规格算出（0.227kg 半成品 + 1 袋 0.72 元）。

### PR-603-PRODUCT-BOM-SPEC-SIMPLIFICATION 商品规格归一BOM（2026-08-20）
- Branch: codex/product-bom-spec-simplification-20260819
- Owner/session: Codex
- Status: review（待 Van 在 development 人工验收）
- Scope: 1) 商品档案移除规格模板选择与逐规格SKU维护，常驻展示默认制造BOM规格组；2) 物料产出BOM恢复原料损耗配置（商品规格组保持纯固定用量）；3) BOM产出商品->物料时清空草稿规格组并可平铺发布。
- Verifier:
  - Frontend: `node --test src/lib/*.test.js` 1000/1000 全绿（bom.test.js 45 项含 PR-603 新合同 3 项；product-settings 194 项；product-spec-cutover 合同更新）
  - Backend: `go test ./...` 全部通过；真实 PostgreSQL TestUpdateProductionBomToMaterialOutputClearsDraftSpecGroupPostgres RED->GREEN；bom/costing 包全绿
  - Build: `vite build` ✓
  - Manual: OP_MANUAL_PRODUCTION.md / OP_MANUAL_INVENTORY_MATERIALS.md 同步 PR-603 口径
- Deployment: development 4bb09752eb2d814b51609359eba7d1d81b64502b；smoke 200；rollback kferp-orderapp-rollback:development-20260820152737-4bb09752eb2d
- Last update: 2026-08-20
- Notes: 顺带修复 PR-601 悬空 materialLossRateDisplay 渲染函数源码 bug；旧商品销售规格模板面板保留迁移期（菜单"单位模板"）；已发布 BOM 产出身份守卫不变。

### PR-626-GROUP-LIST-SEARCH-PAGINATION-MOVE
- Branch: codex/group-list-expand-collapse-20260904（追加全部展开/收缩；原分支 codex/group-list-search-pagination-move-20260903）
- Owner/session: Codex / 2026-09-03
- Status: verified；原功能已交付 development；2026-09-04 追加全部展开/收缩已完成 RED/GREEN 和本地门禁，按 Van 授权待依次发布 development、production。
- Scope: 商品档案、物料档案、生产 BOM 和具体仓库库存共用搜索子树折叠/首条定位、分类 10 条分页阈值和紧凑移动目标模式；保留各页筛选、身份、assignment API 和操作日志。
- DEV:
  - DEV-626-GROUP-SEARCH-FOCUS（done）：完整子树命中展开、空分支收起、首条业务行聚焦；清空恢复搜索前折叠与滚动，物料/仓库只在查询成功后应用。
  - DEV-626-GROUP-PAGINATION-THRESHOLD（done）：0～10 条完整展示无分页，11 条起保留分类独立分页和当前页全选范围。
  - DEV-626-COMPACT-MOVE-TARGETS（done）：移动模式展示全部标题并隐藏业务行/分页；成功或取消恢复，失败保留勾选和模式。
  - DEV-626-BULK-EXPAND-COLLAPSE（done）：全部展开/全部收缩覆盖全部层级，加载/移动/空列表禁用；保留搜索/移动快照、分页和勾选。
- Verifier:
  - RED frontend：缺少搜索 helper、已应用搜索词、业务行定位标记、分页阈值和紧凑移动状态时定向套件失败。
  - RED support：PR/DEV、需求、验收、手册和独立验收记录缺失时 `TestDev626GroupListInteractionDeliveryContracts` 失败。
  - GREEN targeted：7 个相关前端测试文件 302/302 通过。
  - GREEN frontend full：`scripts/verify_kferp.sh frontend-tests`，1060/1060 通过。
  - GREEN backend full：`scripts/verify_kferp.sh backend`，全量 Go 包通过（含 catalog/materials/bom/stock/support）。
  - GREEN build/changed：`scripts/verify_kferp.sh frontend-build` 与 `scripts/verify_kferp.sh changed` 通过；Vite 6596 modules 构建成功，仅保留既有大 chunk 提示。
  - Manual: orderapp-remote/docs/OP_MANUAL_INVENTORY_MATERIALS.md；orderapp-remote/docs/OP_MANUAL_PRODUCTION.md。
  - Review/acceptance: REQUIREMENTS.md；ACCEPTANCE_TESTS.md；orderapp-remote/docs/REQUIREMENTS.md；orderapp-remote/docs/ACCEPTANCE_TESTS.md；orderapp-remote/docs/acceptance/2026-09-03-group-list-search-pagination-move.md。
- Deployment: development 已部署（功能集成提交 `14a55522d6a5448543bea35eaad8c305629a680a`）；`erp_orderapp` 运行、外部 `/app/login` 200、需求接口可见 PR-626，关键共享 helper/组件服务器指纹与提交一致；rollback `kferp-orderapp-rollback:development-20260904001641-14a55522d6a5`。production 与微信上传不在范围。
- Last update: 2026-09-04 Asia/Shanghai
- 追加验证：真实 Vue 组件 RED 5/5 失败 -> GREEN 5/5；相关前端 29/29；全量前端 1065/1065、Go 全包与 Vue 构建通过；本地无业务数据样例完成桌面/390px 展开/收缩/移动禁用检查。记录 `orderapp-remote/docs/acceptance/2026-09-04-group-list-expand-collapse.md`；本次授权 production 发布，微信上传不在范围。
- Notes: `scripts/reserve_req_id.sh --claim` 在当前 macOS awk 多行字符串上报错且未产生文件改动；最新 `origin/develop` 已占用 PR-622～625，因此按下一可用编号手工登记 PR-626。

### PR-632-ORDER-PREPAYMENT
- Branch: `codex/order-prepayment-20260907`
- Status: verified, development integration pending
- Scope: 小程序订单列表直接复制；录单预付款、未完成付款状态、已付与尾款金额、小程序绿色/红色展示及销售单 PDF/PNG。
- DEV: DEV-632-PAYMENT; DEV-632-MINIAPP; DEV-632-DOCUMENT
- Verifier: domain/API/PostgreSQL tests; Vue/miniapp tests and build; rendered PDF/PNG; development deployment.
- Verification: Go all packages; Vue 1079/1079; miniapp 229/229, typecheck and development build; real PostgreSQL/API and rendered PDF/PNG GREEN.
- Evidence: orderapp-remote/docs/acceptance/2026-09-07-order-prepayment.md
- Deployment: development after gates; acceptance pending Van.

### PR-633-PREPAYMENT-PRESETS-GUEST-ENTRY
- Branch: codex/prepayment-presets-guest-entry-20260907; baseline origin/develop 03292bdb.
- Scope: 网页预付款输入始终可见；网页/小程序 30/50/70% 优惠后货款比例；访客首页公开服务指南与包装换算，主动登录；实际小程序截图。
- DEV: DEV-633-PREPAYMENT-PRESETS; DEV-633-GUEST-ENTRY; DEV-633-DELIVERY.
- Status: verified locally; Vue 1081/1081, miniapp 234/234, typecheck/build and Go all packages GREEN; RED helper/UI tests captured; current-page old asset index-BPySB24u vs development current index-Bh8a-kuB confirmed, original draft preserved.
- Verifier: targeted RED/GREEN, Vue and miniapp full tests/typecheck/build; cold-start simulator screenshot and calculation; protected APIs remain unauthorized for guests; release and package fingerprints.

### PR-633 预付款含运费纠正（2026-09-07）
- Branch: codex/prepayment-include-freight-20260907；基线 origin/develop 84636767。
- Scope: 网页和小程序预付款比例使用含运费最终应收合计，随运费变化重算；手填金额和历史订单保持原语义。
- RED: 双端实际预付款处理函数在商品 80、运费 20、50% 下均返回 40，期望 50。
- Verifier: 双端定向测试、前端全测与构建、小程序全测/类型检查/构建、统一检查和发布门禁。
- Delivery: 开发、生产和对应小程序包待同步；不执行微信上传或提审。
- GREEN: Vue 1082/1082，小程序 235/235，Go 全量、类型检查、Vite/小程序构建及统一 changed 检查全部通过。

### PR-634-CUSTOMER-CATALOG-COPY
- Branch: codex/customer-catalog-copy-20260907
- Status: delivered to development; developer acceptance passed, product review remains with VA
- Scope: 全量/所选/单个复制客户引用与分类，客户名称隔离，客户价格表与录单。
- DEV: 634-CATALOG; 634-UI; 634-PRICING; 634-DELIVERY
- Verifier: TDD PostgreSQL/API/Vue/miniapp; full Go/Vue/build/typecheck; development acceptance.
- Deployment: development only; production and WeChat release excluded from this implementation.
- Notes: reserve_req_id.sh --claim failed on macOS awk multiline literal; PR-634 reserved here manually before implementation.

- PR-634 验证：完整 Go / Vue 1093 项 / Vite 构建通过；真实 PostgreSQL 目录、迁移回滚、并发及旧引用测试通过；小程序 235 项、类型检查及 development 构建通过。验收记录见 docs/acceptance/2026-09-07-customer-catalog-copy.md。已合入 develop 并部署 development；最终应用提交 179f77c6，实测两张订单 SO-20260907-0001 / 0002 成功；复制、分类、价格、隔离、迁移和库存指纹核对通过。生产/微信未发布。

- PR-634 发布证据：回滚源 /opt/stacks/erp/orderapp.backup.deploy-20260907220912-179f77c6753b；应用/数据库正常、外部认证页面 200、受保护 API 未认证 401。最终验收文档随后单独提交，应用运行版本仍为 179f77c6。

### PR-637-CATALOG-ORDER-FOLLOWUP
- Branch: codex/customer-catalog-order-followup-20260907; baseline origin/develop 56ea7d3b.
- Status: merged and deployed to development; targeted API/DB and page acceptance recorded; product review pending.
- Scope: 订单按单据日期排序；客户复制商品删除绑定；客户分类继承；录单客户表默认并允许选择公共表；订单详情报价表名称、归属、版本与发布日期。
- DEV: DEV-637-ORDER-SORT; DEV-637-CATALOG; DEV-637-PRICE-CHOICE; DEV-637-PRICE-TRACE.
- Verifier: targeted RED/GREEN; PostgreSQL/API; Go/Vue/miniapp tests and builds; development regression and evidence.
- Delivery: development only; final requirement number PR-637, preserving the separately delivered PR-635 and PR-636.

- PR-637：Go 全量、Vue 1104 项、小程序 238 项及类型/构建、PostgreSQL 回归、统一检查通过。develop@60e0c43a 已部署 development；订单 1611/1612、客户 300/301 实际 API/DB 和页面复验留证。NB 74 款源商品未分类保持原状，客户独立移动分类已开放。删除确认框受浏览器工具限制，删除/恢复改由真实 API 验证。验收及回滚证据：orderapp-remote/docs/acceptance/2026-09-07-catalog-order-followup.md。生产与微信发布未执行。
### PR-636-SALES-ORDER-PAYMENT-AMOUNT-COLORS
- Branch: `codex/sales-order-payment-colors-20260907`
- Owner/session: Codex / 2026-09-07
- Status: merged and deployed to development；自动部署验收通过；产品验收待 Van
- Scope: 网页 ERP 与小程序共用的销售单 PDF/PNG 导出统一显示付款金额；全额已付显示绿色已付金额，完全未付显示红色未付金额，部分预付款保留绿色预付款与红色尾款。
- Verifier:
  - Unit: `go test ./internal/infrastructure/pdf ./internal/domain/sales -count=1` 通过；覆盖已付、未付、预付款、组合销售单与精确填充色。
  - API: 网页销售单预览/生成与小程序旧渲染版本刷新定向测试通过；完整 Go 后端门禁通过。
  - Frontend/build: 合并后 Vue 1098/1098 通过、Vite 6603 modules 构建成功；小程序 237/237、类型检查与 development 构建通过。
  - Manual: `orderapp-remote/docs/OP_MANUAL_ORDER_SALES.md`；`orderapp-remote/docs/OP_MANUAL_MINIAPP_EMPLOYEE_ERP.md`。
  - Review/acceptance: `orderapp-remote/docs/acceptance/2026-09-07-sales-order-payment-amount-colors.md`；实际 4 组 PDF/PNG 渲染检查通过。
- Deployment: `develop@ef0dc8ed882c762444a3ea24c32efe5b1090a2bd` 已部署 development；旧源码 `/opt/stacks/erp/orderapp.backup.deploy-20260907231747-ef0dc8ed882c`，回滚镜像 `kferp-orderapp-rollback:development-20260907231747-ef0dc8ed882c`。`erp_orderapp` 运行且重启次数 0，PostgreSQL healthy，登录页 200、受保护 API 未认证 401/BasicAuth 200，PR-636 可查，关键源码哈希一致。开发版小程序包已同步至 `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev`；未上传微信，生产环境不变。
- Last update: 2026-09-07
- Notes: 原手工登记 PR-635；合并前发现并行需求已先占用 PR-635，顺延为 PR-636，保留两项需求及验证记录。

- 本任务需求编号顺延 PR-637：并行付款颜色任务已先合入并占用 PR-636；本任务名称、分支和日志路径保留，避免覆盖其他需求。

### PR-637 EFS 客户报价继承回归（2026-09-08）
- Branch: codex/efs-customer-price-inheritance-20260908；基线 origin/develop 6cadc291。
- Scope: 客户报价来源按客户/商品类型加载，各命名表独立保存草稿；修复初始化或切换命名表后报价未填入平铺行。
- Reproduction: EFS 客户 302、商品 1063 的 227g 规格（BOM 3 / variant 483）公共表 122 已报价 28/33/26/24，客户平铺行却为 0。454g 只在旧公共表 110 报价，最新表 122 缺此规格，保留待报价并明确提示。
- Verifier: Vue 实际响应式加载流程 RED 2 项；客户/类型与命名表切换、草稿保留、跨客户迟到响应隔离、旧规格不回退；完整 Vue/Vite 与部署门禁。
- Status: Vue 1108/1108、Vite、完整部署门禁通过；develop@277c56d1 已部署 development，EFS 227g 四档报价及刷新实测通过。454g 缺当前公共报价，明确提示；未修改或发布客户/公共报价。证据：orderapp-remote/docs/acceptance/2026-09-08-efs-customer-price-inheritance.md。生产与微信发布未执行。

### PR-637 客户阶梯模板回归（2026-09-08）
- Branch: codex/customer-tier-template-20260908；基线 origin/develop 5250a357。
- Scope: 客户表主动选择计价模板后，生成行使用新档位和试算价；保留未受修改影响的客户报价，按客户与命名表隔离保存。
- Reproduction: 用户报告 NB；当前开发页面为 EFS 客户 302，选择模板 16（EFS咖啡豆2档位），平铺行仍显示公共模板 11 的四档固定报价。
- Verifier: customer-price-template.test.js RED；模板切换、原草稿恢复、局部优先级、缺模板阻止和草稿隔离；完整 Vue/Vite、部署门禁及开发页面复验。
- Status: 6 项定向及完整 Vue 1114/1114、Vite、Go、小程序 238 项及类型/构建通过；开发 5692d613 已部署。EFS 227g 的两档 26/24、切回四档、恢复两档及刷新实测通过。公共/NB 已发布表指纹、生产版本不变；验收 docs/acceptance/2026-09-08-customer-tier-template.md。未发布客户/公共价格表或微信。

### PR-641-ORDER-DELIVERY-EDIT-DOCUMENTS
- Branch: codex/order-experience-documents-20260908 (production: codex/order-experience-production-20260908)
- Owner/acceptance: Codex
- Status: done; eight approved changes merged, deployed and accepted
- Verifier: targeted PostgreSQL/API regressions; full Go; frontend 1120/1120; Vue build; PDF/PNG and live production preview checks
- Development runtime: 0ad89bcae5a7508f326b606a46ff84b79bda9ab1
- Production runtime: 997ae6dbebc353f500d6cf831948482cf1035782
- Business evidence: SO-20260908-0002 normal save/reopen, three products and prices preserved, default type updated to wholesale; order audit4094
- Evidence: orderapp-remote/docs/acceptance/2026-09-08-order-delivery-edit-documents.md
- Last update: 2026-09-09

### PR-640-ERP-SESSION-POOL
- Branch: codex/fulfillment-empty-login-20260908；production baseline origin/main 491388ec。
- Scope: 履约客户登录并发加载耗尽连接池；会话资格查询移出持锁事务；绑定查询关闭结果后再查模板；保持旧会话撤销和客户隔离。
- Status: targeted RED/GREEN and full backend gate passed；production app restarted for temporary recovery, permanent fix pending release。
- Verifier: PostgreSQL pools 1/4 and 8 concurrent bearer requests; security changes during eligibility; existing session-revocation/login tests; scripts/verify_kferp.sh backend and changed。
- Evidence: orderapp-remote/docs/acceptance/2026-09-08-erp-session-pool.md。
- Manual: orderapp-remote/docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md。

### PR-642-EFS-FULFILLMENT-HOME
- Branch: codex/efs-release-acceptance-20260909
- Owner/session: Codex
- Status: done; development f7329754 and production d360c534 deployed; Codex business acceptance complete; all eight EFS orders wholesale/direct_ship; seven audited changes; repeated run zero changes
- Scope: 客户能力独立页面、共享价格表录单与连续补录、收件信息补全、EFS指定8单批发归类、员工合并销售单。
- Verifier: targeted Go/API/PostgreSQL tests; Vue node tests/build; combined PDF/PNG; development/production health and scoped API checks.
- Manual: orderapp-remote/docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md
- Deployment: development → main/production complete; eight-order repair and real PDF/PNG verified after production release. Evidence: orderapp-remote/docs/acceptance/2026-09-09-efs-fulfillment.md
- Last update: 2026-09-09

### PR-643-CUSTOMER-ACCOUNT-ORDERS
- Branch: codex/customer-account-orders-20260909
- Status: verified; integration/development deployment pending
- Scope: 客户全部订单、收件解析、销售单授权及合并、订单费用、周月账单；仅开发环境
- Verifier: scripts/verify_kferp.sh all PASS; Vue 1124/1124; isolated PostgreSQL/API, PDF/PNG, 205-row Excel/PDF, desktop/mobile fixture checks PASS
- Manual: orderapp-remote/docs/OP_MANUAL_CUSTOMER_ACCOUNT.md
- Acceptance: Van pending
- Notes: reserve_req_id.sh --claim failed on macOS awk multiline; reserved PR-643 here after inspecting next id.
### PR-643 生产发布稳定性跟进（2026-09-09）
- Branch: codex/bom-pool-exhaustion-20260909
- Status: production deployed at main 5b78f202; develop integration in progress
- Reproduction: four concurrent product/BOM detail loads occupied the four-connection production pool; login response stalled after headers and the deployment readiness check could not finish.
- Cause: specification-template and production-BOM variant readers queried child rows before closing their outer pgx rows, so each request needed a second connection while retaining the first.
- RED: with MaxConns=1 both variant readers timed out after one second (`context deadline exceeded`).
- GREEN: both readers collect and close outer rows before querying child items; single-connection PostgreSQL regression passes.
- Manual impact: none; no user-visible workflow or field changes.
- Production: main 5b78f202 deployed; rollback source `/opt/stacks/erp-production/orderapp.backup.deploy-20260909193146-5b78f2022348`; eight concurrent BOM reads and simultaneous login passed, then customer account smoke passed.

### PR-647-ORDER-CONFIRMATION-PRICE-SORT
- Branch: `codex/order-confirmation-price-sort-20260910`; synchronized base `afb2c0cc4da2a6a142ca4d33bc9283f8afffa980`.
- Status: verified feature merged into develop in the merge containing this record; Van business acceptance pending; not deployed.
- Owner/session: Codex / 2026-09-10; serialized integration completed from unchanged develop base; no deployment.
- Pushed feature commit: `c4c6523310413306feb7bb947327ebe9624c7f44`; integration commit is the develop merge containing this record.
- Scope: 分类即时显示；价格表独立排序和草稿 PDF 缓存；同一履约订单待确认、接单、拒绝恢复及整单状态同步。
- DEV: DEV-647-CATEGORY-SORT; DEV-647-ORDER-CONFIRMATION; DEV-647-ORDER-STATUS.
- Verifier: targeted real PostgreSQL 6 complete-flow tests pass / 0 skip; Vue 1159/1159 and build; full standard Go and changed gates pass. Extra full PostgreSQL packages match baseline failures exactly (101 sales/fulfillment + 1 production); those runs are not counted as passes.
- Evidence: `orderapp-remote/docs/acceptance/2026-09-10-order-confirmation-price-sort.md`.
- Deployment: merge develop only; no application deployment, server migration, price publication or development/production business data writes.

### PR-655-PRODUCTION-SCHEDULING-STAFF
- Branch: codex/production-scheduling-staff-20260912
- Owner/session: Codex / production scheduling staff
- Status: development deployed; PR/DEV delivery review; native leave-dialog follow-up and Van business acceptance pending
- Scope: 工序可执行员工与默认人员；工序任务排程、批量预览保存、人员冲突；工位衔接与菜单精简。
- DEV: DEV-655-STAFF; DEV-655-SCHEDULE; DEV-655-UI; DEV-655-DELIVERY.
- Verifier: targeted Go service/API/PostgreSQL tests; frontend behavioral tests; verify_kferp.sh backend/frontend/changed; isolated browser acceptance.
- Manual: orderapp-remote/docs/OP_MANUAL_PRODUCTION.md
- Deployment: development release 6df328eb203ef124043c4e06456d2f31c67c5a21 completed; source rollback /opt/stacks/erp/orderapp.backup.deploy-20260912212752-6df328eb203e; this follow-up records delivery evidence and tracking status only.
- Evidence: orderapp-remote/docs/acceptance/2026-09-12-production-scheduling-staff.md; Go all packages, real PostgreSQL lifecycle, Vue 1203/1203 and build passed. Six screenshot categories captured; native unsaved-confirm dismissal and subsequent click QA limited by browser automation.
- Notes: reservation selected PR-655; macOS awk multiline placeholder failed, reserved manually before implementation.

### PR-663-CUSTOMER-MINIAPP-ERP-INTEGRATION
- Branch: `codex/customer-miniapp-erp-integration-20260914`; baseline `origin/develop@2ad3ac75256dd6b207abd68d4e94c3811aa84be3`.
- Owner/session: Codex / 2026-09-14.
- Status: implementation, local WeChat DevTools walkthrough, PR #128 development integration, PR #130 production promotion and both environment deployments complete; Van business acceptance pending.
- Scope: 客户小程序一件代发、代加工工单、客户货权库存、订单物流和统一账单与 ERP 现有价格、订单、生产、库存、应收和结算链路适配。
- DEV:
  - DEV-676-DIRECT-SHIP-PRICE-ORDER：价格表标记与客户稳定绑定；小程序目录服务端报价；提交防篡价、防重复并进入共享系统订单链路。
  - DEV-677-PROCESSING-DEMAND：商品档案代加工标记；客户隔离目录；缺料可提交、申请时不预留；待排产和部分完工进度回传。
  - DEV-678-CUSTOMER-ASSET-INVENTORY：按客户货权展示成品、生豆、包材和半成品，分单位显示可用、占用、质量、批次与流水，生产中独立展示。
  - DEV-679-SHIPPING-TRACE：发货中心按系统订单展示商品、生产进度、部分发货、多包裹、运单及已有物流轨迹，无轨迹时显示未获取。
  - DEV-680-CUSTOMER-STATEMENT：商品货款、加工费、代发服务费和运费按来源去重；PDF/Excel 下载、确认对账、异议及 ERP 回复；确认不改变付款状态。
  - DEV-681-MINIAPP-UX-DOCS-DELIVERY：首页、发货、费用、生产、库存和个人中心统一标题、空态、首屏与摘要；同步操作手册、验收证据并完成本地微信开发者工具走查。
- Verifier: `bash scripts/verify_pr663_customer_miniapp_erp.sh`; targeted RED/GREEN; PDF/Excel render/content checks; local production-mode miniapp build and WeChat DevTools walkthrough.
- Delivery: development `d3833ae366c7088ca1475bbbf0401e7e157447c4`，rollback source `/opt/stacks/erp/orderapp.backup.deploy-20260914203936-d3833ae366c7`，rollback image `kferp-orderapp-rollback:development-20260914203936-d3833ae366c7`；production `c0b1f3ab14dd2f3146a63010c2e0897d76661238`，rollback source `/opt/stacks/erp-production/orderapp.backup.deploy-20260914205024-c0b1f3ab14dd`，rollback image `kferp-orderapp-rollback:production-20260914205024-c0b1f3ab14dd`。两环境登录页 HTTP 200；微信上传、审核和发布未执行。

### PR-665-CUSTOMER-ORDER-ENTRY-UI
- Branch: `codex/customer-order-entry-ui-20260915`; baseline `origin/develop@13bc82d0180dae8553b5d42a6429b54e6de8aa19`.
- Owner/session: Codex / 2026-09-15.
- Status: implementation and required local verification complete; integration/deployment in progress; Van business acceptance pending.
- Scope: 客户小程序一件代发和现货下单共用员工端录单式界面；独立维护收件客户；展示全部真实规格；只读预览当前绑定商品价格表；订单日期可选且金额由后端核价。
- DEV: DEV-665-RECIPIENT-FLOW; DEV-665-PRODUCT-SPEC-ENTRY; DEV-665-PRICE-TABLE-PREVIEW; DEV-665-ORDER-DATE; DEV-665-DOCS-DELIVERY.
- Verifier: targeted miniapp unit/source tests; customer fulfillment service/API tests; miniapp typecheck/build; `scripts/verify_kferp.sh changed`; development and production smoke.
- Manual: `orderapp-remote/docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md`.
- Review/acceptance: implementation and technical deployment evidence by Codex; real customer business acceptance by Van.
- Deployment: authorized for development then main/production; pending.
- Last update: 2026-09-15.
- Notes: `scripts/reserve_req_id.sh --claim` failed on macOS awk multiline; PR-665 reserved manually after confirming the next id.

### PR-666-CUSTOMER-ORDER-SPEC-COPY-BUTTONS
- Branch: `codex/customer-order-spec-copy-buttons-20260915`; baseline `origin/develop@db0453491aaccaf29fbe889b09fe374bceb7a648`.
- Owner/session: Codex / 2026-09-15.
- Status: implementation and required verification complete; development and production delivery authorized in this task; Van business acceptance pending.
- Scope: 客户录单从价格发布快照恢复真实 BOM 规格；商品行内直接列出可选规格；价格表预览不再显示“默认规格”；ERP 两个用途共用一组“保存 / 取消”。
- DEV: DEV-686-CUSTOMER-SPEC-IDENTITY; DEV-687-INLINE-SPEC-SELECTION; DEV-688-PRICE-BINDING-ACTIONS-DELIVERY.
- Verifier: targeted RED/GREEN Go, miniapp and Vue source tests; affected package/full frontend builds; development and production smoke; mp-weixin manifest checks.
- Manual: `orderapp-remote/docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md`; `orderapp-remote/docs/OP_MANUAL_CUSTOMER_PORTAL.md`; `orderapp-remote/docs/OP_MANUAL_COSTING.md`.
- Review/acceptance: implementation and technical deployment evidence by Codex; real customer business acceptance by Van.
- Deployment: merge develop and main; deploy development and production; sync both miniapp artifacts; no WeChat upload/review/publication.
- Last update: 2026-09-15.
- Notes: `scripts/reserve_req_id.sh --claim` has the recorded macOS awk multiline failure; PR-666 reserved manually after confirming the next id.

### PR-669-OWNER-FILTER-CUSTOMER-RENAME 商品归属过滤视图客户改名（2026-09-20）
- Branch: codex/product-owner-filter-customer-rename-20260907
- Owner/session: Codex
- Status: review（待 Van 在 development 人工验收）
- Scope: 商品归属过滤=客户X 时，列表显示客户商品名+工厂名小字标注；配置抽屉"商品名"切换为"客户商品名"（编辑客户引用），工厂商品名只读；保存走 PUT /api/product-customer-references/:id 且 basics payload 剔除 name——客户名不再写回工厂商品。
- Verifier:
  - Frontend: `node --test src/lib/*.test.js` 1227/1227 全绿（新增合同 1 项 4 断言，RED->GREEN）
  - Build: `vite build` ✓
  - Go: `go test ./...` 全部通过
  - Manual: OP_MANUAL_INVENTORY_MATERIALS.md（PR-634 章节补 PR-669 口径）
- Deployment: development 1f75730f3ee19f41d4412f0ae104fcdcedec74b5；smoke 200；backup /opt/stacks/erp/orderapp.backup.deploy-20260920231814-1f75730f3ee1；rollback kferp-orderapp-rollback:development-20260920231814-1f75730f3ee1
- Last update: 2026-09-20
- Notes: 方案A（引用体系内补全）。兼容：客户自有商品/客户SKU上下文保护/工厂视图维护入口均不变；订单录单 CustomerProductDisplayName 改名后自动生效。

### PR-682-PRODUCT-CREATOR-RUN-CLASSIFICATION
- Branch: `codex/product-creator-run-classification-20261004`; base `origin/develop@5c34c51e`
- Owner/session: current 商品创建器 task
- Status: code merged develop/main; development deployed and post-release retries passed; Van acceptance pending
- Scope: output material classification; product root listing; created/reused result identity; expandable category drawer; fail preview on invalid route cost capacity.
- DEV: DEV-733-PC-RUN-CLASSIFICATION.
- Evidence: `orderapp-remote/docs/acceptance/2026-10-04-product-creator-run-classification.md`; pre-fix dev run #66; frontend 1318 pass; creator PostgreSQL tests pass. Broad database suite has reproduced baseline fixture failures, not claimed green.
- Verifier: targeted RED/GREEN Go + frontend; PostgreSQL transaction tests; real development run and browser; full Go/frontend build before integration.
- Deployment: develop app `7d725d07`, main app merge `10a524f1`; final development health and #67/#68 replay PASS. Production remains `e5fcd414` pending clarification of "test environment". Post-release docs-only receipt may advance branch heads without changing deployed app code.
- Notes: original ccd2 worktree preserved; production read-only; Van business acceptance pending.

- PR-682 interim development release: `94cbfdf4`; runs #67/#68 all new-object category checks passed; repeat-request service conflict found and fixed before final delivery.

### PR-684-WECHAT-OFFICIAL-PORTAL
- Branch: codex/wechat-official-portal-ready
- Owner/session: Codex
- Status: implementation, automated verification and development delivery complete; Van acceptance pending
- Scope: 固定价格表入口、公众号客户认证与订单文字回复、ERP 菜单管理。
- DEV: DEV-737-WECHAT-ENTRIES; DEV-738-WECHAT-IDENTITY; DEV-739-WECHAT-MENUS; DEV-740-WECHAT-MINIAPP; DEV-741-WECHAT-DELIVERY
- Verifier: Go unit/API/PostgreSQL; Vue helper/API tests + build; miniapp tests/typecheck/build.
- Manual: orderapp-remote/docs/OP_MANUAL_WECHAT_OFFICIAL.md
- Deployment: PR #185 merged to develop; application b1521ba30d61b4398f400b9602e343c5fa4db3aa deployed 2026-10-08. Backup /opt/stacks/erp/orderapp.backup.deploy-20261008011249-b1521ba30d61. App running with zero restarts, PostgreSQL healthy, public gateway running; authenticated status/docs/entries 200, anonymous admin/binding 401, disabled callback 503. 30 authenticated fixed entries backfilled. Miniapp development artifact verified (19 pages / 76 page files). Production/WeChat activation remains pending.
- Last update: 2026-10-08
- Notes: default authenticated entry, manually selected published version, automatic UnionID plus binding code; Van acceptance pending.
- Delivery receipt: docs/acceptance/2026-10-08-wechat-official-portal.md. DEV-737 through DEV-741 complete; post-release tracking/docs commit does not change the deployed application identity above.

### PR-688-miniapp-bean-center
- Branch: codex/miniapp-bean-center-20261011
- Status: development delivered; Van acceptance pending
- Scope: 微信验证手机号与昵称登记、手工豆单目录、登记权限隔离、公众号小程序导航。
- Verifier: Go unit/API/PostgreSQL; Vue; miniapp; manuals; Van acceptance pending.
- Deployment: development only; no menu or miniapp publication.

- PR-688 verification: local Go/PostgreSQL/API, Vue 1348, miniapp 276/typecheck/build GREEN; docs/acceptance/2026-10-11-bean-center.md. PR #192 merged/deployed ce911c5bdbbe36e8d3edf92e60d666036f6c94fe; four registered-only cards configured; 22-page development package exported and simulator/UI verified. WeChat preview upload returns 41002 appid missing; real-phone and Van acceptance pending.

### PR-689-bean-registration-sheet
- Branch: codex/bean-registration-sheet-20261013
- Owner: Codex; product acceptance: Van
- Status: accepted by Van on 2026-10-13; production release authorized
- Scope: 价格表点击后原地底部登记面板；昵称及微信手机号授权；成功打开所选表，取消保留目录；直接链接使用同一面板，客户权限不变。
- DEV: DEV-758-BEAN-REGISTRATION-SHEET; DEV-759-BEAN-SHEET-DELIVERY
- Verifier: failed-first miniapp behavior/API tests; PostgreSQL HTTP permissions; miniapp typecheck/build; Vue build; DEV deployment and preview QR.
- Manual: orderapp-remote/docs/OP_MANUAL_BEAN_LIST_CENTER.md
- Delivery: Van authorized merge into main, production backend deployment and a production miniapp upload package; upload/review/publication remains with Van.


- PR-689 delivery: PR #195 merged; development 8418391726728dd65020a37bb6f931bace22d7a5 deployed with health/source/artifact checks. Backup /opt/stacks/erp/orderapp.backup.deploy-20261013014204-841839172672. Four cards, anonymous registration-required 401, admin auth 401, service-account identity/config preserved. 22 pages / 88 page files; preview upload succeeded and QR generated 2026-10-13. Receipt: orderapp-remote/docs/acceptance/2026-10-13-bean-registration-sheet.md. Van phone acceptance remains pending.

- PR-689 production authorization (2026-10-13): Van confirmed “可以了，合并到main，并部署到生产环境，给我小程序包，我上传最新小程序”. Release branch codex/bean-sheet-production-20261013 combines origin/main 43ec7232 with verified origin/develop b954a388. PR/REV are done for the accepted registration experience. Production-config preflight and release evidence will be delivered with the upload package.

### PR-693-SPEC-CONVERSION-ORDERS
- Branch: `codex/spec-conversion-orders-20261015`; base `develop@25b377af`.
- Owner/session: Codex / Van / 2026-10-15.
- Status: implementation, automated gates, develop integration/deployment and DEV miniapp artifact complete; Van business acceptance pending.
- Scope: explicit reusable conversion groups, ERP and employee miniapp converted tier orders, immutable historical pricing.
- DEV: DEV-771-CONVERSION-RULES; DEV-772-CONVERSION-ORDERS; DEV-773-CONVERSION-CLIENTS; DEV-774-CONVERSION-DELIVERY.
- Verifier: domain unit, isolated PostgreSQL and HTTP tests; Vue/miniapp tests, typecheck and builds; changed/backend gates.
- TDD: domain RED (missing Convert/Group); GREEN `go test ./internal/domain/specconversion`.
- Manual: orderapp-remote/docs/OP_MANUAL_ORDER_SALES.md and OP_MANUAL_SPEC_CONVERSION.md.
- Deployment: development only after verified feature branch integration; miniapp DEV package; no production or WeChat upload.
- Notes: initial PR-692 reservation collided with concurrently delivered samples; reassigned to PR-693 / DEV-771–774 before integration.

- PR-693 integration: merged verified `origin/develop@b2f7d6fe` sample workflow into feature branch; preserved both sample manual-price edits and converted historical rows. Go/all, Vue 1365, miniapp 326/typecheck/DEV build, isolated conversion DB and sample DB regressions GREEN. Receipt: `orderapp-remote/docs/acceptance/2026-10-16-spec-conversion-orders.md`.

- PR-693 delivery: PR #202/#203 merged; development runtime `a7a0f910f25a087eab2f8306d151a15a5225198f`; backup `/opt/stacks/erp/orderapp.backup.deploy-20261016122357-a7a0f910f25a`; application running, PostgreSQL healthy, authenticated configuration/manual 200 and anonymous employee/config API 401. DEV package at `/Users/yiiiple-work/KFerp-spec-conversion-delivery-20261016/KFerp-miniapp-mp-weixin-dev` (24 pages / 96 files). Requirement-evidence gate and registry 502 resolved before successful release. Receipt-only follow-up does not change runtime identity. No production, WeChat upload or business acceptance.

### PR-694-BOM-SPEC-ORDER-PRICING
- Superseded: PR-697 withdraws this order-entry workflow; evidence below is historical.
- Branch: codex/bom-spec-order-pricing-20261016
- Owner/session: Codex / Van
- Status: development deployed; PR review (Van business acceptance pending)
- Scope: 员工录单全部有效 BOM 规格、默认规格优先、手动选档与目标 BOM 重算；保留换算组。
- Verifier GREEN: scripts/verify_kferp.sh all (Go, Vue 1368 tests, build); PostgreSQL HTTP integration (BOM + conversion); miniapp 329 tests, typecheck, development build; local Vue desktop/narrow UI; docs/acceptance/2026-10-17-bom-order-pricing.md.
- Deployment: PR #204 merged; running develop 3421b1b8c576c7e5c3a773887d70d3b02ce66362. Backup /opt/stacks/erp/orderapp.backup.deploy-20261017003932-3421b1b8c576. Application running / PostgreSQL healthy; auth docs and requirement API 200; anonymous quote 401. Development package /Users/yiiiple-work/KFerp-bom-pricing-delivery-20261017/KFerp-miniapp-mp-weixin-dev (24 pages / 96 manifest files). No production, WeChat upload or business acceptance. Receipt-only follow-up does not change runtime.
- Notes: reserve_req_id.sh reported PR-694 but macOS awk rejected multiline claim; recorded manually.

### PR-698-SAMPLE-ORDER-FIXES
- 2026-12-30 回归修复见 `codex/pr868-guarded-fixtures`、DEV-PR698-FREIGHT。寄样按已发布规格保存员工确认的运费和计重依据，保留手价样品行的原报价归属。隔离库覆盖寄样、价格、负责人和履约结算共 17 项，三批均通过。本轮仅合并代码，未部署。详见 `orderapp-remote/docs/acceptance/2026-12-30-sample-freight.md`。
- Branch: codex/sample-order-fixes-20261018
- Status: implemented, tested, integrated and deployed to development; named order repaired and read back; human shipping acceptance pending.
- Scope: 收件快照保存、订单详情顶部状态操作、免费样品自动结清，开发订单 SO-20261016-0001 修复。
- Verifier: Go unit/API + isolated PostgreSQL + Vue tests/build + miniapp regression.
- Manual: OP_MANUAL_ORDER_SALES.md, OP_MANUAL_SAMPLES.md
- Deployment: development d3d9bb91c5f4702059f0834fa23e0155b2770941; backup /opt/stacks/erp/orderapp.backup.deploy-20261018203502-d3d9bb91c5f4. App/DB healthy, API/manual/auth checks passed. SO-20261016-0001 recipient restored from confirmed snapshot; free_sample, no payment required, still unshipped.
- Evidence: orderapp-remote/docs/acceptance/2026-10-18-sample-order-fixes.md; Vue1370, miniapp330/typecheck/build, Go and isolated PostgreSQL/race PASS. PR review; DEV/UT/API done; REV todo. No production or WeChat publication.
- Last update: 2026-10-18

### PR-699-PRICE-TABLE-EDITOR-RESTORE
- Branch: codex/price-table-editor-restore-20261018
- Status: development deployed at 5c0c53ce; service/API/manual/asset checks passed; Van business acceptance pending (PR review, DEV done).
- Scope: published snapshot editor hydration, per-table draft baseline/conflict recovery, BOM identity and fixed prices
- Verifier: price-table-editor-*.test.js; full frontend tests; full Go tests; publication editor detail API contract; Vue build
- Evidence: orderapp-remote/docs/acceptance/2026-10-18-price-table-editor-restore.md
- Manual: orderapp-remote/docs/OP_MANUAL_COSTING.md
- UI follow-up: codex/price-table-editor-prompt-20261018 removes the persistent explanation, shortens the draft choice, and places it immediately above product selection. PR #216 merged and development deployed at 909e3185; targeted 83 tests, server 1400 frontend tests, Vue build, local browser button/position checks, and served bundle/manual/auth checks passed. Backup: /opt/stacks/erp/orderapp.backup.deploy-20261018225818-909e31851f62.
- Deployment: user subsequently authorized development on 2026-10-18; deployed 5c0c53ce9030e78d17a9d376ac9a38d1029a5ff4. Initial startup failed on full disk; reclaimed regenerable build caches, recovered healthy PostgreSQL, and promoted the already-tested image. Backup /opt/stacks/erp/orderapp.backup.recovery-20261018223436-5c0c53ce9030; about 9.2 GB free. No production deployment or customer price-table writes.

### PR-700-ORDER-LIST-INLINE
- Branch: codex/order-list-inline-details-20261018
- Owner/session: Codex
- Status: development deployed and read-only smoke passed; PR review / REV todo
- Scope: 全部商品分类、真实样品标签、单行展开只读订单明细。
- Verifier: Go 单元/API/隔离 PostgreSQL；Vue helper/runtime/浏览器响应式；Vue 构建；小程序兼容回归。
- Manual: orderapp-remote/docs/OP_MANUAL_ORDER_SALES.md（Vue 帮助同步）
- Review/acceptance: docs/acceptance/2026-10-18-order-list-inline.md；Van 真人验收待完成。
- Deployment: 2026-10-18 development d29e61bd3df906321ab539655090c7e2a63d3ee7 (feature PR #214); application running, database healthy, list API / Vue / manual / five requirement tables verified. Production and real business acceptance excluded. Receipt-only follow-up does not change the deployed commit.

### PR-703-CUSTOMER-STOCK-DROPSHIP
- Production delivery (later explicit authorization): main/runtime/package0a12b998 via PR #220, technical checks and production export complete; existing production orders and price bindings unchanged. See docs/acceptance/2026-10-19-customer-stock-production-release.md. WeChat release and final product acceptance remain separate.
- Branch: codex/customer-stock-dropship-20261019
- Owner/session: Codex / 2026-10-19
- Status: development deployed and read-only checks passed; PR review / DEV done; Van business and real-device acceptance pending
- Scope: customer address book, bound public price tables, sales-to-customer-stock entitlements, stock/on-demand direct shipping, fees and freight templates.
- Verifier: targeted RED/GREEN unit/API/PostgreSQL tests; Vue tests/build; miniapp tests/typecheck/development build; full backend and changed verifier before integration.
- Deployment: development `349bbac1e6c6cf84f039c06ab1a23dd1326b0c64`; backup `/opt/stacks/erp/orderapp.backup.deploy-20261019011027-349bbac1e6c6`; app running with 0 restarts, database healthy, API/manual/PR-DEV checks passed. Production data/configuration unchanged.
- Delivery: `/Users/yiiiple-work/KFerp-customer-stock-delivery-20261019/KFerp-miniapp-dev-349bbac1.zip` (24 pages / 96 manifest files); evidence `orderapp-remote/docs/acceptance/2026-10-19-customer-stock-dropship.md`. No WeChat upload/review/publication; receipt-only follow-up does not change runtime.
- Last update: 2026-10-19 Asia/Shanghai

### PR-703 live acceptance follow-up
- Branch: codex/customer-stock-acceptance-20261019
- Status: development business-flow acceptance in progress; repair any reproduced defects with targeted TDD and development redeployment.
- Scope: 喜沁咖啡 development customer 307 (created from the named production customer's identity fields only), 24 bags of 曜石2.0 454g retained, two shipments of 12; web fulfillment and miniapp, inventory/production/fees/account ledger.
- Evidence: /Users/yiiiple-work/KFerp-customer-stock-live-acceptance-20261019; production API is enforced read-only in the acceptance helper. No production business writes.

- Live follow-up additional fixes: internal fulfillment list now includes retained sale and dropship without external customer credentials; customer-bound query retains login guards. Actual source1622=720, dropships1623/1624=0 goods +9 service +18 freight each; monthly batch2=18 service, consolidated payable774. Last receipt found frozen material rounding 1g shortage; targeted real PostgreSQL RED and HTTP GREEN include genuine shortage rejection and partial receipt retry. Final second receipt/shipping awaits patched development deploy; miniapp employee login remains pending human handoff. Evidence in customer-stock-live-acceptance receipt.

- Live web acceptance PASS: source1622 retained24, receipts12+12, shipments1623/1624 each12, customer307 warehouse physical0, entitlement24 received, one completed24-unit work order66, no production gap; goods720 + service18 + freight36 = payable774, unpaid. Monthly draft2=18 once; operation logs present. Functional commit963770b1 merged/deployed0fd34b8f5c0f50b4c4468e864b284cc14da25fde, backup orderapp.backup.deploy-20261019024423-0fd34b8f5c0f. Final receipt and old processing fixture repair are test/docs only. Mini actual UI acceptance is pending existing employee login in DevTools, so DEV-799 remains in_progress. Development package KFerp-miniapp-dev-0fd34b8f.zip under the private live-acceptance output folder; no production writes or WeChat upload/publication.

- Mini acceptance resumed after Van provided existing account login. Customer307 address3 saved via mini UI, customer archive count remains301; customer orders show source24@30 and two shipped12@0; monthly account774. Reproduced billing date bug at 03:10 Beijing: UTC default18 put weekly range12-18 with0 instead of19-25 with774. Targeted actual initializer RED (week/month boundary) then shared shanghaiToday GREEN; all347 mini tests, typecheck and development build passed. New local artifact awaits UI replay, then push/merge/deploy development. Credentials are not written to source or receipt.
- Mini actual UI acceptance PASS: existing 喜沁 login, the same source24 and two shipped12 orders, stock0, recipient address3 save and return preserving draft quantity12/note, monthly774 and fixed current-week774 (720+18+36). UTC-date RED fixed with shared Shanghai-date helper; 3 targeted cases and full347 tests/typecheck/dev build GREEN. DEV-799 done; preparing verified feature integration and final development package, no WeChat upload.
- Van explicitly requested an independent customer-login miniapp submission cycle. Actual mini purchase1625 retained24 and first dropship1626 qty12/fees9+18 submitted. Found real blocker: mini request recording changed retained source status to stock-ready, hiding production demand. PG RED demand0 vs24; fixed retained product_order to keep pending production, PG GREEN. Corrected DEV fixture1625 using audited inline status endpoint; plan117 created, zero-stock shipment1626 rejected400. Added prepaid-source label RED/GREEN; mini348 tests/typecheck/dev build passed. Full customer mini cycle is ongoing; receipt completion follows actual two shipments.
- Actual customer-login mini cycle PASS: source1625 purchased24 for720, customer mini_user151 actually submitted requests12/13/14 linked source1625 and dropships1626/1627 qty12 each. Plan117/workorder67/running58/job98 produced24; receipts12+12, shipmentsPR703MINI0012A/B; rights24 received, both reservations converted, physical0 and no production gap. Case720+18+36=774; original web case retained, aggregate6orders1548 unpaid. Same monthly draft2 now4fees36, retry unchanged. Mini real UI confirms both shipments and source completed. Functional fixa2f4458b mergeddef3d66e, development deployment in progress.
- Final backend development deployment PASS def3d66e3af3292f83cd98da39716f7f89750d2e; backup orderapp.backup.deploy-20261019034149-def3d66e3af3, rollback kferp-orderapp-rollback:development-20261019034149-def3d66e3af3, runtime running/restarts0/PGhealthy. Last mini-only home summary fix replaces request status count with ERP orders, retained received is complete; targeted RED, full350/typecheck/dev build GREEN, actual customer home pending0/inventory0/due1548. Final client artifact KFerp-miniapp-dev-final.zip has exact source ref in RELEASE_INFO; backend runtime remainsdef3d66e, no backend change from home fix. Full actual mini cycle and web acceptance complete, DEV799 done, PR703 review. No production write or WeChat upload.
- Unified final delivery COMPLETE: origin/develop app and mini artifact a9975450d43822b8dc7db3831f7545986c13d6a8, Vue1420/mini350/Go/Docker gates passed; running/restarts0, PGhealthy, login200/anonymousorders401, postdeploy actual mini checks PASS. Backup orderapp.backup.deploy-20261019035444-a9975450d438, rollback kferp-orderapp-rollback:development-20261019035444-a9975450d438. Package KFerp-miniapp-dev-final.zip,24pages96files, SHA2561430ca7e9e89ac7d47764f0fc2b8bd1edbdcb0a8e78366b972720c90e3a1fa2e. Export-only path guard failure recovered by original sync function with required canonical basename; server release was already successful. Remaining edits only record this final delivery evidence; no app change or further deployment required.
- Van manual acceptance fixture (2026-10-19 09:35): empty stock catalog confirmed after both completed cycles consumed all48; normal DEV retained order1628 now leaves24 pending rights / physical0 / reserved0 for manual two12 reservations. Actual mini picker displays product1155/spec463. New fixture720 raises account1548 to2268; prior fees36/freight72 unchanged. Operation log and order audit verified. No code change/deployment or production writes.

### PR-705-FREIGHT-ESTIMATE-SETTLEMENT
- Branch: codex/freight-estimate-settlement-20261020
- Owner/session: Codex / Van
- Status: implemented, verified, merged and deployed to development f9e10932; isolated ERP/miniapp interactions and package verification passed; Van business acceptance pending
- Scope: 三场景运费模板、地区目录、客户政策、预估不收款、Excel实际运费独立出账；代发客户首页隐藏商品下单。
- DEV: DEV-803 模板/地区/计算器；DEV-804 政策及冻结报价；DEV-805 Excel实际运费与账单；DEV-806 ERP/小程序及开发交付。
- Verifier: targeted Go unit/API/PostgreSQL, Vue and miniapp tests/typecheck/build, isolated development acceptance, deployment/package verification.
- Deployment: development only; no production or WeChat upload/review/publication.
- Evidence: orderapp-remote/docs/acceptance/2026-10-20-freight-estimate-settlement.md

- PR-705 final delivery: runtime/package f9e10932f550f2d14f19211e4e1135e5b5cee5a3; PR #223/#224 merged. DEV-803–806 done, PR review. Backup orderapp.backup.deploy-20261020011249-f9e10932f550. Vue1426/mini367/Go full gates passed; isolated development customer308/template3; see freight receipt. Development only.

### PR-706-PRODUCT-LOGISTICS-WEIGHT
- Branch: codex/product-logistics-weight-20261020; base origin/develop@f9e10932.
- Status: PR #226 merged; development technical delivery complete at d0b75f4f9447f6c587673a3aa00f16907c43bca2; PR review and Van business acceptance pending.
- Scope: manual logistics weight per product BOM spec; current-layer material reference weight; frozen order line weights across all entries; remove on-demand supply preview.
- DEV: DEV-807 BOM logistics weight; DEV-808 shared weights and order snapshots; DEV-809 clients/manuals/development delivery.
- Verifier: targeted RED/GREEN unit/API/PostgreSQL, full Go/Vue/miniapp and builds; development runtime/artifact checks.
- Deployment: development running at d0b75f4f9447f6c587673a3aa00f16907c43bca2; app restart=0, PostgreSQL healthy, authenticated requirements/manual HTTP 200 and protected API anonymous 401. Database backup /opt/stacks/erp/backups/pr706-pre-logistics-weight-20261019T173934Z.dump; source backup orderapp.backup.deploy-20261020015920-d0b75f4f9447; rollback image kferp-orderapp-rollback:development-20261020015920-d0b75f4f9447. Initial disk-full startup failure recovered by cache-only cleanup and complete locked redeployment; all data/rollback anchors retained. Production and WeChat upload/review/publication excluded.
- GREEN: full Go; Vue1436; mini371/typecheck/development build; isolated PostgreSQL/API and restart preservation. See docs/acceptance/2026-10-20-product-logistics-weight.md.
- Artifact: /Users/yiiiple-work/KFerp-logistics-weight-delivery-20261020/KFerp-miniapp-dev-d0b75f4f.zip; development API/commit confirmed, 24 pages/96 manifest entries, 237 ZIP files, SHA256 2ba3d869ceee0ba35ae96264c612f200e081772876dcd005d18668d794c3d504. Compiled UI and file integrity checks passed. Legacy published specifications require manually entered logistics weight in a new published version before automatic dropship freight can be calculated; no values guessed or backfilled.
- Notes: reserve helper reported PR-706 but macOS awk claim failed; reserved here.


### PR-701-ORDER-COPY-RECIPIENT-FOLLOWUP-20261020
- Branch: codex/miniapp-order-copy-recipient-20261020; base origin/develop@861f54e0.
- Status: fix pushed and merged into develop@82543a08 and main@00a1ff25; production deployment blocked by sandbox SSH denial; DevTools production project loaded and rendered.
- Scope: copied recipient matches ordinary order detail fallback; explicit portal destinations preserved; compact item text without specification/quantity labels.
- Verifier: Go order-copy unit/HTTP GREEN; Vue1436; mini371/typecheck/production build; Vue build; diff check. PostgreSQL integration blocked by socket denial; full Go blocked only by httptest listener denial in two packages.
- Manual/evidence: docs/acceptance/2026-10-20-order-copy-recipient.md; five PR-701 manuals and Vue order help synchronized.
- Deployment: develop -> main complete. Production deployment script reached SSH and failed before remote writes (port 22: Operation not permitted). DevTools GUI loaded /tmp/kferp-miniapp-production-20261020/KFerp-miniapp-mp-weixin (production API; code 00a1ff25), with guest homepage rendered and no console errors. Production backend still requires deployment.

### PR-709-ORDER-FREIGHT-V2
- Branch: codex/order-freight-v2-20261021
- Status: TDD implementation in progress; production and package explicitly authorized.
- Scope: employee ERP/miniapp auto address freight, direct fixed freight/free switch, editable unbilled orders and cost-only import.
- DEV: DEV-816 quote/accounting; DEV-817 address and two clients; DEV-818 regression/manual/release.
- Verifier: domain/API/real PostgreSQL RED-GREEN; Vue/miniapp runtime tests, typecheck/build, browser interaction, production read-only smoke/package hashes.
- Deployment: pending; no WeChat upload/publication.
### PR-710-FULFILLMENT-VIRTUAL-WAREHOUSES
- Branch: codex/fulfillment-virtual-warehouses-20261021; base origin/develop 5b838315.
- Owner/session: Codex / 2026-10-21.
- Status: delivered to development 2059307c and production main 867fe68c; automated/local UI/runtime/migration checks passed; Van business acceptance pending.
- Scope: independent dropship scene cards, atomic shipping/warehouse/service-fee save, ordinary sale policy in business logistics settings, customer-bound virtual warehouse management drawer and guarded CRUD.
- DEV: DEV-819-ATOMIC-FULFILLMENT; DEV-820-VIRTUAL-WAREHOUSES; DEV-821-FULFILLMENT-UI; DEV-822-FULFILLMENT-DELIVERY.
- Verifier: TDD RED/GREEN application/HTTP/isolated PostgreSQL tests; Vue behavior/runtime and build; local desktop/mobile drawer checks; source manuals and development technical smoke.
- Evidence: orderapp-remote/docs/acceptance/2026-10-21-fulfillment-virtual-warehouses.md.
- Deployment: development runtime 2059307c38968c88bc1da8936d42a3a979543d63; feature342758cd pushed and verified before integration. Source backup /opt/stacks/erp/orderapp.backup.deploy-20261021224657-2059307c3896; rollback image retained. Vue1472/mini393/type/build/fullGo/isolated PostgreSQL and read-only runtime checks passed. Warehouses20/finished_inventory34 hashes unchanged;14 customer warehouses classified virtual;30 reference guards. Production image/start unchanged; Van business acceptance remains separate.
- Notes: scripts/reserve_req_id.sh identified PR-710; reserved here before implementation. Existing customer warehouses retain codes, balances and historical links; virtual parent is display-only.
- Production authorization: Van requested main integration and production deployment on 2026-10-21; merged release gates/backup and read-only migration checks apply. Production business acceptance and WeChat upload/publication remain separate.

- PR-710 production receipt (2026-10-21): main 867fe68c6266d56a668848281960fd4379571222 pushed and deployed via locked production flow. Vue1472/mini393/type/build/24pages/host+image Go passed; authenticated new API reads, permissions, manuals and health passed. Production warehouses10 and finished_inventory3 baseline hashes unchanged;1 historical customer warehouse classified virtual;30 reference guards. Source/image rollback deploy-20261021230954-867fe68c6266 and verified DB backup pr710-before-production-20261021230607.sql.gz retained. Development image/start unchanged. No real customer business writes or WeChat upload/publication. Final receipt is documentation-only.

### PR-711-MINIAPP-CUSTOMER-CATALOG-INVENTORY
- Branch: codex/miniapp-customer-catalog-inventory-20261021; baseline origin/develop 7277f43e.
- Owner/session: Codex / 2026-10-21.
- Status: delivered to production runtime5e65091c; automated/API/isolated production-copy submit/read-only runtime/DevTools package checks passed; business acceptance separate.
- Scope: resolve bound current price tables in customer dropship/product ordering and restrict my-inventory categories/warehouses to current customer authorization, including empty virtual warehouses.
- DEV: DEV-823-MINI-CATALOG; DEV-824-MINI-INVENTORY-SCOPE; DEV-825-MINI-SCOPE-DELIVERY; DEV-826-DROPSHIP-PRODUCT-ORDER.
- Verifier: targeted unit/API/isolated PostgreSQL RED-GREEN; miniapp tests/type/build; observed production DevTools and read-only production checks; manuals.
- Deployment: this thread owns production delivery; production business data remains read-only during diagnosis.
- Evidence: docs/acceptance/2026-10-21-miniapp-customer-catalog-inventory.md.

- PR-711 clarified rule: Van requires automatic, non-disableable product_order while either stock/on_demand mode enabled; all modes off restore ordinary configured capability. No per-customer production permission patch or shared template change.

- PR-711 GREEN: fullGo without DB; real PostgreSQL catalog/capability/scope/API; two independent backend reviews; Vue1478/build and mini401/typecheck/production build. Summary refresh race repaired with actual component RED/GREEN; portal draft preserved.

- PR-711 first production rollout: main3e3aaf15 deployed2026-10-22, app healthy and matching24page/96file miniapp exported and currentDevTools tree updated with private config retained. Seven business table row hashes unchanged. Current table V3.0.68 recognized, product_order effective on and inventory scope only own finished virtual warehouse. Final smoke found application admin-template projection still overwrote effective capability; actual user also reported retained-stock purchase generic shipping error. Follow-up corrections and delivery remain open.
- DEV-827-RETAINED-PURCHASE: product-order stock replenishment must preview/submit without shipping recipient and retain customer warehouse routing; cover real BOM specification identity with zero legacy gram field; preserve ordinary shipment validation and precise failure messages.

- PR-711 follow-up GREEN: retained-stock submit rawcap regression reproduced on isolated production backup; shared effective authorization fixes no-address final submission. Five targeted app/HTTP/real-PG packages, mini403/type/build and independent review CLEAR; idempotent replay and strict new warehouse authorization preserved. New production backup20261022004018; final integration/deployment pending.

- PR-711 FINAL: feature3f1b0a56 pushed -> develop19fb15d3 -> main runtime5e65091c, ./deploy_orderapp.sh production succeeded. Vue1478/mini403/type/build/fullGo/real-PG/API/BOM guards passed; final independent main audit CLEAR. Production Me/admin/final repository effective cap on, no-address retained preview200, exact bound179 V3.0.68, only own finished virtual warehouse, all7 business-table hashes unchanged and development unchanged. CurrentDevTools matching package swapped with backup/private config preserved, reopened as吴国宏 and observed only吴国宏仓库/全部/成品; ordinary compile restored. No real production test order or WeChat publication. Rollback source /opt/stacks/erp-production/orderapp.backup.deploy-20261022004411-5e65091c8d97 and tagged rollback retained. Acceptance doc and permanent validation directory contain receipt.

### PR-711-MULTI-ITEM-RETAINED-PURCHASE-20261022
- Branch: codex/miniapp-multi-item-retained-purchase-20261022; base origin/develop19fb15d3.
- Status: delivered to production runtimec6a1d8b8; migration/API/PG/mini404/type/build/fullGo/review/read-only runtime verified; current three-line draft retained.
- DEV-828-MULTI-ITEM-PURCHASE: multiple canonical BOM specifications of the same product must submit atomically in one retained purchase; remove only obsolete legacy unique constraint regardless of PostgreSQL-generated name, keep modern canonical/legacy uniqueness.
- Reproduction: customer488, 曜石2.0 454g x1 + 初晓227g x4 + 曜石2.0 227g x4; preview succeeds but submit23505 on legacy(request_id,product_id,spec_g), both canonical spec_g0. Production SELECT confirms actual truncated constraint name.
- Verifier: schema migration RED/GREEN, actual API/real PG multi-line submit/idempotency/rollback/rights/audit, mini component multi-line payload and quote consistency, production read-only constraints/data/smoke/package. No production test orders.
- Evidence: orderapp-remote/docs/acceptance/2026-10-22-miniapp-multi-item-purchase.md. Production merge/deploy authorization continues in this thread.

- DEV-828 GREEN: automatic legacy-name migration + actual three-line API/PG, amounts/rights/audit/idempotency/rollback, isolated production-copy exact326 purchase, mini404/type/build, fullGo; review/integration pending. Backup20261022010540 and16-table current business baselines captured; preserve actual customer single-line purchase.

- DEV-828 FINAL: feature6471a639 -> develop7684c047 -> main runtimec6a1d8b8, ./deploy_orderapp.sh production successful. Old exact legacy constraint removed in production, PK/FK/line/canonical+legacy identities retained;16 business-table hashes unchanged including actual one-bag customer purchase. Same3-line no-address preview326/can_submit true, exact table179 V3.0.68, effective permission/own stock scope/anonymous401/manual200 checked; dev unchanged. Matching24page96file package has identical runtime payload to currentDevTools, so only release marker updated with backup; current Wu login and3line draft1/4/4 preserved. No production test order or WeChat publication. Source/image rollback retained at20261022011104-c6a1d8b86ad1; acceptance and persistent evidence complete.

### PR-714-FULFILLMENT-FULL-EDIT
- Branch: codex/fulfillment-full-edit-20261022
- Owner/session: Codex / Van
- Status: production5086dfe6 delivered and read-only verified; Van business acceptance pending
- Scope: 完整代发订单编辑、首次弹窗渲染、库存权益差量、原版本运费与独立费用
- Verifier: 真实 Vue 父子挂载测试、隔离 PostgreSQL API/事务/并发验证、相关全量测试及构建、生产只读核验
- Manual: orderapp-remote/docs/OP_MANUAL_CUSTOMER_STOCK_DROPSHIP.md; OP_MANUAL_ORDER_SALES.md
- Deployment: production5086dfe6; Vue1496/mini425/fullGo/PG/review passed; real orders115/117 revisions/items and all templates unchanged; full list drawer open/refresh/close/reopen verified; writes tested only in isolation
- Last update: 2026-10-22

### PR-715-spec-template-rollout
- Branch: codex/spec-template-rollout-production-20261022 (production integration from origin/main 6dea2af0; verified feature commits only)
- Status: development624341aa and productionb2d6e1be delivered; PR #248 merged main; all release gates and read-only runtime/package checks passed; Van business acceptance pending
- Scope: 模板差异下发并原子发布 BOM；稳定规格报价与执行版本解耦
- Verifier: Go unit / isolated PostgreSQL / API / Vue runtime / build
- Deployment: development via ./deploy_orderapp.sh development; runtime 624341aa53e34b486043409e47f4e131e38691fd; rollback /opt/stacks/erp/orderapp.backup.deploy-20261022213755-624341aa53e3; evidence orderapp-remote/docs/acceptance/2026-10-22-spec-template-rollout.md; production ./deploy_orderapp.sh production completed at b2d6e1be65b787679f73409a4d46bfcf0f689707; rollback /opt/stacks/erp-production/orderapp.backup.deploy-20261022222528-b2d6e1be65b7; preserve main-only material backfill safeguards; production miniapp exported, no WeChat upload/publication

### PR-716-freight-template-priority
- Branch: codex/freight-template-priority-20261022
- Status: verified; Van acceptance pending
- Scope: global default, separate customer sale policy, scene > customer > system resolution
- DEV: DEV-843 policy/API; DEV-844 Vue/manual/delivery
- Verifier: TestFreightTemplatePriorityAPI; freight/domain and fulfillment tests; Vue runtime; frontend build; backend gate
- Deployment: development e3d588b8 deployed; runtime/API/manual read-only checks passed; production untouched

- PR-716 evidence: isolated PostgreSQL regression passed; all Go packages passed; 1508 Vue tests and build passed; local browser preview checked, no live business writes.

## 开发环境交付结果（2026-10-22）
- 实现分支：`codex/freight-template-priority-20261022`，已推送 `1da77322`。
- 已合并并推送 develop：`e3d588b856609e9e6d7cea8252fa78b318fccd5d`；合并树与验证分支完全一致。
- 执行：`KFERP_SKIP_MINIAPP_EXPORT=1 ./deploy_orderapp.sh development`，服务器 6/6 成功；前端1508项测试、小程序测试/类型检查/24页面产物、全部Go测试和镜像内复检通过。
- 旧源码：`/opt/stacks/erp/orderapp.backup.deploy-20261022223720-e3d588b85660`。回滚镜像：`kferp-orderapp-rollback:development-20261022223720-e3d588b85660`。
- 运行镜像：`sha256:c23405551d742cfb145fcec3d533d3f3c91641f4a3d7a8f250e1b3257a736287`；容器 running，22:46:27 +08 重启。
- 只读核对：物流页面200；默认配置GET200（revision=0，尚未配置）；PR-716接口200且记录存在；运费手册raw=1返回200且含三层优先级；未登录入口303跳登录，配置API401。
- 未创建真实业务订单、未更改客户/运费业务配置；未发布生产或上传微信。系统默认模板需由业务人员选择并保存。业务验收待Van。
- 发布前后只清理可再生成构建缓存，保留数据库、业务文件及回滚版本；结束可用空间2.1GB。

### PR-717-shipping-return-import
- Branch: codex/shipping-return-import-20261023
- Status: delivered to development; Van business acceptance pending (PR review)
- Scope: 可配置寄件回传、隐藏收件信息匹配、持久候选选择、统一实际运费确认
- Verifier: Go domain/API/PostgreSQL GREEN; all Go packages; 1512 Vue tests and production build GREEN; local mock UI checked
- Evidence: orderapp-remote/docs/acceptance/2026-10-23-shipping-return.md
- Deployment: development dccaa17a46964e6d148c6ad14b8c0d2aca3b2e0a via KFERP_SKIP_MINIAPP_EXPORT=1 bash deploy_orderapp.sh development; read-only shell/template/manual/PR checks 200, anonymous API 401; backup /opt/stacks/erp/orderapp.backup.deploy-20261023010512-dccaa17a4696; no production deployment or real workbook import
- Production release authorized by Van on 2026-10-23. Integration branch: codex/shipping-return-production-20261023; preserve current main fixes, merge verified develop, rerun relevant gates, then deploy production ERP. Real workbook import and Van business acceptance remain pending.
### PR-719-PRODUCTION-CAPACITY-BATCHES
- Branch: codex/production-capacity-batches-20261023
- Owner: Codex
- Status: delivered to production; PR review / Van business acceptance pending
- Scope: collapsible review, shared workstation editor drawer, integer batches and take-all, legacy partial preservation.
- Verifier: 1,533 frontend tests, Vue build, all Go packages, five isolated PostgreSQL/API tests, local UI fixtures; authenticated production read-only smoke and public/host/container asset identity passed. Two broader database fixture failures reproduce on the original baseline; recorded separately.
- Integration: PR #256 merged to develop (3edf408a); PR #259 merged to main (9b37113659d080c30ce026bf11af694457e54964).
- Deployment: production 9b37113659d080c30ce026bf11af694457e54964; formal release completed 2026-10-23, orderapp started 12:00:23 Asia/Shanghai, zero restarts at verification. Plan 11 unchanged (draft, 14 items, zero persisted splits).
- Rollback: /opt/stacks/erp-production/orderapp.backup.deploy-20261023114958-9b37113659d0; kferp-orderapp-rollback:production-20261023114958-9b37113659d0.
- Evidence: orderapp-remote/docs/acceptance/2026-10-23-production-capacity-batches.md; production-capacity-runtime-proof.json.
- Last update: 2026-10-23
### PR-720-EMPLOYEE-ORDER-AUTO-FREIGHT
- Branch: codex/employee-order-auto-freight-main-20261023; rebased by merge onto origin/main@bedaeeb935a3636b7ac3cb3c64eff531a32bd02c.
- Owner/session: Codex / 2026-10-23.
- Status: implementation verified; GitHub PR #264 merged to main and deployed to production at `6b3e67af6bda35572d91f95d4178887eb73be033`; Van business acceptance pending.
- Scope: ordinary employee web and miniapp order freight auto-current calculation, per-order active template choice, manual freight, free shipping, explicit gross parcel weight when BOM logistics weight is missing; diagnose/fix miniapp update 500.
- DEV: DEV-845 quote API/domain/snapshot; DEV-846 Vue entry flow; DEV-847 miniapp save and sanitized diagnostics; DEV-848 docs/verification/development delivery.
- Verifier: all Go packages (single worker, DB integration tests skipped); targeted domain/API/PostgreSQL tests; Vue runtime/API tests and build; miniapp 432 tests, typecheck and development build.
- Evidence: orderapp-remote/docs/acceptance/2026-10-23-employee-order-auto-freight.md.
- Integration: PR #264 applies only the verified employee-order freight feature to the current main baseline. Current main's already-merged PR #266 roster fix is verified and included in the production-target preflight; unrelated develop-only changes remain excluded.
- Deployment: development code deployed at `2eb937868cbcbff3af9ee8b7616168756290c464`; PR #264 merged to `main` and production deployed at `6b3e67af6bda35572d91f95d4178887eb73be033`. Production source backup `/opt/stacks/erp-production/orderapp.backup.deploy-20261023133639-6b3e67af6bda`; rollback image `kferp-orderapp-rollback:production-20261023133639-6b3e67af6bda`. App running/restarts 0, PostgreSQL healthy; `/app/login` 200, anonymous app/API 401, authenticated PR/DEV requirements API 200. Production package has 24 pages / 96 verified files, `PAGE_FILE_MANIFEST` SHA-256 `d52b9af4b3640a76c0396343e593aacd330ddc021ff1003c6fadc240f968e5bb`. No production order writes or WeChat upload/publication.

### PR-721-WORK-ORDER-ROSTER-STATUS
- Branch: codex/work-order-roster-status-20261023
- Owner: Codex
- Status: deployed to production at 6b3e67af6bda35572d91f95d4178887eb73be033; independent runtime/API/live UI verification passed; Van business acceptance pending
- Scope: work-order todo/action follows saved daily workstation roster; no business writes.
- Verifier: 8 runtime regressions RED/GREEN; 1,545 frontend tests/build; Go all packages; 2 isolated PostgreSQL roster API tests; fixture browser navigation/status.
- Evidence: orderapp-remote/docs/acceptance/2026-10-23-work-order-roster-status.md
- Integration: feature ac1c6c62, PR #265 -> develop 8091b262; production PR #266 -> main bedaeeb9. Shared verified main release 6b3e67af includes this fix; deployed once through the coordinated production release.
- Runtime: 2026-10-23 13:46 CST, work orders 18/19 show waiting for workstation processing and today's owner; work orders/job cards/roster snapshot unchanged; public/host/container assets identical; production database healthy.
- Rollback: /opt/stacks/erp-production/orderapp.backup.deploy-20261023133639-6b3e67af6bda; kferp-orderapp-rollback:production-20261023133639-6b3e67af6bda (previous runtime 9b371136).
- Last update: 2026-10-23

### PR-722-BULK-WIP-PICKING-RETURN
- Branch: codex/bulk-wip-picking-return-20261023 (origin/develop 8091b262)
- Owner/session: Codex / 2026-10-23
- Status: completed and deployed to production b07c4234 (2026-10-23 19:04 CST); final API/UI read-only checks passed; Van business acceptance pending
- Scope: free positive issue quantities bounded by genuine source availability; exact reservation-transfer snapshots and cancellation; return to original workstation with unsaved-input guard.
- DEV: DEV-851 snapshot/cancel compatibility; DEV-852 bulk issue/API/availability; DEV-853 workstation return and Vue; DEV-854 manuals, verification and coordinated production release.
- Verifier: targeted repository and real PostgreSQL API RED/GREEN; real Vue runtime RED/GREEN; backend/frontend checks and build; isolated browser flows; production entry 37 read-only before/after.
- Evidence: orderapp-remote/docs/acceptance/2026-10-23-bulk-wip-picking-return.md
- Delivery: develop PR #273 and main PR #274 merged; production b07c4234 deployed and verified. Minimum safe rollback 01013bde / kferp-orderapp-rollback:pr722-minsafe-01013bde. Receipt branch codex/bulk-wip-picking-receipt-20261023 records final runtime evidence without another deployment.
- Notes: production entry 37 and work orders remain read-only; preserve original ccd2 dirty checkout. Request-id script's BSD awk multiline error prevented auto-claim; PR-722 manually reserved after highest PR-721 verification.


### PR-723-OPERATION-SEQUENCE-HANDOFF
- Branch: codex/operation-sequence-handoff-20261023 (origin/develop a82da57e)
- Owner/session: Codex / 2026-10-23
- Status: implementation and RED/GREEN complete; API/UI/backend/frontend/build checks passed; integrating develop/main for production; Van acceptance pending
- Scope: predecessor completion gates operation order; no planned/minimum handoff quantity gate. Show actual predecessor output; every prior active operation must be completed before advancing. Preserve frozen plans and real production records.
- DEV: DEV-855 sequence guard and API; DEV-856 workstation readiness/actual handoff; DEV-857 manuals, regression and production delivery.
- Verifier: real PostgreSQL HTTP tests for low/zero kg/g/count output, unfinished earlier steps, resume/complete bypass, audit atomicity and readiness; frontend quantity/default tests; backend/frontend/build; isolated UI and production read-only checks.
- Evidence: orderapp-remote/docs/acceptance/2026-10-23-operation-sequence-handoff.md
- Notes: reserve script reports PR-723 but BSD awk claim fails before mutation; manually reserve this number. Original ccd2 dirty checkout remains untouched.

### PR-724-WORKSTATION-BATCH-MATERIAL-ISSUE
- Branch: codex/workstation-batch-material-issue-20261023; production: codex/workstation-batch-material-issue-main-20261023
- Status: development and production technical delivery complete; review; Van business acceptance pending
- Scope: 工位多选任务、同料合并、实际数量修改、部分可领、一键过账；生产交付。
- DEV: DEV-724-PREVIEW, DEV-724-POSTING, DEV-724-UI, DEV-724-DELIVERY
- Verifier: targeted Go unit/API/PostgreSQL + frontend node tests + build; read-only production preview.
- Deployment: development de55849d1aea and production main 5b787153bb54 deployed; runtime/bundle/read-only preview verified. GitHub PR #279/#280 develop, #281 production. Production rollback source /opt/stacks/erp-production/orderapp.backup.deploy-20261023221335-5b787153bb54 and image kferp-orderapp-rollback:production-20261023221335-5b787153bb54 retained.
- Production acceptance: 16 packaging tasks, 15 selected, 5 material groups and 3 available; 4 tasks require quantity confirmation. API/UI previews and local quantity edits only; all default quantities restored. Before/after inventory/document/reservation snapshots identical. Final evidence: orderapp-remote/docs/acceptance/2026-10-23-workstation-batch-material-issue.md.
- Notes: Existing worktrees untouched; PR id reserved manually after reserve_req_id.sh macOS awk error. Targeted race/API PostgreSQL 10 scenarios GREEN locally and on isolated development schemas; full Go and frontend 1,564 tests GREEN; Vue build passed. Production real business records remain read-only.

### PR-725-COMPLETION-MERGED-INBOUND
- Branch: codex/completion-merged-inbound-20261023; GitHub PR #283 merged to develop; PR #285 merged to main at `7883f1aa3beb0f5ab76646758f8b88075484d168`
- Owner/session: Codex / 2026-10-23
- Status: implementation, development and production deployment verified; Van business acceptance pending
- Scope: 完工入库按相同商品、规格、目标仓合并操作；展示目标仓名称；保留每张工单的库存与审计追溯。
- DEV: DEV-858-GROUPING, DEV-859-BATCH-POSTING, DEV-860-WAREHOUSE-LABEL, DEV-861-DELIVERY
- Verifier:
  - RED: `/tmp/pr725-go-red.log`, `/tmp/pr725-vue-red.log`
  - GREEN: Go backend packages, finished-receipt service/API tests, Vue helper tests (5/5), Vue suite (1,569/1,569), production build, changed-file checks
  - Browser: isolated local fixture checked grouping, warehouse label, aggregate quantity, source note, one successful Stock Entry and one work-order quantity rejection
  - Manual: `orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`, `orderapp-remote/docs/OPERATION_MANUALS.md`
  - Review/acceptance: `orderapp-remote/docs/acceptance/2026-10-23-completion-merged-inbound.md`; no real inventory writes
- Development: deployed at `3a2169997fba68e9ab6322adf447d7aa66ac8b64`; runtime and authenticated feature route verified. DEV-858 through DEV-861 are done; PR-725 remains review for Van acceptance.
- Production: deployed `7883f1aa3beb0f5ab76646758f8b88075484d168` on 2026-10-24 after cache and archived journal cleanup. Full release gates and authenticated feature/API checks passed; 10 task quantity projections and finished-receipt database aggregates unchanged. Rollback image: `kferp-orderapp-rollback:production-20261024084152-7883f1aa3beb`. Evidence: `orderapp-remote/docs/acceptance/2026-10-23-completion-merged-inbound.md`.
- Last update: 2026-10-24
- Notes: reserve_req_id.sh identified PR-725; auto-claim failed on the existing macOS awk multiline argument, so this entry was reserved manually.

### PR-726-FINISHED-RECEIPT-CORRECTION
- Branch: codex/finished-receipt-correction-20261024
- Owner/session: Codex / current receipt correction
- Status: delivered to development and production; Van business acceptance pending
- Scope: 入库页可审计报工更正；冻结规格与仓名；按库存货主合组；部分入库与重试保护。
- Verifier: targeted Go API/database concurrency+inventory tests GREEN; Go all GREEN; Vue 1,573 GREEN and production build; isolated browser verified. Full DB API 17 pre-existing failures reproduced on origin/develop.
- Deployment: PR #287 / develop 7615ce4e and PR #288 / main f4303055 deployed by formal scripts; runtime, static bundles, manuals and read-only receipt list verified. Rollback: kferp-orderapp-rollback:production-20261024103714-f4303055f4c2. Evidence: orderapp-remote/docs/acceptance/2026-10-24-finished-receipt-correction.md.
- Acceptance: Van; real quantities entered by site staff, no automatic production data repair.

### PR-728-PRODUCTION-AUTO-COMPLETION
- Branch: codex/production-auto-completion
- Status: delivered to development and production; Van business acceptance pending
- Scope: 自动用料、工序交接、完成即入库；无半成品分类；实际超产/少产；差额更正与历史核对。
- DEV: DEV-869-EXECUTION-RULES, DEV-870-COMPLETION-LEDGER, DEV-871-CORRECTION, DEV-872-WORKSTATION, DEV-873-DELIVERY
- Verifier: full Go PASS; Vue 1,587 PASS + build; isolated completion/conversion/reconciliation API PASS including concurrency, rollback, stock/cost/audit. Broader DB failures match base. See acceptance evidence.
- Deployment: PR #295 / develop d3c72ce4 and PR #296 / main f2a5e242 deployed. Server isolated API PASS; production runtime/static resources/readonly snapshots verified. Rollback production-20261024144032-f2a5e242a36d. Evidence: orderapp-remote/docs/acceptance/2026-10-24-production-auto-completion.md.
### PR-731-PRODUCTION-COMPLETION-SIMPLE
- Branch: `codex/production-completion-simple-20261025`, based on latest `origin/develop` at `7f77b824c`.
- Scope: direct receipt from recorded completed output; simplified roasting completion to output-only form; auto-use from actual frozen batch input/BOM; explicit incomplete-BOM block; plan preparation shortage/replenishment entry; preserve grouped packaging.
- Receipt fix branch: `codex/legacy-completed-output-receipt-only`.
- Status: receipt-only fix verified and integrated to `develop` at `ca71a75b797ee097c62944b9324690444e595715`; development deployment complete. Read-only browser confirms the target work-order action/help text. The real work order was not submitted; isolated-data browser click-through and broader requested flow regression remain pending. Main/production are gated on browser acceptance.
- Development precheck: root disk 22 GB available (62% used), deployment lock free, development app and PostgreSQL containers running. No cache cleanup needed.
- Production boundary: no business writes. Production checks remain read-only.
- Development deployment: `KFERP_SKIP_MINIAPP_EXPORT=1 ./deploy_orderapp.sh development`; app running, PostgreSQL healthy, `/app/login` 200, `/app/` 303, Vue shell route 200. Bundle `ProductionFlowView-7GvqZEy3.js` and production manual present. Rollback source `/opt/stacks/erp/orderapp.backup.deploy-20261026011914-ca71a75b797e`; image `kferp-orderapp-rollback:development-20261026011914-ca71a75b797e`; root free space about 18 GB, no cache cleanup.
- Browser/API boundary: browser inspection was read-only. Isolated PostgreSQL/API test verified direct receipt of recorded output without additional material consumption; no click-through on the non-isolated target work order.
- Evidence: `orderapp-remote/docs/acceptance/2026-10-25-production-completion-simple.md`; `orderapp-remote/docs/acceptance/2026-10-26-legacy-output-receipt-only.md`.

### 2026-10-26 开发环境未完成工序点击整改（PR-731 后续）
- Branch: `codex/legacy-packaging-zero-input`, based on `origin/develop@bc9d113a8b8df5ce0a02a3977d6f2bf0364fb2b1`; current base worktree head before local fixes: `97dd406a36c3c75121b33b2aae6cf49baf3be749`.
- User request: 在开发环境逐工位点击未完成工序，集中收集并修复问题，全部可执行流程验收后再部署。
- Browser RED findings: 布勒两批完成报退役输出 SKU 765/冻结规格错误；包装 WO `…0111` 报冻结规格错误；PR-616 研磨卡 67 点击完成未打开表单；工位概览的 500 条完工历史限制会隐藏活动卡，并将含已结束工序的工单合成为虚假“工单准备”。开发库只读确认目前有 7 张活动卡（布勒 2、PR-616 3、包装台 1、未绑定工位的烘焙卡 57 共 1）；总览中另外 12 条是合成占位。当前开发环境没有提交这些失败操作。
- 全工位复点补充：盒装包装卡 71 默认 1 盒，点击提交得到明确缺口“初晓-挂耳包 10 袋，可用 0 袋”；挂耳包装卡 72 缺上游研磨产出的 10g 咖啡粉，卡 73 预计产出 0.1kg 且齐料；卡 73 的完成按钮点击没有打开表单。卡 57 同时缺孟连水洗A 13.327kg、无负责人，且路线未确定布勒或智烘及容量拆批。其他工位过滤为空；全厂总览不含未分配卡，须额外查看“未分配工位”。
- Local fixes: 允许按冻结产品/BOM 规格与归档变体验证旧产出身份；打开所有可执行卡的完成表单；按身份/货主/仓库/单位拆分计算齐套量；工位概览优先读取活动卡、再带入所需历史，并避免已结束工序的假准备任务。操作手册与基线验收记录：`orderapp-remote/docs/OP_MANUAL_PRODUCTION.md`、`orderapp-remote/docs/acceptance/2026-10-26-development-workstation-clickthrough.md`。
- Verifier: isolated PostgreSQL application/postgres production suites and focused HTTP read-model/operation completion regressions pass (see acceptance record); `scripts/verify_kferp.sh backend` passes across all Go packages; Vue **1,595/1,595** and Vite production build pass; `scripts/verify_kferp.sh changed` passes. Build retains the existing PDF preview chunk-size warning.
- Status: implementation/tests/manual/acceptance evidence updated locally; `origin/develop` advanced to the feature base `97dd406a3`, so no rebase conflict is present. Not yet committed, pushed, merged, or deployed. Next gate is commit/push, integration to current develop, development deployment, then browser click-through of every active task in operation order and read-only verification of inventory, operation documents, cost and audit logs. Genuine missing roster/WIP or quality blocks remain visible and must not be bypassed. No main/production release is requested or authorized in this follow-up.
### PR-740-CUSTOMER-FEES-BILLING-LEDGER
- Branch: `codex/customer-fees-billing`; base `origin/develop@aa4e792a54b9`.
- Owner/session: Codex / 客户费用流水与正式出账单据。
- Status: implementation, unit/API/PostgreSQL verification, manuals, acceptance evidence, main integration and production delivery complete at `e89799f900cd2e334678f233b808d62d3136f253`; product acceptance remains with Van. Wu Guohong's record is absent from the development customer dataset; production migration evidence is recorded in the acceptance file.
- Scope: 费用改为合计未付、未出账、已出账；支持筛选、勾选、预览并确认出账，保留历史账单，提供账单详情、Excel、带公章 PDF。
- DEV: DEV-PR740-01 未出账/已出账查询与金额汇总；DEV-PR740-02 费用预览、正式出账、来源锁定与幂等；DEV-PR740-03 账单详情、Excel/PDF 与公章设置；DEV-PR740-04 Vue 界面、手册、验收和开发交付。
- Verifier: RED captured for missing migration API; targeted PostgreSQL/HTTP/Excel/PDF Go tests pass; serial full Go suite `GOMAXPROCS=1 GOFLAGS=-p=1 go test -p 1 ./...` passes; Vue `node --test` 1643/1643; Vite build passes with existing large PDF chunk warning; 70-line Chinese PDF sample rendered and inspected across first, continuation and last pages. Default-parallel Go tests with a local shared test database hit fixture/schema conflicts and shared-memory exhaustion. See `orderapp-remote/docs/acceptance/2026-10-27-customer-fees-billing.md`.
- Deployment: merged `origin/develop@d5208d5c1388c45a378f2fc94a3627bfc2acfeb2` into `main@bbee1003a682505c67735c7013e7cf70c597f836`; runtime commit `e89799f900cd2e334678f233b808d62d3136f253`. `KFERP_SKIP_MINIAPP_EXPORT=1 ./deploy_orderapp.sh production` passed Vue/Vite tests and build, 436 Mini Program tests/typecheck/build and 24-page check, server Go tests and Docker-image Go tests. Production app is running with restart count 0; PostgreSQL is healthy; `/app/login` returned HTTP 200 and the protected billing API returned HTTP 401 anonymously. Source rollback `/opt/stacks/erp-production/orderapp.backup.deploy-20261027214517-e89799f900cd`; rollback image `kferp-orderapp-rollback:production-20261027214517-e89799f900cd`; pre-release DB dump `/opt/stacks/erp-production/backups/pre-customer-fees-billing-20261027.dump` (15,155,525 bytes; SHA-256 `87411f1630bd9c2228223ce687c421e3ce56ac098b887176539c37dd2fac1a0f`). WeChat was not uploaded or published.
- Notes: 订单款项只计未收余额；生产启动迁移已将吴国宏客户 ID 488 的 2 笔旧草稿（合计 ¥26.20）标记 reversed，释放 4 条费用来源关联，两笔 `legacy_draft_release` 操作日志可查，遗留草稿数为 0。未生成正式账单、未登记收款；未发布微信小程序。

### PR-744-SHARED-CUSTOMER-WORKBENCH
- Branch: `codex/customer-shared-workbench`; base `origin/develop@d8b893f91`.
- Status: development deployment verified; PR is in Van review, DEV-PR744-01..04 done. Real customer-account and device acceptance remain pending.
- Scope: cumulative retained purchases/receipts and combined shortage; new retained purchases unpaid; unify customer and internal fulfillment workspace with customer-scoped permissions.
- DEV: DEV-PR744-01 cumulative stock and shortage; DEV-PR744-02 retained-order unpaid creation; DEV-PR744-03 shared customer workspace and isolation; DEV-PR744-04 tests, documentation and development deployment.
- Verifier: RED/GREEN isolated PostgreSQL, customer and miniapp API isolation, Vue DOM/runtime; full Go, Vue 1649/1649, miniapp 437/437, typecheck and development build. Evidence: `orderapp-remote/docs/acceptance/2026-10-28-shared-customer-workbench.md`. Real customer-account and device acceptance remain separate; no production or WeChat release.
- Development deployed code `3824720567c7e71a8b49be8ffa720f926328c1f4`; prior source `/opt/stacks/erp/orderapp.backup.deploy-20261028135840-3824720567c7`, rollback image `kferp-orderapp-rollback:development-20261028135840-3824720567c7`. Staff browser checked 42 purchased, 0 received, gap 1 at quantity 43 and hidden payment fields; no business submission. Login 200, protected API 401/200, requirement marker present.

### PR-743-DIRECTSHIP-ENTRY-ADDRESS
- Branch: `codex/directship-entry-address`; base `origin/develop@5cba74c0d`.
- Status: development delivery complete; PR-743 in Van review, DEV-PR743-01..04 done.
- Scope: show stock/on-demand entry buttons directly, remove the obsolete fulfillment import UI and its exclusive code, eliminate manual preview interaction, use address book selection and display a single recipient line.
- DEV: DEV-PR743-01 dispatch entries and mode isolation; DEV-PR743-02 remove old import module; DEV-PR743-03 address book and submission validation; DEV-PR743-04 verification, manuals and development delivery.
- Verifier: RED/GREEN mounted Vue, safe preview/submit API behavior, customer scope, build, manual and development smoke. Preserve shared services and historical data; no production or WeChat release.
- Deployment: `develop@101fc5c84e74e5383f923258d754abc6bda07448` via `KFERP_SKIP_MINIAPP_EXPORT=1 ./deploy_orderapp.sh development`; source backup `/opt/stacks/erp/orderapp.backup.deploy-20261028105213-101fc5c84e74`, rollback image `kferp-orderapp-rollback:development-20261028105213-101fc5c84e74`. Login 200, protected API 401/200, old import endpoint 404; PR review and all four DEV done. Browser checked both direct modes, single-line address selection and restored draft without business writes; test customer has no on-demand price table, so no real order was submitted.

### PR-742-FREIGHT-DIRECTSHIP-UNPAID
- Branch: `codex/freight-directship-unpaid`; base `origin/develop@424ab2a9c`.
- Status: development delivery complete; PR-742 in Van review, DEV-PR742-01..04 done. Real-device miniapp acceptance and a successful live freight quote with an appropriately configured development customer remain pending.
- Scope: stop repeated freight previews, expose stock purchase in ERP direct ship, and support customer fee date ranges and all unpaid balances in page and exports.
- DEV: DEV-PR742-01 freight preview stability; DEV-PR742-02 stock purchase entry; DEV-PR742-03 unpaid sources and exports; DEV-PR742-04 fee filters, manuals and development delivery.
- Verifier: mounted component and API/PostgreSQL tests, Mini Program tests/build, PDF/Excel checks, Vue build and development smoke. Production and WeChat release excluded.
- Deployment: `origin/develop@5e61adc9bf80d32c12f1348a00f77a453e3a20b3`; `./deploy_orderapp.sh development`; source backup `/opt/stacks/erp/orderapp.backup.deploy-20261028101746-5e61adc9bf80`, rollback image `kferp-orderapp-rollback:development-20261028101746-5e61adc9bf80`. Development service running, database healthy, login 200, protected API 401 unauthenticated and 200 authenticated. Browser verified stock purchase opens the existing retained-stock order with the selected customer and warehouse, return to draft, and on-demand mode; no order submitted. Selected test customer's freight configuration and on-demand price table are missing, so successful real quotes were not verified.
- Development Mini Program package: `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev`, zip `/Users/yiiiple-work/KFerp-miniapp-PR742-development.zip`, manifest 96 files and 24 pages, development API; prior package backup `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev.backup-20261028102841-5e61adc9bf80`. No WeChat upload or release.

### PR-741-CUSTOMER-MINIAPP-FEE-LEDGER
- Branch: `codex/customer-miniapp-fee-ledger`; base `origin/develop@d5208d5c1`.
- Owner/session: Codex / 客户小程序费用明细与下载改造。
- Status: technical delivery complete on `develop`; PR-741 is in Van review. Local and deployment checks pass. The development Mini Program is open in Developer Tools at its guest login flow; customer fee-page and real-device visual acceptance remain with Van because no authenticated development customer session or active phone mirror was available.
- Scope: remove the miniapp reconciliation panel; group current-period goods and fees by order; expose shipment metadata; download full-period grouped PDF/Excel; capture optional settlement weight and pickup time on future shipping-return imports.
- DEV: DEV-PR741-01 period/source aggregation and shipment association; DEV-PR741-02 optional import metadata and legacy template compatibility; DEV-PR741-03 miniapp ledger and full-period PDF/Excel; DEV-PR741-04 customer-isolated API, manuals, acceptance, and development delivery.
- Verifier: RED recorded for missing order-fee grouping/import metadata and stale miniapp interactions; full `go test ./...`, `scripts/verify_kferp.sh changed`, isolated PostgreSQL `TestCustomerAccountHistorySummaryFeesAndIsolation`, API, Excel and PDF tests pass; miniapp 72 files/436 tests, typecheck and development build pass; Vue shipping-return runtime 5/5 and Vite build pass; 70-line PDF rendered to 5 pages and first two pages visually checked. Deployment smoke: containers running, unauthenticated API 401, authenticated API 200, PR-741 and DEV-PR741-01..04 visible with PR in review and all DEV rows done. Developer Tools opens the development package and guest home with zero reported issues; the fee page needs a customer login for visual confirmation.
- Manuals: `orderapp-remote/docs/OP_MANUAL_CUSTOMER_FULFILLMENT.md`, `orderapp-remote/docs/OP_MANUAL_CUSTOMER_PORTAL.md`, `orderapp-remote/docs/OP_MANUAL_SHIPPING_RETURN.md`, miniapp profile guidance. Acceptance: `orderapp-remote/docs/acceptance/2026-10-28-customer-miniapp-fee-ledger.md`.
- Deployment: feature commits `b398a5e19` and `0d0c34bae` are pushed; `origin/develop` and development runtime are `0d0c34bae9dc180dd9e89daeb75fb21de4a34d55`. `KFERP_SKIP_MINIAPP_EXPORT=1 ./deploy_orderapp.sh development` completed; only `erp_orderapp` was rebuilt/restarted. Previous source retained at `/opt/stacks/erp/orderapp.backup.deploy-20261028003830-0d0c34bae9dc`; rollback image `kferp-orderapp-rollback:development-20261028003830-0d0c34bae9dc`. Development Mini Program package from `b398a5e19` is at `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev` (24 declared pages; 96 manifest files); no WeChat upload/review/publication, production release, or historical shipment backfill.

### PR-739-CUSTOMER-FEES-MONTHLY-SHIPPED-COLOR
- Branch: `codex/shipped-fees-monthly`; base `origin/develop@6626c6a47b79`.
- Owner/session: Codex / 客户费用月结与已发货订单颜色。
- Status: implementation, manuals, verification, development deployment, browser checks and production read-only data reconciliation complete; awaiting Van's product acceptance.
- Scope: unpaid rows stay red; shipped+paid rows turn green; customer fee view classifies order money, posted freight and dropship service fees; monthly statements support selectable types and periods; remove legacy fee-area dropship buttons.
- DEV: DEV-PR739-01 order row color; DEV-PR739-02 fee recognition and visibility; DEV-PR739-03 mixed/separate settlement source links, duplicate guards and audit; DEV-PR739-04 Vue, manuals, verification and development delivery.
- Verifier: `scripts/verify_kferp.sh backend` (with DB integration tests selected separately) passes; `scripts/verify_kferp.sh frontend` passes 1,638 tests and Vite build; live PostgreSQL tests cover selected source snapshots, partial payment, legacy total fallback, dropship exclusion, overlap/idempotency, audit, customer account read, operations workbench, and processing-billing reversal; `scripts/verify_kferp.sh changed` passes. Acceptance: `orderapp-remote/docs/acceptance/2026-10-27-customer-fees-monthly.md`.
- Deployment: feature commit `7701bbae5d8845446a485436175439d9c0953c25` and tracking/evidence commit `2b52d05279643ead7593f72010baf9b45a30dee4` are integrated into `develop`; development runtime was `2b52d05279643ead7593f72010baf9b45a30dee4`, deployed with `KFERP_SKIP_MINIAPP_EXPORT=1 ./deploy_orderapp.sh development`. Development checks included HTTP 200/401, authenticated PR/DEV markers, fee-period options, default charge types, removal of old dropship controls, and unpaid-shipped red / paid-shipped green row colors. Production was subsequently deployed at `e89799f900cd2e334678f233b808d62d3136f253`; app running/restarts 0, PostgreSQL healthy, login HTTP 200, anonymous protected API 401. Deployment, database backup and migration evidence are in `orderapp-remote/docs/acceptance/2026-10-27-customer-fees-monthly.md`.
- Historical development rollback evidence: source backup `/opt/stacks/erp/orderapp.backup.deploy-20261027163016-2b52d0527964`; image `kferp-orderapp-rollback:development-20261027163016-2b52d0527964` was later removed during user-approved cleanup.
- Notes: Van confirmed that only each order's unpaid balance enters the settlement receivable, with receivable/received/unpaid shown per order. The earlier production reconciliation was read-only and left draft batches unchanged; the later production startup released two legacy draft batches for customer 488 to unbilled fees and wrote two audit rows. No formal bill or collection was created at that deployment. WeChat release remained excluded.

### PR-746-BILL-ORDER-DETAIL-SHARE
- Branch: codex/bill-detail-share; base origin/develop.
- Status: included in development runtime `1d1cf3aeec71518a36212623865859a0bb2ad798`; local Go, PostgreSQL and frontend tests passed. Development browser recheck verified the default seal in preview and downloaded PNG; Van acceptance is pending.
- Scope: billed order goods, actual freight, service details and share image.
- DEV: DEV-PR746-01 detail snapshots; DEV-PR746-02 page and exports; DEV-PR746-03 manuals, validation and development deployment.
- Verifier: TDD helper, database snapshot and source association tests, API and UI checks, Excel/PDF/PNG consistency and stamp visual verification.
- Notes: macOS awk failed to claim PR ID; recorded here and in requirement seeds.
### PR-748-BOM-START-CONSUMPTION
- Branch: `codex/bom-start-consumption`; base `eba63ae30`; `origin/develop@0d8a1af19` integrated into feature; refresh again before integration.
- Status: implementation and integration testing in progress; not merged or deployed. Van explicitly authorized complete feature → develop → development deployment; production release and PP-0000000018 business actions excluded.
- DEV: DEV-PR748-01 policy/start; DEV-PR748-02 balances/adjustments/cost; DEV-PR748-03 Vue/creator; DEV-PR748-04 manuals/acceptance/development delivery. PR remains awaiting Van acceptance.
- Implemented locally: new-order policy freeze and deterministic route defaults, single/group atomic starts, FIFO input/component cost allocations, partial reporting without consumption, original-batch returns and reversal, source-only BOM API/UI, start/adjustment/group Vue forms, old-path guards and rollback write-pause setting. These remain subject to full integration review.
- RED/GREEN evidence: missing start/reversal/source routes; new policy initially `legacy`; missing group actual processed inputs; group UI mixed pending/running/legacy; missing additional stock permissions; core start two-batch, allocation, adjustment/reversal/restart and plan→start→report→receipt tests GREEN on isolated PostgreSQL port 55439. Vue build GREEN; stale legacy-only UI assertions being updated.
- Additional evidence 2026-11-04: isolated production-template snapshots passed coffee and four-layer drip creation → plan → start → report → receipt with audit and cost checks, and reuse of roasted beans, powder and bagged product; originals unchanged. Two batches and following sorting, partial reporting/return/reversal, FIFO cost, issued-WIP source, failed audit/stock/quality/owner/version and concurrent idempotent starts pass dedicated PostgreSQL checks. Direct creation and original-batch product returns pass. Full Vue 1705/1705, build and no-database Go verifier pass.
- Full database comparison: feature 185 failing existing tests, same develop baseline 186; every feature failure reproduced in the baseline. Full database suite is not green; details in `orderapp-remote/docs/acceptance/2026-11-04-bom-batch-start.md`. Requirement seed restart preservation separately RED/GREEN.
- Verifier pending: latest requirement-seed change and deployment guards; browser; final develop synchronization, integration, development deployment and isolated business rehearsal. Basic Go tests are not delivery acceptance.
- Read-only template audit 2026-11-01: production template #1 咖啡烘焙豆商品 revision24/version10; #2 挂耳咖啡商品 revision27/version9 has four BOM layers. Development #2/#5 are older/different two-/three-BOM templates. Do not overwrite or upgrade either environment's templates; use isolated snapshots of the production templates for the required acceptance flow.
- No production business writes, no original template mutations, no merge/push/deployment performed by this task yet. PR-748 absent from development requirement table on read-only check.


## PR-STOCK-TRANSFER-SOURCE-OPTIONS（2026-11-01）
- Branch: `codex/stock-transfer-warehouse-options`; DEV: `DEV-STOCK-TRANSFER-SOURCE-OPTIONS`.
- 转仓商品和 BOM 规格按每条明细出库仓库存筛选；切仓清除商品；完整读取库存分页。保留过账时库存/质检校验。
- Verifier: `node --test orderapp-remote/frontend-vue-shell/src/lib/stock-transfer-options*.test.js`; `scripts/verify_kferp.sh frontend-tests`; `scripts/verify_kferp.sh frontend-build`; `go test ./internal/interfaces/http/stock ./internal/application/stock`.
- GREEN: frontend tests 1681/1681, frontend build, full backend, stock API, and local browser fixture. Production observed read-only; no production stock document or business data changed. Development/production deployment not performed.

### PR-WECHAT-SUBSCRIPTION-ADMIN-20261112
- Branch: `codex/wechat-subscription-admin-20261112`；状态：开发中，隔离验证、开发部署和 Van 验收待完成。
- 范围：后台按客户、员工和手机号检索并逐小程序身份查看服务号绑定、关注和通知选择；指定账号下次进入小程序时提醒重新选择，不代替用户打开通知。
- DEV：`DEV-WECHAT-SUBSCRIPTION-ADMIN-01` 受权查询、单人提醒及审计；`DEV-WECHAT-SUBSCRIPTION-ADMIN-02` Vue 页面；`DEV-WECHAT-SUBSCRIPTION-ADMIN-03` 验证、手册与交付。
- 安全约束：手机号不能自动证明微信身份；同客户多个账号分别显示；用户关注、绑定及主动选择均须本人完成。全体提醒继续保留，单人提醒不发送微信、不改变原订阅。
- 待验证：隔离 PostgreSQL 和 API、手机号歧义、身份及权限隔离、用户与后台并发选择、审计、前端和构建、开发环境界面。生产发布和微信正式发布另行处理。

### PR-NOTIFICATION-CHOICE-20261111
- Branch: `codex/order-wechat-notifications-20261108`; status doing. 首次/后台请求重选时提示；明确拒绝和稍后处理；服务号绑定与选择分开，不自动授权。DEV-NOTICE-CHOICE-01/02/03 分别覆盖后端、小程序、后台及验收。验收：状态隔离、重选并发、授权与日志、登录/深链、错误、前端与小程序构建。生产部署未授权。
- Development: 已合入并部署 `develop@6879bb2ce54165e711e3f65044606b712d800685`；开发小程序包 `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev`。运行检查通过；微信开发者工具已观察首次提示及稍后选择后的页面切换，真机和用户验收待确认。服务器磁盘剩余约 784 MB，需安排容量处理。本次未部署生产，也未上传或发布微信小程序。详见 `orderapp-remote/docs/acceptance/2026-11-11-notification-choice.md`。
- `scripts/reserve_req_id.sh --claim` 在 macOS awk 报错且未写入；上游数值编号已并行使用，采用唯一语义编号避免冲突。

### PR-750-ORDER-WECHAT-NOTIFICATIONS
- 生产账号 285 已绑定并开启通知，所选包含四类目标通知；四条虚拟测试各发送一次、微信回执均 success，Van 回复收到。账号 90 原绑定已转移；具体业务单据详情及生产群实测仍未通过，自动发送仍关闭。
- Van 明确选择解除账号 90 并改绑 285；生产 ERP 显示账号 90 已解绑，公众号订单查询停止。账号 285 的手机确认及通知偏好尚待完成，不能记为改绑成功。
- 生产实测：账号 285 扫码的微信已绑定账号 90，未改动该绑定；向账号 90 发送四类虚拟测试，微信回执均 success，Van 确认四条均收到并看到测试字样，点开一条可进入小程序订单通知页。这些测试未绑定具体单据，不能作为详情验收或账号 285 绑定通过；群控件仍不可读，自动发送保持关闭。
- 2026-11-11 生产测试跟进：Van 确认服务号回调指向生产并要求使用生产小程序实测；生产四模板及已审接单/发货状态已保存，自动发送仍关闭。账号 285 未通过绑定、关注及通知设置校验，首次到账虚拟测试被拦截、未发送；真实送达和群实测尚未完成。固定虚拟内容可能与所选详情不一致，须修复或核对后才能确认通过。
- 2026-11-11 最新现场跟进：Van 确认“已接单”“已发货”状态值审核通过，开发环境已分别保存这两个已审核值；“部分发货”仍待审核及单独实测，不能视为已发货。开发小程序账号 168 仍待完成服务号绑定；“口加生产”微信群的聊天控件目前不可读，服务号和群真实发送及回读验收均未完成。Van 要求提交下单、生产开始、生产完成、取消四类服务号模板暂缓，列为 TODO；不得将这些缺项记为已交付。PR/DEV 继续保持 doing。
- 2026-11-11 跟进：DEV-PR750-05～07 正在实现逐笔收款、出账、接单、逐次发货及分渠道配置；上述 2026-11-08 发布证据不代表本次跟进已部署或通过。Van 提供的接单和发货状态枚举截图均为审核中；真实服务号与生产群送达尚待逐项核验。
- 2026-11-11 开发交付：运行版本 `228c6394dd38ae27481e6fd88c5a291f97980f5a`，容器运行且数据库健康；四个服务号模板字段已在开发环境保存，两个自动发送开关关闭。实际服务号及“口加生产”群送达、指定测试账号绑定、模板枚举通过情况仍待验证，PR/DEV 保持 doing。开发小程序包 `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev`，未上传微信平台。
- 同日补充：新订单首笔收款、请求幂等与管理员核查解除已经完成本机验证，待重新合并与部署；未收款新单在嵌入/复制页面断网后重复创建的既有风险尚未覆盖。开发工具已打开测试账号 72，但二维码失效且绑定未完成。
- 首款补丁已发布开发环境：运行版本 `116d2b80679c059d321e5a11d4e52ed30f709f51`，ERP-only 保留 `228c6394dd38` 小程序包（小程序源码未变）；应用 running/restarts 0，数据库 healthy，登录 200、匿名通知接口 401，四个模板映射保留，服务号和群自动发送均关闭。真实微信仍未完成绑定及收发验收。
- 正式发布：Van 明确要求随 develop 完整上线，正式运行版本 `d48ad618d27d69cd099c3df4e921ce24fc19a110`；两个自动发送开关关闭、设备 0、生命周期投递 0；真实微信送达及现场验收仍未完成，小程序包已构建导出但未上传/提审/发布。
- Branch: codex/order-wechat-notifications-20261108
- Owner/session: Codex / order-wechat-notifications
- Status: automated verification and development deployment passed; live WeChat acceptance pending
- Scope: 六节点服务号通知、原微信群 Mac 发送端、身份授权、可靠投递与订单深链。
- Verifier: Go unit/API/PostgreSQL integration; Vue/miniapp node tests/build; Swift tests; six real channel notifications with test-only recipients.
- Manual: orderapp-remote/docs/OP_MANUAL_NOTIFICATIONS.md
- Deployment: feature pushed and integrated into develop; development runtime `184ae0944e34bf8d33e8726ba2ece0cbbcb4e7f1` via `./deploy_orderapp.sh development`. Source backup `/opt/stacks/erp/orderapp.backup.deploy-20261108173725-184ae0944e34`; rollback image `kferp-orderapp-rollback:development-20261108173725-184ae0944e34`. External delivery stays disabled until verified.
- Runtime evidence: notification APIs reject anonymous access (401); authenticated configuration/manual/PR/DEV/shell return 200. App running with 0 restarts; database healthy; notification static bundle and development Mini Program release identity match. Both automatic switches off, 0 devices, 0 deliveries. Root entry redirects 303 to the existing public Vue shell; API auth is verified separately.
- Mini Program: development artifact exported to `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev`, 100 manifest files and 25 pages. No platform upload/review/publication. Prior artifact retained at `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev.backup-20261108174902-184ae0944e34`.
- Last update: 2026-11-08
- Notes: reserved PR-750 after macOS awk claim failure. Van confirmed test group “口加生产” and official account “棵凡咖啡-服务号”, and manually closed the storage warning. Current WeChat observation is still a blank window with no readable chat controls, including after raising it. Public-platform browser access was explicitly blocked by the site safety policy; no workaround attempted. No real notification sent; suitable order templates, readable target chat and live acceptance remain pending.
- Evidence: orderapp-remote/docs/acceptance/2026-11-08-order-wechat-notifications.md; DEV-PR750-01 through 04 remain doing for live acceptance.
### PR-MINIAPP-HIDE-ORDER-20261110
- Branch: `codex/hide-customer-order-20261110`；状态：开发中，隔离验证、部署及 Van 验收待完成。
- 范围：管理员对指定客户、指定订单记录可恢复的小程序隐藏标记；隐藏不按订单关闭状态批量推断，不新增客户按钮或 ERP 页面入口。
- DEV：`DEV-MINIAPP-HIDE-ORDER-SCOPE` 精确过滤与首页汇总；`DEV-MINIAPP-HIDE-ORDER-AUDIT` 管理员隐藏/恢复及日志；`DEV-MINIAPP-HIDE-ORDER-REVIEW` 历史保护、测试与手册。
- 验证待执行：客户隔离、分页及统计一致、重复隐藏与恢复、越权拒绝和日志；ERP 订单、账单、库存、生产历史保持不变。正式业务操作和现场验收单独记录结果，不预填通过。
### PR-SPEC-PRICING-GROUPS-20261111
- Branch: `codex/spec-pricing-groups-20261111`；GitHub PR: #336；Status: 隔离验证中，用户验收待完成。
- Scope: 商品规格模板入口、规格计价组及客户价格表按组试算、发布与代发使用；不修改生产 BOM。
- DEV: `DEV-SPEC-GROUP-NAV`、`DEV-SPEC-GROUP-API`、`DEV-SPEC-GROUP-PRICING`、`DEV-SPEC-GROUP-DELIVERY`。
- Verifier: 定向单元/API RED/GREEN、前端测试和构建、隔离数据库完整代发 HTTP 及浏览器模拟验证；成本与生产手册已更新。最终合并及部署验证待完成。
- Deployment: 未部署。


### PR-767-FINANCE-DAILY-LEDGER
- Branch: `codex/finance-daily-ledger-20261112`；Owner: Codex；Status: 开发环境已部署，Van 验收待完成。
- Scope: 财务订单实际成本归集、每日流水曲线、月结快照和来源追溯。
- DEV: `DEV-PR767-COST`、`DEV-PR767-API`、`DEV-PR767-UI`、`DEV-PR767-DELIVERY`。
- Verifier: 隔离 PostgreSQL 财务应用/仓储/HTTP/权限通过；无数据库 Go 全套、Vue 2022 项与构建通过；隔离数据桌面 Chrome 页面核对通过，开发环境核验待完成。
- Deployment: ERP-only development `3d752542b5ee40eb5df43b15d825932552f069c1`；登录 200、财务首页和流水 API 200、匿名流水 401、PR-767 为 review、DEV 已完成，10 月流水 39 条（待核算 13 条）；回滚源码 `/opt/stacks/erp/orderapp.backup.deploy-20261113001349-3d752542b5ee`。生产未部署。

### PR-767-WORKSTATION-CARDS-READINESS
- Branch: `codex/workstation-card-readiness-20261112`；Status: 正式环境已部署，用户验收待完成。
- Scope: 工位卡片精简、已投入物料齐套、工单冻结信息和工位导航。
- DEV: `DEV-PR767-READINESS`、`DEV-PR767-CARDS`、`DEV-PR767-DETAIL`、`DEV-PR767-VERIFY`。
- Verifier: RED/GREEN、隔离数据库及 API、桌面窄屏、构建和手册；生产业务只读。
- Deployment: ERP-only production `577cff15bbef289eb1b3aad69fd1bf94d2af68a2`；正式页面只读核对任务状态和投入数量，小程序包保留。已合并 develop。

### PR-768-ORDER-OTHER-FEE
- Branch: `codex/order-other-fee`；Status: review（正式环境已部署，待 Van 业务验收及微信正式版发布）。
- Scope: 员工销售录单增加每单一笔其他费用；应收、实收、销售单与客户账单一致。
- DEV: `DEV-PR768-ORDER`（保存与金额保护）、`DEV-PR768-ENTRY`（网页与员工小程序）、`DEV-PR768-DOCUMENTS`（销售单及客户账单）、`DEV-PR768-VERIFY`（验证与交付）。
- Verifier: Go 后端、Vue 2074 项、员工小程序 542 项、两端构建、PostgreSQL 定向订单/确认/账单、销售单 PDF/PNG 核对通过。另行运行既有确认用例遇到缺失 stock_entries 的夹具错误。证据 `orderapp-remote/docs/acceptance/2026-11-20-order-other-fee.md`。
- Deployment: `./deploy_orderapp.sh development` 完成，部署代码 `1a09c4d620036a97d8e55ac9d49603283777fc1a`；登录、认证后的录单页面/API 200、匿名 API 401、真实订单编辑数据两个新字段及数据库迁移核对通过。上一版源码保留于 `/opt/stacks/erp/orderapp.backup.deploy-20261120213530-1a09c4d62003`；小程序开发包已导出至 `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev`，待微信开发者工具预览/上传。
- 2026-11-21 正式部署：`./deploy_orderapp.sh production` 完成，`main` 部署代码 `d915284d20a3227ce73b5e0d3fb69b9ff19a46e0`。服务正常，登录与认证录单接口 200、匿名 API 401、正式订单编辑费用字段及数据库新增列核对通过。生产源码备份 `/opt/stacks/erp-production/orderapp.backup.deploy-20261121001921-d915284d20a3`；正式小程序包已导出至 `/Users/yiiiple-work/KFerp-miniapp-mp-weixin`，108 个文件清单校验通过，待微信预览、上传、审核与发布。正式环境 PR 为 review、四项 DEV 均已完成。

### PR-769-MINIAPP-ORDER-SPEED
- Branch: codex/miniapp-order-speed-status
- Status: doing
- Scope: 员工订单列表、详情、编辑性能及列表付款发货状态；凭证校验
- Verifier: 单元、API、分页数据库、小程序构建与真机性能
- Manual: orderapp-remote/docs/OP_MANUAL_MINIAPP_EMPLOYEE_ERP.md
- Deployment: 待验证
### PR-WECHAT-AUTOBIND-20261122

- Branch: `codex/wechat-notify-autobind-20261122`
- Status: doing
- Scope: 服务号关注身份匹配、通知选择、后台状态和客户及销售发货验收。
- Verifier: 微信身份绑定与关注时序、通知选择权限、发货事务与收件权限、真实微信收件和跳转。
- Deployment: 开发环境已部署 `0e9bdb0f759cf5e94e69eb1683ca11ddb761866c`，开发包 `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev`；微信开放平台关联、部分发货及真实验收待完成。


### PR-775-MINI-ENTRY-CACHE
- 开发 PR #341、#343、#345。生产 PR #342、#344、#346。开发已部署 `ed65d4a6`。
- DEV-PR775-READ / DEV-PR775-MINI：录单基础资料与客户目录按配置版本复用。开发者工具每场景 20 次，选品 P95 达标，首屏 P95 超标。详见 [PR-775 验收记录](orderapp-remote/docs/acceptance/2026-11-26-mini-entry-cache.md)。

### PR-776-MINI-HOME-ORDER-SEARCH
- Branch: codex/mini-home-order-search
- DEV-PR776-HOME / DEV-PR776-HANDOFF：员工首页搜索客户、续填草稿及一次性交接。
- 验证：小程序单测、接口、类型、微信构建、开发环境及前台真机新旧包计时。
- 状态：PR #347 已合并并部署 development，提交 e43e1c099。小程序 603 项测试、类型检查、微信构建及 Go/API 回归通过，开发环境已核对需求记录和包清单。2026-11-28 Van 确认改在正式环境完成业务及真机验收。验收人 Van。

### DEV-PR776-PRICES

分支 `codex/mini-order-price-table-speed`。员工选客户后先显示并允许切换当前价格表，按 Van 要求单独发布至生产。验收记录见 `orderapp-remote/docs/acceptance/2026-11-28-mini-order-price-tables.md`。

### DEV-PR776-INLINE

分支 `codex/mini-inline-order-form`，开发基线 `711f2dfc4`，正式对照包 `c04b55e65`。员工首页选客后在当前页录单，由同一表单处理首页新建和订单详情入口。首页和录单组件均已记录 RED，首页 23 项、表单相关 64 项定向用例通过。开发者工具对照、手机返回及业务验收待核实。[验收记录](orderapp-remote/docs/acceptance/2026-11-28-mini-inline-order-form.md)

### PR-777-CUSTOMER-PROCESSING · 代加工统一开发验收（2026-12-04）
- 分支 `codex/customer-processing-unified-acceptance`，基于最新开发环境。验收人 Van。
- 13 项分别验证失败用例、定向单测和涉及的接口，然后统一部署开发环境，在员工网页、客户网页和微信开发者工具完成产品验收。
- 主功能已随 `bdc23b9507e9` 进入开发环境。网页完成 2,104 项回归，小程序完成 657 项回归。测试客户 312 的三个虚拟仓和 50 kg 来料已逐批核对。客户 313 的半公斤申请已在同单加至 0.75 kg。三端业务记录及权限收尾见 `orderapp-remote/docs/acceptance/2026-12-04-customer-processing-unified.md`。

- DEV-PR777-UX-01 已完工少产量从在产、可预订中核销；关联补产可追溯
- DEV-PR777-UX-02 散装熟豆按用途展示并校验所有代发路径的规格资格
- DEV-PR777-UX-03 重量库存流水按正确单位逐笔对账与查看来源
- DEV-PR777-UX-04 加工重量支持克精度，试算按规格显示数量与单位
- DEV-PR777-UX-05 履约订单中展示客户加工申请和生产进度
- DEV-PR777-UX-06 按实际加工顺序展示工序及投入产出
- DEV-PR777-UX-07 员工与客户按权限双向追溯加工申请与生产工单
- DEV-PR777-UX-08 代发订单详情逐票显示货品、数量、承运商及轨迹
- DEV-PR777-UX-09 申请实际加工费及客户费用汇总区分出账、结算、冲销
- DEV-PR777-UX-10 按加工申请号检索网页、小程序与综合报表的全部关联单据
- DEV-PR777-UX-11 生产管理维护代加工费用模板；财务独立处理账单
- DEV-PR777-UX-12 按客户搜索虚拟仓，门户配置可直达已开通的空仓和有货仓
- DEV-PR777-UX-13 客户来料收货后刷新对应库存类别、批次、货权与库存流水

### PR-777-CUSTOMER-PROCESSING

- 分支 `codex/customer-processing-workflow`，开发集成包括 [PR #349](https://github.com/Backstage2539/KFerp/pull/349)、[PR #350](https://github.com/Backstage2539/KFerp/pull/350)、[PR #351](https://github.com/Backstage2539/KFerp/pull/351) 及后续现场修正。发布目标为开发环境及微信小程序开发包。
- DEV-PR777-STOCK / PROCESS / FEES / REPORTS，共用[验收记录](orderapp-remote/docs/acceptance/2026-11-28-customer-processing.md)。
- 网页版 2,093 项、小程序 645 项及 Go 全包已通过。现场核对客户 310 的加工申请 PJ-0000000007 至 PJ-0000000009、挂耳计划 PP-0000000125 和代发订单 SO-20261129-001642。已确认挂耳入库 960 袋，原代发预约转实 500 袋，重复核对 0 袋；三张主工单的正式加工费合计 1,816.85 元。开发环境单号和两端导出样本随验收交付，产品表保留 Van 的业务验收。


### DEV-PR777-MINI-STOCK-ACTIONS

客户小程序库存直接发起烘焙、分装、挂耳或现货代发。分支 `codex/customer-inventory-actions`。工作流及验收数据见 [验收记录](orderapp-remote/docs/acceptance/2026-11-29-mini-stock-actions.md)。

### PR-781-CUSTOMER-BOM-GROUPS

- 开发版本 `c42ad7bcbc3e`，分支 `codex/customer-bom-groups`。已合入 develop，完成开发环境验证，待 Van 业务验收。
- DEV-PR781-CREATOR、DEV-PR781-BOMS 已完成。独立客户 316，创建记录 #90，烘焙 BOM-066824、包装 BOM-066825 和 BOM-066826。见[客户分组与生产 BOM 验收](orderapp-remote/docs/acceptance/2026-12-09-customer-bom-groups.md)。

### PR-782-CUSTOMER-MATERIAL-ENTRY
- 分支 `codex/customer-material-entry`。客户物料批量建档、分组移动和库存单据来料入库。
- DEV-PR782-ARCHIVE、DEV-PR782-GROUP、DEV-PR782-RECEIPT 已完成开发验证，待 Van 业务验收。开发环境版本 `a162584419ac`，物料 CSTM-0000000203 至 0205，入库单 SE-0000000397，流水 #725。详见 [验收记录](orderapp-remote/docs/acceptance/2026-12-11-customer-material-entry.md)。
### PR-784-PRODUCT-SPEC-SELECTION
- Branch: codex/product-spec-selection
- Status: doing
- Scope: 建品选择规格、BOM 版本与模板下发保留选择。
- Verifier: 创建器、BOM 单元和接口测试，前端构建，开发环境业务链验收。
- Deployment: pending

### PR-787-FINANCE-ORDER-LEDGER

- 分支 `codex/finance-ledger-orders`，验收人 Van。财务首页按日每张销售订单一行，点单号在原页核对商品、销售收入、成本依据。
- DEV-PR787-LEDGER 负责先归单后分页及历史快照，DEV-PR787-DETAIL 负责弹窗、成本原因和财务手册。
- 本地已通过订单跨页、部分待核算、费用与成本冲回、快照、API、2143 项 Vue 回归及两种宽度的 Chrome 弹窗操作。35 份旧开发源码已校验归档，PR #352 已合并，开发 ERP 部署 `7ec0d9b0adc63f1ace723311063961fc5f106c04`。最终 2144 项前端测试通过，开发页面核对 5 行日流水、3 商品弹窗、待核算筛选与第 2 页返回。回滚源码 `/opt/stacks/erp/orderapp.backup.deploy-20261213205446-7ec0d9b0adc6`。业务验收待 Van 确认。见[验收记录](orderapp-remote/docs/acceptance/2026-12-13-finance-order-ledger.md)。

### PR-791-PURCHASE-DRIP-TRACE
- 分支 codex/purchase-drip-trace。DEV-PR791-01/02 通过全量 Go、2149 项前端测试、Vue 构建、开发服务器隔离数据库和 Chrome 五入口验收。PR #359 已合入 develop，后续提交补齐订单详情汇总与履约费用能力校验。业务验收人 Van。

### PR-792-DRIP-FEE-LIST

分支 `codex/drip-fee-list`。DEV-PR792-01 使用数据库、HTTP、Vue 和开发浏览器核对费用列表及加工账单，业务验收人 Van。

DEV-PR792-02 对应分支 `codex/fulfillment-fee-header`。核对费用页顶部、概览的加工历史和原有费用列表，验收人 Van。

### PR-793-PURCHASE-ROAST-SUPPLY

分支 `codex/drip-roast-supply`。DEV-PR793-01 购豆加工按熟豆净缺口排烘焙，DEV-PR793-02 原草稿预览、确认与物料准备。验收人 Van。

### PR-796-GREEN-BATCHES

分支 `codex/green-cherry-batches`。DEV-PR796-01 员工授权与加工台账，DEV-PR796-02 小程序录入和列表展示。后端接口与隔离数据库测试、小程序页面交互及构建见本次提交；业务验收人 Van。

### PR-798-GREEN-BATCH-TAGS

分支 `codex/green-batch-tags`。DEV-PR798-01 标签、短号与发号追溯。DEV-PR798-02 小程序选标签、预览和编号设置。验收人 Van。

验证入口为 Go 全量测试、隔离库 `TestGreenBatchLedgerPostgresHTTP`、小程序 `greenPages.test.ts`、类型检查和微信包构建。交付目标为远端 `develop` 与 `main`。

### PR-799-GREEN-BATCH-SWIPE

分支 `codex/green-batch-swipe`。DEV-PR799-01 生豆批次左滑复制、删除与来源保护。验证入口为 greenPages.test.ts、隔离库 TestGreenBatchLedgerPostgresHTTP 和微信包构建。验收人 Van。

### PR-804-GREEN-NUMBER-PARTS

分支 `codex/green-number-parts`。批次详情显示全部有值数据，工厂编号规则支持必填标签、鲜果日期和逐批手填文本。隔离 PostgreSQL 验证见 `TestGreenBatchLedgerPostgresHTTP`，小程序交互验证见 `greenPages.test.ts`。390 像素浏览器已验证保存规则、缺值提示、预览、新建、编辑、左滑复制、链接跳转及确认删除，长袋号会换行。微信原生模拟器需登录后复核，业务验收人 Van。

### PR-801-WORKSTATION-ACTUAL-MATERIALS
- Branch: codex/workstation-actual-materials
- Scope: 产能拆分页随页滚动，挂耳逐项用料、称重包装、装盒开工，按两张库存单更正工序卡 184。
- Verifier: 分次按实际用量结转、完工确认退料、源批次成本、重复提交、页面回归。
- Acceptance: 1440px 与 390px 实测滚动、10 改 6 盒、粉耗与退料确认。隔离 PostgreSQL 接口覆盖分次报工、重试、逐批成本和历史 0.1 kg 场景。
- Historical correction: 正式工序卡 184 按 SE-0000000455、SE-0000000456 核为 180 kg，操作日志 14466。

### PR-802-COUNTED-BOX-COMPLETION
- 分支 `codex/counted-box-completion`。装盒报工按完成盒数和冻结配比结转已领商品、包材及成本。
- 验证 `TestCountedBoxCompletionFromStartedLots`，10 盒分两次报工、6 盒一次报工、重试及逐批成本守恒，保留称重包装流程。

### PR-803-PLAN-TRANSFER-STATION-CAPACITY
- 分支 `codex/plan-transfer-station-capacity`。批量调拨行内选择仓库、批次和数量；产能拆分按实际工序依赖排序，自动推荐单工位单档整批。
- 验证批次共享库存、调拨幂等、重复工序、超排与手动安排。交付目标为开发环境，业务验收人 Van。
- 验证记录：行内调拨和单档排产回归先失败后通过，隔离 PostgreSQL API 覆盖并发、重试和过账。Chrome 1440px、390px 验证同批余额、横向编辑、工序排序及手动保存后重开。手册入口为生产操作手册。

### PR-805-CUSTOMER-NOTES-RETAINED-WAREHOUSES
- 分支 `codex/customer-notes-retained-warehouses`，开发环境，验收人 Van。
- DEV-PR805-NOTES 客户档案同一工序可维护多条要求，开工时展示并冻结有效备注。
- DEV-PR805-WAREHOUSES 员工购货留厂选择客户有效仓，按保存的目标仓核算待入库和实物库存。
- 本地验收：Chrome 1440px/390px 覆盖同工序多条图文备注保存、重开与删除，以及启用客户仓筛选、切换客户、重试、编辑回显。小程序 686 项测试、类型检查及开发包构建通过。
- 接口验收重点：旧单条备注兼容、开工冻结、并发版本冲突、所选仓待入库权益及完工入库、拒绝越权或停用仓。操作手册为「生产流程」「订单销售」「小程序员工 ERP」。

### PR-806-GREEN-CARD-DIMENSIONS
- 分支 `codex/green-card-dimensions`，验收人 Van。
- DEV-PR806-CARDS 分类、维度代号与配色管理，卡片录入与列表。
- DEV-PR806-RANGES 数字区间、特殊架位、可空编号与历史批次兼容。
- 已通过 PostgreSQL 隔离接口测试、后端全量测试、小程序 688 项测试、类型检查和开发包编译。390px 浏览器验证改色、首次标签及特殊架位保存复用、建批及列表。微信开发者工具自动化连接超时，真机验收待 Van 核对。

### PR-808-GREEN-DIMENSION-TABLES
- Branch: codex/green-dimension-tables
- Owner: Van / Codex
- Scope: 共用记录表、维度链接、标签点选与删除恢复。
- Verifier: PostgreSQL HTTP、卡片交互、微信小程序构建、生产只读核对。
- Verification: Go 全量、PostgreSQL HTTP、Vue shell 和小程序用例；390px 浏览器实测建表、录入、更正、删列恢复。
- Acceptance: Van 复核；同一提交发布到开发和生产。

### PR-809-GREEN-TABLE-INSTANCES
- Branch: codex/green-table-instances
- 范围：表格模板、批次维度实例、草稿提交、安全换表及旧表归档。
- 验收人 Van。DEV-PR809-INSTANCES、DEV-PR809-MINIAPP。
- 验证：隔离 PostgreSQL 验证批次和维度的隔离、草稿重试、换表并发和旧表迁移（含照片、更正日志和旧值）。390px 浏览器验证建模板、录入、更正、取消/确认换表和跨批隔离。开发环境迁移前共用表、绑定、行和照片引用均为零。
- 开发库部署前备份：/opt/stacks/erp/backups/pre-pr809-table-instances-20261222T115803Z.dump。

### PR-810-GREEN-RECORD-METADATA
- 分支 `codex/green-record-defaults`，验收人 Van。
- 每张生豆批次表的新增记录带序号、首次保存时间、操作人。拖动后按位置自动重排序号，保留首次录入信息。已有记录按可信历史补齐。
- 开发库部署前备份 `/opt/stacks/erp/backups/pre-pr810-row-metadata-20261222T132924Z.dump`。
- DEV-PR810-ROW-METADATA。隔离 PostgreSQL 验证提交重试、换表、跨页拖动及历史兼容。微信开发者工具已用三条样本验证第 3 行拖至第 1 行再拖回，读数和操作人随原行保留。

### PR-811-GREEN-COLUMN-ORDER

- 分支 `codex/green-column-order`，验收人 Van。DEV-PR811-GREEN-COLUMNS。
- 在微信开发者工具核对短值和长备注的列宽及行高，拖动表头后重新进入核对顺序。用隔离数据库核对模板顺序继承、草稿覆盖、批次独立保存、过期版本冲突和原有行排序。晒场号只输入 33F 即可发 Y33F-01，并保留前导零、大小写和历史原号。验收人 Van。
- 开发库发布前备份 `/opt/stacks/erp/backups/pre-pr811-green-columns-20261222T155930Z.dump`。

### PR-812-GREEN-PHOTO-CACHE

- 分支 `codex/green-photo-cache`，验收人 Van，开发项 DEV-PR812-PHOTOS。
- 生豆批次和表格共用照片压缩、历史图轻量读取和按照片 ID 复用的员工本地缓存。
- 隔离 PostgreSQL/HTTP 用例通过。新传和历史样本从 5,604,818 字节压到 291,963 字节。小程序测试覆盖换图、并发下载、文件丢失、空间不足和登录切换。
- 本机 HTTP 和文件系统测试中，20 张图各冷读、热读一次，重新加载模块再读最后一张，共 20 次下载。微信开发者工具自动化连接超时，真机待验收。

### PR-819-CUSTOMER-ROAST-PJ

- Branch `codex/customer-roast-pj`，负责人 Codex，验收人 Van。开发项 DEV-PR819-STATIONS、DEV-PR819-BATCH、DEV-PR819-CLIENT。
- 范围包括客户成品选烘焙档、同批分配、工位最低量、排产、实际报工和费用。
- 验证使用隔离 PostgreSQL、HTTP 测试、Vue DOM、微信小程序单测及构建。客户操作、生产管理及操作模式手册同步。
- 合并前验证通过。常规 Go、单独 PostgreSQL 29 项、Vue 2,189 项、小程序 756 项、类型检查与构建通过。扩展回归旧失败单独在 4089aca12 对照。
- 仅部署开发环境。开发库备份 `/opt/stacks/erp/backups/pre-pr819-roast-20261225T163853Z.dump`。微信发布、生产环境和客户正式验收分开记录。
- #374、#375 合入 develop 后已部署开发环境 febcc8d28。开发站登录、履约台、手册、工位试算通过，工位最低量 100→90→100 已恢复。独立客户 330 的 PJ-0000000028 预占生豆 4 kg 一次、包材 194 件，17 盒 / 3 散袋 / 余 16 g，整单调整取消后原申请保留。小程序开发包在微信开发者工具用独立模拟数据走通。
- 实站复查发现同一工单重复展示待计划。codex/customer-roast-pj-list 仅精简网页烘焙工单列表，保留各规格进度和不同计划号。验证用例见 fulfillment-operations-dom.test.js。

### PR-820-CUSTOMER-ROAST-QUANTITY
- Branch `codex/roast-quantity-selection`，负责人 Codex，验收人 Van。
- DEV-PR820-QUANTITY，客户小程序及履约运营台增加自定义烘焙量，严格大于对应的最低产能，沿用客户工单试算、预占和生产排产。
- 验证覆盖整克精度、档位与自定义边界、旧工单、改单、过期试算、生产拆分与服务端校验、两端界面及构建。仅开发环境。
- 客户确认只选一个预设或填写一笔自定义量。例：最低档 3 kg 可以直接选，自定义必须大于 3 kg。选 4 kg 后自定义 3.5 kg，单批 3.5 kg，再选预设清空输入。
- 验证覆盖两端互斥切换、整克精度、预览、同重量不同方式、工位切换及生产报工。扩展测试有两个 TestRoastingPartialCompletionAPI 旧版报工用例返回「请逐批填写并完成任务」，在 00af0a3ee 基线上单独复现。
- 仅部署开发环境，沿用开发站独立客户 330，微信上传及生产发布不在本次范围。

### PR-823-ROAST-BY-ROUTE

- 分支 `codex/roast-by-route`，开发 Codex，验收 Van。DEV-PR823-ROUTE 按客户商品、已发布 BOM 与有效工序识别烘焙，DEV-PR823-VERIFY 孟也咖啡实际规格和隔离验证。测试通过，待开发部署及 Van 验收。
- 旧版 15 个工单规格无烘焙入口。隔离复核客户商品和 BOM 后识别 13 个袋装规格，原来的两项 pic 保留原流程。独立库存、包装最低量与测试包材价支持浏览器混装提交、调整回显、生成计划和排产。未定价时 409 拦截，未改生产配置。
- 验证 `scripts/verify_kferp.sh` changed、backend、frontend，37 项隔离 PostgreSQL 与接口测试，手册 OP_MANUAL_CUSTOMER_FULFILLMENT.md、OP_MANUAL_PRODUCTION.md。仅开发环境。
