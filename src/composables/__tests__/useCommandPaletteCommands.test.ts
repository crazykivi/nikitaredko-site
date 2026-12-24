import { describe, it, expect, vi, beforeEach } from 'vitest'
import { ref, computed, type Ref } from 'vue'
import { useCommandPaletteCommands } from '../useCommandPaletteCommands'
import { getArticlesFeed } from '../../services/api'
import { searchArticles } from '../../services/api'
import { playMcSound } from '../../utils/mcSounds'
import { unlockAudio } from '../../utils/digSound'

let mockUnlocked: Ref<boolean>
let mockToggle: ReturnType<typeof vi.fn>
let mockPush: ReturnType<typeof vi.fn>

vi.mock('vue-router', () => ({
    useRouter: () => ({ push: mockPush }),
}))

vi.mock('../../services/api', () => ({
    getArticlesFeed: vi.fn(),
    searchArticles: vi.fn(),
}))

vi.mock('../useBlockBreak', () => ({
    useBlockBreak: () => ({ unlocked: mockUnlocked, toggle: mockToggle }),
}))

vi.mock('../../utils/mcSounds', () => ({
    playMcSound: vi.fn(),
}))

vi.mock('../../utils/digSound', () => ({
    unlockAudio: vi.fn(),
}))

function makeArticle(id: string, title: string, collectionName = 'Blog') {
    return {
        id,
        title,
        excerpt: '',
        createdAt: '2025-01-01',
        publishedAt: '2025-01-01',
        readTime: 1,
        tags: [],
        collectionId: 'c1',
        collectionName,
        isDraft: false,
    }
}

