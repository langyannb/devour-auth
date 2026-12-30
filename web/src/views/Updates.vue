<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import {
  NAlert, NButton, NCheckbox, NInput, NInputNumber, NSelect, NSpace, NTag,
} from 'naive-ui'

import { api } from '../api'
import { formatTs } from '../utils'

interface ClientAccount {
  id: number
  label: string
  card_ids: number[]
}

interface UpdateRelease {
  id: number
  artifact_id: number
  channel: 'test' | 'production'
  version: string
  notes: string
  min_host_version: string
  required: boolean
  active: boolean
  target_ids: number[]
  file_name: string
  file_size: number
  sha256: string
  created_at: number
}

const releases = ref<UpdateRelease[]>([])
const accounts = ref<ClientAccount[]>([])
const loading = ref(false)
const busy = ref(false)
const err = ref('')
const notice = ref('')
const artifactInput = ref<HTMLInputElement | null>(null)
const form = ref({
  channel: 'test' as 'test' | 'production',
  version: '',
  min_host_version: '1.0.0',
  required: false,
  notes: '',
  targets: [] as number[],
})

const accountOptions = computed(() => accounts.value.map((a) => ({
  label: `${a.label} · ${a.card_ids.length ? `卡 ${a.card_ids.map((id) => `#${id}`).join('/')}` : '未关联卡密'}`,
  value: a.id,
})))
const accountNames = computed(() => new Map(accounts.value.map((a) => [a.id, a.label])))

function humanSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / 1024 / 1024).toFixed(2)} MB`
}

async function load() {
  loading.value = true
  err.value = ''
  try {
    const [releaseList, accountData] = await Promise.all([
      api.get<UpdateRelease[]>('/admin/api/update-releases'),
      api.get<{ items: ClientAccount[] }>('/admin/api/client-accounts?limit=200'),
    ])
    releases.value = releaseList
    accounts.value = accountData.items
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
  if (!file) {
    err.value = '请选择 ARM64 .so 安装包'
    return
  }
  if (!form.value.version.trim()) {
    err.value = '请填写版本号'
    return
  }
  if (form.value.channel === 'test' && form.value.targets.length === 0) {
    err.value = '测试发布至少要选择一个客户档案'
    return
  }
  busy.value = true
  err.value = ''
  notice.value = ''
  const data = new FormData()
  data.set('channel', form.value.channel)
  data.set('version', form.value.version.trim())
  data.set('min_host_version', form.value.min_host_version.trim() || '1.0.0')
  data.set('required', form.value.required ? '1' : '0')
  data.set('notes', form.value.notes)
  data.set('targets', form.value.targets.join(','))
  data.set('artifact', file, file.name)
  try {
    await api.upload<UpdateRelease>('/admin/api/update-releases', data)
    notice.value = `${form.value.channel === 'test' ? '测试' : '正式'}包 ${form.value.version.trim()} 已发布`
    form.value.version = ''
    form.value.notes = ''
    form.value.targets = []
    form.value.required = false
    if (artifactInput.value) artifactInput.value.value = ''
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

function targetText(row: UpdateRelease): string {
  if (row.channel === 'production') return '全部授权客户'
  return row.target_ids.map((id) => accountNames.value.get(id) ?? `档案 #${id}`).join('、')
}

onMounted(load)
</script>

