import { expect, type Page } from '@playwright/test'

// Each run uses fresh numbers, so it also works against a database that
// already has data.
export function randomPhone(): string {
  return '09' + String(Math.floor(Math.random() * 1e8)).padStart(8, '0')
}

export const password = 'mật khẩu thử'

export async function shot(page: Page, name: string) {
  if (process.env.E2E_SCREENSHOTS) {
    // Let sheet and button transitions (200 ms) finish first.
    await page.waitForTimeout(400)
    await page.screenshot({ path: `${process.env.E2E_SCREENSHOTS}/${name}.png`, fullPage: true })
  }
}

export async function fill(page: Page, fields: Record<string, string>) {
  for (const [label, value] of Object.entries(fields)) {
    await page.getByLabel(label, { exact: true }).fill(value)
  }
}

/** Fails if anything on the page is wider than the 360 px screen. */
export async function expectNoHorizontalScroll(page: Page) {
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - window.innerWidth,
  )
  expect(overflow).toBeLessThanOrEqual(0)
}

export async function openMenu(page: Page) {
  await page.getByRole('button', { name: 'Menu' }).click()
}

export async function logout(page: Page) {
  await openMenu(page)
  await page.getByRole('button', { name: 'Đăng xuất' }).click()
  await expect(page).toHaveURL(/\/login$/)
}

/** UC-06 through the three-step wizard, from wherever it is open. */
export async function createStore(page: Page, type: string, name: string, color: string) {
  await expect(page.getByText('Bước 1/3')).toBeVisible()
  await page.getByRole('radio', { name: type }).click()
  await page.getByRole('button', { name: 'Tiếp' }).click()
  await fill(page, { 'Tên cửa hàng': name, 'Địa chỉ': '12 Lê Lợi, Huế' })
  await page.getByRole('radio', { name: color }).click()
  return {
    async finish() {
      await page.getByRole('button', { name: 'Tiếp' }).click()
      await expect(page.getByText('Những điều không đổi được sau khi tạo')).toBeVisible()
      await page.getByRole('button', { name: 'Tạo cửa hàng' }).click()
      await expect(page.getByRole('heading', { name })).toBeVisible()
    },
  }
}
