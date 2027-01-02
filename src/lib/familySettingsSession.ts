import type { UserProfileResponse } from '../models/user';

import type { familyWorkspace } from './familyNative';

// Finance data and drafts stay in the active workspace. Only an opted-in session survives restart.
function memoryStorage() {
    const data = new Map<string,string>();
    return {
        clear: ()=>data.clear(),
        getItem: (key:string)=>data.get(key) ?? null,
        setItem: (key:string, value:string)=>{ data.set(key,value); },
        removeItem: (key:string)=>{ data.delete(key); }
    };
}

let readUnlocked: (()=>string|null)|undefined;
export function bindUnlockedReader(reader:()=>string|null){readUnlocked=reader;}
export function sameLogin(name:string, actual:string){
    return !!name && !!actual && name.trim().toLowerCase()===actual.toLowerCase();
}
export function returnToFamilyLogin(){
    if (!embedded) return;
    embedded.close();
    sessionStorage.removeItem('family.transfer');
    sessionStorage.setItem('family.loginNotice','登录已失效，请重新登录。');
    location.replace('/');
}
const key = 'family.login';
export const remembered = () => localStorage.getItem(key);
export function remember(token:string|null) {
    if (token) localStorage.setItem(key,token);
    else localStorage.removeItem(key);
}

export let embedded: ReturnType<typeof settingsSession> | undefined;
export function settingsSession(token:string, user:UserProfileResponse, workspace:ReturnType<typeof familyWorkspace>, demo:boolean) {
    const local = memoryStorage();
    local.setItem('ebk_user_token', token);
    local.setItem('ebk_user_info', JSON.stringify({...user,defaultAccountId:workspace.defaultId,transactionEditScope:workspace.readOnly?0:user.transactionEditScope}));
    const session=memoryStorage();
    let closed=false;
    return {
        local, workspace, session, protected:false, demo, username:user.username,
        readToken:():string|null=>closed ? null : (readUnlocked && embedded?.local===local ? readUnlocked() : local.getItem('ebk_user_token')),
        close(){
            if (closed) return;
            closed=true;
            if(remembered()===token)remember(null);
            session.clear();
            local.clear();
        },
        renew(next:string) {
            if(closed)return;
            if (remembered()===token) remember(next);
            token=next;
        },
        forget(){ if (remembered()===token) remember(null); },
        navigate: (_section:string)=>{}
    };
}

export function activate(session:ReturnType<typeof settingsSession>) {
    if(embedded && embedded!==session)embedded.close();
    embedded=session;
}
