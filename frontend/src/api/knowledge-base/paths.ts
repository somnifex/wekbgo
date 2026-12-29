const knowledgeBasePath = (id: string) => `/api/v1/knowledge-bases/${encodeURIComponent(id)}`

export const wikiBase = (id: string) => `${knowledgeBasePath(id)}/wiki`
export const graphBase = (id: string) => `${knowledgeBasePath(id)}/graph`
