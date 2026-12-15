<script setup lang="ts">
/**
 * 流程定义管理: 列表 + 设计器 (基本信息/表单设计/流程设计) + 发布版本管理。
 * - 基本信息: 分类 (发起入口按分类分组) / 图标 / 流程说明 (作为发起入口的流程描述);
 * - 发起权限在"流程设计"里点发起人胶囊配置 (全员/指定成员/指定角色);
 * - 定义可复制、导出 JSON、导入 JSON (跨环境迁移: 标识留空自动生成, 避免与来源版本组冲突);
 * - 已发布的流程可在行内直接发起 (公共弹窗 FlowSubmitDialog)。
 */
import { computed, onActivated, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  ArrowDown, CopyDocument, Delete, Download, Edit, FullScreen, Plus, Position, Promotion, Search, Upload, VideoPause,
} from '@element-plus/icons-vue'
import { useUserStore } from '~/stores/user'
import {
  useFlowApi, flowCategoryPresets, flowIconOptions, FLOW_DEFAULT_ICON,
  type FlowDefinitionItem, type FlowFormField, type FlowNode, type FlowRoleOption, type FlowUserOption, type FlowPostOption,
} from '~/composables/useApi/flow'
import FormDesigner from '~/components/flow/FormDesigner.vue'
import FlowDesigner from '~/components/flow/FlowDesigner.vue'
import FlowSubmitDialog from '~/components/flow/FlowSubmitDialog.vue'

definePageMeta({ title: '流程定义', keepalive: true })
defineOptions({ name: 'flow-definitions' })

const api = useFlowApi()
const userStore = useUserStore()

/** 确认框: 返回是否确认 (取消/关闭不抛未捕获异常) */
async function confirmBox(msg: string, title: string, type: 'info' | 'warning' = 'info') {
  return ElMessageBox.confirm(msg, title, { type }).then(() => true).catch(() => false)
}

// ============================================================
// 列表
// ============================================================
const loading = ref(false)
const list = ref<FlowDefinitionItem[]>([])
const total = ref(0)
const query = reactive({
  keyword: '',
  status: undefined as number | undefined,
  version: undefined as number | null | undefined,
  category: '',
  page: 1,
  pageSize: 10,
})

async function load() {
  loading.value = true
  try {
    // el-input-number 清空时置 null, ufo 序列化只跳过 undefined, 需归一化避免发出 version=
    const res = await api.defList({ ...query, version: query.version ?? undefined, category: query.category.trim() || undefined })
    list.value = res.list || []
    total.value = res.total || 0
  } finally { loading.value = false }
}

function search() { query.page = 1; load() }

function resetQuery() {
  query.keyword = ''
  query.status = undefined
  query.version = undefined
  query.category = ''
  query.page = 1
  load()
}

function statusInfo(row: FlowDefinitionItem) {
  if (row.version === 0) return { text: '草稿', tag: 'info' as const }
  if (row.status === 2) return { text: `v${row.version} 已停用`, tag: 'warning' as const }
  return { text: `v${row.version} 已发布`, tag: 'success' as const }
}

/** 是否可发起: 已发布 (发起权限由发起弹窗按当前用户再校验) */
const canStart = (row: FlowDefinitionItem) => row.status === 1 && row.version > 0

function startScopeText(row: FlowDefinitionItem) {
  const s = row.startScope
  if (!s || s === 'all') return '全员'
  return s === 'role' ? '指定角色' : '指定成员'
}

function onMore(cmd: string, row: FlowDefinitionItem) {
  if (cmd === 'copy') openCopy(row)
  else if (cmd === 'export') handleExport(row)
  else if (cmd === 'delete') handleDelete(row)
}

// ============================================================
// 设计器 (新增/编辑/查看)
// ============================================================
const users = ref<FlowUserOption[]>([])
const roles = ref<FlowRoleOption[]>([])
const posts = ref<FlowPostOption[]>([])

const editVisible = ref(false)
const editMode = ref<'create' | 'edit' | 'view'>('create')
const editId = ref(0)
const submitting = ref(false)
const editForm = reactive({
  name: '', flowKey: '', remark: '', category: '', icon: '',
  fields: [] as FlowFormField[],
  root: null as FlowNode | null,
})

const editTitle = computed(() => ({ create: '新增流程', edit: '编辑流程', view: '查看流程' })[editMode.value])
const editorFullscreen = ref(false)
const editIdPublished = ref(false)

function parseSafe<T>(s: string, fallback: T): T {
  try { return s ? JSON.parse(s) as T : fallback } catch { return fallback }
}

