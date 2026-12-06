<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { agentApi } from '../../api'
import { formatTs, formatYuan } from '../../utils'
import DvScreen from '../../components/dv/DvScreen.vue'
import DvPanel from '../../components/dv/DvPanel.vue'
import DvStat from '../../components/dv/DvStat.vue'

interface Bill {
  id: number
  month: string
  amount_cents: number
  status: string
  settled_at: number | null
}

interface Ledger {
  id: number
  kind: string
  amount_cents: number
  ref: string
  created_at: number
}

const bills = ref<Bill[]>([])
const ledger = ref<Ledger[]>([])
const ledgerTotal = ref(0)
const err = ref('')
const loading = ref(false)

// 代理名 / 等级来自登录时写入的会话标记，不额外发请求。
const whoRaw = sessionStorage.getItem('devour_agent_name') ?? ''
const who = whoRaw.split(' · ')[0]
const whoLevel = whoRaw.match(/ · L(\d+)/)?.[1] ?? ''

const kindLabels: Record<string, string> = {
  issue: '出卡',
  rebate: '返点',
  adjust: '调整',
}

const unpaidCents = computed(() =>
  bills.value.filter((b) => b.status !== 'settled').reduce((n, b) => n + b.amount_cents, 0),
)
const settledCents = computed(() =>
  bills.value.filter((b) => b.status === 'settled').reduce((n, b) => n + b.amount_cents, 0),
)
const billsHeight = computed(() => Math.min(240, Math.max(200, 96 + bills.value.length * 38)))

const stamp = computed(() =>
  ledger.value.length ? `数据时间 ${formatTs(ledger.value[0].created_at)}` : '——',
)

// 金额带符号：正数是出卡成本，负数是返点抵扣。
function money(cents: number) {
  return `${cents > 0 ? '+' : ''}${formatYuan(cents)}`
}

function exportCSV() {
  window.open('/agent/api/ledger/export', '_blank')
}

async function load() {
  loading.value = true
  err.value = ''
  try {
    const [b, l] = await Promise.all([
      agentApi.get<Bill[]>('/agent/api/bills'),
      agentApi.get<{ items: Ledger[]; total: number }>('/agent/api/ledger?limit=100'),
    ])
    bills.value = b
    ledger.value = l.items
    ledgerTotal.value = l.total
  } catch (e) {
    err.value = (e as Error).message
  } finally {
    loading.value = false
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
            <h1>账单与流水</h1>
            <span class="en">BILLING &amp; LEDGER</span>
          </div>
        </div>
        <div class="dv-meta">
          <span v-if="who" class="dv-badge mute">{{ who }}<template v-if="whoLevel"> L{{ whoLevel }}</template></span>
          <span class="dv-stamp">{{ stamp }}</span>
          <button class="dv-btn" @click="exportCSV">导出 CSV</button>
          <button class="dv-btn" :disabled="loading" @click="load">
            {{ loading ? '刷新中…' : '刷新数据' }}
          </button>
        </div>
      </header>

      <div v-if="err" class="dv-alert" role="alert">
        <span class="text">{{ err }}</span>
        <button class="x" aria-label="关闭" @click="err = ''">×</button>
      </div>

      <div class="dv-kpis kpi4">
        <DvStat label="待结算" :value="formatYuan(unpaidCents)" sub="元 · 未结算账单合计" />
        <DvStat label="已结算" :value="formatYuan(settledCents)" sub="元 · 历史账单合计" />
        <DvStat label="账单期数" :value="bills.length" sub="月度账单条数" />
        <DvStat label="流水笔数" :value="ledgerTotal" sub="下方展示最近 100 条" />
      </div>

      <div class="dv-grid12">
        <DvPanel class="dv-span-12" title="月度账单" sub="按结算状态" :height="billsHeight">
          <div v-if="!bills.length" class="dv-fill state">
            <span class="dv-empty">{{ loading ? '加载中…' : '暂无账单。' }}</span>
          </div>
          <div v-else class="dv-fill">
            <table class="dv-table tbl">
              <thead>
                <tr>
                  <th>月份</th>
                  <th class="num">金额（元）</th>
                  <th>状态</th>
                  <th>结算时间</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="b in bills" :key="b.id">
                  <td>{{ b.month }}</td>
                  <td class="num">{{ formatYuan(b.amount_cents) }}</td>
                  <td>
                    <span class="dv-badge" :class="b.status === 'settled' ? 'ok' : 'warn'">
                      {{ b.status === 'settled' ? '已结算' : '待结算' }}
                    </span>
                  </td>
                  <td>{{ b.settled_at ? formatTs(b.settled_at) : '—' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </DvPanel>

        <DvPanel class="dv-span-12" title="流水明细" :sub="`共 ${ledgerTotal} 条`" :height="430">
          <div v-if="!ledger.length" class="dv-fill state">
            <span class="dv-empty">{{ loading ? '加载中…' : '暂无流水。' }}</span>
          </div>
          <div v-else class="dv-fill">
            <table class="dv-table tbl">
              <thead>
                <tr>
                  <th>时间</th>
                  <th>类型</th>
                  <th class="num">金额（元）</th>
                  <th>关联</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="l in ledger" :key="l.id">
                  <td>{{ formatTs(l.created_at) }}</td>
                  <td>{{ kindLabels[l.kind] ?? l.kind }}</td>
                  <td class="num" :class="l.amount_cents < 0 ? 'debit' : 'credit'">
                    {{ money(l.amount_cents) }}
                  </td>
                  <td class="ref" :title="l.ref">{{ l.ref }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </DvPanel>
      </div>
    </DvScreen>
  </div>
</template>

<style scoped>
/* 1080p 一屏：标题 44、KPI 96、面板 300/430、行距 14（对齐 admin 概览的压缩尺寸）。 */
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

/* 4 个 KPI：覆盖共享皮肤的 5 列；双类名压过 .dv-kpis 的媒体查询。 */
.kpi4 {
  grid-template-columns: repeat(4, minmax(0, 1fr));
}

/* 空状态在面板里垂直居中。 */
.state {
  display: grid;
  place-items: center;
}

/* 表格压到 ~35px 行高，一屏 10 行以上；横向滚动不撑破面板。 */
.tbl {
  min-width: 520px;
}
.tbl th,
.tbl td {
  padding: 7px 10px;
}
.tbl td {
  white-space: nowrap;
}
.tbl .ref {
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
  color: var(--dv-dim);
}

/* 入账（+）青绿，出账（-）暗红。 */
.credit {
  color: #2dd4bf;
}
.debit {
  color: #c2546b;
}

@media (max-width: 1100px) {
  .kpi4 {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
@media (max-width: 640px) {
  .kpi4 {
    gap: 10px;
  }
}
</style>
