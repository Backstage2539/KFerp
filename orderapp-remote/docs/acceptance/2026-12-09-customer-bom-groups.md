# 客户分组与生产 BOM 验收

关联 PR-781-CUSTOMER-BOM-GROUPS、DEV-PR781-CREATOR、DEV-PR781-BOMS。

复现条件是客户目录已有节点、来源模板没有启用工厂物料或生产 BOM 用途、客户尚无 BOM。修复前，创建器预览在校验该客户有效节点时返回“所选分类在当前档案中未启用”。

回归用例 `TestCreatorClassificationUsesExactCustomerNodesAcrossStages` 验证客户节点和旧草稿，`TestProductionBOMCustomerDirectoryAndDirectOutputOwner` 核对客户同名分类、目录改名、未知归属以及本公司筛选。开发环境验收通过创建器、生产 BOM 和客户商品目录核对同一组编号。
