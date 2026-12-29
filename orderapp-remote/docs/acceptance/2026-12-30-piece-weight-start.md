# PR-859 修复按件排产、按重量报工时的开工投入

工位以件安排，产出以 kg 计量。开工预览误把排产数 3 当作 3 g，返回 0.003 kg，实际扣料仍为 3000 g。报工按产出提交投入 3 kg，接口返回 HTTP 400 和“实际处理投入超过已确认投入余额”。

## 回归

- 在隔离 PostgreSQL 设置 ORDERAPP_TEST_DATABASE_URL，从 orderapp-remote 运行 `go test -count=1 ./internal/interfaces/http/production -run '^TestPiecePackagingKilogramOutput$'`。
- 同一用例修复后按 3 kg 开工。4 kg 仍被拦截。3 kg 报工使用相同请求号重试后只有一个已过账完成事件，原料批次和开工投入的数量、成本余额结清。
- 旧卡数据不会由部署自动改写。在独立备份副本复现原错误，核实原出库、组件克数和未分配余额后演练单卡更正，验证只产生一次完工、没有二次出库。生产更正须经授权并保留备份和操作日志。实际完工由工位人员确认。
- 操作说明见 [生产流程](../OP_MANUAL_PRODUCTION.md) 的“包装报工与统一余料”。
