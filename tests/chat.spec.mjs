import { test, expect } from '@playwright/test'
import { readFile } from 'node:fs/promises'

const base = 'http://127.0.0.1:8080'
const password = 'CiPassword001!'
const headers = { Origin: base }
async function login(page, user) {
  await page.goto(base)
  await page.getByPlaceholder('输入账号').fill(user)
  await page.getByPlaceholder('输入密码').fill(password)
  await page.getByRole('button', { name: '登录' }).click()
  await expect(page.getByText('已连接', { exact: true })).toBeVisible()
}
test('private chat, receipts, images, RTC download and administration', async ({ browser }) => {
  test.setTimeout(120000)
  const a = await browser.newPage(),
    b = await browser.newPage(),
    c = await browser.newPage()
  await login(a, 'admin')
  await a.getByRole('button', { name: '管理后台' }).click()
  await expect(a.getByText('服务 CPU', { exact: false })).toBeVisible()
  for (const [name, user] of [
    ['王宁', 'wang'],
    ['李青', 'li'],
  ]) {
    await a.getByPlaceholder('姓名').fill(name)
    await a.getByPlaceholder('登录账号').fill(user)
    await a.getByPlaceholder('密码（至少 10 位）').fill(password)
    await a.getByRole('button', { name: '添加成员' }).click()
    await expect(a.locator('.row').filter({ hasText: name })).toBeVisible()
  }
  await a.getByRole('button', { name: '消息', exact: true }).click()
  await login(b, 'wang')
  await login(c, 'li')
  expect((await b.request.get(base + '/api/admin')).status()).toBe(403)
  await expect(b.locator('.person').filter({ hasText: '管理员' })).toHaveCount(0)
  await a.locator('.person').filter({ hasText: '王宁' }).click()
  await a.locator('.draft [contenteditable=true]').fill('收到请回复')
  await a.locator('.draft [contenteditable=true]').press('Enter')
  await expect(a.locator('article footer')).toContainText('未读')
  await expect(b.locator('.admin-inbox em')).toHaveText('1')
  await b.bringToFront()
  await b.locator('.admin-inbox').click()
  await expect(b.locator('article')).toHaveText(/收到请回复/)
  await expect(a.locator('article footer')).toContainText('已读')
  await a.reload()
  await a.locator('.person').filter({ hasText: '王宁' }).click()
  await expect(a.locator('article footer')).toContainText('已读')

  const png = Buffer.from(
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=',
    'base64',
  )
  await a
    .locator('input[type=file]')
    .first()
    .setInputFiles({ name: 'sample.png', mimeType: 'image/png', buffer: png })
  await expect(a.getByAltText('待发送图片')).toBeVisible()
  await expect(b.locator('article img')).toHaveCount(0)
  await a.getByRole('button', { name: '发送', exact: true }).click()
  const image = b.locator('article img')
  await expect(image).toBeVisible()
  const url = await image.getAttribute('src')
  expect(await (await b.request.get(base + url)).body()).toEqual(png)
  expect((await c.request.get(base + url)).status()).toBe(404)
  const file = Buffer.alloc(2 * 1024 * 1024 + 7, 37)
  file.write('P2P file test')
  const sent = []
  a.on('request', (r) => {
    if (r.method() === 'POST') sent.push(r.postDataBuffer()?.length || 0)
  })
  await a
    .locator('input[type=file]')
    .last()
    .setInputFiles({ name: 'report.bin', mimeType: 'application/octet-stream', buffer: file })
  await expect(b.locator('article').getByText('report.bin', { exact: true })).toBeVisible()
  await b.evaluate(() => {
    delete window.showSaveFilePicker
  })
  const downloaded = b.waitForEvent('download', { timeout: 40000 })
  await b.locator('article').filter({ hasText: 'report.bin' }).click({ button: 'right' })
  await b.getByRole('menuitem', { name: '下载文件' }).click()
  const d = await downloaded
  expect(d.suggestedFilename()).toBe('report.bin')
  expect(file.equals(await readFile(await d.path()))).toBeTruthy()
  expect(Math.max(...sent)).toBeLessThan(32768)
  // Forward an incoming file. The second recipient must download from the forwarder.
  await b.locator('article').filter({ hasText: 'report.bin' }).click({ button: 'right' })
  await b.getByRole('menuitem', { name: '转发' }).click()
  await b.locator('.forward-list label').filter({ hasText: '李青' }).locator('input').check()
  await b.getByRole('button', { name: /确认转发/ }).click()
  await expect(b.locator('.forward-panel')).toHaveCount(0, { timeout: 40000 })
  await c.locator('.person').filter({ hasText: '王宁' }).click()
  await expect(c.locator('.file')).toContainText('report.bin')
  await c.evaluate(() => {
    delete window.showSaveFilePicker
  })
  const forwarded = c.waitForEvent('download', { timeout: 40000 })
  await c.getByRole('button', { name: '下载', exact: true }).click()
  expect(file.equals(await readFile(await (await forwarded).path()))).toBeTruthy()
  await a.getByRole('button', { name: '管理后台' }).click()
  a.once('dialog', (d) => d.accept())
  await a.locator('.row').filter({ hasText: '王宁' }).getByText('停用').click()
  await expect.poll(async () => (await b.request.get(base + '/api/me')).status()).toBe(401)
  expect(
    (
      await c.request.post(base + '/api/send', {
        headers,
        data: { to: 1, kind: 'file', body: '../x', size: 2 },
      })
    ).status(),
  ).toBe(400)
})

