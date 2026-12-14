import { beforeEach, describe, expect, it } from 'vitest'
import { applySiteTheme, DEFAULT_SITE_THEME, setColorModePreference, setThemePreset } from '../useSiteTheme'
import { useThemeChartColors } from '../useThemeChartColors'
import { paletteHex } from '@/theme/palettes'

describe('canvas theme colors', () => {
  beforeEach(() => {
    localStorage.clear()
    setThemePreset(null)
    applySiteTheme(DEFAULT_SITE_THEME, { colorMode: true })
  })
  it('preserves the custom series order until a visitor changes the theme', () => {
    setColorModePreference('light')
    expect(useThemeChartColors().value.series).toEqual([
      '#3b82f6', '#10b981', '#f59e0b', '#ef4444', '#8b5cf6', '#ec4899',
      '#356df3', '#f97316', '#6366f1', '#84cc16', '#06b6d4', '#a855f7',
    ])
  })
  it('updates existing charts when the visitor changes palette and mode', () => {
    const colors = useThemeChartColors()
    setThemePreset('orange')
    setColorModePreference('light')
    expect(colors.value.primary).toBe('#f97316')
    setColorModePreference('dark')
    expect(colors.value.primary).toBe('#fb923c')
    expect(colors.value.text).toBe(paletteHex('stone', 300))
    expect(new Set(colors.value.series).size).toBe(colors.value.series.length)
  })
})
