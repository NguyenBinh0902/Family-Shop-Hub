import { expect, test } from '@playwright/test'

import { todayInVietnam } from '../src/lib/format/format.js'
import { uuidv7 } from '../src/lib/id.js'

import {
  createStore,
  expectNoHorizontalScroll,
  fill,
  password,
  randomPhone,
  shot,
} from './helpers.js'

/**
 * M5 at 360 px: write the month's rent of 5.000.000 on the 1st, adjust it
 * by −500.000 with a reason, and find the book's expense at 4.500.000
 * with the entry unchanged; a purchase payment shows as a system entry
 * that links to its receipt and cannot be adjusted (UC-26, BR-23, Q4, Q12).
 */
test('M5: rent → adjust −500.000 → cash book', async ({ page }) => {
  await page.goto('/register')
  await fill(page, {
    'Họ tên': 'Chủ Tiệm Sổ',
    'Số điện thoại': randomPhone(),
    'Mật khẩu': password,
    'Tên hộ kinh doanh': 'Hộ Tiệm Sổ',
  })
  await page.getByRole('button', { name: 'Đăng ký' }).click()
  const store = await createStore(page, 'Trà sữa, cà phê', 'Trà Sữa Sổ', 'Xanh lá')
  await fill(page, { 'Tên hộ kinh doanh': 'HKD Sổ', 'Người đứng tên': 'Chủ Tiệm Sổ' })
  await page.getByRole('button', { name: 'Lưu chủ thể' }).click()
  await expect(page.getByRole('radio', { name: 'HKD Sổ' })).toBeVisible()
  await store.finish()
  const tabs = page.getByRole('navigation', { name: 'Chức năng cửa hàng' })
  const storeId = new URL(page.url()).pathname.split('/')[2]
  const first = `${todayInVietnam().slice(0, 8)}01`

  // A receipt paid in cash: its payment is a system entry.
  const product = await page.request.post(`/api/v1/stores/${storeId}/products`, {
    data: {
      name: 'Sữa tươi',
      unit: 'hộp',
      sellPrice: 30000,
      stockTracking: 'QUANTITY',
      isSellable: true,
    },
  })
  const milk = (await product.json()) as { id: string }
  const received = await page.request.post(`/api/v1/stores/${storeId}/purchase-receipts`, {
    data: {
      id: uuidv7(),
      paymentMethod: 'CASH',
      lines: [{ productId: milk.id, quantity: '10', lineTotal: 200000 }],
    },
  })
  expect(received.status()).toBe(201)

  // Q5: the way in from the home page.
  await page.getByRole('link', { name: 'Sổ thu chi' }).click()
  await expect(page.getByRole('heading', { name: 'Sổ thu chi' })).toBeVisible()
  await expect(tabs.getByRole('link', { name: 'Trang chủ' })).toHaveAttribute(
    'aria-current',
    'page',
  )

  // UC-26: rent of 5.000.000 on the 1st.
  await page.getByRole('button', { name: 'Ghi phiếu' }).click()
  const form = page.getByRole('dialog', { name: 'Ghi phiếu thu chi' })
  await expect(form.getByRole('radio', { name: 'Chi' })).toBeChecked()
  await expect(form.getByLabel('Danh mục')).toHaveValue('RENT')
  await form.getByLabel('Số tiền').fill('5000000')
  await form.getByLabel('Ngày').fill(first)
  await form.getByLabel('Ghi chú').fill('Tiền mặt bằng tháng này')
  await expectNoHorizontalScroll(page)
  await shot(page, 'm5-7-write-entry')
  await form.getByRole('button', { name: 'Ghi phiếu chi' }).click()
  await expect(page.getByRole('heading', { name: 'Mặt bằng' })).toBeVisible()
  await expect(page.getByText(/^5\.000\.000\s₫$/)).toBeVisible()

  // Q4: never below zero; −500.000 with a reason.
  await page.getByRole('button', { name: 'Điều chỉnh' }).click()
  const adjust = page.getByRole('dialog', { name: 'Điều chỉnh phiếu' })
  await expect(adjust.getByRole('radio', { name: 'Giảm bớt' })).toBeChecked()
  await adjust.getByLabel('Số tiền chênh lệch').fill('6000000')
  await adjust.getByRole('button', { name: 'Lưu điều chỉnh' }).click()
  await expect(adjust.getByText(/Chỉ giảm được tối đa 5\.000\.000/)).toBeVisible()
  await adjust.getByLabel('Số tiền chênh lệch').fill('500000')
  await adjust.getByRole('button', { name: 'Lưu điều chỉnh' }).click()
  await expect(adjust.getByText('Nhập lý do điều chỉnh')).toBeVisible()
  await adjust.getByLabel('Lý do').fill('Ghi nhầm số tiền')
  await expect(adjust.getByText(/Sau điều chỉnh: 4\.500\.000/)).toBeVisible()
  await shot(page, 'm5-8-adjust')
  await adjust.getByRole('button', { name: 'Lưu điều chỉnh' }).click()
  await expect(adjust).toBeHidden()
  // BR-23: the entry is as written, the adjustment beside it.
  await expect(page.getByText(/^5\.000\.000\s₫$/)).toBeVisible()
  await expect(page.getByRole('link', { name: /Ghi nhầm số tiền/ })).toContainText(/−500\.000/)
  await expect(page.getByText(/Sau điều chỉnh\s*4\.500\.000/)).toBeVisible()
  await expectNoHorizontalScroll(page)
  await shot(page, 'm5-9-adjusted')

  // Q12: this month's book, adjustments counted.
  await tabs.getByRole('link', { name: 'Trang chủ' }).click()
  await page.getByRole('link', { name: 'Sổ thu chi' }).click()
  await expect(page.getByLabel('Từ ngày')).toHaveValue(first)
  await expect(page.getByText(/Tổng chi\s*4\.700\.000/)).toBeVisible()
  await page.getByLabel('Danh mục').selectOption('RENT')
  await expect(page.getByText(/Tổng chi\s*4\.500\.000/)).toBeVisible()
  await expect(page.getByRole('link', { name: /Điều chỉnh · Mặt bằng/ })).toContainText(
    /\+500\.000/,
  )
  await expectNoHorizontalScroll(page)
  await shot(page, 'm5-10-book')

  // A system entry: its receipt, no adjustment.
  await page.getByLabel('Danh mục').selectOption('PURCHASE_PAYMENT')
  await page.getByRole('link', { name: /Trả tiền nhập hàng/ }).click()
  await expect(page.getByText('tự ghi từ chứng từ')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Điều chỉnh' })).toBeHidden()
  await page.getByRole('link', { name: 'Xem phiếu nhập' }).click()
  await expect(page).toHaveURL(/\/receipts\//)
})
