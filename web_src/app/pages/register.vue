<script setup lang="ts">
/**
 * 注册页
 * - 受全局配置 sys.allow_register 开关控制: 进入页面先查 /auth/register/status,
 *   未开放时展示关闭提示, 开放时展示注册表单。
 * - 密码与登录同通道: 取一次性 RSA 公钥加密后提交, 明文不出本机。
 * - 图形验证码与登录同机制 (sys.captcha_enable 开启时展示)。
 * - 注册成功不自动登录, 跳转登录页由用户自行登录 (完整走两步验证等流程)。
 * - 视觉与登录页同源: 左侧 AuthBrandPanel 品牌面板 + 右侧表单面板。
 */
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
import { User, Lock, EditPen, Right, Back, RefreshRight, OfficeBuilding, Histogram, CircleCheckFilled, Key } from '@element-plus/icons-vue'
import { JSEncrypt } from 'jsencrypt'
import { storeToRefs } from 'pinia'
import { useConfigStore } from '~/stores/config'
import { useAuthApi } from '~/composables/useApi'

definePageMeta({ layout: 'blank', title: '注册' })

const configStore = useConfigStore()
const { siteName, siteLogo, copyright } = storeToRefs(configStore)
const router = useRouter()
const api = useAuthApi()

/** RSA_CODE_KEY_INVALID 后端一次性密钥失效的错误码, 此时静默换新密钥重试一次 */
const RSA_CODE_KEY_INVALID = 50005

/* ---- 图形验证码 (sys.captcha_enable 开启时展示, 与登录页同机制) ---- */
const captchaEnabled = ref(false)
const captchaId = ref('')
const captchaImage = ref('')

/** 拉取验证码: 同时探测开关与取图, 每次调用换新图并清空已输入的答案 */
async function loadCaptcha() {
  try {
    const res = await api.captcha()
    captchaEnabled.value = !!res.captchaEnabled
    captchaId.value = res.captchaId || ''
    captchaImage.value = res.image || ''
  }
  catch {
    // 静默失败: 不展示验证码框, 提交侧后端仍会强校验
    captchaEnabled.value = false
    captchaId.value = ''
    captchaImage.value = ''
  }
  form.captchaCode = ''
}

/* ---- 注册开关 + 多租户 ---- */
const allowRegister = ref<boolean | null>(null) // null = 查询中
const multiTenant = ref(false)
const tenantCode = ref('')

onMounted(async () => {
  configStore.restore()
  loadCaptcha()
  try {
    const res = await api.registerStatus()
    allowRegister.value = !!res.allowRegister
    multiTenant.value = !!res.multiTenant
  }
  catch {
    // 查询失败按未开放处理 (提交侧后端仍会强校验开关)
    allowRegister.value = false
  }
})

/* ---- 表单 ---- */
const formRef = ref<FormInstance>()
const loading = ref(false)
const form = reactive({
  username: '',
  nickname: '',
  password: '',
  confirmPassword: '',
  captchaCode: '',
})

const rules: FormRules = {
  username: [
    { required: true, message: '请输入用户名', trigger: 'blur' },
    { min: 2, max: 32, message: '用户名长度 2-32 个字符', trigger: 'blur' },
  ],
  password: [
    { required: true, message: '请输入密码', trigger: 'blur' },
    { min: 6, max: 32, message: '密码长度 6-32 位', trigger: 'blur' },
  ],
  confirmPassword: [
    { required: true, message: '请再次输入密码', trigger: 'blur' },
    {
      validator: (_rule: any, value: string, callback: (e?: Error) => void) => {
        if (value !== form.password) callback(new Error('两次输入的密码不一致'))
        else callback()
      },
      trigger: 'blur',
    },
  ],
  captchaCode: [
    {
      validator: (_rule: any, value: string, callback: (e?: Error) => void) => {
        if (captchaEnabled.value && !value) callback(new Error('请输入验证码'))
        else callback()
      },
      trigger: 'blur',
    },
  ],
}

