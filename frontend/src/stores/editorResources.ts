import { defineStore } from 'pinia'
import { ref } from 'vue'
import {
  getPromptTemplates,
  getParserEngines,
  getSystemInfo,
  type PromptTemplatesConfig,
  type ParserEngineInfo,
  type SystemInfo,
} from '@/api/system'
import { listMCPServices, type MCPService } from '@/api/mcp-service'
import {
  listSkillCatalog,
  listSkills,
  type AgentScope,
  type SkillCatalogItem,
  type SkillInfo,
} from '@/api/skill'
import { getAgentTools, getAgentTypePresets, getPlaceholders, type AgentToolCatalog, type AgentTypePreset, type PlaceholdersResponse } from '@/api/agent'
import { getRetrievalConfig } from '@/api/retrieval'
import { createCachedResource } from './resourceCache'

type EditorResourceKey =
  | 'mcpServices'
  | 'skills'
  | 'skillCatalog'
  | 'agentTypePresets'
  | 'agentTools'
  | 'promptTemplates'
  | 'placeholders'
  | 'retrievalConfig'
  | 'parserEngines'
  | 'systemInfo'

/**
 * 智能体编辑器 / 知识库页面共用的配置类资源快照。
 * 与 chatResources 同一套约定：无 TTL，每次 ensure 发一次请求（并发共用），
 * 写操作后显式 `ensureX(true)` 或 `invalidate()`。
 */
