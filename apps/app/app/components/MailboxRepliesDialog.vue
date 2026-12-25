<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert } from '@lucide/vue'
import type { Mailbox, Schemas } from '@mail-manager/api-client'

const props = defineProps<{ mailbox: Mailbox | null }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const notify = useNotify()
const { updateMailbox } = useMutations()

const folders = useFoldersQuery(() => props.mailbox?.id ?? '', open)
const list = computed(() => folders.data.value)
const options = computed(() => [
  { value: '', label: t('mailboxes.noFolder') },
  ...(props.mailbox && list.value ? draftsFolderNames(list.value.items, props.mailbox) : []).map((name) => ({
    value: name,
    label: name,
  })),
])

const address = ref('')
const drafts = ref('')
const error = ref<string>()
const failure = shallowRef<unknown>(null)

watch(open, (value) => {
  if (!value) return
  address.value = props.mailbox?.sender_address ?? ''
  drafts.value = props.mailbox?.drafts_folder ?? ''
  error.value = undefined
  failure.value = null
})

async function submit() {
  if (!props.mailbox) return
  failure.value = null
  error.value = checkSenderAddress(address.value)
  if (error.value) return
  // Only what was changed is sent: an address that comes from the user name is not stored by this,
  // and the address can be changed while the folders cannot be read.
  const changes: Schemas['MailboxUpdate'] = {}
  if (address.value !== (props.mailbox.sender_address ?? '')) changes.sender_address = address.value.trim()
  if (drafts.value !== (props.mailbox.drafts_folder ?? '')) changes.drafts_folder = drafts.value
  try {
    await updateMailbox.mutateAsync({ id: props.mailbox.id, changes })
    open.value = false
    notify.success(t('mailboxes.replies.done'))
  } catch (cause) {
    failure.value = cause
  }
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="t('mailboxes.replies.title', { name: mailbox?.name ?? '' })"
    :description="t('mailboxes.replies.text')"
    :submit-label="t('mailboxes.replies.save')"
    :busy="updateMailbox.isLoading.value"
    :failure="failure"
    @submit="submit"
  >
    <TextField
      v-model="address"
      :label="t('mailboxes.senderAddress')"
      :hint="t('mailboxes.replies.addressHint')"
      :error="error"
      :maxlength="320"
    />
    <UiAlert v-if="!list && folders.error.value" variant="destructive" role="alert">
      <CircleAlert />
      <UiAlertDescription>
        <p>{{ t(errorMessageKey(folders.error.value)) }}</p>
        <UiButton type="button" variant="outline" size="sm" class="mt-3" @click="folders.refetch()">
          {{ t('states.error.retry') }}
        </UiButton>
      </UiAlertDescription>
    </UiAlert>
    <div v-else-if="!list" role="status">
      <span class="sr-only">{{ t('states.loading') }}</span>
      <UiSkeleton class="h-16" />
    </div>
    <SelectField
      v-else
      v-model="drafts"
      :label="t('mailboxes.draftsFolder')"
      :hint="t('mailboxes.replies.folderHint')"
      :options="options"
    />
  </FormDialog>
</template>
