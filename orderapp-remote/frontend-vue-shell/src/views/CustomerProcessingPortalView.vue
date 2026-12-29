<template>
  <div class="page customer-processing-portal">
    <ProductionReturnLink v-if="!customerAccountActor && !embedded" :source="viewParams.return_navigation" />
    <header v-if="!embedded" class="portal-head">
      <select
        v-if="!customerAccountActor && !customerContextId && !viewParams.customer_id"
        v-model.number="internalCustomerID"
        @change="load"
      >
        <option :value="0">选择履约客户</option>
        <option v-for="row in internalCustomers" :key="row.id" :value="row.id">{{ row.name }}</option>
      </select>
      <div>
        <h2>{{ title }}</h2>
        <p>{{ data.customer_name || customerContextLabel }}</p>
      </div>
      <button v-if="!customerAccountActor" type="button" @click="navigate('customerFulfillmentManual')">客户履约手册</button>
      <button type="button" @click="load" :disabled="loading">刷新</button>
    </header>
    <p v-if="error" class="notice error" role="alert">{{ error }}</p>
    <p v-if="message" class="notice ok">{{ message }}</p>
    <p v-if="loading">加载中…</p>
    <template v-if="!loading && data.customer_id">
      <template v-if="portalPage === 'customerProcessingPortal'">
        <section class="metrics">
          <article v-for="metric in metrics" :key="metric.label">
            <span>{{ metric.label }}</span
            ><strong>{{ metric.value }}</strong>
          </article>
        </section>
        <section class="panel">
          <h3>常用入口</h3>
          <div class="links">
            <button v-for="item in menuItems" :key="item.key" type="button" @click="navigate(item.key)">
              {{ item.label }}
            </button>
          </div>
        </section>
      </template>
      <CustomerDirectShipForm
        v-else-if="portalPage === 'customerDirectShip'"
        :customer-id="data.customer_id"
        :customer-label="data.customer_name"
        :customer-portal="customerAccountActor"
      />
      <OrderEntryView
        v-else-if="portalPage === 'customerProductOrder'"
        :key="portalPage"
        :customer-portal="true"
        :fulfillment-mode="true"
        :portal-service="capability"
        :customer-context-id="data.customer_id"
        :customer-context-label="data.customer_name"
        workspace-mode="customer"
        @saved="navigate('customerOrders')"
      />
      <section v-else-if="portalPage === 'customerPriceTables'" class="panel">
        <p>选择价格表后点击预览查看商品、规格和阶梯价。</p>
        <table>
          <thead>
            <tr>
              <th>价格表</th>
              <th>版本</th>
              <th>发布日期</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <template v-for="list in data.price_lists || []" :key="list.id"
              ><tr>
                <td>{{ list.name }}</td>
                <td>{{ list.version_no }}</td>
                <td>{{ list.published_at }}</td>
                <td>
                  <button type="button" @click="preview(list.id)">{{ previewID === list.id ? '收起' : '预览' }}</button>
                </td>
              </tr>
              <tr v-if="previewID === list.id">
                <td colspan="4">
                  <p v-if="previewLoading">加载中…</p>
                  <table v-else class="price-preview">
                    <thead>
                      <tr>
                        <th>商品</th>
                        <th>规格</th>
                        <th>数量阶梯</th>
                        <th>计价单位</th>
                        <th>单价</th>
                      </tr>
                    </thead>
                    <tbody>
                      <tr v-for="(row, i) in previewRows" :key="i">
                        <td>{{ row.product_name }}</td>
                        <td>{{ row.spec }}</td>
                        <td>
                          {{ row.min_qty }}–{{ row.max_qty === '' ? '不限' : row.max_qty }} {{ row.quantity_unit }}
                        </td>
                        <td>{{ row.price_unit }}</td>
                        <td>{{ money(row.unit_price) }}</td>
                      </tr>
                      <tr v-if="!previewRows.length">
                        <td colspan="5">暂无价格明细</td>
                      </tr>
                    </tbody>
                  </table>
                </td>
              </tr>
            </template>
            <tr v-if="!data.price_lists?.length">
              <td colspan="4">暂无已发布价格表</td>
            </tr>
          </tbody>
        </table>
      </section>
      <section v-else-if="portalPage === 'customerOrders'" class="panel">
        <h3>履约客户订单</h3>
        <form class="links" @submit.prevent="loadOrders(1)">
          <input v-model.trim="query" placeholder="搜索订单号或商品" /><button>查询</button
          ><button
            v-if="!customerAccountActor"
            type="button"
            :disabled="selectedIDs.length < 2"
            @click="salesIDs = [...selectedIDs]"
          >
            合并销售单
          </button>
        </form>
        <table>
          <thead>
            <tr>
              <th v-if="!customerAccountActor">
                <input
                  type="checkbox"
                  :checked="orders.length > 0 && selectedIDs.length === orders.length"
                  :indeterminate="selectedIDs.length > 0 && selectedIDs.length < orders.length"
                  @change="selectedIDs = $event.target.checked ? orders.map((r) => r.id) : []"
                />
              </th>
              <th>订单号 / 日期</th>
              <th>金额</th>
              <th>付款 / 发货</th>
              <th>收件信息</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in orders" :key="row.id">
              <td v-if="!customerAccountActor"><input v-model="selectedIDs" type="checkbox" :value="row.id" /></td>
              <td>
                {{ row.order_no }}<small>{{ row.order_date }}</small>
              </td>
              <td>{{ money(row.grand_total) }}</td>
              <td>{{ row.pay_status }} / {{ row.ship_status }}</td>
              <td>
                <span v-if="!completeRecipient(row)" class="warning">待补收件信息</span
                ><span v-else
                  >{{ row.receiver_name }}<small>{{ row.receiver_phone }}</small></span
                >
              </td>
              <td>
                <button type="button" @click="openDetail(row)">明细 / 收件信息</button
                ><button type="button" @click="salesIDs = [row.id]">销售单</button
                ><button
                  :disabled="!['已发货', '已出库', '已签收', '已收货', '已完成'].includes(row.ship_status)"
                  @click="deliveryID = row.id"
                >
                  出库单
                </button>
              </td>
            </tr>
            <tr v-if="!orders.length">
              <td colspan="6">暂无订单</td>
            </tr>
          </tbody>
        </table>
        <PaginationControls
          :page="page"
          :page-size="pageSize"
          :total="total"
          :disabled="loading"
          @change="
            ({ page: next, pageSize: size }) => {
              pageSize = size
              loadOrders(next)
            }
          "
        />
      </section>
      <template v-else-if="portalPage === 'customerInventory'">
        <section class="panel">
          <h3>原料 / 包材库存</h3>
          <table>
            <thead>
              <tr>
                <th>物料</th>
                <th>规格</th>
                <th>数量</th>
                <th>重量(g)</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(row, i) in data.custody_balances || []" :key="i">
                <td>{{ row.item_name }}</td>
                <td>{{ row.spec }}</td>
                <td>{{ row.quantity_units }}</td>
                <td>{{ row.quantity_g }}</td>
              </tr>
              <tr v-if="!data.custody_balances?.length">
                <td colspan="4">暂无托管库存</td>
              </tr>
            </tbody>
          </table>
        </section>
        <section class="panel">
          <h3>成品库存</h3>
          <table>
            <thead>
              <tr>
                <th>商品</th>
                <th>规格</th>
                <th>仓库</th>
                <th>数量</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(row, i) in data.finished_goods || []" :key="i">
                <td>{{ row.product_name }}</td>
                <td>{{ row.spec_g }}g</td>
                <td>{{ row.warehouse }}</td>
                <td>{{ row.quantity_units }}</td>
              </tr>
              <tr v-if="!data.finished_goods?.length">
                <td colspan="4">暂无成品库存</td>
              </tr>
            </tbody>
          </table>
        </section>
      </template>
      <section v-else-if="portalPage === 'customerProcessing'" class="panel">
        <div class="portal-head"><h3>加工订单</h3></div>
        <table>
          <thead>
            <tr>
              <th>订单号</th>
              <th>加工类型</th>
              <th>成品</th>
              <th>状态</th>
              <th>申请 / 入库 / 可预订</th>
              <th>计划 / 工单</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in processingRequests" :key="row.id" class="clickable-row" :class="{ 'roast-row': row.roast_batch }" @click="selectProcessingRequest(row.id)">
              <td><button class="number-link" @click.stop="selectProcessingRequest(row.id)">{{ row.request_no }}</button><small>{{ row.created_at }}</small></td>
              <td v-if="row.roast_batch">咖啡烘焙 · {{ roastWeight(row.roast_batch.input_g) }}<small>{{ row.customer_name || data.customer_name }}</small></td>
              <td v-else>{{ row.work_order_type_name || (row.processing_plan ? '代加工' : '历史代加工') }}<small>{{ row.customer_name || data.customer_name }}</small></td>
              <td v-if="row.roast_batch">
                <div v-for="(line,index) in roastResults(row.roast_batch)" :key="index">{{ line.title }} × {{ line.amount }}</div>
              </td>
              <td v-else>{{ (row.items || []).map((item) => `${item.product_name} ${item.spec_name || ''}`).join('、') }}</td>
              <td>{{ processingStatusLabel(row.status, row.processing_plan ? '生产需求' : row.work_order_type_name) }}</td>
              <td v-if="row.processing_plan?.fixed_batch">
                <div v-for="item in row.items" :key="item.id">{{ item.spec_name || item.product_name }} · {{ item.qty }} / {{ item.actual_inbound_qty || 0 }} {{ item.inventory_unit }}</div>
              </td>
              <td v-else-if="row.processing_plan">目标 {{ executionQuantity(row.processing_plan.target_qty,row.processing_plan.unit) }}
                <small v-if="row.actual_inbound_qty != null">已入库 {{ executionQuantity(row.actual_inbound_qty,row.processing_plan.unit) }}</small>
              </td>
              <td v-else-if="row.roast_batch">
                <div v-for="item in row.items" :key="item.id">{{ item.spec_name || item.product_name }} · {{ item.qty }} / {{ item.actual_inbound_qty || 0 }} / {{ customerProcessingProgress(item).remainingReservableQty }} {{ item.inventory_unit }}</div>
              </td>
              <td v-else>{{ row.requested_qty || 0 }} / {{ row.actual_inbound_qty || 0 }} / {{ row.remaining_reservable_qty || 0 }}</td>
              <td v-if="row.processing_plan">已安排 {{ row.processing_plan.batches?.length || 0 }} 批<small>待安排 {{ executionQuantity(row.processing_plan.pending_qty,row.processing_plan.unit) }}</small><small v-if="row.processing_plan.closed_qty">已结束 {{ executionQuantity(row.processing_plan.closed_qty,row.processing_plan.unit) }}</small></td>
              <td v-else-if="row.roast_batch">{{ roastPlanSummary(row.items) }}</td>
              <td v-else>{{ (row.items || []).map((item) => item.work_order_no || (item.production_plan_id ? `计划 #${item.production_plan_id}` : '待计划')).join('、') }}</td>
            </tr>
            <tr v-if="!processingRequests.length"><td colspan="6">暂无加工订单</td></tr>
          </tbody>
        </table>
        <nav v-if="processingPage > 1 || hasMoreRequests" aria-label="加工订单分页" class="processing-pages"><button :disabled="loadingPage || processingPage === 1" @click="changeProcessingPage(processingPage-1)">上一页</button><span>第 {{ processingPage }} 页</span><button :disabled="loadingPage || !hasMoreRequests" @click="changeProcessingPage(processingPage+1)">下一页</button></nav>
      </section>
      <section v-else-if="portalPage === 'customerSettlement'" class="panel">
        <h3>结算中心</h3>
        <div class="links">
          <button @click="navigate('financeExpenses')">费用明细</button
          ><button @click="navigate('financeReport')">经营报告</button
          ><button @click="navigate('financeClosing')">结账相关</button>
        </div>
        <table>
          <thead>
            <tr>
              <th>结算单</th>
              <th>期间</th>
              <th>金额</th>
              <th>状态</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(row, i) in data.settlements || []" :key="i">
              <td>{{ row.settlement_no }}</td>
              <td>{{ row.period_start }} ~ {{ row.period_end }}</td>
              <td>{{ money(row.total_amount) }}</td>
              <td>{{ row.status }}</td>
            </tr>
            <tr v-if="!data.settlements?.length">
              <td colspan="4">暂无结算单</td>
            </tr>
          </tbody>
        </table>
      </section>
      <CustomerMallView v-else-if="portalPage === 'customerMall'" :customer-id="data.customer_id" />
    </template>
    <div v-if="selectedProcessingRequest" class="drawer-mask" @click.self="!saving && (selectedProcessingRequest = null)">
      <aside class="drawer processing-detail-drawer">
        <div class="portal-head"><div><small>{{ roastBatch ? '咖啡烘焙' : selectedProcessingRequest.work_order_type_name || (selectedProcessingRequest.processing_plan ? '代加工' : '历史代加工') }} · 加工订单详情</small><h3>{{ selectedProcessingRequest.request_no }}</h3><p>{{ selectedProcessingRequest.customer_name || data.customer_name }} · {{ processingStatusLabel(selectedProcessingRequest.status, selectedProcessingRequest.processing_plan ? '生产需求' : selectedProcessingRequest.work_order_type_name) }}</p></div><button :disabled="saving" @click="selectedProcessingRequest = null">关闭</button></div>
        <button v-if="parentRequestID" type="button" :disabled="saving" @click="selectProcessingRequest(parentRequestID)">返回加工订单</button>
        <p v-if="selectedProcessingRequest.processing_plan?.pending_qty > 0" class="planning-note" role="status">剩余需求由生产计划核料并安排工单。</p>
        <ProcessingPlanSummary v-if="selectedProcessingRequest.processing_plan" :plan="selectedProcessingRequest.processing_plan" snapshot
          :request-id="selectedProcessingRequest.id" :inbound="selectedProcessingRequest.processing_plan.fixed_batch ? undefined : selectedProcessingRequest.actual_inbound_qty"
          :busy="saving" @batch="selectProcessingRequest($event, selectedProcessingRequest.id)" />
        <ProcessingPendingActions v-if="!customerAccountActor && canManageRequests && selectedProcessingRequest.processing_plan?.pending_qty > 0"
          :key="selectedProcessingRequest.id" :base="processingEndpointBase()" :request="selectedProcessingRequest"
          @busy="saving=$event" @updated="updateBatches" />
        <ProcessingCharges v-if="canReadBills || (customerAccountActor && capabilityCodes(data.capabilities).includes('settlement'))" :customer-id="Number(data.customer_id)" :customer-portal="customerAccountActor" :request-no="selectedProcessingRequest.request_no" :estimate="selectedProcessingRequest.pricing_quote?.total_amount" />
        <ProcessingQuote v-if="canReadCharges" :quote="selectedProcessingRequest.pricing_quote" :dynamic="dynamicPricing"
          :locked="!!selectedProcessingRequest.pricing_quote && dynamicPricing" />
        <section v-if="!selectedProcessingRequest.processing_plan" class="processing-timeline"><article v-for="step in customerProcessingTimeline(selectedProcessingRequest)" :key="step.key" :class="step.state"><span></span><strong>{{ step.label }}</strong><small>{{ step.time }}</small></article></section>
        <section v-if="roastBatch" class="processing-detail-item roast-result">
          <strong>{{ roastBatch.custom ? '自定义烘焙' : '烘焙' }} {{ roastWeight(roastBatch.input_g) }}</strong>
          <div>预计熟豆 {{ roastBatch.output_g }} g · 预计余料 {{ roastBatch.remaining_g }} g</div>
          <div v-if="roastBatch.actual_output_g != null">实际熟豆 {{ roastBatch.actual_output_g }} g <span v-if="roastBatch.actual_remaining_g != null">· 实际余料 {{ roastBatch.actual_remaining_g }} g</span></div>
          <div v-for="(line,index) in roastResults(roastBatch)" :key="index">
            <strong>{{ line.title }} · {{ line.fill ? '装满' : '指定数量' }}</strong>
            <div>预计 {{ line.detail }}</div><div v-if="line.actual">实际 {{ line.actual }}</div>
            <div v-if="line.error" class="error">{{ line.error }}</div>
            <div v-if="!customerAccountActor && line.fillReview" class="roast-review">{{ line.fillReview }}</div>
          </div>
          <p v-if="roastBatch.error" class="error">{{ roastBatch.error }}</p>
          <p v-if="selectedProcessingRequest.status==='paused'" class="error">生产暂停，请联系工厂核对实际产出和分配数量。</p>
          <div class="links">
            <button v-if="selectedProcessingRequest.replaces_request_id" :disabled="saving" @click="selectProcessingRequest(selectedProcessingRequest.replaces_request_id)">查看原订单</button>
            <button v-if="selectedProcessingRequest.replaced_by_request_id" :disabled="saving" @click="selectProcessingRequest(selectedProcessingRequest.replaced_by_request_id)">查看调整后订单</button>
            <button v-if="selectedProcessingRequest.can_replace_roast && canManageRequests" :disabled="saving" @click="toggleCorrection">{{ correction ? '取消调整' : '调整整单' }}</button>
          </div>
          <p v-if="correctionError" class="error">{{ correctionError }}</p>
          <RoastOrderForm v-if="correction" :can-configure-workstations="canConfigureWorkstations && !customerAccountActor" :base="processingEndpointBase()" :products="correction" :previous="selectedProcessingRequest"
            :show-fees="canReadCharges" @busy="saving=$event" @created="openCorrectedRequest" />
        </section>
        <section v-else-if="!selectedProcessingRequest.processing_plan" class="metrics processing-detail-metrics"><article><span>申请数量</span><strong>{{ customerProcessingRequestProgress.requestedQty }}</strong></article><article><span>累计入库</span><strong>{{ customerProcessingRequestProgress.inboundQty }}</strong></article><article><span>订单占用</span><strong>{{ customerProcessingRequestProgress.orderOccupiedQty }}</strong></article><article><span>剩余可预订</span><strong>{{ customerProcessingRequestProgress.remainingReservableQty }}</strong></article></section>
        <article v-for="item in selectedProcessingRequest.items || []" :key="item.id" class="processing-detail-item">
          <p v-if="item.operations?.length">{{ item.operations.map(op => op.operation_name).join(' → ') }}</p>
          <div v-if="roastBatch || selectedProcessingRequest.processing_plan?.fixed_batch">
            申请 {{ item.qty }} {{ item.inventory_unit }} · 已入库 {{ item.actual_inbound_qty || 0 }} {{ item.inventory_unit }}
            <template v-if="!selectedProcessingRequest.processing_plan"> · 可预订 {{ customerProcessingProgress(item).remainingReservableQty }} {{ item.inventory_unit }}</template>
            <strong v-if="item.output_shortfall_qty > 0" class="error">产出缺口 {{ item.output_shortfall_qty }} {{ item.inventory_unit }}</strong>
          </div>
          <form v-if="!roastBatch && !selectedProcessingRequest.processing_plan && item.can_increase && canManageRequests" class="links" @submit.prevent="increaseProcessing(item)">
            <label>加单后的总量（{{ item.inventory_unit || '件' }}）<input v-model.number="increaseTotals[item.id]" type="number" :min="Number((Number(item.qty)+processingQuantityStep(item.inventory_unit)).toFixed(3))" :step="processingQuantityStep(item.inventory_unit)" required /></label>
            <button :disabled="saving">保存加量</button>
          </form>
          <p v-else-if="selectedProcessingRequest.started_at || item.started_at">工序已开工，工单数量已锁定。</p>
          <div class="portal-head"><div><strong>{{ item.product_name }}</strong><small>{{ item.spec_name || (item.spec_g ? `${item.spec_g}g` : '未记录规格') }} · BOM {{ item.bom_version_no || '-' }}</small></div><span>{{ processingStatusLabel(item.status, selectedProcessingRequest.work_order_type_name) }}</span></div>
          <div class="processing-detail-grid"><span>目标仓库 <strong>{{ item.target_warehouse || '-' }}</strong></span><span>物料预订 <strong>{{ item.material_reserved_g || item.material_reserved_units || 0 }}</strong></span><span>生产计划 <strong>{{ item.production_plan_id || '-' }}</strong></span><span>生产工单 <strong>{{ item.work_order_no || '-' }}</strong></span></div>
          <details v-if="item.materials?.some(row => row.owner_type)">
            <summary>BOM 组成</summary>
            <ul>
              <li v-for="(row,index) in item.materials" :key="index">
                {{ row.material_name || row.name }} · {{ processingMaterialSourceLabel(row) }}
                · {{ processingMaterialQuantities(row).required }}<template v-if="row.ratio_pct > 0"> · {{ row.ratio_pct }}%</template>
              </li>
            </ul>
          </details>
          <div v-for="order in processingWorkOrders(item)" :key="order.id" class="related-order">
            <button type="button" @click="navigateWorkOrder(order.id)">查看生产工单 {{ order.no || order.id }}</button>
            <section v-if="!customerAccountActor || expandedWorkOrder === order.id">
              <p v-if="!order.steps.length">尚无工序报工记录</p>
              <p v-for="(step,index) in order.steps" :key="index">{{ step.sequence }}. {{ step.operation }} · {{ processingStatusLabel(step.status) }} · 投入 {{ executionQuantity(step.actual_input_qty,step.input_unit) }} · 产出 {{ executionQuantity(step.actual_output_qty,step.output_unit) }}</p>
              <button v-if="customerAccountActor" type="button" @click="expandedWorkOrder=0">返回加工订单 {{ selectedProcessingRequest.request_no }}</button>
            </section>
          </div>
          <div v-for="link in item.supply_links || []" :key="link.id" class="related-order">
            <span>{{ link.component_name }} · <button v-if="link.source_request_no && link.source_request_no !== selectedProcessingRequest.request_no" class="number-link" @click="selectProcessingNumber(link.source_request_no)">{{ link.source_request_no }}</button><template v-else>{{ link.source_request_no || link.source_warehouse }}</template> → <button v-if="link.consumer_request_no && link.consumer_request_no !== selectedProcessingRequest.request_no" class="number-link" @click="selectProcessingNumber(link.consumer_request_no)">{{ link.consumer_request_no }}</button><template v-else>{{ link.consumer_request_no }}</template></span>
            <span>预订 {{ link.required }} {{ link.unit }} · 实际交付 {{ link.converted }} {{ link.unit }}<strong v-if="link.shortfall"> · 缺 {{ link.shortfall }} {{ link.unit }}，{{ link.replenishment_plans?.length ? '已关联补产' : '待工厂处理' }}</strong></span>
            <span v-for="plan in link.replenishment_plans || []" :key="plan.plan_no">补产单 {{ plan.plan_no }} · {{ productionPlanStatusLabel(plan.status) }}</span>
          </div>
          <div v-for="order in item.related_orders || []" :key="order.order_id" class="related-order"><button type="button" class="number-link" @click="openRelatedOrder(order)">{{ order.order_no }}</button><span>预订 {{ order.reserved_qty }} · 已转库存 {{ order.converted_qty }} · 缺口 {{ order.shortfall_qty }}</span></div>
        </article>
      </aside>
    </div>
    <div v-if="detail" class="drawer-mask" @click.self="detail = null">
      <aside class="drawer">
        <button @click="detail = null">关闭</button>
        <h3>{{ detail.order_no }} · 订单明细</h3>
        <p>价格表版本：{{ detail.bean_list_version_no || '按明细' }}</p>
        <p>
          订单金额 {{ money(detail.grand_total) }} · 运费 {{ money(detail.shipping_amount) }} · 优惠
          {{ money(detail.discount_amount) }}
        </p>
        <table>
          <thead>
            <tr>
              <th>商品</th>
              <th>规格</th>
              <th>数量</th>
              <th>金额</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(row, i) in detail.items || []" :key="i">
              <td>{{ row.customer_product_display_name_snapshot || row.product_name || row.name }}</td>
              <td>
                {{ row.bom_spec_name || row.spec }}<small>{{ row.bean_list_version_no }}</small>
              </td>
              <td>{{ row.qty }}</td>
              <td>{{ money(row.line_total) }}</td>
            </tr>
          </tbody>
        </table>
        <form class="fields" @submit.prevent="saveRecipient">
          <label>收件人<input v-model.trim="recipient.receiver_name" required /></label
          ><label>电话<input v-model.trim="recipient.receiver_phone" required /></label
          ><label>地址<input v-model.trim="recipient.receiver_address" required /></label>
          <p v-if="!canEditRecipient">已发货或作废订单不能修改收件信息。</p>
          <button :disabled="saving || !canEditRecipient">保存收件信息</button>
        </form>
      </aside>
    </div>
    <div v-if="deliveryID" class="drawer-mask" @click.self="deliveryID = 0">
      <aside class="drawer"><DeliveryNoteView :order-id="deliveryID" embedded @close="deliveryID = 0" /></aside>
    </div>
    <div v-if="salesIDs.length" class="drawer-mask" @click.self="salesIDs = []">
      <aside class="drawer">
        <SalesOrderView
          :order-id="salesIDs.length === 1 ? salesIDs[0] : 0"
          :order-ids="salesIDs.length > 1 ? salesIDs : []"
          embedded
          @close="salesIDs = []"
        />
      </aside>
    </div>
  </div>
