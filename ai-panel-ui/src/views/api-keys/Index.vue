<template>
  <div class="api-keys-page">
    <div class="page-header">
      <h1>API Keys</h1>
      <el-button type="primary" @click="showCreateDialog = true">
        <el-icon><Plus /></el-icon>
        Create API Key
      </el-button>
    </div>

    <div class="page-container">
      <el-table :data="apiKeyStore.keys" v-loading="apiKeyStore.loading" stripe>
        <el-table-column prop="name" label="Name" min-width="140" />
        <el-table-column label="API Key" min-width="280">
          <template #default="{ row }">
            <div class="key-cell">
              <code class="api-key-display">{{ displayKey(row) }}</code>
              <el-tooltip :content="canCopyFull(row) ? '复制完整 Key' : '复制前缀（完整 Key 仅创建时可见）'" placement="top">
                <el-button link type="primary" class="copy-btn" @click="copyRowKey(row)">
                  <el-icon><CopyDocument /></el-icon>
                </el-button>
              </el-tooltip>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="Status" width="100">
          <template #default="{ row }">
            <el-tag :type="row.status === 1 ? 'success' : 'danger'">
              {{ row.status === 1 ? 'Active' : 'Disabled' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="Rate Limit" width="120">
          <template #default="{ row }">
            {{ row.rateLimitPerMinute || 'Default' }} /min
          </template>
        </el-table-column>
        <el-table-column prop="lastUsedAt" label="Last Used" width="160">
          <template #default="{ row }">
            {{ row.lastUsedAt ? formatDate(row.lastUsedAt) : 'Never' }}
          </template>
        </el-table-column>
        <el-table-column label="Actions" width="200" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="copyRowKey(row)">
              <el-icon><CopyDocument /></el-icon>
              Copy
            </el-button>
            <el-button link type="warning" @click="confirmRegenerate(row)">
              Regenerate
            </el-button>
            <el-button link type="danger" @click="confirmDelete(row)">
              <el-icon><Delete /></el-icon>
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <el-dialog
      v-model="showCreateDialog"
      title="Create API Key"
      width="500px"
      @closed="resetForm"
    >
      <el-form ref="formRef" :model="form" :rules="rules" label-position="top">
        <el-form-item label="Key Name" prop="name">
          <el-input v-model="form.name" placeholder="e.g., Production API Key" />
        </el-form-item>
        <el-form-item label="Description" prop="description">
          <el-input
            v-model="form.description"
            type="textarea"
            placeholder="Optional description"
            :rows="2"
          />
        </el-form-item>
        <el-form-item label="Rate Limit (per minute)" prop="rateLimitPerMinute">
          <el-input-number
            v-model="form.rateLimitPerMinute"
            :min="1"
            :max="10000"
            placeholder="Leave empty for default"
            style="width: 100%"
          />
        </el-form-item>
        <el-form-item label="Expiration">
          <el-date-picker
            v-model="form.expiresAt"
            type="datetime"
            placeholder="Never expires"
            :disabled-date="disabledDate"
            style="width: 100%"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showCreateDialog = false">Cancel</el-button>
        <el-button type="primary" :loading="creating" @click="handleCreate">
          Create
        </el-button>
      </template>
    </el-dialog>

    <el-dialog
      v-model="showKeyDialog"
      :title="keyDialogTitle"
      width="560px"
      :close-on-click-modal="false"
    >
      <el-alert
        :title="autoCopied ? '已自动复制到剪贴板。请妥善保存，关闭后无法再次查看完整 Key。' : '请立即复制保存，关闭后无法再次查看完整 Key。'"
        type="warning"
        show-icon
        :closable="false"
        class="mb-4"
      />
      <CopyField
        :value="newApiKey"
        label="API Key"
        :masked="true"
        :block="true"
        success-message="API Key 已复制"
      />
      <template #footer>
        <el-button type="primary" @click="copyFullAndClose">
          <el-icon><CopyDocument /></el-icon>
          Copy & Done
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { useApiKeyStore } from '@/stores/modules/apiKeys'
import { apiKeyApi } from '@/api/apiKey'
import { ElMessage, ElMessageBox } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import type { ApiKey } from '@/types/apiKey'
import CopyField from '@/components/common/CopyField.vue'
import dayjs from 'dayjs'

const CACHE_KEY = 'ai-panel.api-key-fulls'

const apiKeyStore = useApiKeyStore()

const showCreateDialog = ref(false)
const showKeyDialog = ref(false)
const creating = ref(false)
const regenerating = ref(false)
const newApiKey = ref('')
const keyDialogTitle = ref('API Key Created')
const autoCopied = ref(false)
const formRef = ref<FormInstance>()
const fullKeyCache = ref<Record<string, string>>(loadCache())

const form = reactive({
  name: '',
  description: '',
  rateLimitPerMinute: null as number | null,
  expiresAt: null as Date | null,
})

const rules: FormRules = {
  name: [
    { required: true, message: 'Please enter a key name', trigger: 'blur' },
    { min: 1, max: 100, message: 'Name must be 1-100 characters', trigger: 'blur' },
  ],
}

function loadCache(): Record<string, string> {
  try {
    return JSON.parse(sessionStorage.getItem(CACHE_KEY) || '{}')
  } catch {
    return {}
  }
}

function saveCache() {
  sessionStorage.setItem(CACHE_KEY, JSON.stringify(fullKeyCache.value))
}

function rememberFullKey(id: string, full: string) {
  if (!id || !full) return
  fullKeyCache.value = { ...fullKeyCache.value, [id]: full }
  saveCache()
}

function canCopyFull(row: ApiKey) {
  return !!fullKeyCache.value[row.id]
}

function displayKey(row: ApiKey) {
  const full = fullKeyCache.value[row.id]
  if (!full) return row.keyPrefix
  if (full.length <= 16) return full
  return `${full.slice(0, 8)}…${full.slice(-4)}`
}

function disabledDate(date: Date): boolean {
  return date.getTime() <= Date.now()
}

function formatDate(date: string): string {
  return dayjs(date).format('YYYY-MM-DD HH:mm')
}

async function copyText(text: string, success = '已复制到剪贴板') {
  if (!text) {
    ElMessage.warning('没有可复制的内容')
    return false
  }
  try {
    await navigator.clipboard.writeText(text)
    ElMessage.success(success)
    return true
  } catch {
    ElMessage.error('复制失败，请手动选择复制')
    return false
  }
}

async function revealKey(full: string, title: string) {
  newApiKey.value = full
  keyDialogTitle.value = title
  autoCopied.value = await copyText(full, '完整 API Key 已自动复制')
  showKeyDialog.value = true
}

async function handleCreate() {
  const valid = await formRef.value?.validate().catch(() => false)
  if (!valid) return

  creating.value = true
  try {
    const requestData: any = {
      name: form.name,
      description: form.description || undefined,
    }
    if (form.rateLimitPerMinute) {
      requestData.rateLimitPerMinute = form.rateLimitPerMinute
    }
    if (form.expiresAt) {
      requestData.expiresAt = form.expiresAt.toISOString().slice(0, 19)
    }
    const result = await apiKeyStore.createKey(requestData)
    const full = result.fullKey || ''
    rememberFullKey(result.id, full)
    showCreateDialog.value = false
    await revealKey(full, 'API Key Created')
  } catch (error: any) {
    ElMessage.error(error.message || 'Failed to create API key')
  } finally {
    creating.value = false
  }
}

function resetForm() {
  form.name = ''
  form.description = ''
  form.rateLimitPerMinute = null
  form.expiresAt = null
  formRef.value?.resetFields()
}

async function copyRowKey(row: ApiKey) {
  const full = fullKeyCache.value[row.id]
  if (full) {
    await copyText(full, '完整 API Key 已复制')
    return
  }
  await copyText(row.keyPrefix, '已复制 Key 前缀（完整 Key 不可再查看，可用 Regenerate）')
}

async function confirmRegenerate(row: ApiKey) {
  try {
    await ElMessageBox.confirm(
      `重新生成会作废旧 Key「${row.name}」，并自动复制新 Key。继续？`,
      'Regenerate API Key',
      { confirmButtonText: 'Regenerate', cancelButtonText: 'Cancel', type: 'warning' },
    )
  } catch {
    return
  }
  regenerating.value = true
  try {
    const res = await apiKeyApi.regenerateKey(row.id)
    const full = res.data.fullKey || ''
    rememberFullKey(res.data.id, full)
    // clear old id cache
    const next = { ...fullKeyCache.value }
    delete next[row.id]
    fullKeyCache.value = next
    saveCache()
    await apiKeyStore.fetchKeys()
    await revealKey(full, 'API Key Regenerated')
  } catch (error: any) {
    ElMessage.error(error.message || 'Regenerate failed')
  } finally {
    regenerating.value = false
  }
}

async function confirmDelete(key: ApiKey) {
  try {
    await ElMessageBox.confirm(
      `Are you sure you want to delete "${key.name}"? This action cannot be undone.`,
      'Delete API Key',
      { confirmButtonText: 'Delete', cancelButtonText: 'Cancel', type: 'warning' },
    )
    await apiKeyStore.deleteKey(key.id)
    const next = { ...fullKeyCache.value }
    delete next[key.id]
    fullKeyCache.value = next
    saveCache()
    ElMessage.success('API Key deleted')
  } catch {
    // Cancelled
  }
}

async function copyFullAndClose() {
  await copyText(newApiKey.value, 'API Key 已复制')
  showKeyDialog.value = false
}

onMounted(() => {
  apiKeyStore.fetchKeys()
})
</script>

<style scoped lang="scss">
.api-keys-page {
  .key-cell {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .copy-btn {
    flex-shrink: 0;
  }

  .api-key-display {
    font-family: var(--ap-font-mono, ui-monospace, monospace);
    background: #1a1512;
    color: #fb923c;
    padding: 6px 10px;
    border-radius: 6px;
    font-size: 12px;
  }

  .mb-4 {
    margin-bottom: 16px;
  }
}
</style>
