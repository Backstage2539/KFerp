<script setup lang="ts">
import { onBeforeUnmount, reactive, ref } from 'vue'
import { createProcessingRequest, previewProcessingRequest, type ProcessingRequest, type ProcessingRequestPreview } from '../api/customerPortal'
import { RoastOrder, roastWeight, type RoastPayload } from '../utils/roastOrder'
import { processingMaterialAmount } from '../utils/customerFulfillment'
import { supplyOwnerLabel, type WorkOrderProduct } from '../utils/workOrderTypes'
import CustomerProcessingQuote from './CustomerProcessingQuote.vue'
import CustomerWorkOrderReceipt from './CustomerWorkOrderReceipt.vue'

const props = defineProps<{token:string; products:WorkOrderProduct[]; showFees:boolean; previous?:ProcessingRequest}>()
const emit = defineEmits<{(event:'busy',busy:boolean):void;(event:'submitted'):void}>()
const body = (payload:RoastPayload) => props.previous ? {
  ...payload, replaces_request_id:props.previous.id,
  expected_completion_date:props.previous.expected_completion_date || '',note:props.previous.note || '',
} : payload
const order = reactive(new RoastOrder<ProcessingRequestPreview>(payload=>previewProcessingRequest(props.token,body(payload))))
const saving = ref(false)
const showMaterials = ref(false)
const receipt = ref<ProcessingRequest|null>(null)
let active = true
if (props.previous || props.products.length === 1) order.start(props.products[0],props.previous?.roast_batch)
onBeforeUnmount(()=>{active=false;order.dispose()})

function inputKilograms(event:unknown) {
  order.setCustomKg((event as {detail:{value:string}}).detail.value,true)
}

function inputQty(index:number, event:unknown) {
  const value = (event as {detail:{value:string}}).detail.value
  order.setQuantity(index,value,true)
}

async function submit() {
  if (saving.value || !order.ready || receipt.value) return
  saving.value = true
  emit('busy',true)
  try {
    const created = await createProcessingRequest(props.token,body(order.payload()))
    if (!active) return
    receipt.value = created
    emit('submitted')
    if (created.id) uni.redirectTo({url:'/pages/processing-request-detail/processing-request-detail?id='+created.id+'&submitted=1'})
  } catch (error) {
    if (active) order.failed(error instanceof Error ? error.message : '提交失败，请重新试算。')
  } finally {
    saving.value = false
    emit('busy',false)
  }
}
</script>

