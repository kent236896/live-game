'use strict';
(async()=>{
 const $=s=>document.getElementById(s),cv=$('view'),ctx=cv.getContext('2d',{alpha:false}),make=(w,h)=>Object.assign(document.createElement('canvas'),{width:w,height:h});
 const assets=window.PACK||{},files=n=>assets[n]||n;
 const img=async name=>{let i=new Image();i.src=files(name+'.png');await i.decode();return i};
 const [sky,icons,brush]=await Promise.all(['sky','icons','brush'].map(img));
 let enabled=true,paused=false,actx=null,fx=null,music=new Audio(files('theme.mp3'));
 music.loop=true;music.volume=.44;
 const startSound=()=>{
  if(!enabled||paused)return;
  if(!actx&&window.AudioContext){
   actx=new AudioContext();
   if(assets['sfx.mp3']){
    const raw=atob(assets['sfx.mp3'].split(',')[1]),arr=new Uint8Array(raw.length);for(let i=0;i<raw.length;i++)arr[i]=raw.charCodeAt(i);
    actx.decodeAudioData(arr.buffer).then(b=>fx=b).catch(()=>{});
   }else{
    let req=new XMLHttpRequest();req.open('GET','sfx.mp3');req.responseType='arraybuffer';req.onload=()=>actx.decodeAudioData(req.response).then(b=>fx=b);req.send();
   }
  }
  if(actx?.state==='suspended')actx.resume().catch(()=>{});
  if(music.paused)music.play().catch(()=>{});
 };
 function sfx(name,vol=1,rate=1){
  if(!enabled||paused||!fx)return;
  let [offset,dur]=FX[name],src=actx.createBufferSource(),gain=actx.createGain(),now=actx.currentTime;
  src.buffer=fx;src.playbackRate.value=rate;gain.gain.value=vol*(name==='bell'?1.67:.93);
  gain.gain.setValueAtTime(gain.gain.value,now+dur/rate-.038);gain.gain.linearRampToValueAtTime(0,now+dur/rate);
  src.connect(gain).connect(actx.destination);src.start(0,offset,dur);
 }
 const g=new Game(sfx),reel=new CueReel(sfx),draw=renderer(ctx,{sky,icons,brush},make);
 let selection=0,me=[null,null],acceptUntil=0,actionMsg='',actionUntil=0,was='ready',lastTime=performance.now(),frameTime=0;
 const say=s=>{actionMsg=s;actionUntil=g.t+2.2};
 function resetUsers(){me=[null,null];selection=0;g.me=0;actionUntil=0;acceptUntil=0}
 function launch(){
  g.rounds=+$('rounds').value;g.boost=+$('boost').value;g.enableBots=$('bots').checked;
  g.start();resetUsers();$('panel').classList.remove('open')
 }
 function leaveReplay(){
  reel.active=false;if(paused)pause();
  lastTime=performance.now();draw(g);sync()
 }
 function playReplay(){
  if(paused)pause();
  reel.start(Number($('chapter').value)||0);lastTime=performance.now();
  $('panel').classList.remove('open');draw(reel.game,reel)
 }
 function advance(){
  if(reel.active){leaveReplay();return}
  if(paused){pause();return}
  if(g.phase==='ready'||g.phase==='over')launch();
  else if(g.phase==='pick'){if(g.counts.some(Boolean)||g.ultimate.some(Boolean))g.lock();else say('还没有出招，请先点一张招式牌。')}
  else if(g.phase==='rest'){g.next();$('panel').classList.remove('open')}
 }
 function quick(){
  if(paused)return;
  if(g.preview){let sel=g.selected;g.reset();g.selected=sel;resetUsers();return}
  if(g.phase!=='ready')return;
  g.showcase();$('panel').classList.remove('open')
 }
 function pause(){
  paused=!paused;
  if(paused){music.pause();actx?.suspend()}else startSound()
 }
 function reset(){
  if(g.phase!=='ready'&&!g.preview&&performance.now()>acceptUntil){acceptUntil=performance.now()+3500;say('再次点击「确认重置」将结束当前对局。');return}
  if(paused)pause();g.reset();resetUsers();g.rounds=+$('rounds').value;g.boost=+$('boost').value
 }
 function user(n=selection){
  if(paused||g.phase==='fight'||g.phase==='rest'||g.phase==='over')return;
  if(g.phase==='ready'){launch();selection=n;g.me=n}
  if(g.end<=g.t)return;
  let p=me[n];if(!p){p=g.join('我方'+TEAM[n][0],n);if(!p)return;me[n]=p}
  selection=n;g.me=n;return p
 }
 function vote(e){
  if(paused)return;
  selection=e>>2;g.me=selection;
  if(g.phase==='ready'){g.selected[selection]=e;sfx('swipe',.38,1.5);return}
  const p=user(selection);if(!p)return;
  g.vote(p,e);say(p.n!==selection?'触发自动编队，已分入'+TEAM[p.n]:'已发送「'+ELEMENTS[e]+'」 · '+TEAM[p.n]+'出招生效')
 }
 function gift(i){
  let p=user();if(!p)return;
  if(p.pick<0)g.vote(p,g.selected[p.n],true);
  g.give(p,i);say(TEAM[p.n]+'送出'+GIFT[i]+' · 贡献 +'+POINTS[i])
 }
 function like(count){
  let p=user();if(!p)return;if(!count&&g.ult.length){say('合击进行中，请稍候。');return}
  const v=count||400-g.energy[p.n];g.like(p,v);
  say(TEAM[p.n]+'点赞 +'+v+' · 士气 '+g.energy[p.n]+' / 400');if(count===1)sfx('bell',.45,1.45);
  if(!count)$('panel').classList.remove('open')
 }
 function sync(){
  $('watch').textContent=reel.active?'重新播放':'播放补录';
  $('watch').disabled=paused&&!reel.active;
  $('more').style.display=reel.active?'none':'flex';
  if(reel.active){
   const [,no,title,tip]=CHAPTERS[reel.index];
   for(let id of ['main','mobileMain']){$(id).textContent='退出补录';$(id).disabled=false}
   for(let id of ['quick','mobileQuick']){$(id).textContent=paused?'继续播放':'暂停';$(id).disabled=false}
   for(let id of ['join0','join1','follow','badge','like','charge','burst','bots'])$(id).disabled=true;
   for(const b of $('spells').children)b.disabled=true;
   $('setup').style.display='none';
   const msg=(paused?'已暂停 · ':'')+no+' / 7　'+title+' · '+tip;
   if($('status').textContent!==msg)$('status').textContent=msg;
   return
  }
  const ready=g.phase==='ready',live=g.phase==='pick'&&g.end>g.t,over=g.phase==='over',can=live||ready,sel=me[selection],n=sel?.n??selection;
  const s=paused?'继续':({ready:'开擂',pick:'提前结算',fight:'攻防中',rest:'下一回合',over:'开下一局'})[g.phase];
  for(let id of ['main','mobileMain']){$(id).textContent=s;$(id).disabled=!paused&&(g.phase==='fight'||g.phase==='pick'&&!live)}
  for(let id of ['quick','mobileQuick']){
   $(id).textContent=g.preview?'退出预演':ready?'连招预演':id==='quick'?'连招预演':'加时 5 秒';
   $(id).disabled=paused||(!ready&&!g.preview&&(id==='quick'||!live||!g.extra))
  }
  if(!ready&&!g.preview){
   for(let id of ['quick','mobileQuick']){
    $(id).textContent=live?'加时 5 秒 · '+g.extra:g.phase==='fight'?'八秒攻防':over?'本局结束':'本轮回顾';
    $(id).disabled=paused||!live||!g.extra
   }
  }
  $('setup').style.display=ready||over?'flex':'none';
  $('extra').style.display='none';
  $('pause').textContent=paused?'继续':'暂停';$('reset').textContent=performance.now()<acceptUntil?'确认重置':'重新布阵';
  $('bots').disabled=!ready&&!over;
  $('join0').className=selection===0?'on':'';$('join1').className=selection===1?'on':'';
  for(let id of ['join0','join1','follow','badge','like','charge','burst'])$(id).disabled=!can||paused;
  $('follow').textContent=g.follows.has('我方'+TEAM[selection][0])?'已关注':'关注';
  $('badge').textContent=g.badges.has('我方'+TEAM[selection][0])?'摘下灯牌':'佩戴灯牌';
  for(let i=0;i<4;i++){
   let b=$('spells').children[i],e=i+n*4;
   b.textContent=ELEMENTS[e];b.disabled=paused||!can;b.className=(ready?g.selected[n]:sel?.pick)===e?'on':'';
   b.title=ELEMENTS[e]+'克'+ELEMENTS[BEATS[e]]
  }
  let detail=ready?'点擂台上的招式牌，自选「'+ELEMENTS[g.selected[0]]+'」对「'+ELEMENTS[g.selected[1]]+'」预演。':g.preview?'连招预演 · 演示结束后自动返回开擂页。':over?'本局结束 · '+(g.winner<0?'平局':TEAM[g.winner]+'获胜'):g.phase==='rest'?g.nextHint+'，请主播手动推进。':g.phase==='fight'?'双方已锁招 · 每队分别发动七段连击。':TEAM[n]+'视角 · 士气 '+g.energy[n]+' / 400 · '+g.fieldText();
  let str=paused?'已暂停 · 点击「继续」恢复对局。':g.t<actionUntil?actionMsg:detail;
  if($('status').textContent!==str)$('status').textContent=str
 }
 const localDay=()=>new Date().toLocaleDateString('zh-CN'),recordKey='wuxing-local-day-v1';
 let daily={};
 try{daily=JSON.parse(localStorage.getItem(recordKey)||'{}')}catch{}
 function leaderboard(update=false){
  if(daily.day!==localDay())daily={day:localDay(),items:{}};
  if(update){for(let p of g.players)daily.items[p.name]=(daily.items[p.name]||0)+p.score;
   try{localStorage.setItem(recordKey,JSON.stringify(daily))}catch{}}
  const box=$('dayboard');box.replaceChildren();let rows=Object.entries(daily.items).sort((a,b)=>b[1]-a[1]).slice(0,100);
  if(!rows.length)box.textContent='当日暂无完赛记录';
  rows.forEach(([name,v],i)=>{let d=document.createElement('div'),a=document.createElement('span'),b=document.createElement('span');a.textContent=(i+1)+'　'+name;b.textContent=v+' 分';d.append(a,b);box.append(d)})
 }
 $('board').ontoggle=()=>leaderboard();
 const on=(id,fn)=>$(id).onclick=()=>{if(id!=='sound')startSound();fn();sync()};
 for(let id of ['main','mobileMain'])on(id,advance);
 on('watch',playReplay);
 for(let id of ['quick','mobileQuick'])on(id,()=>reel.active?pause():g.phase==='pick'?g.extend():quick());
 on('reset',reset);on('pause',pause);on('extra',()=>g.extend());
 on('mobilePanel',()=>$('panel').classList.add('open'));on('close',()=>$('panel').classList.remove('open'));
 on('join0',()=>user(0));on('join1',()=>user(1));on('charge',()=>like(100));on('burst',()=>like(0));on('like',()=>like(1));
 on('follow',()=>{
  const p=user();if(!p)return;
  const first=!g.follows.has(p.name);g.promote(p,'follow');
  if(first)$('follow').animate?.([{filter:'brightness(1)'},{filter:'brightness(2.8)',boxShadow:'0 0 24px '+(p.n?'#61cbff':'#ff7154'),background:p.n?'#125787':'#a4342a'},{filter:'brightness(1)'}],{duration:800})
 });
 on('badge',()=>g.promote(user(),'fan'));
 on('sound',()=>{enabled=!enabled;if(enabled)startSound();else{music.pause();actx?.suspend()}$('sound').textContent='声音 '+(enabled?'开':'关')});
 on('screen',async()=>{try{await $('stage').requestFullscreen()}catch{document.body.classList.add('clean')}});
 on('clean',()=>{$('panel').classList.remove('open');document.body.classList.add('clean')});
 const unclean=()=>{document.body.classList.remove('clean');if(document.fullscreenElement)document.exitFullscreen()};
 cv.ondblclick=unclean;
 $('rounds').onchange=()=>{if(g.phase==='ready')g.rounds=+$('rounds').value};
 for(let i=0;i<4;i++)$('spells').children[i].onclick=()=>{startSound();vote((me[selection]?.n??selection)*4+i);sync()};
 function locate(e){
  let b=cv.getBoundingClientRect(),r=Math.min(b.width/720,b.height/1280);
  return [(e.clientX-b.left-b.width/2)/r+360,(e.clientY-b.top-b.height/2)/r+640]
 }
 cv.onpointermove=e=>{if(reel.active){cv.style.cursor="default";return}let [x,y]=locate(e);cv.style.cursor=(y>=746&&y<950||y>1140||y>=650&&y<713||y<160)?'pointer':'default'};
 cv.onclick=e=>{
  if($('panel').classList.contains('open')){$('panel').classList.remove('open');return}
  if(reel.active||paused)return;
  let [x,y]=locate(e);if(x<0||y<0||x>720||y>1280)return;
  startSound();
  if(g.phase==='over'){if(y>1145&&x>150&&x<570)launch();return}
  if(y>=747&&y<=952){let n=+(x>=360),idx=4*n+2*+(y>=848)+ +((x-350*n)>184);vote(idx)}
  else if(y>1138)gift(clamp(Math.floor((x-10)/140),0,4));
  else if(y>=650&&y<713)advance();
  else if(y<160&&Math.abs(x-360)>60)user(+(x>360));
  sync()
 };
 document.addEventListener('keydown',e=>{
  if(e.target.tagName==='SELECT'||e.repeat||e.ctrlKey||e.altKey||e.metaKey)return;
  if(e.key==='Escape'){if(reel.active)leaveReplay();unclean();$('panel').classList.remove('open');return}
  if(!/^[1-9 ]$/.test(e.key)&&e.key!=='Enter')return;
  e.preventDefault();startSound();
  if(reel.active){if(e.key===' ')pause();if(e.key==='Enter')leaveReplay();sync();return}
  if(e.key===' ')advance();else if(e.key==='Enter'){if(g.phase==='pick'&&!paused)advance()}
  else if(+e.key<=4)vote(4*(me[selection]?.n??selection)+Number(e.key)-1);else gift(+e.key-5);
  sync()
 });
 document.addEventListener('visibilitychange',()=>{lastTime=performance.now();if(document.hidden)music.pause();else if(actx&&!paused&&enabled)startSound()});
 function frame(now){
  let dt=Math.max(0,Math.min((now-lastTime)*.001,.2));lastTime=now;
  if(reel.active){
   if(!paused){
    const chapter=reel.index;reel.step(dt);
    if(reel.active){draw(reel.game,reel);if(reel.index!==chapter)sync()}
    else leaveReplay()
   }
   requestAnimationFrame(frame);return
  }
  if(!paused){
   while(dt>0){let d=Math.min(dt,1/60);g.tick(d);dt-=d}
   if(g.phase==='over'&&was!=='over')leaderboard(true);
   if(was!==g.phase){if(g.phase==='ready'){g.rounds=+$('rounds').value;g.boost=+$('boost').value}sync();was=g.phase}
   draw(g)
  }
  if(now-frameTime>130){sync();frameTime=now}
  requestAnimationFrame(frame)
 }
 draw(g);sync();$('loading').hidden=true;requestAnimationFrame(frame);
})().catch(err=>{document.getElementById('loading').textContent='资源载入失败，请用新版浏览器打开完整文件';console.error(err)})
