<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// A screenshot of the day page in a window frame, in the language and the color mode of the page. The
// pictures are written by apps/app/e2e/screenshot.ts from the web app with example data. The size
// is fixed, so nothing moves when a picture arrives. A hidden lazy picture is not loaded.
const { t, locale } = useI18n()
const base = useRuntimeConfig().app.baseURL.replace(/\/$/, '')
const source = (mode: 'light' | 'dark') => `${base}/day-${locale.value}-${mode}.png`
</script>

<template>
  <figure class="overflow-hidden rounded-xl border bg-card shadow-lg">
    <div class="flex gap-1.5 border-b px-4 py-3" aria-hidden="true">
      <span v-for="dot in 3" :key="dot" class="size-2.5 rounded-full bg-input" />
    </div>
    <img
      v-for="mode in ['light', 'dark'] as const"
      :key="mode"
      :class="[`shot-${mode}`, 'h-auto w-full']"
      :src="source(mode)"
      :alt="t('hero.screenshot')"
      width="1920"
      height="1200"
      loading="lazy"
      decoding="async"
    />
  </figure>
</template>