<template>
  <CustomerWorkOrderReceipt v-if="receipt" :order="receipt" type-name="咖啡烘焙" />
  <view v-else class="roast">
    <view class="heading"><text class="title">{{ products[0].product_name || products[0].name }}</text><text class="badge">咖啡烘焙</text></view>
    <text v-if="previous" class="note">按当前配方及费率重新试算，确认后将用新工单替换 {{ previous.request_no }}。</text>
    <view class="group">
      <text>包装规格</text>
      <button v-for="p in products" :key="p.id" :class="{chosen:p.id===order.product?.id}" :disabled="saving" @tap="order.switchProduct(p)">{{ p.spec_name || p.name }}</button>
    </view>
    <view v-if="order.capacities.length" class="batches">
      <view class="group">
        <text>烘焙数量</text><text class="note">可多选</text>
        <text v-if="order.input" class="total">合计 {{ roastWeight(order.input) }}</text>
      </view>
      <view class="group">
        <button v-for="g in order.capacities" :key="g" :class="{chosen:order.presets.includes(g)}" :disabled="saving" @tap="order.chooseBatch(g)">{{ roastWeight(g) }}</button>
        <view class="custom-kg" :class="{invalid:!!order.customError}">
          <text>自定义</text>
          <input type="digit" aria-label="自定义烘焙数量（kg）" :disabled="saving" :value="order.customKg"
            :placeholder="'大于 '+order.capacities[0]/1000" @input="inputKilograms" />
          <text>kg</text>
        </view>
      </view>
      <text v-if="order.customError" class="alert">{{ order.customError }}</text>
      <text v-else-if="!order.input" class="note">可单独填写自定义数量，也可与所选档位相加。按预计熟豆量自动装满。</text>
    </view>
    <view v-if="order.plan" class="balance">
      <view class="stats">
        <view>预计产出<text>{{ order.plan.output_g }} g</text></view>
        <view>已分配<text>{{ order.plan.output_g - order.plan.remaining_g }} g</text></view>
        <view>熟豆余料<text class="green">{{ order.plan.remaining_g }} g</text></view>
      </view>
      <view class="meter"><view v-for="row in order.rows" :key="row.id" :style="{width:row.share,background:row.color}" /></view>
    </view>
    <view v-for="row in order.rows" :key="row.id" class="line">
      <view class="heading">
        <view class="dot" :style="{background:row.color}" />
        <text class="name">{{ row.label }}</text>
        <button v-if="row.index" :disabled="saving" class="link" @tap="order.remove(row.index)">移除</button>
      </view>
      <view v-if="row.variants.length" class="group">
        <text>切换规格</text>
        <button v-for="v in row.variants" :key="v.id" :disabled="saving" @tap="order.replace(row.index,v.id)">{{ v.label }}</button>
      </view>
      <view class="group">
        <button :class="{chosen:row.fill}" :disabled="saving" @tap="order.setQuantity(row.index,null)">装满</button>
        <view class="counter">
          <button :disabled="saving || !Number(row.amount)" @tap="order.adjust(row.index,-1)">−</button>
          <input type="number" :disabled="saving" :value="row.amount" :aria-label="row.label+' 袋数'" @input="inputQty(row.index,$event)" />
          <button :disabled="saving || row.amount==='' || Number(row.amount)>=row.maximum" @tap="order.adjust(row.index,1)">＋</button>
        </view>
        <text>袋</text>
      </view>
      <text v-if="row.error" class="alert">{{ row.error }}</text>
      <text v-else-if="order.plan" class="note">最低 {{ row.minimum }} 袋 · 最多 {{ row.maximum }} 袋 · 用豆 {{ row.used }} g</text>
      <view v-if="row.boxes.length && order.plan" class="boxing">
        <view class="group">
          <text>装盒规格</text>
          <button :disabled="saving" :class="{chosen:!row.box}" @tap="order.pack(row.index,0)">不装盒</button>
          <button v-for="box in row.boxes" :key="box.id" :class="{chosen:box.selected}" :disabled="saving || !box.fits"
            @tap="order.pack(row.index,box.id)">{{ box.label }}<text v-if="box.hint" class="note">{{ box.hint }}</text></button>
        </view>
        <text v-if="row.packing" class="name">{{ row.packing }}</text>
      </view>
    </view>
    <view v-if="order.offers.length" class="more">
      <text class="name">还可生产</text>
      <view class="group">
        <button v-for="offer in order.offers" :key="offer.id" :disabled="saving" @tap="order.add(offer.id)">
          ＋ {{ offer.label }}<text class="note">最多 {{ offer.maximum }} 袋 · 最低 {{ offer.minimum }} 袋</text>
        </button>
      </view>
    </view>
    <text v-for="notice in order.notices" :key="notice" class="note">{{ notice }}</text>
    <text v-if="order.pending" class="note">正在试算…</text>
    <text v-if="order.problem" class="alert">{{ order.problem }}</text>
    <button v-if="order.error || (order.problem && !order.capacities.length)" :disabled="saving" @tap="order.refresh()">重新试算</button>
    <template v-if="order.input">
      <view v-if="order.preview?.materials?.length" class="materials">
        <button class="link" @tap="showMaterials=!showMaterials">原料及包材明细 {{ showMaterials || !order.preview.can_submit ? '▴' : '▾' }}</button>
        <view v-if="showMaterials || !order.preview.can_submit">
          <view v-for="(m,i) in order.preview.materials" :key="i" class="note">
            {{ m.material_name }}<text v-if="m.owner_type"> · {{ supplyOwnerLabel(m.owner_type) }}</text> · 需 {{ processingMaterialAmount(m,'required') }}
            <text v-if="m.shortage_g || m.shortage_units" class="alert">缺 {{ processingMaterialAmount(m,'shortage') }}</text>
          </view>
        </view>
      </view>
      <CustomerProcessingQuote v-if="showFees && order.preview?.pricing_quote" :quote="order.preview.pricing_quote" split-material-fees />
      <view class="summary"><text class="note">工单预览</text><text class="name">{{ order.summary || '—' }}</text></view>
      <button class="primary" :disabled="saving || !order.ready" @tap="submit">{{ saving ? '提交中…' : previous ? '确认调整' : '确认提交' }}</button>
    </template>
  </view>