/** 取一次性公钥并加密密码, 返回密文与 keyId */
async function encryptPassword(plain: string) {
  const { keyId, publicKey } = await api.publicKey()
  const encryptor = new JSEncrypt()
  encryptor.setPublicKey(publicKey)
  const cipher = encryptor.encrypt(plain)
  if (!cipher) throw new Error('密码加密失败')
  return { keyId, cipher }
}

async function doRegister() {
  const { keyId, cipher } = await encryptPassword(form.password)
  return api.register(
    form.username, cipher, keyId,
    form.nickname || undefined,
    captchaId.value, form.captchaCode,
    multiTenant.value ? tenantCode.value.trim() : undefined,
  )
}

async function handleSubmit() {
  if (!formRef.value) return
  const valid = await formRef.value.validate().catch(() => false)
  if (!valid) return
  loading.value = true
  try {
    try {
      await doRegister()
    }
    catch (err: any) {
      // 一次性密钥过期/已用: 换新密钥重试一次, 仍失败则正常抛出。
      // 验证码开启时不自动重试 —— 后端校验顺序是验证码在解密之前,
      // 首次请求已把验证码一次性消费掉, 重试必然失败, 交给外层刷新后由用户重试
      if (err?.code !== RSA_CODE_KEY_INVALID || captchaEnabled.value) throw err
      await doRegister()
    }
    ElMessage.success('注册成功, 请登录')
    router.replace('/login')
  }
  catch {
    // 到达后端的注册尝试都已消费验证码 (无论失败原因), 换新图重新输入
    if (captchaEnabled.value) loadCaptcha()
  }
  finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="register-page">
    <!-- 品牌区: 与登录页共用的渐变品牌面板, 插画换为"注册三步" -->
    <AuthBrandPanel
      title="加入团队协作,\n从这里开始"
      desc="注册一个账号, 即刻体验 RBAC 权限、多标签页与代码生成带来的完整工作流"
    >
      <template #illustration>
        <div class="step-dash" aria-hidden="true">
          <div class="step-card">
            <div class="step-card-head">
              <span class="step-title">三步开启工作区</span>
              <span class="step-live"><i />引导</span>
            </div>
            <ul class="step-list">
              <li
                v-for="(s, i) in [
                  { t: '填写账号信息', d: '用户名与昵称, 半分钟即可完成' },
                  { t: '设置安全密码', d: 'RSA 加密传输, 明文不离开本机' },
                  { t: '登录开始使用', d: '菜单与权限按角色自动下发' },
                ]"
                :key="i"
                class="step-item"
                :style="{ '--i': i }"
              >
                <span class="step-no">{{ i + 1 }}</span>
                <div class="step-text">
                  <b>{{ s.t }}</b>
                  <span>{{ s.d }}</span>
                </div>
                <el-icon v-if="i < 2" class="step-arrow"><Right /></el-icon>
                <el-icon v-else class="step-done"><CircleCheckFilled /></el-icon>
              </li>
            </ul>
          </div>

          <!-- 悬浮安全提示卡: 与登录页 toast 卡同款白卡语言 -->
          <div class="mini-toast">
            <el-icon :size="22" class="mini-toast-icon"><Key /></el-icon>
            <div class="mini-toast-text">
              <b>全程加密传输</b>
              <span>一次性 RSA 公钥 · 单次有效</span>
            </div>
          </div>
        </div>
      </template>
    </AuthBrandPanel>

    <!-- 表单区: 与登录页同款的浅色面板 -->
    <main class="form-panel">
      <div class="form-box">
        <!-- 窄屏时品牌区隐藏, 在表单上方补一行品牌标识 -->
        <div class="form-brand">
          <div class="brand-badge">
            <img v-if="siteLogo" :src="siteLogo" class="brand-logo-img" alt="logo">
            <el-icon v-else :size="20" class="brand-logo-icon"><Histogram /></el-icon>
          </div>
          <span class="form-brand-name">{{ siteName }}</span>
        </div>

        <!-- 查询开关中 -->
        <div v-if="allowRegister === null" class="register-state" v-loading="true" />

        <!-- 未开放 -->
        <template v-else-if="!allowRegister">
          <h2 class="form-title">注册</h2>
          <el-result icon="info" title="注册功能未开放" sub-title="请联系管理员开通或直接登录">
            <template #extra>
              <el-button type="primary" :icon="Back" @click="router.replace('/login')">返回登录</el-button>
            </template>
          </el-result>
        </template>

        <!-- 开放: 注册表单 -->
        <template v-else>
          <h2 class="form-title">注册账号</h2>
          <p class="form-sub">创建一个新账号, 注册成功后即可登录</p>
          <el-form
            ref="formRef"
            :model="form"
            :rules="rules"
            label-position="top"
            @keyup.enter="handleSubmit"
          >
            <!-- 租户码 (多租户开启时展示; 注册受 sys.allow_register 租户覆盖值控制) -->
            <el-form-item v-if="multiTenant" label="租户标识 (注册到平台可留空)">
              <el-input v-model="tenantCode" size="large" placeholder="如 acme" :prefix-icon="OfficeBuilding" />
            </el-form-item>
            <el-form-item label="用户名" prop="username">
              <el-input v-model="form.username" size="large" placeholder="用户名" :prefix-icon="User" maxlength="32" />
            </el-form-item>
            <el-form-item label="昵称" prop="nickname">
              <el-input v-model="form.nickname" size="large" placeholder="昵称 (可选, 默认同用户名)" :prefix-icon="EditPen" maxlength="32" />
            </el-form-item>
            <el-form-item label="密码" prop="password">
              <el-input
                v-model="form.password"
                type="password"
                size="large"
                show-password
                placeholder="密码 (6-32 位)"
                :prefix-icon="Lock"
              />
            </el-form-item>
            <el-form-item label="确认密码" prop="confirmPassword">
              <el-input
                v-model="form.confirmPassword"
                type="password"
                size="large"
                show-password
                placeholder="再次输入密码"
                :prefix-icon="Lock"
              />
            </el-form-item>
            <!-- 图形验证码 (sys.captcha_enable 开启时展示), 点击图片换一张 -->
            <el-form-item v-if="captchaEnabled" label="验证码" prop="captchaCode">
              <div class="captcha-row">
                <el-input
                  v-model="form.captchaCode"
                  size="large"
                  maxlength="8"
                  placeholder="计算结果"
                  :prefix-icon="EditPen"
                />
                <img
                  v-if="captchaImage"
                  :src="captchaImage"
                  class="captcha-img"
                  alt="验证码, 点击刷新"
                  title="点击刷新"
                  @click="loadCaptcha"
                >
                <el-button
                  v-else
                  size="large"
                  class="captcha-refresh"
                  :icon="RefreshRight"
                  @click="loadCaptcha"
                />
              </div>
            </el-form-item>
            <el-button
              type="primary"
              size="large"
              :loading="loading"
              :icon="Right"
              class="register-btn"
              @click="handleSubmit"
            >
              注册
            </el-button>
            <div class="to-login">
              已有账号? <el-link type="primary" underline="never" @click="router.replace('/login')">去登录</el-link>
            </div>
          </el-form>
        </template>
      </div>

      <div v-if="copyright" class="form-copyright">{{ copyright }}</div>
    </main>
  </div>
