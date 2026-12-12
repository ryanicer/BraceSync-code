<template>
  <view class="page">
    <view class="page-header">
      <text class="page-title">我的</text>
    </view>

    <!-- 已绑定态：加载/失败/档案卡 -->
    <template v-if="auth.isLoggedIn">
      <view v-if="loading" class="section">
        <view class="card empty-card"><text class="empty-text">加载中...</text></view>
      </view>
      <template v-else>
        <view v-if="errorMsg" class="section">
          <view class="card empty-card" @click="loadProfile">
            <text class="error-text">{{ errorMsg }}</text>
            <text class="empty-text">点击重试</text>
          </view>
        </view>

        <!-- §7A.5-1 头像（姓名首字占位）+ 姓名 + 患者 ID·年龄·Cobb 角 + 编辑入口（profile.html 基准） -->
        <view class="section">
          <view class="profile-card">
            <view class="avatar">{{ avatarChar }}</view>
            <view class="profile-info">
              <view class="profile-name">{{ nameText }}</view>
              <view class="profile-meta">{{ metaText }}</view>
            </view>
            <view class="profile-edit" @click="openEditSheet">编辑</view>
          </view>
        </view>
      </template>
    </template>

    <!-- T758 未绑定/匿名态：档案卡整块替换为状态块，不显示 mock 档案卡；本态无「退出登录」 -->
    <template v-else>
      <view class="section">
        <view v-if="!bindDismissed" class="unbound-card">
          <text class="unbound-title">未绑定就诊档案</text>
          <text class="unbound-desc">绑定后可查看您本人的就诊档案、佩戴数据与复查记录。</text>
          <view class="unbound-actions">
            <button class="btn-secondary" :disabled="binding" @click="startBind">{{ binding ? '正在登录…' : '绑定就诊档案' }}</button>
            <button class="btn-ghost" @click="dismissBind">暂不绑定</button>
          </view>
        </view>
        <view v-else class="unbound-collapsed">未绑定 · 可在「我的」绑定</view>
      </view>
    </template>

    <!-- T223 六项功能菜单（顺序/文案/图标对齐 profile.html） -->
    <view class="section">
      <view class="menu-group">
        <!-- T641：这一行整枚替换（入口命名 = 设计稿 §九 丙「康复建议」，稿面 advice.html 附注右列）。
             随替换退场的还有原副文案组出的医护名 + 团队名：那正是 §八 要修的泄漏面，新页只出角色与职称。 -->
        <view class="menu-item" @click="goAdvice">
          <text class="menu-ic">🩺</text>
          <text class="menu-text">康复建议</text>
          <text class="menu-arrow">›</text>
        </view>
        <!-- T758：未绑定态不显示设备号/在线态，改「未绑定」标签 + 中性副文案 -->
        <view class="menu-item" @click="goDevice">
          <text class="menu-ic">📱</text>
          <text class="menu-text">我的设备</text>
          <template v-if="auth.isLoggedIn">
            <text class="menu-sub">{{ deviceIdText }}</text>
          </template>
          <template v-else>
            <text class="menu-sub">绑定后可查看</text>
            <text class="menu-tag">未绑定</text>
          </template>
          <text class="menu-arrow">›</text>
        </view>
        <view class="menu-item" @click="goWearing">
          <text class="menu-ic">⏱️</text>
          <text class="menu-text">佩戴管理</text>
          <text class="menu-sub">时长统计 · 佩戴提醒</text>
          <text class="menu-arrow">›</text>
        </view>
        <view class="menu-item" @click="goFeelings">
          <text class="menu-ic">📝</text>
          <text class="menu-text">矫形日志</text>
          <text class="menu-sub">记录每日感受与调整</text>
          <text class="menu-arrow">›</text>
        </view>
        <view class="menu-item" @click="goReport">
          <text class="menu-ic">📋</text>
          <text class="menu-text">复查报告</text>
          <text class="menu-sub">查看历史复查记录</text>
          <text class="menu-arrow">›</text>
        </view>
        <!-- T690（§7A.5 V3.48 联动注）：原「设置」行位置升为一级菜单「联系我们」，
             直连统一咨询入口 §7A.13（Boss 2026-10-14 二轮亲审：不要抽屉交互，直接进 contact 页）。
             原元素句留痕（恢复点）：「设置」行 → 抽屉三项「联系客服（<button open-type="contact">）/
             绑定微信 / 退出登录」整组撤销，旧形态见 docs 设计稿 profile.html settingsSheet r133 恢复点注记
             （改前实现形态 = 本文件删除前的设置弹层，PRD §7A.5 原元素句作正式恢复点）。 -->
        <view class="menu-item" @click="goContact">
          <text class="menu-ic">💬</text>
          <text class="menu-text">联系我们</text>
          <text class="menu-sub">在线客服 · 留言反馈</text>
          <text class="menu-arrow">›</text>
        </view>
      </view>
    </view>

    <!-- T758 已绑定态：退出登录独立菜单组（与功能菜单分开，降低误触）；未绑定态整组隐藏 -->
    <view v-if="auth.isLoggedIn" class="section">
      <view class="menu-group">
        <view class="menu-item" @click="confirmLogout">
          <text class="menu-ic">🚪</text>
          <text class="menu-text">退出登录</text>
          <text class="menu-arrow">›</text>
        </view>
      </view>
    </view>

    <!-- T223 编辑资料表单（T0518 后：姓名/性别/年龄只读，其余字段仍可编辑） -->
    <view class="sheet-overlay" :class="{ 'sheet-overlay-show': editSheetVisible }" @click="closeEditSheet"></view>
    <view class="bottom-sheet" :class="{ 'bottom-sheet-show': editSheetVisible }">
      <view class="sheet-handle"></view>
      <view class="sheet-header">
        <text class="sheet-cancel-text" @click="closeEditSheet">取消</text>
        <text class="sheet-title">编辑个人信息</text>
        <text class="sheet-confirm-text" @click="saveProfile">保存</text>
      </view>
      <view class="sheet-form">
        <!-- T0518（甲方反馈 FB-20261021-014，卡 1133005753001000518）：姓名/性别/年龄属医疗档案
             关键字段，患者端只读、不提供任何编辑控件；修改入口仅后台 admin-web（运营/技师）。
             恢复点 = 本段改前形态（昵称 input#editNickname + 性别 radio-group + 年龄 input#editAge），
             取 docs main b910879c 版 profile.html；服务端白名单暂未收窄（兼容老版本客户端）。 -->
        <view class="form-hint">姓名、年龄、性别为医疗档案信息，不可自助修改；如需变更请联系运营人员修改。</view>
        <view class="form-row">
          <text class="form-label">姓名</text>
          <text class="form-static">{{ nameText }}</text>
        </view>
        <view class="form-row">
          <text class="form-label">性别</text>
          <text class="form-static">{{ genderText(profile?.gender) }}</text>
        </view>
        <view class="form-row">
          <text class="form-label">年龄</text>
          <text class="form-static">{{ ageText(profile?.age) }}</text>
        </view>
        <view class="form-row">
          <text class="form-label">身高 (cm)</text>
          <input v-model="editHeight" class="form-input" type="digit" placeholder="请输入身高" />
        </view>
        <view class="form-row">
          <text class="form-label">体重 (kg)</text>
          <input v-model="editWeight" class="form-input" type="digit" placeholder="请输入体重" />
        </view>
        <!-- Cobb角：影像学测量值，由临床端写入，患者不可自助编辑（T230 / Boss 2026-09-17 裁定 B） -->
        <!-- T444 P-2：组标题跟稿面 profile.html:133「联系方式」；修前此处写的是「紧急联系人」，与紧随其后的字段标签重字 -->
        <text class="form-section-label">{{ CONTACT_GROUP_LABEL }}</text>
        <view class="form-row">
          <text class="form-label">紧急联系人</text>
          <input v-model="editEmergencyName" class="form-input" type="text" placeholder="请输入姓名" />
        </view>
        <view class="form-row">
          <text class="form-label">紧急联系人电话</text>
          <input v-model="editEmergencyPhone" class="form-input" type="number" maxlength="11" placeholder="请输入电话" />
        </view>
        <view class="form-row">
          <text class="form-label">与本人关系</text>
          <input v-model="editEmergencyRelation" class="form-input" type="text" placeholder="如：父亲、母亲" />
        </view>
      </view>
    </view>

    <!-- T758：退出登录恢复为「我的」页一级入口（独立菜单组 + 居中确认框），不再经设置抽屉；
         语义 = 清本地登录态回匿名浏览，不跳登录页。未绑定态整组隐藏。 -->
  </view>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { userErrorCopy, userErrorHttpStatus } from '@bracesync/shared-utils'
