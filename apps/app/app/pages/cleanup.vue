<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert } from '@lucide/vue'
import type { Sender } from '@mail-manager/api-client'

const { t } = useI18n()
useHead({ title: () => t('nav.cleanup') })
const route = useRoute()
const router = useRouter()
const localePath = useLocalePath()

const query = useMailboxesQuery()
const mailboxes = computed(() => query.data.value ?? [])
const status = useViewState(query, () => mailboxes.value.length)

// The chosen mailbox is in the address. An unknown one shows the first.
const mailbox = computed(
  () => mailboxes.value.find((box) => box.id === route.query.mailbox) ?? mailboxes.value[0],
)
const chosen = computed({
  get: () => mailbox.value?.id ?? '',
  set: (value: string) => {
    void router.replace({ query: { ...route.query, mailbox: value } })
  },
})
const options = computed(() => mailboxes.value.map((box) => ({ value: box.id, label: box.name })))

const scan = useScanQuery(chosen)
const finished = computed(() => scan.data.value?.finished)

const sender = ref<Sender | null>(null)
const cleaning = ref(false)
const unsubscribing = ref(false)

function clean(value: Sender | null) {
  sender.value = value
  cleaning.value = true
}

function unsubscribe(value: Sender) {
  sender.value = value
  unsubscribing.value = true
}
</script>

<template>
  <div class="max-w-3xl">
    <ViewFrame
      :title="t('nav.cleanup')"
      :description="t('cleanup.intro')"
      :status="status"
      :error="query.error.value"
      :empty-title="t('cleanup.noMailbox.title')"
      :empty-text="t('cleanup.noMailbox.text')"
      @retry="query.refetch()"
    >
      <template #filters>
        <SelectField
          v-if="mailboxes.length > 1"
          v-model="chosen"
          :label="t('message.mailbox')"
          :options="options"
        />
      </template>
      <template #empty-action>
        <UiButton as-child class="max-md:h-11">
          <NuxtLink :to="localePath('/mailboxes?connect=1')">{{ t('mailboxes.connect.action') }}</NuxtLink>
        </UiButton>
      </template>
      <div v-if="mailbox" class="flex flex-col gap-8">
        <UiAlert v-if="mailbox.state === 'sign_in_failed'" variant="destructive" role="alert">
          <CircleAlert />
          <UiAlertDescription>{{ t('errors.code.signInFailed') }}</UiAlertDescription>
        </UiAlert>
        <ScanStatus :mailbox="mailbox" />
        <CleanupList :mailbox-id="mailbox.id" />
        <template v-if="finished">
          <div>
            <UiButton variant="outline" class="max-md:h-11" @click="clean(null)">
              {{ t('cleanup.older') }}
            </UiButton>
          </div>
          <SenderList :mailbox-id="mailbox.id" @clean="clean" @unsubscribe="unsubscribe" />
        </template>
      </div>
      <template #dialogs>
        <CleanupDialog v-model:open="cleaning" :mailbox="mailbox ?? null" :sender="sender" />
        <UnsubscribeDialog v-model:open="unsubscribing" :sender="sender" />
      </template>
    </ViewFrame>
  </div>
</template>
