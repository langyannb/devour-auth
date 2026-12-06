<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api'
import { formatTs, statusLabels } from '../utils'
import DvScreen from '../components/dv/DvScreen.vue'
import DvPanel from '../components/dv/DvPanel.vue'
import DvStat from '../components/dv/DvStat.vue'
import TrendChart from '../components/charts/TrendChart.vue'
import DonutChart from '../components/charts/DonutChart.vue'
import ProvinceMap from '../components/charts/ProvinceMap.vue'

interface Stats {
  cards_total: number
  cards_by_status: Record<string, number>
  devices_bound: number
  agents_active: number
  activations_day: number
  online_sessions: number
  server_time: number
}

interface DailyStat {
  day: string
  activations: number
  logins: number
  unique_devices: number
  issued_cents: number
}

interface Ev { ts: number; kind: string; card_id: number; ip: string }

interface GeoStat { province: string; logins: number; ips: number; abroad: boolean }

const router = useRouter()
const stats = ref<Stats | null>(null)
const trend = ref<DailyStat[]>([])
const events = ref<Ev[]>([])
const geo = ref<GeoStat[]>([])
const err = ref('')
const loading = ref(false)

const kindLabels: Record<string, string> = {
  login: '登录',
  refresh: '刷新',
  consume: '消耗',
  logout: '登出',
  pause: '暂停',
  refresh_reuse: '令牌盗用',
}

const statusColor: Record<string, string> = {
  unused: '#5b84ad',
  active: '#34d399',
  expired: '#fbbf24',
  exhausted: '#fb923c',
  banned: '#f87171',
  recycled: '#64748b',
}

// 服务器时钟：拿一次 server_time 记下偏移，之后本地每秒走。
const skew = ref(0)
const tick = ref(Date.now())
let clockTimer: ReturnType<typeof setInterval> | undefined

const clock = computed(() => {
  if (!stats.value) return '——'
  const d = new Date(tick.value + skew.value)
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
})

async function load() {
  loading.value = true
  err.value = ''
  try {
    const [s, t, e] = await Promise.all([
      api.get<Stats>('/admin/api/stats'),
      api.get<DailyStat[]>('/admin/api/stats/trend?days=14'),
      api.get<{ items: Ev[] }>('/admin/api/events?limit=6'),
    ])
    stats.value = s
    trend.value = t
    events.value = e.items
    skew.value = s.server_time * 1000 - Date.now()
    tick.value = Date.now()
  } catch (e) {
    err.value = (e as Error).message
  } finally {
    loading.value = false
  }
  if (!stats.value) return
  // 省份分布是附加信息，单独取，失败不影响 KPI 与趋势。
  try {
    const a = await api.get<{ geo: GeoStat[] }>('/admin/api/analytics?days=14')
    geo.value = (a.geo ?? []).filter((g) => g.province !== '未知')
  } catch {
    geo.value = []
  }
}

const trendLabels = computed(() => trend.value.map((d) => d.day.slice(5)))

const trendSeries = computed(() => [
  { name: '登录', color: '#22d3ee', values: trend.value.map((d) => d.logins) },
  { name: '激活', color: '#a78bfa', values: trend.value.map((d) => d.activations) },
])

const statusRows = computed(() => {
  const m = stats.value?.cards_by_status ?? {}
  return Object.entries(m)
    .filter(([, n]) => n > 0)
    .sort((a, b) => b[1] - a[1])
    .map(([st, n]) => ({ st, n }))
})

const donutItems = computed(() =>
  statusRows.value.map((r) => ({
    label: statusLabels[r.st] ?? r.st,
    value: r.n,
    color: statusColor[r.st] ?? '#5b84ad',
  })),
)

const kindColor = (k: string) => (k === 'refresh_reuse' ? '#f87171' : k === 'consume' ? '#a78bfa' : '#22d3ee')

