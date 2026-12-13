import { expect, test } from '@playwright/test'
import { mockApi, seedGuest, seedSession } from './auth-helpers'

/** Discord-style polish: 404, first-run setup, shared empty state, public nav i18n. */

test.describe('ui polish', () => {
  test('404 page is the illustrated one and leads back to the console', async ({ page }) => {
    await seedGuest(page, { theme: 'dark' })
    await mockApi(page)
    await page.goto('/definitely-not-a-page')
    const nf = page.getByTestId('not-found')
    await expect(nf.getByRole('heading', { name: '404' })).toBeVisible()
    await expect(nf.getByRole('button', { name: /back home/i })).toBeVisible()
    await expect(page.locator('.auth-ill')).toBeAttached() // illustrated backdrop, not antd's Result artwork
    await expect(page.locator('.ant-result')).toHaveCount(0)
  })

  test('first-run setup uses the shared auth layout with brand and both actions', async ({ page }) => {
    await seedSession(page)
    await mockApi(page)
    await page.goto('/setup')
    const setup = page.getByTestId('setup-page')
    await expect(setup).toBeVisible()
    await expect(page.locator('.auth-topbar')).toBeVisible()
    await expect(setup.getByRole('button', { name: /api key/i })).toBeVisible()
    await expect(setup.getByRole('button', { name: /console/i })).toBeVisible()
    await setup.getByRole('button', { name: /console/i }).click()
    await expect(page).toHaveURL(/\/dashboard$/)
  })

  test('empty tables and charts use the shared empty state', async ({ page }) => {
    await seedSession(page)
    await mockApi(page)
    await page.goto('/dashboard')
    await expect(page.locator('.dc-empty-state').first()).toBeVisible()
    await expect(page.locator('.dc-empty-state svg').first()).toBeVisible()
  })

  test('console rail shows the brand logo, not the old text tile', async ({ page }) => {
    await seedSession(page)
    await mockApi(page)
    await page.goto('/dashboard')
    await expect(page.locator('.dc-rail__guild.is-home svg')).toBeVisible()
    await expect(page.locator('.dc-rail__guild.is-home')).not.toContainText('AG')
  })

  test('public pages are translated (no hard-coded zh/en mix)', async ({ page }) => {
    await seedGuest(page, { theme: 'dark' })
    await mockApi(page)
    await page.goto('/pricing')
    const nav = page.locator('.public-nav')
    await expect(nav).toContainText('Pricing')
    await expect(nav).toContainText('Docs')
    await expect(nav).toContainText('Top-up')
    await expect(page.locator('.public-footer')).toContainText('self-hosted')
    await expect(page.locator('.public-actions')).toContainText('Sign in')
  })
})