test('groups: membership, receipt snapshots, role changes and group WebRTC', async ({ browser }) => {
  test.setTimeout(120000)
  const a = await browser.newPage(),
    b = await browser.newPage(),
    c = await browser.newPage()
  await login(a, 'admin')
  const post = (page, path, data) => page.request.post(base + '/api/' + path, { headers, data })
  const get = (page, path) => page.request.get(base + '/api/' + path)
  const group = (page) => page.locator('.person').filter({ hasText: '研发组' })
  const button = (page, name) => page.getByRole('button', { name, exact: true })
  const member = (page, name) => page.locator('.member').filter({ hasText: name })
  const send = async (page, body) => {
    await page.locator('.draft [contenteditable=true]').fill(body)
    await page.locator('.draft [contenteditable=true]').press('Enter')
    await expect(page.locator('article').getByText(body, { exact: true })).toBeVisible()
  }
  for (const [username, name] of [
    ['sun', '孙岚'],
    ['lin', '林远'],
  ]) {
    expect((await post(a, 'admin/create', { username, name, password })).ok()).toBeTruthy()
  }
  await login(b, 'sun')
  await login(c, 'lin')
  await button(a, '创建群聊').click()
  await a.getByPlaceholder('输入群名称').fill('研发组')
  await member(a, '孙岚').locator('input').check()
  await button(a, '确认创建').click()
  await send(a, '仅原成员可见')
  const groups = await (await get(a, 'people')).json()
  const id = -groups.find((x) => x.name === '研发组').id
  const change = (page, action, extra = {}) => post(page, 'groups', { action, id, ...extra })
  const old = (await (await get(a, 'chat/-' + id)).json())[0]
  expect((await get(c, 'readers/' + old.id)).status()).toBe(404)
  expect((await change(b, 'rename', { name: '禁止修改' })).status()).toBe(403)
  await button(a, '群聊设置').click()
  await button(a, '邀请成员').click()
  await member(a, '林远').locator('input').check()
  await button(a, '确认邀请').click()
  await expect(a.getByText('群成员 · 3')).toBeVisible()
  await member(a, '孙岚').getByText('设为管理员').click()
  await expect(member(a, '孙岚').getByText('取消管理')).toBeVisible()
  await button(a, '关闭').click()
  await expect(group(c)).toBeVisible()
  expect(await (await get(c, 'chat/-' + id)).json()).toEqual([])
  expect((await get(c, 'readers/' + old.id)).status()).toBe(404)
  expect((await post(c, 'reaction', { id: old.id, emoji: '👍', active: true })).status()).toBe(404)
  await send(a, '周五例会')
  const msg = a.locator('article').filter({ hasText: '周五例会' })
  await expect(msg).toContainText('2 人未读')
  await expect(c).toHaveTitle(/\(1\) 蓝信/)
  await b.bringToFront()
  await group(b).click()
  await expect(msg).toContainText('1 人已读')
  await msg.click({ button: 'right' })
  await a.getByRole('menuitem', { name: '查看回执' }).click()
  await expect(member(a, '林远')).toBeVisible()
  await button(a, '已读 1').click()
  await expect(member(a, '孙岚')).toBeVisible()
  await c.bringToFront()
  await group(c).click()
  await expect(button(a, '已读 2')).toBeVisible({ timeout: 10000 })
  await button(a, '关闭').click()
  await expect(msg).toContainText('全部已读')
  await expect(c).toHaveTitle('蓝信 · LanChat')
  for (const p of [b, c]) {
    await p.bringToFront()
    await p
      .locator('article')
      .filter({ hasText: '周五例会' })
      .getByRole('button', { name: '表情回应' })
      .click()
    await p.locator('.emoji-picker').getByText('👍').click()
  }
  await expect(msg.locator('.reaction-row')).toContainText('2')
  await expect(msg.locator('.reaction-row button')).toHaveAttribute('title', /孙岚.*林远/)
  await c.locator('.reaction-row button').click()
  await expect(msg.locator('.reaction-row')).toContainText('1')
  await expect(c).toHaveTitle('蓝信 · LanChat')
  await a.bringToFront()
  const png = Buffer.from(
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=',
    'base64',
  )
  await a
    .locator('input[type=file]')
    .first()
    .setInputFiles({ name: 'group.png', mimeType: 'image/png', buffer: png })
  await expect(a.locator('.draft-pic')).toHaveCount(1)
  await expect(a.locator('.draft [contenteditable=true]')).toBeFocused()
  await a.keyboard.insertText('群聊图片说明')
  await expect(a.locator('.draft')).toContainText('群聊图片说明')
  await expect(a.locator('.draft-pic')).toHaveCount(1)
  const created = a.waitForResponse((res) => res.url().includes('/api/mixed/'))
  await button(a, '发送').click()
  const sentImage = await created
  expect(sentImage.status(), await sentImage.text()).toBe(200)
  expect((await sentImage.json()).kind).toBe('mixed')
  await expect(c.locator('article').filter({ hasText: '群聊图片说明' }).locator('img')).toBeVisible()
  const image = c.locator('article img')
  await expect(image).toBeVisible()
  const url = await image.getAttribute('src')
  await a.bringToFront()
  const groupPhoto = a.locator('article').filter({ hasText: '群聊图片说明' })
  await groupPhoto.click({ button: 'right' })
  await a.getByRole('menuitem', { name: '编辑', exact: true }).click()
  const editor = a.locator('.edit-panel')
  await expect(editor.locator('.draft-pic')).toHaveCount(1)
  await expect(editor.locator('.draft [contenteditable=true]')).toBeFocused()
  await a.keyboard.insertText('（更新）')
  await expect(editor.locator('.draft')).toContainText('群聊图片说明（更新）')
  await expect(editor.locator('.draft-pic')).toHaveCount(1)
  const edited = a.waitForResponse((res) => res.url().includes('/api/edit/'))
  await editor.getByRole('button', { name: '保存修改' }).click()
  const result = await edited
  expect(result.status(), await result.text()).toBe(200)
  const editedMessage = await result.json()
  expect(editedMessage.kind).toBe('mixed')
  expect(editedMessage.body).toContain('群聊图片说明（更新）')
  expect(JSON.parse(editedMessage.body).filter((p) => p.image)).toHaveLength(1)
  await expect(groupPhoto).toContainText('已编辑')
  const received = c.locator('[data-message="' + editedMessage.id + '"]')
  await expect(received).toContainText('群聊图片说明（更新）')
  await expect(received.locator('img')).toBeVisible()
  expect(
    await (await c.request.get(base + (await received.locator('img').getAttribute('src')))).body(),
  ).toEqual(png)
  const file = Buffer.from('group attachment')
  await a
    .locator('input[type=file]')
    .last()
    .setInputFiles({ name: 'team.txt', mimeType: 'text/plain', buffer: file })
  for (const page of [b, c]) {
    await page.evaluate(() => {
      delete window.showSaveFilePicker
    })
    const download = page.waitForEvent('download')
    await button(page, '下载').click()
    expect(file.equals(await readFile(await (await download).path()))).toBeTruthy()
  }
  const history = await (await get(a, 'chat/-' + id)).json()
  const message = history.find((m) => m.body === '周五例会')
  expect(message.read).toBe(2)
  // A new member receives the reply, but never the source from before they joined.
  const forged = {
    kind: 'text',
    to: -id,
    body: '入群后回复',
    replyTo: old.id,
    reply: { id: old.id, author: '假冒', text: '伪造原文' },
  }
  expect((await post(c, 'send', forged)).status()).toBe(404)
  const reply = await (await post(a, 'send', forged)).json()
  expect(reply.reply.text).toBe('仅原成员可见')
  await expect(
    b.locator('article').filter({ hasText: forged.body }).locator('.reply-source'),
  ).toContainText('仅原成员可见')
  await expect(c.locator('article').filter({ hasText: forged.body }).locator('.reply-source')).toHaveText(
    '原消息不可见',
  )
  expect((await (await get(c, 'chat/-' + id)).json())[0].reply).toEqual({ id: 0 })
  expect((await post(a, 'recall/' + old.id, {})).ok()).toBeTruthy()
  await expect(b.locator('article').filter({ hasText: forged.body }).locator('.reply-source')).toHaveText(
    '原消息已撤回',
  )
  await expect(c.locator('article').filter({ hasText: forged.body }).locator('.reply-source')).toHaveText(
    '原消息不可见',
  )
  const target = (await (await get(c, 'me')).json()).id
  expect((await change(b, 'dissolve')).status()).toBe(403)
  await button(b, '群聊设置').click()
  b.once('dialog', (d) => d.accept())
  await member(b, '林远').getByText('移除').click()
  await expect(group(c)).toHaveCount(0)
  expect((await get(c, 'groups/' + id)).status()).toBe(403)
  expect((await get(c, 'readers/' + message.id)).status()).toBe(404)
  expect((await c.request.get(base + url)).status()).toBe(404)
  expect((await post(c, 'reaction', { id: message.id, emoji: '👍', active: true })).status()).toBe(404)
  expect((await post(c, 'send', { to: -id, kind: 'text', body: 'blocked' })).status()).toBe(403)
  expect((await (await get(a, 'readers/' + message.id)).json()).length).toBe(2)
  expect((await change(b, 'invite', { users: [target] })).ok()).toBeTruthy()
  expect((await c.request.get(base + url)).status()).toBe(404)
  expect(await (await get(c, 'chat/-' + id)).json()).toEqual([])
  expect((await change(a, 'transfer', { target })).ok()).toBeTruthy()
  expect((await change(a, 'dissolve')).status()).toBe(403)
  expect((await change(a, 'leave')).ok()).toBeTruthy()
  expect((await change(c, 'dissolve')).ok()).toBeTruthy()
  await expect(group(b)).toHaveCount(0)
})

