/**
 * 命令面板（⌘K）的条目类型。
 *
 * 单独放一个模块而不是写在 SFC 里：AppLayout 要在脚本里构造条目数组，
 * 从 .vue 里 import 类型对构建 / 编辑器都不稳定。
 */
export interface CommandItem {
  /** 唯一 id（同时用作列表项的 DOM id）。 */
  id: string
  /** 主文案。 */
  label: string
  /** 分组标题。 */
  group: string
  /** AppIcon 图标名。 */
  icon?: string
  /** 额外的搜索关键词（路由名、别名等）。 */
  keywords?: string
  /** 右侧的快捷键 / 状态提示。 */
  hint?: string
  /** 选中后执行的动作。 */
  run: () => void
}
