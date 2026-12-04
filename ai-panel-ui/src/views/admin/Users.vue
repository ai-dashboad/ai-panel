<template>
  <div class="resource-page">
    <div class="page-header">
      <div>
        <h1>Users & Quota</h1>
        <p class="subtitle">Create employees and allocate quota from the model pool</p>
      </div>
      <el-button type="primary" @click="showCreate = true">Add User</el-button>
    </div>

    <el-table :data="users" v-loading="loading" stripe>
      <el-table-column prop="username" label="User" min-width="120" />
      <el-table-column prop="email" label="Email" min-width="160" />
      <el-table-column label="Role" width="120">
        <template #default="{ row }">
          <el-tag :type="row.role === 'admin' ? 'danger' : 'info'" size="small">{{ row.role }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="Allocated Balance" width="140">
        <template #default="{ row }">${{ Number(row.balance || 0).toFixed(2) }}</template>
      </el-table-column>
      <el-table-column label="Granted" width="110">
        <template #default="{ row }">${{ Number(row.totalGranted || 0).toFixed(2) }}</template>
      </el-table-column>
      <el-table-column label="Spent" width="110">
        <template #default="{ row }">${{ Number(row.totalSpent || 0).toFixed(2) }}</template>
      </el-table-column>
      <el-table-column label="Status" width="100">
        <template #default="{ row }">
          <el-tag :type="row.status === 1 ? 'success' : 'info'" size="small">
            {{ row.status === 1 ? 'Active' : 'Disabled' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="Actions" width="260" fixed="right">
        <template #default="{ row }">
          <el-button size="small" type="primary" @click="openAllocate(row)">Add Quota</el-button>
          <el-button size="small" @click="viewBills(row)">Bills</el-button>
          <el-button
            size="small"
            :type="row.status === 1 ? 'warning' : 'success'"
            plain
            @click="toggleStatus(row)"
          >
            {{ row.status === 1 ? 'Disable' : 'Enable' }}
          </el-button>
        </template>
      </el-table-column>
    </el-table>

    <el-dialog v-model="showCreate" title="Create User" width="520px">
      <el-form label-position="top">
        <el-form-item label="Username" required>
          <el-input v-model="createForm.username" />
        </el-form-item>
        <el-form-item label="Email" required>
          <el-input v-model="createForm.email" />
        </el-form-item>
        <el-form-item label="Password" required>
          <el-input v-model="createForm.password" type="password" show-password />
        </el-form-item>
        <el-form-item label="Display name">
          <el-input v-model="createForm.displayName" />
        </el-form-item>
        <el-form-item label="Role">
          <el-select v-model="createForm.role" style="width: 100%">
            <el-option label="employee" value="employee" />
            <el-option label="admin" value="admin" />
          </el-select>
        </el-form-item>
        <el-form-item label="Initial quota (USD)">
          <el-input-number v-model="createForm.initialQuota" :min="0" :step="10" style="width: 100%" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showCreate = false">Cancel</el-button>
        <el-button type="primary" :loading="saving" @click="createUser">Create</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="showAllocate" title="Allocate Quota" width="440px">
      <p class="alloc-user">{{ current?.username }} · current ${{ Number(current?.balance || 0).toFixed(2) }}</p>
      <el-form label-position="top">
        <el-form-item label="Amount (USD, negative to revoke)">
          <el-input-number v-model="allocAmount" :step="10" style="width: 100%" />
        </el-form-item>
        <el-form-item label="Note">
          <el-input v-model="allocNote" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showAllocate = false">Cancel</el-button>
        <el-button type="primary" :loading="saving" @click="allocate">Confirm</el-button>
      </template>
    </el-dialog>

    <el-drawer v-model="showBills" :title="`Bills · ${current?.username || ''}`" size="520px">
      <el-table :data="bills" v-loading="billsLoading" size="small">
        <el-table-column prop="createdAt" label="Time" width="160">
          <template #default="{ row }">{{ formatTime(row.createdAt) }}</template>
        </el-table-column>
        <el-table-column prop="modelId" label="Model" min-width="120" />
        <el-table-column label="Tokens" width="100">
          <template #default="{ row }">{{ (row.inputTokens || 0) + (row.outputTokens || 0) }}</template>
        </el-table-column>
        <el-table-column label="Cost" width="90">
          <template #default="{ row }">${{ Number(row.cost || 0).toFixed(4) }}</template>
        </el-table-column>
      </el-table>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { adminApi, type AdminUser } from '@/api/admin'

const loading = ref(false)
const saving = ref(false)
const users = ref<AdminUser[]>([])
const showCreate = ref(false)
const showAllocate = ref(false)
const showBills = ref(false)
const billsLoading = ref(false)
const bills = ref<any[]>([])
const current = ref<AdminUser | null>(null)
const allocAmount = ref(20)
const allocNote = ref('')
const createForm = reactive({
  username: '',
  email: '',
  password: '',
  displayName: '',
  role: 'employee',
  initialQuota: 20,
})

function formatTime(v: string) {
  return v ? new Date(v).toLocaleString() : ''
}

async function load() {
  loading.value = true
  try {
    const res = await adminApi.listUsers()
    users.value = res.data || []
  } finally {
    loading.value = false
  }
}

async function createUser() {
  if (!createForm.username || !createForm.email || createForm.password.length < 6) {
    ElMessage.warning('username / email / password(>=6) required')
    return
  }
  saving.value = true
  try {
    await adminApi.createUser({ ...createForm })
    showCreate.value = false
    Object.assign(createForm, {
      username: '', email: '', password: '', displayName: '', role: 'employee', initialQuota: 20,
    })
    ElMessage.success('User created')
    await load()
  } finally {
    saving.value = false
  }
}

function openAllocate(row: AdminUser) {
  current.value = row
  allocAmount.value = 20
  allocNote.value = ''
  showAllocate.value = true
}

async function allocate() {
  if (!current.value || !allocAmount.value) return
  saving.value = true
  try {
    await adminApi.allocate({
      userId: current.value.id,
      amount: allocAmount.value,
      note: allocNote.value,
    })
    showAllocate.value = false
    ElMessage.success('Quota updated')
    await load()
  } finally {
    saving.value = false
  }
}

async function toggleStatus(row: AdminUser) {
  await adminApi.setStatus(row.id, row.status === 1 ? 0 : 1)
  await load()
}

async function viewBills(row: AdminUser) {
  current.value = row
  showBills.value = true
  billsLoading.value = true
  try {
    const res = await adminApi.billingRecords({ userId: row.id, page: 1, size: 50 })
    bills.value = (res.data as any)?.list || []
  } finally {
    billsLoading.value = false
  }
}

onMounted(load)
</script>

<style scoped lang="scss">
@use '@/styles/resource-page.scss';

.alloc-user {
  margin: 0 0 12px;
  color: var(--ap-muted);
}
</style>
