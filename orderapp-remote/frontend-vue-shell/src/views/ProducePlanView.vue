<template>
  <div
    class="page"
    :class="{ 'detail-open': !!(productionPlanDetail || productionPlanSplitDrawer || replan.open), embedded: props.embedded }"
    @pointerdown="startTableScrollDrag"
    @pointermove="moveTableScrollDrag"
    @pointerup="stopTableScrollDrag"
    @pointercancel="stopTableScrollDrag"
  >
    <ProductionTopNav v-if="!props.embedded && !props.customerContextId && !replan.open" active-key="producePlan" />

    <div v-if="replan.open" class="production-plan-workspace-shell">
      <ProductionReplanWorkspace
        :preview="replan.preview"
        :available-rows="replan.availableRows"
        :selected-keys="Object.keys(replan.selected).filter(key => replan.selected[key])"
        :loading="replan.loading"
        :saving="replan.saving"
        :error="replan.error"
        @back="closeProductionReplan"
        @toggle="toggleProductionReplanDemand"
        @preview="previewProductionReplan"
        @commit="commitProductionReplan"
      />
    </div>

    <div v-else-if="productionPlanSplitDrawer && productionPlanCapacityActive" class="production-plan-workspace-shell production-plan-capacity-shell">
      <div v-if="productionPlanSplitDrawerDraft" :class="['supply-status', { 'supply-error': productionSupplyError }]" role="status">{{ productionSupplyStatus }} <button v-if="productionSupplyError" type="button" @click="syncProductionPlanSupply">重试</button></div>
      <ProductionPlanCapacityWorkspace
        :detail="productionPlanSplitDrawer"
        :rows="productionPlanSplitRows"
        :capacities="workstationCapacities"
        :preview="productionPlanSplitPreview"
        :loading="productionPlanSplitDrawerLoading"
        :preview-loading="productionPlanSplitPreviewLoading"
        :saving="productionPlanSplitDrawerSaving"
        :error="productionPlanSplitDrawerError"
        :preview-error="productionPlanSplitPreviewError"
        :dirty="productionPlanSplitDirty"
        :needs-supply-recheck="productionPlanSplitNeedsSupplyRecheck"
        :submission-ready="!!productionPlanDetail?.readiness?.can_submit"
        @back="returnToMaterialPreparation"
        @refresh="loadProductionPlanSplitPreview"
        @save="saveProductionPlanSplitDrawer(false)"
        @confirm="confirmProductionPlanSplitWorkspace"
        @submit="submitFromCapacityWorkspace"
        @auto="autoSplitProductionPlanDrawerOperation"
        @add="addProductionPlanDrawerSplit"
        @remove="removeProductionPlanDrawerSplit"
        @capacity-change="changeProductionPlanDrawerSplitCapacity"
        @batch-change="changeProductionPlanDrawerSplitBatchCount"
        @quantity-change="changeProductionPlanDrawerSplitQuantity"
        @take-all="takeAllProductionPlanDrawerBatches"
        @workstations-updated="refreshSplitWorkstations"
        @split-change="(split, next) => Object.assign(split, next)"
        @preset-saved="addSavedCapacityPreset"
      >
        <template #semi-finished>
        <ProductionPlanSemiFinishedStock v-if="productionPlanSplitDrawerDraft && productionPlanSplitDrawer.source_type !== 'stock'" :detail="productionPlanSplitDrawer" :allow-transfer="true" :disabled="productionPlanSplitDirty || productionPlanSplitDrawerSaving || productionSupplySyncing" @editing="semiFinishedEditing = $event" @updated="applySemiFinishedStockPlan" />
        </template>
      </ProductionPlanCapacityWorkspace>
    </div>

    <section v-else-if="productionPlanDetail?.partial_view" class="production-plan-workspace-shell panel">
      <div class="panel-head">
        <button type="button" class="secondary" @click="closeProductionPlanDetail">返回计划记录</button>
        <strong>{{ productionPlanDetail.plan_no }} · {{ productionPlanStatusLabel(productionPlanDetail.status) }}</strong>
      </div>
      <p>这份计划还包含其他归属的产出。这里只显示当前客户的明细，整单操作请切回工厂总览。</p>
      <div v-if="productionPlanDetailLoading">正在加载计划明细…</div>
      <div v-if="productionPlanDetailError" class="error">{{ productionPlanDetailError }}</div>
      <div class="table-wrap">
        <table>
          <thead><tr><th>计划产出</th><th>数量</th><th>需求订单</th><th>目标仓库</th></tr></thead>
          <tbody>
            <tr v-for="item in productionPlanDetail.items" :key="item.id">
              <td>{{ item.output_name || item.product_name }}</td>
              <td>{{ item.output_qty ? item.output_qty + ' ' + item.output_unit : productionPlanItemQuantitySummary(item) }}</td>
              <td>{{ item.order_nos || '—' }}</td>
              <td>{{ targetWarehouseLabel(item.target_warehouse) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <div v-else-if="productionPlanDetail" class="production-plan-workspace-shell">
      <div v-if="productionPlanSelectable(productionPlanDetail)" :class="['supply-status', { 'supply-error': productionSupplyError }]" role="status">{{ productionSupplyStatus }} <button v-if="productionSupplyError" type="button" @click="syncProductionPlanSupply">重试</button></div>
      <ProductionPlanSemiFinishedStock v-if="productionPlanSelectable(productionPlanDetail) && productionPlanDetail.source_type !== 'stock'" :detail="productionPlanDetail" :disabled="productionPlanDetailDirty || productionPlanDetailSaving || productionSupplySyncing" @editing="semiFinishedEditing = $event" @updated="applySemiFinishedStockPlan" />
      <ProductionPlanDetailWorkspace
        :detail="productionPlanDetail"
        :warehouses="warehouses"
        :loading="productionPlanDetailLoading"
        :error="productionPlanDetailError"
        :saving="productionPlanDetailSaving || saving"
        :dirty="productionPlanDetailDirty"
        :notice="notice"
        @reload="reloadProductionPlanDetail"
        @back="closeProductionPlanDetail"
        @save="saveProductionPlanDetailDraft"
        @submit="submitProductionPlanDetail"
        @next-capacity="advanceToProductionCapacity"
        @material-stock="source => openPlanTransferDrawer('stock', source)"
        @material-transfer="source => openPlanTransferDrawer('single', source)"
        @supply-reviewed="plan => applySemiFinishedStockPlan(plan, 'recalculate')"
        @bulk-material-transfer="openPlanTransferDrawer('bulk')"
        @refresh="refreshProductionPlanDetailSupply"
        @cancel="cancelProductionPlanDraft(productionPlanDetail, 'detail')"
        @replan="beginProductionReplan"
        @navigate="navigateProductionView"
        @source-change="selectComponentSourceOption"
        @adjust-source="(source, allocations) => adjustPreparationSource(source, allocations, 'detail')"
        @warehouse-change="changeProductionPlanDetailWarehouse"
      />
      <ProductionPlanTransferDrawer v-if="productionPlanTransferDrawer" :detail="productionPlanDetail" :source="productionPlanTransferDrawer.source" :mode="productionPlanTransferDrawer.mode" :warehouses="warehouses" @close="productionPlanTransferDrawer = null" @updated="syncProductionPlanSupply" @adjust="savePlanTransferAdjustment" />
    </div>

    <section class="panel plan-page-head">
      <div class="panel-head">
        <div>
          <div class="creation-title"><h1>新建生产计划</h1><span class="creation-badge">尚未创建草稿</span></div>
          <p>选择订单需求，核对缺口后创建草稿，再完善生产安排。</p>
        </div>
        <div class="panel-head-actions">
          <button class="secondary" type="button" @click="scrollToPlanRecords">计划记录</button>
          <button class="secondary" type="button" @click="navigateProductionView('productionManual')">操作说明</button>
          <button class="secondary" type="button" @click="load(false)" :disabled="loading">刷新</button>
        </div>
      </div>
      <div v-if="error" class="error">{{ error }}</div>
      <div v-if="notice" ref="planNotice" class="ok" role="status">{{ notice }}</div>
      <div v-if="stockTip" class="ok direct-ship-tip">
        <div>
          <strong>{{ stockTip }}</strong>
          <span>库存充足订单在录单保存时确认是否使用成品批次；确认使用后进入“库存待发货”，可直接发货。</span>
        </div>
        <button class="secondary" type="button" @click="openShipReadyOrders">去订单列表直接发货</button>
      </div>

    </section>

    <section class="panel production-step-panel">
      <div class="production-steps" aria-label="生产计划步骤">
        <button
          v-for="(step, index) in planSteps"
          :key="step.key"
          type="button"
          class="production-step"
          :class="{ active: step.key === currentPlanStepKey, done: index < currentPlanStepIndex }"
          @click="handlePlanStepClick(step.key)"
        >
          <span>{{ index + 1 }}</span>
          <strong>{{ step.label }}</strong>
        </button>
      </div>
    </section>

    <section class="creation-summary" aria-label="本次计划摘要">
      <IconClipboardList :size="28" aria-hidden="true" />
      <div><strong>{{ currentPlanStepKey === 'reviewGap' ? reviewConclusion : selectedDemandGroups.length ? '本次已选 ' + selectedQuantityLabel : '选择本次需要生产的订单需求' }}</strong>
      <span>{{ selectedDemandGroups.length }} 个商品 · {{ selectedSpecCount }} 种规格 · {{ creationOrderCount }} 张订单{{ currentPlanStepKey === 'reviewGap' ? ' · 库存与在产已分开核对' : '' }}</span></div>
    </section>

    <section v-if="currentPlanStepKey === 'selectDemand'" class="planning-workbench demand-selection-workspace">
      <section class="panel demand-panel">
      <details class="advanced-filters">
        <summary>筛选需求</summary>
        <div class="filters">
        <label>
          <span>开始日期</span>
          <input v-model.trim="filters.from" placeholder="YYYY-MM-DD" />
        </label>
        <label>
          <span>结束日期</span>
          <input v-model.trim="filters.to" placeholder="YYYY-MM-DD" />
        </label>
        <label>
          <span>客户ID</span>
          <input v-model.trim="filters.customer_id" :readonly="!!props.customerContextId" placeholder="例如 123" />
        </label>
        <label>
          <span>需求状态</span>
          <select v-model="demandStatusFilter" aria-label="需求状态：全部 / 待计划 / 生产中 / 生产完成" @change="load(false)">
            <option v-for="option in demandStatusOptions" :key="option.value || 'all'" :value="option.value">{{ option.label }}</option>
          </select>
        </label>
        <label>
          <span>需求来源</span>
          <select v-model="demandSourceFilter"><option value="">全部来源</option><option value="customer_processing">加工订单</option><option value="sales_order">销售订单</option></select>
        </label>
        </div>
      </details>
        <div class="panel-head">
          <div class="section-title section-title-with-checkbox">
            <input
              ref="insufficientHeaderCheckbox"
              class="bulk-checkbox"
              type="checkbox"
              :checked="allInsufficientSelected"
              :disabled="!insufficientSelection.total"
              :aria-checked="insufficientSelection.indeterminate ? 'mixed' : String(insufficientSelection.checked)"
              aria-label="全选库存不足商品"
              @change="toggleAllInsufficient($event.target.checked)"
            />
            <span>{{ demandPanelTitle }}</span>
          </div>
          <div class="panel-head-actions">
            <span class="muted">已选 {{ insufficientSelection.selectedCount }} / {{ insufficientSelection.total }}</span>
            <input v-model.trim="demandKeyword" class="demand-search" type="search" placeholder="搜索商品、客户或订单号" aria-label="搜索当前状态下的生产需求，支持 PJ 加工订单号" />
          </div>
        </div>
        <p class="muted demand-lookup-note">查历史订单时，需求状态选“全部”后搜索订单号。计划完工后，请在订单履约进度中核对整单发货条件。</p>
        <section v-if="visiblePendingRequests.length" class="pending-processing" aria-label="待安排客户订单">
          <h3>待安排客户订单 · {{ visiblePendingRequests.length }} 单</h3>
          <p v-if="canArrangePendingRequest">下单时的库存仅供参考。请先核对物料，确认本批数量后再安排生产。</p>
          <p v-else>下单时的库存仅供参考。请联系有生产操作权限的同事核料并安排生产。</p>
          <ul>
            <li v-for="request in visiblePendingRequests" :key="request.request_id">
              <div>
                <button v-if="canOpenPendingRequest" class="link-button" type="button" @click="openPendingRequest(request)">{{ request.request_no }}</button>
                <strong v-else>{{ request.request_no }}</strong>
                <small>{{ request.customer_name }} · {{ request.created_at }}</small>
              </div>
              <div>{{ request.product_name }}<strong>待安排 {{ request.pending_qty }} {{ request.unit }}</strong></div>
              <div>
                <small>上次核料快照</small>
                <span v-for="(item, index) in request.shortages" :key="index">{{ item.name }} 缺 {{ item.shortage }} {{ item.unit }}</span>
                <small v-if="!request.shortages?.length">上次未记录缺料</small>
              </div>
              <button v-if="canArrangePendingRequest" class="secondary compact" type="button" :disabled="loading || saving" @click="pendingReview = request">核对物料</button>
            </li>
          </ul>
        </section>
        <ProductionProcessingReview
          v-if="pendingReview && canArrangePendingRequest"
          :key="pendingReview.request_id"
          :request="pendingReview"
          :customer-context-id="props.customerContextId"
          @close="pendingReview = null"
          @arranged="onProcessingArranged"
        />
        <div class="table-wrap drag-scroll-wrap" aria-label="待生产需求横向滚动表格">
          <table class="demand-table" data-auto-pagination="off">
            <thead>
              <tr>
                <th>选择</th>
                <th>商品</th>
                <th>订单号</th>
                <th>来源 / 客户</th>
                <th>规格</th>
                <th>需求数量</th>
                <th>可用库存</th>
                <th>缺口</th>
                <th>状态 / 关联计划</th>
              </tr>
            </thead>
            <tbody>
              <template v-for="group in pagedDemandGroups" :key="group.key">
                <tr class="demand-product-row" :class="{ 'row-selected': productionDemandSelectionState(group.rows, selected).selectedCount > 0 }">
                  <td><input type="checkbox" :aria-label="`选择商品 ${group.product}`" :checked="productionDemandSelectionState(group.rows, selected).checked" :indeterminate="productionDemandSelectionState(group.rows, selected).indeterminate" :aria-checked="productionDemandSelectionState(group.rows, selected).indeterminate ? 'mixed' : String(productionDemandSelectionState(group.rows, selected).checked)" :disabled="!productionDemandSelectionState(group.rows, selected).total" @change="toggleDemandGroup(group.rows, $event.target.checked)" /></td>
                  <td><button class="secondary compact" type="button" :aria-expanded="!collapsedDemandGroups[group.key]" @click="collapsedDemandGroups[group.key] = !collapsedDemandGroups[group.key]">{{ collapsedDemandGroups[group.key] ? '展开' : '收起' }} {{ group.product }}</button></td>
                  <td class="demand-orders">{{ group.order_nos }}</td><td>{{ demandGroupSourceLabel(group.rows) }}</td>
                  <td>{{ group.specs.length }} 种规格</td><td>{{ group.need_label }}<small v-if="group.need_weight_label">{{ group.need_weight_label }}</small></td><td>{{ group.available_label }}</td><td><strong>{{ group.gap_label }}</strong></td><td></td>
                </tr>
                <template v-if="!collapsedDemandGroups[group.key]">
                  <tr v-for="spec in group.specs" :key="spec.key" :class="{ 'row-selected': productionDemandSelectionState(spec.rows, selected).selectedCount > 0 }">
                    <td><input type="checkbox" :aria-label="`选择规格 ${group.product} ${spec.label}`" :checked="productionDemandSelectionState(spec.rows, selected).checked" :indeterminate="productionDemandSelectionState(spec.rows, selected).indeterminate" :aria-checked="productionDemandSelectionState(spec.rows, selected).indeterminate ? 'mixed' : String(productionDemandSelectionState(spec.rows, selected).checked)" :disabled="!productionDemandSelectionState(spec.rows, selected).total" @change="toggleDemandGroup(spec.rows, $event.target.checked)" /></td>
                    <td class="muted">{{ group.product }}</td>
                    <td class="demand-orders"><details><summary>{{ spec.order_nos || '订单明细' }}</summary>
                      <div v-for="row in spec.rows" :key="productionDemandSelectionKey(row)" class="demand-order-detail" :title="row.demand_status !== 'unplanned' ? '已进入生产计划的需求不可重复生成计划' : ''">
                        <template v-if="row.order_details?.length"><div v-for="detail in row.order_details" :key="detail.order_item_id">{{ detail.order_no }} · {{ detail.customer_name || '工厂' }} · {{ detail.quantity }} {{ detail.sales_unit }}</div></template>
                        <div v-else>{{ row.order_nos }} · {{ productionSalesQuantityLabel([row]) }}</div>
                        <small>{{ row.target_warehouse || '' }} {{ row.blocking_reason || '' }} {{ row.production_plan_no || '' }}</small>
                      </div>
                    </details></td><td><strong>{{ demandSourceLabel(spec.rows[0]) }}</strong><small>{{ [...new Set(spec.rows.map(row => row.customer_name).filter(Boolean))].join('、') || '工厂' }}</small></td>
                    <td>{{ spec.label }}</td><td>{{ spec.need_label }}<small v-if="spec.need_weight_label">{{ spec.need_weight_label }}</small></td><td>{{ spec.available_label }}</td><td><strong>{{ spec.gap_label }}</strong></td>
                    <td class="demand-status-cell">
                      <span v-for="status in [...new Set(spec.rows.map(row => row.blocking_reason ? '配置异常' : productionDemandStatusLabel(row.demand_status)))]" :key="status" class="status">{{ status }}</span>
                      <button v-for="related in spec.plans"
                        :key="related.production_plan_id" class="link-button plan-no-button" type="button"
                        @click="openProductionPlanDetail({ id: related.production_plan_id })">{{ related.production_plan_no }}</button>
                      <p v-for="reason in productionDemandBlockingReasons(spec.rows)" :key="reason" class="demand-blocking-reason">{{ reason }}</p>
                    </td>
                  </tr>
                </template>
              </template>
              <tr v-if="!filteredStockInsufficientRows.length">
                <td colspan="9" class="muted">{{ visiblePendingRequests.length ? '暂无可直接勾选的需求' : demandPanelEmptyText }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <PaginationControls v-model:page="demandPage" v-model:page-size="demandPageSize" :total="demandGroups.length" />
      </section>
      <aside class="creation-sidebar">
        <div class="sidebar-heading"><h2>本次选择</h2><span>{{ selectedSpecCount }} 种规格</span></div>
        <p>按商品规格核对，需要时可以移除。</p>
        <div v-if="!selectedSpecCount" class="selection-empty">还没有选择需求<br /><small>勾选左侧商品或规格开始</small></div>
        <template v-for="group in selectedDemandGroups" :key="group.key">
          <article v-for="spec in group.specs" :key="spec.key" class="selected-spec">
            <div><strong>{{ group.product }}</strong><span>{{ spec.label }} · {{ spec.need_label }}</span><small>{{ demandSourceLabel(spec.rows[0]) }} · {{ spec.rows[0]?.customer_name || '工厂' }} · {{ spec.rows[0]?.target_warehouse || '成品仓' }}</small><small>BOM 规格 #{{ spec.rows[0]?.bom_spec_id || '-' }} · 申请要求新增生产，现货不冲减客户申请数量</small></div>
            <button type="button" class="text-action" :disabled="saving" :aria-label="`移除 ${group.product} ${spec.label}`" @click="toggleDemandGroup(spec.rows, false)">移除</button>
          </article>
        </template>
        <div class="sidebar-note"><IconCheck :size="18" aria-hidden="true" /><span>这里的选择还没有生成单据。下一步先核对库存和生产缺口。</span></div>
      </aside>
    </section>

    <section v-if="currentPlanStepKey === 'reviewGap'" class="gap-review-workspace">
      <div class="gap-review-main">
      <section class="panel gap-section">
        <div class="gap-section-head">
          <div>
            <h2>商品缺口</h2>
            <p>这些商品需要安排生产，订单数量按销售规格冻结。</p>
          </div>
          <span class="count-badge">{{ reviewProductRows.length }} 个规格</span>
        </div>
        <div v-if="previewError" class="error">
          {{ previewError }}
          <button class="secondary compact" type="button" :disabled="previewLoading" @click="loadSelectedPlanPreview">重试预览</button>
        </div>
        <div v-if="previewLoading" class="muted preview-loading">正在核对库存、在产供应和生产用料...</div>
        <div v-else class="table-wrap drag-scroll-wrap" aria-label="商品缺口表格">
          <table class="gap-product-table" data-auto-pagination="off">
            <thead><tr><th>商品</th><th>规格</th><th>订单需求</th><th>现货覆盖</th><th>待生产</th><th>关联订单</th></tr></thead>
            <tbody>
              <tr v-for="row in reviewProductRows" :key="row.key">
                <td><strong>{{ row.product }}</strong></td>
                <td>{{ row.spec_label || '按订单规格' }}</td>
                <td>{{ row.need_label }}</td>
                <td>{{ row.available_label }}</td>
                <td><strong class="shortage-text">{{ row.gap_label }}</strong></td>
                <td>
                  <details>
                    <summary>{{ row.order_count }} 张订单</summary>
                    <div v-for="detail in row.order_details" :key="`${detail.order_id}-${detail.order_no}`" class="demand-order-detail">
                      {{ detail.order_no }} · {{ detail.customer_name || '工厂' }} · {{ detail.quantity }} {{ detail.sales_unit }}
                    </div>
                  </details>
                </td>
              </tr>
              <tr v-if="!reviewProductRows.length"><td colspan="6" class="muted">暂无可生产的商品缺口</td></tr>
            </tbody>
          </table>
        </div>
      </section>

      <section class="panel gap-section">
        <div class="gap-section-head material-section-head">
          <div>
            <h2>生产用料</h2>
            <p>系统已经逐层核对全部用料，只展示你需要处理的结果。</p>
          </div>
          <div class="material-filters" aria-label="生产用料筛选">
            <button v-for="option in materialFilterOptions" :key="option.key" type="button" :class="['filter-chip', { active: materialFilter === option.key }]" @click="materialFilter = option.key">
              {{ option.label }} {{ option.count }}
            </button>
          </div>
        </div>
        <div class="table-wrap drag-scroll-wrap" aria-label="生产用料缺口表格">
          <table class="gap-material-table" data-auto-pagination="off">
            <thead><tr><th>生产用料</th><th>用于</th><th>需要数量</th><th>现货覆盖</th><th>在产覆盖</th><th>剩余缺口</th><th>处理方式</th></tr></thead>
            <tbody>
              <tr v-for="row in visibleMaterialRows" :key="row.key">
                <td><strong>{{ row.name }}</strong></td>
                <td class="muted">{{ row.usage_label }}</td>
                <td>{{ row.required_label }}</td>
                <td>{{ row.stock_label }}</td>
                <td>{{ row.inflight_label }}</td>
                <td><strong :class="{ 'shortage-text': row.shortage_qty > 0 }">{{ row.shortage_label }}</strong></td>
                <td><span :class="['material-decision', `decision-${row.status}`]">{{ row.status_label }}</span></td>
              </tr>
              <tr v-if="!visibleMaterialRows.length"><td colspan="7" class="muted">此分类暂无生产用料</td></tr>
            </tbody>
          </table>
        </div>
      </section>

      </div>
      <aside class="creation-sidebar">
        <div class="sidebar-heading"><h2>创建前核对</h2><span>预览</span></div>
        <p>核对生产结论，再创建草稿完善安排。</p>
        <article :class="['review-check', { warning: !!previewError }]">
          <IconAlertCircle v-if="previewError" :size="21" /><IconCheck v-else :size="21" />
          <div><strong>订单与生产配置</strong><span>{{ previewLoading ? '正在核对…' : previewError ? '需要处理配置或刷新重试' : reviewProductRows.length ? '已核对，可创建草稿' : '暂无可创建的生产需求' }}</span></div>
        </article>
        <article class="review-check"><IconClipboardList :size="21" /><div><strong>需制造</strong><span>{{ materialStatusCounts.manufacture }} 项用料将安排生产</span></div></article>
        <article :class="['review-check', { warning: materialStatusCounts.purchase > 0 }]"><IconAlertCircle :size="21" /><div><strong>待补料</strong><span>{{ materialStatusCounts.purchase }} 项，可先创建草稿，开工前补齐</span></div></article>
        <article class="review-check"><IconCheck :size="21" /><div><strong>库存或在产覆盖</strong><span>{{ materialStatusCounts.satisfied + materialStatusCounts.waiting }} 项，无需重复安排</span></div></article>
        <div class="sidebar-note">创建后自动生成备料建议，可调整工位和批次，提交后才会生成工单。</div>
      </aside>
    </section>

    <!-- Creation ends here; every saved plan uses the detail workspace above. -->

    <section v-if="planRecordsOpen" class="panel" id="plan-records" data-plan-records>
      <div class="panel-head">
        <h2>生产计划单据</h2>
        <button class="secondary" type="button" @click="loadProductionPlans" :disabled="loading">刷新单据</button>
      </div>
      <div class="filters production-plan-filters">
        <label>
          <span>状态</span>
          <select v-model="productionPlanFilters.status" @change="loadProductionPlans">
            <option value="">全部</option>
            <option value="draft">草稿</option>
            <option value="submitted">已提交工单</option>
            <option value="in_progress">生产中</option>
            <option value="completed">已完成</option>
            <option value="cancelled">已取消</option>
            <option value="stopped">已停止剩余生产</option>
          </select>
        </label>
        <label>
          <span>时间类型</span>
          <select v-model="productionPlanFilters.time_field" @change="loadProductionPlans">
            <option value="created_at">创建时间</option>
            <option value="submitted_at">提交时间</option>
            <option value="completed_at">完成时间</option>
          </select>
        </label>
        <label>
          <span>开始日期</span>
          <input v-model.trim="productionPlanFilters.from" type="date" />
        </label>
        <label>
          <span>结束日期</span>
          <input v-model.trim="productionPlanFilters.to" type="date" />
        </label>
        <button class="secondary filter-action" type="button" @click="loadProductionPlans" :disabled="loading">过滤</button>
      </div>
      <div class="actions plan-list-actions">
        <button class="primary" type="button" @click="submitSelectedProductionPlans" :disabled="saving || !hasSelectedProductionPlans">提交生成工单</button>
      </div>
      <div class="table-wrap drag-scroll-wrap" aria-label="生产计划单据横向滚动表格">
        <table>
          <thead>
            <tr>
              <th>
                <input
                  ref="productionPlanHeaderCheckbox"
                  class="bulk-checkbox"
                  type="checkbox"
                  :checked="allProductionPlansSelected"
                  :disabled="!productionPlanSelection.total"
                  :aria-checked="productionPlanSelection.indeterminate ? 'mixed' : String(productionPlanSelection.checked)"
                  aria-label="全选草稿生产计划"
                  @change="toggleAllProductionPlans($event.target.checked)"
                />
              </th>
              <th>计划号</th>
              <th>来源</th>
              <th>状态</th>
              <th>行数</th>
              <th>创建人</th>
              <th>提交人</th>
              <th>时间</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="plan in productionPlans" :key="plan.id" :id="'production-plan-record-' + plan.id" :class="{ 'row-selected': Number(plan.id) === lastViewedProductionPlanID }">
              <td>
                <input
                  class="bulk-checkbox"
                  type="checkbox"
                  :checked="!!selectedProductionPlans[String(plan.id)]"
                  :disabled="!productionPlanSelectable(plan)"
                  :aria-label="`选择生产计划 ${plan.plan_no}`"
                  @change="toggleProductionPlan(plan, $event.target.checked)"
                />
              </td>
              <td><button class="link-button plan-no-button" type="button" @click="openProductionPlanDetail(plan)">{{ plan.plan_no }}</button></td>
              <td>{{ plan.source_type || '-' }}</td>
              <td><span :class="['status', `status-${productionPlanStatusTone(plan.status)}`]">{{ productionPlanStatusLabel(plan.status) }}</span></td>
              <td>{{ plan.item_count || 0 }}<small v-if="plan.partial_view">仅当前客户</small></td>
              <td>{{ plan.created_by || '-' }}</td>
              <td>{{ plan.submitted_by || '-' }}</td>
              <td><small>建 {{ plan.created_at || '-' }}</small><small>交 {{ plan.submitted_at || '-' }}</small><small>完 {{ plan.completed_at || '-' }}</small><small>撤 {{ plan.cancelled_at || '-' }}</small></td>
              <td class="row-actions">
                <button class="secondary compact" type="button" @click="openProductionPlanDetail(plan)">详情</button>
                <button v-if="productionPlanSelectable(plan)" class="secondary compact" type="button" @click="openProductionPlanSplitDrawer(plan)">编辑拆分</button>
                <button v-if="productionPlanSelectable(plan)" class="danger compact" type="button" @click="cancelProductionPlanDraft(plan, 'list')" :disabled="saving || loading">撤销草稿</button>
              </td>
            </tr>
            <tr v-if="!productionPlans.length">
              <td colspan="9" class="muted">暂无生产计划单据</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <div v-if="productionPlanDetail" class="drawer-backdrop" @click.self="closeProductionPlanDetail">
      <aside class="production-plan-detail-drawer" aria-label="生产计划单据详情">
        <div class="drawer-head">
          <div>
            <div class="muted">生产计划单据</div>
            <h2>{{ productionPlanDetail.plan_no || '-' }}</h2>
          </div>
          <div class="drawer-head-actions">
            <span :class="['status', `status-${productionPlanStatusTone(productionPlanDetail.status)}`]">{{ productionPlanStatusLabel(productionPlanDetail.status) }}</span>
            <button v-if="productionPlanSelectable(productionPlanDetail)" class="secondary compact" type="button" @click="openProductionPlanSplitDrawer(productionPlanDetail)">编辑拆分</button>
            <button v-if="productionPlanSelectable(productionPlanDetail)" class="danger compact" type="button" @click="cancelProductionPlanDraft(productionPlanDetail, 'detail')" :disabled="saving || loading">撤销草稿</button>
            <button v-if="productionPlanCanCancelSubmitted(productionPlanDetail)" class="danger compact" type="button" @click="cancelSubmittedProductionPlan(productionPlanDetail, 'detail')" :disabled="saving || loading">取消计划</button>
            <button class="secondary compact" type="button" @click="closeProductionPlanDetail">关闭</button>
          </div>
        </div>
        <div v-if="productionPlanDetailError" class="error">{{ productionPlanDetailError }}</div>
        <div v-if="productionPlanDetailLoading" class="muted drawer-loading">正在加载单据详情...</div>
        <template v-else>
          <section class="detail-section">
            <div class="section-title">单据头</div>
            <dl class="detail-grid">
              <div><dt>计划号</dt><dd>{{ productionPlanDetail.plan_no || '-' }}</dd></div>
              <div><dt>来源</dt><dd>{{ productionPlanDetail.source_type || '-' }}</dd></div>
              <div><dt>状态</dt><dd>{{ productionPlanStatusLabel(productionPlanDetail.status) }}</dd></div>
              <div><dt>创建</dt><dd>{{ productionPlanDetail.created_by || '-' }} / {{ productionPlanDetail.created_at || '-' }}</dd></div>
              <div><dt>提交</dt><dd>{{ productionPlanDetail.submitted_by || '-' }} / {{ productionPlanDetail.submitted_at || '-' }}</dd></div>
              <div><dt>完成</dt><dd>{{ productionPlanDetail.completed_at || '-' }}</dd></div>
              <div><dt>撤销</dt><dd>{{ productionPlanDetail.cancelled_at || '-' }}</dd></div>
            </dl>
          </section>

          <section class="detail-section">
            <div class="section-title">计划行</div>
            <div class="table-wrap drag-scroll-wrap" aria-label="计划行横向滚动表格">
              <table class="detail-table">
                <thead>
                  <tr>
                    <th>产出对象</th>
                    <th>目标仓库</th>
                    <th>来源订单</th>
                    <th>规格/单位</th>
                    <th>生产缺口</th>
                    <th>计划投料</th>
                    <th>计划产出</th>
                    <th>BOM</th>
                    <th>工艺路线摘要</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="item in productionPlanDetail.items || []" :key="item.id">
                    <td>{{ formatWorkOrderTypedOutput(item) }}</td>
                    <td class="target-warehouse-cell">
                      <div v-if="productionPlanSelectable(productionPlanDetail)" class="target-warehouse-editor">
                        <select v-model="item.target_warehouse" :disabled="targetWarehouseSavingItemID === Number(item.id || 0)">
                          <option value="">选择目标仓库</option>
                          <option v-for="warehouse in warehouses" :key="warehouse.code" :value="warehouse.code">{{ warehouse.name }}（{{ warehouse.code }}）</option>
                        </select>
                        <button class="secondary compact" type="button" @click="saveProductionPlanItemTargetWarehouse(item)" :disabled="targetWarehouseSavingItemID === Number(item.id || 0) || !item.target_warehouse">保存</button>
                      </div>
                      <span v-else>{{ targetWarehouseLabel(item.target_warehouse) }}</span>
                    </td>
                    <td class="muted">{{ item.order_nos || '-' }}</td>
                    <td>{{ planItemSpecLabel(item) }}</td>
                    <td>{{ productionPlanLegacyGramLabel(item.gap_g) }}</td>
                    <td>{{ productionPlanLegacyGramLabel(item.planned_g) }}</td>
                    <td>{{ productionPlanLegacyGramLabel(item.planned_output_g) }}</td>
                    <td>{{ planItemBomLabel(item) }}</td>
                    <td>{{ planItemRouteSummary(item) }}</td>
                  </tr>
                  <tr v-if="!(productionPlanDetail.items || []).length">
                    <td colspan="9" class="muted">暂无计划行</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </section>

          <section class="detail-section">
            <div class="section-title">物料需求汇总</div>
            <div class="table-wrap drag-scroll-wrap" aria-label="物料需求汇总横向滚动表格">
              <table class="detail-table compact-table">
                <thead>
                  <tr>
                    <th>物料</th>
                    <th>需求数量</th>
                    <th>单位</th>
                    <th>类型</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="item in productionPlanDetail.material_summary || []" :key="`${item.name}-${item.unit}-${item.component_type || ''}`">
                    <td>{{ item.name }}</td>
                    <td>{{ item.qty }}</td>
                    <td>{{ item.unit || '-' }}</td>
                    <td>{{ materialTypeLabel(item) }}</td>
                  </tr>
                  <tr v-if="!(productionPlanDetail.material_summary || []).length">
                    <td colspan="4" class="muted">暂无物料需求汇总</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </section>

          <section v-if="(productionPlanDetail.component_sources || []).length" class="detail-section">
            <div class="section-title">组件来源仓</div>
            <div class="muted section-hint">每个最终库存输入都必须选择来源仓库和货主。上游工单产出的组件会继承上游目标仓，无需重复选择。</div>
            <div class="table-wrap drag-scroll-wrap" aria-label="生产计划组件来源仓横向滚动表格">
              <table class="detail-table component-source-table">
                <thead>
                  <tr>
                    <th>计划产出</th>
                    <th>BOM组件</th>
                    <th>需求</th>
                    <th>来源仓库与货主</th>
                    <th>可用/缺口</th>
                    <th>操作</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="source in productionPlanDetail.component_sources || []" :key="componentSourceKey(source)">
                    <td>{{ componentSourcePlanItemLabel(productionPlanDetail, source) }}</td>
                    <td>{{ source.component_name || '-' }}</td>
                    <td>{{ componentSourceRequiredLabel(source) }}</td>
                    <td>
                      <select v-if="productionPlanSelectable(productionPlanDetail)" :value="componentSourceSelectedKey(source)" :disabled="componentSourceSavingID === Number(source.id || 0)" @change="selectComponentSourceOption(source, $event.target.value)">
                        <option value="">请选择来源仓库和货主</option>
                        <option v-for="option in source.options || []" :key="componentSourceOptionKey(option)" :value="componentSourceOptionKey(option)">{{ componentSourceOptionLabel(option) }}</option>
                      </select>
                      <span v-else>{{ componentSourceSelectedLabel(source) }}</span>
                    </td>
                    <td>{{ componentSourceAvailabilityLabel(source) }}</td>
                    <td><button v-if="productionPlanSelectable(productionPlanDetail)" class="secondary compact" type="button" @click="saveProductionPlanComponentSource(productionPlanDetail, source, 'detail')" :disabled="componentSourceSavingID === Number(source.id || 0) || !source.source_warehouse">保存</button></td>
                  </tr>
                </tbody>
              </table>
            </div>
          </section>

          <section v-if="productionPlanDetailManufacturingRows.length" class="detail-section">
            <div class="section-title">递归产出、库存覆盖与上游依赖</div>
            <div class="table-wrap drag-scroll-wrap" aria-label="生产计划递归产出横向滚动表格">
              <table class="detail-table manufacturing-dependency-table">
                <thead>
                  <tr>
                    <th>层级</th>
                    <th>对象类型</th>
                    <th>产出/缺口对象</th>
                    <th>总需求</th>
                    <th>库存覆盖</th>
                    <th>净缺口</th>
                    <th>补足方式</th>
                    <th>上游依赖</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="node in productionPlanDetailManufacturingRows" :key="`detail-${node.key}`" :class="{ 'blocking-node': node.blocking }">
                    <td>{{ node.depth }}</td>
                    <td>{{ node.type_label }}</td>
                    <td :style="{ paddingLeft: `${8 + node.depth * 18}px` }"><strong>{{ node.name }}</strong><small v-if="node.bom_version_id">BOM版本 #{{ node.bom_version_id }}</small></td>
                    <td>{{ manufacturingQtyText(node.required_qty, node.unit) }}</td>
                    <td>{{ manufacturingQtyText(node.stock_covered_qty, node.unit) }}<small v-if="node.inflight_covered_qty > 0">在途 {{ manufacturingQtyText(node.inflight_covered_qty, node.unit) }}</small></td>
                    <td><strong>{{ manufacturingQtyText(node.shortage_qty, node.unit) }}</strong></td>
                    <td>{{ node.action_label }}</td>
                    <td>{{ node.dependency_label }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </section>

          <section class="detail-section">
            <div class="section-title">工艺路线摘要</div>
            <div v-for="item in productionPlanDetail.items || []" :key="`route-${item.id}`" class="route-block">
              <div class="route-title">{{ item.product_name || '-' }} · {{ planItemRouteSummary(item) }}</div>
              <div v-if="processOperations(item).length" class="operation-list">
                <span v-for="op in processOperations(item)" :key="`${item.id}-${op.seq || op.sequence_no || op.operation}`" class="operation-pill">
                  {{ op.seq || op.sequence_no || '-' }}. {{ op.operation || '工序' }} / {{ op.workstation || '工位' }}
                </span>
              </div>
              <div v-else class="muted">暂无工序快照</div>
            </div>
          </section>

          <section class="detail-section">
            <div class="section-title">工艺参数 / 商品生产配置快照</div>
            <div v-for="item in productionPlanDetail.items || []" :key="`config-${item.id}`" class="route-block">
              <div class="route-title">{{ item.product_name || '-' }}</div>
              <div v-if="productionConfigFields(item).length" class="operation-list">
                <span v-for="field in productionConfigFields(item)" :key="`${item.id}-${field.field_key || field.label}`" class="operation-pill">
                  {{ field.label || field.field_key }}：{{ productionConfigValue(field) }}
                </span>
              </div>
              <div v-else class="muted">暂无商品生产配置快照</div>
            </div>
          </section>

          <section class="detail-section">
            <div class="section-title">生成结果</div>
            <div class="result-summary">
              <span>工单 {{ (productionPlanDetail.related_work_orders || []).length }} 张</span>
              <span>工序卡 {{ productionPlanDetail.job_card_count || 0 }} 张</span>
              <button class="secondary compact" type="button" @click="navigateProductionView('workOrders')">进入工单</button>
              <button class="secondary compact" type="button" @click="navigateProductionView('jobCards')">进入工序卡</button>
            </div>
            <div class="table-wrap drag-scroll-wrap" aria-label="生成结果横向滚动表格">
              <table class="detail-table">
                <thead>
                  <tr>
                    <th>工单号</th>
                    <th>产出对象</th>
                    <th>计划投料</th>
                    <th>计划产出</th>
                    <th>状态</th>
                    <th>工序卡</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="wo in productionPlanDetail.related_work_orders || []" :key="wo.id">
                    <td>{{ wo.work_order_no }}</td>
                    <td>{{ formatWorkOrderTypedOutput(wo) }}</td>
                    <td>{{ wo.planned_g || 0 }}</td>
                    <td>{{ wo.planned_output_g || 0 }}</td>
                    <td>{{ workOrderStatusLabel(wo.status) }}</td>
                    <td>{{ wo.job_card_count || 0 }}</td>
                  </tr>
                  <tr v-if="!(productionPlanDetail.related_work_orders || []).length">
                    <td colspan="6" class="muted">尚未生成工单</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </section>
        </template>
      </aside>
    </div>
    <footer v-if="!productionPlanDetail && !productionPlanSplitDrawer" class="creation-footer">
      <div><strong>{{ currentPlanStepKey === 'reviewGap' ? '尚未创建草稿' : selectedSpecCount ? '已选择 ' + selectedSpecCount + ' 种规格 · ' + creationOrderCount + ' 张订单' : '请选择本次需要生产的需求' }}</strong>
      <span>{{ currentPlanStepKey === 'reviewGap' ? '创建后设置用料来源、工位和批次，提交后生成工单。' : '先核对缺口，再创建生产计划草稿。' }}</span></div>
      <div class="creation-footer-actions">
        <button v-if="currentPlanStepKey === 'reviewGap'" class="secondary" type="button" :disabled="saving" @click="returnToDemandSelection">返回选需求</button>
        <button class="primary" type="button" :disabled="saving || previewLoading || loading || !hasSelectedRows || (currentPlanStepKey === 'reviewGap' && (!reviewProductRows.length || !!previewError))" @click="runPlanNextStep">{{ saving ? '正在创建草稿…' : currentPlanStepKey === 'reviewGap' ? '创建草稿并编辑' : '下一步：核对缺口' }}<IconChevronRight :size="17" aria-hidden="true" /></button>
      </div>
    </footer>
  </div>
</template>

<script setup>
import { productionCustomerPath } from '../lib/production-customer.js'
import { processingRequestDestination } from '../lib/customer-processing-workflow.js'
import { actorHasFullViewAccess, isViewAllowed } from '../lib/menu-permissions.js'
import { isCustomerAccountActor } from '../lib/workspace-mode.js'
import { IconClipboardList, IconChevronRight, IconAlertCircle, IconCheck } from '@tabler/icons-vue'
import ProductionSupplyAllocations from '../components/ProductionSupplyAllocations.vue'
import ProductionProcessingReview from '../components/ProductionProcessingReview.vue'
import ProductionPlanDetailWorkspace from '../components/ProductionPlanDetailWorkspace.vue'
import ProductionPlanTransferDrawer from '../components/ProductionPlanTransferDrawer.vue'
import ProductionPlanCapacityWorkspace from '../components/ProductionPlanCapacityWorkspace.vue'
import ProductionPlanSemiFinishedStock from '../components/ProductionPlanSemiFinishedStock.vue'
import ProductionReplanWorkspace from '../components/ProductionReplanWorkspace.vue'
import { computed, nextTick, onActivated, onDeactivated, onBeforeUnmount, onMounted, reactive, ref, watch, watchEffect } from 'vue'
import { apiGet, apiSend } from '../api/client'
import PaginationControls from '../components/PaginationControls.vue'
import ProductionTopNav from '../components/ProductionTopNav.vue'
import {
  groupProductionDemands,
  buildProductionGroupSelection,
  productionSalesQuantityLabel,
  productionDemandBlockingReasons,
  applicableOperationCapacities,
  buildProductionPlanNextActions,
  buildProductionPlanDraftPayload,
  buildOperationCapacityAutoSplits,
  buildCurrentProductionPlanSubmitPayload,
  buildInsufficientSelection,
  buildProductionPlanBatchSubmitPayload,
  buildProductionPlanCreatePayload,
  buildProductionPlanListQuery,
  buildProductionPlanOperationSplitPayload,
  buildProductionPlanItemTargetWarehousePayload,
  buildProductionPlanComponentSourcesPayload,
  buildProductionPlanSelection,
  buildProductionDemandSelection,
  buildProductionDemandSummaryQuery,
  capacityDefaultPlannedQty,
  withCapacityBatchCount,
  selectOperationCapacity,
  takeAllCapacityBatches,
  capacitySplitAvailabilityError,
  capacitySplitMatchesOperation,
  defaultProductionDemandStatusFilter,
  demandGroupSourceLabel,
  demandSourceKey,
  demandSourceLabel,
  operationCapacityAutoSplitError,
  qtyFromGForCapacityUnit,
  productionDemandGapQuantity,
  productionDemandSelectable,
  productionDemandSelectionState,
  productionDemandPanelEmptyText,
  productionDemandPanelTitle,
  productionDemandStatusFilterValue,
  productionDemandStatusLabel,
  productionDemandStatusOptions,
  productionDemandStatusTone,
  productionPlanSteps,
  productionGapProductRows,
  productionGapMaterialRows,
  productionGapConclusion,
  productionPlanBatchSubmitEndpoint,
  productionPlanCancelEndpoint,
  productionPlanCancelTargetsCurrentPlan,
  productionPlanCanCancelSubmitted,
  productionPlanDetailEndpoint as planDetailPath,
  productionPlanDraftEndpoint,
  productionPlanSubmitEndpoint,
  productionPlanOperationSplitsEndpoint,
  productionPlanOperationSplitsPreviewEndpoint,
  productionPlanItemTargetWarehouseEndpoint,
  productionPlanItemComponentSourcesEndpoint,
  productionPlanSelectable,
  productionPlanSelectionState,
  productionPlanItemBomSourceLabel,
  productionPlanItemOutputTargetG,
  productionPlanItemQuantitySummary,
  productionPlanLegacyGramLabel,
  productionPlanStatusLabel,
  productionPlanStatusTone,
  manufacturingPlanRows,
  producePlanKey,
} from '../lib/produce-plan'
import { formatWorkOrderTypedOutput } from '../lib/work-orders'
import { relativeURLForHistory, replaceHistoryURL } from '../lib/url-state'
import { visibleRowsForProductSpecMigration } from '../lib/product-spec-cutover'
import {
  normalizeCapacityCostMethod,
  workstationCapacityOptionLabel,
} from '../lib/workstation-capacity-costing'

const props = defineProps({
  actor: { type: Object, default: null },
  embedded: { type: Boolean, default: false },
  viewParams: { type: Object, default: () => ({}) },
  workspaceMode: { type: String, default: '' },
  customerContextId: { type: [Number, String], default: 0 },
  customerContextLabel: { type: String, default: '' },
})

function productionPlanDetailEndpoint(plan) {
  return productionCustomerPath(planDetailPath(plan), props.customerContextId)
}
const loading = ref(false)
const saving = ref(false)
const previewLoading = ref(false)
const error = ref('')
const notice = ref('')
const previewError = ref('')
const stockTip = ref('')
const rows = ref([])
const pendingProcessingRequests = ref([])
const planRows = ref([])
const initialMaterials = ref([])
const previewSupplyAllocations = ref([])
const manufacturingPlan = ref({ nodes: [], edges: [] })
const productionPlans = ref([])
const currentPlan = ref(null)
const activePlanningStep = ref('selectDemand')
const demandKeyword = ref('')
const demandSourceFilter = ref('')
const materialFilter = ref('all')
let planCreateRequestID = ''
let restoringPlanningLocation = false
let planningViewActive = true
let planningDisposed = false
let detailRequestSeq = 0
let lastPlanningURL = ''
const warehouses = ref([])
const targetWarehouseSavingItemID = ref(0)
const componentSourceSavingID = ref(0)
const workstationCapacities = ref([])
const operationSplits = ref([])
const initialProductionPlanID = typeof window === 'undefined' ? 0 : Number(new URL(window.location.href).searchParams.get('production_plan_id') || 0)
const productionPlanDetail = ref(initialProductionPlanID > 0 ? { id: initialProductionPlanID, items: [] } : null)
const productionPlanDetailLoading = ref(initialProductionPlanID > 0)
const productionPlanDetailError = ref('')
const productionPlanDetailSaving = ref(false)
const productionPlanDetailSavedFingerprint = ref('')
const initialReplanPlanID = typeof window === 'undefined' ? 0 : Number(props.viewParams?.replan_plan_id || new URL(window.location.href).searchParams.get('replan_plan_id') || initialProductionPlanID || 0)
const initialReplanItemID = typeof window === 'undefined' ? 0 : Number(props.viewParams?.replan_item_id || new URL(window.location.href).searchParams.get('replan_item_id') || 0)
const replan = reactive({ open: false, planID: 0, itemIDs: [], revision: 0, preview: null, availableRows: [], selected: {}, loading: false, saving: false, error: '', requestID: '' })
const planRecordsOpen = ref(false)
const lastViewedProductionPlanID = ref(0)
const productionPlanSplitDrawer = ref(null)
const productionPlanCapacityActive = ref(false)
const productionPlanMaterialChangedSinceSplit = ref(false)
const productionPlanTransferDrawer = ref(null)
const productionPlanSplitReturnTarget = ref('')
const productionPlanSplitDrawerLoading = ref(false)
const productionPlanSplitDrawerSaving = ref(false)
const productionPlanSplitDrawerError = ref('')
const productionPlanSplitRows = ref([])
const productionPlanSplitSavedFingerprint = ref('')
const productionPlanSplitPreview = ref(null)
const productionPlanSplitPreviewLoading = ref(false)
const productionPlanSplitPreviewError = ref('')
const productionSupplyStatus = ref('等待核对库存与在产供应')
const productionSupplyError = ref(false)
const productionSupplySyncing = ref(false)
const semiFinishedEditing = ref(false)
let productionSupplyTimer = 0
let submitSupplyReconciliationPending = false
const postSubmitActions = ref([])
const insufficientHeaderCheckbox = ref(null)
const productionPlanHeaderCheckbox = ref(null)
const selected = reactive({})
const collapsedDemandGroups = reactive({})
const demandPage = ref(1)
const demandPageSize = ref(20)
function toggleDemandGroup(rows, checked) {
  replaceSelected(buildProductionGroupSelection(rows, selected, checked))
  resetCurrentPlanForSelection()
  schedulePlanPreview()
}
const selectedProductionPlans = reactive({})
// Versions are retained only after the operator has opened and reconciled a draft.
const reviewedProductionPlanTokens = reactive({})
let previewTimer = 0
let previewRequestSeq = 0
let demandRequestSeq = 0
let planningLocationRequestSeq = 0
let productionPlanSplitPreviewTimer = 0
let productionPlanSplitPreviewRequestSeq = 0
const tableScrollDrag = {
  element: null,
  pointerId: 0,
  startX: 0,
  startY: 0,
  scrollLeft: 0,
  scrollTop: 0,
  dragging: false,
}

const filters = reactive({
  from: '',
  to: '',
  customer_id: '',
  demand_status: defaultProductionDemandStatusFilter(),
})

const demandStatusOptions = productionDemandStatusOptions()
const demandPanelTitle = computed(() => productionDemandPanelTitle(filters.demand_status))
const demandPanelEmptyText = computed(() => productionDemandPanelEmptyText(filters.demand_status))
const demandStatusFilter = computed({
  get: () => filters.demand_status,
  set: (value) => { filters.demand_status = value },
})

const productionPlanFilters = reactive({
  status: '',
  time_field: 'created_at',
  from: '',
  to: '',
  limit: 50,
})

function productionDemandSelectionKey(row) {
	const scoped = String(row?.selection_id || row?.selection_key || '').trim()
	if (scoped) return scoped
  return producePlanKey(row.parent_product_id || row.product_id, row.spec_g, row.bom_spec_id)
}

function isProductionDemandSelected(row) {
  return productionDemandSelectable(row) && !!selected[productionDemandSelectionKey(row)]
}

const planReady = computed(() => planRows.value.length > 0 || (currentPlan.value?.items || []).length > 0)
const computedPlanRows = computed(() => planRows.value || [])
const productionPlanDetailManufacturingRows = computed(() => manufacturingPlanRows(productionPlanDetail.value || {}))
const hasSelectedRows = computed(() => selectedKeys().length > 0)
const stockInsufficientRows = computed(() => rows.value.filter((row) => String(row.blocking_reason || '').trim() || productionDemandGapQuantity(row) > 0 || String(row.demand_status || 'unplanned') !== 'unplanned'))
const filteredStockInsufficientRows = computed(() => {
  const keyword = demandKeyword.value.trim().toLocaleLowerCase('zh-CN')
  // Keep the default queue focused on shortages, but don't discard a covered
  // order before an explicit lookup. Selection still requires a positive gap.
  const visibleRows = keyword || !filters.demand_status ? rows.value : stockInsufficientRows.value
  const sourceRows = demandSourceFilter.value
    ? visibleRows.filter((row) => demandSourceKey(row) === demandSourceFilter.value)
    : visibleRows
  if (!keyword) return sourceRows
  return sourceRows.filter((row) => [
    row.product,
    row.parent_product_name,
    row.order_nos,
    row.customer_name,
    ...(row.order_details || []).flatMap((detail) => [detail.order_no, detail.customer_name]),
  ].some((value) => String(value || '').toLocaleLowerCase('zh-CN').includes(keyword)))
})
// A pending parent has no selectable demand until a batch has been arranged.
const visiblePendingRequests = computed(() => {
  if (!['', 'all', 'unplanned'].includes(filters.demand_status)) return []
  if (demandSourceFilter.value === 'sales_order') return []
  const customerID = Number(props.customerContextId || filters.customer_id)
  const keyword = demandKeyword.value.trim().toLocaleLowerCase('zh-CN')
  return pendingProcessingRequests.value.filter(request => {
    if (!(request.pending_qty > 0) || (customerID && Number(request.customer_id) !== customerID)) return false
    return !keyword || [request.request_no, request.customer_name, request.product_name]
      .some(value => String(value || '').toLocaleLowerCase('zh-CN').includes(keyword))
  })
})
const canOpenPendingRequest = computed(() => !isCustomerAccountActor(props.actor)
  && (actorHasFullViewAccess(props.actor) || isViewAllowed('customerFulfillment', props.actor?.allowed_views || [])))

const pendingReview = ref(null)
const planNotice = ref(null)
const canArrangePendingRequest = computed(() => !isCustomerAccountActor(props.actor)
  && (actorHasFullViewAccess(props.actor) || (props.actor?.permissions || []).some(code => code === '*' || code === 'production.run')))
watch([() => props.customerContextId, () => props.viewParams?.customer_id, canArrangePendingRequest], () => { pendingReview.value = null })

async function onProcessingArranged(order) {
  pendingReview.value = null
  // Hide the old quantity even if the follow-up read fails.
  pendingProcessingRequests.value = pendingProcessingRequests.value.filter(row => row.request_id !== order.id)
  const batch = order.processing_plan?.batches?.at(-1) || order
  notice.value = ['awaiting_schedule', 'pending', 'submitted'].includes(batch.status)
    ? `批次 ${batch.request_no} 已进入「待计划」，请搜索该单号，勾选需求后继续排产。`
    : `已安排批次 ${batch.request_no}，请查看计划记录。`
  await Promise.all([load(false), loadProductionPlans()])
  await nextTick()
  planNotice.value?.scrollIntoView?.({ block: 'nearest' })
}

function openPendingRequest(request) {
  if (!canOpenPendingRequest.value || !request.customer_id || !request.request_id) return
  const { key, params } = processingRequestDestination(request.customer_id, request.request_id)
  navigateProductionView(key, params)
}

const demandGroups = computed(() => groupProductionDemands(filteredStockInsufficientRows.value))
const selectedDemandGroups = computed(() => groupProductionDemands(rows.value.filter(isProductionDemandSelected)))
const selectedSpecCount = computed(() => selectedDemandGroups.value.reduce((count, group) => count + group.specs.length, 0))
const selectedQuantityLabel = computed(() => productionSalesQuantityLabel(rows.value.filter(isProductionDemandSelected)))
const creationOrderCount = computed(() => new Set(rows.value.filter(isProductionDemandSelected).flatMap(row => [
  ...String(row.order_nos || '').split(/[、,]/).filter(Boolean),
  ...(row.order_details || []).map(detail => detail.order_no).filter(Boolean),
])).size)
const pagedDemandGroups = computed(() => demandGroups.value.slice((demandPage.value - 1) * demandPageSize.value, demandPage.value * demandPageSize.value))
watch(() => demandGroups.value.length, total => { demandPage.value = Math.min(demandPage.value, Math.max(1, Math.ceil(total / demandPageSize.value))) })
const insufficientSelection = computed(() => productionDemandSelectionState(filteredStockInsufficientRows.value, selected))
const allInsufficientSelected = computed(() => insufficientSelection.value.checked)
const productionPlanSelection = computed(() => productionPlanSelectionState(productionPlans.value, selectedProductionPlans))
const allProductionPlansSelected = computed(() => productionPlanSelection.value.checked)
const hasSelectedProductionPlans = computed(() => productionPlanSelection.value.selectedCount > 0)
const currentPlanDraft = computed(() => productionPlanSelectable(currentPlan.value))
const productionPlanSplitDrawerDraft = computed(() => productionPlanSelectable(productionPlanSplitDrawer.value))
const productionPlanSplitDirty = computed(() => productionPlanSplitFingerprint(productionPlanSplitRows.value) !== productionPlanSplitSavedFingerprint.value)
const productionPlanSplitNeedsSupplyRecheck = computed(() => productionPlanMaterialChangedSinceSplit.value || (productionPlanSplitDrawer.value?.operation_splits || []).some(row => String(row.note || '').includes('[[SUPPLY_RECHECK_REQUIRED]]')))
const productionPlanDetailDirty = computed(() => {
  if (!productionPlanSelectable(productionPlanDetail.value) || !productionPlanDetailSavedFingerprint.value) return false
  return JSON.stringify(buildProductionPlanDraftPayload(productionPlanDetail.value)) !== productionPlanDetailSavedFingerprint.value
})
const selectedSignature = computed(() => selectedKeys().join('|'))
const activeWorkstationCapacities = computed(() => workstationCapacities.value.filter((row) => String(row.status || 'active') === 'active'))
const planSteps = productionPlanSteps()
const currentPlanStepKey = computed(() => {
  if (activePlanningStep.value === 'reviewGap' && hasSelectedRows.value) return 'reviewGap'
  return 'selectDemand'
})
const currentPlanStepIndex = computed(() => Math.max(0, planSteps.findIndex((step) => step.key === currentPlanStepKey.value)))
const reviewProductRows = computed(() => productionGapProductRows(computedPlanRows.value))
const reviewMaterialRows = computed(() => productionGapMaterialRows(manufacturingPlan.value))
const materialStatusCounts = computed(() => reviewMaterialRows.value.reduce((counts, row) => {
  counts[row.status] = (counts[row.status] || 0) + 1
  return counts
}, { manufacture: 0, purchase: 0, waiting: 0, satisfied: 0 }))
const materialFilterOptions = computed(() => [
  { key: 'all', label: '全部', count: reviewMaterialRows.value.length },
  { key: 'manufacture', label: '需制造', count: materialStatusCounts.value.manufacture },
  { key: 'purchase', label: '待补料', count: materialStatusCounts.value.purchase },
  { key: 'satisfied', label: '已覆盖', count: materialStatusCounts.value.satisfied + materialStatusCounts.value.waiting },
])
const visibleMaterialRows = computed(() => {
  if (materialFilter.value === 'all') return reviewMaterialRows.value
  if (materialFilter.value === 'satisfied') return reviewMaterialRows.value.filter((row) => row.status === 'satisfied' || row.status === 'waiting')
  return reviewMaterialRows.value.filter((row) => row.status === materialFilter.value)
})
const reviewConclusion = computed(() => productionGapConclusion(reviewProductRows.value, reviewMaterialRows.value))
const reviewConclusionHint = computed(() => {
  const purchase = materialStatusCounts.value.purchase
  const waiting = materialStatusCounts.value.waiting
  if (purchase > 0) return `另有 ${purchase} 项用料需要补料，处理后才能完整开工。`
  if (waiting > 0) return `有 ${waiting} 项用料由在产工单覆盖，到货后即可用于下游生产。`
  return '现货、在产和新增制造量已分别核对。'
})

watchEffect(() => {
  if (insufficientHeaderCheckbox.value) {
    insufficientHeaderCheckbox.value.indeterminate = insufficientSelection.value.indeterminate
  }
  if (productionPlanHeaderCheckbox.value) {
    productionPlanHeaderCheckbox.value.indeterminate = productionPlanSelection.value.indeterminate
  }
})

function selectedKeys() {
  return Object.keys(selected).filter((key) => selected[key])
}

function replaceSelected(nextSelected) {
  Object.keys(selected).forEach((key) => delete selected[key])
  Object.assign(selected, nextSelected)
}

function replaceSelectedProductionPlans(nextSelected) {
  Object.keys(selectedProductionPlans).forEach((key) => delete selectedProductionPlans[key])
  Object.assign(selectedProductionPlans, nextSelected)
}

function updateUrl() {
  if (!restoringPlanningLocation) writePlanningLocation()
}

function writePlanningLocation({ plan = productionPlanDetail.value, history = 'replace', records = false } = {}) {
  if (planningDisposed || !planningViewActive) return
  const url = new URL(window.location.href)
  if (!props.embedded) url.searchParams.set('view', 'producePlan')
  for (const key of ['from', 'to', 'customer_id', 'demand_status']) {
    if (filters[key]) url.searchParams.set(key, filters[key])
    else if (key === 'demand_status') url.searchParams.set(key, 'all')
    else url.searchParams.delete(key)
  }
  for (const key of ['plan', 'selected', 'planning_step']) url.searchParams.delete(key)
  for (const key of ['replan_plan_id', 'replan_item_id']) url.searchParams.delete(key)
  if (Number(plan?.id) > 0) {
    url.searchParams.set('production_plan_id', String(plan.id))
    url.hash = ''
  } else {
    url.searchParams.delete('production_plan_id')
    const keys = selectedKeys()
    if (keys.length) url.searchParams.set('selected', keys.join(','))
    url.searchParams.set('planning_step', currentPlanStepKey.value)
    if (currentPlanStepKey.value === 'reviewGap' && keys.length) url.searchParams.set('plan', '1')
    url.hash = records ? 'plan-records' : ''
  }
  if (history === 'push' && url.href !== window.location.href) window.history.pushState({}, '', relativeURLForHistory(url))
  else replaceHistoryURL(url)
  lastPlanningURL = url.href
}

function stopCreationPreview() {
  previewRequestSeq += 1
  demandRequestSeq += 1
  if (previewTimer) clearTimeout(previewTimer)
  previewTimer = 0
  previewLoading.value = false
  loading.value = false
}

function hasUnsavedPlanningChanges() {
  return productionPlanDetailDirty.value || (productionPlanSplitDrawer.value && productionPlanSplitDirty.value)
}

function confirmPlanningLeave() {
  if (saving.value || productionPlanDetailSaving.value || productionPlanSplitDrawerSaving.value) {
    window.alert('正在保存或提交，请完成后再离开。')
    return false
  }
  return !hasUnsavedPlanningChanges() || window.confirm('当前生产计划有未保存修改，离开将丢弃这些修改。确认离开吗？')
}

function handlePlanningBeforeUnload(event) {
  if (!planningViewActive || (!hasUnsavedPlanningChanges() && !saving.value && !productionPlanDetailSaving.value && !productionPlanSplitDrawerSaving.value)) return
  event.preventDefault()
  event.returnValue = ''
}

function handlePlanningNavigation(event) {
  if (planningViewActive && !confirmPlanningLeave()) {
    event.preventDefault()
    event.stopImmediatePropagation()
  }
}

async function handlePlanningPopState() {
  if (!planningViewActive) return
  if (!confirmPlanningLeave()) {
    if (lastPlanningURL) replaceHistoryURL(new URL(lastPlanningURL))
    return
  }
  await restorePlanningLocation()
}

async function restorePlanningLocation() {
  const requestID = ++planningLocationRequestSeq
  detailRequestSeq += 1
  const url = new URL(window.location.href)
  const planID = url.searchParams.get('production_plan_id')
  restoringPlanningLocation = true
  stopCreationPreview()
  closeProductionPlanSplitDrawer(true)
  productionPlanDetail.value = null
  productionPlanDetailSavedFingerprint.value = ''
  currentPlan.value = null
  replaceSelected({})
  filters.from = url.searchParams.get('from') || ''
  filters.to = url.searchParams.get('to') || ''
  filters.customer_id = String(props.customerContextId || props.viewParams?.customer_id || url.searchParams.get('customer_id') || '')
  const requestedStatus = url.searchParams.get('demand_status')
  filters.demand_status = requestedStatus === 'all' || requestedStatus === ''
    ? ''
    : productionDemandStatusFilterValue(requestedStatus, defaultProductionDemandStatusFilter())
  try {
    if (planID) {
      if (!/^[1-9]\d*$/.test(planID)) {
        error.value = '生产计划链接无效，请从计划记录重新打开。'
        return
      }
      await openProductionPlanDetail({ id: Number(planID) }, { history: 'replace' })
    } else {
      const requested = (url.searchParams.get('selected') || '').split(',').filter(Boolean)
      replaceSelected(Object.fromEntries(requested.map(key => [key, true])))
      activePlanningStep.value = url.searchParams.get('planning_step') === 'reviewGap' || url.searchParams.get('plan') === '1' ? 'reviewGap' : 'selectDemand'
      await load(activePlanningStep.value === 'reviewGap')
      if (requestID !== planningLocationRequestSeq) return
      if (requested.length > selectedKeys().length) notice.value = '部分需求已计划、已满足或状态发生变化，已移出本次选择，请重新核对。'
      if (!selectedKeys().length) activePlanningStep.value = 'selectDemand'
    }
    await nextTick()
  } finally {
    if (requestID === planningLocationRequestSeq) {
      restoringPlanningLocation = false
      writePlanningLocation({ records: url.hash === '#plan-records' })
    }
  }
}

function buildUnproducedURL(plan, keys = selectedKeys()) {
  return new URL(buildProductionDemandSummaryQuery(filters, plan, keys), window.location.origin)
}

function productionReplanPayload(includeRequest = false) {
  const payload = {
    revision: Number(replan.revision || productionPlanDetail.value?.revision || 0),
    production_plan_item_ids: replan.itemIDs.map(Number).filter(Boolean),
    from: filters.from,
    to: filters.to,
    customer_id: Number(filters.customer_id || 0),
    selected: Object.keys(replan.selected).filter(key => replan.selected[key]),
    input_by_key: {},
  }
  if (includeRequest) {
    if (!replan.requestID) replan.requestID = crypto.randomUUID()
    payload.request_id = replan.requestID
  }
  return payload
}

async function beginProductionReplan(item) {
  const planID = Number(item?.production_plan_id || productionPlanDetail.value?.id || initialReplanPlanID || 0)
  const itemID = Number(item?.id || item?.production_plan_item_id || initialReplanItemID || 0)
  if (!planID || !itemID) return
  replan.open = true
  replan.planID = planID
  replan.itemIDs = [itemID]
  replan.revision = Number(productionPlanDetail.value?.revision || 0)
  replan.preview = null
  replan.availableRows = []
  replan.selected = {}
  replan.requestID = ''
  replan.error = ''
  replan.loading = true
  try {
    if (!replan.revision || Number(productionPlanDetail.value?.id || 0) !== planID) {
      productionPlanDetail.value = normalizeProductionPlanDetailForSplitEditor(await apiGet(productionPlanDetailEndpoint({ id: planID })))
      replan.revision = Number(productionPlanDetail.value?.revision || 0)
    }
    if (productionPlanDetail.value?.partial_view) throw new Error('合并计划请在工厂总览中调整。')
    const demand = await apiGet(buildUnproducedURL(false, []))
    replan.availableRows = visibleRowsForProductSpecMigration(demand.rows || [])
    await previewProductionReplan()
  } catch (err) {
    replan.error = err.message || '撤回范围加载失败'
  } finally { replan.loading = false }
}

function closeProductionReplan() {
  if (replan.saving) return
  replan.open = false
  replan.error = ''
  replan.preview = null
  replan.selected = {}
  replan.requestID = ''
}

async function toggleProductionReplanDemand(key, checked) {
  if (checked) replan.selected[key] = true
  else delete replan.selected[key]
  replan.requestID = ''
  await previewProductionReplan()
}

async function previewProductionReplan() {
  if (!replan.planID || !replan.itemIDs.length) return
  replan.loading = true
  replan.error = ''
  try {
    replan.preview = await apiSend(`/api/production-plans/${replan.planID}/replan/preview`, { body: productionReplanPayload(false) })
    replan.revision = Number(replan.preview?.revision || replan.revision)
  } catch (err) {
    replan.preview = null
    replan.error = err.message || '撤回重排核对失败'
  } finally { replan.loading = false }
}

async function commitProductionReplan() {
  if (replan.saving || !replan.preview?.can_replan) return
  const total = Number(replan.preview.total_quantity_g || 0) / 1000
  if (!window.confirm(`将撤回 ${replan.preview.work_orders?.length || 0} 张未开工工单，并创建合计 ${total} kg 的新草稿。确认继续吗？`)) return
  replan.saving = true
  replan.error = ''
  try {
    const result = await apiSend(`/api/production-plans/${replan.planID}/replan`, { body: productionReplanPayload(true) })
    const created = result.new_plan
    replan.open = false
    notice.value = `原计划 ${result.previous_plan_no} 的未开工需求已撤回，新草稿 ${created.plan_no} 已创建。`
    await openProductionPlanDetail(created, { history: 'push' })
    await loadProductionPlans()
  } catch (err) {
    replan.error = err.message || '撤回并创建新草稿失败；原安排未改变'
  } finally { replan.saving = false }
}

function applyUnproducedData(data, plan) {
  rows.value = visibleRowsForProductSpecMigration(data.rows || [])
  pendingProcessingRequests.value = data.pending_processing_requests || []
  stockTip.value = data.stock_tip || ''
  planRows.value = plan && data.error ? [] : (data.plan_rows || [])
  initialMaterials.value = data.materials || []
  previewSupplyAllocations.value = data.preview?.supply_allocations || []
  manufacturingPlan.value = data.preview?.manufacturing_plan || data.multilevel_plan || data.manufacturing_plan || { nodes: data.manufacturing_nodes || [], edges: data.manufacturing_edges || [] }
  if (plan && data.error) previewError.value = data.error
  if (plan && data.selected) {
    Object.keys(selected).forEach((key) => delete selected[key])
    for (const key of Object.keys(data.selected)) {
      if (data.selected[key]) selected[key] = true
    }
  }
  pruneSufficientSelections()
  updateUrl(plan)
}

async function load(plan) {
  if (productionPlanDetail.value || productionPlanSplitDrawer.value) return
  const requestID = ++demandRequestSeq
  loading.value = true
  error.value = ''
  previewError.value = ''
  try {
    const data = await apiGet(buildUnproducedURL(plan))
    if (requestID !== demandRequestSeq) return
    applyUnproducedData(data, plan)
    if (!plan) currentPlan.value = null
    if (!plan && selectedKeys().length) schedulePlanPreview()
  } catch (err) {
    if (requestID !== demandRequestSeq) return
    error.value = err.message || '加载失败'
  } finally {
    if (requestID === demandRequestSeq) loading.value = false
  }
}

async function loadSelectedPlanPreview() {
  if (productionPlanDetail.value || productionPlanSplitDrawer.value) return
  const keys = selectedKeys()
  previewError.value = ''
  if (!keys.length) {
    planRows.value = []
    initialMaterials.value = []
    manufacturingPlan.value = { nodes: [], edges: [] }
    updateUrl(false)
    return
  }
  const requestID = ++previewRequestSeq
  previewLoading.value = true
  try {
    const data = await apiGet(buildUnproducedURL(true, keys))
    if (requestID !== previewRequestSeq) return
    applyUnproducedData(data, true)
  } catch (err) {
    if (requestID !== previewRequestSeq) return
    planRows.value = []
    initialMaterials.value = []
    manufacturingPlan.value = { nodes: [], edges: [] }
    previewError.value = err.message || '生成计划预览失败'
  } finally {
    if (requestID === previewRequestSeq) previewLoading.value = false
  }
}

function schedulePlanPreview() {
  if (productionPlanDetail.value || productionPlanSplitDrawer.value) return
  if (previewTimer) clearTimeout(previewTimer)
  previewTimer = setTimeout(() => {
    previewTimer = 0
    loadSelectedPlanPreview()
  }, 250)
}

async function loadProductionPlans() {
  try {
    const data = await apiGet(productionCustomerPath(buildProductionPlanListQuery(productionPlanFilters), props.customerContextId))
    productionPlans.value = data.rows || []
    pruneProductionPlanSelections()
  } catch (err) {
    error.value = err.message || '加载生产计划失败'
  }
}

async function loadWarehouses() {
  try {
    const data = await apiGet(productionCustomerPath('/api/stock/warehouses', props.customerContextId))
    warehouses.value = (data.rows || []).filter((row) => row.active !== false && String(row.code || '').trim())
  } catch (_) {
    warehouses.value = [
      { code: 'finished_goods', name: '成品仓' },
      { code: 'wip', name: 'WIP在制仓' },
    ]
  }
}

function targetWarehouseLabel(code) {
  const value = String(code || '').trim()
  if (!value) return '-'
  const warehouse = warehouses.value.find((row) => String(row.code || '').trim() === value)
  return warehouse ? `${warehouse.name}（${value}）` : value
}

async function saveProductionPlanItemTargetWarehouse(item) {
  const endpoint = productionPlanItemTargetWarehouseEndpoint(productionPlanDetail.value, item)
  const payload = buildProductionPlanItemTargetWarehousePayload(item?.target_warehouse)
  if (!endpoint || !payload.target_warehouse || !productionPlanSelectable(productionPlanDetail.value)) return
  const itemID = Number(item?.id || 0)
  targetWarehouseSavingItemID.value = itemID
  productionPlanDetailError.value = ''
  try {
    const updated = await apiSend(endpoint, { method: 'PATCH', body: payload })
    const mergeUpdatedItem = (row) => Number(row?.id || 0) === itemID ? { ...row, ...updated } : row
    productionPlanDetail.value = {
      ...productionPlanDetail.value,
      items: (productionPlanDetail.value?.items || []).map(mergeUpdatedItem),
    }
    if (Number(currentPlan.value?.id || 0) === Number(productionPlanDetail.value?.id || 0)) {
      currentPlan.value = { ...currentPlan.value, items: (currentPlan.value?.items || []).map(mergeUpdatedItem) }
    }
    notice.value = `计划行目标仓库已保存为 ${targetWarehouseLabel(updated?.target_warehouse || payload.target_warehouse)}。提交计划后将冻结。`
  } catch (err) {
    productionPlanDetailError.value = err.message || '保存计划行目标仓库失败'
  } finally {
    targetWarehouseSavingItemID.value = 0
  }
}

async function adjustPreparationSource(source, allocations, target) {
  source.allocation_mode = allocations === null ? 'auto' : 'manual'
  source.manual_allocations = allocations || []
  if (target === 'detail') {
    if (!productionPlanDetailDirty.value) return true
    return !!(await saveProductionPlanDetailDraft())
  }
  await saveProductionPlanComponentSource(currentPlan.value, source, 'current')
  if (currentPlan.value?.id) currentPlan.value = await apiGet(productionPlanDetailEndpoint(currentPlan.value))
}

async function savePlanTransferAdjustment(source, allocations, done) {
  try {
    const saved = await adjustPreparationSource(source, allocations, 'detail')
    if (saved && productionPlanTransferDrawer.value?.source && Number(productionPlanTransferDrawer.value.source.id) === Number(source.id)) {
      const refreshed = (productionPlanDetail.value?.component_sources || []).find(row => Number(row.id) === Number(source.id))
      if (!refreshed) { done?.('物料来源已变化，请重新核对后再操作'); return }
      productionPlanTransferDrawer.value = { ...productionPlanTransferDrawer.value, source: refreshed }
    }
    done?.(saved ? undefined : (productionPlanDetailError.value || '来源保存失败，请重试'))
  } catch (err) {
    done?.(err.message || '来源保存失败，请重试')
  }
}

function componentSourceKey(source = {}) {
  return [source.production_plan_item_id, source.component_type, source.component_id, source.component_bom_spec_id, source.component_spec_g].join(':')
}

function componentSourceOptionKey(option = {}) {
  return `${String(option.warehouse || '').trim()}\u001f${Number(option.owner_customer_id || 0)}`
}

function componentSourceSelectedKey(source = {}) {
  if (!String(source.source_warehouse || '').trim()) return ''
  return `${String(source.source_warehouse || '').trim()}\u001f${Number(source.source_owner_customer_id || 0)}`
}

function componentSourceOptionLabel(option = {}) {
  const warehouse = option.warehouse_name ? `${option.warehouse_name}（${option.warehouse}）` : option.warehouse
  const owner = option.owner_name || (Number(option.owner_customer_id || 0) > 0 ? `客户 #${option.owner_customer_id}` : '工厂')
  const available = Number(option.available_g || 0) > 0 ? `${option.available_g}g` : `${Number(option.available_units || 0)}件`
  return `${warehouse} · ${owner} · 可用 ${available}`
}

function componentSourceSelectedLabel(source = {}) {
  const option = (source.options || []).find((row) => componentSourceOptionKey(row) === componentSourceSelectedKey(source))
  return option ? componentSourceOptionLabel(option) : (source.source_warehouse || '-')
}

function selectComponentSourceOption(source, key) {
  const option = (source?.options || []).find((row) => componentSourceOptionKey(row) === key)
  source.source_warehouse = option?.warehouse || ''
  source.source_owner_customer_id = Number(option?.owner_customer_id || 0)
  source.available_g_snapshot = Number(option?.available_g || 0)
  source.available_units_snapshot = Number(option?.available_units || 0)
}

function componentSourcePlanItemLabel(plan, source) {
  const item = (plan?.items || []).find((row) => Number(row.id || 0) === Number(source?.production_plan_item_id || 0))
  return item ? formatWorkOrderTypedOutput(item) : `计划行 #${source?.production_plan_item_id || '-'}`
}

function componentSourceRequiredLabel(source = {}) {
  if (Number(source.required_g || 0) > 0) return `${source.required_g}g`
  return `${Number(source.required_units || 0)}${source.unit || '件'}`
}

function componentSourceAvailabilityLabel(source = {}) {
  if (!String(source.source_warehouse || '').trim()) return '待选择'
  const available = Number(source.available_g_snapshot || 0) > 0 ? `${source.available_g_snapshot}g` : `${Number(source.available_units_snapshot || 0)}件`
  const shortageG = Number(source.shortage_g || 0)
  const shortageUnits = Number(source.shortage_units || 0)
  if (shortageG > 0 || shortageUnits > 0) return `${available} / 缺 ${shortageG > 0 ? `${shortageG}g` : `${shortageUnits}件`}`
  return `${available} / 无缺口`
}

function replacePlanComponentSources(plan, itemID, rows) {
  const others = (plan?.component_sources || []).filter((row) => Number(row.production_plan_item_id || 0) !== Number(itemID || 0))
  return { ...plan, component_sources: [...others, ...(rows || [])] }
}

async function saveProductionPlanComponentSource(plan, source, target) {
  const item = { production_plan_item_id: Number(source?.production_plan_item_id || 0) }
  const endpoint = productionPlanItemComponentSourcesEndpoint(plan, item)
  if (!endpoint || !source?.source_warehouse || !productionPlanSelectable(plan)) return
  componentSourceSavingID.value = Number(source.id || 0)
  if (target === 'detail') productionPlanDetailError.value = ''
  else previewError.value = ''
  try {
	const response = await apiSend(endpoint, { method: 'PUT', body: buildProductionPlanComponentSourcesPayload([source]) })
	const updatedRows = response?.component_sources || []
    if (target === 'detail') productionPlanDetail.value = replacePlanComponentSources(productionPlanDetail.value, item.production_plan_item_id, updatedRows)
    if (Number(currentPlan.value?.id || 0) === Number(plan?.id || 0)) currentPlan.value = replacePlanComponentSources(currentPlan.value, item.production_plan_item_id, updatedRows)
    notice.value = `组件「${source.component_name || '-'}」的来源仓已保存，提交计划后冻结。`
  } catch (err) {
    const message = err.message || '保存组件来源仓失败'
    if (target === 'detail') productionPlanDetailError.value = message
    else previewError.value = message
  } finally {
    componentSourceSavingID.value = 0
  }
}

async function refreshProductionDemandAfterDraftCancel(preserveCurrentPlan = false) {
  const requestID = ++demandRequestSeq
  loading.value = true
  try {
    const data = await apiGet(buildUnproducedURL(false, []))
    if (requestID !== demandRequestSeq) return
    if (preserveCurrentPlan) {
      rows.value = visibleRowsForProductSpecMigration(data.rows || [])
      pendingProcessingRequests.value = data.pending_processing_requests || []
      stockTip.value = data.stock_tip || ''
      updateUrl(true)
    } else {
      applyUnproducedData(data, false)
    }
  } catch (err) {
    if (requestID !== demandRequestSeq) return
    error.value = `草稿已撤销，但待生产需求刷新失败：${err.message || '加载失败'}`
  } finally {
    if (requestID === demandRequestSeq) loading.value = false
  }
}

function resetCurrentPlanForSelection() {
  if (productionPlanDetail.value || restoringPlanningLocation) return
  planCreateRequestID = ''
  currentPlan.value = null
  operationSplits.value = []
  previewError.value = ''
}

function toggleAllInsufficient(checked) {
  const visibleSelection = buildProductionDemandSelection(filteredStockInsufficientRows.value, checked)
  if (checked) replaceSelected({ ...selected, ...visibleSelection })
  else {
    const next = { ...selected }
    for (const row of filteredStockInsufficientRows.value) delete next[productionDemandSelectionKey(row)]
    replaceSelected(next)
  }
  resetCurrentPlanForSelection()
}

function toggleInsufficientRow(row, checked) {
  const key = productionDemandSelectionKey(row)
  if (!productionDemandSelectable(row)) {
    delete selected[key]
    return
  }
  if (checked) selected[key] = true
  else delete selected[key]
  resetCurrentPlanForSelection()
}

function startTableScrollDrag(event) {
  if (event.button !== 0) return
  const target = event.target
  const interactive = target?.closest?.('button,input,select,textarea,a,label,summary')
  if (interactive) return
  const wrap = target?.closest?.('.drag-scroll-wrap')
  if (!wrap || (wrap.scrollWidth <= wrap.clientWidth && wrap.scrollHeight <= wrap.clientHeight)) return
  tableScrollDrag.element = wrap
  tableScrollDrag.pointerId = event.pointerId
  tableScrollDrag.startX = event.clientX
  tableScrollDrag.startY = event.clientY
  tableScrollDrag.scrollLeft = wrap.scrollLeft
  tableScrollDrag.scrollTop = wrap.scrollTop
  tableScrollDrag.dragging = false
  wrap.classList.add('is-dragging-scroll')
  wrap.setPointerCapture?.(event.pointerId)
}

function moveTableScrollDrag(event) {
  const wrap = tableScrollDrag.element
  if (!wrap || event.pointerId !== tableScrollDrag.pointerId) return
  const deltaX = event.clientX - tableScrollDrag.startX
  const deltaY = event.clientY - tableScrollDrag.startY
  if (Math.abs(deltaX) > 3 || Math.abs(deltaY) > 3) tableScrollDrag.dragging = true
  if (!tableScrollDrag.dragging) return
  wrap.scrollLeft = tableScrollDrag.scrollLeft - deltaX
  wrap.scrollTop = tableScrollDrag.scrollTop - deltaY
  event.preventDefault()
}

function stopTableScrollDrag(event) {
  const wrap = tableScrollDrag.element
  if (!wrap) return
  wrap.classList.remove('is-dragging-scroll')
  if (event?.pointerId === tableScrollDrag.pointerId) {
    wrap.releasePointerCapture?.(event.pointerId)
  }
  tableScrollDrag.element = null
  tableScrollDrag.pointerId = 0
  tableScrollDrag.dragging = false
}

function toggleAllProductionPlans(checked) {
  replaceSelectedProductionPlans(buildProductionPlanSelection(productionPlans.value, checked))
}

function toggleProductionPlan(plan, checked) {
  const key = String(Number(plan?.id || 0))
  if (!productionPlanSelectable(plan)) {
    delete selectedProductionPlans[key]
    return
  }
  if (checked) selectedProductionPlans[key] = true
  else delete selectedProductionPlans[key]
}

function pruneSufficientSelections() {
  for (const row of stockInsufficientRows.value.filter(productionDemandSelectable)) { if (row.selection_id && selected[row.selection_key]) selected[row.selection_id] = true }
  const allowed = new Set(stockInsufficientRows.value.filter(productionDemandSelectable).map((row) => productionDemandSelectionKey(row)))
  for (const key of Object.keys(selected)) {
    if (!allowed.has(key)) delete selected[key]
  }
}

function pruneProductionPlanSelections() {
  const allowed = new Set(productionPlans.value.filter(productionPlanSelectable).map((plan) => String(Number(plan.id))))
  for (const key of Object.keys(selectedProductionPlans)) {
    if (!allowed.has(key)) delete selectedProductionPlans[key]
  }
}

function productionRouteSummary(row) {
  const templateID = Number(row?.operation_template_id || 0)
  if (templateID > 0) return `工艺模板 #${templateID}`
  return '按商品默认工艺路线'
}

function parseJSONSnapshot(raw, fallback) {
  if (raw && typeof raw === 'object') return raw
  const text = String(raw || '').trim()
  if (!text) return fallback
  try {
    return JSON.parse(text)
  } catch (_) {
    return fallback
  }
}

function planItemSpecLabel(item) {
  return productionPlanItemQuantitySummary(item)
}

function planItemBomLabel(item) {
  return productionPlanItemBomSourceLabel(item)
}

function planItemRouteSummary(item) {
  const snapshot = parseJSONSnapshot(item?.process_snapshot_json, {})
  const name = snapshot.route_name || snapshot.name || ''
  if (name) return name
  const routeID = Number(item?.process_route_id || 0)
  if (routeID > 0) return `工艺路线 #${routeID}`
  const templateID = Number(item?.operation_template_id || 0)
  if (templateID > 0) return `工艺模板 #${templateID}`
  return '按商品默认工艺路线'
}

function processOperations(item) {
  const snapshot = parseJSONSnapshot(item?.process_snapshot_json, {})
  return Array.isArray(snapshot.operations) ? snapshot.operations : []
}

function detailOperationsFallback(detail = {}) {
  const snapshot = parseJSONSnapshot(detail?.process_snapshot_json, {})
  if (Array.isArray(snapshot.operations) && snapshot.operations.length) return snapshot.operations
  if (Array.isArray(detail?.operations) && detail.operations.length) return detail.operations
  return []
}

function normalizeProductionPlanDetailForSplitEditor(detail = {}) {
  const fallbackOperations = detailOperationsFallback(detail)
  if (!fallbackOperations.length) return detail
  return {
    ...detail,
    items: (detail.items || []).map((item) => {
      const snapshot = parseJSONSnapshot(item?.process_snapshot_json, {})
      if (Array.isArray(snapshot.operations) && snapshot.operations.length) return item
      return {
        ...item,
        process_snapshot_json: JSON.stringify({ ...snapshot, operations: fallbackOperations }),
      }
    }),
  }
}

function operationIdentity(operation) {
  return {
    seq: Number(operation?.seq || operation?.sequence_no || 0),
    id: Number(operation?.operation_id || 0),
    name: String(operation?.operation || '').trim(),
  }
}

function splitMatchesOperation(split, operation) { return capacitySplitMatchesOperation(split, operation) }

function splitRowsForOperationFrom(rows, item, operation) {
  const itemID = Number(item?.id || 0)
  return (rows || []).filter((split) => Number(split.production_plan_item_id || 0) === itemID && splitMatchesOperation(split, operation))
}

function productionPlanSplitFingerprint(rows = []) {
  return JSON.stringify((rows || []).map((row) => ({
    production_plan_item_id: Number(row.production_plan_item_id || 0),
    operation_seq: Number(row.operation_seq || 0),
    operation_id: Number(row.operation_id || 0),
    operation: String(row.operation || '').trim(),
    workstation_capacity_id: Number(row.workstation_capacity_id || 0),
    planned_qty: Number(row.planned_qty || 0),
    batch_input: !!row.batch_input, planned_batch_count: row.planned_batch_count,
    batch_size_qty: row.batch_size_qty, batch_size_unit: row.batch_size_unit,
    custom_batch_size_qty: row.custom_batch_size_qty,
    workstation: row.workstation, workstation_capacity_name: row.workstation_capacity_name,
    hourly_rate: row.hourly_rate, standard_minutes: row.standard_minutes, cost_method: row.cost_method, piece_rate: row.piece_rate,
  })))
}

function qtyFromGForSplitUnit(qtyG, unit, specG = 0) {
  return qtyFromGForCapacityUnit(qtyG, unit, specG)
}

function currentPlanItemForSplit(split, plan = currentPlan.value) {
  const itemID = Number(split?.production_plan_item_id || 0)
  return (plan?.items || []).find((item) => Number(item?.id || 0) === itemID) || null
}

function splitSameOperation(left, right) {
  if (Number(left?.production_plan_item_id || 0) !== Number(right?.production_plan_item_id || 0)) return false
  const leftSeq = Number(left?.operation_seq || 0)
  const rightSeq = Number(right?.operation_seq || 0)
  if (leftSeq > 0 || rightSeq > 0) return leftSeq === rightSeq
  const leftID = Number(left?.operation_id || 0)
  const rightID = Number(right?.operation_id || 0)
  if (leftID > 0 || rightID > 0) return leftID === rightID
  return String(left?.operation || '').trim() === String(right?.operation || '').trim()
}

function capacityOptionLabel(capacity) {
  return workstationCapacityOptionLabel(capacity)
}

function normalizeOperationSplit(row = {}) {
  const planItem = currentPlanItemForSplit(row)
  return {
    local_key: row.local_key || `split-${Date.now()}-${Math.random().toString(16).slice(2)}`,
    id: Number(row.id || 0),
    production_plan_id: Number(row.production_plan_id || currentPlan.value?.id || 0),
    production_plan_item_id: Number(row.production_plan_item_id || 0),
    operation_seq: Number(row.operation_seq || 0),
    operation_id: Number(row.operation_id || 0),
    operation: row.operation || '',
    workstation_id: Number(row.workstation_id || 0),
    workstation: row.workstation || '',
    workstation_capacity_id: Number(row.workstation_capacity_id || 0),
    workstation_capacity_name: row.workstation_capacity_name || '',
    scheduling_mode: row.scheduling_mode || 'batch',
    throughput_per_hour: Number(row.throughput_per_hour || 0),
    batch_size_qty: Number(row.batch_size_qty || 0),
    custom_batch_size_qty: row.custom_batch_size_qty ?? null,
    batch_size_unit: row.batch_size_unit || '',
    standard_minutes: Number(row.standard_minutes || 0),
    hourly_rate: Number(row.hourly_rate || 0),
    cost_method: normalizeCapacityCostMethod(row),
    piece_rate: Number(row.piece_rate || 0),
    batch_input: !!row.batch_input || row.custom_batch_size_qty != null || (!Number(row.planned_qty || 0) && Number(row.planned_batch_count || 0) > 0),
    batch_count_source: row.batch_count_source || 'manual',
    planned_batch_count: row.planned_batch_count ?? 0,
    spec_g: Number(row.spec_g || row.item_spec_g || planItem?.spec_g || 0),
    sales_spec_count: Number(row.sales_spec_count || row.item_sales_spec_count || planItem?.sales_spec_count || 0),
    item_target_g: Number(row.item_target_g || productionPlanItemOutputTargetG(planItem || {})),
    planned_qty: Number(row.planned_qty || qtyFromGForSplitUnit(Number(row.planned_qty_g || 0), row.batch_size_unit, row.spec_g || row.item_spec_g || planItem?.spec_g || 0)),
    planned_qty_g: Number(row.planned_qty_g || 0),
    planned_minutes: Number(row.planned_minutes || 0),
    planned_operation_cost: Number(row.planned_operation_cost || 0),
    note: row.note || '',
  }
}

function applySplitCapacity(split, rows = operationSplits.value, plan = currentPlan.value) {
  const capacity = workstationCapacities.value.find((row) => Number(row.id || 0) === Number(split.workstation_capacity_id || 0))
  if (!capacity) return
  split.workstation_id = Number(capacity.workstation_id || 0)
  split.workstation = capacity.workstation || ''
  split.workstation_capacity_name = capacity.name || ''
  split.batch_size_qty = Number(capacity.batch_size_qty || 0)
  split.batch_size_unit = capacity.batch_size_unit || ''
  split.standard_minutes = Number(capacity.standard_minutes || 0)
  split.hourly_rate = Number(capacity.hourly_rate || 0)
  split.cost_method = normalizeCapacityCostMethod(capacity)
  split.piece_rate = Number(capacity.piece_rate || 0)
  split.spec_g = Number(split.spec_g || currentPlanItemForSplit(split, plan)?.spec_g || 0)
  split.sales_spec_count = Number(split.sales_spec_count || currentPlanItemForSplit(split, plan)?.sales_spec_count || 0)
  split.item_target_g = Number(split.item_target_g || productionPlanItemOutputTargetG(currentPlanItemForSplit(split, plan) || {}))
  split.planned_qty = capacityDefaultPlannedQty(capacity)
}

function applyProductionPlanDrawerSplitCapacity(split) {
  applySplitCapacity(split, productionPlanSplitRows.value, productionPlanSplitDrawer.value)
}

function changeProductionPlanDrawerSplitCapacity(split, capacityID) {
  split.workstation_capacity_id = Number(capacityID || 0)
  const capacity = workstationCapacities.value.find(row => Number(row.id) === split.workstation_capacity_id)
  const item = currentPlanItemForSplit(split, productionPlanSplitDrawer.value) || {}
  if (capacity) Object.assign(split, selectOperationCapacity(split, capacity, item))
  else Object.assign(split, { workstation_id: 0, workstation: '', custom_batch_size_qty: null, planned_qty: 0, planned_qty_g: 0 })
}

function changeProductionPlanDrawerSplitBatchCount(split, count) {
  Object.assign(split, withCapacityBatchCount(split, count, workstationCapacities.value.find(row => Number(row.id) === Number(split.workstation_capacity_id))))
}

function changeProductionPlanDrawerSplitQuantity(split, value) {
  split.planned_qty = Number(value || 0)
  split.batch_input = false
  split.planned_batch_count = 0
}

function takeAllProductionPlanDrawerBatches(split, item) {
  try { productionPlanSplitRows.value = takeAllCapacityBatches(productionPlanSplitRows.value, split, item, workstationCapacities.value.find(row => Number(row.id) === Number(split.workstation_capacity_id))) }
  catch (err) { productionPlanSplitDrawerError.value = err.message }
}

function refreshSplitWorkstations(data) {
  workstationCapacities.value = data.capacities || []
  productionPlanSplitRows.value = productionPlanSplitRows.value.map(split => {
    const capacity = workstationCapacities.value.find(row => Number(row.id) === Number(split.workstation_capacity_id))
    const item = currentPlanItemForSplit(split, productionPlanSplitDrawer.value) || {}
    return capacity ? selectOperationCapacity(split, capacity, item, true) : split
  })
}

function addSavedCapacityPreset(capacity) {
  if (!capacity?.id) return
  const source = workstationCapacities.value.find(row => Number(row.workstation_id) === Number(capacity.workstation_id))
  workstationCapacities.value = [...workstationCapacities.value.filter(row => Number(row.id) !== Number(capacity.id)), { ...capacity, workstation_status: capacity.workstation_status || source?.workstation_status || 'active' }]
}

function splitRowError(split) {
  const item = currentPlanItemForSplit(split, productionPlanSplitDrawer.value) || {}
  return capacitySplitAvailabilityError(split, item, { ...split, seq: split.operation_seq }, workstationCapacities.value)
}

async function loadProductionPlanSplitPreview() {
  const endpoint = productionPlanOperationSplitsPreviewEndpoint(productionPlanSplitDrawer.value)
  if (!endpoint) return
  const requestID = ++productionPlanSplitPreviewRequestSeq
  productionPlanSplitPreviewLoading.value = true
  productionPlanSplitPreviewError.value = ''
  const invalid = productionPlanSplitRows.value.map(splitRowError).find(Boolean)
  if (invalid) { productionPlanSplitPreview.value = null; productionPlanSplitPreviewError.value = invalid; productionPlanSplitPreviewLoading.value = false; return }
  try {
    const data = await apiSend(endpoint, { body: buildProductionPlanOperationSplitPayload(productionPlanSplitRows.value) })
    if (requestID !== productionPlanSplitPreviewRequestSeq) return
    productionPlanSplitPreview.value = data
  } catch (err) {
    if (requestID !== productionPlanSplitPreviewRequestSeq) return
    productionPlanSplitPreview.value = null
    productionPlanSplitPreviewError.value = err.message || '计算拆分差距失败'
  } finally {
    if (requestID === productionPlanSplitPreviewRequestSeq) productionPlanSplitPreviewLoading.value = false
  }
}

function scheduleProductionPlanSplitPreview() {
  if (!productionPlanSplitDrawer.value) return
  productionPlanSplitPreviewRequestSeq += 1
  productionPlanSplitPreviewLoading.value = true
  if (productionPlanSplitPreviewTimer) clearTimeout(productionPlanSplitPreviewTimer)
  productionPlanSplitPreviewTimer = setTimeout(() => {
    productionPlanSplitPreviewTimer = 0
    loadProductionPlanSplitPreview()
  }, 250)
}

function autoRowsForOperation(item, operation) {
  return buildOperationCapacityAutoSplits(item, operation, activeWorkstationCapacities.value, { wholeBatches: true }).map(normalizeOperationSplit)
}

function replaceOperationSplits(rows, item, operation, nextRows) {
  const itemID = Number(item?.id || 0)
  return [
    ...(rows || []).filter((split) => Number(split.production_plan_item_id || 0) !== itemID || !splitMatchesOperation(split, operation)),
    ...nextRows,
  ]
}

async function autoSplitProductionPlanDrawerOperation(item, operation) {
  productionPlanSplitDrawerError.value = ''
  try {
    await ensureWorkstationCapacities()
  } catch (err) {
    productionPlanSplitDrawerError.value = err.message || '加载工位产能失败'
    return
  }
  const autoRows = autoRowsForOperation(item, operation)
  if (!autoRows.length) {
    productionPlanSplitDrawerError.value = operationCapacityAutoSplitError(item, operation, activeWorkstationCapacities.value) || '自动拆分未生成拆分行'
    return
  }
  productionPlanSplitRows.value = replaceOperationSplits(productionPlanSplitRows.value, item, operation, autoRows)
}

function withAutoOperationSplits(rows, plan) {
  if (!productionPlanSelectable(plan)) return rows || []
  let nextRows = [...(rows || [])]
  for (const item of plan?.items || []) {
    for (const operation of processOperations(item)) {
      if (splitRowsForOperationFrom(nextRows, item, operation).length) continue
      const autoRows = autoRowsForOperation(item, operation)
      if (autoRows.length) nextRows = [...nextRows, ...autoRows]
    }
  }
  return nextRows
}

async function loadWorkstationCapacities() {
  const [data, stations] = await Promise.all([apiGet('/api/manufacturing-workstation-capacities'), apiGet('/api/manufacturing-workstations')])
  workstationCapacities.value = (data.rows || []).map(capacity => ({ ...capacity, workstation_status: (stations.rows || []).find(w => Number(w.id) === Number(capacity.workstation_id))?.status || 'inactive' }))
}

async function ensureWorkstationCapacities() {
  if (workstationCapacities.value.length) return
  await loadWorkstationCapacities()
}

async function loadProductionPlanOperationSplits(plan = currentPlan.value) {
  if (!productionPlanOperationSplitsEndpoint(plan)) {
    operationSplits.value = []
    return
  }
  try {
    await ensureWorkstationCapacities()
  } catch (_) {
    // Auto split is optional; existing split rows can still load and save validation will catch empty capacity choices.
  }
  const data = await apiGet(productionPlanOperationSplitsEndpoint(plan))
  operationSplits.value = withAutoOperationSplits((data.rows || []).map(normalizeOperationSplit), plan)
}

async function saveCurrentPlanOperationSplits() {
  if (!productionPlanOperationSplitsEndpoint(currentPlan.value) || !currentPlanDraft.value) return
  const payload = buildProductionPlanOperationSplitPayload(operationSplits.value)
  const data = await apiSend(productionPlanOperationSplitsEndpoint(currentPlan.value), { body: payload })
  operationSplits.value = (data.rows || []).map(normalizeOperationSplit)
}

function productionConfigFields(item) {
  const snapshot = parseJSONSnapshot(item?.production_config_snapshot_json, {})
  return Array.isArray(snapshot.fields) ? snapshot.fields : []
}

function productionConfigValue(field) {
  if (field?.value_text) return field.value_text
  if (field?.value_number !== undefined && field.value_number !== null) return field.value_number
  if (field?.value_bool !== undefined && field.value_bool !== null) return field.value_bool ? '是' : '否'
  return '-'
}

function materialTypeLabel(item) {
  const type = String(item?.component_type || '').trim()
  if (type === 'finished_product') return '半成品/成品组件'
  if (type === 'packaging') return '包材'
  if (type === 'material' || type === 'bom') return '物料'
  return type || '-'
}

function manufacturingQtyText(value, unit = '') {
  const qtyValue = Number(value || 0).toLocaleString('zh-CN', { maximumFractionDigits: 3 })
  return `${qtyValue} ${String(unit || '').trim()}`.trim()
}

function workOrderStatusLabel(status) {
  const map = {
    draft: '草稿',
    released: '待开工',
    running: '生产中',
    completed: '已完成',
    cancelled: '已取消',
    stopped: '已停止剩余生产',
  }
  return map[String(status || '').trim()] || status || '-'
}

async function openProductionPlanDetail(plan, { history = 'push' } = {}) {
  if (!productionPlanDetailEndpoint(plan)) return
  if (productionPlanDetail.value && Number(plan.id) !== Number(productionPlanDetail.value.id) && !confirmPlanningLeave()) return
  stopCreationPreview()
  delete reviewedProductionPlanTokens[String(plan.id)]
  submitSupplyReconciliationPending = false
  const requestID = ++detailRequestSeq
  productionPlanDetail.value = { ...plan, items: [], material_summary: [], related_work_orders: [], job_card_count: 0 }
  currentPlan.value = null
  replaceSelected({})
  planRows.value = []
  initialMaterials.value = []
  operationSplits.value = []
  manufacturingPlan.value = { nodes: [], edges: [] }
  productionPlanDetailSavedFingerprint.value = ''
  productionPlanDetailLoading.value = true
  productionPlanDetailError.value = ''
  writePlanningLocation({ plan, history })
  await nextTick()
  document.querySelector('.production-plan-workspace-shell')?.scrollIntoView({ block: 'start' })
  try {
    const detail = normalizeProductionPlanDetailForSplitEditor(await apiGet(productionPlanDetailEndpoint(plan)))
    if (requestID !== detailRequestSeq) return
    productionPlanDetail.value = detail
    productionPlanDetailSavedFingerprint.value = JSON.stringify(buildProductionPlanDraftPayload(detail))
  } catch (err) {
    if (requestID === detailRequestSeq) productionPlanDetailError.value = err.message || '加载生产计划单据详情失败'
  } finally {
    if (requestID === detailRequestSeq) productionPlanDetailLoading.value = false
  }
  if (requestID === detailRequestSeq && !productionPlanDetailError.value) await syncProductionPlanSupply()
}

async function reloadProductionPlanDetail() {
  if (!productionPlanDetail.value || !confirmPlanningLeave()) return
  await openProductionPlanDetail(productionPlanDetail.value, { history: 'replace' })
}

async function closeProductionPlanDetail(force = false, records = true) {
  if (!force && !confirmPlanningLeave()) return
  lastViewedProductionPlanID.value = Number(productionPlanDetail.value?.id || 0)
  detailRequestSeq += 1
  productionPlanDetail.value = null
  if (productionPlanSplitDrawer.value) closeProductionPlanSplitDrawer(true)
  productionPlanDetailError.value = ''
  productionPlanDetailSavedFingerprint.value = ''
  currentPlan.value = null
  activePlanningStep.value = 'selectDemand'
  notice.value = ''
  writePlanningLocation({ plan: null, history: 'push', records })
  await Promise.all([load(false), loadProductionPlans()])
  if (records) {
    await nextTick()
    writePlanningLocation({ plan: null, records: true })
    scrollToPlanRecords()
  }
}

function changeProductionPlanDetailWarehouse(itemID, warehouse) {
  const item = (productionPlanDetail.value?.items || []).find((row) => Number(row.id || 0) === Number(itemID || 0))
  if (item) item.target_warehouse = String(warehouse || '').trim()
}

async function saveProductionPlanDetailDraft(ackSupplyRecheck = false, skipAutomaticSync = false) {
  if (productionPlanDetailSaving.value || saving.value) return null
  const endpoint = productionPlanDraftEndpoint(productionPlanDetail.value)
  if (!endpoint || !productionPlanSelectable(productionPlanDetail.value) || (!productionPlanDetailDirty.value && !ackSupplyRecheck)) return null
  productionPlanDetailSaving.value = true
  productionPlanDetailError.value = ''
  try {
    const payload = buildProductionPlanDraftPayload(productionPlanDetail.value)
    if (ackSupplyRecheck) payload.ack_supply_recheck = true
    const saved = normalizeProductionPlanDetailForSplitEditor(await apiSend(endpoint, { method: 'PATCH', body: payload }))
    productionPlanDetail.value = saved
    productionPlanDetailSavedFingerprint.value = JSON.stringify(buildProductionPlanDraftPayload(saved))
    if (Number(currentPlan.value?.id || 0) === Number(saved.id || 0)) {
      currentPlan.value = saved
      operationSplits.value = saved.operation_splits || []
      manufacturingPlan.value = saved
    }
    notice.value = `${saved.plan_no || '生产计划'} 草稿已保存，提交条件已重新核对。`
    await loadProductionPlans()
    return saved
  } catch (err) {
    productionPlanDetailError.value = err.status === 409 ? '草稿已被其他操作更新。当前输入已保留，请重新加载详情后核对再修改。' : err.message || '保存生产计划草稿失败'
    return null
  } finally {
    productionPlanDetailSaving.value = false
    if (!productionPlanDetailError.value && !skipAutomaticSync) void syncProductionPlanSupply()
  }
}

async function submitProductionPlanDetail() {
  if (productionPlanDetailSaving.value || saving.value) return
  const plan = productionPlanDetail.value
  const endpoint = productionPlanSubmitEndpoint(plan)
  if (!endpoint || !productionPlanSelectable(plan) || productionPlanDetailDirty.value || !plan?.readiness?.can_submit) return
  productionPlanDetailSaving.value = true
  productionPlanDetailError.value = ''
  let needsSupplySync = false
  try {
    const result = await apiSend(endpoint, { body: { draft_token: plan.draft_token || '' } })
    const submitted = normalizeProductionPlanDetailForSplitEditor(result.plan || plan)
    productionPlanDetail.value = submitted
    productionPlanDetailSavedFingerprint.value = JSON.stringify(buildProductionPlanDraftPayload(submitted))
    if (Number(currentPlan.value?.id || 0) === Number(submitted.id || 0)) currentPlan.value = submitted
    postSubmitActions.value = buildProductionPlanNextActions({ success: [result] })
    notice.value = `${submitted.plan_no || '生产计划'} 已提交，生成 ${result.work_orders?.length || 0} 张工单。`
    await Promise.all([loadProductionPlans(), refreshProductionDemandAfterDraftCancel(true)])
  } catch (err) {
    productionPlanDetailError.value = err.status === 409 ? '库存、在产或草稿已变化，正在重新核对，请检查生产安排后再次提交。' : err.message || '提交生成工单失败'
    needsSupplySync = err.status === 409
    submitSupplyReconciliationPending = needsSupplySync
  } finally {
    productionPlanDetailSaving.value = false
    if (needsSupplySync) void syncProductionPlanSupply()
  }
}

async function refreshProductionPlanDetailSupply() {
  if (!productionPlanSelectable(productionPlanDetail.value)) return
  if (!window.confirm('刷新供应会按当前库存和在途更新上游任务，保留仍适用的工位安排。确认继续吗？')) return
  await refreshPlanSupply(productionPlanDetail.value, 'detail')
}

function selectedDraftProductionPlanForSplit() {
  return productionPlans.value.find((plan) => productionPlanSelectable(plan) && selectedProductionPlans[String(Number(plan.id || 0))]) || null
}

async function openCurrentPlanSplitDrawer() {
  if (currentPlanDraft.value) {
    await openProductionPlanSplitDrawer(currentPlan.value)
    return
  }
  const selectedDraft = selectedDraftProductionPlanForSplit()
  if (selectedDraft) {
    await openProductionPlanSplitDrawer(selectedDraft)
    return
  }
  if (currentPlan.value && !currentPlanDraft.value) {
    window.alert('当前生产计划已提交，工序产能拆分只能在草稿计划提交工单前编辑')
    return
  }
  window.alert('请先选择需求、核对缺口并创建草稿，再在草稿详情设置工位和批次。')
}

async function openPlanTransferDrawer(mode, source = null) {
  if (mode !== 'stock' && productionPlanDetailDirty.value) {
    if (!await saveProductionPlanDetailDraft(false, true)) return
    if (source) {
      source = (productionPlanDetail.value?.component_sources || []).find(row => Number(row.id) === Number(source.id))
      if (!source) { notice.value = '物料来源已变化，请重新核对后生成调拨单。'; return }
    }
  }
  productionPlanTransferDrawer.value = { mode, source }
}

async function advanceToProductionCapacity() {
  if (!productionPlanDetail.value || productionPlanDetailSaving.value) return
  if (productionPlanDetailDirty.value && !await saveProductionPlanDetailDraft(false, true)) return
  await syncProductionPlanSupply()
  if (productionSupplyError.value || productionSupplySyncing.value) { notice.value = '供应正在核对或更新失败，请稍后重试。'; return }
  const plan = productionPlanDetail.value
  const issues = (plan?.readiness?.issues || []).filter(issue => issue.category !== 'operation')
  if (issues.length || (plan?.items || []).some(item => !String(item.target_warehouse || '').trim())) {
    notice.value = '请先处理物料供应和完工仓库，再进入产能安排。'
    return
  }
  if (productionPlanSplitDrawer.value && Number(productionPlanSplitDrawer.value.id) === Number(plan.id)) {
    if (productionPlanSplitDrawer.value.draft_token !== plan.draft_token) productionPlanMaterialChangedSinceSplit.value = true
    productionPlanSplitDrawer.value = { ...plan, operation_splits: productionPlanSplitDrawer.value.operation_splits }
    productionPlanCapacityActive.value = true
    scheduleProductionPlanSplitPreview()
    return
  }
  await openProductionPlanSplitDrawer(plan, 'detail')
}

function returnToMaterialPreparation() { productionPlanCapacityActive.value = false }

async function submitFromCapacityWorkspace() {
  await submitProductionPlanDetail()
  if (!productionPlanSelectable(productionPlanDetail.value)) closeProductionPlanSplitDrawer(true)
}

async function openProductionPlanSplitDrawer(plan, returnTarget = '') {
  if (!productionPlanDetailEndpoint(plan) || !productionPlanSelectable(plan)) return
  if (returnTarget !== 'detail') {
    await openProductionPlanDetail(plan)
    if (productionPlanDetailError.value) return
    return advanceToProductionCapacity()
  }
  await syncProductionPlanSupply()
  plan = productionPlanDetail.value || plan
  productionPlanSplitReturnTarget.value = returnTarget
  productionPlanCapacityActive.value = true
  productionPlanSplitDrawer.value = normalizeProductionPlanDetailForSplitEditor({
    ...plan,
    items: [],
    material_summary: [],
    operation_splits: [],
  })
  productionPlanSplitRows.value = []
  productionPlanSplitSavedFingerprint.value = ''
  productionPlanSplitDrawerLoading.value = true
  productionPlanSplitDrawerError.value = ''
  try {
    await ensureWorkstationCapacities()
  } catch (_) {
    // The drawer can still load; capacity selection will show empty and save validation will catch it.
  }
  try {
    const reuseDetail = returnTarget === 'detail' && Number(productionPlanDetail.value?.id || 0) === Number(plan?.id || 0)
    const detail = normalizeProductionPlanDetailForSplitEditor(reuseDetail ? productionPlanDetail.value : await apiGet(productionPlanDetailEndpoint(plan)))
    productionPlanSplitDrawer.value = detail
    const savedRows = (detail.operation_splits || []).map(normalizeOperationSplit)
    productionPlanSplitSavedFingerprint.value = productionPlanSplitFingerprint(savedRows)
    productionPlanSplitRows.value = withAutoOperationSplits(savedRows, detail)
    scheduleProductionPlanSplitPreview()
    if (!reuseDetail) {
      productionPlanDetail.value = null
      productionPlanDetailError.value = ''
      productionPlanDetailSavedFingerprint.value = ''
    }
  } catch (err) {
    productionPlanSplitDrawerError.value = err.message || '加载草稿生产计划拆分失败'
  } finally {
    productionPlanSplitDrawerLoading.value = false
  }
}

function closeProductionPlanSplitDrawer(force = false) {
  if (!force && productionPlanSplitDirty.value && !window.confirm('当前产能拆分还有未保存修改，确认返回吗？')) return
  productionPlanCapacityActive.value = false
  productionPlanMaterialChangedSinceSplit.value = false
  productionPlanSplitDrawer.value = null
  productionPlanSplitRows.value = []
  productionPlanSplitSavedFingerprint.value = ''
  productionPlanSplitPreview.value = null
  productionPlanSplitPreviewError.value = ''
  productionPlanSplitPreviewLoading.value = false
  productionPlanSplitPreviewRequestSeq += 1
  if (productionPlanSplitPreviewTimer) clearTimeout(productionPlanSplitPreviewTimer)
  productionPlanSplitPreviewTimer = 0
  productionPlanSplitDrawerError.value = ''
  productionPlanSplitDrawerLoading.value = false
  productionPlanSplitDrawerSaving.value = false
  productionPlanSplitReturnTarget.value = ''
}

function addProductionPlanDrawerSplit(item, operation) {
  const identity = operationIdentity(operation)
  productionPlanSplitRows.value.push(normalizeOperationSplit({
    production_plan_id: productionPlanSplitDrawer.value?.id || 0,
    production_plan_item_id: item?.id || 0,
    operation_seq: identity.seq,
    operation_id: identity.id,
    operation: identity.name,
    spec_g: Number(item?.spec_g || 0),
    planned_qty: 0,
    batch_count_source: 'auto',
  }))
}

function removeProductionPlanDrawerSplit(split) {
  productionPlanSplitRows.value = productionPlanSplitRows.value.filter((row) => row !== split)
}

async function saveProductionPlanSplitDrawer(closeAfterSave = false) {
  if (!productionPlanOperationSplitsEndpoint(productionPlanSplitDrawer.value) || !productionPlanSplitDrawerDraft.value) return false
  const invalidRows = productionPlanSplitRows.value.filter(row => splitRowError(row) || Number(row.planned_qty || 0) <= 0)
  if (invalidRows.length) {
    productionPlanSplitDrawerError.value = `还有 ${invalidRows.length} 条工位安排的产能或批次数无效，请完善后再保存。`
    return false
  }
  productionPlanSplitDrawerSaving.value = true
  productionPlanSplitDrawerError.value = ''
  try {
    const payload = buildProductionPlanOperationSplitPayload(productionPlanSplitRows.value)
    if (productionPlanSplitReturnTarget.value === 'detail' && Number(productionPlanDetail.value?.id || 0) === Number(productionPlanSplitDrawer.value?.id || 0)) {
      productionPlanDetail.value = { ...productionPlanDetail.value, operation_splits: payload.items.map(normalizeOperationSplit) }
      const saved = await saveProductionPlanDetailDraft(true)
      if (!saved) throw new Error(productionPlanDetailError.value || '保存生产计划草稿失败')
      productionPlanSplitDrawer.value = saved
      productionPlanMaterialChangedSinceSplit.value = false
      const savedRows = (saved.operation_splits || []).map(normalizeOperationSplit)
      productionPlanSplitRows.value = savedRows
      productionPlanSplitSavedFingerprint.value = productionPlanSplitFingerprint(savedRows)
      await loadProductionPlanSplitPreview()
      notice.value = `${saved.plan_no || '生产计划'} 的产能拆分已保存。`
      if (closeAfterSave) closeProductionPlanSplitDrawer(true)
      return true
    }
    const data = await apiSend(productionPlanOperationSplitsEndpoint(productionPlanSplitDrawer.value), { body: payload })
    const savedRows = (data.rows || []).map(normalizeOperationSplit)
    productionPlanSplitRows.value = savedRows
    productionPlanSplitSavedFingerprint.value = productionPlanSplitFingerprint(savedRows)
    await loadProductionPlanSplitPreview()
    if (Number(productionPlanSplitDrawer.value?.id || 0) === Number(currentPlan.value?.id || 0)) {
      operationSplits.value = savedRows
    }
    productionPlanSplitDrawer.value = { ...productionPlanSplitDrawer.value, operation_splits: savedRows }
    productionPlanMaterialChangedSinceSplit.value = false
    notice.value = `${productionPlanSplitDrawer.value?.plan_no || '生产计划'} 的产能拆分已保存。`
    await loadProductionPlans()
    if (closeAfterSave) closeProductionPlanSplitDrawer(true)
    return true
  } catch (err) {
    productionPlanSplitDrawerError.value = err.message || '保存生产计划拆分失败'
    return false
  } finally {
    productionPlanSplitDrawerSaving.value = false
    if (!productionPlanSplitDrawerError.value) void syncProductionPlanSupply()
  }
}

async function confirmProductionPlanSplitWorkspace() {
  if (productionPlanSplitDirty.value || productionPlanSplitNeedsSupplyRecheck.value) {
    await saveProductionPlanSplitDrawer(true)
    return
  }
  notice.value = `${productionPlanSplitDrawer.value?.plan_no || '生产计划'} 的产能安排已核对。`
  closeProductionPlanSplitDrawer(true)
}

function navigateProductionView(key, params = {}) {
  const url = new URL(window.location.href)
  const returnNavigation = {
    key: props.embedded ? 'productionFlow' : 'producePlan',
    label: productionPlanDetail.value?.plan_no ? `返回生产计划 ${productionPlanDetail.value.plan_no}` : '返回生产计划',
    params: {
      ...Object.fromEntries([...url.searchParams.entries()].filter(([name]) => name !== 'view')),
      ...(productionPlanDetail.value?.id ? { production_plan_id: productionPlanDetail.value.id } : {}),
      ...(props.embedded ? { tab: 'plan' } : {}),
    },
  }
  window.dispatchEvent(new CustomEvent('kferp:navigate-view', { detail: { key, params, returnNavigation } }))
}

function openPostSubmitAction(action) {
  navigateProductionView(action.view, action.params || {})
}

async function scrollToPlanRecords() {
  planRecordsOpen.value = true
  await nextTick()
  const record = document.getElementById('production-plan-record-' + lastViewedProductionPlanID.value)
  ;(record || document.querySelector('[data-plan-records]'))?.scrollIntoView({ behavior: 'smooth', block: 'center' })
}

function returnToDemandSelection() {
  if (saving.value) return
  activePlanningStep.value = 'selectDemand'
  writePlanningLocation({ history: 'push' })
}

async function handlePlanStepClick(key) {
  if (saving.value || productionPlanDetail.value) return
  if (key === 'selectDemand') returnToDemandSelection()
  else if (key === 'reviewGap' && hasSelectedRows.value) {
    activePlanningStep.value = 'reviewGap'
    writePlanningLocation({ history: 'push' })
    await loadSelectedPlanPreview()
  }
}

async function runPlanNextStep() {
  if (saving.value || productionPlanDetail.value) return
  if (currentPlanStepKey.value === 'selectDemand') {
    if (!hasSelectedRows.value) return
    activePlanningStep.value = 'reviewGap'
    writePlanningLocation({ history: 'push' })
    await loadSelectedPlanPreview()
  } else await createProductionPlan()
}

async function refreshPlanSupply(plan, target) {
  if (!plan?.id || saving.value) return
  if (hasUnsavedPlanningChanges() && !window.confirm('刷新供应将重新读取草稿，未保存的修改会丢失。确认继续吗？')) return
  saving.value = true
  try {
    const response = await apiSend(`/api/production-plans/${plan.id}/refresh-supply`, { body: { draft_token: plan.draft_token || '', check_only: false } })
    const updated = normalizeProductionPlanDetailForSplitEditor(response.plan || response)
    if (target === 'detail') {
      productionPlanDetail.value = updated
      productionPlanDetailSavedFingerprint.value = JSON.stringify(buildProductionPlanDraftPayload(updated))
      productionPlanDetailError.value = ''
      if (updated.draft_token) reviewedProductionPlanTokens[String(updated.id)] = updated.draft_token
    }
    previewError.value = ''
    notice.value = '供应已重新计算，请核对来源仓及工位和批次后提交。'
  } catch (err) {
    const message = err.message || '刷新供应失败，草稿已保留'
    if (target === 'detail') productionPlanDetailError.value = message
    else error.value = message
  } finally { saving.value = false }
}

// Merge only server-owned observations while the user is editing. Task and
// source identities must match so a changed graph cannot inherit old inputs.
function mergeReadonlySupplyObservations(target, fresh) {
  if (!target || !fresh || Number(target.id || 0) !== Number(fresh.id || 0)) return
  if (Array.isArray(fresh.material_transfer_documents)) {
    target.material_transfer_documents = fresh.material_transfer_documents.map(row => ({ ...row }))
  }
  const identity = source => [
    source.id, source.production_plan_item_id, source.component_type, source.component_id,
    source.component_bom_spec_id, source.component_bom_variant_id, source.component_spec_g,
    source.unit, source.required_g, source.required_units, source.demand_g, source.demand_units,
    source.upstream_g, source.upstream_units,
  ].map(value => value == null ? '' : String(value)).join('\u001f')
  const latest = new Map((fresh.component_sources || []).map(source => [identity(source), source]))
  for (const source of target.component_sources || []) {
    const observed = latest.get(identity(source))
    if (!observed) continue
    for (const key of ['wip_covered_g', 'wip_covered_units']) {
      if (Object.hasOwn(observed, key)) source[key] = observed[key]
    }
  }
}

// Reconciliation is a guarded business write. Never replace in-progress input,
// and keep GET detail requests read-only.
async function syncProductionPlanSupply() {
  const plan = productionPlanDetail.value || productionPlanSplitDrawer.value
  if (!planningViewActive || document.visibilityState === 'hidden' || !productionPlanSelectable(plan) || semiFinishedEditing.value || productionSupplySyncing.value || saving.value || productionPlanDetailSaving.value || productionPlanSplitDrawerSaving.value || productionPlanDetailLoading.value || productionPlanSplitDrawerLoading.value) return
  const planID = Number(plan.id)
  const dirty = !!hasUnsavedPlanningChanges()
  productionSupplySyncing.value = true
  productionSupplyError.value = false
  productionSupplyStatus.value = '正在核对库存与在产供应…'
  try {
    const result = await apiSend(`/api/production-plans/${planID}/refresh-supply`, { body: { check_only: dirty, draft_token: plan.draft_token || '' } })
    const current = productionPlanDetail.value || productionPlanSplitDrawer.value
    if (Number(current?.id) !== planID) return
    if (current.draft_token !== plan.draft_token) return
    if (result.review_required) { productionSupplyStatus.value = result.summary; return }
    if (dirty || hasUnsavedPlanningChanges() || saving.value || productionPlanDetailSaving.value || productionPlanSplitDrawerSaving.value) {
      mergeReadonlySupplyObservations(productionPlanDetail.value, result.plan)
      mergeReadonlySupplyObservations(productionPlanSplitDrawer.value, result.plan)
      productionSupplyStatus.value = result.changed ? (dirty ? '库存或在产已变化，保存后自动更新工序；当前输入已保留。' : '供应已更新，当前输入已保留；若保存提示版本冲突，请重新加载后核对。') : '供应已核对，当前输入已保留。'
      return
    }
    const updated = normalizeProductionPlanDetailForSplitEditor(result.plan || result)
    productionPlanDetail.value = updated
    productionPlanDetailSavedFingerprint.value = JSON.stringify(buildProductionPlanDraftPayload(updated))
    if (updated.draft_token) reviewedProductionPlanTokens[String(planID)] = updated.draft_token
    if (submitSupplyReconciliationPending) {
      productionPlanDetailError.value = ''
      submitSupplyReconciliationPending = false
    }
    if (Number(currentPlan.value?.id || 0) === planID) {
      currentPlan.value = updated
      manufacturingPlan.value = updated
      operationSplits.value = updated.operation_splits || []
    }
    if (productionPlanSplitDrawer.value && Number(productionPlanSplitDrawer.value.id) === planID) {
      productionPlanSplitDrawer.value = updated
      const savedRows = (updated.operation_splits || []).map(normalizeOperationSplit)
      productionPlanSplitRows.value = savedRows
      productionPlanSplitSavedFingerprint.value = productionPlanSplitFingerprint(savedRows)
      scheduleProductionPlanSplitPreview()
    }
    productionSupplyStatus.value = result.changed ? (result.summary || '供应已变化，生产安排已更新，请核对受影响工序。') : `已按最新库存与在产供应核对 · ${new Date().toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' })}`
  } catch (err) {
    delete reviewedProductionPlanTokens[String(planID)]
    productionSupplyError.value = true
    productionSupplyStatus.value = err.status === 409 ? '草稿已被其他操作更新，当前输入已保留，请重新加载并核对。' : `供应更新失败：${err.message || '请重试'}`
    if (submitSupplyReconciliationPending) productionPlanDetailError.value = productionSupplyStatus.value
  } finally {
    productionSupplySyncing.value = false
  }
}

function applySemiFinishedStockPlan(plan, action = 'selection') {
  if (!plan?.id) return
  const updated = normalizeProductionPlanDetailForSplitEditor(plan)
  productionPlanDetail.value = updated
  productionPlanDetailSavedFingerprint.value = JSON.stringify(buildProductionPlanDraftPayload(updated))
  if (updated.draft_token) reviewedProductionPlanTokens[String(updated.id)] = updated.draft_token
  if (Number(currentPlan.value?.id || 0) === Number(updated.id)) currentPlan.value = updated
  if (Number(productionPlanSplitDrawer.value?.id || 0) === Number(updated.id)) {
    productionPlanSplitDrawer.value = updated
    const rows = (updated.operation_splits || []).map(normalizeOperationSplit)
    productionPlanSplitRows.value = rows
    productionPlanSplitSavedFingerprint.value = productionPlanSplitFingerprint(rows)
    scheduleProductionPlanSplitPreview()
  }
  notice.value = action === 'recalculate' ? '物料供应已更新，请核对生产与产能安排。' : action === 'transfer' ? '半成品已转入 WIP 仓。' : '半成品选择已保存，请核对更新后的生产与产能安排。'
}

function handleProductionSupplyVisibility() {
  if (document.visibilityState !== 'hidden') void syncProductionPlanSupply()
}

async function createProductionPlan() {
  if (saving.value || productionPlanDetail.value) return
  let keys = selectedKeys()
  if (!keys.length) return
  saving.value = true
  error.value = ''
  previewError.value = ''
  try {
    if (!planReady.value) {
      await loadSelectedPlanPreview()
      keys = selectedKeys()
      if (!keys.length || !planReady.value) {
        if (!previewError.value) previewError.value = '没有可创建的生产计划，请检查库存缺口或订单商品绑定'
        return
      }
    }
    const payload = buildProductionPlanCreatePayload(filters, keys)
    const signature = JSON.stringify(payload)
    try {
      const previous = JSON.parse(window.sessionStorage.getItem('production-plan-create-request') || 'null')
      if (previous?.signature === signature) planCreateRequestID = previous.requestID
    } catch (_) { /* Storage may be unavailable; the in-memory request id still protects retries. */ }
    if (!planCreateRequestID) planCreateRequestID = crypto.randomUUID()
    try { window.sessionStorage.setItem('production-plan-create-request', JSON.stringify({ signature, requestID: planCreateRequestID })) } catch (_) {}
    payload.request_id = planCreateRequestID
    const created = await apiSend('/api/production-plans', { body: payload })
    notice.value = `草稿 ${created.plan_no} 已创建，现在可以完善生产安排。`
    await openProductionPlanDetail(created)
    try { window.sessionStorage.removeItem('production-plan-create-request') } catch (_) {}
    await loadProductionPlans()
  } catch (err) {
    previewError.value = err.message || '创建生产计划失败，请重试；同一次请求不会重复创建。'
  } finally {
    saving.value = false
    if (productionPlanDetail.value && !productionPlanDetailError.value) void syncProductionPlanSupply()
  }
}

async function submitCurrentProductionPlan() {
  const payload = buildCurrentProductionPlanSubmitPayload(currentPlan.value)
  if (!payload.ids.length) return
  const currentSplits = (operationSplits.value || []).map(normalizeOperationSplit)
  const savedSplits = (currentPlan.value?.operation_splits || []).map(normalizeOperationSplit)
  if (productionPlanSplitFingerprint(currentSplits) !== productionPlanSplitFingerprint(savedSplits)) {
    previewError.value = '工位安排尚未保存，请进入计划详情保存并核对后提交。'
    return
  }
  saving.value = true
  previewError.value = ''
  try {
    payload.draft_tokens = reviewedProductionPlanSubmitTokens(payload.ids)
    const result = await apiSend(productionPlanBatchSubmitEndpoint(), { body: payload })
    const firstSuccess = Array.isArray(result.success) ? result.success[0] : null
    if (firstSuccess?.plan) currentPlan.value = firstSuccess.plan
    if ((currentPlan.value?.items || []).length || (currentPlan.value?.supply_gaps || []).length) manufacturingPlan.value = currentPlan.value
    postSubmitActions.value = buildProductionPlanNextActions(result)
    await loadProductionPlans()
    if (Array.isArray(result.failed) && result.failed.length) {
      previewError.value = `当前生产计划提交失败：${result.failed.map((item) => `${item.id}: ${item.error}`).join('；')}`
    }
  } catch (err) {
    previewError.value = err.message || '提交生成工单失败'
  } finally {
    saving.value = false
  }
}

async function submitSelectedProductionPlans() {
  const payload = buildProductionPlanBatchSubmitPayload(selectedProductionPlans)
  if (!payload.ids.length) return
  saving.value = true
  error.value = ''
  try {
    payload.draft_tokens = reviewedProductionPlanSubmitTokens(payload.ids)
    const result = await apiSend(productionPlanBatchSubmitEndpoint(), { body: payload })
    const firstSuccess = Array.isArray(result.success) ? result.success[0] : null
    if (firstSuccess?.plan) await openProductionPlanDetail(firstSuccess.plan)
    postSubmitActions.value = buildProductionPlanNextActions(result)
    replaceSelectedProductionPlans({})
    await loadProductionPlans()
    if (Array.isArray(result.failed) && result.failed.length) {
      error.value = `部分生产计划提交失败：${result.failed.map((item) => `${item.id}: ${item.error}`).join('；')}`
    }
  } catch (err) {
    error.value = err.message || '提交生成工单失败'
  } finally {
    saving.value = false
  }
}

function reviewedProductionPlanSubmitTokens(ids) {
  const tokens = {}
  for (const id of ids) {
    const token = reviewedProductionPlanTokens[String(id)]
    if (!token) throw new Error(`生产计划 ${id} 尚未核对，请先进入计划详情核对后再提交。`)
    tokens[String(id)] = token
  }
  return tokens
}

async function cancelProductionPlanDraft(plan, source = 'list') {
  if (saving.value || productionPlanDetailSaving.value) return
  if (!productionPlanSelectable(plan) || !productionPlanCancelEndpoint(plan)) return
  const planNo = String(plan?.plan_no || `#${Number(plan?.id || 0)}`)
  if (!window.confirm(`确认撤销生产计划草稿 ${planNo}？撤销后该草稿不能再提交，关联订单商品将回到待生产需求。`)) return

  saving.value = true
  notice.value = ''
  if (source === 'current') previewError.value = ''
  else if (source === 'detail') productionPlanDetailError.value = ''
  else error.value = ''
  try {
    const cancelled = await apiSend(productionPlanCancelEndpoint(plan), { body: {} })
    const cancelledID = Number(cancelled?.id || plan?.id || 0)
    const cancelledCurrentPlan = productionPlanCancelTargetsCurrentPlan({ id: cancelledID }, currentPlan.value) || Number(productionPlanDetail.value?.id) === cancelledID
    delete selectedProductionPlans[String(cancelledID)]

    if (cancelledCurrentPlan) {
      currentPlan.value = null
      activePlanningStep.value = 'selectDemand'
      operationSplits.value = []
      postSubmitActions.value = []
    }
    if (Number(productionPlanDetail.value?.id || 0) === cancelledID) {
      await closeProductionPlanDetail(true, false)
    }
    if (Number(productionPlanSplitDrawer.value?.id || 0) === cancelledID) {
      closeProductionPlanSplitDrawer()
    }

    if (cancelledCurrentPlan) {
      replaceSelected({})
      if (previewTimer) {
        clearTimeout(previewTimer)
        previewTimer = 0
      }
      previewRequestSeq += 1
      previewLoading.value = false
      planRows.value = []
      initialMaterials.value = []
      filters.demand_status = defaultProductionDemandStatusFilter()
      updateUrl(false)
    }
    notice.value = `生产计划草稿 ${planNo} 已撤销，相关订单商品已回到待生产需求。`

    await Promise.all([
      refreshProductionDemandAfterDraftCancel(!cancelledCurrentPlan),
      loadProductionPlans(),
    ])
  } catch (err) {
    const message = err.message || '撤销生产计划草稿失败'
    if (source === 'current') previewError.value = err.message || '撤销生产计划草稿失败'
    else if (source === 'detail') productionPlanDetailError.value = err.message || '撤销生产计划草稿失败'
    else error.value = message
  } finally {
    saving.value = false
  }
}

async function cancelSubmittedProductionPlan(plan, source = 'detail') {
  if (!productionPlanCanCancelSubmitted(plan) || !productionPlanCancelEndpoint(plan)) return
  const planNo = String(plan?.plan_no || `#${Number(plan?.id || 0)}`)
  if (!window.confirm(`确认取消已提交生产计划 ${planNo}？所有未开工工单会一并取消，预留库存将释放。`)) return
  saving.value = true
  notice.value = ''
  if (source === 'detail') productionPlanDetailError.value = ''
  else error.value = ''
  try {
    await apiSend(productionPlanCancelEndpoint(plan), { body: {} })
    const cancelledID = Number(plan?.id || 0)
    delete selectedProductionPlans[String(cancelledID)]
    if (Number(currentPlan.value?.id || 0) === cancelledID) {
      currentPlan.value = null
      operationSplits.value = []
      postSubmitActions.value = []
    }
    if (Number(productionPlanDetail.value?.id || 0) === cancelledID) closeProductionPlanDetail()
    notice.value = `已提交生产计划 ${planNo} 已取消，未开工工单和库存预留已释放。`
    await Promise.all([load(false), loadProductionPlans()])
  } catch (err) {
    const message = err.message || '取消已提交生产计划失败'
    if (source === 'detail') productionPlanDetailError.value = message
    else error.value = message
  } finally {
    saving.value = false
  }
}

function openShipReadyOrders() {
  window.dispatchEvent(new CustomEvent('kferp:navigate-view', {
    detail: { key: 'orders', params: { ship_ready: '1' } },
  }))
}

onMounted(async () => {
  await Promise.allSettled([loadWorkstationCapacities(), loadWarehouses()])
  if (planningDisposed) return
  await restorePlanningLocation()
  if (planningDisposed) return
  if (initialReplanPlanID > 0 && initialReplanItemID > 0) await beginProductionReplan({ production_plan_id: initialReplanPlanID, id: initialReplanItemID })
  await loadProductionPlans()
  if (planningDisposed) return
  if (new URL(window.location.href).hash === '#plan-records') { await nextTick(); scrollToPlanRecords() }
  window.addEventListener('beforeunload', handlePlanningBeforeUnload)
  window.addEventListener('popstate', handlePlanningPopState)
  window.addEventListener('kferp:before-navigate', handlePlanningNavigation)
  document.addEventListener('visibilitychange', handleProductionSupplyVisibility)
  window.addEventListener('focus', handleProductionSupplyVisibility)
  productionSupplyTimer = setInterval(() => syncProductionPlanSupply(), 15000)
})
onActivated(() => { planningViewActive = true; void syncProductionPlanSupply() })
onDeactivated(() => { planningViewActive = false })

watch(() => [props.viewParams?.customer_id, props.customerContextId], async () => {
  const nextCustomerID = String(props.customerContextId || props.viewParams?.customer_id || '')
  if (String(filters.customer_id || '') === nextCustomerID) return
  filters.customer_id = nextCustomerID
  await load(false)
})

watch(() => Number(props.viewParams?.production_plan_id || 0), async (planID) => {
  if (planID <= 0 || Number(productionPlanDetail.value?.id || 0) === planID) return
  await openProductionPlanDetail({ id: planID }, { history: 'replace' })
})

watch(selectedSignature, () => {
  if (productionPlanDetail.value || restoringPlanningLocation) return
  resetCurrentPlanForSelection()
  updateUrl()
  schedulePlanPreview()
})

watch(() => [filters.from, filters.to, filters.customer_id, filters.demand_status], () => {
  if (!restoringPlanningLocation && !productionPlanDetail.value && hasSelectedRows.value) {
    resetCurrentPlanForSelection()
    schedulePlanPreview()
  }
})

watch(productionPlanSplitRows, () => {
  scheduleProductionPlanSplitPreview()
}, { deep: true })

onBeforeUnmount(() => {
  planningDisposed = true
  planningViewActive = false
  planningLocationRequestSeq++
  window.removeEventListener('beforeunload', handlePlanningBeforeUnload)
  window.removeEventListener('popstate', handlePlanningPopState)
  window.removeEventListener('kferp:before-navigate', handlePlanningNavigation)
  window.removeEventListener('focus', handleProductionSupplyVisibility)
  document.removeEventListener('visibilitychange', handleProductionSupplyVisibility)
  if (productionSupplyTimer) clearInterval(productionSupplyTimer)
  detailRequestSeq += 1
  stopCreationPreview()
  if (previewTimer) clearTimeout(previewTimer)
  if (productionPlanSplitPreviewTimer) clearTimeout(productionPlanSplitPreviewTimer)
  stopTableScrollDrag()
})
</script>

<style scoped>
.page.detail-open { padding: 0; background: #f7f9f7; }
.page.detail-open > :not(.production-plan-workspace-shell) { display: none !important; }
.production-plan-workspace-shell { min-width: 0; }
.supply-status { padding: 10px 28px; color: #205b43; background: #eef8f1; font-size: 13px; overflow-wrap: anywhere; }
.supply-status.supply-error { color: #9a3428; background: #fff2ef; }
.supply-status button { margin-left: 10px; cursor: pointer; }
.page:not(.detail-open) { display:flex; flex-direction:column; min-height:calc(100dvh - 56px); }
.page.embedded:not(.detail-open) { min-height:calc(100dvh - 196px); }
.page:not(.detail-open) > * { flex-shrink:0; }
.demand-product-row { background: #f3f5f6; font-weight: 600; }
.demand-orders { min-width: 180px; max-width: 320px; white-space: normal; overflow-wrap: anywhere; }
.demand-order-detail { padding: 6px 0; border-top: 1px solid #e5e7eb; }
.demand-order-detail small { display: block; }
.page { padding: 16px; display: grid; gap: 16px; }
.panel { min-width: 0; box-sizing: border-box; border: 1px solid #eee; border-radius: 10px; padding: 12px; }
.plan-page-head { padding: 18px; }
.plan-page-head h1 { margin: 0; font-size: 28px; line-height: 1.2; }
.plan-page-head p { margin: 6px 0 0; color: #666; }
.advanced-filters { margin-top: 10px; }
.advanced-filters summary { color: #4b5563; cursor: pointer; font-weight: 600; }
.advanced-filters .filters { margin-top: 12px; }
.panel-head { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 12px; }
.panel-head h2, .section-title { margin: 0; font-size: 18px; font-weight: 700; }
.planning-workbench { display: grid; grid-template-columns: minmax(300px, .95fr) minmax(0, 1.35fr); gap: 16px; align-items: start; }
.demand-selection-workspace { grid-template-columns: minmax(0, 1fr); }
.demand-search { width: min(340px, 46vw); }
.planning-workbench.demand-collapsed { grid-template-columns: minmax(150px, 180px) minmax(0, 1fr); }
.planning-workbench.current-plan-collapsed { grid-template-columns: minmax(0, 1fr) minmax(150px, 180px); }
.demand-panel, .current-plan-panel { min-width: 0; }
.demand-panel.is-collapsed, .current-plan-panel.is-collapsed { min-height: 116px; }
.current-plan-content { display: grid; gap: 18px; min-width: 0; }
.current-plan-content > div { min-width: 0; }
.compact-head { margin-bottom: 8px; }
.empty-state { border: 1px dashed #d1d5db; border-radius: 8px; padding: 14px; display: grid; gap: 6px; background: #fafafa; }
.collapsed-panel-summary { border: 1px dashed #d1d5db; border-radius: 8px; padding: 10px; color: #666; background: #fafafa; font-size: 13px; }
.demand-blocking-reason { margin: 6px 0 0; max-width: 320px; white-space: normal; overflow-wrap: anywhere; color: #9a3412; font-size: 13px; line-height: 1.5; }
.panel-head-actions { display: flex; align-items: center; justify-content: flex-end; flex-wrap: wrap; gap: 8px; }
.collapse-button { white-space: nowrap; }
.preview-loading { margin-bottom: 10px; }
.filters { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; }
.production-plan-filters { grid-template-columns: repeat(4, minmax(0, 1fr)) auto; align-items: end; }
.filters label, .actions { display: flex; gap: 8px; }
.filters label { flex-direction: column; }
.filters span { font-size: 12px; color: #666; }
.actions { margin-top: 12px; flex-wrap: wrap; }
.plan-list-actions { margin: 12px 0; }
.current-plan-actions { align-items: center; }
.production-step-panel { position: sticky; top: 48px; z-index: 12; display: grid; gap: 10px; background: #fff; }
.production-steps { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 8px; }
.production-step { min-width: 0; width: 100%; border: 1px solid #e5e7eb; border-radius: 8px; padding: 8px; display: flex; align-items: center; gap: 8px; background: #f9fafb; color: #4b5563; text-align: left; font: inherit; cursor: pointer; }
.production-step:hover { border-color: #111; }
.production-step span { flex: 0 0 auto; width: 24px; height: 24px; border-radius: 999px; display: inline-flex; align-items: center; justify-content: center; background: #e5e7eb; color: #374151; font-size: 12px; font-weight: 800; }
.production-step strong { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 13px; }
.production-step.done { border-color: #bbf7d0; background: #f0fdf4; color: #166534; }
.production-step.done span { background: #22c55e; color: #fff; }
.production-step.active { border-color: #111; background: #111; color: #fff; }
.production-step.active span { background: #fff; color: #111; }
.sticky-next-action { display: flex; align-items: center; justify-content: space-between; gap: 12px; border-top: 1px solid #eee; padding-top: 10px; }
.sticky-next-action div { display: grid; gap: 3px; min-width: 0; }
.sticky-next-action span { color: #666; font-size: 13px; }
.next-step-panel { margin-top: 12px; border: 1px solid #dbeafe; border-radius: 8px; padding: 12px; background: #eff6ff; display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.gap-review-workspace, .schedule-workspace { display: grid; gap: 16px; }
.gap-conclusion { display: flex; align-items: center; gap: 12px; padding: 16px 18px; border-color: #fed7aa; background: #fff7ed; }
.gap-conclusion-icon { flex: 0 0 auto; width: 30px; height: 30px; border-radius: 999px; display: inline-flex; align-items: center; justify-content: center; background: #ea580c; color: #fff; font-weight: 800; }
.gap-conclusion strong { color: #9a3412; font-size: 16px; }
.gap-conclusion p { margin: 4px 0 0; color: #7c2d12; font-size: 13px; }
.gap-section { padding: 0; overflow: hidden; }
.gap-section-head { padding: 16px 18px; display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; border-bottom: 1px solid #eee; }
.gap-section-head h2 { margin: 0; font-size: 19px; }
.gap-section-head p { margin: 5px 0 0; color: #666; }
.count-badge { border-radius: 999px; padding: 4px 10px; background: #f3f4f6; color: #374151; white-space: nowrap; }
.gap-section .error, .gap-section .preview-loading { margin: 12px 16px; }
.gap-section table { min-width: 860px; }
.gap-section th { color: #4b5563; background: #fafafa; font-size: 13px; }
.gap-section th:first-child, .gap-section td:first-child { padding-left: 18px; }
.gap-section th:last-child, .gap-section td:last-child { padding-right: 18px; }
.shortage-text { color: #c2410c; }
.material-section-head { align-items: center; }
.material-filters { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 6px; }
.filter-chip { border: 1px solid #d1d5db; background: #fff; color: #4b5563; border-radius: 999px; padding: 6px 10px; }
.filter-chip.active { border-color: #111; background: #111; color: #fff; }
.material-decision { display: inline-flex; border-radius: 999px; padding: 3px 9px; font-weight: 700; white-space: nowrap; }
.decision-manufacture { background: #ffedd5; color: #c2410c; }
.decision-purchase { background: #fef2f2; color: #b91c1c; }
.decision-waiting { background: #eff6ff; color: #1d4ed8; }
.decision-satisfied { background: #f0fdf4; color: #15803d; }
.workspace-actions { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding-top: 14px; margin-top: 14px; border-top: 1px solid #eee; }
.gap-review-actions { margin-top: 0; padding: 2px 0 0; border: 0; }
.schedule-summary { padding: 18px; }
.schedule-summary h2 { margin: 4px 0 0; }
.schedule-summary p { margin: 6px 0 0; color: #666; }
.eyebrow { color: #6b7280; font-size: 12px; font-weight: 700; letter-spacing: .05em; }
.schedule-metrics { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 10px; margin: 14px 0; }
.schedule-metrics div { border: 1px solid #e5e7eb; border-radius: 8px; padding: 12px; display: grid; gap: 5px; background: #fafafa; }
.schedule-metrics span { color: #666; font-size: 12px; }
.schedule-metrics strong { font-size: 18px; }
.schedule-source-section { margin-top: 16px; }
.schedule-source-section > p { margin: 5px 0 10px; }
.schedule-actions { justify-content: flex-end; flex-wrap: wrap; }
.schedule-help { text-align: right; font-size: 13px; }
.filter-action { min-height: 42px; }
.section-title-with-checkbox { display: inline-flex; align-items: center; gap: 8px; }
.section-hint { margin: 6px 0 10px; }
input, select, button { font: inherit; }
input { width: 100%; padding: 10px; border: 1px solid #ddd; border-radius: 8px; }
select { width: 100%; padding: 10px; border: 1px solid #ddd; border-radius: 8px; background: #fff; }
button { border-radius: 8px; padding: 10px 12px; cursor: pointer; }
input.bulk-checkbox { width: 18px; min-width: 18px; height: 18px; padding: 0; cursor: pointer; }
input.bulk-checkbox:disabled { cursor: not-allowed; opacity: 0.45; }
.primary { border: 1px solid #111; background: #111; color: #fff; }
.secondary { border: 1px solid #999; background: #fff; color: #111; }
.compact { min-height: 30px; padding: 5px 10px; }
.link-button { border: 0; background: transparent; color: #111; padding: 0; text-align: left; text-decoration: underline; text-underline-offset: 3px; }
.plan-no-button { font-weight: 700; }
.status { display: inline-flex; border: 1px solid #d1d5db; border-radius: 999px; padding: 2px 8px; background: #f9fafb; color: #374151; white-space: nowrap; }
.status-draft { border-color: #d1d5db; background: #f3f4f6; color: #374151; }
.status-submitted { border-color: #93c5fd; background: #eff6ff; color: #1d4ed8; }
.status-in-progress { border-color: #fdba74; background: #fff7ed; color: #c2410c; }
.status-completed { border-color: #86efac; background: #f0fdf4; color: #15803d; }
.status-cancelled { border-color: #fca5a5; background: #fef2f2; color: #b91c1c; }
.status-unknown { border-color: #e5e7eb; background: #f9fafb; color: #4b5563; }
.status-demand-unplanned { border-color: #d1d5db; background: #f9fafb; color: #374151; }
.status-demand-in-production { border-color: #fdba74; background: #fff7ed; color: #c2410c; }
.status-demand-completed { border-color: #86efac; background: #f0fdf4; color: #15803d; }
.status-demand-blocked { border-color: #fca5a5; background: #fef2f2; color: #b91c1c; }
.blocking-reason { color: #b91c1c; font-weight: 600; overflow-wrap: anywhere; }
.plan-result { margin-top: 12px; display: flex; gap: 12px; align-items: center; }
.table-wrap { overflow: auto; max-width: 100%; }
.drag-scroll-wrap { cursor: grab; overscroll-behavior: auto; scrollbar-gutter: stable; -webkit-overflow-scrolling: touch; }
.drag-scroll-wrap.is-dragging-scroll { cursor: grabbing; user-select: none; }
table { width: 100%; border-collapse: collapse; min-width: 980px; }
.materials-table { min-width: 760px; }
.plan-preview-table { min-width: 1040px; }
.component-source-table { min-width: 920px; }
.component-source-table select { min-width: 300px; }
th, td { border-bottom: 1px solid #f1f1f1; padding: 10px 8px; text-align: left; vertical-align: top; }
td small { display: block; color: #666; line-height: 1.6; }
.muted { color: #666; }
.error, .ok { border-radius: 8px; padding: 10px; margin-bottom: 12px; }
.error { background: #ffecec; border: 1px solid #ffb9b9; }
.ok { background: #e9ffe9; border: 1px solid #b8f5b8; }
.direct-ship-tip { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.direct-ship-tip div { display: grid; gap: 4px; }
.direct-ship-tip span { color: #28633b; font-size: 13px; }
.drawer-backdrop { position: fixed; inset: 0; z-index: 40; background: rgba(17, 24, 39, 0.28); display: flex; justify-content: flex-end; }
.production-plan-detail-drawer { width: min(980px, 100vw); height: 100vh; overflow: auto; background: #fff; box-shadow: -12px 0 28px rgba(15, 23, 42, 0.18); padding: 18px; display: grid; align-content: start; gap: 16px; }
.drawer-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; border-bottom: 1px solid #eee; padding-bottom: 12px; }
.drawer-head h2 { margin: 4px 0 0; font-size: 22px; }
.drawer-head p { margin: 6px 0 0; color: #666; }
.drawer-head-actions { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; justify-content: flex-end; }
.drawer-loading { padding: 12px 0; }
.detail-section { display: grid; gap: 10px; }
.detail-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 10px; margin: 0; }
.detail-grid div { border: 1px solid #eee; border-radius: 8px; padding: 10px; min-width: 0; }
.detail-grid dt { font-size: 12px; color: #666; margin-bottom: 4px; }
.detail-grid dd { margin: 0; overflow-wrap: anywhere; }
.detail-table { min-width: 860px; }
.compact-table { min-width: 560px; }
.route-block { border: 1px solid #eee; border-radius: 8px; padding: 10px; display: grid; gap: 8px; }
.route-title { font-weight: 700; }
.operation-list { display: flex; flex-wrap: wrap; gap: 8px; }
.operation-pill { border: 1px solid #e5e7eb; border-radius: 999px; padding: 4px 8px; background: #f9fafb; color: #374151; }
.result-summary { display: flex; gap: 10px; align-items: center; flex-wrap: wrap; }
.result-summary span { border: 1px solid #e5e7eb; border-radius: 999px; padding: 4px 8px; background: #f9fafb; }
.danger-text { color: #a33; border-color: #d8b4b4; }

@media (max-width: 900px) {
  .page { padding: 12px; }
  .planning-workbench,
  .planning-workbench.demand-collapsed,
  .planning-workbench.current-plan-collapsed { grid-template-columns: 1fr; }
  .filters, .production-plan-filters { grid-template-columns: 1fr; }
  .production-step-panel { position: static; }
  .production-steps { grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .production-step { justify-content: center; padding: 8px 5px; }
  .production-step strong { font-size: 12px; }
  .demand-search { width: 100%; }
  .gap-section-head, .material-section-head { align-items: stretch; flex-direction: column; }
  .material-filters { justify-content: flex-start; }
  .workspace-actions { align-items: stretch; flex-direction: column; }
  .schedule-metrics { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .sticky-next-action, .next-step-panel { align-items: stretch; flex-direction: column; }
  .direct-ship-tip { align-items: stretch; flex-direction: column; }
  .production-plan-detail-drawer { width: 100vw; padding: 14px; }
  .drawer-head { flex-direction: column; }
  .detail-grid { grid-template-columns: 1fr; }
}

/* The creation flow shares the plan document's calm, compact visual language. */
.page { --plan-green:#238653; --plan-ink:#111827; --plan-border:#e1e7ed; gap:18px; padding:22px 24px 0; background:#fff; color:var(--plan-ink); }
.plan-page-head { padding:0; border:0; }
.creation-title { display:flex; align-items:center; gap:14px; flex-wrap:wrap; }
.creation-title h1 { margin:0; font-size:25px; }
.creation-badge { font-size:12px; color:#65748b; background:#f1f4f7; border:1px solid var(--plan-border); padding:4px 9px; border-radius:5px; }
.plan-page-head p { color:#64748b; margin:8px 0 0; font-size:13px; }
.plan-page-head .panel-head { margin:0; }
.production-step-panel { position:static; padding:0; border:0; }
.production-steps { display:flex; justify-content:flex-start; gap:28px; border-bottom:1px solid var(--plan-border); padding:0 0 12px; }
.production-step { flex:0 0 auto; width:auto; border:0; padding:6px 0; background:transparent; color:#64748b; }
.production-step span { background:#eef2f5; color:#64748b; border:0; }
.production-step.active { background:transparent; color:var(--plan-green); border:0; }
.production-step.active span,.production-step.done span { background:var(--plan-green); color:white; }
.creation-summary { display:flex; gap:16px; align-items:center; background:#ecf7f1; border-radius:8px; padding:18px 20px; color:var(--plan-green); }
.creation-summary>div { display:grid; gap:6px; min-width:0; }
.creation-summary strong { color:#102820; font-size:17px; line-height:1.5; }
.creation-summary span { color:#5d6f69; font-size:13px; }
.demand-selection-workspace,.gap-review-workspace { display:grid; grid-template-columns:minmax(0,1fr) 290px; gap:22px; align-items:start; }
.demand-panel,.gap-section { padding:0; border:1px solid var(--plan-border); border-radius:8px; overflow:hidden; }
.demand-panel>.panel-head { padding:14px; flex-wrap:wrap; }
.advanced-filters { border:0; border-bottom:1px solid var(--plan-border); padding:12px 14px; margin:0; }
.advanced-filters summary { color:#2563a5; font-size:13px; }
.advanced-filters .filters { margin-top:12px; }
.demand-panel .demand-search { width:220px; padding:7px 10px; font-size:13px; border-color:var(--plan-border); }
.pending-processing { margin:0 14px 14px; padding:12px 14px; border:1px solid #d3e6da; border-radius:8px; background:#f4f9f5; font-size:13px; line-height:1.5; }
.pending-processing h3 { margin:0; color:#205641; font-size:14px; }
.pending-processing p { margin:4px 0 8px; color:#526b5d; }
.pending-processing ul { margin:0; padding:0; max-height:280px; overflow:auto; list-style:none; }
.pending-processing li { display:grid; grid-template-columns:repeat(3,minmax(0,1fr)) auto; gap:10px; align-items:center; padding:9px 0; border-top:1px solid #dce6e0; overflow-wrap:anywhere; }
.pending-processing li>div { display:grid; justify-items:start; align-content:start; gap:2px; }
.pending-processing li>button { justify-self:start; }
.pending-processing small { color:#526b5d; font-size:12px; }
.pending-processing span { color:#9a3e09; }
@media(max-width:680px) { .pending-processing li { grid-template-columns:1fr; gap:6px; } }
.demand-table { min-width:1100px; width:100%; table-layout:fixed; font-size:13px; }
.demand-table th:nth-child(1) { width:44px; }
.demand-table th:nth-child(2) { width:135px; }
.demand-table th:nth-child(3) { width:155px; }
.demand-table th:nth-child(4) { width:75px; }
.demand-table th:nth-child(5),.demand-table th:nth-child(6),.demand-table th:nth-child(7) { width:78px; }
.demand-table th:nth-child(8) { width:90px; }
.demand-table th:nth-child(9) { width:240px; }
.demand-table td:nth-child(4),.demand-table td:nth-child(5),.demand-table td:nth-child(6),.demand-table td:nth-child(7),.demand-table td:nth-child(8) { white-space:nowrap; }
.demand-table th { white-space:nowrap; }
.demand-orders { overflow-wrap:anywhere; }
.demand-product-row { background:#f4f6f8; }
.demand-table .row-selected { background:#edf8f1; }
.demand-product-row button { border:0; background:transparent; color:#172b23; font-weight:700; padding:2px 0; }
.demand-table th,.gap-section th { background:#f2f4f7; font-size:12px; color:#243247; padding:9px 10px; }
.demand-table td,.gap-section td { padding:11px 10px; border-color:#e9edf1; }
.demand-table input[type=checkbox] { accent-color:var(--plan-green); width:16px; height:16px; }
.demand-table summary,.gap-section summary,.text-action { color:#2563a5; cursor:pointer; }
.gap-review-main { display:grid; gap:18px; min-width:0; }
.gap-conclusion { display:flex; gap:12px; align-items:center; background:#f7faf8; padding:13px 16px; border:1px solid #e0e9e3; box-shadow:none; }
.gap-conclusion-icon { background:transparent; color:#238653; flex:0 0 auto; }
.gap-conclusion strong { font-size:14px; color:#172b21; }
.gap-conclusion p { margin:4px 0 0; font-size:12px; color:#64748b; }
.gap-section h2 { font-size:17px; }
.gap-section table { min-width:760px; font-size:13px; }
.filter-chip.active { background:#eaf6ef; border-color:#b5d8c5; color:#23724c; }
.creation-sidebar { min-width:0; border-left:1px solid var(--plan-border); padding-left:20px; position:sticky; top:18px; }
.sidebar-heading { display:flex; align-items:center; justify-content:space-between; gap:10px; }
.sidebar-heading h2 { font-size:18px; margin:0; }
.sidebar-heading>span { color:#64748b; background:#f3f5f7; padding:4px 7px; border-radius:5px; font-size:12px; }
.creation-sidebar>p { color:#64748b; font-size:12px; line-height:1.6; }
.selected-spec { display:flex; justify-content:space-between; align-items:flex-start; gap:10px; padding:13px 0; border-bottom:1px solid var(--plan-border); }
.selected-spec>div { display:grid; gap:5px; min-width:0; font-size:13px; }
.selected-spec span { color:#42556a; }
.selected-spec small { color:#7b8797; overflow-wrap:anywhere; }
.text-action { flex-shrink:0; font-size:12px; padding:0; border:0; background:none; }
.sidebar-note { display:flex; gap:8px; margin-top:18px; padding-top:14px; border-top:1px solid var(--plan-border); color:#64748b; font-size:12px; line-height:1.7; }
.sidebar-note svg { flex:0 0 auto; margin-top:2px; color:var(--plan-green); }
.selection-empty { padding:32px 8px; background:#f8fafb; text-align:center; color:#64748b; font-size:14px; line-height:1.8; border-radius:8px; }
.review-check { display:flex; gap:12px; align-items:flex-start; border:1px solid var(--plan-border); padding:15px 12px; border-radius:7px; margin-top:10px; color:var(--plan-green); }
.review-check>div { display:grid; gap:6px; min-width:0; }
.review-check strong { color:var(--plan-ink); font-size:14px; }
.review-check span { font-size:12px; line-height:1.6; }
.review-check.warning { color:#ca7a12; border-color:#ecdabe; background:#fffdf8; }
.review-check svg { flex:0 0 auto; }
.creation-footer { position:sticky; bottom:0; z-index:20; display:flex; justify-content:space-between; align-items:center; gap:16px; margin:auto -24px 0; padding:14px 24px; border-top:1px solid var(--plan-border); background:rgba(255,255,255,.98); box-shadow:0 -4px 14px #14263408; }
.creation-footer>div:first-child { display:grid; gap:5px; }
.creation-footer strong { font-size:14px; }
.creation-footer span { font-size:12px; color:#64748b; }
.creation-footer-actions { display:flex; align-items:center; gap:10px; flex-shrink:0; }
.page .primary { display:inline-flex; align-items:center; justify-content:center; gap:7px; border-color:var(--plan-green); background:var(--plan-green); color:#fff; }
.page .secondary { border-color:#ccd5df; color:#253347; background:#fff; }
.page button:disabled { opacity:.45; cursor:not-allowed; }
.page button:focus-visible,.page summary:focus-visible,.page input:focus-visible { outline:2px solid #3182ba; outline-offset:3px; }
#plan-records { scroll-margin-top:18px; margin-top:16px; }
@media(max-width:1100px) { .demand-selection-workspace,.gap-review-workspace { grid-template-columns:minmax(0,1fr) 235px; gap:16px; } .creation-sidebar { padding-left:15px; } }
@media(max-width:850px) { .demand-selection-workspace,.gap-review-workspace { grid-template-columns:1fr; } .creation-sidebar { border-left:0; border-top:1px solid var(--plan-border); padding:18px 0 0; position:static; } .page { padding:16px 16px 0; } .creation-footer { margin:0 -16px; padding:12px 16px; } .plan-page-head .panel-head { align-items:flex-start; gap:12px; } .creation-footer>div:first-child { max-width:45%; } }
@media(max-width:560px) { .creation-footer { flex-wrap:wrap; } .creation-footer>div:first-child { max-width:none; } .creation-footer-actions { width:100%; justify-content:flex-end; } .creation-footer .primary { flex:1; } .creation-title h1 { font-size:22px; } .creation-summary { padding:14px; } .creation-summary strong { font-size:15px; } }
</style>
