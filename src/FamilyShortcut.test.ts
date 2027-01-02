import {expect,test,vi} from 'vitest';
import Component from './FamilyShortcut.vue';
import {family} from './lib/family';
vi.mock('vue', async importOriginal => ({
    ...await importOriginal<typeof import('vue')>(),
    useSSRContext: () => ({ modules: new Set() })
}));
vi.mock('./lib/family',()=>({family:vi.fn()}));
const accounts=[{id:'101',name:'模拟现金'}];
function setup(){
    return (Component as any).setup({memberId:'11',username:'sample',readToken:()=> 'fake'}, {expose:()=>{}});
}
test('first authorization and revoked grant tolerate null selection',async()=>{
    const vm=setup();
    vi.mocked(family).mockResolvedValue({memberId:'11',accounts,selected:null,active:false} as any);
    await vm.manage();
    expect(vm.error.value).toBe('');
    expect(vm.selected.value).toEqual([]);
    expect(vm.status.value.accounts).toEqual(accounts);
    expect(family).toHaveBeenCalledTimes(1);
    await vm.manage('revoke');
    expect(vm.status.value.active).toBe(false);
    expect(vm.selected.value).toEqual([]);
});
test('active grant keeps only available IDs',async()=>{
    const vm=setup();
    vi.mocked(family).mockResolvedValue({memberId:'11',accounts,selected:['101','102'],active:true} as any);
    await vm.manage();
    expect(vm.selected.value).toEqual(['101']);
});
test('first issue, revoke and reissue use only explicitly selected accounts', async () => {
    const vm = setup();
    const api = vi.mocked(family);
    const empty = { memberId:'11', accounts, selected: [], active: false, suffix: '', expires: 0 };
    api.mockResolvedValueOnce(empty)
        .mockResolvedValueOnce({ token: 'mock-first', suffix: 'first', expires: 1 })
        .mockResolvedValueOnce(true)
        .mockResolvedValueOnce(empty)
        .mockResolvedValueOnce({ token: 'mock-second', suffix: 'second', expires: 2 });
    await vm.manage();
    expect(vm.selected.value).toEqual([]);
    vm.selected.value = ['101'];
    await vm.manage('issue');
    expect(api).toHaveBeenLastCalledWith('fake', 'shortcut', { action: 'issue', expectedMember:'11', accounts: ['101'] });
    expect(vm.secret.value).toBe('mock-first');
    await vm.manage('revoke');
    expect(vm.secret.value).toBe('');
    expect(vm.selected.value).toEqual([]);
    vm.selected.value = ['101'];
    await vm.manage('issue');
    expect(vm.secret.value).toBe('mock-second');
    expect(vm.status.value.active).toBe(true);
});
test('failed load never issues credentials and can retry', async () => {
    const vm = setup();
    vi.mocked(family).mockRejectedValueOnce(new Error('offline'))
        .mockResolvedValueOnce({ memberId:'11', accounts, selected: [], active: false });
    await vm.manage();
    expect(vm.status.value).toBeUndefined();
    expect(vm.error.value).not.toContain('重新生成');
    expect(family).toHaveBeenCalledTimes(1);
    await vm.manage();
    expect(vm.error.value).toBe('');
});
test('active grant with missing selection cannot silently become unselected', async () => {
    const vm = setup();
    vi.mocked(family).mockResolvedValueOnce({ memberId:'11', accounts, selected: null, active: true });
    await vm.manage();
    expect(vm.status.value).toBeUndefined();
    expect(vm.error.value).toContain('无法确认');
});
test('member mismatch blocks generation and does not reuse an old selection',async()=>{
 const vm=setup();
 vi.mocked(family).mockResolvedValueOnce({memberId:'12',accounts,selected:['101'],active:true});
 await vm.manage();
 expect(vm.status.value).toBeUndefined();
 expect(vm.error.value).toContain('身份');
 await vm.manage('issue');
 expect(family).toHaveBeenCalledTimes(1);
});
test('a refreshed session is used for issue, and logout blocks revoke',async()=>{
 let token:string|null='first';
 const vm=(Component as any).setup({memberId:'11',username:'sample',readToken:()=>token},{expose:()=>{}});
 vi.mocked(family).mockResolvedValueOnce({memberId:'11',accounts,selected:[],active:false}).mockResolvedValueOnce({token:'fixture',suffix:'fixture',expires:1});
 await vm.manage();vm.selected.value=['101'];token='renewed';await vm.manage('issue');
 expect(family).toHaveBeenLastCalledWith('renewed','shortcut',{action:'issue',expectedMember:'11',accounts:['101']});
 token=null;await vm.manage('revoke');expect(family).toHaveBeenCalledTimes(2);
 expect(vm.secret.value).toEqual('');
});
