/**
 * 自由审批流 API。
 */
import { useRequest } from '~/composables/useRequest'

/** 流程节点 (flow_conf 树) */
export interface FlowNode {
  id: string
  type: 'start' | 'approver' | 'cc' | 'condition'
  name?: string
  child?: FlowNode | null
  /** approver/cc: user/role/post/selfSelect/superior/initiator */
  approverType?: string
  approverIds?: number[]
  /** approver: any=或签, all=会签 */
  signType?: string
  /** approver: 办理期限(小时), 0=不限; 逾期由定时任务按超时策略处理 */
  timeoutHours?: number
  /** approver: 超时策略 remind=提醒(默认)/transfer=自动转办/approve=自动通过 */
  timeoutAction?: string
  /** approver: 自动转办目标用户ID (timeoutAction=transfer 必填) */
  timeoutTransfer?: number
  /** condition: 分支列表 */
  branches?: FlowBranch[]
  /** start: 发起权限范围 all=全员(默认)/user=指定成员/role=指定角色 */
  startScope?: 'all' | 'user' | 'role'
  /** start: 指定成员/角色 ID (startScope=user/role 时必填) */
  startIds?: number[]
  /** approver: 自动通过规则 initiator=审批人为发起人本人时自动通过; 空=不启用 */
  autoPass?: string
}

/** 条件分支: conditions 外层 OR、内层 AND */
export interface FlowBranch {
  id: string
  name: string
  isDefault: boolean
  conditions: FlowCond[][]
  child?: FlowNode | null
}

/** 单个条件 */
export interface FlowCond {
  field: string
  op: 'eq' | 'ne' | 'gt' | 'lt' | 'ge' | 'le' | 'in'
  value: any
}

/** 表单字段定义 (form_conf) */
export interface FlowFormField {
  key: string
  label: string
  /** input/number/textarea/select/date/image/file/switch/dict/relation */
  type: 'input' | 'number' | 'textarea' | 'select' | 'date' | 'image' | 'file' | 'switch' | 'dict' | 'relation'
  /** select 静态选项 */
  options?: string[]
  /** dict: 字典类型编码 (选项来自字典管理) */
  dictCode?: string
  /** relation: 关联模块名 (选项来自 use{Xxx}Api().all()) */
  relMod?: string
  required?: boolean
}

/** 附件/图片字段的值项 (存储为 JSON 数组) */
export interface FlowFileItem {
  name: string
  url: string
}

/** 附件 URL 安全校验: 仅放行 http(s)/协议相对/站内相对路径。
 * formData 完全由提交方控制 (后端只做必填校验), 不拦截时 el-link 的 href
 * 可挂 javascript: URL —— 审批人点击即在站内源下执行脚本 (存储型 XSS)。 */
export function isSafeFileUrl(url: string): boolean {
  return /^(https?:)?\/\//.test(url) || (url.startsWith('/') && !url.startsWith('//') && !url.startsWith('/\\'))
}

/** 归一化图片/附件字段值为 FlowFileItem[] (兼容字符串 URL / 对象数组 / JSON 字符串),
 *  非法 scheme 的 URL 一律丢弃。 */
export function parseFileItems(v: any): FlowFileItem[] {
  if (!v) return []
  if (Array.isArray(v)) {
    return v
      .map((x: any) => (typeof x === 'string' ? { name: x, url: x } : { name: x?.name || x?.url || '', url: x?.url || '' }))
      .filter((x: FlowFileItem) => x.url && isSafeFileUrl(x.url))
  }
  if (typeof v === 'string') {
    if (isSafeFileUrl(v)) return [{ name: v, url: v }]
    try { return parseFileItems(JSON.parse(v)) } catch { return [] }
  }
  return []
}

/** 表单必填校验的空值判定: 空串/空数组/空 map 均视为未填写 (与后端 isEmptyValue 同口径,
 *  图片/附件字段值为数组, 只判 `v === ''` 会把空数组当成已填写) */
export function isEmptyFormValue(v: any): boolean {
  if (v === undefined || v === null) return true
  if (typeof v === 'string') return v.trim() === ''
  if (Array.isArray(v)) return v.length === 0
  if (typeof v === 'object') return Object.keys(v).length === 0
  return false
}

