/******************************************************************************
 *  File: frontend/e2e/product-unlimited-points-entitlement.spec.ts
 *  Description: Frontend module for product-unlimited-points-entitlement spec, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-08
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { expect, test, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { collectBrowserFailures, expectNoBrowserFailures } from './helpers/visual-fixtures'

async function mockProductEntitlementApi(
  page: Page,
  createdPayload: { value?: unknown },
  products: unknown[] = [],
) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const request = route.request()
    const path = new URL(request.url()).pathname

    if (path === '/api/install/status') {
      await route.fulfill({ json: { installed: true } })
      return
    }
    if (path === '/api/v1/apps') {
      await route.fulfill({ json: [{ app_id: 'app-entitlement', name: 'Entitlement App', status: 'active' }] })
      return
    }
    if (path === '/api/v1/apps/app-entitlement') {
      await route.fulfill({ json: { app_id: 'app-entitlement', market_enabled: true, status: 'active' } })
      return
    }
    if (path === '/api/v1/market/products') {
      if (request.method() === 'POST') {
        createdPayload.value = request.postDataJSON()
        await route.fulfill({
          json: {
            id: 'product-supreme',
            app_id: 'app-entitlement',
            ...createdPayload.value as object,
            status: 'active',
            created_at: '2026-08-08T00:00:00Z',
            updated_at: '2026-08-08T00:00:00Z',
          },
        })
        return
      }
      await route.fulfill({ json: { items: products } })
      return
    }
    if (path === '/api/v1/license/users') {
      await route.fulfill({
        json: {
          items: [{
            user_id: 'user-permanent',
            app_id: 'app-entitlement',
            username: '永久用户',
            status: 'active',
            balance_time: 0,
            balance_points: 0,
            is_permanent: true,
            is_unlimited_points: false,
            vip_level: 0,
            device_id: '',
            register_time: '2026-08-08T00:00:00Z',
            last_login: null,
          }],
          total: 1,
        },
      })
      return
    }

    await route.fulfill({ json: {} })
  })
}

test('aligns the compact product action divider to the filter and manage midpoint', async ({ page }) => {
  await mockProductEntitlementApi(page, {}, [{
    id: 'product-alignment',
    app_id: 'app-entitlement',
    name: '竖屏对齐商品',
    type: 'time',
    price: 29.9,
    original_price: 39.9,
    time_value: 43200,
    points_value: 0,
    stock: 10,
    sold: 2,
    max_quantity_per_order: 1,
    status: 'active',
    description: '验证操作列分隔线',
    sort_order: 1,
    created_at: '2026-08-10T00:00:00Z',
    updated_at: '2026-08-10T00:00:00Z',
  }])
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/market/products')

  const row = page.getByTestId('product-desktop-row')
  await expect(row).toBeVisible()
  await page.setViewportSize({ width: 1010, height: 570 })
  const [filtersBox, manageBox, rowBox, columns, actionsBox] = await Promise.all([
    page.getByTestId('list-search-filters').boundingBox(),
    page.getByTestId('product-desktop-manage-button').boundingBox(),
    row.boundingBox(),
    row.evaluate(element => getComputedStyle(element).gridTemplateColumns.split(' ').map(parseFloat)),
    row.getByTestId('product-desktop-actions').boundingBox(),
  ])
  expect(filtersBox).not.toBeNull()
  expect(manageBox).not.toBeNull()
  expect(rowBox).not.toBeNull()
  expect(actionsBox).not.toBeNull()
  expect(columns).toHaveLength(7)

  const expectedActionDivider = (filtersBox!.x + filtersBox!.width + manageBox!.x) / 2
  const actualActionDivider = rowBox!.x + columns.slice(0, 6).reduce((sum, width) => sum + width, 0)
  expect(actualActionDivider).toBeCloseTo(expectedActionDivider, 0)
  expect(actionsBox!.x).toBeCloseTo(expectedActionDivider, 0)
})

test('creates the supreme points product as an unlimited entitlement', async ({ page }) => {
  const createdPayload: { value?: unknown } = {}
  await mockProductEntitlementApi(page, createdPayload)
  const failures = collectBrowserFailures(page)
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/market/products')

  await page.getByTestId('product-desktop-add-button').click()
  const dialog = page.getByTestId('market-product-edit-dialog')
  await expect(dialog).toBeVisible()

  await dialog.getByTestId('market-product-type-points').click()
  await dialog.locator('#market-product-points-preset-trigger').click()
  await page.getByRole('option', { name: '无上', exact: true }).click()
  await expect(dialog.locator('#market-product-points-only-value')).toHaveValue('∞')
  await expect(dialog.locator('#market-product-points-only-value')).toBeDisabled()

  await dialog.locator('#market-product-name').fill('无上点数权益')
  await dialog.getByRole('button', { name: '保存', exact: true }).click()

  await expect.poll(() => createdPayload.value).toEqual(expect.objectContaining({
    name: '无上点数权益',
    type: 'points',
    is_permanent: false,
    is_unlimited_points: true,
    time_value: 0,
    points_value: 0,
  }))
  await expect(page.getByTestId('product-desktop-row')).toContainText('无上')
  expectNoBrowserFailures(failures)
})

test('renders the permanent time preset as an infinity value', async ({ page }) => {
  await mockProductEntitlementApi(page, {})
  const failures = collectBrowserFailures(page)
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/market/products')

  await page.getByTestId('product-desktop-add-button').click()
  const dialog = page.getByTestId('market-product-edit-dialog')
  await expect(dialog).toBeVisible()

  await dialog.locator('#market-product-time-preset-trigger').click()
  await page.getByRole('option', { name: '永久', exact: true }).click()
  await expect(dialog.getByText('永久权益', { exact: true })).toBeVisible()
  await expect(dialog.locator('#market-product-time-only-value')).toHaveValue('∞')
  await expect(dialog.locator('#market-product-time-only-value')).toBeDisabled()
  expectNoBrowserFailures(failures)
})

test('shows a permanent entitlement on the desktop user list', async ({ page }) => {
  await mockProductEntitlementApi(page, {})
  const failures = collectBrowserFailures(page)
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/license/users')

  const row = page.getByTestId('license-user-row')
  await expect(row).toBeVisible()
  await expect(row.getByTestId('user-desktop-benefits')).toContainText('永久')
  expectNoBrowserFailures(failures)
})
