const $=id=>document.getElementById(id), root=location.pathname.startsWith('/members/')?'/members/':'/app/'
const kinds={trial:'体验',random:'长期随机',custom:'长期自定义'}
const esc=v=>String(v??'').replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;').replaceAll('"','&quot;')
const date=t=>+t?new Date(t*1000).toLocaleString('zh-CN',{timeZone:'Asia/Shanghai',hour12:false}):'长期'
let timer, page=0
function toast(msg){clearTimeout(timer);$('toast').textContent=msg;timer=setTimeout(()=>$('toast').textContent='',4500)}
async function api(path,data,method=data?'POST':'GET'){
 const res=await fetch(root+'api/'+path,{method,headers:{'X-ShortLink':'1','Content-Type':'application/json'},body:JSON.stringify(data)})
 const v=await res.json()
 if(!res.ok){
 if(res.status===401&&root==='/app/'&&!$('work').hidden)location.reload()
 const msg={CODE_TAKEN:'短码已占用，请换一个',TRIAL_USED:'体验已用完',TRIAL_EXPIRED:'体验已过期',QUOTA_INSUFFICIENT:'对应额度不足，请购买兑换码'}[v.error]||v.error
 throw Object.assign(Error(msg),v)
 }
 return v
}
function bind(id,fn){$(id).onsubmit=async e=>{e.preventDefault();const btn=e.submitter||$(id).querySelector('button.primary');btn.disabled=true
 try{await fn(Object.fromEntries(new FormData($(id))))}catch(e){const el=$(id).querySelector('.error');if(el)el.textContent=e.message;else toast(e.message)}finally{btn.disabled=false}}}
window.addEventListener('unhandledrejection',e=>toast(e.reason.message))
function table(headers,rows){$('table').innerHTML=rows.length?'<table><thead><tr>'+headers.map(x=>'<th>'+x+'</th>').join('')+'</tr></thead><tbody>'+rows.map(row=>'<tr>'+row.map(v=>'<td>'+v+'</td>').join('')+'</tr>').join('')+'</tbody></table>':'<p class="muted">暂无记录</p>'}
function pagination(more){$('prev').disabled=!page;$('next').disabled=!more;$('num').textContent='第 '+(page+1)+' 页'}
function paging(fn){$('prev').onclick=()=>{page--;fn()};$('next').onclick=()=>{page++;fn()};bind('search',()=>{page=0;return fn()})}
async function copy(v){await navigator.clipboard.writeText(v);toast('已复制')}
function statusOf(x){return +x.is_frozen?'管理冻结':+x.expiration_time&&x.expiration_time*1000<=Date.now()?'已过期':+x.is_disabled?'已停用':'正常'}
function linkCell(x){return '<a target="_blank" rel="noopener noreferrer" href="'+esc(x.url)+'">'+esc(x.url)+'</a><small>'+esc(x.full_url)+'</small>'}
function retryKey(){let key,last;return data=>{const sig=JSON.stringify(data);if(sig!==last){last=sig;key=crypto.randomUUID()}return key}}
