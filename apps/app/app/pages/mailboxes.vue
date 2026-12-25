<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Plus } from '@lucide/vue'
import type { Mailbox } from '@mail-manager/api-client'

const { t } = useI18n()
useHead({ title: () => t('nav.mailboxes') })
const route = useRoute()
const router = useRouter()
const notify = useNotify()
const { syncMailbox, deleteMailbox } = useMutations()

const query = useMailboxesQuery()
const mailboxes = computed(() => query.data.value ?? [])
const status = useViewState(query, () => mailboxes.value.length)

// The dialog to connect is in the address, so that other pages can lead to it.
const connecting = computed({
  get: () => route.query.connect === '1',
  set: (value: boolean) => {
    void router.replace({ query: { ...route.query, connect: value ? '1' : undefined } })
  },
})
const selected = ref<Mailbox | null>(null)
const changingPassword = ref(false)
const choosingFolders = ref(false)
const removing = ref(false)
const settingReplies = ref(false)

function select(mailbox: Mailbox, dialog: 'password' | 'folders' | 'replies' | 'remove') {
  selected.value = mailbox
  if (dialog === 'password') changingPassword.value = true
  if (dialog === 'folders') choosingFolders.value = true
  if (dialog === 'replies') settingReplies.value = true
  if (dialog === 'remove') removing.value = true
}

async function sync(mailbox: Mailbox) {
  try {
    await syncMailbox.mutateAsync(mailbox.id)
    notify.success(t('mailboxes.syncStarted', { name: mailbox.name }))
  } catch (error) {
    notify.failure(error)
  }
}

async function remove() {
  if (!selected.value) return
  try {
    await deleteMailbox.mutateAsync(selected.value.id)
    notify.success(t('mailboxes.remove.done'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <div class="max-w-3xl">
    <ViewFrame
      :title="t('nav.mailboxes')"
      :description="t('mailboxes.intro')"
      :status="status"
      :error="query.error.value"
      :empty-title="t('mailboxes.empty.title')"
      :empty-text="t('mailboxes.empty.text')"
      @retry="query.refetch()"
    >
      <template #filters>
        <UiButton v-if="status === 'content'" class="max-md:h-11" @click="connecting = true">
          <Plus aria-hidden="true" />
          {{ t('mailboxes.connect.action') }}
        </UiButton>
      </template>
      <template #empty-action>
        <UiButton class="max-md:h-11" @click="connecting = true">
          <Plus aria-hidden="true" />
          {{ t('mailboxes.connect.action') }}
        </UiButton>
      </template>
      <ul class="flex flex-col gap-4">
        <MailboxCard
          v-for="mailbox in mailboxes"
          :key="mailbox.id"
          :mailbox="mailbox"
          :busy="syncMailbox.isLoading.value"
          @password="select(mailbox, 'password')"
          @folders="select(mailbox, 'folders')"
          @replies="select(mailbox, 'replies')"
          @remove="select(mailbox, 'remove')"
          @sync="sync(mailbox)"
        />
      </ul>
      <template #dialogs>
        <MailboxConnectDialog v-model:open="connecting" />
        <MailboxPasswordDialog v-model:open="changingPassword" :mailbox="selected" />
        <MailboxFoldersDialog v-model:open="choosingFolders" :mailbox="selected" />
        <MailboxRepliesDialog v-model:open="settingReplies" :mailbox="selected" />
        <ConfirmDialog
          v-model:open="removing"
          :title="t('mailboxes.remove.title', { name: selected?.name ?? '' })"
          :description="t('mailboxes.remove.text')"
          :confirm-label="t('mailboxes.remove.action')"
          @confirm="remove"
        />
      </template>
    </ViewFrame>
  </div>
</template>
