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
    return (Component as any).setup({token:'fake'}, {expose:()=>{}});
}
test('first authorization and revoked grant tolerate null selection',async()=>{
    const vm=setup();
    vi.mocked(family).mockResolvedValue({accounts,selected:null,active:false} as any);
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
    vi.mocked(family).mockResolvedValue({accounts,selected:['101','102'],active:true} as any);
    await vm.manage();
    expect(vm.selected.value).toEqual(['101']);
});
test('first issue, revoke and reissue use only explicitly selected accounts', async () => {
    const vm = setup();
    const api = vi.mocked(family);
    const empty = { accounts, selected: [], active: false, suffix: '', expires: 0 };
    api.mockResolvedValueOnce(empty)
        .mockResolvedValueOnce({ token: 'mock-first', suffix: 'first', expires: 1 })
        .mockResolvedValueOnce(true)
        .mockResolvedValueOnce(empty)
        .mockResolvedValueOnce({ token: 'mock-second', suffix: 'second', expires: 2 });
    await vm.manage();
    expect(vm.selected.value).toEqual([]);
    vm.selected.value = ['101'];
    await vm.manage('issue');
    expect(api).toHaveBeenLastCalledWith('fake', 'shortcut', { action: 'issue', accounts: ['101'] });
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
        .mockResolvedValueOnce({ accounts, selected: [], active: false });
    await vm.manage();
    expect(vm.status.value).toBeUndefined();
    expect(vm.error.value).not.toContain('重新生成');
    expect(family).toHaveBeenCalledTimes(1);
    await vm.manage();
    expect(vm.error.value).toBe('');
});
test('active grant with missing selection cannot silently become unselected', async () => {
    const vm = setup();
    vi.mocked(family).mockResolvedValueOnce({ accounts, selected: null, active: true });
    await vm.manage();
    expect(vm.status.value).toBeUndefined();
    expect(vm.error.value).toContain('无法确认');
});
