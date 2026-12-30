import { test, expect } from '@playwright/test'
import { origin } from './client.mjs'
import { wikiFixture, signIn } from './wiki-fixture.mjs'

test('知识库菜单对齐、授权日期和设置无修改退出', async ({ page }) => {
  const { api, kb, browser } = await wikiFixture()
  try {
    await signIn(page)
    await page.goto(origin + '/platform/knowledge-bases')
    const card = page.locator('.kb-card').filter({ hasText: kb.name })
    await card.hover()
    await card.locator('.more-wrap').click()
    const access = page.getByRole('button', { name: '访问权限', exact: true })
    await expect.poll(() => access.evaluate(button => {
      const icon = button.querySelector('svg')
      const offset = icon.getBoundingClientRect().left - button.getBoundingClientRect().left
      return Math.abs(offset - parseFloat(getComputedStyle(button).paddingLeft))
    })).toBeLessThanOrEqual(1)
    await expect(access.locator('svg.lucide')).toBeVisible()
    await expect(access.locator('.t-button__text')).toHaveCSS('gap', '8px')
    await access.click()
    const tabs = page.locator('.permission-tabs')
    for (const name of ['角色授权', '用户授权']) {
      const item = tabs.locator('.t-radio-button').filter({ hasText: name })
      await item.click()
      await expect(item.locator('input')).toBeChecked()
      for (const field of ['生效时间', '有效至']) {
        await expect(page.locator('.time-row input[aria-label="' + field + '"]')).toBeVisible()
      }
    }
    await page.keyboard.press('Escape')
    await expect(tabs).toBeHidden()
    await page.goto(browser)
    await page.locator('.kb-settings-button:visible').first().click()
    const dialog = page.getByRole('dialog', { name: '知识库设置' })
    await expect(dialog.getByRole('button', { name: '保存并关闭' })).toBeEnabled()
    await dialog.locator('.close-btn').first().click()
    await expect(dialog).toBeHidden()
    await page.getByRole('tab', { name: '文档更新' }).click()
    const icon = page.locator('.t-empty__image .app-empty-icon')
    await expect(icon).toHaveCSS('width', '24px')
    await expect(page.locator('.t-empty__image')).toHaveCSS('width', '64px')
  } finally {
    await api('DELETE', '/knowledge-bases/' + kb.id, undefined, [200, 202])
  }
})

test('窄屏知识库标题和工具同排，Wiki 目录与正文互相切换', async ({ page }) => {
  const { api, kb, browser } = await wikiFixture()
  try {
    await signIn(page)
    await page.goto(browser)
    const sidebar = page.locator('.wiki-sidebar')
    const reader = page.locator('.wiki-content')
    const toggle = page.locator('.wiki-directory-tools button').first()
    await expect(sidebar.locator('input').first()).toBeVisible()
    await expect(reader).toBeVisible()
    await expect(toggle).toBeHidden()
    for (const width of [320, 390, 900]) {
      await page.setViewportSize({ width, height: 844 })
      await expect(toggle).toBeVisible()
      await expect(sidebar).toBeHidden()
      await expect(reader).toBeVisible()
      const heading = page.locator('.document-title-row')
      await expect.poll(() => heading.evaluate(row => {
        const center = selector => {
          const box = row.querySelector(selector).getBoundingClientRect()
          return box.top + box.height / 2
        }
        return Math.abs(center('.document-breadcrumb') - center('.kb-title-actions'))
      })).toBeLessThan(2)
      expect(await heading.evaluate(row => row.scrollWidth - row.clientWidth)).toBeLessThanOrEqual(1)
      const updates = heading.getByRole('tab', { name: '文档更新' }).getByText('文档更新')
      await expect(updates).toBeVisible()
      expect(await updates.evaluate(el => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(1)
      await toggle.click()
      await expect(sidebar.locator('input').first()).toBeVisible()
      await expect(reader).toBeHidden()
      await expect(sidebar.locator('.wiki-tab .t-button__text').first()).toHaveCSS('gap', '6px')
      await sidebar.locator('.wiki-nav-item').first().click()
      await expect(sidebar).toBeHidden()
      await expect(reader.locator('.wiki-reader-title').first()).toBeVisible()
    }
  } finally {
    await api('DELETE', '/knowledge-bases/' + kb.id, undefined, [200, 202])
  }
})
