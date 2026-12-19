/**
 * @name 自建曲库示例
 *
 * 仅用于自己的兼容曲库。导入时填写曲库的根地址。
 * GET /search?q=关键词 → [{id, title, artist, codec, durationMs}]
 * GET /resolve?id=曲目标识 → {url, format, size, durationMs}
 * 媒体 URL 必须使用同一根地址。请勿在脚本里放入口令或令牌。
 */
const { EVENT_NAMES, send, on, request, base } = window.lx

send(EVENT_NAMES.inited, {
  status: true,
  sources: {
    library: {
      name: '自建曲库',
      type: 'music',
      actions: ['search', 'musicUrl'],
      qualitys: ['flac', 'wav'],
    },
  },
})

on(EVENT_NAMES.request, ({ action, info, source }) => {
  if (typeof process !== 'undefined' || typeof require !== 'undefined' || source !== 'library') {
    throw new Error('不支持的运行环境或曲库')
  }
  if (action === 'search' && !info.keyword) return []
  let path
  if (action === 'search') {
    path = '/search?q=' + encodeURIComponent(info.keyword)
  } else if (action === 'musicUrl') {
    path = '/resolve?id=' + encodeURIComponent(info.musicInfo.id)
  } else {
    throw new Error('不支持的操作')
  }
  return new Promise((resolve, reject) => {
    request(base + path, { method: 'GET' }, (error, response) => {
      if (error) return reject(error)
      resolve(response.body)
    })
  })
})
