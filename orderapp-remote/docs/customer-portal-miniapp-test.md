# 客户服务小程序联调手册

## 目标与微信配置

在正式小程序发布前，验证微信手机号授权能识别员工、客户或访客。客户按有效绑定进入首页，绑定多个客户时先选择。管理员可从员工首页为所有已启用门户的有效客户代办业务。

```bash
WECHAT_MINI_APP_ID=<测试小程序 AppID>
WECHAT_MINI_APP_SECRET=<测试小程序 AppSecret>
CUSTOMER_PORTAL_DEV_LOGIN=false
```

管理员可在系统基础设置控制小程序账号密码入口，默认隐藏；旧版兼容暂时保留：关闭显示入口不关闭旧版密码接口或会话，ERP 桌面登录不受影响。真实手机号授权必须用微信真机验收，开发者工具和模拟凭证只能验证页面、接口和错误处理，不能证明微信接口权限。以下历史章节中出现的旧账号密码操作仅供追溯，以本节和最新验收记录为准。

## 小程序构建

不要在 Mac 上执行 `npm ci`、类型检查或 UniApp 构建。统一走仓库根目录的远程发布脚本：

```bash
# 已推送功能分支：只在服务器做隔离预检，不部署、不重启
./deploy_orderapp.sh --preflight development

# develop 分支：服务器串行测试并构建开发 API 包
./deploy_orderapp.sh development

# main 分支：服务器串行测试并构建正式 API 包，随后拉回固定目录
./deploy_orderapp.sh production
```

远程门禁中的小程序构建命令为 `npm run build:mp-weixin`，并同时注入 `VITE_KFERP_ENVIRONMENT` 与 `VITE_KFERP_API_BASE`。只由上述脚本在开发服务器的临时目录内执行，不在 Mac 本机执行；缺失或环境/地址不匹配时构建立即失败。

功能分支必须先通过 `--preflight` 才能合入 `develop`。预检使用唯一临时镜像标签，结束后清理临时源码、依赖、构建目录和镜像；不会改写 `/opt/stacks/erp*`、Compose 文件、运行中容器或任一固定小程序目录。

API 地址由脚本强制按环境写入：development 为
`https://dev.qacoohee.com/app`，production 为
`https://erp.qacoohee.com/app`。构建与部署成功后，微信开发者工具按用途导入对应固定目录：

```text
开发版/体验版：/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev
正式版：      /Users/yiiiple-work/KFerp-miniapp-mp-weixin
```

不要再导入功能分支、临时 worktree、`miniapp/dist/build/mp-weixin` 旧目录或另一环境目录。首次导入固定目录后重新编译，再核对界面字段和请求域名。

固定目录发布时会被完整替换。如果该项目在发布前已经由微信开发者工具打开，发布后必须关闭当前项目并从项目列表重新导入同一固定目录，再执行编译、预览或上传。只点击“清除编译缓存”可能仍沿用替换前的上传文件清单，表现为 `800059` 和某个新页面 `.js file not found`。重新导入前可直接在固定目录确认报错文件存在；不要改为导入备份目录或临时构建目录。重新导入仍失败时，彻底退出微信开发者工具，再打开并重新导入固定目录。

导入前打开固定目录中的 `RELEASE_INFO`。开发目录必须是 `environment=development`、`api_base=https://dev.qacoohee.com/app`、commit 等于目标 `origin/develop`；正式目录必须是 `environment=production`、`api_base=https://erp.qacoohee.com/app`、commit 等于目标 `origin/main`。同级带 `backup-时间-commit` 后缀的目录是上一份同环境产物；不要把备份或另一环境目录当作本次新版本上传。

**重要：服务器 ERP 部署与微信小程序发布不是同一步。** 远程脚本完成，只代表后端已部署且小程序代码包已生成/同步；仍需在微信开发者工具点击“上传”，到微信公众平台提交审核并发布，用户微信里的版本才会更新。

