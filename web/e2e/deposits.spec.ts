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

// Fresh serials each run: BR-11 holds in a household, the dev database is shared.
const run = String(Date.now()).slice(-8)
const imei = (n: number) => `36${run}${String(n).padStart(5, '0')}`

/**
 * M6 at 360 px, a phone shop with three iPhones of 21.000.000: a deposit of
 * 2.000.000 on the second, which then cannot be sold directly, sold from
 * its deposit with 19.000.000 by transfer, the sale cancelled and the
 * deposit holding the phone again; a deposit on the third cancelled with a
 * refund; the warranty of the first, sold (UC-19, UC-20, UC-25, BR-18,
 * BR-30).
 */
test('M6: deposit → sold from it → sale cancelled → refund → warranty', async ({ page }) => {
  await page.goto('/register')
  await fill(page, {
    'Họ tên': 'Chủ Tiệm Cọc',
    'Số điện thoại': randomPhone(),
    'Mật khẩu': password,
    'Tên hộ kinh doanh': 'Hộ Tiệm Cọc',
  })
  await page.getByRole('button', { name: 'Đăng ký' }).click()
  const store = await createStore(page, 'Cửa hàng điện thoại', 'Điện Thoại Cọc', 'Tím')
  await fill(page, { 'Tên hộ kinh doanh': 'HKD Cọc', 'Người đứng tên': 'Chủ Tiệm Cọc' })
  await page.getByRole('button', { name: 'Lưu chủ thể' }).click()
  await expect(page.getByRole('radio', { name: 'HKD Cọc' })).toBeVisible()
  await store.finish()
  const tabs = page.getByRole('navigation', { name: 'Chức năng cửa hàng' })
  const storeId = new URL(page.url()).pathname.split('/')[2]

  // Three iPhones, and the first sold to Anh Tuấn, through the API.
  const product = await page.request.post(`/api/v1/stores/${storeId}/products`, {
    data: {
      name: 'iPhone 15',
      unit: 'máy',
      sellPrice: 21000000,
      stockTracking: 'SERIAL',
      isSellable: true,
      warrantyMonths: 12,
    },
  })
  expect(product.status()).toBe(201)
  const iphone = (await product.json()) as { id: string }
  const receipt = await page.request.post(`/api/v1/stores/${storeId}/purchase-receipts`, {
    data: {
      id: uuidv7(),
      paymentMethod: 'CASH',
      lines: [
        {
          productId: iphone.id,
          serials: [1, 2, 3].map((n) => ({ serial: imei(n), unitCost: 18000000 })),
        },
      ],
    },
  })
  expect(receipt.status()).toBe(201)
  const units = (await (
    await page.request.get(
      `/api/v1/stores/${storeId}/products/${iphone.id}/serial-units?status=IN_STOCK`,
    )
  ).json()) as { id: string; serial: string }[]
  const first = units.find((u) => u.serial === imei(1))
  const sold = await page.request.post(`/api/v1/stores/${storeId}/orders`, {
    data: {
      id: uuidv7(),
      lines: [
        { productId: iphone.id, quantity: '1', unitPrice: 21000000, serialUnitId: first?.id },
      ],
      payments: [{ method: 'CASH', amount: 21000000 }],
    },
  })
  expect(sold.status()).toBe(201)

  // Q4: a deposit from the till's list of phones, for a new customer.
  const phone = randomPhone()
  await tabs.getByRole('link', { name: 'Bán hàng' }).click()
  await page.getByRole('button', { name: /^iPhone 15/ }).click()
  await page
    .getByRole('dialog', { name: 'iPhone 15' })
    .getByRole('listitem')
    .filter({ hasText: imei(2) })
    .getByRole('button', { name: 'Nhận cọc' })
    .click()
  const take = page.getByRole('dialog', { name: 'Nhận cọc' })
  await take.getByRole('button', { name: /Chọn khách/ }).click()
  const picker = page.getByRole('dialog', { name: 'Chọn khách' })
  await picker.getByLabel('Tìm khách').fill(phone)
  await picker.getByRole('button', { name: 'Thêm khách mới' }).click()
  await page.getByRole('dialog', { name: 'Thêm khách' }).getByLabel('Tên khách').fill('Chị Lan')
  await page
    .getByRole('dialog', { name: 'Thêm khách' })
    .getByRole('button', { name: 'Lưu và chọn' })
    .click()
  await take.getByLabel('Tiền cọc').fill('21000001')
  await take.getByRole('button', { name: /^Nhận cọc/ }).click()
  await expect(take.getByText(/Tiền cọc không quá giá bán/)).toBeVisible()
  await take.getByLabel('Tiền cọc').fill('2000000')
  await expectNoHorizontalScroll(page)
  await shot(page, 'm6-7-take-deposit')
  await take.getByRole('button', { name: /^Nhận cọc 2\.000\.000/ }).click()
  await expect(page.getByRole('heading', { name: 'Chị Lan' })).toBeVisible()
  await expect(page.getByText('Phiếu cọc · Đang giữ')).toBeVisible()
  await page.emulateMedia({ media: 'print' })
  await expect(page.getByTestId('receipt')).toContainText('PHIẾU NHẬN CỌC')
  await expect(page.getByTestId('receipt')).toContainText(`IMEI: ${imei(2)}`)
  await expect(page.getByTestId('receipt')).toContainText(/Còn phải trả khi lấy máy\s*19\.000\.000/)
  await shot(page, 'm6-8-deposit-print')
  await page.emulateMedia({ media: 'screen' })
  const depositUrl = page.url()

  // BR-11: the held phone is not on sale at the till.
  await tabs.getByRole('link', { name: 'Bán hàng' }).click()
  await expect(page.getByRole('button', { name: /^iPhone 15/ })).toContainText('còn 1 máy')
  const search = page.getByLabel('Tìm sản phẩm')
  await search.fill(imei(2))
  await search.press('Enter')
  await expect(page.getByText(`Máy ${imei(2)} đang giữ cọc: bán từ phiếu cọc.`)).toBeVisible()

  // UC-19: sold from the deposit, the rest by transfer.
  await page.goto(depositUrl)
  await page.getByRole('link', { name: 'Bán máy này' }).click()
  await page.getByRole('button', { name: 'Đưa máy vào giỏ và thanh toán' }).click()
  const checkout = page.getByRole('dialog', { name: 'Thanh toán' })
  await expect(checkout.getByText('Trừ tiền cọc')).toBeVisible()
  await expect(checkout.getByRole('button', { name: /Khách hàng: Chị Lan/ })).toBeDisabled()
  await checkout.getByRole('radio', { name: 'Chuyển khoản' }).click()
  await expect(checkout.getByText(/Trả thêm\s*19\.000\.000/)).toBeVisible()
  await expectNoHorizontalScroll(page)
  await shot(page, 'm6-9-checkout-deposit')
  await checkout.getByRole('button', { name: /Hoàn tất 21\.000\.000/ }).click()
  await expect(page.getByRole('heading', { name: /Đã bán · Đơn \d{6}-002/ })).toBeVisible()
  await page.emulateMedia({ media: 'print' })
  await expect(page.getByTestId('receipt')).toContainText(/Trừ tiền cọc\s*2\.000\.000/)
  await page.emulateMedia({ media: 'screen' })

  // UC-20: cancelled, the deposit holds the phone again.
  await page.getByRole('link', { name: 'Xem chi tiết đơn' }).click()
  await page.getByRole('button', { name: 'Hủy đơn' }).click()
  await fill(page, { 'Lý do hủy': 'Khách chưa lấy máy' })
  await page.getByRole('dialog').getByRole('button', { name: 'Hủy đơn' }).click()
  // Wait for the answer: leaving the page would abort the request.
  await expect(page.getByText('Lý do: Khách chưa lấy máy')).toBeVisible()
  await page.goto(depositUrl)
  await expect(page.getByText('Phiếu cọc · Đang giữ')).toBeVisible()

  // A deposit on the third phone from "Phiếu cọc", the customer found by phone, cancelled with a refund.
  await tabs.getByRole('link', { name: 'Trang chủ' }).click()
  await expect(page.getByRole('link', { name: /Đang giữ cọc/ })).toContainText(
    /2\.000\.000\s₫ · 1 phiếu/,
  )
  await page.getByRole('link', { name: /Đang giữ cọc/ }).click()
  await expect(tabs.getByRole('link', { name: 'Trang chủ' })).toHaveAttribute(
    'aria-current',
    'page',
  )
  await page.getByRole('button', { name: 'Nhận cọc' }).click()
  await page
    .getByRole('dialog', { name: 'Cọc máy nào?' })
    .getByRole('button', { name: /iPhone 15/ })
    .click()
  await page
    .getByRole('dialog', { name: 'iPhone 15' })
    .getByRole('listitem')
    .filter({ hasText: imei(3) })
    .getByRole('button', { name: 'Nhận cọc' })
    .click()
  await take.getByRole('button', { name: /Chọn khách/ }).click()
  await picker.getByLabel('Tìm khách').fill(phone.slice(0, 6))
  await picker.getByRole('button', { name: /Chị Lan/ }).click()
  await take.getByLabel('Tiền cọc').fill('1000000')
  await take.getByRole('button', { name: /^Nhận cọc 1\.000\.000/ }).click()
  await expect(page.getByText('Phiếu cọc · Đang giữ')).toBeVisible()
  await page.getByRole('button', { name: 'Hủy cọc' }).click()
  const cancel = page.getByRole('dialog', { name: /Hủy cọc Chị Lan/ })
  await expect(cancel.getByRole('radio', { name: /Hoàn 1\.000\.000/ })).toBeChecked()
  await expect(cancel.getByRole('radio', { name: 'Tiền mặt' })).toBeChecked()
  await cancel.getByRole('button', { name: 'Hủy cọc' }).click()
  await expect(cancel.getByText('Nhập lý do hủy cọc')).toBeVisible()
  await cancel.getByLabel('Lý do').fill('Khách đổi ý')
  await shot(page, 'm6-10-cancel-deposit')
  await cancel.getByRole('button', { name: 'Hủy cọc' }).click()
  await expect(page.getByText('Phiếu cọc · Đã hủy')).toBeVisible()
  await expect(page.getByText('Lý do: Khách đổi ý')).toBeVisible()

  // Q12: the cash book links each deposit entry to its deposit (BR-30).
  await page.goto(`/stores/${storeId}/cashbook?category=DEPOSIT_REFUND`)
  await page.getByRole('link', { name: /Trả lại tiền cọc/ }).click()
  await page.getByRole('link', { name: 'Xem phiếu cọc' }).click()
  await expect(page.getByText('Phiếu cọc · Đã hủy')).toBeVisible()

  // UC-25: the first phone, sold today with 12 months of warranty.
  await tabs.getByRole('link', { name: 'Trang chủ' }).click()
  await page.getByRole('link', { name: 'Tra bảo hành' }).click()
  const serialBox = page.getByLabel('IMEI/số khung')
  await serialBox.fill(imei(1).replace(/(\d{5})/, '$1 '))
  await serialBox.press('Enter')
  await expect(page.getByText(/Còn bảo hành đến \d{2}\/\d{2}\/\d{4}/)).toBeVisible()
  await expect(page.getByText(/Đơn \d{6}-001/)).toBeVisible()
  await serialBox.fill(imei(2))
  await serialBox.press('Enter')
  await expect(page.getByText('Chị Lan')).toBeVisible()
  await expect(page.getByText('Đang giữ cọc')).toBeVisible()
  await page.getByLabel('Tìm trong cả hộ').check()
  await serialBox.fill(imei(1))
  await serialBox.press('Enter')
  await expect(page.getByRole('article').getByText('Điện Thoại Cọc')).toBeVisible()
  await expectNoHorizontalScroll(page)
  await shot(page, 'm6-11-warranty')
})