</template>

<style scoped>
.register-page {
  display: grid;
  grid-template-columns: minmax(460px, 46%) 1fr;
  min-height: 100vh;
  background: #f6f8fc;
}

/* ---------- 品牌区自定义插画: 注册三步 ---------- */
.step-dash {
  position: relative;
  margin-top: 44px;
  width: 360px;
  max-width: 100%;
  /* 给右上悬浮卡留出溢出空间 */
  padding: 44px 36px 10px 0;
}
.step-card {
  border-radius: 14px;
  border: 1px solid rgba(255, 255, 255, 0.14);
  background: rgba(255, 255, 255, 0.1);
  backdrop-filter: blur(6px);
  padding: 18px 20px;
}
.step-card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 14px;
}
.step-title {
  font-size: 13px;
  font-weight: 600;
  color: rgba(255, 255, 255, 0.9);
}
.step-live {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: rgba(255, 255, 255, 0.85);
}
.step-live i {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: #a5d8ff;
  animation: live-pulse 2s ease-in-out infinite;
}
@keyframes live-pulse {
  0%, 100% { box-shadow: 0 0 0 0 rgba(165, 216, 255, 0.45); }
  50%      { box-shadow: 0 0 0 6px rgba(165, 216, 255, 0); }
}
.step-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.step-item {
  position: relative;
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 8px;
  border-radius: 10px;
  animation: step-in 0.5s cubic-bezier(0.22, 1.2, 0.36, 1) calc(0.35s + var(--i) * 180ms) both;
}
@keyframes step-in {
  from { opacity: 0; transform: translateX(-14px); }
  to   { opacity: 1; transform: translateX(0); }
}
.step-no {
  flex: none;
  width: 26px;
  height: 26px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 13px;
  font-weight: 700;
  color: #2f7ce0;
  background: #fff;
  box-shadow: 0 3px 8px rgba(5, 15, 35, 0.25);
}
.step-text {
  display: flex;
  flex-direction: column;
  line-height: 1.45;
  min-width: 0;
}
.step-text b {
  font-size: 13.5px;
  color: #fff;
}
.step-text span {
  font-size: 11.5px;
  color: rgba(255, 255, 255, 0.5);
}
.step-arrow {
  margin-left: auto;
  color: rgba(255, 255, 255, 0.45);
}
.step-done {
  margin-left: auto;
  font-size: 18px;
  color: #7ee2b0;
}

