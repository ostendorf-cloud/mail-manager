<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert } from '@lucide/vue'
import type { Mailbox } from '@mail-manager/api-client'

const props = defineProps<{ mailbox: Mailbox | null }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const notify = useNotify()
const { updateMailbox } = useMutations()

const folders = useFoldersQuery(() => props.mailbox?.id ?? '', open)
const list = computed(() => folders.data.value)
const names = computed(() =>
  props.mailbox && list.value ? folderNames(list.value.items, props.mailbox) : [],
)
const options = computed(() => [
  { value: '', label: t('mailboxes.noFolder') },
  ...names.value.map((name) => ({ value: name, label: name })),
])

const archive = ref('')
const proposals = ref<string[]>([])
const failure = shallowRef<unknown>(null)

watch(open, (value) => {
  if (!value) return
  archive.value = props.mailbox?.archive_folder ?? ''
  proposals.value = [...(props.mailbox?.proposal_folders ?? [])]
  failure.value = null
})

function choose(name: string, chosen: boolean) {
  proposals.value = chosen ? [...proposals.value, name] : proposals.value.filter((value) => value !== name)
}

async function submit() {
  if (!props.mailbox || !list.value) return
  failure.value = null
  try {
    await updateMailbox.mutateAsync({
      id: props.mailbox.id,
      changes: { archive_folder: archive.value, proposal_folders: proposals.value },
    })
    open.value = false
    notify.success(t('mailboxes.folders.done'))
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="t('mailboxes.folders.title', { name: mailbox?.name ?? '' })"
    :description="t('mailboxes.folders.text')"
    :submit-label="t('mailboxes.folders.save')"
    :busy="updateMailbox.isLoading.value || !list"
    :failure="failure"
    @submit="submit"
  >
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
      <UiSkeleton class="h-32" />
    </div>
    <p v-else-if="names.length === 0" class="text-sm text-muted-foreground">
      {{ t('mailboxes.folders.empty') }}
    </p>
    <template v-else>
      <p v-if="!list.move_supported" class="text-sm text-muted-foreground">
        {{ t('message.actions.noMove') }}
      </p>
      <SelectField
        v-model="archive"
        :label="t('mailboxes.archive')"
        :hint="t('mailboxes.folders.archiveHint')"
        :options="options"
      />
      <fieldset class="flex min-w-0 flex-col gap-2">
        <legend class="text-sm font-medium">{{ t('mailboxes.proposalFolders') }}</legend>
        <p class="text-sm text-muted-foreground">
          {{ t('mailboxes.folders.proposalHint', { count: proposals.length, max: maxProposalFolders }) }}
        </p>
        <div v-for="(name, index) in names" :key="name" class="flex min-h-8 items-center gap-2">
          <UiCheckbox
            :id="`folder-${index}`"
            class="size-6"
            :model-value="proposals.includes(name)"
            :disabled="!proposals.includes(name) && proposals.length >= maxProposalFolders"
            @update:model-value="choose(name, $event === true)"
          />
          <UiLabel :for="`folder-${index}`" class="min-w-0 font-normal break-all">
            <bdi>{{ name }}</bdi>
          </UiLabel>
        </div>
      </fieldset>
    </template>
  </FormDialog>
</template>
