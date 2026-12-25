<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import {
  cleanupKinds,
  type Cleanup,
  type CleanupKind,
  type Mailbox,
  type Sender,
} from '@mail-manager/api-client'

// A cleanup in two steps: choose what happens to which mails, then see their number and a sample
// and confirm. Without a sender it is about all mail older than a date.
const props = defineProps<{ mailbox: Mailbox | null; sender: Sender | null }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const { calendarDate, date: shortDate, number } = useFormat()
const notify = useNotify()
const { previewCleanup, confirmCleanup } = useMutations()

const folders = useFoldersQuery(() => props.mailbox?.id ?? '', open)
const list = computed(() => folders.data.value)
const moves = computed(() => list.value?.move_supported ?? false)
const trash = computed(() => list.value?.items.some((folder) => folder.trash) ?? false)
// Moving to the trash is "delete" only, which says what it does.
const targets = computed(() => (list.value?.items ?? []).filter((folder) => !folder.trash))

const possible = computed(() =>
  cleanupKinds.filter((kind) => {
    if (kind === 'mark_read') return true
    if (!moves.value) return false
    if (kind === 'archive') return !!props.mailbox?.archive_folder
    if (kind === 'delete') return trash.value
    return targets.value.length > 0
  }),
)
const kindOptions = computed(() =>
  possible.value.map((kind) => ({ value: kind, label: t(`cleanup.kind.${kind}`) })),
)
const folderOptions = computed(() => [
  { value: '', label: t('message.actions.chooseFolder') },
  ...targets.value.map((folder) => ({ value: folder.name, label: folder.name })),
])

const kind = ref<CleanupKind>('mark_read')
const folder = ref('')
const olderThan = ref('')
const folderError = ref<string>()
const dateError = ref<string>()
const failure = shallowRef<unknown>(null)
const preview = shallowRef<Cleanup | null>(null)
const asking = ref(false)

watch(open, (value) => {
  if (!value) return
  kind.value = 'mark_read'
  folder.value = ''
  olderThan.value = ''
  folderError.value = undefined
  dateError.value = undefined
  failure.value = null
})

async function submit() {
  if (!props.mailbox || !list.value) return
  folderError.value = kind.value === 'move' && !folder.value ? messageKey('form.required') : undefined
  dateError.value = !props.sender && !olderThan.value ? messageKey('form.required') : undefined
  if (folderError.value || dateError.value) return
  failure.value = null
  try {
    preview.value = await previewCleanup.mutateAsync({
      id: props.mailbox.id,
      cleanup: {
        kind: kind.value,
        ...(kind.value === 'move' ? { target_folder: folder.value } : {}),
        ...(props.sender ? { sender_id: props.sender.id } : {}),
        ...(olderThan.value ? { older_than: olderThan.value } : {}),
      },
    })
    open.value = false
    asking.value = true
  } catch (error) {
    failure.value = error
  }
}

async function confirm() {
  if (!preview.value) return
  try {
    await confirmCleanup.mutateAsync(preview.value.id)
    notify.success(t('cleanup.started'))
  } catch (error) {
    notify.failure(error)
  }
}

