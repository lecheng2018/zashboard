import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import http, { createServer } from 'node:http'
import { resolve } from 'node:path'
import { connectBrowser, sleep, waitFor } from './lib/cdp.mjs'
import { launchChrome } from './lib/chrome.mjs'
import { findFreePort } from './lib/ports.mjs'

const root = resolve(import.meta.dirname, '..')
await mkdir(resolve(root, '.cache'), { recursive: true })
const dir = await mkdtemp(resolve(process.env.TMPDIR || root, 'manager-test-'))
const corePort = await findFreePort()
const port = await findFreePort()
const mixedPort = await findFreePort()
const token = randomBytes(24).toString('hex')
const coreToken = randomBytes(24).toString('hex')
const config = resolve(dir, 'config.yaml')
const url = `http://127.0.0.1:${port}`
const children = []
let logs = ''
let chrome
let browser
const fixture = createServer((req, res) => {
  if (req.url === '/subscription') {
    res.end('proxies:\n  - name: TestNode\n    type: http\n    server: 127.0.0.1\n    port: 1\n')
  } else if (req.url === '/rules') {
    res.end('payload:\n  - +.category-test.invalid\n')
  } else if (req.url === '/hold') {
    res.writeHead(200, { 'Content-Type': 'text/plain' })
    res.write('connection stays open')
  } else {
    res.end('direct-traffic-ok')
  }
})
await new Promise((done) => fixture.listen(0, '127.0.0.1', done))
const fixtureURL = `http://127.0.0.1:${fixture.address().port}`
const customURL = `http://manager-test.invalid:${fixture.address().port}/`
const categoryURL = `http://category-test.invalid:${fixture.address().port}/`
const original = `# original configuration must survive\nmixed-port: ${mixedPort}\nallow-lan: false\nmode: rule\nlog-level: warning\nexternal-controller: 127.0.0.1:${corePort}\nsecret: ${coreToken}\ndns:\n  enable: false\nhosts:\n  manager-test.invalid: 127.0.0.1\n  category-test.invalid: 127.0.0.1\ntun:\n  enable: false\nprofile:\n  store-selected: false\nproxy-groups:\n  - name: Main\n    type: select\n    proxies: [DIRECT, REJECT]\nrules:\n  - MATCH,DIRECT\n`
const start = (binary, args) => {
  const child = spawn(binary, args, { cwd: root, stdio: ['ignore', 'pipe', 'pipe'] })
  children.push(child)
  child.stdout.on('data', (data) => (logs += data))
  child.stderr.on('data', (data) => (logs += data))
  child.on('error', (error) => (logs += error.message))
  return child
}
const stop = async (child) => {
  if (!child || child.exitCode !== null) return
  child.kill()
  await Promise.race([new Promise((done) => child.once('exit', done)), sleep(3000)])
  if (child.exitCode === null) child.kill('SIGKILL')
}
const request = async (path, body, expected = 200) => {
  const response = await fetch(url + path, {
    method: body === undefined ? 'GET' : 'POST',
    headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
    signal: AbortSignal.timeout(60000),
  })
  const text = await response.text()
  assert.equal(response.status, expected, `${path}: ${text}`)
  return text ? JSON.parse(text) : undefined
}
const state = () => request('/manager/state')
const update = async (action, model, expected = 200) => {
  const current = await state()
  return request(`/manager/${action}`, { revision: current.revision, model }, expected)
}
const ready = async (endpoint, secret) => {
  assert.notEqual(
    await waitFor(
      async () => {
        try {
          return (await fetch(endpoint, { headers: { Authorization: `Bearer ${secret}` } })).ok
        } catch {
          return false
        }
      },
      { timeout: 20000 },
    ),
    null,
    `service did not start: ${logs}`,
  )
}
const traffic = (target) =>
  new Promise((done, reject) => {
    const req = http.get(
      {
        host: '127.0.0.1',
        port: mixedPort,
        path: target,
        headers: { Host: new URL(target).host },
        timeout: 5000,
      },
      (res) => {
        let body = ''
        res.on('data', (data) => (body += data))
        res.on('end', () => done({ status: res.statusCode, body }))
      },
    )
    req.on('error', reject)
    req.on('timeout', () => req.destroy(new Error('proxy request timed out')))
  })
