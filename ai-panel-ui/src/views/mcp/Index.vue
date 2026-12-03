<template>
  <div class="resource-page">
    <div class="page-header">
      <div>
        <h1>MCP Servers</h1>
        <p class="subtitle">Client-side config source — gateway stores enable/transport only</p>
      </div>
      <el-button type="primary" @click="openCreate">
        <el-icon><Plus /></el-icon>
        Add MCP
      </el-button>
    </div>

    <div class="card-grid" v-loading="loading">
      <div v-for="item in items" :key="item.id" class="resource-card" :class="{ off: !item.enabled }">
        <div class="card-top">
          <div>
            <h3>{{ item.name }}</h3>
            <el-tag size="small" effect="plain">{{ item.transport }}</el-tag>
          </div>
          <el-switch :model-value="item.enabled" @change="() => toggle(item)" />
        </div>
        <p class="desc">{{ item.description || 'No description' }}</p>
        <code class="mono" v-if="item.transport === 'stdio'">{{ item.command }} {{ formatArgs(item.args) }}</code>
        <code class="mono" v-else>{{ item.url }}</code>
        <div class="card-actions">
          <el-button size="small" @click="openEdit(item)">Edit</el-button>
          <el-button size="small" type="danger" plain @click="remove(item)">Delete</el-button>
        </div>
      </div>
      <el-empty v-if="!loading && !items.length" description="No MCP servers yet" />
    </div>

    <el-dialog v-model="dialogVisible" :title="editing ? 'Edit MCP' : 'Add MCP'" width="520px">
      <el-form :model="form" label-position="top">
        <el-form-item label="Name" required>
          <el-input v-model="form.name" />
        </el-form-item>
        <el-form-item label="Transport">
          <el-select v-model="form.transport" style="width: 100%">
            <el-option label="stdio" value="stdio" />
            <el-option label="sse" value="sse" />
            <el-option label="http" value="http" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="form.transport === 'stdio'" label="Command">
          <el-input v-model="form.command" placeholder="npx / uvx / binary" />
        </el-form-item>
        <el-form-item v-if="form.transport === 'stdio'" label="Args (JSON array)">
          <el-input v-model="form.argsText" type="textarea" :rows="2" placeholder='["-y","pkg"]' />
        </el-form-item>
        <el-form-item v-else label="URL">
          <el-input v-model="form.url" placeholder="https://..." />
        </el-form-item>
        <el-form-item label="Description">
          <el-input v-model="form.description" type="textarea" :rows="2" />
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
import { mcpApi, type MCPServer } from '@/api/mcp'

const loading = ref(false)
const saving = ref(false)
const items = ref<MCPServer[]>([])
const dialogVisible = ref(false)
const editing = ref<MCPServer | null>(null)

const form = reactive({
  name: '',
  transport: 'stdio',
  command: '',
  argsText: '[]',
  url: '',
  description: '',
})

function formatArgs(args: unknown) {
  if (Array.isArray(args)) return args.join(' ')
  return ''
}

async function load() {
  loading.value = true
  try {
    const res = await mcpApi.list()
    items.value = res.data || []
  } finally {
    loading.value = false
  }
}

function openCreate() {
  editing.value = null
  Object.assign(form, { name: '', transport: 'stdio', command: '', argsText: '[]', url: '', description: '' })
  dialogVisible.value = true
}

function openEdit(item: MCPServer) {
  editing.value = item
  Object.assign(form, {
    name: item.name,
    transport: item.transport || 'stdio',
    command: item.command || '',
    argsText: JSON.stringify(item.args ?? [], null, 0),
    url: item.url || '',
    description: item.description || '',
  })
  dialogVisible.value = true
}

async function save() {
  if (!form.name.trim()) {
    ElMessage.warning('Name required')
    return
  }
  let args: unknown = []
  try {
    args = JSON.parse(form.argsText || '[]')
  } catch {
    ElMessage.error('Args must be valid JSON')
    return
  }
  const payload = {
    name: form.name.trim(),
    transport: form.transport,
    command: form.command,
    args,
    url: form.url,
    description: form.description,
  }
  saving.value = true
  try {
    if (editing.value) {
      await mcpApi.update(editing.value.id, payload)
    } else {
      await mcpApi.create(payload)
    }
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function toggle(item: MCPServer) {
  await mcpApi.toggle(item.id)
  await load()
}

async function remove(item: MCPServer) {
  await ElMessageBox.confirm(`Delete MCP "${item.name}"?`, 'Confirm', { type: 'warning' })
  await mcpApi.remove(item.id)
  await load()
}

onMounted(load)
</script>

<style scoped lang="scss">
@use '@/styles/resource-page.scss';
</style>