export interface FlowDefinitionItem {
  id: number
  flowKey: string
  name: string
  formConf: string
  flowConf: string
  version: number
  status: number
  /** 备注 (同时作为发起入口的流程说明展示) */
  remark: string
  /** 流程分类 (自由文本分组, 空=未分类) */
  category: string
  /** 发起入口图标 (Element Plus 图标组件名, 空=默认) */
  icon: string
  /** 发起权限范围: all=全员/user=指定成员/role=指定角色 (取自节点树 start 节点) */
  startScope: string
  createdAt: string
  updatedAt: string
}

export interface FlowUserOption { id: number, nickname: string, username: string, orgName?: string }
export interface FlowRoleOption { id: number, name: string, code: string }
export interface FlowPostOption { id: number, code: string, name: string, kind: number }

/** 实例状态: 0=草稿 1=运行中 2=已通过 3=已废弃(旧) 4=已撤销 5=已终止 6=已退回 7=已撤回 */
export const FLOW_INST = { DRAFT: 0, RUNNING: 1, APPROVED: 2, REJECTED: 3, CANCELED: 4, TERMINATED: 5, RETURNED: 6, WITHDRAWN: 7 } as const

/** 任务状态: 1=待办 2=已同意/已阅 3=已驳回 4=已转出 5=已作废 7=已委派(等待被委托人提交意见) 8=委办完成(已回到原审批人) */
export const FLOW_TASK = {
  PENDING: 1, DONE: 2, REJECTED: 3, TRANSFERRED: 4, VOIDED: 5, DELEGATING: 7, DELEGATED_DONE: 8,
} as const

/** 审批节点签核方式: 1=或签 (任一人同意即过) 2=会签 (全部同意才过) */
export const FLOW_SIGN = { ANY: 1, ALL: 2 } as const

export interface FlowInstanceItem {
  id: number
  definitionId: number
  flowKey: string
  /** 业务关联ID, 0=审批中心直接发起 */
  bizId: number
  flowName: string
  title: string
  status: number
  startUserId: number
  startUserName: string
  /** 当前待审批节点名 (顿号分隔, 非运行中为空) */
  currentNodes: string
  /** 当前待办处理人 (顿号分隔, 非运行中为空) */
  currentUsers: string
  /** 当前用户相关任务: ID, 0=无 */
  taskId: number
  /** 当前用户相关任务状态: 1=待办/未读, 2=已同意(抄送=已阅), 3=已驳回, 6=已失效, 0=无 */
  taskStatus: number
  /** 任务到达时间 (停留时长计算起点) */
  taskReceiveTime: string | null
  /** 办理期限 (仅待办视角有值, null=不限) */
  dueTime: string | null
  /** 我的处理意见/处理时间 (仅已办视角有值) */
  myComment: string
  myActedAt: string | null
  /** 最近一次催办时间 (仅"我发起的"/"全部"视角有值) */
  lastUrgeAt: string | null
  createdAt: string
  updatedAt: string | null
  finishedAt: string | null
}

export interface FlowTaskItem {
  id: number
  instanceId: number
  nodeId: string
  nodeName: string
  nodeType: number
  signType: number
  assigneeId: number
  assigneeName: string
  /** 委派来源任务ID: >0=本人被委派的代办任务 (提交意见后回到原审批人终审) */
  delegateFromId: number
  status: number
  comment: string
  receiveTime: string
  /** 办理期限 (节点超时配置物化, null=不限) */
  dueTime: string | null
  actedAt: string | null
}

export interface FlowRecordItem {
  id: number
  /** 关联节点ID (自动通过/抄送等系统记录带节点, 用于流程图标注) */
  nodeId: string
  nodeName: string
  action: string
  operatorId: number
  operatorName: string
  comment: string
  createdAt: string
}

/** 可驳回到的目标节点 (历史已通过的审批节点) */
export interface FlowRejectTarget {
  nodeId: string
  nodeName: string
}

