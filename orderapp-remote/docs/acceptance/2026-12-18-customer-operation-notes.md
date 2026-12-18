# PR-797 客户工序图文验收

- 客户档案选择工序后保存文字与多图。隔离 PostgreSQL HTTP 用例 `TestCustomerOperationNotesAcrossArchiveAndWorkstation` 核对两张独立原图、缩略图、纯文字、纯图片、清空、损坏图片回滚和并发版本冲突。
- 同一测试核对工作站同单多客户、其他工序、上线前已开工任务、历史原图及工单详情。客户档案和工位使用独立权限路径。实际客户的印刷原稿由业务人员上传。
- `TestCrossSpecGroupStartRetainsIndependentInputs` 使用独立客户的包装工单核对合并开工。核对版本与快照不同时整组回滚；提交成功并重试时各客户仅产生一份开工快照。
- Chrome 的 1440 px 和 390 px 视口使用隔离数据验证选择包装、多图保存、缩略图及原图放大关闭。服务调用层的员工授权头已核对。
- 操作手册位于生产模块的「生产手册 → 客户工序备注」。业务验收人 Van。
