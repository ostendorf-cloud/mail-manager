<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// A labeled field of several lines with a hint and the error of its field. The error is a message
// key. What is in it is text: no markup is read.
const props = withDefaults(
  defineProps<{
    label: string
    error?: string
    hint?: string
    maxlength?: number
    readonly?: boolean
  }>(),
  { error: undefined, hint: undefined, maxlength: undefined, readonly: false },
)

const model = defineModel<string>({ required: true })
const { t } = useI18n()
const id = useId()
const describedBy = computed(
  () =>
    [props.hint ? `${id}-hint` : '', props.error ? `${id}-error` : ''].filter(Boolean).join(' ') || undefined,
)
</script>

<template>
  <UiField :data-invalid="!!error">
    <UiFieldLabel :for="id">{{ label }}</UiFieldLabel>
    <UiTextarea
      :id="id"
      :model-value="model"
      dir="auto"
      :maxlength="maxlength"
      :readonly="readonly"
      :aria-invalid="!!error"
      :aria-describedby="describedBy"
      @update:model-value="model = String($event ?? '')"
    />
    <UiFieldDescription v-if="hint" :id="`${id}-hint`">{{ hint }}</UiFieldDescription>
    <UiFieldError v-if="error" :id="`${id}-error`" :errors="[t(error)]" />
  </UiField>
</template>
