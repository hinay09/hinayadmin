<script setup lang="ts">
/**
 * 流程实例管理 (管理员): 跨用户查看/检索全部审批记录, 并对运行中的流程做人工干预。
 * - 概览卡片 (全量口径, 可点击联动筛选) + 筛选: 关键字/流程/发起人/发起时间/状态多选, 支持 Excel 导出 (与列表同条件);
 * - 运行干预: 催办、改派 (把他人待办转给新处理人)、加签/减签 (锚定当前待办节点任一任务)、终止;
 * - 数据走 scope=all 全局视角 (后端仅放行管理员); 草稿是发起人的私有数据, 不在全局列表出现。
 */
import { computed, onActivated, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  ArrowDown, Bell, Download, Minus, Plus, Refresh, Search, Share, Switch, VideoPause, View,
} from '@element-plus/icons-vue'
import { useUserStore } from '~/stores/user'
import {
  useFlowApi, flowInstStatusMap, FLOW_INST, urgeRemainMs, urgeCooldownText, parseServerTime, humanDuration,
  avgApproveText,
  type FlowInstanceItem, type FlowInstanceDetail, type FlowInstQuery, type FlowStatItem, type FlowStatsOverview,
  type FlowTaskItem, type FlowUserOption,
} from '~/composables/useApi/flow'
import { notifyTodoCountChanged } from '~/composables/useTodoCount'
import FlowStatCards from '~/components/flow/FlowStatCards.vue'
import FlowDiagramDialog from '~/components/flow/FlowDiagramDialog.vue'

definePageMeta({ title: '流程实例管理', keepalive: true })
defineOptions({ name: 'flow-instances' })

const api = useFlowApi()
const userStore = useUserStore()
const isAdmin = computed(() => userStore.isAdmin)

const loading = ref(false)
const list = ref<FlowInstanceItem[]>([])
const total = ref(0)
const query = reactive({
  keyword: '',
  flowKey: '',
  startUserId: undefined as number | undefined,
  statuses: [] as number[],
  range: [] as string[],          // 发起时间范围 [startAt, endAt]
  page: 1,
  pageSize: 10,
})
const exporting = ref(false)

const users = ref<FlowUserOption[]>([])

function userLabel(u: FlowUserOption) {
  const base = u.nickname || u.username
  return u.orgName ? `${base} (${u.orgName})` : base
}

function buildQuery(): FlowInstQuery {
  return {
    scope: 'all',
    keyword: query.keyword.trim() || undefined,
    flowKey: query.flowKey || undefined,
    startUserId: query.startUserId,
    statuses: query.statuses.length ? query.statuses.join(',') : undefined,
    startAt: query.range?.[0],
    endAt: query.range?.[1],
  }
}

async function load() {
  loading.value = true
  try {
    const res = await api.instList({ ...buildQuery(), page: query.page, pageSize: query.pageSize })
    list.value = res.list || []
    total.value = res.total || 0
  } finally { loading.value = false }
}

/** 查询 = 整页刷新: 列表按条件重查, 概览卡片同步重取 (他人刚发起/办结的流程也能在卡片上看到) */
function search() { query.page = 1; load(); loadStats() }

function resetQuery() {
  query.keyword = ''
  query.flowKey = ''
  query.startUserId = undefined
  query.statuses = []
  query.range = []
  query.page = 1
  load()
}

async function handleExport() {
  exporting.value = true
  try { await api.instExport(buildQuery()) } catch {} finally { exporting.value = false }
}

function statusTag(s: number) { return flowInstStatusMap[s]?.tag || 'info' }
function statusText(s: number) { return flowInstStatusMap[s]?.text || '未知' }
/** 服务端时间 "YYYY-MM-DD HH:mm:ss" → 日期 / 时分秒 (列表窄列两行显示) */
function timeParts(s?: string): { d: string, t: string } {
  const [d = '-', t = ''] = (s || '').split(' ')
  return { d, t }
}
/** 运行中的实例才有人工干预入口 */
const isRunning = (row: FlowInstanceItem) => row.status === FLOW_INST.RUNNING

