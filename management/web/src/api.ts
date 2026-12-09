export class APIError extends Error {
 constructor(public status:number, public code:string){super(code);}
}
export async function request<T>(path:string, init:RequestInit={}):Promise<T>{
 const headers=new Headers(init.headers);
 headers.set('Accept','application/json');
 if(init.body!==undefined)headers.set('Content-Type','application/json');
 const response=await fetch(new URL('./api/v1/'+path,document.baseURI),{...init,credentials:'same-origin',cache:'no-store',headers});
 if(!response.ok){
  const body=await response.json().catch(()=>null);
  throw new APIError(response.status,body?.error?.code ?? 'request_failed');
 }
 return await response.json() as T;
}
export function get<T>(path:string,signal?:AbortSignal){return request<T>(path,{signal});}
export function describeError(e:unknown){
 if(e instanceof APIError){
  if(e.status===409)return 'Configuration or job state changed. Refresh before trying again.';
  if(e.status===403)return 'Permission denied or host mutation verification failed.';
  if(e.status===401)return 'Sign in through the host application.';
  if(e.status>=500)return 'Server error. The operation may have committed; refresh and reconcile before retrying.';
  return 'Request rejected: '+e.code;
 }
 return 'Request failed. If this was a mutation, reconcile before retrying.';
}
