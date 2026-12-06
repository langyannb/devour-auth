<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { NAlert, NButton, NCard, NForm, NFormItem, NInput } from 'naive-ui'
import { agentApi, agentAuthed, markSignedIn, setCSRF } from '../../api'

const router = useRouter()
const name = ref('')
const password = ref('')
const err = ref('')
const busy = ref(false)

interface LoginData {
  csrf_token: string
  name: string
  level: number
  discount_bp: number
}

async function submit() {
  err.value = ''
  busy.value = true
  try {
    const d = await agentApi.post<LoginData>('/agent/api/login', {
      name: name.value,
      password: password.value,
    })
    setCSRF(d.csrf_token, 'agent')
    sessionStorage.setItem('devour_agent_name', `${d.name} · L${d.level}`)
    agentAuthed.value = true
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
  <div class="login-wrap">
    <n-card class="login-card" title="Devour 代理端">
      <n-alert v-if="err" type="error" style="margin-bottom: 12px">{{ err }}</n-alert>
      <n-form @keyup.enter="submit">
        <n-form-item label="代理名">
          <n-input v-model:value="name" placeholder="agent" />
        </n-form-item>
        <n-form-item label="密码">
          <n-input v-model:value="password" type="password" show-password-on="click" />
        </n-form-item>
        <n-button type="primary" block :loading="busy" @click="submit">{{ busy ? '登录中…' : '登录' }}</n-button>
      </n-form>
    </n-card>
  </div>
</template>

<style scoped>
/* 深蓝底对齐 App.vue 的启动骨架；卡片底色与描边交给深色主题，这里只加一层青色辉光 */
.login-wrap {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
  background:
    radial-gradient(60% 50% at 50% 0%, rgba(34, 211, 238, 0.12), transparent 70%),
    radial-gradient(120% 90% at 50% 0%, #0f2430 0%, #0a121a 55%, #07090d 100%);
}
.login-card {
  width: min(360px, 92vw);
  border: 1px solid var(--dv-line);
  box-shadow: 0 0 48px -14px rgba(34, 211, 238, 0.45);
}
</style>
