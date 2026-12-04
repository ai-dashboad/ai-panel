<template>
  <div class="resource-page">
    <div class="page-header">
      <div>
        <h1>Model Pool</h1>
        <p class="subtitle">Admin-only view of pool budget and upstream channel quotas</p>
      </div>
      <el-button type="primary" @click="showTopup = true">Top up Pool</el-button>
    </div>

    <div class="pool-cards" v-loading="loading">
      <div class="pool-card">
        <span>Total Budget</span>
        <strong>${{ pool.totalBudget.toFixed(2) }}</strong>
      </div>
      <div class="pool-card">
        <span>Allocated to Staff</span>
        <strong>${{ pool.allocated.toFixed(2) }}</strong>
      </div>
      <div class="pool-card">
        <span>Remaining to Allocate</span>
        <strong>${{ pool.remaining.toFixed(2) }}</strong>
      </div>
      <div class="pool-card">
        <span>Consumed by Calls</span>
        <strong>${{ pool.consumed.toFixed(2) }}</strong>
      </div>
    </div>

    <h3 class="section-title">Upstream Channels</h3>
    <el-table :data="providers" stripe>
      <el-table-column prop="providerName" label="Provider" min-width="140" />
      <el-table-column prop="providerCode" label="Code" width="120" />
      <el-table-column label="Keys" width="100">
        <template #default="{ row }">{{ row.activeKeys }}/{{ row.keyCount }}</template>
      </el-table-column>
      <el-table-column label="Daily Quota" min-width="180">
        <template #default="{ row }">
          <span v-if="row.dailyQuota > 0">
            {{ row.usedQuotaToday }} / {{ row.dailyQuota }}
            (left {{ row.remainingQuotaToday }})
          </span>
          <span v-else class="muted">Not set</span>
        </template>
      </el-table-column>
      <el-table-column label="Status" width="100">
        <template #default="{ row }">
          <el-tag :type="row.enabled ? 'success' : 'info'" size="small">
            {{ row.enabled ? 'On' : 'Off' }}
          </el-tag>
        </template>
      </el-table-column>
    </el-table>

    <h3 class="section-title">Allocation Ledger</h3>
    <el-table :data="ledger" stripe size="small">
      <el-table-column prop="createdAt" label="Time" width="170">
        <template #default="{ row }">{{ formatTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column prop="kind" label="Kind" width="120" />
      <el-table-column prop="userId" label="User" width="80" />
      <el-table-column label="Amount" width="100">
        <template #default="{ row }">{{ Number(row.amount).toFixed(2) }}</template>
      </el-table-column>
      <el-table-column prop="note" label="Note" min-width="180" />
    </el-table>

    <el-dialog v-model="showTopup" title="Top up Model Pool" width="420px">
      <el-form label-position="top">
        <el-form-item label="Amount (USD)">
          <el-input-number v-model="topupAmount" :min="1" :step="100" style="width: 100%" />
        </el-form-item>
        <el-form-item label="Note">
          <el-input v-model="topupNote" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showTopup = false">Cancel</el-button>
        <el-button type="primary" :loading="saving" @click="topup">Confirm</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { adminApi, type PoolInfo, type ProviderPoolRow } from '@/api/admin'

const loading = ref(false)
const saving = ref(false)
const showTopup = ref(false)
const topupAmount = ref(500)
const topupNote = ref('')
const pool = reactive<PoolInfo>({
  totalBudget: 0, allocated: 0, consumed: 0, remaining: 0, unspentOnEmployees: 0, currency: 'USD',
})
const providers = ref<ProviderPoolRow[]>([])
const ledger = ref<any[]>([])

function formatTime(v: string) {
  return v ? new Date(v).toLocaleString() : ''
}

async function load() {
  loading.value = true
  try {
    const [p, prov, led] = await Promise.all([
      adminApi.pool(),
      adminApi.poolProviders(),
      adminApi.ledger(40),
    ])
    Object.assign(pool, p.data)
    providers.value = prov.data || []
    ledger.value = (led.data as any) || []
  } finally {
    loading.value = false
  }
}

async function topup() {
  saving.value = true
  try {
    const res = await adminApi.poolTopup(topupAmount.value, topupNote.value)
    Object.assign(pool, res.data)
    showTopup.value = false
    ElMessage.success('Pool topped up')
    await load()
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>

<style scoped lang="scss">
@use '@/styles/resource-page.scss';

.pool-cards {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
  margin-bottom: 24px;

  @media (max-width: 900px) {
    grid-template-columns: 1fr 1fr;
  }
}

.pool-card {
  background: var(--ap-surface);
  border: 1px solid var(--ap-border);
  border-radius: 12px;
  padding: 16px;

  span {
    display: block;
    color: var(--ap-muted);
    font-size: 12px;
    margin-bottom: 6px;
  }

  strong {
    font-size: 22px;
    font-family: var(--ap-font-display);
  }
}

.section-title {
  margin: 8px 0 12px;
  font-size: 16px;
}

.muted {
  color: var(--ap-muted);
}
</style>
