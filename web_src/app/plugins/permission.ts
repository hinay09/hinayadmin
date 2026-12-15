/**
 * v-permission 指令: 按权限标识隐藏元素。
 * 用法: <el-button v-permission="'system:user:create'">新增</el-button>
 */
import { useUserStore } from '~/stores/user'

function apply(el: HTMLElement, code: string) {
  if (!code) return
  const userStore = useUserStore()
  if (!userStore.menusLoaded) {
    // 菜单/权限未就绪: 订阅 store 待就绪后补判 —— 直接 return 会让本无权按钮
    // 因挂载早于 menus 加载的竞态残留显示; 元素已卸载则取消订阅防泄漏
    const unsub = userStore.$subscribe(() => {
      if (!el.isConnected) {
        unsub()
        return
      }
      if (userStore.menusLoaded) {
        unsub()
        apply(el, code)
      }
    })
    return
  }
  if (!userStore.hasPermission(code)) {
    el.parentNode?.removeChild(el)
  }
}

export default defineNuxtPlugin((nuxtApp) => {
  nuxtApp.vueApp.directive('permission', {
    mounted(el: HTMLElement, binding) {
      apply(el, binding.value as string)
    },
    updated(el: HTMLElement, binding) {
      apply(el, binding.value as string)
    },
  })
})