// 事件按时间倒序展示；条数 ≤ 可见行数，静态渲染不复制行。
const sortedEvents = computed(() => [...events.value].sort((a, b) => b.ts - a.ts))

const quick = [
  { label: '发卡', desc: '批量生成卡密', to: '/issue' },
  { label: '卡密', desc: '查询与调整', to: '/cards' },
  { label: '代理', desc: '额度与权限', to: '/agents' },
  { label: '价格模板', desc: '出卡价格', to: '/plans' },
  { label: '审计', desc: '哈希链校验', to: '/audit' },
  { label: '安全', desc: '体检与备份', to: '/security' },
]

onMounted(() => {
  load()
  clockTimer = setInterval(() => (tick.value = Date.now()), 1000)
})
onUnmounted(() => clearInterval(clockTimer))
</script>

<template>
  <div class="ov">
    <DvScreen>
      <header class="ov-head">
        <div class="ov-title">
          <i class="mark" aria-hidden="true" />
          <div>
            <h1>运营总览</h1>
            <span class="en">OPERATIONS OVERVIEW</span>
          </div>
        </div>
        <div class="ov-meta">
          <span class="clock">{{ clock }}</span>
          <button class="ov-btn" :disabled="loading" @click="load">
            {{ loading ? '刷新中…' : '刷新数据' }}
          </button>
        </div>
      </header>

      <div v-if="err" class="dv-alert" role="alert">
        <span class="dv-alert-text">{{ err }}</span>
        <button class="dv-alert-x" aria-label="关闭" @click="err = ''">×</button>
      </div>

      <div class="kpis">
        <DvStat label="卡密总数" :value="stats?.cards_total ?? '—'" sub="累计发放" />
        <DvStat label="绑定设备" :value="stats?.devices_bound ?? '—'" sub="唯一设备指纹" />
        <DvStat label="活跃代理" :value="stats?.agents_active ?? '—'" sub="额度可出卡" />
        <DvStat label="今日激活" :value="stats?.activations_day ?? '—'" sub="00:00 起" />
        <DvStat label="在线会话" :value="stats?.online_sessions ?? '—'" sub="当前在线" />
      </div>

      <div class="grid12">
        <DvPanel class="trend" title="登录 / 激活趋势" sub="近 14 天" :height="300">
          <TrendChart
            v-if="trend.length >= 2"
            :labels="trendLabels"
            :series="trendSeries"
            :height="190"
            theme="dark"
          />
          <div v-else class="dv-empty">
            历史数据不足（每天 00:07 汇总一次，明天起才有趋势）。<br />
            今天：登录 {{ trend[0]?.logins ?? 0 }} 次、新增激活 {{ trend[0]?.activations ?? 0 }} 张。
          </div>
        </DvPanel>

        <DvPanel class="donut" title="卡密状态" sub="总量分布" :height="300">
          <DonutChart v-if="donutItems.length" :items="donutItems" theme="dark" />
          <div v-else class="dv-empty">还没有卡密，去「发卡」生成第一批。</div>
        </DvPanel>

        <DvPanel class="map" title="登录来源省份" sub="近 14 天" :height="300">
          <ProvinceMap v-if="geo.length" :items="geo" theme="dark" />
          <div v-else class="dv-empty">近 14 天还没有带 IP 的登录记录。</div>
        </DvPanel>

        <DvPanel class="events" title="最近事件" sub="实时" :height="300">
          <div v-if="sortedEvents.length" class="ev-board">
            <div class="ev-head">
              <span>#</span><span>类型</span><span>卡密</span><span>IP</span><span>时间</span>
            </div>
            <div class="ev-list">
              <div v-for="(e, i) in sortedEvents" :key="`${e.ts}-${i}`" class="ev-row">
                <span class="ev-idx">{{ i + 1 }}</span>
                <span class="ev-kind" :style="{ color: kindColor(e.kind) }">{{ kindLabels[e.kind] ?? e.kind }}</span>
                <span class="ev-card">{{ e.card_id ? `#${e.card_id}` : '—' }}</span>
                <span class="ev-ip">{{ e.ip || '—' }}</span>
                <span class="ev-time">{{ formatTs(e.ts) }}</span>
              </div>
            </div>
          </div>
          <div v-else class="dv-empty">暂无事件。</div>
        </DvPanel>
      </div>

      <div class="ov-foot">
        <nav class="quick" aria-label="快捷入口">
          <button v-for="q in quick" :key="q.to" class="dv-chip" @click="router.push(q.to)">
            <b>{{ q.label }}</b>
            <span>{{ q.desc }}</span>
          </button>
        </nav>
        <span class="stamp">数据时间 {{ stats ? formatTs(stats.server_time) : '——' }}</span>
      </div>
    </DvScreen>
  </div>