开发、生产继续使用同一个小程序 AppID。工程默认开启合法域名校验；在微信公众平台把 `https://dev.qacoohee.com` 和 `https://erp.qacoohee.com` 同时加入 `request` 与 `downloadFile` 合法域名。商品价格表 `PDF`、`长图` 走 `downloadFile`，不要通过关闭域名校验绕过配置问题。

### PR-568 小程序环境隔离检查

- `PR-568-MINIAPP-ENVIRONMENT-SEPARATION`：同一 AppID 的开发包和正式包按构建目标隔离，不依赖手工修改源码地址。
- `DEV-568-CLIENT-ENVIRONMENT-GUARD`：开发包显示环境标识；被误发为微信正式版时阻断 API 请求。
- `DEV-568-STORAGE-BOUNDARY`：令牌和豆单缓存按环境分区，首次升级可能需要重新登录。
- `DEV-568-FIXED-ARTIFACTS`：开发/生产分别使用两个固定目录，且必须核对 `RELEASE_INFO`。

### PR-571 DevTools 自动预览文件清单检查

- `PR-571-MINIAPP-DEVTOOLS-PREVIEW-SYNC`：服务器构建时逐页校验并生成 `PAGE_FILE_MANIFEST`，固定包下载后按清单复验；目录替换后重新打开 DevTools 项目以重建预览/上传清单。
- `DEV-571-ARTIFACT-CLOSURE`：`app.json` 声明的每个主包/分包页面都必须同时存在 `.js/.json/.wxml/.wxss`，缺一项即停止发布。
- `DEV-571-DEVTOOLS-REFRESH`：若发布时项目已打开，关闭当前项目并重新导入对应固定目录；只清编译缓存不能替代重新导入。

### PR-572 员工订单详情与微信单据分享检查

1. 使用销售员工登录开发版小程序，进入“简易 ERP → 查看订单”，点击本人负责的订单卡片。
2. 核对详情中的单据日期、订单日期、客户与收件资料、物流、四类状态、费用、商品规格/数量/单价/条目备注、价格表版本、报价来源、生产来源、责任人与创建人是否和 ERP 网页订单详情一致。
3. 点击“销售单 PDF”和“销售单图片”，确认没有正式版本时只生成一次，随后下载真实文件并调起微信分享；重复分享不新增版本。
4. 选择一张已发货订单，分别检查“发货单 PDF”和“发货单图片”；两种文件应来自同一个新正式版本。未发货订单应得到明确提示，不能生成发货单。
5. 在不支持 `wx.shareFileMessage` 或 `wx.showShareImageMenu` 的客户端验证降级：PDF 打开文档并保留右上角发送菜单，图片进入可长按/右上角发送的预览。
6. 使用另一个销售账号手工进入第一名销售的订单详情路径，详情、生成和下载均应按不存在处理；管理员账号应能打开全部订单，客户账号不能进入员工订单详情。
7. 回到“录单”，连续新增三条以上商品，确认唯一的“新增商品”按钮始终位于最后一条商品明细下方、商品估算合计之前。

接口检查：

```text
GET  /app/api/mini/employee/orders/:id
GET  /app/api/mini/employee/orders/:id/documents/sales-order.pdf
POST /app/api/mini/employee/orders/:id/documents/sales-order.pdf
GET  /app/api/mini/employee/orders/:id/documents/sales-order.png
POST /app/api/mini/employee/orders/:id/documents/sales-order.png
GET  /app/api/mini/employee/orders/:id/documents/delivery-note.pdf
POST /app/api/mini/employee/orders/:id/documents/delivery-note.pdf
GET  /app/api/mini/employee/orders/:id/documents/delivery-note.png
POST /app/api/mini/employee/orders/:id/documents/delivery-note.png
```

文件下载使用当前 mini token，并继续要求当前环境域名已经同时加入微信公众平台的 `request` 和 `downloadFile` 合法域名；不要为了联调关闭合法域名校验。

## 客户账号准备

