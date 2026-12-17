import assert from 'node:assert/strict'
import { fork } from 'node:child_process'
import { once } from 'node:events'
import { createServer } from 'node:http'
import { fileURLToPath } from 'node:url'
import test from 'node:test'

const actions = new Set(['musicUrl', 'lyric', 'pic', 'search'])
const root = fileURLToPath(new URL('./child.mjs', import.meta.url))
const sample = fileURLToPath(new URL('./fixtures.mjs', import.meta.url))

// Only the parent knows which local port the disposable test server owns.
function broker(origin) {
  const active = new Map()
  let count = 0
  function cancel(id) { active.get(id)?.abort() }
  function stop() { for (const item of active.values()) item.abort() }
  async function request({ id, url, method }) {
    const u = new URL(url)
    if (!origin || u.origin !== origin || u.username || u.password || u.hash ||
        url.length > 1024 || !actions.has(u.pathname.slice(1)) || method !== 'GET') throw Error('denied')
    if (active.size || ++count > 8) throw Error('quota')
    const ctl = new AbortController()
    active.set(id, ctl)
    try {
      const signal = AbortSignal.any([ctl.signal, AbortSignal.timeout(1200)])
      const res = await fetch(u, { redirect: 'error', signal, credentials: 'omit' })
      if (res.status !== 200) throw Error('status')
      let size = 0
      const data = []
      for await (const chunk of res.body) {
        size += chunk.length
        if (size > 65536) throw Error('size')
        data.push(chunk)
      }
      return JSON.parse(Buffer.concat(data).toString('utf8'))
    } finally {
      ctl.abort()
      active.delete(id)
    }
  }
  return { request, stop, cancel }
}

async function exercise(t, origin, env) {
  const net = broker(origin)
  const child = fork(root, [], { windowsHide: true, env: {}, execArgv: [
    '--permission', '--allow-fs-read=' + root, '--allow-fs-read=' + sample,
    '--disallow-code-generation-from-strings', '--max-old-space-size=32', '--no-addons'
  ] })
  const kill = () => { net.stop(); child.kill() }
  const deadline = setTimeout(kill, 5000)
  t.after(() => { clearTimeout(deadline); kill() })
  let pending
  child.on('exit', () => pending?.reject(Error('child exited')))
  child.on('message', async msg => {
    if (msg.kind === 'cancel') return net.cancel(msg.id)
    if (msg.kind !== 'fetch') return pending?.resolve(msg)
    const result = { kind: 'reply', id: msg.id }
    try { result.body = await net.request(msg) } catch { result.error = true }
    if (child.connected) child.send(result)
  })
  function run(msg) {
    pending = Promise.withResolvers()
    child.send(msg)
    return pending.promise
  }
  const init = await run({ kind: 'init', env, origin })
  assert.equal(init.kind, 'inited')
  assert.equal(init.payload.status, true)
  const spec = init.payload.sources.demo
  const request = async (action, type) => {
    if (!actions.has(action) || !spec.actions.includes(action)) throw Error('unsupported')
    if (action === 'musicUrl' && !spec.qualitys.includes(type)) throw Error('quality')
    const result = await run({ kind: 'request', payload: { source: 'demo', action,
      info: { type, keyword: '星', musicInfo: { id: '17' } } } })
    if (result.kind !== 'result') throw Error('failed')
    if (action === 'musicUrl' || action === 'pic') {
      const u = new URL(result.value)
      if (u.origin !== origin || u.username || u.password || u.hash) throw Error('origin')
    }
    return result.value
  }
  for (const q of env === 'desktop' ? ['128k', 'flac'] : ['320k']) {
    assert.equal(await request('musicUrl', q), origin + '/media/' + q)
  }
  await assert.rejects(request('musicUrl', 'other'), /quality/)
  if (env === 'desktop') {
    assert.deepEqual(await request('search'), [{ id: '17', title: '星' }])
    assert.deepEqual(await request('lyric'), { lyric: '[00:00]星' })
    assert.equal(await request('pic'), origin + '/cover')
  } else {
    for (const action of ['search', 'lyric', 'pic']) await assert.rejects(request(action), /unsupported/)
  }
}

test('LX controlled samples', async t => {
  const srv = createServer((req, res) => {
    const url = new URL(req.url, origin)
    assert(!req.headers.authorization && !req.headers.cookie)
    if (url.search === '?slow') return
    if (url.search === '?large') return res.end('x'.repeat(65537))
    if (url.search === '?jump') return res.writeHead(302, { Location: origin + '/unexpected' }).end()
    const id = url.searchParams.get('q')
    const quality = url.searchParams.get('quality')
    const result = {
      '/search': { tracks: [{ id: '17', title: id }] },
      '/musicUrl': { url: origin + '/media/' + quality },
      '/lyric': { text: '[00:00]星' },
      '/pic': { url: origin + '/cover' }
    }[url.pathname]
    assert(result)
    res.end(JSON.stringify(result))
  })
  srv.listen(0, '127.0.0.1')
  await once(srv, 'listening')
  const origin = 'http://127.0.0.1:' + srv.address().port
  t.after(() => { srv.closeAllConnections(); srv.close() })
  for (const env of ['desktop', 'mobile']) await t.test(env, tt => exercise(tt, origin, env))
  await t.test('origin, redirects, size, concurrency, cancellation and timeout', async () => {
    const net = broker(origin)
    const req = url => ({ id: 1, method: 'GET', url })
    await assert.rejects(broker('').request(req(origin + '/pic')), /denied/)
    for (const url of ['http://127.0.0.1:1/pic', 'https://example.invalid/pic', origin + '/other',
      origin.replace('://', '://user@') + '/pic']) await assert.rejects(net.request(req(url)), /denied/)
    await assert.rejects(net.request(req(origin + '/pic?jump')), /fetch failed/)
    await assert.rejects(net.request(req(origin + '/pic?large')), /size/)
    const slow = net.request(req(origin + '/pic?slow'))
    await assert.rejects(net.request(req(origin + '/pic')), /quota/)
    net.cancel(1)
    await assert.rejects(slow, { name: 'AbortError' })
    await assert.rejects(net.request(req(origin + '/pic?slow')), { name: 'TimeoutError' })
    for (let n = 0; n < 4; n++) await net.request(req(origin + '/pic'))
    await assert.rejects(net.request(req(origin + '/pic')), /quota/)
  })
})
