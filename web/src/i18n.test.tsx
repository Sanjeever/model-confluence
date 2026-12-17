// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import i18n, { preferredLanguage, resolveLanguage, setLanguage } from './i18n'
import en from './locales/en.json'
import zhCN from './locales/zh-CN.json'
import LoginPage from './views/LoginPage'
import { APIError } from './api'

it('translates structured errors at display time and preserves upstream text', () => {
  const error = new APIError(400, {
    error_code: 'invalid_parameter',
    error_params: { name: 'page_size' },
    error: 'page_size 参数无效',
  })
  setLanguage('zh-CN')
  expect(error.message).toBe('page_size 参数无效')
  setLanguage('en')
  expect(error.message).toBe('Invalid parameter page_size')
  expect(new APIError(502, { error: 'upstream detail' }).message).toBe(
    'upstream detail',
  )
})

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  localStorage.clear()
})

it('matches nonempty translations, named arguments and links', () => {
  const markers = (value: string) =>
    (value.match(/{{\w+}}|<\/?\w+>/g) ?? []).sort()
  expect(Object.keys(zhCN).sort()).toEqual(Object.keys(en).sort())
  for (const key of Object.keys(en) as (keyof typeof en)[]) {
    expect(en[key].trim(), key).not.toBe('')
    expect(zhCN[key].trim(), key).not.toBe('')
    expect(markers(en[key]), key).toEqual(markers(zhCN[key]))
  }
})

it('tracks system changes unless a language is selected', () => {
  const language = vi
    .spyOn(navigator, 'language', 'get')
    .mockReturnValue('zh-Hans')
  setLanguage('system')
  expect(i18n.language).toBe('zh-CN')
  language.mockReturnValue('fr-FR')
  window.dispatchEvent(new Event('languagechange'))
  expect(i18n.language).toBe('en')
  setLanguage('zh-CN')
  window.dispatchEvent(new Event('languagechange'))
  expect(resolveLanguage(preferredLanguage())).toBe('zh-CN')
  expect(document.documentElement.lang).toBe('zh-CN')
  expect(document.title).toBe('模汇')
})

it('switches login labels and active validation without clearing input', async () => {
  setLanguage('en')
  render(
    <QueryClientProvider client={new QueryClient()}>
      <LoginPage onAuthenticated={async () => {}} />
    </QueryClientProvider>,
  )
  fireEvent.click(screen.getByRole('button', { name: 'Sign in' }))
  await screen.findByText('Enter your admin password')
  const select = screen.getByRole('combobox', { name: 'Language' })
  fireEvent.change(select, { target: { value: 'zh-CN' } })
  await screen.findByText('请输入管理员密码')
  fireEvent.change(screen.getByLabelText('管理员密码'), {
    target: { value: 'test input' },
  })
  fireEvent.change(select, { target: { value: 'en' } })
  expect(
    (await screen.findByLabelText<HTMLInputElement>('Admin password')).value,
  ).toBe('test input')
})
