(() => {
const panel=document.querySelector('#mail-panel')
if(!panel)return
if(document.querySelector('#hire')){

const $=s=>document.querySelector(s),day=$('#day'),size=$('#size'),start=$('#start'),finish=$('#finish'),arrive=$('#arrive'),leave=$('#leave')
const zone='Australia/Melbourne'
function today(){
 const parts=new Intl.DateTimeFormat('en-AU',{timeZone:zone,year:'numeric',month:'2-digit',day:'2-digit'}).formatToParts(new Date())
 return ['year','month','day'].map(k=>parts.find(p=>p.type===k).value).join('-')
}
const weekday=d=>d.getUTCDay()%6!==0
const correction=$('#hire [role=alert][autofocus]')
function update(){
 day.min=today()
 day.setCustomValidity('')
 const date=day.valueAsDate
 const error=!date?'Choose a date.':!day.validity.valid?'Choose today or a later date.':!weekday(date)?'Community groups can hire the room Monday to Friday. Choose a weekday.':''
 day.setCustomValidity(error)
 const order=start.value && finish.value && finish.value<=start.value?'Choose a finish time after the start on the same day.':''
 finish.setCustomValidity(order)
 const early=arrive.value && start.value && arrive.value>start.value?'Choose an arrival time no later than the event start.':''
 const late=leave.value && finish.value && leave.value<finish.value?'Choose a departure time at or after the event finish on the same day.':''
 arrive.setCustomValidity(early)
 leave.setCustomValidity(late)
 if(early||late)arrive.closest('details').open=true
 $('#problem').textContent=correction?.isConnected?'':error||order||early||late||(!size.validity.valid?'Enter a whole number from 1 to 60 guests.':'')
}
$('#hire').addEventListener('invalid',e=>{
 const section=e.target.closest('details')
 if(section)section.open=true
},true)
$('#hire').addEventListener('input',()=>{
 correction?.remove()
 update()
})
window.addEventListener('pageshow',update)
update()
}
const view=panel.querySelector('#mail-view')
const status=panel.querySelector('#mail-state')
const close=panel.querySelector('#hide-mail')
const phone=matchMedia('(max-width: 1040px)')
let opener, pending=false, dirty=false
// Collapsing the drawer keeps the form, leaving Requests discards it.
const warnBeforeLeaving=event=>event.preventDefault()
function protectDraft(){
 dirty=Array.from(view.querySelectorAll('input[type="text"],textarea')).some(field=>field.value.trim())
 if(dirty)window.addEventListener('beforeunload',warnBeforeLeaving)
 else window.removeEventListener('beforeunload',warnBeforeLeaving)
}
function layout(){
 document.querySelector('[data-open-mail]')?.setAttribute('aria-expanded',String(!panel.hidden))
 const modal=!panel.hidden && phone.matches
 for(const el of document.querySelectorAll('body > main,body > header,body > nav,body > footer,body > .skip-link')) el.inert=modal
 document.body.classList.toggle('with-mail',!panel.hidden)
 panel.setAttribute('role',modal?'dialog':'complementary')
 if(modal)panel.setAttribute('aria-modal','true')
 else panel.removeAttribute('aria-modal')
}
phone.addEventListener('change',layout)
// Only an open conversation needs live updates. Never replace the reply form.
const sync=panel.querySelector('#mail-sync')
const latest=panel.querySelector('#mail-latest')
const polling='Checking every 4 seconds'
let timer,checking,delay=4000
latest.onclick=()=>{
 const target=view.querySelector('.request-timeline li:last-child') || view.querySelector('.requests-heading')
 if(!target)return
 latest.hidden=true
 target.focus({preventScroll:true})
 target.scrollIntoView({block:'start'})
 if(delay===4000)sync.textContent=polling
}
function stopChecking(){
 clearTimeout(timer)
 checking?.abort()
 checking=null
}
function schedule(ms=delay){
 clearTimeout(timer)
 if(!pending && !checking && !panel.hidden && !document.hidden && view.querySelector('[data-check-mail]')){
  timer=setTimeout(checkMail,ms)
 }
}
async function checkMail(){
 const link=view.querySelector('[data-check-mail]')
 if(!link || pending || checking || panel.hidden || document.hidden)return
 const active=new AbortController()
 checking=active
 const timeout=setTimeout(()=>active.abort(),10000)
 try{
  const doc=await read(link.href,{signal:active.signal,cache:'no-store'})
  if(checking!==active)return
  const incoming=doc.querySelector('main [data-check-mail]')
  if(!incoming || incoming.href!==link.href)throw Error()
  const draft=view.querySelector('#reply')
  const top=draft.getBoundingClientRect().top
  let changed=false
  for(const sel of ['[data-mail-history]','.requests-heading [data-request-status]']){
   const current=view.querySelector(sel)
   const next=doc.querySelector('main '+sel)
   if(!current || !next)throw Error()
   if(!current.isEqualNode(next)){
    current.replaceWith(next)
    changed=true
   }
  }
  if(changed){
   const author=view.querySelector('.request-timeline li:last-child .mail-comment strong')
   latest.textContent=author?'Read new comment':'Read latest update'
   latest.dataset.summary=author?'New comment from '+author.textContent:'Conversation updated'
   latest.hidden=false
  }
  delay=4000
  const message=latest.hidden?polling:latest.dataset.summary
  if(sync.textContent!==message)sync.textContent=message
  if(draft===document.activeElement)panel.scrollTop+=draft.getBoundingClientRect().top-top
 }catch{
  if(checking!==active)return
  delay=Math.min(delay*2,60000)
  sync.textContent='Updates paused. Retrying…'
 }finally{
  clearTimeout(timeout)
  if(checking===active){
   checking=null
   schedule()
  }
 }
}
document.addEventListener('visibilitychange',()=>{
 if(document.hidden)stopChecking()
 else schedule(0)
})
window.addEventListener('pagehide',stopChecking)
window.addEventListener('pageshow',()=>schedule(0))
function hide(){
 stopChecking()
 panel.hidden=true
 layout()
 opener?.focus()
}
close.onclick=hide
document.addEventListener('keydown',e=>{
 if(!panel.hidden && e.key==='Escape'){e.preventDefault();hide()}
})
function show(el){
 opener=el
 panel.hidden=false
 layout()
 close.focus()
}
async function read(url,options){
 const res=await fetch(url,options)
 if(!res.ok && res.status!==422 && res.status!==409)throw Error()
 return new DOMParser().parseFromString(await res.text(),'text/html')
}
async function load(url,form,background=false){
 if(pending)return
 if(dirty && !form && !confirm('Discard the text you have edited?'))return
 stopChecking()
 sync.textContent=""
 pending=true
 status.textContent=form?'Sending…':'Loading…'
 view.inert=true
 try{
  const doc=await read(url,form?{method:'POST',body:new URLSearchParams(new FormData(form))}:undefined)
  const content=doc.querySelector('main .request-workspace')
  if(!content || doc.querySelector('#mail-panel'))throw Error()
  latest.hidden=true
  view.replaceChildren(content)
  protectDraft()
  status.textContent=''
  panel.scrollTop=0
  if(!panel.hidden && !background)view.focus({preventScroll:true})
  if(form && !dirty && !form.querySelector('[name=draft]') && !content.querySelector('[role=alert]')){
   const queue='.request-queue,.request-empty'
   const old=document.querySelector('#main').querySelector(queue)
   if(old){
    try{
     const page=await read(location.href)
     const list=page.querySelector(queue)
     if(list)old.replaceWith(list)
    }catch{status.textContent='Sent. Reload Requests to update the list.'}
   }
  }
 }catch{
  status.textContent=form?'Check the inbox before sending again. We could not confirm delivery.':'Could not open mail. Try again.'
 }finally{
  pending=false
  view.inert=false
  if(!panel.hidden && !background)view.focus({preventScroll:true})
  delay=4000
  schedule(0)
 }
}
document.querySelectorAll('[data-open-mail]').forEach(a=>a.onclick=e=>{
 e.preventDefault()
 if(!panel.hidden){hide();return}
 show(a)
 if(!view.firstChild)load(a.href)
 else {view.focus({preventScroll:true});schedule(0)}
})
const toggle=document.querySelector('[data-open-mail]')
if(toggle){
 toggle.setAttribute('aria-controls','mail-panel')
 toggle.setAttribute('aria-expanded','false')
 if(!phone.matches){
  opener=toggle
  panel.hidden=false
  layout()
  load(toggle.href,null,true)
 }
}
view.addEventListener('input',protectDraft)
view.addEventListener('click',e=>{
 const a=e.target.closest('a')
 if(!a||a.origin!==location.origin||new URL(a.href).searchParams.get('mail')!=='1')return
 e.preventDefault()
 if(a.hasAttribute('data-check-mail')){
  stopChecking()
  checkMail()
  return
 }
 load(a.href)
})
view.addEventListener('submit',e=>{
 e.preventDefault()
 load(e.target.action,e.target)
})
})()
