<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Archive, CircleAlert, FolderInput, ListFilter, MailOpen } from '@lucide/vue'
import type { ActionKind, Mailbox, Message } from '@mail-manager/api-client'

// The actions of the person's own choice on one message.
const props = defineProps<{ message: Message; mailbox?: Mailbox }>()
const { t } = useI18n()
const localePath = useLocalePath()
const notify = useNotify()
const { actOnMessage } = useMutations()

const folders = useFoldersQuery(
  () => props.message.mailbox_id,
  () => props.message.in_inbox,
)
const list = computed(() => folders.data.value)
const folder = ref('')
const options = computed(() => [
  { value: '', label: t('message.actions.chooseFolder') },
  ...(list.value?.items.map((item) => ({ value: item.name, label: item.name })) ?? []),
])
// A decided action that the server has not finished yet. A second one is refused.
const running = computed(() => props.message.action?.state === 'confirmed')
const busy = computed(() => actOnMessage.isLoading.value || running.value)

const ruling = ref(false)
const rule = computed(() => ruleFromMessage(props.message))

async function act(kind: ActionKind) {
  try {
    await actOnMessage.mutateAsync({
      id: props.message.id,
      action: { kind, ...(kind === 'move' ? { target_folder: folder.value } : {}) },
    })
    notify.success(t('message.proposal.confirmed'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <section class="flex flex-col gap-3" aria-labelledby="actions-title">
    <h2 id="actions-title" class="font-semibold">{{ t('message.actions.title') }}</h2>
    <p v-if="!message.in_inbox" class="text-sm text-muted-foreground">{{ t('message.actions.gone') }}</p>
    <div v-else-if="!list && folders.error.value" class="flex flex-col gap-3">
      <UiAlert variant="destructive" role="alert">
        <CircleAlert />
        <UiAlertDescription>{{ t(errorMessageKey(folders.error.value)) }}</UiAlertDescription>
      </UiAlert>
      <div>
        <UiButton variant="outline" size="sm" class="max-md:h-11" @click="folders.refetch()">
          {{ t('states.error.retry') }}
        </UiButton>
      </div>
    </div>
    <div v-else-if="!list" role="status">
      <span class="sr-only">{{ t('states.loading') }}</span>
      <UiSkeleton class="h-11" />
    </div>
    <template v-else>
      <p v-if="running" class="text-sm text-muted-foreground">{{ t('message.actions.running') }}</p>
      <div class="flex flex-wrap gap-2">
        <UiButton
          v-if="list.move_supported"
          variant="outline"
          class="max-md:h-11"
          :disabled="busy"
          @click="act('archive')"
        >
          <Archive aria-hidden="true" />
          {{ t('message.actions.archive') }}
        </UiButton>
        <UiButton variant="outline" class="max-md:h-11" :disabled="busy" @click="act('mark_read')">
          <MailOpen aria-hidden="true" />
          {{ t('message.actions.markRead') }}
        </UiButton>
      </div>
      <p v-if="!list.move_supported" class="text-sm text-muted-foreground">
        {{ t('message.actions.noMove') }}
      </p>
      <p v-else-if="mailbox && !mailbox.archive_folder" class="text-sm text-muted-foreground">
        {{ t('message.actions.noArchive') }}
        <NuxtLink :to="localePath('/mailboxes')" class="underline underline-offset-4">
          {{ t('day.empty.action') }}
        </NuxtLink>
      </p>
      <form
        v-if="list.move_supported"
        class="flex flex-wrap items-end gap-2"
        @submit.prevent="folder && act('move')"
      >
        <div class="min-w-0 flex-1 basis-56">
          <SelectField v-model="folder" :label="t('message.actions.folder')" :options="options" />
        </div>
        <UiButton type="submit" variant="outline" class="max-md:h-11" :disabled="busy || !folder">
          <FolderInput aria-hidden="true" />
          {{ t('message.actions.move') }}
        </UiButton>
      </form>
    </template>
    <div>
      <UiButton
        variant="outline"
        class="h-auto min-h-9 whitespace-normal max-md:min-h-11"
        @click="ruling = true"
      >
        <ListFilter aria-hidden="true" />
        {{ t('rules.fromMessage') }}
      </UiButton>
    </div>
    <RuleDialog v-if="ruling" v-model:open="ruling" :initial="rule" />
  </section>
</template>
