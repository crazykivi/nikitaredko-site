import MarkdownItCallable from 'markdown-it'
import type { MarkdownIt, RendererRule } from 'markdown-it'
import markdownItContainer from 'markdown-it-container'
import hljs from 'highlight.js/lib/core'
import bash from 'highlight.js/lib/languages/bash'
import c from 'highlight.js/lib/languages/c'
import cpp from 'highlight.js/lib/languages/cpp'
import csharp from 'highlight.js/lib/languages/csharp'
import css from 'highlight.js/lib/languages/css'
import diff from 'highlight.js/lib/languages/diff'
import dockerfile from 'highlight.js/lib/languages/dockerfile'
import go from 'highlight.js/lib/languages/go'
import graphql from 'highlight.js/lib/languages/graphql'
import http from 'highlight.js/lib/languages/http'
import ini from 'highlight.js/lib/languages/ini'
import java from 'highlight.js/lib/languages/java'
import javascript from 'highlight.js/lib/languages/javascript'
import json from 'highlight.js/lib/languages/json'
import kotlin from 'highlight.js/lib/languages/kotlin'
import makefile from 'highlight.js/lib/languages/makefile'
import markdown from 'highlight.js/lib/languages/markdown'
import nginx from 'highlight.js/lib/languages/nginx'
import php from 'highlight.js/lib/languages/php'
import plaintext from 'highlight.js/lib/languages/plaintext'
import powershell from 'highlight.js/lib/languages/powershell'
import python from 'highlight.js/lib/languages/python'
import ruby from 'highlight.js/lib/languages/ruby'
import rust from 'highlight.js/lib/languages/rust'
import scss from 'highlight.js/lib/languages/scss'
import shell from 'highlight.js/lib/languages/shell'
import sql from 'highlight.js/lib/languages/sql'
import typescript from 'highlight.js/lib/languages/typescript'
import xml from 'highlight.js/lib/languages/xml'
import yaml from 'highlight.js/lib/languages/yaml'
import { resolveApiUrl } from './apiUrl'

const HIGHLIGHT_LANGUAGES = {
  bash,
  c,
  cpp,
  csharp,
  css,
  diff,
  dockerfile,
  go,
  graphql,
  http,
  ini,
  java,
  javascript,
  json,
  kotlin,
  makefile,
  markdown,
  nginx,
  php,
  plaintext,
  powershell,
  python,
  ruby,
  rust,
  scss,
  shell,
  sql,
  typescript,
  xml,
  yaml,
}

for (const [name, language] of Object.entries(HIGHLIGHT_LANGUAGES)) {
  hljs.registerLanguage(name, language)
}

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

function escapeHtml(value: string): string {
  return value.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
}

function renderHighlight(str: string, lang: string): string {
  // Keep non-standard labels containing quotes so they are escaped in the output instead of silently
  // rewritten to plaintext; all other unknown languages fall back to plaintext.
  const language = lang && (hljs.getLanguage(lang) || lang.includes('"')) ? lang : 'plaintext'
  let highlighted: string
  try {
    highlighted = hljs.highlight(str, { language }).value
  } catch {
    highlighted = hljs.highlightAuto(str).value
  }
  const safeLang = escapeHtml(language)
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
  const defaultHeadingOpen: RendererRule =
    md.renderer.rules.heading_open ?? ((tokens, idx, options, _env, self) => self.renderToken(tokens, idx, options))

  md.renderer.rules.heading_open = (tokens, idx, options, env, self) => {
    const nextToken = tokens[idx + 1]
    if (nextToken?.type === 'inline') {
      const state = env as { headingSlugs?: Map<string, number> }
      if (!state.headingSlugs) state.headingSlugs = new Map<string, number>()
      tokens[idx].attrSet('id', dedupeHeadingId(slugify(nextToken.content), state.headingSlugs))
    }
    return defaultHeadingOpen(tokens, idx, options, env, self)
  }
}

function resolveImageSources(md: MarkdownIt): void {
  const defaultImage: RendererRule =
    md.renderer.rules.image ?? ((tokens, idx, options, _env, self) => self.renderToken(tokens, idx, options))
  md.renderer.rules.image = (tokens, idx, options, env, self) => {
    const src = tokens[idx].attrGet('src')
    if (typeof src === 'string' && src) tokens[idx].attrSet('src', resolveApiUrl(src))
    tokens[idx].attrSet('loading', 'lazy')
    return defaultImage(tokens, idx, options, env, self)
  }

  const addLazyLoading = (html: string): string =>
    html.replace(/<img\b(?![^>]*\bloading=)([^>]*)>/gi, '<img loading="lazy"$1>')

  const resolveHtmlSrc = (html: string): string =>
    addLazyLoading(
      html.replace(/(\bsrc=(["']))(\/api\/[^"']*)/gi, (_m, prefix, _q, url) => `${prefix}${resolveApiUrl(url)}`),
    )

  const defaultHtmlBlock: RendererRule = md.renderer.rules.html_block ?? ((tokens, idx) => tokens[idx].content)
  md.renderer.rules.html_block = (tokens, idx, options, env, self) =>
    resolveHtmlSrc(defaultHtmlBlock(tokens, idx, options, env, self))

  const defaultHtmlInline: RendererRule = md.renderer.rules.html_inline ?? ((tokens, idx) => tokens[idx].content)
  md.renderer.rules.html_inline = (tokens, idx, options, env, self) =>
    resolveHtmlSrc(defaultHtmlInline(tokens, idx, options, env, self))
}

export function createMarkdownRenderer(): MarkdownIt {
  const md = new MarkdownItCallable({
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
