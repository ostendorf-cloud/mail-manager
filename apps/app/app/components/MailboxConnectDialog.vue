<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { securities } from '@mail-manager/api-client'

const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const notify = useNotify()
const { createMailbox } = useMutations()

const empty = (): MailboxForm => ({ name: '', host: '', security: 'tls', username: '', password: '' })
const form = ref(empty())
const errors = ref<MailboxErrors>({})
const failure = shallowRef<unknown>(null)
const options = computed(() => securities.map((value) => ({ value, label: t(`security.${value}`) })))

watch(open, (value) => {
  // The password does not stay in memory after the dialog closes.
  if (!value) return void (form.value.password = '')
  form.value = empty()
  errors.value = {}
  failure.value = null
})

async function submit() {
  errors.value = checkMailbox(form.value)
  failure.value = null
  if (Object.keys(errors.value).length > 0) return
  try {
    await createMailbox.mutateAsync(mailboxRequest(form.value))
    open.value = false
    notify.success(t('mailboxes.connect.done'))
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="t('mailboxes.connect.title')"
    :description="t('mailboxes.connect.text')"
    :submit-label="t('mailboxes.connect.action')"
    :busy="createMailbox.isLoading.value"
    :failure="failure"
    @submit="submit"
  >
    <TextField
      v-model="form.name"
      :label="t('mailboxes.field.name')"
      :hint="t('mailboxes.field.nameHint')"
      :error="errors.name"
      :maxlength="100"
      required
    />
    <TextField
      v-model="form.host"
      :label="t('mailboxes.field.host')"
      :hint="t('mailboxes.field.hostHint')"
      :error="errors.host"
      :maxlength="253"
      required
    />
    <SelectField v-model="form.security" :label="t('mailboxes.field.security')" :options="options" />
    <TextField
      v-model="form.username"
      :label="t('mailboxes.field.username')"
      :hint="t('mailboxes.field.usernameHint')"
      :error="errors.username"
      :maxlength="320"
      required
    />
    <TextField
      v-model="form.password"
      type="password"
      :label="t('mailboxes.field.password')"
      :hint="t('mailboxes.field.passwordHint')"
      :error="errors.password"
      :maxlength="1024"
      required
    />
  </FormDialog>
</template>