function gotoDetail(row: FlowInstanceItem) {
  navigateTo({ path: '/flow/detail', query: { id: String(row.id) } })
}

/* -------- 概览 (全量口径) -------- */

const stats = ref<FlowStatsOverview | null>(null)
const statsLoading = ref(false)

async function loadStats() {
  statsLoading.value = true
  try { stats.value = await api.statsOverview('all') } catch {} finally { statsLoading.value = false }
}

const statItems = computed<FlowStatItem[]>(() => {
  const s = stats.value
  const avg = avgApproveText(s?.avgApproveHours || 0)
  return [
    { key: 'running', label: '运行中', value: s?.running || 0, tone: 'primary' },
    { key: 'approved', label: '已通过', value: s?.approved || 0, tone: 'success' },
    { label: '待审批任务', value: s?.pendingApprovals || 0, tone: 'warning' },
    { label: '逾期待办', value: s?.overdue || 0, tone: 'danger', hint: s?.overdue ? '已过办理期限仍未处理' : '', hintType: 'danger' },
    { label: '平均审批耗时', value: avg.value, tone: 'info', hint: `${avg.unit} / 单 (近 30 天)`, hintType: 'info' },
    { label: '今日发起', value: s?.todayStarted || 0, tone: 'info' },
    { label: '本月发起', value: s?.monthStarted || 0, tone: 'info' },
  ]
})

const statsMeta = computed(() => {
  const s = stats.value
  if (!s) return ''
  return `全部用户的审批数据 · 点击"运行中 / 已通过"卡片可快速筛选`
})

/** 当前与状态筛选联动的卡片 (单一状态筛选时高亮) */
const activeStat = computed(() => {
  if (query.statuses.length !== 1) return ''
  return query.statuses[0] === FLOW_INST.RUNNING ? 'running' : query.statuses[0] === FLOW_INST.APPROVED ? 'approved' : ''
})

/** 卡片点击 = 切换对应状态的单选筛选 (再点一次取消) */
function onStatSelect(key: string) {
  const st = key === 'running' ? FLOW_INST.RUNNING : FLOW_INST.APPROVED
  query.statuses = activeStat.value === key ? [] : [st]
  search()
}

/** 全局列表不出现草稿; 旧"已废弃"状态一并略去 */
const statusOptions = computed(() => Object.entries(flowInstStatusMap)
  .filter(([k]) => k !== String(FLOW_INST.DRAFT) && k !== String(FLOW_INST.REJECTED))
  .map(([k, v]) => ({ value: Number(k), label: v.text })))

const flowOptions = computed(() => stats.value?.flowOptions || [])

/* -------- 时间相关 (耗时 / 催办冷却) -------- */

// 滴答时钟: 初值 0, 挂载后才取当前时间 —— 服务端渲染阶段不输出随时间变化的值 (取值为 0 时各函数返回空)
const nowTick = ref(0)
let ticker: ReturnType<typeof setInterval> | null = null

/** 从发起到现在 (运行中) / 到结束 (已结束) 的时长 */
function elapsedText(row: FlowInstanceItem): string {
  if (!nowTick.value) return ''
  const start = parseServerTime(row.createdAt)
  if (start == null) return '-'
  const end = row.status === FLOW_INST.RUNNING ? nowTick.value : parseServerTime(row.finishedAt)
  // 已结束的实例展示的是一段时长, 不足 1 分钟不能说成"刚刚" (那是"距今多久"的说法)
  return end == null ? '-' : humanDuration(end - start, row.status === FLOW_INST.RUNNING ? '刚刚' : '不足 1 分钟')
}

function urgeRemain(row: FlowInstanceItem): number {
  if (!nowTick.value) return 0
  return urgeRemainMs(row.lastUrgeAt)
}

