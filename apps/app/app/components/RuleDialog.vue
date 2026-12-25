<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert } from '@lucide/vue'
import {
  categories,
  gitHubKinds,
  ruleActions,
  rulePlaces,
  type Rule,
  type RuleCreate,
  type RulePlace,
  type RulePreviewRequest,
} from '@mail-manager/api-client'

// A new rule, or a change of one. Below the fields it says how much mail the rule would match.
const props = defineProps<{ rule?: Rule; initial?: RuleCreate }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const notify = useNotify()
const { createRule, updateRule } = useMutations()
const mailboxes = useMailboxesQuery()
const session = useSessionStore()
const notifyId = useId()

const form = ref(ruleForm())
const place = ref<RulePlace>('last')
const failure = shallowRef<unknown>(null)
const problem = ref<string | null>(null)

// What the preview asks for, a moment after the last change.
const request = shallowRef<RulePreviewRequest | null>(null)
const wanted = computed<RulePreviewRequest | null>(() => {
  if (!open.value || ruleProblem(form.value)) return null
  return {
    ...ruleInput(form.value),
    ...(props.rule ? { rule_id: props.rule.id } : { place: place.value }),
  }
})
let timer: ReturnType<typeof setTimeout> | undefined
watch(
  () => JSON.stringify(wanted.value),
  () => {
    clearTimeout(timer)
    timer = setTimeout(() => (request.value = wanted.value), 400)
  },
  { immediate: true },
)
onUnmounted(() => clearTimeout(timer))
const preview = useRulePreviewQuery(request)
const counted = computed(() => (wanted.value && request.value ? preview.data.value : undefined))

watch(
  open,
  (value) => {
    if (!value) return
    form.value = ruleForm(props.rule ?? props.initial)
    place.value = props.initial?.place ?? 'last'
    failure.value = null
    problem.value = null
    // What an earlier rule matched is not shown.
    request.value = null
  },
  { immediate: true },
)

const mailboxOptions = computed(() => [
  { value: '', label: t('rules.anyMailbox') },
  ...(mailboxes.data.value ?? []).map((box) => ({ value: box.id, label: box.name })),
])
const kindOptions = computed(() => [
  { value: '', label: t('rules.anyKind') },
  ...gitHubKinds.map((kind) => ({ value: kind, label: t(`rules.kind.${kind}`) })),
])
const actionOptions = computed(() =>
  ruleActions.map((action) => ({ value: action, label: t(`rules.action.${action}`) })),
)
const categoryOptions = computed(() =>
  categories.map((category) => ({ value: category, label: t(`group.${category}`) })),
)
const placeOptions = computed(() => rulePlaces.map((value) => ({ value, label: t(`rules.place.${value}`) })))

// A folder belongs to one mailbox. A form that was just filled keeps its folder.
watch(
  () => [form.value, form.value.mailbox_id] as const,
  ([values, mailbox], [valuesBefore, before]) => {
    if (values === valuesBefore && mailbox !== before) values.target_folder = ''
  },
)

