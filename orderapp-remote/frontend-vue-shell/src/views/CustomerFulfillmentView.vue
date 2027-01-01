<template>
  <div class="page customer-fulfillment">
    <ProductionReturnLink v-if="!customerAccountActor" :source="viewParams.return_navigation" />
    <section class="workspace-header">
      <div class="workspace-heading"><div><p class="eyebrow">客户管理 / 履约运营</p><h2>客户履约运营台</h2><p class="workspace-subtitle">{{ overview.customer_name || selectedCustomerLabel || '选择客户，开始处理履约业务' }}</p></div>
        <div class="head-actions"><button v-if="!customerAccountActor" class="secondary icon-button" type="button" @click="openManual"><IconBook :size="16" />使用手册</button><button class="secondary icon-button" type="button" @click="loadAll" :disabled="loading || !normalizedCustomerId"><IconRefresh :size="16" />刷新</button><button v-if="!financeOnly && canInternal('customers.write')" class="secondary icon-button" type="button" @click="settingsDrawerOpen = true" :disabled="!normalizedCustomerId"><IconSettings :size="16" />客户设置</button></div>
      </div>
      <div v-if="!financeOnly" class="customer-context"><label v-if="!customerAccountActor && !customerContextId" class="customer-picker-field"><span>当前客户</span><SearchableSelect v-model="customerId" :options="customerOptions" :option-label="customerFulfillmentCustomerOptionLabel" :option-meta="customerFulfillmentCustomerOptionMeta" :option-value="optionNumericValue" placeholder="搜索并切换客户" empty-text="没有匹配客户" :disabled="loading" @select="selectCustomer" /></label>
        <div class="customer-service-tags"><span v-for="mode in effectiveSettings?.modes?.filter(row => row.enabled) || []" :key="mode.mode" class="service-tag">{{ businessLabel(mode.mode) }}</span><span v-if="!customerAccountActor" class="configuration-caption">{{ configurationCaption }}</span></div>
      </div>
    </section>
    <nav v-if="!financeOnly" class="module-tabs" role="tablist" aria-label="客户履约模块"><button v-for="tab in moduleTabs" :key="tab.key" type="button" role="tab" :aria-selected="activeTab === tab.key" :class="{ active: activeTab === tab.key }" @click="changeTab(tab.key)">{{ tab.label }}</button></nav>
    <div v-if="error" class="error workspace-message" role="alert">{{ error }}</div><div v-if="ok" class="ok workspace-message" role="status">{{ ok }}</div>
    <div v-if="!normalizedCustomerId" class="workspace-empty"><IconUsers :size="36" /><h3>先选择一个履约客户</h3><p>查看客户待办、库存、订单和费用。</p></div>
    <template v-else>
      <div v-if="loading && !overview.customer_id" class="workspace-empty" role="status">正在加载客户工作台…</div>
      <FulfillmentOperationsOverview v-else-if="activeTab === 'overview'" :totals="overview.operations || {}" @navigate="openTodo" />
      <PurchaseProcessingHistory v-if="overview.customer_id === normalizedCustomerId && overview.has_purchase_processing && activeTab === 'workOrders'"
        :customer-id="normalizedCustomerId" :portal="customerAccountActor" @open-order="openFulfillmentOrderDetail" />
      <template v-if="activeTab === 'overview' && showWorkOrders">
        <ProcessingCharges v-if="canSeeProcessingBills" :customer-id="normalizedCustomerId" :customer-portal="customerAccountActor" />
        <ProcessingHistory :key="normalizedCustomerId" :customer-id="normalizedCustomerId" :customer-portal="customerAccountActor"
          :initial-section="workbenchSections.processing ? 'inventory' : 'production'" @open-order="openFulfillmentOrderDetail" />
      </template>
      <div v-if="activeTab !== 'overview'" class="module-toolbar"><div><h3>{{ activeModule.label }}管理</h3><p>{{ activeModule.description }}</p></div><div class="head-actions">
        <template v-if="activeTab === 'dispatch' && (customerAccountActor ? canCustomerSubmit : canInternal('stock.write'))"><button v-for="option in dispatchOptions" :key="option.mode" class="primary" type="button" :disabled="!workbenchSections.directShip || !option.enabled" :class="{ selected: activeAction === 'directShip' && dispatchMode === option.mode }" :aria-pressed="activeAction === 'directShip' && dispatchMode === option.mode" @click="openDirectShip(option.mode)">{{ option.label }}</button></template>
        <button v-if="activeTab === 'fees' && billingView === 'unbilled' && selectedWorks.size && canBillProcessing" class="primary" type="button" @click="openWorkPreview([...selectedWorks.values()])">加工出账（{{ selectedWorks.size }}）</button>
        <button v-if="!financeOnly && activeTab === 'fees' && billingView === 'unbilled' && canInternal('stock.write')" class="primary" type="button" @click="openBillingPreview" :disabled="!selectedBillingSources.size || billingPreviewLoading">{{ showProcessingSubtotal ? '履约出账' : '出账' }}{{ selectedBillingSources.size ? `（${selectedBillingSources.size}）` : '' }}</button>
      </div></div>
      <p v-if="activeTab !== 'overview' && !moduleCanCreate" class="readonly-notice">此客户未开通当前业务，历史数据仍可查看；如需新建，请先调整客户能力与履约设置。</p>
      <FulfillmentInventory :customer-id="normalizedCustomerId" :can-process="canCreateProcessing" :can-read-history="workbenchSections.inventory" :customer-portal="customerAccountActor" @process="changeTab('processingProducts')" v-if="activeTab === 'inventory'" :key="normalizedCustomerId" :rows="overview.assets || []" :pending-inbound="overview.pending_inbound || []" :can-reserve="canDispatchProduct" @reserve="openPendingDispatch" />
      <section v-if="activeTab === 'processingProducts' && workbenchSections.processing" class="panel">
        <p v-if="productsLoading" role="status">正在读取客户专属商品…</p>
        <p v-else-if="!groupedProcessingProducts.length">暂无可下单的加工商品，请核对客户商品及已发布规格。</p>
        <div v-if="processingPrefill">
          <ProcessingTypeOrderForm :can-configure-workstations="canConfigureWorkstations" :base="processingBase" :prefill="processingPrefill" :can-read-charges="canSeeProcessingBills" @cancel="processingPrefill = null" @created="processingCreated" />
        </div>
        <div v-for="row in groupedProcessingProducts" v-else :key="row.product_id" class="processing-product">
          <div><h4>{{ row.product_name }}</h4><p>{{ row.specs.length === 1 ? `${row.specs[0].spec_name} · ${row.specs[0].output_unit}` : `共 ${row.specs.length} 个规格` }}</p></div>
          <div class="head-actions">
            <button v-if="canCreateProcessing && row.canProduce" class="primary" type="button" @click="openInventoryProcessing({ product: row })">下单</button>
            <select v-if="canDispatchProduct && row.specs.length > 1" v-model="dispatchSelections[row.product_id]" aria-label="发货规格"><option :value="0">请选择发货规格</option><option v-for="spec in row.specs" :key="spec.id" :value="spec.id">{{ spec.spec_name }}</option></select>
            <button v-if="canDispatchProduct" class="secondary" type="button" :disabled="row.specs.length > 1 && !dispatchSelections[row.product_id]" @click="openProductDispatch(row.specs.length === 1 ? row.specs[0] : row.specs.find(spec => spec.id === dispatchSelections[row.product_id]))">发货</button>
          </div>
        </div>
      </section>
      <div v-if="!financeOnly && activeTab === 'fees' && (billingView === 'bills' || !showProcessingSubtotal)" class="fee-summary-grid billing-summary-grid">
        <div><span>履约待收合计</span><strong>¥ {{ moneyFromCents(billingTotals.total_unpaid_cents || 0) }}</strong></div>
        <div><span>履约待出账</span><strong>¥ {{ moneyFromCents(billingTotals.unbilled_cents || 0) }}</strong></div>
        <div><span>履约已出账待收</span><strong>¥ {{ moneyFromCents(billingTotals.issued_cents || 0) }}</strong></div>
      </div>
    </template>
    <section v-if="activeAction" class="panel control-panel action-panel"><div class="panel-head"><h3>代发订单</h3><button class="secondary" @click="activeAction = ''">收起</button></div>
      <div class="ops-grid">
        <div v-if="activeTab === 'dispatch' && activeAction === 'directShip' && workbenchSections.directShip" class="ops-panel direct-ship-panel">
          <CustomerDirectShipForm
            :customer-portal="customerAccountActor"
            :allow-stock-purchase="!customerAccountActor || enabledCapabilities.includes('product_order')"
            :key="`${customerId}:${dispatchMode}:${dispatchProduct?.id || ''}`"
            :external-mode="dispatchMode"
            :processing-product="dispatchProduct"
            :can-read-processing-charges="canSeeProcessingBills"
            :customer-id="customerId"
            :customer-label="selectedCustomerLabel"
            @saved="onFulfillmentOrderSaved" />
        </div>
      </div>
    </section>

    <CustomerProcessingPortalView v-if="activeTab === 'workOrders' && showWorkOrders" portal-page="customerProcessing" embedded
      :key="normalizedCustomerId" :customer-account-actor="customerAccountActor" :can-manage-requests="canCreateProcessing" :can-configure-workstations="canConfigureWorkstations"
      :can-read-charges="canSeeProcessingBills" :can-read-bills="canSeeProcessingBills" :customer-context-id="normalizedCustomerId"
      :customer-context-label="overview.customer_name || selectedCustomerLabel" :view-params="processingParams" :prefill="processingPrefill"
      @open-related-order="openRelatedOrder" />
    <ProcessingHistory @open-order="openFulfillmentOrderDetail" v-if="activeTab === 'workOrders' && showWorkOrders" :key="normalizedCustomerId" :customer-id="normalizedCustomerId" :customer-portal="customerAccountActor" initial-section="production" />
    <section class="grid-2">
      <DataPanel v-if="activeTab === 'workOrders' && showWorkOrders && overview.processing_orders?.length" title="历史托管加工工单（最近 100 单）" :rows="overview.processing_orders" empty="暂无加工工单">
        <table>
          <thead>
            <tr><th>工单号</th><th>产品</th><th>状态</th><th>投豆</th><th>产量</th></tr>
          </thead>
          <tbody>
            <tr v-for="row in overview.processing_orders || []" :key="row.work_order_no">
              <td>{{ row.work_order_no }}</td>
              <td>{{ row.product_name }}</td>
              <td>{{ businessLabel(row.status) }}</td>
              <td>{{ row.quantity_g || 0 }}</td>
              <td>{{ row.units || 0 }}</td>
            </tr>
          </tbody>
        </table>
      </DataPanel>

      <div v-if="activeTab === 'fees'" class="panel billing-workspace">
        <nav class="billing-tabs" aria-label="费用账务视图">
          <button type="button" :class="{ active: billingView === 'unbilled' }" @click="switchBillingView('unbilled')">未出账</button>
          <button type="button" :class="{ active: billingView === 'bills' }" @click="switchBillingView('bills')">已出账</button>
        </nav>

        <div v-if="billingView === 'unbilled'" class="billing-filters">
          <div class="billing-order-date" role="group" aria-label="订单日期">
            <span>订单日期</span>
            <div class="billing-period-picker">
              <button v-for="period in billingDateOptions" :key="period.value" type="button" :class="{ active: billingDateMode === period.value }" @click="setBillingPeriod(period.value)">{{ period.label }}</button>
            </div>
          </div>
          <template v-if="billingDateMode === 'custom'">
            <label><span>开始日期</span><input v-model="billingFilter.date_from" type="date" /></label>
            <label><span>结束日期</span><input v-model="billingFilter.date_to" type="date" /></label>
          </template>
          <label class="billing-fee-choice"><span>费用类型</span>
            <select v-model="billingFilter.fee_type">
              <option value="">全部费用类型</option>
              <option v-for="option in billingFilterOptions" :key="option.value" :value="option.value">{{ option.label || chargeTypeLabel(option.value) }}</option>
            </select>
          </label>
          <div class="billing-count" aria-live="polite">
            <span v-if="billingLoading">正在加载费用…</span>
            <span v-else-if="billingFeeTotal != null">共 {{ billingTotal }} 组<template v-if="canInternal('stock.write')">，履约出账可勾选 {{ billingSelectableTotal }} 项</template></span>
            <span v-else>共 {{ billingTotal }} 笔费用<template v-if="canInternal('stock.write')">，履约出账可勾选 {{ billingSelectableTotal }} 笔</template></span>
            <small>加工单按申请日，无关联订单的其他费用按费用发生日。</small>
          </div>
          <div v-if="showProcessingSubtotal && !billingLoading && billingTotal" class="billing-processing-subtotal">
            <span>待出账合计 <strong>¥{{ moneyFromCents(fulfillmentCents + processingCents) }}</strong></span>
            <span v-if="!financeOnly">履约费用 <strong>¥{{ moneyFromCents(fulfillmentCents) }}</strong></span>
            <span v-if="!financeOnly">加工费 <strong>¥{{ moneyFromCents(processingCents) }}</strong></span>
            <small>按筛选汇总，不含预计和待核价项</small>
            <small v-if="canBillProcessing">展开可改费，同一模板版本可合并出账</small>
          </div>
        </div>

        <BillingLineTable v-if="billingView === 'unbilled'" mode="unbilled" :lines="unbilledCharges" :loading="billingLoading"
          :charge-type-label="chargeTypeLabel" :can-bill="canBillProcessing" :finance-only="financeOnly" :customer-portal="customerAccountActor || isCustomerAccountMode(actor)"
          :selected="!financeOnly && canInternal('stock.write') ? selectedBillingSources : undefined"
          @select-order="toggleBillingRows" @preview-work="openWorkPreview" @edit-work="editWork"
          @open-order="openSalesOrderDrawer" @open-processing="openFulfillmentOrderDetail">
          <template v-if="!financeOnly && !billingLoading && billingFeeTotal" #totals>
            <div class="order-totals">
              <span>{{ showProcessingSubtotal ? '履约待出账' : '待出账合计' }} <strong>¥{{ moneyFromCents(fulfillmentCents) }}</strong></span>
              <span>{{ billingOrderTotal }} 笔订单 · {{ billingFeeTotal }} 项费用</span>
            </div>
          </template>
          <template v-if="!financeOnly && canInternal('stock.write')" #select-all>
            <input title="全选本页履约费用" type="checkbox" aria-label="全选当前页" :disabled="!unbilledCharges.some(isSelectableBillingRow)" :checked="billingPageSelection.checked" :indeterminate="billingPageSelection.indeterminate" @change="toggleBillingRows(unbilledCharges, $event.target.checked)" />
          </template>
          <template v-if="!financeOnly && canInternal('stock.write') || canBillProcessing" #select="{ line, orderNumber }">
            <input v-if="canBillProcessing && line.processing_items?.length" type="checkbox" :aria-label="'合并加工出账 ' + line.source_no"
              :checked="processingWorks(line).every(work=>selectedWorks.has(work.id))" @change="toggleProcessing(line,$event.target.checked)" />
            <input v-else-if="!financeOnly && canInternal('stock.write')" type="checkbox" :aria-label="orderNumber ? '选择 ' + orderNumber + ' ' + chargeTypeLabel(line.charge_type) + (line.charge_type === 'shipping' ? ' ' + line.source_no : '') : '选择' + (line.source_no || line.description || line.id)" :checked="selectedBillingSources.has(String(line.id))" :disabled="!isSelectableBillingRow(line)" @change="toggleBillingRows([line], $event.target.checked)" />
          </template>
        </BillingLineTable>
        <div v-if="billingView === 'unbilled' && !financeOnly && canInternal('stock.write') && (billingSelectableTotal || selectedBillingSources.size)" class="order-selection">
          <span aria-live="polite">已选 {{ billingSelection.orders }} 笔订单 · {{ selectedBillingSources.size }} 项费用</span>
          <div>
            <span aria-live="polite">本次出账 <strong>¥{{ moneyFromCents(billingSelection.cents) }}</strong></span>
            <button type="button" class="primary" :disabled="!selectedBillingSources.size || billingPreviewLoading" @click="openBillingPreview">预览所选账单</button>
          </div>
        </div>

        <ProcessingBillEditor v-if="workEditor && canBillProcessing && billingView === 'unbilled'"
          :key="normalizedCustomerId" :customer-id="normalizedCustomerId" :customer-name="overview.customer_name"
          :works="workEditor.works" :editing="workEditor.editing" @close="workEditor = null"
          @saved="refreshWorkFees" @issued="showIssuedWork" />
        <ProcessingIssuedBills v-if="billingView === 'bills' && canViewIssuedWork" :key="normalizedCustomerId + '-' + issuedGeneration"
          :customer-id="normalizedCustomerId" :actor="actor" :customer-portal="customerAccountActor" @changed="refreshIssuedSummary" />
        <h3 v-if="!financeOnly && billingView === 'bills' && canViewIssuedWork">履约结算单</h3>
        <div v-if="!financeOnly && billingView === 'bills'" class="billing-filters">
          <label><span>账单状态</span>
            <select v-model="billStatusFilter" @change="sortBillList">
              <option value="all">有效账单</option><option value="unpaid">尚有未收</option><option value="paid">已收清</option>
              <option v-if="showBillHistory" value="merged">已合并原单</option>
            </select>
          </label>
          <label><span>最新订单日期</span>
            <select v-model="billListSort" aria-label="最新订单日期排序" @change="sortBillList">
              <option value="desc">倒序（从新到旧）</option><option value="asc">正序（从旧到新）</option>
            </select>
          </label>
          <span class="muted" aria-live="polite">{{ billingLoading ? '正在加载账单…' : `共 ${billTotal} 张账单` }}</span>
          <div v-if="canSelectIssuedBills" class="bill-merge-tools">
            <span v-if="mergeSelection.size" aria-live="polite">已选 {{ mergeSelection.size }} 张 · 未收 <strong>¥{{ moneyFromCents(mergeDueCents) }}</strong></span>
            <span v-else class="muted">勾选 2 至 50 张未收清账单</span>
            <button class="primary" type="button" :disabled="mergeSelection.size < 2 || mergeBusy" @click="previewBillMerge">{{ mergePreviewing ? '核对中…' : '合并账单' }}</button>
          </div>
        </div>
        <div v-if="!financeOnly && billingView === 'bills'" class="table-scroll issued-list">
          <table class="billing-table" :class="{ 'select-issued': canSelectIssuedBills }"><thead><tr>
            <th>
              <label v-if="canSelectIssuedBills" class="issued-check">
                <input type="checkbox" aria-label="全选本页可合并账单" :disabled="mergeBusy || !mergePage.rows.length"
                  :checked="mergePage.checked" :indeterminate="mergePage.indeterminate" @change="toggleMergeBills(mergePage.rows, $event)" />
                <span class="issued-header">账单号</span><span class="issued-mobile">全选本页可合并账单</span>
              </label>
              <template v-else>账单号</template>
            </th><th>出账日期</th><th>费用期间</th><th>出账金额</th><th>已收</th><th>未收</th><th>状态</th><th>操作</th>
          </tr></thead>
            <tbody><tr v-for="bill in issuedBills" :key="bill.batch_id" :class="{ 'issued-picked': mergeSelection.has(bill.batch_id) }" @dblclick="openIssuedBill(bill.batch_id)">
              <td data-label="账单号" :title="bill.settlement_no">
                <label v-if="canSelectIssuedBills" class="issued-check" @dblclick.stop>
                  <input type="checkbox" :aria-label="'选择账单 ' + bill.settlement_no" :disabled="mergeBusy || !canMergeBill(bill)"
                    :checked="mergeSelection.has(bill.batch_id)" @change="toggleMergeBills([bill], $event)" />
                  <span>{{ bill.settlement_no }}</span>
                </label>
                <template v-else>{{ bill.settlement_no }}</template>
              </td>
              <td data-label="出账日期">{{ bill.issued_at || '—' }}</td>
              <td data-label="费用期间">{{ bill.period_from }} 至 {{ bill.period_to }}</td>
              <td data-label="出账金额">
                {{ moneyFromCents(bill.total_amount_cents) }}
                <small v-if="bill.adjustment_cents > 0" class="bill-credit">已冲减 ¥{{ moneyFromCents(bill.adjustment_cents) }}</small>
              </td>
              <td data-label="已收">{{ moneyFromCents(bill.current_received_cents) }}</td>
              <td data-label="未收">{{ isMergedSource(bill) ? '—' : moneyFromCents(bill.current_due_amount_cents) }}</td>
              <td data-label="状态">{{ isMergedSource(bill) ? '已合并' : bill.current_due_amount_cents > 0 ? '未收清' : '已收清' }}</td>
              <td data-label="操作"><div class="issued-actions">
                <button v-if="bill.merged_into_id" class="link-button" type="button" :title="bill.merged_into_no" @click="openIssuedBill(bill.merged_into_id)">查看新单</button>
                <button class="link-button" type="button" @click="openIssuedBill(bill.batch_id)">费用明细</button>
                <button v-if="canInternal('stock.write') && billPaymentAction(bill)" class="link-button" type="button" :disabled="billPaymentLoading || billPaymentNeedsRefresh" @click="requestBillPayment(bill)">{{ billPaymentAction(bill) === 'pay' ? '标记已收清' : '撤销收款' }}</button>
                <button v-if="canInternal('stock.write') && bill.payment_reversible && billPaymentAction(bill)==='pay'" class="link-button" type="button" :disabled="billPaymentLoading || billPaymentNeedsRefresh" @click="requestBillPayment(bill,'reverse')">撤销最近收款</button>
              </div></td>
            </tr><tr v-if="!billingLoading && !issuedBills.length"><td colspan="8" class="muted">暂无已出账的履约结算单</td></tr></tbody>
          </table>
        </div>

        <div v-if="billingView === 'unbilled'" class="billing-pagination"><span>第 {{ billingPage }} 页 / {{ Math.max(1, Math.ceil(billingTotal / billingLimit)) }} 页</span><button class="secondary" :disabled="billingLoading || billingPage <= 1" @click="loadBillingWorkspace(billingPage - 1)">上一页</button><button class="secondary" :disabled="billingLoading || billingPage * billingLimit >= billingTotal" @click="loadBillingWorkspace(billingPage + 1)">下一页</button></div>
        <div v-if="!financeOnly && billingView === 'bills'" class="billing-pagination"><span>第 {{ billPage }} 页 / {{ Math.max(1, Math.ceil(billTotal / billingLimit)) }} 页</span><button class="secondary" :disabled="billingLoading || billPage <= 1" @click="loadBillingWorkspace(billPage - 1)">上一页</button><button class="secondary" :disabled="billingLoading || billPage * billingLimit >= billTotal" @click="loadBillingWorkspace(billPage + 1)">下一页</button></div>

        <div v-if="billingPreview" ref="billingPreviewPanel" class="billing-preview" tabindex="-1">
          <div class="panel-head">
            <div>
              <h4>确认出账</h4>
              <p>{{ billingPreview.customer_name }} · {{ billingPreview.period_from }} 至 {{ billingPreview.period_to }} · {{ billingPreviewOrders }} 笔订单 · {{ billingPreview.lines?.length ?? billingPreview.fee_items }} 项费用</p>
            </div>
            <strong>合计 ¥{{ moneyFromCents(billingPreview.total_amount_cents) }}</strong>
          </div>
          <div class="billing-category-totals"><span v-for="item in billingPreviewCategories" :key="item.type">{{ chargeTypeLabel(item.type) }}：¥{{ moneyFromCents(item.amount_cents) }}</span></div>
          <BillingLineTable mode="preview" :lines="billingPreview.lines" :charge-type-label="chargeTypeLabel" />
          <div class="head-actions"><button class="secondary" type="button" :disabled="billingExportLoading" @click="exportBillingPreview">{{ billingExportLoading ? '导出中…' : '导出预览 Excel' }}</button><button class="secondary" type="button" :disabled="billingIssueLoading" @click="billingPreview = null">取消</button><button class="primary" type="button" :disabled="billingIssueLoading" @click="confirmBillingIssue">{{ billingIssueLoading ? '出账中…' : '确认出账' }}</button></div>
        </div>
      </div>
    </section>

    <section v-if="normalizedCustomerId && ['orders', 'dispatch'].includes(activeTab)" class="panel fulfillment-orders-panel">
      <div class="panel-head">
        <div>
          <h3>{{ activeTab === 'dispatch' ? '代发工作队列' : '履约客户订单' }}</h3>
          <p>{{ activeTab === 'dispatch' ? '与订单共用同一份数据，点击订单查看收件信息、费用和发货进度。' : '商品下单、留厂补购与代发订单统一查看。' }}</p>
        </div>
        <div class="head-actions">
          <span class="muted">共 {{ fulfillmentOrdersSummary.orders || 0 }} 单</span>
          <button v-if="customerAccountActor && activeTab === 'orders'" class="secondary" type="button" :disabled="selectedSalesOrders.length < 2 || selectedSalesOrders.length > 100" @click="openCombinedSalesOrder">合并销售单（{{ selectedSalesOrders.length }}）</button>
          <button v-if="customerAccountActor && selectedSalesOrders.length && activeTab === 'orders'" class="secondary" type="button" @click="selectedSalesOrders = []">清空已选</button>
          <button class="secondary" type="button" @click="loadFulfillmentOrders(fulfillmentOrdersPage)" :disabled="fulfillmentOrdersLoading || !normalizedCustomerId">
            刷新
          </button>
        </div>
      </div>

      <ProcessingParcelShipment v-if="parcelOrder && activeTab === 'dispatch' && canInternal('stock.write')" :key="parcelOrder.id" :customer-id="normalizedCustomerId" :order="parcelOrder" @close="parcelOrder=null" @shipped="loadFulfillmentOrders(fulfillmentOrdersPage)" />
      <div class="order-filters"><div class="queue-tabs"><button v-for="filter in orderFilters" :key="filter.key" :class="{active: orderQueue === filter.key}" @click="setOrderQueue(filter.key)">{{ filter.label }}</button></div><form class="order-search" @submit.prevent="loadFulfillmentOrders(1)"><input v-model="orderSearch" placeholder="订单号、客户或运单" aria-label="搜索履约订单" /><button class="secondary" type="submit">搜索</button></form></div>
      <div class="table-wrap">
        <table class="fulfillment-orders-table">
          <thead><tr><th v-if="customerAccountActor && activeTab === 'orders'">选择</th><th>订单</th><th>交付信息</th><th class="amount-column">应收金额</th><th>收款</th><th>履约进度</th><th>操作</th></tr></thead>
          <tbody>
            <template v-for="{ row, payment } in orderRows" :key="row.id">
            <tr :class="[payment.rowClass, 'expandable-order', { 'inline-open': inlineDetail.id === Number(row.id) }]" @click="handleInlineRowClick(row, $event)">
              <td v-if="customerAccountActor && activeTab === 'orders'"><input type="checkbox" :aria-label="`选择订单 ${row.order_no}`" :disabled="row.is_void" :checked="selectedSalesOrders.includes(Number(row.id))" @change="toggleSalesOrder(row, $event.target.checked)" /></td>
              <td>
                <div class="order-number-cell">
                  <button class="inline-toggle" type="button" :aria-expanded="inlineDetail.id === Number(row.id)" :aria-controls="`inline-order-${row.id}`" :aria-label="`${inlineDetail.id === Number(row.id) ? '收起' : '展开'}订单 ${row.order_no} 极简详情`" @click.stop="inlineOrders.toggle(row.id)">{{ inlineDetail.id === Number(row.id) ? '▾' : '▸' }}</button>
                  <button class="order-link" type="button" :aria-expanded="inlineDetail.id === Number(row.id)" :aria-controls="`inline-order-${row.id}`" @click.stop="inlineOrders.toggle(row.id)">{{ row.order_no }}</button>
                </div>
                <div class="cell-meta">{{ businessLabel(row.fulfillment_mode || (row.delivery_mode === 'customer_stock' ? row.delivery_mode : row.portal_service_code) || row.order_type) }} · {{ row.order_date || '-' }}</div>
              </td>
              <td><div v-if="isCustomerStockOrder(row)" class="cell-meta">留厂库存 · 无需发货</div><div v-else class="stacked-text receiver-cell"><strong>{{ row.receiver_name || '待补收件人' }} <span>{{ row.receiver_phone || '' }}</span></strong><span class="receiver-address" :title="row.receiver_address">{{ row.ship_tracking_no || row.receiver_address || '待补收件信息' }}</span></div></td>
              <td class="amount-column"><strong>{{ payment.amount ? '¥ ' + payment.amount : '—' }}</strong></td>
              <td>
                <span class="order-status-label" :class="{'status-unpaid': payment.rowClass === 'order-row-unpaid'}">{{ payment.label }}</span>
                <div v-if="payment.note" class="cell-meta">{{ payment.note }}</div>
              </td>
              <td><span class="order-status-label" :class="{'status-complete': isCustomerStockOrder(row) ? row.delivery_status === 'received' : isShipped(row)}">{{ row.ship_status === '部分发货' ? row.ship_status : orderProgressLabel(row) }}</span><div class="cell-meta">{{ row.confirmation_status && row.confirmation_status !== 'accepted' ? orderConfirmationLabel(row.confirmation_status) : '' }}</div></td>
              <td><div class="actions-inline compact-order-actions"><button class="link-button" type="button" @click="openFulfillmentOrderDetail(row)">详情</button><button class="link-button" type="button" @click="openSalesOrderDrawer(row)">销售单</button><button v-if="activeTab === 'dispatch' && canInternal('stock.write') && !row.is_void && (row.fulfillment_mode === 'stock' || row.portal_service_code === 'direct_ship')" class="link-button" type="button" @click="parcelOrder=row">登记包裹实发</button><button v-if="!customerAccountActor && !isCustomerStockOrder(row)" class="link-button" type="button" @click="openDeliveryNoteDrawer(row)" :disabled="!isShipped(row)">出库单</button></div></td>
            </tr>
            <tr v-if="inlineDetail.id === Number(row.id)" class="inline-detail-row">
              <td :colspan="customerAccountActor && activeTab === 'orders' ? 7 : 6">
                <OrderInlineDetail :row="row" :state="inlineDetail" :customer-view="customerAccountActor || isCustomerAccountMode(actor)" @retry="inlineOrders.retry()" />
              </td>
            </tr>
            </template>
            <tr v-if="!fulfillmentOrders.length"><td colspan="6" class="muted empty-row">{{ fulfillmentOrdersLoading ? '加载中...' : '暂无履约订单' }}</td></tr>
          </tbody>
        </table>
      </div>

      <PaginationControls
        :page="fulfillmentOrdersPage"
        :page-size="fulfillmentOrdersLimit"
        :total="Number(fulfillmentOrdersSummary.orders || 0)"
        :disabled="fulfillmentOrdersLoading"
        @change="handleFulfillmentOrdersPagination"
      />
    </section>

    <div v-if="settingsDrawerOpen" class="fulfillment-settings-mask" @click.self="settingsDrawerOpen = false" @keydown.esc="settingsDrawerOpen = false"><aside ref="settingsDrawerElement" tabindex="-1" class="fulfillment-settings-drawer" role="dialog" aria-modal="true" aria-label="客户履约设置"><div class="drawer-head"><div><p>{{ overview.customer_name || selectedCustomerLabel }}</p><h3>履约设置</h3></div><button class="secondary" @click="settingsDrawerOpen = false" aria-label="关闭履约设置"><IconX :size="18" /></button></div><p class="settings-intro">多数客户跟随默认，特殊约定只修改例外项。仓库和商品授权按客户单独管理。</p><div class="settings-switch"><button :class="{active: !editingDefaults}" @click="editingDefaults = false">此客户配置</button><button v-if="canInternal('settings.write')" :class="{active: editingDefaults}" @click="editingDefaults = true">共享默认配置</button></div><CustomerFulfillmentSettings v-if="!editingDefaults" :key="normalizedCustomerId" :customer-id="normalizedCustomerId" embedded @settings-changed="handleSettingsChanged" /><FulfillmentDefaultsEditor v-else @saved="reloadAfterFulfillmentSave" /><button class="text-link" @click="openCapabilitySettings">前往客户能力与价格授权</button></aside></div>

    <div v-if="orderDetailDrawerOpen" class="order-detail-drawer-mask" @click.self="closeOrderDetailDrawer">
      <aside class="order-detail-drawer" aria-label="履约订单详情">
        <div class="drawer-head">
          <div>
            <h3>{{ activeOrderSummary?.order_no || '订单详情' }}</h3>
            <p>{{ activeOrderSummary?.customer || '-' }} · {{ activeOrderSummary?.order_date || '-' }}</p>
          </div>
          <button class="secondary" type="button" @click="closeOrderDetailDrawer">关闭</button>
        </div>

        <div v-if="orderDetailError" class="error">{{ orderDetailError }}</div>

        <div v-if="activeOrderSummary" class="drawer-body">
          <ProcessingOrderSources v-if="showWorkOrders" :customer-id="normalizedCustomerId" :order-id="Number(activeOrderSummary.id)" :customer-portal="customerAccountActor" @open-request="openOrderProcessing" />
          <OrderConfirmationPanel :read-only="customerAccountActor && !canCustomerSubmit" :customer-portal="customerAccountActor" :portal-service="activeOrderSummary.portal_service_code || 'product_order'" :order-id="Number(activeOrderSummary.id)" :customer-id="Number(customerId)" @updated="refreshConfirmationOrder" />
          <section v-if="!isCustomerStockOrder(activeOrderDetail || activeOrderSummary)" class="drawer-section">
            <h4>收件与快递</h4>
            <div class="detail-grid">
              <span>收件人：{{ activeOrderSummary.receiver_name || '-' }}</span>
              <span>电话：{{ activeOrderSummary.receiver_phone || '-' }}</span>
              <span class="wide-item">地址：{{ activeOrderSummary.receiver_address || '-' }}</span>
              <span>寄件人：{{ activeOrderSummary.sender_label || activeOrderSummary.sender_name || '-' }}</span>
              <span v-if="!orderShowsPackages">运单号：{{ activeOrderSummary.ship_tracking_no || '-' }}</span>
            </div>
            <FulfillmentOrderPackages v-if="orderShowsPackages" :customer-id="normalizedCustomerId" :order-id="Number(activeOrderSummary.id)" :customer-portal="customerAccountActor" :tracking-no="activeOrderSummary.ship_tracking_no" />
          </section>

          <section class="drawer-section">
            <h4>订单状态</h4>
            <div class="detail-grid">
              <span>收款：{{ activePayment.label }}<span v-if="activePayment.note">（{{ activePayment.note }}）</span></span>
              <span v-if="!isCustomerStockOrder(activeOrderDetail || activeOrderSummary)">发货：{{ activeOrderSummary.ship_status || '-' }}</span>
              <span>履约：{{ orderProgressLabel({ ...activeOrderSummary, ...activeOrderDetail }) }}</span>
              <span>发票：{{ activeOrderSummary.invoice_status || '-' }}</span>
              <span v-if="activeOrderDetail?.delivery_mode === 'customer_stock' || activeOrderSummary.delivery_mode === 'customer_stock'" class="wide-item delivery-warehouse">交付：购货留厂 · {{ deliveryWarehouseLabel }} · {{ customerStockProgressLabel({ ...activeOrderSummary, ...activeOrderDetail }) }} · 无需发货</span>
              <span v-if="activeOrderDetail?.fulfillment_mode || activeOrderSummary.fulfillment_mode">代发场景：{{ (activeOrderDetail?.fulfillment_mode || activeOrderSummary.fulfillment_mode) === 'stock' ? '库存代发（已购货款不重复收取）' : '无库存代发' }}</span>
            </div>
          </section>

          <section class="drawer-section">
            <h4>订单费用</h4>
            <div class="detail-grid">
              <span>商品金额：{{ activeOrderDetail?.total_amount || activeOrderSummary.total_amount || '0.00' }}</span>
              <span>{{activeOrderDetail?.freight?freightLabel(activeOrderDetail.freight):`运费：${activeOrderDetail?.shipping_amount || activeOrderSummary.shipping_amount || '0.00'}`}}</span><span v-if="activeOrderDetail?.freight?.service_fee_cents">代发服务费：¥{{(activeOrderDetail.freight.service_fee_cents/100).toFixed(2)}}（另见账单）</span>
              <span>优惠：{{ activeOrderDetail?.discount_amount || activeOrderSummary.discount_amount || '0.00' }}</span>
              <span>应收：{{ activePayment.amount || '—' }}</span>
            </div>
            <PurchaseProcessingTotals v-if="canSeeProcessingBills" :totals="savedProcessingTotals(activeOrderDetail)" />
            <FulfillmentFeeAdjustment v-if="canInternal('customers.write') && activeOrderSummary.portal_service_code === 'direct_ship'" :customer-id="Number(customerId)" :order-id="Number(activeOrderSummary.id)" @saved="refreshConfirmationOrder" />
          </section>

          <section class="drawer-section">
            <h4>订单信息</h4>
            <div class="detail-grid">
              <span>类型：{{ activeOrderSummary.order_type || '-' }}</span>
              <span>来源：{{ businessLabel(activeOrderSummary.portal_service_code) }}</span>
              <span>负责人：{{ activeOrderSummary.responsible_name || '-' }}</span>
              <span>录入：{{ activeOrderSummary.created_by_employee || '-' }}</span>
              <span class="wide-item">备注：{{ activeOrderDetail?.notes || activeOrderSummary.notes || '-' }}</span>
            </div>
          </section>

          <section class="drawer-section">
            <div class="drawer-actions">
              <OrderDetailsCopyButton :customer-portal="customerAccountActor" :order-id="activeOrderSummary.id" :customer-id="customerId" />
              <OrderResolutionButton v-if="!customerAccountActor" :order-id="Number(activeOrderSummary.id)" @changed="loadAll" />
              <button class="secondary" type="button" @click="openSalesOrderDrawer(activeOrderSummary)">销售单</button>
              <button v-if="!customerAccountActor && !isCustomerStockOrder(activeOrderDetail || activeOrderSummary)" class="secondary" type="button" @click="openDeliveryNoteDrawer(activeOrderSummary)" :disabled="!isShipped(activeOrderSummary)">出库单</button>
            </div>
          </section>

          <section class="drawer-section">
            <h4>商品明细</h4>
            <div v-if="orderDetailLoading" class="muted">订单明细加载中...</div>
            <div v-else-if="!activeOrderDetail?.items?.length" class="muted">暂无商品明细</div>
            <div v-else class="table-wrap drawer-table-wrap">
              <table class="drawer-table">
                <thead>
                  <tr><th>商品</th><th>规格</th><th>数量</th><th>单价</th><th>小计</th><th>备注</th></tr>
                </thead>
                <tbody>
                  <tr v-for="(item, idx) in activeOrderDetail?.items || []" :key="`${activeOrderSummary.id}-${idx}`">
                    <td>{{ item.product_name || item.product || '-' }}<OrderItemWeights :item="item" />
                      <PurchaseProcessingLine v-if="item.purchase_processing_status" :line="item.purchase_processing_status" :show-fees="canSeeProcessingBills" />
                    </td>
                    <td>{{ item.spec || '-' }}</td>
                    <td>{{ item.qty || '-' }}{{ item.unit || '' }}</td>
                    <td>{{ item.unit_price || '-' }}</td>
                    <td>{{ item.line_total || '-' }}</td>
                    <td>{{ item.note || '-' }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </section>
        </div>
      </aside>
    </div>

    <div v-if="activeBill" class="sales-order-drawer-mask billing-bill-mask" @click.self="closeIssuedBill">
      <aside :key="activeBill.batch_id" class="sales-order-drawer billing-bill-drawer" aria-label="已出账费用明细">
        <header class="panel-head">
          <div>
            <h3>{{ mergePreview ? '合并账单预览' : activeBill.settlement_no }}</h3>
            <p>{{ activeBill.customer_name }} · {{ activeBill.period_from }} 至 {{ activeBill.period_to }}</p>
          </div>
          <button class="secondary" type="button" :disabled="mergeSaving" @click="closeIssuedBill">{{ mergePreview ? '取消' : '关闭' }}</button>
        </header>
        <div class="billing-bill-summary">
          <span>原出账 ¥{{ moneyFromCents(activeBill.total_amount_cents) }}</span>
          <span v-if="activeBill.adjustment_cents > 0" class="bill-credit">已冲减 ¥{{ moneyFromCents(activeBill.adjustment_cents) }}</span>
          <span v-else-if="activeBill.adjustment_cents < 0">订单处理调整 ¥{{ moneyFromCents(-activeBill.adjustment_cents) }}</span>
          <span>{{ isMergedSource(activeBill) ? '合并时已收' : '已收' }} ¥{{ moneyFromCents(activeBill.current_received_cents) }}</span>
          <strong>{{ isMergedSource(activeBill) ? '合并时未收' : '未收' }} ¥{{ moneyFromCents(activeBill.current_due_amount_cents) }}</strong>
          <small v-if="!mergePreview">出账时间 {{ activeBill.issued_at || '未记录' }}</small>
        </div>
        <p v-if="isMergedSource(activeBill)" class="bill-note">
          原账单已合并，仅供核对。收款及导出请查看
          <button v-if="activeBill.merged_into_id" type="button" class="link-button" @click="openIssuedBill(activeBill.merged_into_id)">{{ activeBill.merged_into_no || '新账单' }}</button>
        </p>
        <details v-if="showBillHistory && activeBill.merged_bills?.length" class="bill-merge-sources" :open="mergePreview">
          <summary>来源账单（{{ activeBill.merged_bills.length }} 张）</summary>
          <div class="merge-source-list">
            <div v-for="source in activeBill.merged_bills" :key="source.batch_id">
              <strong>{{ source.settlement_no }}</strong>
              <span>原出账 ¥{{ moneyFromCents(source.total_amount_cents) }}</span>
              <span v-if="source.adjustment_cents < 0">调整 ¥{{ moneyFromCents(-source.adjustment_cents) }}</span>
              <span v-else>冲减 ¥{{ moneyFromCents(source.adjustment_cents) }}</span>
              <span>合并时已收 ¥{{ moneyFromCents(source.current_received_cents) }}</span>
              <span>合并时未收 ¥{{ moneyFromCents(source.current_due_amount_cents) }}</span>
            </div>
          </div>
        </details>
        <details v-if="activeBill.receipts?.length"><summary>本账单逐笔收款</summary><p v-for="receipt in activeBill.receipts" :key="receipt.receipt_no">{{ receipt.receipt_no }} · 到账 {{ receipt.receipt_date || '未记录' }} · ¥{{ moneyFromCents(receipt.amount_cents) }}{{ receipt.reversed ? ' · 已撤销' : '' }}</p></details>
        <div class="bill-tools">
          <div class="billing-period-picker" role="group" aria-label="费用明细订单日期排序">
            <span>订单日期</span>
            <button v-for="(label, sort) in { asc: '正序', desc: '倒序' }" :key="sort" type="button"
              :aria-pressed="billDetailSort === sort" :class="{active: billDetailSort === sort}"
              :title="sort === 'asc' ? '从旧到新' : '从新到旧'" :disabled="billSettingsSaving"
              @click="sortBillDetails(sort)">{{ label }}</button>
            <span class="muted">共 {{ billLines.length }} 笔</span>
          </div>
          <div v-if="!mergePreview && !isMergedSource(activeBill)" class="head-actions">
            <button v-if="canInternal('stock.write') && billPaymentAction(activeBill)" class="primary" type="button" :disabled="billPaymentLoading || billPaymentNeedsRefresh" @click="requestBillPayment(activeBill)">{{ billPaymentLoading ? '处理中…' : billPaymentAction(activeBill) === 'pay' ? '标记已收清' : '撤销收款' }}</button>
            <button v-if="canInternal('stock.write') && activeBill.payment_reversible && billPaymentAction(activeBill)==='pay'" class="secondary" type="button" :disabled="billPaymentLoading || billPaymentNeedsRefresh" @click="requestBillPayment(activeBill,'reverse')">撤销最近收款</button>
            <button class="secondary" type="button" :disabled="billingExportLoading" @click="downloadBillFile('xlsx')">导出费用 Excel</button>
            <button class="secondary" type="button" :disabled="billPdfLoading" @click="downloadBillFile('pdf')">{{ billPdfLoading ? '生成中…' : '下载费用 PDF' }}</button>
            <button class="secondary" type="button" :disabled="billPdfLoading" @click="downloadBillFile('png')">下载分享图片</button>
          </div>
        </div>
        <p v-if="billExportError" class="error" role="alert">{{ billExportError }}</p>
        <p v-if="billPaymentError" class="error" role="alert">{{ billPaymentError }}</p>
        <p v-if="billPaymentNotice" class="ok" role="status">{{ billPaymentNotice }}</p>
        <p v-if="canInternal('stock.write') && activeBill.status === 'paid' && !activeBill.payment_reversible" class="muted">{{ activeBill.payment_reversal_reason || '该账单没有可撤销的收款记录，请核对历史收款。' }}</p>
        <BillingLineTable mode="issued" :lines="billLines" :show-bill-source="showBillHistory" :merged-source="isMergedSource(activeBill)" :charge-type-label="chargeTypeLabel" @open-order="openSalesOrderDrawer" />
        <footer v-if="mergePreview" class="merge-confirm">
          <div>
            <strong>将生成 1 张正式账单，未收 ¥{{ moneyFromCents(activeBill.current_due_amount_cents) }}</strong>
            <p>保留原账单的已收和冲减记录。合并后原账单仅供查看，不能单独收款或撤销收款。</p>
            <p v-if="mergeError" role="alert" class="error">{{ mergeError }}</p>
          </div>
          <button type="button" class="primary" :disabled="!canSelectIssuedBills || !mergeRequest || mergeSaving" @click="confirmBillMerge">{{ mergeSaving ? '合并中…' : '确认合并' }}</button>
        </footer>
        <p v-else-if="!isMergedSource(activeBill)" class="bill-note">无关联订单的费用按费用发生日排序，历史账单沿用出账时记录的日期。导出顺序与上表一致。</p>
        <section v-if="canEditBillSeal" class="bill-pdf-settings">
          <h4>A4 账单预览与公章</h4>
          <p v-if="billSettingsError" class="error" role="alert">{{ billSettingsError }}</p>
          <template v-else-if="!billSettingsLoading">
            <p v-if="billPDFSettings.layout_notice" class="bill-layout-notice" role="status">{{ billPDFSettings.layout_notice }}</p>
            <div class="billing-filters">
              <label><span>系统公章</span>
                <select v-model.number="billPDFSettings.seal_asset_id" :disabled="billSettingsSaving || !billPDFPages.length" @change="onBillingSealChanged">
                  <option :value="0">不加盖公章</option>
                  <option v-for="seal in billSeals" :key="seal.id" :value="Number(seal.id)">{{ seal.filename || `公章 ${seal.id}` }}</option>
                </select>
              </label>
              <button class="secondary" type="button" :disabled="billSettingsSaving || !billPDFPages.length" @click="saveBillingPDFSettings">保存公章设置</button>
              <span class="muted">PDF 和分享图片使用已保存的公章设置。</span>
            </div>
            <p v-if="billSettingsSaveError" class="error" role="alert">{{ billSettingsSaveError }}</p>
            <div v-if="billPDFSettings.seal_asset_id && billPDFPages.length" class="billing-seal-pages" aria-label="选择盖章页">
              <label v-for="page in billPDFPages" :key="page.pageNumber"><input type="checkbox" :disabled="billSettingsSaving" :checked="hasBillingSealPage(page.pageNumber)" @change="toggleBillingSealPage(page,$event.target.checked)" />第 {{ page.pageNumber }} 页</label>
            </div>
            <PDFStampPreview :key="`bill-pdf-${activeBill.batch_id}-${billDetailSort}-${activeBill.payment_revision}`"
              :pdf-url="customerBillExportURL(normalizedCustomerId, activeBill.batch_id, 'pdf', { orderDateSort: billDetailSort, unstamped: true })"
              :placements="billPDFSettings.placements || []" :seal-url="selectedBillSeal?.url || ''" seal-label="公章"
              :editable="Boolean(selectedBillSeal) && !billSettingsSaving" @loaded="onBillPDFLoaded"
              @placement-change="updateBillPDFPlacement" @placement-commit="saveBillingPDFSettings" />
          </template>
          <p v-else class="muted" role="status">正在加载公章设置…</p>
        </section>
      </aside>
    </div>

    <div v-if="billPaymentPrompt" class="bill-payment-mask" @click.self="billPaymentPrompt = null" @keydown.esc="billPaymentPrompt = null">
      <form ref="billPaymentDialogElement" tabindex="-1" class="panel bill-payment-dialog" role="dialog" aria-modal="true" aria-label="确认账单收款" @submit.prevent="confirmBillPayment">
        <h3>确认账单收款</h3><p>{{ billPaymentPrompt.settlement_no }} · 当前待收 ¥{{ moneyFromCents(billPaymentPrompt.current_due_amount_cents) }}</p>
        <div><label><input v-model="billPaymentMode" type="radio" value="full" /> 收清全部待收</label> <label><input v-model="billPaymentMode" type="radio" value="partial" /> 按明细登记部分收款</label></div>
        <div v-if="billPaymentMode==='partial'"><p>请明确填写每条账单明细本次收款金额，未填写的明细不分配。</p><label v-for="line in billPaymentPrompt.lines || []" :key="line.id"><span>{{ line.description || line.source_no || '费用' }} · 待收 ¥{{ moneyFromCents(line.due_cents) }}</span><input v-model="billPaymentAllocation[line.id]" type="number" min="0" step="0.01" /></label><p v-if="billPartialSummary">本次收款合计 ¥{{ moneyFromCents(billPartialSummary.actual_cents) }}</p></div>
        <p v-if="billPaymentPromptError" role="alert" class="error">{{ billPaymentPromptError }}</p>
        <label><span>实际收款方式</span><select v-model="billPaymentMethod" required><option value="">请选择收款方式</option><option v-for="method in orderReceiptMethodOptions" :key="method" :value="method">{{ method }}</option></select></label>
        <label><span>实际到账日期</span><input v-model="billPaymentDate" type="date" required /></label>
        <div class="head-actions"><button class="secondary" type="button" @click="billPaymentPrompt = null">取消</button><button class="primary" type="submit" :disabled="!billPaymentMethod || !billPaymentDate || billPaymentLoading">确认收款</button></div>
      </form>
    </div>

    <div v-if="salesOrderDrawerOpen" class="sales-order-drawer-mask" @click.self="closeSalesOrderDrawer">
      <aside class="sales-order-drawer" aria-label="销售单">
        <SalesOrderView :order-id="activeSalesOrderID" :order-ids="activeSalesOrderIDs" :customer-mode="customerAccountActor" :customer-id="customerId" embedded @close="closeSalesOrderDrawer" />
      </aside>
    </div>

    <div v-if="deliveryNoteDrawerOpen" class="delivery-note-drawer-mask" @click.self="closeDeliveryNoteDrawer">
      <aside class="delivery-note-drawer" aria-label="出库单">
        <DeliveryNoteView :order-id="activeDeliveryNoteID" embedded @close="closeDeliveryNoteDrawer" />
      </aside>
    </div>
  </div>
</template>

<script setup>
import ProcessingParcelShipment from '../components/ProcessingParcelShipment.vue'
import ProcessingCharges from '../components/ProcessingCharges.vue'
import ProcessingHistory from '../components/ProcessingHistory.vue'
import ProcessingTypeOrderForm from '../components/ProcessingTypeOrderForm.vue'
import ProcessingBillEditor from '../components/ProcessingBillEditor.vue'
import ProcessingIssuedBills from '../components/ProcessingIssuedBills.vue'
import { processingWorks } from '../lib/processing-fee-groups.js'
import { fulfillmentDefaultFields } from '../lib/fulfillment-settings.js'
import BillingLineTable from '../components/BillingLineTable.vue'
import { billingSelectionTotals, isSelectableBillingRow, moneyFromCents } from '../lib/customer-billing.js'
import { IconBook, IconRefresh, IconSettings, IconUsers, IconX } from '@tabler/icons-vue'
import FulfillmentOperationsOverview from '../components/FulfillmentOperationsOverview.vue'
import FulfillmentInventory from '../components/FulfillmentInventory.vue'
import CustomerFulfillmentSettings from '../components/CustomerFulfillmentSettings.vue'
import FulfillmentDefaultsEditor from '../components/FulfillmentDefaultsEditor.vue'
import { useDialogFocus } from '../lib/dialog-focus.js'
import ProcessingOrderSources from '../components/ProcessingOrderSources.vue'
import FulfillmentOrderPackages from '../components/FulfillmentOrderPackages.vue'
import { apiFetch, apiGet, appURL } from '../api/client'

import { fulfillmentModuleTabs, fulfillmentBusinessLabel as businessLabel } from '../lib/fulfillment-operations.js'
import { settlementChargeOptions as buildSettlementChargeOptions, settlementPeriodRange } from '../lib/customer-settlement.js'
import { billPaymentAction, canMergeBill, isMergedSource, billingPartialAllocation, customerOrderPayment, pageSelectionState, togglePageSelection } from '../lib/customer-billing.js'
import PDFStampPreview from '../components/PDFStampPreview.vue'
import {freightLabel} from '../lib/freight'
import PurchaseProcessingLine from '../components/PurchaseProcessingLine.vue'
import PurchaseProcessingTotals from '../components/PurchaseProcessingTotals.vue'
import PurchaseProcessingHistory from '../components/PurchaseProcessingHistory.vue'
import { savedProcessingTotals } from '../lib/purchase-processing-display'
import OrderDetailsCopyButton from '../components/OrderDetailsCopyButton.vue'
import OrderItemWeights from '../components/OrderItemWeights.vue'
import OrderInlineDetail from '../components/OrderInlineDetail.vue'
import { createOrderInlineDetails, shouldToggleOrderRow } from '../lib/order-list-inline.js'
import OrderConfirmationPanel from '../components/OrderConfirmationPanel.vue'
import { orderConfirmationLabel, visibleOrderRefresh } from '../lib/order-confirmation.js'
import { onBeforeUnmount as onConfirmationUnmount, onMounted as onConfirmationMount } from 'vue'

import { computed, defineAsyncComponent, nextTick, onMounted, reactive, ref, watch } from 'vue'
import DataPanel from '../components/DataPanel.vue'
import PaginationControls from '../components/PaginationControls.vue'
import SearchableSelect from '../components/SearchableSelect.vue'
import DeliveryNoteView from './DeliveryNoteView.vue'
import SalesOrderView from './SalesOrderView.vue'
import CustomerDirectShipForm from '../components/CustomerDirectShipForm.vue'
import FulfillmentFeeAdjustment from '../components/FulfillmentFeeAdjustment.vue'
import OrderResolutionButton from '../components/OrderResolutionButton.vue'
import {
  fetchCustomerFulfillmentCustomers,
  fetchCustomerFulfillmentOrderDetail,
  fetchCustomerFulfillmentOrders,
  fetchCustomerFulfillmentOverview,
} from '../api/customer-fulfillment'
import {
  customerBillExportURL,
  downloadCustomerBill,
  fetchCustomerBillingSummary,
  fetchCustomerBill,
  fetchCustomerBillPDFSettings,
  fetchCustomerIssuedBills,
  fetchMergedCustomerBill,
  mergeCustomerBills,
  fetchCustomerUnbilledCharges,
  issueCustomerBill,
  previewCustomerBill,
  previewCustomerBillExcel,
  saveCustomerBillPDFSettings,
  updateCustomerBillPayment,
} from '../api/customer-billing.js'
import {
  activeCustomerFulfillmentCustomers,
  customerFulfillmentCustomerOptionLabel,
  customerFulfillmentCustomerOptionMeta,
  customerFulfillmentOrderFees,
  customerFulfillmentWorkbenchSections,
} from '../lib/customer-fulfillment'
import { isCustomerStockOrder, customerStockProgressLabel, customerStockWarehouseLabel, orderProgressLabel } from '../lib/customer-stock-entry'
import { workOrderTab } from '../lib/work-order-types.js'
import ProductionReturnLink from '../components/ProductionReturnLink.vue'
import { orderReceiptMethodOptions, toNumber } from '../lib/order-entry'
import { normalizePageSize } from '../lib/pagination'
import { CUSTOMER_WORKSPACE_MODE, workspaceCustomerChangeEvent } from '../lib/workspace-mode'
import { actorHasFullViewAccess, isCustomerAccountMode, isViewAllowed } from '../lib/menu-permissions.js'

const CustomerProcessingPortalView = defineAsyncComponent(() => import('./CustomerProcessingPortalView.vue'))

const props = defineProps({
  viewParams: { type: Object, default: () => ({}) },
  customerAccountActor: { type: Boolean, default: false },
  actor: { type: Object, default: null },
  workspaceMode: { type: String, default: '' },
  customerContextId: { type: [Number, String], default: 0 },
  customerContextLabel: { type: String, default: '' },
})

function canInternal(permission) { return !props.customerAccountActor && Boolean(actorHasFullViewAccess(props.actor) || props.actor?.permissions?.includes(permission)) }
const canConfigureWorkstations = computed(() => canInternal('bom.write') && !isCustomerAccountMode(props.actor) &&
  isViewAllowed('manufacturingWorkstations', props.actor?.allowed_views))
const canCustomerSubmit = computed(() => Boolean(props.actor?.permissions?.includes('customer_processing.submit')))
const showWorkOrders = computed(() => Boolean(workbenchSections.value.processing || overview.value.has_processing_history || overview.value.processing_orders?.length))
const financeOnly = computed(()=> !props.customerAccountActor && Boolean(props.viewParams.finance_fees_only))
const canSeeProcessingBills = computed(() => workbenchSections.value.settlement && (props.customerAccountActor || canInternal('finance.read')))
const canViewIssuedWork = computed(()=> props.customerAccountActor
  ? canSeeProcessingBills.value && (showWorkOrders.value || overview.value.has_purchase_processing)
  : canInternal('finance.read'))
const canBillProcessing = computed(()=> canSeeProcessingBills.value && canInternal('finance.write'))
const canCreateProcessing = computed(() => workbenchSections.value.processing && (props.customerAccountActor ? canCustomerSubmit.value : canInternal('stock.write')))
const moduleTabs = computed(() => fulfillmentModuleTabs(showWorkOrders.value || overview.value.has_purchase_processing, workbenchSections.value.processing))
const processingProducts = ref([])
const dispatchSelections = reactive({})
const groupedProcessingProducts = computed(() => {
  const groups = new Map()
  for (const row of processingProducts.value) {
    if (!groups.has(row.product_id)) groups.set(row.product_id, { product_id: row.product_id, product_name: row.product_name, specs: [] })
    const group = groups.get(row.product_id)
    group.specs.push(row)
    if (row.dynamic_processing || !row.roast_downstream) group.canProduce = true
  }
  return [...groups.values()].filter(row => row.canProduce || canDispatchProduct.value)
})
const processingBase = computed(() => props.customerAccountActor ? '/api/customer-processing/portal' : `/api/customer-processing/internal/${normalizedCustomerId.value}`)
const productsLoading = ref(false)
let productsLoadVersion = 0
const processingPrefill = ref(null)
const fromOrderRequest = ref(0)
const processingParams = computed(() => fromOrderRequest.value ? {processing_request_id:fromOrderRequest.value} : props.viewParams)
const activeTab = ref(financeOnly.value ? 'fees' : workOrderTab(props.viewParams)), activeAction = ref(''), orderQueue = ref(''), orderSearch = ref('')
const settingsDrawerOpen = ref(false), editingDefaults = ref(false), effectiveSettings = ref(null)
const deliveryWarehouseLabel = computed(() => customerStockWarehouseLabel(
  effectiveSettings.value?.modes?.find(mode => mode.enabled && mode.mode === 'stock'),
  activeOrderDetail.value?.delivery_warehouse_code || activeOrderSummary.value?.delivery_warehouse_code || '',
))
const settingsDrawerElement=ref(null)
useDialogFocus(settingsDrawerOpen,settingsDrawerElement,()=>{settingsDrawerOpen.value=false})
const activeModule = computed(() => moduleTabs.value.find(tab => tab.key === activeTab.value) || moduleTabs.value[0])

const parcelOrder=ref(null)
const dispatchMode = ref('')
const dispatchProduct = ref(null)
const dispatchOptions = computed(() => [{ mode: 'stock', label: '库存代发' }, { mode: 'on_demand', label: '无库存代发' }].map(option => ({ ...option, enabled: Boolean(effectiveSettings.value?.modes?.some(row => row.mode === option.mode && row.enabled)) })))
const canDispatchProduct = computed(() => workbenchSections.value.directShip &&
  dispatchOptions.value.some(option => option.mode === 'stock' && option.enabled) &&
  (props.customerAccountActor ? canCustomerSubmit.value : canInternal('stock.write')))
function openDirectShip(mode, product = null) { dispatchProduct.value = product; dispatchMode.value = mode; activeAction.value = 'directShip' }
function openPendingDispatch(row) {
  if (!row.can_reserve_dispatch) return
  openProductDispatch({
    id: `entitlement-${row.entitlement_id}`, source_entitlement_id: row.entitlement_id,
    product_id: row.product_id, bom_spec_id: row.bom_spec_id, bom_variant_id: row.bom_variant_id, spec_g: row.spec_g,
    product_name: row.item_name, spec_name: row.spec, output_unit: row.unit,
    available_to_reserve_qty: row.available_to_reserve_qty, orderable_qty: row.orderable_qty, order_no: row.order_no,
  })
}
function openProductDispatch(product) {
  if (!canDispatchProduct.value) return
  changeTab('dispatch')
  openDirectShip('stock', product)
}
const moduleCanCreate = computed(() => ({workOrders: workbenchSections.value.processing, processingProducts: workbenchSections.value.processing, inventory: workbenchSections.value.inventory, orders: workbenchSections.value.orders, dispatch: workbenchSections.value.directShip, fees: workbenchSections.value.settlement})[activeTab.value])
const configurationCaption = computed(() => {
 if (workbenchSections.value.processing && ['processingProducts','workOrders'].includes(activeTab.value)) return '已开通代加工'
 if (!effectiveSettings.value) return '配置摘要未加载'
 const modes = (effectiveSettings.value.modes || []).filter(row => row.enabled)
 if (!modes.length) return '尚未开启代发场景'
 const count = modes.reduce((n, mode) => n + fulfillmentDefaultFields.filter(field => !mode.inherited_fields?.includes(field)).length, 0)
 return count ? `自定义 ${count} 项 · 其余跟随默认` : '使用默认配置'
})
const orderFilters = computed(() => activeTab.value === 'dispatch' ? [{key:'dispatch',label:'全部代发'},{key:'stock_waiting',label:'待备货'},{key:'pending_shipment',label:'待发货'},{key:'missing_recipient',label:'待补信息'}] : [{key:'',label:'全部订单'},{key:'pending_confirmation',label:'待确认'},{key:'pending_payment',label:'待收款'}])
let customerLoadSequence = 0, orderLoadSequence = 0, orderDetailSequence = 0
function openInventoryProcessing(prefill) {
  if (!canCreateProcessing.value) return
  processingPrefill.value = prefill
}
function processingCreated(request) {
  changeTab('workOrders')
  fromOrderRequest.value = Number(request.id)
}
function openOrderProcessing(id) {
  closeOrderDetailDrawer()
  changeTab('workOrders')
  fromOrderRequest.value = Number(id)
}
async function loadProcessingProducts() {
  const version = ++productsLoadVersion, id = normalizedCustomerId.value
  processingProducts.value = []
  for (const key of Object.keys(dispatchSelections)) delete dispatchSelections[key]
  if (activeTab.value !== 'processingProducts' || !id || !workbenchSections.value.processing || Number(overview.value.customer_id) !== id) { productsLoading.value = false; return }
  productsLoading.value = true
  try {
    const base = props.customerAccountActor ? '/api/customer-processing/portal' : `/api/customer-processing/internal/${id}`
    const data = await apiGet(`${base}/work-order-types`)
    if (version === productsLoadVersion) processingProducts.value = (data.rows || []).filter(row => row.product_id && row.bom_spec_id)
  } catch (e) {
    if (version === productsLoadVersion) error.value = e.message
  } finally {
    if (version === productsLoadVersion) productsLoading.value = false
  }
}
async function openRelatedOrder(order) {
  changeTab('dispatch')
  await openFulfillmentOrderDetail({id:order.order_id,order_no:order.order_no,portal_service_code:'processing_ship'})
}
function changeTab(key) { if(financeOnly.value && key!=='fees')return; processingPrefill.value=null; dispatchProduct.value=null; fromOrderRequest.value=0; activeTab.value=key; activeAction.value=''; if (['orders','dispatch'].includes(key)) {orderQueue.value=key === 'dispatch' ? 'dispatch' : ''; loadFulfillmentOrders(1)} if(key==='fees' && (!props.customerAccountActor || workbenchSections.value.settlement)) loadBillingWorkspace(1); if (key === 'processingProducts') loadProcessingProducts() }
function openTodo(item) { activeTab.value=item.tab; activeAction.value=''; orderQueue.value=item.queue || ''; if(['orders','dispatch'].includes(item.tab)) loadFulfillmentOrders(1); if(item.tab==='fees' && (!props.customerAccountActor || workbenchSections.value.settlement)) loadBillingWorkspace(1) }
function setOrderQueue(queue) { orderQueue.value=queue; loadFulfillmentOrders(1) }
function handleSettingsChanged(data) {
  if (Number(data.customerId) !== normalizedCustomerId.value) return
  effectiveSettings.value = { ...effectiveSettings.value, modes: data.modes }
  if (data.saved) reloadAfterFulfillmentSave()
}
function reloadAfterFulfillmentSave() {
  if ([...selectedBillingSources.value.values()].some(row => row.charge_type === 'direct_ship_service')) {
    resetBillingSelection()
  }
  loadAll()
}
function openCapabilitySettings() { window.dispatchEvent(new CustomEvent('kferp:navigate-view',{detail:{key:'customerPortalSettings',params:{customer_id:normalizedCustomerId.value},customerContext:{customerID:normalizedCustomerId.value,customerName:overview.value.customer_name || selectedCustomerLabel.value},returnNavigation:{key:'customerFulfillment',label:'返回履约运营台',params:{customer_id:normalizedCustomerId.value}}}})) }
const customerId = ref(0)
const customerOptions = ref([])
const overview = ref({})
const loading = ref(false)
const error = ref('')
const ok = ref('')
const fulfillmentOrders = ref([])
const inlineDetail = reactive({})
const inlineOrders = createOrderInlineDetails(async (id, generation) => {
  const customer = normalizedCustomerId.value
  const data = await apiGet(`/api/orders/${id}/detail?inline_generation=${generation}&lightweight=1&fulfillment_customer=${customer}`)
  if ((data?.edit_id && Number(data.edit_id) !== id) ||
      (data?.edit_data?.customer_id && Number(data.edit_data.customer_id) !== customer)) {
    throw new Error('订单或客户已变化，请刷新订单列表')
  }
  return data
}, inlineDetail)
function handleInlineRowClick(row, event) {
  const selection = typeof window !== 'undefined' ? String(window.getSelection?.() || '') : ''
  if (shouldToggleOrderRow(event, selection)) return inlineOrders.toggle(row.id)
}
const orderRows = computed(() => fulfillmentOrders.value.map(row => ({
  row, payment: customerOrderPayment(row, isShipped(row)),
})))
const fulfillmentOrdersSummary = ref({})
const fulfillmentOrdersPage = ref(1)
const fulfillmentOrdersLimit = ref(10)
const fulfillmentOrdersHasPrev = ref(false)
const fulfillmentOrdersHasNext = ref(false)
const fulfillmentOrdersLoading = ref(false)
const orderDetailDrawerOpen = ref(false)
const activeOrderSummary = ref(null)
const orderShowsPackages = computed(() => [activeOrderSummary.value, activeOrderDetail.value].some(order => order?.fulfillment_mode || order?.order_kind === 'dropship' || ['direct_ship', 'processing_ship'].includes(order?.portal_service_code)))
const activeOrderDetail = ref(null)
// edit_data carries the original total. Prefer the adjusted list amount, including zero.
const activePayment = computed(() => customerOrderPayment({ ...activeOrderDetail.value, ...activeOrderSummary.value }))
const orderDetailLoading = ref(false)
const orderDetailError = ref('')
const salesOrderDrawerOpen = ref(false)
const activeSalesOrderID = ref(0)
const activeSalesOrderIDs = ref([])
const selectedSalesOrders = ref([])
const deliveryNoteDrawerOpen = ref(false)
const activeDeliveryNoteID = ref(0)
const billingView = ref('unbilled')
const billingTotals = ref({ total_unpaid_cents: 0, unbilled_cents: 0, issued_cents: 0 })
const unbilledCharges = ref([]), issuedBills = ref([])
const billingPage = ref(1), billingLimit = ref(25), billingTotal = ref(0), billingLoading = ref(false)
const billPage = ref(1), billTotal = ref(0), billStatusFilter = ref('all')
const billListSort = ref('desc'), billDetailSort = ref('asc')
const billingDateMode = ref('all')
const billingDateOptions = [{ value: 'all', label: '全部日期' }, { value: 'previous', label: '上月' }, { value: 'current', label: '当月' }, { value: 'custom', label: '自定义' }]
const billingSelectableTotal = ref(0), billingOrderTotal = ref(0), billingFeeTotal = ref(null)
const billingPreviewPanel = ref(null)
const billingFilter = reactive({ fee_type: '', date_from: '', date_to: '' })
const selectedBillingSources = ref(new Map())
const billingPreview = ref(null), billingPreviewLoading = ref(false), billingIssueLoading = ref(false), billingExportLoading = ref(false)
const billPaymentLoading = ref(false), billPaymentError = ref(''), billPaymentNotice = ref('')
const billPaymentNeedsRefresh = ref(false)
const billPaymentPrompt = ref(null), billPaymentMethod = ref(''), billPaymentDate = ref('')
const billPaymentMode = ref('full'), billPaymentAllocation = ref({}), billPaymentPromptError = ref('')
const billPartialSummary = computed(() => { try { return billingPartialAllocation(billPaymentPrompt.value?.lines, billPaymentAllocation.value) } catch { return null } })
const billPaymentDialogElement = ref(null)
useDialogFocus(computed(() => Boolean(billPaymentPrompt.value)), billPaymentDialogElement, () => { billPaymentPrompt.value = null })
const activeBill = ref(null), billPDFSettings = ref({ seal_asset_id: 0, placements: [] }), billSeals = ref([]), billPDFPages = ref([]), billPdfLoading = ref(false)
const mergePreview = computed(() => activeBill.value?.status === 'merge_preview')
const canEditBillSeal = computed(() => !mergePreview.value && !isMergedSource(activeBill.value) && canInternal('stock.write') && canInternal('settings.write'))
const billSettingsLoading = ref(false), billSettingsSaving = ref(false), billSettingsDirty = ref(false)
const billSettingsError = ref(''), billSettingsSaveError = ref(''), billExportError = ref('')
let billOpenSequence = 0, billSettingsSequence = 0
const billLines = computed(() => {
  const direction = billDetailSort.value === 'desc' ? -1 : 1
  // Display only: preserve the original order of equal dates and the receipt allocation data.
  return [...(activeBill.value?.lines || [])].sort((a, b) => {
    const left = a.occurred_at?.trim(), right = b.occurred_at?.trim()
    if (!left || !right) return Number(!left) - Number(!right)
    return direction * left.localeCompare(right)
  })
})
const billingIdempotencyKey = ref('')
let billingLoadSequence = 0
const normalizedCustomerId = computed(() => Number(customerId.value || 0))
watch(() => [normalizedCustomerId.value, activeTab.value, props.customerAccountActor, props.actor], () => {
  parcelOrder.value = null
  inlineOrders.reset()
})
const selectedCustomer = computed(() => customerOptions.value.find((row) => Number(row.id) === normalizedCustomerId.value) || null)
const selectedCustomerLabel = computed(() => selectedCustomer.value ? customerFulfillmentCustomerOptionLabel(selectedCustomer.value) : '')
const enabledCapabilities = computed(() => Array.isArray(overview.value?.capabilities) ? overview.value.capabilities : [])
const workbenchSections = computed(() => customerFulfillmentWorkbenchSections(enabledCapabilities.value))
const settlementChargeOptions = computed(() => buildSettlementChargeOptions(overview.value.fees || []))
const billingPageSelection = computed(() => pageSelectionState(unbilledCharges.value, selectedBillingSources.value))
const billingSelection = computed(() => billingSelectionTotals(selectedBillingSources.value.values()))
const billingFilterOptions = ref([])
const processingCents = ref(0)
const fulfillmentCents = ref(0)
const showProcessingSubtotal = computed(() => canSeeProcessingBills.value &&
  billingFilterOptions.value.some(option => ['processing_work', 'purchase_processing'].includes(option.value)))
const workEditor = ref(null)
const selectedWorks = ref(new Map())
const issuedGeneration = ref(0)
const showBillHistory = computed(() => !props.customerAccountActor && !isCustomerAccountMode(props.actor))
const canSelectIssuedBills = computed(() => showBillHistory.value && canInternal('stock.write') && !financeOnly.value && ['all', 'unpaid'].includes(billStatusFilter.value))
const mergeSelection = ref(new Map()), mergeRequest = ref(null), mergeError = ref('')
const mergePreviewing = ref(false), mergeSaving = ref(false)
const mergeBusy = computed(() => billingLoading.value || billPaymentLoading.value || billPaymentNeedsRefresh.value || mergePreviewing.value || mergeSaving.value)
const mergeDueCents = computed(() => Array.from(mergeSelection.value.values()).reduce((total, cents) => total + cents, 0))
const mergePage = computed(() => {
  const rows = issuedBills.value.filter(canMergeBill)
  const count = rows.filter(row => mergeSelection.value.has(row.batch_id)).length
  return { rows, checked: count > 0 && count === rows.length, indeterminate: count > 0 && count < rows.length }
})
watch([normalizedCustomerId, activeTab, billingView, billStatusFilter, issuedGeneration, canSelectIssuedBills, () => props.actor], resetBillMerge, { flush: 'sync' })
function resetBillMerge() {
  mergeSelection.value = new Map()
  mergeRequest.value = null
  mergePreviewing.value = false
  mergeError.value = ''
  if (mergePreview.value) activeBill.value = null
}
function toggleMergeBills(rows, event) {
  if (!canSelectIssuedBills.value || mergeBusy.value) return
  const selected = new Map(mergeSelection.value)
  for (const row of rows.filter(canMergeBill)) {
    if (event.target.checked) selected.set(row.batch_id, Number(row.current_due_amount_cents))
    else selected.delete(row.batch_id)
  }
  if (selected.size > 50) {
    event.target.checked = false
    event.target.indeterminate = rows.length > 1 && mergePage.value.indeterminate
    error.value = '一次最多合并 50 张账单，请减少勾选数量。'
    return
  }
  error.value = ''
  mergeSelection.value = selected
}
async function previewBillMerge() {
  const customerID = normalizedCustomerId.value
  const selection = mergeSelection.value
  if (!customerID || !canSelectIssuedBills.value || mergeBusy.value || selection.size < 2 || selection.size > 50) return
  const sequence = ++billOpenSequence
  const ids = [...selection.keys()]
  mergePreviewing.value = true
  error.value = mergeError.value = ''
  try {
    const preview = await fetchMergedCustomerBill(customerID, ids, billDetailSort.value)
    if (sequence !== billOpenSequence || selection !== mergeSelection.value) return
    if (preview.status !== 'merge_preview' || !preview.merge_version || preview.customer_id !== customerID ||
        preview.merged_bills?.length !== ids.length || !ids.every(id => preview.merged_bills.some(row => row.batch_id === id))) {
      throw new Error('预览与勾选的账单不一致，请刷新后重试。')
    }
    billPaymentError.value = billPaymentNotice.value = billExportError.value = ''
    mergeRequest.value = { bill_ids: ids, merge_version: preview.merge_version, idempotency_key: createBillingIdempotencyKey() }
    activeBill.value = preview
  } catch (err) {
    if (sequence !== billOpenSequence || selection !== mergeSelection.value) return
    if (err.status === 409) await refreshAfterMergeConflict(err)
    else error.value = err.message || '合并预览失败，请刷新后重试。'
  } finally {
    if (selection === mergeSelection.value) mergePreviewing.value = false
  }
}
async function refreshAfterMergeConflict(err) {
  resetBillMerge()
  error.value = (err.message || '账单状态已变化') + '，请重新勾选并核对预览。'
  await loadBillingWorkspace(1)
}
async function confirmBillMerge() {
  const customerID = normalizedCustomerId.value
  const request = mergeRequest.value
  if (!canSelectIssuedBills.value || !mergePreview.value || !request || mergeSaving.value || activeBill.value.customer_id !== customerID) return
  mergeSaving.value = true
  mergeError.value = ''
  try {
    const created = await mergeCustomerBills(customerID, request)
    if (request !== mergeRequest.value || customerID !== normalizedCustomerId.value) return
    if (!created?.batch_id || created.customer_id !== customerID) throw new Error('未能确认合并结果，请刷新核对。')
    resetBillMerge()
    issuedBills.value = []
    billPage.value = 1
    activeBill.value = created
    ok.value = `已合并 ${request.bill_ids.length} 张账单，新账单号 ${created.settlement_no}`
    await Promise.all([loadBillingWorkspace(1), canEditBillSeal.value && loadBillSettings(true)])
  } catch (err) {
    if (request !== mergeRequest.value) return
    if (err.status === 409) await refreshAfterMergeConflict(err)
    // If a response was lost, retry only the same version and idempotency key.
    else mergeError.value = err.message || '未能确认合并结果，请重试或刷新核对。'
  } finally {
    mergeSaving.value = false
  }
}
function closeIssuedBill() {
  if (mergeSaving.value) return
  billOpenSequence++
  mergeRequest.value = null
  activeBill.value = null
}
function toggleProcessing(group,checked) {
  const selected=new Map(selectedWorks.value)
  for(const work of processingWorks(group)) {
    if (checked) selected.set(work.id,work)
    else selected.delete(work.id)
  }
  selectedWorks.value=selected
}
function openWorkPreview(works) {
  if (!canBillProcessing.value || !works.length) return
  workEditor.value={ works,editing:false }
}
function editWork(work) {
  if (canBillProcessing.value) workEditor.value={works:Array.isArray(work) ? work : [work],editing:true}
}
async function refreshWorkFees() {
  workEditor.value=null
  selectedWorks.value=new Map()
  ok.value='已更新加工费，尚未出账'
  await loadBillingWorkspace(billingPage.value)
}
function showIssuedWork(result) {
  workEditor.value=null
  ok.value='已生成加工账单 ' + (result?.settlement_no || '')
  billingPage.value=1
  switchBillingView('bills')
}
function refreshIssuedSummary() {
  if (!financeOnly.value) loadBillingWorkspace(billPage.value)
}
watch(()=>[normalizedCustomerId.value,activeTab.value,billingView.value,billingFilter.fee_type,billingFilter.date_from,billingFilter.date_to,canBillProcessing.value],()=>{
  workEditor.value=null
  selectedWorks.value=new Map()
})
const billingPreviewOrders = computed(() => billingSelectionTotals(billingPreview.value?.lines || []).orders)
const billingPreviewCategories = computed(() => {
  const totals = new Map()
  for (const line of billingPreview.value?.lines || []) totals.set(line.charge_type, (totals.get(line.charge_type) || 0) + Number(line.amount_cents || 0))
  return [...totals.entries()].map(([type, amount_cents]) => ({ type, amount_cents }))
})
const selectedBillSeal = computed(() => {
  const seal = billSeals.value.find(row => Number(row.id) === Number(billPDFSettings.value.seal_asset_id)) || null
  return seal ? { ...seal, url: appURL(seal.url || '') } : null
})
watch(() => [billingFilter.fee_type, billingFilter.date_from, billingFilter.date_to], () => {
  selectedBillingSources.value = new Map()
  unbilledCharges.value = []
  billingTotal.value = billingSelectableTotal.value = billingOrderTotal.value = 0
  billingFeeTotal.value = null
  processingCents.value = fulfillmentCents.value = 0
  billingPreview.value = null
  billingIdempotencyKey.value = ''
  billingPage.value = 1
  if (activeTab.value === 'fees' && billingView.value === 'unbilled' && normalizedCustomerId.value) loadBillingWorkspace(1)
})

onMounted(async () => {
  if (props.customerAccountActor) {
    try { const bound = await apiGet('/api/customer-processing/portal/fulfillment/overview'); customerId.value = Number(bound.customer_id || 0) }
    catch (err) { error.value = err.message || '加载客户身份失败'; return }
  } else {
    if (!props.customerContextId && !financeOnly.value) await loadCustomerOptions()
    const params = new URL(window.location.href).searchParams
    customerId.value = Number(props.customerContextId || props.viewParams.customer_id || params.get('customer_id') || 0)
  }
  if (customerId.value) await loadAll()
})

async function loadCustomerOptions(query = '') {
  try {
    const data = await fetchCustomerFulfillmentCustomers(query, 200)
    customerOptions.value = activeCustomerFulfillmentCustomers(data)
  } catch (err) {
    if (!customerOptions.value.length) error.value = err.message || '加载客户列表失败'
  }
}

async function selectCustomer(customer) {
  customerId.value = Number(customer?.id || 0)
  fulfillmentOrdersPage.value = 1
  resetCustomerWorkspace()
  closeOrderDetailDrawer()
  notifyWorkspaceCustomerChanged(customerId.value)
  if (customerId.value) await loadAll()
}

async function applyWorkspaceCustomerContext() {
  if (props.customerAccountActor) return
  const nextCustomerID = Number(props.viewParams.customer_id || props.customerContextId || 0)
  if (nextCustomerID <= 0 || nextCustomerID === Number(customerId.value || 0)) return
  customerId.value = nextCustomerID
  fulfillmentOrdersPage.value = 1
  resetCustomerWorkspace()
  activeTab.value = financeOnly.value ? 'fees' : workOrderTab(props.viewParams)
  closeOrderDetailDrawer()
  await loadAll()
}

function notifyWorkspaceCustomerChanged(nextCustomerID) {
  if (props.workspaceMode !== CUSTOMER_WORKSPACE_MODE || Number(nextCustomerID || 0) <= 0) return
  if (Number(nextCustomerID || 0) === Number(props.customerContextId || 0)) return
  window.dispatchEvent(workspaceCustomerChangeEvent(nextCustomerID))
}

watch(() => [props.viewParams.tab,props.viewParams.processing_request_id,props.viewParams.processing_request_no], () => changeTab(workOrderTab(props.viewParams)))
watch(() => [props.customerContextId,props.viewParams.customer_id], () => {
  applyWorkspaceCustomerContext()
})

function resetCustomerWorkspace() {
 for (const key of Object.keys(dispatchSelections)) delete dispatchSelections[key]
 selectedSalesOrders.value=[]; activeSalesOrderIDs.value=[]; customerLoadSequence++; orderLoadSequence++; overview.value={}; fulfillmentOrders.value=[]; fulfillmentOrdersSummary.value={}; effectiveSettings.value=null

 processingPrefill.value=null;fromOrderRequest.value=0;activeTab.value='overview';activeAction.value='';orderQueue.value='';orderSearch.value='';settingsDrawerOpen.value=false;editingDefaults.value=false;dispatchMode.value=''
 billingLoadSequence++
 billOpenSequence++
 billSettingsSequence++
 billListSort.value = 'desc'
 billStatusFilter.value = 'all'
 billDetailSort.value = 'asc'
 billingFilterOptions.value = []
 billingTotal.value = billingOrderTotal.value = processingCents.value = fulfillmentCents.value = 0
 billingFeeTotal.value = null
 billingLoading.value = false
 billingView.value='unbilled';billingTotals.value={total_unpaid_cents:0,unbilled_cents:0,issued_cents:0};unbilledCharges.value=[];issuedBills.value=[];selectedBillingSources.value=new Map();billingPreview.value=null;activeBill.value=null;billingFilter.fee_type='';billingFilter.date_from='';billingFilter.date_to='';billingDateMode.value='all';billingSelectableTotal.value=0;billingPage.value=1;billPage.value=1
 billingIdempotencyKey.value='';billPaymentError.value='';billPaymentNotice.value='';billPaymentNeedsRefresh.value=false;billPaymentPrompt.value=null;billPaymentMethod.value='';billPDFSettings.value={seal_asset_id:0,placements:[]};billSeals.value=[];billPDFPages.value=[]
}
async function loadAll(options) {
  const id=normalizedCustomerId.value, sequence=++customerLoadSequence
  if (!id) return
  loading.value = true; error.value = ''; ok.value = ''
  try {
    issuedGeneration.value++
    selectedWorks.value=new Map()
    if (financeOnly.value) {
      if(!canInternal('finance.read')) throw new Error('没有财务查看权限')
      overview.value={customer_id:id,customer_name:props.customerContextLabel || props.viewParams.customer_name,capabilities:['settlement']}
      await loadBillingWorkspace(billingPage.value)
      return
    }
    const parallelOrders = options?.parallelOrders && activeTab.value === 'dispatch'
    const [overviewData, settingsData] = await Promise.all([
      props.customerAccountActor ? apiGet('/api/customer-processing/portal/fulfillment/overview') : fetchCustomerFulfillmentOverview(id),
      apiGet(props.customerAccountActor ? '/api/customer-processing/portal/direct-ship/settings' : `/api/customer-fulfillment/${id}/settings`).catch(() => null),
      parallelOrders ? loadFulfillmentOrders(fulfillmentOrdersPage.value) : null,
    ])
    if (sequence!==customerLoadSequence || id!==normalizedCustomerId.value) return
    overview.value=overviewData || {}
    effectiveSettings.value=settingsData
    rememberOverviewCustomer(overviewData)
    if (activeTab.value === 'processingProducts') await loadProcessingProducts()
    if (!parallelOrders && ['orders','dispatch'].includes(activeTab.value)) await loadFulfillmentOrders(fulfillmentOrdersPage.value)
    if (activeTab.value === 'fees' && (!props.customerAccountActor || workbenchSections.value.settlement)) await loadBillingWorkspace(billingView.value === 'unbilled' ? billingPage.value : billPage.value)
    if (billPaymentNeedsRefresh.value && !error.value) {
      if (activeTab.value !== 'fees' || billingView.value !== 'bills') issuedBills.value = []
      const batchID = Number(activeBill.value?.batch_id || 0)
      if (batchID) {
        const bill = await fetchCustomerBill(id, batchID, props.customerAccountActor, billDetailSort.value)
        if (sequence!==customerLoadSequence || id!==normalizedCustomerId.value) return
        if (Number(activeBill.value?.batch_id) === batchID) activeBill.value = bill
      }
      billPaymentNeedsRefresh.value = false
      billPaymentError.value = ''
    }
  } catch (err) { if(sequence===customerLoadSequence) error.value=err.message || '加载客户履约账户失败' }
  finally { if(sequence===customerLoadSequence) loading.value=false }
}

async function loadBillingWorkspace(page = 1) {
  const customerID = normalizedCustomerId.value
  if (!customerID || (props.customerAccountActor && !workbenchSections.value.settlement)) return
  const sequence = ++billingLoadSequence
  if (financeOnly.value && billingView.value==='bills') { billingLoading.value=false; return }
  billingLoading.value = true
  try {
    const [totals, listing] = await Promise.all([
      financeOnly.value ? null : fetchCustomerBillingSummary(customerID, props.customerAccountActor),
      billingView.value === 'unbilled'
        ? fetchCustomerUnbilledCharges(customerID, { ...billingFilter, groupProcessing: true, groupOrders: !financeOnly.value, financeOnly: financeOnly.value, page, limit: billingLimit.value, customerPortal: props.customerAccountActor })
        : fetchCustomerIssuedBills(customerID, { orderDateSort: billListSort.value, status: billStatusFilter.value === 'all' ? '' : billStatusFilter.value, page, limit: billingLimit.value, customerPortal: props.customerAccountActor }),
    ])
    if (sequence !== billingLoadSequence || customerID !== normalizedCustomerId.value) return
    billingTotals.value = totals || { total_unpaid_cents: 0, unbilled_cents: 0, issued_cents: 0 }
    if (billingView.value === 'unbilled') {
      const rows = listing?.rows || []
      billingFilterOptions.value = listing?.fee_options ?? Array.from(new Set(rows.map(row => row.charge_type)), value => ({ value }))
      if (billingFilter.fee_type && listing?.fee_options && !billingFilterOptions.value.some(option => option.value === billingFilter.fee_type)) {
        billingFilter.fee_type = ''
        return
      }
      fulfillmentCents.value = Number(listing?.fulfillment_cents ?? billingTotals.value.unbilled_cents ?? 0)
      processingCents.value = Number(listing?.processing_cents || 0)
      unbilledCharges.value = rows
      billingTotal.value = Number(listing?.total || 0)
      billingOrderTotal.value = Number(listing?.order_total || 0)
      billingFeeTotal.value = listing?.fee_total ?? null
      billingSelectableTotal.value = Number(listing?.selectable_total ?? listing?.total ?? 0)
      billingPage.value = Number(listing?.page || page)
    } else {
      issuedBills.value = listing?.rows || []
      for (const bill of issuedBills.value) {
        if (!mergeSelection.value.has(bill.batch_id)) continue
        if (canMergeBill(bill)) mergeSelection.value.set(bill.batch_id, Number(bill.current_due_amount_cents))
        else mergeSelection.value.delete(bill.batch_id)
      }
      billTotal.value = Number(listing?.total || 0)
      billPage.value = Number(listing?.page || page)
    }
  } catch (err) {
    if (sequence === billingLoadSequence) error.value = err.message || '加载费用账单失败'
  } finally {
    if (sequence === billingLoadSequence) billingLoading.value = false
  }
}

function resetBillingSelection() {
  selectedBillingSources.value = new Map()
  billingPreview.value = null
  billingIdempotencyKey.value = ''
}

function switchBillingView(view) {
  if (!['unbilled', 'bills'].includes(view) || billingView.value === view) return
  billingView.value = view
  resetBillingSelection()
  loadBillingWorkspace(view === 'unbilled' ? billingPage.value : billPage.value)
}

function setBillingPeriod(mode) {
  billingDateMode.value = mode
  if (mode === 'custom') {
    const range = settlementPeriodRange('current')
    if (!billingFilter.date_from || !billingFilter.date_to) {
      billingFilter.date_from = range.period_from
      billingFilter.date_to = range.period_to
    }
    return
  }
  if (mode === 'all') {
    billingFilter.date_from = ''
    billingFilter.date_to = ''
    return
  }
  const range = settlementPeriodRange(mode)
  billingFilter.date_from = range.period_from
  billingFilter.date_to = range.period_to
}

function toggleBillingRows(rows, checked) {
  const ids = togglePageSelection(rows, new Set(selectedBillingSources.value.keys()), checked)
  const next = new Map(selectedBillingSources.value)
  for (const row of rows) {
    if (ids.has(String(row.id))) next.set(String(row.id), row)
    else next.delete(String(row.id))
  }
  selectedBillingSources.value = next
  billingPreview.value = null
  billingIdempotencyKey.value = ''
}

function billingSources() {
  return [...selectedBillingSources.value.values()].map(row => ({
    charge_type: row.charge_type,
    source_type: row.source_type,
    source_id: Number(row.source_id),
  }))
}

async function openBillingPreview() {
  if (!normalizedCustomerId.value || !selectedBillingSources.value.size) return
  const selection = selectedBillingSources.value
  billingPreviewLoading.value = true
  error.value = ''
  ok.value = ''
  try {
    const preview = await previewCustomerBill(normalizedCustomerId.value, { sources: billingSources() })
    if (selection !== selectedBillingSources.value) return
    billingPreview.value = preview
    billingIdempotencyKey.value = createBillingIdempotencyKey()
    await nextTick()
    billingPreviewPanel.value?.focus({ preventScroll: true })
    billingPreviewPanel.value?.scrollIntoView?.({ block: 'start' })
  } catch (err) {
    if (selection !== selectedBillingSources.value) return
    await handleBillingError(err, true)
  } finally {
    billingPreviewLoading.value = false
  }
}

async function exportBillingPreview() {
  if (!billingPreview.value) return
  billingExportLoading.value = true
  const preview = billingPreview.value
  try {
    const blob = await previewCustomerBillExcel(normalizedCustomerId.value, { sources: billingSources() }, preview.preview_version)
    if (preview === billingPreview.value) saveBillingBlob(blob, '出账预览.xlsx')
  } catch (err) {
    if (preview === billingPreview.value) await handleBillingError(err)
  } finally {
    billingExportLoading.value = false
  }
}

async function confirmBillingIssue() {
  if (!billingPreview.value || billingIssueLoading.value) return
  billingIssueLoading.value = true
  error.value = ''
  try {
    const bill = await issueCustomerBill(normalizedCustomerId.value, {
      sources: billingSources(),
      preview_version: billingPreview.value.preview_version,
      idempotency_key: billingIdempotencyKey.value || createBillingIdempotencyKey(),
    })
    billingPreview.value = null
    selectedBillingSources.value = new Map()
    billingIdempotencyKey.value = ''
    activeTab.value = 'fees'
    billingView.value = 'bills'
    await loadBillingWorkspace(1)
    ok.value = `已出账 ${bill.settlement_no}，${bill.fee_items || bill.lines?.length || 0} 笔，合计 ¥${moneyFromCents(bill.total_amount_cents || 0)}`
    await openIssuedBill(bill.batch_id)
  } catch (err) {
    await handleBillingError(err)
  } finally {
    billingIssueLoading.value = false
  }
}

function requestBillPayment(bill, requestedAction = '') {
  if (!canInternal('stock.write') || isMergedSource(bill) || mergePreview.value || billPaymentLoading.value || billPaymentNeedsRefresh.value) return
  const action = requestedAction || billPaymentAction(bill)
  if (action === 'pay') {
    billPaymentPrompt.value = { ...bill }
    billPaymentMethod.value = ''
    billPaymentDate.value = ''
    billPaymentMode.value = 'full'; billPaymentAllocation.value = {}; billPaymentPromptError.value = ''
  } else if (action === 'reverse' && bill.payment_reversible && window.confirm(`确认撤销账单 ${bill.settlement_no} 的最近一笔收款？其他收款不会被撤销。`)) {
    changeBillPayment(bill, action)
  }
}

function confirmBillPayment() {
  if (!billPaymentPrompt.value || !billPaymentDate.value || !orderReceiptMethodOptions.includes(billPaymentMethod.value)) return
  const bill = billPaymentPrompt.value
  const method = billPaymentMethod.value
  const receiptDate = billPaymentDate.value
  let allocation = null
  if (billPaymentMode.value === 'partial') {
    try { allocation = billingPartialAllocation(bill.lines, billPaymentAllocation.value) }
    catch (err) { billPaymentPromptError.value = err.message; return }
    if (allocation.actual_cents >= Number(bill.current_due_amount_cents || 0)) { billPaymentPromptError.value = '部分收款须小于待收合计；全额收款请选择“收清全部待收”。'; return }
  }
  billPaymentPrompt.value = null
  changeBillPayment(bill, 'pay', method, receiptDate, allocation)
}

async function changeBillPayment(bill, action, paymentMethod = '', receiptDate = '', allocation = null) {
  const customerID = normalizedCustomerId.value
  const batchID = Number(bill?.batch_id || 0)
  if (!canInternal('stock.write') || isMergedSource(bill) || !customerID || !batchID || billPaymentLoading.value || billPaymentNeedsRefresh.value || (action === 'pay' ? billPaymentAction(bill) !== 'pay' : !bill.payment_reversible)) return
  if (action === 'pay' && !orderReceiptMethodOptions.includes(paymentMethod)) return
  resetBillMerge()
  billPaymentLoading.value = true
  billPaymentError.value = ''; billPaymentNotice.value = ''; error.value = ''; ok.value = ''
  let saved = false
  try {
    const updated = await updateCustomerBillPayment(customerID, batchID, action, Number(bill.current_due_amount_cents || 0), createBillingIdempotencyKey(), Number(bill.payment_revision || 0), paymentMethod, receiptDate, allocation)
    saved = true
    if (customerID !== normalizedCustomerId.value) return
    if (Number(activeBill.value?.batch_id) === batchID) activeBill.value = updated
    issuedBills.value = issuedBills.value.map(row => Number(row.batch_id) === batchID ? updated : row)
    // Overview includes the inventory and operations totals; the orders and
    // dispatch tabs share the order query. Reload them after the transaction.
    await loadAll()
    if (customerID !== normalizedCustomerId.value) return
    const overviewRefreshError = error.value
    await loadFulfillmentOrders(fulfillmentOrdersPage.value)
    if (customerID !== normalizedCustomerId.value) return
    const refreshError = error.value || overviewRefreshError
    if (refreshError) {
      error.value = `收款已保存，但页面刷新失败：${refreshError}。请手动刷新。`
      if (Number(activeBill.value?.batch_id) === batchID) billPaymentError.value = error.value
    }
    const notice = action === 'pay' ? `账单 ${bill.settlement_no} ${allocation ? '部分收款已登记' : '已标记收清'}` : `账单 ${bill.settlement_no} 的收款已撤销`
    ok.value = notice
    if (Number(activeBill.value?.batch_id) === batchID) billPaymentNotice.value = notice
  } catch (err) {
    if (customerID !== normalizedCustomerId.value) return
    billPaymentNeedsRefresh.value = true
    const message = saved
      ? `收款已保存，但页面刷新失败：${err.message || '请手动刷新'}`
      : `未能确认收款操作：${err.message || '网络连接中断'}。请关闭明细并刷新，核对账单状态后再试。`
    error.value = message
    if (Number(activeBill.value?.batch_id) === batchID) billPaymentError.value = message
  } finally {
    billPaymentLoading.value = false
  }
}

async function openIssuedBill(batchID) {
  const customerID = normalizedCustomerId.value
  if (!customerID || !Number(batchID)) return
  const sequence = ++billOpenSequence
  billPaymentError.value = ''; billPaymentNotice.value = ''; billExportError.value = ''
  error.value = ''
  try {
    const bill = await fetchCustomerBill(customerID, batchID, props.customerAccountActor, billDetailSort.value)
    if (sequence !== billOpenSequence || customerID !== normalizedCustomerId.value) return
    activeBill.value = bill
    if (canEditBillSeal.value) await loadBillSettings(true)
  } catch (err) {
    if (sequence === billOpenSequence) error.value = err.message || '读取账单明细失败'
  }
}

function sortBillList() {
  billPage.value = 1
  issuedBills.value = []
  billTotal.value = 0
  loadBillingWorkspace(1)
}

function sortBillDetails(sort) {
  if (sort === billDetailSort.value) return
  if (canEditBillSeal.value && billSettingsDirty.value && !window.confirm('切换排序会重新加载已保存的盖章页。放弃未保存的公章改动？')) return
  billDetailSort.value = sort
  if (canEditBillSeal.value) loadBillSettings()
}

async function loadBillSettings(loadSeals = false) {
  const billID = activeBill.value.batch_id
  const sequence = ++billSettingsSequence
  billSettingsLoading.value = true
  billSettingsSaving.value = billSettingsDirty.value = false
  billSettingsError.value = billSettingsSaveError.value = ''
  billPDFPages.value = []
  if (loadSeals) billSeals.value = []
  try {
    // Sorting can change the page count and the valid set of saved placements.
    const [settings, sealData] = await Promise.all([
      fetchCustomerBillPDFSettings(normalizedCustomerId.value, billID, billDetailSort.value),
      loadSeals || !billSeals.value.length ? apiGet('/api/settings/sales-order/seals') : null,
    ])
    if (sequence !== billSettingsSequence || activeBill.value?.batch_id !== billID) return
    billPDFSettings.value = { ...settings, seal_asset_id: Number(settings?.seal_asset_id || 0), placements: settings?.placements || [] }
    if (sealData) billSeals.value = sealData.rows || []
  } catch (err) {
    if (sequence === billSettingsSequence) billSettingsError.value = err.message || '公章设置加载失败，请重新打开账单。'
  } finally {
    if (sequence === billSettingsSequence) billSettingsLoading.value = false
  }
}

// The A4 portrait bill reserves the upper-right corner for its seal, in PDF points.
function defaultBillPlacement(page) {
  return { page_number: page.pageNumber, x: 452, y: 18, width: 108, height: 108,
    kind: 'seal', resizable: true, lock_aspect_ratio: true, min_width: 36, min_height: 36 }
}

function onBillPDFLoaded(pages) {
  billPDFPages.value = pages || []
}

function hasBillingSealPage(pageNumber) {
  return (billPDFSettings.value.placements || []).some(row => Number(row.page_number) === Number(pageNumber))
}

function toggleBillingSealPage(page, checked) {
  const placements = [...(billPDFSettings.value.placements || [])]
  const index = placements.findIndex(row => Number(row.page_number) === Number(page.pageNumber))
  if (checked && index < 0) {
    placements.push(defaultBillPlacement(page))
  } else if (!checked && index >= 0) placements.splice(index, 1)
  billSettingsDirty.value = true
  billPDFSettings.value = { ...billPDFSettings.value, placements }
}

function updateBillPDFPlacement(placement) {
  const placements = [...(billPDFSettings.value.placements || [])]
  const index = placements.findIndex(row => Number(row.page_number) === Number(placement.page_number))
  if (index >= 0) placements[index] = { ...placements[index], ...placement }
  else placements.push({ ...placement, kind: 'seal', resizable: true, lock_aspect_ratio: true, min_width: 36, min_height: 36 })
  billSettingsDirty.value = true
  billPDFSettings.value = { ...billPDFSettings.value, placements }
}

async function onBillingSealChanged() {
  billPDFSettings.value.placements = billPDFSettings.value.seal_asset_id ? [defaultBillPlacement(billPDFPages.value[0])] : []
  billSettingsDirty.value = true
  await saveBillingPDFSettings()
}

async function saveBillingPDFSettings() {
  if (!activeBill.value || !canEditBillSeal.value || billSettingsSaving.value) return
  const sequence = billSettingsSequence
  billSettingsSaving.value = true
  billSettingsSaveError.value = ''
  try {
    const { seal_asset_id, placements } = billPDFSettings.value
    const settings = await saveCustomerBillPDFSettings(normalizedCustomerId.value, activeBill.value.batch_id,
      { seal_asset_id, placements, layout_version: 2 }, billDetailSort.value)
    if (sequence !== billSettingsSequence) return
    billPDFSettings.value = settings
    billSettingsDirty.value = false
    ok.value = '公章设置已保存'
  } catch (err) {
    if (sequence === billSettingsSequence) billSettingsSaveError.value = err.message || '公章设置保存失败'
  } finally {
    if (sequence === billSettingsSequence) billSettingsSaving.value = false
  }
}

async function downloadBillFile(format) {
  const bill = activeBill.value
  if (!bill || mergePreview.value || isMergedSource(bill)) return
  const loadingFile = format === 'xlsx' ? billingExportLoading : billPdfLoading
  billExportError.value = ''
  loadingFile.value = true
  try {
    const blob = await downloadCustomerBill(normalizedCustomerId.value, bill.batch_id, format, props.customerAccountActor, billDetailSort.value)
    if (activeBill.value === bill) saveBillingBlob(blob, `${bill.settlement_no}.${format}`)
  } catch (err) {
    if (activeBill.value === bill) billExportError.value = err.message || '账单导出失败'
  } finally {
    loadingFile.value = false
  }
}

function saveBillingBlob(blob, filename) {
  const url = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = filename
  anchor.click()
  window.setTimeout(() => URL.revokeObjectURL(url), 1000)
}

function createBillingIdempotencyKey() {
  return globalThis.crypto?.randomUUID?.() || `bill-${Date.now()}-${Math.random().toString(36).slice(2)}`
}

async function handleBillingError(err, refresh = false) {
  const changed = /preview changed|changed or unavailable/.test(err.message)
  error.value = changed ? '所选费用已变化或不可出账，请重新勾选并核对预览' : billingErrorMessage(err.message)
  if (changed) resetBillingSelection()
  if (changed || refresh) await loadBillingWorkspace(billingPage.value)
}

function billingErrorMessage(message) {
  const text = String(message || '')
  if (text.includes('at least one billing source')) return '请选择至少一笔可出账费用'
  if (text.includes('permission') || text.includes('capability')) return '当前客户未开通出账权限'
  return text || '出账失败，请刷新后重试'
}

async function loadFulfillmentOrders(page=1) {
 inlineOrders.reset()
 const id=normalizedCustomerId.value, sequence=++orderLoadSequence
 if(!id)return
 fulfillmentOrdersLoading.value=true;error.value=''
 try { const data=await loadFulfillmentOrdersData(id,page);if(sequence===orderLoadSequence && id===normalizedCustomerId.value)assignFulfillmentOrders(data) }
 catch(err){if(sequence===orderLoadSequence)error.value=err.message || '加载履约客户订单失败'}
 finally{if(sequence===orderLoadSequence)fulfillmentOrdersLoading.value=false}
}

function loadFulfillmentOrdersData(customerId, page = 1) {
  return fetchCustomerFulfillmentOrders(customerId, { page, limit: fulfillmentOrdersLimit.value, q: orderSearch.value, queue: orderQueue.value })
}

function handleFulfillmentOrdersPagination({ page, pageSize }) {
  fulfillmentOrdersLimit.value = normalizePageSize(pageSize)
  loadFulfillmentOrders(page)
}

function assignFulfillmentOrders(data = {}) {
  fulfillmentOrders.value = Array.isArray(data?.rows) ? data.rows : []
  fulfillmentOrdersSummary.value = data?.summary || {}
  fulfillmentOrdersPage.value = Number(data?.page || fulfillmentOrdersPage.value || 1)
  fulfillmentOrdersLimit.value = normalizePageSize(data?.limit || fulfillmentOrdersLimit.value)
  fulfillmentOrdersHasPrev.value = Boolean(data?.has_prev)
  fulfillmentOrdersHasNext.value = Boolean(data?.has_next)
  const currentID = Number(activeOrderSummary.value?.id || 0)
  if (currentID > 0) {
    const refreshed = fulfillmentOrders.value.find((row) => Number(row.id) === currentID)
    if (refreshed) activeOrderSummary.value = { ...refreshed }
  }
}

async function openFulfillmentOrderDetail(row) {
  const orderId = Number(row?.id || 0), customerID=normalizedCustomerId.value, sequence=++orderDetailSequence
  if (!orderId) return
  activeOrderSummary.value = { ...row }
  activeOrderDetail.value = null
  orderDetailError.value = ''
  orderDetailDrawerOpen.value = true
  orderDetailLoading.value = true
  try {
    const data = await fetchCustomerFulfillmentOrderDetail(orderId)
    if(sequence!==orderDetailSequence || customerID!==normalizedCustomerId.value)return
    activeOrderDetail.value = data?.edit_data || null
  } catch (err) {
    if(sequence===orderDetailSequence)orderDetailError.value = err.message || '加载订单明细失败'
  } finally {
    if(sequence===orderDetailSequence)orderDetailLoading.value = false
  }
}

function closeOrderDetailDrawer() {
  orderDetailSequence++
  orderDetailDrawerOpen.value = false
  activeOrderSummary.value = null
  activeOrderDetail.value = null
  orderDetailError.value = ''
  orderDetailLoading.value = false
}

function toggleSalesOrder(row, checked) {
  const id = Number(row?.id || 0)
  if (!id || row?.is_void) return
  selectedSalesOrders.value = checked ? [...new Set([...selectedSalesOrders.value, id])] : selectedSalesOrders.value.filter(value => value !== id)
}
function openCombinedSalesOrder() {
  if (selectedSalesOrders.value.length < 2 || selectedSalesOrders.value.length > 100) return
  activeSalesOrderID.value = 0
  activeSalesOrderIDs.value = [...selectedSalesOrders.value]
  salesOrderDrawerOpen.value = true
}
function openSalesOrderDrawer(row) {
  const id = Number(row?.id || 0)
  if (!id) return
  activeSalesOrderID.value = id
  activeSalesOrderIDs.value = []
  salesOrderDrawerOpen.value = true
}

function closeSalesOrderDrawer() {
  salesOrderDrawerOpen.value = false
  activeSalesOrderID.value = 0
  activeSalesOrderIDs.value = []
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

function chargeTypeLabel(value) {
  if (value === 'processing_work') return '代加工'
  if (value === 'purchase_processing') return '购豆代加工'
  return settlementChargeOptions.value.find(row => row.value === value)?.label || businessLabel(value)
}

function recipientOptionLabel(option) {
  const label = [option?.receiver_name, option?.receiver_phone].filter(Boolean).join(' ')
  return label || option?.receiver_address || ''
}

function recipientOptionMeta(option) {
  return [option?.receiver_address, option?.last_order_no, option?.last_used_at].filter(Boolean).join(' / ')
}

function recipientOptionValue(option) {
  return [option?.receiver_phone, option?.receiver_address, option?.last_order_no].filter(Boolean).join('|')
}

const recipientOptionsForOrderEntry = computed(() => {
  return (recipientOptions.value || []).map(r => ({
    key: `${r.receiver_phone}|${r.receiver_address}`,
    label: r.receiver_name || '',
    phone: r.receiver_phone || '',
    address: r.receiver_address || '',
  }))
})

function onFulfillmentOrderSaved() {
  // 表单已显示提交结果，队列不必等概览和设置刷新完毕。
  loadAll({ parallelOrders: dispatchMode.value === 'on_demand' })
}

async function onDirectShipCancelled() { closeOrderDetailDrawer(); ok.value = '代发已取消，预订与未结算费用已释放'; await loadAll() }

function orderFeeLines(row) {
  return customerFulfillmentOrderFees(row)
}

function isShipped(row) {
  return String(row?.ship_status || '').includes('已发货')
}

function money(value) {
  return Number(value || 0).toFixed(2)
}

function optionNumericValue(option) {
  return Number(option?.id || 0)
}

function rememberOverviewCustomer(data) {
  const id = Number(data?.customer_id || 0)
  if (!id || !data?.customer_name) return
  if (customerOptions.value.some((row) => Number(row.id) === id)) return
  customerOptions.value = [
    { id, name: data.customer_name, active: true },
    ...customerOptions.value,
  ]
}

function openManual() {
  window.dispatchEvent(new CustomEvent('kferp:navigate-view', {
    detail: { key: 'customerFulfillmentManual' },
  }))
}

async function refreshConfirmationOrder() { const id=activeOrderSummary.value?.id; await loadFulfillmentOrders(fulfillmentOrdersPage.value); if(id){ const row=fulfillmentOrders.value.find(row=>Number(row.id)===Number(id)); if(row) await openFulfillmentOrderDetail(row) } }
let stopConfirmationRefresh
onConfirmationMount(() => { stopConfirmationRefresh=visibleOrderRefresh(async () => {
 if(financeOnly.value || !normalizedCustomerId.value || loading.value || inlineDetail.id)return
 if(['orders','dispatch'].includes(activeTab.value))return loadFulfillmentOrders(fulfillmentOrdersPage.value)
 const id=normalizedCustomerId.value,sequence=customerLoadSequence
 try {const data=await (props.customerAccountActor ? apiGet('/api/customer-processing/portal/fulfillment/overview') : fetchCustomerFulfillmentOverview(id));if(id===normalizedCustomerId.value && sequence===customerLoadSequence)overview.value=data || {}} catch { /* keep the last successful view; manual refresh exposes an error */ }
}) })
onConfirmationUnmount(() => { inlineOrders.reset(); stopConfirmationRefresh?.() })
</script>

<style scoped>
.billing-workspace,
.billing-preview {
  grid-template-columns: minmax(0, 1fr);
}
.billing-workspace .table-scroll {
  overflow-x: auto;
}
.billing-order-date > span {
  display: block;
  margin-bottom: 4px;
  color: #718097;
  font-size: 11px;
}
.billing-count {
  display: grid;
  gap: 3px;
  margin-left: auto;
  font-size: 13px;
  color: #384c5b;
}
.order-totals, .order-selection, .order-selection > div {
  display: flex; align-items: center; flex-wrap: wrap; gap: 8px 16px;
  color: #566a74; font-size: 13px; font-variant-numeric: tabular-nums;
}
.order-totals strong { font-size: 21px; color: #116a45; vertical-align: middle; margin-left: 5px; }
.order-totals span + span { padding-left: 14px; border-left: 1px solid #dce6e2; }
.order-selection { justify-content: space-between; }
.order-selection strong { color: #182b34; font-size: 18px; margin-left: 4px; }
.order-selection .primary { font-size: 14px; }
.billing-preview { scroll-margin-top: 70px; }
@media(max-width: 640px) {
  .order-selection > div { width: 100%; justify-content: space-between; gap: 6px; }
  .order-totals span + span { border-left: none; padding-left: 0; }
}
.billing-count small { font-size: 12px; color: #627486; }
.billing-fee-choice { width: min(100%, 242px); }
.billing-fee-choice select { width: 100%; text-overflow: ellipsis; }
.billing-processing-subtotal {
  flex: 1 0 100%;
  display: flex;
  flex-wrap: wrap;
  gap: 6px 14px;
  align-items: baseline;
  padding-top: 10px;
  border-top: 1px solid #e5ebef;
  font-size: 13px;
  color: #5d7180;
}
.billing-processing-subtotal strong { margin-left: 5px; font-size: 17px; font-variant-numeric: tabular-nums; color: #122e39; }
.billing-processing-subtotal small { font-size: 12px; }
.billing-processing-subtotal button { margin-left: auto; }
@media (max-width: 800px) {
  .billing-count { margin-left: 0; }
  .billing-fee-choice { width: 100%; }
  .billing-period-picker button { padding-inline: 7px; }
}
.embedded-processing { grid-column: 1 / -1; width: 100%; min-width: 0 }

.customer-fulfillment {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.panel {
  background: #fff;
  border: 1px solid #d8dee4;
  border-radius: 8px;
  padding: 14px;
}

.panel-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 12px;
}

.panel-head h2,
.panel-head h3 {
  margin: 0;
}

.panel-head p {
  margin: 4px 0 0;
  color: #64748b;
}

.head-actions .primary.selected { background: #18543a; box-shadow: 0 0 0 2px #b7d9c5; }

.head-actions {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
  justify-content: flex-end;
}

.toolbar,
.settlement-row {
  display: flex;
  flex-wrap: wrap;
  align-items: end;
  gap: 10px;
  margin-top: 10px;
}

.settlement-period-picker { display:flex; gap:6px; }
.settlement-period-picker button.active { background:#e8f6ed; border-color:#b9dfc4; color:#278456; }
.settlement-charge-types { flex:1 1 100%; display:flex; flex-wrap:wrap; gap:8px 16px; border:1px solid #e1e7ee; border-radius:8px; margin:0; padding:10px 12px; }
.settlement-charge-types legend { color:#718097; font-size:12px; padding:0 5px; }
.settlement-charge-types label { display:flex; align-items:center; gap:6px; font-size:12px; color:#526174; }
.settlement-charge-types input { width:auto; margin:0; }
.settlement-order-preview { flex:1 1 100%; padding:10px 12px; border:1px solid #e1e7ee; border-radius:8px; overflow-x:auto; }
.settlement-order-preview p { margin:0 0 8px; color:#64748b; font-size:12px; }
.fee-confirmed { color:#16834a; font-weight:600; }
.fee-unconfirmed { color:#a66b00; }

.customer-picker-field {
  flex: 1 1 340px;
  max-width: 520px;
}

.account-hint {
  margin: 10px 0 0;
}

label {
  display: grid;
  gap: 4px;
  color: #475569;
  font-size: 13px;
}

input,
textarea {
  min-height: 34px;
  border: 1px solid #cbd5e1;
  border-radius: 6px;
  padding: 6px 8px;
  font: inherit;
}

textarea {
  resize: vertical;
}

select {
  min-height: 34px;
  border: 1px solid #cbd5e1;
  border-radius: 6px;
  padding: 6px 8px;
  background: #fff;
  font: inherit;
}

button {
  min-height: 34px;
  border: 1px solid #cbd5e1;
  border-radius: 6px;
  padding: 6px 12px;
  background: #fff;
  cursor: pointer;
}

button:disabled {
  cursor: not-allowed;
  opacity: .6;
}

.primary {
  border-color: #0f766e;
  background: #0f766e;
  color: #fff;
}

.secondary {
  background: #f8fafc;
}

.direct-ship-form {
  display: grid;
  gap: 12px;
}

.direct-ship-recipient {
  display: grid;
  grid-template-columns: minmax(220px, 1.4fr) auto repeat(3, minmax(130px, 1fr));
  gap: 10px;
  align-items: end;
}

.recipient-paste {
  grid-column: 1 / span 1;
}

.recipient-address {
  grid-column: 1 / -1;
}

.parse-button {
  min-width: 120px;
}

.direct-ship-items {
  display: grid;
  gap: 8px;
  position: relative;
  z-index: 5;
  overflow: visible;
}

.direct-ship-items-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.order-lines-table {
  min-width: 1080px;
  table-layout: fixed;
}

.order-lines-table th:nth-child(1) { width: 260px; }
.order-lines-table th:nth-child(2) { width: 100px; }
.order-lines-table th:nth-child(3) { width: 90px; }
.order-lines-table th:nth-child(4) { width: 130px; }
.order-lines-table th:nth-child(5) { width: 170px; }
.order-lines-table th:nth-child(6) { width: 100px; }
.order-lines-table th:nth-child(7) { width: 240px; }
.order-lines-table th:nth-child(8) { width: 80px; }

.order-lines-table td {
  vertical-align: top;
}

.order-lines-table td :deep(.searchable-select) {
  width: 100%;
}

.order-lines-table td input {
  width: 100%;
}

.price-cell {
  display: flex;
  align-items: center;
  gap: 6px;
}

.price-cell small {
  color: #64748b;
  font-size: 12px;
  white-space: nowrap;
}

.discount-cell {
  display: grid;
  gap: 6px;
}

.discount-cell select,
.discount-cell input {
  width: 100%;
}

.line-total {
  display: grid;
  gap: 2px;
  color: #475569;
  font-size: 12px;
}

.line-total strong {
  color: #0f172a;
  font-size: 14px;
}

.subtotal-cell {
  font-weight: 700;
  color: #0f172a;
}

.tier-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.tier-chip {
  border: 1px solid #cbd5e1;
  border-radius: 999px;
  padding: 2px 8px;
  font-size: 12px;
  color: #475569;
  background: #fff;
}

.tier-chip.active {
  border-color: #0f766e;
  color: #0f766e;
  font-weight: 600;
}

.direct-ship-footer {
  display: grid;
  grid-template-columns: minmax(140px, 220px) minmax(120px, 180px) minmax(280px, 1fr);
  gap: 12px;
  align-items: end;
}

.grand-total {
  align-self: center;
}

.note-field {
  min-width: 0;
}

.danger {
  border-color: #fecaca;
  color: #b91c1c;
}

.link-button {
  min-height: 28px;
  border: 0;
  padding: 0;
  color: #0f766e;
  background: transparent;
  font-weight: 600;
}

.ops-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(320px, 1fr));
  gap: 12px;
  margin-top: 12px;
}

.ops-panel {
  border: 1px solid #d8dee4;
  border-radius: 8px;
  padding: 12px;
  background: #f8fafc;
}
.direct-ship-panel { grid-column:1/-1;order:-1; }

.external-user-form {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(160px, 1fr));
  gap: 10px;
  align-items: end;
  margin-bottom: 12px;
}

.external-users-table {
  min-width: 860px;
}

.password-row {
  display: grid;
  grid-template-columns: minmax(120px, 1fr) 72px;
  gap: 6px;
}

.grid-2 {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(420px, 1fr));
  align-items: start;
  gap: 14px;
}

.grid-2 :deep(.data-panel) {
  min-width: 0;
  overflow-x: auto;
}

.table-wrap {
  overflow: visible;
}

table {
  width: 100%;
  min-width: 560px;
  border-collapse: collapse;
  table-layout: fixed;
  font-size: 13px;
}

th,
td {
  border-bottom: 1px solid #e2e8f0;
  height: 40px;
  padding: 8px 10px;
  text-align: left;
  vertical-align: top;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

th {
  color: #475569;
  background: #f8fafc;
  font-weight: 600;
}

td {
  color: #1f2937;
}

.muted {
  color: #64748b;
}

.empty {
  padding: 12px 0;
}

.empty-row {
  text-align: center;
}

.fulfillment-orders-panel { min-width: 0; }
.fulfillment-orders-panel > .table-wrap { overflow-x: auto; }
.fulfillment-orders-table { table-layout: auto; }

.expandable-order { cursor: pointer; }
.expandable-order:hover { outline: 1px solid #c4d8cb; outline-offset: -1px; }
.inline-open { box-shadow: inset 4px 0 #26734d; }
.order-number-cell { display: flex; align-items: center; gap: 5px; white-space: nowrap; }
button.inline-toggle { min-height: 26px; min-width: 26px; padding: 0; border: 1px solid #c8d6cc; background: #f5faf6; color: #286343; flex: none; }
.inline-toggle:focus-visible { outline: 2px solid #26734d; outline-offset: 2px; }
.fulfillment-orders-table .inline-detail-row > td { padding: 0 8px 12px; background: #f6faf7; overflow: visible; white-space: normal; }

.order-link {
  border: 0;
  padding: 0;
  min-height: 0;
  background: transparent;
  color: #0f766e;
  font-weight: 700;
}

.cell-meta {
  margin-top: 4px;
  color: #64748b;
  font-size: 12px;
}

.stacked-text {
  display: grid;
  gap: 4px;
  white-space: normal;
}

.stacked-text strong {
  color: #0f172a;
  font-size: 13px;
}

.stacked-text span {
  color: #64748b;
  font-size: 12px;
  word-break: break-all;
}

.receiver-cell span {
  word-break: break-word;
}

.fee-stack {
  display: grid;
  gap: 4px;
}

.fee-line {
  display: flex;
  justify-content: space-between;
  gap: 8px;
  color: #475569;
  font-size: 12px;
}

.fee-line strong {
  color: #0f172a;
}

.fee-line.emphasized {
  font-weight: 700;
}

.status-stack {
  display: grid;
  gap: 4px;
  white-space: normal;
  color: #475569;
  font-size: 12px;
}

.actions-inline {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.order-detail-drawer-mask,
.sales-order-drawer-mask,
.delivery-note-drawer-mask {
  position: fixed;
  inset: 0;
  z-index: 40;
  display: flex;
  justify-content: flex-end;
  background: rgba(15, 23, 42, 0.28);
}

.order-detail-drawer,
.sales-order-drawer,
.delivery-note-drawer {
  width: min(1120px, 100vw);
  height: 100%;
  overflow-y: auto;
  background: #fff;
  box-shadow: -18px 0 44px rgba(15, 23, 42, 0.18);
}

.order-detail-drawer {
  width: min(840px, 100vw);
  padding: 18px;
}

.drawer-head {
  display: flex;
  align-items: start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 16px;
}

.drawer-head h3 {
  margin: 0;
}

.drawer-head p {
  margin: 4px 0 0;
  color: #64748b;
}

.drawer-body {
  display: grid;
  gap: 14px;
}

.drawer-section {
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  padding: 12px;
  background: #f8fafc;
}

.drawer-section h4 {
  margin: 0 0 10px;
  font-size: 15px;
}

.detail-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px 12px;
  color: #334155;
  font-size: 13px;
}

.wide-item {
  grid-column: 1 / -1;
}

.delivery-warehouse {
  overflow-wrap: anywhere;
}

.drawer-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.drawer-table-wrap {
  margin-top: 8px;
}

.drawer-table {
  min-width: 640px;
}

.error,
.ok {
  margin-top: 10px;
  padding: 8px 10px;
  border-radius: 6px;
}

.error {
  background: #fef2f2;
  color: #b91c1c;
}

.ok {
  background: #ecfdf5;
  color: #047857;
}

@media (max-width: 520px) {
  .grid-2 {
    grid-template-columns: minmax(0, 1fr);
  }

  .detail-grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .direct-ship-recipient,
  .direct-ship-footer {
    grid-template-columns: 1fr;
  }

  .recipient-paste,
  .recipient-address {
    grid-column: auto;
  }

  .direct-ship-items-head {
    flex-direction: column;
    align-items: stretch;
  }
}
/* Product Creator workspace surface: quiet hierarchy, stable modules, tables first. */
.customer-fulfillment{padding:24px;background:#f7f9fb;color:#142033;gap:0;min-height:calc(100vh - 120px);box-sizing:border-box}.workspace-header{padding:4px 0 22px}.workspace-heading{display:flex;justify-content:space-between;gap:20px;align-items:center}.eyebrow{font-size:12px;color:#718097;margin:0 0 10px}.workspace-heading h2{font-size:27px;letter-spacing:-.7px;line-height:1.25;margin:0;color:#142033}.workspace-subtitle{font-size:14px;color:#718097;margin:10px 0 0}.head-actions{display:flex;gap:8px;align-items:center;flex-wrap:wrap}.icon-button{display:inline-flex;align-items:center;justify-content:center;gap:7px;font-size:12px}.customer-context{display:flex;align-items:end;gap:20px;margin-top:24px;flex-wrap:wrap}.customer-picker-field{width:300px;min-width:240px}.customer-picker-field>span{font-size:11px;color:#718097;margin-bottom:3px}.customer-service-tags{display:flex;align-items:center;gap:8px;flex-wrap:wrap;min-height:36px}.service-tag{border-radius:5px;padding:5px 8px;background:#e8f6ed;color:#278456;font-size:11px}.configuration-caption{font-size:11px;color:#718097;margin-left:5px}.module-tabs{display:flex;gap:26px;border-bottom:1px solid #e1e7ee;margin:0 0 4px}.module-tabs button{border:0;border-bottom:2px solid transparent;background:none;border-radius:0;color:#718097;padding:12px 4px;font-size:14px;min-width:50px}.module-tabs button.active{border-bottom-color:#278456;color:#278456;font-weight:650}.module-toolbar{display:flex;justify-content:space-between;align-items:center;gap:16px;margin:24px 0 18px}.module-toolbar h3{font-size:20px;margin:0 0 7px}.module-toolbar p{font-size:12px;color:#718097;margin:0}.workspace-empty{display:flex;align-items:center;flex-direction:column;padding:100px 20px;color:#718097;text-align:center}.workspace-empty h3{font-size:18px;color:#142033;font-weight:600}.workspace-empty p{font-size:13px}.workspace-message{margin-top:16px}.readonly-notice{font-size:12px;color:#718097;background:#eef1f5;border-radius:7px;padding:12px;margin:0 0 16px}.panel{border-color:#e1e7ee;padding:20px;border-radius:10px}.primary{background:#278456;border-color:#278456}.secondary{color:#526174;border-color:#e1e7ee}.action-panel{margin:18px 0}.ops-grid{grid-template-columns:1fr}.ops-panel{background:#fff;border:0;padding:0}.ops-panel>h3{display:none}.grid-2{margin:18px 0 0;gap:16px}.grid-2:empty{display:none}.fulfillment-orders-panel{margin-top:18px;order:0}.fulfillment-orders-table th{background:#f7f9fb;font-weight:500;color:#718097}.fulfillment-orders-table td{border-color:#edf0f4;padding-top:16px;padding-bottom:16px}.order-link,.link-button,.text-link{color:#278456}.order-filters{display:flex;align-items:center;justify-content:space-between;gap:12px;margin:18px 0;flex-wrap:wrap}.queue-tabs{display:flex;gap:4px;flex-wrap:wrap}.queue-tabs button{background:transparent;border:0;color:#718097;font-size:12px}.queue-tabs button.active{background:#e8f6ed;color:#278456}.order-search{display:flex;gap:6px}.order-search input{min-width:160px;font-size:12px}.fee-summary-grid{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:14px}.fee-summary-grid>div{background:#fff;border:1px solid #e1e7ee;border-radius:9px;padding:18px}.fee-summary-grid span{font-size:12px;color:#718097}.fee-summary-grid strong{display:block;font-size:23px;margin:14px 0;font-weight:600}.fee-summary-grid small{font-size:11px;color:#718097}td>small{display:block;color:#718097;font-size:11px;margin-top:5px}.fulfillment-settings-mask{position:fixed;inset:0;z-index:1000;background:#14203340;display:flex;justify-content:flex-end}.fulfillment-settings-drawer{width:min(660px,96vw);height:100%;background:white;padding:28px;box-sizing:border-box;overflow-y:auto;box-shadow:-8px 0 40px #14203312}.fulfillment-settings-drawer h3{margin:4px 0;font-size:23px}.fulfillment-settings-drawer .drawer-head{padding:0 0 18px;border-bottom:1px solid #e1e7ee}.fulfillment-settings-drawer .drawer-head p{margin:0;font-size:12px;color:#718097}.settings-intro{font-size:12px;color:#718097;line-height:1.8;margin:20px 0}.settings-switch{display:flex;background:#f7f9fb;border-radius:7px;padding:4px;gap:4px;margin-bottom:20px}.settings-switch button{flex:1;border:0;background:none;color:#718097;font-size:12px}.settings-switch .active{background:white;color:#278456;box-shadow:0 1px 3px #14203312}.text-link{background:none;border:0;margin-top:20px;padding:0;font-size:12px}button:focus-visible,input:focus-visible{outline:2px solid #278456;outline-offset:3px}@media(max-width:1000px){.workspace-heading,.module-toolbar{align-items:flex-start;flex-direction:column}.fee-summary-grid{grid-template-columns:repeat(2,1fr)}.grid-2{grid-template-columns:1fr}}@media(max-width:650px){.customer-fulfillment{padding:16px}.module-tabs{gap:12px}.customer-picker-field{width:100%}.workspace-heading h2{font-size:24px}.fulfillment-settings-drawer{padding:20px}}
.fulfillment-orders-table{min-width:860px}.fulfillment-orders-table .amount-column{text-align:right;white-space:nowrap}.fulfillment-orders-table td{vertical-align:middle;padding-top:14px;padding-bottom:14px}.fulfillment-orders-table .receiver-cell{max-width:270px}.receiver-address{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;max-width:270px}.receiver-cell strong>span{font-weight:400;color:#718097;margin-left:6px}.order-status-label{display:inline-block;background:#f1f4f7;color:#526174;border-radius:4px;padding:4px 7px;font-size:11px;white-space:nowrap}.order-status-label.status-complete{color:#278456;background:#e8f6ed}.compact-order-actions{flex-wrap:nowrap;gap:12px}.cell-meta{margin-top:7px;font-size:11px;color:#718097}.fulfillment-orders-panel>.panel-head p{font-size:12px}.fulfillment-orders-panel>.panel-head h3{font-size:17px}.fulfillment-orders-panel{margin-top:10px}
 .billing-summary-grid{grid-template-columns:repeat(3,minmax(0,1fr));margin:0 0 18px}.billing-summary-grid>div{padding:16px 18px}.billing-summary-grid strong{margin:9px 0 0}.billing-workspace{display:grid;gap:14px;margin:0 0 18px}.billing-tabs,.billing-period-picker{display:flex;align-items:center;gap:6px;flex-wrap:wrap}.billing-tabs{border-bottom:1px solid #e1e7ee;padding-bottom:10px}.billing-tabs button,.billing-period-picker button{background:transparent;border:0;color:#718097;border-radius:6px;padding:8px 12px;font-size:12px}.billing-tabs button.active,.billing-period-picker button.active{background:#e8f6ed;color:#278456;font-weight:600}.billing-filters{display:flex;align-items:end;gap:12px;flex-wrap:wrap}.billing-filters label{min-width:160px}.billing-filters label span{display:block;color:#718097;font-size:11px;margin-bottom:4px}.billing-table{min-width:920px;width:100%;border-collapse:collapse}.billing-table th{background:#f7f9fb;color:#718097;font-size:11px;font-weight:550;white-space:nowrap}.billing-table td,.billing-table th{border-bottom:1px solid #edf0f4;padding:10px 9px;text-align:left}.billing-table td{font-size:12px;vertical-align:middle}.billing-table input[type=checkbox]{width:auto}.billing-pagination{display:flex;justify-content:flex-end;align-items:center;gap:8px;color:#718097;font-size:12px}.billing-preview{border:1px solid #d8e4dc;border-radius:9px;background:#fbfefc;padding:16px;display:grid;gap:12px}.billing-preview>.panel-head{margin:0}.billing-preview h4,.bill-pdf-settings h4{margin:0;font-size:15px}.billing-category-totals{display:flex;gap:8px;flex-wrap:wrap}.billing-category-totals span{background:#eef6f0;color:#267a4e;border-radius:5px;padding:5px 8px;font-size:11px}.billing-seal-pages{display:flex;gap:10px;flex-wrap:wrap;color:#526174;font-size:12px}.billing-seal-pages label{display:inline-flex;align-items:center;gap:5px}.billing-seal-pages input{width:auto}.billing-bill-mask{z-index:1200}.billing-bill-drawer{width:min(1160px,100vw);box-sizing:border-box;padding:20px;overflow-wrap:anywhere}.billing-bill-summary{display:flex;gap:16px;flex-wrap:wrap;padding:12px 0;color:#526174;font-size:15px}.billing-bill-summary span:first-child{font-weight:650;color:#142033}.bill-pdf-settings{border-top:1px solid #e1e7ee;padding-top:16px;display:grid;gap:12px}.order-row-unpaid{background:#fff1f0;color:#b42318}.order-row-unpaid td{border-color:#f7d4d1}.order-row-unpaid .cell-meta,.order-row-unpaid .receiver-cell strong>span{color:#b42318}.order-row-unpaid .order-status-label.status-unpaid{color:#b42318;background:#fee4e2}.order-row-complete{background:#e8f6ed;color:#278456}.order-row-complete td{border-color:#d8efdf}.order-status-label.status-unpaid{color:#b42318;background:#fee4e2}
@media(max-width:800px){.billing-summary-grid{grid-template-columns:1fr}.billing-filters{align-items:stretch}.billing-bill-drawer{padding:12px}.billing-bill-summary{gap:9px}}
.bill-payment-mask{position:fixed;inset:0;z-index:1300;display:flex;align-items:center;justify-content:center;background:#14203380;padding:16px}.bill-payment-dialog{width:min(420px,100%);background:#fff;box-sizing:border-box;display:grid;gap:14px}.bill-payment-dialog h3,.bill-payment-dialog p{margin:0}.bill-payment-dialog label{display:grid;gap:6px}.bill-payment-dialog .head-actions{justify-content:flex-end}
 .processing-product { display:flex;justify-content:space-between;gap:16px;align-items:center;padding:16px 0;border-bottom:1px solid #e5ebef }
.processing-product:last-child { border-bottom:0 }
.processing-product h4,.processing-product p { margin:0 }
.processing-product p { margin-top:5px;color:#596b79 }

.bill-merge-tools, .issued-actions, .issued-check, .merge-confirm {
  display: flex; align-items: center; gap: 8px 14px;
}
.bill-merge-tools, .issued-actions, .merge-confirm { flex-wrap: wrap; }
.bill-merge-tools { margin-left: auto; font-size: 14px; font-variant-numeric: tabular-nums; }
.bill-merge-tools strong { color: #176742; font-size: 17px; }
.issued-check { gap: 9px; color: inherit; font: inherit; }
.issued-check span { overflow-wrap: anywhere; }
.issued-check input[type=checkbox] { width: 16px; min-width: 16px; height: 16px; margin: 0; accent-color: #187549; cursor: pointer; }
.issued-check input:disabled { cursor: default; }
.issued-mobile { display: none; }
.issued-list .issued-picked { background: #eff9f3; }
.issued-list .bill-credit { display: block; margin-top: 3px; }
.bill-merge-sources summary { cursor: pointer; color: #235a48; font-weight: 600; }
.merge-source-list { margin-top: 8px; padding: 0 12px; border-radius: 6px; background: #f5f8f7; }
.merge-source-list > div {
  display: grid; grid-template-columns: 1.35fr repeat(4,minmax(0,1fr)); gap: 6px 14px;
  align-items: baseline; padding: 10px 0; color: #3c515d; font-size: 13px; font-variant-numeric: tabular-nums;
}
.merge-source-list > div + div { border-top: 1px solid #dce6e2; }
.merge-source-list span { text-align: right; }
.merge-confirm {
  position: sticky; bottom: 0; z-index: 1; justify-content: space-between;
  margin-top: 18px; padding: 14px 0; background: #fff; border-top: 1px solid #dce6e2;
}
.merge-confirm p { margin: 6px 0 0; font-size: 14px; line-height: 1.5; }
.merge-confirm strong { font-size: 16px; color: #176742; }
@media (max-width: 880px) {
  .merge-source-list > div { grid-template-columns: repeat(2, minmax(0,1fr)); }
  .merge-source-list strong { grid-column: 1 / -1; }
  .merge-source-list span { text-align: left; }
  .merge-confirm { position: static; }
  .bill-merge-tools { width: 100%; justify-content: space-between; }
}
.issued-list { container: issued / inline-size; font-variant-numeric: tabular-nums; }
.issued-list .billing-table th { background: #254c42; color: #fff; font-size: 13px; }
.issued-list .billing-table td { font-size: 14px; }
.issued-list tbody tr:hover { background: #f6f9f8; }
.issued-list td[data-label="未收"] { font-weight: 650; color: #176742; }
@container issued (width > 920px) {
  .issued-list :is(th, td):nth-child(n+4):nth-child(-n+6) { text-align: right; white-space: nowrap; }
  .issued-list .billing-table { table-layout: auto; }
  .issued-list .billing-table th { height: auto; vertical-align: middle; }
  .issued-list .billing-table td { overflow-wrap: anywhere; white-space: normal; }
  .issued-list .billing-table td:first-child { width: 21%; }
  .issued-list .billing-table td:last-child { width: 18%; }
  .issued-list .billing-table :is(th, td):nth-child(n+4):nth-child(-n+7) { white-space: nowrap; }
  .issued-actions button { white-space: nowrap; }
}
@container issued (max-width: 920px) {
  .issued-list .billing-table { display: block; min-width: 0; }
  .issued-list thead { display: none; }
  .issued-list .select-issued thead, .issued-list .select-issued thead tr { display: block; padding: 0; border: 0; }
  .issued-list .select-issued thead th:first-child { display: block; height: auto; margin-bottom: 10px; border-radius: 6px; }
  .issued-list .select-issued thead th:not(:first-child), .issued-header, .issued-list .select-issued td[data-label="账单号"]::before { display: none; }
  .issued-mobile { display: inline; }
  .issued-list tbody { display: grid; gap: 16px; }
  .issued-list tr { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 10px; border: 1px solid #d5e1dc; border-radius: 8px; padding: 12px; }
  .issued-list .billing-table td { grid-column: 1 / -1; font-size: 16px; border: 0; padding: 0; height: auto; white-space: normal; overflow-wrap: anywhere; }
  .issued-list td[data-label]::before { content: attr(data-label); font-size: 14px; color: #526574; margin-right: 8px; }
  .issued-list .billing-table td:nth-child(n+4):nth-child(-n+6) { grid-column: span 1; }
  .issued-list td:nth-child(n+4):nth-child(-n+6)::before { display: block; }
  .issued-list td[data-label="操作"]::before { display: none; }
  .issued-list td:last-child { display: flex; flex-wrap: wrap; gap: 8px 18px; }
  .issued-list .link-button { padding: 6px 0; font-size: 16px; }
}
.billing-bill-mask ~ .sales-order-drawer-mask { z-index: 1201; }
.billing-bill-drawer .panel-head { margin-bottom: 4px; }
.billing-bill-drawer .panel-head p { font-size: 14px; }
.billing-bill-drawer .billing-bill-summary {
  align-items: center;
  padding: 12px 0 16px;
  border-bottom: 1px solid #e0e7e5;
  font-variant-numeric: tabular-nums;
}
.billing-bill-summary strong { color: #176742; }
.billing-bill-summary .bill-credit, .issued-list .bill-credit { color: #95501b; }
.billing-bill-summary small { margin-left: auto; color: #617282; }
.billing-bill-drawer > details { margin-top: 12px; font-size: 14px; }
.bill-tools { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px; margin: 14px 0 10px; }
.bill-tools .billing-period-picker { font-size: 14px; color: #334c44; }
.bill-tools .billing-period-picker button { font-size: 14px; }
.bill-tools .head-actions { justify-content: flex-start; }
.bill-note, .bill-tools .muted, .bill-pdf-settings .muted { color: #617282; font-size: 13px; line-height: 1.6; }
.bill-note { margin: 12px 0 18px; }
.bill-layout-notice { margin: 0; color: #86511a; font-size: 14px; }
@media (max-width: 650px) {
  .billing-bill-summary small { width: 100%; }
  .bill-tools .head-actions { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); width: 100%; }
  .bill-tools .head-actions button { padding-inline: 3px; }
}
@media(max-width:650px){
  .billing-workspace.panel, .billing-preview { padding: 10px; }
  .billing-preview .panel-head, .billing-bill-drawer .panel-head { flex-wrap: wrap; }
  .billing-category-totals span, .billing-preview .head-actions button { font-size: 14px; }
  .module-tabs{overflow-x:auto;max-width:100%;gap:10px}
  .module-tabs button{flex:0 0 auto;white-space:nowrap}
  .panel{min-width:0}
}
</style>