</template>

<style scoped>
/* 铺满内容区：抵消 PortalShell 的 20/24/40 内边距，同时适配移动端外壳。 */
.ov {
  margin: -20px -24px -40px;
}

.ov-head {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 14px;
  flex-wrap: wrap;
  padding-bottom: 8px;
  border-bottom: 1px solid rgba(34, 211, 238, 0.16);
}
.ov-title {
  display: flex;
  align-items: center;
  gap: 10px;
}
.mark {
  width: 10px;
  height: 10px;
  background: var(--dv-cyan);
  transform: rotate(45deg);
  box-shadow: 0 0 12px var(--dv-cyan);
  animation: dv-flicker 2.6s ease-in-out infinite;
}
.ov-title h1 {
  margin: 0;
  font-size: 18px;
  font-weight: 700;
  letter-spacing: 0.12em;
  color: var(--dv-text);
}
.en {
  display: block;
  margin-top: 3px;
  font-family: var(--dv-mono);
  font-size: 9px;
  letter-spacing: 0.34em;
  color: var(--dv-dim);
}
.ov-meta {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-left: auto;
}
.clock {
  font-family: var(--dv-mono);
  font-size: 18px;
  color: #dff6ff;
  font-variant-numeric: tabular-nums;
  text-shadow: 0 0 14px rgba(34, 211, 238, 0.45);
}
.ov-btn {
  border: 1px solid rgba(34, 211, 238, 0.45);
  background: rgba(34, 211, 238, 0.08);
  color: var(--dv-cyan);
  font-size: 12px;
  letter-spacing: 0.06em;
  padding: 6px 14px;
  border-radius: 3px;
  cursor: pointer;
  transition: background 0.2s ease, box-shadow 0.2s ease;
  font-family: inherit;
}
.ov-btn:hover:not(:disabled) {
  background: rgba(34, 211, 238, 0.16);
  box-shadow: 0 0 16px -4px rgba(34, 211, 238, 0.8);
}
.ov-btn:disabled { opacity: 0.55; cursor: default; }

.dv-alert {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 14px;
  border: 1px solid rgba(248, 113, 113, 0.45);
  background: rgba(248, 113, 113, 0.08);
  border-radius: 3px;
  color: #fecaca;
  font-size: 13px;
}
.dv-alert-text { flex: 1; }
.dv-alert-x {
  border: none;
  background: none;
  color: #fecaca;
  font-size: 18px;
  line-height: 1;
  cursor: pointer;
}

.kpis {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  align-items: stretch;
  grid-auto-rows: minmax(96px, auto);
  gap: 14px;
}
/* 收紧 KPI：行高 96，数字上限 30px，副标题贴底。 */
.kpis :deep(.dv-stat) { padding: 10px 16px 9px; }
.kpis :deep(.dv-stat .label) { margin-bottom: 4px; }
.kpis :deep(.dv-stat .value) { font-size: clamp(24px, 1.9vw, 30px); }
.kpis :deep(.dv-stat .foot) {
  margin-top: auto;
  padding-top: 5px;
  min-height: 12px;
}

