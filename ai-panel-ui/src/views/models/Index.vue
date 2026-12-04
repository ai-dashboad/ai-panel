<template>
  <div class="models-ops" data-testid="models-ops">
    <aside class="ops-sidebar">
      <section class="filter-block">
        <h3>Groups</h3>
        <button
          type="button"
          class="filter-item"
          :class="{ active: !filterGroup }"
          @click="filterGroup = ''"
        >
          <span>All groups</span>
          <span class="count">{{ groups.length }}</span>
        </button>
        <button
          v-for="g in groups"
          :key="g.code"
          type="button"
          class="filter-item"
          :class="{ active: filterGroup === g.code }"
          @click="filterGroup = g.code"
        >
          <span>{{ g.name }} <em>x{{ formatMult(g.priceMultiplier) }}</em></span>
          <span class="count">{{ g.modelCount ?? countByGroup(g.code) }}</span>
        </button>
      </section>

      <section class="filter-block">
        <h3>Providers</h3>
        <button
          type="button"
          class="filter-item"
          :class="{ active: !filterProvider }"
          @click="filterProvider = ''"
        >
          <span>All providers</span>
          <span class="count">{{ models.length }}</span>
        </button>
        <button
          v-for="p in providerCounts"
          :key="p.code"
          type="button"
          class="filter-item"
          :class="{ active: filterProvider === p.code }"
          @click="filterProvider = p.code"
        >
          <span>{{ p.name }}</span>
          <span class="count">{{ p.count }}</span>
        </button>
      </section>

      <section class="filter-block">
        <h3>Pricing type</h3>
        <button
          type="button"
          class="filter-item"
          :class="{ active: !filterPricing }"
          @click="filterPricing = ''"
        >
          <span>All</span>
          <span class="count">{{ models.length }}</span>
        </button>
        <button
          type="button"
          class="filter-item"
          :class="{ active: filterPricing === 'usage' }"
          @click="filterPricing = 'usage'"
        >
          <span>Pay-as-you-go</span>
          <span class="count">{{ usageCount }}</span>
        </button>
      </section>

      <section class="filter-block">
        <h3>Endpoint type</h3>
        <button type="button" class="filter-item active">
          <span>Chat</span>
          <span class="count">{{ models.length }}</span>
        </button>
      </section>
    </aside>

    <main class="ops-main">
      <header class="ops-toolbar">
        <div class="toolbar-left">
          <h1>Models</h1>
          <span class="result-count" data-testid="result-count">
            {{ filteredModels.length }} / {{ models.length }}
          </span>
        </div>
        <div class="toolbar-right">
          <el-button
            v-if="userStore.isAdmin"
            size="small"
            data-testid="manage-groups-btn"
            @click="openGroupsDrawer"
          >
            Manage Groups
          </el-button>
          <el-button
            v-if="userStore.isAdmin"
            size="small"
            @click="openModelDialog()"
          >
            Add Model
          </el-button>
          <el-input
            v-model="searchQuery"
            placeholder="Search models..."
            clearable
            style="width: 220px"
            data-testid="model-search"
          >
            <template #prefix>
              <el-icon><Search /></el-icon>
            </template>
          </el-input>
          <el-radio-group v-model="priceUnit" size="small">
            <el-radio-button value="1M">/1M</el-radio-button>
            <el-radio-button value="1K">/1K</el-radio-button>
          </el-radio-group>
          <el-select v-model="sortBy" size="small" style="width: 130px">
            <el-option label="Name" value="name" />
            <el-option label="Provider" value="provider" />
            <el-option label="Price" value="price" />
          </el-select>
          <el-radio-group v-model="viewMode" size="small">
            <el-radio-button value="grid">Grid</el-radio-button>
            <el-radio-button value="list">List</el-radio-button>
          </el-radio-group>
        </div>
      </header>

      <el-skeleton v-if="loading" :rows="6" animated />

      <div v-else :class="['card-grid', viewMode]">
        <ModelCard
          v-for="model in filteredModels"
          :key="model.id"
          :model="model"
          :price-unit="priceUnit"
        />
      </div>

      <el-empty v-if="!loading && !filteredModels.length" description="No models match filters" />
    </main>

    <el-drawer v-model="groupsDrawer" title="Manage Model Groups" size="480px" data-testid="groups-drawer">
      <div class="group-ops">
        <el-form label-position="top" class="group-form">
          <el-form-item label="Code">
            <el-input v-model="groupForm.code" :disabled="!!editingGroupCode" placeholder="e.g. enterprise" />
          </el-form-item>
          <el-form-item label="Name">
            <el-input v-model="groupForm.name" placeholder="Display name" />
          </el-form-item>
          <el-form-item label="Price multiplier">
            <el-input-number v-model="groupForm.priceMultiplier" :min="0.01" :step="0.1" :precision="4" />
          </el-form-item>
          <el-form-item label="Models">
            <el-select
              v-model="groupForm.modelIds"
              multiple
              filterable
              collapse-tags
              collapse-tags-tooltip
              placeholder="Assign models"
              style="width: 100%"
            >
              <el-option v-for="m in models" :key="m.id" :label="m.id" :value="m.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="Enabled">
            <el-switch v-model="groupForm.enabled" />
          </el-form-item>
          <el-form-item>
            <el-button type="primary" :loading="savingGroup" @click="saveGroup">Save Group</el-button>
            <el-button @click="resetGroupForm">Reset</el-button>
          </el-form-item>
        </el-form>

        <el-table :data="allGroups" size="small" data-testid="groups-table">
          <el-table-column prop="code" label="Code" width="120" />
          <el-table-column prop="name" label="Name" />
          <el-table-column prop="priceMultiplier" label="×" width="70" />
          <el-table-column prop="modelCount" label="#" width="50" />
          <el-table-column label="" width="120">
            <template #default="{ row }">
              <el-button link type="primary" @click="editGroup(row)">Edit</el-button>
              <el-button link type="danger" @click="removeGroup(row)">Del</el-button>
            </template>
          </el-table-column>
        </el-table>
      </div>
    </el-drawer>

    <el-dialog v-model="modelDialog" :title="editingModelId ? 'Edit Model' : 'Add Model'" width="520px">
      <el-form label-position="top">
        <el-form-item label="Model ID">
          <el-input v-model="modelForm.id" :disabled="!!editingModelId" placeholder="gpt-4o" />
        </el-form-item>
        <el-form-item label="Display name">
          <el-input v-model="modelForm.displayName" />
        </el-form-item>
        <el-form-item label="Provider">
          <el-input v-model="modelForm.provider" placeholder="openai" />
        </el-form-item>
        <el-form-item label="Group">
          <el-select v-model="modelForm.groupCode" clearable style="width: 100%">
            <el-option v-for="g in groups" :key="g.code" :label="g.name" :value="g.code" />
          </el-select>
        </el-form-item>
        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item label="Input $/1K">
              <el-input-number v-model="modelForm.inputPrice" :min="0" :step="0.0001" :precision="6" style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="Output $/1K">
              <el-input-number v-model="modelForm.outputPrice" :min="0" :step="0.0001" :precision="6" style="width: 100%" />
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item label="Enabled">
          <el-switch v-model="modelForm.enabled" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="modelDialog = false">Cancel</el-button>
        <el-button type="primary" :loading="savingModel" @click="saveModel">Save</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import ModelCard from '@/components/models/ModelCard.vue'