export interface FlowInstanceDetail {
  instance: FlowInstanceItem
  formConf: string
  formData: string
  flowConf: string
  tasks: FlowTaskItem[]
  records: FlowRecordItem[]
  myPendingTaskId: number
  myCcTaskId: number
  rejectTargets: FlowRejectTarget[]
  canCancel: boolean
  /** 发起人可撤回 (运行中且尚无任何审批人同意) */
  canWithdraw: boolean
  canResubmit: boolean
  prevSelfSelects: Record<string, number[]>
  /** 可催办: 运行中 + 发起人或管理员 (冷却 10 分钟由前端按 lastUrgeAt 倒计时, 后端强校验) */
  canUrge: boolean
  lastUrgeAt: string | null
  /** 可评论: 发起人 / 在该实例上有过任务的人 / 管理员 (草稿不开放) */
  canComment: boolean
  /** 管理员可改派: 运行中且存在待办审批任务 */
  canTransfer: boolean
  /** 节点规则文案 (以发起人视角解析实例快照): 流程图上未到达的节点显示"之后谁来审" */
  nodeTexts: FlowPreviewNode[]
}

/** 流程预览节点 (按当前用户解析出的审批人规则文案) */
export interface FlowPreviewNode {
  nodeId: string
  nodeName: string
  /** approver=审批, cc=抄送 */
  nodeType: string
  text: string
}

/** 各流程发起量 (近 30 天, 按发起量倒序) */
export interface FlowStatsFlow {
  flowKey: string
  name: string
  count: number
}

/** 流程概览统计: my* 恒为当前用户视角; 其余字段 scope=mine 为本人口径, scope=all 为全量口径 */
export interface FlowStatsOverview {
  myTodo: number
  myCcUnread: number
  myDone: number
  myStarted: number
  myRunning: number
  myToResubmit: number
  myDraft: number
  running: number
  approved: number
  overdue: number
  avgApproveHours: number
  todayStarted: number
  monthStarted: number
  pendingApprovals: number
  flows: FlowStatsFlow[]
  /** 流程筛选项 (mine=与我相关的流程; all=全部; 按最近使用排序) */
  flowOptions: FlowStatsFlow[]
}

/** 实例列表视角 */
export type FlowInstScope = 'todo' | 'done' | 'mine' | 'ccme' | 'draft' | 'all'

/** 统计卡片条目 (审批中心 / 实例管理概览) */
export interface FlowStatItem {
  /** 点击卡片时抛出的 key; 空串=纯展示不可点击 */
  key: string
  label: string
  value: number
  hint?: string
  hintType?: 'danger' | 'warning' | 'info'
  tone?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
}

/** 实例列表/导出共用过滤条件 */
export interface FlowInstQuery {
  scope: FlowInstScope
  keyword?: string
  status?: number
  /** 状态多选, 逗号分隔如 "6,7" (mine/all 视角; 优先于 status) */
  statuses?: string
  flowKey?: string
  /** done: 2=我同意的/3=我驳回的/6=已失效; ccme: 1=未读/2=已阅 */
  taskStatus?: number
  /** 发起时间范围 (YYYY-MM-DD HH:mm:ss) */
  startAt?: string
  endAt?: string
  /** 发起人筛选 (仅 all 视角) */
  startUserId?: number
}

