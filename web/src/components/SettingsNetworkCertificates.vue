<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { infrastructureService, type InfrastructureStatus } from '../services/infrastructure'
import { t } from '../i18n'
import { api } from '../stores/auth'

type PanelSettings = {
  listen_port: string
  server_udp_port: number
  ssl_enabled: boolean
  restart_required: boolean
  certificate: { public_key_path: string; private_key_path: string; exists: boolean; source: 'acme' | 'manual'; domain: string }
}

const props = defineProps<{ view: 'network' | 'certificates' }>()
const status = ref<InfrastructureStatus | null>(null)
const panel = ref<PanelSettings | null>(null)
const listenPort = ref<number | null>(null)
const serverUDPPort = ref<number | null>(null)
const sslEnabled = ref(false)
const loading = ref(false)
const savingPort = ref(false)
const updating = ref(false)
const issuing = ref(false)
const renewing = ref(false)
const configuring = ref(false)
const acmeForm = ref({ domain: '', email: '' })

async function load() {
  loading.value = true
  try {
    const [infra, settings] = await Promise.all([
      infrastructureService.status(),
      api.get<PanelSettings>('/settings/panel')
    ])
    if (!infra.ok) throw new Error(infra.error.message || '读取网络状态失败')
    status.value = infra.data
    panel.value = settings.data
    listenPort.value = Number(settings.data.listen_port) || null
    serverUDPPort.value = Number(settings.data.server_udp_port) || null
    sslEnabled.value = settings.data.ssl_enabled
    if (!configuring.value) acmeForm.value = { domain: infra.data.acme.domain || '', email: infra.data.acme.email || '' }
  } catch (error) { ElMessage.error(error instanceof Error ? error.message : '读取设置失败') } finally { loading.value = false }
}

async function savePort() {
  if (!listenPort.value || !serverUDPPort.value || listenPort.value < 1 || listenPort.value > 65535 || serverUDPPort.value < 1 || serverUDPPort.value > 65535) { ElMessage.error('请输入 1 到 65535 之间的端口'); return }
  savingPort.value = true
  try {
    await api.put('/settings/panel', { listen_port: listenPort.value, server_udp_port: serverUDPPort.value, ssl_enabled: sslEnabled.value })
    ElMessage.success('设置已保存；重启 CellHarbor 与 Asterisk 服务后生效')
  } catch (error) { ElMessage.error(error instanceof Error ? error.message : '保存监听端口失败') } finally { savingPort.value = false }
}

async function updateDDNS() {
  const ok = await ElMessageBox.confirm('将拉取并重建 ddns-go 容器，期间 DDNS 服务会短暂重启。继续？', '更新 ddns-go', { type: 'warning' }).then(() => true).catch(() => false)
  if (!ok) return
  updating.value = true
  try { const r = await infrastructureService.updateDDNS(); if (!r.ok) throw new Error(r.error.message); ElMessage.success(r.data.message); await load() } catch (error) { ElMessage.error(error instanceof Error ? error.message : '更新失败') } finally { updating.value = false }
}

async function saveACME() {
  try { const r = await infrastructureService.configureACME(acmeForm.value); if (!r.ok) throw new Error(r.error.message); configuring.value = false; ElMessage.success(r.data.message); await load() } catch (error) { ElMessage.error(error instanceof Error ? error.message : '保存失败') }
}

async function issueACME() {
  issuing.value = true
  try { const r = await infrastructureService.issueACME(); if (!r.ok) throw new Error(r.error.message); ElMessage.success(r.data.message); await load() } catch (error) { ElMessage.error(error instanceof Error ? error.message : '申请失败') } finally { issuing.value = false }
}

async function renewACME() {
  renewing.value = true
  try { const r = await infrastructureService.renewACME(); if (!r.ok) throw new Error(r.error.message); ElMessage.success(r.data.message); await load() } catch (error) { ElMessage.error(error instanceof Error ? error.message : '续期检查失败') } finally { renewing.value = false }
}

onMounted(load)
</script>