test('directory visibility, nested departments, profiles, inline drafts and notification routing', async ({
  browser,
}) => {
  test.setTimeout(100000)
  const a = await browser.newPage(),
    b = await browser.newPage(),
    c = await browser.newPage()
  const button = (page, name) => page.getByRole('button', { name, exact: true })
  const post = (page, path, data) => page.request.post(base + '/api/' + path, { headers, data })
  const png = Buffer.from(
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=',
    'base64',
  )
  await login(a, 'admin')
  await button(a, '管理后台').click()
  await a.getByPlaceholder('部门名称').fill('总部')
  await button(a, '新增部门').click()
  await a.locator('.dept-entry').filter({ hasText: '总部' }).getByText('添加下级').click()
  await a.getByPlaceholder('部门名称').fill('开发部')
  await button(a, '新增部门').click()
  await expect(a.locator('.dept-entry').filter({ hasText: '总部 / 开发部' })).toBeVisible()
  const depts = await (await a.request.get(base + '/api/departments')).json()
  const child = depts.find((x) => x.name === '开发部')
  expect(
    (await post(a, 'admin/department', { id: child.parent, name: '总部', parent: child.id })).status(),
  ).toBe(400)
  for (const [username, name] of [
    ['lu', '陆一'],
    ['xin', '辛二'],
  ]) {
    expect(
      (await post(a, 'admin/create', { username, name, password, department: child.id })).ok(),
    ).toBeTruthy()
  }
  await b.addInitScript(() => {
    window.__LANCHAT_DESKTOP__ = true
    new MutationObserver(() => {
      if (document.title.startsWith('LanChat:event:')) window.lastNotice = document.title
    }).observe(document, { subtree: true, childList: true })
  })
  await login(b, 'lu')
  await login(c, 'xin')
  await expect(b.locator('.person').filter({ hasText: '管理员' })).toHaveCount(0)
  await b.getByLabel('筛选部门').selectOption({ label: '总部' })
  await expect(b.locator('.person').filter({ hasText: '辛二' })).toBeVisible()
  await button(b, '个人资料').click()
  await b
    .getByRole('dialog')
    .locator('input[type=file]')
    .setInputFiles({ name: 'me.png', mimeType: 'image/png', buffer: png })
  await expect(b.locator('nav img')).toBeVisible()
  await button(b, '关闭').click()
  const user = await (await b.request.get(base + '/api/me')).json()
  expect((await post(c, 'avatar/' + user.id, png)).status()).toBe(403)
  expect((await post(b, 'admin/update', user)).status()).toBe(403)
  const edit = async (name) => a.locator('.row').filter({ hasText: name }).getByText('编辑').click()
  await edit('管理员')
  await a.getByLabel('在聊天列表显示管理员').check()
  await button(a, '保存修改').click()
  await expect(a.getByRole('dialog')).toHaveCount(0)
  await b.getByLabel('筛选部门').selectOption('0')
  await expect(b.locator('.person').filter({ hasText: '管理员' })).toBeVisible()
  await edit('陆一')
  await a.getByRole('dialog').getByLabel('姓名').fill('陆三')
  await a.getByLabel('所属部门').selectOption({ label: '总部' })
  await button(a, '保存修改').click()
  await expect(c.locator('.person').filter({ hasText: '陆三' })).toBeVisible()
  await b.locator('.person').filter({ hasText: '管理员' }).click()
  await c.locator('.person').filter({ hasText: '陆三' }).click()
  await c.locator('.draft [contenteditable=true]').fill('图片前')
  await c.locator('.draft [contenteditable=true]').press('Control+End')
  await c.locator('.draft [contenteditable=true]').evaluate(
    (t, data) => {
      const dt = new DataTransfer()
      dt.items.add(new File([new Uint8Array(data)], 'paste.png', { type: 'image/png' }))
      t.dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, cancelable: true, bubbles: true }))
    },
    [...png],
  )
  await expect(c.getByAltText('待发送图片')).toBeVisible()
  await c.locator('.draft [contenteditable=true]').press('Control+End')
  await button(c, '加粗').click()
  await c.keyboard.insertText('图片后')
  await c.locator('.draft [contenteditable=true]').last().press('Enter')
  await expect(c.locator('article')).toHaveCount(0)
  await button(c, '发送').click()
  await expect.poll(() => b.evaluate(() => window.lastNotice)).toContain('LanChat:event:')
  await b.evaluate(() => {
    const [, , key, id] = window.lastNotice.split(':')
    window.dispatchEvent(new CustomEvent('lanchat-open', { detail: [Number(key), Number(id)] }))
  })
  const article = b.locator('article')
  await expect(article).toHaveCount(1)
  await expect(article).toContainText('图片前')
  await expect(article.locator('strong')).toContainText('图片后')
  await expect(article.locator('img')).toBeVisible()
  const path = await article.locator('img').getAttribute('src')
  expect((await a.request.get(base + path)).status()).toBe(404)
  await b.reload()
  await b.locator('.person').filter({ hasText: '辛二' }).click()
  await expect(b.locator('.mixed img')).toBeVisible()
  await b.locator('.mixed img').click({ button: 'right' })
  await b.getByRole('menuitem', { name: '查看原图' }).click()
  await expect(b.getByAltText('原图')).toBeVisible()
  await b.keyboard.press('Escape')
  await b.locator('.mixed').click({ button: 'right' })
  await b.getByRole('menuitem', { name: '引用回复' }).click()
  const editor = b.locator('.draft [contenteditable=true]')
  const ref = b.locator('.reply-draft')
  await expect(ref).toContainText(/辛二.*图片前.*图片后/)
  await expect(ref).toHaveAttribute('contenteditable', 'false')
  await expect(editor).toHaveText('')
  await editor.fill('我收到啦')
  await button(b, '取消引用').click()
  await expect(editor).toHaveText('我收到啦')
  await expect(ref).toHaveCount(0)
  await button(b, '引用回复').click()
  await b.locator('.person').filter({ hasText: '管理员' }).click()
  await expect(ref).toHaveCount(0)
  await b.locator('.person').filter({ hasText: '辛二' }).click()
  await expect(ref).toContainText('图片前')
  await expect(editor).toHaveText('我收到啦')
  await editor.press('Control+a')
  await button(b, '加粗').click()
  await button(b, '发送').click()
  await expect(ref).toHaveCount(0)
  const response = c.locator('article').filter({ hasText: '我收到啦' })
  await expect(response.locator('.reply-source')).toContainText(/辛二.*图片前.*图片后/)
  await expect(response.locator('.mixed')).toHaveText('我收到啦')
  await response.locator('.reply-source').click()
  await expect(c.locator('article.highlighted .mixed')).toContainText('图片前')
  await button(c, '返回回复位置').click()
  await expect(c.locator('article.highlighted .mixed')).toHaveText('我收到啦')
  const contact = b.locator('.person').filter({ hasText: '辛二' })
  await contact.click({ button: 'right' })
  await b.getByRole('menuitem', { name: '置顶会话' }).click()
  await expect(contact.locator('.pin')).toBeVisible()
  await b.reload()
  await expect(b.locator('.person').first()).toContainText('辛二')
  await contact.click({ button: 'right' })
  await b.getByRole('menuitem', { name: '取消置顶' }).click()
  await expect(contact.locator('.pin')).toHaveCount(0)
})

