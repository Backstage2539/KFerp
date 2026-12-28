# PR-842 代加工费用模板列表与弹窗

入口为「生产管理 → 代加工费用模板」。Vue 页面 processingManagement 和原有直达地址 outsourceSettings 共用 OutsourceSettingsView。沿用 settings.write 和现有发布操作日志。Van 验收。

## 操作核对

- DEV-PR842-LIST。打开页面直接看到模板名、默认标记、当前发布版本、规则条数及名称。点击规则展开明细，核对费项、来源、工序、阶梯和成本倍率。历史模板未发布规则时有单独提示。手机上分行展示。
- DEV-PR842-DIALOG。点「新增模板」打开空白表单，点模板名或「编辑」载入对应模板。取消或按 Esc 不提交。新增或改名与列表中其他模板同名时提示，保留原名编辑可发布新版。改名另存和更换默认模板均给出提示。
- 选择「厂供物料实际净用量」时按整工单固定单价提交，保留历史单位，更换原料须重填价格。切回普通计费方式可找回原有工序和阶梯。发布失败保留输入，成功后关闭并重新加载列表。

## 自动验证

- 原页面的 5 个组件用例失败，首页存在表单且找不到新增与编辑按钮。补充的 2 个用例复现切换来源丢失阶梯以及旧克单价未显示单位。修复后 7 项 DOM 用例及关联前端回归共 23 项通过。见 frontend-vue-shell/src/lib/processing-template-dom.test.js。
- TestOutsourceTemplateEditorAPI 通过真实 HTTP 处理器和模拟存储检查 GET /api/outsource/templates 的模板、工序、物料，以及 POST 请求中的操作人、默认、旧价格、阶梯和固定价。净用量附带阶梯时返回 400 且未保存，正确请求返回 200。独立 PostgreSQL 和接口、计价回归共 20 个顶层用例、5 个子用例通过。
- scripts/verify_kferp.sh changed、backend、frontend 通过，Go 102 个测试包，Vue 全量 2344 项及 Vite 构建成功。Chrome 使用隔离的模拟响应核对桌面及手机布局、键盘取消、焦点、新增与编辑、阶梯、失败重试、长名称和保存按钮可见性。覆盖 320 至 1160 像素宽度。

## 手册

生产手册 OP_MANUAL_PRODUCTION.md「代加工费用模板」，财务手册 OP_MANUAL_FINANCE.md「代加工费用模板与客户账单」及 OPERATION_MANUALS.md 索引。手册由现有 Vue 手册入口读取。未在业务环境发布测试模板。
