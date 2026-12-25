<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ChevronLeft, CircleAlert, Info } from '@lucide/vue'

const { t } = useI18n()
const route = useRoute()
const localePath = useLocalePath()
const session = useSessionStore()
const { dateTime } = useFormat()
const { decide, undo, busy } = useDecide()

const id = computed(() => String(route.params.id))
const query = useMessageQuery(id)
const mailboxes = useMailboxesQuery()
const message = computed(() => (query.data.value?.id === id.value ? query.data.value : undefined))
const status = computed(() =>
  message.value ? 'content' : query.status.value === 'error' ? 'error' : 'loading',
)
const mailbox = computed(() => mailboxes.data.value?.find((box) => box.id === message.value?.mailbox_id))
const subject = computed(() => message.value?.subject || t('message.noSubject'))
const title = computed(() => (message.value ? subject.value : t('message.title')))
useHead({ title })

const back = computed(() =>
  localePath(
    message.value
      ? `/days/${dayIn(session.me?.time_zone ?? 'UTC', new Date(message.value.received_at))}`
      : '/',
  ),
)
</script>

<template>
  <div class="flex max-w-3xl flex-col gap-4">
    <div>
      <UiButton as-child variant="ghost" size="sm" class="max-md:h-11">
        <NuxtLink :to="back">
          <ChevronLeft aria-hidden="true" />
          {{ t('message.back') }}
        </NuxtLink>
      </UiButton>
    </div>
    <ViewFrame
      :title="title"
      :status="status"
      :error="query.error.value"
      :empty-title="t('message.title')"
      :empty-text="t('errors.code.notFound')"
      @retry="query.refetch()"
    >
      <template v-if="message">
        <dl class="grid gap-x-6 gap-y-1 text-sm sm:grid-cols-[8rem_1fr]">
          <dt class="text-muted-foreground">{{ t('message.from') }}</dt>
          <dd class="break-all">
            <bdi>{{ message.sender_name }}</bdi>
            {{ ' ' }}
            <bdi class="text-muted-foreground">{{ message.sender_address }}</bdi>
          </dd>
          <dt class="text-muted-foreground">{{ t('message.received') }}</dt>
          <dd>
            <time :datetime="message.received_at">{{ dateTime(message.received_at) }}</time>
          </dd>
          <template v-if="mailbox">
            <dt class="text-muted-foreground">{{ t('message.mailbox') }}</dt>
            <dd class="break-words">
              <bdi>{{ mailbox.name }}</bdi>
            </dd>
          </template>
          <template v-if="message.list_id">
            <dt class="text-muted-foreground">{{ t('message.list') }}</dt>
            <dd class="break-all">
              <bdi>{{ message.list_id }}</bdi>
            </dd>
          </template>
          <template v-if="message.github_reason">
            <dt class="text-muted-foreground">{{ t('message.githubReason') }}</dt>
            <dd class="break-all">
              <bdi>{{ message.github_reason }}</bdi>
            </dd>
          </template>
          <template v-if="message.github_kind">
            <dt class="text-muted-foreground">{{ t('rules.condition.kind') }}</dt>
            <dd>{{ t(`rules.kind.${message.github_kind}`) }}</dd>
          </template>
          <template v-if="message.recipients.length > 0">
            <dt class="text-muted-foreground">{{ t('message.to') }}</dt>
            <dd class="break-all">
              <bdi v-for="address in message.recipients" :key="address" class="block">{{ address }}</bdi>
            </dd>
          </template>
          <template v-if="message.category">
            <dt class="text-muted-foreground">{{ t('message.group') }}</dt>
            <dd>{{ t(`group.${message.category}`) }}</dd>
          </template>
          <dt class="text-muted-foreground">{{ t('message.status') }}</dt>
          <dd>
            {{ message.seen ? t('message.read') : t('message.unread') }},
            {{ message.in_inbox ? t('message.inInbox') : t('message.notInInbox') }}
          </dd>
        </dl>

        <section v-if="message.summary" class="flex flex-col gap-2" aria-labelledby="summary-title">
          <h2 id="summary-title" class="font-semibold">{{ t('message.summary') }}</h2>
          <p class="break-words">
            <bdi>{{ message.summary }}</bdi>
          </p>
          <p class="flex items-start gap-2 text-sm text-muted-foreground">
            <Info class="mt-0.5 size-4 shrink-0" aria-hidden="true" />
            <span>
              {{ t('day.modelNote') }}
              <span v-if="message.model">{{ t('message.model', { model: message.model }) }}</span>
            </span>
          </p>
        </section>

        <RuleMark :message="message" />
        <ActionStatus
          v-if="message.action"
          :action="message.action"
          :subject="subject"
          :busy="busy"
          @confirm="decide('confirm', message.action.id)"
          @dismiss="decide('dismiss', message.action.id)"
          @undo="undo(message.action.id)"
        />

        <MessageActions :key="`actions-${message.id}`" :message="message" :mailbox="mailbox" />
        <MessageContent :key="`content-${message.id}`" :message-id="message.id" />
        <MessageReply :key="`reply-${message.id}`" :message="message" />
      </template>
      <UiAlert v-if="mailboxes.error.value" variant="destructive" role="alert">
        <CircleAlert />
        <UiAlertDescription>{{ t(errorMessageKey(mailboxes.error.value)) }}</UiAlertDescription>
      </UiAlert>
    </ViewFrame>
  </div>
</template>
