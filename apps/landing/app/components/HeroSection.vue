<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ArrowRight } from '@lucide/vue'

const { t } = useI18n()
const links = useSiteLinks()
</script>

<template>
  <section class="hero px-4 pt-14 pb-16 sm:px-6 sm:pt-24 sm:pb-28">
    <HeroBackdrop />
    <div class="mx-auto max-w-3xl text-center">
      <p class="text-sm font-medium text-primary">{{ t('hero.eyebrow') }}</p>
      <h1 class="mt-4 text-4xl font-semibold tracking-tighter text-balance sm:text-5xl lg:text-6xl">
        {{ t('hero.title') }}
      </h1>
      <p class="mx-auto mt-6 max-w-2xl text-lg text-muted-foreground text-pretty sm:text-xl">
        {{ t('hero.lead') }}
      </p>
      <RunSwitch class="mt-8 text-left" />
      <div class="mt-8 flex flex-wrap items-center justify-center gap-3">
        <UiButton v-if="links.start" as-child size="lg">
          <a :href="links.start">{{ t('hero.start') }}<ArrowRight aria-hidden="true" /></a>
        </UiButton>
        <UiButton v-if="links.repository" as-child size="lg" variant="outline" class="bg-background/70">
          <a :href="links.repository"><GithubMark />{{ t('hero.source') }}</a>
        </UiButton>
      </div>
    </div>
    <DayScreenshot class="mx-auto mt-14 max-w-5xl" />
  </section>
</template>
