<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { t } = useI18n()
const session = useSessionStore()
const notify = useNotify()
const { updateMe } = useMutations()

const zone = ref(session.me?.time_zone ?? 'UTC')
const options = computed(() =>
  timeZones(session.me?.time_zone ?? 'UTC').map((value) => ({ value, label: value })),
)

async function save() {
  try {
    session.set(await updateMe.mutateAsync({ time_zone: zone.value }))
    notify.success(t('settings.timeZone.done'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <UiCard>
    <UiCardHeader>
      <h2 class="leading-none font-semibold">{{ t('settings.timeZone.title') }}</h2>
      <UiCardDescription>{{ t('settings.timeZone.text') }}</UiCardDescription>
    </UiCardHeader>
    <UiCardContent>
      <form class="flex flex-wrap items-end gap-2" @submit.prevent="save">
        <div class="min-w-0 flex-1 basis-56">
          <SelectField v-model="zone" :label="t('settings.timeZone.field')" :options="options" />
        </div>
        <UiButton type="submit" class="max-md:h-11" :disabled="updateMe.isLoading.value">
          {{ t('settings.timeZone.save') }}
        </UiButton>
      </form>
    </UiCardContent>
  </UiCard>
</template>
