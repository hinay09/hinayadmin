<script setup lang="ts">
/**
 * 流程实例详情: 状态头图 + 审批操作/重新提交/草稿续填 + 流程进度 (按实际路径) + 申请表单 + 流转时间线 (含评论) + 任务明细。
 * 驳回语义: 退回发起人 (实例不终止), 发起人在本页修改表单后可重新提交 (流程从头重走) 或撤销;
 * 撤销后发起人仍可修改表单重新提交 (复用实例快照, 历史轮次保留)。
 * 体验增强: 常用意见快捷填入、催办冷却倒计时、管理员改派、参与者评论、打印/另存 PDF、草稿续填。
 * 路由 path 固定 (仅 query.id 变化): 同一路由下换实例时组件实例被复用, 靠 watch(instanceId) 重载, 不能只依赖 onMounted。
 * 标签栏的"流程详情"标签只记路径不带单号: 再点它进入时回到本会话上次查看的那一单, 没有记录则引导回列表。
 */
import { computed, nextTick, onActivated, onBeforeUnmount, onDeactivated, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  ArrowDown, ArrowLeft, Bell, Check, CircleCheck, CircleClose, Clock, Close, Connection, Delete, Document,
  EditPen, Minus, Plus, Position, Printer, Promotion, RefreshLeft, Share, Stamp, Switch, VideoPause, Warning,
} from '@element-plus/icons-vue'
import { useUserStore } from '~/stores/user'
import {
  useFlowApi, flowInstStatusMap, flowTaskStatusMap, flowActionMap, collectSelfSelectNodes,
  flowStatesWithRecords, flowEndState, parseFileItems, parseServerTime, humanDuration, urgeRemainMs,
  urgeCooldownText, FLOW_INST, FLOW_TASK, FLOW_SIGN,
  type FlowFileItem, type FlowFormField, type FlowInstanceDetail, type FlowNode, type FlowRecordItem,
  type FlowTaskItem, type FlowUserOption,
} from '~/composables/useApi/flow'
import { notifyTodoCountChanged } from '~/composables/useTodoCount'
import FormRender from '~/components/flow/FormRender.vue'
import FlowDiagram from '~/components/flow/FlowDiagram.vue'
import FlowCommentPresets from '~/components/flow/FlowCommentPresets.vue'
import FlowSubmitDialog from '~/components/flow/FlowSubmitDialog.vue'

definePageMeta({ title: '流程详情' })
defineOptions({ name: 'flow-detail' })

const route = useRoute()
const router = useRouter()
const api = useFlowApi()
const userStore = useUserStore()
const isAdmin = computed(() => userStore.isAdmin)
// 当前用户 ID 取 userInfo.userId (LoginUser 的字段名; 曾经误写成 .id 恒为 undefined)
const myUserId = computed(() => userStore.userInfo?.userId || 0)

const instanceId = computed(() => Number(route.query.id || 0))
const detail = ref<FlowInstanceDetail | null>(null)
const loading = ref(false)
/** 加载失败说明 (单号不存在/已删除/无权限): 展示为空态 + 重试, 不停留在骨架屏 */
const loadError = ref('')
const comment = ref('')
const acting = ref(false)

const users = ref<FlowUserOption[]>([])

const inst = computed(() => detail.value?.instance || null)
const isDraft = computed(() => (inst.value?.status ?? -1) === FLOW_INST.DRAFT)
const isMine = computed(() => !!inst.value && inst.value.startUserId === myUserId.value)

const fields = computed<FlowFormField[]>(() => parseSafe(detail.value?.formConf || '', []))
const formData = computed<Record<string, any>>(() => parseSafe(detail.value?.formData || '', {}))
const flowRoot = computed<FlowNode | null>(() => parseSafe<FlowNode | null>(detail.value?.flowConf || '', null))
const selfSelectNodes = computed(() => collectSelfSelectNodes(flowRoot.value))
const statusText = computed(() => flowInstStatusMap[inst.value?.status ?? -1]?.text || '未知')
/** 最近一次驳回意见 (退回态提示) */
const lastRejectComment = computed(() => {
  const rs = detail.value?.records || []
  for (let i = rs.length - 1; i >= 0; i--) {
    if (rs[i].action === 'reject') return rs[i]
  }
  return null
})

/** 头图主题: 按实例状态着色 */
const heroTone = computed(() => {
  const s = inst.value?.status ?? 0
  if (s === FLOW_INST.DRAFT) return 'draft'
  if (s === FLOW_INST.RUNNING) return 'run'
  if (s === FLOW_INST.APPROVED) return 'ok'
  if (s === FLOW_INST.RETURNED || s === FLOW_INST.WITHDRAWN) return 'back'
  if (s === FLOW_INST.TERMINATED) return 'stop'
  return 'off'
})

// ============================================================
// 流程进度: 只读流程图, 节点着色来自任务聚合 + 自动通过记录 (公共辅助函数)
// ============================================================
const diagStates = computed(() => flowStatesWithRecords(detail.value?.tasks || [], detail.value?.records || []))
const diagEnd = computed(() => flowEndState(inst.value?.status ?? 0))
/** 未到达节点的规则文案 ("之后谁来审"): 只对未结束的流程展示, 已结束的流程未经过节点保持"未经过" */
const previewMap = computed<Record<string, string>>(() => {
  const s = inst.value?.status ?? 0
  if (s === FLOW_INST.APPROVED || s === FLOW_INST.TERMINATED || s === FLOW_INST.CANCELED) return {}
  return Object.fromEntries((detail.value?.nodeTexts || []).map(n => [n.nodeId, n.text]))
})

// ============================================================
// 滴答时钟 (催办冷却倒计时 / 待办停留时长 / 超时标识)
// ============================================================
// 初值 0, 挂载后才取当前时间 —— 服务端渲染阶段不输出随时间变化的值, 避免水合不一致
const nowTick = ref(0)
let timer: ReturnType<typeof setTimeout> | null = null

/** 催办冷却中每秒刷新, 可催办后降到 30 秒 (顺带刷新待办停留时长) */
function schedule() {
  if (timer) clearTimeout(timer)
  timer = setTimeout(() => { nowTick.value = Date.now(); schedule() }, urgeRemain() > 0 ? 1000 : 30000)
}
function stopTicker() {
  if (timer) { clearTimeout(timer); timer = null }
}

/** 距离可再次催办的剩余毫秒数 (0=现在可催办) */
function urgeRemain(): number {
  if (!nowTick.value) return 0
  return urgeRemainMs(detail.value?.lastUrgeAt)
}
/** 冷却倒计时 mm:ss */
function urgeClock(): string {
  const secs = Math.max(0, Math.ceil(urgeRemain() / 1000))
  return `${String(Math.floor(secs / 60)).padStart(2, '0')}:${String(secs % 60).padStart(2, '0')}`
}

// ============================================================
// 其余展示辅助
// ============================================================
function shortTime(s?: string | null) { return s ? s.slice(0, 16) : '' }

function userLabel(u: FlowUserOption) {
  const base = u.nickname || u.username
  return u.orgName ? `${base} (${u.orgName})` : base
}

/** 返回: 详情页入口有多处 (我的审批/实例管理/流程定义/业务页), 有站内来路则回上一页;
 *  直接打开/新标签进入 (无来路) 时兜底回我的审批 */
function goBack() {
  if (window.history.state?.back) router.back()
  else navigateTo('/flow/center')
}

function goCenter() {
  navigateTo('/flow/center')
}

/** 本会话最近查看的实例 (sessionStorage, 仅前端): 标签栏的"流程详情"标签不带单号, 再点它时据此回到上一单 */
const LAST_VIEW_KEY = 'hinay_flow_detail_last'

/** URL 没有单号时恢复上次查看的实例。只在客户端挂载后执行 —— 服务端按 URL 原样渲染, 不参与水合 */
function restoreLastInstance() {
  if (instanceId.value || !import.meta.client) return
  const last = Number(sessionStorage.getItem(LAST_VIEW_KEY) || 0)
  if (last) router.replace({ path: route.path, query: { ...route.query, id: String(last) } })
}

/** 表单只读展示值 */
function displayValue(key: string) {
  const v = formData.value?.[key]
  return v === undefined || v === null || v === '' ? '-' : String(v)
}

/** 图片/附件字段归一化值 */
function fileItems(key: string): FlowFileItem[] {
  return parseFileItems(formData.value?.[key])
}

/** 时间线头像首字 */
function avatarChar(name: string, operatorId: number) {
  return operatorId === 0 ? '系' : (name || '?').slice(0, 1)
}

