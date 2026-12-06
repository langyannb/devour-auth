<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import DvScreen from '../components/dv/DvScreen.vue'
import DvPanel from '../components/dv/DvPanel.vue'
import DvStat from '../components/dv/DvStat.vue'
import DonutChart from '../components/charts/DonutChart.vue'
import { api } from '../api'
import { formatTs, formatYuan } from '../utils'

interface Ledger { id: number; agent_id: number; kind: string; amount_cents: number; ref: string; created_at: number }
interface Bill { id: number; agent_id: number; month: string; amount_cents: number; status: string; settled_at: number | null }
interface Batch { id: number; policy_id: number; agent_id: number | null; qty: number; created_by: number; created_at: number }

const ledger = ref<Ledger[]>([])
const bills = ref<Bill[]>([])
const batches = ref<Batch[]>([])
const err = ref('')
const notice = ref('')
const loading = ref(false)

async function load() {
  loading.value = true
  err.value = ''
  try {
    const [l, b, bt] = await Promise.all([
      api.get<{ items: Ledger[] }>('/admin/api/finance/ledger?limit=100'),
      api.get<Bill[]>('/admin/api/finance/bills'),
      api.get<Batch[]>('/admin/api/batches'),
    ])
    ledger.value = l.items
    bills.value = b
    batches.value = bt
  } catch (e) { err.value = (e as Error).message } finally { loading.value = false }
}

async function settle(b: Bill) {
  notice.value = ''
  try {
    await api.post(`/admin/api/bills/${b.id}/settle`)
    notice.value = `账单 ${b.month} 已标记结算`
    await load()
  } catch (e) { err.value = (e as Error).message }
}

const kindLabel: Record<string, string> = { issue: '出卡', rebate: '返点', topup: '加额度', adjust: '调整' }
const kindBadge: Record<string, string> = { issue: 'mute', rebate: 'ok', topup: 'info', adjust: 'warn' }
const kindColor: Record<string, string> = { issue: '#22d3ee', rebate: '#34d399', topup: '#3b82f6', adjust: '#fbbf24' }

const sum = (rows: { amount_cents: number }[]) => rows.reduce((n, r) => n + r.amount_cents, 0)
const billTotal = computed(() => sum(bills.value))
const billOpen = computed(() => sum(bills.value.filter((b) => b.status !== 'settled')))
const billSettled = computed(() => sum(bills.value.filter((b) => b.status === 'settled')))
const batchQty = computed(() => batches.value.reduce((n, b) => n + b.qty, 0))

const kindItems = computed(() => {
  const acc = new Map<string, number>()
  for (const l of ledger.value) acc.set(l.kind, (acc.get(l.kind) ?? 0) + 1)
  return [...acc.entries()]
    .sort((a, b) => b[1] - a[1])
    .map(([k, n]) => ({ label: kindLabel[k] ?? k, color: kindColor[k] ?? '#7f9dc0', value: n }))
})

// 高度跟着行数走：没有数据就收成一条空状态，别留一大片黑。
function tableHeight(rows: number, max = 380) {
  return rows ? Math.max(160, Math.min(max, 88 + rows * 38)) : 200
}
const billsHeight = computed(() => tableHeight(bills.value.length))
const batchHeight = computed(() => tableHeight(batches.value.length, 340))
const ledgerHeight = computed(() => (ledger.value.length ? 400 : 200))

onMounted(load)
</script>