import { modelApi } from '@/api/model'
import { FALLBACK_GROUPS, FALLBACK_MODELS, PROVIDER_META } from '@/data/catalogFallback'
import type { CatalogModel, ModelGroup, PriceUnit, ViewMode } from '@/types/model'
import { useUserStore } from '@/stores/modules/user'

const userStore = useUserStore()
const loading = ref(true)
const models = ref<CatalogModel[]>([])
const groups = ref<ModelGroup[]>([])
const allGroups = ref<ModelGroup[]>([])
const searchQuery = ref('')
const filterGroup = ref('')
const filterProvider = ref('')
const filterPricing = ref('')
const priceUnit = ref<PriceUnit>('1M')
const sortBy = ref<'name' | 'provider' | 'price'>('name')
const viewMode = ref<ViewMode>('grid')

const groupsDrawer = ref(false)
const savingGroup = ref(false)
const editingGroupCode = ref('')
const groupForm = reactive({
  code: '',
  name: '',
  priceMultiplier: 1,
  enabled: true,
  modelIds: [] as string[],
})

const modelDialog = ref(false)
const savingModel = ref(false)
const editingModelId = ref('')
const modelForm = reactive({
  id: '',
  displayName: '',
  provider: '',
  groupCode: '',
  inputPrice: 0,
  outputPrice: 0,
  enabled: true,
})

