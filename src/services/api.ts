import { startLoading, stopLoading } from '../utils/loading'
const API_BASE = import.meta.env.VITE_API_URL ? `${import.meta.env.VITE_API_URL}/api` : '/api'

export function cleanCollectionName(name: string): string {
  return name.replace(/^collection\s+/i, '').trim()
}

export interface Article {
  id: string
  title: string
  excerpt: string
  content?: string
  createdAt: string
  updatedAt?: string
  publishedAt: string
  readTime: number
  tags: string[]
  collectionId: string
  collectionName: string
  isDraft: boolean
  children?: Article[]
  level?: number
}

export interface Collection {
  id: string
  name: string
  color: string | null
  icon: string | null
}

export interface CollectionWithArticles {
  id: string
  name: string
  color: string | null
  icon: string | null
  articles: Article[]
  articleCount: number
}

export interface FeedResponse {
  articles: Article[]
  total: number
  page: number
  limit: number
}

export interface UsesItem {
  name: string
  description: string
  url?: string
}

export interface UsesCategory {
  id: string
  title: string
  description: string
  items: UsesItem[]
}

export interface UsesResponse {
  categories: UsesCategory[]
  lastUpdated: string
}

export interface CareerStage {
  period: string
  role: string
  company: string
  description: string
  highlights: string[]
  current: boolean
  type: string
}

export interface StackItem {
  name: string
  description: string
  url?: string
}

export interface StackGroup {
  id: string
  title: string
  description: string
  items: StackItem[]
}

export interface AboutFact {
  value: string
  label: string
}

export interface AboutResponse {
  intro: string
  facts: AboutFact[]
  career: CareerStage[]
  stack: StackGroup[]
  lastUpdated: string
}

export const API_TIMEOUT_MS = 15000

async function request<T>(endpoint: string, signal?: AbortSignal): Promise<T> {
  startLoading()
  // Ограничиваем висющие запросы: без таймаута loading-bar может висеть
  // бесконечно при зависшем прокси/сети. Сигнал вызывающего проксируется
  // через внутренний контроллер, чтобы отмена вызывающей стороны работала.
  const controller = new AbortController()
  let timedOut = false
  const timer = setTimeout(() => {
    timedOut = true
    controller.abort()
  }, API_TIMEOUT_MS)

  const forwardAbort = () => controller.abort()
  if (signal) {
    if (signal.aborted) {
      controller.abort()
    } else {
      signal.addEventListener('abort', forwardAbort, { once: true })
    }
  }

  try {
    const response = await fetch(`${API_BASE}${endpoint}`, { signal: controller.signal })
    if (!response.ok) {
      throw new Error(`API error: ${response.status}`)
    }
    return await response.json()
  } catch (err) {
    // Таймаут бросает AbortError; вызывающие стороны (например,
    // useArticleLoader) молча глотают AbortError — даём понятную ошибку.
    if (timedOut) {
      throw new Error(`Request timed out after ${API_TIMEOUT_MS}ms`, { cause: err })
    }
    throw err
  } finally {
    clearTimeout(timer)
    signal?.removeEventListener('abort', forwardAbort)
    stopLoading()
  }
}
export async function getCollections(signal?: AbortSignal): Promise<Collection[]> {
  return request<Collection[]>('/collections', signal)
}

export async function getArticles(signal?: AbortSignal): Promise<Article[]> {
  return request<Article[]>('/articles', signal)
}

export async function getArticlesStructured(signal?: AbortSignal): Promise<CollectionWithArticles[]> {
  return request<CollectionWithArticles[]>('/articles/structured', signal)
}

export async function getArticle(id: string, signal?: AbortSignal): Promise<Article> {
  return request<Article>(`/articles/${id}`, signal)
}

export async function searchArticles(query: string, signal?: AbortSignal): Promise<Article[]> {
  if (!query.trim()) return []
  return request<Article[]>(`/articles/search?q=${encodeURIComponent(query)}`, signal)
}

export async function getUses(signal?: AbortSignal): Promise<UsesResponse> {
  return request<UsesResponse>('/uses', signal)
}

export async function getAbout(signal?: AbortSignal): Promise<AboutResponse> {
  return request<AboutResponse>('/about', signal)
}

export async function getArticlesFeed(
  page: number,
  limit: number,
  collectionId?: string,
  signal?: AbortSignal,
): Promise<FeedResponse> {
  let url = `/articles/feed?page=${page}&limit=${limit}`
  if (collectionId) {
    url += `&collection=${collectionId}`
  }
  return request<FeedResponse>(url, signal)
}