import { onShow } from '@dcloudio/uni-app'
import { getPatientProfile, updatePatientProfile, type PatientProfile, type PatientProfileUpdate } from '../../api/profile'
import { wxLogin, type WxLoginData, type WxLoginNeedBindData } from '../../api/patient'
import { useAuthStore } from '../../stores/auth'
import { useDeviceStore } from '../../stores/device'
import { resolveWxLoginResult } from '../../utils/auth-state'
import { logger } from '../../utils/logger'
import { ageText, avatarCharOf, cobbText as fmtCobb, genderText, textOrDash, CONTACT_GROUP_LABEL } from '../../utils/profile-format'

const auth = useAuthStore()
const deviceStore = useDeviceStore()

const profile = ref<PatientProfile | null>(null)
const loading = ref(false)
const errorMsg = ref('')
// T758：未绑定态「暂不绑定」只收起状态块（不弹窗、不追问）；绑定动作的进行中态
const bindDismissed = ref(false)
const binding = ref(false)

const avatarChar = computed(() => avatarCharOf(profile.value?.name))
const nameText = computed(() => textOrDash(profile.value?.name))
const patientIdText = computed(() => textOrDash(profile.value?.patientId || auth.patientId))
const deviceIdText = computed(() => textOrDash(profile.value?.deviceId))

