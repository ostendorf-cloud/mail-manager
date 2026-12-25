<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert, CircleCheck, Save, Sparkles, TriangleAlert } from '@lucide/vue'
import { ApiError, type Message, type ReplyProposal } from '@mail-manager/api-client'

// The reply to a mail: the model proposes a text, the person edits it and saves it as a draft.
// Note and text live only in this component, as the server stores neither.
const props = defineProps<{ message: Message }>()
const { t } = useI18n()
const localePath = useLocalePath()
const session = useSessionStore()
const { proposeReply, createDraft } = useMutations()

const note = ref('')
const text = ref('')
const proposal = shallowRef<ReplyProposal | null>(null)
const failure = shallowRef<unknown>(null)
const saved = shallowRef<{ text: string; folder: string } | null>(null)
const replacing = ref(false)

// Once there is a text it stays, also when the mail leaves the inbox, so that it is not lost.
const offered = computed(() => !!proposal.value || (!!session.me?.model_configured && props.message.in_inbox))
const proposing = computed(() => proposeReply.isLoading.value)
const saving = computed(() => createDraft.isLoading.value)
const locked = computed(
  () => saving.value || proposing.value || text.value.trim() === '' || text.value === saved.value?.text,
)
// These two are set on the page of the mailboxes.
const toMailboxes = computed(
  () =>
    failure.value instanceof ApiError &&
    (failure.value.code === 'drafts_unknown' || failure.value.code === 'sender_unknown'),
)

async function propose() {
  failure.value = null
  try {
    const answer = await proposeReply.mutateAsync({ id: props.message.id, note: note.value })
    proposal.value = answer
    text.value = answer.text
  } catch (error) {
    failure.value = error
  }
}

function proposeAgain() {
  if (text.value === proposal.value?.text) void propose()
  else replacing.value = true
}

async function save() {
  failure.value = null
  const sent = text.value
  try {
    const draft = await createDraft.mutateAsync({ id: props.message.id, text: sent })
    saved.value = { text: sent, folder: draft.folder }
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <section v-if="offered" class="flex flex-col gap-3" aria-labelledby="reply-title">
    <h2 id="reply-title" class="font-semibold">{{ t('message.reply.title') }}</h2>
    <TextAreaField
      v-model="note"
      :label="t('message.reply.note')"
      :hint="t('message.reply.noteHint')"
      :maxlength="1000"
    />
    <div v-if="!proposal">
      <UiButton variant="outline" class="max-md:h-11" :disabled="proposing" @click="propose">
        <Sparkles aria-hidden="true" />
        {{ t('message.reply.propose') }}
      </UiButton>
    </div>

    <template v-if="proposal">
      <dl class="grid gap-x-6 gap-y-1 text-sm sm:grid-cols-[8rem_1fr]">
        <dt class="text-muted-foreground">{{ t('message.reply.recipient') }}</dt>
        <dd class="break-all">
          <bdi>{{ proposal.recipient_name }}</bdi>
          {{ ' ' }}
          <bdi class="text-muted-foreground">{{ proposal.recipient_address }}</bdi>
        </dd>
        <dt class="text-muted-foreground">{{ t('message.reply.subject') }}</dt>
        <dd class="break-words">
          <bdi>{{ proposal.subject }}</bdi>
        </dd>
      </dl>
      <UiAlert v-if="proposal.recipient_differs" role="alert">
        <TriangleAlert />
        <UiAlertDescription>
          <i18n-t keypath="message.reply.differs" tag="p" scope="global" class="break-words">
            <template #recipient>
              <bdi class="font-medium break-all">{{ proposal.recipient_address }}</bdi>
            </template>
            <template #sender>
              <bdi class="font-medium break-all">{{ message.sender_address }}</bdi>
            </template>
          </i18n-t>
        </UiAlertDescription>
      </UiAlert>
      <TextAreaField
        v-model="text"
        :label="t('message.reply.text')"
        :hint="t('message.reply.textHint')"
        :maxlength="20000"
        :readonly="proposing"
      />
      <div class="flex flex-wrap gap-2">
        <UiButton class="max-md:h-11" :disabled="locked" @click="save">
          <Save aria-hidden="true" />
          {{ t('message.reply.save') }}
        </UiButton>
        <UiButton
          variant="outline"
          class="max-md:h-11"
          :disabled="proposing || saving || !message.in_inbox"
          @click="proposeAgain"
        >
          <Sparkles aria-hidden="true" />
          {{ t('message.reply.again') }}
        </UiButton>
      </div>
    </template>

    <p role="status" class="text-sm text-muted-foreground">
      {{ proposing ? t('message.reply.waiting') : '' }}
    </p>
    <UiAlert v-if="failure" variant="destructive" role="alert">
      <CircleAlert />
      <UiAlertDescription>
        <p>{{ t(errorMessageKey(failure)) }}</p>
        <NuxtLink v-if="toMailboxes" :to="localePath('/mailboxes')" class="underline">
          {{ t('day.empty.action') }}
        </NuxtLink>
      </UiAlertDescription>
    </UiAlert>
    <div role="status">
      <div v-if="saved" class="flex items-start gap-2 text-sm">
        <CircleCheck class="mt-0.5 size-4 shrink-0" aria-hidden="true" />
        <div class="min-w-0">
          <i18n-t keypath="message.reply.saved" tag="p" scope="global" class="break-words">
            <template #folder>
              <bdi class="font-medium">{{ saved.folder }}</bdi>
            </template>
          </i18n-t>
          <p class="text-muted-foreground">{{ t('message.reply.secondDraft') }}</p>
        </div>
      </div>
    </div>

    <ConfirmDialog
      v-model:open="replacing"
      :title="t('message.reply.replace.title')"
      :description="t('message.reply.replace.text')"
      :confirm-label="t('message.reply.replace.button')"
      @confirm="propose"
    />
  </section>
</template>
