/**
 * 微信隐私保护指引授权门（平台 2023-09 隐私规则 / 2026-12 手机号能力合规整改）
 *
 * 合规基线：app.json 打开 `__usePrivacyCheck__` 后，getPhoneNumber 属隐私接口，
 * 调用前必须先经 wx.requirePrivacyAuthorize 让用户同意《小程序用户隐私保护指引》，
 * 未同意不得触发任何手机号授权。
 *
 * 本模块把「拉起隐私授权 → 结论」收口成 Promise，api 可注入以便单测：
 * - 用户同意 → resolve(true)，调用方方可渲染/点击 getPhoneNumber 按钮
 * - 用户拒绝或接口异常 → resolve(false)，一律不放行
 * - 非微信端 / 基础库无此 API（H5、旧客户端）→ resolve(true)，保持原行为
 */

export interface WxPrivacyApi {
  requirePrivacyAuthorize?: (opts: {
    success?: () => void
    fail?: (err?: { errMsg?: string }) => void
  }) => void
}

function getWxPrivacyApi(): WxPrivacyApi | null {
  // #ifdef MP-WEIXIN
  if (typeof wx !== 'undefined') {
    return wx as unknown as WxPrivacyApi
  }
  // #endif
  return null
}

/**
 * 确保已获得隐私保护指引授权：真实拉起 wx.requirePrivacyAuthorize。
 * 已同意过的用户由微信直接回调 success，不会再弹窗。
 * 调用方必须等待 resolve(true) 后才可渲染或触发 getPhoneNumber。
 */
export function ensurePrivacyAuthorized(api: WxPrivacyApi | null = getWxPrivacyApi()): Promise<boolean> {
  const requirePrivacy = api?.requirePrivacyAuthorize
  if (typeof requirePrivacy !== 'function') {
    return Promise.resolve(true)
  }
  return new Promise((resolve) => {
    try {
      requirePrivacy({
        success: () => resolve(true),
        fail: () => resolve(false),
      })
    } catch {
      resolve(false)
    }
  })
}