describe('useCommandPaletteCommands', () => {
    let errorSpy: ReturnType<typeof vi.spyOn>

    beforeEach(() => {
        vi.clearAllMocks()
        mockUnlocked = ref(false)
        mockToggle = vi.fn(() => true)
        mockPush = vi.fn()
        errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {})
    })

    it('returns all static commands for empty query', () => {
        const query = computed(() => '')
        const { filtered } = useCommandPaletteCommands(query)
        expect(filtered.value.map((c) => c.id)).toEqual([
            'nav-home',
            'nav-articles',
            'nav-about',
            'nav-uses',
            'action-theme',
            'action-github',
            'action-rss',
        ])
    })

    it('filters by label case-insensitively with trim', () => {
        const query = computed(() => '  ГЛАВНАЯ  ')
        const { filtered } = useCommandPaletteCommands(query)
        expect(filtered.value.map((c) => c.id)).toEqual(['nav-home'])
    })

    it('filters by description case-insensitively', () => {
        const query = computed(() => 'CRAZYKIVI')
        const { filtered } = useCommandPaletteCommands(query)
        expect(filtered.value.map((c) => c.id)).toEqual(['action-github'])
    })

    it('filters by trimmed query', () => {
        const query = computed(() => '  rss  ')
        const { filtered } = useCommandPaletteCommands(query)
        expect(filtered.value.map((c) => c.id)).toEqual(['action-rss'])
    })

    it('appends secret command for "minecraft" query', () => {
        const query = computed(() => 'minecraft')
        const { filtered, grouped } = useCommandPaletteCommands(query)
        expect(filtered.value.some((c) => c.id === 'secret-block-break')).toBe(true)
        const secretGroup = grouped.value.find((g) => g.name === 'Секреты')
        expect(secretGroup?.commands.map((c) => c.id)).toEqual(['secret-block-break'])
    })

    it('appends secret command for "майнкрат" query', () => {
        const query = computed(() => 'Майнкрат')
        const { filtered } = useCommandPaletteCommands(query)
        expect(filtered.value.some((c) => c.id === 'secret-block-break')).toBe(true)
    })

    it('does not add secret command for unrelated query', () => {
        const query = computed(() => 'главная')
        const { filtered } = useCommandPaletteCommands(query)
        expect(filtered.value.some((c) => c.id === 'secret-block-break')).toBe(false)
    })

    it('secret command description reflects unlocked state', () => {
        const query = computed(() => 'minecraft')
        const { filtered } = useCommandPaletteCommands(query)
        const secret = filtered.value.find((c) => c.id === 'secret-block-break')!
        expect(secret.label).toBe('Включить режим добычи блока')
        expect(secret.description).toContain('Секретная вкладка')

        mockUnlocked = ref(true)
        // re-create to pick up the new ref
        const again = useCommandPaletteCommands(query)
        const secretUnlocked = again.filtered.value.find((c) => c.id === 'secret-block-break')!
        expect(secretUnlocked.label).toBe('Выключить режим добычи блока')
        expect(secretUnlocked.description).toContain('Секретный режим Minecraft активен')
    })

    it('secret command action unlocks audio and plays sound when toggled on', () => {
        const query = computed(() => 'minecraft')
        const { filtered } = useCommandPaletteCommands(query)
        const secret = filtered.value.find((c) => c.id === 'secret-block-break')!
        mockToggle.mockReturnValue(true)
        secret.action()
        expect(mockToggle).toHaveBeenCalled()
        expect(unlockAudio).toHaveBeenCalled()
        expect(playMcSound).toHaveBeenCalledWith('break')
    })

    it('secret command action does not unlock audio when toggled off', () => {
        const query = computed(() => 'minecraft')
        const { filtered } = useCommandPaletteCommands(query)
        const secret = filtered.value.find((c) => c.id === 'secret-block-break')!
        mockToggle.mockReturnValue(false)
        secret.action()
        expect(unlockAudio).not.toHaveBeenCalled()
        expect(playMcSound).not.toHaveBeenCalled()
    })

    it('preserves group order', () => {
        const query = computed(() => '')
        const { grouped } = useCommandPaletteCommands(query)
        expect(grouped.value.map((g) => g.name)).toEqual(['Навигация', 'Действия'])
    })

    it('keeps article group appended after static groups', async () => {
        ;(getArticlesFeed as any).mockResolvedValue({
            articles: [makeArticle('a1', 'Article One')],
            total: 1,
            page: 1,
            limit: 20,
        })
        const query = computed(() => '')
        const { grouped, loadArticles } = useCommandPaletteCommands(query)
        await loadArticles()
        expect(grouped.value.map((g) => g.name)).toEqual(['Навигация', 'Действия', 'Статьи'])
    })

    it('loadArticles fetches feed with expected args', async () => {
        ;(getArticlesFeed as any).mockResolvedValue({
            articles: [makeArticle('a1', 'Article One')],
            total: 1,
            page: 1,
            limit: 20,
        })
        const query = computed(() => '')
        const { filtered, loadArticles } = useCommandPaletteCommands(query)
        await loadArticles()

        expect(getArticlesFeed).toHaveBeenCalledWith(1, 20, undefined, expect.any(AbortSignal))
        expect(filtered.value.some((c) => c.id === 'article-a1')).toBe(true)
    })

    it('loadArticles is idempotent after success', async () => {
        ;(getArticlesFeed as any).mockResolvedValue({
            articles: [],
            total: 0,
            page: 1,
            limit: 20,
        })
        const query = computed(() => '')
        const { loadArticles } = useCommandPaletteCommands(query)
        await loadArticles()
        await loadArticles()
        expect(getArticlesFeed).toHaveBeenCalledTimes(1)
    })

    it('loadArticles is idempotent while in flight', async () => {
        let resolve!: (v: any) => void
        ;(getArticlesFeed as any).mockReturnValue(new Promise((r) => (resolve = r)))
        const query = computed(() => '')
        const { loadArticles } = useCommandPaletteCommands(query)

        const first = loadArticles()
        const second = loadArticles()
        expect(getArticlesFeed).toHaveBeenCalledTimes(1)
        resolve({ articles: [], total: 0, page: 1, limit: 20 })
        await Promise.all([first, second])
    })

    it('loadArticles silently ignores AbortError', async () => {
        const abortErr = new Error('aborted')
        abortErr.name = 'AbortError'
        ;(getArticlesFeed as any).mockRejectedValueOnce(abortErr)
        const query = computed(() => '')
        const { loadArticles } = useCommandPaletteCommands(query)
        await loadArticles()
        expect(errorSpy).not.toHaveBeenCalled()
    })

    it('loadArticles logs other errors and resets loading so retry works', async () => {
        const err = new Error('fail')
        ;(getArticlesFeed as any).mockRejectedValueOnce(err)
        ;(getArticlesFeed as any).mockResolvedValueOnce({
            articles: [],
            total: 0,
            page: 1,
            limit: 20,
        })
        const query = computed(() => '')
        const { loadArticles } = useCommandPaletteCommands(query)

        await loadArticles()
        expect(errorSpy).toHaveBeenCalledWith('[CommandPalette] Failed to load articles:', err)

        await loadArticles()
        expect(getArticlesFeed).toHaveBeenCalledTimes(2)
    })

    it('abort aborts the in-flight request and is safe without one', async () => {
        let resolve!: (v: any) => void
        ;(getArticlesFeed as any).mockReturnValue(new Promise((r) => (resolve = r)))
        const query = computed(() => '')
        const { loadArticles, abort } = useCommandPaletteCommands(query)

        expect(() => abort()).not.toThrow()

        loadArticles()
        const signal = (getArticlesFeed as any).mock.calls[0][3] as AbortSignal
        expect(signal.aborted).toBe(false)
        abort()
        expect(signal.aborted).toBe(true)
        resolve({ articles: [], total: 0, page: 1, limit: 20 })
    })

    it('quickNavigate pushes expected routes for indexes 0..3', () => {
        const query = computed(() => '')
        const { quickNavigate } = useCommandPaletteCommands(query)

        quickNavigate(0)
        quickNavigate(1)
        quickNavigate(2)
        quickNavigate(3)

        expect(mockPush.mock.calls).toEqual([['/'], ['/articles'], ['/about'], ['/uses']])
    })

    it('quickNavigate ignores out-of-range indexes', () => {
        const query = computed(() => '')
        const { quickNavigate } = useCommandPaletteCommands(query)
        quickNavigate(4)
        quickNavigate(-1)
        expect(mockPush).not.toHaveBeenCalled()
    })

    it('quickNavigate logs action errors', () => {
        mockPush.mockImplementationOnce(() => {
            throw new Error('nav failed')
        })
        const query = computed(() => '')
        const { quickNavigate } = useCommandPaletteCommands(query)
        expect(() => quickNavigate(0)).not.toThrow()
        expect(errorSpy).toHaveBeenCalledWith(
            '[CommandPalette] quick navigate failed:',
            expect.any(Error),
        )
    })

    it('article command action navigates to article page', async () => {
        ;(getArticlesFeed as any).mockResolvedValue({
            articles: [makeArticle('x1', 'X One')],
            total: 1,
            page: 1,
            limit: 20,
        })
        const query = computed(() => '')
        const { filtered, loadArticles } = useCommandPaletteCommands(query)
        await loadArticles()

        const articleCmd = filtered.value.find((c) => c.id === 'article-x1')!
        articleCmd.action()
        expect(mockPush).toHaveBeenCalledWith('/articles/x1')
    })

    it('theme command dispatches toggle-app-theme event', () => {
        const query = computed(() => '')
        const { filtered } = useCommandPaletteCommands(query)
        const listener = vi.fn()
        window.addEventListener('toggle-app-theme', listener)
        filtered.value.find((c) => c.id === 'action-theme')!.action()
        expect(listener).toHaveBeenCalled()
        window.removeEventListener('toggle-app-theme', listener)
    })

    it('searches all articles through the search endpoint for non-empty queries', async () => {
        vi.useFakeTimers()
        try {
            ;(searchArticles as any).mockResolvedValue([makeArticle('deep', 'Deep Article')])
            const queryValue = ref('')
            const query = computed(() => queryValue.value)
            const { filtered } = useCommandPaletteCommands(query)

            queryValue.value = 'deep'
            await vi.advanceTimersByTimeAsync(250)

            expect(searchArticles).toHaveBeenCalledWith('deep', expect.any(AbortSignal))
            expect(filtered.value.some((c) => c.id === 'article-deep')).toBe(true)
        } finally {
            vi.useRealTimers()
        }
    })
})
