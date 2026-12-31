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

type Product = { id: string; name: string }
type StockItem = { productId: string; onHand: string }

/**
 * M7 at 360 px, milk tea: a Topping group whose pearls come out of stock, a
 * recipe with its estimated cost, then a large milk tea with pearls at the
 * till; the receipt names the options and the ingredients go down
 * (UC-10, UC-11, UC-16, BR-14, Q14).
 */
test('M7: options and recipe → sell L + pearls → receipt and stock', async ({ page }) => {
  await page.goto('/register')
  await fill(page, {
    'Họ tên': 'Chủ Quán Trà',
    'Số điện thoại': randomPhone(),
    'Mật khẩu': password,
    'Tên hộ kinh doanh': 'Hộ Quán Trà',
  })
  await page.getByRole('button', { name: 'Đăng ký' }).click()
  const store = await createStore(page, 'Trà sữa, cà phê', 'Trà Sữa Mây', 'Tím')
  await fill(page, { 'Tên hộ kinh doanh': 'HKD Mây', 'Người đứng tên': 'Chủ Quán Trà' })
  await page.getByRole('button', { name: 'Lưu chủ thể' }).click()
  await expect(page.getByRole('radio', { name: 'HKD Mây' })).toBeVisible()
  await store.finish()
  const storeId = new URL(page.url()).pathname.split('/')[2]
  const tabs = page.getByRole('navigation', { name: 'Chức năng cửa hàng' })

  // Two ingredients, counted: milk in ml, pearls in g.
  await tabs.getByRole('link', { name: 'Sản phẩm' }).click()
  for (const [name, unit] of [
    ['Sữa tươi', 'ml'],
    ['Trân châu đen', 'g'],
  ]) {
    await page.getByRole('link', { name: 'Thêm sản phẩm' }).click()
    await page.getByRole('radio', { name: 'Theo số lượng' }).click()
    await fill(page, { 'Tên sản phẩm': name, 'Đơn vị tính': unit, 'Giá bán': '0' })
    await page.getByLabel(/Là nguyên liệu/).check()
    await page.getByRole('button', { name: 'Thêm sản phẩm' }).click()
    await expect(page.getByRole('link', { name: new RegExp(name) })).toBeVisible()
  }
  const products = (await (
    await page.request.get(`/api/v1/stores/${storeId}/products`)
  ).json()) as Product[]
  const id = (name: string) => products.find((p) => p.name === name)?.id
  // 30 đ/ml and 50 đ/g.
  const receipt = await page.request.post(`/api/v1/stores/${storeId}/purchase-receipts`, {
    data: {
      id: uuidv7(),
      paymentMethod: 'CASH',
      lines: [
        { productId: id('Sữa tươi'), quantity: '1000', lineTotal: 30000 },
        { productId: id('Trân châu đen'), quantity: '1000', lineTotal: 50000 },
      ],
    },
  })
  expect(receipt.status()).toBe(201)

  // UC-10: the sample groups are there; add Topping, pearls take 30 g.
  await page.getByRole('link', { name: 'Tùy chọn' }).click()
  await expect(page.getByRole('link', { name: /^Size/ })).toContainText('Chọn 1 · bắt buộc')
  await expect(page.getByRole('link', { name: /^Mức đường/ })).toBeVisible()
  await page.getByRole('link', { name: 'Thêm nhóm tùy chọn' }).click()
  await fill(page, { 'Tên nhóm': 'Topping' })
  await page.getByRole('radio', { name: 'Chọn nhiều' }).click()
  await fill(page, { 'Chọn tối đa': '2', 'Lựa chọn 1': 'Trân châu', 'Giá cộng': '5000' })
  await page.getByRole('button', { name: 'Thêm nguyên liệu' }).click()
  await page.getByLabel('Nguyên liệu 1', { exact: true }).selectOption({ label: 'Trân châu đen' })
  await fill(page, { 'Định lượng nguyên liệu 1': '30' })
  await page.getByRole('button', { name: 'Thêm lựa chọn' }).click()
  await page.getByLabel('Lựa chọn 2', { exact: true }).fill('Thạch')
  await page.getByLabel('Giá cộng').nth(1).fill('5000')
  await expectNoHorizontalScroll(page)
  await shot(page, 'm7-1-option-group')
  await page.getByRole('button', { name: 'Thêm nhóm' }).click()
  await expect(page.getByRole('link', { name: /^Topping/ })).toContainText('Trân châu, Thạch')
  await shot(page, 'm7-2-option-groups')

  // The dish: Size and Topping, in that order.
  await tabs.getByRole('link', { name: 'Sản phẩm' }).click()
  await page.getByRole('link', { name: 'Thêm sản phẩm' }).click()
  await fill(page, { 'Tên sản phẩm': 'Trà sữa trân châu', 'Đơn vị tính': 'ly', 'Giá bán': '25000' })
  await page.getByLabel('Thêm nhóm tùy chọn').selectOption({ label: 'Size' })
  await page.getByLabel('Thêm nhóm tùy chọn').selectOption({ label: 'Topping' })
  await expectNoHorizontalScroll(page)
  await shot(page, 'm7-3-product-options')
  await page.getByRole('button', { name: 'Thêm sản phẩm' }).click()
  await page.getByRole('link', { name: /Trà sữa trân châu/ }).click()
  await expect(page.getByRole('button', { name: 'Bỏ Topping' })).toBeVisible()

  // UC-11: 200 ml of milk a cup, 6.000 đ at 30 đ/ml.
  await page.getByRole('link', { name: 'Công thức' }).click()
  await page.getByRole('button', { name: 'Thêm nguyên liệu' }).click()
  await page.getByLabel('Nguyên liệu 1', { exact: true }).selectOption({ label: 'Sữa tươi' })
  await fill(page, { 'Định lượng nguyên liệu 1': '200' })
  await page.getByRole('button', { name: 'Lưu công thức' }).click()
  await expect(page.getByText('Đã lưu công thức.')).toBeVisible()
  await expect(page.getByText(/Giá vốn ước tính một phần: 6\.000\s₫/)).toBeVisible()
  await expectNoHorizontalScroll(page)
  await shot(page, 'm7-4-recipe')

  // UC-16: L (+6.000) with pearls (+5.000) is 36.000.
  await tabs.getByRole('link', { name: 'Bán hàng' }).click()
  await page.getByRole('button', { name: /^Trà sữa trân châu/ }).click()
  const sheet = page.getByRole('dialog')
  await expect(sheet.getByRole('radio', { name: 'M' })).toBeChecked()
  await sheet.getByRole('radio', { name: 'L' }).check()
  await sheet.getByRole('checkbox', { name: /Trân châu/ }).check()
  await sheet.getByRole('checkbox', { name: /Thạch/ }).check()
  await expect(sheet.getByText(/Đã chọn đủ 2/)).toBeVisible()
  await sheet.getByRole('checkbox', { name: /Thạch/ }).uncheck()
  await expectNoHorizontalScroll(page)
  await shot(page, 'm7-5-option-sheet')
  await sheet.getByRole('button', { name: /Thêm vào giỏ · 36\.000\s₫/ }).click()
  await page.getByRole('button', { name: 'Xem giỏ hàng' }).click()
  await expect(page.getByRole('dialog')).toContainText('L, Trân châu')
  await shot(page, 'm7-6-cart')
  await page
    .getByRole('dialog')
    .getByRole('button', { name: /Thanh toán/ })
    .click()
  await page.getByRole('button', { name: 'Đủ tiền' }).click()
  await page.getByRole('button', { name: /Hoàn tất 36\.000/ }).click()
  await expect(page.getByRole('heading', { name: /Đã bán · Đơn/ })).toBeVisible()

  // Q14: the options print under the dish.
  await page.emulateMedia({ media: 'print' })
  const printed = page.getByTestId('receipt')
  await expect(printed).toContainText('Trà sữa trân châu')
  await expect(printed).toContainText('L, Trân châu')
  await shot(page, 'm7-7-receipt')
  await page.emulateMedia({ media: 'screen' })

  // BR-14: 200 ml of milk and 30 g of pearls went out.
  const stock = (await (
    await page.request.get(`/api/v1/stores/${storeId}/stock`)
  ).json()) as StockItem[]
  const left = (name: string) => stock.find((s) => s.productId === id(name))?.onHand
  expect(left('Sữa tươi')).toBe('800')
  expect(left('Trân châu đen')).toBe('970')
})
