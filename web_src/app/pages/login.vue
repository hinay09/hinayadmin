<script setup lang="ts">
/**
 * 登录页
 * - 第一步: 账号 (用户名或手机号) + 密码 (RSA 加密传输) + 图形验证码 (sys.captcha_enable 开启时)
 * - 第二步: 开启了两步验证 (TOTP) 的用户, 输入验证器 App 的 6 位动态码
 */
import { ref, reactive, computed, onMounted } from 'vue'
import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
import { User, Lock, Histogram, Right, Back, Iphone, CircleCheckFilled, CircleCloseFilled, OfficeBuilding, RefreshRight } from '@element-plus/icons-vue'
import { JSEncrypt } from 'jsencrypt'
import { storeToRefs } from 'pinia'
import { useUserStore, safeRedirect } from '~/stores/user'
import { useConfigStore } from '~/stores/config'
import { useAuthApi } from '~/composables/useApi'

definePageMeta({ layout: 'blank', title: '登录' })

const userStore = useUserStore()
const configStore = useConfigStore()
const { siteName, siteLogo, copyright } = storeToRefs(configStore)
const route = useRoute()
const router = useRouter()
const api = useAuthApi()

// 配置接口需登录后才能访问, 登录页读本地缓存展示(上次登录时写入), 无缓存回退默认值
// 注册入口由公开接口 /auth/register/status 实时决定 (sys.allow_register 开关);
// multiTenant 标志随同一公开口下发 —— 登录页据此渲染租户码输入 (docs/multi-tenant.md §8.4)
const allowRegister = ref(false)
const multiTenant = ref(false)
const tenantForm = reactive({ code: '' })
const tenantHint = ref<{ found: boolean, enabled: boolean, name: string } | null>(null)
let tenantHintTimer: ReturnType<typeof setTimeout> | null = null

/** 租户码提示条: 防抖调公开接口 /auth/tenant/info, 仅展示租户显示名 (§4.3) */
function lookupTenant() {
  const code = tenantForm.code.trim()
  tenantHint.value = null
  if (!multiTenant.value || !code) return
  api.tenantInfo(code)
    .then(res => (tenantHint.value = { found: !!res.found, enabled: !!res.enabled, name: res.name || '' }))
    .catch(() => {})
}
function onTenantCodeInput() {
  if (tenantHintTimer) clearTimeout(tenantHintTimer)
  tenantHintTimer = setTimeout(lookupTenant, 400)
}

onMounted(() => {
  configStore.restore()
  loadCaptcha()
  api.registerStatus()
    .then((res) => {
      allowRegister.value = !!res.allowRegister
      multiTenant.value = !!res.multiTenant
    })
    .catch(() => (allowRegister.value = false))
})

/* ---- 图形验证码 (sys.captcha_enable 开启时展示) ---- */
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

