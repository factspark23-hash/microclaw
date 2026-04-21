package gateway

const controlUIHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>microclaw</title>
<style>
:root {
  --bg:#0a0a0a;--bg2:#111;--bg3:#1a1a1a;--border:#222;
  --text:#e0e0e0;--text2:#888;--accent:#2563eb;--accent2:#1d4ed8;
  --green:#4ade80;--red:#f87171;--user-bg:#2563eb;--assistant-bg:#1a1a2e;
}
.light {
  --bg:#f5f5f5;--bg2:#fff;--bg3:#f0f0f0;--border:#ddd;
  --text:#1a1a1a;--text2:#666;--green:#16a34a;--red:#dc2626;--assistant-bg:#fff;
}
*{margin:0;padding:0;box-sizing:border-box}
body{font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;background:var(--bg);color:var(--text);height:100vh;display:flex;flex-direction:column}
header{background:var(--bg2);padding:10px 16px;border-bottom:1px solid var(--border);display:flex;align-items:center;gap:12px}
header h1{font-size:15px;font-weight:600}
.status{font-size:11px;color:var(--green)}
.sidebar{position:fixed;left:0;top:42px;bottom:52px;width:240px;background:var(--bg2);border-right:1px solid var(--border);overflow-y:auto;z-index:10;transform:translateX(-100%);transition:transform .2s}
.sidebar.open{transform:translateX(0)}
.sidebar h3{padding:12px 16px 8px;font-size:11px;text-transform:uppercase;color:var(--text2);letter-spacing:.5px}
.item{padding:8px 16px;cursor:pointer;font-size:13px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.item:hover{background:var(--bg3)}
.item.active{background:var(--accent);color:#fff;border-radius:6px;margin:2px 8px;padding:8px}
.btn{margin:8px 16px;padding:6px 12px;background:var(--accent);color:#fff;border:none;border-radius:6px;cursor:pointer;font-size:12px;width:calc(100% - 32px)}
.main{flex:1;display:flex;flex-direction:column;overflow:hidden}
.chat{flex:1;overflow-y:auto;padding:16px;display:flex;flex-direction:column;gap:10px;max-width:800px;margin:0 auto;width:100%}
.msg{padding:10px 14px;border-radius:12px;font-size:14px;line-height:1.6;white-space:pre-wrap;word-wrap:break-word}
.msg.user{align-self:flex-end;background:var(--user-bg);color:#fff;border-bottom-right-radius:4px;max-width:80%}
.msg.assistant{align-self:flex-start;background:var(--assistant-bg);border-bottom-left-radius:4px;max-width:80%}
.msg.system{align-self:center;background:var(--bg3);color:var(--text2);font-size:12px;padding:6px 12px}
.typing{align-self:flex-start;color:var(--text2);font-size:13px;animation:pulse 1.5s infinite}
@keyframes pulse{0%,100%{opacity:.4}50%{opacity:1}}
.input-area{padding:12px 16px;background:var(--bg2);border-top:1px solid var(--border);display:flex;gap:8px;align-items:flex-end}
.input-area textarea{flex:1;background:var(--bg3);border:1px solid var(--border);border-radius:8px;padding:10px 14px;color:var(--text);font-size:14px;outline:none;resize:none;font-family:inherit;min-height:40px;max-height:120px}
.input-area textarea:focus{border-color:var(--accent)}
.input-area button{background:var(--accent);border:none;border-radius:8px;padding:10px 16px;color:#fff;font-size:14px;cursor:pointer;white-space:nowrap}
.input-area button:hover{background:var(--accent2)}
.toolbar{display:flex;gap:6px}
.toolbar button{background:var(--bg3);border:1px solid var(--border);color:var(--text);padding:6px 10px;border-radius:6px;cursor:pointer;font-size:12px}
.toolbar button:hover{background:var(--border)}
.badge{position:fixed;bottom:64px;right:16px;background:var(--bg3);border:1px solid var(--border);padding:4px 10px;border-radius:12px;font-size:11px;color:var(--text2)}
</style>
</head>
<body>
<header>
  <button onclick="toggleSidebar()" style="background:none;border:none;color:var(--text);cursor:pointer;font-size:18px">☰</button>
  <h1>🐾 microclaw</h1>
  <span class="status" id="status">connecting...</span>
  <div style="flex:1"></div>
  <div class="toolbar">
    <button onclick="toggleTheme()" title="Toggle theme">◐</button>
    <button onclick="resetSession()" title="New session">+ New</button>
  </div>
</header>
<div class="sidebar" id="sidebar">
  <h3>Sessions</h3>
  <div id="sessions"></div>
  <button class="btn" onclick="resetSession()">+ New Session</button>
  <h3>Agents</h3>
  <div id="agents"></div>
  <h3>Health</h3>
  <div id="health" style="padding:8px 16px;font-size:12px;color:var(--text2)">Loading...</div>
</div>
<div class="main">
  <div class="chat" id="chat"><div class="msg system">Connecting...</div></div>
  <div class="input-area">
    <textarea id="input" placeholder="Type a message... (Shift+Enter for new line)" rows="1"></textarea>
    <button onclick="send()">Send ↵</button>
  </div>
</div>
<div class="badge" id="agentBadge">agent: default</div>
<script>
const chat=document.getElementById('chat'),input=document.getElementById('input'),statusEl=document.getElementById('status');
let ws,sessionKey='default',currentAgent='default';
function connect(){
  ws=new WebSocket('ws://'+location.host+'/ws');
  ws.onopen=()=>{statusEl.textContent='● connected';statusEl.style.color='var(--green)';loadMeta()};
  ws.onclose=()=>{statusEl.textContent='● disconnected';statusEl.style.color='var(--red)';setTimeout(connect,2000)};
  ws.onmessage=e=>{
    const d=JSON.parse(e.data);
    if(d.type==='message'){removeTyping();addMsg(d.content,d.sender||'assistant')}
    else if(d.type==='typing'){if(!document.querySelector('.typing'))addTyping()}
    else if(d.type==='error'){removeTyping();addMsg('Error: '+d.error,'system')}
  };
}
function addMsg(t,c){const d=document.createElement('div');d.className='msg '+c;d.textContent=t;chat.appendChild(d);chat.scrollTop=chat.scrollHeight}
function addTyping(){const d=document.createElement('div');d.className='typing';d.textContent='thinking...';chat.appendChild(d);chat.scrollTop=chat.scrollHeight}
function removeTyping(){document.querySelectorAll('.typing').forEach(e=>e.remove())}
function send(){const t=input.value.trim();if(!t||!ws)return;addMsg(t,'user');ws.send(JSON.stringify({type:'message',content:t,session:sessionKey}));input.value='';input.style.height='auto'}
input.addEventListener('keydown',e=>{if(e.key==='Enter'&&!e.shiftKey){e.preventDefault();send()}});
input.addEventListener('input',()=>{input.style.height='auto';input.style.height=Math.min(input.scrollHeight,120)+'px'});
function toggleSidebar(){document.getElementById('sidebar').classList.toggle('open')}
function toggleTheme(){document.body.classList.toggle('light')}
async function loadMeta(){
  try{
    const[s,a,h]=await Promise.all([fetch('/api/sessions'),fetch('/api/agents'),fetch('/api/health')]);
    const sessions=await s.json(),agents=await a.json(),health=await h.json();
    const sd=document.getElementById('sessions');sd.innerHTML='';
    sessions.forEach(s=>{const d=document.createElement('div');d.className='item'+(s.key===sessionKey?' active':'');d.textContent=s.key+' ('+s.messages+')';d.onclick=()=>{sessionKey=s.key;loadMeta()};sd.appendChild(d)});
    const ad=document.getElementById('agents');ad.innerHTML='';
    agents.forEach(a=>{const d=document.createElement('div');d.className='item'+(a.name===currentAgent?' active':'');d.textContent=a.name+' ('+a.model+')';d.onclick=()=>{currentAgent=a.name;document.getElementById('agentBadge').textContent='agent: '+a.name;loadMeta()};ad.appendChild(d)});
    document.getElementById('health').innerHTML='Version: '+health.version+'<br>Agents: '+health.agents+'<br>Sessions: '+health.sessions+'<br>Clients: '+health.clients;
  }catch(e){console.error(e)}
}
function resetSession(){fetch('/api/reset',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({session:sessionKey})});chat.innerHTML='<div class="msg system">Session reset.</div>'}
connect();setInterval(loadMeta,10000);
</script>
</body>
</html>`
