<script setup lang="ts">
import { computed, h, onMounted, ref } from 'vue'
import { NAlert, NButton, NDataTable, NInput, NModal, NSelect, NSpace, type DataTableColumns } from 'naive-ui'

import { api } from '../api'
import { formatTs } from '../utils'

interface Acc {
  id: number
  username: string
  role: string
  ip_allow: string
  locked_until: number
  created_at: number
  app_id: number
}

const rows = ref<Acc[]>([])
const apps = ref<{ id: number; code: string; name: string }[]>([])
const err = ref('')
const notice = ref('')
const loading = ref(false)
const busy = ref(false)
const showCreate = ref(false)
const form = ref({ username: '', password: '', role: 'operator', app_id: 0 })
const reset = ref({ show: false, target: null as Acc | null, password: '' })

const appOptions = computed(() => [
  { label: '全局（所有应用）', value: 0 },
  ...apps.value.map((a) => ({ label: `${a.name}（${a.code}）`, value: a.id })),
])

async function load() {
  loading.value = true
  err.value = ''
  try {
    const [accountList, appList] = await Promise.all([
      api.get<Acc[]>('/admin/api/accounts'),
      api.get<{ id: number; code: string; name: string }[]>('/admin/api/apps'),
    ])
    rows.value = accountList
    apps.value = appList
  } catch (e) {
    err.value = (e as Error).message
  } finally {
    loading.value = false
  }
}

function openCreate() {
  form.value = { username: '', password: '', role: 'operator', app_id: 0 }
  err.value = ''
  showCreate.value = true
}

async function create() {
  err.value = ''
  if (!form.value.username.trim() || form.value.password.length < 12) {
    err.value = '用户名必填，密码至少 12 位'
    return
  }
  busy.value = true
  try {
    await api.post('/admin/api/accounts', {
      username: form.value.username.trim(),
      password: form.value.password,
      role: form.value.role,
      app_id: form.value.app_id,
    })
    showCreate.value = false
    notice.value = '管理账号已创建，密码就是刚才填写的内容'
    await load()
  } catch (e) {
    err.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

function openReset(a: Acc) {
  reset.value = { show: true, target: a, password: '' }
  err.value = ''
}

async function saveReset() {
  const target = reset.value.target
  if (!target) return
  if (reset.value.password.length < 12) {
    err.value = '新密码至少 12 位'
    return
  }
  busy.value = true
  err.value = ''
  try {
    await api.post(`/admin/api/accounts/${target.id}/reset-password`, {
      password: reset.value.password,
    })
    reset.value.show = false
    notice.value = `${target.username} 的密码已更新，无需重新登录当前账号`
  } catch (e) {
    err.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

const cols: DataTableColumns<Acc> = [
  { title: 'ID', key: 'id', width: 60 },
  { title: '用户名', key: 'username', width: 170 },
  { title: '角色', key: 'role', width: 110 },
  {
    title: '应用',
    key: 'app_id',
    width: 150,
    render: (r) => (r.app_id ? apps.value.find((a) => a.id === r.app_id)?.name ?? `#${r.app_id}` : '全部'),
  },
  { title: 'IP 白名单', key: 'ip_allow', width: 220, ellipsis: { tooltip: true }, render: (r) => r.ip_allow || '不限' },
  { title: '创建', key: 'created_at', width: 160, render: (r) => formatTs(r.created_at) },
  {
    title: '操作',
    key: 'op',
    width: 130,
    render: (r) => h(NButton, { size: 'tiny', onClick: () => openReset(r) }, { default: () => '重置密码' }),
  },
]

onMounted(load)
</script>

<template>
  <div>
    <n-space style="margin-bottom: 12px">
      <n-button type="primary" @click="openCreate">新建账号</n-button>
      <n-button :loading="loading" @click="load">刷新</n-button>
    </n-space>
    <n-alert v-if="err && !showCreate && !reset.show" type="error" closable style="margin-bottom: 12px" @close="err = ''">{{ err }}</n-alert>
    <n-alert v-if="notice" type="success" closable style="margin-bottom: 12px" @close="notice = ''">{{ notice }}</n-alert>
    <n-data-table :columns="cols" :data="rows" :loading="loading" :bordered="false" :scroll-x="900" />

    <n-modal v-model:show="showCreate" preset="card" title="新建管理账号" style="width:min(480px,94vw)">
      <n-alert v-if="err" type="error" style="margin-bottom: 12px">{{ err }}</n-alert>
      <n-space vertical>
        <label>用户名</label>
        <n-input v-model:value="form.username" autocomplete="username" />
        <label>密码</label>
        <n-input v-model:value="form.password" type="password" show-password-on="click" autocomplete="new-password" placeholder="至少 12 位，不会自动生成" />
        <label>角色</label>
        <n-select v-model:value="form.role" :options="[
          { label: 'operator（日常运营）', value: 'operator' },
          { label: 'admin（全部权限）', value: 'admin' },
        ]" />
        <label>绑定应用</label>
        <n-select v-model:value="form.app_id" :options="appOptions" />
      </n-space>
      <template #footer>
        <n-space justify="end">
          <n-button @click="showCreate = false">取消</n-button>
          <n-button type="primary" :loading="busy" @click="create">创建</n-button>
        </n-space>
      </template>
    </n-modal>

    <n-modal v-model:show="reset.show" preset="card" :title="`重置 ${reset.target?.username ?? ''} 的密码`" style="width:min(440px,94vw)">
      <n-alert v-if="err" type="error" style="margin-bottom: 12px">{{ err }}</n-alert>
      <n-input v-model:value="reset.password" type="password" show-password-on="click" autocomplete="new-password" placeholder="输入新密码，至少 12 位" />
      <template #footer>
        <n-space justify="end">
          <n-button @click="reset.show = false">取消</n-button>
          <n-button type="primary" :loading="busy" @click="saveReset">保存密码</n-button>
        </n-space>
      </template>
    </n-modal>
  </div>
</template>
