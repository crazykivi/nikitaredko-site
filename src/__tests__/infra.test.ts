/// <reference types="node" />
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

const root = process.cwd()
const read = (file: string): string => readFileSync(resolve(root, file), 'utf8')

const workflowNames = (): string[] =>
    readdirSync(resolve(root, '.github/workflows')).filter((file) => /\.ya?ml$/.test(file))

const workflowFiles = (): Array<{ name: string; content: string }> =>
    workflowNames().map((name) => ({
        name,
        content: read(`.github/workflows/${name}`),
    }))

describe('CI/CD and infrastructure hardening', () => {
    it('uses a supported Alpine runtime and runs as non-root with a healthcheck', () => {
        const dockerfile = read('Dockerfile')

        expect(dockerfile).toMatch(/^FROM alpine:3\.25$/m)
        expect(dockerfile).not.toMatch(/^FROM alpine:3\.(20|21|22|23|24)$/m)
        expect(dockerfile).toMatch(/^USER appuser$/m)
        expect(dockerfile).toMatch(/^HEALTHCHECK /m)
        expect(dockerfile).toMatch(/apk upgrade --no-cache/)
    })

    it('keeps .dockerignore and .gitignore safe for all local env files', () => {
        const dockerignore = read('.dockerignore')
        const gitignore = read('.gitignore')

        expect(dockerignore).toMatch(/^\*\*\/\.env\*$/m)
        expect(gitignore).toMatch(/^\.env\*$/m)
        expect(gitignore).toMatch(/^!\.env\.example$/m)
    })

    it('configures Docker healthcheck, memory limit and an overrideable env file', () => {
        const compose = read('docker-compose.yml')

        expect(compose).toContain('healthcheck:')
        expect(compose).toMatch(/mem_limit:\s*\S+/)
        expect(compose).toContain('/api/cache/health')
        expect(compose).toContain('${ENV_FILE:-.env}')
    })

    it('adds Docker dependency updates without suppressing major versions', () => {
        const dependabot = read('.github/dependabot.yml')

        expect(dependabot).toMatch(/package-ecosystem:\s*["']?docker["']?/)
        expect(dependabot).not.toContain('version-update:semver-major')
    })

    it('scans the built Docker image with Trivy and fails on EOL', () => {
        expect(existsSync(resolve(root, '.github/trivy.yaml'))).toBe(true)
        const trivyConfig = read('.github/trivy.yaml')
        const security = read('.github/workflows/security-scan.yml')

        expect(trivyConfig).toMatch(/^exit-on-eol:\s*1$/m)
        expect(security).toMatch(/^\s{2}image-scan:\s*$/m)
        expect(security).toMatch(/scan-type:\s*['"]?image['"]?/)
        expect(security).toMatch(/image-ref:\s*\S+/)
        expect(security).toContain('.github/trivy.yaml')
        expect(security).toMatch(/^\s+trivy-config:\s*\.github\/trivy\.yaml$/m)
    })

    it('pins every external GitHub Action to a commit SHA', () => {
        const files = workflowFiles()

        expect(files.length).toBeGreaterThan(0)
        for (const { name, content } of files) {
            const matches = [...content.matchAll(/^\s*uses:\s*(\S+).*$/gm)]
            for (const match of matches) {
                const ref = match[1]
                if (ref.startsWith('./') || ref.startsWith('docker://')) continue
                expect(ref, `${name}: ${ref}`).toMatch(/@[0-9a-f]{40}$/)
            }
        }

        const security = read('.github/workflows/security-scan.yml')
        expect(security).toContain(
            'aquasecurity/trivy-action@ed142fd0673e97e23eac54620cfb913e5ce36c25',
        )
        expect(security).not.toMatch(/aquasecurity\/trivy-action@v/)
    })

    it('makes auto-tag depend on the real actor and serializes concurrent runs', () => {
        const autoTag = read('.github/workflows/auto-tag.yml')

        expect(autoTag).toContain("github.actor == 'dependabot[bot]'")
        expect(autoTag).not.toContain('head_commit.author.name')
        expect(autoTag).toMatch(/^concurrency:/m)
    })

    it('runs go vet and frontend ESLint/Prettier in CI', () => {
        const testWorkflow = read('.github/workflows/test.yml')
        const reusable = read('.github/workflows/_reusable-tests.yml')
        const pkg = JSON.parse(read('package.json')) as {
            scripts?: Record<string, string>
            devDependencies?: Record<string, string>
        }

        expect(testWorkflow).toMatch(/push:\s*\n\s*branches:\s*\[\s*main\s*\]/)
        expect(testWorkflow).toMatch(/pull_request:/)
        expect(reusable).toMatch(/go vet \.\/\.\.\./)
        expect(reusable).toContain('npm run lint')
        expect(reusable).toContain('npm run format:check')

        expect(pkg.scripts?.lint).toBeTruthy()
        expect(pkg.scripts?.['format:check']).toBeTruthy()
        expect(pkg.devDependencies?.eslint).toBeTruthy()
        expect(pkg.devDependencies?.prettier).toBeTruthy()
        expect(
            [
                'eslint.config.js',
                'eslint.config.mjs',
                'eslint.config.cjs',
                'eslint.config.ts',
            ].some((file) => existsSync(resolve(root, file))),
        ).toBe(true)
        expect(
            [
                '.prettierrc',
                '.prettierrc.json',
                '.prettierrc.cjs',
                'prettier.config.js',
                'prettier.config.cjs',
                'prettier.config.mjs',
            ].some((file) => existsSync(resolve(root, file))),
        ).toBe(true)
    })

    it('verifies production deploys and rolls back image and env safely', () => {
        const deploy = read('.github/workflows/deploy.yml')

        expect(deploy).toContain('--wait')
        expect(deploy).toContain('Wait and Smoke Test Production')
        expect(deploy).toContain('.env.prev')
        expect(deploy).not.toContain('/tmp/nikitaredko-prev-image')
        expect(deploy).not.toContain('assembleDebug')
        expect(deploy).not.toContain('app-debug.apk')
    })

    it('sets real package metadata and drops the deprecated dompurify stub', () => {
        const pkg = JSON.parse(read('package.json')) as {
            name?: string
            version?: string
            devDependencies?: Record<string, string>
        }
        const lock = JSON.parse(read('package-lock.json')) as {
            name?: string
            version?: string
            packages?: Record<string, { name?: string; version?: string }>
        }

        expect(pkg.name).toBe('nikitaredko-site')
        expect(pkg.version).not.toBe('0.0.0')
        expect(pkg.devDependencies?.['@types/dompurify']).toBeUndefined()

        expect(lock.name).toBe('nikitaredko-site')
        expect(lock.version).not.toBe('0.0.0')
        expect(lock.packages?.['']?.name).toBe('nikitaredko-site')
        expect(lock.packages?.['']?.version).not.toBe('0.0.0')
        expect(lock.packages?.['node_modules/@types/dompurify']).toBeUndefined()
    })

    it('imports highlight.js core with explicit language registration', () => {
        const renderer = read('src/utils/markdownRenderer.ts')

        expect(renderer).toContain('highlight.js/lib/core')
        expect(renderer).not.toMatch(/from\s+['"]highlight\.js['"]/)
        expect(renderer).toContain('registerLanguage')
    })

    it('does not keep dead debug styles after the closing html tag', () => {
        const html = read('index.html')

        expect(html).not.toContain('<style scoped>')
        expect(html.trimEnd().endsWith('</html>')).toBe(true)
    })
})
