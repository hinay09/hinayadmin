<script setup lang="ts">
/**
 * 提交审批公共弹窗:
 *  - 人工发起: 不传 handler, 直接 api.instStart (无业务关联, bizId=0);
 *  - 业务发起: 传 flowKey + handler, 审批人/表单选择结果交业务 API (后端 StartForBiz);
 *    业务单表单由页面自己维护时传 :show-form="false" 仅选审批人, :show-title="false" 隐藏标题。
 * 体验增强:
 *  - 流程按分类分组 (图标/说明), 右侧"审批流程"预览按当前用户解析 (提交后谁会审批);
 *  - 人工模式支持 存草稿: 关闭时询问是否保存; 传 draftId + 预填数据即为草稿续填,
 *    提交时草稿原行转正 (实例 ID 不变)。
 * 用法见 docs/flow-frontend.md。
 */
import { computed, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { InfoFilled } from '@element-plus/icons-vue'
import {
  useFlowApi, collectSelfSelectNodes, isEmptyFormValue, parseFlowConf, groupFlowsByCategory,
  FLOW_DEFAULT_ICON, type FlowSubmitPayload, type FlowDefinitionItem, type FlowFormField,
  type FlowNode, type FlowUserOption,
} from '~/composables/useApi/flow'
import FormRender from './FormRender.vue'
import FlowSteps from './FlowSteps.vue'

defineOptions({ name: 'FlowSubmitDialog' })

const props = withDefaults(defineProps<{
  modelValue: boolean
  /** 业务流程标识: 传入则自动选中对应已发布定义, 不再显示流程下拉 */
  flowKey?: string
  /** 业务自定义提交: 接收完整发起参数, 返回实例ID (可空, 用于跳转详情) */
  handler?: (payload: FlowSubmitPayload) => Promise<number | void>
  showForm?: boolean
  showTitle?: boolean
  title?: string
  formData?: Record<string, any>
  /** 人工模式: 预选流程 (从流程定义页"发起"/草稿续填等入口进入); 传 draftId 时该流程不可切换 */
  definitionId?: number
  /** 人工模式: 续填草稿的实例ID (提交时草稿原行转正; 再次存草稿覆盖同一行) */
  draftId?: number
  /** 自选审批人/抄送人初始值 (草稿续填 / 再次发起) */
  selfSelects?: Record<string, number[]>
  /** 标题留空时是否用流程名自动补齐 (默认开启; 自动补的标题在切换流程时跟随, 用户改过则不动) */
  autoTitle?: boolean
}>(), {
  flowKey: '',
  showForm: true,
  showTitle: true,
  title: '',
  formData: undefined,
  definitionId: 0,
  draftId: 0,
  selfSelects: undefined,
  autoTitle: true,
})

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'submitted', instanceId: number): void
  (e: 'draft-saved', draftId: number): void
}>()

const api = useFlowApi()
const visible = computed({
  get: () => props.modelValue,
  set: v => emit('update:modelValue', v),
})

const dlg = ref()
const loading = ref(false)
const submitting = ref(false)
const defs = ref<FlowDefinitionItem[]>([])
const users = ref<FlowUserOption[]>([])
/** 当前编辑的草稿实例ID: >0 表示续填已有草稿 (提交时原行转正) */
const draftId = ref(0)
/** 节点规则文案 {nodeId: text} (defPreview, 按当前用户解析) */
const previewMap = ref<Record<string, string>>({})
const previewLoading = ref(false)
/** 最近一次自动补的标题: 用户没改过才随流程切换而跟随 */
let autoTitle = ''
/** 已提交/已存草稿: 关闭时不再询问保存 */
let finished = false

const form = reactive({
  defId: undefined as number | undefined,
  title: '',
  data: {} as Record<string, any>,
  selfSelects: {} as Record<string, number[]>,
})

const currentDef = computed(() => defs.value.find(d => d.id === form.defId))
const fields = computed<FlowFormField[]>(() => parseSafe(currentDef.value?.formConf || '', []))
const root = computed<FlowNode | null>(() => parseFlowConf(currentDef.value?.flowConf))
const selfSelectNodes = computed(() => collectSelfSelectNodes(root.value))
const groupedDefs = computed(() => groupFlowsByCategory(defs.value))
/** 草稿箱只属于人工发起 (业务单的草稿由业务页自己管理) */
const canDraft = computed(() => !props.flowKey && !props.handler)

function parseSafe<T>(s: string, fallback: T): T {
  try { return s ? JSON.parse(s) as T : fallback } catch { return fallback }
}

/** 已填写内容 (关闭时据此决定是否询问保存草稿) */
const hasInput = computed(() => !!(
  form.title.trim()
  || Object.keys(form.data).some(k => !isEmptyFormValue(form.data[k]))
  || Object.values(form.selfSelects).some(a => a?.length)
))

