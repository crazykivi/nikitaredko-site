import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'

vi.mock('../../views/HomeView.vue', () => ({
    default: { name: 'HomeViewStub', template: '<div>home</div>' },
}))
vi.mock('../../views/ArticlesLayout.vue', () => ({
    default: { name: 'ArticlesLayoutStub', template: '<router-view />' },
}))
vi.mock('../../views/AboutView.vue', () => ({
    default: { name: 'AboutViewStub', template: '<div>about</div>' },
}))
vi.mock('../../views/UsesView.vue', () => ({
    default: { name: 'UsesViewStub', template: '<div>uses</div>' },
}))
vi.mock('../../views/ArticlesView.vue', () => ({
    default: { name: 'ArticlesViewStub', template: '<div>articles</div>' },
}))
vi.mock('../../views/ArticleView.vue', () => ({
    default: { name: 'ArticleViewStub', template: '<div>article</div>' },
}))
vi.mock('../../views/NotFoundView.vue', () => ({
    default: { name: 'NotFoundViewStub', template: '<div>404</div>' },
}))

async function loadRouter() {
    const routerMod = await import('../index')
    const loadingMod = await import('../../utils/loading')
    return { router: routerMod.default, ...loadingMod }
}

describe('router', () => {
    beforeEach(() => {
        vi.useFakeTimers()
        vi.resetModules()
        sessionStorage.clear()
        Object.defineProperty(window, 'scrollY', {
            value: 0,
            writable: true,
            configurable: true,
        })
    })

    afterEach(() => {
        vi.useRealTimers()
    })

    describe('scrollBehavior', () => {
        it('returns savedPosition as is', async () => {
            const { router } = await loadRouter()
            const behavior = router.options.scrollBehavior as any
            const saved = { left: 0, top: 120 }
            expect(behavior({} as any, {} as any, saved)).toBe(saved)
        })

        it('returns { top: 0 } when there is no saved position', async () => {
            const { router } = await loadRouter()
            const behavior = router.options.scrollBehavior as any
            expect(behavior({} as any, {} as any, null)).toEqual({ top: 0 })
        })
    })

    describe('loading lifecycle', () => {
        it('startLoading on beforeEach and stopLoading after 50ms', async () => {
            const { router, isGlobalLoading } = await loadRouter()
            await router.push('/')
            await router.isReady()
            expect(isGlobalLoading.value).toBe(true)

            vi.advanceTimersByTime(50)
            expect(isGlobalLoading.value).toBe(false)

            await router.push('/about')
            expect(isGlobalLoading.value).toBe(true)

            vi.advanceTimersByTime(49)
            expect(isGlobalLoading.value).toBe(true)
            vi.advanceTimersByTime(1)
            expect(isGlobalLoading.value).toBe(false)
        })

        it('saves scroll position when leaving articles route', async () => {
            const { router } = await loadRouter()
            await router.push('/articles')
            await router.isReady()
            vi.advanceTimersByTime(50)

            Object.defineProperty(window, 'scrollY', {
                value: 321,
                writable: true,
                configurable: true,
            })
            await router.push('/about')
            expect(sessionStorage.getItem('scroll_articles')).toBe('321')
        })

        it('saves return url to the articles list when leaving articles route', async () => {
            const { router } = await loadRouter()
            await router.push('/articles?collection=go&page=2')
            await router.isReady()
            vi.advanceTimersByTime(50)

            await router.push('/articles/a2')
            expect(sessionStorage.getItem('return_url_articles')).toBe('/articles?collection=go&page=2')
        })

        it('does not save scroll when leaving another route', async () => {
            const { router } = await loadRouter()
            await router.push('/')
            await router.isReady()
            vi.advanceTimersByTime(50)

            await router.push('/about')
            expect(sessionStorage.getItem('scroll_articles')).toBeNull()
        })

        it('stops loading on navigation error', async () => {
            const { router, isGlobalLoading } = await loadRouter()
            await router.push('/')
            await router.isReady()
            vi.advanceTimersByTime(50)
            expect(isGlobalLoading.value).toBe(false)

            router.beforeEach(() => {
                throw new Error('nav fail')
            })
            await router.push('/about').catch(() => {})
            expect(isGlobalLoading.value).toBe(false)
        })
    })

    describe('routes', () => {
        it("maps '/' to home", async () => {
            const { router } = await loadRouter()
            await router.push('/')
            await router.isReady()
            expect(router.currentRoute.value.name).toBe('home')
        })

        it("maps '/articles/:id' to article", async () => {
            const { router } = await loadRouter()
            await router.push('/articles/abc123')
            await router.isReady()
            expect(router.currentRoute.value.name).toBe('article')
            expect(router.currentRoute.value.params.id).toBe('abc123')
        })

        it('maps unknown path to not-found', async () => {
            const { router } = await loadRouter()
            await router.push('/this/does/not/exist')
            await router.isReady()
            expect(router.currentRoute.value.name).toBe('not-found')
        })
    })
})
