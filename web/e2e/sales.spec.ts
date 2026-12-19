import { expect, test } from '@playwright/test'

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
 * M4 at 360 px: sell two loaves for cash with change, see today's revenue,
 * cancel the order with a reason, and find the stock and revenue back
 * (UC-16, UC-20, UC-21, Q6).
 */
test('M4: sell with change → today → cancel → stock back', async ({ page }) => {
  await page.goto('/register')
  await fill(page, {
    'Họ tên': 'Chủ Tiệm Bán',
    'Số điện thoại': randomPhone(),
    'Mật khẩu': password,
    'Tên hộ kinh doanh': 'Hộ Tiệm Bán',
  })
  await page.getByRole('button', { name: 'Đăng ký' }).click()
  const store = await createStore(page, 'Trà sữa, cà phê', 'Trà Sữa Bán', 'Xanh lá')
  await fill(page, { 'Tên hộ kinh doanh': 'HKD Bán', 'Người đứng tên': 'Chủ Tiệm Bán' })
  await page.getByRole('button', { name: 'Lưu chủ thể' }).click()
  await expect(page.getByRole('radio', { name: 'HKD Bán' })).toBeVisible()
  await store.finish()
  const tabs = page.getByRole('navigation', { name: 'Chức năng cửa hàng' })

  // Bánh mì at 15.000, 10 received.
  await tabs.getByRole('link', { name: 'Sản phẩm' }).click()
  await page.getByRole('link', { name: 'Thêm sản phẩm' }).click()
  await page.getByRole('radio', { name: 'Theo số lượng' }).click()
  await fill(page, { 'Tên sản phẩm': 'Bánh mì', 'Đơn vị tính': 'cái', 'Giá bán': '15000' })
  await page.getByRole('button', { name: 'Thêm sản phẩm' }).click()
  await expect(page.getByRole('link', { name: /Bánh mì/ })).toBeVisible()
  const storeId = new URL(page.url()).pathname.split('/')[2]
  const products = (await (
    await page.request.get(`/api/v1/stores/${storeId}/products`)
  ).json()) as {
    id: string
    name: string
  }[]
  const bread = products.find((p) => p.name === 'Bánh mì')
  expect(bread).toBeDefined()
  const receipt = await page.request.post(`/api/v1/stores/${storeId}/purchase-receipts`, {
    data: {
      id: uuidv7(),
      paymentMethod: 'CASH',
      lines: [{ productId: bread?.id, quantity: '10', lineTotal: 90000 }],
    },
  })
  expect(receipt.status()).toBe(201)

  // UC-16: two taps, cash 50.000, change 20.000.
  await tabs.getByRole('link', { name: 'Bán hàng' }).click()
  const tile = page.getByRole('button', { name: /^Bánh mì/ })
  await expect(tile).toContainText('còn 10')
  await tile.click()
  await tile.click()
  await expect(tile).toContainText('còn 8')
  await expect(page.getByRole('button', { name: 'Xem giỏ hàng' })).toContainText(
    /1 món · 30\.000\s₫/,
  )
  await expectNoHorizontalScroll(page)
  await shot(page, 'm4-1-pos')
  await page.getByRole('button', { name: 'Xem giỏ hàng' }).click()
  await expect(page.getByRole('dialog').getByLabel('Số lượng Bánh mì')).toHaveValue('2')
  await shot(page, 'm4-2-cart')
  await page
    .getByRole('dialog')
    .getByRole('button', { name: /Thanh toán/ })
    .click()
  await expect(page.getByText(/Cần thu/)).toBeVisible()
  await page.getByRole('button', { name: /50\.000\s₫/ }).click()
  await expect(page.getByText(/Tiền thối 20\.000\s₫/)).toBeVisible()
  await shot(page, 'm4-3-checkout')
  await page.getByRole('button', { name: /Hoàn tất 30\.000/ }).click()
  await expect(page.getByRole('heading', { name: /Đã bán · Đơn \d{6}-001/ })).toBeVisible()
  await expect(page.getByText(/Tiền thối 20\.000\s₫/)).toBeVisible()
  await shot(page, 'm4-4-sold')
  await page.getByRole('button', { name: 'Đơn mới' }).click()
  await expect(tile).toContainText('còn 8')
  await expect(page.getByRole('button', { name: 'Xem giỏ hàng' })).toContainText('Giỏ trống')

  // Q6: today's revenue on the home page, a tap opens today's orders.
  await tabs.getByRole('link', { name: 'Trang chủ' }).click()
  const today = page.getByRole('link', { name: /Doanh thu hôm nay/ })
  await expect(today).toContainText(/30\.000\s₫/)
  await expect(today).toContainText('1 đơn')
  await shot(page, 'm4-5-home')
  await today.click()
  await expect(page.getByRole('heading', { name: 'Đơn bán' })).toBeVisible()
  await expectNoHorizontalScroll(page)
  await shot(page, 'm4-6-orders')
  await page.getByRole('link', { name: /-001/ }).click()

  // UC-20: cancel with a reason; the order shows it, stock and revenue come back.
  await page.getByRole('button', { name: 'Hủy đơn' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Hủy đơn' }).click()
  await expect(page.getByText('Nhập lý do hủy')).toBeVisible()
  await fill(page, { 'Lý do hủy': 'Khách đổi ý' })
  await page.getByRole('dialog').getByRole('button', { name: 'Hủy đơn' }).click()
  await expect(page.getByText('ĐÃ HỦY')).toBeVisible()
  await expect(page.getByText('Lý do: Khách đổi ý')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Hủy đơn' })).toBeHidden()
  await expectNoHorizontalScroll(page)
  await shot(page, 'm4-7-cancelled')
  await tabs.getByRole('link', { name: 'Trang chủ' }).click()
  await expect(today).toContainText(/0\s₫/)
  await expect(today).toContainText('1 đơn hủy')
  await tabs.getByRole('link', { name: 'Bán hàng' }).click()
  await expect(tile).toContainText('còn 10')
})
