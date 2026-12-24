import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { reactive, nextTick } from 'vue'
import { mount, flushPromises } from '@vue/test-utils'
import ArticleView from '../ArticleView.vue'
import { getArticle, getArticlesStructured } from '../../services/api'
import type { Article, CollectionWithArticles } from '../../services/api'

const mocks = vi.hoisted(() => ({
    push: vi.fn(),
    route: { params: { id: 'a2' }, query: {} } as any,
    useHead: vi.fn(),
}))

vi.mock('vue-router', () => ({
    useRoute: () => mocks.route,
    useRouter: () => ({ push: mocks.push }),
}))

vi.mock('@unhead/vue', () => ({
    useHead: mocks.useHead,
}))

vi.mock('../../services/api', () => ({
    getArticle: vi.fn(),
    getArticlesStructured: vi.fn(),
}))

vi.mock('@giscus/vue', async () => {
    const { defineComponent, h } = await import('vue')
    return {
        default: defineComponent({
            name: 'Giscus',
            props: ['repo', 'theme', 'term', 'lang'],
            setup: () => () => h('div', { class: 'giscus-stub' }),
        }),
    }
})

const makeArticle = (id: string, createdAt: string): Article => ({
    id,
    title: `Article ${id}`,
    excerpt: `Excerpt ${id}`,
    content: `# ${id}`,
    createdAt,
    publishedAt: createdAt,
    readTime: 4,
    tags: ['go', 'test'],
    collectionId: 'go',
    collectionName: 'Go',
    isDraft: false,
})

const articleContent = [
    '# Heading',
    '',
    '## Intro',
    '',
    'Some **bold** text.',
    '',
    '```go',
    'fmt.Println("hi")',
    '```',
    '',
    '<script>alert("xss")</script>',
].join('\n')

const currentArticle: Article = {
    ...makeArticle('a2', '2024-02-01T00:00:00.000Z'),
    content: articleContent,
}

const a1 = makeArticle('a1', '2024-03-01T00:00:00.000Z')
const a3 = makeArticle('a3', '2024-01-01T00:00:00.000Z')

const collectionsFixture: CollectionWithArticles[] = [
    {
        id: 'go',
        name: 'Go',
        color: '#22d3ee',
        icon: null,
        articles: [a1, makeArticle('a2', '2024-02-01T00:00:00.000Z'), a3],
        articleCount: 3,
    },
]

const originalScrollTo = window.scrollTo

