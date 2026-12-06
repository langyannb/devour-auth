<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { NAlert, NButton, NCard, NForm, NFormItem, NInput } from 'naive-ui'
import { api, authed, markSignedIn, setAdminApp, setCSRF } from '../api'

const router = useRouter()
const username = ref('')
const password = ref('')
const totp = ref('')
const err = ref('')
const busy = ref(false)

interface LoginData {
  csrf_token: string
  admin: { id: number; username: string; role: string; app_id: number }
}

async function submit() {
  err.value = ''
  busy.value = true
  try {
    const d = await api.post<LoginData>('/admin/api/login', {
      username: username.value,
      password: password.value,
      totp: totp.value,
    })
    setCSRF(d.csrf_token)
    setAdminApp(d.admin.app_id)
    sessionStorage.setItem('devour_user', `${d.admin.username} · ${d.admin.role}`)
    authed.value = true
    markSignedIn()
    router.push('/cards')
  } catch (e) {
    err.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="login-page">
    <n-card title="Devour Auth 管理端" class="login-card">
      <n-alert v-if="err" type="error" style="margin-bottom: 12px">{{ err }}</n-alert>
      <n-form @keyup.enter="submit">
        <n-form-item label="账号">
          <n-input v-model:value="username" placeholder="admin" autocomplete="username" />
        </n-form-item>
        <n-form-item label="密码">
          <n-input
            v-model:value="password"
            type="password"
            show-password-on="click"
            autocomplete="current-password"
          />
        </n-form-item>
        <n-form-item label="动态验证码（未绑定可留空）">
          <n-input v-model:value="totp" placeholder="6 位数字" maxlength="6" />
        </n-form-item>
        <n-button type="primary" block :loading="busy" @click="submit">{{ busy ? '登录中…' : '登录' }}</n-button>
      </n-form>
    </n-card>
  </div>
</template>

<style scoped>
/* 与 DataV 大屏同调的深色入口：深蓝底 + 网格 + 发光卡片 */
.login-page {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 100vh;
  padding: 20px;
  background:
    radial-gradient(90% 70% at 50% 0%, rgba(34, 211, 238, 0.1) 0%, transparent 55%),
    radial-gradient(120% 90% at 50% 0%, #0f2430 0%, #0a121a 55%, #07090d 100%);
}
.login-page::before {
  content: '';
  position: absolute;
  inset: 0;
  background-image:
    linear-gradient(rgba(34, 211, 238, 0.06) 1px, transparent 1px),
    linear-gradient(90deg, rgba(34, 211, 238, 0.06) 1px, transparent 1px);
  background-size: 44px 44px;
  -webkit-mask-image: radial-gradient(70% 60% at 50% 40%, #000 0%, transparent 100%);
  mask-image: radial-gradient(70% 60% at 50% 40%, #000 0%, transparent 100%);
  pointer-events: none;
}
.login-card {
  position: relative;
  width: min(380px, 92vw);
  --n-color: rgba(11, 25, 44, 0.88);
  border: 1px solid var(--dv-line-bright);
  box-shadow: 0 0 0 1px rgba(34, 211, 238, 0.06), 0 30px 60px -30px rgba(34, 211, 238, 0.35);
  backdrop-filter: blur(6px);
}
</style>