function resetEditForm() {
  editId.value = 0
  editIdPublished.value = false
  editorFullscreen.value = false
  editForm.flowKey = ''
  editForm.remark = ''
  editForm.category = ''
  editForm.icon = ''
  editForm.fields = [{ key: 'reason', label: '申请事由', type: 'textarea', required: true }]
  editForm.root = { id: 'start', type: 'start', name: '发起人', child: { id: 'n1', type: 'approver', name: '审批人', approverType: 'selfSelect', approverIds: [], signType: 'any' } }
}

function openCreate() {
  editMode.value = 'create'
  resetEditForm()
  editForm.name = ''
  editVisible.value = true
}

function openEdit(row: FlowDefinitionItem, mode: 'edit' | 'view') {
  editMode.value = mode
  editId.value = row.id
  editIdPublished.value = row.status === 1 && row.version > 0
  editorFullscreen.value = false
  editForm.name = row.name
  editForm.flowKey = row.flowKey
  editForm.remark = row.remark
  editForm.category = row.category || ''
  editForm.icon = row.icon || ''
  editForm.fields = parseSafe<FlowFormField[]>(row.formConf, [])
  editForm.root = parseSafe<FlowNode | null>(row.flowConf, null)
  if (!editForm.root) editForm.root = { id: 'start', type: 'start', name: '发起人' }
  editVisible.value = true
}

/** 以一份现成配置打开"新增" (复制/导入共用): 标识留空自动生成, 不与来源共用版本组 */
function openFrom(data: {
  name?: string, remark?: string, category?: string, icon?: string, formConf: unknown, flowConf: unknown,
}) {
  editMode.value = 'create'
  resetEditForm()
  editForm.name = data.name || ''
  editForm.remark = data.remark || ''
  editForm.category = data.category || ''
  editForm.icon = data.icon || ''
  editForm.fields = Array.isArray(data.formConf) ? data.formConf as FlowFormField[] : []
  const root = data.flowConf
  editForm.root = root && typeof root === 'object' ? root as FlowNode : { id: 'start', type: 'start', name: '发起人' }
  editVisible.value = true
}

async function handleSave() {
  if (!editForm.name.trim()) { ElMessage.warning('请输入流程名称'); return }
  submitting.value = true
  try {
    const payload = {
      name: editForm.name.trim(),
      flowKey: editForm.flowKey,
      remark: editForm.remark,
      category: editForm.category.trim(),
      icon: editForm.icon,
      formConf: JSON.stringify(editForm.fields),
      flowConf: JSON.stringify(editForm.root),
    }
    if (editMode.value === 'create') {
      const res = await api.defCreate(payload)
      editId.value = res.id
      ElMessage.success('已保存草稿, 发布后可发起')
    } else {
      await api.defUpdate(editId.value, payload)
      ElMessage.success(editIdPublished.value ? '已保存, 对新发起即时生效' : '已保存')
    }
    editMode.value = 'edit'
    editVisible.value = false
    load()
  } catch {} finally { submitting.value = false }
}

async function handlePublish(row: FlowDefinitionItem) {
  const ok = await confirmBox(`发布「${row.name}」? 版本号将 +1 并立即可发起; 之后仍可继续编辑, 修改对新发起即时生效。`, '发布确认')
  if (!ok) return
  try {
    const res = await api.defPublish(row.id)
    ElMessage.success(`已发布 v${res.version}`)
    load()
  } catch {}
}

async function handleDisable(row: FlowDefinitionItem) {
  const ok = await confirmBox(`停用「${row.name}」v${row.version}? 停用后不可再发起, 在途流程不受影响。`, '停用确认', 'warning')
  if (!ok) return
  try {
    await api.defDisable(row.id)
    ElMessage.success('已停用')
    load()
  } catch {}
}

async function handleDelete(row: FlowDefinitionItem) {
  if (row.version > 0) { ElMessage.warning('已发布过的流程不允许删除 (仅草稿可删除)'); return }
  const ok = await confirmBox(`删除草稿「${row.name}」? 删除后不可恢复。`, '删除确认', 'warning')
  if (!ok) return
  try {
    await api.defRemove(row.id)
    ElMessage.success('已删除')
    load()
  } catch {}
}

// ============================================================
// 复制 / 导出 JSON / 导入 JSON
// ============================================================
function openCopy(row: FlowDefinitionItem) {
  openFrom({
    name: `${row.name} (副本)`,
    remark: row.remark,
    category: row.category,
    icon: row.icon,
    formConf: parseSafe(row.formConf, []),
    flowConf: parseSafe(row.flowConf, null),
  })
  ElMessage.info('已带入原流程的表单与流程设计, 标识将自动生成; 保存后为一份新草稿')
}

