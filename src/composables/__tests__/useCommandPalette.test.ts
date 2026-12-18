import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { useCommandPalette } from '../useCommandPalette'

describe('useCommandPalette', () => {
    beforeEach(() => {
        vi.useFakeTimers()
        document.body.innerHTML = ''
    })

    afterEach(() => {
        vi.useRealTimers()
        document.body.innerHTML = ''
    })

    it('open resets state', () => {
        const { open, query, selectedIndex, expandedId, isOpen } = useCommandPalette()
        query.value = 'abc'
        selectedIndex.value = 2
        expandedId.value = 'x'

        open()
        expect(isOpen.value).toBe(true)
        expect(query.value).toBe('')
        expect(selectedIndex.value).toBe(0)
        expect(expandedId.value).toBeNull()
    })

    it('open remembers active element and close restores focus', () => {
        const button = document.createElement('button')
        document.body.appendChild(button)
        button.focus()
        expect(document.activeElement).toBe(button)

        const { open, close } = useCommandPalette()
        open()
        close()
        expect(document.activeElement).toBe(button)
    })

    it('close blurs active element when previously focused is disconnected', () => {
        const button = document.createElement('button')
        document.body.appendChild(button)
        button.focus()

        const { open, close } = useCommandPalette()
        open()
        button.remove()
        const blurSpy = vi.spyOn(button, 'blur')
        const bodyBlurSpy = vi.spyOn(document.body, 'blur').mockImplementation(() => {})

        close()
        expect(blurSpy).not.toHaveBeenCalled()
        expect(bodyBlurSpy).toHaveBeenCalled()
    })

    it('close does not throw when no previously focused element', () => {
        const { open, close } = useCommandPalette()
        open()
        expect(() => close()).not.toThrow()
    })

    it('hold expands item after 400ms', () => {
        const { onCmdPointerDown, expandedId } = useCommandPalette()
        onCmdPointerDown('a')
        vi.advanceTimersByTime(399)
        expect(expandedId.value).toBeNull()
        vi.advanceTimersByTime(1)
        expect(expandedId.value).toBe('a')
    })

    it('repeated hold on the same item collapses it', () => {
        const { onCmdPointerDown, expandedId } = useCommandPalette()
        onCmdPointerDown('a')
        vi.advanceTimersByTime(400)
        expect(expandedId.value).toBe('a')

        onCmdPointerDown('a')
        vi.advanceTimersByTime(400)
        expect(expandedId.value).toBeNull()
    })

    it('hold on another item switches expanded item', () => {
        const { onCmdPointerDown, expandedId } = useCommandPalette()
        onCmdPointerDown('a')
        vi.advanceTimersByTime(400)
        onCmdPointerDown('b')
        vi.advanceTimersByTime(400)
        expect(expandedId.value).toBe('b')
    })

    it('pointer end before 400ms does not expand', () => {
        const { onCmdPointerDown, onCmdPointerEnd, expandedId } = useCommandPalette()
        onCmdPointerDown('a')
        vi.advanceTimersByTime(300)
        onCmdPointerEnd()
        vi.advanceTimersByTime(1000)
        expect(expandedId.value).toBeNull()
    })

    it('shouldSuppressClick is true once after a hold', () => {
        const { onCmdPointerDown, shouldSuppressClick } = useCommandPalette()
        onCmdPointerDown('a')
        vi.advanceTimersByTime(400)
        expect(shouldSuppressClick()).toBe(true)
        expect(shouldSuppressClick()).toBe(false)
    })

    it('shouldSuppressClick is false when no hold occurred', () => {
        const { shouldSuppressClick } = useCommandPalette()
        expect(shouldSuppressClick()).toBe(false)
    })

    it('open clears pending hold timer', () => {
        const { open, onCmdPointerDown, expandedId } = useCommandPalette()
        onCmdPointerDown('a')
        vi.advanceTimersByTime(300)
        open()
        vi.advanceTimersByTime(1000)
        expect(expandedId.value).toBeNull()
    })

    it('close clears pending hold timer', () => {
        const { open, close, onCmdPointerDown, expandedId } = useCommandPalette()
        open()
        onCmdPointerDown('a')
        vi.advanceTimersByTime(300)
        close()
        vi.advanceTimersByTime(1000)
        expect(expandedId.value).toBeNull()
    })

    it('open resets suppressClick', () => {
        const { open, onCmdPointerDown, shouldSuppressClick } = useCommandPalette()
        onCmdPointerDown('a')
        vi.advanceTimersByTime(400)
        open()
        expect(shouldSuppressClick()).toBe(false)
    })
})
