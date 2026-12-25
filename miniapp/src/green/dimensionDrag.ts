import { getCurrentInstance, onBeforeUnmount, ref, shallowRef, watch, type ComputedRef } from 'vue'
import { onHide } from '@dcloudio/uni-app'
import type { Config, Field } from '../utils/greenBatch'

interface Point { clientX:number; clientY:number }
interface Touch { touches?: ArrayLike<Point>; changedTouches?: ArrayLike<Point> }
interface Bounds { top:number; bottom:number; left:number; right:number }
const point = (e:Touch) => e.touches?.[0] ?? e.changedTouches?.[0]

export function useDimensionDrag(
  props: { config:Config; busy:boolean; scrollTop:number },
  groups: ComputedRef<string[]>,
  lock: (dragging:boolean)=>void,
  move: (id:string, destination:string)=>void,
) {
  const scope = getCurrentInstance()?.proxy
  const source = shallowRef<Field>()
  const target = ref('')
  const preview = ref({left:'0px',top:'0px'})
  let boxes:Bounds[] = []
  let finger:Point
  let pressOrigin:Point | undefined
  let measuredAt = 0, width = 0, height = 0, generation = 0
  let ignoreTap = false, released = false
  let timer:ReturnType<typeof setInterval> | undefined

  function reset() {
    generation++
    if (timer!==undefined) clearInterval(timer)
    timer = undefined
    pressOrigin = undefined
    if (source.value) lock(false)
    source.value = undefined
    target.value = ''
    boxes = []
    released = false
  }
  function touchStart(e:Touch) {
    if (source.value) reset()
    pressOrigin = point(e)
    ignoreTap = false
  }
  function allowTap() { return !ignoreTap && !props.busy }

  // Measure once. Both touch coordinates and boundingClientRect use the viewport.
  function highlight() {
    if (!source.value) return
    const {clientX:x,clientY:y} = finger
    const row = y + props.scrollTop - measuredAt
    const index = y<0 || y>height ? -1 : boxes.findIndex(b=>x>=b.left && x<=b.right && row>=b.top && row<=b.bottom)
    const name = groups.value[index]
    target.value = name && name!==source.value.group ? name : ''
  }
  function position(p:Point) {
    finger = p
    preview.value = {left:Math.max(70,Math.min(width-70,p.clientX))+'px', top:(p.clientY<60?p.clientY+28:p.clientY-54)+'px'}
    highlight()
  }
  function edgeScroll() {
    if (!boxes.length || released) return
    const {clientX:x,clientY:y} = finger
    if (x<boxes[0].left || x>boxes[0].right || y<0 || y>height) return
    const step = y<44 ? -18 : y>height-44 ? 18 : 0
    if (!step) return
    const max = Math.max(0,measuredAt+boxes[boxes.length-1].bottom-height+24)
    if (step>0 && props.scrollTop>=max) return
    const next = step>0 ? Math.min(max,props.scrollTop+step) : Math.max(0,props.scrollTop+step)
    if (next!==props.scrollTop) uni.pageScrollTo({scrollTop:next,duration:0})
  }
  function startDrag(field:Field, e:Touch) {
    const p = point(e) ?? pressOrigin
    if (!scope || !p || source.value || props.busy || groups.value.length<2 || !field.active) return
    ignoreTap = true
    source.value = field
    lock(true)
    const viewport = uni.getWindowInfo?.() ?? uni.getSystemInfoSync()
    width = viewport.windowWidth
    height = viewport.windowHeight
    measuredAt = props.scrollTop
    position(p)
    const ticket = generation
    const query = uni.createSelectorQuery().in(scope)
    query.selectAll('.dimension-group').boundingClientRect()
    query.exec(([bounds])=>{
      if (ticket!==generation) return
      if (bounds?.length!==groups.value.length) { reset(); return }
      boxes = bounds
      highlight()
      if (released) finish()
    })
  }
  function track(e:Touch) {
    if (!source.value || released) return
    if ((e.touches?.length || 0)>1) { reset(); return }
    const p = point(e)
    if (p) {
      position(p)
      if (timer===undefined) timer = setInterval(edgeScroll,65)
    }
  }
  function finish() {
    const field = source.value, destination = target.value
    reset()
    if (field && destination && !props.busy) move(field.id,destination)
  }
  function drop(e:Touch) {
    if (!source.value || released) return
    const p = point(e)
    if (p) position(p)
    released = true
    if (boxes.length) finish()
  }

  watch(()=>props.scrollTop,highlight)
  watch(()=>[props.config.version,props.busy],reset)
  onHide(reset)
  onBeforeUnmount(reset)
  return { source,target,preview,touchStart,allowTap,startDrag,track,drop,cancelDrag:reset }
}
