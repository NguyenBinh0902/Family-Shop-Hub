import { expect, test, type Page } from '@playwright/test'

import { expectNoHorizontalScroll, fill, openMenu, password, randomPhone, shot } from './helpers.js'

/** UC-06 through the three-step wizard, from wherever it is open. */
async function createStore(page: Page, type: string, name: string, color: string) {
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

test('UC-05 to UC-08: first store, second store, switch, invite staff, close', async ({
  page,
  browser,
}) => {
  // UC-01 → UC-06: a new owner lands in the wizard.
  await page.goto('/register')
  await fill(page, {
    'Họ tên': 'Chủ Hai Tiệm',
    'Số điện thoại': randomPhone(),
    'Mật khẩu': password,
    'Tên hộ kinh doanh': 'Hộ Hai Tiệm',
  })
  await page.getByRole('button', { name: 'Đăng ký' }).click()
  await expect(page.getByText('Bước 1/3')).toBeVisible()
  await expectNoHorizontalScroll(page)
  await shot(page, 'm2-1-store-types')

  const first = await createStore(page, 'Trà sữa, cà phê', 'Trà Sữa Mây', 'Tím')
  // No business entity yet: the wizard takes one inline (UC-05 quick entry).
  await fill(page, { 'Tên hộ kinh doanh': 'HKD Mây', 'Người đứng tên': 'Chủ Hai Tiệm' })
  await page.getByRole('button', { name: 'Lưu chủ thể' }).click()
  await expect(page.getByRole('radio', { name: 'HKD Mây' })).toBeVisible()
  await expectNoHorizontalScroll(page)
  await shot(page, 'm2-2-store-info')
  await first.finish()
  await expect(page.getByRole('button', { name: 'Chọn cửa hàng' })).toContainText('Trà Sữa Mây')

  // A second store of another type, from the menu.
  await openMenu(page)
  await page.getByRole('link', { name: 'Thêm cửa hàng' }).click()
  const second = await createStore(page, 'Cửa hàng điện thoại', 'Điện Thoại Sao', 'Xanh dương')
  await expect(page.getByRole('radio', { name: 'HKD Mây' })).toBeVisible()
  await second.finish()

  // UC-07: switch through the bottom sheet; the store is in the URL.
  await page.getByRole('button', { name: 'Chọn cửa hàng' }).click()
  const sheet = page.getByRole('dialog', { name: 'Chọn cửa hàng' })
  await expect(sheet.getByRole('link', { name: 'Toàn hộ' })).toBeVisible()
  await expectNoHorizontalScroll(page)
  await shot(page, 'm2-3-switcher')
  await sheet.getByRole('link', { name: 'Trà Sữa Mây' }).click()
  await expect(page.getByRole('heading', { name: 'Trà Sữa Mây' })).toBeVisible()
  const milkTea = page.url()
  // The last store is remembered: opening the app goes back to it.
  await page.goto('/')
  await expect(page).toHaveURL(milkTea)

  // UC-03 with a real store: invite staff to Trà Sữa Mây only.
  await openMenu(page)
  await page.getByRole('link', { name: 'Thành viên' }).click()
  await page.getByRole('link', { name: 'Mời thành viên' }).click()
  await page.getByRole('radio', { name: 'Nhân viên' }).click()
  await page.getByRole('radio', { name: 'Trà Sữa Mây' }).click()
  await shot(page, 'm2-4-invite-staff')
  await page.getByRole('button', { name: 'Tạo link mời' }).click()
  const link = await page.getByLabel('Link mời').inputValue()

  const staffContext = await browser.newContext({
    viewport: { width: 360, height: 740 },
    isMobile: true,
    hasTouch: true,
  })
  const staff = await staffContext.newPage()
  await staff.goto(link)
  await staff.getByRole('link', { name: 'Tạo tài khoản và tham gia' }).click()
  await fill(staff, {
    'Họ tên': 'Nhân Viên Mây',
    'Số điện thoại': randomPhone(),
    'Mật khẩu': password,
  })
  await staff.getByRole('button', { name: 'Tạo tài khoản và tham gia' }).click()
  // Straight into their store; one store means no switcher (UC-07).
  await expect(staff.getByRole('heading', { name: 'Trà Sữa Mây' })).toBeVisible()
  await expect(staff.getByRole('button', { name: 'Chọn cửa hàng' })).toHaveCount(0)
  await openMenu(staff)
  await expect(staff.getByRole('link', { name: 'Cài đặt cửa hàng' })).toHaveCount(0)
  await shot(staff, 'm2-5-staff-menu')
  await staffContext.close()

  // UC-08: close the phone store by typing its name.
  await page.getByRole('button', { name: 'Chọn cửa hàng' }).click()
  await page.getByRole('dialog').getByRole('link', { name: 'Điện Thoại Sao' }).click()
  await openMenu(page)
  await page.getByRole('link', { name: 'Cài đặt cửa hàng' }).click()
  const close = page.getByRole('button', { name: 'Đóng cửa hàng' })
  await page.getByLabel('Tên cửa hàng').last().fill('Điện Thoại')
  await expect(close).toBeDisabled()
  await page.getByLabel('Tên cửa hàng').last().fill('Điện Thoại Sao')
  await expectNoHorizontalScroll(page)
  await shot(page, 'm2-6-settings')
  await close.click()
  await expect(page.getByText('Cửa hàng đã đóng, chỉ xem được.')).toBeVisible()
  await page.getByRole('button', { name: 'Chọn cửa hàng' }).click()
  await expect(
    page.getByRole('dialog').getByRole('link', { name: /Điện Thoại Sao/ }),
  ).toContainText('Đã đóng')
})
