<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert, ListChecks, Undo2 } from '@lucide/vue'
import type { Mailbox, Rule, RuleRun } from '@mail-manager/api-client'

// Whether a rule acts by itself, what it waits with and its last run over an inbox.
const props = defineProps<{ rule: Rule; number: number; runs: RuleRun[]; mailboxes: Mailbox[] }>()
const emit = defineEmits<{ switchOn: []; apply: [] }>()
const { t } = useI18n()
const { number: formatted } = useFormat()
const notify = useNotify()
const { switchRule, changeRuleRun } = useMutations()
const id = useId()

const shown = computed(() => lastRuns(props.runs, props.rule.id))
const mailbox = (run: RuleRun) => props.mailboxes.find((box) => box.id === run.mailbox_id)?.name ?? ''
const percent = (run: RuleRun) => Math.round((run.processed_count / run.total_count) * 100)
const canUndo = (run: RuleRun) =>
  run.state !== 'running' && run.processed_count > 0 && (!run.undo_state || run.undo_state === 'failed')

// The keys are declared with messageKey, so that the i18n check can see them.
const states: Record<RuleRun['state'], string> = {
  counting: '',
  preview: '',
  running: messageKey('rules.run.running'),
  done: messageKey('rules.run.done'),
  stopped: messageKey('rules.run.stopped'),
  failed: messageKey('rules.run.failed'),
}

async function change(kind: 'switch-off' | 'continue', done: string) {
  try {
    await switchRule.mutateAsync({ id: props.rule.id, change: kind })
    notify.success(t(done))
  } catch (error) {
    notify.failure(error)
  }
}

const switchOff = () => change('switch-off', messageKey('rules.automatic.switchedOff'))
const carryOut = () => change('continue', messageKey('rules.automatic.continued'))

async function changeRun(run: RuleRun, kind: 'stop' | 'undo') {
  try {
    await changeRuleRun.mutateAsync({ id: run.id, change: kind })
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <div class="flex min-w-0 flex-col gap-3 border-t pt-3">
    <div class="flex items-center justify-between gap-3">
      <div class="flex min-w-0 flex-col">
        <UiLabel :for="id">{{ t('rules.automatic.label') }}</UiLabel>
        <p class="text-sm text-muted-foreground">
          {{ rule.automatic ? t('rules.automatic.on') : t('rules.automatic.off') }}
        </p>
      </div>
      <!-- At least 24 px high, the least a target may be. -->
      <UiSwitch
        :id="id"
        class="h-6 w-11 [&>span]:size-5"
        :model-value="rule.automatic"
        :disabled="switchRule.isLoading.value"
        :aria-label="t('rules.automatic.named', { number })"
        @update:model-value="(on: boolean) => (on ? emit('switchOn') : switchOff())"
      />
    </div>
    <UiAlert v-if="rule.held_count" role="alert">
      <CircleAlert />
      <UiAlertDescription>
        <p>{{ t('rules.automatic.held', { count: formatted(rule.held_count) }, rule.held_count) }}</p>
        <div class="mt-3 flex flex-wrap gap-2">
          <UiButton size="sm" class="max-md:h-11" :disabled="switchRule.isLoading.value" @click="carryOut">
            {{ t('rules.automatic.continue') }}
          </UiButton>
          <UiButton
            size="sm"
            variant="outline"
            class="max-md:h-11"
            :disabled="switchRule.isLoading.value"
            @click="switchOff"
          >
            {{ t('rules.automatic.stopHeld') }}
          </UiButton>
        </div>
      </UiAlertDescription>
    </UiAlert>
    <div>
      <UiButton
        size="sm"
        variant="outline"
        class="h-auto min-h-8 whitespace-normal max-md:min-h-11"
        :aria-label="t('rules.run.named', { number })"
        @click="emit('apply')"
      >
        <ListChecks aria-hidden="true" />
        {{ t('rules.run.action') }}
      </UiButton>
    </div>
    <section
      v-for="run in shown"
      :key="run.id"
      class="flex min-w-0 flex-col gap-2 rounded-lg border p-3 text-sm"
      :aria-label="t('rules.run.label', { mailbox: mailbox(run) })"
    >
      <p class="break-words">
        <span class="font-medium">{{ t('rules.run.label', { mailbox: mailbox(run) }) }}</span>
        {{ ' ' }}
        <span class="text-muted-foreground">({{ t(states[run.state]) }})</span>
      </p>
      <p>
        {{
          t('rules.run.progress', {
            done: formatted(run.processed_count),
            total: formatted(run.total_count),
          })
        }}
      </p>
      <UiProgress
        v-if="run.state === 'running'"
        :model-value="percent(run)"
        :aria-label="t('rules.run.label', { mailbox: mailbox(run) })"
      />
      <p v-if="run.skipped_count > 0">{{ t('rules.run.skipped', run.skipped_count) }}</p>
      <p v-if="run.undo_state === 'running'" role="status">
        {{ t('rules.run.undoing', { count: formatted(run.undone_count) }) }}
      </p>
      <template v-if="run.undo_state === 'done'">
        <p>{{ t('rules.run.undone', run.undone_count) }}</p>
        <p v-if="run.lost_count > 0">{{ t('rules.run.lost', run.lost_count) }}</p>
      </template>
      <p v-if="run.undo_state === 'failed'" class="text-destructive">{{ t('rules.run.undoFailed') }}</p>
      <p v-if="run.error_code" class="text-destructive">{{ t(codeMessageKey(run.error_code)) }}</p>
      <div v-if="run.state === 'running'">
        <UiButton
          size="sm"
          variant="outline"
          class="max-md:h-11"
          :disabled="changeRuleRun.isLoading.value"
          @click="changeRun(run, 'stop')"
        >
          {{ t('rules.run.stop') }}
        </UiButton>
      </div>
      <div v-else-if="canUndo(run)">
        <UiButton
          size="sm"
          variant="outline"
          class="max-md:h-11"
          :disabled="changeRuleRun.isLoading.value"
          :aria-label="t('rules.run.undoNamed', { mailbox: mailbox(run) })"
          @click="changeRun(run, 'undo')"
        >
          <Undo2 aria-hidden="true" />
          {{ t('rules.run.undo') }}
        </UiButton>
      </div>
    </section>
  </div>
</template>
