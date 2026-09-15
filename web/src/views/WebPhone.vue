<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { Inviter, Registerer, SessionState, UserAgent } from 'sip.js'
import { getWebRTCSettings } from '../services/asterisk'
import { toAppError } from '../services/http'
import { t } from '../i18n'

const extension = ref('')
const webRTCUsers = ref<{ id: string; name: string; password: string }[]>([])
const number = ref('')
const connecting = ref(false)
const registered = ref(false)
const callState = ref<'idle' | 'calling' | 'connected'>('idle')
const remoteVolume = ref(250)
const remoteAudio = ref<HTMLAudioElement | null>(null)
let userAgent: UserAgent | undefined
let registerer: Registerer | undefined
let inviter: Inviter | undefined
let audioContext: AudioContext | undefined
let remoteSource: MediaStreamAudioSourceNode | undefined
let remoteGain: GainNode | undefined

const stateLabel = computed(() => callState.value === 'connected' ? '通话中' : callState.value === 'calling' ? '正在呼叫' : registered.value ? '已注册' : '未连接')
const socketURL = () => `wss://${window.location.hostname}:8089/ws`
const selectedUser = computed(() => webRTCUsers.value.find(user => user.id === extension.value))
const volumeLabel = computed(() => `${remoteVolume.value}%`)
const canUseKeypad = computed(() => registered.value && (callState.value === 'idle' || callState.value === 'connected'))

