<template>
  <div class="resource-page">
    <div class="page-header">
      <div>
        <h1>Channel Alerts</h1>
        <p class="subtitle">Webhook notifications for pool / provider / employee quota thresholds</p>
      </div>
      <div class="header-actions">
        <el-button @click="runCheck" :loading="checking">Run Check</el-button>
        <el-button type="primary" :loading="saving" @click="save">Save</el-button>
      </div>
    </div>

    <el-form label-position="top" class="alert-form" v-loading="loading">
      <el-form-item label="Enable alerts">
        <el-switch v-model="form.enabled" />
      </el-form-item>
      <el-form-item label="Webhook URL (Feishu / Slack / custom)">
        <el-input v-model="form.webhookUrl" placeholder="https://..." />
      </el-form-item>
      <el-row :gutter="16">
        <el-col :span="8">
          <el-form-item label="Provider remaining % threshold">
            <el-input-number v-model="form.providerThreshold" :min="1" :max="100" style="width: 100%" />
          </el-form-item>
        </el-col>
        <el-col :span="8">
          <el-form-item label="Pool remaining $ threshold">
            <el-input-number v-model="form.poolThreshold" :min="1" style="width: 100%" />
          </el-form-item>
        </el-col>
        <el-col :span="8">
          <el-form-item label="Employee balance $ threshold">
            <el-input-number v-model="form.employeeThreshold" :min="0" style="width: 100%" />
          </el-form-item>
        </el-col>
      </el-row>
      <el-form-item label="Notify admins only">
        <el-switch v-model="form.notifyAdminsOnly" />
      </el-form-item>
      <p class="hint">
        Employees only see their allocated balance. Channel / pool alerts are admin-side.
        Checker also runs every 5 minutes in gateway.
      </p>
    </el-form>

    <h3 class="section-title">Recent Events</h3>
    <el-table :data="events" stripe size="small">
      <el-table-column prop="createdAt" label="Time" width="170">
        <template #default="{ row }">{{ formatTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column prop="level" label="Level" width="90" />
      <el-table-column prop="source" label="Source" width="100" />
      <el-table-column prop="title" label="Title" min-width="160" />
      <el-table-column prop="message" label="Message" min-width="220" />
      <el-table-column label="Sent" width="80">
        <template #default="{ row }">
          <el-tag :type="row.delivered ? 'success' : 'info'" size="small">
            {{ row.delivered ? 'Yes' : 'No' }}
          </el-tag>
        </template>
      </el-table-column>
    </el-table>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { adminApi, type AlertConfig } from '@/api/admin'

const loading = ref(false)
const saving = ref(false)
const checking = ref(false)
const events = ref<any[]>([])
const form = reactive<AlertConfig>({
  enabled: false,
  webhookUrl: '',
  providerThreshold: 10,
  poolThreshold: 100,
  employeeThreshold: 5,
  notifyAdminsOnly: true,
})

function formatTime(v: string) {
  return v ? new Date(v).toLocaleString() : ''
}

async function load() {
  loading.value = true
  try {
    const [cfg, ev] = await Promise.all([adminApi.getAlerts(), adminApi.alertEvents()])
    Object.assign(form, {
      enabled: cfg.data.enabled,
      webhookUrl: cfg.data.webhookUrl || '',
      providerThreshold: cfg.data.providerThreshold,
      poolThreshold: cfg.data.poolThreshold,
      employeeThreshold: cfg.data.employeeThreshold,
      notifyAdminsOnly: cfg.data.notifyAdminsOnly,
    })
    events.value = (ev.data as any) || []
  } finally {
    loading.value = false
  }
}

async function save() {
  saving.value = true
  try {
    await adminApi.putAlerts(form)
    ElMessage.success('Alert settings saved')
  } finally {
    saving.value = false
  }
}

async function runCheck() {
  checking.value = true
  try {
    await adminApi.checkAlerts()
    ElMessage.success('Check completed')
    await load()
  } finally {
    checking.value = false
  }
}

onMounted(load)
</script>

<style scoped lang="scss">
@use '@/styles/resource-page.scss';

.header-actions {
  display: flex;
  gap: 8px;
}

.alert-form {
  background: var(--ap-surface);
  border: 1px solid var(--ap-border);
  border-radius: 12px;
  padding: 16px 16px 4px;
  margin-bottom: 20px;
}

.hint {
  color: var(--ap-muted);
  font-size: 13px;
  margin: 0 0 12px;
}

.section-title {
  margin: 0 0 12px;
  font-size: 16px;
}
</style>
