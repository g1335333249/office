<script setup lang="ts">
import { ref, onMounted, watch } from 'vue'
import { DownloadCloud, RefreshCw } from 'lucide-vue-next'
import { installed, legacy } from './api'
import {
  policy,
  blocked,
  checked,
  checking,
  available,
  checkError,
  checkUpdates,
  promptOpen,
} from './updates'
const running = ref(false),
  status = ref(''),
  percent = ref(0)
const labels: Record<string, string> = {
  confirm: '请在系统窗口中确认安装',
  signature: '正在获取安装包签名',
  download: '正在下载安装包',
  verify: '正在校验签名和版本',
  install: '正在启动安装程序',
  source: '请从蓝信服务器打开更新页面。',
  network: '下载失败，请检查服务器地址、内网连接和证书。',
  signatureError: '无法下载签名。请确认 .exe.sig 与安装包同目录且可匿名读取。',
  invalid: '签名或版本校验失败，已停止安装。',
  size: '安装包大小异常，已停止安装。',
  changed: '发布信息已变化，请重新检查更新。',
  failed: '无法启动安装程序，请重试。',
  cancel: '已取消安装。',
}
let timeout = 0
function retry() {
  status.value = ''
  void checkUpdates(true)
}
function install() {
  if (!policy.value || running.value) return
  running.value = true
  status.value = '正在核对发布信息'
  percent.value = 0
  const title = document.title
  document.title = 'LanChat:install:' + policy.value.version
  window.setTimeout(() => {
    if (document.title.startsWith('LanChat:install:')) document.title = title
  }, 500)
  timeout = window.setTimeout(() => {
    running.value = false
    status.value = '未收到客户端响应，请重试。'
  }, 30000)
}
watch(promptOpen, () => {
  if (!running.value) status.value = ''
})
onMounted(() => {
  if (!installed) return
  window.addEventListener('lanchat-update', (e) => {
    const [state, p] = (e as CustomEvent).detail
    clearTimeout(timeout)
    status.value = labels[state] || '更新失败，请重试'
    percent.value = p
    running.value = ['confirm', 'signature', 'download', 'verify', 'install'].includes(state)
  })
  window.addEventListener('lanchat-check', () => checkUpdates())
  window.addEventListener('focus', () => {
    if (!running.value) void checkUpdates()
  })
  void checkUpdates()
  window.setInterval(() => {
    if (!running.value) void checkUpdates()
  }, 60000)
})
</script>
<template>
  <slot v-if="!blocked" />
  <div v-if="installed && (blocked || promptOpen || running)" class="shade release-shade">
    <section role="dialog" class="panel updater" aria-label="客户端更新">
      <DownloadCloud />
      <h2>
        {{
          !checked
            ? '检查客户端版本'
            : available
              ? blocked
                ? '必须更新才能继续使用'
                : '发现新版本'
              : '检查更新'
        }}
      </h2>
      <small
        >当前客户端 v{{ installed }}
        <template v-if="available"> · 最新版本 v{{ policy?.version }}</template></small
      >
      <div v-if="checkError" class="danger">{{ checkError }}</div>
      <p v-else-if="available && legacy">
        本版本尚未内置更新程序。请先从下方下载安装包，退出旧客户端并安装新版。
      </p>
      <p v-else-if="available">将在校验签名后安装更新。请先完成文件传输并保存草稿。</p>
      <p v-else-if="checked && !checking">当前已是最新版本。</p>
      <progress v-if="running" :value="percent || undefined" max="100"></progress>
      <small v-if="status" role="status"
        >{{ status }} {{ percent && running ? percent + '%' : '' }}</small
      >
      <div class="panel-actions">
        <button v-if="!blocked && !running" @click="promptOpen = false">
          {{ available ? '稍后再说' : '关闭' }}
        </button>
        <button :disabled="checking || running" @click="retry">
          <RefreshCw />{{ checking ? '检查中' : '重新检查' }}
        </button>
        <a v-if="legacy && available" :href="policy?.url" class="primary" download>下载安装包</a>
        <button
          v-else-if="available"
          :disabled="checking || running || !!checkError"
          class="primary"
          @click="install"
        >
          立即更新
        </button>
      </div>
    </section>
  </div>
</template>
