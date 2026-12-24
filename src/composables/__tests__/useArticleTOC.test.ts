import { describe, it, expect } from 'vitest'
import { ref } from 'vue'
import { useArticleTOC } from '../useArticleTOC'

describe('useArticleTOC', () => {
    it('extracts only h2 and h3 headings', () => {
        const content = ref('# H1\n## H2\n### H3\n#### H4\n##### H5')
        const { tocItems } = useArticleTOC(content)
        expect(tocItems.value).toEqual([
            { id: 'h2', text: 'H2', level: 2 },
            { id: 'h3', text: 'H3', level: 3 },
        ])
    })

    it('sets level to number of hashes and id to slugify', () => {
        const content = ref('## Hello, World!\n### Привет Мир')
        const { tocItems } = useArticleTOC(content)
        expect(tocItems.value).toEqual([
            { id: 'hello-world', text: 'Hello, World!', level: 2 },
            { id: 'привет-мир', text: 'Привет Мир', level: 3 },
        ])
    })

    it('skips headings inside ``` code blocks', () => {
        const content = ref('## Visible\n```\n## Hidden\n### Hidden2\n```\n### Visible2')
        const { tocItems } = useArticleTOC(content)
        expect(tocItems.value.map((i) => i.text)).toEqual(['Visible', 'Visible2'])
    })

    it('skips headings inside ``` block with info string', () => {
        const content = ref('```go\n## Not a heading\nfunc main() {}\n```\n## Real')
        const { tocItems } = useArticleTOC(content)
        expect(tocItems.value).toEqual([{ id: 'real', text: 'Real', level: 2 }])
    })

    it('returns empty array for undefined content', () => {
        const content = ref<string | undefined>(undefined)
        const { tocItems } = useArticleTOC(content)
        expect(tocItems.value).toEqual([])
    })

    it('returns empty array for empty content', () => {
        const content = ref('')
        const { tocItems } = useArticleTOC(content)
        expect(tocItems.value).toEqual([])
    })

    it('updates reactively when content changes', () => {
        const content = ref('## First')
        const { tocItems } = useArticleTOC(content)
        expect(tocItems.value).toEqual([{ id: 'first', text: 'First', level: 2 }])

        content.value = '## Second\n### Third'
        expect(tocItems.value).toEqual([
            { id: 'second', text: 'Second', level: 2 },
            { id: 'third', text: 'Third', level: 3 },
        ])
    })

    it('deduplicates repeated heading ids in sync with the renderer', () => {
        const content = ref('# Intro\n## Intro\n## Intro\n### Intro')
        const { tocItems } = useArticleTOC(content)
        expect(tocItems.value).toEqual([
            { id: 'intro-1', text: 'Intro', level: 2 },
            { id: 'intro-2', text: 'Intro', level: 2 },
            { id: 'intro-3', text: 'Intro', level: 3 },
        ])
    })
})
