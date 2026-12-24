import { describe, it, expect } from 'vitest'
import { buildArticleSeo } from '../articleSeo'
import type { Article } from '../../services/api'

function makeArticle(overrides: Partial<Article> = {}): Article {
    return {
        id: 'art-1',
        title: 'Test Article',
        excerpt: 'Short excerpt',
        content: 'Full content',
        createdAt: '2025-01-02T00:00:00Z',
        publishedAt: '2025-01-03T00:00:00Z',
        readTime: 5,
        tags: ['vue', 'ts'],
        collectionId: 'coll-1',
        collectionName: 'Blog',
        isDraft: false,
        ...overrides,
    }
}

describe('buildArticleSeo', () => {
    it('returns minimal head for null article', () => {
        const head = buildArticleSeo(null)
        expect(head).toEqual({ title: 'Nikita Redko', script: [] })
    })

    it('builds title as "<title> | Nikita Redko"', () => {
        const head = buildArticleSeo(makeArticle({ title: 'My Post' }))
        expect(head.title).toBe('My Post | Nikita Redko')
    })

    it('uses excerpt for description', () => {
        const head = buildArticleSeo(makeArticle({ excerpt: 'Excerpt text', content: 'Other' }))
        const desc = (head.meta as any[]).find((m) => m.name === 'description')
        expect(desc.content).toBe('Excerpt text')
    })

    it('falls back to content when excerpt is empty', () => {
        const head = buildArticleSeo(makeArticle({ excerpt: '', content: 'Content text' }))
        const desc = (head.meta as any[]).find((m) => m.name === 'description')
        expect(desc.content).toBe('Content text')
    })

    it('strips forbidden nodes from description', () => {
        const html =
            '<p>Keep</p><script>evil()</script><style>.x{}</style>' +
            '<noscript>no</noscript><template>tpl</template><iframe>frame</iframe>' +
            '<object>obj</object><embed><svg>svg</svg><math>math</math>'
        const head = buildArticleSeo(makeArticle({ excerpt: html }))
        const desc = (head.meta as any[]).find((m) => m.name === 'description')
        expect(desc.content).toBe('Keep')
    })

    it('collapses whitespace in description', () => {
        const head = buildArticleSeo(makeArticle({ excerpt: '  Hello\n\n   world   !  ' }))
        const desc = (head.meta as any[]).find((m) => m.name === 'description')
        expect(desc.content).toBe('Hello world !')
    })

    it('truncates description to 150 characters', () => {
        const long = 'a'.repeat(300)
        const head = buildArticleSeo(makeArticle({ excerpt: long }))
        const desc = (head.meta as any[]).find((m) => m.name === 'description')
        expect(desc.content.length).toBe(150)
    })

    it('uses default description when result is empty', () => {
        const head = buildArticleSeo(makeArticle({ excerpt: '', content: '' }))
        const desc = (head.meta as any[]).find((m) => m.name === 'description')
        expect(desc.content).toBe('Статья на сайте Никиты Редко')
    })

    it('uses default description when only forbidden nodes present', () => {
        const head = buildArticleSeo(makeArticle({ excerpt: '<script>evil()</script>' }))
        const desc = (head.meta as any[]).find((m) => m.name === 'description')
        expect(desc.content).toBe('Статья на сайте Никиты Редко')
    })

    it('populates og and twitter meta tags', () => {
        const article = makeArticle({ id: 'abc', title: 'Title' })
        const head = buildArticleSeo(article)
        const meta = head.meta as any[]
        const byProp = (key: string, value: string) =>
            meta.find((m) => m[key] === value)

        const origin = window.location.origin
        const href = window.location.href
        const ogImage = `${origin}/api/og/abc`

        expect(byProp('property', 'og:title').content).toBe('Title | Nikita Redko')
        expect(byProp('property', 'og:description').content).toBe('Short excerpt')
        expect(byProp('property', 'og:type').content).toBe('article')
        expect(byProp('property', 'og:url').content).toBe(href)
        expect(byProp('property', 'og:image').content).toBe(ogImage)
        expect(byProp('property', 'og:site_name').content).toBe('Nikita Redko')
        expect(byProp('name', 'twitter:card').content).toBe('summary_large_image')
        expect(byProp('name', 'twitter:title').content).toBe('Title | Nikita Redko')
        expect(byProp('name', 'twitter:description').content).toBe('Short excerpt')
        expect(byProp('name', 'twitter:image').content).toBe(ogImage)
    })

    it('sets canonical link to location.href', () => {
        const head = buildArticleSeo(makeArticle())
        expect((head.link as any[])[0]).toEqual({
            rel: 'canonical',
            href: window.location.href,
        })
    })

    it('builds JSON-LD with datePublished fallback and keywords', () => {
        const article = makeArticle({
            publishedAt: '',
            createdAt: '2025-02-02T00:00:00Z',
            tags: ['alpha', 'beta'],
        })
        const head = buildArticleSeo(article)
        const script = (head.script as any[])[0]
        expect(script.type).toBe('application/ld+json')
        const json = JSON.parse(script.innerHTML)
        expect(json.datePublished).toBe('2025-02-02T00:00:00Z')
        expect(json.keywords).toBe('alpha, beta')
        expect(json.dateModified).toBe('2025-02-02T00:00:00Z')
    })

    it('uses publishedAt when present for datePublished', () => {
        const article = makeArticle({
            publishedAt: '2025-03-03T00:00:00Z',
            createdAt: '2025-01-01T00:00:00Z',
        })
        const head = buildArticleSeo(article)
        const json = JSON.parse((head.script as any[])[0].innerHTML)
        expect(json.datePublished).toBe('2025-03-03T00:00:00Z')
    })

    it('escapes "<" in JSON-LD innerHTML', () => {
        const article = makeArticle({ title: 'Danger </script> <tag>' })
        const head = buildArticleSeo(article)
        const innerHTML = (head.script as any[])[0].innerHTML as string
        expect(innerHTML).not.toContain('<')
        expect(innerHTML).toContain('\\u003c')
        const json = JSON.parse(innerHTML)
        expect(json.headline).toBe('Danger </script> <tag>')
    })

    it('handles missing tags gracefully', () => {
        const article = makeArticle({ tags: undefined as any })
        const head = buildArticleSeo(article)
        const json = JSON.parse((head.script as any[])[0].innerHTML)
        expect(json.keywords).toBe('')
    })

    it('uses updatedAt for dateModified when present', () => {
        const article = makeArticle({
            createdAt: '2025-01-01T00:00:00Z',
            updatedAt: '2025-06-01T00:00:00Z',
        })
        const head = buildArticleSeo(article)
        const json = JSON.parse((head.script as any[])[0].innerHTML)
        expect(json.dateModified).toBe('2025-06-01T00:00:00Z')
    })

    it('uses the site logo instead of the article og image for publisher', () => {
        const head = buildArticleSeo(makeArticle({ id: 'art-1' }))
        const json = JSON.parse((head.script as any[])[0].innerHTML)
        expect(json.publisher.logo.url).toBe(`${window.location.origin}/icons/icon-192.png`)
    })

    it('strips query and hash from canonical and og:url', () => {
        const original = window.location.pathname + window.location.search + window.location.hash
        window.history.replaceState({}, '', '/articles/art-1?utm_source=test#section')
        try {
            const head = buildArticleSeo(makeArticle({ id: 'art-1' }))
            const canonical = (head.link as any[])[0]
            const ogUrl = (head.meta as any[]).find((m) => m.property === 'og:url')
            expect(canonical.href).toBe(`${window.location.origin}/articles/art-1`)
            expect(ogUrl.content).toBe(`${window.location.origin}/articles/art-1`)
        } finally {
            window.history.replaceState({}, '', original)
        }
    })
})
