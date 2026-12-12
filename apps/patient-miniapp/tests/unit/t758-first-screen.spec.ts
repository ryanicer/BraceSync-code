/**
 * T758 — 患者端首屏结构改造（匿名首屏 / 我的绑定入口 / 401 不跳登录页 / 绑定成功回我的）
 *
 * node 环境测不到模板渲染，按源码与 pages.json 结构断言（同 t744-band-diagnosis.spec.ts 写法）。
 * 行为面由 e2e/tests/t758-first-screen.spec.ts 覆盖。
 */
import { describe, it, expect } from 'vitest'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const here = path.dirname(fileURLToPath(import.meta.url))
const SRC = path.resolve(here, '../../src')
const read = (rel: string) => fs.readFileSync(path.join(SRC, rel), 'utf8')
const exists = (rel: string) => fs.existsSync(path.join(SRC, rel))

const pages = JSON.parse(read('pages.json')) as {
  pages: Array<{ path: string }>
}

describe('T758 ① 冷启动路由', () => {
  it('首页 = 实时监测（匿名可浏览），不再是登录页', () => {
    expect(pages.pages[0].path).toBe('pages/monitor/index')
  })

  it('绑定成功页已下线（路由与文件都不在）', () => {
    expect(pages.pages.map(p => p.path)).not.toContain('pages/login/bind-success')
    expect(exists('pages/login/bind-success.vue')).toBe(false)
  })

  it('不存在 home 总览页残留', () => {
    expect(pages.pages.map(p => p.path)).not.toContain('pages/home/index')
  })
})

describe('T758 ② 匿名 = 无 token：游客/演示数据通路整体下线', () => {
  it('guest 模块文件已删除', () => {
    expect(exists('utils/guest.ts')).toBe(false)
    expect(exists('utils/guest-data.ts')).toBe(false)
  })

  it('源码不再出现游客/体验模式/演示登录标记', () => {
    for (const rel of ['utils/request.ts', 'pages/login/index.vue', 'pages/profile/index.vue', 'pages/monitor/index.vue']) {
      const src = read(rel)
      expect(src, rel).not.toMatch(/游客|体验模式|退出体验|GUEST_TOKEN|GUEST_PATIENT_ID|enterGuest|guestResponse|bracesync_guest_mode/)
    }
  })

  it('App 启动不静默 wx.login（冷启动不得建会话）', () => {
    const app = read('App.vue')
    expect(app).not.toContain('wx.login')
    expect(app).not.toContain('uni.login')
  })
})

describe('T758 ③ 401 不跳登录页', () => {
  const req = read('utils/request.ts')

  it('request.ts 已无 reLaunch 登录页跳转', () => {
    expect(req).not.toContain('/pages/login/index')
    expect(req).not.toContain('uni.reLaunch')
  })

  it('已登录态 401 清本地会话并打正式句面标记', () => {
    expect(req).toContain('const hadToken = !!token')
    expect(req).toContain('expireLoginSession')
    expect(req).toContain('SESSION_EXPIRED_COPY')
    expect(req).toContain('markUserCopy')
    expect(req).toContain('statusCode === 401 && hadToken')
  })

  it('正式句面逐字 = 登录已失效，可在「我的」重新登录', () => {
    const authState = read('utils/auth-state.ts')
    expect(authState).toContain("export const SESSION_EXPIRED_COPY = '登录已失效，可在「我的」重新登录'")
  })
})

