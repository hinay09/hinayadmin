<script setup lang="ts">
/**
 * Nuxt 全局错误页 (error.vue)
 * - 接收 Nuxt 注入的 error prop: { statusCode, message, ... }
 * - 403 / 404 / 其他错误分色调 (warning/danger/info), 全部走 EP CSS 变量, 暗黑模式自适应
 * - 视觉与登录/注册品牌面板同源: 主色渐变 + 微光斑 + 网格纹理
 */
import { computed } from 'vue'
import { HomeFilled, Back, Search, Lock, Warning } from '@element-plus/icons-vue'

const props = defineProps<{
  error: {
    statusCode: number
    message: string
    url?: string
  }
}>()

const is404 = computed(() => props.error.statusCode === 404)
const is403 = computed(() => props.error.statusCode === 403)

/** 错误类型驱动图标与主题色 (EP 变量, 随主题色/暗黑联动) */
const tone = computed(() => {
  if (is404.value) return { color: 'var(--el-color-warning)', icon: Search }
  if (is403.value) return { color: 'var(--el-color-danger)', icon: Lock }
  return { color: 'var(--el-color-info)', icon: Warning }
})

const statusText = computed(() => {
  if (is404.value) return '页面不存在'
  if (is403.value) return '无访问权限'
  return '服务异常'
})

const description = computed(() => {
  if (is404.value) return '抱歉, 您访问的页面不存在或已被移除。'
  if (is403.value) return '抱歉, 您没有权限访问此页面, 请联系管理员。'
  return props.error.message || '抱歉, 服务器发生了未知错误, 请稍后重试。'
})

function goHome() {
  clearError({ redirect: '/' })
}

function goBack() {
  if (import.meta.client && window.history.length > 1) {
    window.history.back()
  }
  else {
    clearError({ redirect: '/' })
  }
}
</script>

<template>
  <div class="error-page" :style="{ '--tone': tone.color }">
    <!-- 背景装饰: 主色微光斑 + 细网格 (暗黑模式下透明度由变量自然压暗) -->
    <div class="error-glow error-glow--a" aria-hidden="true" />
    <div class="error-glow error-glow--b" aria-hidden="true" />
    <div class="error-grid" aria-hidden="true" />

    <div class="error-card">
      <!-- 状态码: 渐变填充大字 + 底部淡色描边重影 -->
      <div class="error-code-wrap">
        <span class="error-code-shadow" aria-hidden="true">{{ error.statusCode }}</span>
        <h1 class="error-code">{{ error.statusCode }}</h1>
        <span class="error-badge">
          <el-icon :size="15"><component :is="tone.icon" /></el-icon>
          {{ statusText }}
        </span>
      </div>

      <p class="error-desc">{{ description }}</p>

      <div class="error-actions">
        <el-button size="large" :icon="Back" @click="goBack">返回上页</el-button>
        <el-button type="primary" size="large" :icon="HomeFilled" @click="goHome">回到首页</el-button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.error-page {
  position: relative;
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  overflow: hidden;
  background: var(--el-bg-color-page);
}

/* 两团微光: 主色 + 错误色调, 拉开纯色背景的层次 */
.error-glow {
  position: absolute;
  border-radius: 50%;
  pointer-events: none;
}
.error-glow--a {
  width: 560px;
  height: 560px;
  top: -200px;
  right: -140px;
  background: radial-gradient(circle, var(--el-color-primary-light-7), transparent 68%);
  opacity: 0.5;
}
.error-glow--b {
  width: 480px;
  height: 480px;
  bottom: -200px;
  left: -120px;
  background: radial-gradient(circle, var(--el-color-primary-light-8), transparent 68%);
  opacity: 0.6;
}

/* 细网格纹理, 只铺中部, 与仪表盘欢迎区同款科技感 */
.error-grid {
  position: absolute;
  inset: 0;
  pointer-events: none;
  background-image:
    linear-gradient(var(--el-border-color-extra-light) 1px, transparent 1px),
    linear-gradient(90deg, var(--el-border-color-extra-light) 1px, transparent 1px);
  background-size: 42px 42px;
  mask-image: radial-gradient(560px 380px at 50% 46%, #000 20%, transparent 78%);
  -webkit-mask-image: radial-gradient(560px 380px at 50% 46%, #000 20%, transparent 78%);
}

.error-card {
  position: relative;
  z-index: 1;
  text-align: center;
  max-width: 520px;
  animation: card-in 0.45s ease-out both;
}
@keyframes card-in {
  from { opacity: 0; transform: translateY(16px); }
  to   { opacity: 1; transform: translateY(0); }
}

/* 状态码: 大号渐变字, 背后垫一层超大描边重影制造纵深 */
.error-code-wrap {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: center;
  padding: 30px 0 6px;
}
.error-code-shadow {
  position: absolute;
  top: 50%;
  left: 50%;
  transform: translate(-50%, -58%);
  font-size: 220px;
  font-weight: 800;
  line-height: 1;
  letter-spacing: 8px;
  color: transparent;
  -webkit-text-stroke: 1.5px var(--el-border-color-light);
  user-select: none;
  pointer-events: none;
}
.error-code {
  position: relative;
  margin: 0;
  font-size: 108px;
  font-weight: 800;
  line-height: 1;
  letter-spacing: 4px;
  font-variant-numeric: tabular-nums;
  background: linear-gradient(135deg, var(--el-color-primary-light-3), var(--el-color-primary) 60%, var(--el-color-primary-dark-2));
  -webkit-background-clip: text;
  background-clip: text;
  color: transparent;
  filter: drop-shadow(0 10px 22px var(--el-color-primary-light-7));
}
.error-badge {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  margin-top: 18px;
  padding: 5px 14px;
  border-radius: 999px;
  font-size: 13px;
  font-weight: 600;
  color: var(--tone);
  background: var(--el-bg-color);
  border: 1px solid var(--el-border-color-lighter);
  box-shadow: 0 6px 18px rgba(16, 31, 61, 0.08);
}

.error-desc {
  margin: 18px 0 32px;
  font-size: 14px;
  line-height: 1.8;
  color: var(--el-text-color-secondary);
}

.error-actions {
  display: flex;
  justify-content: center;
  gap: 12px;
}

@media (max-width: 640px) {
  .error-code-shadow {
    font-size: 150px;
  }
  .error-code {
    font-size: 76px;
  }
}

/* 无障碍: 用户偏好减少动效时关闭入场动画 */
@media (prefers-reduced-motion: reduce) {
  .error-card {
    animation: none;
  }
}
</style>
