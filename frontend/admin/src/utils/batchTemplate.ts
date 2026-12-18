export interface BatchTemplateVariable {
  name: string
  valuesRaw: string
}

export interface BatchNumConfig {
  start: number
  step: number
  padWidth: number
}

/**
 * 解析变量值列表：优先按换行拆分；若仅有一行且包含中英文逗号且目标商品数 > 1，则按逗号拆分。
 */
export const parseBatchVariableValues = (raw: string, expectedCount: number): string[] => {
  const normalized = raw.replace(/\r\n/g, '\n')
  if (!normalized.trim()) return []

  const lines = normalized.split('\n')
  while (lines.length > 0 && lines[lines.length - 1] === '') {
    lines.pop()
  }

  if (lines.length === 1 && expectedCount > 1 && /[,，]/.test(lines[0] ?? '')) {
    return (lines[0] ?? '')
      .split(/[,，]/)
      .map((item) => item.trim())
  }

  return lines.map((item) => item.trim())
}

/**
 * 按顺序格式化序号变量 {num}。
 */
export const formatBatchSequenceNumber = (index: number, config: BatchNumConfig): string => {
  const start = Number.isFinite(config.start) ? Math.trunc(config.start) : 1
  const step = Number.isFinite(config.step) ? Math.trunc(config.step) : 1
  const padWidth = Number.isFinite(config.padWidth) ? Math.max(0, Math.trunc(config.padWidth)) : 0
  const value = start + index * step
  if (padWidth > 0 && value >= 0) {
    return String(value).padStart(padWidth, '0')
  }
  return String(value)
}

/**
 * 渲染模板字符串，替换 {varName} 占位符。
 */
export const renderBatchTemplate = (template: string, variables: Record<string, string>): string => {
  if (!template) return ''
  return template.replace(/\{([a-zA-Z0-9_]+)\}/g, (full, key: string) => {
    if (Object.prototype.hasOwnProperty.call(variables, key)) {
      return variables[key] ?? ''
    }
    return full
  })
}
