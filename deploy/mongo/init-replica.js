try { rs.status(); } catch(e) { if(e.code !== 94) throw e; rs.initiate({_id:"rs0",members:[{_id:0,host:"mongo1:27017"},{_id:1,host:"mongo2:27017"},{_id:2,host:"mongo3:27017"}]}); }
for(let i=0;i<60;i++){try{if(rs.status().members.some(m=>m.stateStr==="PRIMARY")){quit(0)}}catch(e){} sleep(1000)} quit(1);
