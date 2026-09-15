<script setup lang="ts">
import { onMounted, ref, computed } from 'vue'
import { storeToRefs } from 'pinia'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import DeviceCard from '../components/DeviceCard.vue'
import PageHeader from '../components/PageHeader.vue'
import { t } from '../i18n'
import EmptyState from '../components/EmptyState.vue'
import ListSkeleton from '../components/ListSkeleton.vue'
import ErrorState from '../components/ErrorState.vue'
import RefreshButton from '../components/RefreshButton.vue'
import TrafficAnalysisPanel from '../components/TrafficAnalysisPanel.vue'
import { usePollingScheduler } from '../composables/usePollingScheduler'
import { useDashboardStore } from '../stores/dashboard'
import type { TrafficRange } from '../services/traffic'
import { callRecordsService, type CallRecord } from '../services/call-records'

const dashboard = useDashboardStore()
const router = useRouter()
const {
  devices,
  devicesLoading: loading,
  devicesLastOkAt,
  devicesError,
  analysis,
  analysisLoading,
  analysisLastOkAt,
  analysisError
} = storeToRefs(dashboard)

const lastUpdatedAt = ref<number | null>(null)

const analysisRange = ref<TrafficRange>('day')
const activePanels = ref<string[]>([])
const callRecords = ref<CallRecord[]>([])
const callRecordsLoading = ref(false)
const callRecordsClearing = ref(false)

const totalCount = computed(() => devices.value.length)
const onlineCount = computed(() => devices.value.filter(d => d?.healthy).length)
const offlineCount = computed(() => Math.max(0, totalCount.value - onlineCount.value))

async function fetchDevices() {
  await dashboard.fetchDevices()
  lastUpdatedAt.value = Date.now()
}

async function fetchTrafficAnalysis() {
  await dashboard.fetchAnalysis(analysisRange.value)
}

async function fetchCallRecords() {
  callRecordsLoading.value = true
  const result = await callRecordsService.list()
  if (result.ok) {
    callRecords.value = result.data
  } else {
    ElMessage.error('通话记录加载失败：' + (result.error.message || '未知错误'))
  }
  callRecordsLoading.value = false
}

async function clearCallRecords() {
  callRecordsClearing.value = true
  const result = await callRecordsService.clear()
  if (result.ok) {
    callRecords.value = []
    ElMessage.success('通话记录已清除')
  } else {
    ElMessage.error('清除失败：' + (result.error.message || '未知错误'))
  }
  callRecordsClearing.value = false
}

function formatCallTime(value: string) {
  const parsed = new Date(`${value.replace(' ', 'T')}Z`)
  return Number.isNaN(parsed.getTime()) ? value : parsed.toLocaleString()
}

function handleAnalysisRangeChange(range: TrafficRange) {
  if (analysisRange.value === range) return
  analysisRange.value = range
  void fetchTrafficAnalysis()
}

function openDeviceOverview(id: string) {
  const deviceID = String(id || '').trim()
  if (!deviceID) return
  void router.push({
    name: 'Devices',
    query: {
      device: deviceID,
      tab: 'overview'
    }
  })
}

usePollingScheduler(fetchDevices, 5000, {
  immediate: true,
  maxIntervalMs: 30000,
  backgroundIntervalMs: 15000
})
usePollingScheduler(fetchTrafficAnalysis, 60000, {
  immediate: false,
  maxIntervalMs: 300000,
  backgroundIntervalMs: 120000
})
usePollingScheduler(fetchCallRecords, 30000, {
  immediate: false,
  maxIntervalMs: 120000,
  backgroundIntervalMs: 60000
})

onMounted(() => {
  const win = window as Window & {
    requestIdleCallback?: (cb: IdleRequestCallback, opts?: IdleRequestOptions) => number
  }
  if (typeof win.requestIdleCallback === 'function') {
    win.requestIdleCallback(() => {
      void fetchTrafficAnalysis()
      void fetchCallRecords()
    }, { timeout: 1500 })
  } else {
    setTimeout(fetchTrafficAnalysis, 800)
    setTimeout(fetchCallRecords, 1000)
  }
})
</script>

