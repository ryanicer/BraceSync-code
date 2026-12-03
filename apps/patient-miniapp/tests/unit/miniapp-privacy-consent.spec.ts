/**
 * 2026-12 平台「违规收集手机号」代码侧整改回归闸（患者端小程序）
 *
 * 背景：微信平台 11-22 / 11-29 两次警告，若未在 12-06 前完成整改将封禁手机号授权能力。
 * 整改要求：
 *   1. app.json 打开 __usePrivacyCheck__，getPhoneNumber 前必须先走 wx.requirePrivacyAuthorize；
 *   2. agreed 默认 false，协议可点击且有独立页面（隐私政策含儿童监护人条款），未勾选禁止登录/绑定；
 *   3. （Go 侧）日志无明文手机号——见 bind_phone_privacy_log_test.go。
 *
 * 为什么按源码结构断言：登录/绑定页依赖 uni-app 运行时与微信 SDK，挂载成本高；
 * 先例见 t748-location-permission.spec.ts / t740-scan-permission.spec.ts。
 */
import { describe, it, expect } from 'vitest'
import fs from 'node:fs'
import { fileURLToPath } from 'node:url'
import { ensurePrivacyAuthorized, type WxPrivacyApi } from '../../src/utils/privacy-consent'

const read = (rel: string) => fs.readFileSync(fileURLToPath(new URL(rel, import.meta.url)), 'utf8')
const exists = (rel: string) => fs.existsSync(fileURLToPath(new URL(rel, import.meta.url)))

const BIND = read('../../src/pages/login/bind.vue')
const INDEX = read('../../src/pages/login/index.vue')
const MANIFEST = JSON.parse(read('../../src/manifest.json'))
const PAGES = JSON.parse(read('../../src/pages.json'))

describe('privacy-consent — wx.requirePrivacyAuthorize 结论收口', () => {
  it('用户同意 → true', async () => {
    const api: WxPrivacyApi = { requirePrivacyAuthorize: (opts) => opts.success?.() }
    await expect(ensurePrivacyAuthorized(api)).resolves.toBe(true)
  })

  it('用户拒绝 → false（调用方不得继续渲染/触发取号）', async () => {
    const api: WxPrivacyApi = { requirePrivacyAuthorize: (opts) => opts.fail?.({ errMsg: 'deny' }) }
    await expect(ensurePrivacyAuthorized(api)).resolves.toBe(false)
  })

  it('接口抛异常 → false（fail-closed）', async () => {
    const api: WxPrivacyApi = {
      requirePrivacyAuthorize: () => {
        throw new Error('boom')
      },
    }
    await expect(ensurePrivacyAuthorized(api)).resolves.toBe(false)
  })

  it('非微信端 / 旧基础库无此 API → true（保持 H5 与旧客户端行为）', async () => {
    await expect(ensurePrivacyAuthorized(null)).resolves.toBe(true)
    await expect(ensurePrivacyAuthorized({})).resolves.toBe(true)
  })
})

describe('manifest — __usePrivacyCheck__ 开关', () => {
  it('mp-weixin.__usePrivacyCheck__ === true（构建后并入 app.json）', () => {
    expect(MANIFEST['mp-weixin']?.__usePrivacyCheck__).toBe(true)
  })
})

describe('bind.vue — getPhoneNumber 前置隐私门', () => {
  it('agreed 默认 false，全仓无默认勾选', () => {
    expect(BIND).toMatch(/const agreed = ref\(false\)/)
    expect(INDEX).toMatch(/const agreed = ref\(false\)/)
    expect(BIND + INDEX).not.toMatch(/agreed\s*=\s*ref\(true\)/)
  })

  it('open-type=getPhoneNumber 全端唯一，且渲染条件含 privacyReady && agreed', () => {
    expect(INDEX).not.toContain('open-type="getPhoneNumber"')
    const atOpenType = BIND.indexOf('open-type="getPhoneNumber"')
    expect(atOpenType).toBeGreaterThan(-1)
    expect(BIND.indexOf('open-type="getPhoneNumber"', atOpenType + 1)).toBe(-1)

    const tagStart = BIND.lastIndexOf('<button', atOpenType)
    const tagEnd = BIND.indexOf('>', atOpenType)
    const tag = BIND.slice(tagStart, tagEnd + 1)
    expect(tag).toContain('v-if="privacyReady && agreed"')
  })

  it('preparePhoneAuth：先校验 agreed，再 await ensurePrivacyAuthorized，通过后才置 privacyReady', () => {
    const m = /async function preparePhoneAuth\(\)[\s\S]*?\n}/.exec(BIND)
    expect(m, 'bind.vue 缺 preparePhoneAuth——防绕过落点被挪走了？').not.toBeNull()
    const body = m![0]
    expect(body).toContain('if (!agreed.value)')
    const atGate = body.indexOf('await ensurePrivacyAuthorized()')
    const atReady = body.indexOf('privacyReady.value = true')
    expect(atGate).toBeGreaterThan(-1)
    expect(atGate).toBeGreaterThan(body.indexOf('if (!agreed.value)'))
    expect(atReady).toBeGreaterThan(atGate)
  })

  it('onGetPhoneNumber 双保险：隐私门未过直接拦截；平台 privacy 失败回退隐私门', () => {
    const atFn = BIND.indexOf('function onGetPhoneNumber')
    expect(atFn).toBeGreaterThan(-1)
    const body = BIND.slice(atFn, BIND.indexOf('\n}', atFn))
    expect(body).toContain('!privacyReady.value || !agreed.value')
    expect(body).toContain("errMsg.includes('privacy')")
    expect(body).toContain('privacyReady.value = false')
  })

  it('未勾选协议时禁止绑定（doBind 首查 agreed）', () => {
    const atFn = BIND.indexOf('async function doBind')
    expect(atFn).toBeGreaterThan(-1)
    const body = BIND.slice(atFn, BIND.indexOf('\n}', atFn))
    expect(body).toContain('if (!agreed.value)')
  })
})

describe('index.vue — 未勾选协议时禁止登录', () => {
  it('wechatLogin 入口首查 checkAgreed', () => {
    expect(INDEX).toMatch(/function wechatLogin\(\) \{\s*if \(!checkAgreed\(\)\) return/)
  })
})

describe('协议页面 — 可点击、独立成页、隐私政策含儿童监护人条款', () => {
  it('pages.json 注册《用户协议》《隐私政策》两个页面', () => {
    const paths = PAGES.pages.map((p: { path: string }) => p.path)
    expect(paths).toContain('pages/login/agreement')
    expect(paths).toContain('pages/login/privacy')
  })

  it('页面文件存在，且登录/绑定页的协议链接指向它们', () => {
    expect(exists('../../src/pages/login/agreement.vue')).toBe(true)
    expect(exists('../../src/pages/login/privacy.vue')).toBe(true)
    for (const src of [BIND, INDEX]) {
      expect(src).toContain("url: '/pages/login/agreement'")
      expect(src).toContain("url: '/pages/login/privacy'")
    }
  })

  it('不再依赖 wx.openPrivacyContract（协议正文内置，可测试可追溯）', () => {
    expect(BIND).not.toContain('openPrivacyContract')
    expect(INDEX).not.toContain('openPrivacyContract')
  })

  it('隐私政策含儿童个人信息与监护人授权条款', () => {
    const privacy = read('../../src/pages/login/privacy.vue')
    expect(privacy).toContain('儿童')
    expect(privacy).toContain('监护人')
    expect(privacy).toMatch(/十四周岁/)
    expect(privacy).toContain('同意')
  })
})