test('saved desktop origin skips chooser and settings can reopen it', async ({ browser }) => {
  const p = await browser.newPage()
  const html = await readFile(new URL('../desktop/ui/index.html', import.meta.url), 'utf8')
  const js = await readFile(new URL('../desktop/ui/connect.js', import.meta.url), 'utf8')
  await p.route('http://tauri.localhost/**', (r) =>
    r.request().url().endsWith('connect.js')
      ? r.fulfill({ contentType: 'application/javascript', body: js })
      : r.fulfill({ contentType: 'text/html', body: html }),
  )
  const entry = 'http://tauri.localhost/index.html'
  await p.goto(entry)
  await p.locator('input').fill(base)
  p.once('dialog', (d) => d.accept())
  await p.getByRole('button', { name: '连接服务器' }).click()
  await expect(p.getByPlaceholder('输入账号')).toBeVisible()
  await p.goto(entry, { waitUntil: 'commit' })
  await expect(p.getByPlaceholder('输入账号')).toBeVisible()
  await p.goto(entry + '?settings=1')
  await expect(p.locator('input')).toHaveValue(base)
})

test('desktop release, optional install, enforcement and browser recovery', async ({ browser }) => {
  const a = await browser.newPage(),
    d = await browser.newPage()
  await d.addInitScript(() => {
    window.__LANCHAT_DESKTOP__ = true
    window.__LANCHAT_VERSION__ = '0.4.9'
  })
  await login(a, 'admin')
  await login(d, 'li')
  const version = '0.4.10',
    url = 'http://jfrog.lan/artifactory/office/app-setup.exe'
  const data = { version, url, force: true }
  const publish = base + '/api/admin/release'
  expect((await d.request.post(publish, { headers, data })).status()).toBe(403)
  expect(
    (await a.request.post(publish, { headers, data: { ...data, url: 'file:///bad.exe' } })).status(),
  ).toBe(400)
  const button = (page, name) => page.getByRole('button', { name, exact: true })
  await button(a, '管理后台').click()
  await a.getByLabel('新版本号').fill(version)
  await a.getByLabel('更新安装包下载地址').fill(url)
  await button(a, '发布更新').click()
  await expect(a.getByText('已发布 v' + version)).toBeVisible()
  await expect(d.getByText('发现新版本')).toBeVisible()
  await button(d, '稍后再说').click()
  await button(d, '检查更新').click()
  await button(d, '立即更新').click()
  await expect(d).toHaveTitle('LanChat:install:' + version)
  await d.evaluate(() =>
    window.dispatchEvent(new CustomEvent('lanchat-update', { detail: ['invalid', 0] })),
  )
  await expect(d.getByRole('status')).toContainText('校验失败')
  await button(d, '稍后再说').click()
  await a.getByLabel('强制更新后才能使用客户端').check()
  a.once('dialog', (x) => x.accept())
  await button(a, '发布更新').click()
  await expect(d.getByText('必须更新才能继续使用')).toBeVisible()
  await expect(d.locator('.shell,.login')).toHaveCount(0)
  await expect(button(d, '稍后再说')).toHaveCount(0)
  const client = (v) => ({ headers: { 'User-Agent': 'LanChatDesktop/' + v } })
  expect((await d.request.get(base + '/api/me', client('0.4.9'))).status()).toBe(426)
  expect((await d.request.get(base + '/api/me', client(version))).status()).toBe(200)
  expect((await d.request.get(base + '/api/update/windows', client('0.4.9'))).status()).toBe(200)
  expect((await a.request.get(base + '/api/me')).status()).toBe(200)
  a.once('dialog', (x) => x.accept())
  await button(a, '撤回发布').click()
  await expect(a.getByText('暂未发布')).toBeVisible()
  await button(d, '重新检查').click()
  await expect(d.getByText('已连接', { exact: true })).toBeVisible()
  expect((await d.request.get(base + '/api/update/windows')).status()).toBe(204)
})

