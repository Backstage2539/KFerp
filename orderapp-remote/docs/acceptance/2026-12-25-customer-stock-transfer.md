# 履约库存、待入库代发与客户生豆转仓

开发验收使用独立客户、销售权益及批次。原生产销售单的库存更正单独留档。

| 场景 | 验收要求 | 回归入口 |
| --- | --- | --- |
| 实物为零，已购 20 个一磅规格 | 可以从该笔留厂销售预订 20。预订后可再下 0。越量或改用他客来源时不能提交 | TestCustomerPendingInboundBookingHTTP |
| 先收 8，再收 12 | 第一次之后待收 12，发货被拦截。第二次之后待收 0，可以按两个实收批次出库 | TestCustomerPendingInboundBookingHTTP |
| 客户取消预订 | 未收货时取消预订 3，可再次预订全部 20 | TestCustomerPendingInboundBookingHTTP |
| 实际收货仓不同、同一收货重试 | 按实际客户仓登记收货，重复请求只生成一条收货记录 | TestRetainedSaleReceivesIntoActualCustomerWarehouse |
| 散装分批实收和混合数量 | 400 g 与 600 g 累计成 1 kg。整件和零散重量只按实收总量在来源销售行间分配 | TestBulkRetainedSaleCreditsFractionalReceiptsOnce、TestBulkRetainedMixedReceiptSharesOneBudgetAcrossSales |
| 转客户原料 | 全转 60 kg 或分次转，原销售收货数不变，过账后可按该客户在商品创建器查找原料。相同转仓重复提交只生效一次 | TestCustomerGreenTransferHTTPLifecycle、TestCustomerGreenTransferFromFinishedToRaw |
| 占用与回退 | 代发已占数量不能转出。逆转需目标原料仍未动用，并保持批次和货主可追溯 | TestGreenTransferReversalBlocksUsedMaterialAndReusesLegacyMapping |
| 物料编号因货主迁移变化 | 当前客户物料显示已迁批次在授权仓的原始单号与出入库量。同名、未迁批次、已回退迁移及他客记录不能混入 | 开发站已应用的原料、包材迁移记录及隔离 PostgreSQL 回归 |
