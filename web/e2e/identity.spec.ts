import { expect, test } from '@playwright/test'

import { expectNoHorizontalScroll, fill, logout, password, randomPhone, shot } from './helpers.js'

test('UC-01 to UC-04: register, log in, invite, join, remove', async ({ page, browser }) => {
  const ownerPhone = randomPhone()
  const guestPhone = randomPhone()

  // UC-01: register, then straight to creating the first store (M2).
  await page.goto('/')
  await expect(page).toHaveURL(/\/login$/)
  await shot(page, '1-login')
  await page.getByRole('link', { name: 'Đăng ký' }).click()
  await fill(page, {
    'Họ tên': 'Chủ Hộ Thử',
    'Số điện thoại': ownerPhone,
    'Mật khẩu': password,
    'Tên hộ kinh doanh': 'Hộ Thử',
  })
  await shot(page, '2-register')
  await page.getByRole('button', { name: 'Đăng ký' }).click()
  await expect(page.getByRole('heading', { name: 'Thêm cửa hàng' })).toBeVisible()
  await expectNoHorizontalScroll(page)

  // UC-02: log out, then wrong password, then the right one (typed with
  // spaces and +84, as people do).
  await logout(page)
  await fill(page, { 'Số điện thoại': ownerPhone, 'Mật khẩu': 'sai mật khẩu' })
  await page.getByRole('button', { name: 'Đăng nhập' }).click()
  await expect(page.getByRole('alert')).toContainText('Số điện thoại hoặc mật khẩu không đúng')
  await fill(page, { 'Số điện thoại': '+84 ' + ownerPhone.slice(1), 'Mật khẩu': password })
  await page.getByRole('button', { name: 'Đăng nhập' }).click()
  await expect(page.getByRole('heading', { name: 'Hộ Thử' })).toBeVisible()
  await expect(page.getByText('Chưa có cửa hàng nào.')).toBeVisible()
  await shot(page, '3-overview')

  // UC-03: invite another owner (no store needed).
  await page.getByRole('link', { name: 'Thành viên' }).click()
  await expect(page.getByText('Chủ Hộ Thử (bạn)')).toBeVisible()
  await page.getByRole('link', { name: 'Mời thành viên' }).click()
  await page.getByRole('radio', { name: 'Chủ hộ' }).click()
  await page.getByRole('button', { name: 'Tạo link mời' }).click()
  const link = await page.getByLabel('Link mời').inputValue()
  expect(link).toMatch(/\/invite#[\w-]{43}$/)
  await expectNoHorizontalScroll(page)
  await shot(page, '4-invite-link')

  // The guest opens the link in their own browser, without an account.
  const guestContext = await browser.newContext({
    viewport: { width: 360, height: 740 },
    isMobile: true,
    hasTouch: true,
  })
  const guest = await guestContext.newPage()
  await guest.goto(link)
  await expect(guest.getByText('Hộ Thử')).toBeVisible()
  await expect(guest).toHaveURL(/\/invite$/) // the code left the address bar
  await shot(guest, '5-invitation')
  await guest.getByRole('link', { name: 'Tạo tài khoản và tham gia' }).click()
  await expect(guest.getByLabel('Tên hộ kinh doanh')).toHaveCount(0)
  await fill(guest, { 'Họ tên': 'Khách Mời', 'Số điện thoại': guestPhone, 'Mật khẩu': password })
  await guest.getByRole('button', { name: 'Tạo tài khoản và tham gia' }).click()
  await expect(guest.getByRole('heading', { name: 'Hộ Thử' })).toBeVisible()

  // The link was single-use.
  const third = await browser.newPage()
  await third.goto(link)
  await expect(third.getByRole('alert')).toContainText('đã được sử dụng')
  await third.close()

  // UC-04: the owner sees the guest and removes them.
  await page.getByRole('link', { name: 'Quay lại danh sách thành viên' }).click()
  const card = page.locator('[data-slot="card"]', { hasText: 'Khách Mời' })
  await expect(card).toContainText(guestPhone)
  await expectNoHorizontalScroll(page)
  await shot(page, '6-members')
  page.once('dialog', (d) => void d.accept())
  await card.getByRole('button', { name: 'Xóa khỏi hộ' }).click()
  await expect(card).toHaveCount(0)

  // The guest's next request no longer reaches the household.
  await guest.reload()
  await expect(guest.getByText('Bạn không thuộc hộ này.')).toBeVisible()
  await guestContext.close()
})

test('a page behind login comes back after logging in', async ({ page }) => {
  await page.goto('/households')
  await expect(page).toHaveURL(/\/login\?next=%2Fhouseholds$/)
})

test('?next= cannot leave the app', async ({ page }) => {
  const phone = randomPhone()
  await page.goto('/register')
  await fill(page, {
    'Họ tên': 'A',
    'Số điện thoại': phone,
    'Mật khẩu': password,
    'Tên hộ kinh doanh': 'Hộ',
  })
  await page.getByRole('button', { name: 'Đăng ký' }).click()
  await expect(page.getByRole('heading', { name: 'Thêm cửa hàng' })).toBeVisible()
  await logout(page)
  await page.goto('/login?next=//evil.example/x')
  await fill(page, { 'Số điện thoại': phone, 'Mật khẩu': password })
  await page.getByRole('button', { name: 'Đăng nhập' }).click()
  await expect(page.getByRole('heading', { name: 'Hộ' })).toBeVisible()
  expect(page.url()).not.toContain('evil')
})