/* 悬浮安全提示卡: 白卡 + 主色钥匙, 微倾斜 */
.mini-toast {
  position: absolute;
  top: 0;
  right: 8px;
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 10px 14px 10px 10px;
  border-radius: 12px;
  background: #fff;
  color: #1f2d3d;
  box-shadow: 0 12px 28px rgba(5, 15, 35, 0.32);
  transform: rotate(2.5deg);
  animation: toast-in 0.55s cubic-bezier(0.22, 1.2, 0.36, 1) 1.1s both;
}
@keyframes toast-in {
  from { opacity: 0; transform: rotate(2.5deg) translateY(-12px) scale(0.9); }
  to   { opacity: 1; transform: rotate(2.5deg) translateY(0) scale(1); }
}
.mini-toast-icon {
  color: var(--el-color-primary);
}
.mini-toast-text {
  display: flex;
  flex-direction: column;
  line-height: 1.4;
}
.mini-toast-text b {
  font-size: 13px;
}
.mini-toast-text span {
  font-size: 11px;
  color: #8a94a6;
}

/* ---------- 表单面板 (与登录页同款) ---------- */
.form-panel {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 48px 24px 72px;
}
.form-box {
  width: 368px;
  max-width: 100%;
  animation: form-in 0.5s ease-out 0.15s both;
}
@keyframes form-in {
  from { opacity: 0; transform: translateY(18px); }
  to   { opacity: 1; transform: translateY(0); }
}

