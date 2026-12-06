<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { agentApi } from '../../api'
import { formatTs, formatYuan, kindLabels, statusLabels } from '../../utils'
import DvScreen from '../../components/dv/DvScreen.vue'
import DvPanel from '../../components/dv/DvPanel.vue'
import DvStat from '../../components/dv/DvStat.vue'
import DonutChart from '../../components/charts/DonutChart.vue'
import TrendChart from '../../components/charts/TrendChart.vue'

interface Point { day: string; issued: number; activated: number }
interface Analytics {
  days: number
  trend: Point[]
  by_kind: { key: string; count: number }[]
  by_status: { key: string; count: number }[]
  active_devices: number
  quota_cents: number
  level: number
  server_time: number
}

const palette = ['#22d3ee', '#8b5cf6', '#3b82f6', '#fbbf24', '#f87171', '#7f9dc0']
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

// 代理名 / 等级来自登录时写入的会话标记，不额外发请求。
const whoRaw = sessionStorage.getItem('devour_agent_name') ?? ''
const who = whoRaw.split(' · ')[0]
const whoLevel = whoRaw.match(/ · L(\d+)/)?.[1] ?? ''

async function load() {
  loading.value = true
  err.value = ''
  try {
    data.value = await agentApi.get<Analytics>(`/agent/api/analytics?days=${days.value}`)
  } catch (e) {
    err.value = (e as Error).message
  } finally {
    loading.value = false
  }
}

function pick(n: number) {
  if (days.value === n) return
  days.value = n
  load()
}

const series = computed(() => {
  const byDay = new Map((data.value?.trend ?? []).map((t) => [t.day, t]))
  const out: Point[] = []
  const today = new Date()
  for (let i = days.value - 1; i >= 0; i--) {
    const d = new Date(today.getFullYear(), today.getMonth(), today.getDate() - i)
    const key = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
    out.push(byDay.get(key) ?? { day: key, issued: 0, activated: 0 })
  }
  return out
})

const labels = computed(() => series.value.map((t) => t.day.slice(5)))
const trendSeries = computed(() => [
  { name: '出卡', color: '#22d3ee', values: series.value.map((t) => t.issued) },
  { name: '激活', color: '#8b5cf6', values: series.value.map((t) => t.activated) },
])

const totalIssued = computed(() => series.value.reduce((n, t) => n + t.issued, 0))
const totalActivated = computed(() => series.value.reduce((n, t) => n + t.activated, 0))
const cardsTotal = computed(() => (data.value?.by_status ?? []).reduce((n, s) => n + s.count, 0))

const kindItems = computed(() =>
  (data.value?.by_kind ?? []).map((k, i) => ({
    label: kindLabels[k.key] ?? k.key,
    value: k.count,
    color: palette[i % palette.length],
  })),
)
const statusItems = computed(() =>
  (data.value?.by_status ?? []).map((s) => ({
    label: statusLabels[s.key] ?? s.key,
    value: s.count,
    color: statusColor[s.key] ?? '#7f9dc0',
  })),
)

const quotaText = computed(() => {
  const q = data.value?.quota_cents
  if (q === undefined) return '—'
  return q < 0 ? '不限' : formatYuan(q)
})

const stats = computed(() => [
  { label: '可用余额', value: quotaText.value, sub: '元 · 出卡从这里扣' },
  { label: `${days.value} 天出卡`, value: totalIssued.value, sub: '张（含下级）' },
  { label: `${days.value} 天激活`, value: totalActivated.value, sub: '张' },
  { label: '卡密总数', value: cardsTotal.value, sub: '你与下级的全部卡' },
  { label: `${days.value} 天活跃设备`, value: data.value?.active_devices ?? '—', sub: '登录过的设备' },
])

onMounted(load)
</script>

<template>
  <div class="dv-page">
    <DvScreen>
      <header class="dv-head">
        <div class="dv-title">
          <i class="dv-mark" aria-hidden="true" />
          <div>
            <h1>代理数据</h1>
            <span class="en">AGENT ANALYTICS</span>
          </div>
        </div>
        <div class="dv-meta">
          <span v-if="who" class="dv-badge mute">{{ who }}<template v-if="whoLevel"> L{{ whoLevel }}</template></span>
          <span class="dv-stamp">{{ data ? `数据时间 ${formatTs(data.server_time)}` : '加载中…' }}</span>
          <div class="dv-seg" role="group" aria-label="统计区间">
            <button
              v-for="n in [7, 30, 90]"
              :key="n"
              :class="{ on: days === n }"
              :aria-pressed="days === n"
              @click="pick(n)"
            >
              {{ n }} 天
            </button>
          </div>
          <button class="dv-btn" :disabled="loading" @click="load">
            {{ loading ? '刷新中…' : '刷新数据' }}
          </button>
        </div>
      </header>

      <div v-if="err" class="dv-alert" role="alert">
        <span class="text">{{ err }}</span>
        <button class="x" aria-label="关闭" @click="err = ''">×</button>
      </div>

      <div class="dv-kpis">
        <DvStat
          v-for="s in stats"
          :key="s.label"
          :label="s.label"
          :value="s.value"
          :sub="s.sub"
        />
      </div>

      <div class="dv-grid12">
        <DvPanel class="dv-span-8" title="出卡与激活" sub="按天" :height="300">
          <TrendChart
            v-if="totalIssued + totalActivated > 0"
            :labels="labels"
            :series="trendSeries"
            :height="190"
            theme="dark"
          />
          <div v-else class="dv-empty">这段时间还没有出卡记录。</div>
        </DvPanel>

        <DvPanel class="dv-span-4" title="卡类型分布" sub="我 + 下级" :height="300">
          <DonutChart v-if="kindItems.length" :items="kindItems" theme="dark" />
          <div v-else class="dv-empty">还没有卡密，去「出卡」生成第一批。</div>
        </DvPanel>

        <DvPanel class="dv-span-12" title="卡密状态" sub="全量" :height="300">
          <DonutChart v-if="statusItems.length" :items="statusItems" theme="dark" />
          <div v-else class="dv-empty">还没有卡密，去「出卡」生成第一批。</div>
        </DvPanel>
      </div>
    </DvScreen>
  </div>
</template>

<style scoped>
/* 1080p 一屏：标题 44、KPI 96、面板 300、行距 14（对齐 admin 概览的压缩尺寸）。 */
.dv-head {
  padding-bottom: 8px;
}
.dv-title h1 {
  font-size: 18px;
  letter-spacing: 0.12em;
}
.dv-page :deep(.dv-inner) {
  gap: 14px;
}
.dv-grid12 {
  gap: 14px;
}
.dv-kpis {
  align-items: stretch;
  grid-auto-rows: minmax(96px, auto);
  gap: 14px;
}
.dv-kpis :deep(.dv-stat) {
  min-height: 96px;
  padding: 10px 16px 9px;
}
.dv-kpis :deep(.dv-stat .label) {
  margin-bottom: 4px;
}
.dv-kpis :deep(.dv-stat .value) {
  font-size: clamp(24px, 1.9vw, 30px);
}
.dv-kpis :deep(.dv-stat .foot) {
  margin-top: auto;
  padding-top: 5px;
  min-height: 12px;
}
</style>