<template>
  <template v-if="props.view === 'network'">
      <div class="grid grid-cols-1 lg:grid-cols-2 gap-5">
        <section class="ui-panel p-5 space-y-4">
          <div class="flex items-center justify-between"><h2 class="text-lg font-bold">{{ t('webListener') }}</h2><el-tag type="warning">{{ t('restartRequired') }}</el-tag></div>
          <p class="text-sm text-gray-500">设置 CellHarbor 管理界面的 HTTP 监听端口。保存后需重启服务，当前连接不会中断。</p>
          <div class="flex gap-3"><el-input-number v-model="listenPort" :min="1" :max="65535" class="!w-full" controls-position="right" /><el-button type="primary" :loading="savingPort" @click="savePort">保存</el-button></div>
          <div class="border-t border-gray-100 dark:border-white/10 pt-4"><label class="text-xs font-bold text-gray-500 uppercase tracking-wider">服务器 UDP 端口（Asterisk / Groundwire）</label><p class="text-xs text-gray-500 mt-1 mb-2">所有 SIP 分机共用此 IPv6 UDP 监听端口；保存后重启 Asterisk 服务生效。</p><el-input-number v-model="serverUDPPort" :min="1" :max="65535" class="!w-full" controls-position="right" /></div>
          <div class="border-t border-gray-100 dark:border-white/10 pt-4 space-y-2"><div class="flex items-center justify-between gap-3"><div><label class="text-xs font-bold text-gray-500 uppercase tracking-wider">{{ t('httpsEnabled') }}</label><p class="text-xs text-gray-500 mt-1">{{ t('httpsDescription') }}</p></div><el-switch v-model="sslEnabled" /></div><el-alert v-if="!panel?.certificate.exists" :title="t('noCertificate')" type="warning" :closable="false" show-icon /></div>
        </section>
        <section class="ui-panel p-5 space-y-4">
          <div class="flex items-center justify-between"><h2 class="text-lg font-bold">DDNS-go</h2><el-tag :type="status?.ddns.container === 'active' ? 'success' : 'warning'">{{ status?.ddns.container || '加载中' }}</el-tag></div>
          <p class="text-sm text-gray-500">配置已持久化。更新会先拉取镜像，拉取失败不会停止现有实例。</p>
          <div><el-button type="primary" :loading="updating" @click="updateDDNS">更新 ddns-go</el-button><a v-if="status?.ddns.url" :href="status.ddns.url" target="_blank" rel="noopener noreferrer" class="ml-3 text-sm text-cyan-600 dark:text-cyan-300">打开 DDNS-go 设置</a></div>
        </section>
      </div>
  </template>
  <template v-else>
      <section class="ui-panel p-5 space-y-5">
        <div class="flex items-center justify-between"><div><h2 class="text-lg font-bold">TLS Certificates</h2><p class="text-sm text-gray-500 mt-1">当前服务引用的证书文件路径。</p></div><el-tag :type="panel?.certificate.exists ? 'success' : 'warning'">{{ panel?.certificate.exists ? '文件可用' : '文件未找到' }}</el-tag></div>
        <el-alert v-if="panel?.certificate.source === 'acme'" title="当前证书由 ACME 自动申请和维护" type="success" :closable="false" show-icon><template #default>域名：{{ panel.certificate.domain || '未记录域名' }}。证书续期由 acme.sh 负责。</template></el-alert>
        <el-alert v-else title="当前证书为手动配置或尚未安装" type="info" :closable="false" show-icon />
        <div class="grid grid-cols-1 gap-4"><div><label class="text-xs font-bold text-gray-500 uppercase tracking-wider">Public Key Path</label><el-input :model-value="panel?.certificate.public_key_path || ''" readonly class="mt-1" /></div><div><label class="text-xs font-bold text-gray-500 uppercase tracking-wider">Private Key Path</label><el-input :model-value="panel?.certificate.private_key_path || ''" readonly class="mt-1" /></div></div>
        <div class="flex flex-wrap gap-2"><el-button @click="configuring = true">配置 ACME</el-button><el-button type="primary" :loading="issuing" @click="issueACME">申请 / 更新证书</el-button><el-button plain :loading="renewing" @click="renewACME">立即检查续期</el-button></div>
      </section>
  </template>
  <el-dialog v-model="configuring" title="ACME 证书配置" width="min(92vw, 520px)"><el-form label-position="top"><el-form-item label="域名" required><el-input v-model="acmeForm.domain" placeholder="example.com" /></el-form-item><el-form-item label="联系邮箱（可选）"><el-input v-model="acmeForm.email" placeholder="admin@example.com" /></el-form-item></el-form><template #footer><el-button @click="configuring = false">取消</el-button><el-button type="primary" @click="saveACME">保存配置</el-button></template></el-dialog>
</template>
