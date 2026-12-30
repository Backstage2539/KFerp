# PR-866 客户现负责人查看历史订单

## 业务范围

员工小程序的「简易 ERP → 查看订单」允许有订单查看权限的销售查看本人负责的订单，以及当前负责的启用客户的有效订单。只因客户关系可见的订单标明「仅可查看」，显示订单原负责人。管理员仍可查看全部订单。网页「我的订单」继续按订单负责人筛选，网页「全部订单」沿用原有权限。

无需迁移历史数据。没有新的业务写入，原有客户改派仍由客户维护记录操作日志。查看不会更改订单归属、录单人、金额或状态。

## 复现与修复

- DEV-PR866-SCOPE 在独立 PostgreSQL 的客户交接用例中，修复前新旧列表只返回 1 单，期望 6 单，历史详情查无记录。修复后按当前客户档案和订单原归属查询，先校验范围再分页。订单与客户负责人相同时只出现一次。待确认版本更换客户时，已接单金额须同时满足原单和展示版本的范围。
- DEV-PR866-ACCESS 修复前普通列表和轻量卡片未启用客户范围，接手员工读取详情返回 404。修复后同一会话在改派前得到 404、接手后得到 200、再改派后得到 404。原负责人和管理员保留原权限。只读详情与列表不提供付款凭证或发票文件入口，单独请求更新、状态、取消、复制详情、凭证、单据生成和下载均按原订单范围校验。已对账单的只读状态选项返回空数组，兼容旧版客户端。
- DEV-PR866-VIEW 修复前空列表恢复时漏查新分配的客户，历史订单仍有编辑、复制等入口。修复后再次展示列表会核对查看范围，客户改派后不复用历史单编辑缓存。只读卡片与详情隐藏相关操作。原有单据分享位置测试同步校验只读条件及正常订单的展示顺序。

## 验证

1. 使用临时 PostgreSQL，数据库仅监听本地独立套接字。设置 ORDERAPP_TEST_DATABASE_URL 指向该库，在 orderapp-remote 执行以下命令。58 项通过，无跳过。包含真实路由和员工会话、原负责人及管理员、第三人、无负责人快照、停用客户、作废、跨客户待确认版本、关键词、翻页和汇总。
2. 小程序在 miniapp 下执行 npm run typecheck、npm test、npm run build:mp-weixin:development。121 个测试文件、899 项通过。另用 Chrome 挂载列表与详情 Vue 组件，模拟微信生命周期和接口，320、375 像素宽度均显示「仅可查看」和原负责人，无横向溢出，无改状态、编辑、取消或分享单据按钮。
3. 使用 scripts/verify_kferp.sh 执行 changed、backend、frontend-tests、frontend-build。103 个 Go 测试包、2,442 项网页测试和构建通过，保留 Vite 已有的大分包提示。手册从现有 Vue 入口 miniappEmployeeManual 和 orderSalesManual 读取，见[员工小程序手册](../OP_MANUAL_MINIAPP_EMPLOYEE_ERP.md#客户改派后查看历史订单)和[订单销售手册](../OP_MANUAL_ORDER_SALES.md#员工小程序订单详情与微信分享)。

```sh
go test -p 1 ./internal/appmain ./internal/infrastructure/postgres/sales ./internal/interfaces/http/customerportal -count=1 -run '^Test(EmployeeCustomer|EmployeeOrderCardsScope|EmployeeOrderStatusFiltersBefore|OrderListProjectsOnlyCurrentPage|OrderListWhereSupportsMine|OrderSearchAcrossERP|MiniEmployee(CustomerHistory|Order(List|Detail|Cards|Document|Update|Status)|CancelOrder|PaymentVoucher|FreightReview))' -v
```

目标为开发环境和开发版微信小程序构建包。旧版微信客户端可能仍显示部分入口，更新客户端后可见「仅可查看」提示和按钮限制。未在真实员工账号上执行操作。微信真机和 Van 业务验收待确认。
