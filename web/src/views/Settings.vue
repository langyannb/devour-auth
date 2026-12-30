<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { NAlert, NCard } from 'naive-ui'
import { api } from '../api'
import { formatTs } from '../utils'

interface Me {
  id: number
  username: string
  role: string
}

interface OpsTask {
  last_at: number
  next_at: number
}

interface OpsStatus {
  anchor: OpsTask
  rollup: OpsTask
  bills: OpsTask
  backup: OpsTask & { configured: boolean }
}

const me = ref<Me | null>(null)
const err = ref('')
const ops = ref<OpsStatus | null>(null)

const opsRows = computed(() => {
  const o = ops.value
  if (!o) return []
  const t = (v: number) => formatTs(v)
  return [
    { name: '审计锚定', last: t(o.anchor.last_at), next: t(o.anchor.next_at), note: '每天 00:05 签名上一日链尾' },
    { name: '日统计', last: t(o.rollup.last_at), next: t(o.rollup.next_at), note: '每天 00:07 汇总前一日数据' },
    { name: '代理账单', last: t(o.bills.last_at), next: t(o.bills.next_at), note: '每月 1 日 01:10 生成上月账单' },
    {
      name: '备份',
      last: o.backup.configured ? t(o.backup.last_at) : '未配置（systemd timer）',
      next: o.backup.configured ? t(o.backup.next_at) : '—',
      note: '每小时整点，GPG 加密',
    },
  ]
})

async function load() {
  try {
    const [account, status] = await Promise.all([
      api.get<Me>('/admin/api/me'),
      api.get<OpsStatus>('/admin/api/ops/status'),
    ])
    me.value = account
    ops.value = status
  } catch (e) {
    err.value = (e as Error).message
  }
}

onMounted(load)
</script>

<template>
  <div style="max-width: 760px">
    <n-alert v-if="err" type="error" style="margin-bottom: 12px">{{ err }}</n-alert>

    <n-card title="账号" style="margin-bottom: 16px">
      <div v-if="me" style="display: flex; flex-wrap: wrap; gap: 12px 24px">
        <span>用户名：{{ me.username }}</span>
        <span>角色：{{ me.role }}</span>
      </div>
      <p style="margin: 12px 0 0; color: var(--dv-dim); font-size: 13px">
        管理账号使用普通密码登录，不再要求 TOTP、恢复码或业务操作二次验证。
      </p>
    </n-card>

    <n-card title="运营策略" size="small" style="margin-bottom: 16px">
      <p style="margin: 0; color: var(--dv-dim); font-size: 13px">
        卡密验证、设备/IP 验证、解绑策略在「运营」页统一管理；代理、价格和财务功能保持不变。
      </p>
    </n-card>

    <n-card title="定时任务" size="small">
      <div class="ops-table">
        <div class="ops-row ops-head">
          <span>任务</span>
          <span>上次</span>
          <span>下次</span>
          <span>说明</span>
        </div>
        <div v-if="opsRows.length === 0" style="color: var(--dv-dim); padding: 8px 0">暂无状态</div>
        <div v-for="row in opsRows" :key="row.name" class="ops-row">
          <span>{{ row.name }}</span>
          <span class="ops-time">{{ row.last }}</span>
          <span class="ops-time">{{ row.next }}</span>
          <span class="ops-note">{{ row.note }}</span>
        </div>
      </div>
    </n-card>
  </div>
</template>

<style scoped>
.ops-table { overflow-x: auto; }
.ops-row { display: grid; grid-template-columns: 72px 132px 132px minmax(160px, 1fr); gap: 8px; align-items: center; padding: 8px 0; font-size: 13px; border-bottom: 1px solid var(--dv-line); min-width: 520px; }
.ops-row:last-child { border-bottom: none; }
.ops-head { color: var(--dv-dim); font-weight: 500; }
.ops-time { font-variant-numeric: tabular-nums; }
.ops-note { color: var(--dv-dim); }
</style>
