import {useEffect,useRef,useState} from 'react';
import {Alert,Button,Descriptions,Drawer,Form,Input,Modal,Space,Switch,Table,Tag,Typography} from 'antd';
import {get,request,describeError} from './api';

type Job={name:string;schedule:string;timezone:string;enabled:boolean;version:string;timeout_ns:string;concurrency:string;updated_at:string;created_at:string;retry:{max_attempts:number}};
type Edit={schedule:string;timezone:string;enabled:boolean};
type Preview={items:string[];complete:boolean;from:string};
const path=(name:string)=>'jobs/'+encodeURIComponent(name);
export default function Jobs(){
 const [jobs,setJobs]=useState<Job[]>([]);
 const [loading,setLoading]=useState(false);
 const [busy,setBusy]=useState(false);
 const [error,setError]=useState('');
 const [notice,setNotice]=useState('');
 const [filter,setFilter]=useState('');
 const [selected,setSelected]=useState<Job|null>(null);
 const [editing,setEditing]=useState<Job|null>(null);
 const [preview,setPreview]=useState<Preview|null>(null);
 const [previewBusy,setPreviewBusy]=useState(false);
 const [form]=Form.useForm<Edit>();
 const [modal,contextHolder]=Modal.useModal();
 const loadID=useRef(0);
 const mutation=useRef(false);
 const previewID=useRef(0);
 async function reload(signal?:AbortSignal){
  const id=++loadID.current;setLoading(true);
  try{const data=await get<{items:Job[]}>('jobs',signal);if(id===loadID.current&&!signal?.aborted)setJobs(data.items);}
  catch(e){if(id===loadID.current&&!signal?.aborted)setError(describeError(e));}
  finally{if(id===loadID.current&&!signal?.aborted)setLoading(false);}
 }
 useEffect(()=>{const c=new AbortController();void reload(c.signal);return()=>{c.abort();++loadID.current;++previewID.current;};},[]);
 async function mutate(fn:()=>Promise<unknown>,success:string){
  if(mutation.current)return;
  mutation.current=true;setBusy(true);setError('');setNotice('');
  try{await fn();setNotice(success);setEditing(null);setSelected(null);await reload();}
  catch(e){setError(describeError(e));await reload();}
  finally{mutation.current=false;setBusy(false);}
 }
 function confirmAction(j:Job,action:'pause'|'resume'|'trigger'){
  modal.confirm({title:action+' '+j.name+'?',content:action==='trigger'?'Enqueue one manual trigger. Acceptance does not mean execution succeeded.':'This changes the persisted job configuration.',okText:action,onOk:async()=>{
   await mutate(async()=>{
    const headers=new Headers();
    if(action==='trigger'){
     const bytes=crypto.getRandomValues(new Uint8Array(16));
     headers.set('Idempotency-Key',Array.from(bytes,b=>b.toString(16).padStart(2,'0')).join(''));
    }
    return request(path(j.name)+'/'+action,{method:'POST',headers});
   },action==='trigger'?'Trigger accepted; check execution history.':'Job configuration updated.');
  }});
 }
 function edit(j:Job){setEditing(j);setPreview(null);++previewID.current;setPreviewBusy(false);form.setFieldsValue({schedule:j.schedule,timezone:j.timezone,enabled:j.enabled});}
 async function runPreview(){
  const id=++previewID.current;setPreviewBusy(true);setPreview(null);setError('');
  try{const v=await form.validateFields(['schedule','timezone']);const p=await request<Preview>('schedules/preview',{method:'POST',body:JSON.stringify({schedule:v.schedule,timezone:v.timezone,count:10})});if(id===previewID.current)setPreview(p);}
  catch(e){if(id===previewID.current)setError(describeError(e));}
  finally{if(id===previewID.current)setPreviewBusy(false);}
 }
 return <Space direction="vertical" size="middle" style={{width:'100%'}}>
 {contextHolder}
 {error&&<Alert type="error" showIcon message={error} closable onClose={()=>setError('')}/>}
 {notice&&<Alert type="success" showIcon message={notice} closable onClose={()=>setNotice('')}/>}
 <Space wrap><Input.Search placeholder="Filter jobs" value={filter} onChange={e=>setFilter(e.target.value)} allowClear/><Button disabled={busy} loading={loading} onClick={()=>{setError('');void reload();}}>Refresh</Button></Space>
 <Table<Job> rowKey="name" loading={loading} dataSource={jobs.filter(j=>j.name.toLowerCase().includes(filter.toLowerCase()))} scroll={{x:850}} pagination={{pageSize:20}} columns={[
 {title:'Name',dataIndex:'name',render:(_,j)=><Button type="link" onClick={()=>setSelected(j)}>{j.name}</Button>},
 {title:'Schedule',dataIndex:'schedule',render:v=><Typography.Text code>{v}</Typography.Text>},
 {title:'Timezone',dataIndex:'timezone',render:v=>v||'Default / inline'},
 {title:'Status',dataIndex:'enabled',render:v=><Tag color={v?'green':'default'}>{v?'Enabled':'Paused'}</Tag>},
 {title:'Concurrency',dataIndex:'concurrency'},
 {title:'Actions',render:(_,j)=><Space wrap><Button size="small" disabled={busy} onClick={()=>edit(j)}>Edit</Button><Button size="small" disabled={busy} onClick={()=>confirmAction(j,j.enabled?'pause':'resume')}>{j.enabled?'Pause':'Resume'}</Button><Button size="small" disabled={busy||!j.enabled} onClick={()=>confirmAction(j,'trigger')}>Trigger</Button></Space>}
 ]}/>
 <Drawer title={selected?.name} open={!!selected} onClose={()=>setSelected(null)} width={480}>
 {selected&&<Descriptions column={1} items={[{key:'schedule',label:'Schedule',children:selected.schedule},{key:'zone',label:'Timezone',children:selected.timezone||'Default / inline'},{key:'version',label:'Version',children:selected.version},{key:'timeout',label:'Timeout (ns)',children:selected.timeout_ns},{key:'concurrency',label:'Concurrency',children:selected.concurrency},{key:'retry',label:'Max attempts',children:selected.retry.max_attempts},{key:'updated',label:'Updated (UTC)',children:selected.updated_at}]}/>}
 </Drawer>
 <Modal title={'Edit '+(editing?.name||'')} open={!!editing} confirmLoading={busy} onCancel={()=>{if(!busy){setEditing(null);++previewID.current;setPreviewBusy(false);}}} onOk={()=>form.submit()} maskClosable={!busy} destroyOnHidden>
 {error&&<Alert type="error" message={error}/>}
 <Form form={form} layout="vertical" preserve={false} onValuesChange={()=>{++previewID.current;setPreview(null);setPreviewBusy(false);}} onFinish={(v:Edit)=>{if(editing)void mutate(()=>request(path(editing.name),{method:'PATCH',body:JSON.stringify({...v,expected_version:editing.version})}),'Job configuration updated.');}}>
 <Form.Item name="schedule" label="Cron expression" rules={[{required:true,max:512}]}><Input/></Form.Item>
 <Form.Item name="timezone" label="Timezone (empty for default or inline timezone)" rules={[{max:128}]}><Input placeholder="Asia/Shanghai"/></Form.Item>
 <Form.Item name="enabled" label="Enabled" valuePropName="checked"><Switch/></Form.Item>
 <Button loading={previewBusy} disabled={busy} onClick={()=>void runPreview()}>Preview next 10 runs</Button>
 {preview&&<div><Typography.Paragraph type="secondary">Nominal UTC times, not guaranteed execution times.</Typography.Paragraph>{!preview.complete&&<Alert type="warning" message="Fewer than 10 future times found."/>}<ol>{preview.items.map(t=><li key={t}>{t}</li>)}</ol></div>}
 </Form>
 </Modal>
 </Space>;
}