/** 时间线动作配色 */
function recTone(a: string) {
  if (a === 'approve' || a === 'finish' || a === 'timeoutApprove' || a === 'autoApprove') return 'ok'
  if (a === 'reject') return 'danger'
  if (a === 'resubmit' || a === 'back' || a === 'urge' || a === 'reduce' || a === 'withdraw' || a === 'timeoutRemind') return 'warn'
  if (a === 'cancel' || a === 'terminate') return 'off'
  return 'run'
}

// ---- 流转记录: 默认只展示最近 30 条, 更早的按需展开; 打印时始终输出全量 ----
const RECORDS_PREVIEW = 30
/** 打印态 (打印按钮或 Ctrl+P 触发): 折叠内容在打印前全部展开 */
const printing = ref(false)
const showAllRecords = ref(false)
const allRecords = computed<FlowRecordItem[]>(() => detail.value?.records || [])
const hiddenRecords = computed(() => Math.max(0, allRecords.value.length - RECORDS_PREVIEW))
const recordsShown = computed<FlowRecordItem[]>(() =>
  (showAllRecords.value || printing.value) ? allRecords.value : allRecords.value.slice(-RECORDS_PREVIEW))

function onBeforePrint() { printing.value = true }
function onAfterPrint() { printing.value = false }

// ---- 打印 ----
const printedAt = ref('')

