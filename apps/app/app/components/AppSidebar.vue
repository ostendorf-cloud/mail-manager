<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { BrushCleaning, CalendarDays, ListFilter, Mail, Settings } from '@lucide/vue'

const { t } = useI18n()
const route = useRoute()
const localePath = useLocalePath()

const items = [
  { to: '/', icon: CalendarDays, labelKey: 'nav.today' },
  { to: '/cleanup', icon: BrushCleaning, labelKey: 'nav.cleanup' },
  { to: '/rules', icon: ListFilter, labelKey: 'nav.rules' },
  { to: '/mailboxes', icon: Mail, labelKey: 'nav.mailboxes' },
  { to: '/settings', icon: Settings, labelKey: 'nav.settings' },
]

// Every day and every message belongs to the first entry.
function active(path: string): boolean {
  if (path !== '/') return route.path.startsWith(localePath(path))
  const home = localePath('/').replace(/\/$/, '')
  const here = route.path.replace(/\/$/, '')
  return here === home || here.startsWith(`${home}/days/`) || here.startsWith(`${home}/messages/`)
}
</script>

<template>
  <UiSidebar collapsible="offcanvas" role="complementary" :aria-label="t('nav.sidebar')">
    <UiSidebarHeader>
      <div class="flex items-center gap-2 px-2 py-1.5">
        <BrandMark />
        <span class="text-base font-semibold">{{ t('app.name') }}</span>
      </div>
    </UiSidebarHeader>
    <UiSidebarContent>
      <UiSidebarGroup>
        <UiSidebarGroupContent>
          <nav :aria-label="t('nav.label')">
            <UiSidebarMenu>
              <UiSidebarMenuItem v-for="item in items" :key="item.to">
                <UiSidebarMenuButton as-child :is-active="active(item.to)">
                  <NuxtLink :to="localePath(item.to)">
                    <component :is="item.icon" />
                    <span>{{ t(item.labelKey) }}</span>
                  </NuxtLink>
                </UiSidebarMenuButton>
              </UiSidebarMenuItem>
            </UiSidebarMenu>
          </nav>
        </UiSidebarGroupContent>
      </UiSidebarGroup>
    </UiSidebarContent>
    <UiSidebarFooter>
      <div class="px-2">
        <LegalLinks />
      </div>
      <UserMenu />
    </UiSidebarFooter>
    <CustomSidebarRail :label="t('nav.toggle')" />
  </UiSidebar>
</template>
