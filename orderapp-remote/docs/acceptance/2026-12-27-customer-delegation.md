# PR-830 客户负责人代客操作与无库存代发

Van 验收。开发分支为 codex/customer-delegation-1227。所有提交测试均使用隔离客户、模拟请求或测试库，未在生产创建订单或调整价格表。

## DEV-PR830-PRICE

- 复现时，代发价表保存的是该商品同一 454g 袋装规格的上个生产版本。商品目录可选，员工端预览返回 400，小程序预览返回 409，均笼统提示不在数量档位。表内实际覆盖 1 袋起的所有正整数。
- TestDirectShipQuantityTiersPreviewAndSubmitAcrossChannels 在隔离 PostgreSQL 验证员工、客户和代客请求。1 袋和 23 袋取每袋 55 元，24 袋取 49 元，48 袋取 46 元。检查订单行的单价、金额、指定价格表和当前已发布的生产规格，拒绝旧生产版本与不匹配的单位。代客请求伪造的客户、员工与操作人均不生效。
- direct_ship_quantity_price_test.go 验证数量边界、断档可选区间、错误单位、同商品错规格、草稿、其他客户和未绑定报价。保留原表价格快照。公共固定价、规格计价组、旧地址重试也做了数据库回归。

## DEV-PR830-ACT

- 原入口仅管理员可见，代发核价与提交均被只读检查拒绝。旧令牌维持只读。新客户端明确申请代客会话，服务端依据客户档案和实际员工登录核验，绑定单一客户，最长 30 分钟。仍按客户能力鉴权。
- TestCustomerDelegationDirectoryAndExplicitEntry、TestCustomerDelegationBusinessRoutesAndPrincipal 覆盖员工与管理员列表、明确选择代客模式、无权限拒绝、地址簿、核价、创建、取消、账单确认和异议。登录切换、员工接口、微信个人绑定、未列出的路径均不可访问。微信个人登记、个人样品和通知设置不使用客户代办身份。
- TestCustomerDelegationPostgresEmployeeAuditAndReassignment 覆盖员工手机号会话、非本人客户拒绝、地址和代发批次落库、进入退出、操作日志、更换负责人后恢复、员工退出。TestCustomerDelegationAuditSearchAndSummary 核对中文搜索、员工和客户。TestDelegatedPriceTableAssetAudit 检查价格表文件首次生成时的操作人。
- 小程序 customerPreview、homeNavigationRuntime、customerNavigationRuntime、customerCatalogInventoryRuntime、miniappShare 用例覆盖临时凭证不落盘、退回员工、错客户返回、草稿隔离、代发核价提交、分享菜单按当前客户授权。

## DEV-PR830-GOODS

原来预览时全部商品占据下单页。CustomerDirectShipPanel 和 ProductFamilyPickerSheet 复用原有商品数据，点击「可用商品及规格」后显示名称、规格、分类和搜索，先展示 30 款。关闭弹窗不影响已选内容，实际商品选择入口保留。使用本机 Vue 组件和测试数据在 390 × 844 的浏览器视口核对，未做微信真机验收。

## 手册及验证

- 员工小程序 ERP 手册、客户履约手册、客户门户手册和客户购货寄存与代发手册。Vue 入口 miniappEmployeeManual、customerFulfillmentManual 接入同一份 Markdown。
- scripts/verify_kferp.sh changed、backend、frontend。小程序 npm test、npm run typecheck、npm run build:mp-weixin:development。数据库专项验证通过 ORDERAPP_TEST_DATABASE_URL 指向隔离库执行。
- 扩展检查中 TestCreateFulfillmentOrderIgnoresClientSuppliedUnitPrice、TestMallCutoverBOMSpecIdentityPersistsWithoutLegacyMapping、TestProductOrderCutoverBOMSpecIdentityPersistsWithoutLegacyMapping 在 19d54d91d 基线同样失败，分别涉及旧测试数据缺少有效生产规格、商城商品不可用及订购目录为空。未放宽生产校验。正式发布、微信上传和业务验收另行确认。
