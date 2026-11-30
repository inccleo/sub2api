// Renders the real PaymentView.vue with synthetic checkout data and asserts the
// fork's protected recharge presentation: four large package cards with gifts,
// credited totals, the enterprise cooperation card, and the business QR dialog.
// No live requests, no order submission.
import assert from 'node:assert/strict'
import { createRequire } from 'node:module'
import { mkdir, writeFile, unlink } from 'node:fs/promises'
import path from 'node:path'
import { pathToFileURL } from 'node:url'

const repo = process.cwd()
const root = path.join(repo, 'frontend')
const out = process.env.EVIDENCE_DIR
const req = createRequire(path.join(root, 'package.json'))
const { createServer } = req('vite')
const vue = req('@vitejs/plugin-vue')
const { chromium } = await import(pathToFileURL(process.env.SUB2API_PLAYWRIGHT_MODULE).href)

const QR_IMAGE = process.env.QR_IMAGE_PATH
const entry = path.join(root, '.fork-payment-verify.js')
const errors = []
const captures = []
let browser, server

await mkdir(out, { recursive: true })
try {
  await writeFile(
    entry,
    `
import {createApp} from 'vue';import {createPinia} from 'pinia';import {createRouter,createWebHistory,RouterView} from 'vue-router';
import {i18n,loadLocaleMessages} from '/src/i18n/index.ts';import {apiClient} from '/src/api/client.ts';import Page from '/src/views/user/PaymentView.vue';import '/src/style.css';
const lang=new URL(location.href).searchParams.get('lang')||'zh';await loadLocaleMessages(lang);i18n.global.locale.value=lang;
window.calls=[];apiClient.defaults.adapter=async r=>{window.calls.push({method:r.method,url:r.url});let data;
if(r.url==='/payment/checkout-info')data={methods:{wxpay:{currency:'CNY',daily_limit:0,daily_used:0,daily_remaining:0,single_min:0,single_max:0,fee_rate:0,fee_rate_min:0,fee_rate_max:0,available:true}},global_min:0,global_max:0,plans:[],recharge_packages:[{amount:50,bonus:0},{amount:100,bonus:20},{amount:500,bonus:150},{amount:1000,bonus:400}],balance_disabled:false,balance_recharge_multiplier:1,subscription_usd_to_cny_rate:0,recharge_fee_rate:0,help_text:'',help_image_url:'',enterprise_qr_code_url:${JSON.stringify(QR_IMAGE)},stripe_publishable_key:'',recharge_bonus_tiers:[],recharge_bonus_mode:'bonus',recharge_bonus_notice:''};
else if(r.url==='/lottery/pools')data={enabled:false,pools:[]};
else if(r.url==='/payment/coupons')data={items:[],total:0,page:1,page_size:100};
else throw Error('Unexpected payment fixture request '+r.method+' '+r.url);
return {config:r,status:200,statusText:'OK',headers:{},data:{code:0,data}}};
const router=createRouter({history:createWebHistory(),routes:[{path:'/:pathMatch(.*)*',component:Page}]});createApp(RouterView).use(createPinia()).use(router).use(i18n).mount('#app');
`,
    { flag: 'wx' }
  )
  process.chdir(root)
  browser = await chromium.launch({
    headless: true,
    executablePath: process.env.CHROME_PATH,
    args: ['--no-sandbox'],
  })
  server = await createServer({
    root,
    configFile: false,
    envFile: false,
    resolve: { alias: { '@': path.join(root, 'src') } },
    plugins: [
      {
        name: 'fork-payment-verify',
        enforce: 'pre',
        load(id) {
          if (id.endsWith('/src/stores/auth.ts'))
            return 'export const useAuthStore=()=>({user:{id:99999,username:"Synthetic user",balance:10},isAdmin:false,refreshUser:async()=>{}})'
          if (id.endsWith('/src/stores/subscriptions.ts'))
            return 'export const useSubscriptionStore=()=>({activeSubscriptions:[],fetchActiveSubscriptions:async()=>{}})'
          if (id.endsWith('/src/stores/index.ts'))
            return 'export const useAppStore=()=>({cachedPublicSettings:{subscription_enabled:false},contactInfo:"contact@example.com",showError:message=>{throw Error(message)},showInfo:()=>{},showWarning:()=>{}})'
          if (id.endsWith('/src/components/layout/AppLayout.vue'))
            return '<template><main class="mx-auto max-w-5xl p-5"><slot /></main></template>'
        },
        configureServer(vite) {
          vite.middlewares.use((r, s, next) => {
            if (!r.url?.startsWith('/purchase')) return next()
            s.setHeader('Content-Type', 'text/html')
            s.end(
              '<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><div id="app"></div><script type="module" src="/.fork-payment-verify.js"></script>'
            )
          })
        },
      },
      (vue.default || vue)(),
    ],
    server: { host: '127.0.0.1', port: 4197, strictPort: true },
    optimizeDeps: { entries: [], include: ['vue', 'pinia', 'vue-router', 'vue-i18n', 'axios'] },
  })
  await server.listen()

  for (const lang of ['zh', 'en']) {
    const page = await browser.newPage({ viewport: { width: 1440, height: 1000 }, timezoneId: 'UTC' })
    page.on('pageerror', (e) => errors.push(e.message))
    await page.route('**/*', (route) =>
      new URL(route.request().url()).origin === 'http://127.0.0.1:4197' ? route.continue() : route.abort()
    )
    await page.goto('http://127.0.0.1:4197/purchase?lang=' + lang, { waitUntil: 'networkidle' })

    // --- 1. Four large package cards, with gifts and credited totals ---
    const cards = page.locator('[data-testid^="quick-amount-"]')
    assert.equal(await cards.count(), 4, `expected 4 package cards, got ${await cards.count()}`)
    const expected = [
      { amount: 50, gift: 0, credited: 50 },
      { amount: 100, gift: 20, credited: 120 },
      { amount: 500, gift: 150, credited: 650 },
      { amount: 1000, gift: 400, credited: 1400 },
    ]
    const seen = []
    for (const exp of expected) {
      const card = page.locator(`[data-testid="quick-amount-${exp.amount}"]`)
      await card.waitFor()
      const text = await card.innerText()
      const flat = text.replace(/,/g, '')
      assert.ok(flat.includes(String(exp.amount)), `card ${exp.amount} missing amount`)
      if (exp.gift > 0) {
        assert.ok(
          text.includes(String(exp.gift)),
          `card ${exp.amount} missing gift ${exp.gift}, got: ${JSON.stringify(text)}`
        )
      }
      // Credited total uses "到账 {amount}" / "Receive {amount}" -> "$1400.00".
      assert.ok(
        text.includes(exp.credited.toFixed(2)),
        `card ${exp.amount} missing credited total ${exp.credited.toFixed(2)}, got: ${JSON.stringify(text)}`
      )
      // Large card layout preserved.
      const box = await card.boundingBox()
      assert.ok(box && box.height >= 150, `card ${exp.amount} is not a large card (h=${box?.height})`)
      // Card must be rendered as one of the four large package cards.
      assert.ok(
        (await card.getAttribute('aria-label')) !== null,
        `card ${exp.amount} lost its accessible label`
      )
      seen.push({ amount: exp.amount, gift: exp.gift, credited: exp.credited })
    }

    // --- 2. Selecting a package shows the right credited amount ---
    await page.locator('[data-testid="quick-amount-100"]').click()
    const creditedRow = page.locator('[data-testid="recharge-credited-row"]')
    await creditedRow.waitFor()
    const creditedText = await creditedRow.innerText()
    assert.ok(
      creditedText.includes('120'),
      `credited row for package 100 should show 120, got: ${JSON.stringify(creditedText)}`
    )

    // --- 3. Enterprise cooperation card + contact button ---
    const contactButton = page.getByRole('button', { name: /联系商务|Contact sales/i }).first()
    await contactButton.waitFor()
    const cardText = await page.locator('body').innerText()
    assert.ok(
      /企业合作|Enterprise cooperation/.test(cardText),
      'enterprise cooperation card is missing'
    )
    const cardsFile = `fork-payment-cards-${lang}.png`
    await page.screenshot({ path: path.join(out, cardsFile), fullPage: true })
    captures.push(cardsFile)

    // --- 4. Business QR dialog loads the configured image ---
    await contactButton.click()
    const dialog = page.getByRole('dialog')
    await dialog.waitFor()
    const qr = dialog.locator('img')
    await qr.waitFor()
    const qrSrc = await qr.getAttribute('src')
    assert.ok(qrSrc && qrSrc.length > 0, 'QR image has no src')
    const qrLoaded = await qr.evaluate((el) => el.complete && el.naturalWidth > 0)
    assert.ok(qrLoaded, 'QR image failed to load')
    const qrDims = await qr.evaluate((el) => ({ w: el.naturalWidth, h: el.naturalHeight }))
    const file = `fork-payment-${lang}.png`
    await page.screenshot({ path: path.join(out, file), fullPage: true })
    captures.push(file)

    await page.close()
    console.log(`[${lang}] packages OK`, JSON.stringify(seen), 'qr', JSON.stringify(qrDims), 'src', qrSrc)
  }

  // No order was ever submitted.
  await writeFile(
    path.join(out, 'evidence.json'),
    JSON.stringify(
      {
        synthetic: true,
        liveRequests: 0,
        paymentOrdersCreated: 0,
        packages: [
          { amount: 50, gift: 0, credited: 50 },
          { amount: 100, gift: 20, credited: 120 },
          { amount: 500, gift: 150, credited: 650 },
          { amount: 1000, gift: 400, credited: 1400 },
        ],
        enterpriseContact: 'present',
        qrDialog: 'present',
        errors,
        captures,
      },
      null,
      2
    )
  )
  assert.deepEqual(errors, [])
} catch (error) {
  await writeFile(path.join(out, 'failure.json'), JSON.stringify({ error: String(error), errors }, null, 2))
  for (const c of browser?.contexts() || [])
    for (const p of c.pages()) {
      await p.screenshot({ path: path.join(out, 'failure.png'), fullPage: true })
      await writeFile(path.join(out, 'failure.txt'), await p.locator('body').innerText())
    }
  throw error
} finally {
  await browser?.close()
  await server?.close()
  await unlink(entry)
}
