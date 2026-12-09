import React, {useEffect,useState} from 'react';
import {createRoot} from 'react-dom/client';
import {Alert,Layout,Menu,Typography,Spin,ConfigProvider} from 'antd';
import {get,APIError} from './api';
import Jobs from './Jobs';
import {Dashboard,Executions,Instances,AuditLogs} from './Overview';
import 'antd/dist/reset.css';
import './style.css';
const pages=['Dashboard','Jobs','Executions','Instances','Audit Logs'];
function App(){
 const [page,setPage]=useState('Dashboard');
 const [status,setStatus]=useState('loading');
 useEffect(()=>{
  const c=new AbortController();
  get('jobs',c.signal).then(()=>setStatus('ready')).catch(e=>{if(!c.signal.aborted)setStatus(e instanceof APIError && e.status===401?'unauthenticated':'error');});
  return ()=>c.abort();
 },[]);
 return <ConfigProvider><Layout className="shell"><Layout.Sider breakpoint="lg" collapsedWidth="0"><Typography.Title level={3} className="brand">CronKit</Typography.Title><Menu theme="dark" selectedKeys={[page]} items={pages.map(p=>({key:p,label:p}))} onClick={e=>setPage(e.key)}/></Layout.Sider><Layout><Layout.Header className="header">CronKit Management</Layout.Header><Layout.Content className="content"><Typography.Title level={2}>{page}</Typography.Title>{status==='loading'?<Spin/>:status==='unauthenticated'?<Alert type="warning" message="Sign in through the host application."/>:status==='error'?<Alert type="error" message="Management API unavailable or access denied."/>:page==='Jobs'?<Jobs/>:page==='Dashboard'?<Dashboard/>:page==='Executions'?<Executions/>:page==='Instances'?<Instances/>:<AuditLogs/>}</Layout.Content></Layout></Layout></ConfigProvider>;
}
createRoot(document.getElementById('root')!).render(<React.StrictMode><App/></React.StrictMode>);