</template>

<style scoped>
.roast,.line,.boxing,.more,.summary{display:flex;flex-direction:column;gap:18rpx}
.roast{padding:28rpx 24rpx;color:#172638;border-radius:22rpx;border:1rpx solid #e2eae7;background:white;font-size:27rpx;line-height:1.5;font-variant-numeric:tabular-nums}
.heading,.group,.counter,.stats{display:flex;align-items:center;gap:14rpx;flex-wrap:wrap}
.heading{flex-wrap:nowrap}
.batches{display:flex;flex-direction:column;gap:12rpx}
.batches .total{color:#13724b;font-weight:650;margin-left:auto}
.custom-kg{display:flex;align-items:center;gap:10rpx;font-size:25rpx;color:#44596d}
.custom-kg input{box-sizing:border-box;width:146rpx;height:70rpx;border-radius:14rpx;border:2rpx solid #d1dfd9;text-align:center;color:#172638}
.custom-kg.invalid input{border-color:#bf5339}
.title{font-size:35rpx;font-weight:700}
.badge{flex-shrink:0;background:#eaf6ef;color:#13724b;padding:5rpx 12rpx;border-radius:10rpx;font-size:24rpx}
.name{font-size:29rpx;font-weight:650}
.note,.stats{font-size:24rpx;display:block;color:#596d83}
.stats{display:flex;justify-content:space-between;gap:6rpx}
.stats text{display:block;font-size:30rpx;font-weight:650;color:#172638}
.stats .green{color:#13724b}
.roast button{display:block;margin:0;max-width:100%;border:2rpx solid #d1dfd9;background:white;border-radius:14rpx;padding:14rpx 20rpx;color:#172638;font-size:26rpx;line-height:1.4}
.roast button::after{border:0}
.roast button.chosen{background:#eaf6ef;border-color:#13724b;color:#13724b;font-weight:600}
.roast button[disabled]{opacity:.45}
.roast .link{border:none;color:#13724b;padding:5rpx}
.heading .link{margin-left:auto;flex-shrink:0}
.balance,.boxing{padding:20rpx;background:#f3f7f9;border-radius:16rpx}
.meter{display:flex;overflow:hidden;height:12rpx;border-radius:12rpx;background:#dce5ec;margin-top:16rpx}
.line,.summary{border-top:1rpx solid #e0e9e5;padding-top:22rpx}
.dot{height:16rpx;width:16rpx;border-radius:50%;flex-shrink:0}
.counter{gap:0;border:2rpx solid #d1dfd9;border-radius:14rpx;overflow:hidden;flex-wrap:nowrap}
.counter button{border:0;border-radius:0;font-size:30rpx;padding:12rpx 24rpx}
.counter input{font-size:30rpx;width:126rpx;text-align:center;border-left:1rpx solid #d1dfd9;border-right:1rpx solid #d1dfd9}
.alert{color:#a13225;font-size:26rpx}
.summary{gap:6rpx}
.roast .primary{width:100%;background:#19794f;border-color:#19794f;color:white;padding:21rpx 24rpx;font-size:30rpx;font-weight:600}
</style>
