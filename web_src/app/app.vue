<script setup lang="ts">
// 根组件: 由 NuxtLayout 选择布局, NuxtPage 渲染当前页面
import { computed, watch } from 'vue'
import { useConfigStore } from '~/stores/config'
import { useTagsStore } from '~/stores/tags'

const route = useRoute()
const configStore = useConfigStore()
const tagsStore = useTagsStore()

// 多标签页: 路由每次变化登记标签 (KeepAlive 缓存名单由此驱动);
// immediate 保证刷新/首屏时当前页也入列
watch(() => route.path, () => tagsStore.addTag(route), { immediate: true })

// 浏览器标题: 页面 title (definePageMeta) + 系统名称(sys.name), 无页面标题时仅显示系统名称
const headTitle = computed(() => {
  const t = route.meta.title as string | undefined
  return t ? `${t} - ${configStore.siteName}` : configStore.siteName
})
useHead({ title: headTitle })

// 页面缓存键: 路径 + 标签页"刷新"种子 (变化即强制销毁重建)。
// 这里读到的 refreshSeed 是响应式的, NuxtPage 渲染时会重新取键。
function pageKey(r: { path: string }) {
  return r.path + '-' + (tagsStore.refreshSeed[r.path] || 0)
}

// 缓存名单: 仅 definePageMeta 里声明 keepalive 的页面 (见 stores/tags.ts)
const pageKeepalive = computed(() => ({ include: tagsStore.cachedNames }))

// 页面切换过渡 (样式见 global.css 的 .page-*)
const pageTransition = { name: 'page', mode: 'out-in' } as const
</script>

<template>
  <NuxtLayout>
    <!-- KeepAlive 与 Transition 必须交给 NuxtPage 自己挂 (keepalive / transition props):
         NuxtPage 的插槽内容渲染在"按路由路径为键"的 RouteProvider 之内, 在插槽里再包一层
         KeepAlive 的话, 它会随路由切换连同缓存一起被销毁 —— 页面实际从不被缓存
         (从详情返回列表会丢失页签/筛选/页码)。交给 NuxtPage 后 KeepAlive 在稳定的外层,
         并按页面组件名生成同名外壳, include 按名匹配才生效。 -->
    <NuxtPage :page-key="pageKey" :keepalive="pageKeepalive" :transition="pageTransition" />
  </NuxtLayout>
</template>
