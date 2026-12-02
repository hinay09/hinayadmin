<script setup lang="ts">
/**
 * 认证页品牌面板 (登录/注册共用的左侧渐变品牌区, 从登录页抽取, 视觉同源):
 * 品牌头 + 主标语 + 插画插槽 + 功能词滚动带 + 版权行。
 * - title 支持 \n 换行; desc 为副标题
 * - 默认插画是纯 CSS "迷你仪表盘" (数字滚动计数), 可用 #illustration 插槽整体替换
 * - 窄屏 (<960px) 整个面板隐藏, 由页面在表单上方补一行品牌标识
 */
import { computed, onMounted, ref } from 'vue'
import { storeToRefs } from 'pinia'
import { Histogram, CircleCheckFilled } from '@element-plus/icons-vue'
import { useConfigStore } from '~/stores/config'

const props = withDefaults(defineProps<{
  /** 主标语, \n 分多行 */
  title?: string
  /** 副标题 */
  desc?: string
}>(), {
  title: '让繁琐的后台事务,\n清爽有序',
  desc: '基于 Go + Nuxt 的全栈管理脚手架, RBAC 权限、多标签页、代码生成开箱即用',
})

const configStore = useConfigStore()
const { siteName, siteLogo, copyright } = storeToRefs(configStore)

const titleLines = computed(() => props.title.split('\n'))

/* ---- 默认插画: "今日登录"数字滚动计数 (挂载后从 0 递增, 尊重减少动效偏好) ---- */
const statNum = ref(0)
const STAT_TARGET = 1284

onMounted(() => {
  if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
    statNum.value = STAT_TARGET
    return
  }
  const duration = 1300
  const t0 = performance.now()
  const tick = (t: number) => {
    const p = Math.min(1, (t - t0) / duration)
    // easeOutCubic 缓动
    statNum.value = Math.round(STAT_TARGET * (1 - Math.pow(1 - p, 3)))
    if (p < 1) requestAnimationFrame(tick)
  }
  requestAnimationFrame(tick)
})

const statText = computed(() => statNum.value.toLocaleString())

const marqueeWords = ['RBAC 权限', '多标签页', '代码生成', '操作日志', '数据字典', '定时任务', '消息中心', '在线用户']
</script>

<template>
  <aside class="brand-panel">
    <div class="brand-head">
      <div class="brand-badge">
        <img v-if="siteLogo" :src="siteLogo" class="brand-logo-img" alt="logo">
        <el-icon v-else :size="20" class="brand-logo-icon"><Histogram /></el-icon>
      </div>
      <span class="brand-name">{{ siteName }}</span>
    </div>

    <div class="brand-hero">
      <h1 class="brand-title">
        <template v-for="(line, i) in titleLines" :key="i">{{ line }}<br v-if="i < titleLines.length - 1"></template>
      </h1>
      <p class="brand-desc">{{ desc }}</p>

      <!-- 默认插画: 纯 CSS 迷你仪表盘 (题材取自产品本身), 可由页面用插槽替换 -->
      <slot name="illustration">
        <div class="mini-dash" aria-hidden="true">
          <div class="mini-card">
            <div class="mini-card-head">
              <span class="mini-title">本周动态</span>
              <span class="mini-live"><i />实时</span>
            </div>
            <div class="mini-bars">
              <i
                v-for="(h, i) in [42, 68, 50, 84, 60, 95, 74]"
                :key="i"
                :style="{ '--h': h + '%', '--i': i }"
              />
            </div>
            <div class="mini-card-foot">
              <span class="mini-note">权限管得清, 表格查得快</span>
            </div>
          </div>

          <!-- 悬浮消息 toast: 倾斜俏皮感 (内容取社区版共有的消息中心场景) -->
          <div class="mini-toast">
            <el-icon :size="22" class="mini-toast-icon"><CircleCheckFilled /></el-icon>
            <div class="mini-toast-text">
              <b>公告已推送</b>
              <span>全员通知 · 2 分钟前</span>
            </div>
          </div>

          <div class="mini-stat">
            <div class="mini-stat-text">
              <span class="mini-stat-num">{{ statText }}</span>
              <span class="mini-stat-label">今日登录</span>
            </div>
            <svg class="mini-spark" viewBox="0 0 96 32" fill="none">
              <polyline
                points="0,25 14,19 28,22 42,11 56,15 70,7 84,11 96,4"
                stroke="#409eff"
                stroke-width="2.5"
                stroke-linecap="round"
                stroke-linejoin="round"
              />
              <circle class="mini-spark-dot" r="3.5" fill="#409eff">
                <animateMotion
                  dur="3s"
                  repeatCount="indefinite"
                  path="M0,25 L14,19 L28,22 L42,11 L56,15 L70,7 L84,11 L96,4"
                />
              </circle>
            </svg>
          </div>
        </div>
      </slot>
    </div>

    <!-- 功能词滚动带: 慢速, 低透明度, 纯装饰 -->
    <div class="brand-marquee" aria-hidden="true">
      <div class="marquee-track">
        <template v-for="n in 2" :key="n">
          <span v-for="w in marqueeWords" :key="n + '-' + w" class="marquee-word">{{ w }}</span>
        </template>
      </div>
    </div>

    <div v-if="copyright" class="brand-foot">{{ copyright }}</div>
  </aside>
