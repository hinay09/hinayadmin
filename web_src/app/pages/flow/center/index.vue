<script setup lang="ts">
/**
 * 我的审批中心: 待我审批 / 我已审批 / 我发起的 / 抄送我的 / 草稿箱 五个视角。
 * - 顶部概览卡片 (待办/未读/已办/我发起/待重提/草稿) 可点击直达对应视角与筛选;
 * - 发起申请入口 (分类选流程 + 流程预览 + 存草稿), 我发起的列表支持 再次发起 / 催办(冷却);
 * - 待办支持行内快捷同意、服务端批量同意、停留时长与办理期限超时提示, 抄送支持未读筛选与全部/批量已读;
 * - 各视角支持 流程/时间范围/关键字 筛选与 Excel 导出。
 * 待办/待阅角标与顶栏 TodoBell 共享 useTodoCount 单例, 本页操作后即时同步。
 */
import { computed, onActivated, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  Bell, Check, Search, Select, View, Refresh, RefreshLeft, Plus, Download, Delete, EditPen,
} from '@element-plus/icons-vue'
import {
  useFlowApi, flowInstStatusMap, flowTaskStatusMap, FLOW_INST, urgeRemainMs, urgeCooldownText,
  parseServerTime, humanDuration, parseFormData, avgApproveText,
  type FlowInstanceItem, type FlowInstQuery, type FlowInstScope, type FlowStatsOverview, type FlowStatItem,
} from '~/composables/useApi/flow'
import { useTodoCount } from '~/composables/useTodoCount'
import FlowSubmitDialog from '~/components/flow/FlowSubmitDialog.vue'
import FlowStatCards from '~/components/flow/FlowStatCards.vue'

definePageMeta({ title: '我的审批', keepalive: true })
defineOptions({ name: 'flow-center' })

const api = useFlowApi()
// 与顶栏 TodoBell 共享同一份计数 (页面内操作后 refresh 即全局同步)
const { todo: todoCount, cc: ccCount, refresh: refreshCounts } = useTodoCount()

const scopes = [
  { key: 'todo', label: '待我审批' },
  { key: 'done', label: '我已审批' },
  { key: 'mine', label: '我发起的' },
  { key: 'ccme', label: '抄送我的' },
  { key: 'draft', label: '草稿箱' },
] as const
type Scope = FlowInstScope

const activeTab = ref<Scope>('todo')
const loading = ref(false)
const list = ref<FlowInstanceItem[]>([])
const total = ref(0)
const query = reactive({
  keyword: '',
  statuses: [] as number[],                      // mine: 状态多选
  taskStatus: undefined as number | undefined,   // done: 2/3/6; ccme: 1=未读, 2=已阅
  flowKey: '',
  range: [] as string[],                         // 发起时间范围 [startAt, endAt]
  page: 1,
  pageSize: 10,
})
const selected = ref<FlowInstanceItem[]>([])
const batchRunning = ref(false)
const exporting = ref(false)

/* -------- 概览统计 -------- */

const stats = ref<FlowStatsOverview | null>(null)
const statsLoading = ref(false)

async function loadStats() {
  statsLoading.value = true
  try { stats.value = await api.statsOverview('mine') } catch {} finally { statsLoading.value = false }
}

const statItems = computed<FlowStatItem[]>(() => {
  const s = stats.value
  return [
    { key: 'todo', label: '待我审批', value: s?.myTodo || 0, tone: 'primary',
      hint: s?.overdue ? `${s.overdue} 件已超时` : '', hintType: 'danger' },
    { key: 'ccme', label: '抄送未读', value: s?.myCcUnread || 0, tone: 'warning' },
    { key: 'done', label: '我已处理', value: s?.myDone || 0, tone: 'success' },
    { key: 'mine', label: '我发起的', value: s?.myStarted || 0, tone: 'info',
      hint: s?.myRunning ? `运行中 ${s.myRunning}` : '', hintType: 'info' },
    { key: 'resubmit', label: '待我重提', value: s?.myToResubmit || 0, tone: 'danger',
      hint: '被驳回或已撤回', hintType: 'info' },
    { key: 'draft', label: '草稿箱', value: s?.myDraft || 0, tone: 'info', hint: '未提交的申请', hintType: 'info' },
  ]
})