async function handleUrge(row: FlowInstanceItem) {
  if (urgeRemain(row) > 0) return
  const r = await ElMessageBox.prompt(
    `将向「${row.title}」当前全部待办审批人 (${row.currentUsers || '-'}) 发送催办提醒 (10 分钟内限一次)。`, '催办', {
    confirmButtonText: '发送催办',
    cancelButtonText: '取消',
    inputType: 'textarea',
    inputPlaceholder: '催办说明 (选填)',
  }).catch(() => null)
  if (r === null) return
  try {
    await api.instUrge(row.id, (r.value || '').trim())
    ElMessage.success('已发送催办提醒')
    load()
  } catch {}
}

/* -------- 流程图弹窗 -------- */

const diagramVisible = ref(false)
const diagramId = ref(0)

function openDiagram(row: FlowInstanceItem) {
  diagramId.value = row.id
  diagramVisible.value = true
}

/* -------- "更多" 下拉: 改派 / 加签 / 减签 / 终止 -------- */

function onMore(cmd: string, row: FlowInstanceItem) {
  if (cmd === 'reassign') openReassign(row)
  else if (cmd === 'append') openSign(row, 'append')
  else if (cmd === 'reduce') openSign(row, 'reduce')
  else terminate(row)
}

// ============================================================
// 改派: 把当前待办转给新处理人 (原处理人待办作废, 双方收到通知)
// ============================================================
const reassignVisible = ref(false)
const reassignLoading = ref(false)
const reassignSubmitting = ref(false)
const reassignDetail = ref<FlowInstanceDetail | null>(null)
const reassignTitle = ref('')
const reassignTaskId = ref(0)
const reassignTarget = ref<number | undefined>(undefined)
const reassignComment = ref('')

/** 可改派的待办审批任务 (被委派的代办任务不可改派, 后端同样拦截) */
const reassignTasks = computed(() => (reassignDetail.value?.tasks || []).filter(
  t => t.nodeType === 1 && t.status === 1 && !t.delegateFromId))
const reassignTask = computed(() => reassignTasks.value.find(t => t.id === reassignTaskId.value) || null)

async function openReassign(row: FlowInstanceItem) {
  reassignTitle.value = row.title
  reassignDetail.value = null
  reassignTaskId.value = 0
  reassignTarget.value = undefined
  reassignComment.value = ''
  reassignLoading.value = true
  reassignVisible.value = true
  try {
    reassignDetail.value = await api.instDetail(row.id)
    if (!reassignTasks.value.length) {
      reassignVisible.value = false
      ElMessage.warning('该流程当前没有可改派的待办')
      return
    }
    reassignTaskId.value = reassignTasks.value[0].id
  } catch {
    reassignVisible.value = false
  } finally { reassignLoading.value = false }
}

async function confirmReassign() {
  const task = reassignTask.value
  if (!task) { reassignVisible.value = false; return }
  if (!reassignTarget.value) { ElMessage.warning('请选择新的处理人'); return }
  const target = users.value.find(u => u.id === reassignTarget.value)
  reassignSubmitting.value = true
  try {
    await api.taskTransfer(task.id, reassignTarget.value, reassignComment.value.trim())
    ElMessage.success(`已改派: ${task.assigneeName} → ${target ? userLabel(target) : '新处理人'}`)
    reassignVisible.value = false
    load()
    notifyTodoCountChanged() // 改派改变他人待办分布, 顶栏角标即时刷新
  } catch {} finally { reassignSubmitting.value = false }
}

// ============================================================
// 加签/减签: 拉实例详情取当前待办节点 (条件分支可能多个), 按节点锚定任一待办
// ============================================================
const signVisible = ref(false)
const signMode = ref<'append' | 'reduce'>('append')
const signLoading = ref(false)
const signDetail = ref<FlowInstanceDetail | null>(null)
const signNodeId = ref('')
const signUserIds = ref<number[]>([])
const signComment = ref('')

