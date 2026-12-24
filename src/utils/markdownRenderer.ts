import MarkdownIt from 'markdown-it'
import markdownItContainer from 'markdown-it-container'
import hljs from 'highlight.js'
import { resolveApiUrl } from './apiUrl'

const BLOCK_TYPES = ['warning', 'info', 'success', 'danger', 'tip', 'note']
const STRUCTURAL_BLOCKS = new Set(['stats', 'timeline', 'stack'])

export const slugify = (text: string): string =>
    text
        .toLowerCase()
        .replace(/[^\wа-яё\s-]/gi, '')
        .replace(/\s+/g, '-')
        .replace(/-+/g, '-')
        .replace(/^-|-$/g, '')

export function dedupeHeadingId(base: string, seen: Map<string, number>): string {
    const count = seen.get(base) ?? 0
    seen.set(base, count + 1)
    return count === 0 ? base : `${base}-${count}`
}

function renderHighlight(str: string, lang: string): string {
    const language = lang && hljs.getLanguage(lang) ? lang : 'plaintext'
    let highlighted: string
    try {
        highlighted = hljs.highlight(str, { language }).value
    } catch {
        highlighted = hljs.highlightAuto(str).value
    }
    const safeLang = language.replace(/"/g, '&quot;')
    return (
        `<div class="code-block-wrapper relative group" data-language="${safeLang}">` +
        `<div class="code-header justify-between flex items-center gap-3 px-4 py-2 bg-muted/80 border-b border-border rounded-t-lg">` +
        `<span class="text-xs text-muted font-mono uppercase">${safeLang}</span>` +
        `</div>` +
        `<pre class="!mt-0 !mb-0 !rounded-t-none"><code class="hljs language-${safeLang}">${highlighted}</code></pre>` +
        `</div>`
    )
}

function registerContainers(md: MarkdownIt): void {
    for (const blockType of BLOCK_TYPES) {
        md.use(markdownItContainer, blockType, {
            validate: (params: string) => params.trim() === blockType,
            render: (tokens: any[], idx: number) => {
                if (tokens[idx].nesting === 1) {
                    const showTitle = !STRUCTURAL_BLOCKS.has(blockType)
                    const title = blockType.charAt(0).toUpperCase() + blockType.slice(1)
                    const titleHtml = showTitle ? `<p class="custom-block-title">${title}</p>\n` : ''
                    return `<div class="custom-block ${blockType}">\n${titleHtml}`
                }
                return '</div>\n'
            },
        })
    }
}

function overrideHeadings(md: MarkdownIt): void {
    const defaultHeadingOpen =
        md.renderer.rules.heading_open ??
        ((tokens, idx, options, _env, self) => self.renderToken(tokens, idx, options))

    md.renderer.rules.heading_open = (tokens, idx, options, env, self) => {
        const nextToken = tokens[idx + 1]
        if (nextToken?.type === 'inline') {
            const state = env as { headingSlugs?: Map<string, number> }
            if (!state.headingSlugs) state.headingSlugs = new Map<string, number>()
            tokens[idx].attrSet(
                'id',
                dedupeHeadingId(slugify(nextToken.content), state.headingSlugs),
            )
        }
        return defaultHeadingOpen(tokens, idx, options, env, self)
    }
}

function resolveImageSources(md: MarkdownIt): void {
    const defaultImage =
        md.renderer.rules.image ??
        ((tokens, idx, options, _env, self) => self.renderToken(tokens, idx, options))
    md.renderer.rules.image = (tokens, idx, options, env, self) => {
        const src = tokens[idx].attrGet('src')
        if (src) tokens[idx].attrSet('src', resolveApiUrl(src))
        tokens[idx].attrSet('loading', 'lazy')
        return defaultImage(tokens, idx, options, env, self)
    }

    const addLazyLoading = (html: string): string =>
        html.replace(/<img\b(?![^>]*\bloading=)([^>]*)>/gi, '<img loading="lazy"$1>')

    const resolveHtmlSrc = (html: string): string =>
        addLazyLoading(
            html.replace(/(\bsrc=(["']))(\/api\/[^"']*)/gi, (_m, prefix, _q, url) => `${prefix}${resolveApiUrl(url)}`),
        )

    const defaultHtmlBlock =
        md.renderer.rules.html_block ?? ((tokens, idx) => tokens[idx].content)
    md.renderer.rules.html_block = (tokens, idx, options, env, self) =>
        resolveHtmlSrc(defaultHtmlBlock(tokens, idx, options, env, self))

    const defaultHtmlInline =
        md.renderer.rules.html_inline ?? ((tokens, idx) => tokens[idx].content)
    md.renderer.rules.html_inline = (tokens, idx, options, env, self) =>
        resolveHtmlSrc(defaultHtmlInline(tokens, idx, options, env, self))
}

export function createMarkdownRenderer(): MarkdownIt {
    const md = new MarkdownIt({
        html: true,
        linkify: true,
        typographer: true,
        breaks: true,
        highlight: renderHighlight,
    })
    registerContainers(md)
    overrideHeadings(md)
    resolveImageSources(md)
    return md
}