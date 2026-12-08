<script setup lang="ts">
/**
 * 流程统计卡片条: 审批中心 / 实例管理共用的概览数字。
 * 带 key 的卡片可点击 (切换视角/筛选), 颜色全部走 Element Plus CSS 变量, 暗黑模式自动适配。
 */
import type { FlowStatItem } from '~/composables/useApi/flow'

defineOptions({ name: 'FlowStatCards' })

withDefaults(defineProps<{
  items: FlowStatItem[]
  /** 当前选中的卡片 key (高亮) */
  active?: string
  loading?: boolean
}>(), {
  active: '',
  loading: false,
})

const emit = defineEmits<{ (e: 'select', key: string): void }>()
</script>

<template>
  <div v-loading="loading" class="fsc">
    <div v-for="it in items" :key="it.label"
      class="fsc-item" :class="[`tone-${it.tone || 'primary'}`, { 'is-active': it.key && active === it.key, 'is-clickable': !!it.key }]"
      @click="it.key && emit('select', it.key)">
      <div class="fsc-value">{{ it.value }}</div>
      <div class="fsc-label">{{ it.label }}</div>
      <div v-if="it.hint" class="fsc-hint" :class="`hint-${it.hintType || 'info'}`">{{ it.hint }}</div>
    </div>
  </div>
</template>

<style scoped>
.fsc {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(128px, 1fr));
  gap: 12px;
}
.fsc-item {
  position: relative;
  padding: 14px 16px 12px;
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 8px;
  background: var(--el-bg-color);
  overflow: hidden;
  transition: border-color 0.15s, box-shadow 0.15s, transform 0.15s;
}
.fsc-item::before {
  content: '';
  position: absolute;
  left: 0;
  top: 0;
  bottom: 0;
  width: 3px;
  background: var(--el-color-primary);
}
.fsc-item.tone-success::before { background: var(--el-color-success); }
.fsc-item.tone-warning::before { background: var(--el-color-warning); }
.fsc-item.tone-danger::before { background: var(--el-color-danger); }
.fsc-item.tone-info::before { background: var(--el-color-info); }
.fsc-item.is-clickable { cursor: pointer; }
.fsc-item.is-clickable:hover {
  border-color: var(--el-color-primary-light-5);
  box-shadow: var(--el-box-shadow-light);
  transform: translateY(-1px);
}
.fsc-item.is-active {
  border-color: var(--el-color-primary);
  box-shadow: 0 0 0 3px var(--el-color-primary-light-9);
}
.fsc-value {
  font-size: 24px;
  font-weight: 600;
  line-height: 1.2;
  color: var(--el-text-color-primary);
}
.fsc-label {
  margin-top: 4px;
  font-size: 13px;
  color: var(--el-text-color-regular);
}
.fsc-hint {
  margin-top: 2px;
  font-size: 12px;
  min-height: 16px;
  color: var(--el-text-color-secondary);
}
.fsc-hint.hint-danger { color: var(--el-color-danger); }
.fsc-hint.hint-warning { color: var(--el-color-warning); }
</style>