</template>

<style scoped>
.brand-panel {
  position: relative;
  display: flex;
  flex-direction: column;
  padding: 40px 48px 32px;
  overflow: hidden;
  color: #fff;
  background: linear-gradient(165deg, #3a86f5 0%, #2264d4 55%, #1a4db0 100%);
  user-select: none;
}
/* 两团克制的微光: 上亮下暗, 拉开蓝色渐变的层次 */
.brand-panel::before,
.brand-panel::after {
  content: '';
  position: absolute;
  border-radius: 50%;
  pointer-events: none;
}
.brand-panel::before {
  width: 520px;
  height: 520px;
  top: -180px;
  left: -140px;
  background: radial-gradient(circle, rgba(170, 215, 255, 0.28), transparent 65%);
}
.brand-panel::after {
  width: 460px;
  height: 460px;
  bottom: -160px;
  right: -120px;
  background: radial-gradient(circle, rgba(255, 255, 255, 0.09), transparent 65%);
}

.brand-head {
  position: relative;
  z-index: 1;
  display: flex;
  align-items: center;
  gap: 12px;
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
.brand-name {
  font-size: 17px;
  font-weight: 600;
  letter-spacing: 0.5px;
}

.brand-hero {
  position: relative;
  z-index: 1;
  flex: 1;
  display: flex;
  flex-direction: column;
  justify-content: center;
  padding: 32px 0;
}
.brand-title {
  margin: 0;
  font-size: 34px;
  line-height: 1.45;
  font-weight: 700;
  letter-spacing: 1px;
}
.brand-desc {
  margin: 14px 0 0;
  max-width: 26em;
  font-size: 14px;
  line-height: 1.9;
  color: rgba(255, 255, 255, 0.62);
}

/* ---------- 默认插画: 迷你仪表盘 ---------- */
.mini-dash {
  position: relative;
  margin-top: 44px;
  width: 340px;
  max-width: 100%;
  /* 给右上 toast 卡与右下统计卡留出溢出空间 */
  padding: 44px 36px 30px 0;
}
.mini-card {
  border-radius: 14px;
  border: 1px solid rgba(255, 255, 255, 0.14);
  background: rgba(255, 255, 255, 0.1);
  backdrop-filter: blur(6px);
  padding: 18px 20px 16px;
}
.mini-card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 16px;
}
.mini-title {
  font-size: 13px;
  font-weight: 600;
  color: rgba(255, 255, 255, 0.9);
}
.mini-live {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: rgba(255, 255, 255, 0.85);
}
/* 实时徽标的呼吸点 (与曲线游走点是全页仅有的两组循环动效) */
.mini-live i {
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
.mini-bars {
  display: flex;
  align-items: flex-end;
  gap: 10px;
  height: 72px;
}
.mini-bars i {
  flex: 1;
  height: var(--h);
  border-radius: 4px 4px 2px 2px;
  background: linear-gradient(180deg, #cfe4ff, #8fb8f5);
  transform-origin: bottom;
  animation: bar-in 0.7s cubic-bezier(0.22, 1.2, 0.36, 1) calc(0.35s + var(--i) * 75ms) both;
}
.mini-bars i:nth-child(4) {
  background: linear-gradient(180deg, #ffffff, #d8e9ff);
}
.mini-bars i:nth-child(6) {
  background: linear-gradient(180deg, #8fc0ff, #3d7ef0);
}
@keyframes bar-in {
  from { transform: scaleY(0); }
  to   { transform: scaleY(1); }
}
.mini-card-foot {
  margin-top: 14px;
  padding-top: 12px;
  border-top: 1px dashed rgba(255, 255, 255, 0.12);
}
.mini-note {
  font-size: 12px;
  color: rgba(255, 255, 255, 0.45);
}

/* 悬浮消息 toast: 白卡 + 绿勾, 微倾斜 */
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
  animation: toast-in 0.55s cubic-bezier(0.22, 1.2, 0.36, 1) 1.25s both;
}
@keyframes toast-in {
  from { opacity: 0; transform: rotate(2.5deg) translateY(-12px) scale(0.9); }
  to   { opacity: 1; transform: rotate(2.5deg) translateY(0) scale(1); }
}
.mini-toast-icon {
  color: #2fbf71;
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

/* 悬浮统计卡: 白卡压在主卡右下角, 制造层次 */
.mini-stat {
  position: absolute;
  right: 0;
  bottom: 0;
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 16px;
  border-radius: 12px;
  background: #fff;
  color: #1f2d3d;
  box-shadow: 0 14px 32px rgba(5, 15, 35, 0.35);
  animation: stat-in 0.55s cubic-bezier(0.22, 1.2, 0.36, 1) 0.9s both;
}
@keyframes stat-in {
  from { opacity: 0; transform: translateY(14px) scale(0.94); }
  to   { opacity: 1; transform: translateY(0) scale(1); }
}
.mini-stat-text {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.mini-stat-num {
  font-size: 20px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  letter-spacing: 0.3px;
}
.mini-stat-label {
  font-size: 12px;
  color: #8a94a6;
}
.mini-spark {
  width: 96px;
  height: 32px;
}
.mini-spark polyline {
  stroke-dasharray: 200;
  stroke-dashoffset: 200;
  animation: spark-draw 1.4s ease-out 1.1s forwards;
}
@keyframes spark-draw {
  to { stroke-dashoffset: 0; }
}
/* 曲线上游走的蓝光点 (SMIL animateMotion, 跟随 polyline 轨迹) */
.mini-spark-dot {
  filter: drop-shadow(0 0 4px rgba(64, 158, 255, 0.9));
}

/* ---------- 功能词滚动带 ---------- */
.brand-marquee {
  position: relative;
  z-index: 1;
  overflow: hidden;
  padding: 10px 0;
  margin-bottom: 8px;
  border-top: 1px solid rgba(255, 255, 255, 0.08);
  -webkit-mask-image: linear-gradient(90deg, transparent, #000 12%, #000 88%, transparent);
  mask-image: linear-gradient(90deg, transparent, #000 12%, #000 88%, transparent);
}
.marquee-track {
  display: inline-flex;
  white-space: nowrap;
  animation: marquee 36s linear infinite;
}
@keyframes marquee {
  from { transform: translateX(0); }
  to   { transform: translateX(-50%); }
}
.marquee-word {
  display: inline-flex;
  align-items: center;
  font-size: 12px;
  letter-spacing: 1px;
  color: rgba(255, 255, 255, 0.38);
}
/* 词间小圆点分隔 */
.marquee-word::after {
  content: '';
  width: 4px;
  height: 4px;
  border-radius: 50%;
  background: rgba(255, 255, 255, 0.35);
  margin: 0 18px;
}

.brand-foot {
  position: relative;
  z-index: 1;
  font-size: 12px;
  color: rgba(255, 255, 255, 0.35);
}

/* ---------- 矮视口: 压缩标题与插画, 避免品牌面板底部被裁 ----------
   面板是 overflow:hidden 的 grid 项, 高度锁在视口高, 内容超出不会触发页面滚动 */
@media (max-height: 760px) {
  .brand-panel {
    padding: 28px 40px 20px;
  }
  .brand-hero {
    padding: 20px 0;
  }
  .brand-title {
    font-size: 28px;
  }
  .brand-desc {
    margin-top: 10px;
    line-height: 1.7;
  }
  .mini-dash {
    margin-top: 26px;
    padding: 38px 32px 24px 0;
  }
  .mini-card {
    padding: 14px 18px 12px;
  }
  .mini-card-head {
    margin-bottom: 12px;
  }
  .mini-bars {
    height: 58px;
  }
  .mini-card-foot {
    margin-top: 10px;
    padding-top: 9px;
  }
}
/* 极矮视口: 收起插画保底 */
@media (max-height: 600px) {
  .mini-dash {
    display: none;
  }
}

/* ---------- 窄屏: 收掉品牌面板, 表单居中 (页面补窄屏品牌行) ---------- */
@media (max-width: 960px) {
  .brand-panel {
    display: none;
  }
}

/* 无障碍: 用户偏好减少动效时关闭全部装饰动画 */
@media (prefers-reduced-motion: reduce) {
  .mini-bars i,
  .mini-stat,
  .mini-toast,
  .mini-live i,
  .marquee-track {
    animation: none;
  }
  .mini-toast {
    transform: rotate(2.5deg);
  }
  .mini-spark polyline {
    stroke-dashoffset: 0;
  }
  .mini-spark-dot {
    display: none;
  }
}
</style>