export function useFlowApi() {
  const r = useRequest()
  return {
    // 流程定义
    defList: (params: { keyword?: string, status?: number, version?: number, category?: string, page?: number, pageSize?: number }) =>
      r.get<{ list: FlowDefinitionItem[], total: number }>('/flow/definitions', params),
    defUsable: () =>
      r.get<{ list: FlowDefinitionItem[] }>('/flow/definitions/usable'),
    defDetail: (id: number) => r.get<FlowDefinitionItem>(`/flow/definitions/${id}`),
    /** 流程预览: 按当前用户解析各节点审批人规则 */
    defPreview: (id: number, opts?: { silent?: boolean }) =>
      r.get<{ nodes: FlowPreviewNode[] }>(`/flow/definitions/${id}/preview`, undefined, opts),
    defCreate: (data: { flowKey?: string, name: string, formConf?: string, flowConf?: string, remark?: string, category?: string, icon?: string }) =>
      r.post<{ id: number }>('/flow/definitions', data),
    defUpdate: (id: number, data: { flowKey?: string, name: string, formConf: string, flowConf: string, remark?: string, category?: string, icon?: string }) =>
      r.put(`/flow/definitions/${id}`, data),
    defRemove: (id: number) => r.del(`/flow/definitions/${id}`),
    defPublish: (id: number) => r.post<{ id: number, version: number }>(`/flow/definitions/${id}/publish`),
    defDisable: (id: number) => r.post(`/flow/definitions/${id}/disable`),
    // 设计器选项
    options: () => r.get<{ users: FlowUserOption[], roles: FlowRoleOption[], posts: FlowPostOption[] }>('/flow/designer/options'),
    // 实例
    instStart: (data: { definitionId: number, title: string, formData?: Record<string, any>, selfSelects?: Record<string, number[]>, draftId?: number }) =>
      r.post<{ id: number }>('/flow/instances', data),
    instList: (params: FlowInstQuery & { page?: number, pageSize?: number }) =>
      r.get<{ list: FlowInstanceItem[], total: number }>('/flow/instances', params),
    /** 保存草稿: id=0 新建, >0 覆盖本人草稿 */
    instDraftSave: (data: { id: number, definitionId: number, title: string, formData: Record<string, any>, selfSelects?: Record<string, number[]> }) =>
      r.post<{ id: number }>('/flow/instances/draft', data),
    instDraftDelete: (id: number) => r.del(`/flow/instances/drafts/${id}`),
    /** 导出当前视角的实例 (xlsx; 条件与列表一致, 上限 5000 行) */
    instExport: (params: FlowInstQuery) => r.download('/flow/instances/export', params),
    instDetail: (id: number) => r.get<FlowInstanceDetail>(`/flow/instances/${id}`),
    instCancel: (id: number) => r.post(`/flow/instances/${id}/cancel`),
    instWithdraw: (id: number) => r.post(`/flow/instances/${id}/withdraw`),
    instResubmit: (id: number, data: { formData?: Record<string, any>, selfSelects?: Record<string, number[]> }) =>
      r.post(`/flow/instances/${id}/resubmit`, data),
    instTerminate: (id: number, comment: string) => r.post(`/flow/instances/${id}/terminate`, { comment }),
    instUrge: (id: number, comment: string) => r.post(`/flow/instances/${id}/urge`, { comment }),
    /** 评论: 仅追加流转记录并通知发起人与当前审批人, 不改变流程走向 */
    instComment: (id: number, content: string) => r.post(`/flow/instances/${id}/comment`, { content }),
    // 任务
    taskApprove: (id: number, comment: string, opts?: { silent?: boolean }) =>
      r.post(`/flow/tasks/${id}/approve`, { comment }, opts),
    /** 批量同意: 逐条独立事务, 返回 {total, success, failures:[{taskId,error}]} */
    taskBatchApprove: (ids: number[], comment: string, opts?: { silent?: boolean }) =>
      r.post<{ total: number, success: number, failures: { taskId: number, error: string }[] }>('/flow/tasks/batch-approve', { ids, comment }, opts),
    taskReject: (id: number, comment: string, targetNodeId?: string) =>
      r.post(`/flow/tasks/${id}/reject`, { comment, targetNodeId: targetNodeId || undefined }),
    /** 转办 (处理人本人) / 改派 (管理员操作他人待办) */
    taskTransfer: (id: number, targetUserId: number, comment: string) =>
      r.post(`/flow/tasks/${id}/transfer`, { targetUserId, comment }),
    taskDelegate: (id: number, targetUserId: number, comment: string) =>
      r.post(`/flow/tasks/${id}/delegate`, { targetUserId, comment }),
    taskDelegateResolve: (id: number, comment: string) =>
      r.post(`/flow/tasks/${id}/delegateResolve`, { comment }),
    taskAppend: (id: number, userIds: number[], comment: string) =>
      r.post(`/flow/tasks/${id}/append`, { userIds, comment }),
    taskReduce: (id: number, userIds: number[], comment: string) =>
      r.post(`/flow/tasks/${id}/reduce`, { userIds, comment }),
    taskRead: (id: number, opts?: { silent?: boolean }) => r.put(`/flow/tasks/${id}/read`, undefined, opts),
    /** 抄送全部已读: 返回本次标记条数 */
    taskReadAll: () => r.put<{ affected: number }>('/flow/tasks/read-all'),
    taskCount: () => r.get<{ todo: number, cc: number }>('/flow/tasks/count'),
    // 统计
    statsOverview: (scope: 'mine' | 'all' = 'mine') =>
      r.get<FlowStatsOverview>('/flow/stats/overview', { scope }),
  }
}

