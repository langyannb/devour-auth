<script setup lang="ts">
import { BorderBox1 } from '@kjgl77/datav-vue3'

// DataV 边框面板：title 必填，sub 放右侧说明，height 固定像素（边框按尺寸绘制）。
withDefaults(defineProps<{
  title: string
  sub?: string
  height?: number
}>(), { height: 320 })
</script>

<template>
  <BorderBox1
    class="dv-panel"
    :style="{ height: height + 'px' }"
    :color="['#2a6ea6', '#22d3ee']"
    background-color="rgba(9, 20, 36, 0.62)"
  >
    <div class="dv-panel-head">
      <i class="bar" aria-hidden="true" />
      <h2>{{ title }}</h2>
      <span v-if="sub" class="sub">{{ sub }}</span>
      <i class="line" aria-hidden="true" />
      <slot name="extra" />
    </div>
    <div class="dv-panel-body">
      <slot />
    </div>
  </BorderBox1>
</template>

<style scoped>
.dv-panel {
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.dv-panel-head {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 18px 9px;
  flex: 0 0 auto;
}
.dv-panel-head h2 {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  letter-spacing: 0.04em;
  color: var(--dv-text);
}
.bar {
  width: 3px;
  height: 13px;
  border-radius: 2px;
  background: linear-gradient(180deg, var(--dv-cyan), var(--dv-blue));
  box-shadow: 0 0 8px rgba(34, 211, 238, 0.8);
}
.sub {
  font-size: 11px;
  color: var(--dv-dim);
}
.line {
  flex: 1;
  height: 1px;
  background: linear-gradient(90deg, rgba(34, 211, 238, 0.3), transparent);
}
.dv-panel-body {
  flex: 1;
  min-height: 0;
  padding: 0 18px 14px;
  display: flex;
  flex-direction: column;
  justify-content: center;
}
</style>