// 设计稿头部 meta 一行：「患者ID: X · 14岁 · Cobb角28°」；无诊断时回退 Cobb 角
const metaText = computed(() => {
  const parts = [`患者ID：${patientIdText.value}`]
  if (profile.value?.age != null) parts.push(`${profile.value.age}岁`)
  if (profile.value?.diagnosis) parts.push(profile.value.diagnosis)
  else if (profile.value?.cobbAngle != null) parts.push(fmtCobb(profile.value.cobbAngle))
  return parts.join(' · ')
})

// T641：那一行的副文案（组出医护名与团队名）随入口一起退场——患者端此后不再在「我的」页
// 展示任何医护姓名（设计稿 §八）。新页的成员行改由 /api/v1/patient/care-team 出角色 + 职称。
// T646 收口后端：患者侧 profile 载荷中医护姓名两枚键值恒 null（weide-duty 2026-10-09 22:52 裁定甲）。

const editSheetVisible = ref(false)
const editHeight = ref('')
const editWeight = ref('')
const editEmergencyName = ref('')
const editEmergencyPhone = ref('')
const editEmergencyRelation = ref('')
const savingProfile = ref(false)

// T223 编辑资料表单；手机号行按 PM 2026-09-16 裁定移除：
// 手机号由微信登录授权写入，患者不可自助改、无任何填号入口
// T0518：姓名/性别/年龄改为只读展示（不在弹层里编辑），故不再有对应 ref
function openEditSheet() {
  editHeight.value = profile.value?.heightCm != null ? String(profile.value.heightCm) : ''
  editWeight.value = profile.value?.weightKg != null ? String(profile.value.weightKg) : ''
  editEmergencyName.value = profile.value?.emergencyContactName ?? ''
  editEmergencyPhone.value = profile.value?.emergencyContactPhone ?? ''
  editEmergencyRelation.value = profile.value?.emergencyContactRelation ?? ''
  editSheetVisible.value = true
}

function closeEditSheet() {
  editSheetVisible.value = false
}

// 空串→不提交该字段（服务端指针语义 nil=不改）；数字字段非法时忽略
function numOrUndef(v: string): number | undefined {
  if (v.trim() === '') return undefined
  const n = Number(v)
  return Number.isFinite(n) ? n : undefined
}

