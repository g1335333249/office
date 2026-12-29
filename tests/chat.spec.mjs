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
