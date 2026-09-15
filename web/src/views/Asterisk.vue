<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { applyAsterisk, deleteSIPUser, enableWebRTC, getAsterisk, getWebRTCSettings, resetBuiltinSIPPassword, saveAsteriskDevicePort, saveSIPUser, type AsteriskState, type SIPUser } from '../services/asterisk'
import { toAppError } from '../services/http'
import { devicesService } from '../services/devices'
import { infrastructureService } from '../services/infrastructure'
import { t } from '../i18n'
import type { DeviceListVM } from '../types/view-model'
import type { DiscoveredDevice } from '../types/api'

const state = ref<AsteriskState | null>(null)
const loading = ref(false)
const saving = ref(false)
const applying = ref(false)
const loadError = ref('')
const dialog = ref(false)
const creating = ref(true)
const editingBuiltin = ref(false)
const registeredDevicesDialog = ref(false)
const loadingDevicePorts = ref(false)
const asteriskDevices = ref<DeviceListVM[]>([])
const discoveredDevices = ref<DiscoveredDevice[]>([])
const selectedEndpointID = ref('')
const selectedAsteriskDeviceID = ref('')
const selectedAsteriskATPort = ref('')
const ddnsDomain = ref('')
const ddnsIPv6 = ref(false)
const enablingWebRTC = ref(false)
const webRTCReady = ref(false)
const form = reactive<SIPUser>({ id: '', name: '', password: '', enabled: true, max_contacts: 1, webrtc: false })
const external = computed(() => state.value?.endpoints.filter(e => !state.value?.users.some(u => u.id === e.id)) ?? [])
const builtin1001 = computed(() => external.value.find(e => e.id === '1001'))
const sipUsers = computed(() => {
  const users = state.value?.users.map(user => ({ ...user, builtin: false })) ?? []
  if (builtin1001.value) users.unshift({ id: '1001', name: '内置 Groundwire 用户', enabled: true, max_contacts: 1, builtin: true })
  return users
})
const online = computed(() => state.value?.endpoints.filter(e => e.registered).length ?? 0)
const registered = (id: string) => state.value?.endpoints.some(e => e.id === id && e.registered)
const registeredEndpoints = computed(() => state.value?.endpoints.filter(e => e.registered) ?? [])
const selectedDiscoveredDevice = computed(() => discoveredDevices.value.find(d => d.configured_id === selectedAsteriskDeviceID.value))
const selectedDevicePorts = computed(() => selectedDiscoveredDevice.value?.at_ports || [])
const assignmentFor = (endpointID: string) => state.value?.device_ports.find(a => a.endpoint_id === endpointID)
const deviceNameFor = (deviceID: string) => asteriskDevices.value.find(d => d.id === deviceID)?.name || deviceID
async function refresh() {
  loading.value = true
  loadError.value = ''
  try {
    const [asteriskState, managed, infrastructure, webrtc] = await Promise.all([getAsterisk(), devicesService.listManaged(), infrastructureService.status(), getWebRTCSettings()])
    state.value = asteriskState
    if (managed.ok) asteriskDevices.value = managed.data.devices
    if (infrastructure.ok) { ddnsDomain.value = infrastructure.data.ddns.domain || ''; ddnsIPv6.value = infrastructure.data.ddns.ipv6 === true }
    webRTCReady.value = webrtc.ready
  } catch (e) { loadError.value = toAppError(e).message }
  finally { loading.value = false }
}
async function setupWebRTC() {
  enablingWebRTC.value = true
  try { await enableWebRTC(); webRTCReady.value = true; ElMessage.success('WSS 配置已写入。请在无通话时重启 Asterisk。') }
  catch (e) { ElMessage.error(toAppError(e).message) }
  finally { enablingWebRTC.value = false }
}
async function openRegisteredDevices() {
  registeredDevicesDialog.value = true
  if (!selectedEndpointID.value) selectedEndpointID.value = registeredEndpoints.value[0]?.id || ''
  loadingDevicePorts.value = true
  try {
    const [managed, discovered] = await Promise.all([devicesService.listManaged(), devicesService.listDiscovered()])
    if (!managed.ok) throw new Error(managed.error.message)
    if (!discovered.ok) throw new Error(discovered.error.message)
    asteriskDevices.value = managed.data.devices
    discoveredDevices.value = discovered.data.filter(d => d.configured && d.configured_id)
    const assignment = assignmentFor(selectedEndpointID.value)
    if (assignment) {
      selectedAsteriskDeviceID.value = assignment.device_id
      selectedAsteriskATPort.value = assignment.at_port
    }
  } catch (e) { ElMessage.error(toAppError(e).message) }
  finally { loadingDevicePorts.value = false }
}
function chooseEndpoint(endpointID: string) {
  selectedEndpointID.value = endpointID
  const assignment = assignmentFor(endpointID)
  selectedAsteriskDeviceID.value = assignment?.device_id || ''
  selectedAsteriskATPort.value = assignment?.at_port || ''
}
function chooseAsteriskDevice(deviceID: string) {
  selectedAsteriskDeviceID.value = deviceID
  selectedAsteriskATPort.value = ''
}
async function saveDevicePort() {
  if (!selectedEndpointID.value || !selectedAsteriskDeviceID.value || !selectedAsteriskATPort.value) { ElMessage.error('请选择分机、设备和 AT 端口'); return }
  saving.value = true
  try {
    await saveAsteriskDevicePort(selectedEndpointID.value, { device_id: selectedAsteriskDeviceID.value, at_port: selectedAsteriskATPort.value })
    ElMessage.success('Asterisk 专用 AT 端口已保存')
    await refresh()
  } catch (e) { ElMessage.error(toAppError(e).message) }
  finally { saving.value = false }
}
function open(user?: SIPUser) {
  creating.value = !user
  editingBuiltin.value = user?.id === '1001' && !!builtin1001.value
  Object.assign(form, user ? { ...user, password: '', webrtc: user.webrtc === true } : { id: '', name: '', password: '', enabled: true, max_contacts: 1, webrtc: false })
  dialog.value = true
}
function generatePassword() {
  const bytes = crypto.getRandomValues(new Uint8Array(18))
  form.password = Array.from(bytes, b => b.toString(16).padStart(2, '0')).join('')
}
async function save() {
  if (editingBuiltin.value) {
    if (!/^[A-Za-z0-9!@%_+=.-]{16,128}$/.test(form.password ?? '')) {
      ElMessage.error('密码须为 16–128 位字母、数字或 !@%_+=.-'); return
    }
    saving.value = true
    try {
      await resetBuiltinSIPPassword('1001', form.password || '')
      dialog.value = false
      form.password = ''
      ElMessage.success('1001 密码已更新并应用')
      await refresh()
    } catch (e) { ElMessage.error(toAppError(e).message) }
    finally { saving.value = false }
    return
  }
  if (!/^[1-9][0-9]{2,9}$/.test(form.id)) { ElMessage.error('请输入 3–10 位分机号，不能以 0 开头'); return }
  if ((creating.value || form.password) && !/^[A-Za-z0-9!@%_+=.-]{16,128}$/.test(form.password ?? '')) {
    ElMessage.error('密码须为 16–128 位字母、数字或 !@%_+=.-'); return
  }
  if (external.value.some(e => e.id === form.id)) { ElMessage.error('该分机由现有配置管理，请使用其他号码'); return }
  saving.value = true
  try {
    await saveSIPUser({ ...form }, creating.value)
    dialog.value = false
    form.password = ''
    ElMessage.success('已保存，应用配置后生效')
    await refresh()
  } catch (e) { ElMessage.error(toAppError(e).message) }
  finally { saving.value = false }
}
async function remove(user: SIPUser) {
  const confirmed = await ElMessageBox.confirm(`删除分机 ${user.id}？应用配置后将无法再次注册，已有通话不会被主动挂断。`, '删除 SIP 用户', { type: 'warning', confirmButtonText: '删除', cancelButtonText: '取消' }).then(() => true).catch(() => false)
  if (!confirmed) return
  saving.value = true
  try { await deleteSIPUser(user.id); ElMessage.success('已删除，应用配置后生效'); await refresh() }
  catch (e) { ElMessage.error(toAppError(e).message) }
  finally { saving.value = false }
}
async function apply() {
  const confirmed = await ElMessageBox.confirm('将保存的 SIP 用户配置应用到 Asterisk。停用或删除的账号将无法再次注册；已有通话不会被主动挂断。', '应用配置', { confirmButtonText: '应用', cancelButtonText: '取消' }).then(() => true).catch(() => false)
  if (!confirmed) return
  applying.value = true
  try { await applyAsterisk(); ElMessage.success('配置已应用'); await refresh() }
  catch (e) { ElMessage.error(toAppError(e).message); await refresh() }
  finally { applying.value = false }
}
onMounted(refresh)
</script>