watch(() => props.modelValue, async (v) => {
  if (!v) return
  finished = false
  autoTitle = ''
  draftId.value = props.draftId || 0
  form.title = props.title || ''
  form.data = { ...(props.formData || {}) }
  form.selfSelects = { ...(props.selfSelects || {}) }
  form.defId = undefined
  previewMap.value = {}
  // 每次打开都重新拉取: 流程定义可能刚发布/停用/调整发起范围, 用缓存列表会选中已失效版本
  loading.value = true
  try {
    const [res, opt] = await Promise.all([api.defUsable(), api.options()])
    defs.value = res.list || []
    users.value = opt.users || []
  } finally { loading.value = false }
  if (props.flowKey) {
    // 业务流程: 绑定 flowKey 对应定义 (可发起列表即最新发布版)
    const hit = defs.value.find(d => d.flowKey === props.flowKey)
    if (!hit) ElMessage.warning(`未找到流程标识「${props.flowKey}」的已发布流程`)
    form.defId = hit?.id
  } else if (props.definitionId) {
    const hit = defs.value.find(d => d.id === props.definitionId)
    if (!hit) ElMessage.warning('该流程已停用, 或你不在它的发起范围内')
    form.defId = hit?.id
  }
  applyAutoTitle()
  await loadPreview()
})

/** flowKey 绑定模式下无可用定义 (未发布/已停用): 表单不可提交, 给出明确指引而非仅提交校验拦截 */
const flowMissing = computed(() => !!props.flowKey && !loading.value && !form.defId)

/** 标题为空 (或仍是上次自动补的流程名) 时用当前流程名补齐 */
function applyAutoTitle() {
  if (!props.showTitle || !props.autoTitle) return
  const name = currentDef.value?.name || ''
  if (!form.title.trim() || form.title === autoTitle) {
    form.title = name
    autoTitle = name
  }
}

function onDefChange() {
  form.data = { ...(props.formData || {}) }
  form.selfSelects = {}
  applyAutoTitle()
  loadPreview()
}

/** 拉取所选流程的节点规则文案 (右侧预览)。失败仅不展示预览, 不影响提交:
 *  业务流程不受发起范围约束, 而预览接口对无权人工发起的用户会拒绝 */
async function loadPreview() {
  previewMap.value = {}
  const id = form.defId
  if (!id) return
  previewLoading.value = true
  try {
    const res = await api.defPreview(id, { silent: true })
    if (form.defId !== id) return
    const map: Record<string, string> = {}
    for (const n of res?.nodes || []) map[n.nodeId] = n.text
    previewMap.value = map
  } catch {} finally { previewLoading.value = false }
}

/** 校验: 返回首个错误提示 (空串=通过) */
function validate(): string {
  if (!form.defId) return '请选择流程'
  if (props.showTitle) {
    const t = form.title.trim()
    if (!t) return '请输入申请标题'
    if (t.length > 128) return '标题长度不能超过 128 个字符'
  }
  if (props.showForm) {
    for (const f of fields.value) {
      // isEmptyFormValue: 图片/附件字段值为数组, 空数组也算未填写 (与后端同口径)
      if (f.required && isEmptyFormValue(form.data[f.key])) return `请填写「${f.label}」`
    }
  }
  for (const n of selfSelectNodes.value) {
    if (!form.selfSelects[n.id]?.length) {
      return `请在「${n.name}」中选择${n.type === 'cc' ? '抄送人' : '审批人'}`
    }
  }
  return ''
}

async function submit() {
  const msg = validate()
  if (msg) { ElMessage.warning(msg); return }
  const payload: FlowSubmitPayload = {
    definitionId: form.defId as number,
    title: form.title.trim(),
    formData: form.data,
    selfSelects: form.selfSelects,
  }
  submitting.value = true
  try {
    let instanceId = 0
    if (props.handler) instanceId = (await props.handler(payload)) || 0
    else instanceId = (await api.instStart({ ...payload, draftId: draftId.value || undefined })).id
    finished = true
    ElMessage.success('已提交审批')
    emit('submitted', instanceId)
    visible.value = false
  } catch {} finally { submitting.value = false }
}

/** 存草稿 (不校验必填): 成功返回 true。同一弹窗内反复保存复用同一行, 不堆积草稿。 */
async function saveDraft(): Promise<boolean> {
  if (!form.defId) { ElMessage.warning('请先选择流程'); return false }
  const title = form.title.trim()
  if (title.length > 128) { ElMessage.warning('标题长度不能超过 128 个字符'); return false }
  submitting.value = true
  try {
    const res = await api.instDraftSave({
      id: draftId.value,
      definitionId: form.defId,
      title,
      formData: form.data,
      selfSelects: form.selfSelects,
    })
    draftId.value = res.id
    emit('draft-saved', res.id)
    return true
  } catch { return false } finally { submitting.value = false }
}

