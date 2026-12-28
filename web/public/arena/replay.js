'use strict';
// 独立的录制脚本。每个分镜使用同一套 Game 和 renderer，不改动主播正在进行的对局。
const CHAPTERS=[
 [0,1,'自动编队','红队多出 21 人，发送「红」的观众编入蓝队'],
 [4,2,'头像光球入场','追踪红蓝头像的飞行轨迹和落位光环'],
 [9,3,'最后三秒','八张招式牌随倒计时同步脉冲'],
 [13,4,'点赞积攒士气','每 100 赞点亮一格，四格蓄满触发合击'],
 [18,5,'合击奥义','全屏泛起队伍色光晕，弹出本队贡献前三'],
 [22,6,'能量电池','橙黄能量波自下而上扫屏，新增士气格闪烁两次'],
 [26,7,'神秘空投','全服公告滚动播报，下回合本队伤害增加 10%'],
 [30,7,'空投增伤生效','下一回合的伤害数字带有动态火焰描边'],
 [36,7,'首次关注','按钮闪光，头像旁佩戴队伍色徽章，贡献加 20 分']
];
function CueReel(sound=()=>{}){
 const self=this;let g,scene=-1,local,started=false,list=[],p;
 this.elapsed=0;this.until=42;this.active=false;this.index=-1;
 this.start=(part=0)=>{
  self.elapsed=part===5?17.36:part?CHAPTERS.find(e=>e[1]===part)[0]:0;
  self.until=part?(CHAPTERS.find(e=>e[1]>Math.max(part,part===4?5:part))?.[0]||42):42;
  self.active=true;scene=-1;self.step(0)
 };
 function action(t,fn){list.push({t,fn})}
 function setup(id){
  const fresh=()=>{g=new Game((...v)=>{if(started)sound(...v)});g.enableBots=false;g.start();self.game=g};
  scene=id;list=[];started=false;fresh();
  function clear(){g.events=[];g.last.fill(-12);g.t=3;g.end=20}
  function actors(){
   p=[];for(let i=0;i<24;i++)p.push(g.join(NAMES[i],i%2,true));
   p.forEach((a,i)=>g.vote(a,i%2?((i%8<4)?7:4+(i%3)):(i%6===0?i%4:0),true));clear()
  }
  if(id===0){
   for(let i=0;i<25;i++)g.join(NAMES[i],i===1||i===3?1:0,true);
   clear();action(.52,()=>g.join('渔歌',0))
  }else if(id===1){
   clear();action(.23,()=>g.join('逐风',0));action(2.45,()=>g.join('听雪',1))
  }else if(id===2){
   actors();g.t=16.30;
  }else if(id===3){
   actors();g.round=2;g.field=1;
   action(.46,()=>g.like(p[0],100));action(1.82,()=>g.like(p[2],100));
   action(3.18,()=>g.like(p[4],100));action(4.99,()=>g.like(p[0],100))
  }else if(id===5){
   actors();g.like(p[1],100);g.like(p[3],100);g.tick(1.8);
   action(.72,()=>g.give(p[1],2))
  }else if(id===6){
   actors();action(.53,()=>g.give(p[0],4))
  }else if(id===7){
   // 通过一个已完成的正常回合传递空投增益，随后仅跳过等待。
   actors();g.give(p[0],4);g.tick(3.1);g.lock();g.tick(8.01);g.next();
   for(let i=0;i<24;i++)g.vote(p[i],i%2?4:(i%8===0?3:1),true);
   g.events=[];g.last.fill(-1);g.lock();
  }else{
   actors();g.like(p[0],18);g.like(p[1],17);g.tick(1.6);
   action(.33,()=>g.promote(p[0],'follow'));action(3.15,()=>g.promote(p[1],'follow'))
  }
  started=true;local=0
 }
 this.step=dt=>{
  if(!self.active)return;
  self.elapsed+=dt;
  if(self.elapsed>=self.until-1e-8){self.active=false;return}
  const at=CHAPTERS.findLastIndex(ch=>ch[0]<=self.elapsed+1e-8);
  const id=at===4?3:at;
  if(id!==scene)setup(id);
  const target=self.elapsed-CHAPTERS[id][0];self.index=at;
  while(list.length&&list[0].t<=target+1e-8){
   let e=list.shift();g.tick(Math.max(0,e.t-local));local=e.t;
   let ok=started;started=dt>0||target-e.t<.05;e.fn();started=ok
  }
  if(id===7&&local<3.637&&target>=3.637){started=false;g.tick(3.637-local);g.tick(3.045);local=3.637;started=true}g.tick(Math.max(0,target-local));local=target;
  return g
 }
}
// 仅在七项补录模式使用底部说明栏。常规对局保留全部礼物位。
function reelLabel(c,reel){
 const a=reel.elapsed,i=reel.index,[start,num,title,desc]=CHAPTERS[i],gold='#ffe1a3',p=(a-start)/((CHAPTERS[i+1]?.[0]||42)-start);
 const sans='"Microsoft YaHei","PingFang SC","Noto Sans CJK SC","Noto Sans CJK JP",sans-serif',serif='"STKaiti","KaiTi","Noto Serif CJK SC","Noto Serif CJK JP",serif';
 c.save();c.textAlign='left';c.textBaseline='middle';c.fillStyle='#090e1e';c.fillRect(0,1107,720,173);
 function grad(x,y,w,h,colors){let g=c.createLinearGradient(x,y,x+w,y+h);colors.forEach((s,j)=>g.addColorStop(j/(colors.length-1),s));return g}
 c.fillStyle=grad(0,1107,720,146,['#332024','#171526','#0d2138']);c.fillRect(0,1107,720,173);
 c.fillStyle=grad(0,1107,720,0,['#e85232','#ffdf88','#3cbefa']);c.fillRect(0,1107,720,2);
 c.fillStyle=grad(28,1130,104,0,['#f6cb83','#ffe8b8']);c.beginPath();c.roundRect(27,1132,111,46,8);c.fill();
 c.font='bold 24px Arial,sans-serif';c.fillStyle='#321e15';c.fillText('0'+num+' / 07',43,1157);
 c.font='900 32px '+serif;c.fillStyle=gold;c.fillText(title,161,1155,398);
 c.font='600 19px '+sans;c.fillStyle='#b4c5df';c.fillText('特效补录',601,1155);
 c.font='600 23px '+sans;c.fillStyle='#fff7e8';c.fillText(desc,29,1214,666);
 c.fillStyle='#ffffff22';c.fillRect(29,1255,662,5);
 c.fillStyle=grad(27,1255,660,0,['#d38f4b','#ffe5a6']);c.fillRect(29,1255,662*clamp(p),5);
 c.restore()
}
