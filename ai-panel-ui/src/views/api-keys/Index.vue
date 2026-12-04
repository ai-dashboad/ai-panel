<template>
  <div class="keys-page">
    <header class="hero">
      <div class="hero-copy">
        <p class="eyebrow">Access</p>
        <h1>API Keys</h1>
        <p class="lede">
          给 Claude Code / Codex / Cursor 等客户端使用。Base URL：
          <button class="inline-copy" type="button" @click="copyText(baseUrl, 'Base URL 已复制')">
            <code>{{ baseUrl }}</code>
            <el-icon><CopyDocument /></el-icon>
          </button>
        </p>
      </div>
      <el-button type="primary" class="create-btn" @click="showCreateDialog = true">
        <el-icon><Plus /></el-icon>
        新建 Key
      </el-button>
    </header>

    <div v-loading="apiKeyStore.loading" class="keys-list">
      <article
        v-for="(row, index) in apiKeyStore.keys"
        :key="row.id"
        class="key-card"
        :style="{ animationDelay: `${index * 40}ms` }"
      >
        <div class="key-main">
          <div class="key-title-row">
            <h2>{{ row.name }}</h2>
            <span class="status" :class="row.status === 1 ? 'on' : 'off'">
              {{ row.status === 1 ? 'Active' : 'Disabled' }}
            </span>
          </div>
          <p v-if="row.description" class="desc">{{ row.description }}</p>

          <div class="key-chip-row">
            <code class="key-chip">{{ displayKey(row) }}</code>
            <button
              class="chip-copy"
              type="button"
              :aria-label="canCopyFull(row) ? '复制完整 Key' : '复制 Key 前缀'"
              @click="copyRowKey(row)"
            >
              <el-icon><CopyDocument /></el-icon>
              <span>{{ canCopyFull(row) ? '复制完整 Key' : '复制' }}</span>
            </button>
          </div>

          <div class="meta">
            <span>限额 {{ row.rateLimitPerMinute || '默认' }}/min</span>
            <span>·</span>
            <span>最近使用 {{ row.lastUsedAt ? formatDate(row.lastUsedAt) : '从未' }}</span>
            <span>·</span>
            <span>创建于 {{ formatDate(row.createdAt) }}</span>
          </div>
        </div>

        <div class="key-actions">
          <el-tooltip content="复制" placement="top">
            <button class="icon-action" type="button" aria-label="复制" @click="copyRowKey(row)">
              <el-icon><CopyDocument /></el-icon>
            </button>
          </el-tooltip>
          <el-tooltip content="重新生成并自动复制" placement="top">
            <button
              class="icon-action warn"
              type="button"
              aria-label="重新生成"
              :disabled="regenerating"
              @click="confirmRegenerate(row)"
            >
              <el-icon><Refresh /></el-icon>
            </button>
          </el-tooltip>
          <el-tooltip content="删除" placement="top">
            <button class="icon-action danger" type="button" aria-label="删除" @click="confirmDelete(row)">
              <el-icon><Delete /></el-icon>
            </button>
          </el-tooltip>
        </div>
      </article>

      <div v-if="!apiKeyStore.loading && !apiKeyStore.keys.length" class="empty">
        <div class="empty-mark">sk</div>
        <h3>还没有 API Key</h3>
        <p>创建一个 Key，即可在任意 OpenAI 兼容客户端里调用模型池。</p>
        <el-button type="primary" @click="showCreateDialog = true">创建          <el-icon><Plus /></el-icon>
          新建第一把 Key
        </el-button>
      </div>
    </div>

    <el-dialog
      v-model="showCreateDialog"
      title="新建 API Key"
      width="520px"
      class="keys-dialog"
      @closed="resetForm"
    >
      <el-form ref="formRef" :model="form" :rules="rules" label-position="top">
        <el-form-item label="名称" prop="name">
          <el-input v-model="form.name" placeholder="例如：本机 Claude Code" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="form.description" type="textarea" :rows="2" placeholder="可选" />
        </el-form-item>
        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item label="每分钟限额">
              <el-input-number
                v-model="form.rateLimitPerMinute"
                :min="1"
                :max="10000"
                controls-position="right"
                style="width: 100%"
                placeholder="默认"
              />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="过期时间">
              <el-date-picker
                v-model="form.expiresAt"
                type="datetime"
                placeholder="永不过期"
                :disabled-date="disabledDate"
                style="width: 100%"
              />
            </el-form-item>
          </el-col>
        </el-row>
      </el-form>
      <template #footer>
        <el-button @click="showCreateDialog = false">取消</el-button>
        <el-button type="primary" :loading="creating" @click="handleCreate">创建          创建并自动复制
        </el-button>
      </template>
    </el-dialog>

    <el-dialog
      v-model="showKeyDialog"
      :title="keyDialogTitle"
      width="560px"
      :close-on-click-modal="false"
      class="keys-dialog"
    >
      <div class="reveal-banner" :class="{ ok: autoCopied }">
        {{ autoCopied ? '已自动复制到剪贴板。请立刻保存，关闭后无法再看完整 Key。' : '请立即复制保存，关闭后无法再看完整 Key。' }}
      </div>
      <div class="reveal-box">
        <code>{{ newApiKey }}</code>
        <el-button type="primary" @click="copyText(newApiKey, 'API Key 已复制')">
          <el-icon><CopyDocument /></el-icon>
          再复制一次
        </el-button>
      </div>
      <template #footer>
        <el-button type="primary" @click="copyFullAndClose">完成</el-button>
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
import dayjs from 'dayjs'