async function onSaveDraft() {
  // 是否续填要在保存前判断 —— saveDraft 成功后 draftId 必有值, 之后再判断恒为"更新"
  const isUpdate = draftId.value > 0
  if (!(await saveDraft())) return
  finished = true
  ElMessage.success(isUpdate ? '草稿已更新' : '已保存到草稿箱, 可在 我的审批 - 草稿箱 继续填写')
  visible.value = false
}

/** 关闭弹窗 (走 el-dialog 的 before-close, 由其统一决定是否询问保存草稿) */
function requestClose() {
  if (dlg.value?.handleClose) dlg.value.handleClose()
  else visible.value = false
}

/** 关闭拦截: 人工模式下已填内容未提交 → 询问是否存草稿
 *  (确定=保存草稿 / 取消按钮=不保存 / 右上角 X 与 ESC=留在弹窗) */
async function onBeforeClose(done: () => void) {
  if (finished || !canDraft.value || !hasInput.value) return done()
  try {
    await ElMessageBox.confirm('已填写的内容还没有提交, 要保存到草稿箱吗? 可在「我的审批 - 草稿箱」继续填写。', '保存草稿', {
      confirmButtonText: '保存草稿',
      cancelButtonText: '不保存',
      distinguishCancelAndClose: true,
      type: 'warning',
    })
  } catch (e) {
    if (e === 'cancel') return done() // 不保存
    return // 关闭 (X/ESC): 留在弹窗继续编辑
  }
  if (await saveDraft()) done() // 保存失败留在弹窗, 已填内容不丢
}
</script>

<template>
  <el-dialog ref="dlg" v-model="visible" :title="draftId ? '继续填写' : '提交审批'"
    width="min(960px, 94vw)" top="6vh" destroy-on-close :before-close="onBeforeClose" class="fsd">
    <div v-loading="loading" class="fsd-body" :class="{ 'has-side': !!currentDef }">
      <div class="fsd-main">
        <el-form label-width="90px" @submit.prevent>
          <el-form-item v-if="!flowKey" label="选择流程" required>
            <!-- 草稿续填: 流程固定为草稿所属定义 (切换会与草稿不匹配, 后端同样拦截) -->
            <el-select v-model="form.defId" filterable :disabled="draftId > 0" popper-class="fsd-flow-popper"
              :placeholder="draftId ? '草稿所属流程' : '搜索或选择要发起的流程'" style="width:100%" @change="onDefChange">
              <el-option-group v-for="g in groupedDefs" :key="g.category" :label="g.category">
                <el-option v-for="d in g.items" :key="d.id" :label="d.name" :value="d.id">
                  <div class="fsd-opt">
                    <el-icon class="fsd-opt-ico"><component :is="d.icon || FLOW_DEFAULT_ICON" /></el-icon>
                    <div class="fsd-opt-body">
                      <div class="fsd-opt-line">
                        <span class="fsd-opt-name">{{ d.name }}</span>
                        <span class="fsd-opt-ver">v{{ d.version }}</span>
                      </div>
                      <!-- 流程说明直接进下拉项: 选之前就能看清这个流程是干什么的 -->
                      <div v-if="d.remark" class="fsd-opt-desc">{{ d.remark }}</div>
                    </div>
                  </div>
                </el-option>
              </el-option-group>
            </el-select>
            <div v-if="currentDef" class="fsd-desc">
              <el-icon><InfoFilled /></el-icon>
              <span>{{ currentDef.remark || `流程标识: ${currentDef.flowKey}` }}</span>
            </div>
            <div v-else-if="!loading && !defs.length" class="fsd-desc is-warn">
              <el-icon><InfoFilled /></el-icon>
              <span>没有你可以发起的流程。如需发起, 请联系流程管理员把你加入对应流程的发起范围。</span>
            </div>
          </el-form-item>
          <el-form-item v-else label="流程">
            <el-tag>{{ currentDef?.name || flowKey }}</el-tag>
            <span style="margin-left:8px;font-size:12px;color:var(--el-text-color-secondary)">v{{ currentDef?.version || '-' }}</span>
          </el-form-item>
          <el-alert v-if="flowMissing" type="warning" :closable="false" show-icon style="margin-bottom:12px"
            :title="`流程「${flowKey}」尚未发布或已停用, 请先在 流程定义 页发布后再提交`" />
          <el-alert v-else-if="draftId && !loading && !currentDef" type="warning" :closable="false" show-icon style="margin-bottom:12px"
            title="草稿所属的流程已停用, 或你已不在它的发起范围内, 无法继续提交; 可在「我的审批 - 草稿箱」删除该草稿" />
          <el-form-item v-if="showTitle" label="申请标题" required>
            <el-input v-model="form.title" maxlength="128" show-word-limit placeholder="如: 请假 3 天" />
          </el-form-item>

          <template v-if="showForm && currentDef">
            <el-divider content-position="left">申请表单</el-divider>
            <FormRender v-model="form.data" :fields="fields" />
          </template>

          <template v-if="selfSelectNodes.length">
            <el-divider content-position="left">{{ selfSelectNodes.every(n => n.type === 'cc') ? '选择抄送人' : '选择审批人' }}</el-divider>
            <el-form-item v-for="n in selfSelectNodes" :key="n.id" :label="n.name" required>
              <el-select v-model="form.selfSelects[n.id]" multiple filterable clearable
                :placeholder="n.type === 'cc' ? '选择抄送人' : '选择审批人'" style="width:100%">
                <el-option v-for="u in users" :key="u.id" :label="u.nickname || u.username" :value="u.id">
                  <div class="fsd-user">
                    <span>{{ u.nickname || u.username }}</span>
                    <span v-if="u.orgName" class="fsd-user-org">{{ u.orgName }}</span>
                  </div>
                </el-option>
              </el-select>
            </el-form-item>
          </template>
        </el-form>
      </div>

      <!-- 审批流程预览: 按当前用户解析 (提交后谁会审批) -->
      <div v-if="currentDef" class="fsd-side">
        <div class="fsd-side-head">
          <div class="fsd-side-title">审批流程</div>
          <div class="fsd-side-sub">提交后将按以下流程审批</div>
        </div>
        <div v-loading="previewLoading" class="fsd-side-body">
          <FlowSteps :root="root" :preview="previewMap" />
        </div>
      </div>
    </div>
    <template #footer>
      <el-tag v-if="draftId" size="small" type="info" effect="plain" class="fsd-draft">草稿</el-tag>
      <el-button @click="requestClose">取消</el-button>
      <!-- 不挂权限指令: 人工模式的入口页自行用 flow:instance:start 控制, 业务模式由业务权限控制 -->
      <el-button v-if="canDraft" :loading="submitting" :disabled="flowMissing" @click="onSaveDraft">存草稿</el-button>
      <el-button type="primary" :loading="submitting" :disabled="flowMissing" @click="submit">提交审批</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.fsd-body {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 24px;
  min-height: 160px;
}
.fsd-body.has-side { grid-template-columns: minmax(0, 1fr) 360px; }
.fsd-main { min-width: 0; }
@media (max-width: 900px) {
  .fsd-body.has-side { grid-template-columns: minmax(0, 1fr); }
}

