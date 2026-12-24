export function safeExternalUrl(raw: string | null | undefined): string | undefined {
    if (!raw) return undefined
    const trimmed = raw.trim()
    return /^https?:\/\//i.test(trimmed) ? trimmed : undefined
}
