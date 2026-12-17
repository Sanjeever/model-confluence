// @vitest-environment jsdom
import { act, cleanup, renderHook } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { ThemeProvider, useTheme } from './use-theme'

afterEach(() => {
  cleanup()
  localStorage.clear()
  delete document.documentElement.dataset.theme
  vi.unstubAllGlobals()
})

it('follows the system until explicitly overridden and restores the choice', () => {
  const media = Object.assign(new EventTarget(), { matches: false })
  vi.stubGlobal('matchMedia', () => media)
  const render = () => renderHook(useTheme, { wrapper: ThemeProvider })
  const { result, unmount } = render()
  const root = document.documentElement
  expect(result.current.mode).toBe('system')
  expect(root.dataset.theme).toBe('light')
  act(() => {
    media.matches = true
    media.dispatchEvent(new Event('change'))
  })
  expect(root.dataset.theme).toBe('dark')
  act(() => result.current.setMode('light'))
  expect(root.dataset.theme).toBe('light')
  unmount()
  const restored = render()
  expect(restored.result.current.mode).toBe('light')
  act(() => restored.result.current.setMode('system'))
  expect(root.dataset.theme).toBe('dark')
})
