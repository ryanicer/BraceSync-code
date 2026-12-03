<template>
  <view class="page">
    <view class="doc">
      <view class="doc-title">矫智通隐私政策</view>
      <view class="doc-meta">更新日期：2026 年 12 月 3 日</view>

      <view class="section">
        <view class="section-title">一、导言与适用范围</view>
        <view class="p">
          本政策说明「矫智通」患者端小程序（以下简称"本小程序"）如何收集、使用、存储、共享和保护你的个人信息，以及你享有的权利。本小程序面向矫形支具佩戴患者的家庭提供康复数据服务，我们深知个人信息（尤其是儿童个人信息）的重要性，将按照法律法规与最小必要原则处理。
        </view>
      </view>

      <view class="section">
        <view class="section-title">二、我们收集的信息</view>
        <view class="p">
          1. 手机号码：在你主动点击授权并按微信流程同意后，通过微信手机号能力获取，仅用于与就诊机构预留号码进行档案匹配及必要的就诊联系。
        </view>
        <view class="p">
          2. 微信登录标识（OpenID）：用于识别你的登录状态并绑定就诊档案。
        </view>
        <view class="p">
          3. 康复与设备数据：监测设备采集的佩戴时长、压力值等数据，用于向你与就诊医护人员展示康复进展。
        </view>
        <view class="p">
          4. 使用日志：如页面报错、设备连接异常等运行日志（不含手机号明文），用于故障排查与服务改进。
        </view>
      </view>

      <view class="section">
        <view class="section-title">三、收集与使用目的</view>
        <view class="p">
          上述信息仅用于：完成登录与档案匹配、展示康复数据、发送复查与佩戴提醒、支持你与就诊医护的沟通、保障服务安全与故障排查。我们不会将你的个人信息用于与本服务无关的营销用途。
        </view>
      </view>

      <view class="section">
        <view class="section-title">四、存储与保护</view>
        <view class="p">
          你的手机号在服务端以加密方式存储（AES-256-GCM），并采用不可逆哈希（SHA-256）做查重与匹配，不保存明文号码明文日志。我们通过访问控制、传输加密等措施保护你的信息安全。信息存储于中华人民共和国境内。
        </view>
      </view>

      <view class="section">
        <view class="section-title">五、共享、转让与公开披露</view>
        <view class="p">
          我们不会向任何第三方出售你的个人信息。仅在以下情形共享：向你就诊的医疗机构内为你服务的医生、技师展示必要的康复信息；依据法律法规或有权机关要求；取得你的单独同意。转让与公开披露将依法进行并另行告知。
        </view>
      </view>

      <view class="section">
        <view class="section-title">六、你的权利</view>
        <view class="p">
          你有权查阅、复制、更正、删除你的个人信息，撤回手机号等授权同意，或注销账号。你可以在微信「设置-隐私」中管理授权，也可以通过小程序内「联系我们」或就诊机构工作人员向我们提出请求，我们将在核验身份后依法处理。
        </view>
      </view>

      <view class="section">
        <view class="section-title">七、儿童个人信息保护（监护人授权条款）</view>
        <view class="p">
          1. 本小程序的服务对象为矫形支具佩戴的儿童患者，儿童个人信息属于敏感个人信息。不满十四周岁的未成年人使用本小程序，必须由其父母或其他监护人阅读并同意本政策，并由监护人代为操作手机号授权与档案绑定。
        </view>
        <view class="p">
          2. 我们遵照《儿童个人信息网络保护规定》等法律法规处理儿童个人信息：仅在实现本政策所述目的所必需的最小范围内收集与使用；采取加密存储与严格访问控制；不用于营销推送；不向无关第三方提供。
        </view>
        <view class="p">
          3. 监护人可随时查阅、更正、删除儿童个人信息，或撤回同意。撤回后我们将停止相应处理，但不影响撤回前基于同意已进行的处理。
        </view>
        <view class="p">
          4. 如发现未经监护人同意收集了儿童个人信息，我们将及时删除；监护人可通过「联系我们」或就诊机构工作人员告知我们。
        </view>
      </view>

      <view class="section">
        <view class="section-title">八、第三方能力说明</view>
        <view class="p">
          微信登录与手机号授权由微信（腾讯）提供，其在授权过程中对信息的处理适用微信相关隐私规则。我们仅在获得授权结果后接收必要的手机号信息。
        </view>
      </view>

      <view class="section">
        <view class="section-title">九、政策更新与生效</view>
        <view class="p">
          本政策可能随法律法规或服务变化更新，更新后将在小程序内公示；涉及处理目的、方式等重大变更时，将以显著方式提示并重新征得你的同意（涉及儿童的将重新征得监护人同意）。
        </view>
      </view>

      <view class="section">
        <view class="section-title">十、联系我们</view>
        <view class="p">
          如对本政策或个人信息处理有任何疑问、意见或投诉，可通过小程序内「联系我们」或就诊机构工作人员与我们联系，我们将在 15 个工作日内答复。
        </view>
      </view>
    </view>
  </view>
</template>

<script setup lang="ts">
</script>

<style scoped>
.page { min-height: 100%; background: #fff; }
.doc { padding: 40rpx 48rpx 96rpx; }
.doc-title { font-size: 40rpx; font-weight: 600; color: #1e293b; text-align: center; margin-bottom: 16rpx; }
.doc-meta { font-size: 22rpx; color: #94a3b8; text-align: center; margin-bottom: 48rpx; }
.section { margin-bottom: 40rpx; }
.section-title { font-size: 30rpx; font-weight: 600; color: #1e293b; margin-bottom: 16rpx; }
.p { font-size: 26rpx; color: #475569; line-height: 1.8; margin-bottom: 12rpx; text-align: justify; }
</style>
