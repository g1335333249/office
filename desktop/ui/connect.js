const input = document.querySelector('input')
const form = document.querySelector('form')
function origin(value) {
  const url = new URL(value)
  if (
    !['https:', 'http:'].includes(url.protocol) ||
    url.username ||
    url.password ||
    url.pathname !== '/' ||
    url.search ||
    url.hash
  )
    throw Error()
  return url.origin
}
function go(server) {
  location.replace(server + '/?login')
}
form.onsubmit = (e) => {
  e.preventDefault()
  try {
    const server = origin(input.value.trim())
    if (
      server.startsWith('http:') &&
      !confirm('HTTP 连接不加密。仅建议在隔离的测试网络使用，仍要连接吗？')
    )
      return
    localStorage.setItem('server', server)
    go(server)
  } catch {
    document.querySelector('p').textContent = '请填写完整服务器地址，不要包含路径或账号信息。'
  }
}
function start() {
  const saved = localStorage.getItem('server')
  if (saved) {
    try {
      input.value = origin(saved)
      if (!location.search.includes('settings')) {
        go(input.value)
        return
      }
    } catch {
      localStorage.removeItem('server')
    }
  }
  form.hidden = false
  input.focus()
}
start()