const usageCount = computed(
  () => models.value.filter((m) => (m.pricingType || 'usage') === 'usage').length,
)

const providerCounts = computed(() => {
  const map = new Map<string, number>()
  for (const m of models.value) {
    map.set(m.provider, (map.get(m.provider) || 0) + 1)
  }
  return [...map.entries()]
    .map(([code, count]) => ({
      code,
      name: PROVIDER_META[code]?.name || code,
      count,
    }))
    .sort((a, b) => b.count - a.count)
})

const filteredModels = computed(() => {
  let list = models.value.filter((model) => {
    const q = searchQuery.value.trim().toLowerCase()
    if (
      q &&
      !model.displayName.toLowerCase().includes(q) &&
      !model.id.toLowerCase().includes(q)
    ) {
      return false
    }
    if (filterGroup.value && model.groupCode !== filterGroup.value) return false
    if (filterProvider.value && model.provider !== filterProvider.value) return false
    if (filterPricing.value && (model.pricingType || 'usage') !== filterPricing.value) return false
    return true
  })

  list = [...list].sort((a, b) => {
    if (sortBy.value === 'provider') return a.provider.localeCompare(b.provider)
    if (sortBy.value === 'price') {
      return (a.sellInputPricePerMillion || 0) - (b.sellInputPricePerMillion || 0)
    }
    return a.id.localeCompare(b.id)
  })
  return list
})

function formatMult(v: number) {
  return Number.isInteger(v) ? String(v) : String(v)
}

function countByGroup(code: string) {
  return models.value.filter((m) => m.groupCode === code).length
}

async function loadCatalog() {
  loading.value = true
  try {
    const [modelsRes, groupsRes, healthRes] = await Promise.allSettled([
      modelApi.list(),
      modelApi.listGroups(true),
      modelApi.healthMetrics(24, 24),
    ])

    const apiModels =
      modelsRes.status === 'fulfilled' && Array.isArray(modelsRes.value.data)
        ? modelsRes.value.data
        : []

    models.value = apiModels.length ? apiModels : FALLBACK_MODELS

    const apiGroups =
      groupsRes.status === 'fulfilled' && Array.isArray(groupsRes.value.data)
        ? groupsRes.value.data
        : []
    groups.value = apiGroups.length ? apiGroups : FALLBACK_GROUPS

    if (healthRes.status === 'fulfilled' && healthRes.value.data) {
      const health = healthRes.value.data
      models.value = models.value.map((m) => ({
        ...m,
        metrics: health[m.id] || m.metrics,
      }))
    }

    // Enrich sell price if API omitted group pricing
    models.value = models.value.map((m) => {
      if (m.sellInputPricePerMillion != null) return m
      const g = groups.value.find((x) => x.code === m.groupCode)
      const mult = g?.priceMultiplier ?? m.priceMultiplier ?? 1
      return {
        ...m,
        priceMultiplier: mult,
        groupName: m.groupName || g?.name,
        sellInputPricePerMillion: +((m.inputPrice || 0) * mult * 1000).toFixed(4),
        sellOutputPricePerMillion: +((m.outputPrice || 0) * mult * 1000).toFixed(4),
        pricingType: m.pricingType || 'usage',
        labels: m.labels?.length ? m.labels : ['chat', m.provider],
      }
    })
  } finally {
    loading.value = false
  }
}

async function openGroupsDrawer() {
  groupsDrawer.value = true
  resetGroupForm()
  try {
    const res = await modelApi.listGroups(false)
    allGroups.value = res.data || []
  } catch {
    allGroups.value = groups.value
  }
}

function resetGroupForm() {
  editingGroupCode.value = ''
  groupForm.code = ''
  groupForm.name = ''
  groupForm.priceMultiplier = 1
  groupForm.enabled = true
  groupForm.modelIds = []
}

async function editGroup(row: ModelGroup) {
  editingGroupCode.value = row.code
  groupForm.code = row.code
  groupForm.name = row.name
  groupForm.priceMultiplier = row.priceMultiplier
  groupForm.enabled = row.enabled !== false
  try {
    const res = await modelApi.getGroup(row.code)
    groupForm.modelIds = res.data.modelIds || []
  } catch {
    groupForm.modelIds = []
  }
}