async function saveProfile() {
  // T226：接 PUT /api/v1/patients/:patientId（白名单+限本人；wx.request 不支持 PATCH 故用 PUT），成功后回读刷新
  if (!profile.value || savingProfile.value) return
  const patientId = profile.value.patientId || auth.patientId
  if (!patientId) {
    uni.showToast({ title: '登录态缺失，请重新登录', icon: 'none' })
    return
  }
  // T0518：姓名/性别/年龄已只读，本弹层只写身高/体重/紧急联系人
  const payload: PatientProfileUpdate = {}
  const height = numOrUndef(editHeight.value)
  if (height !== undefined) payload.heightCm = height
  const weight = numOrUndef(editWeight.value)
  if (weight !== undefined) payload.weightKg = weight
  if (editEmergencyName.value.trim()) payload.emergencyContactName = editEmergencyName.value.trim()
  if (editEmergencyPhone.value.trim()) payload.emergencyContactPhone = editEmergencyPhone.value.trim()
  if (editEmergencyRelation.value.trim()) payload.emergencyContactRelation = editEmergencyRelation.value.trim()
  // T0518：姓名/性别/年龄退场后，三个可写字段全空是合法状态（新患者尚无身高体重/紧急联系人）；
  // 此时不发 PUT —— 服务端对空载荷回 400「no updatable fields」，不应把它当保存失败弹给患者。
  if (Object.keys(payload).length === 0) {
    uni.showToast({ title: '未修改任何信息', icon: 'none' })
    return
  }

  savingProfile.value = true
  try {
    await updatePatientProfile(patientId, payload)
    uni.showToast({ title: '已保存', icon: 'success' })
    editSheetVisible.value = false
    await loadProfile()
    logger.info('[T226] profile saved', { patientId })
  } catch (e: unknown) {
    const msg = userErrorCopy(e, { scope: 'patient', fallback: '保存失败，请稍后重试' })
    uni.showToast({ title: msg, icon: 'none' })
    logger.warn('[T226] profile save failed', { error: msg })
  } finally {
    savingProfile.value = false
  }
}

async function loadProfile() {
  if (!auth.isLoggedIn) {
    // T758：匿名是正常态，不是错误——不提示「请先登录」
    profile.value = null
    errorMsg.value = ''
    loading.value = false
    return
  }
  loading.value = true
  errorMsg.value = ''
  try {
    profile.value = await getPatientProfile()
    logger.info('[T187] profile loaded', {
      patientId: profile.value.patientId,
      // T646：这两枚布尔原来读的是姓名字段，现改读同源的标识（绑定态不变，姓名不进日志）
      hasTeam: !!profile.value.teamId,
      hasDoctor: !!profile.value.doctorId,
      hasDevice: !!profile.value.deviceId,
    })
  } catch (e: unknown) {
    const msg = userErrorCopy(e, { scope: 'patient', fallback: '加载个人信息失败' })
    if (userErrorHttpStatus(e) === 401 || !auth.isLoggedIn) {
      // T758：token 已由 request 层清除，本页落未绑定态；正式句面只提示
      profile.value = null
      errorMsg.value = ''
      bindDismissed.value = false
      loading.value = false
      uni.showToast({ title: msg, icon: 'none' })
      logger.warn('[T187] profile load 401 → anonymous', { error: msg })
      return
    }
    errorMsg.value = msg
    logger.warn('[T187] profile load failed', { error: errorMsg.value })
  } finally {
    loading.value = false
  }
}

// tabBar 页常驻，每次显示都对齐登录态并重新取数（如配网后 deviceId 会变）
onShow(() => {
  void loadProfile()
})

/**
 * T758：绑定入口（仅未绑定态）——发起 wx.login 换 bindToken：
 * SUCCESS 直接登录；10601 存 bindToken 进绑定引导页；其余按发起阶段既有句面提示并留在本页。
 */
async function startBind(): Promise<void> {
  if (binding.value) return
  binding.value = true
  try {
    let code: string | undefined
    try {
      const res = await new Promise<UniApp.LoginRes>((resolve, reject) => {
        uni.login({ provider: 'weixin', success: resolve, fail: reject })
      })
      code = res?.code
    } catch {
      // H5/无微信环境：沿用登录页旧口径的占位凭证，由服务端拒绝
      code = 'h5-fallback-wechat-login-code'
    }
    if (!code) {
      uni.showToast({ title: '登录失败，请重试', icon: 'none' })
      return
    }
    const env = await wxLogin(code)
    const result = resolveWxLoginResult(env.code)
    if (result.state === 'SUCCESS') {
      const data = env.data as WxLoginData
      if (!data?.token || !data?.patientId) {
        uni.showToast({ title: '登录失败，请重试', icon: 'none' })
        return
      }
      auth.login(data.token, data.patientId)
      bindDismissed.value = false
      await loadProfile()
      return
    }
    if (result.state === 'NEED_BIND') {
      const data = env.data as WxLoginNeedBindData
      if (!data?.token) {
        uni.showToast({ title: '登录失败，请重试', icon: 'none' })
        return
      }
      auth.saveBindToken(data.token)
      uni.navigateTo({ url: '/pages/login/bind' })
      return
    }
    uni.showToast({ title: result.message || '登录失败，请重试', icon: 'none' })
  } catch (e: unknown) {
    uni.showToast({ title: userErrorCopy(e, { scope: 'patient', fallback: '登录失败，请重试' }), icon: 'none' })
  } finally {
    binding.value = false
  }
}

