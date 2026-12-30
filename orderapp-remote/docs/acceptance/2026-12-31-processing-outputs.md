# PR-875 未出账加工申请的包装成品

在「客户履约运营台 → 费用 → 未出账」核对同一张加工申请。财务从「代加工账单 → 客户费用」可查看相同的加工明细。交付目标为开发环境 ERP，产品验收待 Van 确认。

## 结果

- DEV-PR875-OUTPUT 原查询会跳过没有计费项的已完工工单。隔离 PostgreSQL 和 HTTP 测试先复现了烘焙费 156.20 元、包装产出列表为空。修复后烘焙仍按 14.2 kg × 11 元计费，另列 227g 袋装 50 袋、100g 罐装 9 罐。计划 55 袋和 11 罐均未代替实产。工序筛选不改变成品明细和出账对象。
- 以同一客户、实际申请、成品工单、商品和规格核对已提交入库记录。测试包括同工单其他货主和规格、草稿入库、工序多张卡、已收费装盒、未完工、取消、入库更正至零、历史缺少规格、核价分组跨页。待核价与计费行分开时免费包装不重复。未单独收费的成品不产生独立待出账行。修改只涉及查询和展示。
- DEV-PR875-VIEW 原主行只有半成品和烘焙，已收费包装的规格也可能缺失。修复后主行列成品和规格数量，展开仍能核对烘焙工单与实投，另列包装工单和「不单独收费」。未收费工单不提供改费操作，预览只带原计费工单。Chrome 本地模拟数据在 1140、390、320 像素宽下检查展开、数量、预览对象及横向溢出。
- 已同步[客户履约手册](../OP_MANUAL_CUSTOMER_FULFILLMENT.md)和[财务手册](../OP_MANUAL_FINANCE.md)。真实业务只读核对，未触发改费、出账或库存操作。

## 验证

临时数据库在本机独立目录、独立套接字运行。配置 ORDERAPP_TEST_DATABASE_URL 和 KF_RUN_POSTGRES_INTEGRATION=1 后，在 orderapp-remote 运行下列命令，34 项定向测试通过，无跳过。

```sh
go test -p 2 -count=1 -v ./internal/infrastructure/postgres/{sales,customerfulfillment,customerportal} ./internal/interfaces/http/{customerfulfillment,sales} ./internal/application/{customerfulfillment,sales} -run 'UnbilledProcessing|ProcessingOverview|ProcessingGroupBeforePagination|ProcessingAccessAndSelection|ProcessingChargeOptions|ProcessingReprice|ProcessingBilling|UnbilledOptions|UnbilledExcludes|UnpricedLegacy|DynamicProcessingBilling|PurchaseProcessingQuote'
```

仓库根目录执行常规检查。初次 Go 全量编译遇到本机空间不足，释放旧编译缓存后串行重跑，104 个含测试的包通过。常规测试未配置数据库，数据库场景以定向测试结果为准。Vue 2,483 项测试通过，Vite 构建通过。

```sh
scripts/verify_kferp.sh changed
GOFLAGS=-p=1 scripts/verify_kferp.sh backend
scripts/verify_kferp.sh frontend
```