function append(value: string) {
  if (callState.value === 'connected') {
    const session = inviter
    if (!session) return
    void session.info({ requestOptions: { body: { contentDisposition: 'render', contentType: 'application/dtmf-relay', content: `Signal=${value}\r\nDuration=160` } } })
      .catch((e) => ElMessage.error(`按键音发送失败：${toAppError(e).message}`))
    return
  }
  if (number.value.length < 32) number.value += value
}
function backspace() { number.value = number.value.slice(0, -1) }
async function prepareAudioOutput() {
  if (!audioContext) audioContext = new AudioContext()
  try {
    await audioContext.resume()
    return audioContext.state === 'running'
  } catch {
    return false
  }
}
function updateRemoteVolume() {
  if (remoteGain) remoteGain.gain.value = remoteVolume.value / 100
}
async function attachRemoteAudio(session: Inviter) {
  const pc = (session.sessionDescriptionHandler as (typeof session.sessionDescriptionHandler & { peerConnection?: RTCPeerConnection }) | undefined)?.peerConnection
  if (!pc) return
  const stream = new MediaStream()
  for (const receiver of pc.getReceivers()) if (receiver.track.kind === 'audio') stream.addTrack(receiver.track)
  if (!stream.getAudioTracks().length) return
	// Keep native media-element output as a compatibility baseline. Some mobile
	// browsers suspend Web Audio after asynchronous SIP negotiation.
	if (remoteAudio.value) {
		remoteAudio.value.srcObject = stream
		remoteAudio.value.volume = 1
		remoteAudio.value.muted = false
		void remoteAudio.value.play().catch(() => undefined)
	}
	// Use exactly one output path. Sending the same track to a media element and
	// an AudioContext at once creates a small delay difference and audible flutter.
	if (!await prepareAudioOutput()) return
  remoteSource?.disconnect()
  remoteGain?.disconnect()
  remoteSource = audioContext!.createMediaStreamSource(stream)
  remoteGain = audioContext!.createGain()
  updateRemoteVolume()
  remoteSource.connect(remoteGain).connect(audioContext!.destination)
	if (remoteAudio.value) remoteAudio.value.muted = true
}
async function connect() {
  const user = selectedUser.value
  if (!user) { ElMessage.error('请选择浏览器 WebRTC 分机'); return }
	connecting.value = true
	try {
		const settings = await getWebRTCSettings()
		if (!settings.ready) throw new Error('浏览器 WebRTC 尚未启用，请先在 Asterisk 用户页启用并重启 Asterisk')
		if (!settings.users.some(item => item.id === extension.value)) throw new Error('该分机未启用浏览器 WebRTC')
		userAgent = new UserAgent({
			uri: UserAgent.makeURI(`sip:${extension.value}@${window.location.hostname}`)!,
			authorizationUsername: extension.value,
			authorizationPassword: user.password,
      transportOptions: { server: socketURL() },
      sessionDescriptionHandlerFactoryOptions: { peerConnectionConfiguration: { iceServers: [] } }
    })
    await userAgent.start()
    registerer = new Registerer(userAgent)
		await registerer.register()
		registered.value = true
		ElMessage.success('浏览器电话已连接，麦克风权限会在拨号时请求')
  } catch (e) {
    await disconnect()
    ElMessage.error(toAppError(e).message)
  } finally { connecting.value = false }
}
async function switchExtension() {
  if (callState.value !== 'idle') return
  if (userAgent) await disconnect()
  await connect()
}
async function disconnect() {
  try { if (inviter) await inviter.bye(); if (registerer) await registerer.unregister(); if (userAgent) await userAgent.stop() } catch { /* best effort */ }
  remoteSource?.disconnect(); remoteGain?.disconnect()
  remoteSource = undefined; remoteGain = undefined
  if (audioContext) { void audioContext.close(); audioContext = undefined }
  inviter = undefined; registerer = undefined; userAgent = undefined; registered.value = false; callState.value = 'idle'
}
async function dial() {
  if (!registered.value || !userAgent) { ElMessage.error('请先连接浏览器电话'); return }
  if (!/^\+?[0-9*#]{1,32}$/.test(number.value)) { ElMessage.error('请输入有效的电话号码'); return }
  try {
		await prepareAudioOutput()
    const target = UserAgent.makeURI(`sip:${number.value}@${window.location.hostname}`)
    if (!target) throw new Error('号码格式无效')
    inviter = new Inviter(userAgent, target, { sessionDescriptionHandlerOptions: { constraints: { audio: true, video: false } } })
    inviter.stateChange.addListener((state) => {
			if (state === SessionState.Established) { callState.value = 'connected'; void attachRemoteAudio(inviter!) }
      if (state === SessionState.Terminated) { callState.value = 'idle'; inviter = undefined }
    })
    callState.value = 'calling'
    await inviter.invite()
  } catch (e) { callState.value = 'idle'; inviter = undefined; ElMessage.error(toAppError(e).message) }
}
async function hangup() {
  if (!inviter) return
  try { if (callState.value === 'connected') await inviter.bye(); else await inviter.cancel() } catch (e) { ElMessage.error(toAppError(e).message) }
}
onMounted(() => {
  getWebRTCSettings().then(s => {
    webRTCUsers.value = s.users
    extension.value = s.users[0]?.id || ''
    if (extension.value) void connect()
  }).catch(() => undefined)
})
onBeforeUnmount(disconnect)
</script>

<template>
  <main class="web-phone-page">
    <header class="page-heading"><div><h1>{{ t('webPhoneTitle') }}</h1><p>{{ t('webPhoneSubtitle') }}</p></div><el-tag :type="callState === 'connected' ? 'success' : registered ? 'primary' : 'info'">{{ stateLabel }}</el-tag></header>
    <el-card shadow="never" class="phone-card">
      <el-alert type="info" :closable="false" show-icon title="需要 HTTPS、有效证书和麦克风权限。请使用单独启用“浏览器 WebRTC”的分机，勿与 Groundwire 共用。" />
      <div class="credentials"><el-select v-model="extension" placeholder="选择 WebRTC 分机" :disabled="connecting || callState !== 'idle'" @change="switchExtension"><el-option v-for="user in webRTCUsers" :key="user.id" :label="user.name ? `分机 ${user.id} · ${user.name}` : `分机 ${user.id}`" :value="user.id" /></el-select><span class="auto-connect">选择后自动连接</span><el-button v-if="registered" @click="disconnect">断开</el-button></div>
      <div class="volume-control"><span>对方音量</span><el-slider v-model="remoteVolume" :min="100" :max="400" :step="25" :format-tooltip="() => volumeLabel" @input="updateRemoteVolume" /><strong>{{ volumeLabel }}</strong></div>
      <div class="dial-display"><el-input v-model="number" inputmode="tel" maxlength="32" placeholder="输入电话号码" :disabled="!registered || callState !== 'idle'" @keyup.enter="dial"><template #append><el-button :disabled="!registered || callState !== 'idle'" @click="backspace">⌫</el-button></template></el-input></div>
      <p v-if="callState === 'connected'" class="dtmf-hint">通话中：按数字键可继续选择菜单。</p>
      <div class="dial-pad"><el-button v-for="key in ['1','2','3','4','5','6','7','8','9','*','0','#']" :key="key" circle :disabled="!canUseKeypad" @click="append(key)">{{ key }}</el-button></div>
      <div class="phone-actions"><el-button type="success" circle :disabled="!registered || callState !== 'idle'" @click="dial">☎</el-button><el-button type="danger" circle :disabled="callState === 'idle'" @click="hangup">✕</el-button></div>
      <audio ref="remoteAudio" autoplay playsinline />
    </el-card>
  </main>
</template>

<style scoped>
.web-phone-page { max-width: 760px; margin: 0 auto; padding: 24px; }
.phone-card { margin-top: 20px; }.credentials { display: grid; grid-template-columns: 1fr 1fr auto; align-items: center; gap: 12px; margin: 22px 0; }.auto-connect { color: var(--el-text-color-secondary); font-size: 13px; }.volume-control { display: grid; grid-template-columns: auto minmax(160px, 320px) auto; align-items: center; gap: 12px; margin: 0 auto 20px; max-width: 520px; font-size: 14px; }.volume-control strong { min-width: 42px; color: var(--el-color-primary); }
.dial-display { max-width: 360px; margin: 0 auto 18px; }.dtmf-hint { margin: -8px 0 18px; text-align: center; font-size: 13px; color: var(--el-color-primary); }.dial-pad { display: grid; grid-template-columns: repeat(3, 58px); justify-content: center; gap: 12px; }
.dial-pad :deep(.el-button) { width: 58px; height: 58px; font-size: 20px; }.phone-actions { display: flex; justify-content: center; gap: 24px; margin-top: 24px; }.phone-actions :deep(.el-button) { width: 56px; height: 56px; font-size: 24px; }
@media (max-width: 620px) { .web-phone-page { padding: 16px; }.credentials { grid-template-columns: 1fr; } }
</style>
