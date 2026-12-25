<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ListOrdered } from '@lucide/vue'

// The steps from a mailbox to the decisions. The keys are written out, so the check for unused keys sees them.
const { t } = useI18n()
const steps = [
  { title: 'how.connect.title', text: 'how.connect.text' },
  { title: 'how.open.title', text: 'how.open.text' },
  { title: 'how.decide.title', text: 'how.decide.text' },
]
</script>

<template>
  <section aria-labelledby="how" class="section-edge px-4 py-20 sm:px-6 sm:py-28">
    <SectionHeading
      id="how"
      :eyebrow="t('how.eyebrow')"
      :icon="ListOrdered"
      :title="t('how.title')"
      :intro="t('how.intro')"
    />
    <ol class="mx-auto mt-14 grid max-w-5xl gap-8 md:grid-cols-3">
      <li v-for="(step, index) in steps" :key="step.title" class="flex flex-col gap-3">
        <span
          class="flex size-9 items-center justify-center rounded-full border text-sm font-semibold tabular-nums text-primary"
          aria-hidden="true"
          >{{ index + 1 }}</span
        >
        <h3 class="text-lg font-semibold">{{ t(step.title) }}</h3>
        <p class="text-muted-foreground">{{ t(step.text) }}</p>
      </li>
    </ol>
  </section>
</template>