/** 当前待办审批任务按节点聚合 (保留节点内首次到达顺序) */
const pendingNodes = computed(() => {
  const nodes: { nodeId: string, nodeName: string, signType: number, tasks: FlowTaskItem[] }[] = []
  const byId = new Map<string, (typeof nodes)[number]>()
  for (const t of signDetail.value?.tasks || []) {
    if (t.nodeType !== 1 || t.status !== 1) continue
    let n = byId.get(t.nodeId)
    if (!n) {
      n = { nodeId: t.nodeId, nodeName: t.nodeName, signType: t.signType, tasks: [] }
      byId.set(t.nodeId, n)
      nodes.push(n)
    }
    n.tasks.push(t)
  }
  return nodes
})
const currentNode = computed(() => pendingNodes.value.find(n => n.nodeId === signNodeId.value) || null)
/** 所选节点待办审批人 ID 集 (加签时置灰) */
const nodeAssigneeIds = computed(() => new Set(currentNode.value?.tasks.map(t => t.assigneeId) || []))
/** 锚点任务: 所选节点任一待办 (后端对管理员放行非本人任务) */
const anchorTaskId = computed(() => currentNode.value?.tasks[0]?.id || 0)

function resetSign() {
  signNodeId.value = ''
  signUserIds.value = []
  signComment.value = ''
}

async function openSign(row: FlowInstanceItem, mode: 'append' | 'reduce') {
  resetSign()
  signMode.value = mode
  signLoading.value = true
  signVisible.value = true
  try {
    signDetail.value = await api.instDetail(row.id)
    if (!pendingNodes.value.length) {
      signVisible.value = false
      ElMessage.warning('该流程当前没有待办审批节点')
      return
    }
    signNodeId.value = pendingNodes.value[0].nodeId
  } catch {
    signVisible.value = false
  } finally { signLoading.value = false }
}

async function confirmSign() {
  if (!anchorTaskId.value) { signVisible.value = false; return }
  if (!signUserIds.value.length) {
    ElMessage.warning(signMode.value === 'append' ? '请选择加签人' : '请选择要移除的审批人')
    return
  }
  if (signMode.value === 'reduce' && signUserIds.value.length >= (currentNode.value?.tasks.length || 0)) {
    ElMessage.warning('不能移除全部待办审批人, 至少保留一人')
    return
  }
  signLoading.value = true
  try {
    if (signMode.value === 'append') {
      await api.taskAppend(anchorTaskId.value, signUserIds.value, signComment.value.trim())
      ElMessage.success('已加签, 该节点转为会签')
    } else {
      await api.taskReduce(anchorTaskId.value, signUserIds.value, signComment.value.trim())
      ElMessage.success('已减签')
    }
    signVisible.value = false
    load()
    notifyTodoCountChanged() // 节点人员变化改变待办分布, 顶栏角标即时刷新
  } catch {} finally { signLoading.value = false }
}

// ============================================================
// 终止: 运行中实例立即结束 (待办作废, 不可恢复)
// ============================================================
async function terminate(row: FlowInstanceItem) {
  const r = await ElMessageBox.prompt(
    `终止「${row.title}」? 待办将全部作废, 流程立即结束且不可恢复。`, '终止流程', {
      confirmButtonText: '确认终止',
      cancelButtonText: '取消',
      inputType: 'textarea',
      inputPlaceholder: '终止原因 (选填)',
      type: 'warning',
    }).catch(() => null)
  if (r === null) return
  try {
    await api.instTerminate(row.id, (r.value || '').trim())
    ElMessage.success('已终止流程')
    load()
    loadStats()
    notifyTodoCountChanged() // 终止清空待办, 顶栏角标即时刷新
  } catch {}
}

