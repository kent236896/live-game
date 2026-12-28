// 只依赖 Node.js 内置模块。运行 node test.cjs 即可核对对局数值。
const assert=require('node:assert/strict'),fs=require('node:fs');
const {Game,BEATS,beats}=new Function(fs.readFileSync(__dirname+'/rules.js','utf8')+'\nreturn {Game,BEATS,beats}')();
function make(bots=false){const g=new Game();g.enableBots=bots;g.start();return g}
function play(g,r,b){g.vote(g.join('山河',0),r);g.vote(g.join('云海',1),b);g.lock()}
function step(g,t){for(let k=0;k<Math.round(t*60);k++)g.tick(1/60)}
for(let r=0;r<4;r++)for(let b=4;b<8;b++){
 const g=make();play(g,r,b);assert.equal(g.phase,'fight');
 assert.equal(g.rec[0].damage,BEATS[r]===b?150:BEATS[b]===r?70:100);
 assert.equal(g.rec[1].damage,BEATS[b]===r?150:BEATS[r]===b?70:100);
 assert.equal(beats(r).length,7);assert.equal(beats(b).length,7);
 step(g,8);assert.equal(g.phase,'rest');step(g,20);assert.equal(g.round,1);
 g.next();assert.equal(g.phase,'pick');assert.equal(g.field,1)
}
{
 const g=make();for(let i=0;i<21;i++)assert.equal(g.join('甲'+i,0).n,0);
 assert.equal(g.join('青',0).n,1);assert.equal(g.join('青',0).n,1);
 for(let i=0;i<378;i++)g.join('乙'+i,0);
 assert.deepEqual(g.teamSize,[200,200]);assert.equal(g.join('过客',1),null)
}
{
 const g=make();let p=g.join('山河',0);g.vote(p,0);g.vote(p,1);g.vote(p,4);
 assert.deepEqual(g.counts,[0,1,0,0,0,0,0,0]);g.extend();g.extend();g.extend();
 assert.equal(g.end,30);g.like(p,299);g.give(p,2);assert.equal(g.energy[0],399);
 g.like(p,1);assert.equal(g.energy[0],0);assert.equal(g.ultimate[0],25);
 g.lock();g.vote(p,3);assert.equal(p.pick,1);step(g,3.1);
 assert.equal(g.rec[0].damage,125);assert.equal(g.rec[1].damage,0)
}
{
 const g=make(),p=g.join('山河',0);g.give(p,0);assert(p.star);
 g.give(p,4);g.give(p,4);assert.equal(g.supply[0],2);
 g.give(p,3);assert.equal(p.score,136);
 g.promote(p,'follow');g.promote(p,'follow');assert.equal(p.score,156);
 g.promote(p,'fan');assert.equal(p.score,156);
 for(let i=0;i<5;i++)g.give(p,1);assert.equal(p.donuts,3);
 play(g,0,7);assert.equal(g.rec[0].damage,180);step(g,8);g.next();
 assert.equal(p.plus,0);assert.equal(p.star,false);
 g.give(p,1);assert.equal(p.plus,0);play(g,1,6);assert.equal(g.rec[0].damage,121)
}
{
 const g=make();for(let k=0;k<6;k++){g.lock();step(g,8);assert.equal(g.phase,'rest');g.next()}
 assert.equal(g.round,7);g.lock();step(g,8);assert.equal(g.phase,'over');assert.equal(g.winner,-1)
}
{
 const g=make(true);step(g,20.2);assert.equal(g.phase,'fight');assert.equal(g.players.length,44);
 assert.equal(g.counts.reduce((a,b)=>a+b),44);assert.equal(g.rec[0].lead,0);assert.equal(g.rec[1].lead,7)
}
for(let a=0;a<4;a++)for(let b=4;b<8;b++){
 let g=new Game();g.selected=[a,b];g.showcase();
 assert.deepEqual(g.rec.map(r=>r.lead),[a,b]);step(g,8.1);assert.equal(g.phase,'ready');assert.deepEqual(g.hp,[600,600]);
}
console.log('通过：16 组克制与中性关系、16 组预演、改招、配平、满员、加时、礼物、合击、限幅、关注、同分加赛和主播手动推进。')

// 验证七项补录的计时和实际生效的回合。与影片一样以 30 帧每秒推进时间。
const {CueReel,flashLevel,CHAPTERS}=new Function(['rules','replay'].map(x=>fs.readFileSync(__dirname+'/'+x+'.js','utf8')).join('\n')+'\nreturn {CueReel,flashLevel,CHAPTERS}')();
{
 let frame=0;const sounds=[],r=new CueReel(name=>sounds.push([frame,name]));
 r.start();
 const seen=new Set();let flashes=0,lit=false;
 for(frame=0;frame<1260;frame++){
  if(frame)r.step(1/30);
  const g=r.game,a=frame/30;
  assert.equal(CHAPTERS[r.index][0],CHAPTERS.filter(e=>e[0]<=a).at(-1)[0]);
  seen.add(r.index);
  const event=kind=>g.events.find(e=>e.type===kind);
  if(frame===37){
   const e=event('balance');assert.deepEqual(e.before,[23,2]);assert.equal(e.asked,0);assert.equal(e.n,1);
   assert.deepEqual(g.teamSize,[23,3])
  }
  if(frame===148||frame===213)assert.equal(event('join').n,frame===148?0:1);
  if([300,330,360].includes(frame))assert.equal(Math.ceil(g.end-g.t),13-frame/30);
  if([427,470,510,560].includes(frame))assert.equal(g.displayEnergy(0),[427,470,510,560].indexOf(frame)*100+100);
  if(frame===565){let u=g.liveUlt();assert.equal(u.n,0);assert.equal(u.best.length,3);
   assert.deepEqual(u.best.map(p=>p.name),g.top(0).slice(0,3).map(p=>p.name));assert.equal(g.energy[0],0)}
  if(frame===590)assert.equal(g.displayEnergy(0),0);
  if(event('battery')){
   const e=event('battery');assert.equal(e.cell,2);assert.equal(g.energy[1],300);
   const on=flashLevel(g.t-e.t)>.5;if(on&&!lit)flashes++;lit=on
  }
  if(frame===834){assert.equal(event('drop').n,0);assert.equal(g.supply[0],2)}
  if(frame===955){let h=g.rec[0];assert(h.bonus);assert.equal(g.round,2);assert.equal(h.damage,164);assert.equal(h.dropGain,15)}
  if(frame===1111||frame===1198){let e=event('follow');assert.equal(e.n,frame===1111?0:1);assert(g.follows.has(e.p.name))}
 }
 assert.equal(flashes,2);assert.equal(seen.size,9);
 assert.equal(sounds.filter(([f,id])=>f>=270&&f<390&&id==='hit').length,3);
 r.step(1/30);assert(!r.active)
}
for(let part=1;part<=7;part++){
 const r=new CueReel();r.start(part);
 for(let k=0;k<600&&r.active;k++)r.step(1/30);
 assert(!r.active)
}
console.log('七项补录通过 1260 帧时序检查，含 3 次倒数、4 格士气、3 个昵称、2 次闪烁、下轮增伤和双方关注。')