<template>
  <main class="asterisk-page" v-loading="loading">
    <header class="page-heading">
      <div><h1>{{ t('asteriskTitle') }}</h1><p>{{ t('asteriskSubtitle') }}</p></div>
      <div class="actions">
        <el-button :disabled="loading || applying || saving" @click="refresh">刷新状态</el-button>
        <el-button type="primary" :disabled="!state || applying || saving" @click="open()">新增用户</el-button>
      </div>
    </header>
    <el-alert v-if="loadError" :title="loadError" type="error" :closable="false" show-icon />
    <template v-if="state">
      <section class="stats">
        <el-card shadow="never"><div class="stat-label">Asterisk 服务</div><strong>{{ state.running ? '可连接' : '不可连接' }}</strong></el-card>
        <el-card shadow="never"><div class="stat-label">SIP 用户</div><strong>{{ sipUsers.length }}</strong></el-card>
        <el-card shadow="never" class="registered-card" @click="openRegisteredDevices"><div class="stat-label">已注册分机</div><strong>{{ online }}</strong><span>查看关联设备</span></el-card>
      </section>
      <el-alert v-if="state.error" :title="state.error" type="warning" :closable="false" show-icon />
      <el-alert v-if="!state.include_ready" title="尚未完成 Asterisk 接入" description="可以先保存用户。应用配置前，需要按安装文档启用专用用户配置文件并授予服务访问权限。" type="info" :closable="false" show-icon />
      <el-alert v-if="!webRTCReady" title="浏览器通话尚未启用" description="启用后将使用当前 CellHarbor TLS 证书在 Asterisk :8089 提供 WSS。启用后需在无通话时重启 Asterisk。" type="info" show-icon :closable="false">
        <template #default><el-button type="primary" size="small" :loading="enablingWebRTC" @click="setupWebRTC">启用浏览器 WebRTC</el-button></template>
      </el-alert>
      <el-card shadow="never">
        <template #header><div class="page-heading"><div><b>SIP 用户</b><p>密码仅在创建或重置时输入，保存后不再显示。</p></div><el-button type="primary" :loading="applying" :disabled="loading || saving || !state.running || !state.include_ready || !state.pending" @click="apply">{{ state.pending ? '应用配置' : '配置已同步' }}</el-button></div></template>
        <el-table :data="sipUsers" empty-text="暂无托管用户，点击“新增用户”创建分机。">
          <el-table-column prop="id" label="分机号" min-width="100" />
          <el-table-column prop="name" label="名称" min-width="130" />
          <el-table-column label="启用状态" width="105"><template #default="{ row }"><el-tag :type="row.enabled ? 'success' : 'info'">{{ row.enabled ? '启用' : '停用' }}</el-tag></template></el-table-column>
          <el-table-column label="实时注册" width="110"><template #default="{ row }">{{ !state.running ? '未知' : registered(row.id) ? '已注册' : '未注册' }}</template></el-table-column>
          <el-table-column label="关联设备" min-width="180"><template #default="{ row }"><template v-if="assignmentFor(row.id)">{{ deviceNameFor(assignmentFor(row.id)!.device_id) }} · {{ assignmentFor(row.id)!.at_port }}</template><span v-else class="muted">未关联</span></template></el-table-column>
          <el-table-column label="客户端" width="110"><template #default="{ row }"><el-tag v-if="row.webrtc" type="success">浏览器 WebRTC</el-tag><span v-else>软电话</span></template></el-table-column>
          <el-table-column prop="max_contacts" label="注册上限" width="100" />
          <el-table-column label="操作" width="155"><template #default="{ row }"><el-button link type="primary" :disabled="saving || applying" @click="open(row)">{{ row.builtin ? '重置密码' : '编辑' }}</el-button><el-button v-if="!row.builtin" link type="danger" :disabled="saving || applying" @click="remove(row)">删除</el-button></template></el-table-column>
        </el-table>
        <p v-if="state.pending" class="pending">有配置尚未应用。列表中的启用状态为保存值，实时注册显示当前 Asterisk 状态。</p>
      </el-card>
      <el-card v-if="external.filter(e => e.id !== '1001').length" shadow="never">
        <template #header><b>现有分机 · 外部配置</b></template>
        <p>这些分机由服务器原有配置管理，不会被本页面覆盖。</p>
        <el-table :data="external.filter(e => e.id !== '1001')"><el-table-column prop="id" label="分机号" /><el-table-column label="注册状态"><template #default="{ row }">{{ row.registered ? '已注册' : '未注册' }}</template></el-table-column><el-table-column prop="state" label="通话状态" /></el-table>
      </el-card>
      <el-collapse>
        <el-collapse-item title="Groundwire 设置与配置预览" name="help">
          <p>每个账户均使用对应分机号作为用户名和认证用户名。服务器地址、端口和传输协议沿用现有可用账号；本页不会新增 TCP/TLS 监听或证书。</p>
          <el-alert type="info" :closable="false" show-icon>
            <template #title>在 Groundwire 手机上注册分机</template>
            <ol class="groundwire-steps">
              <li>打开 <strong>Groundwire → Settings → Accounts</strong>，点击 <strong>+</strong>，选择 <strong>SIP Account</strong>。</li>
              <li>在服务器地址（Domain / Server）填写 <code>{{ ddnsDomain || '未从 ddns-go 读取到域名' }}</code>，端口填写 <code>65170</code>，传输协议选择 <strong>UDP</strong>。</li>
              <li>将下方要注册的<strong>分机号</strong>同时填入 <strong>Username / User ID</strong> 与 <strong>Authorization Username</strong>；密码使用创建分机或“重置密码”时保存的 SIP 密码。</li>
              <li><template v-if="ddnsIPv6">当前 ddns-go 使用 IPv6：在 Advanced Settings 的 <strong>Outbound Proxy</strong> 填写 <code>{{ ddnsDomain }}:65170</code>；手机需有可用 IPv6 网络。</template><template v-else><strong>Outbound Proxy</strong> 留空。</template> 保存后启用该账号。返回本页刷新，“实时注册”显示“已注册”即表示手机连接成功。</li>
            </ol>
          </el-alert>
          <p>账号可通过现有 ec20-remote 拨号规则外呼。来电仍按服务器原来的规则处理。密码不会在预览中显示。</p>
          <el-collapse accordion class="account-previews">
            <el-collapse-item v-for="account in state.previews" :key="account.id" :name="account.id">
              <template #title><span class="account-preview-title">{{ account.id }} · {{ account.name }}<el-tag v-if="account.builtin" size="small" type="info">内置且锁定</el-tag></span></template>
              <pre>{{ account.config }}</pre>
            </el-collapse-item>
          </el-collapse>
          <p v-if="!state.previews.length" class="pending">暂无可预览的 SIP 账户。</p>
        </el-collapse-item>
      </el-collapse>
    </template>
    <el-dialog v-model="dialog" :title="creating ? '新增 SIP 用户' : editingBuiltin ? '重置 1001 密码' : `编辑分机 ${form.id}`" width="min(520px, 94vw)" :close-on-click-modal="false" :before-close="done => { if (!saving) done() }" @closed="form.password = ''">
      <el-form label-position="top" @submit.prevent="save">
        <el-form-item label="分机号"><el-input v-model="form.id" :disabled="!creating" maxlength="10" placeholder="例如 1002" inputmode="numeric" /></el-form-item>
        <el-form-item label="名称"><el-input v-model="form.name" :disabled="editingBuiltin" maxlength="60" placeholder="例如 我的 Groundwire" /></el-form-item>
        <el-form-item :label="creating ? 'SIP 密码' : editingBuiltin ? '新 SIP 密码' : '重置密码（留空保留原密码）'"><el-input v-model="form.password" type="password" show-password autocomplete="new-password" maxlength="128" /><el-button link type="primary" @click="generatePassword">生成随机密码</el-button></el-form-item>
        <p class="hint">保存前请记下密码，用于配置 Groundwire。</p>
        <el-form-item label="允许同时注册的设备数"><el-input-number v-model="form.max_contacts" :min="1" :max="5" :disabled="editingBuiltin" /></el-form-item>
        <el-form-item label="启用账号"><el-switch v-model="form.enabled" :disabled="editingBuiltin" /></el-form-item>
        <el-form-item label="浏览器 WebRTC"><el-switch v-model="form.webrtc" :disabled="editingBuiltin" active-text="使用浏览器通话" inactive-text="普通软电话" /><p class="hint">启用后该分机使用 WSS、DTLS-SRTP 和麦克风；请勿与 Groundwire 共用同一个分机。</p></el-form-item>
      </el-form>
      <template #footer><el-button :disabled="saving" @click="dialog = false">取消</el-button><el-button type="primary" :loading="saving" @click="save">保存用户</el-button></template>
    </el-dialog>
    <el-dialog v-model="registeredDevicesDialog" title="已注册分机 · Asterisk 专用 AT 端口" width="min(780px, 94vw)" :close-on-click-modal="false">
      <p class="hint">选择的端口将作为 Asterisk 专用端口保存。若与“设备管理 → 设备 → 配置”的 AT 端口相同，保存会被拒绝，避免串口冲突。</p>
      <el-form label-position="top" v-loading="loadingDevicePorts">
        <el-form-item label="已注册分机">
          <div class="choice-list"><el-button v-for="endpoint in registeredEndpoints" :key="endpoint.id" :type="selectedEndpointID === endpoint.id ? 'primary' : 'default'" @click="chooseEndpoint(endpoint.id)">{{ endpoint.id }}</el-button></div>
        </el-form-item>
        <el-form-item label="关联设备">
          <div class="device-choice-list"><el-button v-for="device in asteriskDevices" :key="device.id" :type="selectedAsteriskDeviceID === device.id ? 'primary' : 'default'" @click="chooseAsteriskDevice(device.id)">{{ device.name || device.id }}<span class="device-id">{{ device.id }}</span></el-button></div>
        </el-form-item>
        <el-form-item label="Asterisk 专用 AT 端口">
          <el-select v-model="selectedAsteriskATPort" :disabled="!selectedAsteriskDeviceID" placeholder="先选择设备">
            <el-option v-for="port in selectedDevicePorts" :key="port" :label="port" :value="port" />
          </el-select>
          <p v-if="selectedAsteriskDeviceID && !selectedDevicePorts.length" class="hint">未发现该设备的可用 AT 端口。</p>
        </el-form-item>
      </el-form>
      <template #footer><el-button @click="registeredDevicesDialog = false">取消</el-button><el-button type="primary" :loading="saving" @click="saveDevicePort">保存关联</el-button></template>
    </el-dialog>
  </main>
