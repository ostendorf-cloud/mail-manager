<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The start of the app is today, in the time zone of the person.
definePageMeta({
  middleware: (to) => {
    const me = useSessionStore().me
    if (!me) return
    return navigateTo(
      { path: `${to.path.replace(/\/$/, '')}/days/${dayIn(me.time_zone)}`, query: to.query },
      { replace: true },
    )
  },
})
</script>

<template>
  <div />
</template>