</template>
<script setup>
import { productionPlanStatusLabel } from '../lib/produce-plan.js'
import { computed, reactive, ref, watch } from 'vue'
import { apiGet, apiSend } from '../api/client'
import OrderEntryView from './OrderEntryView.vue'
import CustomerDirectShipForm from '../components/CustomerDirectShipForm.vue'
import SalesOrderView from './SalesOrderView.vue'
import PaginationControls from '../components/PaginationControls.vue'
import DeliveryNoteView from './DeliveryNoteView.vue'
import { fetchCustomerFulfillmentOrders, fetchCustomerFulfillmentOrderDetail } from '../api/customer-fulfillment'
import CustomerMallView from './CustomerMallView.vue'
import { capabilityCodes, customerWorkspaceMenu, customerWorkspaceCapability, customerWorkspacePages } from '../lib/customer-workspace'
import ProcessingCharges from '../components/ProcessingCharges.vue'
import ProcessingPlanSummary from '../components/ProcessingPlanSummary.vue'
import ProcessingPendingActions from '../components/ProcessingPendingActions.vue'
import ProcessingQuote from '../components/ProcessingQuote.vue'
import RoastOrderForm from '../components/RoastOrderForm.vue'
import { replacementProducts, roastResults, roastWeight } from '../lib/roast-order'
import ProductionReturnLink from '../components/ProductionReturnLink.vue'
import { increasedQuantity, processingMaterialQuantities, processingMaterialSourceLabel, processingQuantityStep, processingRequestDestination, processingWorkOrders } from '../lib/customer-processing-workflow'
import { customerProcessingProgress, customerProcessingTimeline } from '../lib/customer-processing-trace'
const props = defineProps({
  canReadCharges: Boolean,
  canReadBills: Boolean,
  prefill: Object,
  canManageRequests: Boolean,
  canConfigureWorkstations: Boolean,
  embedded: {type: Boolean, default: false},
  portalPage: { type: String, default: 'customerProcessingPortal' },
  viewParams: { type: Object, default: () => ({}) },
  customerContextId: { type: [String, Number], default: 0 },
  customerContextLabel: { type: String, default: '' },
  customerAccountActor: { type: Boolean, default: false }
})
const emit = defineEmits(['open-related-order'])
const processingPage = ref(1), hasMoreRequests = ref(false), loadingPage = ref(false)
function openRelatedOrder(order) {
  selectedProcessingRequest.value=null
  emit('open-related-order', order)
}
const expandedWorkOrder = ref(0)
const internalCustomerID = ref(0),
  internalCustomers = ref([]),
  pageSize = ref(10),
  deliveryID = ref(0)
