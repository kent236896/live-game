'use strict';
// 场景和界面共用 720 × 1280 设计分辨率。镜头空间的 z 轴朝向观众。
function renderer(c,tex,make,scene3d=null){
 const PI=Math.PI,T=PI*2,C=Math.cos,S=Math.sin,F=Math.floor,A=Math.abs;
 const rng=x=>{let a=S(x*91.346+35.92)*8235.372;return a-F(a)};
 const red='#ff5241',blue='#40bdff',gold='#ffdb8c',white='#fff8e7',dim='#b9c7e1';
 const colors=['#ff4414','#b754ff','#ffbd20','#29efc2','#137bff','#ee8439','#35dbff','#74ed34'];
 const pale=['#ffac81','#89eaff'],team=[red,blue],base=['#4a1420','#0d305c'];
 const moves=['焚天烈火','九霄惊雷','金锋破阵','千旋疾风','潮生沧海','裂地崩岩','霜华绝刃','万木缠龙'];
 const glowCache={},thumbnails=[];
 const serif='"STKaiti","KaiTi","Noto Serif CJK SC","Noto Serif CJK JP",serif';
 const sans='"Microsoft YaHei","PingFang SC","Noto Sans CJK SC","Noto Sans CJK JP",sans-serif';
 let g,t,w,active,ult;
 function path(ps,close=false){c.beginPath();c.moveTo(...ps[0]);for(let i=1;i<ps.length;i++)c.lineTo(...ps[i]);if(close)c.closePath()}
 function stroke(col,l=1){c.strokeStyle=col;c.lineWidth=l;c.stroke()}
 function poly(ps,col,edge,l){path(ps,true);c.fillStyle=col;c.fill();if(edge)stroke(edge,l)}
 function line(ps,col,l=1){path(ps);stroke(col,l)}
 function rect(x,y,w,h,col,r=0,br,l=1){c.fillStyle=col;if(!r&&!br){c.fillRect(x,y,w,h);return}c.beginPath();c.roundRect(x,y,w,h,r);c.fill();if(br)stroke(br,l)}
 function circle(x,y,r,col,br,l=1,ry=r){c.beginPath();c.ellipse(x,y,r,ry,0,0,T);if(col){c.fillStyle=col;c.fill()}if(br)stroke(br,l)}
 function clip(x,y,w,h){c.beginPath();c.rect(x,y,w,h);c.clip()}
 function grad(x,y,x1,y1,...cs){let a=c.createLinearGradient(x,y,x1,y1);cs.forEach((k,i)=>a.addColorStop(i/(cs.length-1),k));return a}
 const vg=(y,h,...cs)=>grad(0,y,0,y+h,...cs),hg=(x,h,...cs)=>grad(x,0,x+h,0,...cs);
 function light(x,y,r,col,a=1,h=r){
  if(r<.2||a<=0||h<=0)return;
  let im=glowCache[col];if(!im){
   im=make(160,160);let m=im.getContext('2d'),br=m.createRadialGradient(80,80,0,80,80,80);
   for(let [f,k] of [[0,'ff'],[.16,'be'],[.45,'54'],[.75,'13'],[1,'00']])br.addColorStop(f,col+k);m.fillStyle=br;m.fillRect(0,0,160,160);glowCache[col]=im}
  c.save();c.globalCompositeOperation='lighter';c.globalAlpha*=clamp(a);c.drawImage(im,x-r,y-h,r*2,h*2);c.restore();
 }
 function star(x,y,s,col='#fff7cd',ratio=1){poly([[x-s,y],[x-s*.14,y-s*.15],[x,y-s*ratio],[x+s*.14,y-s*.15],[x+s,y],[x+s*.14,y+s*.15],[x,y+s*ratio],[x-s*.14,y+s*.15]],col)}
 function msg(s,x,y,sz,col=white,align='center',family=sans,b=700,border=0,max=800){
  c.font=b+' '+sz+'px '+family;c.textAlign=align;c.textBaseline='middle';
  if(border){c.strokeStyle='#0b0c1cee';c.lineWidth=border;c.strokeText(''+s,x,y,max)}
  c.fillStyle=col;c.fillText(''+s,x,y,max);
 }
 function num(s,x,y,size,col=white,align='center',border=0){msg(s,x,y+1,size,col,align,'Arial,"Liberation Sans",sans-serif',900,border)}
 function icon(i,x,y,s,mode='screen',a=1){
  if(i<0||i>15)return;
  let im=thumbnails[i];if(!im){im=make(180,180);let k=im.getContext('2d');const d=tex.icons.width/4;
   k.drawImage(tex.icons,d*(i%4)+1,[0,313,625,925][F(i/4)]+2,d-2,[310,310,297,326][F(i/4)],0,0,180,180);thumbnails[i]=im}
  c.save();c.globalAlpha*=clamp(a);c.globalCompositeOperation=mode;c.drawImage(im,x-s/2,y-s/2,s,s);c.restore();
 }
 function brush(i,x,y,width){let h=tex.brush.height/4;c.save();c.globalCompositeOperation='screen';c.drawImage(tex.brush,0,h*i+2,tex.brush.width,h-4,x-width/2,y-width/8,width,width/4);c.restore()}
 function facet(x,y,b,h,k,fill,edge,sw=1){poly([[x+k,y],[x+b-k,y],[x+b,y+k],[x+b,y+h-k],[x+b-k,y+h],[x+k,y+h],[x,y+h-k],[x,y+k]],fill,edge,sw)}
 function gem(x,y,r,fill,edge,l=1){poly([[x-r,y],[x,y-r],[x+r,y],[x,y+r]],fill,edge,l)}
 function avatar(p,x,y,r,showBadge=true){
  c.save();circle(x,y,r,'#0d1226');c.clip();icon(p.icon,x,y,2*r,'source-over');c.restore();circle(x,y,r,null,pale[p.n],2);
  if(showBadge&&g.follows.has(p.uid??p.name)&&r>14)shield(x+r*.88,y-r*.56,r*.49,p.n)
 }
 function halo(x,y,r,col,spin=0,flat=.26){
  c.save();c.translate(x,y);c.scale(1,flat);c.rotate(spin);circle(0,0,r,null,col,1.6);circle(0,0,r*.89,null,col,1);
  for(let i=0;i<12;i++){c.rotate(PI/6);c.beginPath();c.arc(0,0,r*.95,.03,.44);stroke(col,i%2?4:2);gem(r*.88,0,r*.045,col);if(i%3===0){line([[r*.6,0],[r*.82,-r*.13],[r*.76,0],[r*.82,r*.13],[r*.6,0]],col,2)}}
  c.restore()
 }
 function dais(n,x,y,h){
  const co=team[n],p=pale[n];let q=t*.52*(n?-1:1),r=153;
  c.save();c.translate(x,y);
  light(0,-24,208,co,.44,150);
  for(let j=0;j<3;j++)circle(0,16+j*15,r-13-j*34,'#111624',j===1?co:'#c59857',2,39-j*5);
  for(let i=0;i<12;i++){
   let a=i*PI/12,b=(i+1)*PI/12,X=-C(a)*r,Y=S(a)*37,U=-C(b)*r,V=S(b)*37;
   poly([[X,Y],[U,V],[U*.85,V+29],[X*.85,Y+29]],vg(Y,33,'#192035',n?'#163054':'#481c27','#0c1120'),'#916a52',1.3);
   poly([[X,Y+4],[U,V+4],[U*.955,V+10],[X*.955,Y+10]],co);line([[X,Y+3],[U,V+3]],p,2);
   if(i%2===0)gem((X+U)*.47,(Y+V)*.5+19,5,p,'#563637')
  }
  circle(0,0,r,'#0c1124','#f4ca85',3,37);circle(0,0,141,n?'#1a335a':'#4c1c29',co,4,34);
  light(0,0,162,co,.8,45);halo(0,0,143,p,q,.24);halo(0,0,100,co,-q,.24);
  light(0,28,200,co,.5,16);circle(0,0,67,'#05091bb3',null,0,12);
  for(let i=0;i<5;i++){let a=q*1.4+T*i/5;star(143*C(a),35*S(a),4+3*S(t*5+i),white,1.6)}
  c.restore();
 }
 // 变截面装甲网格。局部骨架计算后透视投影，按三角面片深度绘制。
 const add=(a,b)=>[a[0]+b[0],a[1]+b[1],a[2]+b[2]],sub=(a,b)=>[a[0]-b[0],a[1]-b[1],a[2]-b[2]],mul=(a,s)=>[a[0]*s,a[1]*s,a[2]*s],lerp=(a,b,u)=>add(a,mul(sub(b,a),u));
 const cross=(a,b)=>[a[1]*b[2]-a[2]*b[1],a[2]*b[0]-a[0]*b[2],a[0]*b[1]-a[1]*b[0]],unit=a=>mul(a,1/(Math.hypot(...a)||1));
 const metal=['#412035','#854326','#d98533','#ffc963','#fff0bb','#fff9d5'],frost=['#162751','#2b6098','#579dc8','#8adef6','#d3faff','#ffffff'],dark=['#070a18','#151427','#242a40','#393d5b','#4f5c78','#8999ba'];
 const silk=[['#2c0f20','#701329','#bd202c','#f43b23','#ff6b2d','#ffbf69'],['#0a1541','#173280','#1850b8','#1684e6','#2ed4fd','#b5f6ff']];
 function actor(n,m){
  const d=n?-1:1,M=n?frost:metal,B=silk[n],co=team[n],paleC=pale[n];
  let {lunge,hit,swing,atk,cast,power,lift,kick,twist,bend,slam}=m,time=t*3+n*2;
  let yaw=.32+.1*S(time*.6)-.56*swing+.13*hit+twist,cs=C(yaw),sn=S(yaw);
  const x=153+414*n+d*(lunge*97-hit*26),y=582+S(t*2.1+n)*4-lift,zoom=1.03+lunge*.1;
  function proj([a,b,z]){
   let u=a*cs-z*sn,v=z*cs+a*sn,scale=zoom*1050/(1050-v);
   return [x+d*(u+v*(x-360)*d/2600)*scale,y+(-b+v*.16)*scale,v]
  }
  let faces=[];
  function face(ps,col,bias=0,edge=null){
   const pts=ps.map(proj);let z=0;for(let q of pts)z+=q[2];faces.push([z/pts.length+bias,pts,col,edge])
  }
  function tube(a,b,ra,rb,p,k=6,dep=1,bias=0,offset=0){
   const dir=unit(sub(b,a)),e=unit(cross(dir,A(dir[2])>.98?[1,0,0]:[0,0,1])),f=cross(e,dir);
   let aa=[],bb=[],sh=[];
   for(let i=0;i<k;i++){
    let u=T*(i+.5)/k,r=add(mul(e,C(u)),mul(f,S(u)*dep)),nu=u+PI/k;
    aa.push(add(a,mul(r,ra)));bb.push(add(b,mul(r,rb)));
    const L=add(mul(e,C(nu)),mul(f,S(nu)));
    let li=.17+.52*L[0]+.64*L[1]+.17*L[2];if(L[0]<-.55)li+=.55;if(L[2]>.9)li+=.14;
    sh.push(p[clamp(Math.round(5*li)+offset,0,5)])
   }
   for(let i=0;i<k;i++){
    let j=(i+1)%k;
    let ab=proj(aa[i]),ac=proj(aa[j]),ad=proj(bb[i]);
    if(d*((ac[0]-ab[0])*(ad[1]-ab[1])-(ac[1]-ab[1])*(ad[0]-ab[0]))<0)continue;
    face([aa[i],aa[j],bb[j],bb[i]],sh[i],bias)
   }
   if(rb>1&&dir[2]>.26)face(bb,p[2+clamp(offset,-2,2)],bias-.8);
   if(ra>1&&dir[2]<-.18)face(aa,p[1],bias-1);
  }
  function armor(a,b,r,P,torso=false){
   let sections=torso?[[0,.65,dark],[.24,.74,B],[.3,.8,M],[.45,.84,dark],[.52,.92,M],[.86,1.22,B],[.94,1.17,M],[1,.67,dark]]:[[0,.78,dark],[.14,.86,M],[.31,1,B],[.4,1.08,M],[.72,1.12,P],[.81,1.12,M],[.94,.85,dark],[1,.69,M]];
   let prev=sections[0];
   for(let z of sections.slice(1)){tube(lerp(a,b,prev[0]),lerp(a,b,z[0]),r*prev[1],r*z[1],z[2],6,torso?1.18:1);prev=z}
  }
  function spike(a,b,r,p=M){tube(a,b,r,.03,p,5,1,1,1)}
  function jewel(a,r){
   let f=add(a,[0,0,r*.55]),v=[[0,r,0],[r*.69,0,0],[0,-r,0],[-r*.69,0,0]].map(h=>add(a,h));
   for(let i=0;i<4;i++)face([f,v[i],v[(i+1)%4]],[M[5],M[3],M[1],M[4]][i],7)
  }
  const lean=10*lunge+10*swing-24*hit-8*cast-27*kick+17*slam,low=3*S(time)+4*power-10*lunge-6*hit-23*bend;
  const hip=[-5,86+low,0],chest=add(hip,[8+lean,56-5*hit,0]),head=add(chest,[7-5*hit,23,0]);
  // 飘带由连续横截面构成，尾端相位逐渐滞后。
  function ribbon(start,len,dy,width,phase,P){
   let prev;
   for(let i=0;i<=10;i++){
    let u=i/10,theta=4*t-u*7+phase,k=width*(1-u**3),o=add(start,[-u*len,dy*u+(2+u*12)*S(theta)+u*(lunge*35-hit*18),u*14*C(theta*.63)]);
    let q=[[0,-k,0],[0,k*.1,k*.5],[0,k,0]].map(a=>add(a,o));
    if(i){face([prev[0],prev[1],q[1],q[0]],P[1+(C(theta)>0?1:0)],-6);face([prev[1],prev[2],q[2],q[1]],P[3+(S(theta)>.1?1:0)],-6,M[2])}
    prev=q
   }
  }
  ribbon(add(chest,[-8,3,-15]),137,-31,11,n,B);ribbon(add(chest,[-4,4,-15]),115,18,7,n+2,B);ribbon(add(hip,[-4,0,-10]),96,-66,13,1,dark);
  for(let side of [-1,1]){
   let a=add(hip,[side*-4,0,side*11]),ankle=[side>0?-55:53,10,side*24],knee=add(lerp(a,ankle,.5),[side>0?4:17,side>0?-4:5,side*5]);
   if(side<0){
    ankle=lerp(ankle,add(hip,[92,31+12*atk,-6]),kick);
    knee=lerp(knee,add(hip,[48,22+12*atk,-8]),kick);
    m.foot=proj(add(ankle,[19,0,1]))
   }else{
    ankle=lerp(ankle,add(hip,[-42,-57,16]),clamp(lift/77));
    knee=lerp(knee,add(hip,[6,-36,22]),clamp(lift/77))
   }
   tube(ankle,add(ankle,[23,-3,2]),11,7,dark,6,1,0);tube(add(ankle,[12,-2,1]),add(ankle,[24,-3,2]),9,6,M);
   tube(a,knee,17,12,dark);armor(ankle,knee,12,dark);tube(knee,add(knee,[9,6,1]),13,9,M);spike(add(knee,[5,4,0]),add(knee,[14,16,0]),7);
   let hem=add(lerp(a,knee,.95),[-13-lunge*12,0,side*10]);
   tube(hem,a,19,12,B,6,.58,1);tube(hem,lerp(hem,a,.12),19.5,19,M,6,.62,2);
   if(side>0){jewel(add(hem,[5,13,12]),11);jewel(add(knee,[5,0,12]),8)}
  }
  armor(hip,chest,20,B,true);tube(add(hip,[0,-4,0]),add(hip,[0,8,0]),21,19,M,8,1.14);
  jewel(add(hip,[7,3,21]),9);jewel(add(lerp(hip,chest,.73),[6,0,26]),14);
  tube(chest,add(chest,[4,13,0]),18,15,B,8,1.12,4,1);
  // 关节出拳、护臂与分段肩甲
  for(let side of [-1,1]){
   let front=side<0,reach=front?Math.max(0,swing):Math.max(0,-swing),shoulder=add(chest,[front?10:-9,-6,side*20]);
   let elbow=add(shoulder,[front?21:-16,-29,side*9]),fist=add(elbow,[front?27:29,front?16:5,front?4:11]);
   fist=lerp(fist,add(shoulder,[67,13+17*atk,0]),reach);
   elbow=lerp(elbow,add(shoulder,[33,4+8*atk,side*5]),reach);
   fist=lerp(fist,add(chest,[34,26,side*12]),hit);
   if(front){fist=lerp(fist,add(chest,[50,39,0]),cast);elbow=lerp(elbow,add(chest,[30,12,-14]),cast)}
   if(slam){
    elbow=lerp(elbow,add(chest,[23,-35,side*16]),slam);fist=lerp(fist,add(chest,[43,-69,side*9]),slam)
   }
   tube(shoulder,elbow,13,11,dark);armor(elbow,fist,12,M);
   tube(add(fist,[-3,0,0]),add(fist,[11,4,0]),10,8,B,6,1,3,1);
   for(let j=0;j<3;j++){let v=add(shoulder,[-j*5,-3+j*6,side*j*2]);tube(v,add(v,[0,5,0]),18-j,16-j,j===1?B:M,7,1,3);spike(v,add(v,[-23-j*3,7+j*5,side*6]),10,j===2?M:B)}
   if(!front)jewel(add(shoulder,[-2,4,20]),11);
   if(front)m.fist=proj(add(fist,[14,3,0]));
   if(front&&active&&active.n===n&&m.e===2&&m.power>.12){
    const r=active.a,angle=PI*.46+1.15*C(r*10.5),vec=[C(angle),S(angle),.19],ort=[-S(angle),C(angle),0];
    let origin=add(fist,[8,5,5]),guard=add(origin,mul(vec,18)),tip=add(guard,mul(vec,100*m.power));
    tube(add(origin,mul(vec,-20)),guard,3.5,4,M);tube(add(guard,mul(ort,-16)),add(guard,mul(ort,16)),4,3,metal);
    for(let v of [-1,1])face([guard,add(guard,mul(ort,v*8)),tip],v===1?'#fff8c6':'#ffb33a',9,'#fff8d8');
    m.blade=proj(tip);
   }
  }
  // 兽面金盔、眉锋、面具、双翼角冠
  const H=(a,b,z)=>add(head,[a,b,z]);
  tube(H(0,-14,0),H(0,8,0),13,18,dark,8);tube(H(0,8,0),H(-4,17,0),18,11,B,8,1,0,1);
  for(let side of [-1,1]){
   let i=side;
   spike(H(-3,2,10*i),H(-27,-14,17*i),10,B);spike(H(-4,8,11*i),H(-29,11,20*i),8);
   tube(H(7,9,11*i),H(-6,23,16*i),6,4,M);spike(H(-6,23,16*i),H(-19,39,18*i),4);
   face([H(17,3,0),H(5,8,16*i),H(17,-3,8*i)],M[3],3);
   face([H(18,-3,0),H(6,1,17*i),H(16,-6,8*i)],'#fffba1',8);
   face([H(17,-7,2*i),H(1,-2,16*i),H(9,-16,9*i)],M[2],4);
  }
  spike(H(16,2,0),H(21,19,0),5);spike(H(15,-3,0),H(18,-15,0),5);
  for(let i=0;i<4;i++)spike(H(-5,16,i-3),H(-36-i*6,21+12*S(i+t*4),i*4),9-i,B);
  ribbon(H(-7,13,-5),83,17,6,1.7,B);
  faces.sort((a,b)=>a[0]-b[0]);
  c.save();c.lineJoin='round';for(let f of faces){let pts=f[1];c.beginPath();c.moveTo(pts[0][0],pts[0][1]);for(let i=1;i<pts.length;i++)c.lineTo(pts[i][0],pts[i][1]);c.closePath();c.fillStyle=f[2];c.fill();stroke(f[3]||f[2],f[3]?1.2:.65)}c.restore();
  let eye=proj(H(13,-3,11));
  let mask=[H(16,-3,8),H(14,-12,12),H(7,-8,15),H(1,2,17)].map(proj).map(q=>q.slice(0,2));
  poly(mask,'#0b1022',M[3],.75);
  line([[eye[0]-9*d,eye[1]-4],[eye[0]+3*d,eye[1]]],M[5],2);light(eye[0],eye[1],14,paleC,.9,6);light(eye[0],eye[1],25,co,.75,2);
  m.body=proj(lerp(chest,hip,.34));light(m.body[0],m.body[1],87,'#fff5d7',hit*.75);
  m.x=x;m.y=y;
 }

 function spray(x,y,life,color,count,size,seed=1,gravity=80){
  if(life<=0||life>=1)return;
  c.save();c.globalCompositeOperation='lighter';c.globalAlpha*=(1-life)**.8;
  for(let i=0;i<count;i++){
   const k=i*15.46+seed,r=rng(k),a=rng(k+4)*T,length=(.24+.9*rng(k+2))*size*ease(life),u=C(a),v=S(a);
   let sx=x+u*length,sy=y+v*length*.81+life*life*gravity,tail=2+r*(1-life)*size*.24,b=1+r*2;
   poly([[sx+b*v,sy-b*u],[sx-b*v,sy+b*u],[sx-u*tail,sy-v*tail]],r>.78?'#ffeaca':color);
   if(i%7===0)light(sx,sy,15,color,.75)
  }
  c.restore()
 }
 function slash(x,y,ang,r,k,col,ratio=.38){
  if(k<0||k>1)return;
  c.save();c.translate(x,y);c.rotate(ang);c.scale(r,r*ratio);c.globalCompositeOperation='lighter';c.globalAlpha*=Math.min(1,(1-k)*1.5);
  for(let pass=0;pass<4;pass++){
   const path=[],tail=[];let b=[.46,.2,.075,.018][pass];
   for(let i=0;i<=24;i++){
    let f=i/24,theta=PI*(-1.16+(ease(k)*.75)+f*1.16),width=(1+.06*pass),h=width-b*S(f*PI);
    path.push([C(theta)*width,S(theta)*width]);tail.push([C(theta)*h,S(theta)*h])
   }
   poly(path.concat(tail.reverse()),[col+'45',col+'b0','#fff4e3',col][pass]);
  }
  c.restore()
 }
 function bolt(x,y,X,Y,col,k,width){
  let p=[[x,y]];for(let i=1;i<14;i++){let v=i/14;p.push([mix(x,X,v)+40*(rng(k+i)-.5),mix(y,Y,v)+37*(rng(k-i)-.5)])}p.push([X,Y]);
  line(p,col+'44',width*6);line(p,col,width*2.3);line(p,'#fff',width)
 }
 function element(e,x,y,r,k,s,dir){
  if(k<0||k>=1||e<0)return;
  let col=colors[e];c.save();c.translate(x,y);c.scale(dir*r*(e===2?.72:1),r);c.globalCompositeOperation='lighter';c.globalAlpha*=Math.min(1,(1-k)*2)*(e===6||e===2?.70:.88);light(0,0,125,col,.69);
  if(e===1){
   for(let i=0;i<4;i++)bolt((i-1.5)*95,-216+42*S(i),5*i-15,54,col,F(k*19)+i*26,i===1?3:1.3);
   bolt(149,-14,-135,20,col,F(k*14)+3,1.8)
  }else if(e===2||e===6||e===5){
   for(let i=0;i<9;i++){
    let a=(i-4)*.29,ice=e===6,earth=e===5,h=ice?30:earth?18:10;
    c.save();c.translate((i-4)*19,earth?66-ease(k)*(32+120*rng(i+61))+k*k*139:ice?83:-170+ease(k*1.8)*226);
    c.rotate(earth?k*11+i:ice?a*.72:-.68);
    let b=(earth?27:142)*(1.12-.38*rng(i+3))*ease(k*6);if(!earth&&!ice)b+=24;
    poly([[-h,0],[0,-b],[h,-8],[0,9]],col+'95');poly([[0,9],[0,-b],[h,-8]],earth?'#ffc86b':'#b8f6ff');
    line([[-h,0],[0,-b],[h,-8]],'#ffeabd',2.4);
    if(earth)poly([[-h,0],[0,-b],[-30,-21]],'#ae6332');c.restore()
   }
   if(e===2)for(let i=0;i<4;i++)slash(5,0,-1+i*.66,147,k,col,.18)
  }else if(e===7){
   for(let j=0;j<4;j++){
    let p=[];for(let i=0;i<38;i++){let u=i/37,a=j*1.48+u*7+k*4,dx=C(a)*(40+u*60),dy=99-u*242*ease(k*3)+S(a)*26;
     p.push([dx,dy]);if(i%5===0)poly([[dx,dy],[dx+22*C(a),dy-8],[dx+44*C(a),dy-29],[dx+10*C(a),dy-17]],i%2?'#55c826':'#c7ed41')
    }
    line(p,'#509525',8);line(p,col,2)
   }
  }else if(e===0){
   for(let j=0;j<26;j++){
    let a=rng(j+s+9)*144-72,v=(j*.137+k*1.7)%1,h=30+v*165;
    let p=8+v*25,u=a+S(j+t*8)*18;
    poly([[a-p,57-v*98],[u-12,40-h*.72],[u+31,56-h],[u+7,51-h*.74],[a+p,48-v*98]],j%2?'#f43b0a95':'#ff711b80');
    if(j%2)light(u,75-h,28,'#fc5409',.7,55)
   }
  }else{
   for(let j=0;j<9;j++){let a=(k+j/9)%1;slash(0,84-a*160,(e===4?-.55:-.14)+.14*S(a*9),e===4?134:56+95*a,(a*3)%1,col,.28);if(e===4)circle(C(a*72)*109,66-173*a,4+6*S(a*PI),'#99deff')}
  }
  c.restore();
 }
 function motion(n){
  let kick=0,twist=0,bend=0,slam=0,L=0,H=0,P=0,U=0,D=0,sw=0,cast=0,lift=0,atk=0,e=g.selected[n];
  if(active){
   let {a,j,k}=active,wind=clamp(a/.36)*clamp((2.75-a)/.52);
   if(n===active.n){
    e=active.e;L=wind*(.8+.2*C(k*19));P=wind;cast=clamp(1-a*3)+.9*clamp((a-1.85)*7)*clamp((2.24-a)*13);
    if(j>=0){sw=(j%2?-1:1)*Math.max(0,1-k*4);atk=S(j*2.9);lift=wind*(12+8*S(a*9))+40*cast}
    const arch=(b,v)=>S(PI*clamp((a-b)/v)),rush=(b,v)=>ease((a-b)/v);
    if(e===0){kick=arch(.81,.53);lift+=24*kick+39*arch(1.82,.76);sw+=.42*arch(2.06,.44)}
    if(e===1){lift+=52*arch(.89,.82)+37*arch(1.93,.65);kick=arch(1.08,.48);twist=.65*S(14*a)*wind;L+=.19*arch(.18,.54)}
    if(e===2){twist=.54*wind*C(a*10.5);L+=.18*arch(1.24,.64);lift=14*arch(1.8,.75);bend=.53*arch(1.93,.65)}
    if(e===3){twist=T*rush(.83,.65);kick=arch(.45,.6)+arch(1.82,.72);lift+=72*arch(.64,1.04)+24*kick}
    if(e===4){kick=arch(.92,.53)+arch(1.89,.58);lift+=34*kick;bend=.6*arch(.1,.6)}
    if(e===5){bend=arch(.21,.53)+arch(1.88,.82);slam=arch(.21,.53)+arch(2.01,.6);lift=56*arch(.62,.71)+58*arch(1.61,.53);L*=.62}
    if(e===6){twist=.45*S(7*a)*wind;lift+=45*arch(.34,1.28);kick=arch(1.18,.57);cast=Math.max(cast,arch(1.8,.95))}
    if(e===7){lift+=26*arch(.5,.92);L*=.73;slam=arch(1.86,.64);bend=.82*slam;cast=Math.max(cast,arch(.31,.57))}
    if(j>=0&&k<.069){sw*=1.12;lift*=1.06}
   }else if(j>=0){H=(1-ease(k/(j===6?.65:.28))**2);lift=H*(j===6?68:20)}
  }else if(ult){let a=t-ult.t;
   if(ult.n===n){P=1;cast=clamp(a*3)*clamp((2.8-a)*2);lift=cast*48;sw=a>1.2?1:0;L=cast*.5}
   else if(a>1.16&&a<2.6){H=(.65+.28*S(a*28))*clamp((2.6-a)*2);lift=42*H}
  }else{
   let event=g.events.findLast(q=>q.type==='vote'&&q.n===n),u=event?(t-event.t):2;
   let v=g.counts.slice(n*4,n*4+4);if(Math.max(...v)>0)e=n*4+v.indexOf(Math.max(...v));
   if(u<.48){e=event.e;P=.69*S(PI*u/.48);sw=(event.p.id%2?-1:1)*P;L=P*.22}
  }
  return {kick,twist,bend,slam,lunge:L,hit:H,swing:sw,atk,cast,power:P,lift,e}
 }
 function emit(n,m){
  let d=n?-1:1,[x,y]=m.fist,col=colors[m.e],a=t*3+n;
  if(m.hit>.02)return;
  if(m.blade){let [hx,hy]=m.blade;light(hx,hy,63,'#ffbb14',.78);star(hx,hy,17,white)}
  if(m.kick>.05){
   let [ax,ay]=m.foot;
   light(ax,ay,64,col,m.kick);light(ax,ay,20,'#fff4d6',m.kick);slash(ax-d*37,ay+24,-.78*d,83,1-m.kick*.9,col,.53)
  }
  light(x,y,49+41*m.power,col,.85+.12*S(t*5));light(x,y,14+13*m.power,'#fffcd4',.98);
  const u=1+.4*m.power;
  for(let j=0;j<3;j++)slash(x,y,a*1.3+j*T/3,19*u,(t*.9+j/3)%1,col,.73);
  for(let i=0;i<13;i++){let b=(i/13+t*1.4)%1,h=rng(i)*T;
   circle(x+C(h+b)*b*31*u-d*b*b*11,y+S(h+b)*b*32*u-b*13,2.8*(1-b),i%3?col:white)}
  if(!active&&m.power>.22){slash(x-d*23,y+32,-d*.74,85,m.power,col,.45);light(x,y,47,col,.6)}
 }
 function attack(ms){
  const {a,e,j,k,n}=active,d=n?-1:1,m=ms[n],o=ms[1-n],col=colors[e],end=360+d*177,ey=463;
  const [X,Y]=m.kick>.48?m.foot:m.fist;
  c.save();clip(n?360:0,175,360,470);
  if(j>=0&&j<7){
   const back=ms[n],b=(a*2.5)%1;
   let u=clamp((2.83-a)*2);
   c.save();c.globalAlpha*=u*.84;
   for(let i=0;i<4;i++){
    let h=(b+i*.25)%1;
    slash(back.x-d*24,back.y-92,-.8*d+.10*S(i),Math.min(123+12*i,1.07*A(360-back.x)+16),h,col,.31)
   }
   if(j===6){let v=clamp(k/.68);spray(X,Y,v,col,58,174,8,48)}
   c.restore();
  }
  c.restore();
  let s=clamp(a*4)*clamp((2.93-a)*2);
  c.save();c.globalAlpha*=s;
  if(a<.62||a>1.82&&a<2.33){let r=(a<1?.59:1.05)*(38+45*A(S(a*5)));
   halo(X,Y,r,col,t*3,.92);light(X,Y,r*1.6,col,.83);icon(e,X,Y,r*1.45,'lighter',.94)}
  for(let i=0;i<7;i++){
   let q=a-beats(e)[i],last=i===6;if(q<-.22||q>(last?.88:.47))continue;
   let h=25*S(5+i*2.45),z=last?1.7:.82;
   // 两半场分别绘制发招与受击，在中线交接
   if(q<.09){
    let b=ease((q+.22)/.25),[ox,oy]=m.kick>.48?m.foot:m.blade||m.fist;
    let px=mix(ox,end,b),py=mix(oy,ey+h,b)-58*S(b*PI)*S(i*2);
    c.save();c.globalCompositeOperation='lighter';
    for(let f=0;f<4;f++){
     let points=[];for(let l=0;l<=14;l++){let v=clamp(b-l*.048),xx=mix(ox,end,v),yy=mix(oy,ey+h,v)-58*S(v*PI)*S(i*2)+f*7*S(v*15+f+q*14);points.push([xx,yy])}
     line(points,col+'55',z*(f?4:25));line(points,f?col:'#fffde1',f?1.5:6)
    }light(px,py,69*z,col,1);light(px,py,19*z,'#fffce5',1);c.restore();
   }
   if(q>=0){
    let life=q/(last?.88:.47),cx=end+S(i)*18,cy=ey+h;
    c.save();clip(n?0:360,172,360,490);
    if(last||i%3===0)element(e,cx,cy,last?1.06:.72,life,i,d);
    if(last&&life<.82){
     c.save();c.globalAlpha*=S(life/.82*PI)*.86;
     icon(e,cx+d*24,cy-11,142+104*life,'screen');c.restore()
    }
    if(last){
     c.save();c.globalAlpha*=1-life;halo(cx,cy,ease(life*1.8)*162,col,life*4,.93);
     for(let b=0;b<15;b++){let an=b*2.4,w=135+40*S(b*44);
      let r=ease(life*2)*w;
      line([[cx+r*C(an),cy+r*S(an)],[cx+(r+46)*C(an),cy+(r+46)*S(an)]],b%3?col:'#fff5b1',b%2?3:1)}c.restore()
    }
    slash(cx,cy,-1.04*d+i*1.6,last?195:126,life,col,.42);
    if(last)slash(cx,cy,1.25*d,243,life,'#ffe4af',.29);
    light(cx,cy,138*z,col,.74*(1-life));light(cx,cy,125*z,'#fff5de',.9*(1-life)**3,29);
    spray(cx,cy,life,col,last?115:48,last?285:167,i*41,81);c.restore();
    if(last||life<.66){c.save();c.globalAlpha*=1-life;star(cx,cy,57*z,'#fffbdc',1.25);c.restore()}
   }
  }
  hitNumbers();
  c.restore()
 }
 function hitNumbers(){
  const {j,k,n}=active,d=n?-1:1,col=colors[active.e];
  if(j>=0){
   let f=j===6?1.36:1,cx=n?556:164,cy=298-16*ease(k*8);
   c.save();c.translate(cx,cy);c.transform(1,0,-.18,1,0,0);c.scale(f*(1+.19*(1-ease(k*9))),f);
   light(0,0,126,col,.7,61);num(j+1,-30,0,85,vg(-40,84,'#fffdfa','#ffeb7b','#ff7717'),'center',8);
   msg('连击',29,6,31,white,'center',serif,900,6);c.restore();
   let dealt=Math.round(g.rec[n].damage*[.07,.15,.25,.37,.5,.65,1][j]);
   let x=360+180*d;let top=322-ease(k*4)*30;
   if(g.rec[n].bonus){
    flameNumber('−'+dealt,x,top,(j===6?68:52)+8*(1-ease(k*10)));
    msg('空投增伤 +10%',x,top+56,21,gold,'center',sans,800,5)
   }else num('−'+dealt,x,top,(j===6?67:52)+11*(1-ease(k*10)),j===6?'#fff0af':'#fff','center',7)
  }
 }
 // 可切换的三维擂台只替换场景与角色，命中数字、合击和入场光球沿用原绘制。
 function stage3d(){
  c.save();clip(0,0,720,696);
  try{scene3d(c,g)}catch(err){c.restore();c.restore();throw err}
  const ms=[0,1].map(n=>({x:153+414*n,y:582}));
  if(active){c.save();c.globalAlpha*=clamp(active.a*4)*clamp((2.93-active.a)*2);hitNumbers();c.restore()}
  if(ult)special(ult,ms);
  if(!active&&!ult&&g.phase==='pick'){
   const joined=g.events.filter(ev=>ev.type==='join').slice(-28);
   for(let e of joined)if(e.small)recruit(e);
   for(let e of joined)if(!e.small)recruit(e)
  }
  c.restore()
 }
 function special(u,ms){
  let a=t-u.t,n=u.n,d=n?-1:1,x=ms[n].x+d*72,y=ms[n].y-121,col=team[n],alpha=clamp(a*3)*clamp((3-a)*3);
  c.save();c.globalAlpha*=alpha;let z=clamp(a/1.2),rot=t*2;
  if(a<1.55){
   let r=130+135*z;halo(x,y,r,col,rot,.94);halo(x,y,r*.8,gold,-rot,.94);
   for(let i=0;i<4;i++){let b=rot+i*PI/2;icon(i+4*n,x+C(b)*r*.68,y+S(b)*r*.68,83,'lighter')}
   light(x,y,210*z,col,1);light(x,y,72*z,'#fffbe4',1);
   for(let i=0;i<45;i++){let r=320*(1-(i/45+a*1.4)%1);star(x+C(i*47)*r,y+S(i*47)*r,6,white)}
  }
  if(a>1.13){
   let k=a-1.13,b=ease(k*5),xx=mix(x,370+360*d,b),p=clamp((1.55-k)*2);c.save();c.globalCompositeOperation='lighter';c.globalAlpha*=p;
   let h=(48+S(41*t)*10)*p;
   for(let i=0;i<4;i++){
    let w=h*[3.2,1.82,1,.42][i];poly([[x,y-w*.3],[xx,y-w],[xx,y+w],[x,y+w*.3]],[col+'33',col+'88',col,'#fff9cb'][i]);
   }
   for(let i=0;i<6;i++){let p=[];for(let j=0;j<=40;j++)p.push([mix(x,xx,j/40),y+S(t*21+j*.39+i)*h*(1+j/45)]);line(p,i%2?col:'#fff4bb',3)}
   for(let i=0;i<5;i++)halo(mix(x,xx,(t*3+i/5)%1),y,94,col+'b5',t*3,.8);
   light(xx-119*d,y,300,col,1);light(xx-119*d,y,129,'#fff5df',1);c.restore();
   for(let i=0;i<4;i++)spray(360+182*d,y,(a*1.57+i/4)%1,i%2?gold:col,58,353,i*13);
   if(a>1.5)msg('合击 +25',360+160*d,419,32,white,'center',serif,900,6)
  }
  c.restore()
 }
 function stage(){
  let shake=active&&active.j>=0?((active.j===6?13:6)*(1-ease(active.k*4))):ult&&t-ult.t>1.13?4:0;
  let zoom=active?clamp(active.a*2)*clamp((2.9-active.a)*2)*(.075+.083*clamp((active.a-1.65)*2.5)):ult?.14*S(PI*(t-ult.t)/3):0;
  let sx=shake*S(t*99),sy=shake*C(t*143),zoomX=360+(active?(active.n?1:-1)*65:0);
  c.save();clip(0,0,720,696);c.translate(zoomX+sx,441+sy);c.scale(1+zoom,1+zoom);c.translate(-zoomX,-441);
  let dr=2.8*S(t*.5);c.drawImage(tex.sky,-6+dr,48,732,732);
  rect(0,40,720,173,vg(40,173,'#050713f7','#080b1cea','#080c1c00'));
  rect(0,470,720,241,vg(470,241,'#04091400','#0c102480','#070b19'));
  for(let n=0;n<2;n++){
   let x=235+n*250;light(x,250,24,team[n],.84+.15*S(t*4));light(x,250,36,pale[n],.83,3);
   light(n*720,337,170,team[n],.35);
  }
  if(active||ult)rect(0,160,720,545,vg(160,545,'#06041300','#0404109f','#06071965'));
  for(let i=0;i<98;i++){
   let x=rng(i+13)*720+11*S(t*1.2+i),y=654-((rng(i-21)*540+t*(23+54*rng(i)))%540),r=rng(i+25)*2.5;
   c.globalAlpha=.54+.34*S(t*4+i*12);if(i%6===0)light(x,y,14,team[+(x>360)],1);
   if(i%7===0)star(x,y,r*3,white);else line([[x,y],[x+1.6,y+r*2]],pale[+(x>360)],r)
  }c.globalAlpha=1;
  let ms=[motion(0),motion(1)];
  for(let n=0;n<2;n++){
   let m=ms[n],x=153+414*n,y=582+S(t*2.1+n)*4;
   dais(n,x,y,m.power);
   if(m.power>.05)light(x,497,145,colors[m.e],m.power*.78);
   if(m.lunge>.5){
    let d=n?-1:1;
    for(let i=0;i<25;i++){let u=rng(i),x0=x+d*(126*((t*6+u)%1)-120),v=376+188*rng(12+i);
     line([[x0,v],[x0-105*d*rng(i+2),v+6]],colors[m.e]+'99',1+3*u)}
   }
   actor(n,m);emit(n,m);
   let col=team[n];for(let i=0;i<13;i++){let u=(i/13+t*.72)%1,r=148-31*u,a=i*39+t*1.4,px=x+C(a)*r,py=y+32*S(a)-u*u*103;
    light(px,py,10,col,1-u);circle(px,py,1.9*(1-u),pale[n])}
  }
  if(active)attack(ms);
  if(ult)special(ult,ms);
  if(!active&&!ult&&g.phase==='pick'){
   const joined=g.events.filter(ev=>ev.type==='join').slice(-28);
   for(let e of joined)if(e.small)recruit(e);
   for(let e of joined)if(!e.small)recruit(e)
  }
  c.restore();
 }
 function label(y,s,sz=23,color=gold,wd=460){
  rect(360-wd/2,y-22,wd,44,hg(360-wd/2,wd,'#07091600','#070916dc','#070916f8','#070916dc','#07091600'));
  msg(s,360,y,sz,color,'center',serif,800,3,wd-35)
 }
 // 直播反馈使用独立的事件时间，避免被最近一条评论或礼物顶掉。
 const recent=(type,n=-1)=>g.events.findLast(a=>a.type===type&&(n<0||a.n===n));
 function softWindow(a,d,inTime=.16,outTime=.28){return clamp(a/inTime)*clamp((d-a)/outTime)}
 function shield(x,y,r,n){
  c.save();c.translate(x,y);c.scale(r/20,r/20);
  poly([[-17,-13],[0,-19],[17,-13],[15,6],[0,21],[-15,6]],vg(-18,37,'#fff6cb','#a26a22','#f7d58a'),'#130d1a',2);
  poly([[-13,-10],[0,-15],[13,-10],[11,5],[0,16],[-11,5]],vg(-12,29,pale[n],n?'#067ac8':'#db2719',base[n]));
  line([[-10,-7],[0,-10],[10,-7]],'#fffbd5',1);
  star(0,0,8,'#fffbd0',1.32);c.restore()
 }
 function counterBump(n){
  const b=recent('join',n);if(!b||b.small)return;
  let q=t-b.t;
  c.save();c.globalAlpha*=softWindow(q,1.55);
  light(n?580:140,80,76,team[n],.4,27);
  num('+1',n?541:178,65-11*ease(q),20,gold,'center',3);c.restore()
 }
 function recruit(ev){
  const a=t-ev.t,n=ev.n,d=n?-1:1,x0=360+(ev.small?98*(rng(ev.p.id)-.5):0),x1=153+414*n+(ev.small?(rng(ev.p.id+21)-.5)*144:0);
  const sc=ev.small?.39:1,travel=ev.small?.78:1.15;
  function at(q){
   q=clamp(q);const r=q*q*(3-2*q);
   return [mix(x0,x1,r)+d*29*S(PI*q),mix(635,577,r)-161*S(PI*q)]
  }
  let f=a/travel,[x,y]=at(f),p=ev.p,co=team[n],hi=pale[n],after=a-travel;
  c.save();c.globalAlpha*=softWindow(a,ev.small?1.19:2.16,.11,ev.small?.2:.34);
  if(after<.42){
   c.save();c.globalCompositeOperation='lighter';
   for(let j=0;j<22;j++){
    let u=f-j*.019,h=at(u),k=at(u-.023);
    if(u<0||u>1)continue;
    line([k,h],co+'5a',sc*(29-j*1.15));
    line([k,h],j<6?'#fff0c8':hi+'ca',sc*(9-j*.38));
    if(!ev.small&&j%2===0)star(h[0]+S(9*j+t*9)*14,h[1]+C(9*j+t*9)*14,2+j%4,hi)
   }c.restore()
  }
  if(after>=0){
   let q=after/(ev.small?.45:1.01);
   c.save();c.globalAlpha*=clamp(1-q*q);
   light(x1,582,153*sc,co,1,57*sc);
   for(let j=0;j<2;j++){let v=clamp(q*1.5-j*.26);if(v<=0)continue;
    let r=sc*(33+110*ease(v));circle(x1,580,r,null,j?hi:co,sc*5,r*.24);
    circle(x1,580,r-4*sc,null,'#fff8cb',1.5,r*.24-1*sc)
   }
   if(!ev.small){
    halo(x1,580,34+97*ease(q*1.9),hi,2*after,.24);
    for(let j=0;j<30;j++){
     let k=j*2.4,rad=37+105*ease(q*1.67)*rng(j+6),h=(30+95*rng(j))*S(PI*q);
     let X=x1+C(k)*rad,Y=578+S(k)*rad*.24-h;
     line([[X,Y],[X,Y+14+13*rng(j)]],co+'aa',2);star(X,Y,3+3*rng(j),j%2?gold:hi,1.8)
    }
   }c.restore()
  }
  let r=sc*(30+4*S(PI*clamp(f)))*(after>0?1-.47*ease(after*1.9):1);
  y-=Math.max(0,after)*15;
  light(x,y,r*2.4,co,.98);circle(x,y,r+6,'#090d23aa',co,4);avatar(p,x,y,r);
  circle(x,y,r+3,null,'#fffbcb',1.7);star(x+r*C(8*a),y+r*S(8*a),8*sc,white,1.32);
  if(!ev.small&&after<0){rect(x-55,y-79,110,31,'#080e1be8',15,hi,1.5);msg(p.name,x,y-64,20,white)}
  c.restore()
 }
 function balance(b){
  const a=t-b.t,n=b.n,d=n?1:-1,hi=pale[n];
  c.save();c.globalAlpha*=softWindow(a,b.dur);c.translate(0,-30*(1-ease(a*4)));
  light(360,302,323,team[n],.63,66);
  facet(68,239,584,124,18,grad(68,240,652,363,'#111528','#080d20',base[n]),gold,2);
  facet(75,246,570,110,13,'#ffffff00',team[n]+'b0');
  avatar(b.p,136,301,39);
  for(let i=-1;i<2;i++){let x=587+i*15-d*7*C(6*t);
   line([[x,288],[x+11*d,300],[x,312]],i===0?white:hi,5)}
  msg('自动编队',205,276,34,gold,'left',serif,900);
  msg('入伍前 '+b.before[0]+' 比 '+b.before[1],539,278,20,dim,'right');
  msg(b.p.name+' 发「'+TEAM[b.asked][0]+'」',205,326,23,white,'left',sans,700,0,193);
  msg('编入'+TEAM[n],534,326,27,hi,'right');
  star(103+518*((a*.49)%1),242,10,gold,1.46);c.restore()
 }
 function urgency(){
  const rem=g.end-t;if(rem<=0||rem>3)return 0;
  const q=(3-rem)%1;
  return Math.sin(Math.PI*clamp(q/.79))**2
 }
 function lockCue(){
  const rem=g.end-t;if(rem>3||rem<=0)return;
  let k=urgency(),r=32+10*k;
  c.save();c.globalAlpha*=clamp(rem/.16)*clamp((3-rem)*8);
  light(360,331,115,'#ff931a',.7,73);
  for(let d of [-1,1]){
   let x=360+d*50;line([[x,332],[x+d*84,332]],d>0?hg(410,84,gold,'#ffbc4600'):hg(226,84,'#ffbc4600',gold),2);
   gem(x+d*19,332,5,gold)
  }
  circle(360,331,r,'#311529dd',gold,2.8);halo(360,331,r+6,'#ffbe57',-t*.65,1);
  num(Math.ceil(rem),360,331,47+14*k,white,'center',4);
  c.restore()
 }
 function energyCells(n,x,y,width,height,large=false){
  const amount=g.displayEnergy(n),e=recent('battery',n),a=e?t-e.t:9;
  const bright=flashLevel(a),gap=large?9:5,cell=(width-3*gap)/4;
  for(let j=0;j<4;j++){
   const left=x+j*(cell+gap),hot=e&&e.cell===j?bright:0;
   let v=clamp(amount/100-j),skew=height*.32;
   const outline=[[left+skew,y],[left+cell,y],[left+cell-skew,y+height],[left,y+height]];
   poly(outline,'#080f21',hot>.15?gold:v>=1?pale[n]:'#9f9eb9',large?2:1.2);
   if(v>0){
    c.save();clip(left-1,y-1,(cell+2)*v,height+2);
    poly(outline,vg(y,height,pale[n],team[n],n?'#0068d6':'#ae1e18'));
    line([[left+skew,y+2],[left+cell-2,y+2]],'#fffdeaa0',1.5);c.restore();
    light(left+cell/2,y+height/2,cell*.82,team[n],.39*v,height*1.3)
   }
   if(hot>0){
    c.save();c.globalAlpha*=hot;poly(outline,'#fff9b7','#ffaa20',3);light(left+cell/2,y+height/2,cell*1.24,'#ffae28',.98,height*2.21);
    star(left+cell*.68,y+height/2,large?18:10,white,1.62);c.restore()
   }
  }
 }
 function expandedMeter(e){
  let n=e.n,a=t-e.t,b=e.type==='battery',dur=b?2.53:1.58;
  c.save();c.globalAlpha*=softWindow(a,dur,.15,.24);
  let x=360,y=298+11*(1-ease(a*5)),amt=Math.round(g.displayEnergy(n));
  facet(x-219,y-52,438,106,14,grad(x-200,y-30,x+200,y+40,base[n],'#0b0e20','#0d1424'),b?'#ffca60':pale[n],2.2);
  avatar(e.p,x-169,y,30);
  msg(e.p.name+(b?' · 电池 +1 格':' · 赞 +'+e.v),x-118,y-22,22,b?gold:white,'left',sans,700,0,218);
  msg(amt+' / 400',x+187,y-22,19,pale[n],'right');
  energyCells(n,x-120,y+5,308,26,true);
  if(!b){light(x-123+300*amt/400,y+19,20,pale[n],.88);star(x-120+300*amt/400,y+18,6,white)}
  c.restore()
 }
 function ultimateFrame(){
  const a=t-ult.t,n=ult.n,col=team[n],hi=pale[n],s=softWindow(a,3,.22,.31);
  c.save();c.globalAlpha*=s;
  let r=c.createRadialGradient(360,610,40,360,610,760);
  r.addColorStop(0,col+'00');r.addColorStop(.45,col+'04');r.addColorStop(.82,col+'48');r.addColorStop(1,col+'a5');rect(0,0,720,1280,r);
  for(let d of [0,1]){
   let X=720*d,D=d?-1:1;rect(d?588:0,0,132,1280,hg(X,D*132,col+'b4',col+'40',col+'00'));
   for(let j=0;j<23;j++){
    let p=(j/23+t*.41)%1,u=38*rng(j+23*d),Y=p*1410-87;
    line([[X+D*u,Y],[X+D*(u+22),Y+85]],col+'a0',1.5);star(X+D*u,Y,2+5*rng(j+5),hi,1.54)
   }
   rect(0,1280*d-128*d,720,128,vg(1280*d,128*D,col+'b2',col+'22',col+'00'))
  }
  if(a<.72){
   const u=clamp(a/.72);light(360,381,706,col,.71*S(u*PI),690);
   circle(360,488,763*ease(u),null,hi+'70',8);
  }
  rect(0,172,720,192,vg(172,192,'#02061600','#070918bb','#03051800'));
  brush(1,360,232,406+76*(1-ease(a*3.8)));
  msg(TEAM[n]+'士气全满  ·  贡献前三',360,298,21,white,'center',sans,700,5);
  let z=ult.best.length;
  ult.best.forEach((p,j)=>{
   let u=ease((a-.16-.095*j)*4.3);if(!u)return;
   let x=360+(j-(z-1)/2)*212,y=350+26*(1-u)+2*S(4*a+j);
   c.save();c.globalAlpha*=u;c.translate(x,y);c.scale(.85+.15*u,.85+.15*u);
   light(0,0,113,col,.74,55);
   rect(-99,-30,198,60,hg(-99,198,base[n],'#0c1127','#141728'),30,hi,2.5);
   poly([[-15,29],[-1,42],[8,29]],'#12172b');line([[-15,29],[-1,42],[8,29]],hi,2);
   avatar(p,-66,0,22);
   msg(p.name,-32,-1,24,white,'left',sans,700,0,87);
   gem(72,0,17,'#51351a',gold,1.6);num(j+1,72,0,19,gold);
   star(-8+39*C(j+5*a),-29,5+2*S(8*a+j),gold);c.restore()
  });
  c.restore()
 }

 function batteryWave(e){
  const a=t-e.t,q=clamp((a-.08)/1.36);
  if(q<=0||q>=1)return;
  const y=mix(1390,-178,q),n=e.n;
  c.save();c.globalAlpha*=Math.min(1,q*8,(1-q)*7);
  rect(0,0,720,1280,vg(0,1280,'#ffab1209','#ff86121c','#ffaf1338'));
  c.globalCompositeOperation='lighter';
  rect(0,y-41,720,248,vg(y-41,248,'#ffab1500','#ff741aa0','#ff7f1648','#ff990000'));
  for(let j=0;j<4;j++){
   const points=[];
   for(let k=0;k<49;k++)points.push([k*15,y+j*12+S(k*.23-q*10+j)*23+C(k*.15+q*7)*21]);
   line(points,'#ff851c43',19);line(points,j?'#ffab29':'#fff2ae',j?3:7)
  }
  for(let j=0;j<83;j++){
   let x=rng(j+89)*720,Y=y+(rng(j)*255-64)+23*S(q*9+x);
   line([[x,Y],[x-4,Y+49*rng(j+3)]],j%3?'#ffaf3977':'#fff096bc',2);
   if(j%5===0)star(x,Y,6+rng(j+6)*6,white,1.65);
  }
  c.restore();
  if(!ult){let q2=clamp((a-.07)/1.15),X=mix(360,n?534:186,ease(q2)),Y=mix(1178,140,q2);
   c.save();c.globalAlpha*=softWindow(a,1.22);
   light(X,Y,126,'#ff971d',1);icon(10,X,Y,77+73*S(q2*PI),'screen');c.restore()}
 }
 function supply(e){
  let a=t-e.t,n=e.n,x=n?545:175,y=mix(6,488,ease(a*1.37)),hi='#ffcb63';
  c.save();c.globalAlpha*=softWindow(a,3,.08,.31);
  if(!ult){
   if(a>.58){
    rect(x-79,0,158,580,hg(x-79,158,'#ff951100','#ffb82f52','#ffec8eb0','#ffb12246','#ff811200'));
    light(x,523,181,'#ffab20',.88,90);spray(x,489,(a-.58)/2.43,gold,87,257,11,116);
    halo(x,572,118,hi,a*2,.27)
   }
   icon(12,x,y,167,'screen');
   if(a>.62){light(x,y+21,119,'#ffb513',.76,18);star(x,y+22,12,white)}
   facet(162,278,396,58,14,'#240f0bef','#f6bc58',1.8);
   msg(TEAM[n]+' · '+e.msg,360,306,25,gold,'center',serif,900,2,375)
  }
  // 滚动内容和固定公告牌分别绘制，全文进入可读区后保持匀速左移。
  facet(19,185,682,64,11,hg(19,682,'#491c0e','#210e13','#361412','#1b1019'),hi,2);
  line([[41,192],[679,192]],'#ffe36e74',1);
  c.save();clip(193,189,490,59);
  const title=e.p.name+' 为'+TEAM[n]+'送出神秘空投';
  const s=clamp((a-.12)/2.73),X=s<.25?mix(681,345,s/.25):s<.72?mix(345,204,(s-.25)/.47):mix(204,-146,(s-.72)/.28);
  msg(title,X,218,26,'#fff0b6','left',sans,800,1,367);
  c.restore();
  facet(23,189,166,56,9,vg(189,56,'#ffe290','#d79137'),'#fce1a1');
  msg('全服公告',106,217,26,'#441d0d','center',serif,900);
  star(39+645*((a*.57)%1),186,9,gold,1.22);
  c.restore()
 }
 function flameNumber(text,x,y,sz){
  let width=Math.min(170,(''+text).length*sz*.55);
  c.save();c.translate(x,y);
  light(0,-2,width*.9+19,'#ff5c11',.73,sz*.99);
  for(let j=0;j<34;j++){
   const h=(t*1.63+rng(j+4))%1,X=(rng(j+1.5)-.5)*width*.92,Y=sz*(.23-.66*rng(j+9)),tip=-sz*(.35+.6*rng(j)*h),r=sz*(.08+.10*(1-h));
   c.save();c.globalAlpha*=.9-h*.62;
   poly([[X-r,Y],[X-.68*r,Y-12],[X+S(j+t*13)*7,tip],[X+r,Y-9],[X+r,Y]],j%3?'#ff5811':'#ffbe19');c.restore()
  }
  c.font='900 '+sz+'px Arial,"Liberation Sans",sans-serif';c.textAlign='center';c.textBaseline='middle';
  for(let [lw,col] of [[12,'#9a250a'],[8,'#ff710b'],[5,'#ffdb56'],[2.8,'#7b2609']]){c.lineWidth=lw;c.strokeStyle=col;c.strokeText(''+text,0,0)}
  c.fillStyle=vg(-sz*.4,sz*.78,'#ffffff','#fffad7','#ffd060');c.fillText(''+text,0,0);
  for(let j=0;j<14;j++){let u=(j/14+t*.94)%1;star((rng(j+13)-.5)*width*1.26,-sz*(.37+.68*u),3*(1-u),gold,1.75)}
  c.restore()
 }
 function followCue(e){
  let a=t-e.t,n=e.n,p=e.p,co=team[n],hi=pale[n];
  c.save();c.globalAlpha*=softWindow(a,e.dur,.11,.25);c.translate(360,302-17*(1-ease(a*4)));
  let focus=Math.exp(-(((a-.6)/.24)**2));
  light(0,0,286,co,.52,87);
  rect(-258,-49,516,98,hg(-258,516,base[n],'#0d1027','#161328'),49,hi,2.3);
  avatar(p,-202,0,37,false);
  if(a>.36){
   let u=ease((a-.36)*3.3);
   c.save();c.translate(-164,13);c.scale(u,u);
   light(0,0,49,co,1);shield(0,0,23,n);c.restore()
  }
  msg(p.name,-126,-14,27,white,'left',sans,700,0,165);
  msg(TEAM[n]+'  ·  贡献 +20',-126,18,20,hi,'left');
  c.save();c.translate(146,0);let k=1+.09*focus;c.scale(k,k);
  let fill=a<.42?'#e3354d':n?'#117dc9':'#b82626';rect(-84,-29,168,58,fill,29,'#ffefce',2.4);
  msg(a<.42?'＋ 关注':'✓ 已关注',0,0,25,white);
  c.save();c.clip();let X=-190+300*clamp((a-.25)/.67);
  poly([[X,-32],[X+37,-32],[X+2,32],[X-34,32]],'#fff5bd8c');c.restore();
  light(0,0,142,'#ffc238',.74*focus,53);
  if(a>.37&&a<1.68)spray(0,0,(a-.37)/1.31,gold,32,107,71,15);
  star(-66+131*clamp((a-.24)/.64),-26,4+19*focus,white,1.7);c.restore();c.restore()
 }
 function overlay(){
  if(g.phase==='pick'){
   const auto=recent('balance'),b=recent('battery'),d=recent('drop'),f=recent('follow'),h=recent('applause');
   if(!ult&&!d&&!f&&auto)balance(auto);
   if(!ult&&!d&&!f&&!auto&&!b&&h)expandedMeter(h);
   if(!ult&&!d&&!f&&!auto&&!b&&!h)lockCue();
   if(!ult&&f)followCue(f);
   if(b){batteryWave(b);if(!ult&&!d&&!f)expandedMeter(b)}
   if(d)supply(d);
  }
  if(ult)ultimateFrame()
 }


 function info(){
  rect(0,0,720,100,vg(0,100,'#060811','#0c1123','#070a1900'));
  rect(0,0,720,3,hg(0,720,'#e34a30','#ffe8a9','#2db5ff'));
  for(let i=0;i<2;i++){c.save();if(i){c.translate(720,0);c.scale(-1,1)}
   for(let j=0;j<3;j++)line([[14+j*11,51-j*6],[163+j*13,51-j*6],[184+j*13,30-j*6],[230+j*12,30-j*6]],hg(16,236,'#9a673300','#e7c38699','#fac56800'),1.5);
   gem(185,37,5,gold);c.restore()}
  brush(0,360,36,249);
  let title=g.preview?'连招预演':g.phase==='ready'?'等待开擂':g.round>g.rounds?'加时回合':'第 '+g.round+' 回合';
  msg(title,94,28,22,gold,'center',serif);msg('共 '+g.rounds+' 回合',625,28,22,gold,'center',serif);
  let rem=g.phase==='pick'?Math.max(0,g.end-t):20;
  for(let n=0;n<2;n++){
   let co=team[n],hi=pale[n],d=n?-1:1;
   let hp=g.hp[n];
   if(g.phase==='fight'){let v=g.rec[1-n],count=beats(v.lead).filter(z=>z<=w-.6-3.04*(1-n)).length;hp=Math.max(0,hp-Math.round(v.damage*[0,.07,.15,.25,.37,.5,.65,1][count]))}
   c.save();if(n){c.translate(720,0);c.scale(-1,1)}
   light(0,110,302,co,.31,94);
   const p=n?['#1853ff','#04b6ff','#abf6ff']:['#bc0d2f','#ff3520','#ff9a3c'];
   poly([[16,99],[307,99],[296,124],[28,124]],'#0b0e1a','#ffe1ab',2);
   c.save();clip(23,101,278*hp/600,21);
   poly([[20,102],[301,102],[293,121],[30,121]],hg(24,280,...p));
   line([[21,104],[298,104]],'#fffddeaa',2);for(let i=1;i<6;i++)line([[22+i*46,102],[28+i*46,120]],'#08071e80',2);
   c.restore();
   energyCells(n,72,134,218,19);
   c.restore();
   msg(TEAM[n],n?652:68,79,32,hi,'center',serif,900,4);
   msg(g.teamSize[n]+' 人',n?584:136,80,19,white,'center',sans,700,3);
   msg('阵地',n?508:212,81,17,dim);num(hp,n?453:267,79,29,white,'center',3);
   msg('士气',n?674:46,142,18,gold);counterBump(n);
   if(g.phase==='pick'&&!ult){
    let txt=g.teamSize[n]<10?'系统陪练 ×'+(10-g.teamSize[n]):g.supply[n]===g.round?'空投增伤 +10%':g.ultimate[n]?'合击待结算 +'+g.ultimate[n]:'';
    if(txt){let x=n?562:158;facet(x-88,602,176,31,8,'#0a1123e3','#c9ced48e');msg(txt,x,618,18,g.teamSize[n]<10?'#c3c8d0':gold)}
   }
  }
  let hurry=rem<=3,col=hurry?'#ff5a35':gold;
  light(360,125,78,col,hurry?.7:.35);circle(360,125,53,'#0b0c1b','#876542',2);halo(360,125,55,col,t*.18,1);
  circle(360,125,43,'#080a17','#523720',2);c.beginPath();c.arc(360,125,43,-PI/2,-PI/2+T*(g.phase==='fight'?1-clamp(w/8):clamp(rem/20)));stroke(col,3);
  if(g.phase==='fight'||g.phase==='rest'||g.phase==='over')msg(g.phase==='fight'?'攻防':g.phase==='rest'?'回顾':'终局',360,126,25,gold,'center',serif,800);
  else num(Math.ceil(rem),360,125,hurry?52+6*S(t*12):48,hurry?'#ff885c':white);
 }
 function cardPos(i){return [18+(i%2)*168+(i>>2)*350,752+(F(i/2)%2)*102]}
 function card(i){
  let n=i>>2,co=team[n],col=colors[i],[x,y]=cardPos(i),v=g.counts[i],rec=g.rec?.[n],leader=rec?.lead===i;
  let pick=g.phase==='ready'?g.selected[n]===i:g.players.some(p=>p.name==='我方'+TEAM[n][0]&&p.pick===i);
  let hl=rec?leader:pick||!!v&&v===Math.max(...g.counts.slice(n*4,n*4+4)),flash=1-ease((t-g.last[i])*2.8),pulse=g.phase==='pick'?urgency():0;
  c.save();c.translate(x+82,y+46);let s=g.phase==='pick'&&g.end-t<=3?.954+.058*pulse:1+flash*.069;c.scale(s,s);c.translate(-82,-46);
  facet(0,0,164,92,9,grad(0,0,153,95,base[n],hl?base[n]:'#111429','#090e1d'),hl?gold:co+'aa',hl?2.4:1.4);
  c.save();facet(2,2,160,88,8,grad(0,0,0,94,col+'19','#120e2000','#02021130'));c.clip();
  light(38,46,74,col,.34+flash*.54);icon(i,43,47,74+7*pulse,'screen');
  if(pulse>0){
   let r=(3-(g.end-t))%1*300-35;
   poly([[r-37,0],[r+11,0],[r-35,92],[r-75,92]],'#fff7c440');
   light(82,45,112,co,pulse*.46,83)
  }
  if(hl){
   let X=(t*.5+i*.1)%1*300-60;poly([[X,0],[X+35,0],[X-5,93],[X-40,93]],'#ffebbc15');
   line([[2,2],[161,2]],gold,2);
  }
  let ent=g.players.filter(p=>p.pick===i);
  if(ent.some(p=>p.star))for(let j=0;j<9;j++)star(8+rng(j)*148,6+rng(j+71)*80,3.5+3*S(t*5+j),gold);
  if(ent.some(p=>p.plus))icon(9,147,19,26);
  c.restore();
  msg(ELEMENTS[i],117,29,34,white,'center',serif,900,4);
  let sub=rec?(rec.sum?Math.round(v/rec.sum*100):0)+'%':g.phase==='ready'?'克 '+ELEMENTS[BEATS[i]]:v+' 人';
  msg(sub,118,66,22,hl?gold:pale[n],'center',sans,700,3);
  if(g.field===i||pick){gem(13,13,15,'#ffdb8b','#fff4cc',1);msg(g.field===i?'强':'选',13,13,15,'#401a10')}
  if(flash>0)light(84,46,108,col,flash*.52);
  if(pulse>0){
   c.save();c.globalAlpha*=pulse;
   facet(1,1,162,90,9,'#ffffff07',gold,4);
   facet(6,6,152,80,7,'#ffffff00',pale[n],1.6);
   for(let xx of [28,135])star(xx,xx>80?90:2,9,white);
   c.restore()
  }
  c.restore()
 }
 function lower(){
  rect(0,635,720,645,vg(635,126,'#060b1900','#080c1c','#080c1c'));
  rect(0,727,720,553,vg(727,553,'#0a0d1e','#090f21','#060914'));
  light(0,830,333,red,.15,251);light(720,830,333,blue,.17,251);
  let tip=g.events.findLast(e=>e.type==='tip'),vote=g.events.findLast(e=>e.type==='vote'&&t-e.t>.04),msg0=tip||vote;
  let detail=g.phase==='ready'?'发「红」或「蓝」入伍':g.phase==='rest'||g.phase==='over'?'本回合战果':g.phase==='pick'?(msg0?msg0.s:'发属性字出招 · 截止前可改招'):w<.6?'双方锁招':active?TEAM[active.n]+'  ·  '+moves[active.e]:'本回合战果';
  if(g.phase==='fight'&&w>.6&&w<6.68&&!active)detail='蓄势待发';
  if(g.phase==='pick'&&g.round===1&&w<.45)detail='发「红」或「蓝」入伍';
  if(g.phase==='pick'&&g.end-t<=3)detail='最后 '+Math.max(1,Math.ceil(g.end-t))+' 秒  ·  可改招';
  if(ult)detail=TEAM[ult.n]+'士气已满  ·  合击奥义';
  if(g.phase==='pick'&&g.ult.length&&t>=g.end)detail='出招已截止 · 合击结算中';
  facet(12,653,696,53,14,hg(12,696,'#411322','#15152a','#181829','#15152a','#0d2e58'),'#bc9059',1.5);
  for(let i of [0,1])gem(37+646*i,680,7,gold,'#d29b61');
  msg(detail,360,679,27,white,'center',serif,800,2,580);
  for(let n=0;n<2;n++){
   let x=184+n*352,txt=TEAM[n]+'出招';
   if(g.rec)txt=g.rec[n].lead<0?'未出招':ELEMENTS[g.rec[n].lead]+'  ×'+g.rec[n].m.toFixed(1)+'    伤害 '+g.rec[n].damage;
   for(let d of [-1,1]){line([[x+d*(g.rec?121:95),730],[x+d*161,730]],team[n]+'bc',1.5);gem(x+d*(g.rec?120:94),730,4,pale[n])}
   msg(txt,x,729,21,pale[n],'center',sans,700);
  }
  for(let i=0;i<8;i++)card(i);
  if(active && active.j>=0 && active.e>=0){
   const [xx,yy]=cardPos(active.e);
   c.save();c.globalAlpha*=.75;light(xx+78,yy+45,97,colors[active.e],.53,50);
   spray(xx+78,yy+45,(active.a*2)%1,colors[active.e],25,79,active.j,0);c.restore();
  }
  let hl=g.phase==='pick'&&g.field>=0;
  let expl=g.phase==='ready'?'点击招式牌选招  ·  点开擂入场':g.rec?'克制 ×1.5     被克 ×0.7     平手 ×1.0':'场地  ·  '+g.fieldText()+'     |     以最后一次出招为准';
  if(g.phase==='rest')expl=g.nextHint;
  msg(expl,360,971,20,hl?gold:dim);
  const hdr=(y,s)=>{
   line([[19,y],[701,y]],hg(19,682,'#a575302e','#c09557','#a575302e'));
   rect(241,y-16,238,32,'#090e20');gem(242,y,5,gold);gem(478,y,5,gold);msg(s,360,y,22,gold,'center',serif,800);
  };
  hdr(1012,'本 局 贡 献 前 三');
  let top=g.top().slice(0,3);
  for(let i=0;i<3;i++){
   let x=23+i*230,y=1067,p=top[i];if(i)line([[x-10,y-23],[x-10,y+23]],'#e1d1a535');
   if(p)avatar(p,x+32,y,28);else {circle(x+32,y,27,'#151c32','#927a54',1.4);star(x+32,y,11,gold)}
   gem(x+12,y+17,12,'#513421','#edc067');num(i+1,x+12,y+17,17,gold);
   msg(p?(g.badges.has(p.uid??p.name)?'◆ ':'')+p.name:'虚位以待',x+75,y-12,21,p?pale[p.n]:dim,'left',sans,700,0,136);
   msg(p?p.score+' 分':'等你入伍',x+75,y+15,18,p?gold:'#8891ac','left');
  }
  hdr(1124,'礼 物 助 阵');
  for(let i=0;i<5;i++){let x=80+i*140;let e=g.events.findLast(a=>a.type==='gift'&&a.i===i);
   if(e)light(x,1197,83,team[e.n],.57);icon(8+i,x,1180,68+(e?9*S(t*9):0));msg(GIFT[i],x,1229,20,white);msg('+'+POINTS[i]+' 分',x,1256,19,gold)}
  rect(0,1277,720,3,hg(0,720,'#d44c30','#f9cf75','#2897ff'));
 }
 function giftEffects(){
  let ev=recent('gift'),like=recent('heart');
  if(recent('balance')||recent('follow')||recent('drop')||recent('battery')||ev?.i===4||ev?.i===2)return;
  if(like&&!ev&&!ult){let dt=t-like.t,x=like.n?608:112; c.save();c.globalAlpha=clamp((1.5-dt)*2);
   for(let j=0;j<6;j++){let k=(j/6+dt*.8)%1;msg('♥',x+S(k*6+j)*40,558-160*k,15+10*k,pale[like.n],'center',sans,700,1)}
   msg('赞 +'+like.v,x,364-12*dt,22,white,'center',sans,700,4);c.restore()}
  if(!ev||ult)return;
  let {n,i,p,msg:desc}=ev,x=n?543:177,co=team[n],dt=t-ev.t,u=dt/ev.dur;
  c.save();c.globalAlpha*=clamp((1-u)*4);
  if(i!==4)clip(360*n,156,360,814);
  {
   const e=p.pick>=0?p.pick:4*n,[cx,cy]=cardPos(e);
   let yy=433,xx=x;
   if(i===1){let q=ease(dt*.83);yy=mix(402,cy+41,q);xx=mix(x,cx+62,q);light(xx,yy,109,'#ff49b4',.81);c.save();c.translate(xx,yy);c.rotate(dt*7);icon(9,0,0,116-39*q);c.restore();msg(desc,x,548,25,gold,'center',sans,700,5)}
   else if(i===3){yy=555-200*ease(dt*1.35);icon(11,x,yy,124);for(let j=0;j<4;j++){let k=(dt*.87+j/4)%1;circle(x,yy,k*130,null,'#ff63ef99',2)}}
   else {icon(8,x,416,130);for(let j=0;j<46;j++){let z=(dt*.55+rng(j))%1,a=mix(x,cx+74,z)+rng(j+36)*194-97,b=344+(cy-282)*z;light(a,b,19,'#ffcc33',.72);star(a,b,3+8*rng(j+2),white)}}
   let y=i===3?486:291;
   facet(x-165,y-32,330,79,12,'#0c1023eb',pale[n],1.6);avatar(p,x-129,y+7,23);
   msg(p.name+' · '+GIFT[i],x+23,y-10,22,gold,'center',sans,700,0,243);
   msg(desc,x+23,y+23,20,white,'center',sans,700,0,249)
  }
  c.restore()
 }
 function summary(){
  if(g.phase==='rest'||g.phase==='fight'&&w>6.62){
   c.save();c.globalAlpha*=g.phase==='rest'?1:ease((w-6.62)*4);
   facet(64,258,592,246,22,'#080e21f5','#e5bd75',2);
   msg('第 '+g.round+' 回合  ·  战果',360,298,31,gold,'center',serif,800);
   for(let a of g.rec){
    let x=213+294*a.n;msg(TEAM[a.n]+'  '+(a.lead<0?'未出招':ELEMENTS[a.lead]+' ×'+a.m.toFixed(1)),x,350,25,pale[a.n]);
    if(a.bonus)flameNumber(a.damage,x,407,53);else num(a.damage,x,401,53,white);
    msg(a.bonus?'空投增伤 +10%  ·  计入 '+a.dropGain+' 点':'出招 '+Math.round(a.base)+'  合击 '+a.ult,x,462,20,a.bonus?gold:dim,'center',sans,600,0,269)
   }
   line([[360,335],[360,474]],'#846a45');c.restore()
  }
  if(g.phase!=='over')return;
  const n=g.winner;c.save();c.globalAlpha*=ease(w*3);rect(0,157,720,1123,vg(157,360,'#04081948','#040719f7'));
  if(n<0)label(292,'双方战平',53,white);else{light(360,283,359,team[n],.72,138);brush(n+2,360,279,566);spray(360,286,w/2.6,gold,111,506,2,390)}
  msg('最终阵地值     '+g.hp[0]+'   比   '+g.hp[1],360,391,27,white);
  if(g.hp[0]+g.hp[1]===0)msg('双方同时破阵 · 加赛战平',360,430,19,dim);
  for(let m of [0,1]){
   let x=24+341*m;facet(x,458,331,432,12,'#11172abb','#b79358',1.6);
   msg(m?'贡献榜':'伤害榜',x+166,502,29,gold,'center',serif,800);
   g.top(-1,m?'score':'damage').slice(0,5).forEach((p,i)=>{let y=577+i*67;
    avatar(p,x+39,y,21);msg(p.name,x+75,y,21,pale[p.n],'left',sans,700,0,134);num(m?p.score:p.damage.toFixed(1),x+305,y,26,white,'right');
   })
  }
  let p=g.players.find(p=>p.name==='我方'+TEAM[g.me][0])||g.players[0];
  if(p){msg('个人战报  ·  '+p.name,360,960,26,gold);msg('命中克制 '+p.hits+' 次     点赞 '+p.likes+'     贡献 '+p.score+' 分',360,1008,22,white)}
  msg('本局战报  ·  贡献日榜当日有效',360,1094,20,dim);
  facet(170,1156,380,74,14,vg(1156,74,'#ffeab3','#c58938'),'#fff3c1',2);msg('开 下 一 局',360,1192,29,'#331c12','center',serif,900);c.restore();
 }
 return function draw(state,reel=null){
  g=state;t=g.t;w=t-g.since;active=null;ult=g.liveUlt();
  if(g.phase==='fight'){
   let n=w<3.64?0:1,a=w-.6-3.04*n,HITS=beats(g.rec[n].lead),j=HITS.filter(z=>z<=a).length-1;
   if(a>=0&&a<2.98&&g.rec[n].damage)active={a,n,j,k:j<0?0:a-HITS[j],e:g.rec[n].lead<0?4*n:g.rec[n].lead}
  }
  c.save();c.lineJoin='round';c.lineCap='round';rect(0,0,720,1280,'#070a15');if(scene3d)stage3d();else stage();info();lower();
  if(g.phase==='pick')giftEffects();
  if(g.phase==='pick'&&!ult&&w<2.1&&g.round===1&&!recent('balance')&&!recent('follow')&&!recent('gift')&&!recent('applause')){
   c.save();c.globalAlpha=clamp((2.1-w)*2);label(319,'发「红」或「蓝」入伍',30,white,540);c.restore()
  }
  if(g.phase==='ready'){
   let a=.6+.4*S(t*2);light(360,414,91,'#ffc971',.24*a,77);
   c.save();c.translate(360,409);c.rotate(PI/4);
   rect(-34,-34,68,68,'#091126de',3,'#ffe0a1',2);rect(-28,-28,56,56,'#151129',2,'#a48652',1);c.restore();
   msg('战',360,409,39,gold,'center',serif,900);
  }
  if(g.phase==='fight'&&w<.62){
   c.save();c.globalAlpha=clamp(w*8)*clamp((.62-w)*6);label(369,'出  招',54,gold,540);c.restore()
  }
  if(active&&active.j<6){let h=g.rec[active.n],f=g.rec[1-active.n];
   if(h.m!==1)label(201,ELEMENTS[h.lead]+(h.m>1?' 克 ':' 受制于 ')+ELEMENTS[f.lead]+'  ×'+h.m.toFixed(1),24,h.m>1?gold:white,356);
  }
  if(reel)reelLabel(c,reel);
  overlay();
  summary();c.restore()
 }
}