/* 窄屏备用品牌行 (宽屏隐藏); 徽章样式与 AuthBrandPanel 同源 */
.form-brand {
  display: none;
  align-items: center;
  gap: 10px;
  margin-bottom: 28px;
}
.brand-badge {
  width: 38px;
  height: 38px;
  flex-shrink: 0;
  border-radius: 11px;
  display: flex;
  align-items: center;
  justify-content: center;
  background: linear-gradient(135deg, #6fbaff, #2f7ce0);
  box-shadow: 0 6px 16px rgba(20, 60, 140, 0.35);
}
.brand-logo-icon {
  color: #fff;
}
.brand-logo-img {
  width: 24px;
  height: 24px;
  object-fit: contain;
  border-radius: 5px;
}
.form-brand-name {
  font-size: 16px;
  font-weight: 600;
  color: #1f2d3d;
}

.form-title {
  margin: 0;
  font-size: 28px;
  font-weight: 700;
  color: #16233c;
  letter-spacing: 0.5px;
}
.form-sub {
  margin: 10px 0 24px;
  font-size: 14px;
  color: #7a8699;
}

/* 输入框: 圆角 + 白底, 聚焦时青色光晕 */
.form-box :deep(.el-input__wrapper) {
  border-radius: 10px;
  background: #fff;
  transition: box-shadow 0.2s;
}
.form-box :deep(.el-input__wrapper.is-focus) {
  box-shadow:
    0 0 0 1px var(--el-color-primary) inset,
    0 0 0 4px color-mix(in srgb, var(--el-color-primary) 15%, transparent);
}
.form-box :deep(.el-form-item__label) {
  font-weight: 500;
  color: #3d4a5f;
}

/* 主按钮: 与登录页同款实心主色大按钮 */
.form-box :deep(.el-button.register-btn) {
  width: 100%;
  height: 46px;
  margin-top: 4px;
  font-size: 15px;
  letter-spacing: 2px;
  border: none;
  border-radius: 10px;
  background: var(--el-color-primary);
  box-shadow: 0 6px 16px color-mix(in srgb, var(--el-color-primary) 28%, transparent);
  transition: transform 0.15s, background-color 0.2s, box-shadow 0.2s;
}
.form-box :deep(.el-button.register-btn:hover:not(.is-disabled):not(.is-loading)) {
  background: var(--el-color-primary-dark-2);
  box-shadow: 0 8px 20px color-mix(in srgb, var(--el-color-primary) 36%, transparent);
  transform: translateY(-1px);
}
.form-box :deep(.el-button.register-btn:active:not(.is-disabled):not(.is-loading)) {
  background: color-mix(in srgb, var(--el-color-primary) 70%, #000);
  transform: translateY(0);
  box-shadow: 0 4px 12px color-mix(in srgb, var(--el-color-primary) 24%, transparent);
}
/* hover 时按钮箭头右滑 */
.form-box :deep(.el-button.register-btn .el-icon) {
  transition: transform 0.2s;
}
.form-box :deep(.el-button.register-btn:hover:not(.is-disabled):not(.is-loading) .el-icon) {
  transform: translateX(3px);
}

.register-state {
  min-height: 240px;
}

.to-login {
  margin-top: 14px;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  font-size: 13px;
  color: #909399;
}

/* 验证码行: 输入框 + 图片, 图片与输入框等高圆角, 点击刷新 */
.captcha-row {
  display: flex;
  gap: 10px;
  width: 100%;
  align-items: center;
}
.captcha-row .el-input {
  flex: 1;
}
.captcha-img {
  height: 40px;
  width: 128px;
  flex-shrink: 0;
  border-radius: 10px;
  border: 1px solid var(--el-border-color);
  cursor: pointer;
  user-select: none;
  object-fit: cover;
}
.captcha-refresh {
  width: 128px;
  flex-shrink: 0;
  height: 40px;
  border-radius: 10px;
}

.form-copyright {
  position: absolute;
  bottom: 22px;
  left: 0;
  right: 0;
  text-align: center;
  font-size: 12px;
  color: #98a3b5;
  /* 宽屏由品牌面板底部展示版权, 此处只作窄屏兜底 */
  display: none;
}

/* ---------- 矮视口: 压缩插画, 与品牌面板组件同节奏 ---------- */
@media (max-height: 760px) {
  .step-dash {
    margin-top: 26px;
    padding-top: 38px;
  }
}
@media (max-height: 600px) {
  .step-dash {
    display: none;
  }
}

/* ---------- 窄屏: 收掉品牌面板 (组件内自闭合), 表单居中 ---------- */
@media (max-width: 960px) {
  .register-page {
    grid-template-columns: 1fr;
  }
  .form-brand {
    display: flex;
  }
  .form-brand .brand-badge {
    box-shadow: 0 4px 12px color-mix(in srgb, var(--el-color-primary) 25%, transparent);
  }
  .form-copyright {
    display: block;
  }
}

/* 无障碍: 用户偏好减少动效时关闭全部装饰动画 */
@media (prefers-reduced-motion: reduce) {
  .form-box,
  .step-item,
  .mini-toast,
  .step-live i {
    animation: none;
  }
  .mini-toast {
    transform: rotate(2.5deg);
  }
}
</style>
