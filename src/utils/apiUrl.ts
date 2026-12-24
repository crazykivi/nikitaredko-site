export function resolveApiUrl(path: string): string {
    if (!path.startsWith('/api/')) return path
    const base = import.meta.env.VITE_API_URL
    if (!base) return path
    return `${base.replace(/\/+$/, '')}${path}`
}
