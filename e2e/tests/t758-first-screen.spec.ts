import { test, expect } from '@playwright/test'
import { setupPatientE2E, ok, modal, switchTabBy } from '../helpers'

/**
 * T758 患者端首屏结构改造（H5 行为面）
 *
 * 覆盖四条硬行为：
 * ① 冷启动匿名进监测页：中性说明 + 零假数据 + 零数据请求 + 不静默 wx.login
 * ② 已登录态 401：不跳登录页、清 token 回匿名、页内正式句面
 * ③ 退出登录是真动作：居中确认，取消不清态，确认清 token 回未绑定态且不跳登录
 * ④ 未绑定「我的」：绑定入口与暂不绑定同层级；绑定入口 10601 进绑定页（无权益清单、协议/隐私门在位）
 */
const PROFILE_PATH = '/#/pages/profile/index'
const FULL_PROFILE = ok({
  patientId: 'pat-e2e-001',
  name: '张晓宇',
  gender: 'female',
  age: 14,
  diagnosis: null,
  cobbAngle: 28,
  deviceId: 'DEV-E2E',
  teamId: 't1',
  doctorId: 'd1',
  phone: '',
  status: 'active',
  createdAt: '2026-05-01T00:00:00Z',
  updatedAt: '2026-05-01T00:00:00Z',
  teamName: null,
  doctorName: null,
  heightCm: 158,
  weightKg: 46,
  emergencyContactName: '张建国',
  emergencyContactPhone: '13987654321',
  emergencyContactRelation: '父亲',
})

const tokenInStorage = (page: import('@playwright/test').Page) =>
  page.evaluate(() => window.localStorage.getItem('bracesync_token'))

