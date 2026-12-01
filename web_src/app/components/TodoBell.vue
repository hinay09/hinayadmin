<script setup lang="ts">
/**
 * 顶栏审批待办入口: 角标显示待办数 (useFlowTodos 共享单例, SSE 新消息即时刷新),
 * 点击直达审批中心-待我审批。样式与 MessageBell 对齐。
 */
import { computed, onMounted } from 'vue'
import { Tickets } from '@element-plus/icons-vue'
import { useTodoCount } from '~/composables/useTodoCount'

const { todo, refresh } = useTodoCount()

const badge = computed(() => (todo.value > 99 ? '99+' : todo.value || ''))

onMounted(() => {
  refresh()
})

function goCenter() {
  navigateTo('/flow/center')
}
</script>

<template>
  <el-tooltip content="审批待办" placement="bottom">
    <div class="bell-wrapper" @click="goCenter">
      <el-badge :value="badge" :hidden="!todo" class="bell-badge">
        <el-icon class="header-action"><Tickets /></el-icon>
      </el-badge>
    </div>
  </el-tooltip>
</template>

<style scoped>
.bell-badge :deep(.el-badge__content) {
  top: 4px;
  right: 8px;
}
.bell-wrapper {
  display: inline-flex;
  align-items: center;
  cursor: pointer;
}
.header-action {
  font-size: 18px;
  width: 36px;
  height: 36px;
  border-radius: 6px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  color: var(--el-text-color-regular);
  transition: background-color .2s, color .2s;
}
.header-action:hover {
  background-color: var(--el-fill-color);
  color: var(--el-color-primary);
}
</style>
