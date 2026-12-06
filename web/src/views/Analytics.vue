<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import BarList from '../components/charts/BarList.vue'
import DonutChart from '../components/charts/DonutChart.vue'
import ProvinceMap from '../components/charts/ProvinceMap.vue'
import TrendChart from '../components/charts/TrendChart.vue'
import DvScreen from '../components/dv/DvScreen.vue'
import DvPanel from '../components/dv/DvPanel.vue'
import DvStat from '../components/dv/DvStat.vue'
import { api } from '../api'
import { formatTs, formatYuan, kindLabels, statusLabels } from '../utils'

interface Trend {
  day: string
  logins: number
  activations: number
  issued_cents: number
  unique_devices: number
}

interface Analytics {
  days: number
  trend: Trend[]
  by_kind: { key: string; count: number }[]
  top_agents: { agent_id: number; name: string; count: number }[]
  cards_total: number
  cards_by_status: Record<string, number>
  devices_bound: number
  agents_active: number
  online_sessions: number
  activations_day: number
  active_devices: number
  geo: { province: string; logins: number; ips: number; abroad: boolean }[]
  server_time: number
}

const palette = ['#22d3ee', '#8b5cf6', '#3b82f6', '#fbbf24', '#f87171', '#64748b']
const statusColor: Record<string, string> = {
  unused: '#7f9dc0',
  active: '#34d399',
  expired: '#fbbf24',
  exhausted: '#fb923c',
  banned: '#f87171',
  recycled: '#64748b',
}

const data = ref<Analytics | null>(null)
const days = ref(30)
const err = ref('')
const loading = ref(false)

async function load() {
  loading.value = true
  err.value = ''
  try {
    data.value = await api.get<Analytics>(`/admin/api/analytics?days=${days.value}`)
  } catch (e) {
    err.value = (e as Error).message
  } finally {
    loading.value = false
  }
}

function pick(n: number) {
  days.value = n
  load()
}

// 补齐没有汇总数据的日期，图才连续
const series = computed(() => {
  const byDay = new Map((data.value?.trend ?? []).map((t) => [t.day, t]))
  const out: Trend[] = []
  const today = new Date()
  for (let i = days.value - 1; i >= 0; i--) {
    const d = new Date(today.getFullYear(), today.getMonth(), today.getDate() - i)
    const key = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
    out.push(byDay.get(key) ?? { day: key, logins: 0, activations: 0, issued_cents: 0, unique_devices: 0 })
  }
  return out
})

const labels = computed(() => series.value.map((t) => t.day.slice(5)))
const traffic = computed(() => [
  { name: '登录', color: '#22d3ee', values: series.value.map((t) => t.logins) },
  { name: '激活', color: '#8b5cf6', values: series.value.map((t) => t.activations) },
])
const money = computed(() => [
  { name: '出卡金额', color: '#34d399', values: series.value.map((t) => Math.round(t.issued_cents / 100)) },
])

const periodMoney = computed(() => {
  const cents = series.value.reduce((n, t) => n + t.issued_cents, 0)
  return `${formatYuan(cents)} 元`
})
const periodActivations = computed(() => series.value.reduce((n, t) => n + t.activations, 0))
const periodLogins = computed(() => series.value.reduce((n, t) => n + t.logins, 0))

const kindItems = computed(() =>
  (data.value?.by_kind ?? []).map((k, i) => ({
    label: kindLabels[k.key] ?? k.key,
    value: k.count,
    color: palette[i % palette.length],
  })),
)

const statusItems = computed(() =>
  Object.entries(data.value?.cards_by_status ?? {})
    .filter(([, n]) => n > 0)
    .sort((a, b) => b[1] - a[1])
    .map(([st, n]) => ({ label: statusLabels[st] ?? st, value: n, color: statusColor[st] ?? '#7f9dc0' })),
)

const agentItems = computed(() =>
  (data.value?.top_agents ?? []).map((a) => ({ label: a.name, value: a.count, color: '#8b5cf6' })),
)

const geoItems = computed(() =>
  (data.value?.geo ?? []).filter((g) => !g.abroad && g.province !== '未知'),
)
const geoTop = computed(() =>
  geoItems.value
    .slice(0, 10)
    .map((g) => ({ label: g.province, value: g.logins, hint: `${g.ips} 个 IP`, color: '#22d3ee' })),
)

