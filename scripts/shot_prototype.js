// 用本地 Edge/Chrome 给原型截图（仅本地设计校验用，不参与构建）
const path = require('node:path')
const fs = require('node:fs')

const PW = 'C:/Users/91526/.ai-manager/runtimes/node/24.21.0/node_modules/@playwright/cli/node_modules/playwright-core'
const { chromium } = require(PW)

const ROOT = path.resolve(__dirname, '..')
const FILE = 'file://' + path.join(ROOT, 'docs/prototype/agent-console.html').replace(/\\/g, '/')
const OUT = path.join(ROOT, 'docs/prototype/shots')

const SHOTS = [
  ['work', '01-workspace'],
  ['queue', '02-queue'],
  ['closed', '03-closed'],
  ['quality', '04-quality'],
  ['user', '05-user-side'],
]

;(async () => {
  fs.mkdirSync(OUT, { recursive: true })
  let browser
  for (const channel of ['msedge', 'chrome']) {
    try {
      browser = await chromium.launch({ channel })
      break
    } catch (err) {
      console.log('launch failed:', channel, err.message.split('\n')[0])
    }
  }
  if (!browser) {
    console.error('未找到可用的 Edge/Chrome')
    process.exit(1)
  }
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 }, deviceScaleFactor: 1 })
  await page.goto(FILE)
  await page.waitForTimeout(400)
  for (const [screen, name] of SHOTS) {
    await page.click(`.tabs button[data-go="${screen}"]`)
    await page.waitForTimeout(250)
    await page.screenshot({ path: path.join(OUT, `${name}.png`) })
    console.log('shot:', name)
  }
  await browser.close()
})()