function doPrint() {
  const d = new Date()
  const p = (n: number) => String(n).padStart(2, '0')
  printedAt.value = `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
  printing.value = true
  // 等折叠记录等按打印态渲染完成后再调起打印对话框 (浏览器里可直接"另存为 PDF")
  nextTick(() => window.print())
}

/** 重新提交卡片文案: 被驳回 / 已撤回 / 已撤销 三种可重提状态 */
const resubmitTitle = computed(() => {
  const s = inst.value?.status
  if (s === FLOW_INST.CANCELED) return '流程已撤销, 修改后可重新提交'
  if (s === FLOW_INST.WITHDRAWN) return '流程已撤回, 修改后可重新提交'
  return '被驳回, 修改后重新提交'
})

/** 重新提交表单 (退回态/已撤销态编辑) */
const resubmitForm = reactive({
  data: {} as Record<string, any>,
  selfSelects: {} as Record<string, number[]>,
})
const resubmitting = ref(false)

function parseSafe<T>(s: string, fallback: T): T {
  try { return s ? JSON.parse(s) as T : fallback } catch { return fallback }
}

// ============================================================
// 加载 (keep-alive 下同一组件实例被复用: 换实例 / 回到本页都要刷新)
// ============================================================
/** 最近一次发起加载的实例ID, 用于去重 (路由 watch 与 onActivated 可能先后触发) */
let requestedId = 0

async function load(autoRead = false) {
  if (!instanceId.value) return
  const changed = requestedId !== instanceId.value
  requestedId = instanceId.value
  loading.value = true
  loadError.value = ''
  try {
    detail.value = await api.instDetail(instanceId.value)
    if (import.meta.client) sessionStorage.setItem(LAST_VIEW_KEY, String(instanceId.value))
    // 抄送待阅: 打开详情自动标记已读
    if (autoRead && detail.value.myCcTaskId) {
      try {
        await api.taskRead(detail.value.myCcTaskId)
        detail.value = await api.instDetail(instanceId.value)
      } catch {}
    }
    // 重提表单初始化: 表单数据 + 上轮自选审批人回填
    resubmitForm.data = { ...formData.value }
    resubmitForm.selfSelects = {}
    for (const [k, v] of Object.entries(detail.value.prevSelfSelects || {})) {
      resubmitForm.selfSelects[k] = [...(v || [])]
    }
    if (changed) { showAllRecords.value = false; commentInput.value = '' }
  } catch (e) {
    // 不存在/已删除/无权限: 清掉上一单的残留数据, 由模板展示空态 (请求层已弹出具体原因)
    detail.value = null
    loadError.value = (e as Error)?.message || '加载失败'
  } finally {
    loading.value = false
    schedule()
  }
}

/** 路由参数变化 (同一路由下换实例) 时重载 */
function ensureCurrent() {
  const id = instanceId.value
  if (!id || requestedId === id) return
  load(true)
}

async function act(approve: boolean) {
  const taskId = detail.value?.myPendingTaskId
  if (!taskId) return
  if (!approve) { openReject(); return }
  await ElMessageBox.confirm('同意该申请?', '同意', { type: 'info' })
  acting.value = true
  try {
    await api.taskApprove(taskId, comment.value)
    ElMessage.success('已同意')
    comment.value = ''
    load()
    notifyTodoCountChanged() // 动作改变待办分布, 顶栏角标即时刷新
  } catch {} finally { acting.value = false }
}

// ============================================================
// 驳回: 可选退回发起人 (修改后重提) 或退回到某个已审批节点
// ============================================================
const rejectVisible = ref(false)
const rejectTarget = ref('')
const rejectComment = ref('')

function openReject() {
  rejectTarget.value = ''
  // 顶部已填的审批意见带入驳回弹窗, 避免重复输入; 弹窗内可再修改
  rejectComment.value = comment.value.trim()
  rejectVisible.value = true
}

async function confirmReject() {
  const taskId = detail.value?.myPendingTaskId
  if (!taskId) { rejectVisible.value = false; return }
  if (!rejectComment.value.trim()) { ElMessage.warning('请填写驳回意见'); return }
  const target = detail.value?.rejectTargets?.find(t => t.nodeId === rejectTarget.value)
  acting.value = true
  try {
    await api.taskReject(taskId, rejectComment.value, rejectTarget.value || undefined)
    ElMessage.success(target ? `已驳回, 退回到「${target.nodeName}」` : '已驳回, 已退回发起人')
    rejectVisible.value = false
    comment.value = ''
    load()
    notifyTodoCountChanged() // 动作改变待办分布, 顶栏角标即时刷新
  } catch {} finally { acting.value = false }
}

// ============================================================
// 转办 (处理人本人) / 改派 (管理员调整他人待办): 同一弹窗, 按任务归属区分
// ============================================================
/** 当前可改派的待办审批任务 (被委派的代办任务不可改派, 后端同样拦截) */
const pendingApproveTasks = computed(() => (detail.value?.tasks || []).filter(
  t => t.nodeType === 1 && t.status === 1 && !t.delegateFromId))

const transferVisible = ref(false)
const transferTaskId = ref(0)
const transferTarget = ref<number | undefined>(undefined)
const transferComment = ref('')
/** 弹窗作用的任务 */
const transferTask = computed(() => (detail.value?.tasks || []).find(t => t.id === transferTaskId.value) || null)
/** 改派: 操作的不是自己的待办 */
const isReassign = computed(() => !!transferTask.value && transferTask.value.assigneeId !== myUserId.value)

/** @param task 不传=我的待办 (转办); 传待办任务=管理员改派 */
function openTransfer(task?: FlowTaskItem) {
  transferTaskId.value = task?.id || detail.value?.myPendingTaskId || 0
  transferTarget.value = undefined
  transferComment.value = ''
  transferVisible.value = true
}

function canReassign(row: FlowTaskItem) {
  return !!detail.value?.canTransfer && row.nodeType === 1 && row.status === 1 && !row.delegateFromId
}

async function confirmTransfer() {
  const task = transferTask.value
  if (!task) { transferVisible.value = false; return }
  if (!transferTarget.value) { ElMessage.warning(isReassign.value ? '请选择新的处理人' : '请选择接办人'); return }
  acting.value = true
  try {
    await api.taskTransfer(task.id, transferTarget.value, transferComment.value.trim())
    ElMessage.success(isReassign.value ? '已改派, 新处理人已收到待办' : '已转办')
    transferVisible.value = false
    load()
    notifyTodoCountChanged() // 动作改变待办分布, 顶栏角标即时刷新
  } catch {} finally { acting.value = false }
}

// ============================================================
// 委派: 我的待办交被委托人代办, 其提交意见后回到本人终审 (区别于转办换人)
// ============================================================
const delegateVisible = ref(false)
const delegateTarget = ref<number | undefined>(undefined)
const delegateComment = ref('')

function openDelegate() {
  delegateTarget.value = undefined
  delegateComment.value = ''
  delegateVisible.value = true
}

async function confirmDelegate() {
  const taskId = detail.value?.myPendingTaskId
  if (!taskId) { delegateVisible.value = false; return }
  if (!delegateTarget.value) { ElMessage.warning('请选择被委托人'); return }
  acting.value = true
  try {
    await api.taskDelegate(taskId, delegateTarget.value, delegateComment.value.trim())
    ElMessage.success('已委派, 待对方提交处理意见后回到你终审')
    delegateVisible.value = false
    load()
    notifyTodoCountChanged() // 动作改变待办分布, 顶栏角标即时刷新
  } catch {} finally { acting.value = false }
}

/** 我的待办是否为被委派的代办任务 (只能提交处理意见, 不能直接表决) */
const isDelegatedTask = computed(() => (myTask.value?.delegateFromId || 0) > 0)
/** 审批卡片副标题: 签核方式 + 同节点还有谁没审 —— 让审批人知道自己的同意是否足以让节点通过 */
const auditHint = computed(() => {
  const t = myTask.value
  if (!t) return ''
  const others = (detail.value?.tasks || [])
    .filter(x => x.nodeId === t.nodeId && x.nodeType === 1 && x.status === FLOW_TASK.PENDING && x.id !== t.id && !x.delegateFromId)
    .map(x => x.assigneeName)
  const names = others.length > 3 ? `${others.slice(0, 3).join('、')} 等 ${others.length} 人` : others.join('、')
  if (t.signType === FLOW_SIGN.ALL) {
    return names ? `会签: 需你和 ${names} 全部同意, 节点才通过` : '会签: 你是最后一位, 同意后节点通过'
  }
  return names ? `或签: 你同意后节点即通过 (${names} 的待办随之作废)` : '该流程正在等待你的处理'
})
/** 委派发起人任务行 (代办横幅展示对方昵称) */
const delegatorTask = computed(() => {
  const from = myTask.value?.delegateFromId || 0
  return from ? (detail.value?.tasks || []).find(t => t.id === from) || null : null
})

/** 我委派出去、代办人还没提交意见的待办: 此时没有可操作的按钮, 页面用状态卡说明卡在哪一步 */
const myDelegatingTask = computed(() => (detail.value?.tasks || []).find(
  t => t.assigneeId === myUserId.value && t.nodeType === 1 && t.status === FLOW_TASK.DELEGATING && !t.delegateFromId) || null)
/** 上面那条委派对应的代办任务 (代办人是谁) */
const delegateToTask = computed(() => {
  const from = myDelegatingTask.value?.id
  return from ? (detail.value?.tasks || []).find(t => t.delegateFromId === from) || null : null
})
/** 我在本单最近一次处理完的审批任务 (已同意/已驳回/已转办/代办已提交), 流程仍在流转时提示"你已处理" */
const myHandledTask = computed(() => (detail.value?.tasks || [])
  .filter(t => t.assigneeId === myUserId.value && t.nodeType === 1
    // 代办任务只认"委办完成"; 普通审批任务认已同意/已驳回/已转办
    && (t.delegateFromId ? t.status === FLOW_TASK.DELEGATED_DONE
      : ([FLOW_TASK.DONE, FLOW_TASK.REJECTED, FLOW_TASK.TRANSFERRED] as number[]).includes(t.status)))
  .sort((a, b) => (b.actedAt || '').localeCompare(a.actedAt || ''))[0] || null)
const handledVerb: Partial<Record<number, string>> = {
  [FLOW_TASK.DONE]: '已同意', [FLOW_TASK.REJECTED]: '已驳回', [FLOW_TASK.TRANSFERRED]: '已转办给他人',
  [FLOW_TASK.DELEGATED_DONE]: '已提交代办意见',
}
/** 回到我手里的待办上, 代办人已提交的意见: 委派终审时直接看得到, 不必去翻任务表 */
const delegateOpinions = computed(() => {
  const id = myTask.value?.id
  return id ? (detail.value?.tasks || []).filter(
    t => t.delegateFromId === id && t.status === FLOW_TASK.DELEGATED_DONE) : []
})

async function confirmDelegateResolve() {
  const taskId = detail.value?.myPendingTaskId
  if (!taskId) return
  acting.value = true
  try {
    await api.taskDelegateResolve(taskId, comment.value.trim())
    ElMessage.success('已提交处理意见, 待原审批人终审')
    comment.value = ''
    load()
    notifyTodoCountChanged() // 动作改变待办分布, 顶栏角标即时刷新
  } catch {} finally { acting.value = false }
}

// ============================================================
// 催办 (发起人/管理员, 运行中, 10 分钟冷却) / 终止 (管理员, 运行中)
// ============================================================
const urging = ref(false)

async function urge() {
  if (urgeRemain() > 0) return
  const r = await ElMessageBox.prompt('将向当前全部待办审批人发送催办提醒 (10 分钟内限一次)。', '催办', {
    confirmButtonText: '发送催办',
    cancelButtonText: '取消',
    inputType: 'textarea',
    inputPlaceholder: '催办说明 (选填)',
  }).catch(() => null)
  if (r === null) return
  urging.value = true
  try {
    await api.instUrge(instanceId.value, (r.value || '').trim())
    ElMessage.success('已发送催办提醒')
    load()
  } catch {} finally { urging.value = false }
}

async function terminate() {
  const r = await ElMessageBox.prompt('终止后待办全部作废, 流程立即结束且不可恢复。', '终止流程', {
    confirmButtonText: '确认终止',
    cancelButtonText: '取消',
    inputType: 'textarea',
    inputPlaceholder: '终止原因 (选填)',
  }).catch(() => null)
  if (r === null) return
  try {
    await api.instTerminate(instanceId.value, (r.value || '').trim())
    ElMessage.success('已终止流程')
    load()
    notifyTodoCountChanged() // 动作改变待办分布, 顶栏角标即时刷新
  } catch {}
}

// ============================================================
// 评论: 参与者 (发起人/有过任务的人/管理员) 追加一条流转记录, 不改变流程走向
// ============================================================
const commentInput = ref('')
const commenting = ref(false)

async function submitComment() {
  const text = commentInput.value.trim()
  if (!text) { ElMessage.warning('请输入评论内容'); return }
  commenting.value = true
  try {
    await api.instComment(instanceId.value, text)
    commentInput.value = ''
    load()
  } catch {} finally { commenting.value = false }
}

// ============================================================
// 草稿: 继续填写 (复用发起弹窗, 提交时原行转正) / 删除
// ============================================================
const draftVisible = ref(false)

async function deleteDraft() {
  const ok = await ElMessageBox.confirm('删除该草稿? 删除后不可恢复。', '删除草稿', {
    type: 'warning', confirmButtonText: '删除',
  }).then(() => true).catch(() => false)
  if (!ok) return
  try {
    await api.instDraftDelete(instanceId.value)
    ElMessage.success('草稿已删除')
    navigateTo('/flow/center')
  } catch {}
}

// ============================================================
// 加签/减签: 节点级人员调整 —— 我的待办为锚; 管理员可锚定当前节点任一待办
// ============================================================
const myTask = computed(() =>
  detail.value?.tasks?.find(t => t.id === detail.value?.myPendingTaskId) || null)
/** 加签/减签锚点任务: 我的待办优先; 否则管理员取当前节点任一待办 (后端同样放行) */
const signAnchorTask = computed(() => {
  if (myTask.value) return myTask.value
  if (!isAdmin.value || inst.value?.status !== FLOW_INST.RUNNING) return null
  return (detail.value?.tasks || []).find(t => t.nodeType === 1 && t.status === 1) || null
})
/** 锚点所在节点全部待办审批人 (减签候选) */
const nodePendingTasks = computed(() =>
  !signAnchorTask.value ? [] : (detail.value?.tasks || []).filter(
    t => t.nodeId === signAnchorTask.value!.nodeId && t.nodeType === 1 && t.status === 1))
/** 本轮已同意过该节点的人 (加签候选中禁用: 会签下重复加签会要求其二次同意, 后端同样拦截) */
const nodeApprovedIds = computed(() =>
  !signAnchorTask.value ? [] : (detail.value?.tasks || []).filter(
    t => t.nodeId === signAnchorTask.value!.nodeId && t.nodeType === 1 && t.status === 2).map(t => t.assigneeId))

const appendVisible = ref(false)
const appendUserIds = ref<number[]>([])
const appendComment = ref('')

function openAppend() {
  appendUserIds.value = []
  appendComment.value = ''
  appendVisible.value = true
}

async function confirmAppend() {
  const taskId = signAnchorTask.value?.id
  if (!taskId) { appendVisible.value = false; return }
  if (!appendUserIds.value.length) { ElMessage.warning('请选择加签人'); return }
  acting.value = true
  try {
    await api.taskAppend(taskId, appendUserIds.value, appendComment.value.trim())
    ElMessage.success('已加签, 当前节点转为会签')
    appendVisible.value = false
    load()
    notifyTodoCountChanged() // 动作改变待办分布, 顶栏角标即时刷新
  } catch {} finally { acting.value = false }
}

const reduceVisible = ref(false)
const reduceUserIds = ref<number[]>([])
const reduceComment = ref('')

function openReduce() {
  reduceUserIds.value = []
  reduceComment.value = ''
  reduceVisible.value = true
}

async function confirmReduce() {
  const taskId = signAnchorTask.value?.id
  if (!taskId) { reduceVisible.value = false; return }
  if (!reduceUserIds.value.length) { ElMessage.warning('请选择要移除的审批人'); return }
  if (reduceUserIds.value.length >= nodePendingTasks.value.length) {
    ElMessage.warning('不能移除全部待办审批人, 至少保留一人')
    return
  }
  acting.value = true
  try {
    await api.taskReduce(taskId, reduceUserIds.value, reduceComment.value.trim())
    ElMessage.success('已减签')
    reduceVisible.value = false
    load()
    notifyTodoCountChanged() // 动作改变待办分布, 顶栏角标即时刷新
  } catch {} finally { acting.value = false }
}

async function handleResubmit() {
  for (const n of selfSelectNodes.value) {
    if (!resubmitForm.selfSelects[n.id]?.length) {
      ElMessage.warning(`请在「${n.name}」中选择${n.type === 'cc' ? '抄送人' : '审批人'}`)
      return
    }
  }
  await ElMessageBox.confirm('重新提交流程将从头重走, 之前的审批记录会保留。', '重新提交', { type: 'info' })
  resubmitting.value = true
  try {
    await api.instResubmit(instanceId.value, {
      formData: resubmitForm.data,
      selfSelects: resubmitForm.selfSelects,
    })
    ElMessage.success('已重新提交')
    load()
    notifyTodoCountChanged() // 动作改变待办分布, 顶栏角标即时刷新
  } catch {} finally { resubmitting.value = false }
}

async function cancel() {
  await ElMessageBox.confirm('撤销该流程? 未处理的待办将全部作废。', '撤销确认', { type: 'warning' })
  try {
    await api.instCancel(instanceId.value)
    ElMessage.success('已撤销')
    load()
    notifyTodoCountChanged() // 动作改变待办分布, 顶栏角标即时刷新
  } catch {}
}

// 撤回: 尚无审批人同意时收回流程 (待修改重提, 区别于撤销终态)
async function withdraw() {
  await ElMessageBox.confirm(
    '撤回后当前待办作废, 流程回到你手中; 可修改表单后重新提交 (流程从头重走, 历史记录保留)。已有审批人同意时不可撤回。',
    '撤回确认', { type: 'warning', confirmButtonText: '确认撤回' },
  )
  try {
    await api.instWithdraw(instanceId.value)
    ElMessage.success('已撤回, 可修改后重新提交')
    load()
    notifyTodoCountChanged() // 动作改变待办分布, 顶栏角标即时刷新
  } catch {}
}

// ---- 任务明细: 行底色与停留时长 (均依赖滴答时钟, 挂载前不输出) ----
function taskRowClass({ row }: { row: FlowTaskItem }) {
  if (row.status !== 1 || !nowTick.value) return ''
  const due = parseServerTime(row.dueTime)
  return due != null && nowTick.value > due ? 'is-overdue' : 'is-pending'
}

/** 任务停留时长: 待办=已等待多久, 已处理=从到达至处理用时 */
function stayText(t: FlowTaskItem): string {
  if (!nowTick.value) return ''
  const start = parseServerTime(t.receiveTime)
  if (start == null) return '-'
  const end = t.status === 1 ? nowTick.value : parseServerTime(t.actedAt)
  // 已处理的任务展示的是办理用时, 不足 1 分钟不能说成"刚刚" (那是"距今多久"的说法)
  return end == null ? '-' : humanDuration(end - start, t.status === 1 ? '刚刚' : '不足 1 分钟')
}

function actionText(a: string) { return flowActionMap[a] || a }

onMounted(() => {
  nowTick.value = Date.now()
  restoreLastInstance()
  load(true)
  window.addEventListener('beforeprint', onBeforePrint)
  window.addEventListener('afterprint', onAfterPrint)
  api.options().then((opt) => { users.value = opt.users || [] }).catch(() => {})
})
watch(instanceId, ensureCurrent)
// keep-alive 缓存页: 再次进入时路由参数变化则重载; 同一实例也静默刷新 (离开期间他人可能已处理)
onActivated(() => {
  nowTick.value = Date.now()
  restoreLastInstance()
  ensureCurrent()
  if (detail.value && !loading.value) load()
})
onDeactivated(stopTicker)
onBeforeUnmount(() => {
  stopTicker()
  window.removeEventListener('beforeprint', onBeforePrint)
  window.removeEventListener('afterprint', onAfterPrint)
})
</script>

<template>
  <div class="fd-page" v-loading="loading">
    <!-- 没有单号 (如直接从标签栏进入且本会话没有可恢复的记录): 引导回列表 -->
    <el-empty v-if="!instanceId" class="fd-missing" description="未指定流程单号, 请从审批列表进入">
      <el-button type="primary" @click="goCenter">去我的审批</el-button>
    </el-empty>
    <!-- 加载失败: 空态 + 重试 -->
    <el-empty v-else-if="loadError && !detail" class="fd-missing" :description="loadError" image-size="80">
      <el-button :icon="RefreshLeft" @click="load(true)">重新加载</el-button>
      <el-button type="primary" @click="goCenter">去我的审批</el-button>
    </el-empty>
    <!-- 首次加载骨架 -->
    <div v-else-if="!detail" class="fd-skeleton">
      <el-skeleton :rows="4" animated />
    </div>

    <template v-if="detail && inst">
      <!-- 状态头图 -->
      <div class="fd-hero" :class="`fd-hero--${heroTone}`">
        <div class="fd-hero__main">
          <div class="fd-hero__icon">
            <el-icon v-if="heroTone === 'run'"><Clock /></el-icon>
            <el-icon v-else-if="heroTone === 'ok'"><CircleCheck /></el-icon>
            <el-icon v-else-if="heroTone === 'back'"><EditPen /></el-icon>
            <el-icon v-else-if="heroTone === 'stop'"><Warning /></el-icon>
            <el-icon v-else-if="heroTone === 'draft'"><Document /></el-icon>
            <el-icon v-else><CircleClose /></el-icon>
          </div>
          <div class="fd-hero__body">
            <div class="fd-hero__title-row">
              <span class="fd-hero__title">{{ inst.title }}</span>
              <span class="fd-hero__badge">{{ statusText }}</span>
              <span v-if="isMine && !isDraft" class="fd-hero__badge">我发起的</span>
            </div>
            <div class="fd-hero__meta">
              <div class="fd-hero__chip"><span class="k">流程</span><span class="v">{{ inst.flowName }}</span></div>
              <div class="fd-hero__chip"><span class="k">发起人</span><span class="v">{{ inst.startUserName }}</span></div>
              <div class="fd-hero__chip"><span class="k">发起时间</span><span class="v">{{ shortTime(inst.createdAt) }}</span></div>
              <div v-if="inst.currentNodes" class="fd-hero__chip">
                <span class="k">当前节点</span><span class="v">{{ inst.currentNodes }}</span>
              </div>
              <div v-if="inst.currentUsers" class="fd-hero__chip">
                <span class="k">当前处理人</span><span class="v">{{ inst.currentUsers }}</span>
              </div>
              <div v-if="inst.finishedAt" class="fd-hero__chip">
                <span class="k">结束时间</span><span class="v">{{ shortTime(inst.finishedAt) }}</span></div>
              <div class="fd-hero__chip"><span class="k">单号</span><span class="v">#{{ inst.id }}</span></div>
            </div>
            <!-- 打印专用: 打印时间 (挂载后点击打印才生成, 不参与水合) -->
            <div class="fd-print-meta print-only-flex">
              <span>打印时间: {{ printedAt }}</span>
              <span>共 {{ allRecords.length }} 条流转记录</span>
            </div>
          </div>
        </div>
        <div class="fd-hero__acts no-print">
          <el-button round class="fd-hero__back" :icon="Printer" @click="doPrint">打印</el-button>
          <el-button round class="fd-hero__back" :icon="ArrowLeft" @click="goBack">返回</el-button>
        </div>
      </div>

      <!-- 草稿: 继续填写 / 删除 -->
      <el-card v-if="isDraft" class="fd-act fd-act--draft no-print" shadow="never">
        <div class="fd-act__head">
          <el-icon><Document /></el-icon>
          <span>草稿尚未提交</span>
          <span class="fd-act__sub">
            最近保存 {{ inst.updatedAt || inst.createdAt }} · 草稿仅本人可见, 提交后才进入审批
          </span>
        </div>
        <div class="fd-act__btns fd-act__btns--start">
          <el-button v-if="isMine" v-permission="'flow:instance:start'" type="primary" :icon="EditPen" @click="draftVisible = true">继续填写</el-button>
          <el-button v-if="isMine || isAdmin" type="danger" plain :icon="Delete" @click="deleteDraft">删除草稿</el-button>
        </div>
      </el-card>

      <!-- 审批操作 -->
      <el-card v-if="detail.myPendingTaskId" class="fd-act fd-act--audit no-print" shadow="never">
        <div class="fd-act__head">
          <el-icon><Stamp /></el-icon>
          <span>待你审批</span>
          <span class="fd-act__sub">{{ isDelegatedTask ? '请先提交处理意见' : auditHint }}</span>
        </div>
        <!-- 被委派的代办任务: 只提交处理意见, 表决权在原审批人 -->
        <el-alert v-if="isDelegatedTask" type="warning" :closable="false" show-icon style="margin-bottom:12px"
          :title="`「${delegatorTask?.assigneeName || '原审批人'}」将该审批委派给你代办`"
          description="提交处理意见后任务会回到对方做最终同意/驳回; 你不能直接代替对方表决。" />
        <!-- 委派回到我手里终审: 代办人的意见直接显示在表决按钮上方 -->
        <el-alert v-else-if="delegateOpinions.length" type="success" :closable="false" show-icon style="margin-bottom:12px"
          :title="delegateOpinions.map(t => `「${t.assigneeName}」的代办意见: ${t.comment || '未填写'}`).join('；')"
          description="对方已提交处理意见, 现在由你做最终同意 / 驳回。" />
        <FlowCommentPresets v-model="comment" />
        <el-input v-model="comment" type="textarea" :rows="3" maxlength="500" show-word-limit
          :placeholder="isDelegatedTask ? '处理意见 (选填, 将随委派回执通知原审批人)' : '审批意见 (同意时选填, 点驳回时会带入驳回弹窗)'" />
        <div class="fd-act__btns">
          <template v-if="isDelegatedTask">
            <el-button v-permission="'flow:task:handle'" type="primary" :icon="Check" :loading="acting" @click="confirmDelegateResolve">委派处理</el-button>
          </template>
          <template v-else>
            <el-button v-permission="'flow:task:handle'" plain :icon="Share" @click="openTransfer()">转办</el-button>
            <el-button v-permission="'flow:task:handle'" plain :icon="Connection" @click="openDelegate">委派</el-button>
            <el-button v-permission="'flow:task:handle'" plain :icon="Plus" @click="openAppend">加签</el-button>
            <el-button v-permission="'flow:task:handle'" plain :icon="Minus" @click="openReduce">减签</el-button>
            <el-button v-permission="'flow:task:handle'" type="danger" plain :icon="Close" :loading="acting" @click="openReject">驳回</el-button>
            <el-button v-permission="'flow:task:handle'" type="primary" :icon="Check" :loading="acting" @click="act(true)">同意</el-button>
          </template>
        </div>
      </el-card>
      <!-- 我委派出去的待办: 代办人提交意见前没有可操作按钮, 说明当前卡在哪一步 -->
      <el-card v-else-if="myDelegatingTask" class="fd-act fd-act--wait no-print" shadow="never">
        <div class="fd-act__head">
          <el-icon><Connection /></el-icon>
          <span>已委派给「{{ delegateToTask?.assigneeName || '对方' }}」代办, 等待其提交处理意见</span>
          <span class="fd-act__sub">对方提交后任务回到你这里做最终同意 / 驳回, 届时会收到待办提醒</span>
        </div>
      </el-card>
      <!-- 我已处理过、流程仍在流转: 说明当前无需操作 -->
      <el-card v-else-if="myHandledTask && inst.status === FLOW_INST.RUNNING && !isMine" class="fd-act fd-act--wait no-print" shadow="never">
        <div class="fd-act__head">
          <el-icon><CircleCheck /></el-icon>
          <span>你{{ handledVerb[myHandledTask.status] || '已处理' }} · {{ myHandledTask.nodeName }}<template v-if="myHandledTask.actedAt"> · {{ shortTime(myHandledTask.actedAt) }}</template></span>
          <span class="fd-act__sub">流程仍在流转, 后续有新的待办或结果时会通知你</span>
        </div>
      </el-card>

      <!-- 加签弹窗: 当前节点追加必要审批人 (转为会签) -->
      <el-dialog v-model="appendVisible" title="加签" width="480px" append-to-body destroy-on-close>
        <el-alert type="info" :closable="false" show-icon style="margin-bottom:14px"
          title="加签后当前节点转为会签: 原审批人与新加人均须同意, 节点才通过; 任一人驳回仍整单退回。" />
        <el-form label-width="90px">
          <el-form-item label="加签给" required>
            <el-select v-model="appendUserIds" multiple filterable placeholder="选择要加入的审批人" style="width:100%">
              <el-option v-for="u in users" :key="u.id" :label="userLabel(u)" :value="u.id"
                :disabled="!!nodePendingTasks.some(t => t.assigneeId === u.id) || nodeApprovedIds.includes(u.id)" />
            </el-select>
          </el-form-item>
          <el-form-item label="加签说明">
            <el-input v-model="appendComment" type="textarea" :rows="3" maxlength="500" show-word-limit
              placeholder="选填, 将记入流转记录" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="appendVisible = false">取消</el-button>
          <el-button type="primary" :loading="acting" @click="confirmAppend">确认加签</el-button>
        </template>
      </el-dialog>

      <!-- 减签弹窗: 移除当前节点待办审批人 (至少保留一人) -->
      <el-dialog v-model="reduceVisible" title="减签" width="480px" append-to-body destroy-on-close>
        <el-alert type="info" :closable="false" show-icon style="margin-bottom:14px"
          title="移除后其待办作废; 已同意的不回退。该节点至少保留一位待办审批人。" />
        <el-form label-width="90px">
          <el-form-item label="移除谁" required>
            <el-select v-model="reduceUserIds" multiple filterable placeholder="选择要移除的审批人" style="width:100%">
              <el-option v-for="t in nodePendingTasks" :key="t.assigneeId" :label="t.assigneeName" :value="t.assigneeId"
                :disabled="nodePendingTasks.length <= 1" />
            </el-select>
          </el-form-item>
          <el-form-item label="减签说明">
            <el-input v-model="reduceComment" type="textarea" :rows="3" maxlength="500" show-word-limit
              placeholder="选填, 将记入流转记录" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="reduceVisible = false">取消</el-button>
          <el-button type="danger" :loading="acting" @click="confirmReduce">确认减签</el-button>
        </template>
      </el-dialog>

      <!-- 转办 / 改派弹窗: 转办=我的待办换人; 改派=管理员调整他人待办 (可选目标待办) -->
      <el-dialog v-model="transferVisible" :title="isReassign ? '改派' : '转办'" width="480px" append-to-body destroy-on-close>
        <el-alert v-if="isReassign" type="warning" :closable="false" show-icon style="margin-bottom:14px"
          title="改派后原处理人的待办作废, 由新处理人继续审批; 双方都会收到通知, 操作记入流转记录。" />
        <el-alert v-else type="info" :closable="false" show-icon style="margin-bottom:14px"
          title="转办后你的待办转给对方处理, 你将不再参与该节点审批。" />
        <el-form label-width="90px">
          <el-form-item v-if="isReassign" label="待办任务" required>
            <el-select v-model="transferTaskId" placeholder="选择要改派的任务" style="width:100%">
              <el-option v-for="t in pendingApproveTasks" :key="t.id" :value="t.id" :label="`${t.nodeName} · ${t.assigneeName}`" />
            </el-select>
          </el-form-item>
          <el-form-item :label="isReassign ? '改派给' : '转办给'" required>
            <el-select v-model="transferTarget" filterable :placeholder="isReassign ? '选择新的处理人' : '选择接办人'" style="width:100%">
              <el-option v-for="u in users" :key="u.id" :label="userLabel(u)" :value="u.id"
                :disabled="u.id === transferTask?.assigneeId" />
            </el-select>
          </el-form-item>
          <el-form-item :label="isReassign ? '改派说明' : '转办说明'">
            <el-input v-model="transferComment" type="textarea" :rows="3" maxlength="500" show-word-limit
              placeholder="选填, 将随通知发给对方" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="transferVisible = false">取消</el-button>
          <el-button type="primary" :loading="acting" @click="confirmTransfer">{{ isReassign ? '确认改派' : '确认转办' }}</el-button>
        </template>
      </el-dialog>

      <!-- 委派弹窗: 交被委托人代办, 处理后回到本人终审 -->
      <el-dialog v-model="delegateVisible" title="委派" width="460px" append-to-body destroy-on-close>
        <el-alert type="info" :closable="false" show-icon style="margin-bottom:14px"
          title="委派与转办不同: 被委托人提交处理意见后, 任务回到你做最终同意/驳回; 对方不能代替你表决。" />
        <el-form label-width="90px">
          <el-form-item label="委派给" required>
            <el-select v-model="delegateTarget" filterable placeholder="选择被委托人" style="width:100%">
              <el-option v-for="u in users" :key="u.id" :label="userLabel(u)" :value="u.id"
                :disabled="u.id === myUserId" />
            </el-select>
          </el-form-item>
          <el-form-item label="委派说明">
            <el-input v-model="delegateComment" type="textarea" :rows="3" maxlength="500" show-word-limit
              placeholder="选填, 将随委派通知对方" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="delegateVisible = false">取消</el-button>
          <el-button type="primary" :loading="acting" @click="confirmDelegate">确认委派</el-button>
        </template>
      </el-dialog>

      <!-- 驳回弹窗: 退回发起人 / 退回到指定已审批节点 -->
      <el-dialog v-model="rejectVisible" title="驳回" width="500px" append-to-body destroy-on-close>
        <el-alert type="info" :closable="false" show-icon style="margin-bottom:14px"
          title="驳回仅作用于当前节点 (同节点其余待办一并作废)。退回到指定节点后实例保持运行, 从该节点重新处理; 退回发起人则修改表单后从头重走。" />
        <el-form label-width="90px">
          <el-form-item label="驳回到">
            <el-radio-group v-model="rejectTarget">
              <el-radio value="">退回发起人 (修改后重新提交)</el-radio>
              <el-radio v-for="t in detail.rejectTargets || []" :key="t.nodeId" :value="t.nodeId">
                退回到「{{ t.nodeName }}」
              </el-radio>
            </el-radio-group>
          </el-form-item>
          <el-form-item label="驳回意见" required>
            <FlowCommentPresets v-model="rejectComment" />
            <el-input v-model="rejectComment" type="textarea" :rows="3" maxlength="500" show-word-limit
              placeholder="必填, 将通知发起人或目标节点处理人" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="rejectVisible = false">取消</el-button>
          <el-button type="danger" :loading="acting" @click="confirmReject">确认驳回</el-button>
        </template>
      </el-dialog>

      <!-- 驳回退回/已撤销: 发起人修改后重新提交 -->
      <el-card v-if="detail.canResubmit" class="fd-act fd-act--resubmit no-print" shadow="never">
        <div class="fd-act__head">
          <el-icon><EditPen /></el-icon>
          <span>{{ resubmitTitle }}</span>
          <span class="fd-act__sub">流程将从头重走, 之前的审批记录保留</span>
        </div>
        <el-alert v-if="lastRejectComment && inst.status !== FLOW_INST.CANCELED && inst.status !== FLOW_INST.WITHDRAWN"
          type="warning" :closable="false" show-icon style="margin-bottom:12px"
          :title="`${lastRejectComment.operatorName} 驳回 (${lastRejectComment.nodeName})`"
          :description="lastRejectComment.comment || '未填写意见'" />
        <FormRender v-model="resubmitForm.data" :fields="fields" />
        <template v-if="selfSelectNodes.length">
          <el-divider content-position="left">选择审批人</el-divider>
          <el-form label-width="110px">
            <el-form-item v-for="n in selfSelectNodes" :key="n.id" :label="n.name" required>
              <el-select v-model="resubmitForm.selfSelects[n.id]" multiple filterable placeholder="选择审批人" style="width:100%">
                <el-option v-for="u in users" :key="u.id" :label="userLabel(u)" :value="u.id" />
              </el-select>
            </el-form-item>
          </el-form>
        </template>
        <div class="fd-act__btns">
          <el-button v-permission="'flow:instance:cancel'" plain :icon="RefreshLeft" @click="cancel">撤销流程</el-button>
          <el-button v-permission="'flow:instance:start'" type="primary" :icon="Position" :loading="resubmitting" @click="handleResubmit">重新提交</el-button>
        </div>
      </el-card>

      <!-- 运行中操作栏: 发起人可撤回/撤销/催办 (冷却倒计时), 管理员可改派/加签/减签/终止 -->
      <div v-if="inst.status === FLOW_INST.RUNNING && (detail.canCancel || detail.canWithdraw || detail.canUrge || isAdmin)"
        class="fd-cancelbar no-print">
        <div class="fd-cancelbar__text">
          <span>流程运行中<template v-if="inst.currentNodes">, 当前节点「{{ inst.currentNodes }}」</template></span>
          <span v-if="detail.canUrge && detail.lastUrgeAt" class="fd-cancelbar__sub">最近催办 {{ detail.lastUrgeAt }}</span>
        </div>
        <div class="fd-cancelbar__btns">
          <!-- 禁用态按钮不触发鼠标事件, 外包一层 span 让冷却提示仍可悬浮查看 -->
          <el-tooltip v-if="detail.canUrge" :disabled="urgeRemain() <= 0" :content="urgeCooldownText(urgeRemain())" placement="top">
            <span>
              <el-button plain size="small" :icon="Bell" :disabled="urgeRemain() > 0" :loading="urging" @click="urge">
                {{ urgeRemain() > 0 ? `冷却中 ${urgeClock()}` : '催办' }}
              </el-button>
            </span>
          </el-tooltip>
          <el-button v-if="detail.canWithdraw" v-permission="'flow:instance:cancel'" type="warning" plain size="small" :icon="RefreshLeft" @click="withdraw">撤回</el-button>
          <el-button v-if="detail.canCancel" v-permission="'flow:instance:cancel'" type="warning" plain size="small" :icon="RefreshLeft" @click="cancel">撤销流程</el-button>
          <!-- 管理员节点级人员调整 (锚定当前节点任一待办); 本人有待办时走上方"待你审批"卡片入口 -->
          <el-button v-if="isAdmin && !myTask && signAnchorTask" v-permission="'flow:task:handle'" plain size="small" :icon="Plus" @click="openAppend">加签</el-button>
          <el-button v-if="isAdmin && !myTask && signAnchorTask" v-permission="'flow:task:handle'" plain size="small" :icon="Minus" @click="openReduce">减签</el-button>
          <el-button v-if="isAdmin && detail.canTransfer && pendingApproveTasks.some(t => t.assigneeId !== myUserId)"
            v-permission="'flow:task:handle'" plain size="small" :icon="Switch"
            @click="openTransfer(pendingApproveTasks.find(t => t.assigneeId !== myUserId))">改派</el-button>
          <el-button v-if="isAdmin" type="danger" plain size="small" :icon="VideoPause" @click="terminate">终止流程</el-button>
        </div>
      </div>

      <!-- 流程进度 (流程图形态, 条件分支与实际走向一目了然; 未到达节点显示"之后谁来审") -->
      <el-card class="fd-card" shadow="never">
        <template #header><div class="fd-sec">流程进度</div></template>
        <FlowDiagram :root="flowRoot" :states="diagStates" :preview="previewMap"
          :start-user="inst.startUserName"
          :end-state="diagEnd.state" :end-text="diagEnd.text" />
      </el-card>

      <div class="fd-grid">
        <!-- 申请表单 (只读; 退回态由上方重提卡片编辑) -->
        <el-card class="fd-card" shadow="never">
          <template #header><div class="fd-sec">申请表单</div></template>
          <el-descriptions v-if="!detail.canResubmit && fields.length" class="fd-desc" :column="2" border>
            <el-descriptions-item v-for="f in fields" :key="f.key" :label="f.label"
              :span="f.type === 'textarea' || f.type === 'file' || f.type === 'image' ? 2 : 1">
              <!-- 图片: 缩略图可预览 -->
              <div v-if="f.type === 'image' && fileItems(f.key).length" class="fd-desc__imgs">
                <el-image v-for="(it, i) in fileItems(f.key)" :key="i" class="fd-desc__img" :src="it.url" fit="cover"
                  :preview-src-list="fileItems(f.key).map(x => x.url)" :initial-index="i" preview-teleported />
              </div>
              <!-- 附件: 链接列表 -->
              <div v-else-if="f.type === 'file' && fileItems(f.key).length" class="fd-desc__files">
                <el-link v-for="(it, i) in fileItems(f.key)" :key="i" type="primary" :href="it.url" target="_blank">
                  {{ it.name }}
                </el-link>
              </div>
              <span v-else class="fd-desc__val" :class="{ 'is-pre': f.type === 'textarea', 'is-empty': displayValue(f.key) === '-' }">
                {{ displayValue(f.key) }}
              </span>
            </el-descriptions-item>
          </el-descriptions>
          <el-empty v-else-if="detail.canResubmit" description="退回态: 请在上方修改表单" :image-size="60" />
          <el-empty v-else description="该流程没有表单字段" :image-size="60" />
        </el-card>

        <!-- 流转记录 (含评论) -->
        <el-card class="fd-card" shadow="never">
          <template #header>
            <div class="fd-sec">
              流转记录
              <span class="fd-sec__sub">共 {{ allRecords.length }} 条</span>
            </div>
          </template>
          <template v-if="allRecords.length">
            <el-button v-if="hiddenRecords && !showAllRecords" class="fd-tl-more no-print" text type="primary" size="small"
              :icon="ArrowDown" @click="showAllRecords = true">
              展开更早的 {{ hiddenRecords }} 条记录
            </el-button>
            <el-timeline class="fd-tl">
              <el-timeline-item v-for="r in recordsShown" :key="r.id">
                <template #dot>
                  <div class="fd-tl__avatar" :class="`is-${recTone(r.action)}`">{{ avatarChar(r.operatorName, r.operatorId) }}</div>
                </template>
                <div class="fd-tl__card" :class="[`is-${recTone(r.action)}`, { 'is-comment': r.action === 'comment' }]">
                  <div class="fd-tl__head">
                    <span class="act">{{ actionText(r.action) }}</span>
                    <span class="op">{{ r.operatorId === 0 ? '系统' : r.operatorName }}</span>
                    <el-tag v-if="r.nodeName" size="small" effect="plain" type="info">{{ r.nodeName }}</el-tag>
                    <span class="time">{{ r.createdAt }}</span>
                  </div>
                  <div v-if="r.comment" class="fd-tl__comment">{{ r.comment }}</div>
                </div>
              </el-timeline-item>
            </el-timeline>
          </template>
          <el-empty v-else :description="isDraft ? '草稿提交后开始记录流转' : '暂无记录'" :image-size="60" />
          <!-- 评论: 发起人 / 参与过该流程的人 / 管理员 -->
          <div v-if="detail.canComment" class="fd-comment no-print">
            <el-input v-model="commentInput" type="textarea" :rows="2" maxlength="500" show-word-limit
              placeholder="发表评论 (不改变流程走向, 发起人与当前审批人会收到提醒)" />
            <div class="fd-comment__btns">
              <el-button type="primary" plain size="small" :icon="Promotion" :loading="commenting" @click="submitComment">发表评论</el-button>
            </div>
          </div>
        </el-card>
      </div>

      <!-- 任务明细 (待办行高亮, 超期待办标红; 管理员可改派他人待办) -->
      <el-card v-if="!isDraft" class="fd-card" shadow="never">
        <template #header>
          <div class="fd-sec">
            审批任务
            <span class="fd-sec__sub">共 {{ (detail.tasks || []).length }} 条</span>
            <span v-if="pendingApproveTasks.length" class="fd-sec__sub">· 待处理 {{ pendingApproveTasks.length }} 条</span>
          </div>
        </template>
        <el-table class="fd-tasks" :data="detail.tasks || []" border size="small" :row-class-name="taskRowClass">
          <el-table-column prop="nodeName" label="节点" width="140" show-overflow-tooltip />
          <el-table-column label="类型" width="70">
            <template #default="{ row }">
              <el-tag size="small" effect="plain" :type="row.nodeType === 1 ? 'primary' : 'info'">
                {{ row.nodeType === 1 ? '审批' : '抄送' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="签核" width="70">
            <template #default="{ row }">{{ row.nodeType === 1 ? (row.signType === 2 ? '会签' : '或签') : '-' }}</template>
          </el-table-column>
          <el-table-column label="处理人" min-width="150">
            <template #default="{ row }">
              <span>{{ row.assigneeName }}</span>
              <el-tag v-if="row.delegateFromId" size="small" effect="plain" type="warning" style="margin-left:4px">委办</el-tag>
              <el-button v-if="canReassign(row)" v-permission="'flow:task:handle'" link type="primary" size="small"
                class="fd-reassign no-print" :icon="Switch" @click="openTransfer(row)">改派</el-button>
            </template>
          </el-table-column>
          <el-table-column label="状态" width="90">
            <template #default="{ row }">
              <el-tag :type="flowTaskStatusMap[row.status]?.tag || 'info'" size="small">
                {{ row.nodeType === 2 && row.status === 2 ? '已阅' : flowTaskStatusMap[row.status]?.text || '未知' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="comment" label="意见" min-width="140" show-overflow-tooltip />
          <el-table-column prop="receiveTime" label="到达时间" width="150">
            <template #default="{ row }">{{ shortTime(row.receiveTime) || '-' }}</template>
          </el-table-column>
          <el-table-column label="停留时长" width="120">
            <template #default="{ row }">{{ stayText(row) }}</template>
          </el-table-column>
          <el-table-column label="办理期限" width="150">
            <template #default="{ row }">
              <span v-if="row.dueTime" :class="{ 'fd-overdue': row.status === 1 && taskRowClass({ row }) === 'is-overdue' }">
                {{ shortTime(row.dueTime) }}
              </span>
              <span v-else>不限</span>
            </template>
          </el-table-column>
          <el-table-column label="处理时间" width="150">
            <template #default="{ row }">{{ shortTime(row.actedAt) || '-' }}</template>
          </el-table-column>
        </el-table>
        <el-empty v-if="!(detail.tasks || []).length" description="暂无任务" :image-size="60" />
      </el-card>

      <!-- 草稿续填: 复用发起弹窗 (带 draftId, 提交时原行转正, 再次存草稿覆盖同一行) -->
      <FlowSubmitDialog v-model="draftVisible" :definition-id="inst.definitionId" :draft-id="inst.id"
        :title="inst.title || ''" :form-data="formData" :self-selects="detail.prevSelfSelects"
        @submitted="load()" @draft-saved="load()" />
    </template>
  </div>
</template>

<style scoped>
.fd-page {
  display: flex;
  flex-direction: column;
  gap: 16px;
  max-width: 1280px;
  margin: 0 auto;
}
.fd-missing {
  padding: 64px 0;
}

.fd-skeleton {
  background: var(--el-bg-color);
  border-radius: 8px;
  padding: 24px;
}

/* ---------- 状态头图 ---------- */
.fd-hero {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 22px 24px;
  border-radius: 8px;
  color: #fff;
  background: linear-gradient(120deg, var(--el-color-primary), var(--el-color-primary-dark-2));
  box-shadow: 0 4px 14px rgba(0, 0, 0, 0.08);
}
.fd-hero--ok { background: linear-gradient(120deg, var(--el-color-success), var(--el-color-success-dark-2)); }
.fd-hero--back { background: linear-gradient(120deg, var(--el-color-danger), var(--el-color-danger-dark-2)); }
.fd-hero--stop { background: linear-gradient(120deg, var(--el-color-warning), var(--el-color-warning-dark-2)); }
.fd-hero--off { background: linear-gradient(120deg, var(--el-text-color-secondary), var(--el-text-color-placeholder)); }
.fd-hero--draft { background: linear-gradient(120deg, var(--el-color-info), var(--el-color-info-dark-2)); }
.fd-hero__main {
  display: flex;
  align-items: center;
  gap: 16px;
  min-width: 0;
}
.fd-hero__icon {
  flex: none;
  width: 52px;
  height: 52px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 26px;
  background: rgba(255, 255, 255, 0.18);
  border: 1px solid rgba(255, 255, 255, 0.35);
}
.fd-hero__body { min-width: 0; }
.fd-hero__title-row {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.fd-hero__title {
  font-size: 19px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.fd-hero__badge {
  flex: none;
  padding: 2px 10px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 600;
  background: rgba(255, 255, 255, 0.22);
  border: 1px solid rgba(255, 255, 255, 0.4);
}
.fd-hero__meta {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 18px;
  margin-top: 10px;
  font-size: 12px;
}
.fd-hero__chip { display: flex; gap: 6px; align-items: baseline; }
.fd-hero__chip .k { opacity: 0.75; }
.fd-hero__chip .v { font-weight: 600; }
.fd-print-meta {
  gap: 18px;
  margin-top: 8px;
  font-size: 12px;
  opacity: 0.85;
}
.fd-hero__acts {
  flex: none;
  display: flex;
  gap: 8px;
}
.fd-hero__back {
  color: #fff;
  background: rgba(255, 255, 255, 0.14);
  border-color: rgba(255, 255, 255, 0.45);
}
.fd-hero__back:hover {
  color: #fff;
  background: rgba(255, 255, 255, 0.26);
  border-color: #fff;
}

/* ---------- 区块卡片 ---------- */
.fd-card :deep(.el-card__header) {
  padding: 13px 16px;
}
.fd-sec {
  display: flex;
  align-items: center;
  gap: 8px;
  font-weight: 600;
  font-size: 14px;
}
.fd-sec::before {
  content: '';
  width: 4px;
  height: 14px;
  border-radius: 2px;
  background: var(--el-color-primary);
}
.fd-sec__sub {
  font-weight: 400;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.fd-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 16px;
  align-items: stretch;
}
@media (max-width: 992px) {
  .fd-grid { grid-template-columns: 1fr; }
}

/* ---------- 操作区 ---------- */
.fd-act { border-left: 3px solid var(--el-color-primary); }
.fd-act--audit { background: linear-gradient(180deg, var(--el-color-primary-light-9), var(--el-bg-color) 60%); }
.fd-act--draft { border-left-color: var(--el-color-info); }
.fd-act--resubmit {
  border-left-color: var(--el-color-warning);
  background: linear-gradient(180deg, var(--el-color-warning-light-9), var(--el-bg-color) 60%);
}
.fd-act__head {
  display: flex;
  align-items: center;
  gap: 6px;
  font-weight: 600;
  margin-bottom: 12px;
  color: var(--el-text-color-primary);
}
.fd-act__head .el-icon { color: var(--el-color-primary); }
.fd-act--draft .fd-act__head .el-icon { color: var(--el-color-info); }
.fd-act--resubmit .fd-act__head .el-icon { color: var(--el-color-warning); }
/* 纯说明的状态卡 (委派中 / 你已处理): 中性色, 单行, 窄屏自动换行 */
.fd-act--wait {
  border-left-color: var(--el-color-info);
  background: var(--el-fill-color-lighter);
}
.fd-act--wait .fd-act__head {
  flex-wrap: wrap;
  margin-bottom: 0;
  font-weight: 500;
}
.fd-act--wait .fd-act__head .el-icon { color: var(--el-color-info); }
.fd-act__sub { font-weight: 400; font-size: 12px; color: var(--el-text-color-secondary); }
.fd-act__btns {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
  margin-top: 12px;
}
.fd-act__btns--start { justify-content: flex-start; }
.fd-cancelbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 16px;
  padding: 10px 16px;
  border: 1px dashed var(--el-border-color);
  border-radius: 8px;
  color: var(--el-text-color-secondary);
  background: var(--el-fill-color-lighter);
  font-size: 13px;
}
.fd-cancelbar__text {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}
.fd-cancelbar__sub { font-size: 12px; color: var(--el-text-color-placeholder); }
.fd-cancelbar__btns {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

/* ---------- 申请表单 (只读描述表) ---------- */
.fd-desc :deep(.el-descriptions__label) {
  width: 110px;
  min-width: 110px;
  color: var(--el-text-color-secondary);
  font-weight: 400;
  background: var(--el-fill-color-lighter);
}
.fd-desc__val {
  color: var(--el-text-color-primary);
  word-break: break-all;
}
.fd-desc__val.is-pre { white-space: pre-wrap; }
.fd-desc__val.is-empty { color: var(--el-text-color-disabled); }
.fd-desc__imgs {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.fd-desc__img {
  width: 80px;
  height: 80px;
  border-radius: 6px;
  border: 1px solid var(--el-border-color-light);
  cursor: zoom-in;
}
.fd-desc__files {
  display: flex;
  flex-direction: column;
  gap: 4px;
  align-items: flex-start;
}

/* ---------- 流转时间线 ---------- */
.fd-tl-more {
  margin-bottom: 10px;
}
.fd-tl { padding: 4px 4px 0 2px; }
.fd-tl :deep(.el-timeline-item) { padding-bottom: 18px; }
.fd-tl :deep(.el-timeline-item:last-child) { padding-bottom: 4px; }
/* EP 的竖线默认 left:4px 是按 10px 圆点定位的, 与 30px 头像圆错位 —— 重定到头像中心 (15px-1px 线宽) */
.fd-tl :deep(.el-timeline-item__tail) { left: 14px; }
.fd-tl :deep(.el-timeline-item:last-child .el-timeline-item__tail) { display: none; }
.fd-tl :deep(.el-timeline-item__wrapper) { padding-left: 44px; top: 0; }
.fd-tl__avatar {
  box-sizing: border-box;
  width: 30px;
  height: 30px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #fff;
  font-size: 13px;
  font-weight: 600;
  background: var(--el-color-primary);
  border: 2px solid var(--el-bg-color);
  box-shadow: 0 0 0 1px var(--el-border-color-light);
}
.fd-tl__avatar.is-ok { background: var(--el-color-success); }
.fd-tl__avatar.is-danger { background: var(--el-color-danger); }
.fd-tl__avatar.is-warn { background: var(--el-color-warning); }
.fd-tl__avatar.is-off { background: var(--el-text-color-secondary); }
.fd-tl__card {
  background: var(--el-bg-color);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 6px;
  padding: 10px 14px;
  transition: border-color .2s, box-shadow .2s;
}
.fd-tl__card:hover {
  border-color: var(--el-color-primary-light-8);
}
/* 评论卡片弱化底色, 与审批动作区分 */
.fd-tl__card.is-comment {
  background: var(--el-fill-color-lighter);
}
.fd-tl__head {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  min-width: 0;
}
.fd-tl__head .act { font-weight: 600; font-size: 13px; color: var(--el-color-primary); }
.fd-tl__card.is-ok .act { color: var(--el-color-success); }
.fd-tl__card.is-danger .act { color: var(--el-color-danger); }
.fd-tl__card.is-warn .act { color: var(--el-color-warning); }
.fd-tl__card.is-off .act { color: var(--el-text-color-secondary); }
.fd-tl__card.is-comment .act { color: var(--el-text-color-regular); }
.fd-tl__head .op { color: var(--el-text-color-regular); font-size: 13px; }
.fd-tl__head .time {
  margin-left: auto;
  flex: none;
  color: var(--el-text-color-placeholder);
  font-size: 12px;
}
.fd-tl__comment {
  margin-top: 8px;
  background: var(--el-fill-color-lighter);
  border-radius: 4px;
  padding: 6px 10px;
  font-size: 12px;
  color: var(--el-text-color-regular);
  white-space: pre-wrap;
  word-break: break-all;
}
.fd-tl__card.is-comment .fd-tl__comment {
  background: var(--el-bg-color);
}

/* ---------- 评论输入 ---------- */
.fd-comment {
  margin-top: 12px;
  padding-top: 12px;
  border-top: 1px dashed var(--el-border-color-lighter);
}
.fd-comment__btns {
  display: flex;
  justify-content: flex-end;
  margin-top: 8px;
}

/* ---------- 任务明细 ---------- */
/* 待办行高亮 (表格不开斑马纹, 行底色由这里按状态给出) */
.fd-tasks :deep(tr.is-pending) { background: var(--el-color-primary-light-9); }
.fd-tasks :deep(tr.is-overdue) { background: var(--el-color-danger-light-9); }
.fd-reassign {
  margin-left: 6px;
}

/* 逾期待办的办理期限标红 */
.fd-overdue {
  color: var(--el-color-danger);
  font-weight: 600;
}

/* ---------- 打印: 仅输出单据内容 (骨架与操作区由 global.css 的 @media print 隐藏) ---------- */
@media print {
  .fd-page {
    max-width: none;
    gap: 10px;
  }
  .fd-hero {
    box-shadow: none;
    padding: 14px 18px;
  }
  .fd-grid { grid-template-columns: 1fr; }
  /* 表单/流程图/任务表整块输出, 时间线逐条避免被拦腰截断 */
  .fd-card { break-inside: avoid; }
  .fd-tl :deep(.el-timeline-item) { break-inside: avoid; }
}
</style>