const stats = computed(() => [
  {
    k: '卡密总数',
    v: data.value?.cards_total ?? '—',
    sub: `在线 ${data.value?.online_sessions ?? 0} · 设备 ${data.value?.devices_bound ?? 0}`,
  },
  { k: `${days.value} 天代理出卡金额`, v: periodMoney.value, sub: '仅代理出的卡计入' },
  { k: `${days.value} 天激活`, v: periodActivations.value, sub: `今日 ${data.value?.activations_day ?? 0} 张` },
  {
    k: `${days.value} 天活跃设备`,
    v: data.value?.active_devices ?? '—',
    sub: `其中已绑定 ${data.value?.devices_bound ?? 0} 台`,
  },
  { k: '活跃代理', v: data.value?.agents_active ?? '—', sub: '平台 + 代理出卡' },
])

const hasTraffic = computed(() => periodLogins.value + periodActivations.value > 0)
const hasMoney = computed(() => series.value.some((t) => t.issued_cents > 0))

onMounted(load)
</script>

<template>
  <div class="dv-page">
    <DvScreen>
      <header class="dv-head">
        <div class="dv-title">
          <i class="dv-mark" aria-hidden="true" />
          <div>
            <h1>数据分析</h1>
            <span class="en">ANALYTICS</span>
          </div>
        </div>
        <div class="dv-meta">
          <span class="dv-stamp">{{ data ? `数据时间 ${formatTs(data.server_time)}` : '加载中…' }}</span>
          <div class="dv-seg" role="group" aria-label="时间范围">
            <button :class="{ on: days === 7 }" @click="pick(7)">7 天</button>
            <button :class="{ on: days === 30 }" @click="pick(30)">30 天</button>
            <button :class="{ on: days === 90 }" @click="pick(90)">90 天</button>
          </div>
          <button class="dv-btn" :disabled="loading" @click="load">
            {{ loading ? '刷新中…' : '刷新' }}
          </button>
        </div>
      </header>

      <div v-if="err" class="dv-alert" role="alert">
        <span class="text">{{ err }}</span>
        <button class="x" aria-label="关闭" @click="err = ''">×</button>
      </div>

      <div class="dv-kpis">
        <DvStat v-for="s in stats" :key="s.k" :label="s.k" :value="s.v" :sub="s.sub" />
      </div>

      <div class="dv-grid12">
        <DvPanel class="dv-span-7" title="登录与激活趋势" :sub="`近 ${days} 天`" :height="350">
          <div v-if="!hasTraffic" class="dv-empty">这段时间还没有登录/激活记录。</div>
          <TrendChart v-else :labels="labels" :series="traffic" :height="260" theme="dark" />
        </DvPanel>

        <DvPanel class="dv-span-5" title="卡类型分布" sub="已发卡密" :height="350">
          <DonutChart v-if="kindItems.length" :items="kindItems" theme="dark" />
          <div v-else class="dv-empty">还没有卡密。</div>
        </DvPanel>

        <DvPanel class="dv-span-7" title="登录来源省份" :sub="`近 ${days} 天`" :height="340">
          <ProvinceMap v-if="geoItems.length" :items="data?.geo ?? []" theme="dark" />
          <div v-else class="dv-empty">这段时间还没有带 IP 的登录记录。</div>
        </DvPanel>

        <DvPanel class="dv-span-5" title="省份排行" sub="TOP 10" :height="340">
          <div class="dv-fill">
            <BarList :items="geoTop" unit=" 次" theme="dark" />
          </div>
        </DvPanel>

        <DvPanel class="dv-span-6" title="代理出卡金额（元）" :sub="`近 ${days} 天`" :height="320">
          <div v-if="!hasMoney" class="dv-empty">这段时间还没有出卡。</div>
          <TrendChart v-else :labels="labels" :series="money" :height="230" theme="dark" />
        </DvPanel>

        <DvPanel class="dv-span-3" title="卡密状态" sub="当前" :height="320">
          <div class="dv-fill">
            <BarList :items="statusItems" unit=" 张" theme="dark" />
          </div>
        </DvPanel>

        <DvPanel class="dv-span-3" title="代理出卡排行" sub="TOP" :height="320">
          <div class="dv-fill">
            <BarList :items="agentItems" unit=" 张" theme="dark" />
          </div>
        </DvPanel>
      </div>
    </DvScreen>
  </div>
</template>
