<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ArrowDown, ArrowUp, GitBranch, Pencil, Plus, Trash2 } from '@lucide/vue'
import type { Rule, RuleSuggestion } from '@mail-manager/api-client'

const { t } = useI18n()
useHead({ title: () => t('nav.rules') })
const route = useRoute()
const localePath = useLocalePath()
const notify = useNotify()
const { createRule, deleteRule, moveRule, dismissSuggestion } = useMutations()

const rulesQuery = useRulesQuery()
const suggestionsQuery = useSuggestionsQuery()
const mailboxesQuery = useMailboxesQuery()
const runsQuery = useRuleRunsQuery()
const runs = computed(() => runsQuery.data.value ?? [])
const rules = computed(() => rulesQuery.data.value ?? [])
const suggestions = computed(() => suggestionsQuery.data.value ?? [])
const mailboxes = computed(() => mailboxesQuery.data.value ?? [])
// "No rules yet" is only true when the suggestions are read too.
const status = computed(() => {
  const found = pickViewStatus(rulesQuery.status.value, rules.value.length + suggestions.value.length)
  return found === 'empty' ? pickViewStatus(suggestionsQuery.status.value, 0) : found
})
const error = computed(
  () =>
    rulesQuery.error.value ??
    suggestionsQuery.error.value ??
    mailboxesQuery.error.value ??
    runsQuery.error.value,
)

function retry() {
  void rulesQuery.refetch()
  void suggestionsQuery.refetch()
  void mailboxesQuery.refetch()
  void runsQuery.refetch()
}

const editing = ref<Rule>()
const editorOpen = ref(false)
const githubOpen = ref(false)
const selected = ref<Rule | null>(null)
const deleting = ref(false)
const switched = ref<Rule | null>(null)
const switching = ref(false)
const applied = ref<Rule | null>(null)
const applying = ref(false)

function askSwitch(rule: Rule) {
  switched.value = rule
  switching.value = true
}

function apply(rule: Rule) {
  applied.value = rule
  applying.value = true
}

function edit(rule?: Rule) {
  editing.value = rule
  editorOpen.value = true
}

function ask(rule: Rule) {
  selected.value = rule
  deleting.value = true
}

async function remove() {
  if (!selected.value) return
  try {
    await deleteRule.mutateAsync(selected.value.id)
    notify.success(t('rules.delete.done'))
  } catch (failure) {
    notify.failure(failure)
  }
}

async function move(rule: Rule, index: number) {
  try {
    await moveRule.mutateAsync({ id: rule.id, index })
  } catch (failure) {
    notify.failure(failure)
  }
}

async function accept(suggestion: RuleSuggestion) {
  try {
    await createRule.mutateAsync(suggestion.rule)
    notify.success(t('rules.form.done'))
  } catch (failure) {
    notify.failure(failure)
  }
}

async function refuse(suggestion: RuleSuggestion) {
  try {
    await dismissSuggestion.mutateAsync(suggestion.id)
    notify.success(t('rules.suggestions.refused'))
  } catch (failure) {
    notify.failure(failure)
  }
}

// The rule a mail links to is in the address.
const marked = computed(() => String(route.query.rule ?? ''))
watch(
  [marked, rules],
  () => {
    if (!marked.value) return
    void nextTick(() => document.getElementById(`rule-${marked.value}`)?.scrollIntoView())
  },
  { immediate: true },
)
</script>

