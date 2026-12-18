import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount, flushPromises, type VueWrapper } from '@vue/test-utils'
import { useCopyButtons } from '../useCopyButtons'

function makeCodeBlock(code = 'const x = 1') {
    const wrapper = document.createElement('div')
    wrapper.className = 'code-block-wrapper'
    wrapper.innerHTML =
        `<div class="code-header"></div>` +
        `<pre><code>${code}</code></pre>`
    return wrapper
}

describe('useCopyButtons', () => {
    let writeText: ReturnType<typeof vi.fn>
    let wrapper: VueWrapper<any> | null = null
    let api!: ReturnType<typeof useCopyButtons>

    const Host = defineComponent({
        setup() {
            api = useCopyButtons()
            return () => h('div')
        },
    })

    function mountHost() {
        wrapper = mount(Host, { attachTo: document.body })
        return wrapper
    }

    beforeEach(() => {
        vi.useFakeTimers()
        document.body.innerHTML = ''
        writeText = vi.fn().mockResolvedValue(undefined)
        vi.stubGlobal('navigator', { clipboard: { writeText } })
    })

    afterEach(() => {
        wrapper?.unmount()
        wrapper = null
        vi.useRealTimers()
        vi.unstubAllGlobals()
        document.body.innerHTML = ''
    })

    it('injectCopyButtons adds a button to every code header', () => {
        document.body.appendChild(makeCodeBlock('a'))
        document.body.appendChild(makeCodeBlock('b'))
        mountHost()

        api.injectCopyButtons()
        expect(document.querySelectorAll('.code-header .copy-code-btn').length).toBe(2)
    })

    it('injectCopyButtons is idempotent', () => {
        document.body.appendChild(makeCodeBlock())
        mountHost()

        api.injectCopyButtons()
        api.injectCopyButtons()
        expect(document.querySelectorAll('.code-header .copy-code-btn').length).toBe(1)
    })

    it('clicking copy button writes code text and shows success toast', async () => {
        document.body.appendChild(makeCodeBlock('console.log(42)'))
        mountHost()
        api.injectCopyButtons()

        const btn = document.querySelector('.copy-code-btn') as HTMLButtonElement
        btn.dispatchEvent(new MouseEvent('click', { bubbles: true }))
        await flushPromises()

        expect(writeText).toHaveBeenCalledWith('console.log(42)')
        expect(api.copyToast.value).toEqual({ type: 'success' })
    })

    it('shows error toast when clipboard rejects', async () => {
        writeText.mockRejectedValueOnce(new Error('denied'))
        document.body.appendChild(makeCodeBlock())
        mountHost()
        api.injectCopyButtons()

        const btn = document.querySelector('.copy-code-btn') as HTMLButtonElement
        btn.dispatchEvent(new MouseEvent('click', { bubbles: true }))
        await flushPromises()

        expect(api.copyToast.value).toEqual({ type: 'error' })
    })

    it('clicking outside the copy button does not touch clipboard', async () => {
        document.body.appendChild(makeCodeBlock())
        const outside = document.createElement('div')
        document.body.appendChild(outside)
        mountHost()
        api.injectCopyButtons()

        outside.dispatchEvent(new MouseEvent('click', { bubbles: true }))
        await flushPromises()
        expect(writeText).not.toHaveBeenCalled()
    })

    it('toast disappears after 2500ms', async () => {
        document.body.appendChild(makeCodeBlock())
        mountHost()
        api.injectCopyButtons()

        const btn = document.querySelector('.copy-code-btn') as HTMLButtonElement
        btn.dispatchEvent(new MouseEvent('click', { bubbles: true }))
        await flushPromises()
        expect(api.copyToast.value).not.toBeNull()

        vi.advanceTimersByTime(2499)
        expect(api.copyToast.value).not.toBeNull()
        vi.advanceTimersByTime(1)
        expect(api.copyToast.value).toBeNull()
    })

    it('repeated toast resets hide timer', async () => {
        document.body.appendChild(makeCodeBlock())
        mountHost()
        api.injectCopyButtons()

        const btn = document.querySelector('.copy-code-btn') as HTMLButtonElement
        btn.dispatchEvent(new MouseEvent('click', { bubbles: true }))
        await flushPromises()

        vi.advanceTimersByTime(2000)
        btn.dispatchEvent(new MouseEvent('click', { bubbles: true }))
        await flushPromises()

        vi.advanceTimersByTime(1000)
        expect(api.copyToast.value).not.toBeNull()
        vi.advanceTimersByTime(1500)
        expect(api.copyToast.value).toBeNull()
    })

    it('unmount removes click listener and clears toast timer', async () => {
        document.body.appendChild(makeCodeBlock())
        const w = mountHost()
        api.injectCopyButtons()
        const btn = document.querySelector('.copy-code-btn') as HTMLButtonElement

        btn.dispatchEvent(new MouseEvent('click', { bubbles: true }))
        await flushPromises()
        expect(api.copyToast.value).toEqual({ type: 'success' })

        writeText.mockClear()
        w.unmount()
        wrapper = null

        btn.dispatchEvent(new MouseEvent('click', { bubbles: true }))
        await flushPromises()
        expect(writeText).not.toHaveBeenCalled()

        vi.advanceTimersByTime(5000)
        expect(api.copyToast.value).toEqual({ type: 'success' })
    })
})
