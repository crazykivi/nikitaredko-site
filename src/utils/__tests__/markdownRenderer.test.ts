import { describe, it, expect, vi } from 'vitest'
import { slugify, createMarkdownRenderer } from '../markdownRenderer'

vi.mock('highlight.js', async (importOriginal) => {
    const actual = await importOriginal<typeof import('highlight.js')>()
    const hljs = actual.default
    return {
        default: {
            getLanguage: (lang: string) => {
                if (lang.includes('"')) return {}
                return hljs.getLanguage(lang)
            },
            highlight: (str: string, opts: { language: string }) =>
                hljs.highlight(str, opts as any),
            highlightAuto: (str: string) => hljs.highlightAuto(str),
        },
    }
})

describe('slugify', () => {
    it('lowercases text', () => {
        expect(slugify('Hello WORLD')).toBe('hello-world')
    })

    it('replaces spaces with hyphens', () => {
        expect(slugify('hello world again')).toBe('hello-world-again')
    })

    it('strips punctuation', () => {
        expect(slugify('Hello, World! How are you?')).toBe('hello-world-how-are-you')
    })

    it('preserves cyrillic, ё, digits, underscore and hyphen', () => {
        expect(slugify('Привет Ёжик 123 foo_bar-baz')).toBe('привет-ёжик-123-foo_bar-baz')
    })

    it('collapses repeated hyphens', () => {
        expect(slugify('a   ----   b')).toBe('a-b')
    })

    it('trims leading and trailing hyphens', () => {
        expect(slugify('--hello--')).toBe('hello')
    })

    it('returns empty string for empty input', () => {
        expect(slugify('')).toBe('')
    })
})

describe('createMarkdownRenderer', () => {
    it('adds id=slugify(text) to headings', () => {
        const md = createMarkdownRenderer()
        const html = md.render('## Hello World')
        expect(html).toContain('<h2 id="hello-world">Hello World</h2>')
    })

    it('slugifies cyrillic headings', () => {
        const md = createMarkdownRenderer()
        const html = md.render('### Привет, Мир!')
        expect(html).toContain('id="привет-мир"')
    })

    it.each([
        ['warning', 'Warning'],
        ['info', 'Info'],
        ['success', 'Success'],
        ['danger', 'Danger'],
        ['tip', 'Tip'],
        ['note', 'Note'],
    ])('renders ::: %s container with title', (type, title) => {
        const md = createMarkdownRenderer()
        const html = md.render(`::: ${type}\nSome content\n:::`)
        expect(html).toContain(`<div class="custom-block ${type}">`)
        expect(html).toContain(`<p class="custom-block-title">${title}</p>`)
        expect(html).toContain('Some content')
    })

    it('does not render unknown ::: foo as a container', () => {
        const md = createMarkdownRenderer()
        const html = md.render('::: foo\nSome content\n:::')
        expect(html).not.toContain('custom-block')
    })

    it.each(['stats', 'timeline', 'stack'])('does not treat %s as a container', (type) => {
        const md = createMarkdownRenderer()
        const html = md.render(`::: ${type}\nSome content\n:::`)
        expect(html).not.toContain('custom-block')
    })

    it('highlights a known language with wrapper, header and language class', () => {
        const md = createMarkdownRenderer()
        const html = md.render('```js\nconst a = 1\n```')
        expect(html).toContain('data-language="js"')
        expect(html).toContain('code-header')
        expect(html).toContain('class="hljs language-js"')
    })

    it('falls back to plaintext for unknown language', () => {
        const md = createMarkdownRenderer()
        const html = md.render('```notalanguage\nsome text\n```')
        expect(html).toContain('data-language="plaintext"')
        expect(html).toContain('language-plaintext')
    })

    it('falls back to plaintext for empty language', () => {
        const md = createMarkdownRenderer()
        const html = md.render('```\nsome text\n```')
        expect(html).toContain('data-language="plaintext"')
    })

    it('escapes quotes in language name', () => {
        const md = createMarkdownRenderer()
        const html = md.render('```foo"bar\ntext\n```')
        expect(html).toContain('&quot;')
        expect(html).toContain('data-language="foo&quot;bar"')
        expect(html).not.toContain('data-language="foo"bar"')
    })

    it('passes raw HTML through (html: true, sanitization is external)', () => {
        const md = createMarkdownRenderer()
        const html = md.render('<div class="raw">raw html</div>')
        expect(html).toContain('<div class="raw">raw html</div>')
    })

    it('resolves relative /api image sources through VITE_API_URL', () => {
        vi.stubEnv('VITE_API_URL', 'https://nikitaredko.ru')
        const md = createMarkdownRenderer()
        const html = md.render('![pic](/api/attachments.redirect?id=att1)')
        expect(html).toContain('src="https://nikitaredko.ru/api/attachments.redirect?id=att1"')
        vi.unstubAllEnvs()
    })

    it('resolves relative /api image sources in raw HTML through VITE_API_URL', () => {
        vi.stubEnv('VITE_API_URL', 'https://nikitaredko.ru')
        const md = createMarkdownRenderer()
        const html = md.render('<img src="/api/attachments.redirect?id=att2" alt="x">')
        expect(html).toContain('src="https://nikitaredko.ru/api/attachments.redirect?id=att2"')
        vi.unstubAllEnvs()
    })

    it('deduplicates heading ids for repeated heading texts', () => {
        const md = createMarkdownRenderer()
        const html = md.render('## Повтор\n## Повтор\n### Повтор')
        expect(html).toContain('<h2 id="повтор">')
        expect(html).toContain('<h2 id="повтор-1">')
        expect(html).toContain('<h3 id="повтор-2">')
    })

    it('sets loading="lazy" on markdown and raw HTML images at render time', () => {
        const md = createMarkdownRenderer()
        const markdownHtml = md.render('![pic](/api/attachments.redirect?id=att1)')
        expect(markdownHtml).toContain('loading="lazy"')
        const rawHtml = md.render('<img src="/api/attachments.redirect?id=att2" alt="x">')
        expect(rawHtml).toContain('loading="lazy"')
    })
})
