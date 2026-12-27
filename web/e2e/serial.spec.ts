import { expect, test, type Page } from '@playwright/test'

import {
  createStore,
  expectNoHorizontalScroll,
  fill,
  password,
  randomPhone,
  shot,
} from './helpers.js'

// Each run uses fresh serials, so it also works against a database that
// already has data: BR-11 holds in the whole household only, but the dev
// database is shared by every run.
const run = String(Date.now()).slice(-8)
const imei = (n: number) => `35${run}${String(n).padStart(5, '0')}`

async function phoneShop(page: Page, name: string) {
  await page.goto('/register')
  await fill(page, {
    'Họ tên': 'Chủ Tiệm Máy',
    'Số điện thoại': randomPhone(),
    'Mật khẩu': password,
    'Tên hộ kinh doanh': 'Hộ Tiệm Máy',
  })
  await page.getByRole('button', { name: 'Đăng ký' }).click()
  const store = await createStore(page, 'Cửa hàng điện thoại', name, 'Xanh dương')
  await fill(page, { 'Tên hộ kinh doanh': 'HKD Máy', 'Người đứng tên': 'Chủ Tiệm Máy' })
  await page.getByRole('button', { name: 'Lưu chủ thể' }).click()
  await expect(page.getByRole('radio', { name: 'HKD Máy' })).toBeVisible()
  await store.finish()
}

/**
 * M6 at 360 px: a phone with 12 months of warranty, three IMEIs received at
 * their own cost (one typed twice is refused), the phone stock in Kho; at
 * the till a unit picked from the list and one scanned in the search box,
 * sold; the receipt prints the IMEI and the warranty end (UC-09, UC-13,
 * UC-18, BR-11, BR-12).
 */