// T758：暂不绑定 = 状态块收起为一行小字；不弹窗、不追问，入口仍在（设备行点击亦可重新发起）
function dismissBind(): void {
  bindDismissed.value = true
}

// T758：退出登录做成「我的」页一级入口 + 居中确认框（非抽屉），最多一次确认
function confirmLogout(): void {
  uni.showModal({
    title: '退出登录',
    content: '退出后将回到匿名浏览状态，监测数据不再显示；再次查看需重新绑定就诊档案。',
    cancelText: '取消',
    confirmText: '退出登录',
    confirmColor: '#ef4444',
    success: (res) => {
      if (res.confirm) doLogout()
    },
  })
}

// 退出 = 清本地登录态回匿名浏览；不跳登录页，本页原地刷新为未绑定态
function doLogout(): void {
  bindDismissed.value = false
  editSheetVisible.value = false
  profile.value = null
  errorMsg.value = ''
  auth.logout()
  deviceStore.clearDevice()
  logger.info('[T758] logout → anonymous')
}

function goDevice() {
  // 设备管理是 tabBar 页，必须 switchTab
  uni.switchTab({ url: '/pages/device/index' })
}

function goReport() {
  // 复查管理已从 tabBar 移除（T223），改为普通页 navigateTo
  uni.navigateTo({ url: '/pages/report/index' })
}

function goWearing() {
  // 佩戴管理非 tabBar 页（T224）
  uni.navigateTo({ url: '/pages/wearing/index' })
}

function goFeelings() {
  // T505：矫形日志页建立，入口从占位改为直连（非 tabBar 页，同 goWearing 画法）
  uni.navigateTo({ url: '/pages/feelings/index' })
}

function goAdvice() {
  // T641：那一行原本是「点了给一句 toast」的占位，现在直连本页
  // （非 tabBar 页，同 goFeelings 画法；占位函数本身随唯一消费者退场而删除）
  uni.navigateTo({ url: '/pages/advice/index' })
}

function goContact() {
  // T690：一级菜单直连统一咨询入口（§7A.13；原设置抽屉「联系客服」路径随之退场，见上方恢复点注）
  uni.navigateTo({ url: '/pages/contact/index' })
}
</script>

