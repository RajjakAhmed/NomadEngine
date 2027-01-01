'use strict';
const $ = id => document.getElementById(id);
let token = '', selected = '', workflows = [], busy = false, connected = false, generation = 0;
function notice(text, error = false) { $('notice').textContent = text; $('notice').classList.toggle('error', error); }
function element(tag, text, cls) { const node = document.createElement(tag); if(text !== undefined) node.textContent = text; if(cls) node.className = cls; return node; }
function pill(status) { return element('span', status, 'pill ' + status); }
async function api(path, method = 'GET', data) {
 const headers = { Authorization: 'Bearer ' + token };
 if (data !== undefined) headers['Content-Type'] = 'application/json';
 const res = await fetch('/api' + path, {method,headers,body:data===undefined?undefined:JSON.stringify(data),cache:'no-store'});
 const body = await res.json();
 if(!res.ok) throw new Error(body.error || ('HTTP ' + res.status));
 return body;
}
function renderHistory() {
 $('total').textContent=workflows.length; $('completed').textContent=workflows.filter(w=>w.status==='completed').length;
 $('running').textContent=workflows.filter(w=>w.status==='running').length;
 $('failed').textContent=workflows.filter(w=>['failed','cancelled'].includes(w.status)).length;
 $('history-count').textContent=workflows.length;
 const list=$('history'); list.replaceChildren();
 if(!workflows.length) list.append(element('p','No workflows yet. Generate your first plan.'));
 for(const w of workflows) {
  const btn=element('button',undefined,w.id===selected?'active':''); btn.type='button';
  btn.append(element('strong',w.goal),pill(w.status));btn.onclick=()=>{selected=w.id;renderHistory();refreshDetail().catch(err=>notice(err.message,true));};list.append(btn);
 }
}
function block(label,value){
 const d=element('details'); d.append(element('summary',label),element('pre',JSON.stringify(value,null,2)));return d;
}
function renderDetail(data){
 const {workflow:w,steps,attempts}=data;$('detail').hidden=false;$('detail-title').textContent=w.goal;
 $('detail-status').textContent=w.status;$('detail-status').className='pill '+w.status;
 const done=steps.filter(s=>s.status==='completed').length;
 const percent=steps.length?Math.round(done/steps.length*100):0;$('progress').style.width=percent+'%';$('progress').setAttribute('aria-valuenow',percent);
 $('step-count').textContent=done+' / '+steps.length+' steps completed';
 $('execute').hidden=w.status!=='pending';$('cancel').hidden=w.status!=='running';
 $('workflow-error').textContent=w.error||'';$('workflow-error').hidden=!w.error;
 const content=$('steps');const oldOpen=new Set([...content.querySelectorAll('details[open]')].map(x=>x.dataset.key));content.replaceChildren();
 for(const step of steps){
  const card=element('section',undefined,'step');const head=element('div',undefined,'step-head');head.append(element('span',String(step.step_order).padStart(2,'0'),'step-num'),element('strong',step.action),pill(step.status));card.append(head);
  if(step.retry_count)card.append(element('p','Failed attempts: '+step.retry_count));
  const inputs=block('Input',step.input);inputs.dataset.key=step.id+'-input';inputs.open=oldOpen.has(inputs.dataset.key);card.append(inputs);
  if(step.error)card.append(element('p',step.error,'error'));
  if(step.output!==null&&step.output!==undefined){
   const output=block('Output',step.output);output.dataset.key=step.id+'-output';output.open=oldOpen.has(output.dataset.key);card.append(output);
   if(typeof step.output.csv==='string'){
    const btn=element('button','Download CSV','quiet');btn.type='button';
    btn.onclick=()=>{const url=URL.createObjectURL(new Blob([step.output.csv],{type:'text/csv;charset=utf-8'}));const a=element('a');a.href=url;a.download='nomad-export.csv';a.click();setTimeout(()=>URL.revokeObjectURL(url),1000);};card.append(btn);
   }
  }
  content.append(card);
 }
 const attemptList=$('attempts');attemptList.replaceChildren();
 if(!attempts.length)attemptList.append(element('p','No execution attempts yet.','muted'));
 for(const a of attempts){
  const s=steps.find(x=>x.id===a.step_id); const row=element('div',undefined,'attempt-row');
  row.append(element('span',(s?s.action:'Step')+' · '+a.status+(a.error?' — '+a.error:'')),element('span',a.duration_ms==null?'—':a.duration_ms+' ms'));attemptList.append(row);
 }
}
async function refreshDetail(){const id=selected,g=generation;if(!id||!connected)return;const data=await api('/workflows/'+encodeURIComponent(id));if(connected&&selected===id&&g===generation)renderDetail(data);}
async function refreshAll(){if(!connected||busy)return;busy=true;const g=generation;try{const data=await api('/workflows');if(!connected||g!==generation)return;workflows=data;renderHistory();await refreshDetail();}catch(err){if(g===generation)notice(err.message,true);}finally{busy=false;}}
$('login-form').onsubmit=async ev=>{ev.preventDefault();token=$('token').value.trim();try{const data=await api('/workflows');generation++;connected=true;workflows=data;$('token').value='';$('login').hidden=true;$('workspace').hidden=false;$('disconnect').hidden=false;$('status-dot').classList.add('online');$('connection-status').textContent='Connected';renderHistory();notice('Connected to Nomad Engine.');}catch(err){token='';notice(err.message,true);}};
$('disconnect').onclick=()=>{generation++;connected=false;token='';selected='';workflows=[];$('login').hidden=false;$('workspace').hidden=true;$('detail').hidden=true;$('disconnect').hidden=true;$('status-dot').classList.remove('online');$('connection-status').textContent='Disconnected';notice('Disconnected.');};
$('example').onclick=()=>$('goal').value='Summarize: Nomad Engine converts natural language goals into workflow plans. Users review and approve each plan. The execution engine runs tools, tracks retries, and stores outputs for later review.';
$('goal-form').onsubmit=async ev=>{ev.preventDefault();const button=$('generate');button.disabled=true;notice('Generating and validating plan…');try{const g=generation;const response=await api('/workflows','POST',{goal:$('goal').value});if(g!==generation)return;selected=response.workflow.id;notice('Plan created using '+response.planner+'. Review the steps before execution.');await refreshDetail();await refreshAll();}catch(err){notice(err.message,true);}finally{button.disabled=false;}};
$('execute').onclick=async()=>{const id=selected;$('execute').disabled=true;try{await api('/workflows/'+encodeURIComponent(id)+'/execute','POST');notice('Workflow execution started.');await refreshDetail();await refreshAll();}catch(err){notice(err.message,true);}finally{$('execute').disabled=false;}};
$('cancel').onclick=async()=>{const id=selected;$('cancel').disabled=true;try{await api('/workflows/'+encodeURIComponent(id)+'/cancel','POST');notice('Cancellation requested.');await refreshDetail();}catch(err){notice(err.message,true);}finally{$('cancel').disabled=false;}};
$('refresh').onclick=refreshAll;
setInterval(refreshAll,2500);
