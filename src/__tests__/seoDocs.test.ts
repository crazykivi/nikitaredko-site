/// <reference types="node" />
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

const readRoot = (file: string): string => readFileSync(resolve(process.cwd(), file), 'utf8')

describe('SEO and documentation consistency', () => {
    it('declares Node.js engine matching Vite 8 requirements', () => {
        const pkg = JSON.parse(readRoot('package.json')) as {
            engines?: { node?: string }
        }

        expect(pkg.engines?.node).toBeDefined()
        expect(pkg.engines?.node).toContain('20.19')
        expect(pkg.engines?.node).toContain('22.12')
    })

    it('README describes the real project accurately', () => {
        const readme = readRoot('README.md')

        expect(readme).not.toContain('100% TypeScript')
        expect(readme).not.toContain('Node.js:** 20+')
        expect(readme).not.toContain('npm install')
        expect(readme).not.toContain('src/assets/')
        expect(readme).not.toContain('серверным рендерингом')
        expect(readme).not.toContain('/etc/nikitaredko-site/.env')
        expect(readme).not.toContain('анонимные читатели могут только реагировать')
        expect(readme).toContain('npm ci')
    })

    it('ArticleView comment does not claim anonymous reactions work', () => {
        const view = readRoot('src/views/ArticleView.vue')

        expect(view).not.toContain('только реагировать')
    })

    it('backend/.env.example matches code behavior', () => {
        const env = readRoot('backend/.env.example')

        expect(env).not.toMatch(/^ABOUT_DOCUMENT_ID=00000000/m)
        expect(env).not.toMatch(/^USES_DOCUMENT_ID=00000000/m)
        expect(env).not.toContain('SEO-инъекциях')
        expect(env).not.toContain('проверяется отсутствие уязвимых маршрутов')
        expect(env).toContain('IMAGE_MAX_WIDTH=1600')
        expect(env).toContain('SITE_URL=')
    })
})
