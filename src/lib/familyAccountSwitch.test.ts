vi.mock('./cache',()=>({clearAllUserCaches:async()=>{}}));
import { it, vi, expect, beforeEach } from 'vitest';
import type { UserProfileResponse } from '../models/user';
import type {familyWorkspace} from './familyNative';
function storage(){
 const m=new Map<string,string>();
 return {getItem:(k:string)=>m.get(k)??null,setItem:(k:string,v:string)=>m.set(k,v),removeItem:(k:string)=>m.delete(k)};
}
beforeEach(()=>{
 vi.resetModules();
 vi.stubGlobal('localStorage',storage());
 vi.stubGlobal('sessionStorage',storage());
});
function profile(username:string){return {username,nickname:username+'-display'} as UserProfileResponse}
const workspace={defaultId:'0',book:{me:'11'}} as unknown as ReturnType<typeof familyWorkspace>;
it('never reads the previous browser account when the original store loaded before family activation',async()=>{
 localStorage.setItem('ebk_user_token','old');
 localStorage.setItem('ebk_user_info',JSON.stringify(profile('old')));
 const state=await import('./userstate');
 const auth=await import('./familySettingsSession');
 const a=auth.settingsSession('token-a',profile('a'),workspace,false);
 auth.activate(a);
 expect(state.getCurrentToken()).toEqual('token-a');
 expect(state.getCurrentUserInfo()?.username).toEqual('a');
});
it('reloading the workspace after switching members never reuses the first token',async()=>{
 const auth=await import('./familySettingsSession');
 const a=auth.settingsSession('token-a',profile('a'),workspace,false);
 auth.activate(a);
 const state=await import('./userstate');
 expect(state.getCurrentToken()).toEqual('token-a');
 auth.activate(auth.settingsSession('token-b',profile('b'),workspace,false));
 expect(state.getCurrentUserInfo()?.username).toEqual('b');
 expect(state.getCurrentToken()).toEqual('token-b');
 expect(a.readToken()).toBeNull();
});

it('keeps the family login error visible on rejection or invalid server responses',async()=>{
    const {signIn}=await import('./family');
    const fetch=vi.fn();
    vi.stubGlobal('fetch',fetch);
    fetch.mockResolvedValueOnce(new Response('{"success":false}',{status:401}));
    await expect(signIn('test-a','fake',false)).rejects.toThrow('登录失败');
    fetch.mockResolvedValueOnce(new Response('<html>'));
    await expect(signIn('test-b','fake',false)).rejects.toThrow('服务器响应异常');
    expect(fetch).toHaveBeenCalledTimes(2);
    vi.unstubAllGlobals();
});
it('closes the active session and drops transfer data when sent back to login',async()=>{
    const auth=await import('./familySettingsSession');
    const replace=vi.fn();
    vi.stubGlobal('location',{replace});
    const a=auth.settingsSession('token-a',profile('a'),workspace,false);
    auth.activate(a);
    auth.remember('token-a');
    sessionStorage.setItem('family.transfer','token-a');
    auth.returnToFamilyLogin();
    expect(a.readToken()).toBeNull();
    expect(auth.remembered()).toBeNull();
    expect(sessionStorage.getItem('family.transfer')).toBeNull();
    expect(sessionStorage.getItem('family.loginNotice')).toContain('重新登录');
    expect(replace).toHaveBeenCalledWith('/');
    vi.unstubAllGlobals();
});
