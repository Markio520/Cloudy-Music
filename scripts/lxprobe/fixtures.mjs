// Original fixtures only. These functions are statically linked to the lab.
export function desktop(lx) {
  const { on, send, request, EVENT_NAMES } = lx
  on(EVENT_NAMES.request, ({ action, info }) => new Promise((resolve, reject) => {
    const query = action === 'search' ? info.keyword : info.musicInfo.id
    request(lx.base + '/' + action + '?q=' + encodeURIComponent(query) + '&quality=' + (info.type || ''),
      { method: 'GET' }, (error, response) => {
        if (error) return reject(error)
        const data = response.body
        if (action === 'lyric') return resolve({ lyric: data.text })
        if (action === 'search') return resolve(data.tracks)
        resolve(data.url)
      })
  }))
  send(EVENT_NAMES.inited, { status: true, sources: { demo: { name: 'Lab', type: 'music',
    actions: ['musicUrl', 'lyric', 'pic', 'search'], qualitys: ['128k', 'flac'] } } })
}

export function mobile(lx) {
  lx.on(lx.EVENT_NAMES.request, ({ info }) => new Promise((resolve, reject) => {
    const url = lx.base + '/musicUrl?q=' + encodeURIComponent(info.musicInfo.id) + '&quality=' + info.type
    lx.request(url, { method: 'GET' }, (error, response, body) => {
      if (error) return reject(error)
      resolve(body.url)
    })
  }))
  lx.send(lx.EVENT_NAMES.inited, { status: true, sources: { demo: {
    name: 'Lab Mobile', type: 'music', actions: ['musicUrl'], qualitys: ['320k']
  } } })
}
