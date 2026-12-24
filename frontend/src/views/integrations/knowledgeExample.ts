import type { APIPrincipalMode } from '@/api/tenant'

// 示例使用环境变量，由调用者填写密钥和知识库 ID。
export function buildKnowledgeExample(base: string, mode: APIPrincipalMode): string {
  const headers = ['-H "X-API-Key: $WEKBGO_API_KEY"']
  if (mode === 'direct_header') headers.push('-H "X-External-User-ID: $EXTERNAL_USER_ID"')
  if (mode === 'signed_token') headers.push('-H "X-External-User-Token: $EXTERNAL_USER_TOKEN"')
  const curl = 'curl -fsS ' + headers.join(' ')
  const quotedBase = "'" + base.replaceAll("'", "'\"'\"'") + "'"
  return [
    'API=' + quotedBase,
    curl + ' "$API/knowledge-bases"',
    '',
    '# 检索文档，密钥需要 retrieve 权限',
    curl + ' "$API/knowledge-search" -H "Content-Type: application/json" ' +
      String.raw`-d "{\"query\":\"example\",\"knowledge_base_ids\":[\"$KB_ID\"]}"`,
    '',
    '# 读取 FAQ 与 Wiki',
    curl + ' "$API/knowledge-bases/$FAQ_ID/faq/entries"',
    curl + ' "$API/knowledgebase/$WIKI_ID/wiki/pages"',
    '',
    '# 上传文档，密钥需要 ingest 权限',
    curl + ' "$API/knowledge-bases/$KB_ID/knowledge/file" -F "file=@$FILE"',
  ].join('\n')
}
