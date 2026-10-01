import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectControlRow, expectDividerGaps, expectHeaderRow, expectNoWrappedText } from './helpers/dialog-header-row'

// The code signing card spans both columns of the version tab on wide screens; the version table
// keeps its rows on the head's columns with the hand-in action added; both new form dialogs follow
// the dialog header row conventions.

const LINE_FP = 'f28185437358790ea9fbed2b74060ac5'

const version = (overrides: Record<string, unknown>) => ({
  version_id: 'vr-8kQm-2xTz', app_id: 'e2e-app', version_number: '1.2.0', version_code: 120, public_key: 'hlmv1:key',
  status: 'active', platform: 'windows', title: '新增图层分组', notes: '', download_url: '', digest: '', size_bytes: 0,
  min_version_code: 0, code_sign_fp: LINE_FP, created_at: '2026-09-26T08:00:00Z',
  ...overrides,
})

async function setup(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const map: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }],
      '/api/v1/apps/e2e-app': { app_id: 'e2e-app', name: 'E2E App', login_mode: 'account,card', billing_mode: 'time' },
      '/api/v1/apps/e2e-app/versions': {
        code_sign_fp: LINE_FP,
        items: [
          version({ version_id: 'vr-4Rt7-LmNp', version_number: '1.3.0', version_code: 130, download_url: 'https://cdn.example.com/huitu-1.3.0.exe', size_bytes: 52428800 }),
          version({}),
          version({ version_id: 'vr-3Nd8-FgTq', version_number: '1.0.0', version_code: 100, status: 'revoked' }),
        ],
      },
    }
    await route.fulfill({ json: map[path] ?? {} })
  })
  await page.setViewportSize({ width: 1600, height: 1000 })
  await page.goto('/apps/info?id=e2e-app&tab=versions')
  await page.getByTestId('app-version-row').first().waitFor()
}

async function edges(locator: Locator) {
  return locator.evaluate(element => {
    const r = element.getBoundingClientRect()
    return { left: Math.round(r.left), right: Math.round(r.right) }
  })
}

test('the code signing card spans both columns and the table keeps its columns', async ({ page }) => {
  await setup(page)
  const [card, publish, list] = await Promise.all([
    edges(page.getByTestId('app-code-sign-card')),
    edges(page.getByTestId('app-version-publish-card')),
    edges(page.getByTestId('app-version-list-card')),
  ])
  expect(card.left).toBe(publish.left)
  expect(card.right).toBe(list.right)
  const [button, listBox] = await Promise.all([edges(page.getByTestId('app-code-sign-edit')), edges(page.getByTestId('app-version-list-box'))])
  expect(button.right).toBe(listBox.right)

  await expect(page.getByTestId('app-version-list')).toHaveAttribute('data-layout', 'table')
  const columns = (row: Locator) => row.evaluate(element => Array.from(element.children).map(cell => Math.round(cell.getBoundingClientRect().left)))
  const head = await columns(page.getByTestId('app-version-list-head'))
  for (const row of await page.getByTestId('app-version-row').all()) {
    expect(await columns(row)).toEqual(head)
    const overflow = await row.evaluate(element => {
      const actions = element.lastElementChild as HTMLElement
      return actions.scrollWidth - actions.clientWidth
    })
    expect(overflow).toBeLessThanOrEqual(0)
  }
  await expect(page.getByTestId('app-version-row').nth(0).getByTestId('app-version-push')).toHaveText('可推送')
  await expect(page.getByTestId('app-version-row').nth(1).getByTestId('app-version-push')).toHaveText('未交清单')
})

test('the key dialog follows the form dialog conventions', async ({ page }) => {
  await setup(page)
  await page.getByTestId('app-code-sign-edit').click()
  const dialog = page.getByTestId('code-sign-key-dialog')
  await expectHeaderRow(dialog, 'code-sign-key', { bodyEdge: page.getByTestId('code-sign-key-input') })
  await expect(page.getByTestId('code-sign-key-input')).toBeFocused()
  await expectControlRow([page.getByTestId('code-sign-key-input')], 32)
  await expectControlRow([page.getByTestId('code-sign-key-confirm')], 32)
  await expectDividerGaps(page.getByTestId('code-sign-key-header'), page.getByTestId('code-sign-key-body'), page.getByTestId('code-sign-key-submit'))
  await expectNoWrappedText(dialog)
})

test('the manifest dialog follows the form dialog conventions', async ({ page }) => {
  await setup(page)
  await page.getByTestId('app-version-row').nth(1).getByTestId('app-version-manifest').click()
  const dialog = page.getByTestId('version-manifest-dialog')
  await expectHeaderRow(dialog, 'version-manifest', { bodyEdge: page.getByTestId('version-manifest-command') })
  await expect(page.getByTestId('version-manifest-file-pick')).toBeFocused()
  await expectControlRow([page.getByTestId('version-manifest-file-pick'), page.getByTestId('version-manifest-sig-pick')], 32)
  await expectDividerGaps(page.getByTestId('version-manifest-header'), page.getByTestId('version-manifest-body'), page.getByTestId('version-manifest-submit'))
  await expect(page.getByTestId('version-manifest-command')).toContainText('-version vr-8kQm-2xTz -number 1.2.0 -code 120 -platform windows')
})
