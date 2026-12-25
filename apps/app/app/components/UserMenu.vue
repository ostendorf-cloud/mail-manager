<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ChevronsUpDown, LogOut, Monitor, Moon, Settings, Sun } from '@lucide/vue'

// The menu of the person at the bottom of the sidebar: language, color mode, settings, sign out.
const { t } = useI18n()
const { languages, language, mode } = useAppearance()
const modeIcons = { light: Sun, dark: Moon, system: Monitor }
const session = useSessionStore()
const localePath = useLocalePath()
const notify = useNotify()

const name = computed(() => session.me?.name || session.me?.email || '')

async function signOut() {
  try {
    await session.signOut()
    await navigateTo(localePath('/sign-in'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <UiSidebarMenu>
    <UiSidebarMenuItem>
      <UiDropdownMenu>
        <UiDropdownMenuTrigger as-child>
          <UiSidebarMenuButton size="lg">
            <span
              class="flex size-8 shrink-0 items-center justify-center rounded-md border uppercase"
              aria-hidden="true"
              >{{ name.slice(0, 1) }}</span
            >
            <span class="truncate">{{ name }}</span>
            <span class="sr-only">{{ t('userMenu.label') }}</span>
            <ChevronsUpDown class="ml-auto" />
          </UiSidebarMenuButton>
        </UiDropdownMenuTrigger>
        <UiDropdownMenuContent
          side="top"
          align="start"
          class="w-(--reka-dropdown-menu-trigger-width) min-w-56"
        >
          <UiDropdownMenuSub>
            <UiDropdownMenuSubTrigger>{{ t('preferences.language') }}</UiDropdownMenuSubTrigger>
            <UiDropdownMenuSubContent>
              <UiDropdownMenuRadioGroup v-model="language">
                <UiDropdownMenuRadioItem v-for="item in languages" :key="item.code" :value="item.code">
                  <LocaleFlag :code="item.code" />
                  {{ item.name }}
                </UiDropdownMenuRadioItem>
              </UiDropdownMenuRadioGroup>
            </UiDropdownMenuSubContent>
          </UiDropdownMenuSub>
          <UiDropdownMenuSub>
            <UiDropdownMenuSubTrigger>{{ t('preferences.theme') }}</UiDropdownMenuSubTrigger>
            <UiDropdownMenuSubContent>
              <UiDropdownMenuRadioGroup v-model="mode">
                <UiDropdownMenuRadioItem v-for="value in colorModes" :key="value" :value="value">
                  <component :is="modeIcons[value]" aria-hidden="true" />
                  {{ t(`theme.${value}`) }}
                </UiDropdownMenuRadioItem>
              </UiDropdownMenuRadioGroup>
            </UiDropdownMenuSubContent>
          </UiDropdownMenuSub>
          <UiDropdownMenuSeparator />
          <UiDropdownMenuItem as-child>
            <NuxtLink :to="localePath('/settings')">
              <Settings />
              {{ t('nav.settings') }}
            </NuxtLink>
          </UiDropdownMenuItem>
          <UiDropdownMenuItem @select="signOut">
            <LogOut />
            {{ t('userMenu.signOut') }}
          </UiDropdownMenuItem>
        </UiDropdownMenuContent>
      </UiDropdownMenu>
    </UiSidebarMenuItem>
  </UiSidebarMenu>
</template>
