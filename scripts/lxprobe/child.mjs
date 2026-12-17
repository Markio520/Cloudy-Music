import { desktop, mobile } from './fixtures.mjs'
import { permission } from 'node:process'

if (!process.send || !permission || ['fs.write', 'child', 'worker', 'addons'].some(k => permission.has(k)) ||
    permission.has('fs.read', process.execPath) || process.env.CLOUDY_MUSIC_SOURCE_CREDENTIALS) process.exit(2)

let handler, sequence = 0
const pending = new Map()
const EVENT_NAMES = Object.freeze({ request: 'request', inited: 'inited' })
process.on('message', msg => {
  if (msg.kind === 'init' && !handler) {
    const fixture = msg.env === 'desktop' ? desktop : mobile
    fixture(Object.freeze({
      env: msg.env, EVENT_NAMES, base: msg.origin,
      on(event, fn) { if (event === EVENT_NAMES.request) handler = fn },
      send(event, payload) { if (event === EVENT_NAMES.inited) process.send({ kind: event, payload }) },
      request(url, options, cb) {
        const id = ++sequence
        pending.set(id, cb)
        process.send({ kind: 'fetch', id, url, method: options.method })
        return () => { pending.delete(id); process.send({ kind: 'cancel', id }) }
      }
    }))
  } else if (msg.kind === 'request') {
    handler(msg.payload).then(value => process.send({ kind: 'result', value }),
      () => process.send({ kind: 'error' }))
  } else if (msg.kind === 'reply') {
    const cb = pending.get(msg.id)
    pending.delete(msg.id)
    cb?.(msg.error ? new Error('request failed') : null, { statusCode: 200, body: msg.body }, msg.body)
  }
})
