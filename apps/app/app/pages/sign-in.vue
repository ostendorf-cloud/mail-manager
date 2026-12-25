<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert, LogIn } from '@lucide/vue'

definePageMeta({ layout: 'blank' })

const { t, locale } = useI18n()
const route = useRoute()
const { $settings } = useNuxtApp()
useHead({ title: () => t('signIn.title') })

// The API sends the browser back with the reason of a refused sign-in.
const reasons: Record<string, string> = {
  not_allowed: messageKey('signIn.error.notAllowed'),
  failed: messageKey('signIn.error.failed'),
  unavailable: messageKey('signIn.error.unavailable'),
}
const reason = computed(() => reasons[String(route.query.error ?? '')] ?? null)
const target = computed(() => `${$settings.api_url}/v1/auth/login?locale=${locale.value}`)
</script>

<template>
  <section class="flex flex-col gap-6">
    <h1 tabindex="-1" class="text-xl font-semibold outline-none">{{ t('signIn.title') }}</h1>
    <UiAlert v-if="reason" variant="destructive" role="alert">
      <CircleAlert />
      <UiAlertDescription>{{ t(reason) }}</UiAlertDescription>
    </UiAlert>
    <p class="text-muted-foreground">{{ t('signIn.text') }}</p>
    <div>
      <UiButton as-child class="max-md:h-11">
        <a :href="target">
          <LogIn aria-hidden="true" />
          {{ t('signIn.button') }}
        </a>
      </UiButton>
    </div>
    <LegalLinks />
  </section>
</template>
