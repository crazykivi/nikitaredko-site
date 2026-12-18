import { describe, it, expect } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount } from '@vue/test-utils'
import ArticleTreeItem from '../ArticleTreeItem.vue'
import type { Article } from '../../services/api'

const RouterLinkStub = defineComponent({
    props: { to: { type: [String, Object], required: false } },
    setup(props, { slots }) {
        return () =>
            h(
                'a',
                {
                    href: typeof props.to === 'string' ? props.to : (props.to as any)?.path,
                },
                slots.default?.(),
            )
    },
})

function makeArticle(id: string, overrides: Partial<Article> = {}): Article {
    return {
        id,
        title: `Title ${id}`,
        excerpt: '',
        createdAt: '2025-01-01',
        publishedAt: '2025-01-01',
        readTime: 1,
        tags: [],
        collectionId: 'c1',
        collectionName: 'Blog',
        isDraft: false,
        ...overrides,
    }
}

const grandchild = makeArticle('grandchild')
const child1 = makeArticle('child1', { children: [grandchild], level: 1 })
const child2 = makeArticle('child2', { level: 1 })
const root = makeArticle('root', { children: [child1, child2] })

function mountTree(article: Article, expanded: string[] = []) {
    return mount(ArticleTreeItem, {
        props: { article, expandedArticles: new Set(expanded) },
        global: { stubs: { RouterLink: RouterLinkStub } },
    })
}

describe('ArticleTreeItem', () => {
    it('renders link to article', () => {
        const wrapper = mountTree(child2)
        expect(wrapper.find('a').attributes('href')).toBe('/articles/child2')
        expect(wrapper.text()).toContain('Title child2')
    })

    it('renders leaf without toggle button and without badge', () => {
        const wrapper = mountTree(child2)
        expect(wrapper.find('button').exists()).toBe(false)
        expect(wrapper.text()).not.toContain('+')
    })

    it('renders toggle button and total children badge when collapsed', () => {
        const wrapper = mountTree(root)
        expect(wrapper.find('button').exists()).toBe(true)
        expect(wrapper.text()).toContain('+3')
        expect(wrapper.text()).not.toContain('child1')
        expect(wrapper.text()).not.toContain('child2')
    })

    it('emits toggle with article id on button click', async () => {
        const wrapper = mountTree(root)
        await wrapper.find('button').trigger('click')
        expect(wrapper.emitted('toggle')).toEqual([['root']])
    })

    it('renders direct children when expanded', () => {
        const wrapper = mountTree(root, ['root'])
        expect(wrapper.text()).toContain('Title child1')
        expect(wrapper.text()).toContain('Title child2')
        expect(wrapper.text()).not.toContain('Title grandchild')
        expect(wrapper.text()).not.toContain('+3')
    })

    it('renders grandchildren when child is expanded and propagates toggle', async () => {
        const wrapper = mountTree(root, ['root', 'child1'])
        expect(wrapper.text()).toContain('Title grandchild')

        const buttons = wrapper.findAll('button')
        expect(buttons.length).toBe(2)
        await buttons[1].trigger('click')
        expect(wrapper.emitted('toggle')).toEqual([['child1']])
    })

    it('applies padding based on level', () => {
        const wrapper = mountTree(child2)
        expect(wrapper.find('a').attributes('style')).toContain('padding-left: 16px')
    })
})
