
// 示例使用环境变量，由调用者填写密钥和知识库 ID。
export function buildKnowledgeExample(base: string, signed: boolean): string {
  const headers = ['-H "X-API-Key: $WEKBGO_API_KEY"']
  if (signed) headers.push('-H "X-External-User-Token: $EXTERNAL_USER_TOKEN"')
  const curl = 'curl -fsS ' + headers.join(' ')
  const quotedBase = "'" + base.replaceAll("'", "'\"'\"'") + "'"
  return [
    'API=' + quotedBase,
    curl + ' "$API/knowledge-bases"',
    '',
    curl + ' "$API/knowledge-search" -H "Content-Type: application/json" ' +
      String.raw`-d "{\"query\":\"example\",\"knowledge_base_ids\":[\"$KB_ID\"]}"`,
    '',
    curl + ' "$API/knowledge-bases/$FAQ_ID/faq/entries"',
    curl + ' "$API/knowledge-bases/$WIKI_ID/wiki/pages"',
    '',
    curl + ' "$API/knowledge-bases/$KB_ID/knowledge/file" -F "file=@$FILE"',
  ].join('\n')
}