describe('T758 ④ 监测页匿名空态 / 401 页内态', () => {
  const src = read('pages/monitor/index.vue')

  it('匿名态只出中性说明，数据区整块 v-if 隔离', () => {
    expect(src).toContain('绑定就诊档案后可查看监测数据')
    expect(src).toContain("v-if=\"viewState === 'anonymous'\"")
    expect(src).toContain("v-if=\"viewState === 'bound'\"")
  })

  it('监测页不放绑定按钮，匿名不请求、不弹「请先登录」', () => {
    expect(src).not.toContain('goBind')
    expect(src).not.toContain('绑定就诊档案</')
    expect(src).not.toContain("'请先登录'")
    expect(src).toContain("viewState.value = 'anonymous'")
  })

  it('401 出页顶横幅 + 错误卡（同一正式句面），重试留在本页', () => {
    expect(src).toContain('auth-banner')
    expect(src).toContain('error-card')
    expect(src).toContain('{{ SESSION_EXPIRED_COPY }}')
    expect(src).toContain("viewState.value = 'expired'")
    expect(src).not.toContain('uni.reLaunch')
    expect(src).not.toContain('/pages/login/')
  })

  it('tab 页用 onShow 对齐登录态（退出/401 后回匿名）', () => {
    expect(src).toContain('onShow(')
    expect(src).not.toContain('onMounted(')
  })
})

describe('T758 ⑤ 我的页未绑定态 + 退出登录', () => {
  const src = read('pages/profile/index.vue')

  it('未绑定状态块文案与入口齐备', () => {
    expect(src).toContain('未绑定就诊档案')
    expect(src).toContain('绑定后可查看您本人的就诊档案、佩戴数据与复查记录。')
    expect(src).toContain('绑定就诊档案')
    expect(src).toContain('暂不绑定')
  })

  it('绑定入口与暂不绑定同一行、同尺寸（flex:1 等宽）', () => {
    expect(src).toContain('.btn-secondary { flex: 1;')
    expect(src).toContain('.btn-ghost { flex: 1;')
  })

  it('设备行匿名态不显示设备号/在线，改「绑定后可查看」+「未绑定」', () => {
    expect(src).toContain('绑定后可查看')
    expect(src).toContain('menu-tag')
  })

  it('退出登录为一级入口 + 居中确认框，确认后清 token 回匿名且不跳登录页', () => {
    expect(src).toContain('退出登录')
    expect(src).toContain('uni.showModal(')
    expect(src).toContain('退出后将回到匿名浏览状态，监测数据不再显示；再次查看需重新绑定就诊档案。')
    expect(src).toContain('auth.logout()')
    expect(src).toContain('deviceStore.clearDevice()')
    expect(src).not.toContain('/pages/login/index')
  })

  it('绑定入口走 wx.login + wx-login，10601 存 bindToken 进绑定页', () => {
    expect(src).toContain('uni.login({ provider: \'weixin\'')
    expect(src).toContain('wxLogin(')
    expect(src).toContain('auth.saveBindToken(data.token)')
    expect(src).toContain("uni.navigateTo({ url: '/pages/login/bind' })")
  })
})

describe('T758 ⑥ 绑定页与失败页', () => {
  const bind = read('pages/login/bind.vue')

  it('权益清单三句已删，只留用途说明', () => {
    for (const word of ['矫正进展数据', '随访提醒', '医生沟通', 'benefits']) {
      expect(bind, word).not.toContain(word)
    }
    expect(bind).toContain('为了匹配您孩子在门诊的就诊档案，需要您授权微信手机号进行验证。')
  })

  it('协议勾选 + 隐私门在位，按钮文案对齐稿面', () => {
    expect(bind).toContain("v-if=\"privacyReady && agreed\"")
    expect(bind).toContain('ensurePrivacyAuthorized')
    expect(bind).toContain('《用户协议》')
    expect(bind).toContain('《隐私政策》')
    expect(bind).toContain('微信授权手机号')
  })

  it('绑定成功不经成功页，直接回「我的」', () => {
    expect(bind).not.toContain('bind-success')
    expect(bind).toContain("uni.switchTab({ url: '/pages/profile/index' })")
    expect(bind).not.toContain('/pages/login/index')
  })

  it('未匹配/冲突页回退绑定页、成功回「我的」', () => {
    for (const rel of ['pages/login/no-match.vue', 'pages/login/conflict.vue']) {
      const src = read(rel)
      expect(src, rel).not.toContain('bind-success')
      expect(src, rel).not.toContain('/pages/login/index')
      expect(src, rel).toContain("uni.redirectTo({ url: '/pages/login/bind' })")
      expect(src, rel).toContain("uni.switchTab({ url: '/pages/profile/index' })")
    }
  })
})