<style scoped>
.page { min-height: 100%; padding-bottom: 180rpx; background: #f8fafc; }
.page-header { padding: 32rpx 48rpx 16rpx; }
.page-title { font-size: 28rpx; font-weight: 500; color: #94a3b8; letter-spacing: 1rpx; }
.section { padding: 24rpx 40rpx 0; }
.card { background: #fff; border: 1rpx solid #e2e8f0; border-radius: 24rpx; padding: 32rpx; }
.empty-card { text-align: center; }
.empty-text { font-size: 26rpx; color: #94a3b8; display: block; margin-top: 8rpx; }
.error-text { font-size: 26rpx; color: #ef4444; display: block; }

.profile-card { display: flex; align-items: center; gap: 32rpx; background: #fff; border: 1rpx solid #e2e8f0; border-radius: 24rpx; padding: 40rpx; }
.avatar { width: 104rpx; height: 104rpx; border-radius: 50%; background: #2563EB; color: #fff; display: flex; align-items: center; justify-content: center; font-size: 44rpx; font-weight: 500; flex-shrink: 0; }
.profile-info { flex: 1; min-width: 0; }
.profile-name { font-size: 36rpx; font-weight: 500; color: #1e293b; }
.profile-meta { font-size: 24rpx; color: #94a3b8; margin-top: 8rpx; }
.profile-edit { font-size: 26rpx; color: #2563EB; flex-shrink: 0; padding: 8rpx 0 8rpx 16rpx; }

/* ====== T758 未绑定态状态块（对齐 profile.html：px×2=rpx） ====== */
.unbound-card { background: #fff; border: 1rpx solid #e2e8f0; border-radius: 24rpx; padding: 40rpx; }
.unbound-title { display: block; font-size: 32rpx; font-weight: 500; color: #1e293b; }
.unbound-desc { display: block; font-size: 24rpx; color: #94a3b8; margin-top: 12rpx; line-height: 1.6; }
.unbound-actions { display: flex; gap: 20rpx; margin-top: 32rpx; }
/* 入口与「暂不绑定」同层级、同尺寸、1:1 等宽：入口描边次级（不做主按钮、不加利益文案），拒绝项显著可见 */
.btn-secondary { flex: 1; height: 80rpx; line-height: 80rpx; border-radius: 20rpx; border: 1rpx solid #2563EB; background: #fff; color: #2563EB; font-size: 28rpx; font-weight: 500; text-align: center; }
.btn-secondary::after, .btn-ghost::after { border: none; }
.btn-secondary[disabled] { opacity: 0.6; }
.btn-ghost { flex: 1; height: 80rpx; line-height: 80rpx; border-radius: 20rpx; border: 1rpx solid #cbd5e1; background: #fff; color: #64748b; font-size: 28rpx; text-align: center; }
.unbound-collapsed { background: #fff; border: 1rpx solid #e2e8f0; border-radius: 24rpx; padding: 24rpx 32rpx; font-size: 24rpx; color: #94a3b8; text-align: center; }

.menu-group { background: #fff; border: 1rpx solid #e2e8f0; border-radius: 24rpx; overflow: hidden; }
.menu-item { display: flex; align-items: center; gap: 24rpx; padding: 28rpx 32rpx; border-bottom: 1rpx solid #f1f5f9; }
.menu-item:last-child { border-bottom: none; }
.menu-ic { font-size: 32rpx; }
.menu-text { flex: 1; font-size: 28rpx; color: #1e293b; }
.menu-arrow { font-size: 32rpx; color: #cbd5e1; }
.menu-sub { font-size: 22rpx; color: #94a3b8; flex-shrink: 0; max-width: 320rpx; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.menu-tag { font-size: 22rpx; padding: 4rpx 16rpx; border-radius: 20rpx; background: #fef3c7; color: #f59e0b; flex-shrink: 0; }

/* ====== T223 编辑资料 bottom sheet（对齐 profile.html） ====== */
.sheet-overlay { position: fixed; inset: 0; background: rgba(0, 0, 0, 0.4); z-index: 200; opacity: 0; pointer-events: none; transition: opacity 0.25s; }
.sheet-overlay-show { opacity: 1; pointer-events: auto; }
.bottom-sheet { position: fixed; bottom: 0; left: 0; right: 0; background: #fff; border-radius: 32rpx 32rpx 0 0; z-index: 201; transform: translateY(100%); transition: transform 0.3s cubic-bezier(0.32, 0.72, 0, 1); padding-bottom: env(safe-area-inset-bottom, 20rpx); max-height: 70vh; overflow-y: auto; }
.bottom-sheet-show { transform: translateY(0); }
.sheet-handle { width: 72rpx; height: 8rpx; background: #e2e8f0; border-radius: 4rpx; margin: 24rpx auto 16rpx; }
.sheet-header { display: flex; align-items: center; justify-content: space-between; padding: 0 40rpx 28rpx; }
.sheet-title { flex: 1; font-size: 32rpx; font-weight: 500; color: #1e293b; text-align: center; }
.sheet-cancel-text { font-size: 30rpx; color: #94a3b8; }
.sheet-confirm-text { font-size: 30rpx; color: #2563EB; font-weight: 500; }
.sheet-form { padding: 8rpx 40rpx 40rpx; }
.form-row { display: flex; align-items: center; padding: 24rpx 0; border-bottom: 1rpx solid #f1f5f9; }
.form-label { font-size: 28rpx; color: #1e293b; width: 220rpx; flex-shrink: 0; }
.form-input { flex: 1; height: 80rpx; min-height: 80rpx; box-sizing: border-box; border: 1rpx solid #e2e8f0; border-radius: 16rpx; padding: 0 24rpx; font-size: 28rpx; color: #1e293b; }
/* T0518：只读档案行（姓名/性别/年龄）与常驻提示；无输入控件、无编辑态（对齐 profile.html） */
.form-hint { font-size: 24rpx; color: #94a3b8; line-height: 1.6; background: #f8fafc; border-radius: 16rpx; padding: 20rpx 24rpx; margin: 4rpx 0 8rpx; }
.form-static { flex: 1; font-size: 28rpx; color: #64748b; }
.form-section-label { display: block; font-size: 24rpx; color: #94a3b8; padding: 28rpx 0 8rpx; font-weight: 500; }

/* T690：原「设置」弹层样式（sheet-option / sheet-option-danger / sheet-cancel）随抽屉整组删除；
   bottom-sheet / sheet-handle / sheet-header 等共用类保留在「编辑个人信息」弹层上。 */
</style>
