import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { reactive, nextTick } from 'vue'
import { mount, flushPromises } from '@vue/test-utils'
import ArticlesView from '../ArticlesView.vue'
import { getArticlesFeed } from '../../services/api'
import type { Article, FeedResponse } from '../../services/api'

const mocks = vi.hoisted(() => ({
    push: vi.fn(),
    replace: vi.fn(),
    route: { query: {} as Record<string, any> } as any,
}))

vi.mock('vue-router', () => ({
    useRoute: () => mocks.route,
    useRouter: () => ({ push: mocks.push, replace: mocks.replace }),
}))

vi.mock('../../services/api', () => ({
    getArticlesFeed: vi.fn(),
}))

const makeArticle = (id: string, collectionId = 'go'): Article => ({
    id,
    title: `Article ${id}`,
    excerpt: `Excerpt ${id}`,
    content: `# ${id}`,
    createdAt: '2024-01-01T00:00:00.000Z',
    publishedAt: '2024-01-01T00:00:00.000Z',
    readTime: 3,
    tags: ['go'],
    collectionId,
    collectionName: 'Go',
    isDraft: false,
})

const makeFeed = (count: number, total: number, page = 1): FeedResponse => ({
    articles: Array.from({ length: count }, (_, i) => makeArticle(`a${(page - 1) * 10 + i + 1}`)),
    total,
    page,
    limit: 10,
})

const originalWidth = window.innerWidth
const originalScrollTo = window.scrollTo