/** 导出内容 = 设计器的全部配置 (基本信息 + 表单字段 + 节点树), 不含版本与状态 */
function handleExport(row: FlowDefinitionItem) {
  const data = {
    name: row.name,
    flowKey: row.flowKey,
    remark: row.remark,
    category: row.category || '',
    icon: row.icon || '',
    formConf: parseSafe(row.formConf, []),
    flowConf: parseSafe(row.flowConf, null),
  }
  const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `${row.flowKey || row.name}.flow.json`
  a.click()
  URL.revokeObjectURL(url)
}

const importInput = ref<HTMLInputElement>()

async function handleImportFile(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = '' // 清空以便重复选择同一文件
  if (!file) return
  try {
    if (file.size > 1024 * 1024) throw new Error('too large')
    const data = JSON.parse(await file.text())
    if (!data || typeof data !== 'object' || Array.isArray(data)) throw new Error('format')
    const hasForm = Array.isArray(data.formConf)
    const hasFlow = !!data.flowConf && typeof data.flowConf === 'object'
    if (!hasForm && !hasFlow) throw new Error('format')
    openFrom({
      name: String(data.name || '').slice(0, 50) + ' (导入)',
      remark: String(data.remark || ''),
      category: String(data.category || ''),
      icon: String(data.icon || ''),
      formConf: hasForm ? data.formConf : [],
      flowConf: hasFlow ? data.flowConf : null,
    })
    ElMessage.success(`已读取「${file.name}」, 请检查表单与流程设计后保存`)
  } catch {
    ElMessage.error('导入失败: 文件不是有效的流程定义 JSON (应为本页"导出 JSON"生成的文件)')
  }
}

// ============================================================
// 发起流程 (公共弹窗 FlowSubmitDialog: 选流程/表单/自选审批人/必填校验统一在这里)
// ============================================================
const startVisible = ref(false)
const startDefId = ref(0)

function openStart(row: FlowDefinitionItem) {
  startDefId.value = row.id
  startVisible.value = true
}

function openStartAny() {
  startDefId.value = 0
  startVisible.value = true
}

function onSubmitted(id: number) {
  navigateTo({ path: '/flow/detail', query: { id: String(id) } })
}

onMounted(async () => {
  load()
  try {
    const opt = await api.options()
    users.value = opt.users || []
    roles.value = opt.roles || []
    posts.value = opt.posts || []
  } catch {}
})
// keep-alive 缓存页: 再次进入时刷新 (发布/停用/发起范围可能已变化);
// 首次进入 onMounted 与 onActivated 会同时触发, 跳过首次 activated 防首屏请求发两遍
let skipFirstActivated = true
onActivated(() => {
  if (skipFirstActivated) { skipFirstActivated = false; return }
  load()
})
</script>

