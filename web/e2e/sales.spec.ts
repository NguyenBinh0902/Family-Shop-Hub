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
  await fill(page, {
    'Tên sản phẩm': 'Bánh mì thịt nướng đặc biệt nhiều pate rau thơm',
    'Đơn vị tính': 'cái',
    'Giá bán': '15000',
  })
  await page.getByRole('button', { name: 'Thêm sản phẩm' }).click()
  await expect(page.getByRole('link', { name: /Bánh mì/ })).toBeVisible()
  const storeId = new URL(page.url()).pathname.split('/')[2]
  const products = (await (
    await page.request.get(`/api/v1/stores/${storeId}/products`)
  ).json()) as {
    id: string
    name: string
  }[]
  const bread = products.find((p) => p.name.startsWith('Bánh mì'))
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
  await expect(page.getByRole('dialog').getByLabel(/^Số lượng Bánh mì/)).toHaveValue('2')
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

  // UC-21: "In" prints the receipt alone; at 58 mm the long name wraps and nothing is cut.
  await page.evaluate(() => {
    window.print = () => {
      document.body.dataset.printed = 'yes'
    }
  })
  await page.getByRole('button', { name: 'In', exact: true }).click()
  await expect(page.locator('body')).toHaveAttribute('data-printed', 'yes')
  await page.emulateMedia({ media: 'print' })
  const printed = page.getByTestId('receipt')
  await expect(printed).toBeVisible()
  await expect(page.locator('#root')).toBeHidden()
  await expect(printed).toContainText('Trà Sữa Bán')
  await expect(printed).toContainText('nhiều pate rau thơm')
  await expect(printed).toContainText(/Tiền thối\s*20\.000/)
  expect(await printed.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
  await shot(page, 'm4-4a-print-58')
  await page.emulateMedia({ media: 'screen' })

  // UC-21: "Chia sẻ" hands a PNG to the share sheet, or downloads it where there is none.
  await page.evaluate(() => {
    Object.defineProperty(navigator, 'canShare', { configurable: true, value: () => true })
    Object.defineProperty(navigator, 'share', {
      configurable: true,
      value: (data: { files: File[] }) => {
        const f = data.files[0]
        document.body.dataset.shared = `${f.name} ${f.type} ${String(f.size > 1000)}`
        return Promise.resolve()
      },
    })
  })
  await page.getByRole('button', { name: 'Chia sẻ' }).click()
  // Drawing the image takes a while when many tests share the machine.
  await expect(page.locator('body')).toHaveAttribute(
    'data-shared',
    /^hoa-don-\d{6}-001\.png image\/png true$/,
    { timeout: 15_000 },
  )
  await page.evaluate(() => {
    Reflect.deleteProperty(navigator, 'canShare')
    Reflect.deleteProperty(Navigator.prototype, 'canShare')
  })
  const download = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Chia sẻ' }).click()
  const image = await download
  expect(image.suggestedFilename()).toMatch(/^hoa-don-\d{6}-001\.png$/)
  if (process.env.E2E_SCREENSHOTS)
    await image.saveAs(`${process.env.E2E_SCREENSHOTS}/m4-4b-share.png`)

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
  // The order's status block: getByText alone also matches "đã hủy" in the
  // closing sheet and in the hidden print receipt.
  await expect(page.getByRole('status').getByText('ĐÃ HỦY', { exact: true })).toBeVisible()
  await expect(page.getByText('Lý do: Khách đổi ý')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Hủy đơn' })).toBeHidden()
  await expectNoHorizontalScroll(page)
  await shot(page, 'm4-7-cancelled')
  // UC-21: a reprint of a cancelled order says so, on the paper chosen for this device.
  await page.getByRole('radio', { name: '80 mm' }).click()
  await page.emulateMedia({ media: 'print' })
  await expect(printed).toContainText('ĐÃ HỦY')
  await expect(printed).toContainText('Khách đổi ý')
  await shot(page, 'm4-7a-print-80-cancelled')
  await page.emulateMedia({ media: 'screen' })
  await tabs.getByRole('link', { name: 'Trang chủ' }).click()
  await expect(today).toContainText(/0\s₫/)
  await expect(today).toContainText('1 đơn hủy')
  await tabs.getByRole('link', { name: 'Bán hàng' }).click()
  await expect(tile).toContainText('còn 10')
  // The paper width stays with the device.
  expect(await page.evaluate(() => localStorage.getItem('receipt.paper'))).toBe('80mm')
})
