import { describe, expect, it, vi } from 'vitest'
import { createEntrySessionCache } from './employeeEntryCache'

describe('employee order entry revisions', () => {
  it('reuses the payload and joins simultaneous validations', async () => {
    const cache = createEntrySessionCache()
    const fetch = vi.fn().mockResolvedValueOnce({revision:'a', items:[1]}).mockResolvedValueOnce({revision:'a', unchanged:true})
    const first = await cache.read('session','catalog:7',fetch)
    const [left,right] = await Promise.all([cache.read('session','catalog:7',fetch),cache.read('session','catalog:7',fetch)])
    expect(fetch.mock.calls).toEqual([[''],['a']])
    expect(left).toBe(first)
    expect(right).toBe(first)
  })
  it('preserves a fresh request for the same key after invalidating an older request', async () => {
    const cache = createEntrySessionCache()
    let finishOld!: (reply: {revision: string}) => void
    let finishFresh!: (reply: {revision: string}) => void
    const old = cache.read('session', 'catalog:7', () => new Promise<{revision: string}>(resolve => { finishOld = resolve }))
    cache.invalidate('session', key => key === 'catalog:7')
    const fresh = cache.read('session', 'catalog:7', () => new Promise<{revision: string}>(resolve => { finishFresh = resolve }))
    finishOld({revision: 'obsolete'})
    await expect(old).rejects.toThrow()
    expect(cache.peek('session', 'catalog:7')).toBeUndefined()
    expect(cache.read('session', 'catalog:7', vi.fn())).toBe(fresh)
    finishFresh({revision: 'fresh'})
    expect(await fresh).toEqual({revision: 'fresh'})
  })

  it('discards results that arrive after logout or revocation', async () => {
    let finish!: (value:{revision:string})=>void
    const cache = createEntrySessionCache()
    const read = cache.read('session','base',()=>new Promise<{revision:string}>(resolve=>{finish=resolve}))
    cache.clear()
    finish({revision:'old'})
    await expect(read).rejects.toThrow()
  })
})