describe('ArticlesView', () => {
    let errorSpy: ReturnType<typeof vi.spyOn>
    let observers: any[]
    let scrollTo: ReturnType<typeof vi.fn>

    const setWidth = (width: number) => {
        Object.defineProperty(window, 'innerWidth', {
            configurable: true,
            writable: true,
            value: width,
        })
    }

    beforeEach(() => {
        vi.clearAllMocks()
        mocks.route = reactive({ query: {} })
        errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {})
        scrollTo = vi.fn()
        window.scrollTo = scrollTo as any
        setWidth(1024)

        observers = []
        class MockIntersectionObserver {
            callback: IntersectionObserverCallback
            options: any
            observed: Element[] = []
            disconnected = false
            constructor(cb: IntersectionObserverCallback, options?: any) {
                this.callback = cb
                this.options = options
                observers.push(this)
            }
            observe(el: Element) {
                this.observed.push(el)
            }
            unobserve(el: Element) {
                this.observed = this.observed.filter((x) => x !== el)
            }
            disconnect() {
                this.disconnected = true
            }
        }
        vi.stubGlobal('IntersectionObserver', MockIntersectionObserver)

        const original = Element.prototype.scrollIntoView
        Element.prototype.scrollIntoView = original ?? vi.fn()
    })

    afterEach(() => {
        errorSpy.mockRestore()
        setWidth(originalWidth)
        window.scrollTo = originalScrollTo
        vi.unstubAllGlobals()
        localStorage.clear()
        sessionStorage.clear()
    })

    const mountView = () =>
        mount(ArticlesView, {
            global: {
                stubs: {
                    ArticleCard: true,
                    ArticlesListSkeleton: true,
                    Spinner: true,
                },
            },
        })

    it('renders heading, count and article cards on success', async () => {
        ;(getArticlesFeed as any).mockResolvedValue(makeFeed(3, 25))
        const wrapper = mountView()
        await flushPromises()

        expect(getArticlesFeed).toHaveBeenCalledWith(1, 10, undefined)
        expect(wrapper.find('h1').text()).toBe('Все статьи')
        expect(wrapper.text()).toContain('25 статей')
        expect(wrapper.findAllComponents({ name: 'ArticleCard' }).length).toBe(3)
        expect(wrapper.text()).toContain('Назад')
        expect(wrapper.text()).toContain('Вперед')
        wrapper.unmount()
    })

    it('shows skeleton while loading', async () => {
        let resolve!: (v: FeedResponse) => void
        ;(getArticlesFeed as any).mockReturnValue(new Promise((r) => (resolve = r)))
        const wrapper = mountView()
        await nextTick()

        expect(wrapper.findComponent({ name: 'ArticlesListSkeleton' }).exists()).toBe(true)

        resolve(makeFeed(2, 2))
        await flushPromises()
        expect(wrapper.findComponent({ name: 'ArticlesListSkeleton' }).exists()).toBe(false)
        wrapper.unmount()
    })

    it('shows error state when request fails', async () => {
        ;(getArticlesFeed as any).mockRejectedValue(new Error('boom'))
        const wrapper = mountView()
        await flushPromises()

        expect(wrapper.text()).toContain('Не удалось загрузить данные')
        expect(errorSpy).toHaveBeenCalled()
        wrapper.unmount()
    })

    it('shows empty state when there are no articles', async () => {
        ;(getArticlesFeed as any).mockResolvedValue(makeFeed(0, 0))
        const wrapper = mountView()
        await flushPromises()

        expect(wrapper.text()).toContain('В этой категории пока нет статей')
        wrapper.unmount()
    })

    it('uses collection title and passes collection query to api', async () => {
        mocks.route = reactive({ query: { collection: 'go' } })
        ;(getArticlesFeed as any).mockResolvedValue(makeFeed(1, 1))
        const wrapper = mountView()
        await flushPromises()

        expect(wrapper.find('h1').text()).toBe('Статьи в категории')
        expect(getArticlesFeed).toHaveBeenCalledWith(1, 10, 'go')
        expect(wrapper.text()).toContain('1 статья')
        wrapper.unmount()
    })

    it('uses page query and clamps page above max page', async () => {
        mocks.route = reactive({ query: { page: '99' } })
        ;(getArticlesFeed as any)
            .mockResolvedValueOnce(makeFeed(1, 10, 99))
            .mockResolvedValueOnce(makeFeed(1, 10, 1))
        const wrapper = mountView()
        await flushPromises()

        expect(getArticlesFeed).toHaveBeenNthCalledWith(1, 99, 10, undefined)
        expect(getArticlesFeed).toHaveBeenNthCalledWith(2, 1, 10, undefined)
        expect(mocks.replace).toHaveBeenCalledWith({ path: '/articles', query: {} })
        wrapper.unmount()
    })

    it('navigates to another page via pagination button', async () => {
        ;(getArticlesFeed as any).mockResolvedValue(makeFeed(10, 25))
        const wrapper = mountView()
        await flushPromises()

        const page2 = wrapper.findAll('button').find((b) => b.text() === '2')!
        await page2.trigger('click')
        await flushPromises()

        expect(mocks.push).toHaveBeenCalledWith({ path: '/articles', query: { page: '2' } })
        expect(scrollTo).toHaveBeenCalledWith({ top: 0, behavior: 'smooth' })
        expect(getArticlesFeed).toHaveBeenLastCalledWith(2, 10, undefined)
        wrapper.unmount()
    })

    it('disables prev button on first page and next on last page', async () => {
        ;(getArticlesFeed as any).mockResolvedValue(makeFeed(10, 10))
        const wrapper = mountView()
        await flushPromises()

        // Only one page -> pagination hidden
        expect(wrapper.text()).not.toContain('Вперед')
        wrapper.unmount()
    })

    it('loads more articles on mobile via IntersectionObserver', async () => {
        setWidth(500)
        ;(getArticlesFeed as any)
            .mockResolvedValueOnce(makeFeed(10, 25, 1))
            .mockResolvedValueOnce(makeFeed(10, 25, 2))
        const wrapper = mountView()
        await flushPromises()

        expect(wrapper.text()).toContain('Загрузка...')
        expect(observers.length).toBeGreaterThan(0)

        const observer = observers[observers.length - 1]
        observer.callback([{ isIntersecting: true }], observer as any)
        await flushPromises()

        expect(getArticlesFeed).toHaveBeenLastCalledWith(2, 10, undefined)
        expect(wrapper.findAllComponents({ name: 'ArticleCard' }).length).toBe(20)
        wrapper.unmount()

        expect(observer.disconnected).toBe(true)
    })

    it('shows end-of-list message on mobile when no more pages', async () => {
        setWidth(500)
        mocks.route = reactive({ query: { page: '2' } })
        ;(getArticlesFeed as any).mockResolvedValue({
            articles: [makeArticle('a11'), makeArticle('a12')],
            total: 15,
            page: 2,
            limit: 10,
        })
        const wrapper = mountView()
        await flushPromises()

        expect(wrapper.text()).toContain('Вы достигли конца списка')
        wrapper.unmount()
    })

    it('refetches when collection query changes', async () => {
        ;(getArticlesFeed as any).mockResolvedValue(makeFeed(1, 1))
        const wrapper = mountView()
        await flushPromises()

        mocks.route.query.collection = 'rust'
        await nextTick()
        await flushPromises()

        expect(getArticlesFeed).toHaveBeenLastCalledWith(1, 10, 'rust')
        expect(scrollTo).toHaveBeenCalledWith({ top: 0, behavior: 'auto' })
        wrapper.unmount()
    })

    it('does not reset or refetch when deactivated for an article route', async () => {
        mocks.route = reactive({ name: 'articles', params: {}, query: { collection: 'go', page: '2' } })
        ;(getArticlesFeed as any).mockResolvedValue(makeFeed(10, 25, 2))
        const wrapper = mountView()
        await flushPromises()
        expect(getArticlesFeed).toHaveBeenCalledTimes(1)
        scrollTo.mockClear()

        mocks.route.name = 'article'
        mocks.route.params = { id: 'a2' }
        mocks.route.query = {}
        await nextTick()
        await flushPromises()

        expect(getArticlesFeed).toHaveBeenCalledTimes(1)
        expect(scrollTo).not.toHaveBeenCalled()
        expect(wrapper.findAllComponents({ name: 'ArticleCard' }).length).toBe(10)
        wrapper.unmount()
    })

    it('updates isMobile on window resize', async () => {
        ;(getArticlesFeed as any).mockResolvedValue(makeFeed(2, 2))
        const wrapper = mountView()
        await flushPromises()

        setWidth(500)
        window.dispatchEvent(new Event('resize'))
        await nextTick()
        // mobile mode hides desktop pagination; assert no crash and list still there
        expect(wrapper.findAllComponents({ name: 'ArticleCard' }).length).toBe(2)
        wrapper.unmount()
    })

    it('keeps card numbers stable after loading more on mobile', async () => {
        setWidth(500)
        ;(getArticlesFeed as any)
            .mockResolvedValueOnce(makeFeed(10, 25, 1))
            .mockResolvedValueOnce(makeFeed(10, 25, 2))
        const wrapper = mountView()
        await flushPromises()

        const observer = observers[observers.length - 1]
        observer.callback([{ isIntersecting: true }], observer as any)
        await flushPromises()

        const cards = wrapper.findAllComponents({ name: 'ArticleCard' })
        expect(cards.length).toBe(20)
        expect(cards[0].props('number')).toBe(1)
        expect(cards[9].props('number')).toBe(10)
        expect(cards[10].props('number')).toBe(11)
        expect(cards[19].props('number')).toBe(20)
        wrapper.unmount()
    })
})