</template>

<style scoped>
.asterisk-page { padding: 24px; max-width: 1280px; margin: auto; display: grid; gap: 20px; }
.page-heading { display: flex; align-items: center; justify-content: space-between; gap: 16px; flex-wrap: wrap; }
h1 { font-size: 24px; font-weight: 700; margin: 0; }
p, .stat-label { color: var(--el-text-color-secondary); font-size: 13px; margin: 8px 0; }
.stats { display: grid; grid-template-columns: repeat(3, 1fr); gap: 16px; }
.stats strong { font-size: 26px; }
.actions { display: flex; gap: 8px; }
.pending { color: var(--el-color-warning); }
.muted, .hint { color: var(--el-text-color-secondary); font-size: 13px; }
.registered-card { cursor: pointer; }
.registered-card:hover { border-color: var(--el-color-primary-light-5); }
.registered-card span { display: block; margin-top: 6px; color: var(--el-color-primary); font-size: 12px; }
.choice-list, .device-choice-list { display: flex; flex-wrap: wrap; gap: 8px; }
.device-choice-list .el-button { height: auto; min-height: 34px; }
.device-id { display: block; margin-top: 2px; font-size: 11px; opacity: .7; }
pre { overflow: auto; max-height: 320px; padding: 16px; background: var(--el-fill-color-light); border-radius: 8px; }
.account-previews { margin-top: 12px; }
.account-preview-title { display: inline-flex; align-items: center; gap: 8px; font-weight: 600; }
.groundwire-steps { margin: 8px 0 0; padding-left: 20px; color: var(--el-text-color-regular); font-size: 13px; line-height: 1.7; }
.groundwire-steps code { padding: 1px 4px; border-radius: 3px; background: var(--el-fill-color); font-family: var(--el-font-family-mono); }
@media (max-width: 760px) { .asterisk-page { padding: 14px; } .stats { gap: 8px; } .stats strong { font-size: 21px; } }
</style>