onMounted(async () => {
  nowTick.value = Date.now()
  load()
  loadStats()
  ticker = setInterval(() => { nowTick.value = Date.now() }, 30000)
  try {
    const opt = await api.options()
    users.value = opt.users || []
  } catch {}
})
// keep-alive 缓存页: 再次进入时刷新 (他处操作可能已改变实例状态与统计);
// 首次进入 onMounted 与 onActivated 会同时触发, 跳过首次 activated 防首屏请求发两遍
let skipFirstActivated = true
onActivated(() => {
  if (skipFirstActivated) { skipFirstActivated = false; return }
  nowTick.value = Date.now(); load(); loadStats()
})
onBeforeUnmount(() => { if (ticker) clearInterval(ticker) })
</script>

<template>
  <div class="page fi">
    <!-- 概览: 全量口径, 运行中/已通过卡片可点击联动状态筛选 -->
    <el-card class="fi-stats" shadow="never">
      <div class="fi-stats__head">
        <div class="fi-stats__title">流程概览</div>
        <div class="fi-stats__meta">{{ statsMeta }}</div>
      </div>
      <FlowStatCards :items="statItems" :active="activeStat" :loading="statsLoading" @select="onStatSelect" />
    </el-card>

    <el-card>
      <el-form inline @submit.prevent>
        <el-form-item label="搜索">
          <el-input v-model="query.keyword" placeholder="标题/流程名/单号" clearable style="width:190px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="流程">
          <el-select v-model="query.flowKey" clearable filterable placeholder="全部" style="width:180px" @change="search">
            <el-option v-for="f in flowOptions" :key="f.flowKey" :label="f.name" :value="f.flowKey" />
          </el-select>
        </el-form-item>
        <el-form-item label="发起人">
          <el-select v-model="query.startUserId" clearable filterable placeholder="全部" style="width:160px" @change="search">
            <el-option v-for="u in users" :key="u.id" :label="userLabel(u)" :value="u.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="发起时间">
          <el-date-picker v-model="query.range" type="datetimerange" clearable
            range-separator="~" start-placeholder="开始" end-placeholder="结束"
            value-format="YYYY-MM-DD HH:mm:ss" style="width:340px" @change="search" />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.statuses" multiple collapse-tags collapse-tags-tooltip clearable
            placeholder="全部" style="width:190px" @change="search">
            <el-option v-for="o in statusOptions" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="resetQuery">重置</el-button>
          <el-button :icon="Download" :loading="exporting"
            title="按当前筛选条件导出 Excel (最多 5000 条)" @click="handleExport">导出</el-button>
        </el-form-item>
      </el-form>

      <el-table v-loading="loading" :data="list" class="fi-table" border stripe>
        <template #empty>
          <el-empty description="暂无流程实例" :image-size="88" />
        </template>
        <!-- 列宽按 1440 宽屏不出现横向滚动取舍 (单元格左右内边距收窄, 时间两行显示), 结束时间与耗时才不会被挤到视口外 -->
        <el-table-column prop="id" label="单号" width="64">
          <template #default="{ row }"><span class="fi-muted">#{{ row.id }}</span></template>
        </el-table-column>
        <el-table-column label="申请标题" min-width="160" show-overflow-tooltip>
          <template #default="{ row }">
            <span class="fi-title" @click="gotoDetail(row)">{{ row.title }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="flowName" label="流程" width="108" show-overflow-tooltip />
        <el-table-column prop="startUserName" label="发起人" width="96" show-overflow-tooltip />
        <el-table-column label="当前节点" min-width="130" show-overflow-tooltip>
          <template #default="{ row }">
            <template v-if="row.status === FLOW_INST.RUNNING">
              <span>{{ row.currentNodes || '-' }}</span>
              <span v-if="row.currentUsers" class="fi-sub-inline"> · {{ row.currentUsers }}</span>
            </template>
            <span v-else class="fi-muted">-</span>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="84">
          <template #default="{ row }">
            <el-tag :type="statusTag(row.status)">{{ statusText(row.status) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="发起时间" width="96">
          <template #default="{ row }">
            <div class="fi-time">{{ timeParts(row.createdAt).d }}<span class="fi-time__t">{{ timeParts(row.createdAt).t }}</span></div>
          </template>
        </el-table-column>
        <el-table-column label="耗时" width="100">
          <template #default="{ row }">
            <span>{{ elapsedText(row) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="结束时间" width="96">
          <template #default="{ row }">
            <div v-if="row.finishedAt" class="fi-time">{{ timeParts(row.finishedAt).d }}<span class="fi-time__t">{{ timeParts(row.finishedAt).t }}</span></div>
            <span v-else class="fi-muted">-</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="190" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" :icon="View" @click="gotoDetail(row)">详情</el-button>
            <el-button link type="primary" :icon="Share" @click="openDiagram(row)">流程图</el-button>
            <template v-if="isAdmin && isRunning(row)">
              <!-- 禁用态按钮不触发鼠标事件, 外包一层 span 让冷却提示仍可悬浮查看 -->
              <el-tooltip :disabled="urgeRemain(row) <= 0" :content="urgeCooldownText(urgeRemain(row))" placement="top">
                <span>
                  <el-button link type="primary" :icon="Bell" :disabled="urgeRemain(row) > 0" @click="handleUrge(row)">催办</el-button>
                </span>
              </el-tooltip>
              <!-- 整个下拉仅管理员可见 (上方 v-if), 菜单项无需再挂权限;
                   另外 el-dropdown-item 是碎片根组件, v-permission 指令对它不生效 -->
              <el-dropdown class="fi-more" trigger="click" @command="(cmd: string) => onMore(cmd, row)">
                <el-button link type="primary">
                  更多<el-icon class="el-icon--right"><ArrowDown /></el-icon>
                </el-button>
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item command="reassign" :icon="Switch">改派</el-dropdown-item>
                    <el-dropdown-item command="append" :icon="Plus">加签</el-dropdown-item>
                    <el-dropdown-item command="reduce" :icon="Minus">减签</el-dropdown-item>
                    <el-dropdown-item command="terminate" :icon="VideoPause" divided>终止流程</el-dropdown-item>
                  </el-dropdown-menu>
                </template>
              </el-dropdown>
            </template>
          </template>
        </el-table-column>
      </el-table>

      <el-pagination v-model:current-page="query.page" v-model:page-size="query.pageSize"
        :total="total" :page-sizes="[10, 20, 50]"
        layout="total, sizes, prev, pager, next, jumper"
        style="margin-top:16px;justify-content:flex-end"
        @current-change="load" @size-change="load" />
    </el-card>

    <!-- 流程图弹窗 (按实例快照渲染, 含节点进度) -->
    <FlowDiagramDialog v-model="diagramVisible" :instance-id="diagramId" />

    <!-- 改派弹窗: 选待办任务 + 新处理人 -->
    <el-dialog v-model="reassignVisible" title="改派" width="500px" append-to-body destroy-on-close>
      <div v-loading="reassignLoading">
        <el-alert type="warning" :closable="false" show-icon style="margin-bottom:14px"
          title="改派后原处理人的待办作废, 由新处理人继续审批; 双方都会收到通知, 操作记入流转记录。" />
        <el-form label-width="90px">
          <el-form-item label="申请">
            <span class="fi-reassign-title">{{ reassignTitle }}</span>
          </el-form-item>
          <el-form-item label="待办任务" required>
            <el-select v-model="reassignTaskId" style="width:100%">
              <el-option v-for="t in reassignTasks" :key="t.id" :value="t.id" :label="`${t.nodeName} · ${t.assigneeName}`" />
            </el-select>
          </el-form-item>
          <el-form-item label="改派给" required>
            <el-select v-model="reassignTarget" filterable placeholder="选择新的处理人" style="width:100%">
              <el-option v-for="u in users" :key="u.id" :label="userLabel(u)" :value="u.id"
                :disabled="u.id === reassignTask?.assigneeId" />
            </el-select>
          </el-form-item>
          <el-form-item label="改派说明">
            <el-input v-model="reassignComment" type="textarea" :rows="3" maxlength="500" show-word-limit
              placeholder="选填, 将随通知发给双方" />
          </el-form-item>
        </el-form>
      </div>
      <template #footer>
        <el-button @click="reassignVisible = false">取消</el-button>
        <el-button type="primary" :loading="reassignSubmitting" @click="confirmReassign">确认改派</el-button>
      </template>
    </el-dialog>

    <!-- 加签/减签弹窗: 选当前待办节点 + 选人 (锚定该节点任一待办任务) -->
    <el-dialog v-model="signVisible" :title="signMode === 'append' ? '加签' : '减签'" width="520px" append-to-body destroy-on-close>
      <div v-loading="signLoading">
        <el-alert type="info" :closable="false" show-icon style="margin-bottom:14px"
          :title="signMode === 'append'
            ? '加签后该节点转为会签: 原审批人与新加人均须同意, 节点才通过; 任一人驳回仍整单退回。'
            : '移除后其待办作废; 已同意的不回退。该节点至少保留一位待办审批人。'" />
        <el-form label-width="90px">
          <el-form-item label="目标节点" required>
            <el-select v-model="signNodeId" style="width:100%">
              <el-option v-for="n in pendingNodes" :key="n.nodeId" :value="n.nodeId"
                :label="`${n.nodeName}（${n.tasks.map(t => t.assigneeName).join('、')}）`" />
            </el-select>
          </el-form-item>
          <el-form-item :label="signMode === 'append' ? '加签给' : '移除谁'" required>
            <el-select v-if="signMode === 'append'" v-model="signUserIds" multiple filterable placeholder="选择要加入的审批人" style="width:100%">
              <el-option v-for="u in users" :key="u.id" :label="userLabel(u)" :value="u.id"
                :disabled="nodeAssigneeIds.has(u.id)" />
            </el-select>
            <el-select v-else v-model="signUserIds" multiple filterable placeholder="选择要移除的审批人" style="width:100%">
              <el-option v-for="t in currentNode?.tasks || []" :key="t.assigneeId" :label="t.assigneeName" :value="t.assigneeId" />
            </el-select>
          </el-form-item>
          <el-form-item label="说明">
            <el-input v-model="signComment" type="textarea" :rows="3" maxlength="500" show-word-limit
              placeholder="选填, 将记入流转记录" />
          </el-form-item>
        </el-form>
      </div>
      <template #footer>
        <el-button @click="signVisible = false">取消</el-button>
        <el-button :type="signMode === 'append' ? 'primary' : 'danger'" :loading="signLoading" @click="confirmSign">
          {{ signMode === 'append' ? '确认加签' : '确认减签' }}
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.fi-stats { margin-bottom: 12px; }
.fi-stats__head {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 12px;
}
.fi-stats__title {
  font-size: 15px;
  font-weight: 600;
  color: var(--el-text-color-primary);
}
.fi-stats__meta {
  flex: 1;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.fi-title {
  color: var(--el-text-color-primary);
  font-weight: 600;
  cursor: pointer;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.fi-title:hover { color: var(--el-color-primary); }
.fi-sub-inline { font-size: 12px; color: var(--el-text-color-regular); }
.fi-muted { color: var(--el-text-color-placeholder); }
/* 列表单元格左右内边距收窄 (默认 12px): 十列在 1440 宽下一屏放下 */
.fi-table :deep(.cell) { padding-left: 8px; padding-right: 8px; }
/* 时间列: 日期 + 时分秒两行 */
.fi-time {
  font-size: 13px;
  line-height: 1.5;
  font-variant-numeric: tabular-nums;
}
.fi-time__t {
  display: block;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.fi-more {
  margin-left: 12px;
  vertical-align: middle;
}
.fi-reassign-title {
  color: var(--el-text-color-primary);
  word-break: break-all;
}
</style>
