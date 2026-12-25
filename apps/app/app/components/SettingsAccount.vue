<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { t } = useI18n()
const session = useSessionStore()
</script>

<template>
  <UiCard>
    <UiCardHeader>
      <h2 class="leading-none font-semibold">{{ t('settings.account.title') }}</h2>
      <UiCardDescription>{{ t('settings.account.text') }}</UiCardDescription>
    </UiCardHeader>
    <UiCardContent>
      <dl class="grid gap-x-6 gap-y-2 text-sm sm:grid-cols-[10rem_1fr]">
        <dt class="text-muted-foreground">{{ t('settings.account.name') }}</dt>
        <dd class="break-words">{{ session.me?.name || t('settings.account.none') }}</dd>
        <dt class="text-muted-foreground">{{ t('settings.account.email') }}</dt>
        <dd class="break-words">{{ session.me?.email || t('settings.account.none') }}</dd>
      </dl>
    </UiCardContent>
  </UiCard>
</template>
