<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { api } from '../api'
import { formatTs } from '../utils'
import DvScreen from '../components/dv/DvScreen.vue'
import DvPanel from '../components/dv/DvPanel.vue'
import DvStat from '../components/dv/DvStat.vue'

interface Release {
  id: number
  version: string
  info: string
  url: string
  must: number
  rollout_bp: number
  active: number
  created_at: number
}
interface Notice {
  id: number
  kind: string
  title: string
  body: string
  active: number
  created_at: number
}

const route = useRoute()
// ?tab=notices 可直接打开某一页，方便分享链接
const tab = ref(typeof route.query.tab === 'string' ? route.query.tab : 'policy')
const tabs = [
  { key: 'policy', label: '卡密与解绑', en: 'POLICY' },
  { key: 'notices', label: '公告', en: 'NOTICES' },
  { key: 'releases', label: '版本', en: 'RELEASES' },
  { key: 'flags', label: '远程变量', en: 'FLAGS' },
]

const err = ref('')
const ok = ref('')
const busy = ref(false)

// ---------- 卡密验证 / 解绑策略（原设置页） ----------
interface Policy {
  card_mode: 'paid' | 'free'
  unbind_free: number | null
  unbind_cooldown_days: number | null
  unbind_mode: 'reject' | 'charge'
  unbind_cost_hours: number | null
  verify_device: boolean
  verify_ip: boolean
}
const policy = ref<Policy>({
  card_mode: 'paid',
  unbind_free: 0,
  unbind_cooldown_days: 0,
  unbind_mode: 'reject',
  unbind_cost_hours: 0,
  verify_device: true,
  verify_ip: false,
})
const policyBase = ref<Record<string, string>>({})
const policyLoaded = ref(false)

function num(v: string | undefined): number {
  const n = Number.parseInt(v ?? '0', 10)
  return Number.isFinite(n) && n > 0 ? n : 0
}

function policyValues(): Record<string, string> {
  const p = policy.value
  const int = (v: number | null) => String(Math.max(0, Math.floor(v ?? 0)))
  return {
    card_mode: p.card_mode === 'free' ? 'free' : 'paid',
    unbind_free: int(p.unbind_free),
    unbind_cooldown_days: int(p.unbind_cooldown_days),
    unbind_mode: p.unbind_mode === 'charge' ? 'charge' : 'reject',
    unbind_cost_hours: int(p.unbind_cost_hours),
    verify_device: p.verify_device ? '1' : '0',
    verify_ip: p.verify_ip ? '1' : '0',
  }
}

