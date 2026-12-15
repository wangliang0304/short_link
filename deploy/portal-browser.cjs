const {chromium}=require('playwright'), assert=require('node:assert/strict');
(async()=>{
 const browser=await chromium.launch({args:['--no-sandbox']});
 try{
 const ctx=await browser.newContext({permissions:['clipboard-read','clipboard-write']});
 const admin='https://s-admin.jokertest.eu.cc',home='https://s.jokertest.eu.cc';
 await ctx.route('**/*',async route=>{
 const req=route.request(),url=new URL(req.url()),staff=url.origin===admin;
 if(!staff&&url.origin!==home)return route.abort()
 const headers={...req.headers()};if(staff)headers['X-Admin']='test';
 const res=await fetch('http://127.0.0.1:'+(staff?28085:28084)+url.pathname+url.search,{headers,method:req.method(),body:req.postData()||undefined})
 await route.fulfill({status:res.status,headers:Object.fromEntries(res.headers),body:Buffer.from(await res.arrayBuffer())})
 })
 const a=await ctx.newPage(),p=await ctx.newPage()
 for(const t of [a,p]){t.setDefaultTimeout(4500);t.on('pageerror',e=>console.error(e.message))}
 await a.goto(admin+'/members/')
 async function issue(name,kind){
 await a.getByRole('button',{name,exact:true}).click();
 if(kind)await a.selectOption('#kind select',kind)
 await a.click('#issue button');await a.waitForSelector('#codes[open]');const code=await a.inputValue('#plain');await a.click('#codes button:last-child');return code
 }
 const invite=await issue('邀请码')
 const custom=await issue('兑换码','custom')
 const random=await issue('兑换码','random')
 await p.goto(home)
 await p.click('#signup');await p.fill('[name=username]','u'+Date.now());await p.fill('[name=password]',require('crypto').randomUUID());await p.fill('[name=inviteCode]',invite);await p.click('#enter')
 await p.waitForSelector('#work:visible')
 await p.fill('[name=target]','https://example.org/test')
 await p.fill('[name=remark]','保留备注')
 await p.selectOption('[name=term]','permanent')
 await p.selectOption('[name=mode]','custom')
 await p.fill('[name=customCode]','U'+Date.now())
 async function redeem(code){
 await p.locator('#hint').getByText('已有兑换码').click()
 await p.fill('[name=code]',code);await p.click('#redeem button');await p.waitForSelector('dialog[open]',{state:'hidden'})
 }
 await redeem(random)
 assert(await p.isVisible('#generate'))
 await p.click('#generate');await p.waitForSelector('#quotaModal[open]')
 assert.match(await p.innerText('#quotaMessage'),/长期自定义额度不足/)
 await p.locator('#quotaModal button').first().click()
 await redeem(custom)
 assert.equal(await p.inputValue('[name=remark]'),'保留备注')
 await p.click('#generate');await p.waitForSelector('#copy')
 await p.click('#copy')
 assert.equal(await p.evaluate(()=>navigator.clipboard.readText()),await p.innerText('#result a'))
 await p.setViewportSize({width:390,height:844})
 assert(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
 // Used trial still leaves the create action available, with an explicit dialog.
 await p.selectOption('[name=term]','trial_7d')
 await p.selectOption('[name=mode]','random')
 await p.click('#generate');await p.waitForSelector('#copy')
 await p.click('#generate');await p.waitForSelector('#quotaModal[open]')
 assert.match(await p.innerText('#quotaMessage'),/体验额度已用完/)
 await p.locator('#quotaModal button').first().click()
 // Redeemed random quota creates a permanent link without spending custom quota.
 await p.selectOption('[name=term]','permanent')
 await p.click('#generate');await p.waitForSelector('#copy')
 assert.match(await p.innerText('#result'),/已扣 1 条长期随机额度/)
 await p.click('#generate');await p.waitForSelector('#quotaModal[open]')
 assert.match(await p.innerText('#quotaMessage'),/长期随机额度不足/)
 assert(await p.isVisible('#generate'))
 await p.locator('#quotaModal button').first().click()
 // Upgrade the existing trial: missing quota opens the purchase dialog.
 p.on('dialog',dialog=>dialog.accept())
 const trialRow=p.locator('tr').filter({has:p.getByRole('button',{name:'转为长期',exact:true})})
 const trialURL=await trialRow.locator('a').getAttribute('href')
 await trialRow.getByRole('button',{name:'转为长期',exact:true}).click()
 await p.waitForSelector('#quotaModal[open]')
 assert.match(await p.innerText('#quotaMessage'),/长期随机额度不足/)
 await p.locator('#quotaModal button').first().click()
 const upgradeCode=await issue('兑换码','random')
 await redeem(upgradeCode)
 await trialRow.getByRole('button',{name:'转为长期',exact:true}).click()
 await p.getByRole('button',{name:'转为长期',exact:true}).waitFor({state:'hidden'})
 const upgraded=p.locator('tr').filter({has:p.locator('a').filter({hasText:trialURL})})
 assert.match(await upgraded.innerText(),/长期/)
 assert.equal(await upgraded.locator('a').getAttribute('href'),trialURL)
 await p.click('td button:text("停用") >> nth=0');await p.waitForSelector('td button:text("启用")')
 await p.click('#logout');await p.waitForSelector('#hero:visible')
 console.log('PASS browser: admin issue, invite signup, mismatched redemption, retained form, create/copy/stop, mobile, logout')
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exit(1)})
