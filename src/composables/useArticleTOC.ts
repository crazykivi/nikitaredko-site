import { computed, type Ref } from 'vue'
import { createMarkdownRenderer, dedupeHeadingId, slugify } from '../utils/markdownRenderer'

const tocParser = createMarkdownRenderer()

export interface TOCItem {
    id: string
    text: string
    level: number
}

export function useArticleTOC(content: Ref<string | undefined>) {
    const tocItems = computed<TOCItem[]>(() => {
        if (!content.value) return []
        return extractHeadings(content.value)
    })
    return { tocItems }
}

function extractHeadings(markdown: string): TOCItem[] {
    const headings: TOCItem[] = []
    const seen = new Map<string, number>()
    const tokens = tocParser.parse(markdown, {})
    for (let i = 0; i < tokens.length; i++) {
        const token = tokens[i]
        if (token.type !== 'heading_open') continue
        const inline = tokens[i + 1]
        if (inline?.type !== 'inline') continue
        const level = Number(token.tag.slice(1))
        const id = dedupeHeadingId(slugify(inline.content), seen)
        if (level >= 2 && level <= 3) {
            headings.push({ id, text: inline.content.trim(), level })
        }
    }
    return headings
}