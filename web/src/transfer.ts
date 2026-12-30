import { reactive } from 'vue'
import type { Msg } from './api'

type Signal = {
  type: 'offer' | 'answer'
  file: number
  transfer: string
  sdp: string
  source?: string
  dest?: string
  from?: number
}
type Sink = {
  write: (data: ArrayBuffer) => Promise<void>
  close: () => Promise<void>
  abort: () => Promise<void>
}
type Job = {
  pc: RTCPeerConnection
  id: number
  remote: number
  stop: (error?: string) => void
  touch: () => void
}
export const files = new Map<number, { file: File; to: number }>()
type Progress = { status: string; percent: number; busy: boolean }
export const progress = reactive<Record<number, Progress>>({})
const incoming = new Map<string, Job>()
const outgoing = new Set<Job>()
export function revokeShare(id: number) {
  files.delete(id)
  cancel(id)
  for (const j of outgoing) if (j.id === id) j.stop('消息已撤回')
}
export function forwardFile(m: Msg) {
  const existing = files.get(m.id)
  if (existing) return Promise.resolve(existing.file)
  if (progress[m.id]?.busy) throw Error('该文件正在传输，请稍后重试')
  return new Promise<File>((receive, fail) => {
    void download(m, { receive, fail })
  })
}
const chunk = 16384
const batch = 2 * 1024 * 1024
let send: (s: Signal) => void
export function signaling(fn: typeof send) {
  send = fn
}
function job(id: number, remote: number, finish: (error?: string) => void): Job {
  const pc = new RTCPeerConnection({ iceServers: [] })
  let done = false,
    timer = 0
  function stop(error?: string) {
    if (done) return
    done = true
    clearTimeout(timer)
    pc.close()
    finish(error)
  }
  function touch() {
    if (done) return
    clearTimeout(timer)
    timer = window.setTimeout(() => stop('连接超时，请确认发送页面仍打开且网络互通'), 30000)
  }
  pc.onconnectionstatechange = () => {
    if (pc.connectionState === 'failed') stop('直连失败，请检查网络')
  }
  touch()
  return { pc, id, remote, stop, touch }
}
// Exchange complete descriptions. No public STUN or relay is configured.
async function local(pc: RTCPeerConnection, desc: RTCSessionDescriptionInit) {
  await pc.setLocalDescription(desc)
  if (pc.iceGatheringState !== 'complete')
    await new Promise<void>((resolve) => {
      const t = setTimeout(resolve, 4000)
      pc.onicegatheringstatechange = () => {
        if (pc.iceGatheringState === 'complete') {
          clearTimeout(t)
          resolve()
        }
      }
    })
  return pc.localDescription!.sdp
}
export async function signal(s: Signal) {
  if (s.type === 'answer') {
    const j = incoming.get(s.transfer)
    if (j && j.id === s.file && j.remote === s.from && j.pc.signalingState === 'have-local-offer') {
      try {
        await j.pc.setRemoteDescription({ type: 'answer', sdp: s.sdp })
      } catch {
        j.stop('无法建立连接')
      }
    }
    return
  }
  const item = files.get(s.file)
  if (!item || !s.from || (item.to > 0 && item.to !== s.from)) return
  const { file } = item
  const sender: Job = job(s.file, s.from, () => {
    outgoing.delete(sender)
  })
  outgoing.add(sender)
  const { pc, stop, touch } = sender
  pc.ondatachannel = ({ channel: c }) => {
    if (c.label !== s.transfer) {
      stop()
      return
    }
    c.bufferedAmountLowThreshold = 256 * 1024
    // Acknowledge writes, so a slow disk cannot queue the entire file in memory.
    let resume: (() => void) | undefined
    c.onmessage = (e) => {
      if (e.data === 'saved') stop()
      if (e.data === 'written') {
        resume?.()
        resume = undefined
      }
    }
    c.onclose = () => stop()
    c.onerror = () => stop()
    async function pump() {
      try {
        for (let pos = 0; pos < file.size; pos += chunk) {
          if (c.bufferedAmount > 1024 * 1024)
            await new Promise<void>((resolve, reject) => {
              c.onbufferedamountlow = () => resolve()
              c.onclose = () => {
                stop()
                reject(Error())
              }
            })
          c.send(await file.slice(pos, pos + chunk).arrayBuffer())
          touch()
          if ((pos + chunk) % batch === 0 && pos + chunk < file.size) {
            await new Promise<void>((resolve, reject) => {
              resume = resolve
              c.onclose = () => {
                stop()
                reject(Error())
              }
            })
          }
        }
        c.send('end')
      } catch {
        stop('无法读取文件')
      }
    }
    if (c.readyState === 'open') void pump()
    else c.onopen = pump
  }
  try {
    await pc.setRemoteDescription({ type: 'offer', sdp: s.sdp })
    send({
      type: 'answer',
      dest: s.source,
      transfer: s.transfer,
      file: s.file,
      sdp: await local(pc, await pc.createAnswer()),
    })
  } catch {
    stop()
  }
}
export function cancel(id: number) {
  for (const j of incoming.values()) if (j.id === id) j.stop('已取消')
}
export async function download(
  m: Msg,
  forward?: { receive: (file: File) => void; fail: (e: Error) => void },
) {
  if (progress[m.id]?.busy) return
  const p = reactive<Progress>({ status: '准备下载', percent: 0, busy: true })
  progress[m.id] = p
  const key = Array.from(crypto.getRandomValues(new Uint32Array(4))).join('-')
  let writer: Sink | undefined
  let saved: { getFile: () => Promise<File> } | undefined
  const chunks: ArrayBuffer[] = []
  let count = 0,
    ended = false,
    stopped = false,
    chain = Promise.resolve()
  try {
    if ((!forward || m.size > 128 * 1024 * 1024) && 'showSaveFilePicker' in window) {
      const pick = window.showSaveFilePicker as (o: {
        suggestedName: string
      }) => Promise<{ createWritable: () => Promise<Sink>; getFile: () => Promise<File> }>
      const handle = await pick.call(window, { suggestedName: m.body })
      saved = handle
      writer = await handle.createWritable()
    } else if (m.size > 128 * 1024 * 1024)
      throw Error('超过 128 MiB 请使用支持直接写入磁盘的 HTTPS 版 Edge 或 Chrome')
    p.status = '正在建立直连'
    const j = job(m.id, m.from, (error) => {
      stopped = true
      incoming.delete(key)
      p.busy = false
      p.status = error || '已传输'
      if (error) forward?.fail(Error(error))
      if (error && writer) void writer.abort().catch(() => {})
    })
    incoming.set(key, j)
    const c = j.pc.createDataChannel(key, { ordered: true })
    c.binaryType = 'arraybuffer'
    c.onopen = () => {
      p.status = '正在接收'
      j.touch()
    }
    c.onclose = () => {
      if (!ended) j.stop('传输中断，可重试')
    }
    c.onerror = () => j.stop('连接异常')
    c.onmessage = (e) => {
      j.touch()
      chain = chain
        .then(async () => {
          if (stopped || ended) return
          if (e.data === 'end') {
            if (count !== m.size) throw Error('文件大小不匹配')
            ended = true
            if (writer) await writer.close()
            if (forward) {
              const file = saved ? await saved.getFile() : new File(chunks, m.body)
              if (stopped) return
              forward.receive(file)
            } else if (!writer) {
              const a = document.createElement('a')
              a.href = URL.createObjectURL(new Blob(chunks))
              a.download = m.body
              a.click()
              setTimeout(() => URL.revokeObjectURL(a.href), 60000)
            }
            if (c.readyState === 'open') c.send('saved')
            j.stop()
            return
          }
          if (
            !(e.data instanceof ArrayBuffer) ||
            e.data.byteLength > chunk ||
            count + e.data.byteLength > m.size
          )
            throw Error('文件数据无效')
          if (writer) await writer.write(e.data)
          else chunks.push(e.data)
          count += e.data.byteLength
          if (count % batch === 0 && count < m.size) c.send('written')
          p.percent = Math.floor((100 * count) / m.size)
        })
        .catch((e) => j.stop(e.message))
    }
    send({ type: 'offer', transfer: key, file: m.id, sdp: await local(j.pc, await j.pc.createOffer()) })
  } catch (e: any) {
    const msg = e.name === 'AbortError' ? '已取消' : e.message
    forward?.fail(Error(msg))
    incoming.get(key)?.stop(msg)
    p.status = msg
    p.busy = false
    if (writer && !stopped) void writer.abort().catch(() => {})
  }
}