/* 流程下拉项: 图标 + 名称 + 版本 + 一行流程说明 */
.fsd-opt { display: flex; align-items: center; gap: 8px; width: 100%; }
.fsd-opt-ico {
  color: var(--el-color-primary);
  flex: none;
}
.fsd-opt-body { flex: 1; min-width: 0; }
.fsd-opt-line { display: flex; align-items: center; gap: 8px; }
.fsd-opt-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.fsd-opt-ver {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.fsd-opt-desc {
  font-size: 12px;
  line-height: 1.5;
  color: var(--el-text-color-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.fsd-desc {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  width: 100%;
  margin-top: 6px;
  font-size: 12px;
  line-height: 1.6;
  color: var(--el-text-color-secondary);
}
.fsd-desc.is-warn { color: var(--el-color-warning); }

/* 选人下拉: 同名用户靠部门区分 */
.fsd-user { display: flex; align-items: center; gap: 8px; }
.fsd-user-org {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.fsd-draft { margin-right: 12px; }

/* 右侧流程预览 */
.fsd-side {
  min-width: 0;
  border-left: 1px solid var(--el-border-color-lighter);
  padding-left: 24px;
}
.fsd-side-head { margin-bottom: 10px; }
.fsd-side-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--el-text-color-primary);
}
.fsd-side-sub {
  margin-top: 2px;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.fsd-side-body { min-height: 120px; }
@media (max-width: 900px) {
  .fsd-side {
    border-left: 0;
    padding-left: 0;
    border-top: 1px solid var(--el-border-color-lighter);
    padding-top: 16px;
  }
}
</style>

<style>
/* 流程下拉面板 teleport 到 body, scoped 选择器够不到: 选项两行显示 (名称 + 流程说明) */
.fsd-flow-popper .el-select-dropdown__item {
  height: auto;
  padding-top: 7px;
  padding-bottom: 7px;
  line-height: 1.45;
}
</style>
