<template>
  <div class="resource-page">
    <div class="page-header">
      <div>
        <h1>Prompts</h1>
        <p class="subtitle">Prompt library with variables and tool scope</p>
      </div>
      <el-button type="primary" @click="openCreate">
        <el-icon><Plus /></el-icon>
        Add Prompt
      </el-button>
    </div>

    <div class="card-grid" v-loading="loading">
      <div v-for="item in items" :key="item.id" class="resource-card" :class="{ off: !item.enabled }">
        <div class="card-top">
          <div>
            <h3>{{ item.name }}</h3>
            <el-tag size="small" effect="plain">{{ item.toolScope || 'all' }}</el-tag>
          </div>
          <el-switch :model-value="item.enabled" @change="() => toggle(item)" />
        </div>
        <p class="desc">{{ preview(item.body) }}</p>
        <div class="tags" v-if="item.variables?.length">
          <el-tag v-for="v in item.variables" :key="v" size="small" type="warning" effect="plain">{{ v }}</el-tag>
        </div>
        <div class="card-actions">
          <el-button size="small" @click="openEdit(item)">Edit</el-button>
          <el-button size="small" type="danger" plain @click="remove(item)">Delete</el-button>
        </div>
      </div>
      <el-empty v-if="!loading && !items.length" description="No prompts yet" />
    </div>

    <el-dialog v-model="dialogVisible" :title="editing ? 'Edit Prompt' : 'Add Prompt'" width="680px">
      <el-form :model="form" label-position="top">
        <el-form-item label="Name" required>
          <el-input v-model="form.name" />
        </el-form-item>
        <el-form-item label="Tool scope">
          <el-select v-model="form.toolScope" style="width: 100%">
            <el-option label="all" value="all" />
            <el-option label="read" value="read" />
            <el-option label="write" value="write" />
            <el-option label="none" value="none" />
          </el-select>
        </el-form-item>
        <el-form-item label="Variables (comma separated)">
          <el-input v-model="form.variablesText" placeholder="topic, tone" />
        </el-form-item>
        <el-form-item label="Body" required>
          <el-input v-model="form.body" type="textarea" :rows="12" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">Cancel</el-button>
        <el-button type="primary" :loading="saving" @click="save">Save</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { promptsApi, type Prompt } from '@/api/prompts'

const loading = ref(false)
const saving = ref(false)
const items = ref<Prompt[]>([])
const dialogVisible = ref(false)
const editing = ref<Prompt | null>(null)
const form = reactive({ name: '', body: '', toolScope: 'all', variablesText: '' })

function preview(body: string) {
  return body.length > 160 ? body.slice(0, 160) + '…' : body
}

async function load() {
  loading.value = true
  try {
    const res = await promptsApi.list()
    items.value = res.data || []
  } finally {
    loading.value = false
  }
}

function openCreate() {
  editing.value = null
  Object.assign(form, { name: '', body: '', toolScope: 'all', variablesText: '' })
  dialogVisible.value = true
}

function openEdit(item: Prompt) {
  editing.value = item
  Object.assign(form, {
    name: item.name,
    body: item.body,
    toolScope: item.toolScope || 'all',
    variablesText: (item.variables || []).join(', '),
  })
  dialogVisible.value = true
}

async function save() {
  if (!form.name.trim() || !form.body.trim()) {
    ElMessage.warning('Name and body required')
    return
  }
  const variables = form.variablesText
    .split(',')
    .map((t) => t.trim())
    .filter(Boolean)
  const payload = {
    name: form.name.trim(),
    body: form.body,
    toolScope: form.toolScope,
    variables,
  }
  saving.value = true
  try {
    if (editing.value) await promptsApi.update(editing.value.id, payload)
    else await promptsApi.create(payload)
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function toggle(item: Prompt) {
  await promptsApi.toggle(item.id)
  await load()
}

async function remove(item: Prompt) {
  await ElMessageBox.confirm(`Delete prompt "${item.name}"?`, 'Confirm', { type: 'warning' })
  await promptsApi.remove(item.id)
  await load()
}

onMounted(load)
</script>

<style scoped lang="scss">
@use '@/styles/resource-page.scss';

.tags {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}
</style>
