<template>
  <div class="usage-page">
    <div class="page-header">
      <div>
        <h1>Usage & Billing</h1>
        <p class="subtitle">Your allocated quota and call history</p>
      </div>
      <el-date-picker
        v-model="dateRange"
        type="daterange"
        range-separator="to"
        start-placeholder="Start date"
        end-placeholder="End date"
      />
    </div>

    <el-row :gutter="16" class="summary-row" v-loading="loading">
      <el-col :xs="24" :sm="8">
        <div class="summary-card accent">
          <div class="summary-value">${{ balance.toFixed(2) }}</div>
          <div class="summary-label">Allocated Balance</div>
        </div>
      </el-col>
      <el-col :xs="24" :sm="8">
        <div class="summary-card">
          <div class="summary-value">${{ totalGranted.toFixed(2) }}</div>
          <div class="summary-label">Total Granted</div>
        </div>
      </el-col>
      <el-col :xs="24" :sm="8">
        <div class="summary-card">
          <div class="summary-value">${{ summary.totalCost.toFixed(2) }}</div>
          <div class="summary-label">Spent (range)</div>
        </div>
      </el-col>
    </el-row>

    <el-row :gutter="16" class="summary-row">
      <el-col :xs="24" :sm="8">
        <div class="summary-card soft">
          <div class="summary-value">{{ formatNumber(summary.totalRequests) }}</div>
          <div class="summary-label">Requests</div>
        </div>
      </el-col>
      <el-col :xs="24" :sm="8">
        <div class="summary-card soft">
          <div class="summary-value">{{ formatNumber(summary.totalTokens) }}</div>
          <div class="summary-label">Tokens</div>
        </div>
      </el-col>
      <el-col :xs="24" :sm="8">
        <div class="summary-card soft">
          <div class="summary-value">${{ totalSpent.toFixed(2) }}</div>
          <div class="summary-label">Lifetime Spent</div>
        </div>
      </el-col>
    </el-row>

    <div class="records-card">
      <h3>Call Records</h3>
      <el-table :data="records" stripe v-loading="loading">
        <el-table-column label="Time" width="170">
          <template #default="{ row }">{{ formatTime(row.createdAt) }}</template>
        </el-table-column>
        <el-table-column prop="modelId" label="Model" min-width="140" />
        <el-table-column prop="providerCode" label="Provider" width="110" />
        <el-table-column label="Input" width="90">
          <template #default="{ row }">{{ formatNumber(row.inputTokens) }}</template>
        </el-table-column>
        <el-table-column label="Output" width="90">
          <template #default="{ row }">{{ formatNumber(row.outputTokens) }}</template>
        </el-table-column>
        <el-table-column label="Cost" width="100">
          <template #default="{ row }">${{ Number(row.cost || 0).toFixed(4) }}</template>
        </el-table-column>
      </el-table>

      <el-pagination
        v-model:current-page="currentPage"
        v-model:page-size="pageSize"
        :total="totalRecords"
        :page-sizes="[10, 20, 50]"
        layout="total, sizes, prev, pager, next"
        class="pagination"
        @current-change="loadRecords"
        @size-change="loadRecords"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref, watch } from 'vue'
import dayjs from 'dayjs'
import { billingApi, type BillingRecord } from '@/api/billing'

const loading = ref(false)
const balance = ref(0)
const totalGranted = ref(0)
const totalSpent = ref(0)
const summary = reactive({
  totalRequests: 0,
  totalTokens: 0,
  totalCost: 0,
})
const records = ref<BillingRecord[]>([])
const currentPage = ref(1)
const pageSize = ref(20)
const totalRecords = ref(0)
const dateRange = ref<[Date, Date] | null>(null)

function formatNumber(num: number) {
  if (num >= 1_000_000) return (num / 1_000_000).toFixed(1) + 'M'
  if (num >= 1000) return (num / 1000).toFixed(1) + 'K'
  return String(num || 0)
}

function formatTime(v: string) {
  return v ? dayjs(v).format('YYYY-MM-DD HH:mm:ss') : ''
}

function rangeParams() {
  if (!dateRange.value) return {}
  return {
    startDate: dayjs(dateRange.value[0]).format('YYYY-MM-DD'),
    endDate: dayjs(dateRange.value[1]).format('YYYY-MM-DD'),
  }
}

async function loadMe() {
  const res = await billingApi.me(rangeParams())
  balance.value = res.data.balance || 0
  totalGranted.value = res.data.totalGranted || 0
  totalSpent.value = res.data.totalSpent || 0
  Object.assign(summary, {
    totalRequests: res.data.summary?.totalRequests || 0,
    totalTokens: res.data.summary?.totalTokens || 0,
    totalCost: res.data.summary?.totalCost || 0,
  })
}

async function loadRecords() {
  const res = await billingApi.records({ page: currentPage.value, size: pageSize.value })
  records.value = res.data.list || []
  totalRecords.value = res.data.total || 0
}

async function load() {
  loading.value = true
  try {
    await Promise.all([loadMe(), loadRecords()])
  } finally {
    loading.value = false
  }
}

watch(dateRange, () => {
  loadMe()
})

onMounted(load)
</script>

<style scoped lang="scss">
.usage-page {
  .page-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 12px;
    margin-bottom: 20px;

    h1 {
      margin: 0 0 4px;
      font-size: 24px;
    }

    .subtitle {
      margin: 0;
      color: var(--ap-muted);
      font-size: 13px;
    }
  }
}

.summary-row {
  margin-bottom: 12px;
}

.summary-card {
  background: var(--ap-surface);
  border: 1px solid var(--ap-border);
  border-radius: 12px;
  padding: 18px;
  margin-bottom: 12px;

  &.accent {
    background: linear-gradient(135deg, #fb923c, #ea580c);
    border: 0;
    color: #fff;

    .summary-label {
      opacity: 0.9;
    }
  }

  &.soft {
    background: var(--ap-surface-2);
  }

  .summary-value {
    font-size: 28px;
    font-weight: 700;
    font-family: var(--ap-font-display);
  }

  .summary-label {
    margin-top: 4px;
    font-size: 13px;
    color: inherit;
    opacity: 0.75;
  }
}

.records-card {
  background: var(--ap-surface);
  border: 1px solid var(--ap-border);
  border-radius: 12px;
  padding: 16px;

  h3 {
    margin: 0 0 12px;
  }
}

.pagination {
  margin-top: 16px;
  justify-content: flex-end;
}
</style>
