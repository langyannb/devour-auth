<script setup lang="ts">
import { h, onMounted, ref } from 'vue'
import {
  NAlert, NButton, NDataTable, NDrawer, NDrawerContent, NInput, NPagination, NSelect,
  NSpace, NTag, type DataTableColumns,
} from 'naive-ui'
import { api } from '../api'
import { copyText, formatExpiry, formatTs, statusLabels } from '../utils'

interface UserRow {
  device_id: number
  card_id: number
  fingerprint: string
  game_name: string
  game_id: string
  kami: string
  kind: string
  status: string
  expire_at: number
  note: string
  model: string
  brand: string
  os: string
  app_version: string
  first_seen: number
  last_seen: number
  banned: boolean
  unbound_at: number | null
  profile_updated_at: number
  log_sessions: number
  crash_sessions: number
  log_bytes: number
  last_log_at: number
}

interface LogSession {
  session: string
  kind: string
  chunks: number
  bytes: number
  first_at: number
  last_at: number
}

const rows = ref<UserRow[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = 50
const q = ref('')
const err = ref('')
const loading = ref(false)

const drawer = ref({
  show: false,
  row: null as UserRow | null,
  sessions: [] as LogSession[],
  session: '',
  content: '',
  loadingSessions: false,
  loadingContent: false,
  err: '',
  copied: false,
})

function formatBytes(n: number): string {
  if (!n) return '0 B'
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(2)} MB`
}

async function load() {
  loading.value = true
  err.value = ''
  try {
    const params = new URLSearchParams({ limit: String(pageSize), offset: String((page.value - 1) * pageSize) })
    if (q.value.trim()) params.set('q', q.value.trim())
    const d = await api.get<{ items: UserRow[]; total: number }>(`/admin/api/users?${params}`)
    rows.value = d.items
    total.value = d.total
  } catch (e) {
    err.value = (e as Error).message
  } finally {
    loading.value = false
  }
}

function search() {
  page.value = 1
  void load()
}

function statusType(r: UserRow): 'default' | 'success' | 'warning' | 'error' {
  if (r.unbound_at) return 'default'
  if (r.banned || r.status === 'banned') return 'error'
  if (r.status === 'active') return 'success'
  if (r.status === 'expired' || r.status === 'exhausted') return 'warning'
  return 'default'
}

function statusText(r: UserRow): string {
  if (r.unbound_at) return '已解绑'
  if (r.banned) return '设备已封禁'
  return statusLabels[r.status] ?? r.status
}

async function openLogs(row: UserRow) {
  drawer.value = {
    show: true, row, sessions: [], session: '', content: '',
    loadingSessions: true, loadingContent: false, err: '', copied: false,
  }
  try {
    const d = await api.get<{ items: LogSession[] }>(`/admin/api/users/${row.device_id}/logs`)
    drawer.value.sessions = d.items
    if (d.items.length) await pickSession(d.items[0].session)
  } catch (e) {
    drawer.value.err = (e as Error).message
  } finally {
    drawer.value.loadingSessions = false
  }
}

async function pickSession(session: string) {
  const row = drawer.value.row
  if (!row) return
  drawer.value.session = session
  drawer.value.loadingContent = true
  drawer.value.err = ''
  drawer.value.copied = false
  try {
    const d = await api.get<{ content: string }>(
      `/admin/api/users/${row.device_id}/logs/${encodeURIComponent(session)}`,
    )
    drawer.value.content = d.content
  } catch (e) {
    drawer.value.err = (e as Error).message
    drawer.value.content = ''
  } finally {
    drawer.value.loadingContent = false
  }
}

async function copyLogs() {
  if (!drawer.value.content) return
  const ok = await copyText(drawer.value.content)
  if (!ok) return
  drawer.value.copied = true
  window.setTimeout(() => { drawer.value.copied = false }, 1500)
}

const columns: DataTableColumns<UserRow> = [
  {
    title: '球球用户名', key: 'game_name', width: 140,
    render: (r) => r.game_name || '—',
  },
  {
    title: '球球号', key: 'game_id', width: 130,
    render: (r) => r.game_id || '—',
  },
  { title: '卡密', key: 'kami', width: 190 },
  {
    title: '设备码', key: 'fingerprint', width: 180,
    render: (r) => h('span', { style: 'font-family: ui-monospace, monospace; font-size: 12px' }, r.fingerprint),
  },
  {
    title: '设备', key: 'device', width: 150,
    render: (r) => `${r.brand} ${r.model}`.trim() || '—',
  },
  {
    title: '卡状态', key: 'state', width: 150,
    render: (r) => h(NSpace, { size: 4, vertical: true }, {
      default: () => [
        h(NTag, { size: 'small', type: statusType(r), bordered: false }, { default: () => statusText(r) }),
        h('span', { style: 'font-size: 12px; color: var(--dv-dim)' },
          formatExpiry(r.kind, r.expire_at)),
      ],
    }),
  },
  {
    title: '最近活跃', key: 'last_seen', width: 150,
    render: (r) => formatTs(r.last_seen),
  },
  {
    title: '日志', key: 'logs', width: 190,
    render: (r) => {
      if (!r.log_sessions) return '—'
      const parts = [`${r.log_sessions} 个会话`]
      if (r.crash_sessions > 0) parts.push(`${r.crash_sessions} 个崩溃`)
      parts.push(formatBytes(r.log_bytes))
      return parts.join(' · ')
    },
  },
  {
    title: '操作', key: 'op', width: 100, fixed: 'right',
    render: (r) => h(NButton, { size: 'tiny', type: 'primary', secondary: true, onClick: () => openLogs(r) },
      { default: () => '查看日志' }),
  },
]

const sessionOptions = () => drawer.value.sessions.map((s) => ({
  label: `${s.kind === 'crash' ? '崩溃 · ' : '运行 · '}${formatTs(s.last_at)} · ${formatBytes(s.bytes)} · ${s.chunks} 块`,
  value: s.session,
}))

onMounted(load)
</script>

<template>
  <div>
    <n-space style="margin-bottom: 12px" :wrap="true">
      <n-input
        v-model:value="q"
        placeholder="球球用户名 / 球球号 / 卡密 / 设备码"
        style="width: 300px"
        clearable
        @keyup.enter="search"
      />
      <n-button type="primary" @click="search">查询</n-button>
      <n-button @click="load">刷新</n-button>
    </n-space>
    <n-alert v-if="err" type="error" style="margin-bottom: 12px">{{ err }}</n-alert>
    <n-data-table
      :columns="columns"
      :data="rows"
      :loading="loading"
      size="small"
      :bordered="false"
      :scroll-x="1220"
    />
    <n-space justify="end" style="margin-top: 16px">
      <n-pagination v-model:page="page" :page-size="pageSize" :item-count="total" @update:page="load" />
    </n-space>

    <n-drawer v-model:show="drawer.show" placement="right" :width="760">
      <n-drawer-content title="用户详情与日志" closable>
        <template v-if="drawer.row">
          <n-space vertical :size="4" style="margin-bottom: 14px; font-size: 13px">
            <div><span style="color: var(--dv-dim)">球球用户名：</span>{{ drawer.row.game_name || '—' }}</div>
            <div><span style="color: var(--dv-dim)">球球号：</span>{{ drawer.row.game_id || '—' }}</div>
            <div><span style="color: var(--dv-dim)">卡密：</span>{{ drawer.row.kami }}</div>
            <div><span style="color: var(--dv-dim)">设备码：</span>{{ drawer.row.fingerprint }}</div>
            <div>
              <span style="color: var(--dv-dim)">设备：</span>
              {{ `${drawer.row.brand} ${drawer.row.model}`.trim() || '—' }}
              <span v-if="drawer.row.os"> · {{ drawer.row.os }}</span>
              <span v-if="drawer.row.app_version"> · 客户端 {{ drawer.row.app_version }}</span>
            </div>
            <div>
              <span style="color: var(--dv-dim)">最近活跃：</span>{{ formatTs(drawer.row.last_seen) }}
              <span style="color: var(--dv-dim)"> · 最近日志上报：</span>{{ formatTs(drawer.row.last_log_at) }}
            </div>
          </n-space>

          <n-alert v-if="drawer.err" type="error" style="margin-bottom: 10px">{{ drawer.err }}</n-alert>

          <template v-if="drawer.sessions.length">
            <n-space align="center" :wrap="false" style="margin-bottom: 10px">
              <n-select
                :value="drawer.session"
                :options="sessionOptions()"
                :loading="drawer.loadingSessions"
                style="flex: 1"
                @update:value="pickSession"
              />
              <n-button :disabled="!drawer.content" @click="copyLogs">
                {{ drawer.copied ? '已复制' : '复制日志' }}
              </n-button>
            </n-space>
            <pre v-if="drawer.content" class="log-view">{{ drawer.content }}</pre>
          </template>
          <div v-else-if="drawer.loadingSessions" style="color: var(--dv-dim); font-size: 13px">加载中…</div>
          <div v-else-if="!drawer.err" style="color: var(--dv-dim); font-size: 13px">该用户还没有上报日志</div>
        </template>
      </n-drawer-content>
    </n-drawer>
  </div>
</template>

<style scoped>
.log-view {
  margin: 0;
  padding: 12px;
  max-height: 60vh;
  overflow: auto;
  white-space: pre-wrap;
  word-break: break-all;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px;
  line-height: 1.5;
  color: #cfd6e0;
  background: #12161c;
  border-radius: 8px;
}
</style>
