<template>
  <div class="resource-page">
    <div class="page-header">
      <div>
        <h1>Sessions</h1>
        <p class="subtitle">Readable turns from request logs or imported JSON</p>
      </div>
      <div class="header-actions">
        <el-button @click="fromLogs" :loading="importing">From Logs</el-button>
        <el-button @click="showImport = true">Import JSON</el-button>
        <el-button type="primary" @click="openCreate">New Session</el-button>
      </div>
    </div>

    <div class="split-layout" v-loading="loading">
      <div class="list-pane">
        <div
          v-for="item in items"
          :key="item.id"
          class="list-item"
          :class="{ active: selected?.id === item.id }"
          @click="select(item.id)"
        >
          <h4>{{ item.title }}</h4>
          <div class="meta">{{ item.source }} · {{ item.turnCount }} turns · {{ item.modelId || '—' }}</div>
        </div>
        <el-empty v-if="!items.length" description="No sessions" :image-size="64" />
      </div>

      <div class="detail-pane">
        <template v-if="detail">
          <div class="detail-header">
            <div>
              <h2>{{ detail.title }}</h2>
              <p class="meta">{{ detail.source }} · {{ detail.modelId || 'no model' }}</p>
            </div>
            <el-button type="danger" plain size="small" @click="remove(detail.id)">Delete</el-button>
          </div>
          <div v-for="turn in detail.turns" :key="turn.id" class="turn">
            <div class="role">{{ turn.role }}</div>
            <div class="content">{{ turn.content }}</div>
            <pre v-if="turn.tools" class="tools">{{ formatTools(turn.tools) }}</pre>
          </div>
          <el-empty v-if="!detail.turns?.length" description="No turns" />
        </template>
        <el-empty v-else description="Select a session" />
      </div>
    </div>

    <el-dialog v-model="showCreate" title="New Session" width="560px">
      <el-form label-position="top">
        <el-form-item label="Title">
          <el-input v-model="createForm.title" />
        </el-form-item>
        <el-form-item label="Model ID">
          <el-input v-model="createForm.modelId" />
        </el-form-item>
        <el-form-item label="First user message">
          <el-input v-model="createForm.content" type="textarea" :rows="4" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showCreate = false">Cancel</el-button>
        <el-button type="primary" :loading="saving" @click="create">Create</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="showImport" title="Import Session JSON" width="640px">
      <el-input v-model="importText" type="textarea" :rows="12" placeholder='{"title":"...","turns":[{"role":"user","content":"..."}]}' />
      <template #footer>
        <el-button @click="showImport = false">Cancel</el-button>
        <el-button type="primary" :loading="importing" @click="importJSON">Import</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { sessionsApi, type SessionDetail, type SessionSummary } from '@/api/sessions'

const loading = ref(false)
const saving = ref(false)
const importing = ref(false)
const items = ref<SessionSummary[]>([])
const selected = ref<SessionSummary | null>(null)
const detail = ref<SessionDetail | null>(null)
const showCreate = ref(false)
const showImport = ref(false)
const importText = ref('')
const createForm = reactive({ title: '', modelId: '', content: '' })

function formatTools(tools: unknown) {
  try {
    return JSON.stringify(tools, null, 2)
  } catch {
    return String(tools)
  }
}

async function load() {
  loading.value = true
  try {
    const res = await sessionsApi.list()
    items.value = res.data || []
    if (selected.value) {
      const still = items.value.find((i) => i.id === selected.value!.id)
      if (still) await select(still.id)
      else {
        selected.value = null
        detail.value = null
      }
    }
  } finally {
    loading.value = false
  }
}

async function select(id: number) {
  const res = await sessionsApi.get(id)
  detail.value = res.data
  selected.value = items.value.find((i) => i.id === id) || null
}

function openCreate() {
  Object.assign(createForm, { title: '', modelId: '', content: '' })
  showCreate.value = true
}

async function create() {
  if (!createForm.title.trim()) {
    ElMessage.warning('Title required')
    return
  }
  saving.value = true
  try {
    const turns = createForm.content.trim()
      ? [{ role: 'user', content: createForm.content.trim() }]
      : []
    const res = await sessionsApi.create({
      title: createForm.title.trim(),
      modelId: createForm.modelId,
      source: 'manual',
      turns,
    })
    showCreate.value = false
    await load()
    if (res.data?.id) await select(res.data.id)
  } finally {
    saving.value = false
  }
}

async function fromLogs() {
  importing.value = true
  try {
    const res = await sessionsApi.fromLogs(20)
    ElMessage.success('Session built from request logs')
    await load()
    if (res.data?.id) await select(res.data.id)
  } finally {
    importing.value = false
  }
}

async function importJSON() {
  let payload: unknown
  try {
    payload = JSON.parse(importText.value)
  } catch {
    ElMessage.error('Invalid JSON')
    return
  }
  importing.value = true
  try {
    const res = await sessionsApi.importJSON(payload)
    showImport.value = false
    importText.value = ''
    await load()
    if (res.data?.id) await select(res.data.id)
  } finally {
    importing.value = false
  }
}

async function remove(id: number) {
  await ElMessageBox.confirm('Delete this session?', 'Confirm', { type: 'warning' })
  await sessionsApi.remove(id)
  detail.value = null
  selected.value = null
  await load()
}

onMounted(load)
</script>

<style scoped lang="scss">
@use '@/styles/resource-page.scss';

.header-actions {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.detail-header {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  margin-bottom: 16px;
  gap: 12px;

  h2 {
    margin: 0 0 4px;
    font-size: 20px;
  }

  .meta {
    margin: 0;
    color: var(--ap-muted);
    font-size: 13px;
  }
}

.tools {
  margin-top: 8px;
  font-family: var(--ap-font-mono);
  font-size: 12px;
  background: var(--ap-surface-2);
  padding: 10px;
  border-radius: 8px;
  overflow: auto;
}
</style>
