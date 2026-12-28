# PR-845 商品创建器从客户送料继续加工

由 Van 验收。打开 V8 挂耳模板，选择送豆客户，在烘焙半成品节点引用该客户名下取得方式为「客户物料」的熟豆。已有草稿保留原来的档案选择，重新预览即可。

## DEV-PR845-REUSE

- 基线 bb408e59b 的 PostgreSQL 与接口用例复现 `material_supply_mode_mismatch` 和 `reference_unavailable`。草稿保留模板的自制标记，实际档案为客户送料。
- `TestV8PreviewAPICustomerSuppliedRoastKeepsGrinding` 通过真实预览接口、模拟草稿和隔离 PostgreSQL 检查上游生豆、烘焙跳过，熟豆被磨粉配方使用，磨粉、咖啡粉、挂耳生产和成品仍待执行。快照保留原编号和货主，来源为客户送料，制造 BOM 编号为零。
- `TestV8ReusedOutputPostgresNoWritesAndFreshSnapshot` 通过事务执行确认沿用已有物料、单位和货主，无新烘焙 BOM。外购、无货主、停用、归属不符、跨客户和缺少有效 BOM 的自制物料被拒绝。预览后改动取得方式会阻止按原快照提交。
- 保留原有建品提交、操作日志、库存和采购处理。未对生产业务数据执行写入，完整挂耳商品的实际建档和生产由业务验收。

## DEV-PR845-VIEW

- 原运行页错误显示“沿用已有默认制造 BOM”，预览还会显示新建草稿名。修复后以选中的已有物料和对应的预览为准。Vue 组件渲染测试覆盖缺少预览、引用客户送料、切换档案、自制和恢复新建。模拟搜索交互核对客户送料、自制、外购三种来源。
- 手册见 [商品创建器手册](../OP_MANUAL_PRODUCT_CREATOR.md#从客户送料开始加工)，沿用 Vue 的商品创建器手册入口。

## 验证记录

- 隔离 PostgreSQL 下运行 `go test -count=1 ./internal/{application,infrastructure/postgres,interfaces/http}/productcreator`，86 项顶层测试通过。基线的 V5 事务预览用例缺少规格模板和版本表，补齐模拟表与已发布版本后原断言通过。
- `scripts/verify_kferp.sh changed`、`backend`、`frontend` 通过。Go 共 102 个含测试的包，Vue 2,345 项测试及 Vite 构建通过。
