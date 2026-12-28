import type { ModelRuntimeStat } from '@/api/system'

export function runtimeResourceLabel(
  { model_id, name }: Pick<ModelRuntimeStat, 'model_id' | 'name'>,
  t: (key: string) => string,
  te: (key: string) => boolean,
) {
  // 直连解析服务按引擎和可选的端点摘要限流，完整标识只用于行键和排查。
  const [kind, engine] = model_id.split(':', 2)
  if (kind === 'docparse' && engine) {
    const key = `kbSettings.parser.engines.${engine}.name`
    return {
      displayName: name || (te(key) ? t(key) : engine.replaceAll('_', ' ')),
      detail: t('settings.parserEngine'),
    }
  }
  return {
    displayName: name || model_id,
    detail: name ? model_id : t('system.globalSettings.runtime.models.backgroundOnly'),
  }
}
