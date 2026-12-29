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
    return {
        local, workspace, session:memoryStorage(), protected:false, demo, username:user.username,
        readToken:():string|null=>local.getItem('ebk_user_token'),
        renew(next:string) {
            if (remembered()===token) remember(next);
            token=next;
        },
        forget(){ if (remembered()===token) remember(null); },
        navigate: (_section:string)=>{}
    };
}

export function activate(session:ReturnType<typeof settingsSession>) {
    embedded=session;
}