1. 在 ERP 客户门户配置中找到目标客户。
2. 在该客户行的“外部用户”区域创建客户账号，填写姓名、手机号和初始密码。
3. 确认外部用户登录已启用。
4. 外部用户配置了手机号、密码并启用登录后，该客户会出现在客户履约运营台选择器中。
5. 小程序登录页输入用户名/手机号和密码。
6. 需要换另一个账号时，进入个人中心，点击“切换用户”，回登录页重新输入。
7. 小程序客户侧提单只按实价提交，不显示运费和优惠输入；如需做优惠或运费调整，转到 ERP 内部录单或改单处理。

### 履约客户首页、价格、订单和账单点验

使用具有履约和结算能力的客户登录，确认首页显示“已接单、生产中、已发货、待付款账单”；逐个点击与对应列表核对，待付款汇总覆盖全部已出账未付账单。底部“价格表”直接显示该客户绑定版本的商品、规格、档位和价格；分别检查已开通的订货和代发用途。

在“我的订单”切换全部、订货、代发，展开核对商品、费用和物流；客户列表不提供销售单、出库单。进入“费用”，依次检查所有、按月、按周、起止日期及付款状态，核对出账日期和账单余额，展开查看订单、费用并检查单张 PDF、Excel；没有确认对账和异议操作。无真实物流轨迹时不能显示虚构轨迹。账号切换后重复核对客户隔离；整个验收只查看数据，不创建订单、出账或收款。

## 我的商品联调

前置数据：

1. ERP 产品价格表已为该客户或公共兜底发布可见的工厂供货商品价格表。
2. ERP 阶梯价模板已打开“允许客户转售豆单使用”，且模板展示单位能匹配来源豆单价格单位。
3. 客户门户能力模板启用 `bean_list`，当前小程序账号绑定该客户。

接口检查：

```text
GET /app/api/mini/resale-bean-lists
GET /app/api/mini/customer-products
POST /app/api/mini/customer-products/categories
PUT /app/api/mini/customer-products/categories/:id
DELETE /app/api/mini/customer-products/categories/:id
POST /app/api/mini/customer-products/categories/:id/move
POST /app/api/mini/customer-products/:id/category
GET /app/api/mini/resale-bean-lists/:source_id/editor
POST /app/api/mini/resale-bean-lists/drafts
POST /app/api/mini/resale-bean-lists/publications
GET /app/api/mini/resale-bean-lists/:id.pdf
GET /app/api/mini/resale-bean-lists/:id.png
```

开发者工具操作：

1. 登录小程序后确认首页不显示“我的商品”，进入 个人中心 → 我的商品。
2. 确认页面展示“商品分类”“商品价格表”“已发布商品价格表”和“我的价格表设置”。
3. 在“商品分类”新增一级/二级分类，改名、上移/下移、删除，并把客户商品归类；第一次编辑公共分类时，ERP 应派生客户专属分类模板。
4. 确认“商品价格表”按 `list_type/list_type_label` 分组显示商品数量、价格表数量和当前工厂供货版本。
5. 确认“已发布商品价格表”按类型折叠，默认只显示最新版本摘要。
6. 在“我的价格表设置”选择来源工厂供货商品价格表、授权阶梯价模板，修改版本号、品牌名、价格表说明、版本说明、预设背景色/文字色、样式、商品勾选、统一加价、倍率加价和上新/推荐标签；页面不能出现覆盖档位、单品价或裸色值输入。
7. 点击“保存草稿”，确认接口返回当前客户草稿，ERP 操作日志可查。
8. 点击“发布商品价格表”，确认“已发布商品价格表”出现新版本，来源工厂供货商品价格表未被改写。
9. 点击“PDF”和“长图”，确认 PDF 可打开并显示菜单、PNG 长图可预览；背景、logo、标签、价格、版本号和分页/长图布局不重叠。
10. 用另一个客户账号登录，确认不能读取或下载上一个客户的商品价格表。

失败排查：