describe('ArticleView', () => {
    let writeText: ReturnType<typeof vi.fn>
    let scrollTo: ReturnType<typeof vi.fn>

    beforeEach(() => {
        vi.clearAllMocks()
        mocks.route = reactive({ params: { id: 'a2' }, query: {} })
        ;(getArticle as any).mockResolvedValue(currentArticle)
        ;(getArticlesStructured as any).mockResolvedValue(collectionsFixture)

        scrollTo = vi.fn()
        window.scrollTo = scrollTo as any

        writeText = vi.fn().mockResolvedValue(undefined)
        Object.defineProperty(navigator, 'clipboard', {
            configurable: true,
            value: { writeText },
        })

        sessionStorage.clear()
    })

    afterEach(() => {
        document.body.innerHTML = ''
        window.scrollTo = originalScrollTo
        sessionStorage.clear()
    })

    const mountView = () =>
        mount(ArticleView, {
            attachTo: document.body,
            global: {
                stubs: {
                    ReadingProgressBar: true,
                    FloatingTOC: true,
                },
            },
        })

    const settle = async () => {
        await flushPromises()
        await nextTick()
        await nextTick()
        await flushPromises()
    }

    it('loads article, renders markdown, injects copy buttons and calls useHead', async () => {
        const wrapper = mountView()
        await settle()

        expect(getArticle).toHaveBeenCalledWith('a2', expect.any(AbortSignal))
        expect(getArticlesStructured).toHaveBeenCalledWith(expect.any(AbortSignal))
        expect(wrapper.find('h1').text()).toBe('Article a2')
        expect(wrapper.text()).toContain('Go')
        expect(wrapper.text()).toContain('go')
        expect(wrapper.text()).toContain('test')
        expect(wrapper.text()).toContain('4 мин чтения')

        const content = wrapper.find('.article-content')
        expect(content.find('h2#intro').exists()).toBe(true)
        expect(content.find('strong').text()).toBe('bold')
        expect(content.find('.code-block-wrapper').exists()).toBe(true)
        expect(content.find('code.language-go').exists()).toBe(true)

        // copy button injected into each code header idempotently
        expect(content.findAll('.code-header .copy-code-btn').length).toBe(1)

        // Giscus rendered
        expect(wrapper.find('.giscus-stub').exists()).toBe(true)

        // SEO called and computes from loaded article
        expect(mocks.useHead).toHaveBeenCalled()
        const seoFactory = mocks.useHead.mock.calls[0][0]
        expect(typeof seoFactory).toBe('function')
        const seo = seoFactory()
        expect(seo.title).toContain('Article a2')
        expect(seo.title).toContain('Nikita Redko')

        // scrollTo top called by loader
        expect(scrollTo).toHaveBeenCalledWith({ top: 0, behavior: 'smooth' })

        wrapper.unmount()
    })

    it('copies code to clipboard and shows success toast', async () => {
        const wrapper = mountView()
        await settle()

        const btn = wrapper.find('.copy-code-btn')
        expect(btn.exists()).toBe(true)
        await btn.trigger('click')
        await flushPromises()
        await nextTick()

        expect(writeText).toHaveBeenCalledTimes(1)
        expect(writeText.mock.calls[0][0]).toContain('fmt.Println("hi")')
        expect(wrapper.text()).toContain('Копирование в буфер обмена прошло успешно!')

        wrapper.unmount()
    })

    it('shows error state when loading fails', async () => {
        ;(getArticle as any).mockRejectedValue(new Error('Article not found'))
        const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {})
        const wrapper = mountView()
        await settle()

        expect(wrapper.text()).toContain('Не удалось загрузить данные')
        expect(wrapper.find('.article-content').exists()).toBe(false)
        errorSpy.mockRestore()
        wrapper.unmount()
    })

    it('shows not-found state when article is null', async () => {
        ;(getArticle as any).mockResolvedValue(null)
        const wrapper = mountView()
        await settle()

        expect(wrapper.text()).toContain('Статья не найдена')
        wrapper.unmount()
    })

    it('navigates back using sessionStorage return url or fallback', async () => {
        const wrapper = mountView()
        await settle()

        const backBtn = wrapper
            .findAll('button')
            .find((b) => b.text().includes('Назад к статьям'))!
        await backBtn.trigger('click')
        expect(mocks.push).toHaveBeenCalledWith('/articles')

        sessionStorage.setItem('return_url_articles', '/articles?collection=go')
        await backBtn.trigger('click')
        expect(mocks.push).toHaveBeenLastCalledWith('/articles?collection=go')

        wrapper.unmount()
    })

    it('navigates to collection, prev and next articles', async () => {
        const wrapper = mountView()
        await settle()

        const collectionBtn = wrapper
            .findAll('button')
            .find((b) => b.text().includes('Go'))!
        await collectionBtn.trigger('click')
        expect(mocks.push).toHaveBeenCalledWith({
            path: '/articles',
            query: { collection: 'go' },
        })

        const prevBtn = wrapper
            .findAll('button')
            .find((b) => b.text().includes('Предыдущая'))!
        await prevBtn.trigger('click')
        expect(mocks.push).toHaveBeenCalledWith('/articles/a1')

        const nextBtn = wrapper
            .findAll('button')
            .find((b) => b.text().includes('Следующая'))!
        await nextBtn.trigger('click')
        expect(mocks.push).toHaveBeenCalledWith('/articles/a3')

        wrapper.unmount()
    })

    it('reinjects copy buttons after navigating to prev or next article', async () => {
        const wrapper = mountView()
        await settle()
        expect(wrapper.find('.article-content .copy-code-btn').exists()).toBe(true)

        ;(getArticle as any).mockResolvedValue({
            ...a1,
            content: '# Next\n\n```js\nconst next = 2\n```',
        })
        mocks.route.params.id = 'a1'
        await settle()

        expect(wrapper.find('h1').text()).toBe('Article a1')
        expect(wrapper.findAll('.article-content .code-header .copy-code-btn').length).toBe(1)
        wrapper.unmount()
    })

    it('reloads when route param id changes', async () => {
        const wrapper = mountView()
        await settle()
        expect(getArticle).toHaveBeenCalledTimes(1)

        ;(getArticle as any).mockResolvedValue({ ...a1, content: '# a1' })
        mocks.route.params.id = 'a1'
        await settle()

        expect(getArticle).toHaveBeenCalledTimes(2)
        expect(getArticle).toHaveBeenLastCalledWith('a1', expect.any(AbortSignal))
        wrapper.unmount()
    })
})
