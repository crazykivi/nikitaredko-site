import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { nextTick } from 'vue'
import { mount, flushPromises, type VueWrapper } from '@vue/test-utils'
import CommandPalette from '../CommandPalette.vue'

const mocks = vi.hoisted(() => ({
    push: vi.fn(),
    toggle: vi.fn(),
    unlocked: null as any,
    getArticlesFeed: vi.fn(),
    searchArticles: vi.fn(),
}))

vi.mock('vue-router', () => ({
    useRouter: () => ({ push: mocks.push }),
}))

vi.mock('../../services/api', () => ({
    getArticlesFeed: (...args: any[]) => mocks.getArticlesFeed(...args),
    searchArticles: (...args: any[]) => mocks.searchArticles(...args),
    getArticle: vi.fn(),
    getArticlesStructured: vi.fn(),
}))

vi.mock('../../composables/useBlockBreak', async () => {
    const { ref } = await import('vue')
    mocks.unlocked = ref(false)
    return {
        useBlockBreak: () => ({ unlocked: mocks.unlocked, toggle: mocks.toggle }),
    }
})

vi.mock('../../utils/mcSounds', () => ({
    playMcSound: vi.fn(),
}))

vi.mock('../../utils/digSound', () => ({
    unlockAudio: vi.fn(),
}))

function makeArticle(id: string, title: string) {
    return {
        id,
        title,
        excerpt: '',
        createdAt: '2025-01-01',
        publishedAt: '2025-01-01',
        readTime: 1,
        tags: [],
        collectionId: 'c1',
        collectionName: 'Blog',
        isDraft: false,
    }
}

