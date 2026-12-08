<script setup lang="ts">
/**
 * 审批意见常用语 (localStorage 按用户持久化, 同一用户跨实例/跨页面共用):
 * 点击词条把它填入绑定的意见输入框, 词尾 × 删除该词条, "存为常用"把输入框当前内容保存为词条。
 * 供详情页的 同意/驳回 意见框使用, 减少重复输入。
 */
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { loadCommentPresets, saveCommentPreset, removeCommentPreset } from '~/composables/useApi/flow'
import { useUserStore } from '~/stores/user'

defineOptions({ name: 'FlowCommentPresets' })

const props = defineProps<{
  /** 绑定的意见输入内容 */
  modelValue: string
}>()
const emit = defineEmits<{ (e: 'update:modelValue', v: string): void }>()

const userStore = useUserStore()
const presets = ref<string[]>([])

// 词条只在挂载后读取: 服务端渲染阶段不输出 (本地存储因人而异, 避免水合不一致)
onMounted(() => { presets.value = loadCommentPresets(userStore.userInfo?.userId || 0) })

function use(text: string) { emit('update:modelValue', text) }

function save() {
  const t = props.modelValue.trim()
  if (!t) return
  if (presets.value.includes(t)) { ElMessage.info('这句话已在常用意见里'); return }
  const uid = userStore.userInfo?.userId || 0
  saveCommentPreset(uid, t)
  presets.value = loadCommentPresets(uid)
  ElMessage.success('已存为常用意见')
}

function remove(text: string) {
  removeCommentPreset(userStore.userInfo?.userId || 0, text)
  presets.value = presets.value.filter(p => p !== text)
}
</script>

<template>
  <div class="fcp">
    <template v-if="presets.length">
      <span class="fcp-label">常用</span>
      <el-tag v-for="p in presets" :key="p" class="fcp-tag" size="small" effect="plain" round closable
        :type="modelValue.trim() === p ? 'primary' : 'info'" :title="`点击填入：${p}`"
        @click="use(p)" @close="remove(p)">{{ p }}</el-tag>
    </template>
    <el-button v-if="modelValue.trim()" link type="primary" size="small" class="fcp-save" @click="save">存为常用</el-button>
  </div>
</template>

<style scoped>
.fcp {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  margin-bottom: 6px;
}
.fcp-label {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.fcp-tag {
  max-width: 260px;
  cursor: pointer;
}
/* 词条文本超长时省略 (固定布局表格内才生效 overflow, 这里显式限制宽度) */
.fcp-tag :deep(.el-tag__content) {
  display: inline-block;
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  vertical-align: bottom;
}
.fcp-save {
  margin-left: auto;
}
</style>
