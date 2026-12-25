// SPDX-License-Identifier: Elastic-2.0

/** The language and the color mode of the person, for the places that offer them. */
export const colorModes = ['light', 'dark', 'system'] as const
export type ColorMode = (typeof colorModes)[number]

export function useAppearance() {
  const { locale, locales, setLocale } = useI18n()
  const colorMode = useColorMode()
  const { $api } = useNuxtApp()
  const session = useSessionStore()
  const notify = useNotify()

  /** The account keeps the language of a signed-in person, on every device. */
  async function change(code: typeof locale.value) {
    await setLocale(code)
    if (!session.me || session.me.locale === code) return
    try {
      session.set(body(await $api.PATCH('/v1/me', { body: { locale: code } })))
    } catch (error) {
      notify.failure(error)
    }
  }

  const languages = computed(() =>
    locales.value.map((item) => ({ code: item.code, name: item.name ?? item.code })),
  )
  const language = computed({
    get: () => locale.value as string,
    set: (code: string) => {
      void change(code as typeof locale.value)
    },
  })
  const languageName = computed(
    () => languages.value.find((item) => item.code === locale.value)?.name ?? locale.value,
  )

  const mode = computed<ColorMode>({
    get: () =>
      colorModes.includes(colorMode.preference as ColorMode) ? (colorMode.preference as ColorMode) : 'system',
    set: (value) => {
      colorMode.preference = value
    },
  })
  const nextMode = computed<ColorMode>(
    () => colorModes[(colorModes.indexOf(mode.value) + 1) % colorModes.length]!,
  )
  function cycleMode() {
    mode.value = nextMode.value
  }

  return { languages, language, languageName, mode, nextMode, cycleMode }
}
