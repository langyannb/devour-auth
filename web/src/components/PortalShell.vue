<script setup lang="ts">
import { ref } from 'vue'
import {
  NButton, NDrawer, NDrawerContent, NLayout, NLayoutContent, NLayoutHeader, NLayoutSider,
  NMenu, type MenuOption,
} from 'naive-ui'
import { useMobile } from '../useMobile'

// 管理端与代理端共用的外壳：品牌区、菜单、页脚用户、页头标题、移动端顶栏。
withDefaults(defineProps<{
  menu: MenuOption[]
  active: string
  title: string
  who: string
  initial: string
  siderWidth?: number
  contentMax?: number
}>(), { siderWidth: 232, contentMax: 1000 })

const emit = defineEmits<{ select: [key: string]; logout: [] }>()

const isMobile = useMobile()
const drawer = ref(false)

function onMenu(key: string) {
  drawer.value = false
  emit('select', key)
}
</script>

<template>
  <n-drawer v-if="isMobile" v-model:show="drawer" placement="left" :width="siderWidth + 16">
    <n-drawer-content closable body-content-style="padding: 0" class="drawer-body">
      <div class="brand">
        <span class="mark">D</span>
        <span class="brand-text"><b>Devour Auth</b><i><slot name="port" /></i></span>
      </div>
      <n-menu :options="menu" :value="active" @update:value="onMenu" />
    </n-drawer-content>
  </n-drawer>

  <n-layout v-if="!isMobile" has-sider style="height: 100vh" class="shell-outer">
    <n-layout-sider class="sider" bordered :width="siderWidth" :content-style="{ display: 'flex', flexDirection: 'column', height: '100%' }">
      <div class="brand">
        <span class="mark">D</span>
        <span class="brand-text"><b>Devour Auth</b><i><slot name="port">管理端</slot></i></span>
      </div>
      <div class="menu-wrap">
        <n-menu :options="menu" :value="active" @update:value="onMenu" />
      </div>
      <div class="sider-foot">
        <span class="avatar">{{ initial }}</span>
        <span class="who">{{ who }}</span>
        <n-button text size="tiny" @click="emit('logout')">退出</n-button>
      </div>
    </n-layout-sider>

    <n-layout class="shell">
      <n-layout-header bordered class="header">
        <span class="page-title">{{ title }}</span>
        <span class="header-right">
          <slot name="header-extra" />
          <span class="who">{{ who }}</span>
        </span>
      </n-layout-header>
      <n-layout-content class="body" content-style="padding: 20px 24px 40px">
        <div class="page-wrap" :style="{ maxWidth: contentMax + 'px' }">
          <slot />
        </div>
      </n-layout-content>
    </n-layout>
  </n-layout>

  <div v-else class="m-shell">
    <header class="m-header">
      <button class="burger" aria-label="菜单" @click="drawer = true">☰</button>
      <span class="page-title">{{ title }}</span>
      <span style="flex: 1"></span>
      <slot name="mobile-extra" />
      <span class="who">{{ who }}</span>
      <n-button text size="small" @click="emit('logout')">退出</n-button>
    </header>
    <main class="m-main">
      <slot />
    </main>
  </div>
</template>

<style scoped>
/* 深色外壳：与 DataV 大屏同一套 --dv-* 色板，管理端与代理端共用。 */
.brand {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 16px 18px 14px;
  border-bottom: 1px solid var(--dv-line);
}
.mark {
  width: 30px;
  height: 30px;
  border-radius: 9px;
  display: grid;
  place-items: center;
  font-weight: 800;
  font-size: 15px;
  color: #04121c;
  background: linear-gradient(135deg, #22d3ee, #2563eb);
  box-shadow: 0 6px 16px -8px rgba(34, 211, 238, 0.9);
}
.brand-text { display: flex; flex-direction: column; line-height: 1.2; }
.brand-text b { font-size: 14px; letter-spacing: -0.01em; color: var(--dv-text); }
.brand-text i { font-size: 11px; font-style: normal; color: var(--dv-dim); }

.menu-wrap { flex: 1; overflow-y: auto; padding: 10px 0 16px; }
:deep(.n-menu-item-group-title) {
  color: var(--dv-dim);
  font-size: 11px;
  font-weight: 600;
  letter-spacing: 0.08em;
  text-transform: uppercase;
  padding-top: 10px;
}
/* 菜单项：hover 青色微光，选中换成深色高亮 + 青色描边 */
:deep(.n-menu-item-content::before) { border-radius: 6px; }
:deep(.n-menu-item-content:hover::before) { background-color: rgba(34, 211, 238, 0.08) !important; }
:deep(.n-menu-item-content--selected::before) {
  background-color: rgba(34, 211, 238, 0.14) !important;
  border: 1px solid rgba(34, 211, 238, 0.45);
  box-shadow: inset 0 0 14px rgba(34, 211, 238, 0.08);
}
:deep(.n-menu-item-content--selected .n-menu-item-content-header) { color: var(--dv-text); font-weight: 600; }

.sider { background: var(--dv-bg-soft) !important; --n-border-color: var(--dv-line); }
.sider :deep(.n-layout-sider-scroll-container) { background: transparent; }
.drawer-body { background: var(--dv-bg-soft) !important; }

.sider-foot {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 16px;
  border-top: 1px solid var(--dv-line);
}
.avatar {
  width: 24px;
  height: 24px;
  border-radius: 50%;
  display: grid;
  place-items: center;
  font-size: 11px;
  font-weight: 700;
  color: var(--dv-cyan);
  background: rgba(34, 211, 238, 0.14);
  border: 1px solid rgba(34, 211, 238, 0.35);
}
.who { font-size: 12px; color: var(--dv-dim); }
.sider-foot .who { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

.header {
  height: 56px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 0 24px;
  background: var(--dv-bg-soft) !important;
  border-bottom: 1px solid var(--dv-line);
}
.page-title { font-size: 16px; font-weight: 600; letter-spacing: -0.01em; color: var(--dv-text); }
.header-right { display: flex; align-items: center; gap: 14px; }

.shell { background: var(--dv-bg) !important; }
.body { background: transparent !important; }

.m-shell { min-height: 100vh; display: flex; flex-direction: column; background: var(--dv-bg); }
.m-header {
  position: sticky;
  top: 0;
  z-index: 10;
  height: 52px;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 0 12px;
  background: var(--dv-bg-soft);
  border-bottom: 1px solid var(--dv-line);
}
.burger {
  border: none;
  background: none;
  font-size: 18px;
  line-height: 1;
  padding: 4px;
  cursor: pointer;
  color: var(--dv-text);
}
.m-main { flex: 1; padding: 12px; overflow-x: auto; }
</style>
