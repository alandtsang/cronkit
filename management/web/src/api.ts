export class APIError extends Error {
 constructor(public status:number, public code:string){super(code);}
}
export async function get<T>(path:string, signal?:AbortSignal):Promise<T>{
 const response=await fetch(new URL('./api/v1/'+path,document.baseURI),{credentials:'same-origin',cache:'no-store',signal,headers:{Accept:'application/json'}});
 if(!response.ok){
  const body=await response.json().catch(()=>null);
  throw new APIError(response.status,body?.error?.code ?? 'request_failed');
 }
 return await response.json() as T;
}