/** 概览副标题: 本月发起量与我的平均审批耗时 (不足 1 小时按分钟显示, "0.3 小时"不好读) */
const statsMeta = computed(() => {
  const s = stats.value
  if (!s) return ''
  const parts = [`本月我发起 ${s.monthStarted} 件`]
  if (s.avgApproveHours > 0) {
    const avg = avgApproveText(s.avgApproveHours)
    parts.push(`我平均 ${avg.value} ${avg.unit}完成审批`)
  }
  return parts.join(' · ')
})

const flowOptions = computed(() => stats.value?.flowOptions || [])

/** 卡片 → 对应视角 (附带筛选): 待重提 = 我发起的 + 被驳回/已撤回 */
function onStatSelect(key: string) {
  query.statuses = []
  query.taskStatus = undefined
  switch (key) {
    case 'ccme': query.taskStatus = 1; break
    case 'mine': query.statuses = [FLOW_INST.RUNNING]; break
    case 'resubmit': query.statuses = [FLOW_INST.RETURNED, FLOW_INST.WITHDRAWN]; break
  }
  activeTab.value = key === 'resubmit' ? 'mine' : (key as Scope)
  query.page = 1
  load()
}

/** 我发起的: 状态多选 (草稿与旧"已废弃"不在此视角出现) */
const mineStatusOptions = computed(() => Object.entries(flowInstStatusMap)
  .filter(([k]) => k !== String(FLOW_INST.DRAFT) && k !== String(FLOW_INST.REJECTED))
  .map(([k, v]) => ({ value: Number(k), label: v.text })))

const doneResultOptions = [
  { value: 2, label: '我同意的' },
  { value: 3, label: '我驳回的' },
  { value: 6, label: '已失效' },
]

/* -------- 列表 -------- */