test('rich chat, links, lists and persistent private reactions', async ({ browser }) => {
  test.setTimeout(90000)
  const a = await browser.newPage(),
    b = await browser.newPage(),
    other = await browser.newPage()
  await login(a, 'admin')
  await login(b, 'li')
  await login(other, 'sun')
  await a.bringToFront()
  await a.locator('.person').filter({ hasText: '李青' }).click()
  const box = a.locator('.draft [contenteditable=true]')
  const click = (name) => a.getByRole('button', { name, exact: true }).click()
  await box.fill('评审意见')
  await box.press('Control+a')
  for (const label of ['加粗', '删除线', '斜体', '下划线']) await click(label)
  await click('发送')
  await expect(a.locator('article strong')).toContainText('评审意见')
  await b.locator('.person').filter({ hasText: '管理员' }).click()
  const msg = b.locator('article').filter({ hasText: '评审意见' })
  for (const tag of ['strong', 's', 'i', 'u']) await expect(msg.locator(tag)).toHaveText('评审意见')
  await b.bringToFront()
  await msg.click({ button: 'right' })
  await b.getByRole('menuitem', { name: '表情回应' }).click()
  await b.locator('.emoji-picker').getByText('❤️').click()
  await expect(a.locator('.reaction-row button')).toContainText('❤️')
  await b.reload()
  await b.locator('.person').filter({ hasText: '管理员' }).click()
  await expect(msg.locator('.reaction-row button')).toHaveAttribute('aria-pressed', 'true')
  const last = (await (await b.request.get(base + '/api/chat/1')).json())[0]
  expect(
    (
      await other.request.post(base + '/api/reaction', {
        headers,
        data: { id: last.id, active: true, emoji: '👍' },
      })
    ).status(),
  ).toBe(404)
  expect(
    (
      await b.request.post(base + '/api/reaction', {
        headers,
        data: { id: last.id, active: true, emoji: 'invalid' },
      })
    ).status(),
  ).toBe(400)
  await msg.locator('.reaction-row button').click()
  await expect(a.locator('.reaction-row')).toHaveCount(0)
  await a.bringToFront()
  for (const [button, tag] of [
    ['有序列表', 'ol li'],
    ['无序列表', 'ul li'],
    ['引用', 'blockquote'],
    ['行内代码', 'code'],
    ['代码块', 'pre'],
  ]) {
    await box.fill('测试' + button)
    await box.press('Control+a')
    await click(button)
    await click('发送')
    await expect(b.locator('article ' + tag).last()).toHaveText('测试' + button)
  }
  await click('链接')
  await a.getByLabel('显示文字').fill('内部文档')
  await a.getByLabel('链接地址').fill('javascript:alert(1)')
  await click('确定')
  await expect(a.getByRole('alert')).toBeVisible()
  await a.getByLabel('链接地址').fill('https://docs.lan/test')
  await click('确定')
  await click('发送')
  await expect(b.locator('article a')).toHaveAttribute('href', 'https://docs.lan/test')
  await click('插入表情')
  await a.locator('.emoji-picker').getByText('🎉').click()
  await expect(box).toContainText('🎉')
  await click('发送')
  await expect(b.locator('article').last()).toContainText('🎉')
})