- 如果列表没有授权模板：检查 ERP 阶梯价模板是否 active 且已打开“允许客户转售豆单使用”。
- 如果发布提示价格不匹配：检查来源供货豆单是否有对应档位价格，以及模板展示单位是否与来源价格单位一致。
- 如果 PDF/长图打不开：先看开发者工具 Console 是否出现 `downloadFile 合法域名校验出错`。按当前包错误提示，把 `https://dev.qacoohee.com` 或 `https://erp.qacoohee.com` 加入 `downloadFile` 合法域名。域名无误后，再检查 mini token、当前客户绑定、`bean_list` 能力和 `bean_list_publication_assets` 缓存记录。

## 旧 openid 客户绑定 SQL

以下 SQL 只用于排查历史 openid 登录或旧测试数据；新登录链路会由 `/api/mini/login/password` 根据 ERP 渠道客户账号自动同步小程序用户绑定。

登录一次旧 openid 小程序后，查最近的小程序用户：

```sql
SELECT id, openid, nickname, phone, last_login_at
FROM p2rms15pepb5ciz.mini_users
ORDER BY id DESC
LIMIT 10;
```

查要绑定的 ERP 客户：

```sql
SELECT id, name, company_name, phone
FROM p2rms15pepb5ciz.customers
WHERE name ILIKE '%客户名%'
ORDER BY id DESC
LIMIT 20;
```

绑定小程序用户和客户，并开通能力包：

```sql
\set mini_user_id 1
\set customer_id 1

INSERT INTO p2rms15pepb5ciz.customer_portal_profiles(customer_id, display_name, status, enabled, updated_by)
VALUES(:customer_id, '', 'active', true, 'miniapp-test')
ON CONFLICT(customer_id) DO UPDATE SET
  enabled=true,
  status='active',
  updated_at=now(),
  updated_by='miniapp-test';

INSERT INTO p2rms15pepb5ciz.customer_portal_user_bindings(mini_user_id, customer_id, role, status, approved_by)
VALUES(:mini_user_id, :customer_id, 'owner', 'approved', 'miniapp-test')
ON CONFLICT(mini_user_id, customer_id) DO UPDATE SET
  role='owner',
  status='approved',
  approved_by='miniapp-test';

INSERT INTO p2rms15pepb5ciz.customer_service_capabilities(customer_id, capability_code, enabled, config_json)
SELECT :customer_id, capability_code, true, '{}'::jsonb
FROM unnest(ARRAY[
  'bean_list',
  'product_order',
  'direct_ship',
  'processing',
  'inventory_custody',
  'shipping_query',
  'settlement'
]) AS capability_code
ON CONFLICT(customer_id, capability_code) DO UPDATE SET
  enabled=true,
  config_json=EXCLUDED.config_json,
  updated_at=now();
```

## 小程序主题配置

ERP 后台路径：`设置 -> 客户门户配置`。

1. 搜索要验收的小程序绑定客户。
2. 在客户行内确认“门户启用”。
3. 在“小程序主题”中选择一套主题：
   - 咖啡工厂专业风：默认主题，暖咖啡色，适合大多数客户。
   - 清爽业务工具风：克制清楚，适合高频查订单、物流和库存。
   - 品牌会员高级风：质感更强，适合合作伙伴入口。
4. 点击“保存配置”。
5. 重新进入微信开发者工具中的小程序，或切换客户后回到首页，确认首页和服务页跟随新主题。

未配置主题的历史客户默认使用“咖啡工厂专业风”。小程序用户端不提供自行切换主题入口。

## 验收

1. 打开微信开发者工具。
2. 开发验收导入 `/Users/yiiiple-work/KFerp-miniapp-mp-weixin-dev`；正式验收才导入 `/Users/yiiiple-work/KFerp-miniapp-mp-weixin`。清理缓存后重新编译。
3. 在登录页输入 ERP 渠道客户账号的用户名/手机号和密码。
4. 登录成功后进入小程序首页、服务首页或商城首页。
5. 进入个人中心，确认可看到当前客户；点击“切换用户”应回到登录页。