const loading = ref(false),
  saving = ref(false),
  error = ref(''),
  message = ref(''),
  data = ref({}),
  processingRequests = ref([]),
  selectedProcessingRequest = ref(null),
  previewID = ref(0),
  previewRows = ref([]),
  previewLoading = ref(false),
  orders = ref([]),
  query = ref(''),
  page = ref(1),
  total = ref(0),
  selectedIDs = ref([]),
  detail = ref(null),
  salesIDs = ref([])
const recipient = reactive({ receiver_name: '', receiver_phone: '', receiver_address: '' })
const customerProcessingRequestProgress = computed(() => {
  const rows = selectedProcessingRequest.value?.items || []
  return rows.reduce((total, item) => {
    const progress = customerProcessingProgress(item)
    for (const key of Object.keys(total)) total[key] += progress[key]
    return total
  }, { requestedQty: 0, inboundQty: 0, orderOccupiedQty: 0, remainingReservableQty: 0 })
})
const capability = computed(() => customerWorkspaceCapability(props.portalPage))
const title = computed(() =>
  props.portalPage === 'customerProcessingPortal'
    ? '首页'
    : props.portalPage === 'customerOrders'
      ? '我的订单'
      : customerWorkspacePages.find((p) => p[0] === props.portalPage)?.[1] || '客户中心'
)
const menuItems = computed(() =>
  customerWorkspaceMenu(data.value.capabilities)
    .flatMap((g) => g.items)
    .filter((i) => i.key !== 'customerProcessingPortal')
)
const metrics = computed(() =>
  [
    ['orders', '订单数量'],
    ['pending_shipment', '待发货'],
    ['missing_recipient', '待补收件信息'],
    ['warehouses', '托管仓库'],
    ['finished_goods_units', '成品库存数量'],
    ['finished_goods_kg', '成品库存(kg)'],
    ['pending_settlement_amount', '待结算金额']
  ]
    .filter(([k]) => data.value[k] !== undefined)
    .map(([k, label]) => ({ label, value: k.includes('amount') ? money(data.value[k]) : data.value[k] }))
)
function money(value) {
  return Number(value || 0).toFixed(2)
}
function completeRecipient(row) {
  return ['receiver_name', 'receiver_phone', 'receiver_address'].every((k) => String(row[k] || '').trim())
}
const canEditRecipient = computed(
  () =>
    detail.value &&
    !detail.value.is_void &&
    !['已发货', '已出库', '已签收', '已收货', '已完成'].includes(detail.value.ship_status)
)
function scopedURL(path, params = {}) {
  const query = new URLSearchParams(params)
  if (!props.customerAccountActor) {
    const id = Number(
      internalCustomerID.value || props.customerContextId || props.viewParams.customer_id || data.value.customer_id || 0
    )
    if (id) query.set('customer_id', String(id))
  }
  return path + (query.size ? '?' + query : '')
}
function processingEndpointBase() {
  return props.customerAccountActor
    ? '/api/customer-processing/portal'
    : `/api/customer-processing/internal/${data.value.customer_id}`
}
function roastPlanSummary(items) {
  const references = new Set()
  let pending = 0
  for (const item of items || []) {
    if (item.work_order_no) references.add(item.work_order_no)
    else if (item.production_plan_id) references.add(`计划 #${item.production_plan_id}`)
    else pending++
  }
  if (!references.size) return pending ? '待计划' : '—'
  if (pending) references.add(`${pending} 项待计划`)
  return [...references].join('、')
}

