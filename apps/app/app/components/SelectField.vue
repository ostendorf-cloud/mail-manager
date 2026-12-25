<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// A labeled select with a hint. It is the native select, because the other one writes a style
// element at run time, which the policy of the app forbids.
defineProps<{ label: string; options: { value: string; label: string }[]; hint?: string }>()

const model = defineModel<string>({ required: true })
const id = useId()
</script>

<template>
  <UiField>
    <UiFieldLabel :for="id">{{ label }}</UiFieldLabel>
    <UiNativeSelect
      :id="id"
      v-model="model"
      class="w-full"
      :aria-describedby="hint ? `${id}-hint` : undefined"
    >
      <UiNativeSelectOption v-for="option in options" :key="option.value" :value="option.value">
        {{ option.label }}
      </UiNativeSelectOption>
    </UiNativeSelect>
    <UiFieldDescription v-if="hint" :id="`${id}-hint`">{{ hint }}</UiFieldDescription>
  </UiField>
</template>
