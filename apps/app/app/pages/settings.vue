<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { t } = useI18n()
useHead({ title: () => t('nav.settings') })
</script>

<template>
  <section class="flex max-w-3xl flex-col gap-6">
    <h1 tabindex="-1" class="text-xl font-semibold outline-none">{{ t('nav.settings') }}</h1>
    <SettingsAccount />
    <SettingsTimeZone />
    <SettingsAppearance />
    <SettingsNotifications />
    <SettingsDelete />
  </section>
</template>
