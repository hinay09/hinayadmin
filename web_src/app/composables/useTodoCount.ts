/**
 * 审批待办全局感知:
 * - 模块级单例计数: 顶栏 TodoBell 与审批中心页共享同一份 todo/cc, 一处刷新处处同步
 * - SSE 新消息到达 → MessageBell 调 notifyTodoCountChanged() → 角标即时刷新
 *   (流程事件全部产生系统消息, 新消息即可能有待办变化)
 * - 路由切换防抖兜底刷新: 从其他页面回来也能对齐最新计数
 * 使用约束: 仅在组件 setup 上下文调用 useTodoCount() (内部首次调用注册监听);
 * notifyTodoCountChanged() 可在任意 client 代码中调用。
 * (与 docs/flow-frontend.md §5 方式B 的 useFlowTodos(flowKey) 业务列表打标组合式是两回事, 勿混名)
 */
import { getCurrentScope, onScopeDispose, ref, watch } from 'vue'
import { useFlowApi } from '~/composables/useApi'
import { useUserStore } from '~/stores/user'

/** 待办/待阅计数 (模块级单例) */
const todoCount = ref(0)
const ccCount = ref(0)

/** 监听是否已注册 (全应用一次) */
let bound = false

/** 派发待办变化事件: SSE 新消息到达/审批操作完成后调用, 所有角标消费方刷新。 */
export function notifyTodoCountChanged() {
  if (import.meta.client) window.dispatchEvent(new CustomEvent('flow:todo-count-changed'))
}

export function useTodoCount() {
  const api = useFlowApi()
  const userStore = useUserStore()
  const route = useRoute()

  /** 拉取最新计数 (无 token 时清零, 静默失败保留旧值由下次兜底)。 */
  async function refresh() {
    if (!userStore.token) {
      todoCount.value = 0
      ccCount.value = 0
      return
    }
    try {
      const res = await api.taskCount()
      todoCount.value = Number(res?.todo || 0)
      ccCount.value = Number(res?.cc || 0)
    }
    catch {}
  }

  if (import.meta.client && !bound) {
    bound = true
    const onChanged = () => refresh()
    window.addEventListener('flow:todo-count-changed', onChanged)
    // 登出/会话失效即清零
    watch(() => userStore.token, (t) => {
      if (!t) {
        todoCount.value = 0
        ccCount.value = 0
      }
    })
    // 路由切换兜底刷新 (防抖: 连续跳转只请求一次)
    let timer: ReturnType<typeof setTimeout> | null = null
    watch(() => route.path, () => {
      if (timer) clearTimeout(timer)
      timer = setTimeout(refresh, 800)
    })
    // 绑定随组件作用域销毁复位 (watcher 由 scope 自动停止): 登出布局卸载后
    // 若 bound 残留 true, 重新登录将永不再注册监听, 且计数停留在上一用户
    if (getCurrentScope()) {
      onScopeDispose(() => {
        bound = false
        window.removeEventListener('flow:todo-count-changed', onChanged)
        if (timer) clearTimeout(timer)
      })
    }
  }

  return { todo: todoCount, cc: ccCount, refresh }
}