/** 实例状态文本/颜色 */
export const flowInstStatusMap: Record<number, { text: string, tag: string }> = {
  0: { text: '草稿', tag: 'info' },
  1: { text: '运行中', tag: 'primary' },
  2: { text: '已通过', tag: 'success' },
  3: { text: '已驳回(旧)', tag: 'info' },
  4: { text: '已撤销', tag: 'info' },
  5: { text: '已终止', tag: 'warning' },
  6: { text: '被驳回', tag: 'danger' },
  7: { text: '已撤回', tag: 'warning' },
}

/** 任务状态文本/颜色 */
export const flowTaskStatusMap: Record<number, { text: string, tag: string }> = {
  1: { text: '待办', tag: 'primary' },
  2: { text: '已同意', tag: 'success' },
  3: { text: '已驳回', tag: 'danger' },
  4: { text: '已转出', tag: 'info' },
  5: { text: '已作废', tag: 'info' },
  6: { text: '已失效', tag: 'info' },
  7: { text: '已委派', tag: 'warning' },
  8: { text: '委办完成', tag: 'success' },
}

/** 流转动作文本 */
export const flowActionMap: Record<string, string> = {
  submit: '提交申请',
  resubmit: '修改后重新提交',
  approve: '同意',
  autoApprove: '自动通过',
  reject: '驳回',
  back: '退回到',
  cancel: '撤销',
  withdraw: '撤回',
  cc: '抄送',
  comment: '评论',
  finish: '流程通过',
  transfer: '转办',
  delegate: '委派',
  delegateResolve: '委派处理',
  terminate: '终止',
  urge: '催办',
  append: '加签',
  reduce: '减签',
  timeoutRemind: '超时提醒',
  timeoutTransfer: '超时转办',
  timeoutApprove: '超时自动通过',
}

/** 收集节点树中所有"发起人自选"节点 (审批与抄送均可自选; 发起/重提弹窗需要动态选人) */
export function collectSelfSelectNodes(root: FlowNode | null | undefined): FlowNode[] {
  const out: FlowNode[] = []
  const walk = (n: FlowNode | null | undefined) => {
    let cur: FlowNode | null | undefined = n
    while (cur) {
      if ((cur.type === 'approver' || cur.type === 'cc') && cur.approverType === 'selfSelect') out.push(cur)
      if (cur.type === 'condition') {
        for (const b of cur.branches || []) walk(b.child)
      }
      cur = cur.child
    }
  }
  // 入参通常是 start 根节点: 从它的第一个子节点开始; 直接传子树时从该节点本身开始
  walk(root && root.type === 'start' ? root.child : root)
  return out
}

/** 提交审批公共弹窗的发起参数 (人工发起直接用; 业务模式由页面转交自己的 API) */
export interface FlowSubmitPayload {
  definitionId: number
  title: string
  formData: Record<string, any>
  selfSelects: Record<string, number[]>
}

/** 节点运行状态 (流程图着色用) */
export interface FlowNodeState {
  state: 'done' | 'current' | 'rejected' | 'voided'
  users: string[]
  time: string
}

/** 由任务列表聚合各节点运行状态 (流程图/进度展示的公共依据)。
 *  多轮退回/重提/驳回后, 节点会存在多轮任务 —— 状态只看"最新一轮"
 *  (同轮任务 receive_time 相同), 旧轮次的驳回/作废/失效不覆盖最新轮结果:
 *  最新轮任一驳回→rejected; 有待办→current; 有通过→done; 否则 voided */