async function savePolicy() {
  err.value = ''
  ok.value = ''
  busy.value = true
  try {
    const cur = policyValues()
    for (const key of Object.keys(cur)) {
      if (cur[key] === policyBase.value[key]) continue
      await api.put('/admin/api/flags', { key, value: cur[key] })
    }
    policyBase.value = cur
    ok.value = '策略已保存'
  } catch (e) {
    err.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

// ---------- 版本 ----------
const releases = ref<Release[]>([])
const relForm = ref({ version: '', info: '', url: '', must: false, rollout_bp: 10000 })
const editingRel = ref<number | null>(null)

async function submitRelease() {
  err.value = ''
  ok.value = ''
  if (!relForm.value.version.trim()) {
    err.value = '版本号必填'
    return
  }
  busy.value = true
  try {
    const body = { ...relForm.value, version: relForm.value.version.trim() }
    if (editingRel.value) {
      await api.put(`/admin/api/releases/${editingRel.value}`, body)
      ok.value = `版本 ${body.version} 已更新`
    } else {
      await api.post('/admin/api/releases', body)
      ok.value = `版本 ${body.version} 已发布`
    }
    resetRelease()
    await loadAll()
  } catch (e) {
    err.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

function editRelease(r: Release) {
  editingRel.value = r.id
  relForm.value = {
    version: r.version,
    info: r.info,
    url: r.url,
    must: r.must === 1,
    rollout_bp: r.rollout_bp,
  }
}

function resetRelease() {
  editingRel.value = null
  relForm.value = { version: '', info: '', url: '', must: false, rollout_bp: 10000 }
}

async function toggleRelease(r: Release) {
  err.value = ''
  try {
    await api.post(`/admin/api/releases/${r.id}/toggle`, { active: !r.active })
    await loadAll()
  } catch (e) {
    err.value = (e as Error).message
  }
}

async function removeRelease(r: Release) {
  err.value = ''
  ok.value = ''
  try {
    await api.delete(`/admin/api/releases/${r.id}`)
    if (editingRel.value === r.id) resetRelease()
    ok.value = `版本 ${r.version} 已删除`
    await loadAll()
  } catch (e) {
    err.value = (e as Error).message
  }
}

function askRemoveRelease(r: Release) {
  if (window.confirm(`删掉后客户端拉不到 ${r.version}，确定？`)) removeRelease(r)
}

// ---------- 公告 ----------
const notices = ref<Notice[]>([])
const noticeForm = ref({ kind: 'list', title: '', body: '' })
const editingNotice = ref<number | null>(null)

async function submitNotice() {
  err.value = ''
  ok.value = ''
  if (!noticeForm.value.body.trim()) {
    err.value = '正文必填'
    return
  }
  busy.value = true
  try {
    if (editingNotice.value) {
      await api.put(`/admin/api/notices/${editingNotice.value}`, noticeForm.value)
      ok.value = '公告已更新'
    } else {
      await api.post('/admin/api/notices', noticeForm.value)
      ok.value = '公告已发布'
    }
    resetNotice()
    await loadAll()
  } catch (e) {
    err.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

function editNotice(n: Notice) {
  editingNotice.value = n.id
  noticeForm.value = { kind: n.kind, title: n.title, body: n.body }
}

function resetNotice() {
  editingNotice.value = null
  noticeForm.value = { kind: 'list', title: '', body: '' }
}

async function toggleNotice(n: Notice) {
  err.value = ''
  try {
    await api.post(`/admin/api/notices/${n.id}/toggle`, { active: !n.active })
    await loadAll()
  } catch (e) {
    err.value = (e as Error).message
  }
}

async function removeNotice(n: Notice) {
  err.value = ''
  ok.value = ''
  try {
    await api.delete(`/admin/api/notices/${n.id}`)
    if (editingNotice.value === n.id) resetNotice()
    ok.value = '公告已删除'
    await loadAll()
  } catch (e) {
    err.value = (e as Error).message
  }
}

function askRemoveNotice(n: Notice) {
  if (window.confirm('删除后客户端就看不到了，确定？')) removeNotice(n)
}

// ---------- 远程变量 ----------
const flagRows = ref<{ key: string; value: string }[]>([])
const newFlag = ref({ key: '', value: '' })

async function saveNewFlag() {
  err.value = ''
  if (!newFlag.value.key) {
    err.value = '请填 key'
    return
  }
  try {
    await api.put('/admin/api/flags', newFlag.value)
    newFlag.value = { key: '', value: '' }
    await loadAll()
  } catch (e) {
    err.value = (e as Error).message
  }
}

async function saveFlagRow(row: { key: string; value: string }) {
  try {
    await api.put('/admin/api/flags', row)
    ok.value = `变量 ${row.key} 已保存`
    await loadAll()
  } catch (e) {
    err.value = (e as Error).message
  }
}

const kindLabel: Record<string, string> = { list: '列表', popup: '弹窗', immediate: '立即' }
const kindBadge: Record<string, string> = { list: 'mute', popup: 'warn', immediate: 'err' }

const releaseActive = computed(() => releases.value.filter((r) => r.active).length)
const noticeActive = computed(() => notices.value.filter((n) => n.active).length)
// 变量表按行数收高度，避免空表留一大片黑；上限给滚动。
const flagsHeight = computed(() => Math.min(480, Math.max(240, 88 + flagRows.value.length * 38)))

async function loadAll() {
  err.value = ''
  try {
    const [r, n, f] = await Promise.all([
      api.get<Release[]>('/admin/api/releases'),
      api.get<Notice[]>('/admin/api/notices'),
      api.get<Record<string, string>>('/admin/api/flags'),
    ])
    releases.value = r
    notices.value = n
    // 只在首次回填策略，之后刷新列表不能覆盖还没保存的改动
    if (!policyLoaded.value) {
      policy.value = {
        card_mode: f.card_mode === 'free' ? 'free' : 'paid',
        unbind_free: num(f.unbind_free),
        unbind_cooldown_days: num(f.unbind_cooldown_days),
        unbind_mode: f.unbind_mode === 'charge' ? 'charge' : 'reject',
        unbind_cost_hours: num(f.unbind_cost_hours),
        verify_device: f.verify_device !== '0',
        verify_ip: f.verify_ip === '1',
      }
      policyBase.value = policyValues()
      policyLoaded.value = true
    }
    flagRows.value = Object.entries(f).map(([key, value]) => ({ key, value }))
  } catch (e) {
    err.value = (e as Error).message
  }
}

onMounted(loadAll)
</script>

<template>
  <div class="dv-page">
    <DvScreen>
      <header class="dv-head">
        <div class="dv-title">
          <i class="dv-mark" aria-hidden="true" />
          <div>
            <h1>运维</h1>
            <span class="en">OPERATIONS CONSOLE</span>
          </div>
        </div>
        <div class="dv-meta">
          <span class="dv-stamp">策略 · 公告 · 版本 · 变量</span>
          <button class="dv-btn" @click="loadAll">刷新</button>
        </div>
      </header>

      <div v-if="err" class="dv-alert" role="alert">
        <span class="text">{{ err }}</span>
        <button class="x" aria-label="关闭" @click="err = ''">×</button>
      </div>
      <div v-if="ok" class="dv-alert ok" role="status">
        <span class="text">{{ ok }}</span>
        <button class="x" aria-label="关闭" @click="ok = ''">×</button>
      </div>

      <div class="dv-kpis">
        <DvStat label="版本" :value="releases.length" :sub="`启用 ${releaseActive}`" />
        <DvStat label="公告" :value="notices.length" :sub="`启用 ${noticeActive}`" />
        <DvStat label="远程变量" :value="flagRows.length" sub="客户端可读" />
        <DvStat label="卡密模式" :value="policy.card_mode === 'free' ? '免费' : '收费'" sub="服务端校验" />
        <DvStat label="设备验证" :value="policy.verify_device ? '开启' : '关闭'" :sub="policy.verify_ip ? 'IP 验证开启' : 'IP 验证关闭'" />
      </div>

      <div class="dv-tabs" role="tablist">
        <button
          v-for="t in tabs"
          :key="t.key"
          role="tab"
          :aria-selected="tab === t.key"
          :class="{ on: tab === t.key }"
          @click="tab = t.key"
        >
          {{ t.label }}<small>{{ t.en }}</small>
        </button>
      </div>

      <!-- 卡密与解绑 -->
      <div v-if="tab === 'policy'" class="dv-grid12">
        <DvPanel class="dv-span-5" title="卡密验证" sub="是否校验卡密" :height="250">
          <div class="scroll-hint">
            <div class="dv-fill dv-stack">
              <div>
                <label class="dv-label">模式</label>
                <select v-model="policy.card_mode" class="dv-control">
                  <option value="paid">收费模式（校验卡密）</option>
                  <option value="free">免费模式（不校验卡密）</option>
                </select>
              </div>
              <label class="dv-inline">
                <input v-model="policy.verify_device" type="checkbox" class="dv-check" />
                设备验证
              </label>
              <label class="dv-inline">
                <input v-model="policy.verify_ip" type="checkbox" class="dv-check" />
                IP 验证
              </label>
              <p class="dv-note">
                免费模式：服务端不校验卡密，`/v1/meta` 下发 mode: free，客户端自行放行；设备/IP 验证只在收费模式下生效。
              </p>
              <p class="dv-note">设备验证关闭后不校验设备上限，同时在线也不限；IP 验证开启后换 IP 只记录异常，不拦登录。</p>
            </div>
          </div>
        </DvPanel>

        <DvPanel class="dv-span-7" title="解绑策略" sub="免费次数与扣时" :height="250">
          <template #extra>
            <button class="dv-btn sm" :disabled="busy" @click="savePolicy">
              {{ busy ? '保存中…' : '保存策略' }}
            </button>
          </template>
          <div class="dv-fill dv-stack">
            <div class="dv-form">
              <div>
                <label class="dv-label">免费解绑次数</label>
                <input v-model.number="policy.unbind_free" type="number" min="0" class="dv-control" />
              </div>
              <div>
                <label class="dv-label">解绑冷却天数</label>
                <input v-model.number="policy.unbind_cooldown_days" type="number" min="0" class="dv-control" />
              </div>
              <div>
                <label class="dv-label">超出免费次数后</label>
                <select v-model="policy.unbind_mode" class="dv-control">
                  <option value="reject">拒绝解绑</option>
                  <option value="charge">扣减时长</option>
                </select>
              </div>
              <div>
                <label class="dv-label">扣减时长（小时/次）</label>
                <input
                  v-model.number="policy.unbind_cost_hours"
                  type="number"
                  min="0"
                  class="dv-control"
                  :disabled="policy.unbind_mode === 'reject'"
                />
              </div>
            </div>
            <p class="dv-note">扣时只对时长卡生效，永久卡不支持；拒绝模式下不扣时。每次解绑计一次，勾选多台只算一次。</p>
          </div>
        </DvPanel>
      </div>

      <!-- 公告 -->
      <div v-if="tab === 'notices'" class="dv-grid12">
        <DvPanel class="dv-span-5" :title="editingNotice ? '编辑公告' : '新建公告'" sub="客户端展示" :height="490">
          <div class="dv-fill dv-stack">
            <div>
              <label class="dv-label">类型</label>
              <select v-model="noticeForm.kind" class="dv-control">
                <option value="list">列表</option>
                <option value="popup">弹窗</option>
                <option value="immediate">立即</option>
              </select>
            </div>
            <div>
              <label class="dv-label">标题</label>
              <input v-model="noticeForm.title" class="dv-control" placeholder="例如：今晚维护" />
            </div>
            <div>
              <label class="dv-label">正文（可以换行，客户端原样显示）</label>
              <textarea
                v-model="noticeForm.body"
                class="dv-control"
                rows="10"
                placeholder="想写多少行都行，比如：&#10;1. 今晚 23:00 起维护&#10;2. 预计 30 分钟&#10;3. 期间无法登录"
              />
            </div>
            <div class="dv-row">
              <button v-if="editingNotice" class="dv-btn" @click="resetNotice">取消编辑</button>
              <button class="dv-btn green" :disabled="busy" @click="submitNotice">
                {{ editingNotice ? '保存修改' : '发布公告' }}
              </button>
            </div>
          </div>
        </DvPanel>

        <DvPanel class="dv-span-7" title="公告列表" :sub="`${notices.length} 条`" :height="490">
          <div v-if="notices.length === 0" class="dv-fill center">
            <span class="dv-empty">还没有公告。</span>
          </div>
          <div v-else class="dv-fill dv-stack">
            <article v-for="n in notices" :key="n.id" class="dv-item" :class="{ off: !n.active }">
              <header class="dv-item-head">
                <span class="dv-badge" :class="kindBadge[n.kind] ?? 'mute'">{{ kindLabel[n.kind] ?? n.kind }}</span>
                <b class="dv-item-title">{{ n.title || '（无标题）' }}</b>
                <span class="dv-badge" :class="n.active ? 'ok' : 'mute'">{{ n.active ? '启用' : '停用' }}</span>
                <span class="dv-item-time">{{ formatTs(n.created_at) }}</span>
              </header>
              <pre class="dv-item-body">{{ n.body }}</pre>
              <footer class="dv-item-actions">
                <button class="dv-xbtn" @click="editNotice(n)">编辑</button>
                <button class="dv-xbtn" @click="toggleNotice(n)">{{ n.active ? '停用' : '启用' }}</button>
                <button class="dv-xbtn danger" @click="askRemoveNotice(n)">删除</button>
              </footer>
            </article>
          </div>
        </DvPanel>
      </div>

      <!-- 版本 -->
      <div v-if="tab === 'releases'" class="dv-grid12">
        <DvPanel class="dv-span-6" :title="editingRel ? '编辑版本' : '发布新版本'" sub="客户端更新" :height="480">
          <div class="dv-fill dv-stack">
            <div class="dv-form">
              <div>
                <label class="dv-label">版本号</label>
                <input v-model="relForm.version" class="dv-control" placeholder="2.0.1" />
              </div>
              <div>
                <label class="dv-label">灰度（千分比）</label>
                <input v-model.number="relForm.rollout_bp" type="number" min="1" max="10000" class="dv-control" />
              </div>
              <div class="full">
                <label class="dv-label">下载地址</label>
                <input v-model="relForm.url" class="dv-control" placeholder="https://..." />
              </div>
            </div>
            <label class="dv-inline">
              <input v-model="relForm.must" type="checkbox" class="dv-check" />
              强制更新
            </label>
            <div>
              <label class="dv-label">更新说明（可以换行）</label>
              <textarea
                v-model="relForm.info"
                class="dv-control"
                rows="8"
                placeholder="修复：&#10;- 登录偶发失败&#10;新增：&#10;- 设备列表"
              />
            </div>
            <div class="dv-row">
              <button v-if="editingRel" class="dv-btn" @click="resetRelease">取消编辑</button>
              <button class="dv-btn green" :disabled="busy" @click="submitRelease">
                {{ editingRel ? '保存修改' : '发布' }}
              </button>
            </div>
          </div>
        </DvPanel>

        <DvPanel class="dv-span-6" title="版本列表" :sub="`${releases.length} 个`" :height="480">
          <div v-if="releases.length === 0" class="dv-fill center">
            <span class="dv-empty">还没有发布过版本。</span>
          </div>
          <div v-else class="dv-fill dv-stack">
            <article v-for="r in releases" :key="r.id" class="dv-item" :class="{ off: !r.active }">
              <header class="dv-item-head">
                <b class="dv-item-title">{{ r.version }}</b>
                <span v-if="r.must" class="dv-badge warn">强更</span>
                <span class="dv-badge" :class="r.active ? 'ok' : 'mute'">{{ r.active ? '启用' : '停用' }}</span>
                <span class="dv-item-time">灰度 {{ (r.rollout_bp / 100).toFixed(0) }}% · {{ formatTs(r.created_at) }}</span>
              </header>
              <pre class="dv-item-body">{{ r.info || '（没有更新说明）' }}</pre>
              <a v-if="r.url" class="dv-item-link" :href="r.url" target="_blank" rel="noopener">{{ r.url }}</a>
              <footer class="dv-item-actions">
                <button class="dv-xbtn" @click="editRelease(r)">编辑</button>
                <button class="dv-xbtn" @click="toggleRelease(r)">{{ r.active ? '停用' : '启用' }}</button>
                <button class="dv-xbtn danger" @click="askRemoveRelease(r)">删除</button>
              </footer>
            </article>
          </div>
        </DvPanel>
      </div>

      <!-- 远程变量 -->
      <div v-if="tab === 'flags'" class="dv-grid12">
        <DvPanel class="dv-span-4" title="添加变量" sub="写入即生效" :height="270">
          <div class="dv-fill dv-stack">
            <div>
              <label class="dv-label">key</label>
              <input v-model="newFlag.key" class="dv-control" placeholder="例如 maintenance" />
            </div>
            <div>
              <label class="dv-label">value</label>
              <input v-model="newFlag.value" class="dv-control" placeholder="value" />
            </div>
            <div class="dv-row">
              <button class="dv-btn green" @click="saveNewFlag">保存</button>
            </div>
            <p class="dv-note">`maintenance=1` 时客户端 `/v1/meta` 返回维护中。</p>
          </div>
        </DvPanel>

        <DvPanel class="dv-span-8" title="已有变量" :sub="`${flagRows.length} 个`" :height="flagsHeight">
          <div v-if="flagRows.length === 0" class="dv-fill center">
            <span class="dv-empty">还没有变量。</span>
          </div>
          <div v-else class="dv-fill">
            <table class="dv-table">
              <thead>
                <tr>
                  <th>变量</th>
                  <th>值</th>
                  <th></th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="row in flagRows" :key="row.key">
                  <td><code class="flag-key">{{ row.key }}</code></td>
                  <td><input v-model="row.value" class="dv-control" /></td>
                  <td><button class="dv-xbtn" @click="saveFlagRow(row)">保存</button></td>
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
.flag-key {
  font-family: var(--dv-mono);
  font-size: 12px;
  color: #9beaff;
  white-space: nowrap;
}
</style>
