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
 * M5 at 360 px: sell 100.000 as 30.000 cash + 70.000 on credit to a new
 * customer, see "Khách đang nợ", collect 50.000 and print the receipt;
 * the order can then no longer be cancelled, while an order with nothing
 * collected can (UC-16, UC-20, UC-22, UC-23, UC-24, BR-19, BR-22, Q1, Q9).
 */
test('M5: sell on credit → who owes → collect → receipt → cancel', async ({ page }) => {
  await page.goto('/register')
  await fill(page, {
    'Họ tên': 'Chủ Tiệm Nợ',
    'Số điện thoại': randomPhone(),
    'Mật khẩu': password,
    'Tên hộ kinh doanh': 'Hộ Tiệm Nợ',
  })
  await page.getByRole('button', { name: 'Đăng ký' }).click()
  const store = await createStore(page, 'Trà sữa, cà phê', 'Trà Sữa Nợ', 'Xanh lá')
  await fill(page, { 'Tên hộ kinh doanh': 'HKD Nợ', 'Người đứng tên': 'Chủ Tiệm Nợ' })
  await page.getByRole('button', { name: 'Lưu chủ thể' }).click()
  await expect(page.getByRole('radio', { name: 'HKD Nợ' })).toBeVisible()
  await store.finish()
  const tabs = page.getByRole('navigation', { name: 'Chức năng cửa hàng' })
  const storeId = new URL(page.url()).pathname.split('/')[2]

  // A cake at 50.000, 10 in stock.
  const product = await page.request.post(`/api/v1/stores/${storeId}/products`, {
    data: {
      name: 'Bánh kem',
      unit: 'cái',
      sellPrice: 50000,
      stockTracking: 'QUANTITY',
      isSellable: true,
    },
  })
  expect(product.status()).toBe(201)
  const cake = (await product.json()) as { id: string }
  const received = await page.request.post(`/api/v1/stores/${storeId}/purchase-receipts`, {
    data: {
      id: uuidv7(),
      paymentMethod: 'CASH',
      lines: [{ productId: cake.id, quantity: '10', lineTotal: 300000 }],
    },
  })
  expect(received.status()).toBe(201)

  // Q1, Q6: two cakes, 30.000 in cash and the rest on credit to a new customer.
  const phone = randomPhone()
  await tabs.getByRole('link', { name: 'Bán hàng' }).click()
  const tile = page.getByRole('button', { name: /^Bánh kem/ })
  await tile.click()
  await tile.click()
  await page.getByRole('button', { name: 'Thanh toán', exact: true }).click()
  const checkout = page.getByRole('dialog', { name: 'Thanh toán' })
  await expect(checkout.getByText('+ Chọn khách')).toBeVisible()
  await checkout.getByRole('button', { name: 'Thêm hình thức' }).click()
  await checkout.getByLabel('Số tiền').first().fill('30000')
  await checkout.getByRole('radio', { name: 'Ghi nợ' }).nth(1).click()
  // No customer yet: "Ghi nợ" opens the picker (BR-19).
  const picker = page.getByRole('dialog', { name: 'Chọn khách' })
  await expect(picker).toBeVisible()
  await picker.getByLabel('Tìm khách').fill(phone)
  await expect(picker.getByText('Không tìm thấy khách nào.')).toBeVisible()
  await picker.getByRole('button', { name: 'Thêm khách mới' }).click()
  const adding = page.getByRole('dialog', { name: 'Thêm khách' })
  await expect(adding.getByLabel('Số điện thoại')).toHaveValue(phone)
  await adding.getByLabel('Tên khách').fill('Chị Lan')
  await adding.getByRole('button', { name: 'Lưu và chọn' }).click()
  await expect(checkout.getByRole('button', { name: /Khách hàng: Chị Lan/ })).toBeVisible()
  await expect(checkout.getByRole('radio', { name: 'Ghi nợ' }).nth(1)).toBeChecked()
  await checkout.getByLabel('Số tiền').nth(1).fill('70000')
  await expectNoHorizontalScroll(page)
  await shot(page, 'm5-1-checkout-debt')
  await checkout.getByRole('button', { name: /Hoàn tất 100\.000/ }).click()
  await expect(page.getByRole('heading', { name: /Đã bán · Đơn \d{6}-001/ })).toBeVisible()
  await expect(page.getByText(/Ghi nợ 70\.000\s₫ cho Chị Lan/)).toBeVisible()
  await page.emulateMedia({ media: 'print' })
  await expect(page.getByTestId('receipt')).toContainText(`Khách: Chị Lan · ${phone}`)
  await expect(page.getByTestId('receipt')).toContainText(/Ghi nợ\s*70\.000/)
  await page.emulateMedia({ media: 'screen' })
  await page.getByRole('button', { name: 'Đơn mới' }).click()

  // Q5, Q15: who owes, from the home page.
  await tabs.getByRole('link', { name: 'Trang chủ' }).click()
  const owing = page.getByRole('link', { name: /Khách đang nợ/ })
  await expect(owing).toContainText(/70\.000\s₫ · 1 khách/)
  await shot(page, 'm5-2-home')
  await owing.click()
  await expect(page.getByRole('radio', { name: 'Đang nợ' })).toBeChecked()
  await expect(tabs.getByRole('link', { name: 'Trang chủ' })).toHaveAttribute(
    'aria-current',
    'page',
  )
  await expectNoHorizontalScroll(page)
  await shot(page, 'm5-3-customers')
  await page.getByRole('link', { name: /Chị Lan/ }).click()

  // UC-23: at this store, and for the owner the whole household.
  await expect(page.getByRole('heading', { name: 'Chị Lan' })).toBeVisible()
  await expect(page.getByText('Đã mua (1 đơn)')).toBeVisible()
  await expect(page.getByText('Toàn hộ')).toBeVisible()
  await expectNoHorizontalScroll(page)
  await shot(page, 'm5-4-customer')

  // UC-24: more than owed is refused on the form; 50.000 is collected.
  await page.getByRole('button', { name: 'Thu nợ' }).click()
  const collect = page.getByRole('dialog', { name: 'Thu nợ Chị Lan' })
  await collect.getByLabel('Số tiền thu').fill('80000')
  await collect.getByRole('button', { name: /^Thu 80\.000/ }).click()
  await expect(collect.getByText(/Khách chỉ còn nợ 70\.000/)).toBeVisible()
  await collect.getByRole('button', { name: 'Thu hết' }).click()
  await expect(collect.getByLabel('Số tiền thu')).toHaveValue('70000')
  await collect.getByLabel('Số tiền thu').fill('50000')
  await shot(page, 'm5-5-collect')
  await collect.getByRole('button', { name: /^Thu 50\.000/ }).click()
  await expect(page.getByRole('heading', { name: 'Đã thu nợ · Chị Lan' })).toBeVisible()
  await expect(page.locator('#root').getByText(/Còn nợ\s*20\.000/)).toBeVisible()
  await expectNoHorizontalScroll(page)
  await shot(page, 'm5-6-collected')
  // Q3: the receipt prints like a sales receipt.
  await page.evaluate(() => {
    window.print = () => {
      document.body.dataset.printed = 'yes'
    }
  })
  await page.getByRole('button', { name: 'In', exact: true }).click()
  await expect(page.locator('body')).toHaveAttribute('data-printed', 'yes')
  await page.emulateMedia({ media: 'print' })
  const printed = page.getByTestId('receipt')
  await expect(printed).toContainText('BIÊN NHẬN THU NỢ')
  await expect(printed).toContainText(/Trả nợ đơn \d{6}-001\s*50\.000/)
  await expect(printed).toContainText(/Còn nợ\s*20\.000/)
  expect(await printed.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
  await shot(page, 'm5-6a-print')
  await page.emulateMedia({ media: 'screen' })

  // Q9: part of the debt is paid, so the order is not cancelled.
  await page.getByRole('link', { name: 'Về trang khách' }).click()
  await expect(page.getByText(/trên 70\.000/)).toBeVisible()
  await page.getByRole('link', { name: /-001/ }).click()
  await expect(page.getByRole('link', { name: /Khách: Chị Lan/ })).toBeVisible()
  await page.getByRole('button', { name: 'Hủy đơn' }).click()
  await fill(page, { 'Lý do hủy': 'Khách trả hàng' })
  await page.getByRole('dialog').getByRole('button', { name: 'Hủy đơn' }).click()
  await expect(page.getByText('Khách đã trả một phần nợ của đơn này')).toBeVisible()
  await page.keyboard.press('Escape')

  // A whole order on credit, the customer found by phone; nothing collected, so it cancels.
  await tabs.getByRole('link', { name: 'Bán hàng' }).click()
  await tile.click()
  await page.getByRole('button', { name: 'Thanh toán', exact: true }).click()
  await checkout.getByRole('button', { name: /Chọn khách/ }).click()
  await picker.getByLabel('Tìm khách').fill(phone.slice(0, 6))
  await picker.getByRole('button', { name: /Chị Lan/ }).click()
  await checkout.getByRole('radio', { name: 'Ghi nợ' }).click()
  await checkout.getByRole('button', { name: /Hoàn tất 50\.000/ }).click()
  await expect(page.getByRole('heading', { name: /Đã bán · Đơn \d{6}-002/ })).toBeVisible()
  await page.getByRole('link', { name: 'Xem chi tiết đơn' }).click()
  await page.getByRole('button', { name: 'Hủy đơn' }).click()
  await fill(page, { 'Lý do hủy': 'Ghi nhầm' })
  await page.getByRole('dialog').getByRole('button', { name: 'Hủy đơn' }).click()
  // The order's status block: getByText alone also matches "đã hủy" in the
  // closing sheet and in the hidden print receipt.
  await expect(page.getByRole('status').getByText('ĐÃ HỦY', { exact: true })).toBeVisible()
  await tabs.getByRole('link', { name: 'Trang chủ' }).click()
  await expect(owing).toContainText(/20\.000\s₫ · 1 khách/)
})