function processingStatusLabel(status, typeName) {
  if (status === 'awaiting_schedule') return '待安排'
  if (status === 'awaiting_materials') return '待补料'
  if (status === 'planned' && typeName) return '已排产'
  if (typeName && status === 'submitted') return '待排产'
  return (
    {
      pending:'待排产',ready:'待开工',in_progress:'生产中',
      submitted: '待接单',
      draft: '待接单',
      planned: '待接单',
      released: '已接单',
      running: '开始生产',
      paused: '开始生产（暂停）',
      partially_completed: '开始生产（部分入库）',
      completed: '生产完成',
      cancelled: '已取消'
    }[String(status || '').trim()] || '待接单'
  )
}
function navigate(key) {
  window.dispatchEvent(
    new CustomEvent('kferp:navigate-view', {
      detail: {
        key,
        params: { customer_id: data.value.customer_id },
        returnNavigation: { key: props.portalPage, params: { customer_id: data.value.customer_id }, label: title.value }
      }
    })
  )
}
function executionQuantity(qty,unit) {
  return qty == null || !unit ? '未记录' : qty+' '+unit
}
function navigateWorkOrder(workOrderID) {
  if(props.customerAccountActor) { expandedWorkOrder.value=Number(workOrderID); return }
  const destination=processingRequestDestination(data.value.customer_id,selectedProcessingRequest.value.id)
  window.dispatchEvent(new CustomEvent('kferp:navigate-view', { detail: { key: 'workOrders', params: { work_order_id: Number(workOrderID), customer_id: data.value.customer_id }, returnNavigation: { ...destination, label: '返回加工订单' } } }))
  selectedProcessingRequest.value = null
}
let loadVersion = 0
async function load() {
  const version = ++loadVersion
  selectedProcessingRequest.value=null
  processingRequests.value=[]
  data.value={}
  message.value=''
  expandedWorkOrder.value=0
  loading.value = true
  error.value = ''
  previewID.value = 0
  selectedIDs.value = []
  detail.value = null
  try {
    if (props.embedded && props.portalPage === 'customerProcessing') {
      data.value = {customer_id: Number(props.customerContextId), customer_name: props.customerContextLabel}
      await loadProcessingWorkspace()
      return
    }
    if (
      !props.customerAccountActor &&
      !internalCustomerID.value &&
      !props.customerContextId &&
      !props.viewParams.customer_id
    ) {
      internalCustomers.value = (await apiGet('/api/customer-fulfillment/customers?limit=200')).customers || []
      return
    }
    const section =
      props.portalPage === 'customerProcessingPortal'
        ? 'home'
        : props.portalPage === 'customerOrders'
          ? 'context'
          : capability.value
    const result = await apiGet(scopedURL('/api/customer-processing/portal/workspace', { page: section }))
    if (version !== loadVersion) return
    data.value = result
    if (props.portalPage === 'customerOrders') await loadOrders(1)
    if (props.portalPage === 'customerProcessing') await loadProcessingWorkspace()
  } catch (e) {
    if (version === loadVersion) error.value = e.message
  } finally {
    if (version === loadVersion) loading.value = false
  }
}
async function preview(id) {
  if (previewID.value === id) {
    previewID.value = 0
    return
  }
  previewID.value = id
  previewLoading.value = true
  previewRows.value = []
  error.value = ''
  try {
    const result = await apiGet(
      scopedURL('/api/customer-processing/portal/workspace', { page: 'bean_list', publication_id: id })
    )
    if (previewID.value === id) previewRows.value = result.rows || []
  } catch (e) {
    error.value = e.message
  } finally {
    if (previewID.value === id) previewLoading.value = false
  }
}
async function loadOrders(next) {
  error.value = ''
  try {
    const result = await fetchCustomerFulfillmentOrders(data.value.customer_id, {
      page: next,
      limit: pageSize.value,
      q: query.value
    })
    orders.value = result.rows || []
    total.value = result.total || result.summary?.orders || 0
    page.value = next
    selectedIDs.value = []
  } catch (e) {
    error.value = e.message
  }
}
async function openDetail(row) {
  error.value = ''
  try {
    const result = await fetchCustomerFulfillmentOrderDetail(row.id)
    detail.value = {
      ...row,
      ...(result.edit_data || result.order || result),
      items: result.edit_data?.items || result.items || result.order?.items || []
    }
    Object.assign(recipient, Object.fromEntries(Object.keys(recipient).map((k) => [k, detail.value[k] || ''])))
  } catch (e) {
    error.value = e.message
  }
}
async function saveRecipient() {
  if (saving.value) return
  saving.value = true
  error.value = ''
  try {
    await apiSend(scopedURL(`/api/customer-processing/portal/orders/${detail.value.id}/recipient`), {
      method: 'PATCH',
      body: recipient
    })
    message.value = '收件信息已保存'
    detail.value = null
    await loadOrders(page.value)
  } catch (e) {
    error.value = e.message
  } finally {
    saving.value = false
  }
}
const dynamicPricing = computed(() => {
  const order = selectedProcessingRequest.value
  return order?.processing_plan ? !order.processing_plan.fixed_batch : !!order?.pricing_quote?.dynamic_processing
})
const roastBatch = computed(() => selectedProcessingRequest.value?.roast_batch)
const correction = ref(null)
const correctionError = ref('')
watch(selectedProcessingRequest, () => { correction.value=null; correctionError.value='' })
async function toggleCorrection() {
  if (correction.value) { correction.value=null; return }
  const request = selectedProcessingRequest.value
  if (!request?.can_replace_roast || !props.canManageRequests || saving.value) return
  saving.value = true
  correctionError.value = ''
  try {
    const catalog = await apiGet(processingEndpointBase() + '/work-order-types')
    if (selectedProcessingRequest.value === request) correction.value = replacementProducts(request.roast_batch,catalog.rows || [])
  } catch(e) {
    if (selectedProcessingRequest.value === request) correctionError.value=e.message
  } finally { saving.value=false }
}
async function openCorrectedRequest(result) {
  correction.value=null
  selectedProcessingRequest.value=result
  message.value='调整已提交，新订单由生产计划核料并安排。'
  try { await Promise.all([loadProcessingWorkspace(false),selectProcessingRequest(result.id)]) }
  catch(e) { error.value=e.message }
}
function updateBatches(updated) {
  if (props.customerAccountActor || !props.canManageRequests || selectedProcessingRequest.value?.id !== updated.id) return
  requestedDetailVersion++
  selectedProcessingRequest.value=updated
  processingRequests.value=processingRequests.value.map(row=>row.id===updated.id ? updated : row)
  message.value='剩余需求已结束'
}
const increaseTotals=reactive({})
async function increaseProcessing(item) {
  if(saving.value) return
  saving.value=true;error.value=''
  try {
    const id=selectedProcessingRequest.value.id
    const key=['increase',id,item.id,item.qty,increaseTotals[item.id]].join('-')
    const result=await apiSend(`${processingEndpointBase()}/processing-requests/${id}/increase`, {body:increasedQuantity(item,increaseTotals[item.id],key)})
    await loadProcessingWorkspace()
    selectedProcessingRequest.value=result.request || result
    delete increaseTotals[item.id];message.value='原加工订单已更新'
  } catch (e) {error.value=e.message} finally {saving.value=false}
}
async function changeProcessingPage(nextPage) {
  if (loadingPage.value) return
  loadingPage.value=true
  try { await loadProcessingWorkspace(false,nextPage) } catch (e) { error.value=e.message } finally { loadingPage.value=false }
}
async function loadProcessingWorkspace(openRequested = true, nextPage = 1) {
  const base = processingEndpointBase(), customer=data.value.customer_id
  const requests = await apiGet(base + '/processing-requests?limit=30&page=' + nextPage)
  if (base !== processingEndpointBase() || customer!==data.value.customer_id) return
  processingPage.value = nextPage
  hasMoreRequests.value = Boolean(requests.has_next)
  processingRequests.value = requests.rows || []
  if (openRequested) await openRequestedProcessingRequest()
}
const parentRequestID=ref(0)
let requestedDetailVersion=0
async function selectProcessingRequest(id, parentID=0) {
  const version=++requestedDetailVersion
  const base=processingEndpointBase()
  const customerID=data.value.customer_id
  expandedWorkOrder.value=0
  try {
    const result=await apiGet(`${base}/processing-requests/${Number(id)}`)
    if(version===requestedDetailVersion && customerID===data.value.customer_id && base===processingEndpointBase()) {
      selectedProcessingRequest.value=result.request
      parentRequestID.value=parentID
    }
  } catch(e) { if(version===requestedDetailVersion && customerID===data.value.customer_id) error.value=e.message }
}
async function openRequestedProcessingRequest() {
  const requestedID = Number(props.viewParams.processing_request_id || 0)
  const requestedNo = String(props.viewParams.processing_request_no || '').trim()
  const customer = data.value.customer_id
  if (!customer) return
  if (requestedID) return selectProcessingRequest(requestedID)
  if (requestedNo) return selectProcessingNumber(requestedNo)
}
async function selectProcessingNumber(requestedNo) {
  const customer = data.value.customer_id
  const version = ++requestedDetailVersion
  let row = processingRequests.value.find(record => record.request_no === requestedNo)
  if (!row) {
    try {
      const result = await apiGet(processingEndpointBase() + '/processing-requests?request_no=' + encodeURIComponent(requestedNo))
      if (data.value.customer_id !== customer || version !== requestedDetailVersion) return
      row = result.rows?.[0]
    } catch (e) { if (data.value.customer_id === customer) error.value = e.message; return }
  }
  if (row) await selectProcessingRequest(row.id)
  else error.value = '未找到此加工订单，请核对订单号。'
}
watch(() => [props.portalPage, props.customerContextId, props.viewParams.customer_id], load, { immediate: true })
watch(() => [props.viewParams.processing_request_id, props.viewParams.processing_request_no], openRequestedProcessingRequest)
</script>
<style scoped>
.planning-note { color: #205641; font-size: 14px; line-height: 1.5; }
.roast-review{background:#fff6de;color:#77480e;padding:10px;border-radius:6px;margin-top:6px}.roast-result{background:#f7fbf8}.roast-result .error{color:#a13225}.processing-pages{display:flex;align-items:center;justify-content:flex-end;gap:12px;margin-top:18px}.new-work-order{background:#278456;color:#fff;border:0;border-radius:6px;padding:9px 16px;cursor:pointer}.number-link{border:0;background:transparent;color:#226a49;font:inherit;text-decoration:underline;cursor:pointer}

.page {
  display: grid;
  gap: 16px;
}
.portal-head,
.links {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.panel {
  padding: 18px;
  background: white;
  border: 1px solid #e2e8e4;
  border-radius: 10px;
  overflow: auto;
}
.metrics {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 12px;
}
.metrics article {
  display: grid;
  gap: 12px;
  padding: 20px;
  background: #f1f6f2;
  border: 1px solid #dce6de;
  border-radius: 10px;
}
.metrics strong {
  font-size: 28px;
}
.fields {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 14px;
  margin: 16px 0;
}
.processing-request,
.processing-preview {
  display: grid;
  gap: 12px;
  margin: 16px 0;
}
.processing-line {
  display: grid;
  grid-template-columns: minmax(260px, 2fr) minmax(120px, 1fr) auto;
  gap: 12px;
  align-items: end;
  padding: 12px;
  border: 1px solid #dce6de;
  border-radius: 8px;
  background: #f8faf8;
}
.processing-preview {
  padding: 14px;
  border: 1px solid #b9d8be;
  border-radius: 8px;
  background: #f1faf2;
}
.processing-preview.blocked {
  border-color: #efb2b2;
  background: #fff3f3;
}
label {
  display: grid;
  gap: 6px;
}
table {
  width: 100%;
  border-collapse: collapse;
  text-align: left;
}
th,
td {
  padding: 12px;
  border-bottom: 1px solid #e6ebe7;
}
th {
  white-space: nowrap;
}
small {
  display: block;
  color: #66736c;
}
button {
  cursor: pointer;
  border: 1px solid #cbd9ce;
  border-radius: 6px;
  padding: 8px 12px;
  background: #f6f9f6;
  color: #284731;
}
button:disabled {
  opacity: 0.5;
  cursor: default;
}
input,
select {
  padding: 8px;
  border: 1px solid #cad5cc;
  border-radius: 5px;
  max-width: 100%;
}
.notice {
  padding: 12px;
  border-radius: 6px;
}
.error {
  color: #a32d2d;
  background: #fff0f0;
}
.ok {
  color: #285b32;
  background: #edf8ee;
}
.warning {
  color: #a35a16;
}
.drawer-mask {
  position: fixed;
  inset: 0;
  background: #0005;
  z-index: 60;
  display: flex;
  justify-content: flex-end;
}
.drawer {
  width: min(1100px, 95vw);
  background: #fff;
  padding: 24px;
  overflow: auto;
}
.price-preview {
  background: #f8faf8;
}
.roast-row .number-link,
.roast-row td:nth-child(4) { white-space: nowrap; }
.roast-row td:nth-child(3) { min-width: 14em; }
.roast-row td:nth-child(5) { min-width: 13em; }
.roast-row td:nth-child(3) div + div,
.roast-row td:nth-child(5) div + div { margin-top: 4px; }
.clickable-row{cursor:pointer}.clickable-row:hover{background:#f5faf6}.processing-detail-drawer{width:min(960px,96vw)}.processing-timeline{display:grid;grid-template-columns:repeat(4,1fr);gap:10px;padding:18px;margin:18px 0;border:1px solid #e4e8e5;border-radius:10px}.processing-timeline article{display:grid;justify-items:center;gap:6px;text-align:center}.processing-timeline article>span{width:14px;height:14px;border-radius:50%;background:#cfd7d2}.processing-timeline article.done>span,.processing-timeline article.current>span{background:#2f7a50}.processing-timeline article.current strong{color:#2f7a50}.processing-detail-metrics{margin-bottom:16px}.processing-detail-item{display:grid;gap:12px;padding:16px;margin-bottom:12px;border:1px solid #e2e8e4;border-radius:10px}.processing-detail-grid{display:grid;grid-template-columns:repeat(4,1fr);gap:10px}.processing-detail-grid span{display:grid;gap:5px;color:#66736c}.related-order{display:flex;justify-content:space-between;gap:12px;padding:10px;border-radius:7px;background:#f7f5f1}@media(max-width:720px){.processing-timeline,.processing-detail-grid{grid-template-columns:repeat(2,1fr)}}
.links {
  justify-content: flex-start;
  margin: 10px 0;
}
</style>
