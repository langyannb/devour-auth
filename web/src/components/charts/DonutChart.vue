<script setup lang="ts">
import { computed } from 'vue'

interface Item {
  label: string
  value: number
  color: string
}

const props = withDefaults(defineProps<{ items: Item[]; theme?: 'light' | 'dark' }>(), { theme: 'light' })
const isDark = computed(() => props.theme === 'dark')

const R = 42
const C = 2 * Math.PI * R
const total = computed(() => props.items.reduce((n, i) => n + i.value, 0))

const segments = computed(() => {
  let acc = 0
  return props.items.map((i) => {
    const part = total.value > 0 ? i.value / total.value : 0
    const seg = { ...i, dash: part * C, offset: acc, pct: Math.round(part * 100) }
    acc += part * C
    return seg
  })
})
</script>

<template>
  <div class="donut" :class="{ dark: isDark }">
    <svg viewBox="0 0 120 120" class="ring">
      <circle cx="60" cy="60" :r="R" fill="none" :stroke="isDark ? '#14243c' : '#eef1f0'" stroke-width="14" />
      <circle
        v-for="(s, i) in segments"
        :key="i"
        cx="60"
        cy="60"
        :r="R"
        fill="none"
        :stroke="s.color"
        stroke-width="14"
        :stroke-dasharray="`${s.dash} ${C - s.dash}`"
        :stroke-dashoffset="-s.offset"
        transform="rotate(-90 60 60)"
        class="seg"
        :style="isDark ? { filter: `drop-shadow(0 0 4px ${s.color})` } : undefined"
      >
        <title>{{ s.label }}：{{ s.value }}（{{ s.pct }}%）</title>
      </circle>
      <text x="60" y="56" text-anchor="middle" class="total">{{ total }}</text>
      <text x="60" y="72" text-anchor="middle" class="cap">总数</text>
    </svg>
    <ul class="legend">
      <li v-for="(s, i) in segments" :key="i">
        <i :style="{ background: s.color }"></i>
        <span class="label">{{ s.label }}</span>
        <span class="val">{{ s.value }}</span>
        <span class="pct">{{ s.pct }}%</span>
      </li>
    </ul>
    <div v-if="isDark" class="bars" :class="{ 'cols-2': segments.length > 3 }">
      <div v-for="(s, i) in segments" :key="i" class="bar-row">
        <i class="bar-dot" :style="{ background: s.color, boxShadow: `0 0 6px ${s.color}` }" />
        <span class="bar-label">{{ s.label }}</span>
        <span class="bar-track">
          <i :style="{ width: s.pct + '%', background: s.color, boxShadow: `0 0 8px -1px ${s.color}` }" />
        </span>
        <span class="bar-num">{{ s.value }}</span>
        <span class="bar-pct">{{ s.pct }}%</span>
      </div>
    </div>
  </div>
</template>

<style scoped>
.donut { display: flex; align-items: center; gap: 18px; flex-wrap: wrap; }
.ring { width: 132px; height: 132px; flex: 0 0 auto; }
.seg { transition: stroke-dasharray 0.4s ease; }
.total { font-size: 16px; font-weight: 700; fill: #12151c; }
.cap { font-size: 9px; fill: #98a2b3; }
.legend { flex: 1; min-width: 140px; list-style: none; margin: 0; padding: 0; }
.legend li { display: flex; align-items: center; gap: 7px; font-size: 13px; padding: 4px 0; }
.legend i { width: 8px; height: 8px; border-radius: 2px; flex: 0 0 auto; }
.legend .label { color: #475467; }
.legend .val { margin-left: auto; font-weight: 600; font-variant-numeric: tabular-nums; }
.legend .pct { color: #98a2b3; font-size: 12px; width: 38px; text-align: right; }

.donut.dark {
  width: 100%;
  height: 100%;
  flex-direction: column;
  flex-wrap: nowrap;
  justify-content: flex-start;
  align-items: center;
  gap: 8px;
}
.donut.dark .ring { width: 150px; height: 150px; }
.donut.dark .legend { display: none; }
.donut.dark .bars {
  flex: 1;
  width: 100%;
  min-height: 0;
  display: grid;
  grid-template-columns: 1fr;
  align-content: center;
  gap: 4px 16px;
}
.donut.dark .bars.cols-2 { grid-template-columns: repeat(2, minmax(0, 1fr)); }
.donut.dark .bar-row {
  display: grid;
  grid-template-columns: 8px 52px minmax(0, 1fr) 36px 36px;
  align-items: center;
  gap: 6px;
  height: 24px;
  font-size: 11px;
}
.donut.dark .bar-dot { width: 7px; height: 7px; border-radius: 50%; }
.donut.dark .bar-label {
  color: #9fc0e2;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.donut.dark .bar-track {
  height: 5px;
  border-radius: 99px;
  background: #14243c;
  overflow: hidden;
}
.donut.dark .bar-track i {
  display: block;
  height: 100%;
  border-radius: 99px;
  transition: width 0.45s ease;
}
.donut.dark .bar-num {
  color: #e6f2ff;
  font-family: var(--dv-mono, ui-monospace, monospace);
  font-weight: 600;
  text-align: right;
  font-variant-numeric: tabular-nums;
}
.donut.dark .bar-pct {
  color: #5f82a8;
  font-family: var(--dv-mono, ui-monospace, monospace);
  text-align: right;
  font-variant-numeric: tabular-nums;
}
.donut.dark .total { fill: #e6f2ff; }
.donut.dark .cap { fill: #5f82a8; }

@media (max-width: 640px) {
  .donut.dark .ring { width: 110px; height: 110px; }
  .donut.dark .bars,
  .donut.dark .bars.cols-2 { grid-template-columns: 1fr; gap: 2px; }
  .donut.dark .bar-row {
    grid-template-columns: 5px 44px minmax(0, 1fr) 26px 30px;
    gap: 4px;
    height: 18px;
    font-size: 10px;
  }
}
</style>
