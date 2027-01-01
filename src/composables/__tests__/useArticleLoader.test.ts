import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { reactive, nextTick } from 'vue'
import { flushPromises } from '@vue/test-utils'
import type { Article, CollectionWithArticles } from '../../services/api'
import { getArticle, getArticlesStructured } from '../../services/api'
import { useArticleLoader, STRUCTURED_CACHE_TTL_MS } from '../useArticleLoader'

let route: any = reactive({ params: { id: 'a1' }, query: {} })

vi.mock('vue-router', () => ({
    useRoute: () => route,
}))

vi.mock('../../services/api', () => ({
    getArticle: vi.fn(),
    getArticlesStructured: vi.fn(),
}))

function makeArticle(id: string, createdAt: string, overrides: Partial<Article> = {}): Article {
    return {
        id,
        title: `Title ${id}`,
        excerpt: '',
        createdAt,
        publishedAt: createdAt,
        readTime: 1,
        tags: [],
        collectionId: 'c1',
        collectionName: 'Collection',
        isDraft: false,
        ...overrides,
    }
}

describe('useArticleLoader', () => {
    let scrollTo: ReturnType<typeof vi.fn>

    beforeEach(() => {
        vi.clearAllMocks()
        route = reactive({ params: { id: 'a1' }, query: {} })
        scrollTo = vi.fn()
        vi.stubGlobal('scrollTo', scrollTo)
        window.scrollTo = scrollTo as any
    })

    afterEach(() => {
        vi.unstubAllGlobals()
    })

    it('loads article and structured collections in parallel', async () => {
        const article = makeArticle('a1', '2025-01-01')
        let resolveArticle!: (v: Article) => void
        const pendingArticle = new Promise<Article>((r) => (resolveArticle = r))
        ;(getArticle as any).mockReturnValue(pendingArticle)
        ;(getArticlesStructured as any).mockResolvedValue([])

        const { loadArticle, loading, article: articleRef } = useArticleLoader()

        const promise = loadArticle('a1')
        expect(getArticle).toHaveBeenCalledWith('a1', expect.any(AbortSignal))
        expect(getArticlesStructured).toHaveBeenCalledWith(expect.any(AbortSignal))
        expect(loading.value).toBe(true)

        resolveArticle(article)
        await promise
        expect(articleRef.value).toEqual(article)
        expect(loading.value).toBe(false)
        expect(scrollTo).toHaveBeenCalledWith({ top: 0, behavior: 'smooth' })
    })

    it('reuses structured cache across article loads within one loader', async () => {
        ;(getArticle as any).mockResolvedValue(makeArticle('a1', '2025-01-01'))
        ;(getArticlesStructured as any).mockResolvedValue([])

        const { loadArticle } = useArticleLoader()

        await loadArticle('a1')
        await loadArticle('a2')

        expect(getArticle).toHaveBeenCalledTimes(2)
        expect(getArticlesStructured).toHaveBeenCalledTimes(1)
    })

    it('refetches structured list after cache TTL expires', async () => {
        vi.useFakeTimers()
        try {
            ;(getArticle as any).mockResolvedValue(makeArticle('a1', '2025-01-01'))
            ;(getArticlesStructured as any).mockResolvedValue([])

            const { loadArticle } = useArticleLoader()

            await loadArticle('a1')
            vi.advanceTimersByTime(STRUCTURED_CACHE_TTL_MS + 1)
            await loadArticle('a2')

            expect(getArticlesStructured).toHaveBeenCalledTimes(2)
        } finally {
            vi.useRealTimers()
        }
    })

    it('sets error message on failure', async () => {
        ;(getArticle as any).mockRejectedValue(new Error('boom'))
        ;(getArticlesStructured as any).mockResolvedValue([])

        const { loadArticle, error, loading } = useArticleLoader()

        await loadArticle('a1')
        expect(error.value).toBe('boom')
        expect(loading.value).toBe(false)
    })

    it('sets fallback error for non-Error rejection', async () => {
        ;(getArticle as any).mockRejectedValue('nope')
        ;(getArticlesStructured as any).mockResolvedValue([])

        const { loadArticle, error } = useArticleLoader()

        await loadArticle('a1')
        expect(error.value).toBe('Failed to load article')
    })

    it('silently ignores AbortError', async () => {
        const abortErr = new Error('aborted')
        abortErr.name = 'AbortError'
        ;(getArticle as any).mockRejectedValue(abortErr)
        ;(getArticlesStructured as any).mockResolvedValue([])

        const { loadArticle, error } = useArticleLoader()

        await loadArticle('a1')
        expect(error.value).toBeNull()
    })

    it('aborts previous request and ignores stale response', async () => {
        const oldArticle = makeArticle('old', '2025-01-01')
        const newArticle = makeArticle('new', '2025-02-01')
        let resolveOld!: (v: Article) => void
        let resolveNew!: (v: Article) => void
        const pOld = new Promise<Article>((r) => (resolveOld = r))
        const pNew = new Promise<Article>((r) => (resolveNew = r))
        ;(getArticle as any).mockImplementation((id: string) => (id === 'old' ? pOld : pNew))
        ;(getArticlesStructured as any).mockResolvedValue([])

        const { loadArticle, article: articleRef } = useArticleLoader()

        const first = loadArticle('old')
        const firstSignal = (getArticle as any).mock.calls[0][1] as AbortSignal
        const second = loadArticle('new')
        expect(firstSignal.aborted).toBe(true)

        resolveOld(oldArticle)
        await first
        expect(articleRef.value).toBeNull()

        resolveNew(newArticle)
        await second
        expect(articleRef.value).toEqual(newArticle)
    })

    it('reloads when route.params.id changes and not for same id', async () => {
        ;(getArticle as any).mockResolvedValue(makeArticle('a1', '2025-01-01'))
        ;(getArticlesStructured as any).mockResolvedValue([])

        route.params.id = 'a1'
        useArticleLoader()

        route.params.id = 'a2'
        await nextTick()
        await flushPromises()
        expect(getArticle).toHaveBeenCalledTimes(1)
        expect(getArticle).toHaveBeenCalledWith('a2', expect.any(AbortSignal))

        route.params.id = 'a2'
        await nextTick()
        await flushPromises()
        expect(getArticle).toHaveBeenCalledTimes(1)
    })

    describe('prev/next navigation', () => {
        const child1 = makeArticle('child1', '2025-03-01', { collectionId: 'c1' })
        const child2 = makeArticle('child2', '2025-02-01', { collectionId: 'c1' })
        const root1 = makeArticle('root1', '2025-01-01', {
            collectionId: 'c1',
            children: [child1, child2],
        })
        const root2 = makeArticle('root2', '2025-04-01', { collectionId: 'c2' })

        const collections: CollectionWithArticles[] = [
            {
                id: 'c1',
                name: 'C1',
                color: null,
                icon: null,
                articles: [root1],
                articleCount: 1,
            },
            {
                id: 'c2',
                name: 'C2',
                color: null,
                icon: null,
                articles: [root2],
                articleCount: 1,
            },
        ]

        async function load(current: Article, query: Record<string, any> = {}) {
            route.query = query
            ;(getArticle as any).mockResolvedValue(current)
            ;(getArticlesStructured as any).mockResolvedValue(collections)
            const loader = useArticleLoader()
            await loader.loadArticle(current.id)
            return loader
        }

        it('flattens children and sorts by createdAt desc', async () => {
            const loader = await load(child2)
            expect(loader.prevArticle.value?.id).toBe('child1')
            expect(loader.nextArticle.value?.id).toBe('root1')
        })

        it('returns null prev at the first article and null next at the last', async () => {
            const first = await load(child1)
            expect(first.prevArticle.value).toBeNull()
            expect(first.nextArticle.value?.id).toBe('child2')

            const last = await load(root1)
            expect(last.nextArticle.value).toBeNull()
            expect(last.prevArticle.value?.id).toBe('child2')
        })

        it('filters by query.collection', async () => {
            const loader = await load(root2, { collection: 'c2' })
            expect(loader.prevArticle.value).toBeNull()
            expect(loader.nextArticle.value).toBeNull()
        })

        it('falls back to article.collectionId when query.collection is absent', async () => {
            const loader = await load(child1, {})
            expect(loader.prevArticle.value).toBeNull()
            expect(loader.nextArticle.value?.id).toBe('child2')
        })

        it('uses all collections when no collection is set', async () => {
            const noCollection = makeArticle('child1', '2025-03-01', { collectionId: '' })
            const loader = await load(noCollection, {})
            expect(loader.prevArticle.value?.id).toBe('root2')
            expect(loader.nextArticle.value?.id).toBe('child2')
        })

        it('returns null prev/next when article is not in sorted list', async () => {
            const unknown = makeArticle('missing', '2025-05-01', { collectionId: 'c2' })
            const loader = await load(unknown, {})
            expect(loader.prevArticle.value).toBeNull()
            expect(loader.nextArticle.value).toBeNull()
        })
    })
})