<template>
  <div>
    <PageHeader :title="t('dashboardTitle')" :subtitle="t('dashboardSubtitle')">
      <template #actions>
        <RefreshButton :loading="loading" @click="fetchDevices" />
      </template>
    </PageHeader>

    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4 mb-6">
      <div class="ui-panel p-4">
        <div class="text-xs text-gray-400">设备总数</div>
        <div class="text-2xl font-extrabold mt-1">{{ totalCount }}</div>
      </div>
      <div class="ui-panel p-4">
        <div class="text-xs text-gray-400">在线</div>
        <div class="text-2xl font-extrabold mt-1 text-green-600 dark:text-green-400">{{ onlineCount }}</div>
      </div>
      <div class="ui-panel p-4">
        <div class="text-xs text-gray-400">离线</div>
        <div class="text-2xl font-extrabold mt-1 text-red-600 dark:text-red-400">{{ offlineCount }}</div>
      </div>
      <div class="ui-panel p-4">
        <div class="text-xs text-gray-400">最近刷新</div>
        <div class="text-sm font-mono mt-2 text-gray-600 dark:text-gray-300">
          {{ lastUpdatedAt ? new Date(lastUpdatedAt).toLocaleTimeString() : '--:--:--' }}
        </div>
      </div>
    </div>

    <ErrorState
      v-if="devicesError"
      class="mb-6"
      title="设备列表加载失败"
      :message="devicesError.message"
      :status-code="devicesError.status"
      :request-method="devicesError.method"
      :request-url="devicesError.url"
      :last-success-at="devicesLastOkAt"
      retry-text="重试"
      @retry="fetchDevices"
    />

    <ListSkeleton v-if="loading && devices.length === 0" :rows="10" />

    <EmptyState v-else-if="devices.length === 0" title="暂无设备接入" subtitle="请先在设备管理中添加或接管设备" />

    <!-- Grid View -->
    <div v-else class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-4 gap-5">
      <DeviceCard
        v-for="dev in devices"
        :key="dev.id"
        :device="dev"
        @open-device="openDeviceOverview"
      />
    </div>

    <section class="ui-panel mt-8 p-4">
      <div class="mb-3 flex items-center justify-between gap-3">
        <div>
          <h2 class="font-bold">通话记录</h2>
          <p class="mt-1 text-sm text-gray-500">显示最近通话；可在表格内向下滚动查看其余记录。</p>
        </div>
        <el-popconfirm title="确定清除全部通话记录吗？" confirm-button-text="清除" cancel-button-text="取消" @confirm="clearCallRecords">
          <template #reference><el-button type="danger" plain :loading="callRecordsClearing">清除记录</el-button></template>
        </el-popconfirm>
      </div>
      <el-table :data="callRecords" v-loading="callRecordsLoading" empty-text="暂无通话记录" size="small" height="440">
        <el-table-column prop="device_id" label="设备" min-width="160"><template #default="{ row }">{{ row.device_id || '--' }}</template></el-table-column>
        <el-table-column prop="extension" label="分机号" min-width="90" />
        <el-table-column prop="number" label="通话号码" min-width="150" />
        <el-table-column prop="direction" label="类型" min-width="90"><template #default="{ row }"><el-tag :type="row.direction === 'inbound' ? 'success' : 'primary'" size="small">{{ row.direction === 'inbound' ? '来电' : '去电' }}</el-tag></template></el-table-column>
        <el-table-column prop="started_at" label="开始时间" min-width="180"><template #default="{ row }">{{ formatCallTime(row.started_at) }}</template></el-table-column>
      </el-table>
    </section>

    <el-collapse v-model="activePanels" class="mt-8">
      <el-collapse-item name="traffic">
        <template #title><span class="font-bold">流量分析</span></template>
        <TrafficAnalysisPanel
          v-if="devices.length > 0 || !loading"
          :analysis="analysis"
          :loading="analysisLoading"
          :error="analysisError"
          :last-ok-at="analysisLastOkAt"
          :range="analysisRange"
          mode="global"
          @update:range="handleAnalysisRangeChange"
          @refresh="fetchTrafficAnalysis"
        />
      </el-collapse-item>
    </el-collapse>
  </div>
</template>