function buildQuery(): FlowInstQuery {
  return {
    scope: activeTab.value,
    keyword: query.keyword.trim() || undefined,
    statuses: activeTab.value === 'mine' && query.statuses.length ? query.statuses.join(',') : undefined,
    taskStatus: activeTab.value === 'done' || activeTab.value === 'ccme' ? query.taskStatus : undefined,
    flowKey: query.flowKey || undefined,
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

// 各视角空态文案
const emptyText = computed(() => {
  switch (activeTab.value) {
    case 'todo': return '暂无待我审批的任务, 辛苦啦'
    case 'done': return '暂无已审批记录'
    case 'mine': return '还没有发起过申请, 点击右上角「发起申请」试试'
    case 'draft': return '没有草稿。发起申请时可随时「存草稿」, 稍后在这里继续填写'
    default: return '暂无抄送给我的流程'
  }
})

/** 查询 = 整页刷新: 列表按条件重查, 概览卡片同步重取 (流程筛选下拉也来自这份数据, 新流程才不会缺席) */
function search() {
  query.page = 1
  load()
  loadStats()
}

function switchTab() {
  query.statuses = []
  query.taskStatus = undefined
  query.page = 1
  selected.value = []
  load()
}

function resetQuery() {
  query.keyword = ''
  query.statuses = []
  query.taskStatus = undefined
  query.flowKey = ''
  query.range = []
  query.page = 1
  load()
}

function statusTag(s: number) { return flowInstStatusMap[s]?.tag || 'info' }
function statusText(s: number) { return flowInstStatusMap[s]?.text || '未知' }

function gotoDetail(id: number) {
  navigateTo({ path: '/flow/detail', query: { id: String(id) } })
}

/* -------- 时间相关 (停留时长 / 办理期限 / 催办冷却) -------- */


// 滴答时钟: 停留时长/剩余期限/催办冷却随时间刷新。初值 0, 挂载后才取当前时间 ——
// 服务端渲染阶段不输出随时间变化的值, 避免水合不一致 (取值为 0 时各函数返回空)
const nowTick = ref(0)
let ticker: ReturnType<typeof setInterval> | null = null

function waitDuration(s?: string | null): string {
  const t = parseServerTime(s)
  if (t == null) return '-'
  return nowTick.value ? humanDuration(nowTick.value - t) : ''
}

// 未配置办理期限的待办: 超 48 小时未处理视为积压, 标红提示
function isStagnant(s?: string | null): boolean {
  const t = parseServerTime(s)
  return t != null && nowTick.value > 0 && nowTick.value - t > 48 * 3600 * 1000
}

function fmtShort(s?: string | null): string {
  return s ? s.slice(5, 16) : '-'
}

/** 办理期限提示 (节点配置了期限才有): 已超时 / 剩余时间 */
function dueInfo(due?: string | null): { text: string, type: 'danger' | 'warning' | 'info' } | null {
  const t = parseServerTime(due)
  if (t == null || !nowTick.value) return null
  const hours = (t - nowTick.value) / 3600000
  if (hours <= 0) return { text: '已超时', type: 'danger' }
  if (hours < 24) return { text: `剩余 ${Math.max(1, Math.round(hours))} 小时`, type: 'warning' }
  return { text: `剩余 ${Math.floor(hours / 24)} 天`, type: 'info' }
}

/** 距离可再次催办的剩余毫秒 (依赖 nowTick 以随时间刷新) */
function urgeRemain(row: FlowInstanceItem): number {
  if (!nowTick.value) return 0
  return urgeRemainMs(row.lastUrgeAt)
}


/* -------- 批量操作 -------- */

function onSelectionChange(rows: FlowInstanceItem[]) { selected.value = rows }

// 抄送视角仅未读行可勾选 (已阅无需再标)
function ccSelectable(row: FlowInstanceItem): boolean {
  return activeTab.value !== 'ccme' || row.taskStatus === 1
}

function ccRowClass({ row }: { row: FlowInstanceItem }): string {
  return activeTab.value === 'ccme' && row.taskStatus === 1 ? 'cc-unread-row' : ''
}

function esc(s: string): string {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
}

// 批量结果提示: 全部成功用轻提示, 部分失败弹框逐条列出
function reportBatchResult(ok: number, fails: string[], action: string) {
  if (fails.length === 0) {
    ElMessage.success(`已${action} ${ok} 条`)
    return
  }
  const html = `成功 ${ok} 条, 失败 ${fails.length} 条:<br>${fails.map(f => esc(f)).join('<br>')}`
  ElMessageBox.alert(html, `${action}结果`, { dangerouslyUseHTMLString: true, type: 'warning' }).catch(() => {})
}

// 批量同意走服务端批量接口 (一次请求, 逐条独立事务), 按返回的失败明细逐条提示
async function handleBatchApprove() {
  const rows = selected.value.filter(r => r.taskId)
  if (!rows.length) return
  const r = await ElMessageBox.prompt(`将批量同意所选 ${rows.length} 条待办审批。`, '批量同意', {
    confirmButtonText: '确定同意',
    cancelButtonText: '取消',
    inputType: 'textarea',
    inputPlaceholder: '审批意见 (选填, 应用于全部所选)',
  }).catch(() => null)
  if (r === null) return
  const comment = (r.value || '').trim()
  const titleByTask = new Map(rows.map(row => [row.taskId, row.title]))
  batchRunning.value = true
  let ok = 0
  const fails: string[] = []
  try {
    const res = await api.taskBatchApprove(rows.map(row => row.taskId), comment, { silent: true })
    ok = res?.success || 0
    for (const f of res?.failures || []) {
      fails.push(`「${titleByTask.get(f.taskId) || `任务 ${f.taskId}`}」: ${f.error || '失败'}`)
    }
  } finally { batchRunning.value = false }
  reportBatchResult(ok, fails, '同意')
  load()
  loadStats()
  refreshCounts()
}

async function handleBatchRead() {
  const rows = selected.value.filter(r => r.taskId && r.taskStatus === 1)
  if (!rows.length) {
    ElMessage.info('所选没有未读的抄送')
    return
  }
  batchRunning.value = true
  let ok = 0
  const fails: string[] = []
  try {
    for (const row of rows) {
      try {
        await api.taskRead(row.taskId, { silent: true })
        ok++
      } catch (e: any) {
        fails.push(`「${row.title}」: ${e?.message || '失败'}`)
      }
    }
  } finally { batchRunning.value = false }
  reportBatchResult(ok, fails, '标记已读')
  load()
  loadStats()
  refreshCounts()
}

/** 抄送全部已读: 当前用户名下全部未读抄送一次标记 (不限当前页/筛选) */
async function handleReadAll() {
  // 没有未读时按钮已置灰; 兜底提示, 不发请求
  if (!(stats.value?.myCcUnread || 0)) { ElMessage.info('没有未读的抄送'); return }
  try {
    const res = await api.taskReadAll()
    const n = res?.affected || 0
    if (n > 0) ElMessage.success(`已全部标记为已读 (${n} 条)`)
    else ElMessage.info('没有未读的抄送')
    load()
    loadStats()
    refreshCounts()
  } catch {}
}

async function handleExport() {
  exporting.value = true
  try {
    await api.instExport(buildQuery())
    ElMessage.success('导出成功')
  } catch {
    ElMessage.error('导出失败')
  } finally { exporting.value = false }
}

/* -------- 单条操作 -------- */

// 待办行内快捷同意: 不必进详情页, 确认后直接通过 (需要填意见/驳回时仍走详情页)
async function handleQuickApprove(row: FlowInstanceItem) {
  if (!row.taskId) return
  const ok = await ElMessageBox.confirm(`同意「${row.title}」?`, '快捷同意', { type: 'info', confirmButtonText: '同意' })
    .then(() => true).catch(() => false)
  if (!ok) return
  try {
    await api.taskApprove(row.taskId, '', { silent: true })
    ElMessage.success('已同意')
    load()
    loadStats()
    refreshCounts()
  } catch {}
}

async function handleCancel(row: FlowInstanceItem) {
  const ok = await ElMessageBox.confirm(`撤销「${row.title}」? 未处理的待办将全部作废。`, '撤销确认', { type: 'warning' })
    .then(() => true).catch(() => false)
  if (!ok) return
  try {
    await api.instCancel(row.id)
    ElMessage.success('已撤销')
    load()
    loadStats()
    refreshCounts()
  } catch {}
}

async function handleRead(row: FlowInstanceItem) {
  if (!row.taskId || row.taskStatus !== 1) return
  try {
    await api.taskRead(row.taskId)
    load()
    loadStats()
    refreshCounts()
  } catch {}
}

async function handleUrge(row: FlowInstanceItem) {
  if (urgeRemain(row) > 0) return
  const r = await ElMessageBox.prompt('将向当前待办审批人发送催办提醒 (10 分钟内限一次)。', '催办', {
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

/* -------- 发起申请 / 草稿 / 再次发起 -------- */

const startVisible = ref(false)
const startDefId = ref(0)
const startDraftId = ref(0)
const startTitle = ref('')
const startFormData = ref<Record<string, any> | undefined>()
const startSelfSelects = ref<Record<string, number[]> | undefined>()

function openStart() {
  startDefId.value = 0
  startDraftId.value = 0
  startTitle.value = ''
  startFormData.value = undefined
  startSelfSelects.value = undefined
  startVisible.value = true
}

/** 草稿续填: 带上已存的标题/表单/自选人, 提交时草稿原行转正 */
async function openDraft(row: FlowInstanceItem) {
  try {
    const d = await api.instDetail(row.id)
    startDraftId.value = row.id
    startDefId.value = row.definitionId
    startTitle.value = row.title || ''
    startFormData.value = parseFormData(d.formData)
    startSelfSelects.value = d.prevSelfSelects || {}
    startVisible.value = true
  } catch {}
}

/** 再次发起: 沿用原单的流程/表单/自选人作为新申请的默认内容 (标题默认取流程名) */
async function openAgain(row: FlowInstanceItem) {
  try {
    const d = await api.instDetail(row.id)
    startDraftId.value = 0
    startDefId.value = row.definitionId
    startTitle.value = ''
    startFormData.value = parseFormData(d.formData)
    startSelfSelects.value = d.prevSelfSelects || {}
    startVisible.value = true
  } catch {}
}

async function handleDeleteDraft(row: FlowInstanceItem) {
  const ok = await ElMessageBox.confirm(`删除草稿「${row.title || '未命名'}」? 删除后不可恢复。`, '删除草稿', { type: 'warning' })
    .then(() => true).catch(() => false)
  if (!ok) return
  try {
    await api.instDraftDelete(row.id)
    ElMessage.success('已删除')
    load()
    loadStats()
  } catch {}
}

function afterStartChange() {
  load()
  loadStats()
  refreshCounts()
}

/** 存草稿后: 切到草稿箱让人当场看到这张草稿 (已在草稿箱则只刷新; 切页签由 tab-change 触发列表加载) */
function afterDraftSaved() {
  if (activeTab.value === 'draft') load()
  else activeTab.value = 'draft'
  loadStats()
  refreshCounts()
}

onMounted(() => {
  nowTick.value = Date.now()
  load()
  loadStats()
  refreshCounts()
  ticker = setInterval(() => { nowTick.value = Date.now() }, 30000)
})
// keep-alive 缓存页: 再次进入时刷新 (列表/统计/角标可能已被他处操作改变);
// 首次进入 onMounted 与 onActivated 会同时触发, 跳过首次 activated 防首屏请求发两遍
let skipFirstActivated = true
onActivated(() => {
  if (skipFirstActivated) { skipFirstActivated = false; return }
  nowTick.value = Date.now(); load(); loadStats(); refreshCounts()
})
onBeforeUnmount(() => { if (ticker) clearInterval(ticker) })
</script>

<template>
  <div class="page">
    <el-card shadow="never" class="fc-stats">
      <div class="fc-stats-head">
        <span class="fc-stats-title">流程概览</span>
        <span v-if="statsMeta" class="fc-stats-meta">{{ statsMeta }}</span>
        <el-button v-permission="'flow:instance:start'" type="primary" :icon="Plus" @click="openStart">发起申请</el-button>
      </div>
      <FlowStatCards :items="statItems" :active="activeTab" :loading="statsLoading" @select="onStatSelect" />
    </el-card>

    <el-card>
      <el-tabs v-model="activeTab" @tab-change="switchTab">
        <el-tab-pane name="todo">
          <template #label>
            待我审批<el-badge v-if="todoCount" :value="todoCount" style="margin-left:6px" />
          </template>
        </el-tab-pane>
        <el-tab-pane label="我已审批" name="done" />
        <el-tab-pane label="我发起的" name="mine" />
        <el-tab-pane name="ccme">
          <template #label>
            抄送我的<el-badge v-if="ccCount" :value="ccCount" style="margin-left:6px" />
          </template>
        </el-tab-pane>
        <el-tab-pane name="draft">
          <template #label>
            草稿箱<el-badge v-if="stats?.myDraft" :value="stats.myDraft" type="info" style="margin-left:6px" />
          </template>
        </el-tab-pane>
      </el-tabs>

      <el-form inline @submit.prevent>
        <el-form-item label="搜索">
          <el-input v-model="query.keyword" placeholder="标题/流程名/单号" clearable style="width:190px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item v-if="activeTab !== 'draft'" label="流程">
          <el-select v-model="query.flowKey" clearable filterable placeholder="全部" style="width:180px" @change="search">
            <el-option v-for="f in flowOptions" :key="f.flowKey" :label="f.name" :value="f.flowKey" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="activeTab !== 'draft'" label="发起时间">
          <el-date-picker v-model="query.range" type="datetimerange" clearable
            range-separator="~" start-placeholder="开始" end-placeholder="结束"
            value-format="YYYY-MM-DD HH:mm:ss" style="width:340px" @change="search" />
        </el-form-item>
        <el-form-item v-if="activeTab === 'mine'" label="状态">
          <el-select v-model="query.statuses" multiple collapse-tags collapse-tags-tooltip clearable
            placeholder="全部" style="width:200px" @change="search">
            <el-option v-for="o in mineStatusOptions" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="activeTab === 'done'" label="我的处理">
          <el-select v-model="query.taskStatus" clearable placeholder="全部" style="width:130px" @change="search">
            <el-option v-for="o in doneResultOptions" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="activeTab === 'ccme'" label="阅读">
          <el-select v-model="query.taskStatus" clearable placeholder="全部" style="width:110px" @change="search">
            <el-option label="未读" :value="1" />
            <el-option label="已阅" :value="2" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="resetQuery">重置</el-button>
          <el-button v-if="activeTab !== 'draft'" :icon="Download" :loading="exporting" @click="handleExport">导出</el-button>
        </el-form-item>
      </el-form>

      <div v-if="activeTab === 'todo' || activeTab === 'ccme' || activeTab === 'draft'" class="batch-bar">
        <el-button v-if="activeTab === 'todo'" type="success" :icon="Check"
          :disabled="!selected.length" :loading="batchRunning" @click="handleBatchApprove">
          批量同意{{ selected.length ? ` (${selected.length})` : '' }}
        </el-button>
        <template v-if="activeTab === 'ccme'">
          <el-button :icon="View" :disabled="!ccCount" @click="handleReadAll">全部已读</el-button>
          <el-button type="primary" :disabled="!selected.length" :loading="batchRunning" @click="handleBatchRead">
            批量已读{{ selected.length ? ` (${selected.length})` : '' }}
          </el-button>
        </template>
      </div>

      <el-table v-loading="loading" :data="list" border stripe
        :row-class-name="ccRowClass" @selection-change="onSelectionChange">
        <template #empty>
          <el-empty :description="emptyText" :image-size="88" />
        </template>
        <el-table-column v-if="activeTab === 'todo' || activeTab === 'ccme'"
          type="selection" width="42" :selectable="ccSelectable" />
        <el-table-column label="申请" min-width="230">
          <template #default="{ row }">
            <div class="fc-title" @click="gotoDetail(row.id)">{{ row.title || '（未命名）' }}</div>
            <div class="fc-sub">#{{ row.id }} · {{ row.flowName }}</div>
          </template>
        </el-table-column>
        <el-table-column v-if="activeTab !== 'draft'" prop="startUserName" label="发起人" width="100" show-overflow-tooltip />

        <!-- 待我审批: 当前节点 / 停留时长 / 办理期限 -->
        <template v-if="activeTab === 'todo'">
          <el-table-column prop="currentNodes" label="当前节点" width="120" show-overflow-tooltip />
          <el-table-column label="等待时长" width="120">
            <template #default="{ row }">
              <el-tooltip :content="`到达时间 ${row.taskReceiveTime || '-'}`" placement="top">
                <span :class="{ 'wait-overdue': isStagnant(row.taskReceiveTime) }">{{ waitDuration(row.taskReceiveTime) }}</span>
              </el-tooltip>
            </template>
          </el-table-column>
          <el-table-column label="办理期限" width="150">
            <template #default="{ row }">
              <template v-if="row.dueTime">
                <span class="fc-sub-inline">{{ fmtShort(row.dueTime) }}</span>
                <el-tag v-if="dueInfo(row.dueTime)" size="small" :type="dueInfo(row.dueTime)!.type" effect="light" style="margin-left:4px">
                  {{ dueInfo(row.dueTime)!.text }}
                </el-tag>
              </template>
              <span v-else class="fc-muted">不限</span>
            </template>
          </el-table-column>
        </template>

        <!-- 我已审批: 我的处理结果 / 意见 / 时间 + 流程状态 -->
        <template v-if="activeTab === 'done'">
          <el-table-column label="我的处理" width="96">
            <template #default="{ row }">
              <el-tag :type="flowTaskStatusMap[row.taskStatus]?.tag || 'info'">
                {{ flowTaskStatusMap[row.taskStatus]?.text || '-' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="我的意见" min-width="150" show-overflow-tooltip>
            <template #default="{ row }">
              <span v-if="row.myComment">{{ row.myComment }}</span>
              <span v-else class="fc-muted">未填写</span>
            </template>
          </el-table-column>
          <el-table-column label="处理时间" width="160">
            <template #default="{ row }">{{ row.myActedAt || '-' }}</template>
          </el-table-column>
        </template>

        <el-table-column v-if="activeTab === 'mine' || activeTab === 'done'" label="状态" width="90">
          <template #default="{ row }">
            <el-tag :type="statusTag(row.status)">{{ statusText(row.status) }}</el-tag>
          </template>
        </el-table-column>

        <!-- 我发起的: 当前进行到哪 / 谁在处理 / 最近催办 -->
        <template v-if="activeTab === 'mine'">
          <el-table-column label="当前进度" min-width="170" show-overflow-tooltip>
            <template #default="{ row }">
              <template v-if="row.status === FLOW_INST.RUNNING">
                <div>{{ row.currentNodes || '-' }}</div>
                <div class="fc-sub">{{ row.currentUsers || ' ' }}</div>
              </template>
              <span v-else class="fc-muted">—</span>
            </template>
          </el-table-column>
          <el-table-column label="最近催办" width="120">
            <template #default="{ row }">
              <span v-if="row.lastUrgeAt">{{ fmtShort(row.lastUrgeAt) }}</span>
              <span v-else class="fc-muted">—</span>
            </template>
          </el-table-column>
        </template>

        <!-- 抄送我的: 抄送时间 / 阅读状态 -->
        <template v-if="activeTab === 'ccme'">
          <el-table-column label="抄送时间" width="160">
            <template #default="{ row }">{{ row.taskReceiveTime || '-' }}</template>
          </el-table-column>
          <el-table-column label="阅读状态" width="90">
            <template #default="{ row }">
              <el-tag v-if="row.taskStatus === 1" type="danger">未读</el-tag>
              <el-tag v-else type="info">已阅</el-tag>
            </template>
          </el-table-column>
        </template>

        <el-table-column v-if="activeTab === 'mine' || activeTab === 'done' || activeTab === 'ccme'" label="发起时间" width="160">
          <template #default="{ row }">{{ row.createdAt }}</template>
        </el-table-column>
        <el-table-column v-if="activeTab === 'draft'" label="最近保存" width="160">
          <template #default="{ row }">{{ row.updatedAt || row.createdAt }}</template>
        </el-table-column>
        <el-table-column v-if="activeTab === 'done' || activeTab === 'ccme'" label="结束时间" width="160">
          <template #default="{ row }">{{ row.finishedAt || '-' }}</template>
        </el-table-column>

        <el-table-column label="操作" :width="activeTab === 'mine' ? 270 : activeTab === 'draft' ? 150 : 160" fixed="right">
          <template #default="{ row }">
            <template v-if="activeTab === 'draft'">
              <el-button link type="primary" :icon="EditPen" @click="openDraft(row)">继续填写</el-button>
              <el-button link type="danger" :icon="Delete" @click="handleDeleteDraft(row)">删除</el-button>
            </template>
            <template v-else>
              <el-button link type="primary" :icon="View" @click="gotoDetail(row.id)">
                {{ activeTab === 'todo' ? '去审批' : activeTab === 'mine' && (row.status === FLOW_INST.RETURNED || row.status === FLOW_INST.CANCELED || row.status === FLOW_INST.WITHDRAWN) ? '重新提交' : '详情' }}
              </el-button>
              <el-button v-if="activeTab === 'todo' && row.taskId" v-permission="'flow:task:handle'"
                link type="success" :icon="Select" @click="handleQuickApprove(row)">同意</el-button>
              <template v-if="activeTab === 'mine'">
                <el-button v-if="row.status === FLOW_INST.RUNNING || row.status === FLOW_INST.RETURNED || row.status === FLOW_INST.WITHDRAWN"
                  v-permission="'flow:instance:cancel'" link type="warning" :icon="RefreshLeft" @click="handleCancel(row)">撤销</el-button>
                <el-tooltip v-if="row.status === FLOW_INST.RUNNING" :disabled="urgeRemain(row) <= 0" :content="urgeCooldownText(urgeRemain(row))" placement="top">
                  <span>
                    <el-button link type="primary" :icon="Bell" :disabled="urgeRemain(row) > 0" @click="handleUrge(row)">催办</el-button>
                  </span>
                </el-tooltip>
                <el-button link :icon="Plus" @click="openAgain(row)">再次发起</el-button>
              </template>
              <el-button v-if="activeTab === 'ccme' && row.taskStatus === 1" link type="success" @click="handleRead(row)">标记已读</el-button>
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

    <!-- 发起申请 / 草稿续填 / 再次发起 (预填流程、表单与自选人) -->
    <FlowSubmitDialog v-model="startVisible" :definition-id="startDefId" :draft-id="startDraftId"
      :title="startTitle" :form-data="startFormData" :self-selects="startSelfSelects"
      @submitted="afterStartChange" @draft-saved="afterDraftSaved" />
  </div>
</template>

<style scoped>
.fc-stats { margin-bottom: 12px; }
.fc-stats-head {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 12px;
}
.fc-stats-title {
  font-size: 15px;
  font-weight: 600;
  color: var(--el-text-color-primary);
}
.fc-stats-meta {
  flex: 1;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.batch-bar {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
  margin: 2px 0 12px;
}

.fc-title {
  color: var(--el-text-color-primary);
  font-weight: 600;
  cursor: pointer;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.fc-title:hover { color: var(--el-color-primary); }
.fc-sub {
  font-size: 12px;
  line-height: 1.5;
  color: var(--el-text-color-secondary);
}
.fc-sub-inline { font-size: 12px; color: var(--el-text-color-regular); }
.fc-muted { color: var(--el-text-color-placeholder); }

.wait-overdue {
  color: var(--el-color-danger);
  font-weight: 600;
}

/* 抄送未读行浅色高亮 (el-table 斑马纹在单元格上, 需 !important 覆盖) */
:deep(.cc-unread-row .el-table__cell) {
  background: var(--el-color-primary-light-9) !important;
}
</style>
