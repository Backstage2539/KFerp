<template>
  <div class="page">
    <ProductionReturnLink :source="viewParams.return_navigation" />
    <section class="panel">
      <div class="panel-head">
        <h2>订单列表</h2>
        <button class="secondary" type="button" @click="load()" :disabled="loading">刷新</button>
      </div>
      <p class="list-help"><template v-if="!processingOnly">点击销售订单行展开商品和费用，点击订单号打开完整详情。可在订单状态栏查看已上传的付款凭证。点击“复制订单详情”可复制订单号、客户名称、付款登记、金额、商品和收件信息。</template><template v-if="canReadProcessing">点击代加工单号查看生产信息，或点“复制生产信息”后粘贴到生产群。批量操作仅适用于销售订单。</template></p>
      <div v-if="error" class="error">{{ error }}</div>
      <div class="scope-tabs" role="tablist" aria-label="订单范围">
        <button type="button" :class="{ active: filters.scope === 'all' }" @click="setScope('all')">全部订单</button>
        <button type="button" :class="{ active: filters.scope === 'mine' }" @click="setScope('mine')">我的订单</button>
        <button type="button" :class="{ active: filters.scope === 'fulfillment' }" @click="setScope('fulfillment')">履约客户订单</button>
      </div>
      <div class="filters">
        <label class="order-search" :class="{ compact: canReadProcessing }">
          <span>搜索订单<template v-if="canReadProcessing && filters.order_kind === 'all'">（代加工可搜商品或规格）</template></span>
          <input v-if="canReadProcessing && filters.order_kind === 'processing'" type="search" v-model.trim="filters.q" placeholder="加工单号、客户、负责人、商品、规格" @keyup.enter="loadPage(1)" />
          <input v-else type="search" v-model.trim="filters.q" placeholder="订单号、客户、负责人、收件人、收件地址、付款金额" @keyup.enter="loadPage(1)" />
        </label>
        <label v-if="canReadProcessing">
          <span>订单类型</span>
          <select v-model="filters.order_kind">
            <option value="all">全部</option>
            <option value="sales">销售订单</option>
            <option value="processing">代加工</option>
          </select>
        </label>
        <label>
          <span>开始日期</span>
          <input v-model.trim="filters.from" placeholder="YYYY-MM-DD" />
        </label>
        <label>
          <span>结束日期</span>
          <input v-model.trim="filters.to" placeholder="YYYY-MM-DD" />
        </label>
        <label>
          <span>付款登记</span>
          <select v-model.number="filters.pay_status_id">
            <option :value="0">全部</option>
            <option v-for="item in payStatuses" :key="item.id" :value="item.id">{{ item.name }}</option>
          </select>
        </label>
        <label>
          <span>发货</span>
          <select v-model.number="filters.ship_status_id">
            <option :value="0">全部</option>
            <option v-for="item in shipStatuses" :key="item.id" :value="item.id">{{ item.name }}</option>
          </select>
        </label>
        <label>
          <span>生产</span>
          <select v-model.number="filters.process_status_id">
            <option :value="0">全部</option>
            <option v-for="item in processStatuses" :key="item.id" :value="item.id">{{ item.name }}</option>
          </select>
        </label>
        <label>
          <span>失效</span>
          <select v-model="filters.void">
            <option value="normal">正常</option>
            <option value="void">已失效</option>
            <option value="all">全部</option>
          </select>
        </label>
        <button class="primary" type="button" @click="loadPage(1)" :disabled="loading">查询</button>
      </div>
      <p v-if="canReadProcessing && filters.order_kind === 'processing' && (filters.pay_status_id || filters.ship_status_id || filters.process_status_id || filters.ship_ready)" class="filter-hint">
        付款登记、发货、生产状态和“只看可发货”仅适用于销售订单，当前条件下查不到代加工申请。
        <button class="text-button" type="button" :disabled="loading" @click="clearSalesStatuses">清除销售状态筛选</button>
      </p>
      <div class="summary">
        <span v-if="filters.customer_id">客户账户：{{ props.customerContextLabel || `#${filters.customer_id}` }}</span>
        <span>订单 {{ summary.orders || 0 }}</span>
        <span>客户 {{ summary.customers || 0 }}</span>
      </div>
    </section>

    <section class="panel">
      <div class="shipping-bar" v-show="!processingOnly">
        <div>
          <h3>顺丰发货</h3>
          <p>订单生产完成、标记“无需生产”或进入“库存待发货”后，用订单列表选择框勾选并生成顺丰发货 Excel。上传成功后仅处理本次寄件列表。请先核对收件信息，再确认回填与发货。</p>
          <p v-if="returnCustomerLabel">
            <template v-if="returnTemplateID">寄件列表全厂共用，上传后将替换当前列表。这里只显示「{{ returnCustomerLabel }}」的候选和已回填订单。</template>
            <template v-else>旧格式按备注中的订单号直接发货，只处理「{{ returnCustomerLabel }}」的订单。</template>
          </p>
          <button class="secondary" type="button" @click="openShippingReturnManual">回传使用说明</button>
        </div>
        <div class="shipping-actions">
          <label class="sender-picker">
            <span>本次寄件人</span>
            <select v-model.number="selectedSenderID">
              <option :value="0">默认寄件人</option>
              <option v-for="profile in senderProfiles" :key="profile.sender_id" :value="profile.sender_id">
                {{ profile.sender_label || profile.sender_name || `寄件人${profile.sender_id}` }}{{ profile.is_default ? '（默认）' : '' }}
              </option>
            </select>
          </label>
          <button class="secondary" type="button" @click="applyShipReadyPreset" :disabled="loading">只看可发货</button>
          <button class="secondary" type="button" @click="selectVisibleShipReady" :disabled="!rows.length">勾选本页可发货</button>
          <button class="primary" type="button" @click="generateShippingExcel" :disabled="shippingLoading || !selectedOrderIDs.length || !allSelectedOrdersShipReady">
            {{ shippingLoading ? '生成中' : `生成顺丰发货 Excel(${selectedShipReadyOrderIDs.length})` }}
          </button>
          <label v-if="showReturnControls" class="tracking-upload">
            <span>回传 Excel</span>
            <select v-model="returnTemplateID" :disabled="trackingExcelLoading" aria-label="回传模板">
              <option value="">旧格式：按备注订单号直接发货</option>
              <option v-for="t in returnTemplates.filter(t => t.active)" :key="t.id" :value="t.id">{{ t.name }}</option>
            </select>
            <input ref="trackingExcelInput" type="file" accept=".xlsx,.xls" :disabled="trackingExcelLoading" @change="handleTrackingExcelFile" />
          </label>
          <button v-if="showReturnControls" class="secondary" type="button" @click="uploadTrackingExcel" :disabled="!canManageShippingReturns || trackingExcelLoading || !trackingExcelFile">
            {{ trackingExcelLoading ? '处理中' : returnTemplateID ? '上传核对' : '上传并发货' }}
          </button>
        </div>
      </div>
      <div v-if="shippingMessage" class="notice ok">
        <span>{{ shippingMessage }}</span>
        <a v-if="shippingExcelUrl" :href="shippingExcelUrl" target="_blank" rel="noopener">下载 Excel</a>
      </div>
      <div v-if="returnBatchID" class="return-batch-tools">
        <label>
          <input type="checkbox" v-model="onlyReturnMatches" @change="loadPage(1)" />
          只看本次匹配订单（{{ batchMatches.orderCount }}）
        </label>
        <button class="secondary" type="button" :disabled="trackingExcelLoading || !canManageShippingReturns" @click="rematchShippingReturn">重新匹配</button>
        <button class="primary" type="button" :disabled="trackingExcelLoading || !canManageShippingReturns" @click="refreshReturnReview">批量核对与回填</button>
      </div>
      <div v-else-if="activeReturnID && canManageShippingReturns" class="return-batch-tools">
        <button class="secondary" type="button" :disabled="trackingExcelLoading" @click="refreshReturnReview">核对本次回传</button>
      </div>
      <details v-if="returnReport.length" class="return-report">
        <summary>本次回传明细（{{ returnReport.length }}）<span v-if="returnBatchID"> · {{ batchMatches.pendingCount }} 条待选择 · {{ batchMatches.orderCount }} 个匹配订单</span></summary>
        <ul>
          <li v-for="r in returnReport" :key="r.id || r.row_no">
            <div class="return-row">
              <span>第 {{ r.row_no }} 行 · <strong>{{ r.tracking_no || '无单号' }}</strong></span>
              <span :class="['return-status', r.status]">{{ returnStatusLabels[r.status] || '已跳过' }}</span>
              <span>揽件时间：{{r.pickup_time||'未记录'}}</span>
              <span>结算重量：{{r.settlement_weight_kg ? r.settlement_weight_kg + ' kg' : '未记录'}}</span>
            </div>
            <p v-if="r.bulk_reason" class="return-reason">{{ r.bulk_reason }}</p>
            <p v-if="r.error" class="return-reason">{{ r.error }}</p>
            <p v-if="r.status === 'applied' && r.order_id">已回填订单 <button class="order-link" type="button" @click="openOrderDetailDrawer({ id: r.order_id, order_no: r.order_no })">{{ r.order_no || '#' + r.order_id }}</button></p>
            <div v-for="c in r.candidates" :key="c.order_id" class="return-candidate">
              <span>候选订单 <button type="button" class="order-link" @click="openOrderDetailDrawer({ id: c.order_id, order_no: c.order_no, customer: c.customer_name })">{{ c.order_no || '#' + c.order_id }}</button></span>
              <span>{{ c.customer_name }}<template v-if="c.order_date"> · {{ c.order_date }}</template></span>
              <small :class="{ ready: c.can_select }">{{ c.can_select ? (c.correction ? '可更正运单' : '可发货') : (c.block_reason || '尚未满足发货条件') }}</small>
              <button type="button" class="pick-return" @click="openReturnPicker(c)">核对快递单</button>
            </div>
          </li>
        </ul>
      </details>
      <ShippingReturnReview v-if="returnReview" :key="returnReview.id" :rows="returnReview.rows" :batch-id="returnReview.id"
        :customer-context-id="customerContextId" :customer-label="returnCustomerLabel"
        :can-write="canManageShippingReturns" @close="returnReview = null" @finished="returnReviewFinished"
        @refresh="refreshReturnReview" @pick="openReturnPicker($event)" />
      <ShippingReturnPicker v-if="returnPicker" :rows="pickerRows" :batch-id="returnPicker.batchId" :order-id="returnPicker.id" :order-no="returnPicker.no"
        :customer-context-id="customerContextId" :can-write="canManageShippingReturns" @close="returnPicker = null" @saved="returnSelectionSaved" @stale="resetStaleReturn()" />
      <div v-if="shippingError" class="notice error">{{ shippingError }}</div>
      <div class="bulk-order-bar" v-show="!processingOnly">
        <button class="secondary" type="button" @click="openBatchStatus" :disabled="!selectedOrderIDs.length">批量修改状态（{{ selectedOrderIDs.length }}）</button>
        <span>订单处理已选 {{ selectedVoidableOrderIDs.length }} 个</span>
        <button class="danger-action" type="button" @click="voidSelectedOrders" :disabled="bulkVoiding || !selectedVoidableOrderIDs.length">
          订单处理
        </button>
        <small>表头复选框点一次全选当前页正常订单，再点一次取消全选；部分选择时显示横杆。逐单选择原因及处置后预览；取消、关闭和退款分别记录。</small>
      </div>
      <div class="combined-document-bar" v-show="!processingOnly">
        <div class="combined-document-status">
          <strong>组合单据</strong>
          <span>已选 {{ selectedOrderIDs.length }} 个</span>
          <span v-if="documentSelectionSummary.customer">客户：{{ documentSelectionSummary.customer }}</span>
          <span v-if="selectedOrderIDs.length && !documentSelectionSummary.valid" class="invalid">请选择同一客户的至少两个订单</span>
        </div>
        <div class="combined-document-actions">
          <button class="primary" type="button" @click="openCombinedSalesOrderDrawer" :disabled="!canGenerateCombinedDocuments">组合销售单</button>
          <button class="primary" type="button" @click="openCombinedDeliveryNoteDrawer" :disabled="!canGenerateCombinedDocuments || !allSelectedDocumentsShipped">组合出库单</button>
        </div>
      </div>
      <section v-if="bulkResolutionOpen" class="panel"><h3>逐单确认处理方式</h3><div v-for="id in selectedOrderIDs" :key="id"><span>{{ rows.find(v => Number(v.id) === Number(id))?.order_no }}</span> <OrderResolutionButton :order-id="Number(id)" @changed="load" /></div></section>
      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <th class="select-col" v-show="!processingOnly">
                <label class="select-all-cell" title="当前页正常订单全选/取消">
                  <input
                    type="checkbox"
                    :checked="pageSelectionState.checked"
                    :indeterminate="pageSelectionState.indeterminate"
                    :aria-checked="pageSelectionState.indeterminate ? 'mixed' : String(pageSelectionState.checked)"
                    :disabled="!pageSelectionState.selectableCount"
                    aria-label="当前页正常订单全选"
                    @change="togglePageOrderSelection"
                  />
                  <span>选择</span>
                </label>
              </th>
              <th>订单号</th>
              <th>日期</th>
              <th>客户</th>
              <th>负责人</th>
              <th v-show="!processingOnly">金额</th>
              <th>类型</th>
              <th v-show="!processingOnly">快递信息</th>
              <th>订单状态</th>
              <th v-show="!processingOnly">操作</th>
            </tr>
          </thead>
          <tbody>
            <template v-for="row in listedRows" :key="isProcessing(row) ? 'pj-' + row.processing_request_id : row.id">
            <template v-if="isProcessing(row)">
              <tr :class="{ 'expandable-order': canCopyProduction(row), 'inline-open': production?.row === row, voided: row.is_void }" @click="handleInlineRowClick(row, $event)">
                <td v-show="!processingOnly" class="select-col">—</td>
                <td class="processing-number">
                  <span v-if="!canCopyProduction(row)">{{ row.order_no }}</span>
                  <div v-else class="order-number-cell">
                    <button class="inline-toggle" type="button" :aria-expanded="production?.row === row" :aria-controls="'production-' + row.processing_request_id"
                      :aria-label="`${production?.row === row ? '收起' : '查看'}生产信息 ${row.order_no}`" @click.stop="toggleInline(row)">{{ production?.row === row ? '▾' : '▸' }}</button>
                    <button class="order-link" type="button" @click.stop="toggleInline(row)">{{ row.order_no }}</button>
                  </div>
                  <OrderDetailsCopyButton v-if="canCopyProduction(row)" :processing-row="row" :scope="filters.scope" />
                </td>
                <td>
                  <div class="date-stack">
                    <span>申请：{{ row.document_date || '-' }}</span>
                    <span v-if="row.expected_completion_date">期望：{{ row.expected_completion_date }}</span>
                  </div>
                </td>
                <td>{{ row.customer }}</td>
                <td>{{ row.responsible_name || '-' }}</td>
                <td v-show="!processingOnly">—</td>
                <td><span class="kind-badge">代加工</span></td>
                <td v-show="!processingOnly">—</td>
                <td class="processing-summary"><strong>{{ row.processing_status }}</strong><div>{{ row.processing_product_summary }}</div></td>
                <td v-show="!processingOnly">{{ row.is_void ? '已失效' : '—' }}</td>
              </tr>
              <tr v-if="production?.row === row" class="inline-detail-row" :id="'production-' + row.processing_request_id">
                <td :colspan="processingOnly ? 6 : 10">
                  <p v-if="production.error" class="error" role="alert">{{ production.error }}</p>
                  <pre v-else-if="production.text" class="production-text">{{ production.text }}</pre>
                  <p v-else role="status">正在读取生产信息…</p>
                </td>
              </tr>
            </template>
            <tr v-else :class="[orderRowClass(row), 'expandable-order', { 'inline-open': inlineDetail.id === Number(row.id) }]" @click="handleInlineRowClick(row, $event)">
              <td class="select-col">
                <input
                  type="checkbox"
                  :checked="selectedOrderIDs.includes(Number(row.id))"
                  :disabled="row.is_void"
                  :title="row.is_void ? '已失效订单不能选择' : '选择后可批量修改状态、失效、发货或组合单据'"
                  @change="toggleOrderSelection(row, $event.target.checked)"
                />
              </td>
              <td>
                <div class="order-number-cell">
                  <button class="inline-toggle" type="button" :aria-expanded="inlineDetail.id === Number(row.id)" :aria-controls="`inline-order-${row.id}`" :aria-label="`${inlineDetail.id === Number(row.id) ? '收起' : '展开'}订单 ${row.order_no} 极简详情`" @click.stop="toggleInline(row)">{{ inlineDetail.id === Number(row.id) ? '▾' : '▸' }}</button>
                  <button class="order-link" type="button" @click.prevent="openOrderDetailDrawer(row)">{{ row.order_no }}</button>
                </div>
              </td>
              <td>
                <div class="date-stack">
                  <span>单据：{{ row.document_date || row.order_date || '-' }}</span>
                  <button v-if="canRequestDateEdit(row)" type="button" class="order-date-link"
                    :aria-label="`修改订单日期 ${row.order_no}`" title="修改订单日期" @click.stop="openOrderDetailDrawer(row, true)">
                    订单：{{ row.order_date || '-' }}
                  </button>
                  <span v-else>订单：{{ row.order_date || '-' }}</span>
                </div>
              </td>
              <td>{{ row.customer }}</td>
              <td>{{ row.responsible_name || '-' }}</td>
              <td>
                <div class="fee-stack">
                  <span v-for="line in orderFeeLines(row)" :key="line.label" class="fee-line" :class="{ emphasized: line.emphasized }">
                    <span>{{ line.label }}</span>
                    <strong>{{ line.value }}</strong>
                  </span>
                </div>
              </td>
              <td>
                <div class="order-type-stack">
                  <span class="kind-badges">
                    <span v-for="label in orderTypeLabels(row)" :key="label" class="kind-badge">{{ label }}</span>
                  </span>
                </div>
              </td>
              <td>
                <div v-if="isCustomerStockOrder(row)" class="shipping-summary">留厂库存 · 无需发货</div>
                <div v-else class="shipping-summary">
                  <span>{{ senderDisplay(row) }}</span>
                  <button v-if="visibleReturnCandidates.get(Number(row.id))?.length" type="button" class="pick-return" @click.stop="openReturnPicker(row)">
                    {{ hasCorrectionCandidates(row) ? '重新选择快递单' : '选择快递单' }}（{{ visibleReturnCandidates.get(Number(row.id)).length }}）
                  </button>
                  <strong :title="row.ship_tracking_no || ''">{{ formatTrackingSummary(row.ship_tracking_no) }}</strong>
                </div>
              </td>
              <td>
                <div class="status-stack">
                  <strong v-if="row.resolution_status !== 'open' || row.fulfillment_paused">{{ resolutionStatus(row.resolution_status, row.fulfillment_paused) }}</strong>
                  <OrderPaymentSummary :order="row" />
                  <span>员工登记：{{ row.pay_status || '-' }}{{ row.payment_method ? ' / ' + row.payment_method : '' }}</span>
                  <OrderVoucherButton v-if="canViewCombinedPayments && row.has_payment_voucher" :order-id="Number(row.id)" :context="row.order_no" />
                  <span v-if="isCustomerStockOrder(row)">履约：{{ customerStockProgressLabel(row) }}</span>
                  <span v-else>发货：<strong :class="{ 'shipped-status': isShipped(row) }">{{ row.ship_status || '-' }}</strong></span>
                  <span v-if="row.fulfillment_mode">{{ row.fulfillment_mode === 'stock' ? '库存代发' : '无库存代发' }}</span>
                  <span>{{ orderConfirmationLabel(row.confirmation_status) }}</span>
                  <span v-if="!isCustomerStockOrder(row)">履约：{{ orderProgressLabel(row) }}</span>
                  <span>发票：{{ invoiceStatusLabel(row.invoice_status) }}</span>
                </div>
              </td>
              <td class="actions-cell">
                <OrderDetailsCopyButton :order-id="row.id" :customer-id="filters.customer_id" />
                <a class="text-link" href="#" @click.prevent="openSalesOrderDrawer(row)">销售单</a>
                <template v-if="!isCustomerStockOrder(row)"><a v-if="isShipped(row)" class="text-link" href="#" @click.prevent="openDeliveryNoteDrawer(row)">出库单</a>
                <span v-else class="muted inline-muted">出库单</span></template>
                <a class="text-link" href="#" @click.prevent="openInvoiceDrawer(row)">发票</a>
                <a class="text-link" :href="`/orders/${row.id}/audit`">审计</a>
                <button class="text-button" type="button" @click.prevent="copyOrder(row)">复制</button>
                <OrderResolutionButton :order-id="Number(row.id)" @changed="load" />
              </td>
            </tr>
            <tr v-if="!isProcessing(row) && inlineDetail.id === Number(row.id)" class="inline-detail-row">
              <td colspan="10">
                <OrderInlineDetail :row="row" :state="inlineDetail" :customer-view="customerAccountActor || isCustomerAccountMode(actor)" @retry="inlineOrders.retry()">
                  <OrderVoucherButton v-if="canViewCombinedPayments && inlineDetail.detail?.payment_voucher" :asset="inlineDetail.detail.payment_voucher" :context="row.order_no" />
                </OrderInlineDetail>
              </td>
            </tr>
            </template>
            <tr v-if="!listedRows.length">
              <td colspan="10" class="muted">{{ onlyReturnMatches ? '当前筛选条件下没有本次匹配的订单' : '暂无订单' }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <PaginationControls
        :page="page"
        :page-size="filters.limit"
        :total="totalOrders"
        :disabled="loading"
        @change="handlePaginationChange"
      />
    </section>

    <div v-if="orderDetailDrawerOpen" class="order-detail-drawer-mask" @click.self="closeOrderDetailDrawer">
      <aside class="order-detail-drawer" aria-label="订单详情">
        <header class="drawer-head">
          <div class="drawer-title">
            <h3>{{ activeOrderDetail?.order_no || '订单详情' }}</h3>
            <span>{{ activeOrderDetail?.customer || '-' }}</span>
            <button class="secondary" type="button" :disabled="detailBusy" @click="closeOrderDetailDrawer">关闭</button>
          </div>
          <div class="order-dates">
            <span>单据日期 {{ activeOrderDetail?.document_date || activeOrderDetail?.order_date || '-' }}</span>
            <form v-if="dateDraft" class="date-editor" @submit.prevent="saveOrderDate">
              <label>订单日期<input v-model="dateDraft.date" type="date" aria-label="订单日期" required :disabled="dateSaving" @keydown.esc.prevent="cancelDateEdit" /></label>
              <button type="submit" class="primary" :disabled="dateSaving || !dateDraft.date || dateDraft.date === dateDraft.original">{{ dateSaving ? '保存中…' : '保存日期' }}</button>
              <button type="button" class="secondary" :disabled="dateSaving" @click="cancelDateEdit">取消</button>
            </form>
            <template v-else>
              <span>订单日期 {{ activeOrderDetail?.order_date || '-' }}</span>
              <button v-if="canEditDate" :disabled="dateSaving" type="button" class="order-date-link" @click="beginDateEdit">修改订单日期</button>
              <span v-if="savedDate && activeOrderDetail?.order_date === savedDate && !editorOpen && !shippingCorrectionPanel?.open" class="date-saved" role="status">订单日期已保存</span>
            </template>
          </div>
          <p v-if="dateError" class="error" role="alert">{{ dateError }}</p>
          <div v-if="activeOrderDetail && !activeOrderCopyID()" class="drawer-actions" role="group" aria-label="订单操作">
            <button class="secondary" type="button" @click="openSalesOrderDrawer(activeOrderDetail)">销售单</button>
            <button v-if="!drawerRetained" class="secondary" type="button" @click="openDeliveryNoteDrawer(activeOrderDetail)" :disabled="!isShipped(activeOrderDetail)">出库单</button>
            <button class="secondary" type="button" @click="openInvoiceDrawer(activeOrderDetail)">发票</button>
            <OrderDetailsCopyButton :order-id="activeOrderDetail.id" :customer-id="filters.customer_id" />
            <button class="secondary" type="button" :disabled="detailBusy || !!dateDraft" @click="copyOrder(activeOrderDetail)">复制订单</button>
            <OrderResolutionButton :order-id="Number(activeOrderDetail.id)" @changed="load" />
            <button v-if="canOpenEditor" class="primary" type="button" :disabled="!!dateDraft || detailBusy" @click="editingOrder = true">修改订单</button>
          </div>
        </header>
        <div v-if="shippingError" class="notice error">{{ shippingError }}</div>
        <div v-if="shippingMessage" class="notice ok">{{ shippingMessage }}</div>
        <div v-if="activeOrderDetail" class="drawer-body">
          <OrderConfirmationPanel v-if="activeOrderDetail.confirmation_required" :order-id="Number(activeOrderDetail.id)" :customer-id="Number(activeOrderDetail.customer_id)" @updated="refreshConfirmationOrder" />
          <section v-show="!drawerRetained" class="drawer-section shipping-details">
            <div class="section-head">
              <h4>{{ courierOrder ? '快递信息' : '收件信息' }}</h4>
              <span v-if="courierOrder && !showTrackingFill && !editorOpen && !shippingCorrectionPanel?.open" class="tracking-preview">
                快递单号 <strong>{{ activeOrderDetail.ship_tracking_no || '未关联' }}</strong>
              </span>
            </div>
            <div v-show="!shippingCorrectionPanel?.open" class="shipping-layout">
              <div>
                <div v-if="editorOpen" :id="`order-recipient-${activeOrderDetail.id}`" class="recipient-editor"></div>
                <div class="recipient-preview">
                  <div><span>收件人</span><strong>{{ activeOrderDetail.receiver_name || '-' }}</strong> {{ activeOrderDetail.receiver_phone || '' }}</div>
                  <div v-if="activeOrderDetail.receiver_company"><span>公司</span>{{ activeOrderDetail.receiver_company }}</div>
                  <div><span>地址</span>{{ activeOrderDetail.receiver_address || '-' }}</div>
                  <div v-if="activeOrderDetail.confirmation_required"><span>来源</span>{{ activeOrderDetail.portal_service_code || '-' }}</div>
                </div>
              </div>
              <label v-if="courierOrder" class="sender-choice">
                <span>寄件人</span>
                <select v-model.number="orderSenderIDs[Number(activeOrderDetail.id)]" aria-label="选择寄件人">
                  <option :value="0">跟随本次寄件人：{{ globalSenderLabel() }}</option>
                  <option v-for="profile in senderProfiles" :key="profile.sender_id" :value="profile.sender_id">
                    {{ profileLabel(profile) }}{{ profile.is_default ? '（默认）' : '' }}
                  </option>
                </select>
              </label>
            </div>
            <label v-if="showTrackingFill" class="tracking-fill">
              <span>快递单号（可多个）</span>
              <small v-if="pendingDirectShip">回填会确认发货，并按订单扣减库存。请核对单号后再提交。</small>
              <div class="tracking-fill-row">
                <textarea v-model.trim="drawerTrackingNo" :disabled="drawerTrackingSaving || manualFreight?.saving" rows="2" placeholder="多个单号可用换行、逗号或分号分隔" />
                <button class="primary" type="button" @click="fillOrderTracking" :disabled="detailBusy || !!dateDraft || !trackingInputSummary(drawerTrackingNo)">
                  {{ drawerTrackingSaving ? '回填中' : '回填' }}
                </button>
              </div>
            </label>
            <template v-if="manualFreightSource">
              <p v-if="!manualFreightSource.tracking_no" class="list-help">本单有多票运单，暂不支持手动填写实际运费。</p>
              <OrderManualFreight v-else ref="manualFreight" :source="manualFreightSource"
                :key="[receiptIdentity, manualFreightSource.order_id, manualFreightSource.customer_id, manualFreightSource.tracking_no].join('/')"
                :actual-cents="activeOrderDetail.freight?.actual_cost_cents" @saved="manualFreightSaved" />
            </template>
            <OrderShippingCorrection ref="shippingCorrectionPanel" v-if="canCorrectShipping && !dateDraft && !dateSaving && !manualFreight?.saving" :key="activeOrderDetail.id"
              :order-id="Number(activeOrderDetail.id)" :can-select="hasCorrectionCandidates(activeOrderDetail)"
              @saved="shippingCorrectionSaved" @pick="openReturnPicker(activeOrderDetail)" />
          </section>
          <section v-if="showPaymentFields" class="drawer-section">
            <h4>付款信息</h4>
            <div :id="`order-workflow-${activeOrderDetail.id}`"></div>
          </section>
          <section class="drawer-section order-summary" aria-label="订单状态与费用明细">
            <div class="order-summary-row">
              <span>员工登记：{{ activeOrderDetail.pay_status || '-' }}{{ activeOrderDetail.payment_method ? ' / ' + activeOrderDetail.payment_method : '' }}</span>
              <OrderVoucherButton v-if="canViewCombinedPayments && activeOrderDetail.payment_voucher" :asset="activeOrderDetail.payment_voucher" :context="activeOrderDetail.order_no" />
              <span v-if="activeOrderDetail.delivery_mode === 'customer_stock'">交付：购货留厂 · {{ activeOrderDetail.delivery_warehouse_code || '客户仓' }} · {{ customerStockProgressLabel(activeOrderDetail) }} · 无需发货</span>
              <span v-else>交付：{{ orderDeliveryLabel(activeOrderDetail.ship_method) }} / {{ activeOrderDetail.ship_status || '-' }}</span>
              <span v-if="!isCustomerStockOrder(activeOrderDetail)">履约：{{ orderProgressLabel(activeOrderDetail) }}</span>
              <span>发票：{{ invoiceStatusLabel(activeOrderDetail.invoice_status) }}</span>
            </div>
            <div class="order-summary-row">
              <template v-if="activeOrderDetail.fulfillment_mode"><FulfillmentOrderFees v-if="editorFeeSummary || activeOrderDetail.fulfillment_fees" :fees="editorFeeSummary?.fees || activeOrderDetail.fulfillment_fees" :freight-view="editorFeeSummary?.freight || activeOrderDetail.freight || {}" :goods-cents="editorFeeSummary?.goods_cents ?? fulfillmentSavedGoodsCents(activeOrderDetail)" :mode="activeOrderDetail.fulfillment_mode" /><p v-else role="status">正在读取代发费用…</p></template>
              <template v-else>
              <span v-for="line in orderFeeLines(activeOrderDetail)" :key="line.label">{{ line.label }}：{{ line.value }}</span>
              <details v-if="orderOutsourceFeeLines(activeOrderDetail).length" class="fee-breakdown">
                <summary>费用分项</summary>
                <div><span v-for="line in orderOutsourceFeeLines(activeOrderDetail)" :key="line.key">{{ line.label }}：{{ line.value }}</span></div>
              </details>
              </template>
              <PurchaseProcessingTotals :totals="editorFeeSummary ? editorFeeSummary.processing_totals : savedProcessingTotals(activeOrderDetail)" />
              <OrderPaymentSummary :order="activeOrderDetail" />
            </div>
          </section>
          <OrderEditFollowups v-if="canViewCombinedPayments && activeOrderDetail.edit_followups?.length"
            :key="`followups-${activeOrderDetail.id}-${receiptIdentity}`" :order="activeOrderDetail"
            :can-write="canWriteReceipts" @updated="refreshConfirmationOrder" />
          <OrderReceipts v-if="canViewCombinedPayments" :key="`receipts-${Number(activeOrderDetail.id)}-${receiptIdentity}`" :order-id="Number(activeOrderDetail.id)" :actor-identity="receiptIdentity" :can-write="canWriteReceipts" @updated="refreshConfirmationOrder" />
          <OrderCombinedPaymentRecords v-if="canViewCombinedPayments" :key="Number(activeOrderDetail.id)" :order-id="Number(activeOrderDetail.id)" />
          <section v-if="activeOrderDetail.items?.length" class="drawer-section">
            <h4>商品明细</h4>
            <p class="quote-source-summary" v-if="activeOrderDetail.fulfillment_mode !== 'stock' && orderQuoteSourceSummary(activeOrderDetail.items || []).length">报价来源：
              <span v-for="source in orderQuoteSourceSummary(activeOrderDetail.items || [])" :key="source.key">{{ source.label }}</span>
            </p>
            <div class="detail-items">
              <div v-for="item in activeOrderDetail.items" :key="`${item.product_id}-${item.tier_id}-${item.qty}-${item.spec}`" class="detail-item">
                <div>
                  <strong>{{ fulfillmentItemProductName(item) || '-' }}</strong>
                  <span>{{ orderItemSpecLabel(item) }} × {{ item.qty }}{{ item.unit || '' }}</span>
                  <OrderItemWeights :item="item" />
                  <PurchaseProcessingLine v-if="item.purchase_processing_status" :line="item.purchase_processing_status" />
                  <small v-if="conversionSnapshot(item)">{{ conversionDescription(conversionSnapshot(item)) }}</small>
                </div>
                <div>
                  <span>{{ productKindLabel(item.product_kind) }}</span>
                  <span>{{ item.unit_price ? `单价 ${item.unit_price}` : '-' }}</span>
                </div>
              </div>
            </div>
          </section>
          <details v-if="activeOrderDetail.fulfillment_mode !== 'stock' && activeOrderDetail.quote_source_trace?.length"
            :key="`quote-${activeOrderDetail.id}`" class="drawer-section trace-section">
            <summary>报价来源</summary>
            <div class="trace-list">
              <article v-for="row in activeOrderDetail.quote_source_trace" :key="`quote-${row.product_id}-${row.price_list_publication_id}-${row.tier_label}`" class="trace-row">
                <strong>{{ orderTraceLineLabel(row) }}</strong>
                <span v-for="line in orderTraceSourceLines(row)" :key="`quote-line-${row.product_id}-${line}`">{{ line }}</span>
              </article>
            </div>
          </details>
          <section v-if="editorOpen" class="drawer-section order-edit-panel">
            <OrderEntryView
              :key="orderEntryPanelKey()"
              :workspace-mode="workspaceMode"
              :customer-context-id="customerContextId"
              :customer-context-label="customerContextLabel"
              :edit-id="activeOrderEditID()"
              :copy-id="activeOrderCopyID()"
              :recipient-target="`#order-recipient-${activeOrderDetail.id}`"
              :workflow-target="showPaymentFields ? `#order-workflow-${activeOrderDetail.id}` : ''"
              fees-in-summary
              embedded
              @close="closeOrderDetailDrawer"
              @editability="orderEditorCanEdit = $event"
              @fee-summary="updateEditorFeeSummary"
              @delivery-mode-change="updateEditorDeliveryMode"
              @saved="handleOrderEditSaved"
              @correction-submitted="handleOrderCorrection"
            />
          </section>
        </div>
      </aside>
    </div>

    <OrderBatchStatusDialog v-if="batchStatusOpen" :selected-rows="batchStatusRows" :pay-statuses="payStatuses" :ship-statuses="shipStatuses" @close="batchStatusOpen = false" @updated="load(true)" />

    <div v-if="salesOrderDrawerOpen" class="sales-order-drawer-mask" @click.self="closeSalesOrderDrawer">
      <aside class="sales-order-drawer" aria-label="销售单">
        <SalesOrderView :order-id="activeSalesOrderID" embedded @close="closeSalesOrderDrawer" />
      </aside>
    </div>

    <div v-if="deliveryNoteDrawerOpen" class="delivery-note-drawer-mask" @click.self="closeDeliveryNoteDrawer">
      <aside class="delivery-note-drawer" aria-label="出库单">
        <DeliveryNoteView :order-id="activeDeliveryNoteID" embedded @close="closeDeliveryNoteDrawer" />
      </aside>
    </div>

    <div v-if="combinedSalesOrderDrawerOpen" class="combined-document-drawer-mask" @click.self="closeCombinedSalesOrderDrawer">
      <aside class="combined-document-drawer" aria-label="组合销售单">
        <SalesOrderView :order-ids="activeCombinedSalesOrderIDs" embedded @close="closeCombinedSalesOrderDrawer" />
      </aside>
    </div>

    <div v-if="combinedDeliveryNoteDrawerOpen" class="combined-document-drawer-mask" @click.self="closeCombinedDeliveryNoteDrawer">
      <aside class="combined-document-drawer" aria-label="组合出库单">
        <DeliveryNoteView :order-ids="activeCombinedDeliveryNoteIDs" embedded @close="closeCombinedDeliveryNoteDrawer" />
      </aside>
    </div>

    <div v-if="invoiceDrawerOpen" class="invoice-drawer-mask" @click.self="closeInvoiceDrawer">
      <aside class="invoice-drawer" aria-label="发票">
        <OrderInvoiceView :order-id="activeInvoiceID" embedded @close="closeInvoiceDrawer" @updated="load" />
      </aside>
    </div>
  </div>
</template>

<script setup>
import ProductionReturnLink from '../components/ProductionReturnLink.vue'
import ShippingReturnReview from '../components/ShippingReturnReview.vue'
import OrderManualFreight from '../components/OrderManualFreight.vue'
import OrderShippingCorrection from '../components/OrderShippingCorrection.vue'
import ShippingReturnPicker from '../components/ShippingReturnPicker.vue'
import OrderBatchStatusDialog from '../components/OrderBatchStatusDialog.vue'
import OrderDetailsCopyButton from '../components/OrderDetailsCopyButton.vue'
import OrderItemWeights from '../components/OrderItemWeights.vue'
import OrderInlineDetail from '../components/OrderInlineDetail.vue'
import { conversionSnapshot, conversionDescription } from '../lib/spec-conversion.js'
import OrderConfirmationPanel from '../components/OrderConfirmationPanel.vue'
import { orderConfirmationLabel, visibleOrderRefresh } from '../lib/order-confirmation.js'
import { onBeforeUnmount as onConfirmationUnmount, onMounted as onConfirmationMount } from 'vue'

import OrderEditFollowups from '../components/OrderEditFollowups.vue'
import OrderVoucherButton from '../components/OrderVoucherButton.vue'
import OrderPaymentSummary from '../components/OrderPaymentSummary.vue'
import OrderCombinedPaymentRecords from '../components/OrderCombinedPaymentRecords.vue'
import OrderReceipts from '../components/OrderReceipts.vue'
import { paymentReview } from '../lib/order-finance-review.js'
import { receiptActorIdentity } from '../lib/order-receipt.js'
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { apiGet, apiSend } from '../api/client'
import { fetchProcessingProductionText } from '../api/order-details-copy.js'
import { currentReturnRows, shippingReturnBatchMatches, shippingReturnUploadMessage, shippingReturnURL } from '../lib/shipping-return-upload.js'
import PaginationControls from '../components/PaginationControls.vue'
import { combinedDocumentSelectionSummary, selectedOrdersShareSameCustomer } from '../lib/combined-order-documents'
import { customerFulfillmentOrderFees } from '../lib/customer-fulfillment'
import { isShipped, orderRowClass as getOrderRowClass } from '../lib/order-row-state.js'
import { isCustomerStockOrder, customerStockProgressLabel, orderProgressLabel } from '../lib/customer-stock-entry'
import OrderResolutionButton from '../components/OrderResolutionButton.vue'
import { resolutionStatus } from '../lib/order-resolution'
import { invoiceStatusLabel, invoiceStatusTone } from '../lib/order-invoice'
import { productKindLabel, orderQuoteSourceSummary } from '../lib/order-entry'
import { orderListSelectionState, selectableOrderIDs, toggleOrderPageSelection } from '../lib/order-list-selection'
import { formatTrackingSummary, isOrderShipReady, trackingInputSummary, normalizeTrackingInput, isNonCourierShipMethod, orderDeliveryLabel } from '../lib/order-shipping'
import { orderTypeLabels, shouldToggleOrderRow, createOrderInlineDetails } from '../lib/order-list-inline'
import { orderListScopeForRequest } from '../lib/order-scope'
import { actorHasFullViewAccess, isCustomerAccountMode } from '../lib/menu-permissions.js'
import { isCustomerAccountActor } from '../lib/workspace-mode.js'
import { normalizePageSize, paginationFromApi } from '../lib/pagination'
import { replaceHistoryURL } from '../lib/url-state'
import DeliveryNoteView from './DeliveryNoteView.vue'
import OrderEntryView from './OrderEntryView.vue'
import PurchaseProcessingLine from '../components/PurchaseProcessingLine.vue'
import PurchaseProcessingTotals from '../components/PurchaseProcessingTotals.vue'
import { savedProcessingTotals } from '../lib/purchase-processing-display'
import FulfillmentOrderFees from '../components/FulfillmentOrderFees.vue'
import { fulfillmentItemProductName, fulfillmentListFeeLines, fulfillmentSavedGoodsCents, mergeFulfillmentDetailItems } from '../lib/fulfillment-order-edit'
import OrderInvoiceView from './OrderInvoiceView.vue'
import SalesOrderView from './SalesOrderView.vue'

const props = defineProps({
  viewParams: { type: Object, default: () => ({}) },
  workspaceMode: { type: String, default: '' },
  viewContext: { type: Object, default: null },
  customerContextId: { type: [Number, String], default: 0 },
  customerContextLabel: { type: String, default: '' },
  customerAccountActor: { type: Boolean, default: false },
  actor: { type: Object, default: null },
})

const canWriteInternalOrders = computed(() => {
  const actor = props.actor
  return !props.customerAccountActor && !isCustomerAccountMode(actor)
    && Boolean(actorHasFullViewAccess(actor) || actor?.permissions?.includes('*') || actor?.permissions?.includes('orders.write'))
})
const canManageShippingReturns = canWriteInternalOrders
const showReturnControls = computed(() => {
  if (props.viewContext?.type === 'order') return false
  if (!props.customerContextId && props.workspaceMode !== 'customer') return true
  const id = Number(props.customerContextId)
  return canManageShippingReturns.value && Number.isSafeInteger(id) && id > 0
})
const returnCustomerLabel = computed(() => props.customerContextId && showReturnControls.value
  ? props.customerContextLabel || `客户 #${props.customerContextId}` : '')
const returnURL = path => shippingReturnURL(path, props.customerContextId)
const canReadProcessing = computed(() => {
  const actor = props.actor
  if (!actor || props.customerAccountActor || isCustomerAccountMode(actor)) return false
  return actorHasFullViewAccess(actor) || (actor.permissions?.includes('orders.read') && actor.permissions?.includes('stock.read'))
})
const canViewCombinedPayments = computed(() => {
  const actor = props.actor
  if (!actor || props.customerAccountActor || actor.account_type === 'channel_customer') return false
  return Boolean(actor.basic_auth_admin || actor.permissions?.includes('*') || actor.permissions?.includes('orders.read') || actor.permissions?.includes('orders.write'))
})
const canWriteReceipts = computed(() => {
  const actor = props.actor
  return Boolean(actor && receiptActorIdentity(actor) && !props.customerAccountActor && actor.account_type !== 'channel_customer' && (actor.basic_auth_admin || actor.permissions?.includes('*') || actor.permissions?.includes('orders.write')))
})
const receiptIdentity = computed(() => receiptActorIdentity(props.actor))

const inlineDetail = reactive({})
function customerDetailQuery() {
  return props.customerContextId ? `&customer_id=${Number(props.customerContextId)}` : ''
}
const inlineOrders = createOrderInlineDetails((id, generation) => apiGet(`/api/orders/${id}/detail?inline_generation=${generation}&lightweight=1${customerDetailQuery()}`), inlineDetail)
const production = ref(null)
function isProcessing(row) {
  return Number(row?.processing_request_id) > 0
}
function canCopyProduction(row) {
  return canReadProcessing.value && !row.is_void && !row.production_copy_blocked
}
async function toggleInline(row) {
  if (!isProcessing(row)) {
    production.value = null
    return inlineOrders.toggle(row.id)
  }
  if (!canCopyProduction(row)) return
  if (inlineDetail.id) inlineOrders.toggle(inlineDetail.id)
  if (production.value?.row === row) {
    production.value = null
    return
  }
  // Each open owns its result. Late responses cannot update a different row or a reopened request.
  const detail = reactive({ row, text: '', error: '' })
  production.value = detail
  try {
    detail.text = (await fetchProcessingProductionText(row, filters.scope)).text
  } catch (err) {
    detail.error = err.message || '读取生产信息失败，请重试'
  }
}
function handleInlineRowClick(row, event) {
  const selection = typeof window !== 'undefined' ? String(window.getSelection?.() || '') : ''
  if (shouldToggleOrderRow(event, selection)) return toggleInline(row)
}

const loading = ref(false)
const error = ref('')
const pageRows = ref([])
// Only the render list includes processing requests. Sales actions, batch selection and drawer lookups use rows.
const rows = computed(() => pageRows.value.filter(row => !isProcessing(row)))
const listedRows = computed(() => canReadProcessing.value ? pageRows.value : rows.value)
const processingOnly = computed(() => canReadProcessing.value && filters.order_kind === 'processing' && !rows.value.length)
const payStatuses = ref([])
const shipStatuses = ref([])
const processStatuses = ref([])
const summary = ref({})
const totalOrders = ref(0)
const page = ref(1)
const hasPrev = ref(false)
const hasNext = ref(false)
const selectedOrderIDs = ref([])
const batchStatusOpen = ref(false)
const batchStatusRows = ref([])
const shippingLoading = ref(false)
const shippingExcelUrl = ref('')
const shippingMessage = ref('')
const shippingError = ref('')
const senderProfiles = ref([])
const selectedSenderID = ref(0)
const orderSenderIDs = reactive({})
const trackingExcelFile = ref(null)
const trackingExcelInput = ref(null)
const trackingExcelLoading = ref(false)
const orderDetailDrawerOpen = ref(false)
const activeOrderDetail = ref(null)
const editorFeeSummary = ref(null)
const editorDeliveryMode = ref(null)
const drawerRetained = computed(() => isCustomerStockOrder({ delivery_mode: editorDeliveryMode.value ?? activeOrderDetail.value?.delivery_mode }))
const orderEditorCanEdit = ref(false)
const shippingCorrectionPanel = ref(null)
const editingOrder = ref(false)
const editorOpen = computed(() => !!activeOrderCopyID() || editingOrder.value)
const showPaymentFields = computed(() => editorOpen.value && (!activeOrderDetail.value?.fulfillment_mode || !!activeOrderCopyID()))
const canOpenEditor = computed(() => {
  const row = activeOrderDetail.value
  const priceOnly = row?.fulfillment_mode === 'on_demand' && row.fulfillment_price_only === true
  return !editorOpen.value && !row?.is_void && (row?.can_edit === true || priceOnly) && !row.confirmation_required && canWriteInternalOrders.value
    && !(row.fulfillment_mode && (isShipped(row) || paymentReview(row).checked))
})
const courierOrder = computed(() => !drawerRetained.value && activeOrderDetail.value?.ship_method !== 'self_pickup'
  && !isNonCourierShipMethod(activeOrderDetail.value?.ship_method))
const pendingDirectShip = computed(() => {
  const row = activeOrderDetail.value
  return row?.portal_service_code === 'direct_ship' && ['stock', 'on_demand'].includes(row.fulfillment_mode) && !isShipped(row)
})
const showTrackingFill = computed(() => {
  const row = activeOrderDetail.value
  if (row?.is_void || !courierOrder.value || !canWriteInternalOrders.value || shippedDirectShip.value || activeOrderCopyID()) return false
  if (pendingDirectShip.value) {
    // 代发编辑器没有配送字段，整单可编辑或仅可改价时也需要独立回填。
    if (editorOpen.value || row.fulfillment_paused ||
        (row.resolution_status && row.resolution_status !== 'open') || (row.confirmation_status && row.confirmation_status !== 'accepted')) return false
    return ['待发货', '未发货'].includes(row.ship_status) && (row.confirmation_status === 'accepted' || row.can_edit === false)
  }
  if (editorOpen.value) return !orderEditorCanEdit.value
  return Boolean(row?.confirmation_required || row?.can_edit === false || (row?.fulfillment_mode && isShipped(row)))
})
const dateDraft = ref(null)
const dateSaving = ref(false)
const dateError = ref('')
const savedDate = ref('')
const manualFreight = ref(null)
const manualFreightSource = computed(() => {
  const { actor, customerAccountActor, customerContextId } = props
  const row = activeOrderDetail.value
  if (!row || !actor || customerAccountActor || isCustomerAccountMode(actor) || isCustomerAccountActor(actor) ||
      !(actorHasFullViewAccess(actor) || actor.permissions?.includes('*') || actor.permissions?.includes('settings.write'))) return null
  if (!courierOrder.value || row.is_void || row.ship_status !== '已发货' || row.fulfillment_paused ||
      ((row.confirmation_required || row.confirmation_status) && row.confirmation_status !== 'accepted')) return null
  if (editorOpen.value || dateDraft.value || dateSaving.value || shippingCorrectionPanel.value?.open || drawerTrackingSaving.value) return null
  const orderID = Number(row.id), customerID = Number(row.customer_id)
  const scope = Number(customerContextId || filters.customer_id)
  if (!Number.isSafeInteger(orderID) || orderID <= 0 || !Number.isSafeInteger(customerID) || customerID <= 0 ||
      (scope && customerID !== scope)) return null
  const tickets = normalizeTrackingInput(row.ship_tracking_no)
  if (!tickets.length || (showTrackingFill.value && trackingInputSummary(drawerTrackingNo.value) !== tickets.join('\n'))) return null
  return { order_id: orderID, customer_id: customerID, tracking_no: tickets.length === 1 ? tickets[0] : '' }
})
const detailBusy = computed(() => dateSaving.value || drawerTrackingSaving.value || shippingCorrectionPanel.value?.saving || manualFreight.value?.saving)
function canRequestDateEdit(row) {
  if (!row || !canWriteInternalOrders.value || row.is_void || row.confirmation_required || row.fulfillment_paused
      || (row.resolution_status && row.resolution_status !== 'open') || (row.confirmation_status && row.confirmation_status !== 'accepted')) return false
  const review = paymentReview(row)
  return !review.checked && !review.pendingCorrection
}
const canEditDate = computed(() => !editorOpen.value && !shippingCorrectionPanel.value?.open && !drawerTrackingSaving.value && !manualFreight.value?.saving
  && !!activeOrderDetail.value?.edit_revision && canRequestDateEdit(activeOrderDetail.value))

function beginDateEdit() {
  if (!canEditDate.value || dateSaving.value) return
  const { id, order_date, edit_revision } = activeOrderDetail.value
  savedDate.value = ''
  dateDraft.value = { id, date: order_date, original: order_date, revision: edit_revision }
  dateError.value = ''
}
function cancelDateEdit() {
  if (dateSaving.value) return
  dateDraft.value = null
  savedDate.value = ''
  dateError.value = ''
}
async function saveOrderDate() {
  const draft = dateDraft.value
  if (dateSaving.value || !draft?.date || draft.date === draft.original) return
  if (!canEditDate.value || draft.id !== activeOrderDetail.value?.id) {
    dateError.value = '订单状态已变化，请重新打开后核对'
    return
  }
  dateSaving.value = true
  dateError.value = ''
  try {
    const result = await apiSend(`/api/orders/${draft.id}/order-date`, {
      body: { order_date: draft.date, edit_revision: draft.revision },
    })
    if (!result?.ok || result.order_date !== draft.date) throw new Error('未能确认日期，请重新打开核对')
    const update = { order_date: result.order_date, edit_revision: result.edit_revision }
    const row = rows.value.find(item => Number(item.id) === draft.id)
    if (row) Object.assign(row, update)
    Object.assign(activeOrderDetail.value, update)
    dateDraft.value = null
    savedDate.value = result.order_date
    await load()
    await loadOrderDetail(draft.id)
  } catch (err) {
    dateError.value = err.message || '保存日期失败，请重新核对'
  } finally {
    dateSaving.value = false
  }
}
const shippedDirectShip = computed(() => {
  const row = activeOrderDetail.value
  return !activeOrderCopyID() && row?.shipping_return_managed !== false && row?.portal_service_code === 'direct_ship' && ['stock', 'on_demand'].includes(row.fulfillment_mode)
    && isShipped(row) && !isNonCourierShipMethod(row.ship_method)
})
const canCorrectShipping = computed(() => {
  const row = activeOrderDetail.value
  return shippedDirectShip.value && !row.is_void && row.shipping_return_managed === true && canManageShippingReturns.value
    && !drawerRetained.value && !row.confirmation_required && (!row.confirmation_status || row.confirmation_status === 'accepted')
    && !row.fulfillment_paused && (!row.resolution_status || row.resolution_status === 'open') && row.ship_method !== 'self_pickup'
    && normalizeTrackingInput(row.ship_tracking_no).length <= 1
})
const drawerTrackingNo = ref('')
const drawerTrackingSaving = ref(false)
const salesOrderDrawerOpen = ref(false)
const activeSalesOrderID = ref(0)
const deliveryNoteDrawerOpen = ref(false)
const activeDeliveryNoteID = ref(0)
const combinedSalesOrderDrawerOpen = ref(false)
const activeCombinedSalesOrderIDs = ref([])
const combinedDeliveryNoteDrawerOpen = ref(false)
const activeCombinedDeliveryNoteIDs = ref([])
const invoiceDrawerOpen = ref(false)
const activeInvoiceID = ref(0)
const voidingOrderID = ref(0)
const bulkVoiding = ref(false)
const copyingOrderID = ref(0)

const filters = reactive({
  scope: 'all',
  order_kind: 'all',
  highlight_order_id: 0,
  q: '',
  from: '',
  to: '',
  pay_status_id: 0,
  ship_status_id: 0,
  process_status_id: 0,
  customer_id: 0,
  order_id: 0,
  ship_ready: false,
  void: 'normal',
  limit: 10,
})

const selectedRows = computed(() => selectedOrderIDs.value
  .map((id) => rows.value.find((row) => Number(row.id) === Number(id)))
  .filter(Boolean))
function openBatchStatus() {
  batchStatusRows.value = selectedRows.value.map(row => ({ ...row }))
  batchStatusOpen.value = batchStatusRows.value.length > 0
}
const pageSelectionState = computed(() => orderListSelectionState(rows.value, selectedOrderIDs.value))
const selectedVoidableOrderIDs = computed(() => selectedRows.value
  .filter(row => !row.is_void)
  .map((row) => Number(row.id))
  .filter(Boolean))
const selectedShipReadyOrderIDs = computed(() => selectedRows.value
  .filter(isShipReady)
  .map((row) => Number(row.id))
  .filter(Boolean))
const allSelectedOrdersShipReady = computed(() => selectedRows.value.length > 0 && selectedRows.value.every(isShipReady))
const selectedDocumentRows = selectedRows
const documentSelectionSummary = computed(() => combinedDocumentSelectionSummary(selectedOrderIDs.value, rows.value))
const canGenerateCombinedDocuments = computed(() => selectedOrdersShareSameCustomer(selectedOrderIDs.value, rows.value))
const allSelectedDocumentsShipped = computed(() => selectedDocumentRows.value.length >= 2 && selectedDocumentRows.value.every(isShipped))

function applyUrlFilters() {
  const params = new URL(window.location.href).searchParams
  filters.scope = orderListScopeForRequest(props.viewParams?.scope || params.get('scope') || 'all')
  filters.order_kind = props.viewParams?.order_kind || params.get('order_kind') || 'all'
  filters.order_id = Number(props.viewParams?.order_id || params.get('order_id') || 0)
  filters.highlight_order_id = Number(props.viewParams?.highlight_order_id || props.viewParams?.order_id || params.get('highlight_order_id') || 0)
  filters.customer_id = Number(props.customerContextId || props.viewParams?.customer_id || params.get('customer_id') || 0)
  filters.q = params.get('q') || ''
  filters.from = params.get('from') || ''
  filters.to = params.get('to') || ''
  filters.void = params.get('void') || 'normal'
  filters.pay_status_id = Number(params.get('pay_status_id') || 0)
  filters.ship_status_id = Number(params.get('ship_status_id') || 0)
  filters.process_status_id = Number(params.get('process_status_id') || 0)
  filters.ship_ready = params.get('ship_ready') === '1'
  const batchID = Number(params.get('shipping_return_batch_id'))
  const sameCustomer = !props.customerContextId || params.get('customer_id') === String(props.customerContextId)
  if (showReturnControls.value && sameCustomer && Number.isSafeInteger(batchID) && batchID > 0) {
    returnBatchID.value = batchID
    onlyReturnMatches.value = true
  }
  filters.limit = normalizePageSize(params.get('limit') || filters.limit)
  page.value = Math.max(1, Number(params.get('page') || 1))
}

function buildUrl(nextPage) {
  const url = new URL('/api/orders', window.location.origin)
  if (canReadProcessing.value) url.searchParams.set('order_kind', filters.order_kind)
  for (const key of ['q', 'from', 'to', 'void']) {
    if (filters[key]) url.searchParams.set(key, filters[key])
  }
  for (const key of ['pay_status_id', 'ship_status_id', 'process_status_id']) {
    if (filters[key]) url.searchParams.set(key, String(filters[key]))
  }
  if (filters.customer_id) url.searchParams.set('customer_id', String(filters.customer_id))
  if (filters.order_id) url.searchParams.set('order_id', String(filters.order_id))
  if (onlyReturnMatches.value && returnBatchID.value) url.searchParams.set('shipping_return_batch_id', String(returnBatchID.value))
  if (filters.ship_ready) url.searchParams.set('ship_ready', '1')
  if (filters.scope && filters.scope !== 'all') url.searchParams.set('scope', filters.scope)
  url.searchParams.set('page', String(nextPage))
  url.searchParams.set('limit', String(filters.limit))
  return url
}

function updateBrowserUrl(nextPage) {
  if (disposed) return
  const url = new URL(window.location.href)
  url.searchParams.set('view', 'orders')
  if (canReadProcessing.value) url.searchParams.set('order_kind', filters.order_kind)
  else url.searchParams.delete('order_kind')
  for (const key of ['q', 'from', 'to', 'void']) {
    if (filters[key]) url.searchParams.set(key, filters[key])
    else url.searchParams.delete(key)
  }
  for (const key of ['pay_status_id', 'ship_status_id', 'process_status_id']) {
    if (filters[key]) url.searchParams.set(key, String(filters[key]))
    else url.searchParams.delete(key)
  }
  if (filters.customer_id) url.searchParams.set('customer_id', String(filters.customer_id))
  else url.searchParams.delete('customer_id')
  if (filters.order_id) url.searchParams.set('order_id', String(filters.order_id))
  else url.searchParams.delete('order_id')
  if (onlyReturnMatches.value && returnBatchID.value) url.searchParams.set('shipping_return_batch_id', String(returnBatchID.value))
  else url.searchParams.delete('shipping_return_batch_id')
  if (filters.ship_ready) url.searchParams.set('ship_ready', '1')
  else url.searchParams.delete('ship_ready')
  if (filters.scope && filters.scope !== 'all') url.searchParams.set('scope', filters.scope)
  else url.searchParams.delete('scope')
  if (filters.highlight_order_id) url.searchParams.set('highlight_order_id', String(filters.highlight_order_id))
  else url.searchParams.delete('highlight_order_id')
  url.searchParams.set('page', String(nextPage))
  url.searchParams.set('limit', String(filters.limit))
  replaceHistoryURL(url)
}

async function setScope(scope) {
  filters.scope = orderListScopeForRequest(scope)
  filters.highlight_order_id = 0
  await loadPage(1)
}

function clearSalesStatuses() {
  filters.pay_status_id = 0
  filters.ship_status_id = 0
  filters.process_status_id = 0
  filters.ship_ready = false
  return loadPage(1)
}

function openSalesOrderDrawer(row) {
  const id = Number(row?.id || 0)
  if (!id) return
  activeSalesOrderID.value = id
  salesOrderDrawerOpen.value = true
}

function closeSalesOrderDrawer() {
  salesOrderDrawerOpen.value = false
  activeSalesOrderID.value = 0
}

function openDeliveryNoteDrawer(row) {
  const id = Number(row?.id || 0)
  if (!id) return
  activeDeliveryNoteID.value = id
  deliveryNoteDrawerOpen.value = true
}

function closeDeliveryNoteDrawer() {
  deliveryNoteDrawerOpen.value = false
  activeDeliveryNoteID.value = 0
}

function openCombinedSalesOrderDrawer() {
  if (!canGenerateCombinedDocuments.value) {
    shippingError.value = '请选择同一客户的至少两个订单'
    return
  }
  activeCombinedSalesOrderIDs.value = [...selectedOrderIDs.value]
  combinedSalesOrderDrawerOpen.value = true
  shippingError.value = ''
}

function closeCombinedSalesOrderDrawer() {
  combinedSalesOrderDrawerOpen.value = false
  activeCombinedSalesOrderIDs.value = []
}

function openCombinedDeliveryNoteDrawer() {
  if (!canGenerateCombinedDocuments.value) {
    shippingError.value = '请选择同一客户的至少两个订单'
    return
  }
  if (!allSelectedDocumentsShipped.value) {
    shippingError.value = '组合出库单要求所选订单都已发货'
    return
  }
  activeCombinedDeliveryNoteIDs.value = [...selectedOrderIDs.value]
  combinedDeliveryNoteDrawerOpen.value = true
  shippingError.value = ''
}

function closeCombinedDeliveryNoteDrawer() {
  combinedDeliveryNoteDrawerOpen.value = false
  activeCombinedDeliveryNoteIDs.value = []
}

function openInvoiceDrawer(row) {
  const id = Number(row?.id || 0)
  if (!id) return
  activeInvoiceID.value = id
  invoiceDrawerOpen.value = true
}

function closeInvoiceDrawer() {
  invoiceDrawerOpen.value = false
  activeInvoiceID.value = 0
}

function openOrderDetailDrawer(row, editDate = false) {
  if (detailBusy.value) return
  editingOrder.value = false
  cancelDateEdit()
  const id = Number(row?.id || 0)
  if (!id) return
  activeOrderDetail.value = { ...row }
  editorFeeSummary.value = null
  editorDeliveryMode.value = null
  copyingOrderID.value = 0
  drawerTrackingNo.value = row.ship_tracking_no || ''
  orderEditorCanEdit.value = false
  orderDetailDrawerOpen.value = true
  if (orderSenderIDs[id] === undefined) orderSenderIDs[id] = 0
  loadOrderDetail(id, editDate)
}

function closeOrderDetailDrawer() {
  if (detailBusy.value) return
  editingOrder.value = false
  cancelDateEdit()
  detailSequence++
  orderDetailDrawerOpen.value = false
  activeOrderDetail.value = null
  editorFeeSummary.value = null
  editorDeliveryMode.value = null
  copyingOrderID.value = 0
  drawerTrackingNo.value = ''
}

function updateEditorDeliveryMode(state) {
  if (Number(state.order_id) === Number(activeOrderDetail.value?.id)) editorDeliveryMode.value = state.delivery_mode
}

function updateEditorFeeSummary(summary) {
  if (Number(summary.order_id) === Number(activeOrderDetail.value?.id)) editorFeeSummary.value = summary
}

function orderDisplayName(row = {}) {
  const id = Number(row?.id || 0)
  return row?.order_no || (id ? `#${id}` : '当前订单')
}

function activeOrderCopyID() {
  const id = Number(activeOrderDetail.value?.id || 0)
  if (!id) return 0
  return Number(copyingOrderID.value || 0) === id ? id : 0
}

function activeOrderEditID() {
  const id = Number(activeOrderDetail.value?.id || 0)
  return activeOrderCopyID() ? 0 : id
}

let detailSequence = 0
async function loadOrderDetail(id, editDate = false) {
  const sequence = ++detailSequence
  const current = () => sequence === detailSequence && Number(activeOrderDetail.value?.id) === Number(id)
  try {
    const data = await apiGet(`/api/orders/${id}/detail?lightweight=1${customerDetailQuery()}`)
    const editData = data?.edit_data || {}
    if (!current()) return
    activeOrderDetail.value = {
      ...activeOrderDetail.value,
      ...editData,
      id,
      order_no: activeOrderDetail.value?.order_no || editData.order_no,
      customer: editData.customer || (data.customers || []).find(item => Number(item.id) === Number(editData.customer_id))?.name || activeOrderDetail.value?.customer,
      edit_followups: editData.edit_followups || [],
      order_type: (data.order_types || []).find(type => Number(type.id) === Number(editData.order_type_id))?.name || editData.order_type || activeOrderDetail.value?.order_type,
      pay_status: editData.pay_status || activeOrderDetail.value?.pay_status,
      ship_status: activeOrderDetail.value?.ship_status || editData.ship_status
        || shipStatuses.value.find(status => Number(status.id) === Number(editData.ship_status_id))?.name,
      process_status: activeOrderDetail.value?.process_status || editData.process_status,
    }
    if (editDate) {
      if (canEditDate.value) beginDateEdit()
      else dateError.value = '当前订单不能直接修改日期，请核对确认、财务和履约状态'
    }
    if (editData.fulfillment_mode) {
      const context = await apiGet(`/api/orders/${id}/fulfillment`)
      if (!current()) return
      activeOrderDetail.value = {
        ...activeOrderDetail.value,
        can_edit: context.can_edit !== false && editData.can_edit === true,
        fulfillment_price_only: context.can_edit === true && context.price_only === true,
        freight: context.freight || activeOrderDetail.value.freight,
        fulfillment_fees: context.fees || {},
        fulfillment_goods_total_cents: context.goods_total_cents,
        items: context.items ? mergeFulfillmentDetailItems(editData.items || [], context.items) : editData.items,
      }
    }
  } catch (err) {
    if (current()) shippingError.value = err.message || '加载订单详情失败'
  }
}

function orderItemSpecLabel(item = {}) {
  const conversion = conversionSnapshot(item)
  if (conversion) return conversion.target_spec_name
  if (item.product_kind === 'drip_bag') {
    return item.unit_conversion_label || (item.sales_unit === 'box' ? `${item.unit_bag_count || 10}袋/盒` : `${item.unit_bean_g || 10}g/袋`)
  }
  return item.spec ? (/^\d+(\.\d+)?$/.test(String(item.spec)) ? `${item.spec}g` : item.spec) : '-'
}

function orderItemPriceSourceLabel(sourceJSON) {
  try {
    const data = JSON.parse(sourceJSON || '{}')
    const version = data.version_no || data.version || data.template_version || data.price_version || ''
    const source = data.price_table_name || data.source || data.template_name || ''
    if (version && source) return `价格来源 ${source} ${version}`
    if (version) return `价格版本 ${version}`
    if (source) return `价格来源 ${source}`
  } catch {
    return '价格来源快照'
  }
  return '价格来源快照'
}

function orderTraceLineLabel(row = {}) {
  const name = row.product_name || row.productName || '-'
  const tier = row.tier_label || row.tierLabel || ''
  return tier ? `${name} · ${tier}` : name
}

function orderTraceSourceLines(row = {}) {
  const priceText = row.final_unit_price ? `${moneyLabel(row.final_unit_price)}/${row.price_unit || '-'}` : ''
  return [
    row.price_list_version ? `价格表：${row.price_list_version}` : (row.price_list_publication_id ? `价格表：#${row.price_list_publication_id}` : ''),
    row.price_list_name ? `价格表名称：${row.price_list_name}` : '',
    row.price_list_owner_name ? `价格表归属：${row.price_list_owner_name}` : '',
    row.price_list_published_at ? `发布日期：${row.price_list_published_at}` : '',
    priceText ? `最终价：${priceText}` : '',
    row.pricing_rule_version ? `Pricing Rule：${row.pricing_rule_version}` : '',
    row.manual_adjusted ? '人工调整' : '',
    row.source_label || '',
  ].filter(Boolean)
}

function orderEntryPanelKey() {
  const id = Number(activeOrderDetail.value?.id || 0)
  return `${id}-${activeOrderCopyID() ? 'copy' : 'edit'}`
}

async function loadPage(nextPage) {
  page.value = Math.max(1, nextPage)
  await load()
}

async function handlePaginationChange({ page: nextPage, pageSize }) {
  filters.limit = normalizePageSize(pageSize)
  await loadPage(nextPage)
}

function isShipReady(row) {
  return isOrderShipReady(row)
}

function isHighlightedOrder(row) {
  return Number(row?.id || 0) > 0 && Number(row.id) === Number(filters.highlight_order_id || 0)
}

function orderRowClass(row) {
  return getOrderRowClass(row, isHighlightedOrder(row))
}

function orderFeeLines(row = {}) {
  if (row.fulfillment_mode) return fulfillmentListFeeLines(row)
  const lines = customerFulfillmentOrderFees(row)
  if (String(row.express_fee || '').trim()) lines.push({ label: '快递费', value: row.express_fee })
  if (hasMoney(row.outsource_total_fee)) lines.push({ label: '委外合计', value: moneyLabel(row.outsource_total_fee) })
  return lines
}

function orderOutsourceFeeLines(row = {}) {
  return [
    { key: 'outsource_material_fee', label: '委外物料', value: row.outsource_material_fee },
    { key: 'outsource_roast_fee', label: '委外烘焙', value: row.outsource_roast_fee },
    { key: 'outsource_packaging_fee', label: '委外包装', value: row.outsource_packaging_fee },
    { key: 'outsource_manual_fee', label: '委外人工', value: row.outsource_manual_fee },
    { key: 'outsource_tax_fee', label: '委外税费', value: row.outsource_tax_fee },
    { key: 'outsource_other_fee', label: '委外其他', value: row.outsource_other_fee },
  ]
    .filter((line) => hasMoney(line.value))
    .map((line) => ({ ...line, value: moneyLabel(line.value) }))
}

function hasMoney(value) {
  return Math.abs(Number.parseFloat(String(value || '0'))) > 0.0001
}

function moneyLabel(value) {
  const text = String(value ?? '').trim()
  return text || '0.00'
}

function profileLabel(profile = {}) {
  return profile.sender_label || profile.sender_name || `寄件人${profile.sender_id}`
}

function senderProfileLabel(id) {
  const hit = senderProfiles.value.find((profile) => Number(profile.sender_id) === Number(id))
  return hit ? profileLabel(hit) : ''
}

function globalSenderLabel() {
  const id = Number(selectedSenderID.value || 0)
  if (id > 0) return senderProfileLabel(id) || `寄件人${id}`
  const def = senderProfiles.value.find((profile) => profile.is_default)
  return def ? profileLabel(def) : '默认寄件人'
}

function senderDisplay(row) {
  const id = Number(row?.id || 0)
  const overrideID = Number(orderSenderIDs[id] || 0)
  if (overrideID > 0) return senderProfileLabel(overrideID) || `寄件人${overrideID}`
  if (selectedOrderIDs.value.includes(id) && isShipReady(row)) return globalSenderLabel()
  if (row?.sender_label || row?.sender_name) return row.sender_label || row.sender_name
  return row?.ship_tracking_no ? '未记录寄件人' : '未生成'
}

function toggleOrderSelection(row, checked) {
  const id = Number(row?.id || 0)
  if (!id || row?.is_void || isProcessing(row)) return
  if (checked) {
    if (!selectedOrderIDs.value.includes(id)) selectedOrderIDs.value = [...selectedOrderIDs.value, id]
    if (isShipReady(row) && orderSenderIDs[id] === undefined) orderSenderIDs[id] = 0
  } else {
    selectedOrderIDs.value = selectedOrderIDs.value.filter((item) => item !== id)
    delete orderSenderIDs[id]
  }
  shippingError.value = ''
}

function togglePageOrderSelection() {
  const ids = selectableOrderIDs(rows.value)
  if (!ids.length) {
    shippingError.value = '本页没有可批量失效的正常订单'
    return
  }
  selectedOrderIDs.value = toggleOrderPageSelection(rows.value, selectedOrderIDs.value)
  for (const id of ids) {
    const row = rows.value.find((item) => Number(item.id) === id)
    if (selectedOrderIDs.value.includes(id) && isShipReady(row) && orderSenderIDs[id] === undefined) orderSenderIDs[id] = 0
    if (!selectedOrderIDs.value.includes(id)) delete orderSenderIDs[id]
  }
  shippingError.value = ''
}

function selectVisibleShipReady() {
  const ids = rows.value.filter(isShipReady).map((row) => Number(row.id)).filter(Boolean)
  selectedOrderIDs.value = Array.from(new Set([...selectedOrderIDs.value, ...ids]))
  for (const id of ids) {
    if (orderSenderIDs[id] === undefined) orderSenderIDs[id] = 0
  }
  shippingError.value = ids.length ? '' : '本页没有可发货的订单'
}

async function applyShipReadyPreset() {
  filters.process_status_id = 0
  filters.ship_ready = true
  filters.void = 'normal'
  await loadPage(1)
}

const bulkResolutionOpen = ref(false)
async function voidSelectedOrders() { bulkResolutionOpen.value = true }

function copyOrder(row) {
  if (detailBusy.value || dateDraft.value) return
  detailSequence++
  editingOrder.value = false
  cancelDateEdit()
  const id = Number(row?.id || 0)
  if (!id) return
  activeOrderDetail.value = { ...row }
  copyingOrderID.value = id
  editorDeliveryMode.value = null
  editorFeeSummary.value = null
  drawerTrackingNo.value = row.ship_tracking_no || ''
  orderEditorCanEdit.value = false
  orderDetailDrawerOpen.value = true
}

async function generateShippingExcel() {
  const ids = selectedShipReadyOrderIDs.value
  if (!selectedOrderIDs.value.length) {
    shippingError.value = '请先勾选需要发货的订单'
    return
  }
  if (!allSelectedOrdersShipReady.value) {
    shippingError.value = '生成发货 Excel 需要只选择可发货订单'
    return
  }
  shippingLoading.value = true
  shippingError.value = ''
  shippingMessage.value = ''
  shippingExcelUrl.value = ''
  try {
    const orderSenders = ids
      .map((id) => ({ order_id: id, sender_id: Number(orderSenderIDs[id] || 0) }))
      .filter((item) => item.sender_id > 0)
    const data = await apiSend('/api/orders/shipping-excel', {
      body: { order_ids: ids, sender_id: selectedSenderID.value, order_senders: orderSenders },
    })
    shippingExcelUrl.value = data.shipping_excel_url || ''
    const shipmentNo = data.shipment_no || ''
    shippingMessage.value = `已生成 ${Number(data.count || ids.length)} 个订单的顺丰发货录单${shipmentNo ? `：${shipmentNo}` : ''}，单号请在订单抽屉回填，或上传回传 Excel`
    await load()
  } catch (err) {
    shippingError.value = err.message || '生成失败'
  } finally {
    shippingLoading.value = false
  }
}

async function fillOrderTracking() {
  const orderID = Number(activeOrderDetail.value?.id || 0)
  const trackingNo = trackingInputSummary(drawerTrackingNo.value)
  if (!orderID || !trackingNo || !showTrackingFill.value || detailBusy.value || dateDraft.value) return
  const refreshDirectShip = pendingDirectShip.value
  drawerTrackingSaving.value = true
  shippingError.value = ''
  shippingMessage.value = ''
  try {
    const data = await apiSend(`/api/orders/${activeOrderDetail.value.id}/shipping-tracking`, {
      body: { tracking_no: trackingNo },
    })
    if (Number(data.updated) !== 1) throw new Error('订单未更新，请重新核对订单状态。')
    shippingMessage.value = `已回填 ${formatTrackingSummary(trackingNo)}，并标记 ${Number(data.updated || 0)} 个订单已发货`
    Object.assign(activeOrderDetail.value, { ship_tracking_no: trackingNo, ship_status: '已发货' })
    await load()
    if (refreshDirectShip) await loadOrderDetail(orderID)
    drawerTrackingNo.value = activeOrderDetail.value.ship_tracking_no || trackingNo
  } catch (err) {
    shippingError.value = err.message || '回填失败'
  } finally {
    drawerTrackingSaving.value = false
  }
}

function handleOrderCorrection({order_id, finance_review}) {
  const row = rows.value.find(order => Number(order.id) === Number(order_id))
  if (row) row.finance_review = finance_review
  if (Number(activeOrderDetail.value?.id) === Number(order_id)) activeOrderDetail.value.finance_review = finance_review
}

async function handleOrderEditSaved(data = {}) {
  const orderID = Number(activeOrderDetail.value?.id || 0)
  const copied = activeOrderCopyID() > 0
  if (copied) {
    if (Number(data.order_id || 0) > 0) filters.highlight_order_id = Number(data.order_id)
    filters.void = 'normal'
    await load()
    shippingMessage.value = `已复制为新订单 ${data.order_no || ''}`.trim()
    copyingOrderID.value = 0
    closeOrderDetailDrawer()
    return
  }
  await load()
  const refreshed = rows.value.find((row) => Number(row.id) === orderID)
  if (refreshed) activeOrderDetail.value = { ...activeOrderDetail.value, ...refreshed }
  await loadOrderDetail(orderID)
}

function handleTrackingExcelFile(event) {
  trackingExcelFile.value = event.target.files?.[0] || null
  shippingError.value = ''
}

const returnTemplates = ref([])
const returnTemplateID = ref('sf-recipient')
const returnCandidates = ref(null)
const returnReport = ref([])
const returnBatchID = ref(0)
const onlyReturnMatches = ref(false)
const returnPicker = ref(null)
const returnReview = ref(null)
const returnStatusLabels = { pending: '待选择', unmatched: '未匹配', applied: '已回填', skipped: '已跳过' }
const batchMatches = computed(() => shippingReturnBatchMatches(returnReport.value, returnBatchID.value))
// The order filter only changes which orders are listed. Both picker entry
// points always use the same upload, including when it has zero matches.
const activeReturnID = computed(() => returnBatchID.value || Number(returnCandidates.value?.current_batch_id || 0))
const visibleReturnCandidates = computed(() => {
  if (returnBatchID.value) return batchMatches.value.candidatesByOrder
  const byOrder = new Map()
  for (const row of returnCandidates.value?.rows || []) {
    if (!activeReturnID.value || Number(row.batch_id) !== activeReturnID.value) continue
    const id = Number(row.order_id)
    if (!byOrder.has(id)) byOrder.set(id, [])
    byOrder.get(id).push(row)
  }
  return byOrder
})
function hasCorrectionCandidates(row) {
  return visibleReturnCandidates.value.get(Number(row.id))?.some(candidate => candidate.correction) || false
}
const pickerRows = computed(() => returnPicker.value?.batchId === activeReturnID.value
  ? visibleReturnCandidates.value.get(returnPicker.value?.id) || []
  : [])
function clearReturnSelection() {
  returnPicker.value = null
  returnReview.value = null
  returnCandidates.value = null
  returnReport.value = []
  selectedOrderIDs.value = []
}

async function resetStaleReturn(message = '已有新的寄件列表，请重新核对本次回传。') {
  clearReturnSelection()
  returnBatchID.value = 0
  onlyReturnMatches.value = false
  shippingMessage.value = ''
  shippingError.value = message
  page.value = 1
  updateBrowserUrl(1)
  await load()
}

function staleReport(data, id) {
  return Number(data.batch_id) !== id ||
    (data.current_batch_id != null && Number(data.current_batch_id) !== id)
}

function previewReturnBatch(data) {
  const id = Number(data.batch_id)
  if (!id || staleReport(data, id)) return false
  returnBatchID.value = id
  returnReport.value = currentReturnRows(data.rows || [], id)
  if (canManageShippingReturns.value) returnReview.value = { id, rows: returnReport.value }
  return true
}

async function refreshReturnReview() {
  const id = activeReturnID.value
  if (!canManageShippingReturns.value || !id || trackingExcelLoading.value) return
  returnReview.value = null
  trackingExcelLoading.value = true
  shippingError.value = ''
  try {
    const data = await apiGet(returnURL(`/api/orders/shipping-return-batches/${id}`))
    if (id !== activeReturnID.value) return
    if (staleReport(data, id)) return await resetStaleReturn()
    previewReturnBatch(data)
  } catch (err) {
    if (err.code === 'shipping_return_batch_stale') return await resetStaleReturn()
    shippingError.value = err.message || '回传核对表加载失败'
  } finally {
    trackingExcelLoading.value = false
  }
}

function returnReviewFinished(confirmed, remaining) {
  shippingMessage.value = `已确认 ${confirmed} 单，需核实 ${remaining} 单。请核对本次回填结果。`
  returnReport.value = []
  returnCandidates.value = null
  load()
}

function openReturnPicker(order) {
  if (!activeReturnID.value || trackingExcelLoading.value) return
  returnReview.value = null
  returnPicker.value = { id: Number(order.order_id || order.id), no: order.order_no, batchId: activeReturnID.value }
}

async function manualFreightSaved({ order_id, customer_id, tracking_no }) {
  editorFeeSummary.value = null
  await load()
  const source = manualFreightSource.value
  if (!disposed && source?.order_id === order_id && source.customer_id === customer_id && source.tracking_no === tracking_no) {
    await loadOrderDetail(order_id)
  }
}

async function shippingCorrectionSaved({ orderId, removed, selected }) {
  shippingError.value = ''
  returnCandidates.value = null
  returnReport.value = []
  shippingMessage.value = selected ? '已更正快递单号，未重复发货、扣库或发送通知。'
    : removed ? '已移除错误运单，保留已发货记录。请按本单姓名和电话重新选择同一快递公司的运单。如无匹配，请核对本次回传的寄件列表。'
    : '已更正本单收件信息，未修改客户地址簿。'
  await load()
  if (Number(activeOrderDetail.value?.id) !== orderId || activeOrderCopyID()) return
  await loadOrderDetail(orderId)
  if (Number(activeOrderDetail.value?.id) !== orderId || activeOrderCopyID()) return
  drawerTrackingNo.value = activeOrderDetail.value.ship_tracking_no || ''
  editorFeeSummary.value = null
}

async function returnSelectionSaved() {
  const { id, no } = returnPicker.value || {}
  const correction = pickerRows.value.some(row => row.correction)
  returnPicker.value = null
  if (correction) return shippingCorrectionSaved({ orderId: id, selected: true })
  shippingMessage.value = `已确认发货 · ${no || '运单已回填'}`
  await load()
}
function openShippingReturnManual() {
  window.dispatchEvent(new CustomEvent('kferp:navigate-view', { detail: { key: 'shippingReturnManual', returnNavigation: { key: 'orders', label: '返回订单列表' } } }))
}

async function rematchShippingReturn() {
  const id = returnBatchID.value
  if (!id || trackingExcelLoading.value) return
  trackingExcelLoading.value = true
  shippingError.value = ''
  try {
    const data = await apiSend(returnURL('/api/orders/shipping-return-rematch'), { body:{ batch_id:id } })
    if (id !== returnBatchID.value) return
    if (staleReport(data, id)) return await resetStaleReturn()
    previewReturnBatch(data)
    shippingMessage.value = `已重新匹配，待选择 ${Number(data.pending || 0)} 条。本次未执行发货。`
    await load()
  } catch (err) {
    if (err.code === 'shipping_return_batch_stale') return await resetStaleReturn()
    shippingError.value = err.message || '重新匹配失败'
  } finally {
    trackingExcelLoading.value = false
  }
}

async function uploadTrackingExcel() {
  if (!canManageShippingReturns.value || !showReturnControls.value || trackingExcelLoading.value) return
  if (!trackingExcelFile.value) {
    shippingError.value = '请选择回传 Excel'
    return
  }
  trackingExcelLoading.value = true
  shippingError.value = ''
  shippingMessage.value = ''
  try {
    const body = new FormData()
    body.append('file', trackingExcelFile.value)
    if (returnTemplateID.value) body.append('template_id', returnTemplateID.value)
    const data = await apiSend(returnURL('/api/orders/shipping-tracking-excel'), { body })
    clearReturnSelection()
    trackingExcelFile.value = null
    if (trackingExcelInput.value) trackingExcelInput.value.value = ''
    if (data.batch_id) {
      if (!previewReturnBatch(data)) return await resetStaleReturn()
      if (onlyReturnMatches.value) page.value = 1
    } else {
      // The legacy tracking sheet ships by order number without a return report.
      returnBatchID.value = 0
      onlyReturnMatches.value = false
    }
    shippingMessage.value = shippingReturnUploadMessage(data)
    await load()
  } catch (err) {
    shippingError.value = err.message || 'Excel 上传失败'
  } finally {
    trackingExcelLoading.value = false
  }
}

async function loadSenderProfiles() {
  try {
    const data = await apiGet('/api/settings/sender')
    senderProfiles.value = data.profiles || []
    const def = senderProfiles.value.find((profile) => profile.is_default)
    selectedSenderID.value = Number(def?.sender_id || 0)
  } catch (err) {
    shippingError.value = err.message || '加载寄件人失败'
  }
}

function applyOrderPage(data) {
  const currentDetailID = Number(activeOrderDetail.value?.id || 0)
  const previousDrawerTrackingNo = activeOrderDetail.value?.ship_tracking_no || ''
  pageRows.value = data.rows || []
  if (currentDetailID) {
    const refreshed = rows.value.find((row) => Number(row.id) === currentDetailID)
    if (refreshed) {
      activeOrderDetail.value = { ...activeOrderDetail.value, ...refreshed }
      if (drawerTrackingNo.value === previousDrawerTrackingNo) drawerTrackingNo.value = refreshed.ship_tracking_no || ''
    }
  }
  selectedOrderIDs.value = selectedOrderIDs.value.filter((id) => rows.value.some((row) => Number(row.id) === id && !row.is_void))
  for (const key of Object.keys(orderSenderIDs)) {
    const id = Number(key)
    if (orderDetailDrawerOpen.value && id === currentDetailID) continue
    const selectedRow = rows.value.find((row) => Number(row.id) === id && selectedOrderIDs.value.includes(id))
    if (!selectedRow || !isShipReady(selectedRow)) delete orderSenderIDs[key]
  }
  payStatuses.value = data.pay_statuses || []
  shipStatuses.value = data.ship_statuses || []
  processStatuses.value = data.process_statuses || []
  summary.value = data.summary || {}
  const pagination = paginationFromApi(data)
  totalOrders.value = pagination.total || Number(summary.value.orders || listedRows.value.length || 0)
  hasPrev.value = pagination.hasPrev
  hasNext.value = pagination.hasNext
  page.value = pagination.page
  filters.limit = pagination.pageSize
  updateBrowserUrl(page.value)
}

let loadSequence = 0
let disposed = false
async function load(silent = false) {
  // App remounts the order list on customer switches. A late upload must not reload the old list.
  if (disposed) return
  inlineOrders.reset()
  production.value = null
  const token = ++loadSequence
  if (!silent) { loading.value = true; error.value = '' }
  try {
    const readReturnData = url => apiGet(url).catch(err => {
      if (err.status === 403) return {}
      throw err
    })
    const batchID = returnBatchID.value
    const orders = apiGet(buildUrl(page.value))
    const extras = showReturnControls.value && Promise.allSettled([
      readReturnData('/api/orders/shipping-return-templates'),
      batchID ? apiGet(returnURL(`/api/orders/shipping-return-batches/${batchID}`)) : readReturnData(returnURL('/api/orders/shipping-return-candidates')),
    ])
    const [ordersResult] = await Promise.allSettled([orders])
    if (token !== loadSequence) return
    if (ordersResult.status === 'fulfilled') {
      applyOrderPage(ordersResult.value)
      if (!silent) loading.value = false
    } else if (!batchID) throw ordersResult.reason

    if (!extras) return
    const [templates, result] = await extras
    if (token !== loadSequence || batchID !== returnBatchID.value) return
    const data = result.value
    if (batchID && [403, 404].includes(result.reason?.status)) {
      return await resetStaleReturn(result.reason.status === 404
        ? '回传批次不存在，已清除本次匹配筛选。' : '无法读取本次回传，已清除匹配筛选。')
    }
    if (batchID && (ordersResult.reason?.code === 'shipping_return_batch_stale'
        || result.reason?.code === 'shipping_return_batch_stale' || (data && staleReport(data, batchID)))) {
      return await resetStaleReturn()
    }
    if (ordersResult.status === 'rejected') throw ordersResult.reason
    returnTemplates.value = templates.value?.templates || []
    if (batchID) {
      returnReport.value = currentReturnRows(data?.rows || [], batchID)
    } else {
      returnCandidates.value = data || null
      if (returnPicker.value && returnPicker.value.batchId !== activeReturnID.value) returnPicker.value = null
    }
    const failed = [templates, result].find(item => item.status === 'rejected')
    if (failed && !silent) shippingError.value = failed.reason?.message || '快递回传信息加载失败'
  } catch (err) {
    if (!silent && token === loadSequence) error.value = err.message || '加载失败'
  } finally {
    if (!silent && token === loadSequence) loading.value = false
  }
}

onMounted(() => {
  applyUrlFilters()
  loadSenderProfiles()
  load()
})

watch(() => props.viewParams, async () => {
  const nextScope = orderListScopeForRequest(props.viewParams?.scope || 'all')
  const nextKind = props.viewParams?.order_kind || 'all'
  const nextHighlightID = Number(props.viewParams?.highlight_order_id || props.viewParams?.order_id || 0)
  const nextOrderID = Number(props.viewParams?.order_id || 0)
  const nextCustomerID = Number(props.customerContextId || props.viewParams?.customer_id || 0)
  if (
    filters.scope === nextScope
    && filters.order_kind === nextKind
    && Number(filters.highlight_order_id || 0) === nextHighlightID
    && Number(filters.order_id || 0) === nextOrderID
    && Number(filters.customer_id || 0) === nextCustomerID
  ) return
  filters.scope = nextScope
  filters.order_kind = nextKind
  filters.highlight_order_id = nextHighlightID
  filters.order_id = nextOrderID
  filters.customer_id = nextCustomerID
  await loadPage(1)
}, { deep: true })

async function refreshConfirmationOrder() { const id=activeOrderDetail.value?.id; await load(); if(id) await loadOrderDetail(id) }
let stopConfirmationRefresh
onConfirmationMount(() => { stopConfirmationRefresh=visibleOrderRefresh(() => loading.value || inlineDetail.id || production.value || returnPicker.value || returnReview.value || trackingExcelLoading.value ? undefined : load(true)) })
onConfirmationUnmount(() => { disposed = true; loadSequence++; detailSequence++; inlineOrders.reset(); stopConfirmationRefresh?.() })
</script>

<style scoped>
/* The saved recipient is visible while the embedded editor loads its catalog. */
.recipient-editor:not(:empty) + .recipient-preview { display: none; }

.list-help { color: #68716b; font-size: 13px; margin: 0 0 12px; }
.filter-hint { color: #8a4b12; font-size: 13px; margin: 10px 0 0; }
.expandable-order { cursor: pointer; }
.table-wrap > table > thead th:nth-child(3) { min-width: 145px; }
.table-wrap > table > thead th:nth-child(4) { min-width: 100px; }
.table-wrap > table > thead th:nth-child(5) { min-width: 85px; }
.table-wrap > table > thead th:nth-child(7) { min-width: 135px; }
.expandable-order:hover { outline: 1px solid #c4d8cb; outline-offset: -1px; }
.inline-open { box-shadow: inset 4px 0 #26734d; }
.order-number-cell { min-width: 165px; display: flex; align-items: flex-start; gap: 5px; }
button.inline-toggle { height: 26px; min-width: 26px; padding: 0; border: 1px solid #c8d6cc; background: #f5faf6; color: #286343; flex: none; }
.inline-toggle:focus-visible { outline: 2px solid #26734d; outline-offset: 2px; }
.inline-detail-row > td { padding: 0 8px 12px; background: #f6faf7; }
.processing-summary { min-width: 215px; max-width: 330px; overflow-wrap: anywhere; font-size: 13px; line-height: 1.6; }
.processing-number .order-number-cell { margin-bottom: 5px; }
.production-text { margin: 12px 8px 0; max-width: calc(100vw - 110px); white-space: pre-wrap; overflow-wrap: anywhere; font: inherit; line-height: 1.7; }

.order-summary { display: grid; gap: 10px; }
.order-summary-row { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 18px; font-size: 13px; }
.fee-breakdown { position: relative; }
.fee-breakdown > div { position: absolute; right: 0; z-index: 2; display: grid; gap: 6px; min-width: 180px; padding: 12px; background: white; border: 1px solid #e6e0d8; box-shadow: 0 4px 12px #0001; }
.trace-section > summary, .fee-breakdown > summary { cursor: pointer; font-weight: 600; }
.trace-section[open] > summary { margin-bottom: 12px; }
.quote-source-summary { display: flex; flex-wrap: wrap; gap: 6px 14px; font-size: 13px; color: #626d81; }

* { box-sizing: border-box; }
.page { padding: 18px; color: #171717; }
.panel { border: 1px solid #e6e0d8; border-radius: 8px; background: #fff; padding: 14px; margin-bottom: 14px; }
.panel-head { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 12px; }
h2 { margin: 0; font-size: 20px; }
.scope-tabs { display: inline-flex; border: 1px solid #d8d1c8; border-radius: 8px; overflow: hidden; margin-bottom: 12px; }
.scope-tabs button { height: 36px; border: 0; border-right: 1px solid #d8d1c8; border-radius: 0; background: #fff; color: #333; }
.scope-tabs button:last-child { border-right: 0; }
.scope-tabs button.active { background: #1f1f1f; color: #fff; }
.filters { display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); gap: 10px; align-items: end; }
.order-search { grid-column: span 3; }
@media (min-width: 901px) { .order-search.compact { grid-column: span 2; } }
.order-search input::placeholder { font-size: 13px; }
label span { display: block; color: #666; font-size: 12px; margin-bottom: 5px; }
input, select, textarea { width: 100%; border: 1px solid #cfc8bf; border-radius: 6px; padding: 7px 9px; font: inherit; background: #fff; }
input, select { height: 38px; }
textarea { min-height: 38px; resize: vertical; }
button { height: 38px; border-radius: 6px; border: 1px solid #1f1f1f; padding: 0 12px; font: inherit; cursor: pointer; }
button:disabled { cursor: not-allowed; opacity: .55; }
.primary { background: #1f1f1f; color: #fff; }
.secondary { background: #fff; color: #1f1f1f; }
.summary { display: flex; gap: 14px; margin-top: 10px; color: #555; }
.shipping-bar { display: flex; align-items: flex-end; justify-content: space-between; gap: 12px; margin-bottom: 12px; }
.return-batch-tools, .return-row, .return-candidate { display: flex; align-items: center; flex-wrap: wrap; gap: 6px 14px; }
.return-batch-tools { margin: 12px 0; }
.return-batch-tools label { display: inline-flex; gap: 7px; align-items: center; cursor: pointer; }
.return-batch-tools input { width: 17px; height: 17px; margin: 0; accent-color: #286248; }
.return-report { margin: 12px 0; font-size: 14px; }
.return-report summary { cursor: pointer; font-weight: 600; }
.return-report summary span, .return-row > span:nth-child(n+3) { font-weight: normal; color: #636b66; }
.return-report ul { padding: 0; list-style: none; border-top: 1px solid #d9dfda; }
.return-report li { padding: 9px 4px; border-bottom: 1px solid #d9dfda; }
.return-report p, .return-candidate { margin: 5px 0 0; }
.return-status { font-size: 12px; padding: 2px 6px; border-radius: 4px; background: #f0f1ef; }
.return-status.pending { background: #fff3d6; color: #744900; }
.return-status.applied { background: #e5f3e9; color: #225f3c; }
.return-reason, .return-candidate small { color: #744920; }
.return-candidate small.ready { color: #286248; }
button.pick-return { color: #286248; background: #edf6f0; border: 1px solid #b7d0bf; border-radius: 5px; padding: 4px 8px; height: auto; font-size: 13px; }
.shipping-bar h3 { margin: 0 0 4px; font-size: 17px; }
.shipping-bar p { margin: 0; color: #666; font-size: 13px; }
.shipping-actions { align-self: end; display: flex; flex-wrap: wrap; align-items: flex-end; gap: 8px; justify-content: flex-end; }
.sender-picker { min-width: 180px; }
.sender-picker select { height: 38px; }
.tracking-upload { min-width: 180px; }
.tracking-upload input { padding: 6px; }
.bulk-order-bar { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; border: 1px solid #efd1d1; border-radius: 8px; background: #fff7f7; padding: 9px 10px; margin-bottom: 12px; color: #6f2424; }
.bulk-order-bar span { font-weight: 700; }
.bulk-order-bar small { color: #7a4b4b; }
.combined-document-bar { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: center; gap: 10px; border: 1px solid #cfe0d4; border-radius: 8px; background: #f3faf5; padding: 9px 10px; margin-bottom: 12px; color: #244f34; }
.combined-document-status { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; font-size: 13px; }
.combined-document-status strong { font-size: 15px; }
.combined-document-status .invalid { color: #9d1c1c; font-weight: 600; }
.combined-document-actions { display: flex; flex-wrap: wrap; gap: 8px; }
.danger-action { border-color: #8a1f1f; background: #8a1f1f; color: #fff; }
.notice { display: flex; align-items: center; justify-content: space-between; gap: 10px; border-radius: 6px; padding: 9px; margin-bottom: 12px; }
.ok { background: #eef8f1; border: 1px solid #b9dfc4; color: #1f6b38; }
.table-wrap { overflow: auto; }
table { width: 100%; min-width: 960px; border-collapse: collapse; }
th, td { border-bottom: 1px solid #eee8df; padding: 9px 8px; text-align: left; font-size: 14px; vertical-align: top; }
th { background: #fbfaf8; position: sticky; top: 0; }
tr.highlight-new { background: #f8fafc; box-shadow: inset 4px 0 0 #64748b; }
tr.state-shipped-paid { background: #ecfdf3; box-shadow: inset 4px 0 0 #22c55e; }
tr.state-unproduced { background: #fff9e6; box-shadow: inset 4px 0 0 #eab308; }
tr.state-unshipped { background: #eef6ff; box-shadow: inset 4px 0 0 #3b82f6; }
tr.state-unpaid { background: #fff1f2; box-shadow: inset 4px 0 0 #ef4444; }
.status-stack .shipped-status { color: #278456; font-weight: 600; }
tr.voided { opacity: .55; }
.select-col { width: 54px; text-align: center; }
.select-col input { width: 18px; height: 18px; padding: 0; }
.select-all-cell { display: inline-flex; flex-direction: column; align-items: center; gap: 3px; margin: 0; color: #555; font-size: 12px; cursor: pointer; }
.select-all-cell input { margin: 0; }
a, .text-link { color: #1f4f82; text-decoration: none; }
.text-button { height: auto; border: 0; border-radius: 0; padding: 0; background: transparent; color: #1f4f82; font: inherit; text-decoration: none; cursor: pointer; }
.danger-text { color: #9f2f2f; }
.voided-action-button { height: 28px; border-color: #b91c1c; background: #fff1f2; color: #991b1b; padding: 0 9px; cursor: default; font-size: 13px; font-weight: 700; }
.voided-action-button:disabled { opacity: 1; cursor: default; }
.link-button { display: inline-flex; align-items: center; justify-content: center; text-decoration: none; }
.order-link { height: auto; border: 0; border-radius: 0; padding: 0; background: transparent; color: #1f4f82; font: inherit; text-align: left; cursor: pointer; }
.date-stack { display: grid; gap: 3px; min-width: 124px; color: #333; font-size: 13px; }
.date-stack span { white-space: nowrap; }
.shipping-summary { display: grid; gap: 4px; min-width: 130px; }
.shipping-summary span { color: #666; font-size: 12px; }
.shipping-summary strong { font-weight: 600; color: #171717; }
.fee-stack { display: grid; gap: 3px; min-width: 120px; }
.fee-line { display: flex; justify-content: space-between; gap: 8px; color: #555; font-size: 12px; }
.fee-line strong { color: #171717; font-weight: 600; }
.fee-line.emphasized strong { color: #0f5132; }
.order-type-stack { display: grid; gap: 5px; min-width: 96px; }
.kind-badges { display: flex; flex-wrap: wrap; gap: 4px; }
.kind-badge { background: #edf3ef; color: #365d43; overflow-wrap: anywhere; display: inline-flex; align-items: center; min-height: 18px; padding: 1px 6px; border-radius: 4px; font-size: 12px; font-weight: 600; }
.kind-roasted { color: #8a4b12; background: #fff3df; border: 1px solid #f3c67c; }
.kind-green { color: #12613a; background: #e8f7ee; border: 1px solid #8bd4a6; }
.kind-drip { color: #1f4b7a; background: #eaf3ff; border: 1px solid #9bc4ef; }
.kind-instant { color: #6b3f16; background: #f5efe6; border: 1px solid #cba77d; }
.status-stack { display: grid; grid-template-columns: repeat(2, minmax(90px, 1fr)); gap: 4px 8px; min-width: 230px; color: #333; font-size: 13px; }
.actions-cell { min-width: 210px; }
.actions-cell a, .actions-cell button, .actions-cell .inline-muted { display: inline-block; margin-right: 8px; }
.inline-muted { font-size: 14px; }
.invoice-status { display: inline-block; border: 1px solid #ddd5ca; border-radius: 6px; padding: 3px 7px; font-size: 12px; white-space: nowrap; }
.invoice-status.ok { background: #eef8f1; border-color: #cfe8d4; color: #1f6f4a; }
.invoice-status.warn { background: #fff8e8; border-color: #ead9a8; color: #765a11; }
.invoice-status.muted { color: #777; background: #f8f7f4; }
.invoice-file-link { margin-left: 6px; font-size: 12px; }
.muted { color: #666; text-align: center; }
.voided { color: #8a1f1f; background: #fff7f7; }
.error { background: #fff0f0; border: 1px solid #e6b7b7; border-radius: 6px; padding: 9px; margin-bottom: 12px; color: #8a1f1f; }
.order-detail-drawer-mask { position: fixed; inset: 0; z-index: 35; display: flex; justify-content: flex-end; background: rgba(0, 0, 0, .24); }
.order-detail-drawer { width: min(1040px, calc(100vw - 28px)); height: 100%; overflow: auto; background: #f8f7f4; border-left: 1px solid #e6e0d8; box-shadow: -10px 0 24px rgba(0, 0, 0, .14); padding: 16px; }
.drawer-head { display: grid; gap: 10px; padding: 0 0 14px; }
.drawer-title { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 12px; }
.drawer-title h3 { margin: 0; font-size: 18px; overflow-wrap: anywhere; }
.drawer-title span { color: #504c47; overflow-wrap: anywhere; }
.drawer-title button { margin-left: auto; }
.order-dates, .date-editor, .date-editor label { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
.order-dates { color: #5d5852; font-size: 14px; column-gap: 16px; }
.date-editor input { width: auto; color: #242724; }
button.order-date-link { padding: 0; height: auto; border: 0; color: #205b40; background: none; text-decoration: underline; text-underline-offset: 3px; text-decoration-color: #87a894; }
.date-stack button.order-date-link { text-align: left; white-space: nowrap; }
.drawer-head .error { margin: 0; }
.date-saved { color: #256045; font-size: 13px; }
.drawer-body { display: grid; gap: 12px; grid-template-columns: minmax(0,1fr); }
.drawer-section { background: #fff; border: 1px solid #e6e0d8; border-radius: 8px; padding: 12px; }
.order-edit-panel { border: 0; background: transparent; padding: 0; }
.section-head { display: flex; justify-content: space-between; gap: 12px; align-items: center; margin-bottom: 10px; }
.drawer-section h4 { margin: 0 0 10px; font-size: 15px; }
.section-head h4 { margin-bottom: 0; }
.shipping-details .section-head { flex-wrap: wrap; gap: 6px 14px; }
.shipping-layout { display: grid; gap: 12px; grid-template-columns: minmax(0,1fr) minmax(200px,32%); align-items: start; }
.shipping-layout > * { min-width: 0; }
.recipient-preview { display: grid; gap: 5px; line-height: 1.55; font-size: 14px; color: #302e2b; overflow-wrap: anywhere; }
.recipient-preview > div { display: grid; grid-template-columns: 4em minmax(0, 1fr); }
.recipient-preview > div:first-child { display: flex; align-items: baseline; flex-wrap: wrap; gap: 2px 10px; }
.recipient-preview > div:first-child span { width: calc(4em - 10px); }
.recipient-preview span, .tracking-preview { color: #6a6760; }
.tracking-preview { font-size: 14px; overflow-wrap: anywhere; }
.tracking-preview strong { margin-left: 6px; color: #214e39; white-space: pre-line; }
.tracking-fill { display: block; margin-top: 10px; }
.tracking-fill-row { display: grid; grid-template-columns: minmax(0,1fr) auto; gap: 8px; align-items: start; }
.detail-items { display: grid; gap: 8px; }
.detail-item { display: grid; grid-template-columns: minmax(0, 1.4fr) minmax(0, 1fr); gap: 10px; padding: 8px 10px; border: 1px solid #edf0f5; border-radius: 7px; background: #fcfcfd; }
.detail-item div { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; min-width: 0; }
.detail-item strong { min-width: 120px; }
.detail-item span { color: #4b5563; font-size: 12px; }
.trace-section { background: #fbfcfd; }
.trace-list { display: grid; gap: 8px; }
.trace-row { display: grid; gap: 5px; border: 1px solid #e4e9f0; border-radius: 7px; background: #fff; padding: 8px 10px; }
.trace-row strong { font-size: 13px; color: #1f2937; }
.trace-row span { color: #4b5563; font-size: 12px; }
.drawer-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.drawer-actions .secondary { border-color: #cec8bd; font-size: 14px; }
.drawer-actions :deep(.order-copy-button), .drawer-actions :deep(.resolution-entry) {
  height: 38px; background: white; padding: 0 12px; font-size: 14px; border-radius: 6px;
}
.drawer-actions .secondary:hover { background: #f2f6f2; border-color: #8aab97; }
.drawer-actions .primary { margin-left: auto; background: #235a42; border-color: #235a42; }
.sales-order-drawer-mask { position: fixed; inset: 0; z-index: 35; display: flex; justify-content: flex-end; background: rgba(0, 0, 0, .24); }
.sales-order-drawer { width: min(1160px, calc(100vw - 28px)); height: 100%; overflow: auto; background: #f8f7f4; border-left: 1px solid #e6e0d8; box-shadow: -10px 0 24px rgba(0, 0, 0, .14); }
.delivery-note-drawer-mask { position: fixed; inset: 0; z-index: 35; display: flex; justify-content: flex-end; background: rgba(0, 0, 0, .24); }
.delivery-note-drawer { width: min(1160px, calc(100vw - 28px)); height: 100%; overflow: auto; background: #f8f7f4; border-left: 1px solid #e6e0d8; box-shadow: -10px 0 24px rgba(0, 0, 0, .14); }
.combined-document-drawer-mask { position: fixed; inset: 0; z-index: 36; display: flex; justify-content: flex-end; background: rgba(0, 0, 0, .24); }
.combined-document-drawer { width: min(1160px, calc(100vw - 28px)); height: 100%; overflow: auto; background: #f8f7f4; border-left: 1px solid #e6e0d8; box-shadow: -10px 0 24px rgba(0, 0, 0, .14); }
.invoice-drawer-mask { position: fixed; inset: 0; z-index: 35; display: flex; justify-content: flex-end; background: rgba(0, 0, 0, .24); }
.invoice-drawer { width: min(760px, calc(100vw - 28px)); height: 100%; overflow: auto; background: #f8f7f4; border-left: 1px solid #e6e0d8; box-shadow: -10px 0 24px rgba(0, 0, 0, .14); }
@media (max-width: 900px) {
  .page { padding: 12px; }
  .filters { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .order-search, .filters > button { grid-column: 1 / -1; }
  .shipping-bar { align-items: stretch; flex-direction: column; }
  .shipping-actions { align-self: stretch; justify-content: flex-start; }
  table { min-width: 980px; }
  .status-stack { grid-template-columns: 1fr; }
  .order-detail-drawer, .sales-order-drawer, .delivery-note-drawer, .combined-document-drawer, .invoice-drawer { width: 100vw; }
}
@media (max-width: 640px) {
  .order-detail-drawer { padding: 12px; }
  .drawer-title { display: grid; grid-template-columns: minmax(0,1fr) auto; }
  .drawer-title span { grid-column: 1; font-size: 14px; }
  .drawer-title button { grid-column: 2; grid-row: 1 / span 2; }
  .drawer-actions { display: grid; grid-template-columns: 1.2fr repeat(2,1fr); gap: 6px; }
  .drawer-actions .primary { grid-column: 1/-1; margin-left: 0; }
  .drawer-actions :deep(.order-copy-button), .drawer-actions :deep(.resolution-entry) { width: 100%; padding: 0 3px; }
  .drawer-actions button { padding: 0 10px; }
  .order-dates { gap: 7px 12px; font-size: 13px; }
  .date-editor label { width: 100%; }
  .date-editor input { flex: 1; min-width: 0; }
  .shipping-layout { grid-template-columns: minmax(0,1fr); }
  .sender-choice { display: grid; grid-template-columns: 4em minmax(0,1fr); align-items: center; font-size: 14px; }
  .sender-choice span { margin: 0; font-size: inherit; }
  .detail-item { grid-template-columns: minmax(0,1fr); gap: 6px; overflow-wrap: anywhere; }
}
</style>
