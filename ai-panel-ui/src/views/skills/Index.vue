<template>
  <div class="resource-page">
    <div class="page-header">
      <div>
        <h1>Skills</h1>
        <p class="subtitle">Reusable agent skills — import, enable, and ship to clients</p>
      </div>
      <el-button type="primary" @click="openCreate">
        <el-icon><Plus /></el-icon>
        Add Skill
      </el-button>
    </div>

    <div class="card-grid" v-loading="loading">
      <div v-for="item in items" :key="item.id" class="resource-card" :class="{ off: !item.enabled }">
        <div class="card-top">
          <div>
            <h3>{{ item.name }}</h3>
            <div class="tags">
              <el-tag v-for="tag in item.tags || []" :key="tag" size="small" effect="plain">{{ tag }}</el-tag>
            </div>
          </div>
          <el-switch :model-value="item.enabled" @change="() => toggle(item)" />
        </div>
        <p class="desc">{{ preview(item.content) }}</p>
        <div class="card-actions">
          <el-button size="small" @click="openEdit(item)">Edit</el-button>
          <el-button size="small" type="danger" plain @click="remove(item)">Delete</el-button>
        </div>
      </div>
      <el-empty v-if="!loading && !items.length" description="No skills yet" />
    </div>

    <el-dialog v-model="dialogVisible" :title="editing ? 'Edit Skill' : 'Add Skill'" width="640px">
      <el-form :model="form" label-position="top">
        <el-form-item label="Name" required>
          <el-input v-model="form.name" />
        </el-form-item>
        <el-form-item label="Tags (comma separated)">
          <el-input v-model="form.tagsText" placeholder="code, review" />
        </el-form-item>
        <el-form-item label="Content" required>
          <el-input v-model="form.content" type="textarea" :rows="10" />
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
import { skillsApi, type Skill } from '@/api/skills'

const loading = ref(false)
const saving = ref(false)
const items = ref<Skill[]>([])
const dialogVisible = ref(false)
const editing = ref<Skill | null>(null)
const form = reactive({ name: '', content: '', tagsText: '' })

function preview(content: string) {
  return content.length > 140 ? content.slice(0, 140) + '…' : content
}

async function load() {
  loading.value = true
  try {
    const res = await skillsApi.list()
    items.value = res.data || []
  } finally {
    loading.value = false
  }
}

function openCreate() {
  editing.value = null
  Object.assign(form, { name: '', content: '', tagsText: '' })
  dialogVisible.value = true
}

function openEdit(item: Skill) {
  editing.value = item
  Object.assign(form, {
    name: item.name,
    content: item.content,
    tagsText: (item.tags || []).join(', '),
  })
  dialogVisible.value = true
}

async function save() {
  if (!form.name.trim() || !form.content.trim()) {
    ElMessage.warning('Name and content required')
    return
  }
  const tags = form.tagsText
    .split(',')
    .map((t) => t.trim())
    .filter(Boolean)
  const payload = { name: form.name.trim(), content: form.content, tags }
  saving.value = true
  try {
    if (editing.value) await skillsApi.update(editing.value.id, payload)
    else await skillsApi.create(payload)
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function toggle(item: Skill) {
  await skillsApi.toggle(item.id)
  await load()
}

async function remove(item: Skill) {
  await ElMessageBox.confirm(`Delete skill "${item.name}"?`, 'Confirm', { type: 'warning' })
  await skillsApi.remove(item.id)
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
