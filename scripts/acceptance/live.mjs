import {spawn} from 'node:child_process'
import {createInterface} from 'node:readline'
import {setTimeout as delay} from 'node:timers/promises'
import {copyFile, writeFile} from 'node:fs/promises'
import {fileURLToPath} from 'node:url'
import {join} from 'node:path'
import assert from 'node:assert/strict'
const root=fileURLToPath(new URL('../../',import.meta.url))
const dir=join(root,'build','acceptance')
const proc=spawn(join(dir,'dev-shots.exe'),['-state',join(dir,'shots-state'),'-root',root,'-gowork','auto','serve'],{stdio:['pipe','pipe','inherit']})
const lines=createInterface({input:proc.stdout})[Symbol.asyncIterator]()
let id=0
async function rpc(method,params){
  proc.stdin.write(JSON.stringify({jsonrpc:'2.0',id:++id,method,params})+'\n')
  for(;;){
    const {value,done}=await lines.next()
    assert(!done)
    const r=JSON.parse(value)
    if(r.id!==id) continue
    assert(!r.error,JSON.stringify(r.error))
    return r.result
  }
}
async function tool(name,args={}){
  const r=await rpc('tools/call',{name,arguments:args})
  assert(!r.isError,r.content[0].text)
  return r.structuredContent
}
const app=(action,args)=>tool('app_action',{action,...args})
const nodes=async()=> (await tool('ui_inspect',{limit:180})).nodes.filter(n=>!n.offscreen&&n.label)
async function click(label){
  const el=(await nodes()).find(n=>n.label===label)
  assert(el,label)
  await tool('ui_input',{action:label.startsWith('设置分类')?'activate':'click',element:el.id})
  await delay(600)
}
async function shot(name){
  await nodes()
  await delay(400)
  const {path}=await tool('ui_capture')
  await copyFile(path,join(dir,name+'.png'))
  console.log(name)
}
let isolated=false
try{
  await rpc('initialize',{protocolVersion:'2025-11-25',capabilities:{},clientInfo:{name:'acceptance',version:'1'}})
  proc.stdin.write(JSON.stringify({jsonrpc:'2.0',method:'notifications/initialized'})+'\n')
  const s=await tool('app_session',{action:'start',profile:'isolated',visible:false,audible:false})
  assert(s.app.isolated)
  isolated=true
  console.log(s.app.pid)
  const state=await tool('app_state')
  assert.equal(state.volume,0)
  assert(state.windows.some(w=>w.name==='main'&&!w.visible))
  await delay(800)
  await click('设置')
  for(const [theme,label] of [['light','浅色'],['dark','深色']]){
    await click('设置分类：外观')
    await delay(600)
    console.log((await nodes()).map(n=>n.label))
    await click(label)
    await click('设置分类：音源管理')
    await shot(theme+'-sources')
    await click('添加订阅…')
    await shot(theme+'-subscribe')
    await tool('ui_input',{action:'key',key:'Escape'})
    await delay(800)
    await click('设置分类：私人云与同步')
    await shot(theme+'-sync')
    await click('选择使用方式')
    await click('连接服务器')
    await shot(theme+'-connect')
    await click('选择使用方式')
    await click('创建服务器')
    await click('创建并启动')
    await delay(1200)
    await shot(theme+'-hosting')
    await click('停止')
    await delay(500)
    await click('选择使用方式')
    await click('本地模式')
    await click('设置分类：关于')
    await shot(theme+'-about')
    await click('检查更新')
    await shot(theme+'-update')
    console.log((await nodes()).map(n=>n.label))
    await tool('ui_input',{action:'key',key:'Escape'})
    await delay(800)
    if(!(await tool('app_state')).settings) await click('设置')
  }
  await app('close_settings')
  const file=join(dir,'local.wav')
  const bytes=44100*4*10
  const buf=Buffer.alloc(44+bytes)
  buf.write('RIFF')
  buf.writeUInt32LE(bytes+36,4)
  buf.write('WAVEfmt ',8)
  buf.writeUInt32LE(16,16)
  buf.writeUInt16LE(1,20)
  buf.writeUInt16LE(2,22)
  buf.writeUInt32LE(44100,24)
  buf.writeUInt32LE(44100*4,28)
  buf.writeUInt16LE(4,32)
  buf.writeUInt16LE(16,34)
  buf.write('data',36)
  buf.writeUInt32LE(bytes,40)
  await writeFile(file,buf)
  await app('play_files',{paths:[file]})
  await delay(1800)
  const st=await tool('app_state')
  console.log(st.playing,st.position_ms,st.duration_ms,st.volume)
  assert(st.playing&&st.position_ms>0&&st.duration_ms===10000&&st.volume===0)
  await shot('local')
}finally{
  try{if(isolated) await tool('app_session',{action:'stop'})}finally{proc.stdin.end()}
}
