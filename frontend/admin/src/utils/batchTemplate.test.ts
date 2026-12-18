import { describe, expect, it } from 'vitest'
import {
  formatBatchSequenceNumber,
  parseBatchVariableValues,
  renderBatchTemplate,
} from './batchTemplate'

describe('batchTemplate', () => {
  it('parses newline-separated values and trims trailing empty line', () => {
    expect(parseBatchVariableValues('美国\n日本\n英国\n', 3)).toEqual(['美国', '日本', '英国'])
  })

  it('splits single-line comma-separated values when expectedCount > 1', () => {
    expect(parseBatchVariableValues('美国, 日本，英国', 3)).toEqual(['美国', '日本', '英国'])
  })

  it('formats sequence numbers with start, step, and padding', () => {
    expect(formatBatchSequenceNumber(0, { start: 1, step: 1, padWidth: 0 })).toBe('1')
    expect(formatBatchSequenceNumber(2, { start: 10, step: 5, padWidth: 0 })).toBe('20')
    expect(formatBatchSequenceNumber(0, { start: 1, step: 1, padWidth: 3 })).toBe('001')
  })

  it('renders template placeholders with built-in and custom variables', () => {
    const out = renderBatchTemplate('+{num} {name} Telegram账号 API接码登录 ({orig_slug})', {
      num: '1',
      name: '美国',
      orig_slug: 'tg-us',
    })
    expect(out).toBe('+{1} 美国 Telegram账号 API接码登录 (tg-us)'.replace('{1}', '1'))
  })

  it('keeps unknown placeholders untouched', () => {
    expect(renderBatchTemplate('hello {unknown}', { name: 'a' })).toBe('hello {unknown}')
  })
})
