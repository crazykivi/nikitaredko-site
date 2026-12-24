import { computed, type Ref } from 'vue'
import { dedupeHeadingId, slugify } from '../utils/markdownRenderer'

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
    let inCodeBlock = false

    for (const line of markdown.split('\n')) {
        const trimmed = line.trim()
        if (trimmed.startsWith('```')) {
            inCodeBlock = !inCodeBlock
            continue
        }
        if (inCodeBlock) continue

        const match = trimmed.match(/^(#{1,6})\s+(.+)$/)
        if (match) {
            const text = match[2].trim()
            const level = match[1].length
            const id = dedupeHeadingId(slugify(text), seen)
            if (level >= 2 && level <= 3) {
                headings.push({ id, text, level })
            }
        }
    }
    return headings
}