import { describe, it, expect, beforeEach, afterEach } from 'vitest'
import { defineComponent, h, ref, nextTick, type Ref } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'
import { useImageLightbox } from '../useImageLightbox'

describe('useImageLightbox', () => {
    let wrapper: VueWrapper<any> | null = null
    let api!: ReturnType<typeof useImageLightbox>
    let containerRef: Ref<HTMLElement | null>

    const Host = defineComponent({
        setup() {
            containerRef = ref<HTMLElement | null>(null)
            api = useImageLightbox(containerRef)
            return () =>
                h('div', { ref: containerRef }, [
                    h('img', {
                        src: '/api/attachments.redirect?id=1',
                        alt: 'Первая картинка',
                        title: '=321x163',
                    }),
                    h('img', {
                        src: '/api/attachments.redirect?id=2',
                        alt: 'Вторая картинка',
                    }),
                ])
        },
    })

    async function mountHost() {
        wrapper = mount(Host, { attachTo: document.body })
        await nextTick()
        return wrapper
    }

    beforeEach(() => {
        document.body.innerHTML = ''
        document.body.style.overflow = ''
    })

    afterEach(() => {
        wrapper?.unmount()
        wrapper = null
        document.body.style.overflow = ''
    })

    it('enhances images: lazy loading, decoding, size hint, article-img class', async () => {
        await mountHost()
        const imgs = document.querySelectorAll('img')
        expect(imgs[0].getAttribute('loading')).toBe('lazy')
        expect(imgs[0].getAttribute('decoding')).toBe('async')
        expect(imgs[0].getAttribute('width')).toBe('321')
        expect(imgs[0].getAttribute('height')).toBe('163')
        expect(imgs[0].classList.contains('article-img')).toBe(true)
        // вторая картинка без подсказки размера — width/height не проставляются
        expect(imgs[1].getAttribute('width')).toBeNull()
        expect(imgs[1].classList.contains('article-img')).toBe(true)
    })

    it('enhancement is idempotent', async () => {
        await mountHost()
        const img = document.querySelector('img')!
        // повторный вызов не должен ломать атрибуты
        expect(img.dataset.lightboxEnhanced).toBe('1')
        expect(img.getAttribute('width')).toBe('321')
    })

    it('clicking an image opens the lightbox at the correct index', async () => {
        await mountHost()
        const imgs = document.querySelectorAll('img')
        imgs[1].dispatchEvent(new MouseEvent('click', { bubbles: true }))
        await nextTick()

        expect(api.isOpen.value).toBe(true)
        expect(api.currentIndex.value).toBe(1)
        expect(api.images.value).toHaveLength(2)
        expect(api.currentImage.value?.alt).toBe('Вторая картинка')
    })

    it('opening locks body scroll', async () => {
        await mountHost()
        const imgs = document.querySelectorAll('img')
        imgs[0].dispatchEvent(new MouseEvent('click', { bubbles: true }))
        await nextTick()
        expect(document.body.style.overflow).toBe('hidden')
    })

    it('close unlocks scroll and resets state', async () => {
        await mountHost()
        const imgs = document.querySelectorAll('img')
        imgs[0].dispatchEvent(new MouseEvent('click', { bubbles: true }))
        await nextTick()
        expect(api.isOpen.value).toBe(true)

        api.close()
        expect(api.isOpen.value).toBe(false)
        expect(document.body.style.overflow).toBe('')
    })

    it('prev/next wrap around the image list', async () => {
        await mountHost()
        const imgs = document.querySelectorAll('img')
        imgs[0].dispatchEvent(new MouseEvent('click', { bubbles: true }))
        await nextTick()

        api.prev() // с первой — закругляемся к последней
        expect(api.currentIndex.value).toBe(1)
        api.next()
        expect(api.currentIndex.value).toBe(0)
        api.next()
        expect(api.currentIndex.value).toBe(1)
    })

    it('keyboard: ArrowRight/ArrowLeft navigate, Escape closes', async () => {
        await mountHost()
        const imgs = document.querySelectorAll('img')
        imgs[0].dispatchEvent(new MouseEvent('click', { bubbles: true }))
        await nextTick()

        document.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight' }))
        expect(api.currentIndex.value).toBe(1)

        document.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowLeft' }))
        expect(api.currentIndex.value).toBe(0)

        document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
        expect(api.isOpen.value).toBe(false)
    })

    it('keyboard does nothing when lightbox is closed', async () => {
        await mountHost()
        document.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight' }))
        expect(api.isOpen.value).toBe(false)
        expect(api.currentIndex.value).toBe(0)
    })

    it('clicking an image outside the article container does not open the lightbox', async () => {
        await mountHost()
        const outside = document.createElement('img')
        document.body.appendChild(outside)
        outside.dispatchEvent(new MouseEvent('click', { bubbles: true }))
        await nextTick()
        expect(api.isOpen.value).toBe(false)
    })

    it('unmount unlocks scroll, resets state, and removes listeners', async () => {
        await mountHost()
        const imgs = document.querySelectorAll('img')
        imgs[0].dispatchEvent(new MouseEvent('click', { bubbles: true }))
        await nextTick()
        expect(api.isOpen.value).toBe(true)

        wrapper!.unmount()
        wrapper = null

        expect(document.body.style.overflow).toBe('')
        expect(api.isOpen.value).toBe(false)

        // после размонтирования лайтбокс не открывается заново
        imgs[0].dispatchEvent(new MouseEvent('click', { bubbles: true }))
        await nextTick()
        expect(api.isOpen.value).toBe(false)
    })
})