客户履约的未出账费用可[按订单展开与勾选](OP_MANUAL_CUSTOMER_FULFILLMENT.md#履约费用)，也可[在代加工单下查看库存代发订单](OP_MANUAL_CUSTOMER_FULFILLMENT.md#在代加工单下查看库存代发订单)。正式账单的逐单小计和 Excel 分组见[导出及公章](OP_MANUAL_CUSTOMER_FULFILLMENT.md#导出及公章)。

客户交接后，在员工小程序[查看历史订单](OP_MANUAL_MINIAPP_EMPLOYEE_ERP.md#客户改派后查看历史订单)，核对原订单负责人和只读范围。

[商品创建器从客户送料开始加工](OP_MANUAL_PRODUCT_CREATOR.md#从客户送料开始加工)说明如何直接使用客户提供的熟豆做挂耳。

客户来料入库和客户托管账调整由工厂库存单据办理，见[库存作业手册](OP_MANUAL_STOCK.md#客户生豆寄存与加工库存)。库存明细及已购待入库预订见[客户履约手册](OP_MANUAL_CUSTOMER_FULFILLMENT.md#实物库存和已购待入库)。

在「财务管理 → 代加工账单」查看各客户汇总，点「客户费用」核对工序、更新模板计价或手动改费、确认出账和登记付款。详见[客户加工费核对与出账](OP_MANUAL_FINANCE.md#客户加工费核对与出账)。

在[代加工费用模板](OP_MANUAL_PRODUCTION.md#代加工费用模板)查看规则明细、通过弹窗新增模板或发布新版。锁价时可以[按客户、商品或规格搜索](OP_MANUAL_PRODUCTION.md#搜索适用商品规格)，在一条规则里多选同价的商品规格，各规格单独定档。

[客户仓成品盘点](OP_MANUAL_STOCK.md#客户仓成品盘点)说明商品规格选择、实盘总数、货主核对与预留处理。

[管理员与客户负责人代客操作](OP_MANUAL_MINIAPP_EMPLOYEE_ERP.md#管理员与客户负责人代客操作)、小程序商品弹窗及[无库存代发核价](OP_MANUAL_CUSTOMER_FULFILLMENT.md#无库存代发核价)。

客户工序图文配置、工位核对和已开工任务的历史图片见[生产手册](OP_MANUAL_PRODUCTION.md#客户工序备注)。

员工小程序鲜果加工建批、扫码查架、首页快捷筛选和列表字段见[生豆管理手册](OP_MANUAL_GREEN_BATCHES.md)。

[按客户维护规格与包材模板](OP_MANUAL_BOM_ORDER_PRICING.md#按客户维护规格与包材模板)介绍归属、新建、复制与发布。[按仓库选择包材或商品规格](OP_MANUAL_BOM_ORDER_PRICING.md#按仓库选择包材或商品规格)说明怎样搭配客户外袋和工厂滤袋。建品时缺少专用包装，可从[商品创建器](OP_MANUAL_PRODUCT_CREATOR.md#为客户选择挂耳包装)带客户新建并返回草稿。

规格与包材模板入口、规格计价组和从公共价格表生成客户多规格报价参见[成本核价手册](OP_MANUAL_COSTING.md#规格计价组和客户多规格价格表)；规格与包材模板发布和下发仍遵循生产 BOM 的既有规则。

PR-748：新工单首道工序按批确认并扣料、补退料和误开工撤销，参见[生产手册](OP_MANUAL_PRODUCTION.md#按批开工扣料新工单)、[库存作业手册](OP_MANUAL_STOCK.md#按批开工与领退料)和[商品创建器手册](OP_MANUAL_PRODUCT_CREATOR.md#创建商品后的生产准备)。

履约账单收款、撤销及库存关联订单付款状态，参见[客户履约手册](OP_MANUAL_CUSTOMER_FULFILLMENT.md#履约账单收款与撤销)。指定客户订单的小程序隐藏和恢复见[客户履约手册](OP_MANUAL_CUSTOMER_FULFILLMENT.md#指定订单小程序隐藏与恢复)。

PR-745：客户小程序订单费用、客户价格表和手机号登录，参见[客户履约手册](OP_MANUAL_CUSTOMER_FULFILLMENT.md)及[价格表中心手册](OP_MANUAL_BEAN_LIST_CENTER.md)。

库存转仓按来源仓实际规格、批次和可转数量操作，参见[库存作业手册](OP_MANUAL_STOCK.md#库存单据)。

PR-744：客户和内部共用履约界面、留厂购货未付款及库存代发累计购买/入库，参见[客户履约手册](OP_MANUAL_CUSTOMER_FULFILLMENT.md)和[客户购货寄存与代发](OP_MANUAL_CUSTOMER_STOCK_DROPSHIP.md)。

PR-715：规格与包材模板差异下发并直接发布 BOM，原价格表继续按稳定规格报价；参见[商品规格与录单](OP_MANUAL_BOM_ORDER_PRICING.md)。

PR-737：成品盘点按批次余额核算，减量 FIFO 扣批次、增量建立调整批次；规格 `0g` 历史库存只允许清零。参见[库存作业手册](OP_MANUAL_STOCK.md#报废副产品和盘点)。

PR-720：普通员工网页及小程序录单自动计入本单应收的运费、模板切换、手填、包邮及含包装总重；参见[订单与销售资料](OP_MANUAL_ORDER_SALES.md#普通录单自动运费与小程序编辑pr-720)。

PR-706：商品规格手填物流重量、订单本层净用料参考重与重量快照、无库存代发界面，参见[商品规格与录单](OP_MANUAL_BOM_ORDER_PRICING.md)、[订单销售](OP_MANUAL_ORDER_SALES.md)和[客户购货寄存与代发](OP_MANUAL_CUSTOMER_STOCK_DROPSHIP.md)。

PR-679（2026-10-02）：商品作为 BOM 配方时应连接商品规格输出口；商品档案输出口不带具体规格身份，误连时给出修复指引。参见[商品创建器手册](OP_MANUAL_PRODUCT_CREATOR.md)。
PR-678（2026-10-02）：创建器 V7 取消投入物料预设；节点顶部取得方式决定 BOM 输入口；命名采用「＋文本／＋变量」顺序追加。参见[商品创建器手册](OP_MANUAL_PRODUCT_CREATOR.md)。

# 操作手册总索引

PR-676（2026-10-01）：创建结果按档案身份去重；投入自制物料检查制造来源；零采购价允许试算。商品产出 BOM 固定引用已发布规格与包材模板；物料/商品 BOM 均可连接一条工艺，运行时可只改选当前 BOM；命名默认值即时预览。参见[商品创建器手册](OP_MANUAL_PRODUCT_CREATOR.md)。

PR-677（2026-10-02）：创建器 V6 支持多行物料预设、运行时命名组合、分类抽屉和暂估采购单价；V6 不创建采购单或收货，采购仍走原业务页面。参见[商品创建器手册](OP_MANUAL_PRODUCT_CREATOR.md)。

PR-649：生产计划改为“选需求 → 核对缺口 → 安排生产”三步工作台，草稿可保留原计划号修改需求，参见[生产手册](OP_MANUAL_PRODUCTION.md)。
PR-725：完工入库支持按同商品、规格、库存单位、货主和目标仓合并操作，目标仓显示名称并保留各工单追溯，参见[生产手册](OP_MANUAL_PRODUCTION.md)。
PR-732：生产计划详情按阶段和兼容规格组合任务，备料汇总紧跟对应生产组；订单、来源仓、货主、批次和各任务操作仍逐项展开查看，参见[生产手册](OP_MANUAL_PRODUCTION.md)。

PR-648：生产需求按商品规格归并、在途供应与分批入库，参见[生产手册](OP_MANUAL_PRODUCTION.md)和[库存作业手册](OP_MANUAL_STOCK.md)。

PR-639：物料唯一归属、独立复制、BOM 选料和库存货主校验，参见《物料与商品档案手册》《生产管理手册》《库存作业手册》。

PR-686：编辑价格计算模板时选择当前价格表商品/规格自动试算未保存参数，参见[成本核价手册](OP_MANUAL_COSTING.md)。

PR-635、PR-865 的命名价格表配置、单表发布与选表下单见[成本核价手册](OP_MANUAL_COSTING.md)、[订单销售手册](OP_MANUAL_ORDER_SALES.md)和[员工小程序 ERP 手册](OP_MANUAL_MINIAPP_EMPLOYEE_ERP.md)。

PR-670：ERP 页面按需加载、库存商品选项搜索分页与库存详情回显，参见[库存作业手册](OP_MANUAL_STOCK.md)。

PR-671：客户价格表完整复制到当前草稿、员工录单手动选档、行业字段分组展示与商品档案真实归属，参见[成本核价手册](OP_MANUAL_COSTING.md)、[订单销售手册](OP_MANUAL_ORDER_SALES.md)、[员工小程序 ERP 手册](OP_MANUAL_MINIAPP_EMPLOYEE_ERP.md)、[客户门户手册](OP_MANUAL_CUSTOMER_PORTAL.md)和[物料与商品档案手册](OP_MANUAL_INVENTORY_MATERIALS.md)。

- [小程序员工简易 ERP](OP_MANUAL_MINIAPP_EMPLOYEE_ERP.md)：销售/管理员员工登录、客户维护（按负责人权限）、粘贴收货信息并复用 ERP 地址解析、录单内快捷维护、多商品明细、本人服务器订单草稿、完整订单详情、页面底部继续上拉展示品牌标识、管理员图片分享入口全局开关，以及销售单/发货单 PDF 与图片微信分享。

> 目的：把“用户怎么操作系统”沉淀成可查、可验收、可部署的手册，避免功能做完但现场不知道怎么用。

## 维护规则
- 开发时只要改变用户操作方式，就必须更新操作手册。字段、按钮、入口、权限、导入导出、异常处理、流程顺序变化都算。
- 单个大功能一个独立手册。小改动更新所属大功能手册，不把多个大功能混在一个长文档里。
- 手册必须写清：入口、适用角色、前置条件、标准步骤、结果校验、常见问题、关联数据影响。
- 手册必须有图示：每个大功能 `OP_MANUAL_*.md` 至少包含一个 `## 流程图` 和 Mermaid `flowchart`，让操作人员先看流程再看文字。
- 需求完成前必须检查现有手册是否缺入口、缺字段、缺步骤、缺权限说明、缺导入导出说明、缺排障说明。
- 手册只维护 `orderapp-remote/docs` 一份；不要在仓库根目录恢复 `OPERATION_MANUALS.md` 或 `OP_MANUAL_*.md` 副本。
- REV 证据必须包含 `orderapp-remote/docs/...` 手册路径或前端手册入口；部署时线上 `/app/docs` 直接来自 `orderapp-remote/docs`。

## 当前手册
- [客户购货寄存与代发手册](OP_MANUAL_CUSTOMER_STOCK_DROPSHIP.md)：销售留厂权益、库存与无库存代发、地址簿、服务费和运费模板。
- 手册入口必须直接放在对应大功能菜单内，不单独建立“手册”或“文档”菜单。
- `OP_MANUAL_REQUIREMENTS.md`：需求管理 5 张表和证据闭环。
- `OP_MANUAL_WORKSPACE_MODE.md`：工厂总览与客户视图切换，按客户查询档案、订单、配方、库存、生产和财务，以及订单视图、保存视图和旧链接兼容。
- `OP_MANUAL_ORDER_SALES.md`：录单、订单列表、客户档案、销售单、合同盖章和出库单。
- `OP_MANUAL_PRODUCTION.md`：生产配置四个 Tab（含生产 BOM）、生产流程五个 Tab、生产中、BOM 版本/多层展开快照、WIP 覆盖、工位产能按工时/按计件成本、生产日志、分配批次和工单成本追溯。
- `OP_MANUAL_STOCK.md`：库存作业手册，覆盖 Stock Entry 单据、WIP 领退、工单消耗、物料工单目标仓库与批次完工入库、报废/损耗和库存操作日志。
- `OP_MANUAL_INVENTORY_MATERIALS.md`：物料、原料入库、批次、库存流水、库存调整、客户物料的默认分组和客户目录切换、商品档案、客户商品、商品配置和分类模板、阶梯价模板、单位模板、生产 BOM 制造主档/BOM 大组与组内分类、BOM 版本级组件编辑、商品 BOM 使用关系、分类交互和行业字段。
- `OP_MANUAL_PRODUCT_CREATOR.md`：商品创建器 V7 的 BOM 中心模板、外购选择及自制单 BOM 规则、命名变量即时预览与运行时组合、工艺覆盖、规格与包材模板、分类抽屉、暂估采购价及草稿恢复。
- `OP_MANUAL_COSTING.md`：成本试算、按工时/按计件工序成本快照与分列、商品生产配置字段、分类模板单归类、产品价格表预览、价格表编辑模板内试算、价格表发布、客户商品价格来源。
- `OP_MANUAL_GREEN_BEAN_SALES.md`：生豆产品建档、生豆豆单、ERP 录单、小程序下单和历史绑定熟豆兼容口径。
- `OP_MANUAL_FINANCE.md`：财务首页、费用管理、月度结账、经营报告、票税台账、财务设置。
- `OP_MANUAL_SETTINGS_AUDIT.md`：系统与业务设置、小程序图片分享入口全局开关、部门员工、当前账号防自停用和操作日志。
- `OP_MANUAL_NOTIFICATIONS.md`：通知规则、ERP 站内通知和外部 IM 扩展框架。
- `OP_MANUAL_CUSTOMER_PORTAL.md`：客户门户配置、小程序主题、商城、小程序登录、页面底部继续上拉品牌标识、外部账号关联与 ERP 工作台授权分离、我的豆单、客户自有销售豆单和客户侧入口联调。
- `OP_MANUAL_CUSTOMER_FULFILLMENT.md`：客户管理与客户履约全流程，覆盖客户档案与共用收件地址、门户能力配置、客户门户能力模板、角色权限、客户开通、客户商品、外部用户登录与工作台隔离、商品价格表页的一件代发/商品下单指定版本、代加工物料与在制产出预订、完工入库转订单批次、客户货权库存、订单物流、统一账单和异议处理；PR-739 补充订单款项、已确认运费与代发服务费、上月/当月/自定义月结和来源去重规则。前端入口仍为客户履约运营台内的“客户履约手册”。
- PR-668 补齐交付：客户履约手册、客户门户手册、生产手册和库存手册共同覆盖商品配置、生产申请、提前下单、待计划需求、生产工单、完工入库与客户库存的八个界面及跨页追溯。
- `OP_MANUAL_ORDERLIST_STAGING.md`：历史咖啡销售 Excel 的只读取数、稳定来源键、备注/收件地址客户类型提炼与最近手机号审核、独立临时库装载、幂等校验和正式库零写入检查。

## 手册维护流程图
```mermaid
flowchart TD
  A["产品或流程发生变化"] --> B{"是否影响用户操作"}
  B -->|影响| C["更新对应大功能手册"]
  B -->|不影响| D["记录无需更新原因"]
  C --> E["补流程图、入口、步骤和常见问题"]
  E --> F["保持 orderapp-remote/docs 单一来源"]
  F --> G["REV 证据引用手册入口或路径"]
```

## 2026-05-07 查缺补漏结果
- 已补操作手册总索引，统一命名和维护规则。
- 已补大功能级初版手册，覆盖当前 Vue/Vite 左侧菜单里的主要用户操作区。
- 已将手册入口放入各大功能菜单，并删除被大功能手册覆盖的旧 `*-user-manual.md` 文档。
- 已为所有大功能手册补充流程图，并让 Vue/Vite 通用手册页展示节点和箭头图示。
- 已补 `HOW_TO_WORKFLOW.md`：操作手册更新进入固定交付流程。
- 已补 `DEPLOYMENT.md` 和 `deploy_orderapp.sh`：部署时使用 `orderapp-remote/docs` 作为线上手册唯一来源。
- 后续新增大功能时，必须新增对应 `OP_MANUAL_<FEATURE>.md`，并把入口放在对应大功能菜单里。

## 后续必须补的手册
- 任何仍由旧 HTML 模板承载的页面迁移到 Vue/Vite 后，要把真实入口和步骤补进对应手册。

- 履约客户首页、按能力独立页面、价格表按需预览及连续补录：见 [客户履约操作手册](OP_MANUAL_CUSTOMER_FULFILLMENT.md#客户首页与连续录单2026-09pr-642)。

- [客户订单与往来账单](OP_MANUAL_CUSTOMER_ACCOUNT.md)：客户订单、收件解析、销售单合并、统一费用和周月账单、PDF/Excel 下载、客户确认对账、费用异议与 ERP 回复。

- [公众号菜单与订单查询](OP_MANUAL_WECHAT_OFFICIAL.md)：固定入口、客户绑定、菜单草稿与发布、接入配置及上线顺序。

- [页面入口管理](OP_MANUAL_PAGE_ENTRIES.md)：手工页面、草稿与发布、图文图片权限、网页授权和客户登录、历史入口。

- 小程序价格表中心与登记用户：OP_MANUAL_BEAN_LIST_CENTER.md（目录配置、微信登记、客户权限、停用及菜单上线）。

- [样品申请与回访](OP_MANUAL_SAMPLES.md)：价格表选品申请、地址、管理员分配／改派、员工联系确认、客户匹配或建档、有效 BOM 规格、零元与收费下单、七天回访和 ERP／小程序站内通知。入口：订单销售 → 样品申请手册。
- PR-692：价格表中心统一命名，销售／管理员可直接访问；后台微信登记资料跨会话恢复，登记用户可关联查看样品申请。员工小程序手册已接入 Vue 帮助入口。

- [录单价格表规格范围](OP_MANUAL_BOM_ORDER_PRICING.md)：PR-697，表外 BOM 规格不能录单、历史订单冻结价与复制处理。
- [规格换算配置与历史订单](OP_MANUAL_SPEC_CONVERSION.md)：配置保留，录单换规格入口已关闭。

- [运费模板与实际运费出账](OP_MANUAL_FREIGHT.md)涵盖客户政策、地区分组、预估待出账、在订单详情手工填写实际运费、Excel 批量确认、差额出账、包邮、来源撤销和月结核对。
- [订单与销售资料](OP_MANUAL_ORDER_SALES.md)：PR-739 订单行颜色规则为未付款整行红、已发货且已付款整行绿，并单独将“已发货”文字显示为绿色。

- [寄件列表回传与实际运费确认](OP_MANUAL_SHIPPING_RETURN.md)：上传核对、收件人及电话对照、批量回填并发货、一单多票及运费收款处理。

- 订单履约状态：ERP、客户/员工小程序统一显示生产与入库、库存是否可发货；寄件回传手册新增“入库后重新匹配”，仅更新候选。
PR-746：已出账账单按订单查看费用明细、下载 Excel/PDF 和分享图片，见[客户履约手册](OP_MANUAL_CUSTOMER_FULFILLMENT.md)。

- `OP_MANUAL_ORDER_RESOLUTION.md`：订单暂停、关闭、取消与修订，分岗位处置、资金登记及历史追溯（PR-749 开发中）。