const formRef = ref<FormInstance>()
const totpFormRef = ref<FormInstance>()
const loading = ref(false)
// 安全: 不预填默认凭据; 默认账号提示仅存在于开发构建
const showDefaultHint = import.meta.dev
const form = reactive({
  username: '',
  password: '',
  captchaCode: '',
})
const rules: FormRules = {
  username: [{ required: true, message: '请输入账号', trigger: 'blur' }],
  password: [{ required: true, message: '请输入密码', trigger: 'blur' }],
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

/* ---- 两步验证 (TOTP) 第二步 ---- */
const step = ref<'password' | 'totp'>('password')
const totpTicket = ref('')
const totpForm = reactive({ code: '' })
const totpRules: FormRules = {
  code: [
    { required: true, message: '请输入动态验证码', trigger: 'blur' },
    { pattern: /^\d{6}$/, message: '动态验证码为 6 位数字', trigger: 'blur' },
  ],
}

/* ---- 忘记密码 (短信验证码找回, 两步弹窗) ---- */
const forgotVisible = ref(false)
const forgotLoading = ref(false)
const forgotSent = ref(false)
const forgotCountdown = ref(0)
const forgotRef = ref<FormInstance>()
const forgotForm = reactive({ account: '', captchaCode: '', code: '', password: '' })
// 找回密码弹窗独立取图 (与登录表单的验证码同一开关 sys.captcha_enable,
// 但答案均一次性消费, 登录/发码各用各的)
const forgotCaptchaId = ref('')
const forgotCaptchaImage = ref('')

/** 拉取找回密码弹窗的验证码图 (不影响登录表单已加载的那张) */
async function loadForgotCaptcha() {
  forgotCaptchaId.value = ''
  forgotCaptchaImage.value = ''
  forgotForm.captchaCode = ''
  if (!captchaEnabled.value) return
  try {
    const res = await api.captcha()
    forgotCaptchaId.value = res.captchaId || ''
    forgotCaptchaImage.value = res.image || ''
  }
  catch {
    // 静默失败: 提交侧后端仍会强校验, 弹窗内保留手动刷新按钮
  }
}

const forgotRules = computed<FormRules>(() => ({
  account: [{ required: true, message: '请输入账号', trigger: 'blur' }],
  ...(captchaEnabled.value
    ? {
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
    : {}),
  ...(forgotSent.value
    ? {
        code: [
          { required: true, message: '请输入短信验证码', trigger: 'blur' },
          { pattern: /^\d{6}$/, message: '验证码为 6 位数字', trigger: 'blur' },
        ],
        password: [
          { required: true, message: '请输入新密码', trigger: 'blur' },
          { min: 6, max: 32, message: '密码长度 6-32', trigger: 'blur' },
        ],
      }
    : {}),
}))
let forgotTimer: ReturnType<typeof setInterval> | null = null

function openForgot() {
  // 预填当前输入的账号, 减少一次输入
  forgotForm.account = form.username || ''
  forgotForm.code = ''
  forgotForm.password = ''
  forgotSent.value = false
  forgotVisible.value = true
  loadForgotCaptcha()
}

function closeForgot() {
  forgotVisible.value = false
  if (forgotTimer) {
    clearInterval(forgotTimer)
    forgotTimer = null
  }
  forgotCountdown.value = 0
}

/** 回到第一步 (换账号重发), 保留倒计时计时器避免立刻可重发 */
function backForgot() {
  forgotSent.value = false
  forgotForm.code = ''
  forgotForm.password = ''
  // 上一次发码已消费掉弹窗验证码, 重发前换新图
  loadForgotCaptcha()
}

function startCountdown() {
  forgotCountdown.value = 60
  if (forgotTimer) clearInterval(forgotTimer)
  forgotTimer = setInterval(() => {
    forgotCountdown.value--
    if (forgotCountdown.value <= 0 && forgotTimer) {
      clearInterval(forgotTimer)
      forgotTimer = null
    }
  }, 1000)
}

async function handleForgotSend() {
  if (!forgotRef.value) return
  const valid = await forgotRef.value
    .validateField(captchaEnabled.value ? ['account', 'captchaCode'] : ['account'])
    .catch(() => false)
  if (!valid) return
  forgotLoading.value = true
  try {
    const tenantCode = multiTenant.value ? tenantForm.code.trim() : undefined
    await api.forgotSendCode(
      forgotForm.account.trim(),
      tenantCode,
      forgotCaptchaId.value,
      forgotForm.captchaCode.trim(),
    )
    // 防枚举口径: 后端不区分账号是否存在/是否绑定手机, 也不回显手机号, 前端统一提示
    ElMessage.success('若该账号存在且已绑定手机号, 验证码已发送')
    forgotSent.value = true
    startCountdown()
    // 本次发码已消费验证码, 预取新图供"重新发送"
    loadForgotCaptcha()
  }
  catch {
    // 失败 (含验证码错误) 后验证码已消费, 换新图重试
    loadForgotCaptcha()
  }
  finally {
    forgotLoading.value = false
  }
}

async function handleForgotReset() {
  if (!forgotRef.value) return
  const valid = await forgotRef.value.validate().catch(() => false)
  if (!valid) return
  forgotLoading.value = true
  try {
    // 新密码与登录同款: 一次性公钥 RSA 加密
    const { keyId, cipher } = await encryptPassword(forgotForm.password)
    const tenantCode = multiTenant.value ? tenantForm.code.trim() : undefined
    await api.forgotReset({
      account: forgotForm.account.trim(),
      code: forgotForm.code.trim(),
      keyId,
      password: cipher,
      tenantCode,
    })
    ElMessage.success('密码已重置, 请使用新密码登录')
    closeForgot()
    form.password = ''
  }
  finally {
    forgotLoading.value = false
  }
}

/** TOTP_TICKET_INVALID 后端票据失效错误码: 回到第一步重新走密码登录 */
const TOTP_CODE_TICKET_INVALID = 50021

/** RSA_CODE_KEY_INVALID 后端一次性密钥失效的错误码, 此时静默换新密钥重试一次 */
const RSA_CODE_KEY_INVALID = 50005

/** 取一次性公钥并加密密码, 返回密文与 keyId */
async function encryptPassword(plain: string) {
  const { keyId, publicKey } = await api.publicKey()
  const encryptor = new JSEncrypt()
  encryptor.setPublicKey(publicKey)
  const cipher = encryptor.encrypt(plain)
  if (!cipher) throw new Error('密码加密失败')
  return { keyId, cipher }
}

async function doLogin() {
  const { keyId, cipher } = await encryptPassword(form.password)
  const tenantCode = multiTenant.value ? tenantForm.code.trim() : undefined
  return api.login(form.username, cipher, keyId, captchaId.value, form.captchaCode, tenantCode)
}

/** 登录收尾: 存 token / 用户信息 / 菜单并跳转 */
async function finishLogin(token: string, expireAt: number, userInfo: any) {
  userStore.setToken(token, expireAt)
  userStore.setUserInfo(userInfo)
  // 拉取菜单
  const menusRes = await api.menus()
  userStore.setMenus(menusRes.menus, menusRes.permissions)
  ElMessage.success('登录成功')
  // 开放跳转防护: 仅允许站内路径
  router.replace(safeRedirect(route.query.redirect as string))
}

async function handleSubmit() {
  if (!formRef.value) return
  const valid = await formRef.value.validate().catch(() => false)
  if (!valid) return
  loading.value = true
  try {
    let res
    try {
      res = await doLogin()
    }
    catch (err: any) {
      // 一次性密钥过期/已用: 换新密钥重试一次, 仍失败则正常抛出。
      // 验证码开启时不自动重试 —— 后端校验顺序是验证码在解密之前,
      // 首次请求已把验证码一次性消费掉, 重试必然失败, 交给外层刷新后由用户重试
      if (err?.code !== RSA_CODE_KEY_INVALID || captchaEnabled.value) throw err
      res = await doLogin()
    }
    // 开启两步验证: 不发 token, 携带票据进入动态码输入步骤
    if (res.need2fa && res.ticket) {
      totpTicket.value = res.ticket
      totpForm.code = ''
      step.value = 'totp'
      return
    }
    // 未开启两步验证的常规路径; 异常响应缺 token 时兜底报错, 不写坏会话 store
    if (!res.token || !res.userInfo) {
      ElMessage.error('登录响应异常, 请重试')
      return
    }
    await finishLogin(res.token, res.expireAt!, res.userInfo)
  }
  catch {
    // 到达后端的登录尝试都已消费验证码 (无论失败原因), 换新图重新输入
    if (captchaEnabled.value) loadCaptcha()
  }
  finally {
    loading.value = false
  }
}

/** 两步验证第二步: 票据 + 动态码换 token */
async function handleTotpSubmit() {
  if (!totpFormRef.value) return
  const valid = await totpFormRef.value.validate().catch(() => false)
  if (!valid) return
  loading.value = true
  try {
    const res = await api.loginTotp(totpTicket.value, totpForm.code)
    await finishLogin(res.token, res.expireAt, res.userInfo)
  }
  catch (err: any) {
    // 票据过期/失败次数超限: 回到密码登录重新走两步
    if (err?.code === TOTP_CODE_TICKET_INVALID) {
      totpTicket.value = ''
      step.value = 'password'
    }
  }
  finally {
    loading.value = false
  }
}

/** 返回密码登录第一步 (验证码已在第一步提交时消费, 换新图) */
function backToPassword() {
  totpTicket.value = ''
  totpForm.code = ''
  step.value = 'password'
  loadCaptcha()
}
</script>

<template>
  <div class="login-page">
    <!-- 品牌区: 与注册页共用的渐变品牌面板 (组件含插画/滚动带/版权行) -->
    <AuthBrandPanel />

    <!-- 表单区: 浅色面板, 表单直接落地不套卡片 -->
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

        <!-- 第一步: 账号密码 -->
        <template v-if="step === 'password'">
          <h2 class="form-title">登录</h2>
          <p class="form-sub">欢迎回来, 请登录你的账号</p>
          <el-form
            ref="formRef"
            :model="form"
            :rules="rules"
            label-position="top"
            @keyup.enter="handleSubmit"
          >
            <!-- 租户码 (多租户开启时展示; 默认平台租户可留空) —— docs/multi-tenant.md §4.3 -->
            <el-form-item v-if="multiTenant" label="租户标识 (平台账号可留空)">
              <el-input
                v-model="tenantForm.code"
                size="large"
                placeholder="如 acme"
                :prefix-icon="OfficeBuilding"
                @input="onTenantCodeInput"
              />
              <div v-if="tenantHint" class="tenant-hint">
                <template v-if="tenantHint.found && tenantHint.enabled">
                  <el-icon color="var(--el-color-success)"><CircleCheckFilled /></el-icon>
                  <span>{{ tenantHint.name }}</span>
                </template>
                <template v-else-if="tenantHint.found && !tenantHint.enabled">
                  <el-icon color="var(--el-color-warning)"><CircleCloseFilled /></el-icon>
                  <span>{{ tenantHint.name }} (服务已停用)</span>
                </template>
                <template v-else>
                  <el-icon color="var(--el-color-danger)"><CircleCloseFilled /></el-icon>
                  <span>租户标识无效</span>
                </template>
              </div>
            </el-form-item>
            <el-form-item label="账号" prop="username">
              <el-input v-model="form.username" size="large" placeholder="用户名 / 手机号" :prefix-icon="User" />
            </el-form-item>
            <el-form-item label="密码" prop="password">
              <el-input
                v-model="form.password"
                type="password"
                size="large"
                show-password
                placeholder="密码"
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
                  :prefix-icon="Histogram"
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
              class="login-btn"
              @click="handleSubmit"
            >
              登录
            </el-button>
            <!-- 开放注册时展示注册入口 (sys.allow_register) -->
            <div v-if="allowRegister" class="register-entry">
              <span>还没有账号?</span>
              <el-link type="primary" underline="never" @click="router.push('/register')">注册账号</el-link>
            </div>
            <div class="register-entry">
              <el-link type="primary" underline="never" @click="openForgot">忘记密码?</el-link>
            </div>
          </el-form>
          <!-- 默认凭据提示仅在开发构建渲染, 生产构建(import.meta.dev=false)不输出 -->
          <div v-if="showDefaultHint" class="tips">默认账号: admin / 123456 (仅开发环境)</div>
        </template>

        <!-- 第二步: 两步验证动态码 -->
        <template v-else>
          <h2 class="form-title">两步验证</h2>
          <p class="form-sub">打开验证器 App, 输入 6 位动态码</p>
          <el-form
            ref="totpFormRef"
            :model="totpForm"
            :rules="totpRules"
            label-position="top"
            @keyup.enter="handleTotpSubmit"
          >
            <el-form-item prop="code">
              <el-input
                v-model="totpForm.code"
                size="large"
                maxlength="6"
                inputmode="numeric"
                autocomplete="one-time-code"
                placeholder="6 位动态验证码"
                :prefix-icon="Iphone"
                class="totp-code-input"
              />
            </el-form-item>
            <el-button
              type="primary"
              size="large"
              :loading="loading"
              :icon="Right"
              class="login-btn"
              @click="handleTotpSubmit"
            >
              验证并登录
            </el-button>
            <el-button
              size="large"
              :icon="Back"
              class="login-btn login-btn-plain"
              @click="backToPassword"
            >
              返回重新登录
            </el-button>
          </el-form>
          <div class="tips">动态码每 30 秒刷新一次, 与服务器时间偏差过大时会校验失败</div>
        </template>
      </div>

      <div v-if="copyright" class="form-copyright">{{ copyright }}</div>
    </main>

    <!-- 忘记密码 (短信验证码找回): 账号 → 验证码 + 新密码, 与登录同款 RSA 加密 -->
    <el-dialog
      v-model="forgotVisible"
      title="找回密码"
      width="420px"
      :close-on-click-modal="false"
      @closed="closeForgot"
    >
      <el-alert
        v-if="forgotSent"
        type="info"
        :closable="false"
        show-icon
        title="若该账号存在且已绑定手机号, 验证码已发送, 请查收短信"
        style="margin-bottom:14px"
      />
      <el-form
        ref="forgotRef"
        :model="forgotForm"
        :rules="forgotRules"
        label-width="0"
        @submit.prevent
      >
        <el-form-item prop="account">
          <el-input
            v-model="forgotForm.account"
            placeholder="用户名或手机号"
            :disabled="forgotSent"
            size="large"
            @keyup.enter="forgotSent ? handleForgotReset() : handleForgotSend()"
          />
        </el-form-item>
        <!-- 图形验证码 (sys.captcha_enable 开启时展示): 首次发码与"重新发送"都需要, 恒展示 -->
        <el-form-item v-if="captchaEnabled" prop="captchaCode">
          <div class="captcha-row">
            <el-input
              v-model="forgotForm.captchaCode"
              size="large"
              maxlength="8"
              placeholder="计算结果"
              :prefix-icon="Histogram"
            />
            <img
              v-if="forgotCaptchaImage"
              :src="forgotCaptchaImage"
              class="captcha-img"
              alt="验证码, 点击刷新"
              title="点击刷新"
              @click="loadForgotCaptcha"
            >
            <el-button
              v-else
              size="large"
              class="captcha-refresh"
              :icon="RefreshRight"
              @click="loadForgotCaptcha"
            />
          </div>
        </el-form-item>
        <template v-if="forgotSent">
          <el-form-item prop="code">
            <div class="forgot-code-row">
              <el-input
                v-model="forgotForm.code"
                placeholder="短信验证码"
                maxlength="6"
                size="large"
              />
              <el-button
                :disabled="forgotCountdown > 0"
                :loading="forgotLoading && !forgotForm.code"
                @click="handleForgotSend"
              >
                {{ forgotCountdown > 0 ? `${forgotCountdown}s` : '重新发送' }}
              </el-button>
            </div>
          </el-form-item>
          <el-form-item prop="password">
            <el-input
              v-model="forgotForm.password"
              type="password"
              show-password
              placeholder="新密码 (6-32 位)"
              size="large"
              @keyup.enter="handleForgotReset"
            />
          </el-form-item>
        </template>
      </el-form>
      <template #footer>
        <el-button @click="forgotSent ? backForgot() : closeForgot()">{{ forgotSent ? '上一步' : '取消' }}</el-button>
        <el-button
          v-if="!forgotSent"
          type="primary"
          :loading="forgotLoading"
          @click="handleForgotSend"
        >
          发送验证码
        </el-button>
        <el-button
          v-else
          type="primary"
          :loading="forgotLoading"
          @click="handleForgotReset"
        >
          重置密码
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.login-page {
  display: grid;
  grid-template-columns: minmax(460px, 46%) 1fr;
  min-height: 100vh;
  background: #f6f8fc;
}

/* ---------- 表单面板 ---------- */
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
  margin: 10px 0 30px;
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

/* 主按钮: 实心主色, hover 加深而非提亮, 去掉渐变 */
.form-box :deep(.el-button.login-btn) {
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
.form-box :deep(.el-button.login-btn:hover:not(.is-disabled):not(.is-loading)) {
  background: var(--el-color-primary-dark-2);
  box-shadow: 0 8px 20px color-mix(in srgb, var(--el-color-primary) 36%, transparent);
  transform: translateY(-1px);
}
.form-box :deep(.el-button.login-btn:active:not(.is-disabled):not(.is-loading)) {
  background: color-mix(in srgb, var(--el-color-primary) 70%, #000);
  transform: translateY(0);
  box-shadow: 0 4px 12px color-mix(in srgb, var(--el-color-primary) 24%, transparent);
}
/* hover 时按钮箭头右滑 */
.form-box :deep(.el-button.login-btn .el-icon) {
  transition: transform 0.2s;
}
.form-box :deep(.el-button.login-btn:hover:not(.is-disabled):not(.is-loading) .el-icon) {
  transform: translateX(3px);
}
/* 次按钮 (返回重新登录): 描边风格 */
.form-box :deep(.el-button.login-btn-plain) {
  margin-top: 10px;
  margin-left: 0;
  height: 44px;
  font-size: 14px;
  border-radius: 10px;
  background: transparent;
  border: 1px solid var(--el-border-color);
  box-shadow: none;
}
.form-box :deep(.el-button.login-btn-plain:hover) {
  color: var(--el-color-primary);
  border-color: var(--el-color-primary);
  background: var(--el-color-primary-light-9);
}

.totp-code-input :deep(input) {
  letter-spacing: 8px;
  font-size: 20px;
  text-align: center;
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
.tips {
  margin-top: 16px;
  font-size: 12px;
  color: #909399;
  text-align: center;
}

/* 忘记密码弹窗: 验证码输入与发送按钮同行 */
.forgot-code-row {
  display: flex;
  gap: 8px;
  width: 100%;
}

.forgot-code-row .el-input {
  flex: 1;
}

/* 注册入口: 开放注册(sys.allow_register)时展示在登录按钮下 */
.register-entry {
  margin-top: 14px;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  font-size: 13px;
  color: #909399;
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

/* ---------- 窄屏: 收掉品牌面板 (组件内自闭合), 表单居中 ---------- */
@media (max-width: 960px) {
  .login-page {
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

/* 无障碍: 用户偏好减少动效时关闭页面入场动画 (品牌面板装饰动效在组件内处理) */
@media (prefers-reduced-motion: reduce) {
  .form-box {
    animation: none;
  }
}
</style>
<style scoped>
/* 租户码提示条: 仅展示租户显示名 (公开接口限流防枚举) */
.tenant-hint {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-top: 4px;
  font-size: 12px;
  line-height: 1.4;
  color: var(--el-text-color-secondary);
}
</style>
