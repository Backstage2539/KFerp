export type FulfillmentProgress = {label: string; production?: string; inbound?: string; stock?: string; can_ship?: boolean; block_reason?: string}
type OrderLike = {fulfillment_progress?: FulfillmentProgress; delivery_mode?: string; delivery_status?: string; process_status?: string; ship_status?: string}
export function orderProgressLabel(order: OrderLike = {}): string {
 if (order.fulfillment_progress?.label) return order.fulfillment_progress.label
 if (order.delivery_mode === 'customer_stock') return [order.process_status || '待生产', ({received:'已入库',partially_received:'部分入库',pending_receipt:'待入库'} as Record<string,string>)[order.delivery_status || ''] || '待入库'].join(' · ')
 return [order.process_status, order.ship_status].filter(Boolean).join(' · ') || '待处理'
}

export function employeeOrderProgressLabel(order: OrderLike) {
 const progress = orderProgressLabel(order)
 const production = order.process_status?.trim()
 return production && !progress.includes(production) ? production + ' · ' + progress : progress
}

export function directShipProgressLabel(request: {status?: string; packages?: OrderLike[]}): string {
 if (['shipped','delivered','cancelled','partially_shipped'].includes(request.status || '')) return ({shipped:'已发货',delivered:'已签收',cancelled:'已取消',partially_shipped:'部分发货'} as Record<string,string>)[request.status!]
 const labels=(request.packages||[]).map(p=>p.fulfillment_progress?.label).filter(Boolean)
 if (labels.length && labels.length===request.packages?.length && new Set(labels).size===1) return labels[0]!
 return ({reserved:'待发货',pending:'待处理',shipped:'已发货',partially_shipped:'部分发货',delivered:'已签收',cancelled:'已取消'} as Record<string,string>)[request.status||''] || request.status || '待处理'
}

export type OrderLogisticsEvent = { status?: string; description?: string; event_time?: string; tracking_no?: string; location?: string }
export function orderLogisticsLabel(order: { delivery_mode?: string; logistics_event?: OrderLogisticsEvent } = {}): string {
 if (order.delivery_mode === 'customer_stock') return '无需发货'
 const event = order.logistics_event
 if (!event) return '物流待更新'
 const description = String(event.description || '').trim()
 if (description) return description
 const status = String(event.status || '').trim()
 const labels: Record<string,string> = { picked_up:'已揽收', in_transit:'运输中', delivering:'派送中', delivered:'已签收', signed:'已签收', exception:'物流异常', returned:'已退回' }
 return labels[status] || status || '物流待更新'
}

// Retained purchases have a receipt milestone rather than a parcel timeline.
// The shared ERP progress label may still include the initial production default.
export function customerOrderProgress(order: OrderLike & { logistics_event?: OrderLogisticsEvent; confirmation_status?: string; is_void?: boolean }): string {
  const progress = orderProgressLabel(order)
  if (order.is_void || progress === '已作废') return '已作废'
  if (progress === '待确认' || (order.confirmation_status && order.confirmation_status !== 'accepted')) return '待确认'
  if (order.delivery_mode === 'customer_stock') {
    const inbound = ({ received:'已入库', partially_received:'部分入库', pending_receipt:'待入库' } as Record<string,string>)[order.delivery_status || '']
      || order.fulfillment_progress?.inbound || progress.split(' · ').find(part => ['已入库','部分入库','待入库'].includes(part)) || '待入库'
    const production = order.process_status?.trim()
    const active = inbound !== '已入库' && production && !['待生产', '无需生产', '库存待发货'].includes(production)
    return ['留厂库存', active ? production : '', inbound].filter(Boolean).join(' · ')
  }
  const parts = [...progress.split(' · '), order.ship_status, orderLogisticsLabel(order)]
  return [...new Set(parts.filter(Boolean))].join(' · ')
}
