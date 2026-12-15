/**
 * 用户会话 store: token / userInfo / 菜单 / 权限标识
 *
 * token 持久化在 cookie(而非 localStorage): cookie 在 SSR 阶段可读,
 * 刷新页面时服务端路由守卫即可识别登录态, 避免先跳 /login 再弹回的闪跳。
 * cookie 由前端 JS 读写(非 HttpOnly), 仍需配合 Authorization 头使用,
 * API 侧不认 cookie 鉴权, 因此不引入 CSRF 面。
 */
import { defineStore } from 'pinia'
import { useTagsStore } from './tags'

export interface LoginUser {
  userId: number
  username: string
  nickname: string
  avatar: string
  email?: string
  phone?: string
  /** 所在地区 (个人资料, 存中文名称) */
  province?: string
  city?: string
  district?: string
  roles: string[]
  /** 角色显示名 (与 roles 一一对应, 后端从 sys_role.name 解析) */
  roleNames?: string[]
  /** 是否超管 (后端按内置角色ID判定 = 平台超管, 与角色code解耦) */
  isAdmin?: boolean
  // ---- 多租户 (docs/multi-tenant.md §8.1) ----
  tenantId?: number
  tenantCode?: string
  tenantName?: string
  /** 平台超管 (跨租户/租户管理/gencode/monitor) */
  isPlatformAdmin?: boolean
  /** 租户管理员 (本租户围栏内的"圈养版超管") */
  isTenantAdmin?: boolean
  /** 平台超管代运维切换的目标租户 (null=未切换) */
  switchTenant?: { id: number, code: string, name: string } | null
  lastLoginAt?: string | null
  lastLoginIp?: string
  mustChangePwd?: boolean
  /** TOTP 两步验证是否已开启 */
  twoFaEnabled?: boolean
}

export interface MenuNode {
  id: number
  parentId: number
  name: string
  type: number
  path: string
  component: string
  icon: string
  permission: string
  children?: MenuNode[]
}

const TOKEN_COOKIE = 'hinay_token'
const EXPIRE_COOKIE = 'hinay_token_expire'

/** 站内安全跳转: 仅允许以单个 / 开头的路径, 拒绝 //host、/\host 与外部 URL */
export function safeRedirect(raw: string | undefined | null): string {
  if (raw && raw.startsWith('/') && !raw.startsWith('//') && !raw.startsWith('/\\')) {
    return raw
  }
  return '/'
}

export const useUserStore = defineStore('user', {
  state: () => ({
    token: '' as string,
    expireAt: 0 as number,
    userInfo: null as LoginUser | null,
    mustChangePwd: false as boolean,
    menus: [] as MenuNode[],
    permissions: [] as string[],
    menusLoaded: false,
    /** 平台超管代运维切换的目标租户 ID (0=平台租户/未切换)。
     * 只存 Pinia 内存、不落任何持久化 (docs/multi-tenant.md §8.3 评审四):
     * 多标签页 JS 上下文天然隔离, 刷新即回平台租户 —— 零串页风险。 */
    actTenantId: 0 as number,
  }),

  getters: {
    isLogin: (s) => !!s.token,
    roles: (s) => s.userInfo?.roles ?? [],
    // 后端 userInfo.isAdmin 按内置角色ID判定, 前端不再依赖角色code字符串
    isAdmin: (s) => s.userInfo?.isAdmin ?? false,
    isPlatformAdmin: (s) => s.userInfo?.isPlatformAdmin ?? false,
    isTenantAdmin: (s) => s.userInfo?.isTenantAdmin ?? false,
    tenantSwitchActive: (s) => s.actTenantId > 0,
  },

  actions: {
    setToken(token: string, expireAt?: number) {
      this.token = token
      if (expireAt) this.expireAt = expireAt
      // 每次写入时计算 maxAge, 让 cookie 与 token 有效期同步过期;
      // https 部署下加 Secure, 明文链路不携带会话凭据
      const opts: Record<string, any> = { path: '/', sameSite: 'lax' }
      if (import.meta.client && location.protocol === 'https:') opts.secure = true
      if (this.expireAt) {
        const maxAge = this.expireAt - Math.floor(Date.now() / 1000)
        if (maxAge > 0) opts.maxAge = maxAge
      }
      const tokenCookie = useCookie<string | null>(TOKEN_COOKIE, opts)
      const expireCookie = useCookie<string | null>(EXPIRE_COOKIE, opts)
      if (token) {
        tokenCookie.value = token
        if (this.expireAt) expireCookie.value = String(this.expireAt)
      }
      else {
        tokenCookie.value = null
        expireCookie.value = null
        this.expireAt = 0
      }
    },

    restore() {
      if (this.token) return
      // cookie 在 SSR 与客户端均可用
      const tokenCookie = useCookie<string | null>(TOKEN_COOKIE)
      const expireCookie = useCookie<string | null>(EXPIRE_COOKIE)
      if (tokenCookie.value) {
        const e = Number(expireCookie.value || 0)
        // 已过期的 token 不恢复, 避免带着失效凭据发请求
        if (e && e < Date.now() / 1000) return
        this.token = tokenCookie.value
        if (e) this.expireAt = e
        return
      }
      // 旧版 localStorage 迁移: 首次访问时搬迁到 cookie 后清除
      if (import.meta.client) {
        const t = localStorage.getItem('hinay_token')
        if (!t) return
        const e = Number(localStorage.getItem('hinay_token_expire') || 0)
        localStorage.removeItem('hinay_token')
        localStorage.removeItem('hinay_token_expire')
        if (e && e < Date.now() / 1000) return
        this.setToken(t, e || undefined)
      }
    },

    setUserInfo(u: LoginUser | null) {
      this.userInfo = u
      this.mustChangePwd = !!u?.mustChangePwd
    },

    /** 强制改密标志 (改密成功后调用) */
    clearMustChangePwd() {
      this.mustChangePwd = false
      if (this.userInfo) this.userInfo.mustChangePwd = false
    },

    setMenus(menus: MenuNode[], permissions: string[]) {
      this.menus = menus || []
      this.permissions = permissions || []
      this.menusLoaded = true
    },

    hasPermission(code: string): boolean {
      if (!code) return true
      if (this.isAdmin) return true
      return this.permissions.includes(code)
    },

    /** 设置/清除平台超管代运维切换租户 (0=回平台租户); 切换器调用后重拉会话 */
    setActTenant(id: number) {
      this.actTenantId = id || 0
    },

    reset() {
      this.setToken('')
      this.userInfo = null
      this.actTenantId = 0
      this.mustChangePwd = false
      // 标签页随会话清空, 避免切换账号残留
      useTagsStore().$reset()
      this.menus = []
      this.permissions = []
      this.menusLoaded = false
    },
  },
})
