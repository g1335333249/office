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
  await a.locator('.person').filter({ hasText: '王宁' }).click()
  await a.locator('textarea').fill('收到请回复')
  await a.locator('textarea').press('Enter')
  await expect(a.locator('article footer')).toContainText('未读')
  await expect(b.locator('.person em')).toHaveText('1')
  await b.bringToFront()
  await b.locator('.person').filter({ hasText: '管理员' }).click()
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
  await b.getByRole('button', { name: '下载' }).click()
  const d = await downloaded
  expect(d.suggestedFilename()).toBe('report.bin')
  expect(file.equals(await readFile(await d.path()))).toBeTruthy()
  expect(Math.max(...sent)).toBeLessThan(32768)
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
    await page.locator('textarea').fill(body)
    await page.locator('textarea').press('Enter')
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
  await send(a, '周五例会')
  const msg = a.locator('article').filter({ hasText: '周五例会' })
  await expect(msg).toContainText('2 人未读')
  await expect(c).toHaveTitle(/\(1\) 澜信/)
  await b.bringToFront()
  await group(b).click()
  await expect(msg).toContainText('1 人已读')
  await msg.getByRole('button', { name: '查看回执' }).click()
  await expect(member(a, '林远')).toBeVisible()
  await button(a, '已读 1').click()
  await expect(member(a, '孙岚')).toBeVisible()
  await c.bringToFront()
  await group(c).click()
  await expect(button(a, '已读 2')).toBeVisible({ timeout: 10000 })
  await button(a, '关闭').click()
  await expect(msg).toContainText('全部已读')
  await expect(c).toHaveTitle('澜信 · LanChat')
  const png = Buffer.from(
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=',
    'base64',
  )
  await a
    .locator('input[type=file]')
    .first()
    .setInputFiles({ name: 'group.png', mimeType: 'image/png', buffer: png })
  const image = c.locator('article img')
  await expect(image).toBeVisible()
  const url = await image.getAttribute('src')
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
  const target = (await (await get(c, 'me')).json()).id
  expect((await change(b, 'dissolve')).status()).toBe(403)
  await button(b, '群聊设置').click()
  b.once('dialog', (d) => d.accept())
  await member(b, '林远').getByText('移除').click()
  await expect(group(c)).toHaveCount(0)
  expect((await get(c, 'groups/' + id)).status()).toBe(403)
  expect((await get(c, 'readers/' + message.id)).status()).toBe(404)
  expect((await c.request.get(base + url)).status()).toBe(404)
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
