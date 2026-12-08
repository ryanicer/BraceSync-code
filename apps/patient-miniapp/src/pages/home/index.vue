<template>
  <view class="page">
    <view class="brand-header">
      <image class="brand-logo" src="/static/logo.png" mode="aspectFit" />
      <text class="brand-name">矫智通</text>
      <text class="brand-desc">穿戴设备数据记录与管理</text>
    </view>

    <view class="scope-note">
      <text class="scope-text">本服务面向已建档用户，未建档可先浏览演示内容</text>
    </view>

    <view class="content">
      <view class="section-head">
        <text class="section-title">功能概览</text>
      </view>
      <view class="feature-grid">
        <view class="feature-card">
          <text class="feature-icon">📊</text>
          <text class="feature-title">实时监测</text>
          <text class="feature-desc">查看当前状态与压力分布</text>
        </view>
        <view class="feature-card">
          <text class="feature-icon">📈</text>
          <text class="feature-title">佩戴记录</text>
          <text class="feature-desc">了解每日佩戴时长趋势</text>
        </view>
        <view class="feature-card">
          <text class="feature-icon">🔔</text>
          <text class="feature-title">异常提醒</text>
          <text class="feature-desc">查看压力异常提示与处理状态</text>
        </view>
      </view>

      <view class="preview-card">
        <view class="preview-head">
          <text class="preview-title">演示数据预览</text>
          <text class="preview-tag">无需授权</text>
        </view>
        <view class="preview-row">
          <text class="preview-label">设备状态</text>
          <text class="preview-value">{{ preview.online }}</text>
        </view>
        <view class="preview-row">
          <text class="preview-label">今日佩戴</text>
          <text class="preview-value">{{ preview.hours }} 小时</text>
        </view>
        <view class="preview-row">
          <text class="preview-label">最高压力点</text>
          <text class="preview-value">{{ preview.maxPoint }} · {{ preview.maxPressure }}</text>
        </view>
        <view class="preview-row">
          <text class="preview-label">待处理提醒</text>
          <text class="preview-value">{{ preview.alerts }} 条</text>
        </view>
      </view>

      <view class="actions">
        <view class="btn-primary" @click="enterDemo">
          <text>浏览演示数据</text>
        </view>
        <view class="btn-secondary" @click="goLogin">
          <text>绑定就诊档案</text>
        </view>
      </view>

      <view class="foot-note">
        <text>手机号仅用于创建/绑定患者账号、匹配就诊档案及发送复诊与佩戴提醒；不授权也可浏览演示内容。</text>
      </view>
    </view>
  </view>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useAuthStore } from '../../stores/auth'
import { enterGuest, GUEST_TOKEN, GUEST_PATIENT_ID } from '../../utils/guest'
import { mockRealtime } from '../../mock/monitor'
import { mockPatientAlerts } from '../../mock/alerts'

const authStore = useAuthStore()

const preview = computed(() => {
  const snap = mockRealtime()
  const alerts = mockPatientAlerts().filter(a => a.processStatus === 'pending')
  return {
    online: snap.status === 'online' ? '在线' : '离线',
    hours: snap.todayHours.toFixed(1),
    maxPoint: snap.maxPoint,
    maxPressure: `${snap.maxPressure.toFixed(2)} N`,
    alerts: alerts.length,
  }
})

function enterDemo() {
  enterGuest()
  authStore.login(GUEST_TOKEN, GUEST_PATIENT_ID)
  uni.switchTab({
    url: '/pages/monitor/index',
    fail: () => uni.reLaunch({ url: '/pages/monitor/index' }),
  })
}

function goLogin() {
  uni.navigateTo({ url: '/pages/login/index' })
}
</script>

<style scoped>
.page { min-height: 100%; padding-bottom: 64rpx; }
.brand-header { text-align: center; padding: 96rpx 0 32rpx; }
.brand-logo { width: 120rpx; height: 120rpx; margin: 0 auto; display: block; }
.brand-name { display: block; font-size: 42rpx; font-weight: 600; color: #1e293b; margin-top: 20rpx; letter-spacing: 2rpx; }
.brand-desc { display: block; font-size: 24rpx; color: #94a3b8; margin-top: 8rpx; }
.scope-note { margin: 8rpx 48rpx 0; padding: 20rpx 24rpx; background: #eff6ff; border-radius: 16rpx; }
.scope-text { font-size: 24rpx; color: #1d4ed8; line-height: 1.5; }
.content { padding: 0 48rpx; margin-top: 40rpx; }
.section-head { margin-bottom: 20rpx; }
.section-title { font-size: 30rpx; font-weight: 600; color: #1e293b; }
.feature-grid { display: flex; gap: 16rpx; }
.feature-card { flex: 1; background: #fff; border: 1rpx solid #e2e8f0; border-radius: 20rpx; padding: 24rpx 16rpx; min-height: 200rpx; }
.feature-icon { font-size: 40rpx; }
.feature-title { display: block; font-size: 26rpx; font-weight: 500; color: #334155; margin-top: 16rpx; }
.feature-desc { display: block; font-size: 20rpx; color: #94a3b8; line-height: 1.5; margin-top: 8rpx; }
.preview-card { margin-top: 24rpx; background: #fff; border: 1rpx solid #e2e8f0; border-radius: 20rpx; padding: 24rpx 28rpx; }
.preview-head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 16rpx; }
.preview-title { font-size: 28rpx; font-weight: 600; color: #1e293b; }
.preview-tag { font-size: 20rpx; color: #2563eb; background: #eff6ff; padding: 6rpx 14rpx; border-radius: 999rpx; }
.preview-row { display: flex; justify-content: space-between; padding: 12rpx 0; border-top: 1rpx solid #f1f5f9; }
.preview-label { font-size: 24rpx; color: #64748b; }
.preview-value { font-size: 24rpx; color: #334155; }
.actions { margin-top: 40rpx; }
.btn-primary { width: 100%; padding: 26rpx 0; background: #2563EB; border-radius: 24rpx; text-align: center; }
.btn-primary text { color: #fff; font-size: 30rpx; font-weight: 500; }
.btn-secondary { width: 100%; padding: 26rpx 0; margin-top: 20rpx; background: #fff; border: 1rpx solid #cbd5e1; border-radius: 24rpx; text-align: center; }
.btn-secondary text { color: #334155; font-size: 30rpx; }
.foot-note { margin-top: 32rpx; text-align: center; font-size: 20rpx; color: #94a3b8; line-height: 1.6; }
</style>