export function flowStatesFromTasks(tasks: FlowTaskItem[] = []): Record<string, FlowNodeState> {
  // nodeId -> receiveTime -> 该轮任务
  const rounds = new Map<string, Map<string, FlowTaskItem[]>>()
  for (const t of tasks) {
    let byTime = rounds.get(t.nodeId)
    if (!byTime) { byTime = new Map(); rounds.set(t.nodeId, byTime) }
    const key = t.receiveTime || ''
    const arr = byTime.get(key) || []
    arr.push(t)
    byTime.set(key, arr)
  }
  const out: Record<string, FlowNodeState> = {}
  for (const [nodeId, byTime] of rounds) {
    const latestKey = [...byTime.keys()].sort().pop() || ''
    const ts = byTime.get(latestKey) || []
    let state: FlowNodeState['state']
    if (ts.some(t => t.status === 3)) state = 'rejected'
    else if (ts.some(t => t.status === 1)) state = 'current'
    else if (ts.some(t => t.status === 2)) state = 'done'
    else state = 'voided'
    const acted = ts.filter(t => t.actedAt).map(t => t.actedAt as string).sort()
    // 进行中节点只列真正在办的人 (待办 + 委派中): 转办后原处理人、会签被减掉的人、
    // 或签里已被他人抢先通过而作废的人都不再显示; 已结束的节点保留全部处理人作为留痕
    out[nodeId] = {
      state,
      users: flowNodeHandlers(tasks, state === 'current'
        ? ts.filter(t => t.status === FLOW_TASK.PENDING || t.status === FLOW_TASK.DELEGATING)
        : ts, state === 'current'),
      time: (acted[acted.length - 1] || ts[0]?.receiveTime || '').slice(0, 16),
    }
  }
  return out
}

/** 节点处理人文案。进行中节点的委派关系显示为 "原审批人 → 代办人(代办)", 代办任务不再单独列出
 *  (委派中原审批人仍是负责人, 只列代办人会让人以为审批人被换掉了) */
function flowNodeHandlers(all: FlowTaskItem[], active: FlowTaskItem[], current: boolean): string[] {
  const out: string[] = []
  for (const t of active) {
    if (!current) { out.push(t.assigneeName); continue }
    if (t.status === FLOW_TASK.DELEGATING) {
      const d = all.find(x => x.delegateFromId === t.id && x.status === FLOW_TASK.PENDING)
      out.push(d ? `${t.assigneeName} → ${d.assigneeName}(代办)` : t.assigneeName)
    }
    else if (t.status === FLOW_TASK.PENDING) {
      const from = t.delegateFromId ? all.find(x => x.id === t.delegateFromId) : undefined
      if (from && from.status === FLOW_TASK.DELEGATING) {
        // 原审批人也在本轮列表里时, 已随其"委派中"那一行一并显示
        if (!active.includes(from)) out.push(`${from.assigneeName} → ${t.assigneeName}(代办)`)
      }
      else out.push(t.assigneeName)
    }
  }
  return out
}

/** 在任务聚合状态之上叠加流转记录里的"自动通过"节点:
 *  审批人为发起人本人被自动通过的节点不生成任务行, 仅有一条 autoApprove 系统记录,
 *  不叠加的话流程图上该节点会永远显示"未经过"。 */
export function flowStatesWithRecords(
  tasks: FlowTaskItem[] = [],
  records: FlowRecordItem[] = [],
): Record<string, FlowNodeState> {
  const states = flowStatesFromTasks(tasks)
  for (const r of records) {
    if (r.action !== 'autoApprove' || !r.nodeId) continue
    const time = (r.createdAt || '').slice(0, 16)
    const cur = states[r.nodeId]
    // 任务轮次不早于这条记录时以任务为准 (同节点不同轮次可能一轮自审、一轮他人审)
    if (cur && cur.time >= time) continue
    states[r.nodeId] = { state: 'done', users: ['发起人本人 · 自动通过'], time }
  }
  return states
}

