<template>
  <button v-if="visible" type="button" class="back-top" aria-label="回到顶部" title="回到顶部" @click="toTop">
    <svg width="21" height="21" viewBox="0 0 24 24" fill="none" stroke="currentColor"
      stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
      <path d="M5 4h14M6 14l6-6 6 6M12 8v13" />
    </svg>
  </button>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'

const visible = ref(false)
function update() {
  visible.value = window.scrollY > 360
}
function toTop() {
  window.scrollTo({ top: 0, behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth' })
}
onMounted(() => {
  update()
  window.addEventListener('scroll', update, { passive: true })
})
onUnmounted(() => window.removeEventListener('scroll', update))
</script>

<style scoped>
.back-top {
  position: fixed;
  z-index: 998;
  right: max(16px, env(safe-area-inset-right));
  bottom: max(16px, env(safe-area-inset-bottom));
  width: 44px;
  height: 44px;
  display: grid;
  place-items: center;
  border: 1px solid #e5e5e8;
  border-radius: 50%;
  background: white;
  color: #171717;
  box-shadow: 0 4px 18px #0001;
  cursor: pointer;
}
.back-top.above-upload { bottom: calc(max(16px, env(safe-area-inset-bottom)) + 56px); }
@media (hover: hover) {
  .back-top:hover { color: white; background: #171717; }
}
</style>
