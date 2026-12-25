<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert } from '@lucide/vue'
import type { RuleCreate } from '@mail-manager/api-client'

// The ready-made rules for GitHub mail. They are shown before they are added, one after the other.
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const notify = useNotify()
const { createRule } = useMutations()
const mailboxes = useMailboxesQuery()
const boxes = computed(() => mailboxes.data.value ?? [])

const mailboxId = ref('')
const accounts = ref('')
const folder = ref('')
const added = ref<RuleCreate[]>([])
const failure = shallowRef<unknown>(null)
const problem = ref<string | null>(null)

watch(
  [open, boxes],
  ([value]) => {
    if (value && !mailboxId.value) mailboxId.value = boxes.value[0]?.id ?? ''
  },
  { immediate: true },
)
watch(open, (value) => {
  if (!value) return
  added.value = []
  failure.value = null
  problem.value = null
})
watch(mailboxId, () => (folder.value = ''))

const mailbox = computed(() => boxes.value.find((box) => box.id === mailboxId.value))
const names = computed(() => accountNames(accounts.value))
const ready = computed(
  () => names.value.length > 0 && names.value.length <= maxAccounts && folder.value !== '',
)
const planned = computed(() => (ready.value ? githubRules(mailboxId.value, names.value, folder.value) : []))
const options = computed(() => boxes.value.map((box) => ({ value: box.id, label: box.name })))

async function submit() {
  failure.value = null
  if (names.value.length > maxAccounts) problem.value = messageKey('rules.github.tooMany')
  else problem.value = ready.value ? null : messageKey('rules.github.incomplete')
  if (problem.value || !mailbox.value?.move_supported) return
  const done = new Set(added.value.map((rule) => JSON.stringify(rule)))
  try {
    // A rule that was added before a failure is not added again.
    for (const rule of planned.value) {
      if (done.has(JSON.stringify(rule))) continue
      await createRule.mutateAsync(rule)
      added.value = [...added.value, rule]
    }
    open.value = false
    notify.success(t('rules.github.done'))
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="t('rules.github.title')"
    :description="t('rules.github.text')"
    :submit-label="t('rules.github.add')"
    :busy="createRule.isLoading.value || mailbox?.move_supported !== true"
    :failure="failure"
    @submit="submit"
  >
    <UiAlert v-if="problem" variant="destructive" role="alert">
      <CircleAlert />
      <UiAlertDescription>{{ t(problem, { max: maxAccounts }) }}</UiAlertDescription>
    </UiAlert>
    <UiAlert v-if="failure && added.length > 0" role="alert">
      <CircleAlert />
      <UiAlertDescription>
        <p>{{ t('rules.github.added') }}</p>
        <RuleText v-for="rule in added" :key="JSON.stringify(rule)" :rule="rule" :mailboxes="boxes" />
      </UiAlertDescription>
    </UiAlert>
    <p v-if="boxes.length === 0" class="text-sm text-muted-foreground">{{ t('rules.github.noMailbox') }}</p>
    <template v-else>
      <SelectField v-model="mailboxId" :label="t('message.mailbox')" :options="options" />
      <p v-if="mailbox && !mailbox.move_supported" class="text-sm">{{ t('rules.github.noMove') }}</p>
      <template v-else>
        <TextField
          v-model="accounts"
          :label="t('rules.github.accounts')"
          :hint="t('rules.github.accountsHint', { max: maxAccounts })"
          :maxlength="1000"
        />
        <FolderField v-if="mailboxId" :key="mailboxId" v-model="folder" :mailbox-id="mailboxId" />
        <section v-if="planned.length > 0" class="flex min-w-0 flex-col gap-2">
          <h3 class="text-sm font-medium">{{ t('rules.github.planned') }}</h3>
          <ol class="flex flex-col gap-2">
            <li v-for="rule in planned" :key="JSON.stringify(rule)" class="rounded-lg border p-3">
              <RuleText :rule="rule" :mailboxes="boxes" />
            </li>
          </ol>
        </section>
      </template>
    </template>
  </FormDialog>
</template>