async function saveGroup() {
  if (!groupForm.code || !groupForm.name) {
    ElMessage.warning('Code and name required')
    return
  }
  savingGroup.value = true
  try {
    const payload = {
      code: groupForm.code,
      name: groupForm.name,
      priceMultiplier: groupForm.priceMultiplier,
      enabled: groupForm.enabled,
      modelIds: groupForm.modelIds,
    }
    if (editingGroupCode.value) {
      await modelApi.updateGroup(editingGroupCode.value, payload)
    } else {
      await modelApi.saveGroup(payload)
    }
    ElMessage.success('Group saved')
    await openGroupsDrawer()
    await loadCatalog()
  } catch (e: any) {
    ElMessage.error(e?.message || 'Save failed')
  } finally {
    savingGroup.value = false
  }
}

async function removeGroup(row: ModelGroup) {
  await ElMessageBox.confirm(`Delete group ${row.code}?`, 'Confirm')
  await modelApi.deleteGroup(row.code)
  ElMessage.success('Deleted')
  await openGroupsDrawer()
  await loadCatalog()
}

function openModelDialog(m?: CatalogModel) {
  editingModelId.value = m?.id || ''
  modelForm.id = m?.id || ''
  modelForm.displayName = m?.displayName || ''
  modelForm.provider = m?.provider || ''
  modelForm.groupCode = m?.groupCode || ''
  modelForm.inputPrice = m?.inputPrice || 0
  modelForm.outputPrice = m?.outputPrice || 0
  modelForm.enabled = m?.enabled !== false
  modelDialog.value = true
}

async function saveModel() {
  if (!modelForm.id || !modelForm.displayName || !modelForm.provider) {
    ElMessage.warning('id, displayName, provider required')
    return
  }
  savingModel.value = true
  try {
    const payload = {
      id: modelForm.id,
      displayName: modelForm.displayName,
      provider: modelForm.provider,
      groupCode: modelForm.groupCode,
      inputPrice: modelForm.inputPrice,
      outputPrice: modelForm.outputPrice,
      enabled: modelForm.enabled,
    }
    if (editingModelId.value) {
      await modelApi.update(editingModelId.value, payload)
    } else {
      await modelApi.create(payload)
    }
    ElMessage.success('Model saved')
    modelDialog.value = false
    await loadCatalog()
  } catch (e: any) {
    ElMessage.error(e?.message || 'Save failed')
  } finally {
    savingModel.value = false
  }
}

onMounted(loadCatalog)
</script>

<style scoped lang="scss">
.group-ops {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.group-form {
  padding-bottom: 12px;
  border-bottom: 1px solid #e8ecf1;
}

.models-ops {
  display: grid;
  grid-template-columns: 260px 1fr;
  gap: 20px;
  min-height: calc(100vh - 140px);
  align-items: start;
}

.ops-sidebar {
  background: #fff;
  border: 1px solid #e8ecf1;
  border-radius: 12px;
  padding: 16px 12px;
  position: sticky;
  top: 0;
  max-height: calc(100vh - 120px);
  overflow: auto;
}

.filter-block {
  margin-bottom: 18px;

  h3 {
    margin: 0 0 8px;
    font-size: 12px;
    font-weight: 600;
    color: #94a3b8;
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }
}

.filter-item {
  width: 100%;
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
  border: none;
  background: transparent;
  padding: 8px 10px;
  border-radius: 8px;
  cursor: pointer;
  font-size: 13px;
  color: #334155;
  text-align: left;

  em {
    font-style: normal;
    color: #6366f1;
    margin-left: 4px;
    font-size: 12px;
  }

  .count {
    color: #94a3b8;
    font-variant-numeric: tabular-nums;
  }

  &:hover {
    background: #f8fafc;
  }

  &.active {
    background: #eef2ff;
    color: #312e81;
    font-weight: 600;
  }
}

.ops-main {
  min-width: 0;
}

.ops-toolbar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  margin-bottom: 16px;
  flex-wrap: wrap;
}

.toolbar-left {
  display: flex;
  align-items: baseline;
  gap: 10px;

  h1 {
    margin: 0;
    font-size: 22px;
    font-weight: 700;
    color: #0f172a;
  }

  .result-count {
    font-size: 13px;
    color: #64748b;
  }
}

.toolbar-right {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.card-grid {
  display: grid;
  gap: 14px;

  &.grid {
    grid-template-columns: repeat(auto-fill, minmax(280px, 1fr));
  }

  &.list {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 960px) {
  .models-ops {
    grid-template-columns: 1fr;
  }

  .ops-sidebar {
    position: static;
    max-height: none;
  }
}
</style>