export const useEditorResourcesStore = defineStore('editorResources', () => {
  const mcpServices = ref<MCPService[]>([])
  const mcpServicesScope = ref('')
  const skills = ref<SkillInfo[]>([])
  const skillsAvailable = ref(false)
  const skillsConfigId = ref('')
  const skillCatalog = ref<SkillCatalogItem[]>([])
  const agentTypePresets = ref<AgentTypePreset[]>([])
  const agentTools = ref<AgentToolCatalog | null>(null)
  const promptTemplates = ref<PromptTemplatesConfig | null>(null)
  const placeholders = ref<PlaceholdersResponse | null>(null)
  const retrievalConfig = ref<Record<string, unknown> | null>(null)
  const parserEngines = ref<ParserEngineInfo[]>([])
  const systemInfo = ref<SystemInfo | null>(null)

  // 缓存键包含智能体 ID，防止切换智能体后仍显示上一个智能体的候选项。
  function scopeKey(configId: string, agent?: AgentScope): string {
    if (!agent?.agentId) return configId
    return `${configId}@${agent.agentId}`
  }

  let mcpServicesRequestScope: { key: string; agent?: AgentScope } = { key: '' }
  const mcpServicesResource = createCachedResource(
    async () => {
      const scope = mcpServicesRequestScope
      const list = await listMCPServices(scope.agent)
      return { key: scope.key, list: Array.isArray(list) ? list : [] }
    },
    ({ key, list }) => {
      mcpServicesScope.value = key
      mcpServices.value = list
    },
  )

  let skillsRequestScope: { key: string; configId: string; agent?: AgentScope } = { key: '', configId: '' }
  const skillsResource = createCachedResource(
    async () => {
      const scope = skillsRequestScope
      if (!scope.configId) {
        return { key: scope.key, available: false, list: [] as SkillInfo[] }
      }
      try {
        const skillsRes = await listSkills(scope.configId, scope.agent)
        return {
          key: scope.key,
          available: skillsRes.skills_available !== false,
          list: skillsRes.data && skillsRes.data.length > 0 ? skillsRes.data : [],
        }
      } catch {
        return { key: scope.key, available: false, list: [] as SkillInfo[] }
      }
    },
    ({ key, available, list }) => {
      skillsConfigId.value = key
      skillsAvailable.value = available
      skills.value = list
    },
  )

  const skillCatalogResource = createCachedResource(
    async () => {
      const res = await listSkillCatalog()
      return Array.isArray(res?.data) ? res.data : []
    },
    (rows) => {
      skillCatalog.value = rows
    },
  )

  const agentTypePresetsResource = createCachedResource(
    async () => {
      const presetsRes: any = await getAgentTypePresets()
      return presetsRes?.data && Array.isArray(presetsRes.data) ? (presetsRes.data as AgentTypePreset[]) : []
    },
    (rows) => {
      agentTypePresets.value = rows
    },
  )

  const agentToolsResource = createCachedResource(
    async () => {
      const res: any = await getAgentTools()
      return res?.data && Array.isArray(res.data.tools) ? (res.data as AgentToolCatalog) : null
    },
    (catalog) => {
      agentTools.value = catalog
    },
  )

  const promptTemplatesResource = createCachedResource(
    async () => {
      const tmplRes = await getPromptTemplates()
      return tmplRes?.data ?? null
    },
    (config) => {
      promptTemplates.value = config
    },
  )

  const placeholdersResource = createCachedResource(
    async () => {
      const placeholdersRes = await getPlaceholders()
      return placeholdersRes?.data ?? null
    },
    (data) => {
      placeholders.value = data
    },
  )

  const retrievalConfigResource = createCachedResource(
    async () => {
      const retrievalRes: any = await getRetrievalConfig()
      return (retrievalRes?.data ?? null) as Record<string, unknown> | null
    },
    (config) => {
      retrievalConfig.value = config
    },
  )

  const parserEnginesResource = createCachedResource(
    async () => {
      const resp = await getParserEngines()
      return resp?.data && Array.isArray(resp.data) ? resp.data : []
    },
    (rows) => {
      parserEngines.value = rows
    },
  )

  const systemInfoResource = createCachedResource(
    async () => {
      const response = await getSystemInfo()
      return response?.data ?? null
    },
    (info) => {
      systemInfo.value = info
    },
  )

  const resources: Record<EditorResourceKey, ReturnType<typeof createCachedResource>> = {
    mcpServices: mcpServicesResource,
    skills: skillsResource,
    skillCatalog: skillCatalogResource,
    agentTypePresets: agentTypePresetsResource,
    agentTools: agentToolsResource,
    promptTemplates: promptTemplatesResource,
    placeholders: placeholdersResource,
    retrievalConfig: retrievalConfigResource,
    parserEngines: parserEnginesResource,
    systemInfo: systemInfoResource,
  }

  async function ensureMcpServices(agent?: AgentScope, force = false): Promise<void> {
    const key = scopeKey('', agent)
    // 换了作用域：作废飞行中的旧请求，且必须排在它后面重新发。
    if (key !== mcpServicesRequestScope.key) {
      mcpServicesResource.invalidate()
      force = true
    }
    mcpServicesRequestScope = { key, agent }
    return mcpServicesResource.ensure(force)
  }

  async function ensureSkills(
    sandboxConfigId?: string,
    agent?: AgentScope,
    force = false,
  ): Promise<void> {
    const configId = sandboxConfigId?.trim() || ''
    const key = scopeKey(configId, agent)
    if (key !== skillsRequestScope.key) {
      skillsResource.invalidate()
      force = true
    }
    skillsRequestScope = { key, configId, agent }
    return skillsResource.ensure(force)
  }

  async function ensureSkillCatalog(force = false): Promise<void> {
    return skillCatalogResource.ensure(force)
  }

  async function ensureAgentTypePresets(force = false): Promise<void> {
    return agentTypePresetsResource.ensure(force)
  }

  async function ensureAgentTools(force = false): Promise<void> {
    return agentToolsResource.ensure(force)
  }

  async function ensurePromptTemplates(force = false): Promise<void> {
    return promptTemplatesResource.ensure(force)
  }

  async function ensurePlaceholders(force = false): Promise<void> {
    return placeholdersResource.ensure(force)
  }

  async function ensureRetrievalConfig(force = false): Promise<void> {
    return retrievalConfigResource.ensure(force)
  }

  async function ensureParserEngines(force = false): Promise<void> {
    return parserEnginesResource.ensure(force)
  }

  async function ensureSystemInfo(force = false): Promise<void> {
    return systemInfoResource.ensure(force)
  }

  /** 智能体编辑器打开时预取的依赖（不含 IM channels / 单 KB shares） */
  async function prefetchAgentEditorDeps(force = false): Promise<void> {
    await Promise.all([


      ensureMcpServices(undefined, force),
      ensureAgentTypePresets(force),
      ensureAgentTools(force),
      ensurePromptTemplates(force),
      ensurePlaceholders(force),
      ensureRetrievalConfig(force),
    ])
  }

  function invalidate(...keys: EditorResourceKey[]) {
    if (keys.length === 0) {
      ;(Object.keys(resources) as EditorResourceKey[]).forEach((k) => resources[k].invalidate())
      mcpServices.value = []
      mcpServicesScope.value = ''
      mcpServicesRequestScope = { key: '' }
      skills.value = []
      skillsAvailable.value = false
      skillsConfigId.value = ''
      skillsRequestScope = { key: '', configId: '' }
      skillCatalog.value = []
      agentTypePresets.value = []
      agentTools.value = null
      promptTemplates.value = null
      placeholders.value = null
      retrievalConfig.value = null
      parserEngines.value = []
      systemInfo.value = null
      return
    }
    keys.forEach((k) => resources[k].invalidate())
  }

  return {
    mcpServices,
    skills,
    skillsAvailable,
    skillCatalog,
    agentTypePresets,
    agentTools,
    promptTemplates,
    placeholders,
    retrievalConfig,
    parserEngines,
    systemInfo,
    ensureMcpServices,
    ensureSkills,
    ensureSkillCatalog,
    ensureAgentTypePresets,
    ensureAgentTools,
    ensurePromptTemplates,
    ensurePlaceholders,
    ensureRetrievalConfig,
    ensureParserEngines,
    ensureSystemInfo,
    prefetchAgentEditorDeps,
    invalidate,
  }
})
