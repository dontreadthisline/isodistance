document.addEventListener('DOMContentLoaded',()=>{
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
  q.value=v;
  const read=()=>+q.value;
  read.visible=on=>{l.style.display=on?'':'none'};
  return read
 };
 const render=(h,s,t)=>{chart.innerHTML='<svg viewBox="0 0 480 '+h+'" role="img" aria-label="'+el.querySelector('.plate').textContent+'">'+s+'</svg>';out.innerHTML=t};
 let draw;
 if(type==='cut'){
  const R=control('里程上限 / 米',{min:20,max:110,step:1},79),B=control('到右端的距离',[[30,'30 m'],[50,'50 m'],[70,'70 m']],30);
  draw=()=>{
   const r=R(),b=B(),u=(100+b-30)/2,peak=u+30,X=x=>50+3.8*x,Y=y=>254-y*1.8;
   const cuts=[...new Set([r-30,100+b-r].filter(x=>x>=0&&x<=100&&Math.min(30+x,b+100-x)===r))];
   let s=line([50,15],[50,254],fog)+line([50,254],[438,254],fog);
   for(let i=0;i<=100;i+=25)s+=label(X(i),275,i);
   for(let i=30;i<=120;i+=30)s+=label(24,Y(i)+4,i)+line([50,Y(i)],[430,Y(i)],'#dee3dd',1);
   s+=line([50,Y(30)],[430,Y(130)],pine,1,'3 4')+line([X(Math.max(0,b-30)),Y(130)],[430,Y(b)],blue,1,'3 4');
   s+=line([50,Y(30)],[X(u),Y(peak)],pine,4)+line([X(u),Y(peak)],[430,Y(b)],blue,4)+label(X(u),18,'最大值 '+peak+' m');
   s+=line([50,Y(r)],[430,Y(r)],clay,2,'6 3');
   for(const x of cuts)s+=line([X(x),Y(r)],[X(x),254],clay,1,'3 3')+dot([X(x),Y(r)],5);
   render(290,s,'横轴为距左端的里程，纵轴为最短距离，单位均为米。上限 <b>'+r+' m</b>，交点 '+cuts.length+' 个。'+(cuts.length?'距左端 '+cuts.join('、')+' m。':r>peak?'整段最短距离均小于上限。':'两端最短距离均大于上限。'))
  }
 }else if(type==='map'||type==='cover'){
  const R=control('里程上限', [1,2,3].map(n=>[n*1000,n+' km']),3000);
  const A=control('首轮间隔',[5,10,15,30].map(n=>[n,n+'°']),5);
  const D=type==='cover'?control('容差 / 米',{min:0,max:600,step:25},300):null;
  const show=D?null:control('图层',[[0,'叠加'],[1,'径向采样'],[2,'逐边搜索']],0);
  draw=()=>{
   A.visible(D||show()!==2);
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
   const reason={
    no_progress:'末轮无新增截点',no_new_target:'待补方向均已尝试',
    covered:'最大间隔已满足阈值',round_limit:'已达八轮上限'
   };
   const layers=['蓝色为首轮目标，橙色为径向采样截点，绿色为逐边参考点。','蓝色为首轮目标，橙色为径向采样截点。','绿色为逐边参考点，虚线圆表示大圆距离上限。'];
   const radial='径向采样得到 <b>'+cuts.length+'</b> 个去重坐标。';
   const full='逐边搜索得到 <b>'+all.length+'</b> 个去重坐标。';
   const rounds='各轮尝试方向数为 '+sample.rounds.join('、')+'，最大方位间隔 '+sample.gap.toFixed(2)+'°。'+reason[sample.stop]+'。';
   const coverage=D&&'黑点为采样结果，容差为 '+D()+' m。覆盖 <b>'+n+' / '+all.length+'</b>（'+(n/all.length*100).toFixed(2)+'%），橙色为未覆盖的 '+(all.length-n)+' 个参考点。按整数米平面坐标计算。';
   render(372,s,D?coverage:layers[show()]+(show()===2?full:radial+(show()===0?full:'')+rounds))
  }
 }else if(type==='tree'){
  const step=control('步骤',[[0,'确认甲'],[1,'切换至乙'],[2,'展开 U'],[3,'展开 W']],0);
  draw=()=>{
   const k=step(),S=[40,124],U=[165,58],W=[302,58],V=[233,157],B=[435,58],A=[435,229];
   let s='';
   const edge=(a,b,x,y,d,on)=>line(a,b,on?pine:fog,3)+label(x,y,d,on?pine:ink);
   s+=edge(S,A,221,203,790,k===0)+edge(S,U,93,76,810,k>=2);
   s+=edge(U,W,234,47,25,k>=2)+edge(W,B,368,47,15,k===3);
   s+=edge(S,V,136,128,860,k===1||k===2)+edge(V,B,340,127,120,k===1||k===2);
   for(const [p,name] of [[S,'S'],[U,'U'],[W,'W'],[V,'V'],[A,'甲'],[B,'乙']]){
    const selected=(name==='甲'&&!k)||(name==='乙'&&k);
    s+=dot(p,5,selected?clay:ink)+label(p[0],p[1]-15,name,selected?clay:ink);
   }
   render(253,s,[
    '甲的已知路线长 790 m，队首 U 为 810 m。暂停，保留 U 和 V。',
    '预查 V 的已有标签，乙的上界为 860 + 120 = 980 m。队首 U 仍可能改善上界。',
    '经 U 到达 W，暂定距离为 810 + 25 = 835 m。W 入堆，上界仍为 980 m。',
    'W 出队后，乙的上界降为 835 + 15 = 850 m。队首 V 为 860 m，暂停并保留 V。'
   ][k])
  }
 }else if(type==='bucket'){
  const w=control('桶宽',[8,16,32].map(n=>[n,n+' m']),16),step=control('操作',[[0,'初始'],[1,'取出 U'],[2,'更新 V'],[3,'确定 V'],[4,'丢弃旧记录']],0);
  draw=()=>{
   const k=step(),a=[[19.8,'U'],[30.1,'V'],[32.5,'W'],[23.8,'V']],b=w();let s='';
   for(let i=0;i<Math.ceil(48/b);i++){let x=36+i*b*8;s+=line([x,35],[x,158],fog,1)+label(x+16,23,'#'+i,pine)}
   s+=line([36,158],[420,158],ink);for(let i=0;i<=48;i+=8)s+=label(36+i*8,181,i);
   a.forEach(([v,name],i)=>{if((i===0&&k)||(i===3&&k!==2)||(i===1&&k===4))return;
    const x=36+8*v,y=[76,127,64,74][i],c=i===1&&k>=2?'#687674':i===3?clay:pine;
    s+=line([x,y],[x,158],c,1,'3 4')+dot([x,y],4,c)+label(x,y-9,name+' '+v,c)});
   render(196,s,'桶宽 '+b+' m。'+['最小有效标签为 U 的 19.8 m。','U 已出队。到 V 的边长为 4 m。','V 的标签降到 23.8 m，30.1 m 的记录仍在队列中。','V 以 23.8 m 确定。下一条记录是已过期的 30.1 m。','查表丢弃 30.1 m 的旧记录，下一项为 W 的 32.5 m。'][k])
  }
 }else if(type==='walk'){
  const R=control('沿路里程 / 米',{min:0,max:200,step:1},130);
  draw=()=>{
   let d=R(),p=[55+2*Math.min(d,50)+2*Math.max(0,d-150),235-2*Math.min(100,Math.max(0,d-50))];
   const pts=[[55,235],[155,235],[155,35],[255,35]];
   let s=line(pts[0],pts[3],fog,2,'5 4');
   pts.forEach((a,i)=>{if(i)s+=line(pts[i-1],a,pine,4);s+=dot(a,4,ink)+label(a[0],a[1]+(i<2?24:-13),'ABCD'[i])});
   s+=dot(p,7)+label(355,112,'沿路 '+d+' m',clay)+label(355,144,'距 A '+(Math.hypot(p[0]-55,p[1]-235)/2).toFixed(1)+' m');
   render(274,s,'AB、BC、CD 分别长 50、100、50 米。截点坐标（向东，向北）为 <b>('+((p[0]-55)/2)+'，'+((235-p[1])/2)+')</b> 米。')
  }
 }else if(type==='prune'){
  const g=control('抵达 U 的里程',{min:1600,max:3200,step:100},2800);
  draw=()=>{
   const d=g(),x=v=>35+v*.09;
   let s=line([35,75],[x(d),75],pine,12)+line([x(d),75],[x(d+1400),75],blue,12)+line([305,15],[305,149],clay,2,'4 3')+label(305,170,'R = 3000 m',clay)+label(x(d/2),53,'g = '+d,pine)+label(x(d+700),102,'h = 1400',blue)+label(x((d+1400)/2),139,'f = '+(d+1400));
   render(185,s,d>3000?'到达 U 所需里程已超过上限。':d===3000?'U 本身是候选点，剩余里程为零。':'U 距起点 1,600 m。按 g 计算，剩余里程为 <b>'+(3000-d)+' m</b>。')
  }
 }
 if(draw){controls.addEventListener('input',draw);draw()}
}
});
