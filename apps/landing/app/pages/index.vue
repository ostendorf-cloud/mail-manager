<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { buildHead } from '../../shared/seo'

// The page is thin: it sets the head and lists the sections.
const { t, locale } = useI18n()
const settings = useSiteSettings()

useHead(() =>
  buildHead({
    settings,
    locale: locale.value,
    title: t('meta.title'),
    description: t('meta.description'),
    image: {
      url: `${settings.siteUrl}/og-${locale.value}.png`,
      width: 1200,
      height: 630,
      alt: t('hero.screenshot'),
    },
  }),
)
</script>

<template>
  <div>
    <HeroSection />
    <FeaturesSection />
    <HowSection />
    <HostingSection />
    <ClosingCta />
  </div>
</template>
