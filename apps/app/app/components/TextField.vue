<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// A labeled text input with a hint and the error of its field. The error is a message key.
const props = withDefaults(
  defineProps<{
    label: string
    error?: string
    hint?: string
    type?: string
    inputmode?: 'text' | 'numeric'
    maxlength?: number
    required?: boolean
  }>(),
  {
    error: undefined,
    hint: undefined,
    type: 'text',
    inputmode: 'text',
    maxlength: undefined,
    required: false,
  },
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
    <UiInput
      :id="id"
      :model-value="model"
      :type="type"
      :inputmode="inputmode"
      :maxlength="maxlength"
      autocomplete="off"
      :aria-required="required ? 'true' : undefined"
      :aria-invalid="!!error"
      :aria-describedby="describedBy"
      @update:model-value="model = String($event ?? '')"
    />
    <UiFieldDescription v-if="hint" :id="`${id}-hint`">{{ hint }}</UiFieldDescription>
    <UiFieldError v-if="error" :id="`${id}-error`" :errors="[t(error)]" />
  </UiField>
</template>
