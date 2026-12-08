/**
 * 2026-12-08 平台封禁「手机号授权」后的二次整改回归闸。
 *
 * 第一次整改（12-03）只解决「同意隐私指引后才取号」，平台仍判：
 * - 一进入小程序即要求授权手机号；
 * - 手机号登录无显著拒绝；
 * - 授权前用权益清单诱导。
 *
 * 本轮按源码结构钉住三件事：
 * 1. pages.json 首页为可浏览首页，不再是 login/index；
 * 2. 首页可直接进入游客演示，不触发 getPhoneNumber；
 * 3. 绑定页保留显著「暂不授权」出口，拒绝后回首页；授权前无权益诱导文案。
 */
import { describe, it, expect } from 'vitest'
import fs from 'node:fs'
import { fileURLToPath } from 'node:url'

const read = (rel: string) => fs.readFileSync(fileURLToPath(new URL(rel, import.meta.url)), 'utf8')
const exists = (rel: string) => fs.existsSync(fileURLToPath(new URL(rel, import.meta.url)))

const PAGES = JSON.parse(read('../../src/pages.json'))
const HOME = read('../../src/pages/home/index.vue')
const LOGIN = read('../../src/pages/login/index.vue')
const BIND = read('../../src/pages/login/bind.vue')

describe('首页先行 — 冷启动不索取手机号', () => {
  it('pages.json 第一页 = pages/home/index，不是登录页', () => {
    expect(PAGES.pages[0].path).toBe('pages/home/index')
    expect(PAGES.pages[0].path).not.toBe('pages/login/index')
  })

  it('首页文件存在，提供游客演示入口与绑定入口', () => {
    expect(exists('../../src/pages/home/index.vue')).toBe(true)
    expect(HOME).toContain('浏览演示数据')
    expect(HOME).toContain('enterGuest()')
    expect(HOME).toContain("url: '/pages/login/index'")
  })

  it('首页无 getPhoneNumber / 无手机号授权按钮', () => {
    expect(HOME).not.toContain('getPhoneNumber')
    expect(HOME).not.toContain('open-type="getPhoneNumber"')
  })

  it('首页明示使用范围与不授权仍可浏览', () => {
    expect(HOME).toContain('本服务面向已建档用户')
    expect(HOME).toContain('不授权也可浏览演示内容')
  })
})

describe('绑定页 — 显著拒绝 + 无利益诱导', () => {
  it('保留与授权按钮同层的「暂不授权，返回浏览」出口', () => {
    expect(BIND).toContain('暂不授权，返回浏览')
    expect(BIND).toContain('function skipBind()')
    expect(BIND).toMatch(/function skipBind\(\)[\s\S]{0,80}pages\/home\/index/)
  })

  it('用户拒绝 getPhoneNumber 后回首页，不追问', () => {
    const at = BIND.indexOf('if (errMsg !== \'getPhoneNumber:ok\')')
    expect(at).toBeGreaterThan(-1)
    const body = BIND.slice(at, at + 300)
    expect(body).toContain('pages/home/index')
    expect(body).not.toContain('需要授权手机号才能匹配')
  })

  it('授权前无权益清单与「授权后即可查看」诱导文案', () => {
    expect(BIND).not.toContain('class="benefits"')
    expect(BIND).not.toContain('矫正进展数据')
    expect(BIND).not.toContain('授权后即可查看')
    expect(BIND).toContain('手机号仅用于创建/绑定患者账号、匹配就诊档案及发送复诊与佩戴提醒')
  })

  it('隐私门与协议勾选仍然生效（防本轮整改回退）', () => {
    expect(BIND).toContain('v-if="privacyReady && agreed"')
    expect(BIND).toContain('const agreed = ref(false)')
    expect(LOGIN).toContain('const agreed = ref(false)')
  })
})
