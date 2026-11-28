type Versioned = { revision: string; unchanged?: boolean }
type FetchVersion<T extends Versioned> = (known: string) => Promise<T>

export function createEntrySessionCache() {
  let owner = ''
  const records = new Map<string, Versioned>()
  const pending = new Map<string, Promise<Versioned>>()

  function clear(session?: string) {
    if (session !== undefined && owner !== session) return
    owner = ''
    records.clear()
    pending.clear()
  }
  function invalidate(session: string, matches: (key: string) => boolean) {
    if (owner !== session) return
    for (const key of records.keys()) {
      if (matches(key)) records.delete(key)
    }
    for (const key of pending.keys()) {
      if (matches(key)) pending.delete(key)
    }
  }
  function remember<T extends Versioned>(session: string, key: string, value: T) {
    if (session !== owner) return
    records.delete(key)
    records.set(key, value)
    if (records.size > 32) records.delete(records.keys().next().value!)
  }
  function read<T extends Versioned>(session: string, key: string, fetch: FetchVersion<T>): Promise<T> {
    if (!session) return Promise.reject(new Error('请重新登录'))
    if (owner !== session) { clear(); owner = session }
    const inFlight = pending.get(key)
    if (inFlight) return inFlight as Promise<T>
    const cached = records.get(key) as T | undefined
    const task: Promise<T> = fetch(cached?.revision || '').then(reply => {
      if (pending.get(key) !== task) throw new Error('录单授权已变化')
      if (!reply.revision || (reply.unchanged && reply.revision !== cached?.revision)) throw new Error('配置版本无法核对，请重试')
      if (reply.unchanged && cached) return cached
      remember(session, key, reply)
      return reply
    }).finally(() => { if (pending.get(key) === task) pending.delete(key) })
    pending.set(key, task)
    return task
  }
  function peek<T extends Versioned>(session: string, key: string): T | undefined {
    if (!session || session !== owner) return undefined
    return records.get(key) as T | undefined
  }
  return { read, clear, invalidate, remember, peek }
}
export const employeeEntryCache = createEntrySessionCache()
