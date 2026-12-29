// Run only on the disposable loopback fixture created by scripts/smoke.py.
const { chromium } = require('playwright-core')
const assert = require('node:assert/strict')
const origin = 'http://127.0.0.1:' + Number(process.argv[2])
const views = [
    // Width, height, left, right, top, bottom. Include asymmetric and already inset viewports.
    [461,678,0,84,0,34], [678,461,0,84,0,34], [669,951,0,0,82,34], [951,669,0,82,0,34],
    [951,669,84,0,0,34], [951,587,0,82,0,34], [382,580], [594,368], [669,867], [951,585]
]

async function test(browser) {
    const page = await browser.newPage({ hasTouch:true, isMobile:true, locale:'zh-CN', serviceWorkers:'block' })
    const client = await page.context().newCDPSession(page)
    const errors = []
    let calls = 0
    page.on('pageerror', e => errors.push(e.message))
    await page.route('**/*', route => {
        const url = new URL(route.request().url())
        if (url.origin !== origin) return route.abort()
        if (url.pathname.startsWith('/api/')) calls++
        return route.continue()
    })
    const resize = async ([width,height,left=0,right=0,top=0,bottom=0]) => {
        await client.send('Emulation.setSafeAreaInsetsOverride', {insets:{left,right,top,bottom}})
        await page.setViewportSize({width,height})
        await page.waitForTimeout(250)
    }
    await resize(views[3])
    await page.goto(origin)
    await page.locator('[autocomplete=username]').fill('testa')
    await page.locator('[autocomplete=current-password]').fill('Fake-test-only-2027')
    await page.locator('form button:not([type=button])').tap()
    const active = page.locator('.page-current')
    await active.locator('.mobile-overview-dashboard').waitFor()
    for (const path of ['/', '/statistic/transaction', '/family/报表', '/family/明细', '/transaction/add']) {
        if (path !== '/') await page.evaluate(path => document.querySelector('.view-main').f7View.router.navigate(encodeURI(path)), path)
        await page.waitForTimeout(1000)
        const date = active.locator('.period input[type=month]')
        if (path.startsWith('/family/')) {
            await active.locator('.period button').last().click()
            await page.waitForTimeout(700)
            assert.match(await date.inputValue(), /^\d{4}-\d{2}$/)
        }
        const memo = active.locator('textarea').first()
        if (path === '/transaction/add') await memo.fill('模拟草稿')
        const before = calls
        for (const size of views) {
            const [w,h,left=0,right=0,top=0] = size
            await resize(size)
            const bounds = async selector => {
                const box = await active.locator(selector).first().boundingBox()
                assert(box && box.x >= left-1 && box.x+box.width <= w-right+1, path+' '+size+' '+selector+' '+JSON.stringify(box))
                return box
            }
            await bounds('.page-content')
            if (path === '/') {
                const card = await bounds('.home-summary-card')
                const periods = await bounds('.mobile-overview-dashboard-item .list')
                if (w < h) assert(periods.y >= card.y+card.height-1)
            } else if (path === '/statistic/transaction') {
                const pie = await bounds('.statistics-pie-chart svg')
                const legend = await bounds('.pie-chart-toolbox-info')
                const bar = await bounds('.toolbar')
                const menu = await bounds('.navbar .right')
                assert(menu.y>=top-1 && pie.width<=401 && Math.abs(pie.width-pie.height)<1)
                assert(Math.max(pie.y+pie.height, legend.y+legend.height) < bar.y-8, 'pie clipping '+size)
            } else if (path.startsWith('/family/')) {
                await bounds('.period input')
                assert.equal(await date.evaluate(e => {
                    const s=getComputedStyle(e)
                    return s.textAlign==='center' && s.paddingTop===s.paddingBottom &&
                        Math.abs(e.clientHeight-2*parseFloat(s.paddingTop)-parseFloat(s.lineHeight))<1
                }), true)
            } else {
                const save = await bounds('.navbar [aria-label="保存"]')
                assert(save.y>=top-1)
                assert.equal(await memo.inputValue(),'模拟草稿')
            }
        }
        assert.equal(calls,before,path+' resize requests')
        console.log(path,views.length,'sizes OK')
    }
    assert.deepEqual(errors,[])
}

;(async () => {
    const browser = await chromium.launch({args:['--no-proxy-server']})
    try { await test(browser) } finally { await browser.close() }
})()
