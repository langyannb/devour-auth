<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { agentApi } from '../../api'
import { formatTs, formatYuan, statusLabels } from '../../utils'
import DvScreen from '../../components/dv/DvScreen.vue'
import DvPanel from '../../components/dv/DvPanel.vue'
import DvStat from '../../components/dv/DvStat.vue'
import TrendChart from '../../components/charts/TrendChart.vue'
import DonutChart from '../../components/charts/DonutChart.vue'

interface Summary {
  name: string
  level: number
  discount_bp: number
  rebate_bp: number
  quota_cents: number
  month_used_cents: number
  cards: number
  online: number
  subagents: number
  server_time: number
}

interface Notice { id: number; kind: string; title: string; body: string }

interface TrendPoint { day: string; issued: number; activated: number }
interface Analytics {
  trend: TrendPoint[]
  by_status: { key: string; count: number }[]
}

const data = ref<Summary | null>(null)
const notices = ref<Notice[]>([])
const trend = ref<TrendPoint[]>([])
const byStatus = ref<{ key: string; count: number }[]>([])
const err = ref('')
const loading = ref(false)

// 公告面板按条数自适应，空态只留 200，最多 320，超出面板内滚动。
const noticesHeight = computed(() =>
  notices.value.length ? Math.min(320, Math.max(200, 118 + notices.value.length * 72)) : 200,
)

const statusColor: Record<string, string> = {
  unused: '#7f9dc0',
  active: '#34d399',
  expired: '#fbbf24',
  exhausted: '#fb923c',
  banned: '#f87171',
  recycled: '#64748b',
}

const quotaText = (v?: number) => {
  if (v === undefined) return '—'
  return v < 0 ? '不限' : formatYuan(v)
}

const donutItems = computed(() =>
  byStatus.value
    .filter((s) => s.count > 0)
    .map((s) => ({
      label: statusLabels[s.key] ?? s.key,
      value: s.count,
      color: statusColor[s.key] ?? '#7f9dc0',
    })),
)

const trendLabels = computed(() => trend.value.map((t) => t.day.slice(5)))
const trendSeries = computed(() => [
  { name: '出卡', color: '#22d3ee', values: trend.value.map((t) => t.issued) },
  { name: '激活', color: '#8b5cf6', values: trend.value.map((t) => t.activated) },
])
const trendTotal = computed(() => trend.value.reduce((n, t) => n + t.issued + t.activated, 0))

const noticeKind: Record<string, string> = { immediate: 'err', popup: 'warn' }
const noticeLabel: Record<string, string> = { immediate: '重要', popup: '弹窗' }

const stamp = computed(() => (data.value ? `数据时间 ${formatTs(data.value.server_time)}` : '——'))

async function load() {
  loading.value = true
  err.value = ''
  try {
    const [s, n] = await Promise.all([
      agentApi.get<Summary>('/agent/api/summary'),
      agentApi.get<Notice[]>('/agent/api/notices'),
    ])
    data.value = s
    notices.value = n
  } catch (e) {
    err.value = (e as Error).message
  } finally {
    loading.value = false
  }
  // 图表复用数据页的同一个只读接口；失败只影响图表，不影响上面的 KPI。
  try {
    const a = await agentApi.get<Analytics>('/agent/api/analytics?days=30')
    trend.value = a.trend
    byStatus.value = a.by_status
  } catch {
    trend.value = []
    byStatus.value = []
  }
}

onMounted(load)
</script>

<template>
  <div class="dv-page">
    <DvScreen>
      <header class="dv-head">
        <div class="dv-title">
          <i class="dv-mark" aria-hidden="true" />
          <div>
            <h1>
              {{ data?.name ?? '代理看板' }}
              <span v-if="data" class="dv-badge info">L{{ data.level }}</span>
            </h1>
            <span class="en">AGENT DASHBOARD</span>
          </div>
        </div>
        <div class="dv-meta">
          <span v-if="data" class="dv-badge mute">返点 {{ (data.rebate_bp / 100).toFixed(1) }}%</span>
          <span v-if="data" class="dv-badge mute">下级 {{ data.subagents }}</span>
          <span class="dv-stamp">{{ stamp }}</span>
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
        <DvStat label="可用额度" :value="quotaText(data?.quota_cents)" sub="元 · 0 = 不能出卡" />
        <DvStat
          label="本月已用"
          :value="data ? formatYuan(data.month_used_cents) : '—'"
          sub="元 · 月初起累计"
        />
        <DvStat label="我的卡密" :value="data?.cards ?? '—'" sub="我 + 下级的全部卡" />
        <DvStat label="下级代理" :value="data?.subagents ?? '—'" sub="可直接管理" />
        <DvStat label="在线" :value="data?.online ?? '—'" sub="当前在线会话" />
      </div>

      <div class="dv-grid12">
        <DvPanel class="dv-span-7" title="出卡 / 激活趋势" sub="近 30 天" :height="300">
          <TrendChart
            v-if="trendTotal > 0"
            :labels="trendLabels"
            :series="trendSeries"
            :height="190"
            theme="dark"
          />
          <div v-else class="dv-empty">近 30 天还没有出卡或激活记录。</div>
        </DvPanel>

        <DvPanel class="dv-span-5" title="卡密状态" sub="我 + 下级" :height="300">
          <DonutChart v-if="donutItems.length" :items="donutItems" theme="dark" />
          <div v-else class="dv-empty">还没有卡密，去「出卡」生成第一批。</div>
        </DvPanel>

        <DvPanel
          class="dv-span-12"
          title="公告"
          :sub="notices.length ? `共 ${notices.length} 条` : ''"
          :height="noticesHeight"
        >
          <div v-if="notices.length" class="dv-fill nt-list">
            <div v-for="n in notices" :key="n.id" class="dv-item">
              <div class="dv-item-head">
                <span class="dv-badge" :class="noticeKind[n.kind] ?? 'info'">
                  {{ noticeLabel[n.kind] ?? '公告' }}
                </span>
                <span class="dv-item-title">{{ n.title }}</span>
              </div>
              <p class="dv-item-body">{{ n.body }}</p>
            </div>
          </div>
          <div v-else class="dv-empty">暂无公告。</div>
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

/* 公告列表在面板内滚动，条目间距沿用共享皮肤。 */
.nt-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
</style>
