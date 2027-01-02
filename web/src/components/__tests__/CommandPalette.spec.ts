import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import CommandPalette from '@/components/CommandPalette.vue'
import type { CommandItem } from '@/components/commandPalette'

/**
 * 命令面板：过滤、键盘导航、选中与关闭。
 *
 * 焦点始终留在输入框上（combobox 模式），所以这里全部用「往输入框派发按键」来驱动，
 * 和真实用户一致。
 */

const ITEMS: CommandItem[] = [
  { id: 'nav-dashboard', label: '概览', group: '总览', icon: 'dashboard', run: vi.fn() },
  { id: 'nav-logs', label: '日志', group: '运行', icon: 'list', keywords: 'logs', run: vi.fn() },
  { id: 'nav-audit', label: '审计日志', group: '安全', icon: 'list', run: vi.fn() },
  { id: 'action-refresh', label: '刷新运行状态', group: '动作', icon: 'refresh', run: vi.fn() },
]

function mountPalette(open = true) {
  return mount(CommandPalette, {
    props: { open, items: ITEMS },
    attachTo: document.body,
  })
}

function input() {
  return document.querySelector<HTMLInputElement>('input[aria-label="搜索命令"]')
}

function options() {
  return [...document.querySelectorAll<HTMLElement>('[role="option"]')]
}

function type(value: string) {
  const el = input()
  if (!el) throw new Error('输入框不存在')
  el.value = value
  el.dispatchEvent(new Event('input', { bubbles: true }))
}

function press(key: string) {
  input()?.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true }))
}

// 面板 Teleport 到 body：失败中断的用例会留下节点，这里统一清场。
afterEach(() => {
  document.body.innerHTML = ''
})

describe('CommandPalette', () => {
  it('关闭时什么都不渲染', () => {
    const wrapper = mountPalette(false)
    expect(document.querySelector('[aria-label="命令面板"]')).toBeNull()
    wrapper.unmount()
  })

  it('打开时按分组列出全部条目，第一项高亮并关联 aria-activedescendant', async () => {
    const wrapper = mountPalette()
    await wrapper.vm.$nextTick()
    expect(options()).toHaveLength(ITEMS.length)
    expect(document.body.textContent).toContain('总览')
    expect(document.body.textContent).toContain('动作')
    const first = options()[0]
    expect(first?.getAttribute('aria-selected')).toBe('true')
    expect(input()?.getAttribute('aria-activedescendant')).toBe(first?.id)
    wrapper.unmount()
  })

  it('输入即过滤（匹配文案与关键词），高亮回到第一项', async () => {
    const wrapper = mountPalette()
    await wrapper.vm.$nextTick()
    type('logs')
    await wrapper.vm.$nextTick()
    expect(options().map((option) => option.textContent?.trim())).toEqual(['日志'])
    expect(options()[0]?.getAttribute('aria-selected')).toBe('true')

    type('不存在的命令')
    await wrapper.vm.$nextTick()
    expect(options()).toHaveLength(0)
    expect(document.body.textContent).toContain('没有匹配的命令')
    wrapper.unmount()
  })

  it('↑ / ↓ 在结果里循环移动，Enter 执行高亮项并关闭', async () => {
    const wrapper = mountPalette()
    await wrapper.vm.$nextTick()
    press('ArrowDown')
    await wrapper.vm.$nextTick()
    expect(options()[1]?.getAttribute('aria-selected')).toBe('true')
    press('ArrowUp')
    press('ArrowUp')
    await wrapper.vm.$nextTick()
    // 从第一项往上回绕到最后一项
    expect(options()[ITEMS.length - 1]?.getAttribute('aria-selected')).toBe('true')

    press('Enter')
    await wrapper.vm.$nextTick()
    expect(wrapper.emitted('select')?.[0]?.[0]).toMatchObject({ id: 'action-refresh' })
    expect(wrapper.emitted('close')).toHaveLength(1)
    wrapper.unmount()
  })

  it('点击条目执行并关闭；Esc 只关闭', async () => {
    const wrapper = mountPalette()
    await wrapper.vm.$nextTick()
    options()[2]?.click()
    await wrapper.vm.$nextTick()
    expect(wrapper.emitted('select')?.[0]?.[0]).toMatchObject({ id: 'nav-audit' })
    expect(wrapper.emitted('close')).toHaveLength(1)

    press('Escape')
    await wrapper.vm.$nextTick()
    expect(wrapper.emitted('select')).toHaveLength(1)
    expect(wrapper.emitted('close')).toHaveLength(2)
    wrapper.unmount()
  })

  it('重新打开时清空上一次的关键字', async () => {
    const wrapper = mountPalette()
    await wrapper.vm.$nextTick()
    type('日志')
    await wrapper.vm.$nextTick()
    expect(options()).toHaveLength(2)

    await wrapper.setProps({ open: false })
    await wrapper.setProps({ open: true })
    await wrapper.vm.$nextTick()
    expect(input()?.value).toBe('')
    expect(options()).toHaveLength(ITEMS.length)
    wrapper.unmount()
  })
})