/** 实例状态 → 流程图终点样式 */
export function flowEndState(status: number): { state: 'done' | 'rejected' | 'voided' | 'warn' | 'wait', text: string } {
  if (status === 2) return { state: 'done', text: '流程通过' }
  if (status === 6) return { state: 'rejected', text: '退回发起人' }
  if (status === 7) return { state: 'voided', text: '已撤回待修改' }
  if (status === 4) return { state: 'voided', text: '已撤销' }
  if (status === 5) return { state: 'warn', text: '已终止' }
  if (status === 0) return { state: 'wait', text: '草稿未提交' }
  return { state: 'wait', text: '结束' }
}

/** 发起权限范围选项 (流程定义 start 节点配置) */
export const flowStartScopeOptions = [
  { value: 'all', label: '全员可发起' },
  { value: 'user', label: '指定成员' },
  { value: 'role', label: '指定角色' },
]

/** 发起入口可选图标 (Element Plus 图标组件名; 全部图标已全局注册, 自定义名称亦可直接生效) */
export const flowIconOptions: string[] = [
  'Stamp', 'Tickets', 'Document', 'Notebook', 'Memo', 'Calendar', 'Clock', 'Coin', 'Wallet',
  'CreditCard', 'Van', 'ShoppingCart', 'Box', 'Goods', 'OfficeBuilding', 'House', 'Suitcase',
  'User', 'UserFilled', 'Avatar', 'Postcard', 'Message', 'Phone', 'Bell', 'Flag', 'Star',
  'Collection', 'Files', 'Folder', 'FolderOpened', 'DataAnalysis', 'TrendCharts', 'PieChart',
  'Tools', 'Setting', 'Monitor', 'Cpu', 'Camera', 'Picture', 'Promotion', 'Compass', 'Guide',
  'CircleCheck', 'SuccessFilled', 'Warning', 'Umbrella', 'Sunny', 'FirstAidKit', 'Bicycle', 'Football',
]

/** 默认流程图标 (未配置图标时使用) */
export const FLOW_DEFAULT_ICON = 'Stamp'

/** 流程分类常用选项 (仅作输入建议, 分类是自由文本不限于这些) */
export const flowCategoryPresets = ['人事', '财务', '行政', '采购', '合同', '测试', '其他']

/** 审批意见常用语 (localStorage 持久化; 详情页同意/驳回框的快捷选择)。
 *  按用户 ID 分键存放 —— 同一台电脑换账号登录时, 不应看到上一个人存的常用意见 */
const COMMENT_PRESETS_KEY = 'hinay_flow_comment_presets'
const COMMENT_PRESETS_MAX = 10

function presetKey(userId: number | string) {
  return `${COMMENT_PRESETS_KEY}:${userId}`
}

/** 读取某用户的常用意见列表 */
export function loadCommentPresets(userId: number | string): string[] {
  if (!import.meta.client) return []
  try {
    const raw = localStorage.getItem(presetKey(userId))
    const arr = raw ? JSON.parse(raw) : []
    return Array.isArray(arr) ? arr.filter((x: any) => typeof x === 'string' && x.trim()) : []
  }
  catch { return [] }
}

/** 保存一条常用意见 (去重后置顶, 最多保留 10 条) */
export function saveCommentPreset(userId: number | string, text: string) {
  if (!import.meta.client) return
  const t = text.trim()
  if (!t) return
  const next = [t, ...loadCommentPresets(userId).filter((x: any) => x !== t)].slice(0, COMMENT_PRESETS_MAX)
  try { localStorage.setItem(presetKey(userId), JSON.stringify(next)) } catch {}
}

/** 删除一条常用意见 */
export function removeCommentPreset(userId: number | string, text: string) {
  if (!import.meta.client) return
  const next = loadCommentPresets(userId).filter((x: any) => x !== text)
  try { localStorage.setItem(presetKey(userId), JSON.stringify(next)) } catch {}
}

/** 服务端时间字符串 ("YYYY-MM-DD HH:mm:ss") → 毫秒时间戳; 无值/非法返回 null。
 *  Safari 不认空格分隔, 统一替换为 ISO 的 "T" 再解析 */
export function parseServerTime(s?: string | null): number | null {
  if (!s) return null
  const t = new Date(s.includes(' ') ? s.replace(' ', 'T') : s).getTime()
  return Number.isNaN(t) ? null : t
}

