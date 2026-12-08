<script setup lang="ts">
/**
 * 流程步骤清单 (发起弹窗右侧"审批流程"预览): 把节点树按发起后的先后顺序纵向排开,
 * 条件分支缩进成组 —— 比流程图窄得多, 放在弹窗侧栏里不会被裁切。
 * 每个审批/抄送节点下直接写"谁来审 / 怎么签" (文案取自流程预览接口, 按当前用户解析)。
 * 自递归组件: 分支内的链路、分支之后的链路各是一个 framed=false 的自身实例。
 */
import { computed } from 'vue'
import { Bell, CircleCheckFilled, Position, Share, User } from '@element-plus/icons-vue'
import type { FlowNode } from '~/composables/useApi/flow'

defineOptions({ name: 'FlowSteps' })

const props = withDefaults(defineProps<{
  /** 根节点 (framed 模式用) */
  root?: FlowNode | null
  /** 链上第一个节点 (framed=false 模式用) */
  node?: FlowNode | null
  /** 节点规则文案 {nodeId: text} (defPreview) */
  preview?: Record<string, string>
  /** 是否带"发起 / 结束"首尾步骤: 仅最外层为 true */
  framed?: boolean
}>(), {
  root: null,
  node: null,
  preview: undefined,
  framed: true,
})

/** 本实例链路的起点 */
const first = computed(() => (props.framed ? props.root?.child ?? null : props.node))

/** 链上到第一个条件节点之前的节点 */
const head = computed(() => {
  const out: FlowNode[] = []
  for (let cur = first.value; cur && cur.type !== 'condition'; cur = cur.child ?? null) out.push(cur)
  return out
})

/** 链上第一个条件节点 (没有则 null) */
const cond = computed(() => {
  let cur = first.value
  while (cur && cur.type !== 'condition') cur = cur.child ?? null
  return cur
})

/** 预览文案拆成"谁"与"怎么签": 接口用首个" · "分隔规则部分 (会签/或签/限时) */
function rule(n: FlowNode): { who: string, rule: string } {
  const t = props.preview?.[n.id] || ''
  const i = t.indexOf(' · ')
  return i < 0 ? { who: t, rule: '' } : { who: t.slice(0, i), rule: t.slice(i + 3) }
}
</script>

<template>
  <!-- 最外层: 发起 → 链路 → 结束 -->
  <div v-if="framed" class="fst">
    <div class="fst-step is-start">
      <span class="fst-ico"><el-icon :size="13"><Position /></el-icon></span>
      <div class="fst-body">
        <div class="fst-line"><span class="fst-title">发起</span><span class="fst-who">由你发起</span></div>
      </div>
    </div>
    <FlowSteps :framed="false" :node="first" :preview="preview" />
    <div class="fst-step is-end">
      <span class="fst-ico"><el-icon :size="13"><CircleCheckFilled /></el-icon></span>
      <div class="fst-body">
        <div class="fst-line"><span class="fst-title">结束</span><span class="fst-who">全部节点通过后办结</span></div>
      </div>
    </div>
  </div>

  <!-- 链路片段: 条件节点之前的步骤 → 分支组 → 分支之后的链路 -->
  <template v-else>
    <div v-for="n in head" :key="n.id" class="fst-step" :class="n.type">
      <span class="fst-ico">
        <el-icon :size="13"><User v-if="n.type === 'approver'" /><Bell v-else /></el-icon>
      </span>
      <div class="fst-body">
        <div class="fst-line">
          <span class="fst-title">{{ n.name }}</span>
          <span v-if="rule(n).who" class="fst-who">{{ rule(n).who }}</span>
        </div>
        <div v-if="rule(n).rule" class="fst-rule">{{ rule(n).rule }}</div>
      </div>
    </div>

    <template v-if="cond">
      <div class="fst-step is-cond">
        <span class="fst-ico"><el-icon :size="13"><Share /></el-icon></span>
        <div class="fst-body">
          <div class="fst-line"><span class="fst-title">{{ cond.name }}</span><span class="fst-who">按表单内容走其中一条分支</span></div>
        </div>
      </div>
      <div class="fst-branches">
        <div v-for="br in cond.branches || []" :key="br.id" class="fst-branch">
          <div class="fst-chip" :class="{ 'is-default': br.isDefault }">
            {{ br.name }}<em v-if="br.isDefault">默认</em>
          </div>
          <FlowSteps v-if="br.child" :framed="false" :node="br.child" :preview="preview" />
          <div v-else class="fst-rule is-empty">直接进入下一步</div>
        </div>
      </div>
      <FlowSteps v-if="cond.child" :framed="false" :node="cond.child" :preview="preview" />
    </template>
  </template>
</template>

<style scoped>
.fst { display: flex; flex-direction: column; }

.fst-step {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 6px 0;
}
/* 相邻步骤的图标之间画一小段连线 (步骤上下 padding 之和); 跨分支处不画, 读作"另起一段" */
.fst-step + .fst-step .fst-ico::before {
  content: '';
  position: absolute;
  left: 50%;
  bottom: 100%;
  width: 2px;
  height: 6px;
  transform: translateX(-1px);
  background: var(--el-border-color);
}
.fst-ico {
  position: relative;
  flex: none;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  border-radius: 50%;
  color: var(--el-color-white);
  background: var(--el-color-primary);
}
.fst-step.cc .fst-ico { background: var(--el-color-warning); }
.fst-step.is-cond .fst-ico { background: var(--el-color-success); }
.fst-step.is-start .fst-ico { background: var(--el-color-info); }
.fst-step.is-end .fst-ico { background: var(--el-color-success); }

.fst-body { min-width: 0; flex: 1; }
.fst-line {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 0 8px;
  min-height: 24px;
  line-height: 24px;
}
.fst-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--el-text-color-primary);
}
.fst-who {
  font-size: 13px;
  color: var(--el-text-color-regular);
}
.fst-rule {
  font-size: 12px;
  line-height: 18px;
  color: var(--el-text-color-secondary);
}

/* 分支组: 从步骤图标中线向右缩进, 浅色底 + 左侧竖线 */
.fst-branches {
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin: 2px 0 4px 11px;
  padding: 10px 12px;
  border-left: 2px solid var(--el-border-color);
  border-radius: 0 6px 6px 0;
  background: var(--el-fill-color-light);
}
.fst-branch { min-width: 0; }
.fst-branch + .fst-branch {
  padding-top: 10px;
  border-top: 1px dashed var(--el-border-color-lighter);
}
.fst-chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  margin-bottom: 2px;
  padding: 2px 10px;
  border: 1px solid var(--el-color-primary-light-7);
  border-radius: 12px;
  background: var(--el-color-primary-light-9);
  color: var(--el-color-primary);
  font-size: 12px;
  font-weight: 500;
}
.fst-chip.is-default {
  border-color: var(--el-border-color);
  background: var(--el-fill-color);
  color: var(--el-text-color-regular);
}
.fst-chip em {
  font-style: normal;
  font-weight: 400;
  color: var(--el-text-color-secondary);
}
.fst-rule.is-empty { padding: 2px 0 0 2px; }
</style>