.grid12 {
  display: grid;
  grid-template-columns: repeat(12, minmax(0, 1fr));
  gap: 14px;
}
/* 右列 = 环形 + 省份；左列 = 趋势 + 事件，上下两行对齐。 */
.trend { grid-column: 1 / span 7; grid-row: 1; }
.donut { grid-column: 8 / span 5; grid-row: 1; }
.events { grid-column: 1 / span 7; grid-row: 2; }
.map { grid-column: 8 / span 5; grid-row: 2; }

.dv-empty {
  color: var(--dv-dim);
  font-size: 13px;
  line-height: 1.8;
  padding: 10px 2px;
}

/* 静态事件榜：6 行等高铺满，不依赖 dv-scroll-board 的复制轮播。 */
.ev-board {
  display: flex;
  flex-direction: column;
  height: 100%;
  font-size: 12px;
}
.ev-head,
.ev-row {
  display: grid;
  grid-template-columns: 26px 68px 64px minmax(0, 1fr) 96px;
  align-items: center;
  gap: 6px;
  padding: 0 8px;
}
.ev-head {
  flex: 0 0 32px;
  color: var(--dv-dim);
  letter-spacing: 0.08em;
  background: rgba(34, 211, 238, 0.08);
  border-bottom: 1px solid rgba(34, 211, 238, 0.16);
}
.ev-list {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.ev-row {
  flex: 1;
  min-height: 0;
  color: #cfe7ff;
  border-bottom: 1px solid rgba(34, 211, 238, 0.06);
}
.ev-row:nth-child(odd) { background: rgba(13, 30, 52, 0.55); }
.ev-row:nth-child(even) { background: rgba(8, 18, 34, 0.55); }
.ev-row:last-child { border-bottom: none; }
.ev-idx {
  font-family: var(--dv-mono);
  font-size: 10px;
  color: var(--dv-dim);
  text-align: center;
}
.ev-kind { font-size: 11px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ev-card,
.ev-time {
  font-family: var(--dv-mono);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.ev-ip {
  color: #9fc0e2;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ev-time { color: #7f9dc0; text-align: right; }

.ov-foot {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
  padding-top: 2px;
}
.quick {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.dv-chip {
  display: flex;
  flex-direction: column;
  gap: 2px;
  text-align: left;
  padding: 6px 12px;
  border: 1px solid var(--dv-line);
  border-radius: 3px;
  background: rgba(13, 30, 52, 0.6);
  color: var(--dv-text);
  cursor: pointer;
  font-family: inherit;
  transition: border-color 0.2s ease, box-shadow 0.2s ease;
}
.dv-chip:hover {
  border-color: rgba(34, 211, 238, 0.65);
  box-shadow: 0 0 16px -6px rgba(34, 211, 238, 0.9);
}
.dv-chip b { font-size: 12px; font-weight: 600; }
.dv-chip span { font-size: 10px; color: var(--dv-dim); }
.stamp {
  margin-left: auto;
  font-family: var(--dv-mono);
  font-size: 11px;
  color: var(--dv-dim);
}

@media (max-width: 1100px) {
  .kpis { grid-template-columns: repeat(3, minmax(0, 1fr)); }
}
@media (max-width: 1000px) {
  .trend, .donut, .events, .map { grid-column: 1 / -1; grid-row: auto; }
}
@media (max-width: 900px) {
  .ov { margin: -12px; }
  .clock { font-size: 15px; }
  .stamp { margin-left: 0; }
}
@media (max-width: 640px) {
  .kpis { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; }
  .ov-title h1 { font-size: 17px; }
  .ev-head,
  .ev-row { grid-template-columns: 22px 62px minmax(0, 1fr) 84px; gap: 5px; padding: 0 6px; }
  .ev-head span:nth-child(3),
  .ev-card { display: none; }
}
</style>
