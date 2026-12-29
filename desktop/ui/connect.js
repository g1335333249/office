const input = document.querySelector('input')
input.value = localStorage.getItem('server') || ''
document.querySelector('form').onsubmit = (e) => {
  e.preventDefault()
  try {
    const url = new URL(input.value.trim())
    if (
      !['https:', 'http:'].includes(url.protocol) ||
      url.username ||
      url.password ||
      url.pathname !== '/' ||
      url.search ||
      url.hash
    )
      throw Error()
    if (url.protocol === 'http:' && !confirm('HTTP 连接不加密。仅建议在隔离的测试网络使用，仍要连接吗？'))
      return
    localStorage.setItem('server', url.origin)
    location.replace(url.origin)
  } catch {
    document.querySelector('p').textContent = '请填写完整服务器地址，不要包含路径或账号信息。'
  }
}
