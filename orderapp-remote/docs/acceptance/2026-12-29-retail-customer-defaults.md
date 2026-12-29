# PR-850 员工小程序新增零售客户

员工首页录单搜索面板和客户维护共用 EmployeeCustomerEditor.vue。两处均使用原有地址解析和客户保存接口。没有新增写接口、变更权限或批量修改已有档案。Van 业务验收待进行。

## 验收要点

- [x] DEV-PR850-NAME 手填联系人或粘贴解析后，客户名称跟随最终收件人。手动改名后，换联系人、重新解析及迟到的解析结果都不会覆盖名字。关闭再新增时重新使用默认值。
- [x] DEV-PR850-DEFAULTS 新增零售客户按名称匹配「微信」，管理员按登录员工 ID 预选本人。可改来源，管理员可改派。没有匹配项时提示选择。销售保存时由服务端指定本人。
- [x] 其他类型不自动取收件人作为客户名称。编辑已有零售客户时，即使重新解析地址，也保留客户名称、原来源和负责人。解析本身不新建客户。
- [ ] 在微信小程序用员工账号从录单和客户维护分别新增测试客户，核对订单选中客户及保存后的列表。微信上传和发布另行安排。

## 自动验证

1. 改前运行 employeeCustomerEditorRuntime.test.ts，首轮 5 项中 4 项失败。联系人未带出名称，必填校验拦截保存，且首项「微信小店」被当作默认来源。改后 6 项通过，包含解析中的人工修正。用真实 Vue 表单与请求封装，在 uni.request 边界核对解析、创建 POST 与修改 PUT 的请求内容。
2. 在隔离 PostgreSQL 16 和 Go HTTP 测试中复核员工权限、客户创建、收件人解析、负责人和操作日志，16 项通过。销售不提交改派字段，管理员选中有效员工。未写入业务库。
3. 在本地 Chrome 模拟 320 和 390 像素宽度并检查组件。解析「陈夏」后改名为「陈夏工作室」，再次解析并保存，模拟请求只有一次客户创建，联系人仍为陈夏。此项使用模拟数据，未做微信真机验证。
4. 小程序相关 75 项、全量 844 项、类型检查、开发构建和 36 页清单通过。网页 2363 项与 Vite 构建通过。手册补充解析结果可手工修改的说明后，Go 102 个测试包和变更检查通过。

```sh
scripts/verify_kferp.sh changed
scripts/verify_kferp.sh backend
scripts/verify_kferp.sh frontend
(cd miniapp && npm test && npm run typecheck && npm run build:mp-weixin:development)
node scripts/verify_mp_weixin_artifact.mjs miniapp/dist/build/mp-weixin
# 请将 ORDERAPP_TEST_DATABASE_URL 指向本地隔离测试库
(cd orderapp-remote && go test ./internal/interfaces/http/customerportal ./internal/application/customer ./internal/infrastructure/postgres/customer -count=1 -run 'Test(MiniEmployeeCustomer|ServiceManagedCustomer|ManagedCustomerUpsert|CustomerUpsertRequiresActiveInternal|.*RecipientParse)')
```

[员工小程序手册](../OP_MANUAL_MINIAPP_EMPLOYEE_ERP.md#客户维护)和[订单销售手册](../OP_MANUAL_ORDER_SALES.md#员工小程序客户维护多商品和服务器草稿)由 Vue 手册页直接加载。
