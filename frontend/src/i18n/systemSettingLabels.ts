interface Translator {
  te(key: string): boolean
  t(key: string): string
}

export function settingLabel(i18n: Translator, key: string) {
  const path = 'system.globalSettings.keyLabels.' + key
  return i18n.te(path) ? i18n.t(path) : i18n.t('system.globalSettings.audit.objects.other')
}

export function settingEnumLabel(i18n: Translator, key: string, value: string) {
  const path = 'system.globalSettings.enumLabels.' + key + '.' + value
  return i18n.te(path) ? i18n.t(path) : i18n.t('system.globalSettings.audit.objects.other')
}
