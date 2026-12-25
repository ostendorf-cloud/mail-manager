<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Mailbox } from '@mail-manager/api-client'

const props = defineProps<{ mailbox: Mailbox | null }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const notify = useNotify()
const { updateMailbox } = useMutations()

const password = ref('')
const error = ref<string>()
const failure = shallowRef<unknown>(null)

watch(open, () => {
  password.value = ''
  error.value = undefined
  failure.value = null
})

async function submit() {
  failure.value = null
  error.value = password.value === '' ? messageKey('form.required') : undefined
  if (error.value || !props.mailbox) return
  try {
    await updateMailbox.mutateAsync({ id: props.mailbox.id, changes: { password: password.value } })
    open.value = false
    notify.success(t('mailboxes.password.done'))
  } catch (cause) {
    failure.value = cause
  }
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="t('mailboxes.password.title', { name: mailbox?.name ?? '' })"
    :description="t('mailboxes.password.text')"
    :submit-label="t('mailboxes.password.action')"
    :busy="updateMailbox.isLoading.value"
    :failure="failure"
    @submit="submit"
  >
    <TextField
      v-model="password"
      type="password"
      :label="t('mailboxes.password.field')"
      :error="error"
      :maxlength="1024"
      required
    />
  </FormDialog>
</template>
