<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import {
  NAlert, NButton, NCheckbox, NInput, NModal, NSelect, NSpace, NTag,
} from 'naive-ui'

import { api } from '../api'
import { formatTs } from '../utils'

interface UpdateTarget {
  fingerprint: string
  game_names: string[]
  game_ids: string[]
  card_ids: number[]
  models: string[]
  last_seen: number
}

interface UpdateRelease {
  id: number
  artifact_id: number
  storage: 'local' | 'ros'
  component: 'body' | 'plugin'
  channel: 'test' | 'production'
  version: string
  notes: string
  min_host_version: string
  required: boolean
  active: boolean
  target_fingerprints: string[]
  file_name: string
  file_size: number
  sha256: string
  created_at: number
}

const releases = ref<UpdateRelease[]>([])
const targets = ref<UpdateTarget[]>([])
const loading = ref(false)
const busy = ref(false)
const uploadStatus = ref('')
const err = ref('')
const notice = ref('')
const artifactInput = ref<HTMLInputElement | null>(null)
const form = ref({
  component: 'body' as 'body' | 'plugin',
  channel: 'test' as 'test' | 'production',
  version: '',
  min_host_version: '1.0.0',
  required: false,
  notes: '',
  targets: [] as string[],
})
const edit = ref({
  show: false,
  row: null as UpdateRelease | null,
  notes: '',
  min_host_version: '1.0.0',
  required: false,
  active: true,
  targets: [] as string[],
})
let targetSearchTimer = 0

function targetLabel(target: UpdateTarget): string {
  const names = target.game_names.length ? target.game_names.join('/') : '未识别用户名'
  const ids = target.game_ids.length ? target.game_ids.join('/') : '无球球号'
  return `${names} · ${ids} · ${target.fingerprint.slice(0, 8)}…`
}

const targetOptions = computed(() => targets.value.map((target) => ({
  label: targetLabel(target),
  value: target.fingerprint,
})))
const targetNames = computed(() => new Map(targets.value.map((target) => [target.fingerprint, targetLabel(target)])))

function humanSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / 1024 / 1024).toFixed(2)} MB`
}

async function loadTargets(query = '') {
  const params = new URLSearchParams({ limit: '200' })
  if (query.trim()) params.set('q', query.trim())
  const list = await api.get<UpdateTarget[]>(`/admin/api/update-targets?${params}`)
  targets.value = list
}

function searchTargets(query: string) {
  window.clearTimeout(targetSearchTimer)
  targetSearchTimer = window.setTimeout(() => {
    void loadTargets(query).catch((e) => { err.value = (e as Error).message })
  }, 220)
}

async function load() {
  loading.value = true
  err.value = ''
  try {
    const [releaseList] = await Promise.all([
      api.get<UpdateRelease[]>('/admin/api/update-releases'),
      loadTargets(),
    ])
    releases.value = releaseList
  } catch (e) {
    err.value = (e as Error).message
  } finally {
    loading.value = false
  }
}

function chooseArtifact(event: Event) {
  const input = event.target as HTMLInputElement
  artifactInput.value = input
}

async function publish() {
  const file = artifactInput.value?.files?.[0]
  if (!file || file.size < 20 || file.size > 64 * 1024 * 1024 || !/\.so$/i.test(file.name)) {
    err.value = '请选择不超过 64 MB 的 ARM64 .so 安装包'
    return
  }
  if (!form.value.version.trim()) {
    err.value = '请填写版本号'
    return
  }
  if (form.value.channel === 'test' && form.value.targets.length === 0) {
    err.value = '测试发布至少要选择一个设备码'
    return
  }
  busy.value = true
  err.value = ''
  notice.value = ''
  const data = new FormData()
  data.set('channel', form.value.channel)
  data.set('component', form.value.component)
  data.set('version', form.value.version.trim())
  data.set('min_host_version', form.value.min_host_version.trim() || '1.0.0')
  data.set('required', form.value.required ? '1' : '0')
  data.set('notes', form.value.notes)
  data.set('targets', form.value.channel === 'test' ? form.value.targets.join(',') : '')
  try {
    uploadStatus.value = '准备上传…'
    const ticket = await api.post<{storage: 'local'} | {storage: 'ros'; url: string; upload_id: string}>(
      '/admin/api/update-releases/prepare', { name: file.name, size: file.size },
    )
    if (ticket.storage === 'ros') {
      uploadStatus.value = '直传雨云…'
      if (crypto.subtle) {
        const digest = await crypto.subtle.digest('SHA-256', await file.arrayBuffer())
        data.set('sha256', Array.from(new Uint8Array(digest), b => b.toString(16).padStart(2, '0')).join(''))
      }
      const controller = new AbortController()
      const timer = setTimeout(() => controller.abort(), 540000)
      try {
        const res = await fetch(ticket.url, {
          method: 'PUT', body: file, credentials: 'omit', referrerPolicy: 'no-referrer',
          redirect: 'error', signal: controller.signal, headers: { 'Content-Type': 'application/octet-stream' },
        })
        if (!res.ok) throw new Error()
      } catch {
        throw new Error('雨云直传失败，请检查网络和存储桶跨域配置后重试')
      } finally {
        clearTimeout(timer)
      }
      data.set('upload_id', ticket.upload_id)
    } else if (ticket.storage === 'local') {
      data.set('artifact', file, file.name)
    } else {
      throw new Error('存储配置异常')
    }
    uploadStatus.value = '校验并发布…'
    const result = await api.upload<UpdateRelease>('/admin/api/update-releases', data)
    notice.value = `${result.channel === 'test' ? '测试' : '正式'}包 ${result.version} 已发布`
    form.value.version = ''
    form.value.notes = ''
    form.value.targets = []
    form.value.required = false
    if (artifactInput.value) artifactInput.value.value = ''
    await load()
  } catch (e) {
    err.value = (e as Error).message
  } finally {
    uploadStatus.value = ''
    busy.value = false
  }
}

function openEdit(row: UpdateRelease) {
  err.value = ''
  edit.value = {
    show: true,
    row,
    notes: row.notes,
    min_host_version: row.min_host_version,
    required: row.required,
    active: row.active,
    targets: [...row.target_fingerprints],
  }
}

async function saveEdit() {
  const row = edit.value.row
  if (!row) return
  if (row.channel === 'test' && edit.value.targets.length === 0) {
    err.value = '测试发布至少要保留一个设备码'
    return
  }
  busy.value = true
  err.value = ''
  try {
    await api.put(`/admin/api/update-releases/${row.id}`, {
      notes: edit.value.notes,
      min_host_version: edit.value.min_host_version.trim() || '1.0.0',
      required: edit.value.required,
      active: edit.value.active,
      target_fingerprints: row.channel === 'test' ? edit.value.targets : [],
    })
    edit.value.show = false
    notice.value = `发布 #${row.id} 已更新`
    await load()
  } catch (e) {
    err.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

async function toggle(row: UpdateRelease) {
  err.value = ''
  busy.value = true
  try {
    await api.post(`/admin/api/update-releases/${row.id}/toggle`, { active: !row.active })
    notice.value = `发布 #${row.id} 已${row.active ? '停用' : '启用'}`
    await load()
  } catch (e) {
    err.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

async function promote(row: UpdateRelease) {
  if (!window.confirm(`把测试包 ${row.version} 发布到正式频道？会生成独立正式记录并立即对全部授权用户生效。`)) return
  err.value = ''
  busy.value = true
  try {
    await api.post(`/admin/api/update-releases/${row.id}/promote`)
    notice.value = `${row.version} 已生成正式发布记录`
    await load()
  } catch (e) {
    err.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

async function deleteRelease(row: UpdateRelease) {
  if (row.active) {
    err.value = '请先停用这个发布，再删除安装包'
    return
  }
  if (!window.confirm(`永久删除 ${row.version} 的发布记录和服务器包文件？此操作不可恢复。`)) return
  busy.value = true
  err.value = ''
  try {
    await api.delete(`/admin/api/update-releases/${row.id}`)
    notice.value = `${row.version} 已删除`
    await load()
  } catch (e) {
    err.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

async function cleanupUnused() {
  const candidates = releases.value.filter((row) => !row.active)
  if (candidates.length === 0) {
    notice.value = '没有停用的包需要清理'
    return
  }
  if (!window.confirm(`尝试删除 ${candidates.length} 条停用发布；仍被其他发布复用的文件会自动跳过。`)) return
  busy.value = true
  err.value = ''
  let deleted = 0
  let skipped = 0
  const failed: string[] = []
  try {
    for (const row of candidates) {
      try {
        await api.delete(`/admin/api/update-releases/${row.id}`)
        deleted++
      } catch (e) {
        skipped++
        if (!(e as Error).message.includes('仍被其他发布复用')) {
          failed.push(`${row.version}：${(e as Error).message}`)
        }
      }
    }
    if (failed.length) {
      err.value = `已删除 ${deleted} 个包；${failed.length} 个删除失败：${failed.join('；')}`
    } else {
      notice.value = `已删除 ${deleted} 个包${skipped ? `，${skipped} 个因仍被复用而保留` : ''}`
    }
    await load()
  } finally {
    busy.value = false
  }
}

function targetText(row: UpdateRelease): string {
  if (row.channel === 'production') return '全部授权设备'
  return row.target_fingerprints.map((fingerprint) =>
    targetNames.value.get(fingerprint) ?? `${fingerprint.slice(0, 10)}…`,
  ).join('、')
}

onMounted(load)
</script>

<template>
  <div class="updates-page">
    <n-alert v-if="err && !edit.show" type="error" closable style="margin-bottom: 12px" @close="err = ''">{{ err }}</n-alert>
    <n-alert v-if="notice" type="success" closable style="margin-bottom: 12px" @close="notice = ''">{{ notice }}</n-alert>

    <div class="layout">
      <section class="panel publish-panel">
        <header>
          <div>
            <h2>发布更新包</h2>
            <p>测试目标按设备码命中；同一设备换卡、换球球号仍保持测试资格。</p>
          </div>
          <n-tag :type="form.channel === 'test' ? 'warning' : 'success'" round>
            {{ form.channel === 'test' ? 'TEST CHANNEL' : 'PRODUCTION' }}
          </n-tag>
        </header>
        <div class="form-grid">
          <label>
            更新内容
            <n-select v-model:value="form.component" :options="[
              { label: '本体 · 大包热更新', value: 'body' },
              { label: '扩展插件 · 小包', value: 'plugin' },
            ]" />
          </label>
          <label>
            频道
            <n-select v-model:value="form.channel" :options="[
              { label: '测试 · 指定设备码', value: 'test' },
              { label: '正式 · 全部授权设备', value: 'production' },
            ]" />
          </label>
          <label>
            版本号
            <n-input v-model:value="form.version" placeholder="例如 1.2.0" />
          </label>
          <label>
            最低宿主版本
            <n-input v-model:value="form.min_host_version" placeholder="1.0.0" />
          </label>
          <label>
            原生插件包
            <input ref="artifactInput" class="file-input" type="file" accept=".so,application/octet-stream" @change="chooseArtifact" />
          </label>
          <label v-if="form.channel === 'test'" class="full">
            球球用户名 / 设备码
            <n-select v-model:value="form.targets" multiple filterable remote :options="targetOptions" placeholder="输入用户名、球球号或设备码搜索" @search="searchTargets" />
          </label>
          <label class="full">
            更新说明
            <n-input v-model:value="form.notes" type="textarea" :rows="4" placeholder="玩家看到的更新内容" />
          </label>
        </div>
        <div class="publish-foot">
          <n-checkbox v-model:checked="form.required">强制更新，下载完成后阻止继续进入功能</n-checkbox>
          <n-button type="primary" :loading="busy" @click="publish">{{ uploadStatus || '上传并发布' }}</n-button>
        </div>
      </section>

      <section class="panel list-panel">
        <header>
          <div>
            <h2>发布记录</h2>
            <p>共 {{ releases.length }} 条。已发布的测试目标可以随时编辑。</p>
          </div>
          <n-space>
            <n-button size="small" type="error" secondary :loading="busy" @click="cleanupUnused">清理停用包</n-button>
            <n-button size="small" :loading="loading" @click="load">刷新</n-button>
          </n-space>
        </header>
        <div v-if="releases.length === 0" class="empty">还没有热更新发布。</div>
        <article v-for="row in releases" :key="row.id" class="release" :class="{ inactive: !row.active }">
          <div class="release-head">
            <div class="version-line">
              <span class="version">v{{ row.version }}</span>
              <n-tag size="small" :bordered="false">{{ row.storage === 'ros' ? '雨云 ROS · 公开读' : '服务器本地' }}</n-tag>
              <n-tag size="small" :bordered="false">
                {{ row.component === 'body' ? '本体' : '插件' }}
              </n-tag>
              <n-tag size="small" :type="row.channel === 'test' ? 'warning' : 'success'" :bordered="false">
                {{ row.channel === 'test' ? '测试' : '正式' }}
              </n-tag>
              <n-tag v-if="row.required" size="small" type="error" :bordered="false">强更</n-tag>
              <n-tag size="small" :bordered="false">{{ row.active ? '启用' : '停用' }}</n-tag>
            </div>
            <span class="time">{{ formatTs(row.created_at) }}</span>
          </div>
          <p class="target">{{ targetText(row) }}</p>
          <p v-if="row.notes" class="notes">{{ row.notes }}</p>
          <div class="meta">
            <span>{{ row.file_name }}</span>
            <span>{{ humanSize(row.file_size) }}</span>
            <code>{{ row.sha256.slice(0, 16) }}…</code>
            <span>宿主 ≥ {{ row.min_host_version }}</span>
          </div>
          <footer>
            <n-space>
              <n-button size="tiny" @click="openEdit(row)">编辑</n-button>
              <n-button size="tiny" :loading="busy" @click="toggle(row)">{{ row.active ? '停用' : '启用' }}</n-button>
              <n-button v-if="row.channel === 'test'" size="tiny" type="primary" :loading="busy" @click="promote(row)">
                采用为正式版本
              </n-button>
              <n-button size="tiny" type="error" :disabled="row.active" :loading="busy" @click="deleteRelease(row)">删除</n-button>
            </n-space>
          </footer>
        </article>
      </section>
    </div>

    <n-modal v-model:show="edit.show" preset="card" title="编辑热更新发布" style="width:min(620px,94vw)">
      <n-alert v-if="err" type="error" style="margin-bottom: 12px">{{ err }}</n-alert>
      <div class="form-grid">
        <label>
          最低宿主版本
          <n-input v-model:value="edit.min_host_version" placeholder="1.0.0" />
        </label>
        <label class="check-line">
          <n-checkbox v-model:checked="edit.active">启用发布</n-checkbox>
          <n-checkbox v-model:checked="edit.required">强制更新</n-checkbox>
        </label>
        <label v-if="edit.row?.channel === 'test'" class="full">
          测试设备
          <n-select v-model:value="edit.targets" multiple filterable remote :options="targetOptions" placeholder="输入球球用户名、球球号或设备码搜索" @search="searchTargets" />
        </label>
        <label class="full">
          更新说明
          <n-input v-model:value="edit.notes" type="textarea" :rows="5" />
        </label>
      </div>
      <template #footer>
        <n-space justify="end">
          <n-button @click="edit.show = false">取消</n-button>
          <n-button type="primary" :loading="busy" @click="saveEdit">保存修改</n-button>
        </n-space>
      </template>
    </n-modal>
  </div>
</template>

<style scoped>
.layout { display:grid; grid-template-columns:minmax(360px,.9fr) minmax(440px,1.1fr); gap:16px; align-items:start; }
.panel { background:#fff; border:1px solid rgba(18, 21, 28, 0.08); border-radius:8px; padding:18px; }
.panel header { display:flex; align-items:flex-start; justify-content:space-between; gap:12px; margin-bottom:16px; }
h2 { margin:0; font-size:18px; }
header p { margin:5px 0 0; color:#667085; font-size:12px; }
.form-grid { display:grid; grid-template-columns:1fr 1fr; gap:14px; }
.form-grid label { display:flex; flex-direction:column; gap:6px; font-size:12px; color:#667085; }
.form-grid .full { grid-column:1/-1; }
.form-grid .check-line { flex-direction:row; align-items:center; gap:18px; padding-top:20px; }
.file-input { width:100%; color:inherit; background:#fff; border:1px solid #d9d9d9; border-radius:3px; padding:8px; }
.publish-foot { display:flex; justify-content:space-between; align-items:center; gap:12px; margin-top:16px; }
.empty { color:#999; padding:40px 0; text-align:center; }
.release { border:1px solid rgba(18, 21, 28, 0.08); border-radius:8px; padding:14px; margin-bottom:10px; background:#fafafa; }
.release.inactive { opacity:.58; }
.release-head,.version-line,.meta,footer { display:flex; align-items:center; gap:8px; }
.release-head { justify-content:space-between; }
.version { font-family:monospace; font-size:18px; font-weight:700; }
.time { color:#667085; font-size:12px; }
.target { margin:9px 0 4px; color:#c2410c; font-size:13px; }
.notes { margin:5px 0; white-space:pre-wrap; font-size:13px; line-height:1.55; }
.meta { flex-wrap:wrap; color:#667085; font-size:11px; margin:10px 0; }
.meta span,.meta code { padding:3px 7px; background:rgba(0, 0, 0, 0.04); border-radius:5px; }
footer { justify-content:flex-end; }
@media (max-width:1000px) { .layout { grid-template-columns:1fr; } }
</style>
