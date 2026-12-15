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
 * M3 at 360 px: create a product, receive it, see stock and average cost,
 * count it down, and find it under "Sắp hết" (UC-09, UC-12, UC-14, UC-15).
 */
test('M3: product → receipt → stock and cost → count → low stock', async ({ page }) => {
  await page.goto('/register')
  await fill(page, {
    'Họ tên': 'Chủ Tiệm Kho',
    'Số điện thoại': randomPhone(),
    'Mật khẩu': password,
    'Tên hộ kinh doanh': 'Hộ Tiệm Kho',
  })
  await page.getByRole('button', { name: 'Đăng ký' }).click()
  const store = await createStore(page, 'Trà sữa, cà phê', 'Trà Sữa Kho', 'Xanh lá')
  await fill(page, { 'Tên hộ kinh doanh': 'HKD Kho', 'Người đứng tên': 'Chủ Tiệm Kho' })
  await page.getByRole('button', { name: 'Lưu chủ thể' }).click()
  await expect(page.getByRole('radio', { name: 'HKD Kho' })).toBeVisible()
  await store.finish()
  const tabs = page.getByRole('navigation', { name: 'Chức năng cửa hàng' })

  // UC-09: an ingredient tracked by quantity, low below 500 ml.
  await tabs.getByRole('link', { name: 'Sản phẩm' }).click()
  await page.getByRole('link', { name: 'Thêm sản phẩm' }).click()
  await page.getByRole('radio', { name: 'Theo số lượng' }).click()
  await fill(page, { 'Tên sản phẩm': 'Sữa tươi', 'Đơn vị tính': 'ml', 'Giá bán': '0' })
  await page.getByLabel(/Là nguyên liệu/).check()
  await fill(page, { 'Báo sắp hết khi tồn còn': '500' })
  await expectNoHorizontalScroll(page)
  await shot(page, 'm3-1-product-form')
  await page.getByRole('button', { name: 'Thêm sản phẩm' }).click()
  await expect(page.getByRole('link', { name: /Sữa tươi/ })).toBeVisible()
  // Search ignores accents.
  await page.getByLabel('Tìm sản phẩm').fill('sua tuoi')
  await expect(page.getByRole('link', { name: /Sữa tươi/ })).toBeVisible()
  await shot(page, 'm3-2-products')

  // UC-12: 1.000 ml for 36.000 đ, the unit price follows.
  await tabs.getByRole('link', { name: 'Kho' }).click()
  await page.getByRole('link', { name: 'Nhập hàng', exact: true }).click()
  await page.getByRole('button', { name: 'Thêm sản phẩm' }).click()
  await page
    .getByRole('dialog')
    .getByRole('button', { name: /Sữa tươi/ })
    .click()
  await fill(page, { 'Số lượng (ml)': '1000', 'Thành tiền': '36000' })
  await expect(page.getByText(/= 36\s₫\/ml/)).toBeVisible()
  await expectNoHorizontalScroll(page)
  await shot(page, 'm3-3-receipt')
  await page.getByRole('button', { name: 'Lưu phiếu nhập' }).click()
  await expect(page.getByRole('heading', { name: 'Phiếu nhập' })).toBeVisible()
  await expect(page.getByText(/36\.000\s₫/).first()).toBeVisible()

  // UC-15: stock and average cost (owner has cost.view).
  await tabs.getByRole('link', { name: 'Kho' }).click()
  await expect(page.getByText('1.000 ml')).toBeVisible()
  await expect(page.getByText(/Giá vốn 36\s₫\/ml/)).toBeVisible()
  await shot(page, 'm3-4-stock')

  // UC-14: 400 ml left on the shelf.
  await page.getByRole('link', { name: 'Kiểm kê', exact: true }).click()
  await page.getByLabel('Số đếm Sữa tươi').fill('400')
  await expect(page.getByText('−600')).toBeVisible()
  await fill(page, { 'Lý do': 'Kiểm kê cuối ngày' })
  await expectNoHorizontalScroll(page)
  await shot(page, 'm3-5-count')

  // Q6: 500 ml more arrive while counting. The first confirm is refused
  // with 409 STOCK_CHANGED; the line shows the new stock and goes through
  // on the second confirm, adjusted from 1.500.
  const storeId = new URL(page.url()).pathname.split('/')[2]
  const stock = (await (await page.request.get(`/api/v1/stores/${storeId}/stock`)).json()) as {
    productId: string
  }[]
  const receipt = await page.request.post(`/api/v1/stores/${storeId}/purchase-receipts`, {
    data: {
      id: uuidv7(),
      paymentMethod: 'CASH',
      lines: [{ productId: stock[0].productId, quantity: '500', lineTotal: 18000 }],
    },
  })
  expect(receipt.status()).toBe(201)
  await page.getByRole('button', { name: 'Xác nhận 1 dòng' }).click()
  await expect(page.getByRole('alert')).toContainText('vừa thay đổi')
  await expect(page.getByText('Tồn 1.000 → 1.500 ml')).toBeVisible()
  await expect(page.getByText('−1.100')).toBeVisible()
  await shot(page, 'm3-5b-count-changed')
  await page.getByRole('button', { name: 'Xác nhận 1 dòng' }).click()
  await expect(page.getByRole('heading', { name: 'Phiếu kiểm kê' })).toBeVisible()
  await expect(page.getByText('−1.100')).toBeVisible()

  // UC-15: the home card leads to the low-stock list.
  await tabs.getByRole('link', { name: 'Trang chủ' }).click()
  await page.getByRole('link', { name: /1 sản phẩm sắp hết/ }).click()
  await expect(page.getByRole('button', { name: 'Sắp hết' })).toHaveAttribute(
    'aria-pressed',
    'true',
  )
  await expect(page.getByText('400 ml')).toBeVisible()
  await expectNoHorizontalScroll(page)
  await shot(page, 'm3-6-low-stock')
})