const CACHE_KEY = 'ai-panel.api-key-fulls'
const baseUrl = 'https://ai.dtok.io/v1'

const apiKeyStore = useApiKeyStore()

const showCreateDialog = ref(false)
const showKeyDialog = ref(false)
const creating = ref(false)
const regenerating = ref(false)
const newApiKey = ref('')
const keyDialogTitle = ref('API Key 已创建')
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
    { required: true, message: '请输入名称', trigger: 'blur' },
    { min: 1, max: 100, message: '名称长度 1-100', trigger: 'blur' },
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
  if (full.length <= 18) return full
  return `${full.slice(0, 10)}…${full.slice(-4)}`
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
    ElMessage.error('复制失败，请手动选择')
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
    const requestData: Record<string, unknown> = {
      name: form.name,
      description: form.description || undefined,
    }
    if (form.rateLimitPerMinute) requestData.rateLimitPerMinute = form.rateLimitPerMinute
    if (form.expiresAt) requestData.expiresAt = form.expiresAt.toISOString().slice(0, 19)
    const result = await apiKeyStore.createKey(requestData as any)
    const full = result.fullKey || ''
    rememberFullKey(result.id, full)
    showCreateDialog.value = false
    await revealKey(full, 'API Key 已创建')
  } catch (error: any) {
    ElMessage.error(error.message || '创建失败')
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
  await copyText(row.keyPrefix, '已复制前缀（完整 Key 仅创建时可看，可用重新生成）')
}

async function confirmRegenerate(row: ApiKey) {
  try {
    await ElMessageBox.confirm(
      `重新生成会作废旧 Key「${row.name}」，并自动复制新 Key。继续？`,
      '重新生成',
      { confirmButtonText: '重新生成', cancelButtonText: '取消', type: 'warning' },
    )
  } catch {
    return
  }
  regenerating.value = true
  try {
    const res = await apiKeyApi.regenerateKey(row.id)
    const full = res.data.fullKey || ''
    rememberFullKey(res.data.id, full)
    const next = { ...fullKeyCache.value }
    delete next[row.id]
    fullKeyCache.value = next
    saveCache()
    await apiKeyStore.fetchKeys()
    await revealKey(full, 'API Key 已重新生成')
  } catch (error: any) {
    ElMessage.error(error.message || '重新生成失败')
  } finally {
    regenerating.value = false
  }
}