<template>
  <div class="updates-page">
    <n-alert v-if="err" type="error" closable style="margin-bottom: 12px" @close="err = ''">{{ err }}</n-alert>
    <n-alert v-if="notice" type="success" closable style="margin-bottom: 12px" @close="notice = ''">{{ notice }}</n-alert>

    <div class="layout">
      <section class="panel publish-panel">
        <header>
          <div>
            <h2>发布更新包</h2>
            <p>包保存在验证服务器本地磁盘；测试与正式记录完全分开。</p>
          </div>
          <n-tag :type="form.channel === 'test' ? 'warning' : 'success'" round>
            {{ form.channel === 'test' ? 'TEST CHANNEL' : 'PRODUCTION' }}
          </n-tag>
        </header>
        <div class="form-grid">
          <label>
            频道
            <n-select v-model:value="form.channel" :options="[
              { label: '测试 · 指定客户档案', value: 'test' },
              { label: '正式 · 全部授权用户', value: 'production' },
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
            测试客户档案
            <n-select v-model:value="form.targets" multiple filterable :options="accountOptions" placeholder="只向所选客户档案下发" />
          </label>
          <label class="full">
            更新说明
            <n-input v-model:value="form.notes" type="textarea" :rows="4" placeholder="玩家看到的更新内容" />
          </label>
        </div>
        <div class="publish-foot">
          <n-checkbox v-model:checked="form.required">强制更新，下载完成后阻止继续进入功能</n-checkbox>
          <n-button type="primary" :loading="busy" @click="publish">上传并发布</n-button>
        </div>
      </section>

      <section class="panel list-panel">
        <header>
          <div>
            <h2>发布记录</h2>
            <p>共 {{ releases.length }} 条。测试包提升到正式会复用文件并留下新记录。</p>
          </div>
          <n-button size="small" :loading="loading" @click="load">刷新</n-button>
        </header>
        <div v-if="releases.length === 0" class="empty">还没有热更新发布。</div>
        <article v-for="row in releases" :key="row.id" class="release" :class="{ inactive: !row.active }">
          <div class="release-head">
            <div class="version-line">
              <span class="version">v{{ row.version }}</span>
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
              <n-button size="tiny" :loading="busy" @click="toggle(row)">{{ row.active ? '停用' : '启用' }}</n-button>
              <n-button v-if="row.channel === 'test'" size="tiny" type="primary" :loading="busy" @click="promote(row)">
                采用为正式版本
              </n-button>
            </n-space>
          </footer>
        </article>
      </section>
    </div>
  </div>
</template>

<style scoped>
.layout { display:grid; grid-template-columns:minmax(360px,.9fr) minmax(440px,1.1fr); gap:16px; align-items:start; }
.panel { background:var(--dv-panel); border:1px solid var(--dv-line); border-radius:12px; padding:18px; }
.panel header { display:flex; align-items:flex-start; justify-content:space-between; gap:12px; margin-bottom:16px; }
h2 { margin:0; font-size:18px; }
header p { margin:5px 0 0; color:var(--dv-dim); font-size:12px; }
.form-grid { display:grid; grid-template-columns:1fr 1fr; gap:14px; }
.form-grid label { display:flex; flex-direction:column; gap:6px; font-size:12px; color:var(--dv-dim); }
.form-grid .full { grid-column:1/-1; }
.file-input { width:100%; color:var(--dv-text); background:var(--dv-bg-soft); border:1px solid var(--dv-line); border-radius:8px; padding:8px; }
.publish-foot { display:flex; justify-content:space-between; align-items:center; gap:12px; margin-top:16px; }
.empty { color:var(--dv-dim); padding:40px 0; text-align:center; }
.release { border:1px solid var(--dv-line); border-radius:10px; padding:14px; margin-bottom:10px; background:var(--dv-bg-soft); }
.release.inactive { opacity:.58; }
.release-head,.version-line,.meta,footer { display:flex; align-items:center; gap:8px; }
.release-head { justify-content:space-between; }
.version { font-family:monospace; font-size:18px; font-weight:700; }
.time { color:var(--dv-dim); font-size:12px; }
.target { margin:9px 0 4px; color:#f0c36a; font-size:13px; }
.notes { margin:5px 0; white-space:pre-wrap; font-size:13px; line-height:1.55; }
.meta { flex-wrap:wrap; color:var(--dv-dim); font-size:11px; margin:10px 0; }
.meta span,.meta code { padding:3px 7px; background:rgba(255,255,255,.045); border-radius:5px; }
footer { justify-content:flex-end; }
@media (max-width:1000px) { .layout { grid-template-columns:1fr; } }
</style>
