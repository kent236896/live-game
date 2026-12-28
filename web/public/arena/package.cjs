const fs=require('fs');const read=f=>fs.readFileSync(__dirname+'/'+f,'utf8');
const pack={};for (let file of ['sky.png','icons.png','brush.png','theme.mp3','sfx.mp3']){
pack[file]='data:'+(file.endsWith('png')?'image/png':'audio/mpeg')+';base64,'+fs.readFileSync(__dirname+'/'+file).toString('base64')}
let html=read('index.html').replace('<script src="rules.js">',()=>'<script>window.PACK='+JSON.stringify(pack)+';</script><script src="rules.js">');
for(let f of ['rules','arena','replay','app'])html=html.replace('<script src="'+f+'.js"></script>',()=>'<script>\n'+read(f+'.js')+'\n</script>');
fs.writeFileSync(__dirname+'/五行擂台_七项增强试玩.html',html)
