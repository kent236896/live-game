'use strict';
// 战局只接收入伍、评论、点赞等事件。t 是暂停可控的演示时钟，单位为秒。
const ELEMENTS = '火雷金风水土冰木', BEATS = [7,4,6,5,0,1,3,2];
const GIFT=['仙女棒','甜甜圈','能量电池','派对话筒','神秘空投'], POINTS=[5,15,20,30,50];
const TEAM=['红队','蓝队'], FIELD=[-1,1,6,2,5,0,4,3,7], LEADS=[[0,7],[1,4],[3,6],[2,7],[3,5],[0,4],[1,5],[2,6]];
const NAMES='逐风 听雪 云中鹤 阿璃 长安 望舒 拾月 青灯 明川 小满 霜华 墨竹 江枫 夕颜 清禾 无尘 千山 星野 云裳 问剑 沐阳 竹影 清风 白露 星河 渔歌 云岚 流萤 归舟 小七 灯影 玄星 南山 雁归 秋水 青羽 烟雨 行舟 沧澜 朝夕 青石 北辰 繁星 星辰'.split(' ');
const FX = {swipe:[.15,.6],hit:[1.965,.41],boom:[3.986,2.9],bell:[7.95,1.32],rise:[10,1.51],clang:[11.54,1.25]};
// 每种属性的七个接触帧共用同一时钟，画面、阵地值与声效在此对齐。
const IMPACTS=[
 [.46,.8,1.1,1.36,1.6,1.81,2.18],
 [.38,.54,.70,1.34,1.52,1.70,2.20],
 [.53,.85,1.03,1.48,1.68,1.87,2.29],
 [.36,.71,1.04,1.31,1.50,1.66,2.23],
 [.46,.73,1.18,1.45,1.68,1.97,2.18],
 [.47,.93,1.30,1.58,1.77,1.92,2.32],
 [.51,.69,.87,1.05,1.48,1.72,2.27],
 [.40,.68,.96,1.40,1.54,1.68,2.14]
];
const beats=e=>IMPACTS[e]||IMPACTS[0];
const clamp=(x,a=0,b=1)=>Math.max(a,Math.min(b,x)), ease=x=>1-(1-clamp(x))**3, mix=(a,b,u)=>a+(b-a)*u;
const mult=(a,b)=>BEATS[a]===b?1.5:BEATS[b]===a?.7:1;
// 两次闪烁固定以电池送达时刻为零点，不依赖页面打开时间。
function flashLevel(age){
 return [.28,1.12].reduce((l,start)=>Math.max(l,age>=start&&age<start+.46?Math.sin((age-start)/.46*Math.PI)**2:0),0)
}
function Game(sound=()=>{}){
 const g=this;
 this.enableBots=true;this.rounds=6;this.boost=.10;this.t=0;this.sound=sound;this.follows=new Set();this.badges=new Set();
 this.reset=()=>{Object.assign(g,{phase:'ready',since:g.t,round:1,players:[],hp:[600,600],energy:[0,0],meter:[null,null],extra:2,end:0,ult:[],ultimate:[0,0],events:[],supply:[0,0],field:-1,winner:-1,rec:null,sim:[],counts:Array(8).fill(0),last:Array(8).fill(-10),teamSize:[0,0],history:[],nextHint:'',preview:false,me:0,selected:[0,7]})};
 this.reset();
 this.log=(type,n,s,data={},dur=2.2)=>g.events.push({t:g.t,type,n,s,dur,...data});
 this.say=(s,n=-1)=>g.log('tip',n,s,{},2.3);
 this.top=(n=-1,by='score')=>g.players.filter(p=>n<0||n===p.n).sort((a,b)=>b[by]-a[by]||a.id-b.id);
 this.start=()=>{let sel=g.selected;g.reset();g.selected=sel;g.open()};
 this.open=()=>{
  g.phase='pick';g.since=g.t;g.end=g.t+20;g.field=g.round===1?-1:FIELD[1+(g.round-2)%8];g.last.fill(-10);g.counts.fill(0);g.ultimate=[0,0];g.rec=null;g.sim=[];
  g.players.forEach(p=>{p.pick=-1;p.star=false;p.plus=0;p.gain=0});
  g.say(g.round===1?'发「红」或「蓝」入伍':g.fieldText());sound('clang',.55,.92);
  if(g.enableBots)g.crowd();
 };
 this.fieldText=()=>g.field<0?'首回合 · 无增强':TEAM[g.field>>2]+'「'+ELEMENTS[g.field]+'」伤害 +'+Math.round(g.boost*100)+'%';
 this.next=()=>{if(g.phase==='rest'){g.round++;g.open()}else if(g.phase==='ready'||g.phase==='over')g.start()};
 this.extend=()=>{if(g.phase!=='pick'||!g.extra||g.t>=g.end)return;g.end+=5;g.extra--;g.say('主播加时 5 秒 · 还可使用 '+g.extra+' 次');sound('bell',.55,1.3)};
 this.join=(name,n,quiet=false,uid=name)=>{
  if(g.phase!=='pick'||g.t>=g.end)return null;
  let p=g.players.find(x=>x.uid===uid);if(p){if(!quiet)g.say(name+' 已在'+TEAM[p.n],p.n);return p}
  const k=g.teamSize[n]>=200||g.teamSize[n]-g.teamSize[1-n]>20?1-n:n;
  if(g.teamSize[k]>=200){g.say('本局已满');return null}
  const id=g.players.length;
  p={name,uid,id,n:k,pick:-1,score:1,damage:0,gain:0,donuts:0,plus:0,likes:0,hits:0,star:false,icon:id%3+13};
  const before=g.teamSize.slice();
  g.players.push(p);g.teamSize[k]++;
  g.log('join',k,name+' 加入'+TEAM[k],{p,auto:k!==n,small:quiet&&k===n&&id>=4},2.16);
  if(n!==k){g.log('balance',k,name+' 加入'+TEAM[k],{p,asked:n,before},3.03);sound('clang',.5,1.21)}
  if(n!==k)g.say('自动编队 · '+name+' 已加入'+TEAM[k],k);
  else if(!quiet)g.say(name+' 发送「'+TEAM[n][0]+'」加入'+TEAM[k],k);
  if(!quiet)sound('bell',.68,1+.11*k);return p
 };
 this.vote=(p,e,quiet=false)=>{
  if(!p||g.phase!=='pick'||g.t>=g.end)return;
  if((e>>2)!==p.n){g.say('你已加入'+TEAM[p.n]+' · 请发 '+ELEMENTS.slice(p.n*4,p.n*4+4),p.n);return}
  if(p.pick===e)return;
  const prev=p.pick;if(prev>=0)g.counts[prev]--;else p.score+=2;
  p.pick=e;g.counts[e]++;g.last[e]=g.t;
  g.log('vote',p.n,p.name+(prev<0?' 出招「':' 改招「')+ELEMENTS[e]+'」',{p,e,prev},1.55);
  if(!quiet)sound('swipe',.37,1.7);
 };
 this.promote=(p,kind)=>{
  if(!p||g.phase!=='pick'||g.t>=g.end)return;
  let {name,n}=p;if(kind==='fan'){if(g.badges.has(p.uid)){g.badges.delete(p.uid);g.say(name+' 已摘下灯牌',n);return}
  g.badges.add(p.uid);g.say(name+' 佩戴'+TEAM[n]+'灯牌',n)}else{
   if(g.follows.has(p.uid)){g.say('已关注 · 首次关注才可加分');return}
   g.follows.add(p.uid);p.score+=20;g.log('follow',n,name+' 已关注',{p},2.88);g.say(name+' 首次关注 · 贡献 +20',n)
  }sound('bell',.5,1.12);
 };
 this.like=(p,v=1)=>{
  if(!p||g.phase!=='pick'||g.t>=g.end)return;
  p.score+=v;p.likes+=v;g.charge(p.n,v,'like',p);
  g.log('heart',p.n,p.name+' 点赞 +'+v,{p,v},1.5);
 };
 // 结算和动画分离。士气满格先停留再回落，快速连续加赞时从当前画面平滑接续。
 this.displayEnergy=n=>{
  const m=g.meter[n],u=g.liveUlt();
  if(u?.n===n&&g.t-u.t<1.30){
   if(m&&m.full&&g.t-m.t<m.span)return mix(m.start,400,clamp((g.t-m.t)/m.span));
   return 400;
  }
  if(!m)return g.energy[n];
  if(m.full)return g.energy[n];
  return mix(m.start,m.end,clamp((g.t-m.t)/m.span))
 };
 this.charge=(n,v,from='like',p=null)=>{
  const start=Math.min(g.displayEnergy(n),g.energy[n]),before=g.energy[n],full=before+v>=400;
  const battery=from==='battery';
  const span=battery?.18:Math.min(.68,.18+v/480);
  g.meter[n]={start,end:before+v,t:g.t,span,full};
  if(battery)g.log('battery',n,'士气 +1 格',{p,cell:Math.min(3,Math.floor(before/100))},2.6);
  if(!battery&&v>=30){g.log('applause',n,'点赞 +'+v,{p,v},1.6);sound('bell',.59,1.03+.09*Math.floor(before/100))}
  g.energy[n]+=v;
  while(g.energy[n]>=400){
   g.energy[n]-=400;g.ultimate[n]+=25;
   let at=Math.max(g.t,...g.ult.map(e=>e.t+3));
   g.ult.push({n,t:at,best:g.top(n).slice(0,3).map(p=>({uid:p.uid,name:p.name,icon:p.icon,n:p.n,score:p.score})),sent:false,hit:false});
  }
 };
 this.give=(p,i)=>{
  if(!p||g.phase!=='pick'||g.t>=g.end)return;
  let {n,name}=p;p.score+=POINTS[i];
  let msg=['星光附体','个人倍率 +0.1','士气 +1 格','全队听令，一起出招！','下回合伤害 +10%'][i];
  if(i===0)p.star=true;
  if(i===1){if(p.donuts<3){p.donuts++;p.plus+=.1}else msg='本局增益已达上限'}
  if(i===2)g.charge(n,100,'battery',p);
  if(i===4){if(g.supply[n])msg='本局空投增益已用';else g.supply[n]=g.round+1;g.log('drop',n,name+' 送出神秘空投',{p,msg},3)}
  g.log('gift',n,name+' · '+msg,{p,i,msg},i>=3?3:2.4);
  sound(['bell','bell','rise','clang','boom'][i],i===4?.57:.78,[1.5,.95,1.4,1.35,1.2][i])
 };
 this.crowd=()=>{
  // 只模拟评论区；不会自动开擂、推进回合或续局。
  const queue=(dt,run)=>g.sim.push({at:g.since+dt,run}), find=i=>g.players.find(p=>p.name===NAMES[i]),r=g.round-1;
  if(!r){
   for(let i=0;i<44;i++)queue(i<4?.35+i*.78:i<25?2.86+(i-4)*.086:i===25?4.98:6.64+(i-26)*.072,()=>g.join(NAMES[i],i<4?i%2:i<26?0:1,i>=2));
  }
  for(let i=0;i<44;i++)queue((r?.3:3.4)+(r?.34:.29)*i,()=>{
   let p=find(i);if(!p)return;let k=g.players.filter(x=>x.n===p.n).indexOf(p);
   let h=LEADS[r%6][p.n],enemy=LEADS[r%6][1-p.n],b=BEATS[enemy];
   let others=[0,1,2,3].map(z=>z+p.n*4).filter(z=>z!==h&&mult(z,enemy)===1);
   let factors=mult(h,enemy)===1.5?[h,b,others[0],others[1],h,b,h,b,others[0],others[1]]:[h,h,h,others[0],h,h,others[1],h,h,h];
   let idx=((r===2||r===3||r===5)&&p.n===0&&k<15?h:factors[k%10])%4;
   g.vote(p,p.n*4+idx,true);
  });
  for(let i=0;i<6;i++)queue(16.7+i*.46,()=>{let p=find([1,0,2,3,0,1][i]);if(p)g.vote(p,i<2?4*p.n+(LEADS[r%6][p.n]+1)%4:LEADS[r%6][p.n],true)});
  for(let i=0;i<14;i++)queue((r?1:3)+i*1.12,()=>{let p=find((i*5+2*r)%44);if(p&&!(g.directed&&r<2))g.like(p,4+(i*3+r)%8)});
  g.sim.sort((a,b)=>a.at-b.at)
 };
 this.resolve=()=>{
  let rec=[0,1].map(n=>{
   let v=g.counts.slice(n*4,n*4+4),sum=v.reduce((a,b)=>a+b),lead=sum?v.indexOf(Math.max(...v))+n*4:-1;
   return {n,sum,lead,v,base:0,damage:0,bonus:g.supply[n]===g.round,ult:g.ultimate[n],m:1}
  });
  for(let a of rec){
   let foe=rec[1-a.n].lead;a.m=mult(a.lead,foe);
   for(let p of g.players)if(p.n===a.n&&p.pick>=0){
     let m=mult(p.pick,foe);if(m===1.5){p.hits++;p.score+=3}
     p.gain=(m+p.plus)*100/a.sum*(p.pick===g.field?1+g.boost:1)*(a.bonus?1.1:1);a.base+=p.gain;
   }
   a.damage=Math.min(180,Math.round(a.base)+a.ult);
   a.withoutDrop=a.bonus?Math.min(180,Math.round(a.base/1.1)+a.ult):a.damage;
   a.dropGain=a.damage-a.withoutDrop;
   for(let p of g.players)if(p.n===a.n){p.gain=p.gain*(a.base?Math.min(1,Math.max(0,180-a.ult)/a.base):0);p.damage+=p.gain;p.score+=Math.round(p.gain)}
   a.before=g.hp[1-a.n];a.after=Math.max(0,a.before-a.damage);
  }
  g.rec=rec;g.phase='fight';g.since=g.t;g.sim=[];g.cues=[];
  for(let n=0;n<2;n++){
   let st=.6+n*3.04;if(!rec[n].damage)continue;
   g.cues.push([st,'rise',.43,2.5]);
   let e=rec[n].lead,rate=[1.04,1.41,1.23,1.54,.98,.76,1.36,.92][e]||1;
   beats(e).forEach((dt,k)=>{
    const metallic=e===2||e===6||e===1;
    let accent=metallic?k%2===0:e===5?k===3:k===0||k===4;
    let fx=k===6?'boom':accent?'clang':'hit';
    g.cues.push([st+dt-.16,'swipe',k===6?.5:.30,rate*(1.38+k*.08)],[st+dt,fx,k===6?.75:accent?.49:.66,k===6?rate:rate*(1.06+.07*k)]);
    if(e===5&&(k===0||k===2))g.cues.push([st+dt,'boom',.28,1.7]);
    if((e===3||e===4||e===7)&&k===5)g.cues.push([st+dt-.2,'rise',.45,2.4]);
   })
  }
  g.cues.sort((a,b)=>a[0]-b[0]);
 };
 this.finish=()=>{
  if(g.preview){let sel=g.selected;g.reset();g.selected=sel;return}
  g.history.push(g.rec);g.hp=[g.rec[1].after,g.rec[0].after];g.since=g.t;
  if(g.hp.includes(0)||g.round>=g.rounds){
   if(g.hp[0]===g.hp[1]&&g.round<=g.rounds){g.phase='rest';g.rounds=g.round;g.nextHint='双方同分 · 加赛一回合';if(!g.hp[0]){g.hp=[180,180];g.nextHint='同时破阵 · 各 180 点阵地加赛'}return}
   let [left,right]=g.hp;
   g.winner=left===right?-1:left>right?0:1;g.phase='over';sound('clang',.75,.84);sound('bell',1,.78);
  }else {g.phase='rest';g.nextHint='下回合 · '+TEAM[FIELD[1+(g.round-1)%8]>>2]+ELEMENTS[FIELD[1+(g.round-1)%8]]+'属性增强'}
 };
 this.showcase=()=>{let sel=g.selected.slice();g.reset();g.preview=true;g.phase='pick';g.end=g.t+20;g.selected=sel;
 for(let i=0;i<18;i++){let n=i%2,k=sel[n],p=g.join(NAMES[i],n,true);g.vote(p,i<12?k:(k+i/2|0)%4+n*4,true)}
 g.events=[];g.energy=[300,240];g.resolve()};
 this.liveUlt=()=>g.ult.find(a=>g.t>=a.t&&g.t<a.t+3);
 this.lock=()=>{if(g.phase==='pick'){g.end=g.t;g.sim=[];if(!g.ult.length)g.resolve()}};
 this.tick=dt=>{
  let before=g.t;g.t+=dt;g.events=g.events.filter(e=>g.t<e.t+e.dur);
  if(g.phase==='pick'){
   while(g.sim.length&&g.sim[0].at<=Math.min(g.t,g.end))g.sim.shift().run();
   for(let u of g.ult){if(g.t>=u.t&&!u.sent){u.sent=true;sound('rise',.9,1.45)}
    if(g.t>=u.t+1.18&&!u.hit){u.hit=true;sound('boom',.91,.92);sound('clang',.7,.87)}}
   g.ult=g.ult.filter(u=>g.t<u.t+3);
   if(g.t>=g.end){if(!g.ult.length)g.resolve()}
   else if(Math.ceil(g.end-g.t)<=3&&Math.ceil(g.end-before)>Math.ceil(g.end-g.t))sound('hit',.55,1.45)
  }else if(g.phase==='fight'){
   let time=g.t-g.since;while(g.cues.length&&g.cues[0][0]<=time){const [,id,v,rate]=g.cues.shift();sound(id,v,rate)}
   if(time>=8-1e-7)g.finish();
  }
 };
}

