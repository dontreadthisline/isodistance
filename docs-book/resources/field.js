(()=>{
const pine='#096456',clay='#b64420',ink='#273b40',fog='#abbcb6',blue='#455ca3';
const line=(a,b,c=pine,w=2,d='')=>'<path d="M'+a+'L'+b+'" stroke="'+c+'" stroke-width="'+w+'" stroke-dasharray="'+d+'" fill="none"/>',
dot=(p,r=4,c=clay)=>'<circle cx="'+p[0]+'" cy="'+p[1]+'" r="'+r+'" fill="'+c+'"/>',
label=(x,y,v,c=ink)=>'<text x="'+x+'" y="'+y+'" text-anchor="middle" fill="'+c+'">'+v+'</text>';
const ring=(x,y,r,c)=>'<circle cx="'+x+'" cy="'+y+'" r="'+r+'" fill="none" stroke="'+c+'" stroke-dasharray="4 4"/>';
for(const el of document.querySelectorAll('.field')){
 const type=el.dataset.lab,controls=document.createElement('div'),chart=document.createElement('div'),out=document.createElement('output');
 controls.className='knobs';el.append(controls,chart,out);
 const control=(name,values,v)=>{
  const l=document.createElement('label'),q=document.createElement(Array.isArray(values)?'select':'input');
  l.append(name,q);controls.append(l);
  if(Array.isArray(values))for(const [id,text] of values)q.add(new Option(text,id));
  else Object.assign(q,{type:'range',...values});
  q.value=v;return ()=>+q.value
 };
 const render=(h,s,t)=>{chart.innerHTML='<svg viewBox="0 0 480 '+h+'" role="img" aria-label="'+el.querySelector('.plate').textContent+'">'+s+'</svg>';out.innerHTML=t};
 let draw;
 if(type==='cut'){
  const R=control('预算 / 米',{min:20,max:110,step:1},60),B=control('右端距离',[[30,'30 m'],[50,'50 m'],[70,'70 m']],30);
  draw=()=>{
   const r=R(),b=B(),u=(100+b-30)/2,peak=u+30,X=x=>50+3.8*x,Y=y=>254-y*1.8;
   const cuts=[...new Set([r-30,100+b-r].filter(x=>x>=0&&x<=100&&Math.min(30+x,b+100-x)===r))];
   let s=line([50,15],[50,254],fog)+line([50,254],[438,254],fog);
   for(let i=0;i<=100;i+=25)s+=label(X(i),275,i);
   for(let i=30;i<=120;i+=30)s+=label(24,Y(i)+4,i)+line([50,Y(i)],[430,Y(i)],'#dee3dd',1);
   s+=line([50,Y(30)],[430,Y(130)],pine,1,'3 4')+line([X(Math.max(0,b-30)),Y(130)],[430,Y(b)],blue,1,'3 4');
   s+=line([50,Y(30)],[X(u),Y(peak)],pine,4)+line([X(u),Y(peak)],[430,Y(b)],blue,4)+label(X(u),Y(peak)-14,peak+' m');
   s+=line([50,Y(r)],[430,Y(r)],clay,2,'6 3');
   for(const x of cuts)s+=line([X(x),Y(r)],[X(x),254],clay,1,'3 3')+dot([X(x),Y(r)],5);
   render(290,s,'横轴为离左端的米数，纵轴为最短路程。预算 <b>'+r+' m</b>，交点 '+cuts.length+' 个。'+(cuts.length?'距左端 '+cuts.join('、')+' m。':r>peak?'整条路都能在预算内骑到。':'两端都还没到。'))
  }
 }else if(type==='map'||type==='cover'||type==='intro'){
  const R=control('里程', [1,2,3].map(n=>[n*1000,n+' km']),3000);
  const A=control('首轮间隔',[5,10,15,30].map(n=>[n,n+'°']),5);
  const D=type==='cover'?control('容差 / 米',{min:0,max:600,step:25},300):null;
  const show=D?null:control('图层',[[0,'叠加'],[1,'逐点 A*'],[2,'逐边检查']],0);
  draw=()=>{
   const r=R(),row=window.rideData[r],sample=row[A()],cuts=sample.cuts,all=row.all;
   const xy=([x,y])=>[240+x*163/r,188-y*163/r];
   let s=line([240,23],[240,353],fog,1)+line([77,188],[403,188],fog,1)+ring(240,188,163,ink)+dot([240,188],4,ink)+label(240,18,'北')+label(430,194,'东');
   let n=0;
   if(D)for(const p of cuts){let [x,y]=xy(p);s+=dot([x,y],D()*163/r,'#09645616')}
   if(!D&&show()!==2)for(let a=0;a<360;a+=A()){let t=a*Math.PI/180;s+=dot([240+163*Math.sin(t),188-163*Math.cos(t)],1.8,blue)}
   for(const p of all){
    const ok=D&&cuts.some(q=>Math.hypot(p[0]-q[0],p[1]-q[1])<=D());if(ok)n++;
    if(D||show()!==1)s+=dot(xy(p),2.45,D&&!ok?clay:pine)
   }
   if(D||show()!==2)for(const p of cuts)s+=dot(xy(p),5,'#fff')+dot(xy(p),3.7,D?ink:clay);
   render(372,s,D?'黑点周围各画半径 '+D()+' m 的圆。<b>'+n+' / '+all.length+'</b> 个参考点落在圆内，橙色为漏点。此处按米取整后用局部平面距离复算。':'蓝点为首轮目标。逐点 A* 得到 <b>'+cuts.length+'</b> 个橙点，逐边检查得到 <b>'+all.length+'</b> 个绿点。各轮尝试 '+sample.rounds.join('、')+' 个方向，最大空角 '+sample.gap+'°。'+(sample.stop==='no_progress'?'末轮没有新增截点。':'补角方向已试过。'))
  }
  let credit=document.createElement('small');credit.innerHTML='北京 · 116.42° E，39.93° N · 本地实算，正北朝上 · <a href="https://www.openstreetmap.org/copyright">© OpenStreetMap contributors</a>';el.append(credit)
 }else if(type==='tree'){
  const step=control('进度',[[0,'目标甲'],[1,'改查乙'],[2,'展开 U'],[3,'确认乙']],0);
  draw=()=>{
   let k=step(),s='';
   const pts=[[40,112],[192,48],[192,174],[410,48],[410,174]];
   for(const [i,j,v] of [[0,1,810],[0,2,860],[1,3,40],[2,3,120],[0,3,930]]){
    const a=pts[i],b=pts[j];s+=line(a,b,k>=2&&j!==2&&i!==2&&!(i===0&&j===3)?pine:fog,3)+label((a[0]+b[0])/2,(a[1]+b[1])/2+(i===0&&j===3?22:-9),v)
   }
   s+=line(pts[0],pts[4],!k?pine:fog,3)+label(325,187,790);
   pts.forEach((p,i)=>s+=dot(p,5,i===1&&k>=2?clay:ink)+label(p[0],p[1]-15,['S','U','V','乙','甲'][i]));
   render(205,s,['甲已有 790 m。队首 810，暂停。','乙已有 930 m。队首 810，仍有改善余地。','U 到乙只需 40 m。上界降到 850 m。','即使 V 到乙只要 0 m，仍有 860 > 850。可以交付乙。'][k])
  }
 }else if(type==='bucket'){
  const w=control('桶宽',[8,16,32].map(n=>[n,n+' m']),16),step=control('操作',[[0,'初始'],[1,'取出 U'],[2,'更新 V'],[3,'跳过旧记录']],0);
  draw=()=>{
   const k=step(),a=[[19.8,'U'],[30.1,'V'],[32.5,'W'],[23.8,'V']],b=w();let s='';
   for(let i=0;i<Math.ceil(48/b);i++){let x=36+i*b*8;s+=line([x,35],[x,158],fog,1)+label(x+16,23,'#'+i,pine)}
   s+=line([36,158],[420,158],ink);for(let i=0;i<=48;i+=8)s+=label(36+i*8,181,i);
   a.forEach(([v,name],i)=>{if((i===0&&k)||(i===3&&k<2)||(i===1&&k===3))return;
    const x=36+8*v,y=[75,111,48,65][i],c=i===1&&k===2?fog:i===3?clay:pine;
    s+=line([x,y],[x,158],c,1,'3 4')+dot([x,y],4,c)+label(x,y-9,name+' '+v,c)});
   render(196,s,'桶宽 '+b+' m。'+['按实数距离取出 U。','经 U 骑 4 m 就到 V。','V 从 30.1 降到 23.8 m，旧记录仍在。','23.8 已处理。取到 30.1 时查表丢弃，下一项是 W。'][k])
  }
 }else if(type==='walk'){
  const R=control('沿路骑行 / 米',{min:0,max:200,step:1},130);
  draw=()=>{
   let d=R(),p=[55+2*Math.min(d,50)+2*Math.max(0,d-150),235-2*Math.min(100,Math.max(0,d-50))];
   const pts=[[55,235],[155,235],[155,35],[255,35]];
   let s=line(pts[0],pts[3],fog,2,'5 4');
   pts.forEach((a,i)=>{if(i)s+=line(pts[i-1],a,pine,4);s+=dot(a,4,ink)+label(a[0],a[1]+(i<2?24:-13),'ABCD'[i])});
   s+=dot(p,7)+label(355,112,'沿路 '+d+' m',clay)+label(355,144,'直线 '+(Math.hypot(p[0]-55,p[1]-235)/2).toFixed(1)+' m');
   render(274,s,'AB、BC、CD 分别长 50、100、50 米。截点坐标（向东，向北）为 <b>('+((p[0]-55)/2)+'，'+((235-p[1])/2)+')</b> 米。')
  }
 }else if(type==='prune'){
  const g=control('抵达 U 的里程',{min:1600,max:3200,step:100},2800);
  draw=()=>{
   const d=g(),x=v=>35+v*.09;
   let s=line([35,75],[x(d),75],pine,12)+line([x(d),75],[x(d+1400),75],blue,12)+line([305,15],[305,149],clay,2,'4 3')+label(305,170,'R = 3000',clay)+label(x(d/2),53,'g = '+d,pine)+label(x(d+700),53,'h = 1400',blue)+label(x((d+1400)/2),120,'f = '+(d+1400));
   render(185,s,d>3000?'到 U 已经超过预算。':d===3000?'U 自身是候选，出边无剩余预算。':'U 离起点直线 1600 m。虽有 f ≥ R，沿支路仍能走 <b>'+(3000-d)+' m</b>。')
  }
 }
 if(draw){controls.addEventListener('input',draw);draw()}
}
})();
