<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { FolderPlus } from '@lucide/vue'

// The folder of a move, with the choice to create a new one. A folder is created when the person
// selects the button for it, not while typing.
const props = defineProps<{ mailboxId: string }>()
const model = defineModel<string>({ required: true })
const { t } = useI18n()
const notify = useNotify()
const { createFolder } = useMutations()

const folders = useFoldersQuery(() => props.mailboxId)
// A rule never deletes, so the trash is neither a target nor a place for a new folder.
const offered = computed(() => (folders.data.value?.items ?? []).filter((folder) => !folder.trash))
const names = computed(() => {
  const listed = offered.value.map((folder) => folder.name)
  return [...new Set([...listed, ...(model.value ? [model.value] : [])])]
})
const options = computed(() => [
  { value: '', label: t('message.actions.chooseFolder') },
  ...names.value.map((name) => ({ value: name, label: name })),
])
const parents = computed(() => [
  { value: '', label: t('rules.folder.top') },
  ...offered.value.map((folder) => ({ value: folder.name, label: folder.name })),
])

const adding = ref(false)
const name = ref('')
const parent = ref('')

async function create() {
  if (!name.value.trim()) return
  try {
    const folder = await createFolder.mutateAsync({
      mailboxId: props.mailboxId,
      folder: { name: name.value, ...(parent.value ? { parent: parent.value } : {}) },
    })
    model.value = folder.name
    adding.value = false
    name.value = ''
    notify.success(t('rules.folder.done'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <div class="flex min-w-0 flex-col gap-3">
    <SelectField v-model="model" :label="t('message.actions.folder')" :options="options" />
    <p v-if="folders.error.value" role="alert" class="text-sm text-destructive">
      {{ t(errorMessageKey(folders.error.value)) }}
    </p>
    <div v-if="!adding">
      <UiButton type="button" variant="outline" size="sm" class="max-md:h-11" @click="adding = true">
        <FolderPlus aria-hidden="true" />
        {{ t('rules.folder.new') }}
      </UiButton>
    </div>
    <fieldset v-else class="flex min-w-0 flex-col gap-3 rounded-lg border p-3">
      <legend class="px-1 text-sm font-medium">{{ t('rules.folder.new') }}</legend>
      <TextField
        v-model="name"
        :label="t('rules.folder.name')"
        :maxlength="500"
        @keydown.enter.prevent="create"
      />
      <SelectField v-model="parent" :label="t('rules.folder.parent')" :options="parents" />
      <div>
        <UiButton
          type="button"
          size="sm"
          class="max-md:h-11"
          :disabled="createFolder.isLoading.value || !name.trim()"
          @click="create"
        >
          {{ t('rules.folder.create') }}
        </UiButton>
      </div>
    </fieldset>
  </div>
</template>
