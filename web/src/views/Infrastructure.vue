<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageHeader from '../components/PageHeader.vue'
import { t } from '../i18n'
import RefreshButton from '../components/RefreshButton.vue'
import { infrastructureService, type InfrastructureStatus } from '../services/infrastructure'

const status = ref<InfrastructureStatus | null>(null)
const logs = ref<string[]>([])
const loading = ref(false)
const updating = ref(false)
const renewing = ref(false)
const issuing = ref(false)
const configuringACME = ref(false)
const acmeForm = ref({ domain: '', email: '' })

async function load() {
  loading.value = true
  try {
    const [s, l] = await Promise.all([infrastructureService.status(), infrastructureService.logs()])
    if (!s.ok) throw new Error(s.error.message || '读取状态失败')
    status.value = s.data
    if (!configuringACME.value) acmeForm.value = { domain: s.data.acme.domain || '', email: s.data.acme.email || '' }
    logs.value = l.ok ? l.data : []
  } catch (e) {
    ElMessage.error(e instanceof Error ? e.message : '读取状态失败')
  } finally { loading.value = false }
}

function openACMEConfiguration() {
  acmeForm.value = { domain: status.value?.acme.domain || '', email: status.value?.acme.email || '' }
  configuringACME.value = true
}

async function saveACMEConfiguration() {
  try {
    const r = await infrastructureService.configureACME(acmeForm.value)
    if (!r.ok) throw new Error(r.error.message || '保存失败')
    ElMessage.success(r.data.message)
    configuringACME.value = false
    await load()
  } catch (e) { ElMessage.error(e instanceof Error ? e.message : '保存失败') }
}

async function issueACME() {
  const ok = await ElMessageBox.confirm('将通过已配置的阿里云 DNS 验证申请或更新证书，可能需要数分钟。继续？', '申请 ACME 证书', { type: 'warning' }).then(() => true).catch(() => false)
  if (!ok) return
  issuing.value = true
  try {
    const r = await infrastructureService.issueACME()
    if (!r.ok) throw new Error(r.error.message || '申请失败')
    ElMessage.success(r.data.message)
    await load()
  } catch (e) { ElMessage.error(e instanceof Error ? e.message : '申请失败') } finally { issuing.value = false }
}

async function updateDDNS() {
  const ok = await ElMessageBox.confirm('将拉取并重建 ddns-go 容器，期间 DDNS 服务会短暂重启。继续？', '更新 ddns-go', { type: 'warning' }).then(() => true).catch(() => false)
  if (!ok) return
  updating.value = true
  try {
    const r = await infrastructureService.updateDDNS()
    if (!r.ok) throw new Error(r.error.message || '更新失败')
    ElMessage.success(r.data.message)
    await load()
  } catch (e) { ElMessage.error(e instanceof Error ? e.message : '更新失败') } finally { updating.value = false }
}

async function renewACME() {
  renewing.value = true
  try {
    const r = await infrastructureService.renewACME()
    if (!r.ok) throw new Error(r.error.message || '续期检查失败')
    ElMessage.success(r.data.message)
    await load()
  } catch (e) { ElMessage.error(e instanceof Error ? e.message : '续期检查失败') } finally { renewing.value = false }
}

onMounted(load)
</script>

<template>
  <div>
    <PageHeader :title="t('infrastructureTitle')" :subtitle="t('infrastructureSubtitle')">
      <template #actions><RefreshButton :loading="loading" @click="load" /></template>
    </PageHeader>
    <div class="grid grid-cols-1 lg:grid-cols-2 gap-5">
      <section class="ui-panel p-5 space-y-4">
        <div class="flex items-center justify-between"><h2 class="text-lg font-bold">DDNS-go</h2><el-tag :type="status?.ddns.container === 'active' ? 'success' : 'warning'">{{ status?.ddns.container || '加载中' }}</el-tag></div>
        <p class="text-sm text-gray-500">配置已持久化。更新会先拉取镜像，拉取失败不会停止现有实例。</p>
        <el-button type="primary" :loading="updating" @click="updateDDNS">更新 ddns-go</el-button>
        <a v-if="status?.ddns.url" :href="status.ddns.url" target="_blank" rel="noopener noreferrer" class="ml-3 text-sm text-cyan-600 dark:text-cyan-300">打开 DDNS-go 设置</a>
      </section>
      <section class="ui-panel p-5 space-y-4">
        <div class="flex items-center justify-between"><h2 class="text-lg font-bold">ACME / SSL</h2><el-tag :type="status?.acme.configured ? 'success' : 'warning'">{{ status?.acme.configured ? '已配置' : '未配置' }}</el-tag></div>
        <p class="text-sm text-gray-500 break-all">{{ status?.acme.certificate || '正在读取证书状态…' }}</p>
        <p class="text-xs text-gray-400">域名：{{ status?.acme.domain || '尚未在控制台保存' }}</p>
        <p class="text-xs text-gray-400">{{ status?.acme.renewal }}</p>
        <div class="flex flex-wrap gap-2">
          <el-button @click="openACMEConfiguration">配置</el-button>
          <el-button type="primary" :loading="issuing" @click="issueACME">申请 / 更新证书</el-button>
          <el-button plain :loading="renewing" @click="renewACME">立即检查续期</el-button>
        </div>
      </section>
    </div>
    <section class="ui-panel p-5 mt-5">
      <div class="flex items-center justify-between mb-3"><h2 class="text-lg font-bold">DDNS-go 与 ACME 日志</h2><el-button text @click="load">刷新</el-button></div>
      <pre class="bg-slate-950 text-slate-100 rounded-lg p-4 overflow-auto max-h-[460px] text-xs leading-6">{{ logs.join('\n') || '暂无日志' }}</pre>
    </section>
    <el-dialog v-model="configuringACME" title="ACME 证书配置" width="min(92vw, 520px)">
      <el-form label-position="top" @submit.prevent="saveACMEConfiguration">
        <el-form-item label="域名" required><el-input v-model="acmeForm.domain" placeholder="njserver.example.com" autocomplete="off" /></el-form-item>
        <el-form-item label="联系邮箱（可选）"><el-input v-model="acmeForm.email" placeholder="admin@example.com" autocomplete="email" /></el-form-item>
        <p class="text-xs text-gray-500">保存后点击“申请 / 更新证书”。系统使用已配置的阿里云 DNS 验证，证书操作输出会显示在下方日志。</p>
      </el-form>
      <template #footer><el-button @click="configuringACME = false">取消</el-button><el-button type="primary" @click="saveACMEConfiguration">保存配置</el-button></template>
    </el-dialog>
  </div>
</template>