<template>
  <div class="page">
    <el-card>
      <el-form inline @submit.prevent>
        <el-form-item label="搜索">
          <el-input v-model="query.keyword" placeholder="名称/标识" clearable @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="分类">
          <el-select v-model="query.category" clearable filterable allow-create default-first-option placeholder="全部" style="width:140px" @change="search">
            <el-option v-for="c in flowCategoryPresets" :key="c" :label="c" :value="c" />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" clearable placeholder="全部" style="width:130px" @change="search">
            <el-option label="草稿" :value="0" />
            <el-option label="已发布" :value="1" />
            <el-option label="已停用" :value="2" />
          </el-select>
        </el-form-item>
        <el-form-item label="版本">
          <el-input-number v-model="query.version" :min="0" :max="999" step-strictly controls-position="right"
            :value-on-clear="null" placeholder="0" style="width:120px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button @click="resetQuery">重置</el-button>
          <el-button v-permission="'flow:definition:create'" type="success" :icon="Plus" @click="openCreate">新增流程</el-button>
          <el-button v-permission="'flow:definition:create'" plain :icon="Upload" @click="importInput?.click()">导入 JSON</el-button>
          <input ref="importInput" type="file" accept=".json,application/json" style="display:none" @change="handleImportFile">
          <el-button v-permission="'flow:instance:start'" type="warning" plain :icon="Position" @click="openStartAny">发起流程</el-button>
        </el-form-item>
      </el-form>

      <el-table v-loading="loading" :data="list" border stripe style="margin-top:8px">
        <template #empty>
          <el-empty description="暂无流程定义, 点击「新增流程」创建" :image-size="88" />
        </template>
        <el-table-column prop="id" label="ID" width="70" />
        <el-table-column label="流程" min-width="190">
          <template #default="{ row }">
            <div class="fdx-flow">
              <span class="fdx-flow-ico"><el-icon :size="15"><component :is="row.icon || FLOW_DEFAULT_ICON" /></el-icon></span>
              <div class="fdx-flow-body">
                <div class="fdx-flow-name" :title="row.name">{{ row.name }}</div>
                <div class="fdx-flow-key">{{ row.flowKey }}</div>
              </div>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="分类" width="110">
          <template #default="{ row }">
            <el-tag v-if="row.category" size="small" effect="plain">{{ row.category }}</el-tag>
            <span v-else class="fdx-muted">未分类</span>
          </template>
        </el-table-column>
        <el-table-column label="发起权限" width="100">
          <template #default="{ row }">
            <el-tooltip :content="row.startScope && row.startScope !== 'all' ? '仅指定对象可在审批中心发起 (业务页面发起不受限)' : '全员可发起'" placement="top">
              <span>{{ startScopeText(row) }}</span>
            </el-tooltip>
          </template>
        </el-table-column>
        <el-table-column label="版本" width="120">
          <template #default="{ row }">
            <el-tag :type="statusInfo(row).tag">{{ statusInfo(row).text }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="remark" label="说明" min-width="180" show-overflow-tooltip />
        <el-table-column prop="updatedAt" label="更新时间" width="170" />
        <el-table-column label="操作" width="290" fixed="right">
          <template #default="{ row }">
            <el-button v-permission="'flow:definition:update'" link type="primary" :icon="Edit"
              @click="openEdit(row, 'edit')">编辑</el-button>
            <el-button v-if="canStart(row)" v-permission="'flow:instance:start'" link type="success" :icon="Position"
              @click="openStart(row)">发起</el-button>
            <el-button v-if="row.version === 0 || row.status === 2" v-permission="'flow:definition:publish'" link type="success" :icon="Promotion"
              @click="handlePublish(row)">发布</el-button>
            <el-button v-if="row.status === 1" v-permission="'flow:definition:publish'" link type="warning" :icon="VideoPause"
              @click="handleDisable(row)">停用</el-button>
            <el-dropdown class="fdx-more" trigger="click" @command="(cmd: string) => onMore(cmd, row)">
              <el-button link type="primary">
                更多<el-icon class="el-icon--right"><ArrowDown /></el-icon>
              </el-button>
              <template #dropdown>
                <el-dropdown-menu>
                  <!-- el-dropdown-item 是碎片根组件, v-permission 指令对它不生效, 这里用 v-if 判权限 -->
                  <el-dropdown-item v-if="userStore.hasPermission('flow:definition:create')" command="copy" :icon="CopyDocument">复制</el-dropdown-item>
                  <el-dropdown-item command="export" :icon="Download">导出 JSON</el-dropdown-item>
                  <!-- 已发布过的流程不允许删除 (有在途/历史实例引用) -->
                  <el-dropdown-item v-if="row.version === 0 && userStore.hasPermission('flow:definition:delete')" command="delete" :icon="Delete" divided>删除</el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
          </template>
        </el-table-column>
      </el-table>

      <el-pagination v-model:current-page="query.page" v-model:page-size="query.pageSize"
        :total="total" :page-sizes="[10, 20, 50]"
        layout="total, sizes, prev, pager, next, jumper"
        style="margin-top:16px;justify-content:flex-end"
        @current-change="load" @size-change="load" />
    </el-card>

    <!-- 流程设计器 -->
    <el-dialog v-model="editVisible" :fullscreen="editorFullscreen" :width="editorFullscreen ? '100%' : '94%'"
      :top="editorFullscreen ? '0' : '3vh'" destroy-on-close class="flow-editor-dialog">
      <template #header>
        <div class="fe-header">
          <span style="font-weight:600">{{ editTitle }}</span>
          <el-tooltip :content="editorFullscreen ? '还原窗口' : '全屏编辑'">
            <el-button link :icon="FullScreen" @click="editorFullscreen = !editorFullscreen" />
          </el-tooltip>
        </div>
      </template>
      <el-alert v-if="editMode === 'edit' && editIdPublished" type="warning" :closable="false" show-icon style="margin-bottom:10px"
        title="该流程已发布: 保存后对新发起的流程即时生效; 在途流程使用发起时的快照, 不受影响。" />
      <el-tabs>
        <el-tab-pane label="基本信息">
          <el-form label-width="90px" :disabled="editMode === 'view'">
            <el-form-item label="流程名称" required>
              <el-input v-model="editForm.name" maxlength="60" style="max-width:360px" />
            </el-form-item>
            <el-form-item label="流程标识">
              <el-input v-model="editForm.flowKey" maxlength="60" placeholder="如 leave (同标识共用版本组, 可空自动生成)" style="max-width:360px" />
            </el-form-item>
            <el-form-item label="分类">
              <el-select v-model="editForm.category" allow-create default-first-option filterable clearable
                placeholder="选填, 发起入口按分类分组展示" style="max-width:360px">
                <el-option v-for="c in flowCategoryPresets" :key="c" :label="c" :value="c" />
              </el-select>
            </el-form-item>
            <el-form-item label="图标">
              <el-popover placement="bottom-start" :width="372" trigger="click">
                <template #reference>
                  <el-button class="fe-icon-btn">
                    <el-icon :size="18" class="fe-icon-preview"><component :is="editForm.icon || FLOW_DEFAULT_ICON" /></el-icon>
                    <span>{{ editForm.icon || '默认图标' }}</span>
                  </el-button>
                </template>
                <div class="fe-icon-grid">
                  <div v-for="name in flowIconOptions" :key="name" class="fe-icon-cell"
                    :class="{ 'is-active': (editForm.icon || FLOW_DEFAULT_ICON) === name }"
                    :title="name" @click="editForm.icon = name === FLOW_DEFAULT_ICON ? '' : name">
                    <el-icon :size="18"><component :is="name" /></el-icon>
                  </div>
                </div>
              </el-popover>
              <span class="fe-tip-inline">展示在发起入口的流程列表里</span>
            </el-form-item>
            <el-form-item label="流程说明">
              <el-input v-model="editForm.remark" type="textarea" :rows="2" maxlength="200" show-word-limit
                placeholder="发起入口作为流程说明展示, 如适用范围 / 审批时限" style="max-width:480px" />
            </el-form-item>
          </el-form>
        </el-tab-pane>
        <el-tab-pane label="表单设计">
          <FormDesigner v-model="editForm.fields" />
        </el-tab-pane>
        <el-tab-pane label="流程设计">
          <FlowDesigner :model-value="editForm.root!" :users="users" :roles="roles" :posts="posts" :fields="editForm.fields" />
        </el-tab-pane>
      </el-tabs>
      <template #footer>
        <el-button @click="editVisible = false">关闭</el-button>
        <el-button v-if="editMode !== 'view'" type="primary" :loading="submitting" @click="handleSave">保存</el-button>
      </template>
    </el-dialog>

    <!-- 发起流程 (公共弹窗; 从行内进入时预选该流程) -->
    <FlowSubmitDialog v-model="startVisible" :definition-id="startDefId" @submitted="onSubmitted" />
  </div>
</template>

<style scoped>
.fe-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding-right: 24px;
}

