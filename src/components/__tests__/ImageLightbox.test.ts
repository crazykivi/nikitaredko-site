import { describe, it, expect, beforeEach, afterEach } from 'vitest'
import { mount } from '@vue/test-utils'
import ImageLightbox from '../ImageLightbox.vue'
import type { LightboxImage } from '../../composables/useImageLightbox'

const images: LightboxImage[] = [
    { src: '/img1.png', alt: 'Первая картинка', title: '' },
    { src: '/img2.png', alt: 'Вторая картинка', title: '' },
]

const normalize = (el: Element | null) =>
    el?.textContent?.replace(/\s+/g, ' ').trim() ?? ''

describe('ImageLightbox', () => {
    beforeEach(() => {
        document.body.innerHTML = ''
    })

    afterEach(() => {
        document.body.innerHTML = ''
    })

    it('renders nothing when closed', () => {
        mount(ImageLightbox, {
            props: { open: false, images, index: 0 },
            attachTo: document.body,
        })
        expect(document.body.querySelector('.lightbox-overlay')).toBeNull()
    })

    it('renders overlay, image, caption and counter when open', () => {
        mount(ImageLightbox, {
            props: { open: true, images, index: 0 },
            attachTo: document.body,
        })

        expect(document.body.querySelector('.lightbox-overlay')).not.toBeNull()
        const img = document.body.querySelector('.lightbox-img') as HTMLImageElement
        expect(img.getAttribute('src')).toBe('/img1.png')
        expect(img.getAttribute('alt')).toBe('Первая картинка')
        expect(normalize(document.body.querySelector('.lightbox-caption'))).toBe('Первая картинка')
        expect(normalize(document.body.querySelector('.lightbox-counter'))).toBe('1 / 2')
    })

    it('shows the image at the current index', () => {
        mount(ImageLightbox, {
            props: { open: true, images, index: 1 },
            attachTo: document.body,
        })

        const img = document.body.querySelector('.lightbox-img') as HTMLImageElement
        expect(img.getAttribute('src')).toBe('/img2.png')
        expect(normalize(document.body.querySelector('.lightbox-counter'))).toBe('2 / 2')
    })

    it('shows two nav arrows for multiple images and none for a single image', () => {
        mount(ImageLightbox, {
            props: { open: true, images, index: 0 },
            attachTo: document.body,
        })
        expect(document.body.querySelectorAll('.lightbox-nav').length).toBe(2)

        document.body.innerHTML = ''
        mount(ImageLightbox, {
            props: { open: true, images: [images[0]], index: 0 },
            attachTo: document.body,
        })
        expect(document.body.querySelectorAll('.lightbox-nav').length).toBe(0)
    })

    it('emits prev/next/close on button clicks', async () => {
        const wrapper = mount(ImageLightbox, {
            props: { open: true, images, index: 0 },
            attachTo: document.body,
        })

        ;(document.body.querySelector('.lightbox-next') as HTMLElement).click()
        ;(document.body.querySelector('.lightbox-prev') as HTMLElement).click()
        ;(document.body.querySelector('.lightbox-close') as HTMLElement).click()
        await Promise.resolve()

        expect(wrapper.emitted('next')).toBeTruthy()
        expect(wrapper.emitted('prev')).toBeTruthy()
        expect(wrapper.emitted('close')).toBeTruthy()
    })

    it('clicking the backdrop closes the lightbox', async () => {
        const wrapper = mount(ImageLightbox, {
            props: { open: true, images, index: 0 },
            attachTo: document.body,
        })

        const overlay = document.body.querySelector('.lightbox-overlay') as HTMLElement
        overlay.click()
        await Promise.resolve()

        expect(wrapper.emitted('close')).toBeTruthy()
    })

    it('hides the caption when alt is empty', () => {
        mount(ImageLightbox, {
            props: { open: true, images: [{ src: '/img1.png', alt: '', title: '' }], index: 0 },
            attachTo: document.body,
        })
        expect(document.body.querySelector('.lightbox-caption')).toBeNull()
    })
})