test('reply across history pages uses the original message and rejects other conversations', async ({
  browser,
}) => {
  test.setTimeout(90000)
  const a = await browser.newPage()
  await login(a, 'admin')
  const people = await (await a.request.get(base + '/api/people')).json()
  const to = people.find((p) => p.username === 'li').id
  const post = (body, extra = {}) =>
    a.request.post(base + '/api/send', { headers, data: { to, kind: 'text', body, ...extra } })
  const source = await (await post('只读原消息')).json()
  const other = people.find((p) => p.username === 'sun').id
  expect((await post('跨会话', { to: other, replyTo: source.id })).status()).toBe(404)
  for (let i = 0; i < 61; i++) expect((await post('分页 ' + i)).ok()).toBeTruthy()
  const reply = await (
    await post('远处的回复', { replyTo: source.id, reply: { author: '假名字', text: '假内容' } })
  ).json()
  expect(reply.reply).toMatchObject({ id: source.id, author: '管理员', text: '只读原消息' })
  await a.reload()
  await a.locator('.person').filter({ hasText: '李青' }).click()
  const card = a.locator('article .reply-source')
  await expect(card).toContainText('只读原消息')
  await expect(a.locator('[data-message="' + source.id + '"]')).toHaveCount(0)
  await card.click()
  await expect(a.locator('article.highlighted .bubble')).toHaveText('只读原消息')
  await a.getByRole('button', { name: '返回回复位置' }).click()
  await expect(a.locator('article.highlighted .bubble')).toHaveText('远处的回复')
})