async function confirmDelete(key: ApiKey) {
  try {
    await ElMessageBox.confirm(
      `确定删除「${key.name}」？此操作不可恢复。`,
      '删除 API Key',
      { confirmButtonText: '删除', cancelButtonText: '取消', type: 'warning' },
    )
    await apiKeyStore.deleteKey(key.id)
    const next = { ...fullKeyCache.value }
    delete next[key.id]
    fullKeyCache.value = next
    saveCache()
    ElMessage.success('已删除')
  } catch {
    // cancelled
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
.keys-page {
  max-width: 980px;
}

.hero {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 16px;
  margin-bottom: 22px;
}

.eyebrow {
  margin: 0 0 6px;
  font-size: 11px;
  letter-spacing: 0.12em;
  text-transform: uppercase;
  color: var(--ap-muted);
}

.hero-copy h1 {
  margin: 0 0 8px;
  font-size: 28px;
  font-weight: 800;
  font-family: var(--ap-font-display);
  letter-spacing: -0.03em;
}

.lede {
  margin: 0;
  color: var(--ap-muted);
  font-size: 14px;
  line-height: 1.5;
  max-width: 640px;
}

.inline-copy {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  border: 0;
  background: transparent;
  color: var(--ap-accent-ink);
  cursor: pointer;
  padding: 0;
  vertical-align: baseline;

  code {
    font-family: var(--ap-font-mono);
    font-size: 13px;
  }

  &:hover {
    text-decoration: underline;
  }
}

.create-btn {
  flex-shrink: 0;
}

.keys-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-height: 160px;
}

.key-card {
  display: grid;
  grid-template-columns: 1fr auto;
  gap: 16px;
  align-items: start;
  padding: 18px 18px 16px;
  background: var(--ap-surface);
  border: 1px solid var(--ap-border);
  border-radius: 16px;
  animation: rise 0.28s ease both;
  transition: border-color 0.15s, transform 0.15s;

  &:hover {
    border-color: color-mix(in srgb, var(--ap-accent) 40%, var(--ap-border));
    transform: translateY(-1px);
  }
}

@keyframes rise {
  from {
    opacity: 0;
    transform: translateY(6px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}

.key-title-row {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 4px;

  h2 {
    margin: 0;
    font-size: 17px;
    font-weight: 700;
  }
}

.status {
  font-size: 11px;
  font-weight: 600;
  padding: 2px 8px;
  border-radius: 999px;

  &.on {
    background: #ecfdf5;
    color: #047857;
  }

  &.off {
    background: #fef2f2;
    color: #b91c1c;
  }
}

.desc {
  margin: 0 0 10px;
  color: var(--ap-muted);
  font-size: 13px;
}

.key-chip-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin: 10px 0 12px;
}

.key-chip {
  font-family: var(--ap-font-mono);
  font-size: 13px;
  background: #1a1512;
  color: #fb923c;
  padding: 8px 12px;
  border-radius: 10px;
  letter-spacing: 0.01em;
}

.chip-copy {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  border: 1px solid color-mix(in srgb, var(--ap-accent) 35%, var(--ap-border));
  background: var(--ap-accent-soft);
  color: var(--ap-accent-ink);
  border-radius: 10px;
  padding: 8px 12px;
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
  transition: background 0.15s, transform 0.15s;

  &:hover {
    background: #ffedd5;
    transform: translateY(-1px);
  }
}

.meta {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  font-size: 12px;
  color: var(--ap-muted);
}

.key-actions {
  display: flex;
  gap: 6px;
  padding-top: 2px;
}

.icon-action {
  width: 40px;
  height: 40px;
  border-radius: 12px;
  border: 1px solid var(--ap-border);
  background: var(--ap-surface-2);
  color: var(--ap-text);
  display: grid;
  place-items: center;
  cursor: pointer;
  transition: background 0.15s, border-color 0.15s, color 0.15s;

  &:hover {
    border-color: color-mix(in srgb, var(--ap-accent) 40%, var(--ap-border));
    color: var(--ap-accent-ink);
  }

  &.warn:hover {
    border-color: #fdba74;
    color: #c2410c;
    background: #fff7ed;
  }

  &.danger:hover {
    border-color: #fecaca;
    color: #b91c1c;
    background: #fef2f2;
  }

  &:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }
}

.empty {
  text-align: center;
  padding: 56px 20px;
  border: 1px dashed var(--ap-border-strong);
  border-radius: 16px;
  background: color-mix(in srgb, var(--ap-surface) 70%, transparent);

  .empty-mark {
    width: 56px;
    height: 56px;
    margin: 0 auto 14px;
    border-radius: 16px;
    display: grid;
    place-items: center;
    background: linear-gradient(135deg, #fb923c, #ea580c);
    color: #fff;
    font-family: var(--ap-font-mono);
    font-weight: 700;
  }

  h3 {
    margin: 0 0 6px;
    font-size: 18px;
  }

  p {
    margin: 0 0 16px;
    color: var(--ap-muted);
    font-size: 14px;
  }
}

.reveal-banner {
  padding: 12px 14px;
  border-radius: 12px;
  background: #fff7ed;
  color: #9a3412;
  font-size: 13px;
  margin-bottom: 14px;
  border: 1px solid #fed7aa;

  &.ok {
    background: #ecfdf5;
    border-color: #a7f3d0;
    color: #065f46;
  }
}

.reveal-box {
  display: flex;
  flex-direction: column;
  gap: 12px;
  background: #1a1512;
  border-radius: 14px;
  padding: 16px;

  code {
    font-family: var(--ap-font-mono);
    color: #fb923c;
    word-break: break-all;
    font-size: 14px;
    line-height: 1.5;
  }
}

@media (max-width: 720px) {
  .hero {
    flex-direction: column;
  }

  .key-card {
    grid-template-columns: 1fr;
  }

  .key-actions {
    justify-content: flex-start;
  }
}
</style>
