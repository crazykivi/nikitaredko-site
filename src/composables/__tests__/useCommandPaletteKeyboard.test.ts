import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { ref, computed, type Ref, type ComputedRef } from 'vue'
import type { Mock } from 'vitest'
import { useCommandPaletteKeyboard } from '../useCommandPaletteKeyboard'
import type { Command } from '../../types/commandPalette'

function makeCommand(id: string): Command {
    return {
        id,
        label: id,
        group: 'Test',
        icon: 'home',
        action: vi.fn(),
    }
}

function keyEvent(init: KeyboardEventInit, target?: EventTarget) {
    const e = new KeyboardEvent('keydown', { cancelable: true, ...init })
    if (target) {
        Object.defineProperty(e, 'target', { value: target })
    }
    return e
}

describe('useCommandPaletteKeyboard', () => {
    let isOpen: Ref<boolean>
    let selectedIndex: Ref<number>
    let commands: Ref<Command[]>
    let flatCommands: ComputedRef<Command[]>
    let onExecute: Mock<(cmd: Command) => void>
    let onOpen: Mock<() => void>
    let onClose: Mock<() => void>
    let onQuickNavigate: Mock<(index: number) => void>
    let handleGlobalKeydown: (e: KeyboardEvent) => void

    beforeEach(() => {
        vi.stubGlobal('navigator', { platform: 'Win32' })
        isOpen = ref(false)
        selectedIndex = ref(0)
        commands = ref([makeCommand('a'), makeCommand('b'), makeCommand('c')])
        flatCommands = computed(() => commands.value)
        onExecute = vi.fn<(cmd: Command) => void>()
        onOpen = vi.fn<() => void>()
        onClose = vi.fn<() => void>()
        onQuickNavigate = vi.fn<(index: number) => void>()
        ;({ handleGlobalKeydown } = useCommandPaletteKeyboard({
            isOpen,
            selectedIndex,
            flatCommands,
            onExecute,
            onOpen,
            onClose,
            onQuickNavigate,
        }))
    })

    afterEach(() => {
        vi.unstubAllGlobals()
    })

    describe('toggle shortcut', () => {
        it('Ctrl+Shift+K opens when closed on Windows', () => {
            const e = keyEvent({ key: 'K', ctrlKey: true, shiftKey: true })
            const prevent = vi.spyOn(e, 'preventDefault')
            handleGlobalKeydown(e)
            expect(prevent).toHaveBeenCalled()
            expect(onOpen).toHaveBeenCalled()
        })

        it('Ctrl+Shift+K closes when open on Windows', () => {
            isOpen.value = true
            const e = keyEvent({ key: 'k', ctrlKey: true, shiftKey: true })
            handleGlobalKeydown(e)
            expect(onClose).toHaveBeenCalled()
        })

        it('Cmd+Shift+K toggles on Mac', () => {
            vi.stubGlobal('navigator', { platform: 'MacIntel' })
            const e = keyEvent({ key: 'k', metaKey: true, shiftKey: true })
            handleGlobalKeydown(e)
            expect(onOpen).toHaveBeenCalled()

            isOpen.value = true
            handleGlobalKeydown(e)
            expect(onClose).toHaveBeenCalled()
        })

        it('Ctrl+Shift+K does nothing on Mac (needs meta)', () => {
            vi.stubGlobal('navigator', { platform: 'MacIntel' })
            const e = keyEvent({ key: 'k', ctrlKey: true, shiftKey: true })
            handleGlobalKeydown(e)
            expect(onOpen).not.toHaveBeenCalled()
        })
    })

    describe('when closed', () => {
        it('"/" opens palette', () => {
            const e = keyEvent({ key: '/' })
            const prevent = vi.spyOn(e, 'preventDefault')
            handleGlobalKeydown(e)
            expect(prevent).toHaveBeenCalled()
            expect(onOpen).toHaveBeenCalled()
        })

        it('"/" does not open in input, textarea, select, contentEditable', () => {
            const input = document.createElement('input')
            const textarea = document.createElement('textarea')
            const select = document.createElement('select')
            const editable = document.createElement('div')
            Object.defineProperty(editable, 'isContentEditable', { value: true })

            for (const el of [input, textarea, select, editable]) {
                handleGlobalKeydown(keyEvent({ key: '/' }, el))
            }
            expect(onOpen).not.toHaveBeenCalled()
        })

        it('"/" does not open with modifier keys', () => {
            handleGlobalKeydown(keyEvent({ key: '/', ctrlKey: true }))
            handleGlobalKeydown(keyEvent({ key: '/', altKey: true }))
            handleGlobalKeydown(keyEvent({ key: '/', shiftKey: true }))
            expect(onOpen).not.toHaveBeenCalled()
        })

        it('Ctrl+1..4 calls onQuickNavigate with 0..3', () => {
            for (const key of ['1', '2', '3', '4']) {
                handleGlobalKeydown(keyEvent({ key, ctrlKey: true }))
            }
            expect(onQuickNavigate.mock.calls).toEqual([[0], [1], [2], [3]])
        })

        it('Cmd+1..4 calls onQuickNavigate on Mac', () => {
            vi.stubGlobal('navigator', { platform: 'MacIntel' })
            handleGlobalKeydown(keyEvent({ key: '2', metaKey: true }))
            expect(onQuickNavigate).toHaveBeenCalledWith(1)
        })

        it('quick navigate numeric shortcut ignored in typing fields', () => {
            const input = document.createElement('input')
            handleGlobalKeydown(keyEvent({ key: '1', ctrlKey: true }, input))
            expect(onQuickNavigate).not.toHaveBeenCalled()
        })

        it('quick navigate requires no shift', () => {
            handleGlobalKeydown(keyEvent({ key: '1', ctrlKey: true, shiftKey: true }))
            expect(onQuickNavigate).not.toHaveBeenCalled()
        })

        it('other keys are ignored', () => {
            handleGlobalKeydown(keyEvent({ key: 'a' }))
            expect(onOpen).not.toHaveBeenCalled()
            expect(onClose).not.toHaveBeenCalled()
            expect(onQuickNavigate).not.toHaveBeenCalled()
        })
    })

    describe('when open', () => {
        beforeEach(() => {
            isOpen.value = true
        })

        it('Escape closes', () => {
            const e = keyEvent({ key: 'Escape' })
            const prevent = vi.spyOn(e, 'preventDefault')
            handleGlobalKeydown(e)
            expect(prevent).toHaveBeenCalled()
            expect(onClose).toHaveBeenCalled()
        })

        it('ArrowDown moves selection with wrap-around', () => {
            selectedIndex.value = 2
            handleGlobalKeydown(keyEvent({ key: 'ArrowDown' }))
            expect(selectedIndex.value).toBe(0)
            handleGlobalKeydown(keyEvent({ key: 'ArrowDown' }))
            expect(selectedIndex.value).toBe(1)
        })

        it('ArrowUp moves selection with wrap-around', () => {
            selectedIndex.value = 0
            handleGlobalKeydown(keyEvent({ key: 'ArrowUp' }))
            expect(selectedIndex.value).toBe(2)
            handleGlobalKeydown(keyEvent({ key: 'ArrowUp' }))
            expect(selectedIndex.value).toBe(1)
        })

        it('Tab moves forward and Shift+Tab moves backward', () => {
            selectedIndex.value = 0
            handleGlobalKeydown(keyEvent({ key: 'Tab' }))
            expect(selectedIndex.value).toBe(1)
            handleGlobalKeydown(keyEvent({ key: 'Tab', shiftKey: true }))
            expect(selectedIndex.value).toBe(0)
            handleGlobalKeydown(keyEvent({ key: 'Tab', shiftKey: true }))
            expect(selectedIndex.value).toBe(2)
        })

        it('Home selects first and End selects last', () => {
            selectedIndex.value = 1
            handleGlobalKeydown(keyEvent({ key: 'End' }))
            expect(selectedIndex.value).toBe(2)
            handleGlobalKeydown(keyEvent({ key: 'Home' }))
            expect(selectedIndex.value).toBe(0)
        })

        it('Enter executes selected command', () => {
            selectedIndex.value = 1
            handleGlobalKeydown(keyEvent({ key: 'Enter' }))
            expect(onExecute).toHaveBeenCalledWith(commands.value[1])
        })

        it('empty command list causes no calls and no errors', () => {
            commands.value = []
            expect(() => {
                handleGlobalKeydown(keyEvent({ key: 'ArrowDown' }))
                handleGlobalKeydown(keyEvent({ key: 'ArrowUp' }))
                handleGlobalKeydown(keyEvent({ key: 'Tab' }))
                handleGlobalKeydown(keyEvent({ key: 'Home' }))
                handleGlobalKeydown(keyEvent({ key: 'End' }))
                handleGlobalKeydown(keyEvent({ key: 'Enter' }))
            }).not.toThrow()
            expect(onExecute).not.toHaveBeenCalled()
            expect(selectedIndex.value).toBe(0)
        })

        it('prevents default on navigation keys', () => {
            for (const key of ['ArrowDown', 'ArrowUp', 'Tab', 'Home', 'End', 'Enter']) {
                const e = keyEvent({ key })
                const prevent = vi.spyOn(e, 'preventDefault')
                handleGlobalKeydown(e)
                expect(prevent).toHaveBeenCalled()
            }
        })
    })
})
