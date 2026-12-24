import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { defineComponent, h, reactive, nextTick } from 'vue'
import { mount, flushPromises } from '@vue/test-utils'
import ArticlesLayout from '../ArticlesLayout.vue'
import { getArticlesStructured, searchArticles } from '../../services/api'
import type { Article, CollectionWithArticles } from '../../services/api'

const mocks = vi.hoisted(() => ({
    push: vi.fn(),
    replace: vi.fn(),
    route: { query: {} as Record<string, any> } as any,
    mode: null as any,
    playMcSound: vi.fn(),
}))

vi.mock('vue-router', () => ({
    useRoute: () => mocks.route,
    useRouter: () => ({ push: mocks.push, replace: mocks.replace }),
}))

vi.mock('../../services/api', () => ({
    getArticlesStructured: vi.fn(),
    searchArticles: vi.fn(),
    cleanCollectionName: (name: string) => name.replace(/^collection\s+/i, '').trim(),
}))

vi.mock('../../composables/useTheme', async () => {
    const { ref } = await import('vue')
    return {
        useTheme: () => ({ mode: mocks.mode ?? (mocks.mode = ref('auto')) }),
    }
})

vi.mock('../../utils/mcSounds', () => ({
    playMcSound: mocks.playMcSound,
}))

const RouterLinkStub = defineComponent({
    props: { to: { type: [String, Object], required: false }, title: String },
    setup(props, { slots }) {
        return () =>
            h(
                'a',
                {
                    href: typeof props.to === 'string' ? props.to : (props.to as any)?.path,
                    title: props.title,
                },
                slots.default?.(),
            )
    },
})

const makeArticle = (id: string, tags: string[] = []): Article => ({
    id,
    title: `Article ${id}`,
    excerpt: `Excerpt ${id}`,
    createdAt: '2024-01-01T00:00:00.000Z',
    publishedAt: '2024-01-01T00:00:00.000Z',
    readTime: 2,
    tags,
    collectionId: 'go',
    collectionName: 'collection Go',
    isDraft: false,
})

const collectionsFixture: CollectionWithArticles[] = [
    {
        id: 'go',
        name: 'collection Go',
        color: '#22d3ee',
        icon: null,
        articles: [makeArticle('a1'), makeArticle('a2')],
        articleCount: 2,
    },
    {
        id: 'rust',
        name: 'Rust',
        color: null,
        icon: null,
        articles: [],
        articleCount: 0,
    },
]

const mountLayout = () =>
    mount(ArticlesLayout, {
        global: {
            stubs: {
                RouterLink: RouterLinkStub,
                RouterView: true,
            },
        },
    })

