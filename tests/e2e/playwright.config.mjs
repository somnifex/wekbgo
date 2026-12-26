import { defineConfig } from '@playwright/test'

export default defineConfig({
  workers: 1,
  timeout: 60000,
  reporter: 'list',
  use: { channel: process.env.E2E_BROWSER || 'chrome', locale: 'zh-CN', trace: 'off' },
})