async function submit() {
  failure.value = null
  problem.value = ruleProblem(form.value)
  if (problem.value) return
  try {
    if (props.rule) await updateRule.mutateAsync({ id: props.rule.id, rule: ruleInput(form.value) })
    else await createRule.mutateAsync({ ...ruleInput(form.value), place: place.value })
    open.value = false
    notify.success(t('rules.form.done'))
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="rule ? t('rules.form.changeTitle') : t('rules.form.newTitle')"
    :description="t('rules.form.text')"
    :submit-label="t('rules.form.save')"
    :busy="createRule.isLoading.value || updateRule.isLoading.value"
    :failure="failure"
    @submit="submit"
  >
    <p v-if="rule?.automatic" class="text-sm font-medium">{{ t('rules.form.switchesOff') }}</p>
    <UiAlert v-if="problem" variant="destructive" role="alert">
      <CircleAlert />
      <UiAlertDescription>{{ t(problem) }}</UiAlertDescription>
    </UiAlert>
    <SelectField v-model="form.mailbox_id" :label="t('message.mailbox')" :options="mailboxOptions" />
    <fieldset class="flex min-w-0 flex-col gap-3">
      <legend class="text-sm font-medium">{{ t('rules.form.conditions') }}</legend>
      <p class="text-sm text-muted-foreground">{{ t('rules.form.conditionsHint') }}</p>
      <TextField
        v-model="form.sender"
        :label="t('rules.condition.sender')"
        :hint="t('rules.form.addressHint')"
        :maxlength="320"
      />
      <TextField v-model="form.recipient" :label="t('rules.condition.recipient')" :maxlength="320" />
      <TextField v-model="form.subject" :label="t('rules.condition.subject')" :maxlength="200" />
      <TextField v-model="form.list_id" :label="t('rules.condition.list')" :maxlength="255" />
      <TextField v-model="form.github_owner" :label="t('rules.condition.owner')" :maxlength="100" />
      <TextField v-model="form.github_repository" :label="t('rules.condition.repository')" :maxlength="100" />
      <TextField
        v-model="form.github_reason"
        :label="t('rules.condition.reason')"
        :hint="t('rules.form.reasonHint')"
        :maxlength="64"
      />
      <SelectField v-model="form.github_kind" :label="t('rules.condition.kind')" :options="kindOptions" />
    </fieldset>
    <SelectField v-model="form.action" :label="t('rules.then')" :options="actionOptions" />
    <template v-if="form.action === 'move'">
      <FolderField v-if="form.mailbox_id" v-model="form.target_folder" :mailbox-id="form.mailbox_id" />
      <p v-else class="text-sm text-muted-foreground">{{ t('rules.form.noMailbox') }}</p>
    </template>
    <div v-if="form.action === 'keep' && session.me?.push_public_key" class="flex flex-col gap-1">
      <div class="flex min-h-8 items-center gap-3">
        <UiSwitch
          :id="notifyId"
          v-model="form.notify"
          :aria-describedby="`${notifyId}-hint`"
          class="relative after:absolute after:-inset-3"
        />
        <UiLabel :for="notifyId">{{ t('rules.form.notify') }}</UiLabel>
      </div>
      <p :id="`${notifyId}-hint`" class="text-sm text-muted-foreground">{{ t('rules.form.notifyHint') }}</p>
    </div>
    <div v-if="marksToo(form.action)" class="flex min-h-8 items-center gap-2">
      <UiCheckbox
        id="rule-also-mark-read"
        class="size-6"
        :model-value="form.also_mark_read"
        @update:model-value="form.also_mark_read = $event === true"
      />
      <UiLabel for="rule-also-mark-read" class="font-normal">{{ t('rules.form.alsoMarkRead') }}</UiLabel>
    </div>
    <SelectField v-model="form.category" :label="t('message.group')" :options="categoryOptions" />
    <SelectField v-if="!rule" v-model="place" :label="t('rules.form.place')" :options="placeOptions" />

    <section class="flex min-w-0 flex-col gap-2 rounded-lg border p-3" :aria-label="t('rules.preview.title')">
      <div role="status" class="text-sm">
        <p v-if="!wanted">{{ t('rules.preview.incomplete') }}</p>
        <p v-else-if="preview.error.value">{{ t(errorMessageKey(preview.error.value)) }}</p>
        <p v-else-if="!counted">{{ t('states.loading') }}</p>
        <p v-else>
          {{ t('rules.preview.matches', counted.matches) }}
          <template v-if="counted.decided_earlier > 0">
            {{ t('rules.preview.earlier', counted.decided_earlier) }}
          </template>
        </p>
      </div>
      <ul v-if="counted" class="flex flex-col gap-1 text-sm">
        <li v-for="message in counted.sample" :key="message.id" class="break-words">
          <bdi class="text-muted-foreground">{{ message.sender_name || message.sender_address }}</bdi>
          {{ ' ' }}
          <bdi>{{ message.subject || t('message.noSubject') }}</bdi>
        </li>
      </ul>
      <p class="text-sm text-muted-foreground">{{ t('rules.preview.note') }}</p>
    </section>
  </FormDialog>
</template>
