<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { locale, t } = useI18n()
const base = useRuntimeConfig().app.baseURL

useHead({
  htmlAttrs: { lang: locale },
  titleTemplate: (title) => (title ? `${title} - ${t('app.name')}` : t('app.name')),
  // The base path comes from the runtime config: the image builds with a placeholder and runs under a path.
  link: [
    { rel: 'icon', type: 'image/svg+xml', href: `${base}favicon.svg` },
    // With these an iPhone or iPad can put the app on its home screen, which web push needs there.
    { rel: 'manifest', href: `${base}manifest.json` },
    { rel: 'apple-touch-icon', href: `${base}icons/apple-touch-icon.png` },
  ],
})
</script>

<template>
  <NuxtRouteAnnouncer />
  <NuxtLayout>
    <NuxtPage />
  </NuxtLayout>
</template>
