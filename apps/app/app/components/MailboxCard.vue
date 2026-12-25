<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert, CircleCheck, Folder, KeyRound, RefreshCw, Reply, Trash2 } from '@lucide/vue'
import type { Mailbox } from '@mail-manager/api-client'

const props = defineProps<{ mailbox: Mailbox; busy?: boolean }>()
const emit = defineEmits<{ password: []; folders: []; replies: []; sync: []; remove: [] }>()
const { t } = useI18n()
const { dateTime } = useFormat()
const failed = computed(() => props.mailbox.state === 'sign_in_failed')
</script>

<template>
  <li>
    <UiCard>
      <UiCardHeader>
        <h2 class="leading-none font-semibold break-words">
          <bdi>{{ mailbox.name }}</bdi>
        </h2>
        <UiCardDescription class="break-all">
          <bdi>{{ mailbox.username }}</bdi>
        </UiCardDescription>
      </UiCardHeader>
      <UiCardContent class="flex flex-col gap-4">
        <p class="flex items-center gap-2 text-sm">
          <CircleAlert v-if="failed" class="size-4 shrink-0 text-destructive" aria-hidden="true" />
          <CircleCheck v-else class="size-4 shrink-0" aria-hidden="true" />
          {{ t(`mailboxState.${mailbox.state}`) }}
        </p>
        <UiAlert v-if="failed || mailbox.error_code" variant="destructive" role="alert">
          <CircleAlert />
          <UiAlertDescription>{{
            t(codeMessageKey(mailbox.error_code ?? mailbox.state))
          }}</UiAlertDescription>
        </UiAlert>
        <dl class="grid gap-x-6 gap-y-1 text-sm sm:grid-cols-[12rem_1fr]">
          <dt class="text-muted-foreground">{{ t('mailboxes.server') }}</dt>
          <dd class="break-all">
            <bdi>{{ mailbox.host }}</bdi>:{{ mailbox.port }}, {{ t(`security.${mailbox.security}`) }}
          </dd>
          <dt class="text-muted-foreground">{{ t('mailboxes.lastSync') }}</dt>
          <dd>
            {{ mailbox.last_synced_at ? dateTime(mailbox.last_synced_at) : t('mailboxes.neverSynced') }}
          </dd>
          <dt class="text-muted-foreground">{{ t('mailboxes.archive') }}</dt>
          <dd class="break-all">
            <bdi>{{ mailbox.archive_folder || t('mailboxes.noFolder') }}</bdi>
          </dd>
          <dt class="text-muted-foreground">{{ t('mailboxes.proposalFolders') }}</dt>
          <dd class="break-all">
            <bdi>{{ mailbox.proposal_folders.join(', ') || t('mailboxes.noFolder') }}</bdi>
          </dd>
          <dt class="text-muted-foreground">{{ t('mailboxes.senderAddress') }}</dt>
          <dd class="break-all">
            <bdi>{{ mailbox.sender_address || t('mailboxes.noFolder') }}</bdi>
          </dd>
          <dt class="text-muted-foreground">{{ t('mailboxes.draftsFolder') }}</dt>
          <dd class="break-all">
            <bdi>{{ mailbox.drafts_folder || t('mailboxes.noFolder') }}</bdi>
          </dd>
        </dl>
        <p v-if="!mailbox.move_supported" class="text-sm text-muted-foreground">
          {{ t('message.actions.noMove') }}
        </p>
        <div class="flex flex-wrap gap-2">
          <UiButton
            variant="outline"
            size="sm"
            class="max-md:h-11"
            :disabled="busy || failed"
            @click="emit('sync')"
          >
            <RefreshCw aria-hidden="true" />
            {{ t('mailboxes.sync') }}
            <span class="sr-only">{{ mailbox.name }}</span>
          </UiButton>
          <UiButton variant="outline" size="sm" class="max-md:h-11" @click="emit('folders')">
            <Folder aria-hidden="true" />
            {{ t('mailboxes.folders.action') }}
            <span class="sr-only">{{ mailbox.name }}</span>
          </UiButton>
          <UiButton variant="outline" size="sm" class="max-md:h-11" @click="emit('replies')">
            <Reply aria-hidden="true" />
            {{ t('mailboxes.replies.action') }}
            <span class="sr-only">{{ mailbox.name }}</span>
          </UiButton>
          <UiButton
            :variant="failed ? 'default' : 'outline'"
            size="sm"
            class="max-md:h-11"
            @click="emit('password')"
          >
            <KeyRound aria-hidden="true" />
            {{ t('mailboxes.password.action') }}
            <span class="sr-only">{{ mailbox.name }}</span>
          </UiButton>
          <UiButton variant="outline" size="sm" class="max-md:h-11" @click="emit('remove')">
            <Trash2 aria-hidden="true" />
            {{ t('mailboxes.remove.action') }}
            <span class="sr-only">{{ mailbox.name }}</span>
          </UiButton>
        </div>
      </UiCardContent>
    </UiCard>
  </li>
</template>
