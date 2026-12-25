<script setup>
import { ref } from 'vue'
const active = ref(0)
const names = ['$client', '$body']
const values = ['queue', 'encode(a, b)']
</script>

<template>
  <section aria-label="Capture example">
    <p>Trace a capture through the rewrite</p>
    <div v-for="(label, i) in ['Pattern', 'Input', 'Output']" :key="label">
      <span>{{ label }}</span>
      <code><button :aria-pressed="active === 0" @click="active=0" @focus="active=0" @mouseenter="active=0">{{ i ? values[0] : names[0] }}</button>.{{ i === 2 ? 'publish' : 'send' }}(<button :aria-pressed="active === 1" @click="active=1" @focus="active=1" @mouseenter="active=1">{{ i ? values[1] : names[1] }}</button>)</code>
    </div>
    <p aria-live="polite">{{ active ? 'The entire call encode(a, b) is one argument, even with the comma inside it.' : 'The receiver queue moves into the new call unchanged. Select the argument to trace it.' }}</p>
  </section>
</template>

<style scoped>
section { border:1px solid var(--vp-c-divider); border-radius:12px; padding:16px 20px; margin:20px 0; }
div { display:flex; align-items:baseline; gap:8px; flex-wrap:wrap; margin:8px 0; }
span { width:70px; color:var(--vp-c-text-2); font-size:14px; }
section code { color:inherit; background:none; padding:0; font-size:14px; }
button { font:inherit; border-bottom:1px dashed var(--vp-c-brand-1); }
button[aria-pressed=true] { background:var(--vp-c-brand-soft); color:var(--vp-c-brand-1); border-bottom-style:solid; }
section p { font-size:14px; margin:0 0 12px; font-weight:600; }
section p:last-child { font-weight:400; color:var(--vp-c-text-2); margin:16px 0 0; line-height:1.55; }
@media(max-width:540px){ span { width:100% } section code { font-size:13px } }
</style>
