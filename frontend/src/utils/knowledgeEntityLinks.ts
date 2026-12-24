export type KBEntityKind = 'kb' | 'doc' | 'chunk'

export interface KBEntityRef {
  kind: KBEntityKind
  id: string
}

export type KBEntityLinkLabels = Record<KBEntityKind, string>

export const KB_ENTITY_LINK_CLASS = 'wekbgo-entity-link'

const URI_BODY = '(kb|doc|chunk)/([0-9A-Za-z][0-9A-Za-z_-]*)'
const URI_EXACT_RE = new RegExp(`^wekbgo://${URI_BODY}$`, 'i')
const URI_IN_TEXT_RE = new RegExp(`wekbgo://${URI_BODY}`, 'gi')
const HREF_RE = /\bhref\s*=\s*(?:"([^"]*)"|'([^']*)')/i
const SKIPPED_TAGS = new Set(['code', 'pre', 'a', 'button', 'svg', 'math'])

/** Parses a `wekbgo://kb|doc|chunk/<id>` durable URI emitted by the model-context codec. */
export function parseKBEntityURI(value: string | null | undefined): KBEntityRef | null {
  const match = URI_EXACT_RE.exec((value || '').trim())
  if (!match) return null
  return { kind: match[1].toLowerCase() as KBEntityKind, id: match[2] }
}

function escapeHtml(text: string): string {
  return text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
}

function entityOpenTag(ref: KBEntityRef, labels: KBEntityLinkLabels): string {
  return `<span class="${KB_ENTITY_LINK_CLASS}" role="link" tabindex="0" ` +
    `title="${escapeHtml(labels[ref.kind])}" data-entity-kind="${ref.kind}" data-entity-id="${ref.id}">`
}

/**
 * Turns `wekbgo://` URIs in rendered chat HTML into clickable entity chips.
 * Markdown links keep their text; bare URIs in prose show the real ID, since
 * the model writes them where an ID is meant. The kind label is the tooltip.
 * Text inside code, pre and ordinary links is left alone. Must run before
 * DOMPurify, whose URI allowlist would otherwise strip the `wekbgo:` scheme.
 */
export function renderKBEntityLinks(html: string, labels: KBEntityLinkLabels): string {
  if (!html || !/wekbgo:\/\//i.test(html)) return html
  const parts = html.split(/(<[^>]*>)/)
  const skipDepth = new Map<string, number>()
  let skipping = 0
  let entityAnchorOpen = false

  for (let i = 0; i < parts.length; i++) {
    const part = parts[i]
    if (!part) continue
    if (part.startsWith('<')) {
      const tag = /^<\s*(\/?)\s*([a-zA-Z][\w-]*)/.exec(part)
      if (!tag) continue
      const closing = tag[1] === '/'
      const name = tag[2].toLowerCase()
      if (name === 'a' && closing && entityAnchorOpen) {
        parts[i] = '</span>'
        entityAnchorOpen = false
        continue
      }
      if (name === 'a' && !closing && skipping === 0) {
        const hrefMatch = HREF_RE.exec(part)
        const ref = parseKBEntityURI(hrefMatch?.[1] ?? hrefMatch?.[2])
        if (ref) {
          parts[i] = entityOpenTag(ref, labels)
          entityAnchorOpen = true
          continue
        }
      }
      if (!SKIPPED_TAGS.has(name) || part.endsWith('/>')) continue
      const depth = skipDepth.get(name) || 0
      if (closing) {
        if (depth > 0) {
          skipDepth.set(name, depth - 1)
          skipping--
        }
      } else {
        skipDepth.set(name, depth + 1)
        skipping++
      }
      continue
    }
    if (skipping > 0 || entityAnchorOpen) continue
    parts[i] = part.replace(URI_IN_TEXT_RE, (_m, kind: string, id: string) => {
      const ref = { kind: kind.toLowerCase() as KBEntityKind, id }
      return `${entityOpenTag(ref, labels)}${id}</span>`
    })
  }
  return parts.join('')
}