/** 毫秒时长 → 人读文案: 刚刚 / N 分钟 / N 小时 M 分 / N 天 M 小时
 *  @param zeroText 不足 1 分钟时的文案 —— 默认"刚刚"用于"距今多久"; 表示一段已结束的时长时应传"不足 1 分钟" */
export function humanDuration(ms: number, zeroText = '刚刚'): string {
  const mins = Math.max(0, Math.floor(ms / 60000))
  if (mins < 1) return zeroText
  if (mins < 60) return `${mins} 分钟`
  const hours = Math.floor(mins / 60)
  if (hours < 24) return mins % 60 ? `${hours} 小时 ${mins % 60} 分` : `${hours} 小时`
  return hours % 24 ? `${Math.floor(hours / 24)} 天 ${hours % 24} 小时` : `${Math.floor(hours / 24)} 天`
}

/** 平均审批耗时 (小时) → 展示数值与单位: 不足 1 小时改按分钟展示 ("0.1 小时"不好读); 无数据时单位仍为小时 */
export function avgApproveText(hours: number): { value: number, unit: '分钟' | '小时' } {
  if (hours > 0 && hours < 1) return { value: Math.max(1, Math.round(hours * 60)), unit: '分钟' }
  return { value: Math.round(hours * 10) / 10, unit: '小时' }
}

/** 同一实例两次催办的最小间隔 (与后端 urgeCooldown 一致) */
export const FLOW_URGE_COOLDOWN_MS = 10 * 60 * 1000

/** 距离可再次催办的剩余毫秒数 (0=现在即可催办) */
export function urgeRemainMs(lastUrgeAt: string | null | undefined): number {
  const last = parseServerTime(lastUrgeAt)
  if (last == null) return 0
  return Math.max(0, last + FLOW_URGE_COOLDOWN_MS - Date.now())
}

/** 催办冷却剩余文案; 传 0 表示当前可催办 */
export function urgeCooldownText(remainMs: number): string {
  const mins = Math.ceil(remainMs / 60000)
  if (mins >= 60) return `催办冷却中, 约 ${Math.floor(mins / 60)} 小时 ${mins % 60} 分后可再次催办`
  return `催办冷却中, 约 ${mins} 分钟后可再次催办`
}

/** 待办是否已超过办理期限 */
export function isTaskOverdue(dueTime: string | null | undefined): boolean {
  const due = parseServerTime(dueTime)
  return due != null && Date.now() > due
}

/** 安全解析节点树 JSON (解析失败返回 null) */
export function parseFlowConf(s: string | null | undefined): FlowNode | null {
  if (!s) return null
  try {
    const v = JSON.parse(s)
    return v && typeof v === 'object' ? (v as FlowNode) : null
  }
  catch { return null }
}

/** 安全解析表单数据 JSON (解析失败返回空对象) */
export function parseFormData(s: string | null | undefined): Record<string, any> {
  if (!s) return {}
  try {
    const v = JSON.parse(s)
    return v && typeof v === 'object' && !Array.isArray(v) ? v : {}
  }
  catch { return {} }
}

/** 流程发起入口可显示的说明 (备注为空时回退为流程标识) */
export function flowDesc(def: Pick<FlowDefinitionItem, 'remark' | 'flowKey'>): string {
  return (def.remark || '').trim() || `标识: ${def.flowKey}`
}

/** 按分类分组流程 (保持传入顺序; 空分类归入"未分类"并排在最后) */
export function groupFlowsByCategory<T extends { category?: string }>(list: T[]): { category: string, items: T[] }[] {
  const groups = new Map<string, T[]>()
  for (const it of list) {
    const key = (it.category || '').trim() || ''
    if (!groups.has(key)) groups.set(key, [])
    groups.get(key)!.push(it)
  }
  const named = [...groups.entries()].filter(([k]) => k !== '')
  const uncategorized = groups.get('')
  const out = named.map(([category, items]) => ({ category, items }))
  if (uncategorized && uncategorized.length) out.push({ category: '未分类', items: uncategorized })
  return out
}
