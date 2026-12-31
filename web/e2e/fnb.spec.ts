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

/**
 * M7 at 360 px, restaurant: tables, an order saved at table 3 that leaves
 * stock alone, a second phone that saves first (409), move to table 4,
 * merge it into table 1, pay part on its own, pay the rest, delete another
 * table's order (UC-17, BR-35, M7 Q2, Q4, Q11).
 */
test('M7: tables → save → 409 → move → merge → split → pay → delete', async ({ page }) => {
  await page.goto('/register')
  await fill(page, {
    'Họ tên': 'Chủ Quán Phở',
    'Số điện thoại': randomPhone(),
    'Mật khẩu': password,
    'Tên hộ kinh doanh': 'Hộ Quán Phở',
  })
  await page.getByRole('button', { name: 'Đăng ký' }).click()
  const store = await createStore(page, 'Quán ăn', 'Phở Gánh', 'Cam')
  await fill(page, { 'Tên hộ kinh doanh': 'HKD Phở', 'Người đứng tên': 'Chủ Quán Phở' })
  await page.getByRole('button', { name: 'Lưu chủ thể' }).click()
  await expect(page.getByRole('radio', { name: 'HKD Phở' })).toBeVisible()
  await store.finish()
  const tabs = page.getByRole('navigation', { name: 'Chức năng cửa hàng' })

  await tabs.getByRole('link', { name: 'Sản phẩm' }).click()
  for (const [name, price] of [
    ['Phở bò', '50000'],
    ['Trà đá', '5000'],
  ]) {
    await page.getByRole('link', { name: 'Thêm sản phẩm' }).click()
    await fill(page, { 'Tên sản phẩm': name, 'Đơn vị tính': 'phần', 'Giá bán': price })
    await page.getByRole('button', { name: 'Thêm sản phẩm' }).click()
    await expect(page.getByRole('link', { name: new RegExp(name) })).toBeVisible()
  }

  // Q2, Q10: Bán hàng opens the tables; the manager adds four.
  await tabs.getByRole('link', { name: 'Bán hàng' }).click()
  await expect(page.getByRole('heading', { name: 'Bàn' })).toBeVisible()
  await page.getByRole('link', { name: 'Sửa bàn' }).click()
  for (const n of ['Bàn 1', 'Bàn 2', 'Bàn 3', 'Bàn 4']) {
    await page.getByLabel('Tên bàn mới').fill(n)
    await page.getByRole('button', { name: 'Thêm bàn' }).click()
    await expect(page.getByLabel(`Tên ${n}`)).toBeVisible()
  }
  await expectNoHorizontalScroll(page)
  await shot(page, 'm7-8-tables-edit')
  await page.getByRole('link', { name: 'Về màn bàn' }).click()
  const tables = page.getByRole('list', { name: 'Các bàn' })
  const table = (n: string) => tables.getByRole('link', { name: new RegExp(`^${n}`) })

  // BR-35: two phở and a tea at table 3, saved; it stays open.
  await table('Bàn 3').click()
  await expect(page.getByRole('heading', { name: 'Bàn 3' })).toBeVisible()
  const pho = page.getByRole('button', { name: /^Phở bò/ })
  const tea = page.getByRole('button', { name: /^Trà đá/ })
  await pho.click()
  await pho.click()
  await tea.click()
  await expect(page.getByRole('button', { name: 'Xem món của bàn' })).toContainText(
    /chưa lưu\s*105\.000/,
  )
  await page.getByRole('button', { name: 'Lưu đơn' }).first().click()
  await expect(page.getByText('Đã lưu đơn.')).toBeVisible()
  await expectNoHorizontalScroll(page)
  await shot(page, 'm7-9-table-order')

  // A second phone saves first: this one is told and loads the order again.
  const other = await page.context().newPage()
  await other.goto(page.url())
  await other.getByRole('button', { name: /^Trà đá/ }).click()
  await other.getByRole('button', { name: 'Lưu đơn' }).first().click()
  await expect(other.getByText('Đã lưu đơn.')).toBeVisible()
  await other.close()
  await pho.click()
  await page.getByRole('button', { name: 'Lưu đơn' }).first().click()
  await expect(page.getByText(/Đơn vừa được sửa ở máy khác/)).toBeVisible()
  await expect(page.getByRole('button', { name: 'Xem món của bàn' })).toContainText(/110\.000/)
  await shot(page, 'm7-10-conflict')

  // Move to table 4.
  await page.getByRole('button', { name: 'Thao tác với đơn' }).click()
  await shot(page, 'm7-11-actions')
  await page.getByRole('button', { name: 'Chuyển bàn' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Bàn 4' }).click()
  await expect(page.getByRole('heading', { name: 'Bàn 4' })).toBeVisible()

  // Table 1 has a tea; table 4 is merged into it.
  await page.getByRole('link', { name: 'Về màn bàn' }).click()
  await expect(table('Bàn 3')).toContainText('Trống')
  await expect(table('Bàn 4')).toContainText('110.000')
  await table('Bàn 1').click()
  await tea.click()
  await page.getByRole('button', { name: 'Lưu đơn' }).first().click()
  await expect(page.getByText('Đã lưu đơn.')).toBeVisible()
  await page.getByRole('button', { name: 'Thao tác với đơn' }).click()
  await page.getByRole('button', { name: 'Gộp bàn' }).click()
  await page.getByRole('dialog').getByRole('button', { name: /Bàn 4/ }).click()
  await expect(page.getByText('Đã gộp Bàn 4 vào Bàn 1.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Xem món của bàn' })).toContainText(/115\.000/)

  // Q4: one phở paid on its own, then the rest.
  await page.getByRole('button', { name: 'Thao tác với đơn' }).click()
  await page.getByRole('button', { name: 'Tách đơn' }).click()
  await page.getByLabel('Tách Phở bò').fill('1')
  await expectNoHorizontalScroll(page)
  await shot(page, 'm7-12-split')
  await page.getByRole('button', { name: 'Thanh toán riêng' }).click()
  await expect(page.getByText(/Cần thu/)).toBeVisible()
  await page.getByRole('button', { name: 'Đủ tiền' }).click()
  await page.getByRole('button', { name: /Hoàn tất 50\.000/ }).click()
  await expect(page.getByRole('heading', { name: /Đã bán · Đơn/ })).toBeVisible()
  await page.getByRole('button', { name: 'Về màn bàn' }).click()
  await expect(table('Bàn 1')).toContainText('65.000')
  await table('Bàn 1').click()
  await page.getByRole('button', { name: 'Thanh toán' }).first().click()
  await page.getByRole('button', { name: 'Đủ tiền' }).click()
  await page.getByRole('button', { name: /Hoàn tất 65\.000/ }).click()
  await expect(page.getByRole('heading', { name: /Đã bán · Đơn/ })).toBeVisible()
  await page.getByRole('button', { name: 'Về màn bàn' }).click()
  await expect(table('Bàn 1')).toContainText('Trống')

  // Table 2's order is deleted.
  await table('Bàn 2').click()
  await tea.click()
  await page.getByRole('button', { name: 'Lưu đơn' }).first().click()
  await expect(page.getByText('Đã lưu đơn.')).toBeVisible()
  page.once('dialog', (d) => void d.accept())
  await page.getByRole('button', { name: 'Thao tác với đơn' }).click()
  await page.getByRole('button', { name: 'Hủy đơn mở' }).click()
  await expect(page.getByRole('heading', { name: 'Bàn' })).toBeVisible()
  await expect(table('Bàn 2')).toContainText('Trống')
  await expectNoHorizontalScroll(page)
  await shot(page, 'm7-13-tables')

  // Two sales today: the part paid on its own and the rest.
  await page.getByRole('link', { name: 'Đơn hôm nay' }).click()
  await expect(page.getByText(/^50\.000\s₫$/)).toBeVisible()
  await expect(page.getByText(/^65\.000\s₫$/)).toBeVisible()
})
