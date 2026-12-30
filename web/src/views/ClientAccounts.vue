<script setup lang="ts">
import { h, onMounted, ref } from 'vue'
import { NAlert, NButton, NDataTable, NInput, NModal, NSpace, NTag, type DataTableColumns } from 'naive-ui'

import { api } from '../api'
import { formatTs } from '../utils'

interface ClientAccount {
  id: number
  app_id: number
  label: string
  note: string
  card_ids: number[]
  card_count: number
  created_at: number
  updated_at: number
}

const rows = ref<ClientAccount[]>([])
const total = ref(0)
const q = ref('')
const loading = ref(false)
const busy = ref(false)
const err = ref('')
const notice = ref('')

const edit = ref({ show: false, id: 0, label: '', note: '' })
const bind = ref({ show: false, account: null as ClientAccount | null, cardId: '' })

async function load() {
  loading.value = true
  err.value = ''
  try {
    const params = new URLSearchParams({ limit: '200' })
    if (q.value.trim()) params.set('q', q.value.trim())
    const d = await api.get<{ items: ClientAccount[]; total: number }>(`/admin/api/client-accounts?${params}`)
    rows.value = d.items
    total.value = d.total
  } catch (e) {
    err.value = (e as Error).message
  } finally {
    loading.value = false
  }
}

function openCreate() {
  edit.value = { show: true, id: 0, label: '', note: '' }
}

function openEdit(row: ClientAccount) {
  edit.value = { show: true, id: row.id, label: row.label, note: row.note }
}

async function saveAccount() {
  if (!edit.value.label.trim()) {
    err.value = '档案名称必填'
    return
  }
  busy.value = true
  err.value = ''
  try {
    if (edit.value.id) {
      await api.put(`/admin/api/client-accounts/${edit.value.id}`, {
        label: edit.value.label.trim(),
        note: edit.value.note.trim(),
      })
      notice.value = '客户档案已更新'
    } else {
      await api.post('/admin/api/client-accounts', {
        label: edit.value.label.trim(),
        note: edit.value.note.trim(),
      })
      notice.value = '客户档案已创建'
    }
    edit.value.show = false
    await load()
  } catch (e) {
    err.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

function openBind(row: ClientAccount) {
  bind.value = { show: true, account: row, cardId: '' }
  err.value = ''
}

async function saveBind() {
  const account = bind.value.account
  const cardId = Number(bind.value.cardId)
  if (!account || !Number.isInteger(cardId) || cardId <= 0) {
    err.value = '请输入正确的卡密 ID'
    return
  }
  busy.value = true
  err.value = ''
  try {
    await api.post(`/admin/api/cards/${cardId}/client-account`, { account_id: account.id })
    notice.value = `卡密 #${cardId} 已归入「${account.label}」`
    bind.value.show = false
    await load()
  } catch (e) {
    err.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

const columns: DataTableColumns<ClientAccount> = [
  { title: 'ID', key: 'id', width: 70 },
  { title: '档案名称', key: 'label', width: 180 },
  { title: '备注', key: 'note', width: 220, ellipsis: { tooltip: true }, render: (r) => r.note || '—' },
  {
    title: '关联卡密',
    key: 'cards',
    width: 230,
    render: (r) => h(NSpace, { size: 4 }, {
      default: () => r.card_ids.length
        ? r.card_ids.map((id) => h(NTag, { size: 'small', bordered: false }, { default: () => `#${id}` }))
        : [h('span', { style: 'color:var(--dv-dim)' }, '暂无卡密')],
    }),
  },
  { title: '最近更新', key: 'updated_at', width: 150, render: (r) => formatTs(r.updated_at) },
  {
    title: '操作',
    key: 'op',
    width: 180,
    render: (r) => h(NSpace, { size: 4 }, {
      default: () => [
        h(NButton, { size: 'tiny', onClick: () => openEdit(r) }, { default: () => '编辑' }),
        h(NButton, { size: 'tiny', type: 'primary', secondary: true, onClick: () => openBind(r) }, { default: () => '关联卡密' }),
      ],
    }),
  },
]

onMounted(load)
</script>

<template>
  <div>
    <n-space :wrap="true" style="margin-bottom: 12px">
      <n-input v-model:value="q" clearable placeholder="档案名称 / 备注 / 卡密 ID" style="width: 320px" @keyup.enter="load" />
      <n-button type="primary" @click="load">查询</n-button>
      <n-button type="primary" secondary @click="openCreate">新建客户档案</n-button>
      <span style="align-self:center;color:var(--dv-dim);font-size:12px">共 {{ total }} 个档案</span>
    </n-space>
    <n-alert v-if="err && !edit.show && !bind.show" type="error" style="margin-bottom: 12px">{{ err }}</n-alert>
    <n-alert v-if="notice" type="success" closable style="margin-bottom: 12px" @close="notice = ''">{{ notice }}</n-alert>
    <n-data-table :columns="columns" :data="rows" :loading="loading" :bordered="false" :scroll-x="1050" />

    <n-modal v-model:show="edit.show" preset="card" :title="edit.id ? '编辑客户档案' : '新建客户档案'" style="width:min(480px,94vw)">
      <n-alert v-if="err" type="error" style="margin-bottom: 12px">{{ err }}</n-alert>
      <n-space vertical>
        <label>档案名称</label>
        <n-input v-model:value="edit.label" placeholder="例如：老客户-阿明" maxlength="64" />
        <label>备注</label>
        <n-input v-model:value="edit.note" type="textarea" placeholder="联系方式或人工识别信息，仅后台可见" :rows="4" />
      </n-space>
      <template #footer>
        <n-space justify="end">
          <n-button @click="edit.show = false">取消</n-button>
          <n-button type="primary" :loading="busy" @click="saveAccount">保存</n-button>
        </n-space>
      </template>
    </n-modal>

    <n-modal v-model:show="bind.show" preset="card" title="关联卡密" style="width:min(460px,94vw)">
      <n-alert v-if="err" type="error" style="margin-bottom: 12px">{{ err }}</n-alert>
      <p style="margin-top:0;color:var(--dv-dim)">把已有卡密迁入「{{ bind.account?.label }}」。热更新测试资格跟随档案，不随卡密更换丢失。</p>
      <n-input v-model:value="bind.cardId" placeholder="输入卡密 ID（卡密列表第一列）" />
      <template #footer>
        <n-space justify="end">
          <n-button @click="bind.show = false">取消</n-button>
          <n-button type="primary" :loading="busy" @click="saveBind">确认关联</n-button>
        </n-space>
      </template>
    </n-modal>
  </div>
</template>
