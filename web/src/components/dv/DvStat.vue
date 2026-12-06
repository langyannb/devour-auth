<script setup lang="ts">
import { computed } from 'vue'

// 大数字 KPI：等宽数字 + 青蓝渐变发光；delta 只做展示，涨跌色由 tone 决定。
const props = withDefaults(defineProps<{
  label: string
  value: number | string
  sub?: string
  delta?: string
  tone?: 'up' | 'down' | 'flat'
}>(), { tone: 'flat' })

const display = computed(() => (typeof props.value === 'number' ? props.value.toLocaleString('en-US') : props.value))
</script>

<template>
  <div class="dv-stat">
    <span class="label">{{ label }}</span>
    <span class="value">{{ display }}</span>
    <span class="foot">
      <span v-if="sub" class="sub">{{ sub }}</span>
      <span v-if="delta" class="delta" :class="tone">{{ delta }}</span>
    </span>
    <i class="corner" aria-hidden="true" />
  </div>
</template>

<style scoped>
.dv-stat {
  position: relative;
  display: flex;
  flex-direction: column;
  height: 100%;
  min-width: 0;
  box-sizing: border-box;
  padding: 13px 16px 12px;
  border: 1px solid var(--dv-line);
  border-radius: 4px;
  overflow: hidden;
  background:
    linear-gradient(160deg, rgba(16, 36, 62, 0.92), rgba(7, 16, 30, 0.92));
  box-shadow: inset 0 0 26px rgba(34, 211, 238, 0.05);
}
.dv-stat::before {
  content: '';
  position: absolute;
  inset: 0 0 auto 0;
  height: 2px;
  background: linear-gradient(90deg, transparent, var(--dv-cyan), var(--dv-violet), transparent);
  opacity: 0.85;
}
.label {
  display: block;
  font-size: 12px;
  letter-spacing: 0.08em;
  color: var(--dv-dim);
  margin-bottom: 6px;
}
.value {
  display: block;
  font-family: var(--dv-mono);
  font-size: clamp(26px, 2.1vw, 34px);
  font-weight: 700;
  line-height: 1.05;
  letter-spacing: -0.01em;
  font-variant-numeric: tabular-nums;
  background: linear-gradient(180deg, #ffffff 0%, #9beaff 55%, var(--dv-cyan) 100%);
  -webkit-background-clip: text;
  background-clip: text;
  color: transparent;
  filter: drop-shadow(0 0 10px rgba(34, 211, 238, 0.35));
}
.foot {
  display: flex;
  align-items: baseline;
  gap: 8px;
  margin-top: 7px;
  min-height: 14px;
}
.sub {
  font-size: 11px;
  color: var(--dv-dim);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.delta {
  font-family: var(--dv-mono);
  font-size: 11px;
  margin-left: auto;
}
.delta.up { color: var(--dv-green); }
.delta.down { color: var(--dv-red); }
.delta.flat { color: var(--dv-dim); }
.corner {
  position: absolute;
  right: -1px;
  bottom: -1px;
  width: 16px;
  height: 16px;
  background: linear-gradient(135deg, transparent 48%, rgba(34, 211, 238, 0.5) 50%, transparent 54%);
}
</style>
