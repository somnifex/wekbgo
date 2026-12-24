export const DOCS_BASE_URL = 'help.html'

export const DOC_PAGES = {
  home: '',
  tenantAuth: '#access',
  models: '#models',
  modelsCompat: '#compat',
  knowledgeGraph: '#graph',
  apiOverview: '#api',
  troubleshootingMigrations: '#migrations',
  sandboxDeployment: '#scope',
} as const

export type DocPage = keyof typeof DOC_PAGES

export function docsUrl(page: DocPage, basePath = import.meta.env?.BASE_URL || '/'): string {
  const prefix = basePath.endsWith('/') ? basePath : basePath + '/'
  return prefix + DOCS_BASE_URL + DOC_PAGES[page]
}