<template>
  <div class="max-w-3xl">
    <ViewFrame
      :title="t('nav.rules')"
      :description="t('rules.intro')"
      :status="status"
      :error="error"
      :empty-title="t('rules.empty.title')"
      :empty-text="t('rules.empty.text')"
      @retry="retry"
    >
      <template #filters>
        <template v-if="status === 'content'">
          <UiButton variant="outline" class="max-md:h-11" @click="githubOpen = true">
            <GitBranch aria-hidden="true" />
            {{ t('rules.github.action') }}
          </UiButton>
          <UiButton class="max-md:h-11" @click="edit()">
            <Plus aria-hidden="true" />
            {{ t('rules.new') }}
          </UiButton>
        </template>
      </template>
      <template #empty-action>
        <div class="flex flex-wrap justify-center gap-2">
          <UiButton class="max-md:h-11" @click="edit()">
            <Plus aria-hidden="true" />
            {{ t('rules.new') }}
          </UiButton>
          <UiButton variant="outline" class="max-md:h-11" @click="githubOpen = true">
            <GitBranch aria-hidden="true" />
            {{ t('rules.github.action') }}
          </UiButton>
        </div>
      </template>

      <section v-if="suggestions.length > 0" class="flex flex-col gap-3" aria-labelledby="suggestions-title">
        <h2 id="suggestions-title" class="text-lg font-semibold">{{ t('rules.suggestions.title') }}</h2>
        <ul class="flex flex-col gap-3">
          <li
            v-for="suggestion in suggestions"
            :key="suggestion.id"
            class="flex min-w-0 flex-col gap-3 rounded-lg border p-4"
          >
            <RuleText :rule="suggestion.rule" :mailboxes="mailboxes" />
            <p class="text-sm">{{ t('rules.suggestions.why', { count: suggestion.decisions.length }) }}</p>
            <ul class="flex flex-col gap-1 text-sm">
              <li v-for="decision in suggestion.decisions" :key="decision.message_id" class="break-words">
                <NuxtLink
                  :to="localePath(`/messages/${decision.message_id}`)"
                  class="inline-block min-h-6 underline underline-offset-4"
                >
                  <bdi>{{ decision.subject || t('message.noSubject') }}</bdi>
                </NuxtLink>
                {{ ' ' }}
                <bdi class="text-muted-foreground">{{ decision.sender_name || decision.sender_address }}</bdi>
              </li>
            </ul>
            <div class="flex flex-wrap gap-2">
              <UiButton
                size="sm"
                class="max-md:h-11"
                :disabled="createRule.isLoading.value"
                @click="accept(suggestion)"
              >
                {{ t('rules.suggestions.add') }}
              </UiButton>
              <UiButton
                size="sm"
                variant="outline"
                class="max-md:h-11"
                :disabled="dismissSuggestion.isLoading.value"
                @click="refuse(suggestion)"
              >
                {{ t('rules.suggestions.refuse') }}
              </UiButton>
            </div>
          </li>
        </ul>
      </section>

      <section v-if="rules.length > 0" class="flex flex-col gap-3" aria-labelledby="rules-title">
        <h2 id="rules-title" class="text-lg font-semibold">{{ t('rules.list') }}</h2>
        <p class="text-sm text-muted-foreground">{{ t('rules.order') }}</p>
        <ol class="flex flex-col gap-3" aria-labelledby="rules-title">
          <li
            v-for="(rule, index) in rules"
            :id="`rule-${rule.id}`"
            :key="rule.id"
            :class="[
              'flex min-w-0 flex-col gap-3 rounded-lg border p-4',
              marked === rule.id && 'ring-2 ring-ring',
            ]"
            :aria-current="marked === rule.id ? 'true' : undefined"
          >
            <h3 class="text-sm font-semibold">{{ t('rules.number', { number: index + 1 }) }}</h3>
            <RuleText :rule="rule" :mailboxes="mailboxes" />
            <RuleAutomation
              v-if="rule.action !== 'keep'"
              :rule="rule"
              :number="index + 1"
              :runs="runs"
              :mailboxes="mailboxes"
              @switch-on="askSwitch(rule)"
              @apply="apply(rule)"
            />
            <div class="flex flex-wrap gap-2">
              <UiButton
                size="sm"
                variant="outline"
                class="max-md:h-11"
                :disabled="index === 0 || moveRule.isLoading.value"
                :aria-label="t('rules.upNamed', { number: index + 1 })"
                @click="move(rule, index - 1)"
              >
                <ArrowUp aria-hidden="true" />
                {{ t('rules.up') }}
              </UiButton>
              <UiButton
                size="sm"
                variant="outline"
                class="max-md:h-11"
                :disabled="index === rules.length - 1 || moveRule.isLoading.value"
                :aria-label="t('rules.downNamed', { number: index + 1 })"
                @click="move(rule, index + 1)"
              >
                <ArrowDown aria-hidden="true" />
                {{ t('rules.down') }}
              </UiButton>
              <UiButton
                size="sm"
                variant="outline"
                class="max-md:h-11"
                :aria-label="t('rules.editNamed', { number: index + 1 })"
                @click="edit(rule)"
              >
                <Pencil aria-hidden="true" />
                {{ t('rules.edit') }}
              </UiButton>
              <UiButton
                size="sm"
                variant="outline"
                class="max-md:h-11"
                :aria-label="t('rules.delete.named', { number: index + 1 })"
                @click="ask(rule)"
              >
                <Trash2 aria-hidden="true" />
                {{ t('rules.delete.action') }}
              </UiButton>
            </div>
          </li>
        </ol>
      </section>

      <template #dialogs>
        <RuleDialog v-model:open="editorOpen" :rule="editing" />
        <GitHubRulesDialog v-model:open="githubOpen" />
        <AutomaticDialog v-model:open="switching" :rule="switched" />
        <RuleRunDialog v-model:open="applying" :rule="applied" />
        <ConfirmDialog
          v-model:open="deleting"
          :title="t('rules.delete.title')"
          :description="t('rules.delete.text')"
          :confirm-label="t('rules.delete.action')"
          @confirm="remove"
        />
      </template>
    </ViewFrame>
  </div>
</template>