describe('CommandPalette', () => {
    let wrapper: VueWrapper<any> | null = null

    async function openPalette() {
        window.dispatchEvent(
            new KeyboardEvent('keydown', {
                key: 'k',
                ctrlKey: true,
                shiftKey: true,
                bubbles: true,
                cancelable: true,
            }),
        )
        await nextTick()
        await flushPromises()
        await nextTick()
    }

    beforeEach(() => {
        vi.clearAllMocks()
        mocks.push = vi.fn()
        mocks.toggle = vi.fn(() => true)
        mocks.unlocked.value = false
        mocks.getArticlesFeed.mockResolvedValue({
            articles: [makeArticle('a1', 'Article One')],
            total: 1,
            page: 1,
            limit: 20,
        })
        mocks.searchArticles.mockResolvedValue([])
        vi.stubGlobal('requestAnimationFrame', (cb: FrameRequestCallback) => {
            cb(0)
            return 1
        })
        vi.stubGlobal('cancelAnimationFrame', vi.fn())
        vi.stubGlobal('open', vi.fn())
        document.documentElement.style.overflow = ''
        document.body.style.overflow = ''
        document.body.innerHTML = ''
    })

    afterEach(() => {
        wrapper?.unmount()
        wrapper = null
        vi.useRealTimers()
        vi.unstubAllGlobals()
        document.documentElement.style.overflow = ''
        document.body.style.overflow = ''
        document.body.innerHTML = ''
    })

    it('renders groups and commands after opening', async () => {
        wrapper = mount(CommandPalette, { attachTo: document.body })
        await openPalette()

        const text = wrapper.text()
        expect(text).toContain('Навигация')
        expect(text).toContain('Действия')
        expect(text).toContain('Статьи')
        expect(text).toContain('Главная')
        expect(text).toContain('Article One')
        expect(wrapper.find('[role="dialog"]').exists()).toBe(true)
    })

    it('marks selected command based on selectedIndex', async () => {
        wrapper = mount(CommandPalette, { attachTo: document.body })
        await openPalette()

        const first = wrapper.find('[data-cmd-id="nav-home"]')
        expect(first.attributes('data-selected')).toBe('true')
        const second = wrapper.find('[data-cmd-id="nav-articles"]')
        expect(second.attributes('data-selected')).toBe('false')

        window.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown' }))
        await nextTick()

        expect(wrapper.find('[data-cmd-id="nav-home"]').attributes('data-selected')).toBe('false')
        expect(wrapper.find('[data-cmd-id="nav-articles"]').attributes('data-selected')).toBe('true')
    })

    it('clicking a command executes action and closes palette', async () => {
        wrapper = mount(CommandPalette, { attachTo: document.body })
        await openPalette()

        await wrapper.find('[data-cmd-id="nav-home"]').trigger('click')
        await nextTick()

        expect(mocks.push).toHaveBeenCalledWith('/')
        expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    })

    it('clicking keepOpen command executes action without closing', async () => {
        wrapper = mount(CommandPalette, { attachTo: document.body })
        await openPalette()

        const listener = vi.fn()
        window.addEventListener('toggle-app-theme', listener)
        await wrapper.find('[data-cmd-id="action-theme"]').trigger('click')
        await nextTick()

        expect(listener).toHaveBeenCalled()
        expect(wrapper.find('[role="dialog"]').exists()).toBe(true)
        window.removeEventListener('toggle-app-theme', listener)
    })

    it('article command navigates to article page', async () => {
        wrapper = mount(CommandPalette, { attachTo: document.body })
        await openPalette()

        await wrapper.find('[data-cmd-id="article-a1"]').trigger('click')
        await nextTick()
        expect(mocks.push).toHaveBeenCalledWith('/articles/a1')
    })

    it('hold reveals command description', async () => {
        wrapper = mount(CommandPalette, { attachTo: document.body })
        await openPalette()

        const btn = wrapper.find('[data-cmd-id="action-github"]')
        const descBefore = btn
            .findAll('div')
            .find((d) => d.text() === 'crazykivi/nikitaredko-site')!
        expect(descBefore.classes()).toContain('truncate')

        vi.useFakeTimers()
        await btn.trigger('pointerdown')
        vi.advanceTimersByTime(400)
        await nextTick()

        const descAfter = btn
            .findAll('div')
            .find((d) => d.text() === 'crazykivi/nikitaredko-site')!
        expect(descAfter.classes()).toContain('whitespace-normal')
    })

    it('click immediately after hold is suppressed', async () => {
        wrapper = mount(CommandPalette, { attachTo: document.body })
        await openPalette()

        const listener = vi.fn()
        window.addEventListener('toggle-app-theme', listener)
        const btn = wrapper.find('[data-cmd-id="action-theme"]')

        vi.useFakeTimers()
        await btn.trigger('pointerdown')
        vi.advanceTimersByTime(400)
        await btn.trigger('pointerup')
        await btn.trigger('click')
        await nextTick()

        expect(listener).not.toHaveBeenCalled()
        expect(wrapper.find('[role="dialog"]').exists()).toBe(true)
        window.removeEventListener('toggle-app-theme', listener)
    })

    it('filters commands as query changes', async () => {
        wrapper = mount(CommandPalette, { attachTo: document.body })
        await openPalette()

        const input = wrapper.find('input')
        await input.setValue('главная')
        await nextTick()

        expect(wrapper.find('[data-cmd-id="nav-home"]').exists()).toBe(true)
        expect(wrapper.find('[data-cmd-id="nav-articles"]').exists()).toBe(false)
    })

    it('shows empty state when nothing matches', async () => {
        wrapper = mount(CommandPalette, { attachTo: document.body })
        await openPalette()

        await wrapper.find('input').setValue('zzzz-no-match')
        await nextTick()

        expect(wrapper.text()).toContain('Ничего не найдено')
    })

    it('hovering command updates selection', async () => {
        wrapper = mount(CommandPalette, { attachTo: document.body })
        await openPalette()

        await wrapper.find('[data-cmd-id="nav-about"]').trigger('mousemove')
        await nextTick()
        expect(wrapper.find('[data-cmd-id="nav-about"]').attributes('data-selected')).toBe('true')
    })

    it('overlay pointerdown closes palette', async () => {
        wrapper = mount(CommandPalette, { attachTo: document.body })
        await openPalette()

        await wrapper.find('.modal-overlay').trigger('pointerdown')
        await nextTick()
        expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    })

    it('locks body scroll while open and restores on close/unmount', async () => {
        wrapper = mount(CommandPalette, { attachTo: document.body })
        await openPalette()

        expect(document.body.style.overflow).toBe('hidden')
        expect(document.documentElement.style.overflow).toBe('hidden')

        await wrapper.find('.modal-overlay').trigger('pointerdown')
        await nextTick()
        expect(document.body.style.overflow).toBe('')
        expect(document.documentElement.style.overflow).toBe('')
    })

    it('opening with "/" key works', async () => {
        wrapper = mount(CommandPalette, { attachTo: document.body })
        window.dispatchEvent(new KeyboardEvent('keydown', { key: '/' }))
        await nextTick()
        await flushPromises()
        await nextTick()
        expect(wrapper.find('[role="dialog"]').exists()).toBe(true)
    })

    it('finds articles beyond the latest feed via search endpoint', async () => {
        mocks.searchArticles.mockResolvedValue([makeArticle('deep', 'Deep Article')])
        wrapper = mount(CommandPalette, { attachTo: document.body })
        await openPalette()

        vi.useFakeTimers()
        await wrapper.find('input').setValue('deep')
        await vi.advanceTimersByTimeAsync(250)
        await flushPromises()
        await nextTick()

        expect(mocks.searchArticles).toHaveBeenCalledWith('deep', expect.any(AbortSignal))
        expect(wrapper.find('[data-cmd-id="article-deep"]').exists()).toBe(true)
    })
})
