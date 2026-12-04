<template>
  <div class="recharge-page" data-testid="recharge-page">
    <header class="hero">
      <h1>GPT · Codex · Grok 专业代充</h1>
      <p>官方会员与额度代充 · 成品号核验 · 管理员履约交付（无需在线支付）</p>
    </header>

    <section class="cats">
      <button
        v-for="c in categories"
        :key="c.value"
        type="button"
        class="cat"
        :class="{ active: filter === c.value }"
        @click="filter = c.value"
      >
        {{ c.label }}
      </button>
    </section>

    <section class="grid" v-loading="loading">
      <article v-for="sku in filtered" :key="sku.sku" class="card" data-testid="recharge-sku-card">
        <div class="card-top">
          <span v-if="sku.badge" class="badge">{{ sku.badge }}</span>
          <h3>{{ sku.name }}</h3>
          <p>{{ sku.description }}</p>
        </div>
        <div class="price">
          <strong>¥{{ formatPrice(sku.priceCny) }}</strong>
          <span v-if="sku.officialUsd">官方 ${{ sku.officialUsd }}</span>
        </div>
        <el-button type="primary" @click="openApply(sku)">申请办理</el-button>
      </article>
      <el-empty v-if="!loading && !filtered.length" description="暂无档位" />
    </section>

    <section class="mine">
      <div class="mine-head">
        <h2>我的申请</h2>
        <el-button text @click="loadOrders">刷新</el-button>
      </div>
      <el-table :data="orders" size="small" v-loading="ordersLoading" data-testid="recharge-orders">
        <el-table-column prop="externalOrderId" label="订单号" min-width="140" />
        <el-table-column prop="sku" label="SKU" width="140" />
        <el-table-column prop="amount" label="金额" width="100">
          <template #default="{ row }">¥{{ formatPrice(row.amount) }}</template>
        </el-table-column>
        <el-table-column prop="status" label="状态" width="110" />
        <el-table-column prop="createdAt" label="时间" min-width="160">
          <template #default="{ row }">{{ formatTime(row.createdAt) }}</template>
        </el-table-column>
        <el-table-column prop="deliveryContent" label="交付信息" min-width="160" show-overflow-tooltip />
      </el-table>
    </section>

    <el-dialog v-model="dialog" title="申请代充办理" width="480px">
      <el-form label-position="top" v-if="current">
        <el-form-item label="商品">
          <el-input :model-value="`${current.name}（¥${formatPrice(current.priceCny)}）`" disabled />
        </el-form-item>
        <el-form-item label="数量">
          <el-input-number v-model="form.quantity" :min="1" :max="20" />
        </el-form-item>
        <el-form-item label="联系电话">
          <el-input v-model="form.buyerPhone" placeholder="可选" />
        </el-form-item>
        <el-form-item label="备注 / 账号信息">
          <el-input v-model="form.buyerMessage" type="textarea" :rows="3" placeholder="填写需要代充的账号或特殊要求" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialog = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submit">提交申请</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { rechargeApi, type RechargeOrder, type RechargeSKU } from '@/api/recharge'

const loading = ref(true)
const ordersLoading = ref(false)
const submitting = ref(false)
const skus = ref<RechargeSKU[]>([])
const orders = ref<RechargeOrder[]>([])
const filter = ref('')
const dialog = ref(false)
const current = ref<RechargeSKU | null>(null)
const form = reactive({ quantity: 1, buyerPhone: '', buyerMessage: '' })

const categories = [
  { value: '', label: '全部' },
  { value: 'gpt_membership', label: 'GPT · Codex 会员' },
  { value: 'codex_pack', label: 'Codex 额度包' },
  { value: 'grok', label: 'Grok' },
  { value: 'finished_account', label: '成品号 / 增值' },
]

const filtered = computed(() =>
  filter.value ? skus.value.filter((s) => s.category === filter.value) : skus.value,
)

function formatPrice(v: number) {
  return Number.isInteger(v) ? String(v) : v.toFixed(2)
}

function formatTime(v: string) {
  if (!v) return '-'
  return new Date(v).toLocaleString()
}

async function loadSkus() {
  loading.value = true
  try {
    const res = await rechargeApi.listSkus()
    skus.value = res.data || []
  } catch {
    skus.value = []
  } finally {
    loading.value = false
  }
}

async function loadOrders() {
  ordersLoading.value = true
  try {
    const res = await rechargeApi.listMine()
    orders.value = res.data || []
  } catch {
    orders.value = []
  } finally {
    ordersLoading.value = false
  }
}

function openApply(sku: RechargeSKU) {
  current.value = sku
  form.quantity = 1
  form.buyerPhone = ''
  form.buyerMessage = ''
  dialog.value = true
}

async function submit() {
  if (!current.value) return
  submitting.value = true
  try {
    await rechargeApi.createOrder({
      sku: current.value.sku,
      quantity: form.quantity,
      buyerPhone: form.buyerPhone,
      buyerMessage: form.buyerMessage,
    })
    ElMessage.success('已提交，管理员将在 Delivery 履约')
    dialog.value = false
    await loadOrders()
  } catch (e: any) {
    ElMessage.error(e?.message || '提交失败')
  } finally {
    submitting.value = false
  }
}

onMounted(async () => {
  await Promise.all([loadSkus(), loadOrders()])
})
</script>

<style scoped lang="scss">
.recharge-page {
  display: flex;
  flex-direction: column;
  gap: 24px;
}

.hero {
  h1 {
    margin: 0 0 8px;
    font-size: 28px;
    letter-spacing: -0.02em;
  }
  p {
    margin: 0;
    color: #64748b;
  }
}

.cats {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.cat {
  border: 1px solid #e2e8f0;
  background: #fff;
  border-radius: 999px;
  padding: 8px 14px;
  cursor: pointer;
  &.active {
    border-color: #f97316;
    color: #c2410c;
    background: #fff7ed;
  }
}

.grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(240px, 1fr));
  gap: 16px;
}

.card {
  background: #fff;
  border: 1px solid #e8ecf1;
  border-radius: 14px;
  padding: 18px;
  display: flex;
  flex-direction: column;
  gap: 14px;
  h3 {
    margin: 8px 0 6px;
    font-size: 18px;
  }
  p {
    margin: 0;
    color: #64748b;
    font-size: 13px;
    min-height: 40px;
  }
}

.badge {
  display: inline-block;
  font-size: 12px;
  color: #c2410c;
  background: #ffedd5;
  border-radius: 6px;
  padding: 2px 8px;
}

.price {
  display: flex;
  align-items: baseline;
  gap: 8px;
  strong {
    font-size: 24px;
  }
  span {
    color: #94a3b8;
    font-size: 12px;
  }
}

.mine-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 10px;
  h2 {
    margin: 0;
    font-size: 18px;
  }
}
</style>
