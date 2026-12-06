<script setup lang="ts">
// 满屏深色容器：网格 + 双色光晕 + 扫描线，内容放默认插槽。
// 刻意不用 dv-full-screen-container，避免它把页面锁成 1920×1080 缩放。
</script>

<template>
  <section class="dv-screen">
    <div class="dv-bg" aria-hidden="true">
      <i class="glow g1" />
      <i class="glow g2" />
      <i class="grid" />
      <i class="scan" />
    </div>
    <div class="dv-inner">
      <slot />
    </div>
  </section>
</template>

<style scoped>
.dv-screen {
  position: relative;
  isolation: isolate;
  min-height: calc(100vh - 56px);
  padding: 18px 20px 24px;
  overflow: hidden;
  color: var(--dv-text);
  background:
    radial-gradient(120% 80% at 50% -10%, #10253f 0%, transparent 60%),
    radial-gradient(80% 60% at 100% 100%, rgba(91, 33, 182, 0.22) 0%, transparent 60%),
    var(--dv-bg);
}
.dv-bg {
  position: absolute;
  inset: 0;
  z-index: -1;
  pointer-events: none;
}
.glow {
  position: absolute;
  width: 620px;
  height: 620px;
  border-radius: 50%;
  filter: blur(80px);
  opacity: 0.26;
}
.g1 {
  top: -280px;
  left: -180px;
  background: radial-gradient(circle, #1e6fa8, transparent 66%);
}
.g2 {
  right: -240px;
  bottom: -320px;
  background: radial-gradient(circle, #5b21b6, transparent 66%);
}
.grid {
  position: absolute;
  inset: 0;
  background-image:
    linear-gradient(rgba(34, 211, 238, 0.07) 1px, transparent 1px),
    linear-gradient(90deg, rgba(34, 211, 238, 0.07) 1px, transparent 1px);
  background-size: 44px 44px;
  -webkit-mask-image: radial-gradient(120% 90% at 50% 0%, #000 35%, transparent 100%);
  mask-image: radial-gradient(120% 90% at 50% 0%, #000 35%, transparent 100%);
}
.scan {
  position: absolute;
  inset: 0 0 auto 0;
  height: 120px;
  background: linear-gradient(180deg, transparent, rgba(34, 211, 238, 0.1), transparent);
  animation: dv-scan 9s linear infinite;
}
.dv-inner {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

@media (max-width: 900px) {
  .dv-screen {
    min-height: calc(100vh - 52px);
    padding: 14px 12px 20px;
  }
}
</style>