test('M6: phone with warranty → receive by IMEI → sell by unit → receipt', async ({ page }) => {
  await phoneShop(page, 'Điện Thoại Mới')
  const tabs = page.getByRole('navigation', { name: 'Chức năng cửa hàng' })

  // UC-09, Q14: months of warranty for a serial product.
  await tabs.getByRole('link', { name: 'Sản phẩm' }).click()
  await page.getByRole('link', { name: 'Thêm sản phẩm' }).click()
  await page.getByRole('radio', { name: /Theo số serial/ }).click()
  await fill(page, {
    'Tên sản phẩm': 'iPhone 15',
    'Đơn vị tính': 'máy',
    'Giá bán': '21000000',
    'Số tháng bảo hành': '12',
  })
  await shot(page, 'm6-1-product')
  await page.getByRole('button', { name: 'Thêm sản phẩm' }).click()
  await expect(page.getByRole('link', { name: /iPhone 15/ })).toBeVisible()

  // UC-13: three IMEIs, each at its own cost.
  await tabs.getByRole('link', { name: 'Kho' }).click()
  await page.getByRole('link', { name: 'Nhập hàng' }).click()
  await page.getByRole('button', { name: 'Thêm sản phẩm' }).click()
  await page
    .getByRole('dialog')
    .getByRole('button', { name: /iPhone 15/ })
    .click()
  const scan = page.getByLabel('Quét hoặc gõ IMEI/số khung')
  const first = imei(1)
  await scan.fill(`${first.slice(0, 2)} ${first.slice(2, 6)} ${first.slice(6)}`)
  await scan.press('Enter')
  await page.getByLabel(`Giá nhập ${first}`).fill('18000000')
  await scan.fill(imei(2))
  await scan.press('Enter')
  await expect(page.getByLabel(`Giá nhập ${imei(2)}`)).toHaveValue('18000000')
  await page.getByLabel(`Giá nhập ${imei(2)}`).fill('18200000')
  // BR-11: twice on one receipt, however typed.
  await scan.fill(`${first.slice(0, 7)}-${first.slice(7)}`)
  await scan.press('Enter')
  await expect(page.getByText(`Máy ${first} đã có trong phiếu`)).toBeVisible()
  await scan.fill(imei(3))
  await scan.press('Enter')
  await page.getByLabel(`Chọn máy ${imei(3)}`).check()
  await page.getByLabel(/Áp cùng giá cho 1 máy đã chọn/).fill('17900000')
  await page.getByRole('button', { name: 'Áp giá' }).click()
  await expect(page.getByLabel(`Giá nhập ${imei(3)}`)).toHaveValue('17900000')
  await expect(page.getByText(/3 máy · 54\.100\.000/)).toBeVisible()
  await expectNoHorizontalScroll(page)
  await shot(page, 'm6-2-receipt')
  await page.getByRole('button', { name: 'Lưu phiếu nhập' }).click()
  await expect(page.getByText(first)).toBeVisible()
  await expect(page.getByText(/Tổng\s*54\.100\.000/)).toBeVisible()

  // Q8: Kho counts the phones; a tap lists them.
  await tabs.getByRole('link', { name: 'Kho' }).click()
  await expect(page.getByRole('listitem').filter({ hasText: 'iPhone 15' })).toContainText('3 máy')
  await page.getByRole('button', { name: 'Xem các máy iPhone 15' }).click()
  await expect(page.getByRole('dialog').getByText(imei(2))).toBeVisible()
  await shot(page, 'm6-3-stock-units')
  await page.keyboard.press('Escape')

  // UC-18, Q3: a unit from the list, and one scanned in the search box.
  await tabs.getByRole('link', { name: 'Bán hàng' }).click()
  const tile = page.getByRole('button', { name: /^iPhone 15/ })
  await expect(tile).toContainText('còn 3 máy')
  await tile.click()
  const sheet = page.getByRole('dialog', { name: 'iPhone 15' })
  await sheet.getByRole('checkbox', { name: new RegExp(first) }).check()
  await shot(page, 'm6-4-unit-sheet')
  await sheet.getByRole('button', { name: 'Thêm 1 máy vào giỏ' }).click()
  await expect(tile).toContainText('còn 2 máy')
  const search = page.getByLabel('Tìm sản phẩm')
  await search.fill(imei(2))
  await search.press('Enter')
  await expect(tile).toContainText('còn 1 máy')
  await page.getByRole('button', { name: 'Xem giỏ hàng' }).click()
  const cart = page.getByRole('dialog', { name: 'Giỏ hàng' })
  await expect(cart.getByText(`IMEI ${first}`)).toBeVisible()
  await cart.getByRole('button', { name: `Bỏ máy ${imei(2)}` }).click()
  await expect(cart.getByText(`IMEI ${imei(2)}`)).toBeHidden()
  await expectNoHorizontalScroll(page)
  await shot(page, 'm6-5-cart')
  await cart.getByRole('button', { name: /Thanh toán/ }).click()
  const checkout = page.getByRole('dialog', { name: 'Thanh toán' })
  await checkout.getByRole('radio', { name: 'Chuyển khoản' }).click()
  await checkout.getByRole('button', { name: /Hoàn tất 21\.000\.000/ }).click()
  await expect(page.getByRole('heading', { name: /Đã bán · Đơn \d{6}-001/ })).toBeVisible()

  // Q15: the receipt prints the IMEI and the warranty end.
  await page.emulateMedia({ media: 'print' })
  const printed = page.getByTestId('receipt')
  await expect(printed).toContainText(`IMEI: ${first}`)
  await expect(printed).toContainText(/BH đến \d{2}\/\d{2}\/\d{4}/)
  expect(await printed.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
  await shot(page, 'm6-6-print')
  await page.emulateMedia({ media: 'screen' })
  await page.getByRole('link', { name: 'Xem chi tiết đơn' }).click()
  await expect(page.getByText(`IMEI ${first}`)).toBeVisible()
  await expect(page.getByText(/Bảo hành đến \d{2}\/\d{2}\/\d{4}/)).toBeVisible()

  // BR-11: the phone sold is gone from the till; a scan of it says so.
  await tabs.getByRole('link', { name: 'Bán hàng' }).click()
  await expect(tile).toContainText('còn 2 máy')
  await search.fill(first)
  await search.press('Enter')
  await expect(page.getByText(`Không có máy ${first} trong kho.`)).toBeVisible()
})