/* 列表: 流程图标 + 名称 + 标识 */
.fdx-flow {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.fdx-flow-ico {
  flex: none;
  width: 30px;
  height: 30px;
  border-radius: 7px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--el-color-primary);
  background: var(--el-color-primary-light-9);
}
.fdx-flow-body { min-width: 0; }
.fdx-flow-name {
  color: var(--el-text-color-primary);
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.fdx-flow-key {
  font-size: 12px;
  color: var(--el-text-color-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.fdx-muted { color: var(--el-text-color-placeholder); }
.fdx-more {
  margin-left: 12px;
  vertical-align: middle;
}

/* 图标选择 */
.fe-icon-btn {
  color: var(--el-text-color-regular);
}
.fe-icon-preview {
  color: var(--el-color-primary);
}
.fe-tip-inline {
  margin-left: 8px;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.fe-icon-grid {
  display: grid;
  grid-template-columns: repeat(9, 36px);
  gap: 6px;
  max-height: 300px;
  overflow-y: auto;
}
.fe-icon-cell {
  height: 36px;
  border-radius: 6px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--el-text-color-regular);
  background: var(--el-fill-color-light);
  cursor: pointer;
  transition: background-color .15s, color .15s, transform .15s;
}
.fe-icon-cell:hover {
  color: var(--el-color-primary);
  background: var(--el-color-primary-light-9);
  transform: scale(1.08);
}
.fe-icon-cell.is-active {
  color: var(--el-color-primary);
  background: var(--el-color-primary-light-8);
}
</style>