// The keys are declared with messageKey, so that the i18n check can see them.
const titles: Record<CleanupKind, string> = {
  archive: messageKey('bulk.archive.title'),
  move: messageKey('cleanup.confirm.move'),
  mark_read: messageKey('bulk.markRead.title'),
  delete: messageKey('cleanup.confirm.delete'),
}
const buttons: Record<CleanupKind, string> = {
  archive: messageKey('bulk.archive.button'),
  move: messageKey('message.actions.move'),
  mark_read: messageKey('bulk.markRead.button'),
  delete: messageKey('cleanup.kind.delete'),
}
const effects: Record<CleanupKind, string> = {
  archive: messageKey('cleanup.effect.archive'),
  move: messageKey('cleanup.effect.move'),
  mark_read: messageKey('cleanup.effect.mark_read'),
  delete: messageKey('cleanup.effect.delete'),
}
const shown = computed<CleanupKind>(() => preview.value?.kind ?? 'mark_read')
const isDelete = computed(() => shown.value === 'delete')
const total = computed(() => preview.value?.total_count ?? 0)
const sample = computed(() => preview.value?.sample ?? [])
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="sender ? t('cleanup.dialog.sender') : t('cleanup.older')"
    :description="sender ? t('cleanup.dialog.senderText') : t('cleanup.dialog.olderText')"
    :submit-label="t('cleanup.dialog.preview')"
    :busy="previewCleanup.isLoading.value || !list"
    :failure="failure"
    @submit="submit"
  >
    <p v-if="sender" class="text-sm break-all">
      <bdi>{{ sender.sender_address }}</bdi>
    </p>
    <UiAlert v-if="!list && folders.error.value" variant="destructive" role="alert">
      <UiAlertDescription>
        <p>{{ t(errorMessageKey(folders.error.value)) }}</p>
        <UiButton type="button" variant="outline" size="sm" class="mt-3" @click="folders.refetch()">
          {{ t('states.error.retry') }}
        </UiButton>
      </UiAlertDescription>
    </UiAlert>
    <div v-else-if="!list" role="status">
      <span class="sr-only">{{ t('states.loading') }}</span>
      <UiSkeleton class="h-32" />
    </div>
    <template v-else>
      <SelectField v-model="kind" :label="t('cleanup.dialog.action')" :options="kindOptions" />
      <p v-if="!moves" class="text-sm text-muted-foreground">{{ t('message.actions.noMove') }}</p>
      <template v-else>
        <p v-if="!trash" class="text-sm text-muted-foreground">{{ t('cleanup.dialog.noTrash') }}</p>
        <p v-if="!mailbox?.archive_folder" class="text-sm text-muted-foreground">
          {{ t('message.actions.noArchive') }}
        </p>
      </template>
      <template v-if="kind === 'move'">
        <SelectField v-model="folder" :label="t('message.actions.folder')" :options="folderOptions" />
        <p v-if="folderError" role="alert" class="text-sm text-destructive">{{ t(folderError) }}</p>
      </template>
      <TextField
        v-model="olderThan"
        type="date"
        :label="t('cleanup.dialog.olderThan')"
        :hint="sender ? t('cleanup.dialog.olderHint') : t('cleanup.dialog.olderRequired')"
        :required="!sender"
        :error="dateError"
      />
    </template>
  </FormDialog>

  <ConfirmDialog
    v-model:open="asking"
    :title="t(titles[shown], { count: number(total) }, total)"
    :description="t(effects[shown])"
    :confirm-label="t(buttons[shown])"
    :destructive="isDelete"
    @confirm="confirm"
  >
    <div class="flex min-w-0 flex-col gap-3 text-sm">
      <p v-if="preview?.target_folder" class="break-all">
        {{ t('cleanup.confirm.target') }}
        <bdi>{{ preview.target_folder }}</bdi>
      </p>
      <p v-if="preview?.older_than">
        {{ t('cleanup.confirm.olderThan', { date: calendarDate(preview.older_than) }) }}
      </p>
      <p class="font-medium">{{ t('cleanup.confirm.sample', sample.length) }}</p>
      <ul class="flex flex-col divide-y rounded-lg border" :aria-label="t('cleanup.confirm.sampleLabel')">
        <li v-for="(mail, index) in sample" :key="index" class="flex min-w-0 flex-col p-2">
          <span class="break-words">
            <bdi>{{ mail.subject || t('message.noSubject') }}</bdi>
          </span>
          <span class="break-all text-muted-foreground">
            <bdi>{{ mail.sender_name || mail.sender_address }}</bdi>
          </span>
          <span class="text-muted-foreground">{{ shortDate(mail.received_at) }}</span>
        </li>
      </ul>
    </div>
  </ConfirmDialog>
</template>