<template>
  <div class="dv-page">
    <DvScreen>
      <header class="dv-head">
        <div class="dv-title">
          <i class="dv-mark" aria-hidden="true" />
          <div>
            <h1>财务</h1>
            <span class="en">FINANCE</span>
          </div>
        </div>
        <div class="dv-meta">
          <span class="dv-stamp">流水 {{ ledger.length }} 条 · 账单 {{ bills.length }} 张</span>
          <button class="dv-btn" :disabled="loading" @click="load">
            {{ loading ? '刷新中…' : '刷新' }}
          </button>
        </div>
      </header>

      <div v-if="err" class="dv-alert" role="alert">
        <span class="text">{{ err }}</span>
        <button class="x" aria-label="关闭" @click="err = ''">×</button>
      </div>
      <div v-if="notice" class="dv-alert ok" role="status">
        <span class="text">{{ notice }}</span>
        <button class="x" aria-label="关闭" @click="notice = ''">×</button>
      </div>

      <div class="dv-kpis">
        <DvStat label="账单总额" :value="`${formatYuan(billTotal)} 元`" sub="全部代理账单" />
        <DvStat label="待结算" :value="`${formatYuan(billOpen)} 元`" :sub="`${bills.filter((b) => b.status !== 'settled').length} 张`" />
        <DvStat label="已结算" :value="`${formatYuan(billSettled)} 元`" :sub="`${bills.filter((b) => b.status === 'settled').length} 张`" />
        <DvStat label="发卡张数" :value="batchQty" :sub="`${batches.length} 个批次`" />
        <DvStat label="资金流水" :value="ledger.length" sub="最近 100 条" />
      </div>

      <div class="dv-grid12">
        <DvPanel class="dv-span-12" title="代理账单" sub="按月份结算" :height="billsHeight">
          <div v-if="!bills.length" class="dv-fill center">
            <span class="dv-empty">暂无账单。</span>
          </div>
          <div v-else class="dv-fill">
            <table class="dv-table">
              <thead>
                <tr>
                  <th>月份</th>
                  <th class="num">代理</th>
                  <th class="num">金额（元）</th>
                  <th>状态</th>
                  <th>结算时间</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="b in bills" :key="b.id">
                  <td class="num">{{ b.month }}</td>
                  <td class="num dim">#{{ b.agent_id }}</td>
                  <td class="num">{{ formatYuan(b.amount_cents) }}</td>
                  <td>
                    <span class="dv-badge" :class="b.status === 'settled' ? 'ok' : 'warn'">
                      {{ b.status === 'settled' ? '已结算' : '待结算' }}
                    </span>
                  </td>
                  <td class="num dim">{{ b.settled_at ? formatTs(b.settled_at) : '—' }}</td>
                  <td>
                    <button v-if="b.status === 'open'" class="dv-xbtn" @click="settle(b)">标记结算</button>
                    <span v-else class="dim">—</span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </DvPanel>

        <DvPanel class="dv-span-7" title="资金流水" sub="最近 100 条" :height="ledgerHeight">
          <div v-if="!ledger.length" class="dv-fill center">
            <span class="dv-empty">暂无流水记录。</span>
          </div>
          <div v-else class="dv-fill">
            <table class="dv-table">
              <thead>
                <tr>
                  <th>时间</th>
                  <th class="num">代理</th>
                  <th>类型</th>
                  <th class="num">金额（元）</th>
                  <th>关联</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="l in ledger" :key="l.id">
                  <td class="num dim">{{ formatTs(l.created_at) }}</td>
                  <td class="num dim">#{{ l.agent_id }}</td>
                  <td>
                    <span class="dv-badge" :class="kindBadge[l.kind] ?? 'mute'">{{ kindLabel[l.kind] ?? l.kind }}</span>
                  </td>
                  <td :class="['num', l.amount_cents >= 0 ? 'in' : 'out']">{{ formatYuan(l.amount_cents) }}</td>
                  <td class="dim">{{ l.ref || '—' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </DvPanel>

        <DvPanel class="dv-span-5" title="资金流水构成" sub="最近 100 条" :height="ledgerHeight">
          <DonutChart v-if="kindItems.length" :items="kindItems" theme="dark" />
          <div v-else class="dv-empty">暂无流水记录。</div>
        </DvPanel>

        <DvPanel class="dv-span-12" title="发卡批次" sub="最近批次" :height="batchHeight">
          <div v-if="!batches.length" class="dv-fill center">
            <span class="dv-empty">暂无批次。</span>
          </div>
          <div v-else class="dv-fill">
            <table class="dv-table">
              <thead>
                <tr>
                  <th class="num">批次</th>
                  <th class="num">卡类型</th>
                  <th class="num">数量</th>
                  <th>来源</th>
                  <th>创建</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="b in batches" :key="b.id">
                  <td class="num">#{{ b.id }}</td>
                  <td class="num dim">{{ b.policy_id }}</td>
                  <td class="num">{{ b.qty }}</td>
                  <td class="nowrap dim">{{ b.agent_id ? `代理${b.agent_id}` : '平台' }}</td>
                  <td class="num dim">{{ formatTs(b.created_at) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </DvPanel>
      </div>
    </DvScreen>
  </div>
</template>