通过标准：

- 登录页只展示用户名/手机号、密码和登录按钮，不展示微信一键登录。
- 首页显示绑定客户名称。
- 首页只显示已开通的能力入口。
- 首页、商城页和服务页顶部通过“个人中心”进入账号操作，不直接堆放退出登录。
- 个人中心可切换用户和退出登录。
- 首页和服务页视觉主题与 ERP 客户门户配置中选择的主题一致。
- 未配置主题时，小程序默认使用咖啡工厂专业风。
- 未携带 token 请求 `/app/api/mini/login/password` 不需要 token；账号密码错误返回非 500 JSON 错误。
- 内部员工账号和未绑定客户门户的渠道账号不能登录小程序。
- 未携带 token 请求 `/app/api/mini/me` 返回 `401 {"error":"mini token required"}`。
- 生产环境未配置微信参数且未打开 dev login 时，`/app/api/mini/login` 返回 `503 {"error":"mini login disabled"}`。

## 工厂商品表联调（PR-434-MINIAPP-FACTORY-PRODUCT-TABLES-SPLIT）

1. 从对应发布分支运行远程部署脚本；不要在 Mac 本地安装依赖或构建。
2. 生产包由脚本同步后，微信开发者工具导入路径为 `/Users/yiiiple-work/KFerp-miniapp-mp-weixin`。
3. 使用已绑定 `bean_list` 能力的客户账号登录，进入底部 `个人中心`。
4. 点击 `工厂商品表`，确认页面按商品类型展示当前客户可见的最新工厂商品价格表；大类和快照分类都可以收起展开。
5. 点击价格表右侧 `PDF`，应打开文档预览并显示系统菜单；点击 `长图`，应进入图片预览。

## 我的商品联调（PR-434-MINIAPP-FACTORY-PRODUCT-TABLES-SPLIT）

1. 在 `个人中心` 点击 `我的商品`，首屏只应看到客户商品/价格表摘要、`已发布商品价格表` 折叠版本列表和 `价格表设置` 按钮。
2. 点击 `价格表设置`，复制来源可选 `工厂价格表` 或 `我的已发布价格表`。
3. 从旧的客户已发布价格表复制时，检查分类、上新/推荐标签、标红词、品牌说明和样式被带入；发布时价格仍按原工厂价格来源计算，不重复加价。
4. 在设置页新增、删除、改名分类；展开分类后勾选商品，点击商品右侧 `商品配置` 设置 `上新`、`推荐` 和标红词。
5. 发布后自动回到 `我的商品`，展开对应类型版本列表，点击 `PDF` 和 `长图` 能直接打开输出。
# 指定订单小程序隐藏验收

先用隔离客户与测试订单验证：管理员只对指定客户和订单写入可恢复隐藏标记，核对小程序订单列表、查询及首页进度均不显示该订单；其他订单、其他客户和 ERP 历史保持正常。管理员恢复后核对显示与操作日志；测试未授权、重复操作及跨客户请求。生产验证先只读核对目标订单，实际隐藏与恢复结果单独留证，不创建额外订单或改动账务、生产与库存。

## 代客操作与只读预览检查

1. 使用隔离员工和测试客户。普通员工只列出本人负责的客户。管理员可进入所有有效且已开通门户的客户，包括其他员工负责和未分配负责人的客户。停用及未开通门户的客户不列出。
2. 进入「代客操作」，核对客户名称和已开通的业务。打开「可用商品及规格」，搜索、切换分类、加载更多、关闭，核对收件人和原有明细。用不同数量预览并提交无库存代发，核对单价、客户名、订单和员工操作日志。
3. 验证普通员工不能进入他人负责或未分配的客户。旧只读会话不能写入，代办不能超出客户权限。撤销管理员角色、更换负责人、停用、退出和过期后旧凭证失效。返回员工工作台再进入另一客户时，无前一客户的地址或草稿。