test.describe('T758 首屏结构', () => {
  test('冷启动匿名进监测页：中性说明、零假数据、零数据请求、不静默登录', async ({ page }) => {
    const apiCalls: string[] = []
    page.on('request', (req) => {
      try {
        if (new URL(req.url()).pathname.startsWith('/api/v1/')) apiCalls.push(new URL(req.url()).pathname)
      } catch {/* ignore */}
    })

    await setupPatientE2E(page, { withLogin: false })
    // 冷启动：根路径，不深链任何业务页（uni H5 落到 pages.json 第一页）
    await page.goto('/#/')

    await expect(page.getByText('绑定就诊档案后可查看监测数据')).toBeVisible()
    await expect(page.locator('uni-tabbar')).toBeVisible()
    // 数据区整块未渲染：无 hero 数值、无热力格子、无趋势曲线
    await expect(page.locator('.hero-number')).toHaveCount(0)
    await expect(page.locator('.grid-cell')).toHaveCount(0)
    await expect(page.locator('.trend-section')).toHaveCount(0)
    // 老登录页 / 游客文案 / 监测页绑定按钮都不得出现
    await expect(page.getByText('手机号快捷登录')).toHaveCount(0)
    await expect(page.getByText('游客')).toHaveCount(0)
    await expect(page.getByText('体验模式')).toHaveCount(0)
    await expect(page.getByText('绑定就诊档案', { exact: true })).toHaveCount(0)

    // 匿名 = 无 token、无游客标记
    expect(await tokenInStorage(page)).toBeNull()
    expect(await page.evaluate(() => window.localStorage.getItem('bracesync_guest_mode'))).toBeNull()
    // 不静默 wx.login / 不发任何业务读请求
    expect(apiCalls.filter(p => p.includes('/patient/wx-login'))).toHaveLength(0)
    expect(apiCalls.filter(p => p.endsWith('/realtime'))).toHaveLength(0)
  })

  test('已登录态 401：不跳登录页、清 token 回匿名、页内出正式句面', async ({ page }) => {
    await setupPatientE2E(page, { withLogin: true })
    // LIFO：后注册的路由盖掉 helpers 的 realtime 成功桩
    await page.route(/\/api\/v1\/patients\/[^/]+\/realtime$/, (route) =>
      route.fulfill({
        status: 401,
        contentType: 'application/json',
        body: JSON.stringify({ code: 10001, message: 'unauthorized', data: null }),
      }),
    )
    await page.goto('/#/pages/monitor/index')

    const banner = page.locator('.auth-banner-text')
    await expect(banner).toBeVisible()
    await expect(banner).toHaveText('登录已失效，可在「我的」重新登录')
    await expect(page.locator('.error-card')).toBeVisible()
    // 不跳登录页：仍在监测页，且未渲染任何登录入口
    await expect(page).toHaveURL(/pages\/monitor\/index/)
    await expect(page.getByText('手机号快捷登录')).toHaveCount(0)
    // 已登录态被清除 = 真匿名
    expect(await tokenInStorage(page)).toBeNull()
    expect(await page.evaluate(() => window.localStorage.getItem('bracesync_patient_id'))).toBeNull()

    // 「我的」tab 落未绑定态
    await switchTabBy(page, '我的')
    await expect(page.getByText('未绑定就诊档案')).toBeVisible()
    await expect(page.getByText('暂不绑定')).toBeVisible()
  })

  test('退出登录是真动作：居中确认、取消不清态、确认清 token 回未绑定且不跳登录', async ({ page }) => {
    await setupPatientE2E(page, { withLogin: true })
    await page.route(/\/api\/v1\/patient\/profile$/, (route) => route.fulfill({ json: FULL_PROFILE }))
    await page.goto(PROFILE_PATH)
    await expect(page.locator('.profile-card')).toBeVisible()

    const logoutItem = page.locator('.menu-item', { hasText: '退出登录' })
    await expect(logoutItem).toBeVisible()
    await logoutItem.click()

    // 居中确认框（uni.showModal），正文逐字
    await expect(modal(page).root).toBeVisible()
    await expect(modal(page).root).toContainText('退出后将回到匿名浏览状态，监测数据不再显示；再次查看需重新绑定就诊档案。')

    // 取消：登录态原样、页面不动
    await modal(page).cancel.click()
    expect(await tokenInStorage(page)).toBe('e2e-patient-token-001')
    await expect(page.locator('.profile-card')).toBeVisible()
    await expect(page).toHaveURL(/pages\/profile\/index/)

    // 确认：清本地登录态 → 本页未绑定态；不跳登录页
    await logoutItem.click()
    await modal(page).confirm.click()
    await expect(page.getByText('未绑定就诊档案')).toBeVisible()
    expect(await tokenInStorage(page)).toBeNull()
    expect(await page.evaluate(() => window.localStorage.getItem('bracesync_patient_id'))).toBeNull()
    await expect(page.locator('.menu-item', { hasText: '退出登录' })).toHaveCount(0)
    await expect(page).toHaveURL(/pages\/profile\/index/)
    await expect(page.getByText('手机号快捷登录')).toHaveCount(0)
  })

  test('未绑定「我的」：同层级暂不绑定；绑定入口 10601 进绑定页（无权益清单、协议/隐私门在位）', async ({ page }) => {
    await setupPatientE2E(page, { withLogin: false })
    await page.goto(PROFILE_PATH)

    await expect(page.getByText('未绑定就诊档案')).toBeVisible()
    await expect(page.getByText('未绑定 · 可在「我的」绑定')).toHaveCount(0)
    const bindBtn = page.locator('.btn-secondary')
    const laterBtn = page.locator('.btn-ghost')
    await expect(bindBtn).toBeVisible()
    await expect(laterBtn).toBeVisible()
    // 同层级、同尺寸、1:1 等宽
    const bindBox = await bindBtn.boundingBox()
    const laterBox = await laterBtn.boundingBox()
    expect(bindBox && laterBox).toBeTruthy()
    expect(Math.abs((bindBox!.width) - (laterBox!.width))).toBeLessThanOrEqual(2)
    expect(Math.abs((bindBox!.y) - (laterBox!.y))).toBeLessThanOrEqual(2)

    // 暂不绑定只收起状态块，不导航、不弹窗
    await laterBtn.click()
    await expect(page.getByText('未绑定就诊档案')).toHaveCount(0)
    await expect(page.getByText('未绑定 · 可在「我的」绑定')).toBeVisible()
    await expect(page).toHaveURL(/pages\/profile\/index/)

    // 重新加载回状态块，再走绑定入口：wx-login 10601 → bindToken → 绑定引导页
    await page.reload()
    await page.route(/\/api\/v1\/patient\/wx-login$/, (route) =>
      route.fulfill({ json: { code: 10601, message: 'need bind', data: { token: 'bind-token-e2e' } } }),
    )
    await page.locator('.btn-secondary').click()
    await page.waitForURL(/pages\/login\/bind/, { timeout: 15_000 })
    expect(await page.evaluate(() => window.localStorage.getItem('bracesync_bind_token'))).toBe('bind-token-e2e')

    // 绑定页：用途说明唯一、权益清单三句已删、协议勾选 + 链接在位
    await expect(page.getByText('为了匹配您孩子在门诊的就诊档案，需要您授权微信手机号进行验证。')).toBeVisible()
    for (const gone of ['矫正进展数据', '随访提醒', '医生沟通']) {
      await expect(page.getByText(gone)).toHaveCount(0)
    }
    await expect(page.locator('.agreement')).toBeVisible()
    await expect(page.getByText('《用户协议》')).toBeVisible()
    await expect(page.getByText('《隐私政策》')).toBeVisible()
    await expect(page.getByText('微信授权手机号')).toBeVisible()
  })
})