describe('ArticlesLayout', () => {
    let errorSpy: ReturnType<typeof vi.spyOn>

    beforeEach(() => {
        vi.clearAllMocks()
        mocks.route = reactive({ query: {} })
        mocks.mode = null
        errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {})
        localStorage.clear()
        if (!Element.prototype.scrollIntoView) {
            Element.prototype.scrollIntoView = vi.fn()
        } else {
            Element.prototype.scrollIntoView = vi.fn()
        }
    })

    afterEach(() => {
        errorSpy.mockRestore()
        vi.useRealTimers()
        localStorage.clear()
    })

    it('renders sidebar and collections after loading', async () => {
        ;(getArticlesStructured as any).mockResolvedValue(collectionsFixture)
        const wrapper = mountLayout()
        await flushPromises()

        expect(wrapper.text()).toContain('Категории')
        expect(wrapper.text()).toContain('Все статьи')
        expect(wrapper.text()).toContain('Go')
        expect(wrapper.text()).toContain('Rust')
        expect(wrapper.find('input[placeholder="Поиск по статьям..."]').exists()).toBe(true)
        // two articles in go collection
        expect(wrapper.findAll('a[href^="/articles/a"]').length).toBe(0) // collapsed by default
        wrapper.unmount()
    })

    it('caps search input at the backend query limit', async () => {
        ;(getArticlesStructured as any).mockResolvedValue(collectionsFixture)
        const wrapper = mountLayout()
        await flushPromises()

        const input = wrapper.find('input[placeholder="Поиск по статьям..."]')
        expect(input.attributes('maxlength')).toBe('200')
        wrapper.unmount()
    })

    it('expands collection and toggles articles visibility', async () => {
        ;(getArticlesStructured as any).mockResolvedValue(collectionsFixture)
        const wrapper = mountLayout()
        await flushPromises()

        const toggle = wrapper.find('button[aria-label="Развернуть"]')
        await toggle.trigger('click')
        await nextTick()

        expect(wrapper.findAll('a[href^="/articles/"]').length).toBe(2)
        expect(wrapper.text()).toContain('Article a1')

        // collapse via toggle button
        const toggleBtn = wrapper
            .findAll('button')
            .find((b) => b.attributes('aria-label') === 'Свернуть')!
        await toggleBtn.trigger('click')
        await nextTick()
        expect(wrapper.findAll('a[href^="/articles/"]').length).toBe(0)
        wrapper.unmount()
    })

    it('expands collection from route query on mount', async () => {
        mocks.route = reactive({ query: { collection: 'go' } })
        ;(getArticlesStructured as any).mockResolvedValue(collectionsFixture)
        const wrapper = mountLayout()
        await flushPromises()

        expect(wrapper.findAll('a[href^="/articles/"]').length).toBe(2)
        wrapper.unmount()
    })

    it('navigates when selecting collection', async () => {
        ;(getArticlesStructured as any).mockResolvedValue(collectionsFixture)
        const wrapper = mountLayout()
        await flushPromises()

        const goButton = wrapper.findAll('button').find((b) => b.text().includes('Go'))!
        await goButton.trigger('click')
        await flushPromises()

        expect(mocks.push).toHaveBeenCalledWith({ path: '/articles', query: { collection: 'go' } })

        const allButton = wrapper.findAll('button').find((b) => b.text().trim().startsWith('Все статьи'))!
        await allButton.trigger('click')
        expect(mocks.push).toHaveBeenCalledWith('/articles')
        wrapper.unmount()
    })

    it('collapses and expands sidebar, persisting state', async () => {
        ;(getArticlesStructured as any).mockResolvedValue(collectionsFixture)
        mocks.mode = (await import('vue')).ref('auto')
        const wrapper = mountLayout()
        await flushPromises()

        const collapseBtn = wrapper.find('button[aria-label="Свернуть панель"]')
        expect(collapseBtn.exists()).toBe(true)
        await collapseBtn.trigger('click')
        await nextTick()

        expect(localStorage.getItem('sidebar_collapsed')).toBe('true')
        expect(wrapper.find('button[aria-label="Развернуть панель"]').exists()).toBe(true)
        expect(wrapper.find('input[placeholder="Поиск по статьям..."]').exists()).toBe(false)
        // collapsed category initials shown
        expect(wrapper.findAll('button[title="Go"]').length).toBeGreaterThan(0)

        await wrapper.find('button[aria-label="Развернуть панель"]').trigger('click')
        await nextTick()
        expect(localStorage.getItem('sidebar_collapsed')).toBe('false')
        wrapper.unmount()
    })

    it('plays Minecraft sound when collapsing in charcoal mode', async () => {
        ;(getArticlesStructured as any).mockResolvedValue(collectionsFixture)
        mocks.mode = (await import('vue')).ref('charcoal')
        const wrapper = mountLayout()
        await flushPromises()

        await wrapper.find('button[aria-label="Свернуть панель"]').trigger('click')
        expect(mocks.playMcSound).toHaveBeenCalledWith('piston_out', { volume: 0.3, rate: 1.2 })

        await wrapper.find('button[aria-label="Развернуть панель"]').trigger('click')
        expect(mocks.playMcSound).toHaveBeenCalledWith('piston_in', { volume: 0.3, rate: 0.8 })
        wrapper.unmount()
    })

    it('shows search results grouped by collection after debounce', async () => {
        vi.useFakeTimers()
        ;(getArticlesStructured as any).mockResolvedValue(collectionsFixture)
        ;(searchArticles as any).mockResolvedValue([makeArticle('a1', ['title-match'])])
        const wrapper = mountLayout()
        await flushPromises()

        const input = wrapper.find('input[placeholder="Поиск по статьям..."]')
        await input.setValue('art')
        await vi.advanceTimersByTimeAsync(300)
        await flushPromises()

        expect(searchArticles).toHaveBeenCalledWith('art', expect.any(AbortSignal))
        expect(wrapper.text()).toContain('Article a1')
        expect(wrapper.text()).toContain('(заголовок)')
        wrapper.unmount()
    })

    it('hides collections and shows no results for empty search result', async () => {
        vi.useFakeTimers()
        ;(getArticlesStructured as any).mockResolvedValue(collectionsFixture)
        ;(searchArticles as any).mockResolvedValue([])
        const wrapper = mountLayout()
        await flushPromises()

        const input = wrapper.find('input[placeholder="Поиск по статьям..."]')
        await input.setValue('zzz')
        await vi.advanceTimersByTimeAsync(300)
        await flushPromises()

        expect(searchArticles).toHaveBeenCalledTimes(1)
        expect(wrapper.findAll('.button-category-opener').length).toBe(0)
        wrapper.unmount()
    })

    it('clears search query with clear button', async () => {
        vi.useFakeTimers()
        ;(getArticlesStructured as any).mockResolvedValue(collectionsFixture)
        ;(searchArticles as any).mockResolvedValue([])
        const wrapper = mountLayout()
        await flushPromises()

        const input = wrapper.find('input[placeholder="Поиск по статьям..."]')
        await input.setValue('abc')
        await vi.advanceTimersByTimeAsync(300)
        await flushPromises()

        // clear button appears next to input
        const clearBtn = wrapper.find('input[placeholder="Поиск по статьям..."] + button')
        expect(clearBtn.exists()).toBe(true)
        await clearBtn.trigger('click')
        await nextTick()
        expect((input.element as HTMLInputElement).value).toBe('')
        wrapper.unmount()
    })

    it('handles search error and logs it', async () => {
        vi.useFakeTimers()
        ;(getArticlesStructured as any).mockResolvedValue(collectionsFixture)
        ;(searchArticles as any).mockRejectedValue(new Error('search failed'))
        const wrapper = mountLayout()
        await flushPromises()

        await wrapper.find('input[placeholder="Поиск по статьям..."]').setValue('abc')
        await vi.advanceTimersByTimeAsync(300)
        await flushPromises()

        expect(errorSpy).toHaveBeenCalledWith('Search failed:', expect.any(Error))
        wrapper.unmount()
    })

    it('renders mobile chips and selects collection on click', async () => {
        ;(getArticlesStructured as any).mockResolvedValue(collectionsFixture)
        const wrapper = mountLayout()
        await flushPromises()

        const chips = wrapper.findAll('button').filter((b) => b.classes().includes('rounded-full'))
        expect(chips.length).toBe(3) // all + go + rust
        const goChip = chips.find((b) => b.text().includes('Go'))!
        await goChip.trigger('click')
        expect(mocks.push).toHaveBeenCalledWith({ path: '/articles', query: { collection: 'go' } })
        wrapper.unmount()
    })

    it('logs error when collections fail to load', async () => {
        ;(getArticlesStructured as any).mockRejectedValue(new Error('fail'))
        const wrapper = mountLayout()
        await flushPromises()

        expect(errorSpy).toHaveBeenCalledWith('Failed to load collections:', expect.any(Error))
        expect(wrapper.text()).toContain('Все статьи')
        wrapper.unmount()
    })

    it('shows more articles button when collection has > 5 articles', async () => {
        const many: CollectionWithArticles[] = [
            {
                id: 'go',
                name: 'Go',
                color: null,
                icon: null,
                articles: Array.from({ length: 8 }, (_, i) => makeArticle(`a${i + 1}`)),
                articleCount: 8,
            },
        ]
        ;(getArticlesStructured as any).mockResolvedValue(many)
        const wrapper = mountLayout()
        await flushPromises()

        const toggle = wrapper.find('button[aria-label="Развернуть"]')
        await toggle.trigger('click')
        await nextTick()

        expect(wrapper.findAll('a[href^="/articles/"]').length).toBe(5)
        const moreBtn = wrapper.findAll('button').find((b) => b.text().includes('Показать ещё'))!
        expect(moreBtn.text()).toContain('3')
        await moreBtn.trigger('click')
        await nextTick()
        expect(wrapper.findAll('a[href^="/articles/"]').length).toBe(8)
        wrapper.unmount()
    })

    it('loads more articles in collapsed mode via category click', async () => {
        ;(getArticlesStructured as any).mockResolvedValue(collectionsFixture)
        localStorage.setItem('sidebar_collapsed', 'true')
        const wrapper = mountLayout()
        await flushPromises()

        const goCollapsed = wrapper.findAll('button[title="Go"]')[0]
        await goCollapsed.trigger('click')
        await flushPromises()

        expect(mocks.push).toHaveBeenCalledWith({ path: '/articles', query: { collection: 'go' } })
        // expands sidebar and collection articles
        expect(wrapper.find('input[placeholder="Поиск по статьям..."]').exists()).toBe(true)
        wrapper.unmount()
    })

    it('renders nested sidebar articles as an expandable tree', async () => {
        const child: Article = {
            ...makeArticle('child'),
            title: 'Article child',
            collectionId: 'go',
            collectionName: 'collection Go',
            level: 1,
        }
        const root: Article = {
            ...makeArticle('root'),
            title: 'Article root',
            collectionId: 'go',
            collectionName: 'collection Go',
            children: [child],
        }
        const nested: CollectionWithArticles[] = [
            {
                id: 'go',
                name: 'collection Go',
                color: null,
                icon: null,
                articles: [root],
                articleCount: 2,
            },
        ]
        ;(getArticlesStructured as any).mockResolvedValue(nested)
        const wrapper = mountLayout()
        await flushPromises()

        await wrapper.find('button[aria-label="Развернуть"]').trigger('click')
        await nextTick()
        expect(wrapper.text()).toContain('Article root')
        expect(wrapper.text()).not.toContain('Article child')

        const treeItem = wrapper.findComponent({ name: 'ArticleTreeItem' })
        expect(treeItem.exists()).toBe(true)
        const articleToggle = treeItem.find('button')
        expect(articleToggle.exists()).toBe(true)
        await articleToggle!.trigger('click')
        await nextTick()
        expect(wrapper.text()).toContain('Article child')
        wrapper.unmount()
    })
})