test('edit, forward and recall update live quotes, draft and reloaded history', async ({ browser }) => {
  test.setTimeout(90000)
  const a = await browser.newPage(),
    b = await browser.newPage(),
    c = await browser.newPage()
  await login(a, 'li')
  await login(b, 'sun')
  await login(c, 'lin')
  const post = (page, path, data) => page.request.post(base + '/api/' + path, { headers, data })
  const me = async (p) => (await (await p.request.get(base + '/api/me')).json()).id
  const li = await me(a),
    sun = await me(b),
    lin = await me(c)
  const open = (page, name) => page.locator('.person').filter({ hasText: name }).click()
  await open(a, '孙岚')
  await open(b, '李青')
  await open(c, '孙岚')
  const m = await (await post(a, 'send', { to: sun, kind: 'text', body: '原定周四上午' })).json()
  const row = (page) => page.locator('[data-message="' + m.id + '"]')
  await expect(row(b)).toContainText('原定周四上午')
  expect((await post(b, 'recall/' + m.id, {})).status()).toBe(404)
  expect((await post(b, 'edit/' + m.id + '?revision=0', {})).status()).toBe(404)
  expect((await post(c, 'forward', { id: m.id, to: li })).status()).toBe(404)
  const r = await (
    await post(b, 'send', { to: li, kind: 'text', body: '会议时间确认', replyTo: m.id })
  ).json()
  const quote = (page) => page.locator('[data-message="' + r.id + '"] .reply-source')
  await expect(quote(b)).toContainText('原定周四上午')
  await row(b).getByRole('button', { name: '引用回复' }).click()
  await b.locator('.draft [contenteditable=true]').fill('还没发出的回复')
  await a.bringToFront()
  await a.locator('.draft [contenteditable=true]').fill('保留草稿')
  await row(a).click({ button: 'right' })
  await a.getByRole('menuitem', { name: '编辑', exact: true }).click()
  const modal = a.locator('.edit-panel')
  await modal.locator('.draft [contenteditable=true]').fill('改到周五下午')
  await modal.getByRole('button', { name: '保存修改' }).click()
  await expect(modal).toHaveCount(0)
  await expect(a.locator('.draft [contenteditable=true]')).toHaveText('保留草稿')
  await expect(row(b)).toContainText('已编辑')
  await expect(quote(a)).toContainText('改到周五下午')
  await expect(b.locator('.reply-draft')).toContainText('改到周五下午')
  expect((await post(a, 'edit/' + m.id + '?revision=0', {})).status()).toBe(409)
  await b.bringToFront()
  await row(b).click({ button: 'right' })
  await expect(b.getByRole('menuitem', { name: '编辑' })).toHaveCount(0)
  await b.getByRole('menuitem', { name: '转发' }).click()
  await b.getByPlaceholder('搜索转发对象').fill('林远')
  await b.locator('.forward-list input').check()
  await b.getByRole('button', { name: /确认转发/ }).click()
  await expect(c.locator('article').filter({ hasText: '改到周五下午' })).toContainText('已转发')
  await a.bringToFront()
  await row(a).click({ button: 'right' })
  a.once('dialog', (d) => d.accept())
  await a.getByRole('menuitem', { name: '撤回' }).click()
  await expect(row(b)).toContainText('撤回了一条消息')
  await expect(quote(b)).toHaveText('原消息已撤回')
  await expect(quote(a)).toBeDisabled()
  await expect(b.locator('.reply-draft')).toHaveText('原消息已撤回')
  await expect(b.locator('.draft [contenteditable=true]')).toHaveText('还没发出的回复')
  await expect(c.locator('.bubble').filter({ hasText: '改到周五下午' })).toBeVisible()
  expect((await post(b, 'forward', { id: m.id, to: lin, revision: 2 })).status()).toBe(409)
  expect((await post(b, 'reaction', { id: m.id, emoji: '👍', active: true })).status()).toBe(404)
  await b.reload()
  await open(b, '李青')
  await expect(quote(b)).toHaveText('原消息已撤回')
  await expect(b.locator('.history')).not.toContainText('改到周五下午')
  const history = await (await b.request.get(base + '/api/chat/' + li)).json()
  expect(history.find((x) => x.id === m.id)).toMatchObject({ kind: 'recalled', body: '', size: 0 })
  expect(history.find((x) => x.id === r.id).reply).toMatchObject({
    kind: 'recalled',
    text: '原消息已撤回',
  })
})
