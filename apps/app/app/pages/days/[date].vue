<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ChevronLeft, ChevronRight, CircleAlert, Info, Mail } from '@lucide/vue'
import { groups, type Group } from '@mail-manager/api-client'

definePageMeta({ validate: (route) => isDay(String(route.params.date)) })

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const localePath = useLocalePath()
const session = useSessionStore()
const { day: formatDay } = useFormat()

const date = computed(() => String(route.params.date))
const today = computed(() => dayIn(session.me?.time_zone ?? 'UTC'))
const title = computed(() =>
  date.value === today.value ? t('day.today', { date: formatDay(date.value) }) : formatDay(date.value),
)
useHead({ title })

const query = useDayQuery(date)
const day = computed(() => (query.data.value?.date === date.value ? query.data.value : undefined))
const total = computed(() => Object.values(day.value?.counts ?? {}).reduce((sum, n) => sum + n, 0))
const connected = computed(() => (day.value?.mailboxes.length ?? 0) > 0)
const status = computed(() =>
  day.value
    ? connected.value && total.value > 0
      ? 'content'
      : 'empty'
    : query.status.value === 'error'
      ? 'error'
      : 'loading',
)
const shown = computed(() =>
  groups.filter((group) => group !== 'not_summarized' || (day.value?.counts.not_summarized ?? 0) > 0),
)
const troubled = computed(
  () => day.value?.mailboxes.filter((box) => box.state === 'sign_in_failed' || box.error_code) ?? [],
)

// The open lists are in the address, so that a reload and the way back show the same.
const openLists = computed({
  get: () => [route.query.list ?? []].flat().filter((value): value is string => typeof value === 'string'),
  set: (value: string[]) => {
    void router.replace({ query: { ...route.query, list: value } })
  },
})

const listsOf = (group: Group) => (group === 'automated' ? day.value?.lists : undefined)
const link = (value: string) => localePath(`/days/${value}`)
</script>

<template>
  <ViewFrame
    :title="title"
    :status="status"
    :error="query.error.value"
    :empty-title="connected ? t('day.empty.title') : t('day.noMailbox.title')"
    :empty-text="connected ? t('day.empty.text') : t('day.noMailbox.text')"
    @retry="query.refetch()"
  >
    <template #filters>
      <nav :aria-label="t('day.nav')" class="flex gap-2">
        <UiButton as-child variant="outline" size="sm" class="max-md:h-11">
          <NuxtLink :to="link(addDays(date, -1))">
            <ChevronLeft aria-hidden="true" />
            {{ t('day.before') }}
          </NuxtLink>
        </UiButton>
        <UiButton v-if="date < today" as-child variant="outline" size="sm" class="max-md:h-11">
          <NuxtLink :to="link(addDays(date, 1))">
            {{ t('day.after') }}
            <ChevronRight aria-hidden="true" />
          </NuxtLink>
        </UiButton>
      </nav>
    </template>
    <template #empty-action>
      <UiButton v-if="!connected" as-child class="max-md:h-11">
        <NuxtLink :to="localePath({ path: '/mailboxes', query: { connect: '1' } })">
          <Mail aria-hidden="true" />
          {{ t('mailboxes.connect.action') }}
        </NuxtLink>
      </UiButton>
      <UiButton v-else as-child variant="outline" class="max-md:h-11">
        <NuxtLink :to="localePath('/mailboxes')">{{ t('day.empty.action') }}</NuxtLink>
      </UiButton>
    </template>

    <UiAlert v-if="troubled.length > 0" variant="destructive" role="alert">
      <CircleAlert />
      <UiAlertTitle>{{ t('day.mailboxProblem') }}</UiAlertTitle>
      <UiAlertDescription>
        <p v-for="box in troubled" :key="box.id">
          <bdi class="font-medium">{{ box.name }}</bdi>: {{ t(codeMessageKey(box.error_code ?? box.state)) }}
        </p>
        <NuxtLink :to="localePath('/mailboxes')" class="underline underline-offset-4">
          {{ t('day.empty.action') }}
        </NuxtLink>
      </UiAlertDescription>
    </UiAlert>
    <p class="flex items-start gap-2 text-sm text-muted-foreground">
      <Info class="mt-0.5 size-4 shrink-0" aria-hidden="true" />
      {{ t('day.modelNote') }}
    </p>
    <div class="flex flex-col gap-10">
      <AutomaticSection v-if="day && day.automatic.length > 0" :date="date" :entries="day.automatic" />
      <MessageGroup
        v-for="group in shown"
        :key="`${date}-${group}`"
        v-model:open-lists="openLists"
        :date="date"
        :group="group"
        :count="day?.counts[group] ?? 0"
        :lists="listsOf(group)"
      />
    </div>
  </ViewFrame>
</template>
