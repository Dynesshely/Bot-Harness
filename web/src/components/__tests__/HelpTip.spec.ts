import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import HelpTip from '@/components/HelpTip.vue'
import NumberField from '@/components/NumberField.vue'
import TextField from '@/components/TextField.vue'
import ToggleField from '@/components/ToggleField.vue'

/**
 * 圆圈问号说明。
 *
 * 「说明性小字」全部收进这个组件：默认不占版面，悬浮 / 聚焦 / 点按才出现。
 * 这里钉住三件容易回归的事：
 *   1. 关闭时正文不在 DOM 里（否则又变成常驻小字）；
 *   2. 鼠标、键盘、触屏三条路径都能开能关；
 *   3. 嵌在 <label> 里时点「?」不会顺带切换开关 / 单选。
 */

function mountTip(props: Record<string, unknown> = {}) {
  return mount(HelpTip, {
    props: { text: '这是说明正文', ...props },
    attachTo: document.body,
  })
}

function triggerOf(wrapper: ReturnType<typeof mountTip>) {
  return wrapper.find('button.help-tip-trigger')
}

function bubble() {
  return document.querySelector('[role="tooltip"]')
}

describe('HelpTip 展示', () => {
  it('没有正文（text 为空且无插槽）时什么都不渲染', () => {
    const wrapper = mountTip({ text: '   ' })
    expect(wrapper.html()).toBe('<!--v-if-->')
    wrapper.unmount()
  })

  it('默认收起：正文不在 DOM 里，触发器有无障碍名称', () => {
    const wrapper = mountTip({ label: '采样温度 说明' })
    expect(bubble()).toBeNull()
    expect(wrapper.text()).not.toContain('这是说明正文')
    const trigger = triggerOf(wrapper)
    expect(trigger.attributes('aria-label')).toBe('采样温度 说明')
    expect(trigger.attributes('aria-expanded')).toBe('false')
    expect(trigger.attributes('aria-describedby')).toBeUndefined()
    wrapper.unmount()
  })

  it('鼠标悬浮显示、移开隐藏', async () => {
    const wrapper = mountTip()
    await wrapper.trigger('mouseenter')
    expect(bubble()?.textContent).toContain('这是说明正文')
    await wrapper.trigger('mouseleave')
    expect(bubble()).toBeNull()
    wrapper.unmount()
  })

  it('键盘聚焦显示、失焦隐藏，并用 aria-describedby 关联气泡', async () => {
    const wrapper = mountTip()
    const trigger = triggerOf(wrapper)
    await trigger.trigger('focus')
    const tip = bubble()
    expect(tip?.textContent).toContain('这是说明正文')
    expect(trigger.attributes('aria-describedby')).toBe(tip?.id)
    await trigger.trigger('blur')
    expect(bubble()).toBeNull()
    wrapper.unmount()
  })

  it('点击切换（触屏 / 键盘），点外部关闭', async () => {
    const wrapper = mountTip()
    const trigger = triggerOf(wrapper)
    await trigger.trigger('click')
    expect(bubble()).not.toBeNull()
    await trigger.trigger('click')
    expect(bubble()).toBeNull()

    await trigger.trigger('click')
    expect(bubble()).not.toBeNull()
    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }))
    await wrapper.vm.$nextTick()
    expect(bubble()).toBeNull()
    wrapper.unmount()
  })

  it('Escape 关闭', async () => {
    const wrapper = mountTip()
    await triggerOf(wrapper).trigger('focus')
    expect(bubble()).not.toBeNull()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await wrapper.vm.$nextTick()
    expect(bubble()).toBeNull()
    wrapper.unmount()
  })

  it('点「?」不触发外层 <label> 的默认行为（不会顺带切换开关 / 单选）', async () => {
    const wrapper = mountTip()
    const event = new MouseEvent('click', { bubbles: true, cancelable: true })
    triggerOf(wrapper).element.dispatchEvent(event)
    expect(event.defaultPrevented).toBe(true)
    wrapper.unmount()
  })

  it('卸载时清掉全局监听，不留悬空气泡', async () => {
    const wrapper = mountTip()
    await triggerOf(wrapper).trigger('focus')
    expect(bubble()).not.toBeNull()
    wrapper.unmount()
    expect(bubble()).toBeNull()
  })
})

describe('字段组件把 hint 渲染成「?」而不是常驻小字', () => {
  it('TextField / NumberField / ToggleField：hint 不出现在正文里，只在聚焦时出现', async () => {
    const text = mount(TextField, { props: { modelValue: '', label: '人设', hint: '一句话描述角色' } })
    const number = mount(NumberField, { props: { modelValue: 1, label: '温度', hint: '0 ~ 2' } })
    const toggle = mount(ToggleField, { props: { modelValue: true, label: '联网', hint: '默认关闭' } })

    for (const wrapper of [text, number, toggle]) {
      expect(wrapper.text()).not.toMatch(/一句话描述角色|0 ~ 2|默认关闭/)
      expect(wrapper.find('.field-hint').exists()).toBe(false)
      const trigger = wrapper.find('button.help-tip-trigger')
      expect(trigger.exists(), wrapper.html()).toBe(true)
      await trigger.trigger('focus')
      expect(bubble()?.textContent).toMatch(/一句话描述角色|0 ~ 2|默认关闭/)
      await trigger.trigger('blur')
    }

    text.unmount()
    number.unmount()
    toggle.unmount()
  })

  it('没有 hint 时不渲染「?」', () => {
    const wrapper = mount(TextField, { props: { modelValue: '', label: '人设' } })
    expect(wrapper.find('button.help-tip-trigger').exists()).toBe(false)
    wrapper.unmount()
  })
})