const startCore = () =>
  start(resolve(process.env.MIHOMO_BIN || resolve(root, '.tools/mihomo')), [
    '-d',
    dir,
    '-f',
    config,
  ])
const startManager = () =>
  start(resolve(process.env.MANAGER_BIN || resolve(root, '.tools/zashboard-manager')), [
    '-listen',
    `127.0.0.1:${port}`,
    '-config',
    config,
    '-workdir',
    dir,
    '-controller',
    `http://127.0.0.1:${corePort}`,
    '-token-file',
    resolve(dir, 'manager-token'),
    '-core-token-file',
    resolve(dir, 'core-token'),
    '-mihomo',
    resolve(process.env.MIHOMO_BIN || resolve(root, '.tools/mihomo')),
    '-ui',
    resolve(root, 'dist'),
  ])

try {
  await writeFile(config, original, { mode: 0o600 })
  await writeFile(resolve(dir, 'manager-token'), token, { mode: 0o600 })
  await writeFile(resolve(dir, 'core-token'), coreToken, { mode: 0o600 })
  let core = startCore()
  await ready(`http://127.0.0.1:${corePort}/version`, coreToken)
  let manager = startManager()
  await ready(url + '/manager/state', token)
  assert.equal((await fetch(url + '/manager/state')).status, 401)
  assert.equal(
    (
      await fetch(url + '/manager/state', {
        headers: { Authorization: `Bearer ${token}`, Origin: 'http://untrusted.invalid' },
      })
    ).status,
    403,
  )
  assert.ok((await request('/version')).meta)
  await new Promise((done, reject) => {
    const socket = new WebSocket(url.replace('http:', 'ws:') + '/connections?token=' + token)
    const timer = setTimeout(() => {
      socket.close()
      reject(new Error('WebSocket proxy timed out'))
    }, 5000)
    socket.addEventListener(
      'message',
      (event) => {
        try {
          assert.equal(typeof JSON.parse(event.data).downloadTotal, 'number')
          clearTimeout(timer)
          socket.close()
          done()
        } catch (error) {
          clearTimeout(timer)
          socket.close()
          reject(error)
        }
      },
      { once: true },
    )
    socket.addEventListener('error', reject, { once: true })
  })
  assert.equal((await traffic(fixtureURL)).body, 'direct-traffic-ok')
  assert.equal((await traffic(customURL)).body, 'direct-traffic-ok')
  assert.equal((await traffic(categoryURL)).body, 'direct-traffic-ok')
  let model = (await state()).model
  model.providers.Subscription = {
    type: 'http',
    url: fixtureURL + '/subscription',
    path: './providers/subscription.yaml',
    interval: 3600,
    'health-check': { enable: false },
  }
  model.groups.push({
    name: 'Managed',
    type: 'select',
    proxies: ['REJECT', 'DIRECT'],
    use: ['Subscription'],
  })
  model.ruleProviders.Category = {
    type: 'http',
    behavior: 'domain',
    format: 'yaml',
    url: fixtureURL + '/rules',
    path: './rules/category.yaml',
    interval: 3600,
  }
  model.rules.push({
    type: 'DOMAIN-SUFFIX',
    value: 'manager-test.invalid',
    target: 'Managed',
    enabled: true,
  })
  model.categories.push({ name: 'AI', provider: 'Category', target: 'REJECT', enabled: true })
  await update('draft', model)
  assert.equal(await readFile(config, 'utf8'), original, 'draft changed running config')
  const saved = await state()
  assert.ok(saved.dirty)
  assert.match((await update('preview', model)).yaml, /DOMAIN-SUFFIX,manager-test.invalid,Managed/)
  await update('apply', model)
  assert.ok(!(await state()).dirty)
  assert.ok((await request('/providers/proxies')).providers.Subscription)
  assert.ok((await request('/proxies')).proxies.Managed)
  assert.ok(
    (await request('/rules')).rules.some(
      (rule) => rule.payload === 'manager-test.invalid' && rule.proxy === 'Managed',
    ),
  )
  assert.ok((await traffic(customURL)).status >= 400)
  assert.ok((await traffic(categoryURL)).status >= 400)
  console.log('PASS real Mihomo: provider/group/category/custom routing and real rejected traffic')

  const applied = await readFile(config, 'utf8')
  const invalid = structuredClone(model)
  invalid.groups.push({ name: 'Bad', type: 'not-a-real-type', proxies: ['DIRECT'] })
  await update('apply', invalid, 422)
  assert.equal(await readFile(config, 'utf8'), applied, 'failed validation changed file')
  const broken = structuredClone(model)
  delete broken.providers.Subscription
  await update('draft', broken, 400)
  await update('rollback', model)
  assert.equal(await readFile(config, 'utf8'), original)
  await update('apply', model)
  await stop(core)
  core = startCore()
  await ready(`http://127.0.0.1:${corePort}/version`, coreToken)
  assert.ok((await traffic(customURL)).status >= 400)
  await stop(manager)
  manager = startManager()
  await ready(url + '/manager/state', token)
  assert.equal((await state()).model.categories[0].name, 'AI')
  const withoutProvider = structuredClone(model)
  withoutProvider.groups.find((group) => group.name === 'Managed').use = []
  delete withoutProvider.providers.Subscription
  await update('draft', withoutProvider)
  assert.ok(
    !Object.hasOwn((await state()).model.providers, 'Subscription'),
    'draft reintroduced a deleted provider',
  )
  await update('apply', withoutProvider)
  assert.ok(!(await request('/providers/proxies')).providers.Subscription)
  await update('apply', model)
  console.log('PASS provider deletion after removing references')
  console.log(
    'PASS validation rejection, reference protection, rollback, core and manager restart persistence',
  )

  const current = await state()
  await writeFile(config, (await readFile(config, 'utf8')) + '\n# external change\n')
  assert.ok((await state()).conflict)
  await request('/manager/draft', { revision: current.revision, model }, 409)
  await update('import', model)
  assert.ok(!(await state()).conflict)
  model = (await state()).model
  assert.equal(model.rules.length, 0)
  const stale = await state()
  await update('draft', model)
  await request('/manager/draft', { revision: stale.revision, model }, 409)
  console.log('PASS external modification and stale-tab conflict protection')

  model.groups.push(
    { name: 'ProviderOnly', type: 'select', use: ['Subscription'] },
    { name: 'AnotherProviderGroup', type: 'select', proxies: ['DIRECT'], use: ['Subscription'] },
    {
      name: 'AutomaticProviders',
      type: 'select',
      proxies: ['DIRECT'],
      'include-all-providers': true,
    },
  )
  await update('apply', model)

  const debuggingPort = await findFreePort()
  chrome = await launchChrome({
    port: debuggingPort,
    args: ['--no-sandbox', '--disable-dev-shm-usage'],
  })
  browser = await connectBrowser(debuggingPort)
  const page = await browser.newPage()
  const backend = {
    uuid: 'manager-test',
    type: 'clash',
    protocol: 'http',
    host: '127.0.0.1',
    port: String(port),
    password: token,
    secondaryPath: '',
    label: 'Manager test',
  }
  await page.call('Page.addScriptToEvaluateOnNewDocument', {
    source: `localStorage.clear();localStorage.setItem('config/language','en-US');localStorage.setItem('setup/api-list',${JSON.stringify(JSON.stringify([backend]))});localStorage.setItem('setup/active-uuid','manager-test');window.confirm=()=>true;`,
  })
  await page.goto(url + '/ui/#/manager?domain=shortcut.test')
  assert.notEqual(
    await waitFor(() =>
      page.evaluate(`!!document.querySelector('input[placeholder="example.com"]')`),
    ),
    null,
    'management page did not render',
  )
  assert.equal(
    await page.evaluate(`document.querySelector('input[placeholder="example.com"]').value`),
    'shortcut.test',
  )
  const click = async (text) => {
    assert.ok(
      await page.evaluate(
        `(() => { const button=[...document.querySelectorAll('button')].find(el=>el.textContent.trim()===${JSON.stringify(text)}&&!el.disabled);if(!button)return false;button.click();return true;})()`,
      ),
      `button not found: ${text}`,
    )
    await sleep(100)
  }
  const fill = (selector, value) =>
    page.evaluate(
      `(() => { const el=document.querySelector(${JSON.stringify(selector)});if(!el)throw new Error('field missing');el.value=${JSON.stringify(value)};el.dispatchEvent(new Event('input',{bubbles:true}));el.dispatchEvent(new Event('change',{bubbles:true}));})()`,
    )
  const articleAction = (name, text) =>
    page.evaluate(
      `(() => { const article=[...document.querySelectorAll('section article')].find(el=>el.querySelector('.font-medium')?.textContent.trim()===${JSON.stringify(name)});const button=[...article.querySelectorAll('button')].find(el=>el.textContent.trim()===${JSON.stringify(text)});button.click();})()`,
    )
  const waitIdle = async () => {
    assert.notEqual(
      await waitFor(() => page.evaluate(`!document.querySelector('main .loading')`)),
      null,
      'manager did not become idle',
    )
    await sleep(100)
  }
  await click('Add')
  assert.ok(
    await page.evaluate(
      `document.querySelector('section article')?.textContent.includes('shortcut.test')`,
    ),
  )
  await click('Edit')
  assert.ok(
    await page.evaluate(
      `document.querySelector('section article')?.textContent.includes('shortcut.test')`,
    ),
    'editing removed original rule',
  )
  await click('Cancel')
  assert.ok(
    await page.evaluate(
      `document.querySelector('section article')?.textContent.includes('shortcut.test')`,
    ),
  )
  await click('Save draft')
  assert.notEqual(
    await waitFor(() => page.evaluate(`!document.querySelector('main .loading')`)),
    null,
  )
  assert.notEqual(
    await waitFor(async () =>
      (await state()).model.rules.some((rule) => rule.value === 'shortcut.test'),
    ),
    null,
  )
  await click('Proxy providers')
  await click('Add')
  assert.notEqual(
    await waitFor(() => page.evaluate(`!!document.querySelector('.modal-open form')`)),
    null,
  )
  await fill('.modal-open form input', 'BrowserProvider')
  const providerGroupOptions = await page.evaluate(
    `[...document.querySelectorAll('.modal-open fieldset input')].map(el=>({name:el.value,checked:el.checked,disabled:el.disabled}))`,
  )
  for (const name of ['Managed', 'ProviderOnly', 'AnotherProviderGroup', 'AutomaticProviders'])
    assert.ok(
      providerGroupOptions.find((item) => item.name === name)?.checked,
      `${name} was not linked by default`,
    )
  assert.equal(providerGroupOptions.find((item) => item.name === 'Main').checked, false)
  assert.equal(
    providerGroupOptions.find((item) => item.name === 'AutomaticProviders').disabled,
    true,
  )
  await fill('.modal-open form input[type="url"]', fixtureURL + '/subscription')
  await page.evaluate(
    `(() => {const c=document.querySelector('.modal-open input[type="checkbox"]:not(fieldset input)');if(c.checked)c.click()})()`,
  )
  await page.evaluate(`document.querySelector('.modal-open form').requestSubmit()`)
  assert.notEqual(
    await waitFor(() => page.evaluate(`!document.querySelector('.modal-open')`)),
    null,
  )
  assert.ok(
    await page.evaluate(`document.querySelector('main').textContent.includes('BrowserProvider')`),
    'new provider not reactive',
  )
  await click('Validate and apply')
  assert.notEqual(
    await waitFor(
      async () => (await state()).model.providers.BrowserProvider && !(await state()).dirty,
    ),
    null,
    await page.evaluate(`document.querySelector('main').textContent`),
  )
  assert.ok((await request('/providers/proxies')).providers.BrowserProvider)
  await waitIdle()
  let linked = (await state()).model
  for (const name of ['Managed', 'ProviderOnly', 'AnotherProviderGroup'])
    assert.ok(linked.groups.find((group) => group.name === name).use.includes('BrowserProvider'))
  assert.ok(!linked.groups.find((group) => group.name === 'Main').use)
  assert.ok(!linked.groups.find((group) => group.name === 'AutomaticProviders').use)
  await articleAction('BrowserProvider', 'Edit')
  await page.evaluate(`document.querySelector('.modal-open input[value="Main"]').click()`)
  await page.evaluate(
    `document.querySelector('.modal-open input[value="AnotherProviderGroup"]').click()`,
  )
  await page.evaluate(`document.querySelector('.modal-open form').requestSubmit()`)
  await click('Save draft')
  await waitIdle()
  linked = (await state()).model
  assert.deepEqual(linked.groups.find((group) => group.name === 'Main').use, ['BrowserProvider'])
  assert.deepEqual(linked.groups.find((group) => group.name === 'AnotherProviderGroup').use, [
    'Subscription',
  ])
  await page.evaluate(`window.confirm=()=>false`)
  await articleAction('BrowserProvider', 'Delete')
  await click('Save draft')
  await waitIdle()
  assert.ok((await state()).model.providers.BrowserProvider, 'cancelled deletion removed provider')
  await page.evaluate(`window.confirm=()=>true`)
  await articleAction('Subscription', 'Delete')
  await click('Validate and apply')
  await waitIdle()
  linked = (await state()).model
  assert.ok(!linked.providers.Subscription)
  assert.ok(linked.groups.every((group) => !group.use?.includes('Subscription')))
  assert.ok(!(await request('/providers/proxies')).providers.Subscription)
  assert.ok((await request('/proxies')).proxies.ProviderOnly)
  await articleAction('BrowserProvider', 'Delete')
  assert.ok(
    await page.evaluate(
      `document.querySelector('main').textContent.includes('ProviderOnly') && document.querySelector('main').textContent.includes('No DIRECT fallback')`,
    ),
  )
  await click('Save draft')
  await waitIdle()
  linked = (await state()).model
  assert.deepEqual(linked.providers, {})
  assert.ok(linked.groups.every((group) => !group.use?.includes('BrowserProvider')))
  const beforeEmptyApply = await readFile(config, 'utf8')
  await click('Validate and apply')
  await waitIdle()
  assert.ok(
    await page.evaluate(
      `document.querySelector('main').textContent.includes('Mihomo configuration validation failed')`,
    ),
  )
  assert.equal(
    await readFile(config, 'utf8'),
    beforeEmptyApply,
    'empty-group failure changed running configuration',
  )
  await click('Add')
  await fill('.modal-open form input', 'Replacement')
  for (const name of ['Managed', 'ProviderOnly', 'AnotherProviderGroup', 'Main'])
    assert.ok(
      await page.evaluate(`document.querySelector('.modal-open input[value="${name}"]').checked`),
      `${name} was not relinked`,
    )
  await fill('.modal-open form input[type="url"]', fixtureURL + '/subscription')
  await page.evaluate(
    `(() => {const c=document.querySelector('.modal-open input[type="checkbox"]:not(fieldset input)');if(c.checked)c.click()})()`,
  )
  await page.evaluate(`document.querySelector('.modal-open form').requestSubmit()`)
  await click('Validate and apply')
  await waitIdle()
  linked = (await state()).model
  for (const name of ['Managed', 'ProviderOnly', 'AnotherProviderGroup', 'Main'])
    assert.deepEqual(linked.groups.find((group) => group.name === name).use, ['Replacement'])
  assert.ok((await request('/providers/proxies')).providers.Replacement)
  assert.ok((await request('/proxies')).proxies.ProviderOnly)
  console.log(
    'PASS browser: automatic provider links, bulk edit, cancelled delete, cascading unlink, empty-group safety and replacement apply',
  )
  await page.screenshot(resolve(root, '.cache/manager-desktop.png'))
  await page.call('Emulation.setDeviceMetricsOverride', {
    width: 390,
    height: 844,
    deviceScaleFactor: 1,
    mobile: true,
  })
  await sleep(300)
  await page.screenshot(resolve(root, '.cache/manager-mobile.png'))
  assert.ok(
    await page.evaluate(`document.documentElement.scrollWidth<=window.innerWidth`),
    'mobile horizontal overflow',
  )
  await click('Domain and IP routing')
  assert.ok(
    await page.evaluate(
      `document.querySelector('section article')?.textContent.includes('shortcut.test')`,
    ),
  )
  await click('Edit')
  await fill('section form input[placeholder="example.com"]', 'edited-shortcut.test')
  await page.evaluate(`document.querySelector('section form').requestSubmit()`)
  assert.ok(
    await page.evaluate(
      `document.querySelectorAll('section article').length===1 && document.querySelector('section article').textContent.includes('edited-shortcut.test')`,
    ),
  )
  await click('Categories')
  await fill('section form input', 'Browser AI')
  await page.evaluate(
    `(() => {const select=document.querySelector('section form select');select.value='Category';select.dispatchEvent(new Event('change',{bubbles:true}));})()`,
  )
  await page.evaluate(`document.querySelector('section form').requestSubmit()`)
  assert.ok(
    await page.evaluate(
      `document.querySelector('section article')?.textContent.includes('Browser AI')`,
    ),
  )
  await click('Validate and apply')
  assert.notEqual(
    await waitFor(async () =>
      (await state()).model.categories.some((item) => item.name === 'Browser AI'),
    ),
    null,
  )
  assert.notEqual(
    await waitFor(() => page.evaluate(`!document.querySelector('main .loading')`)),
    null,
  )
  await page.call('Emulation.setDeviceMetricsOverride', {
    width: 1440,
    height: 900,
    deviceScaleFactor: 1,
    mobile: false,
  })
  await page.evaluate(`location.hash='#/connections'`)
  const hold = http.get(
    {
      host: '127.0.0.1',
      port: mixedPort,
      path: fixtureURL.replace('127.0.0.1', 'localhost') + '/hold',
      headers: { Host: `localhost:${fixture.address().port}` },
    },
    (res) => res.resume(),
  )
  hold.on('error', () => {})
  try {
    assert.notEqual(
      await waitFor(() =>
        page.evaluate(
          `!![...document.querySelectorAll('tbody tr.cursor-pointer')].find(el=>el.textContent.includes('localhost'))`,
        ),
      ),
      null,
      'live domain connection did not appear',
    )
    await page.evaluate(
      `[...document.querySelectorAll('tbody tr.cursor-pointer')].find(el=>el.textContent.includes('localhost')).click()`,
    )
    assert.notEqual(
      await waitFor(() =>
        page.evaluate(
          `!![...document.querySelectorAll('.modal-open button')].find(el=>el.textContent.trim()==='Create routing rule for this domain')`,
        ),
      ),
      null,
      'domain shortcut button missing: ' +
        (await page.evaluate(`document.querySelector('.modal-open')?.textContent`)),
    )
    await click('Create routing rule for this domain')
    assert.notEqual(
      await waitFor(() =>
        page.evaluate(
          `document.querySelector('input[placeholder="example.com"]')?.value==='localhost'`,
        ),
      ),
      null,
    )
  } finally {
    hold.destroy()
  }
  await page.close()
  console.log(
    'PASS browser: connection shortcut, rule add/edit/cancel, provider and category add, draft and real apply, desktop/mobile layout',
  )
  console.log('All manager integration checks passed')
} catch (error) {
  console.error(logs.slice(-12000))
  throw error
} finally {
  browser?.close()
  await chrome?.close()
  for (const child of children.reverse()) await stop(child)
  fixture.closeAllConnections()
  await new Promise((done) => fixture.close(done))
  await rm(dir, { recursive: true, force: true })
}
