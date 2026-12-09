import {useEffect,useState} from 'react';
import {Alert,Button,Card,Col,Descriptions,Drawer,Input,Row,Space,Statistic,Table,Tag,Typography} from 'antd';
import {get,describeError} from './api';

type Page<T>={items:T[];next:string};
type DashboardData={as_of:string;since:string;jobs:number;enabled:number;instances:number;online:number;offline:number;draining:number;attempts:Record<string,number>;trend:{date:string;attempts:number;success:number}[];success_rate:number|null;truncated:boolean};
type Execution={id:string;trigger_id:string;job_name:string;attempt:number;config_version:string;instance_id:string;state:string;started_at:string;finished_at:string|null;error:string};
type Instance={id:string;hostname:string;state:string;jobs:string[];heartbeat_at:string;offline:boolean};
type Audit={id:string;request_id:string;actor:string;operation:string;job_name:string;outcome:string;at:string};

function useRead<T>(path:string){
 const [revision,refresh]=useState(0);
 const [result,setResult]=useState<{path:string;revision:number;data?:T;error?:string}|null>(null);
 useEffect(()=>{
  const c=new AbortController();
  get<T>(path,c.signal).then(data=>{if(!c.signal.aborted)setResult({path,revision,data});}).catch(e=>{if(!c.signal.aborted)setResult({path,revision,error:describeError(e)});});
  return()=>c.abort();
 },[path,revision]);
 const current=result?.path===path&&result.revision===revision?result:null;
 return {data:current?.data,error:current?.error,loading:!current,reload:()=>refresh(v=>v+1)};
}
function ErrorLine({error}:{error?:string}){return error?<Alert type="error" showIcon message={error}/>:null;}
function State({value}:{value:string}){return <Tag color={['success','online','accepted'].includes(value)?'green':['failed','lost','offline','timeout'].includes(value)?'red':['running','draining','outcome_unknown'].includes(value)?'orange':'default'}>{value}</Tag>;}
const full={width:'100%'};
export function Dashboard(){
 const {data:d,error,loading,reload}=useRead<DashboardData>('dashboard');
 return <Space direction="vertical" style={full} size="middle"><Button loading={loading} onClick={reload}>Refresh</Button><ErrorLine error={error}/>{d&&<>
 {d.truncated&&<Alert type="warning" showIcon message="Partial history sample" description="Only the latest 1000 attempts are sampled. Earlier days may be incomplete; zero does not imply no executions."/>}
 <Typography.Text type="secondary">{d.since} — {d.as_of} (UTC)</Typography.Text>
 <Row gutter={[16,16]}>{[{title:'Jobs',value:d.jobs},{title:'Enabled',value:d.enabled},{title:'Paused',value:d.jobs-d.enabled},{title:'Sampled attempts',value:Object.values(d.attempts).reduce((a,b)=>a+b,0)},{title:'Sampled success rate',value:d.success_rate===null?'N/A':(d.success_rate*100).toFixed(1)+'%'},{title:'Instances',value:d.instances}].map(x=><Col xs={24} sm={12} xl={8} key={x.title}><Card><Statistic title={x.title} value={x.value}/></Card></Col>)}</Row>
 <Card title="Execution trend (UTC)"><Table rowKey="date" pagination={false} dataSource={d.trend} columns={[{title:'Date',dataIndex:'date'},{title:'Attempts',dataIndex:'attempts'},{title:'Success',dataIndex:'success'},{title:'Relative volume',render:(_,v)=><div role="img" aria-label={v.attempts+' attempts'} style={{height:12,background:'#1677ff',width:(100*v.attempts/Math.max(1,...d.trend.map(t=>t.attempts)))+'%'}}/>}]}/></Card>
 <Card title="Execution states"><Space wrap>{Object.entries(d.attempts).map(([s,n])=><Tag key={s}>{s}: {n}</Tag>)}</Space></Card>
 <Card title="Instance health"><Space wrap><Tag color="green">Online: {d.online}</Tag><Tag color="orange">Draining: {d.draining}</Tag><Tag color="red">Offline: {d.offline}</Tag></Space></Card>
 </>}</Space>;
}
function useCursor(){const [stack,setStack]=useState(['']);return {after:stack[stack.length-1],hasPrev:stack.length>1,prev:()=>setStack(s=>s.length>1?s.slice(0,-1):s),next:(v:string)=>{if(v)setStack(s=>[...s,v]);},reset:()=>setStack([''])};}
function Pager({cursor,next,loading}:{cursor:ReturnType<typeof useCursor>;next?:string;loading:boolean}){return <Space><Button disabled={loading||!cursor.hasPrev} onClick={cursor.prev}>Previous</Button><Button disabled={loading||!next} onClick={()=>cursor.next(next||'')}>Next</Button></Space>;}
function query(path:string,params:Record<string,string>){return path+'?'+new URLSearchParams(params).toString();}
function ExecutionDetail({id}:{id:string}){
 const {data:e,error,loading}=useRead<Execution>('executions/'+encodeURIComponent(id));
 return <><ErrorLine error={error}/>{loading&&<Typography.Text>Loading…</Typography.Text>}{e&&<Descriptions column={1} items={Object.entries(e).map(([key,value])=>({key,label:key,children:value===null?'—':String(value)}))}/>}</>;
}
export function Executions(){
 const cursor=useCursor();
 const [job,setJob]=useState('');const [trigger,setTrigger]=useState('');
 const [filters,setFilters]=useState({job_name:'',trigger_id:''});
 const [detail,setDetail]=useState('');
 const {data,error,loading,reload}=useRead<Page<Execution>>(query('executions',{limit:'50',after:cursor.after,...filters}));
 return <Space direction="vertical" style={full}><Space wrap><Input placeholder="Exact job name" value={job} onChange={e=>setJob(e.target.value)}/><Input placeholder="Exact trigger ID" value={trigger} onChange={e=>setTrigger(e.target.value)}/><Button onClick={()=>{cursor.reset();setFilters({job_name:job,trigger_id:trigger});}}>Search</Button><Button onClick={()=>{cursor.reset();reload();}}>Refresh</Button></Space><ErrorLine error={error}/>
 <Table<Execution> rowKey="id" loading={loading} dataSource={data?.items||[]} pagination={false} scroll={{x:900}} columns={[{title:'Job',dataIndex:'job_name'},{title:'Execution ID',render:(_,e)=><Button type="link" onClick={()=>setDetail(e.id)}>{e.id}</Button>},{title:'Attempt',dataIndex:'attempt'},{title:'State',render:(_,e)=><State value={e.state}/>},{title:'Started (UTC)',dataIndex:'started_at'},{title:'Finished (UTC)',dataIndex:'finished_at',render:v=>v||'—'}]}/>
 <Pager cursor={cursor} next={data?.next} loading={loading}/><Drawer title="Execution detail" open={!!detail} onClose={()=>setDetail('')} width={520}>{detail&&<ExecutionDetail key={detail} id={detail}/>}</Drawer></Space>;
}
export function Instances(){
 const {data,error,loading,reload}=useRead<{items:Instance[]}>('instances');
 return <Space direction="vertical" style={full}><Button loading={loading} onClick={reload}>Refresh</Button><ErrorLine error={error}/><Table<Instance> rowKey="id" loading={loading} dataSource={data?.items||[]} scroll={{x:800}} columns={[{title:'ID',dataIndex:'id'},{title:'Hostname',dataIndex:'hostname'},{title:'State',render:(_,i)=><State value={i.offline?'offline':i.state}/>},{title:'Heartbeat (UTC)',dataIndex:'heartbeat_at'},{title:'Registered jobs',render:(_,i)=><Space wrap>{i.jobs.map(j=><Tag key={j}>{j}</Tag>)}</Space>}]}/></Space>;
}
export function AuditLogs(){
 const cursor=useCursor();
 const {data,error,loading,reload}=useRead<Page<Audit>>(query('audit-logs',{limit:'50',after:cursor.after}));
 return <Space direction="vertical" style={full}><Button loading={loading} onClick={()=>{cursor.reset();reload();}}>Refresh</Button><Typography.Text type="secondary">Admin access required. Accepted means the request was accepted, not that the job succeeded.</Typography.Text><ErrorLine error={error}/><Table<Audit> rowKey="id" loading={loading} dataSource={data?.items||[]} pagination={false} scroll={{x:950}} columns={[{title:'Time (UTC)',dataIndex:'at'},{title:'Actor',dataIndex:'actor'},{title:'Job',dataIndex:'job_name'},{title:'Operation',dataIndex:'operation'},{title:'Outcome',render:(_,a)=><State value={a.outcome}/>},{title:'Request ID',dataIndex:'request_id'}]}/><Pager cursor={cursor} next={data?.next} loading={loading}/></Space>;
}
