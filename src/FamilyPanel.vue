<script setup lang="ts">
import { financialName, financialLabel } from './lib/familyIdentity';
import FamilyShortcut from './FamilyShortcut.vue';
import FamilyOpening from "./FamilyOpening.vue";
import { financeRelease } from './lib/family';
import { computed, defineAsyncComponent, nextTick, ref } from 'vue';
import { family, FamilyInputError, familyMinute, previousMonth, type Access, type Book, type Entry, type Member } from './lib/family';
import { label, money, report, sum } from './lib/familyLedger';
import FamilyIcon from './FamilyIcon.vue';
import FamilySplitRefund from './FamilySplitRefund.vue';
import { seed, presets, palette } from './lib/familyTheme';
import FamilySettings from './FamilySettings.vue';
import FamilyEntryEditor from './FamilyEntryEditor.vue';

const FamilyReports = defineAsyncComponent(()=>import('./FamilyReports.vue'));
import type { AccessTools } from './lib/familyTools';
const FamilyTools=defineAsyncComponent(()=>import('./FamilyTools.vue'));
const toolAccess=ref<AccessTools>();

import { useTransactionCategoriesStore } from './stores/transactionCategory';
import { familyCategoryTree } from './lib/familyViews';
import {useTransactionsStore} from './stores/transaction';
import { embedded, remembered, remember } from './lib/familySettingsSession';
const props=defineProps<{section:string}>();
const workspace=embedded!.workspace;
const transactions=useTransactionsStore();
const categories=useTransactionCategoriesStore();
const accountTab=ref('资金核对');
function invalidate(){
    transactions.updateStoreInvalidState({transactionList:true,reconciliationStatement:true,accountList:true,overview:true,statistics:true,explorer:true});
}
const activeSession=embedded!;
const currentToken=()=>activeSession.readToken()||'';
const page=props.section.startsWith('流水:')?'明细':props.section;
const tools=['AA 分账','家庭物品'].includes(page);
const color=ref(seed.value);
const stay=ref(remembered()===currentToken());
const saved=ref(false);
const styles=computed(()=>palette(seed.value,document.documentElement.classList.contains('dark')||!!document.querySelector('.v-theme--dark')).css);
async function preferences(){
    await family(currentToken(),'tools',{action:'theme',themeColor:color.value});
    seed.value=color.value;
    if(!embedded!.protected && !embedded!.demo)remember(stay.value?currentToken():null);
    saved.value=true;
}
const book = ref<Book>();
const busy = ref(false);
const error = ref('');
const receipt = ref<{id:string;text:string}>();
const invitation = ref('');
const panel = ref('');
const name = ref('');
const realName = ref('');
const editing = ref('');
const month = ref('');
const filters=ref({owner:'',creator:'',beneficiary:'',contact:'',event:''});
const search = ref('');
const selected = ref<Entry>();
function original(e:Entry) {
    return book.value?.entries.find(item=>item.id===e.refundOf);
}
const now = ref(familyMinute());
const types = { expense: '支出', income: '收入', transfer: '转账', in: '转入', out: '转出' };
const scopes = { all: '全部账户', own: '仅本人账户', selected: '指定账户', none: '不开通财务' };
const access = ref<Access>({ scope: 'all', readOnly: false, disabled: false, accountIds: [] });
const member = (id?: string) => book.value?.members.find(m => m.id === id)?.name || (id === '-1' ? '家庭共同' : '未分配');
const account = (id?: string) => book.value?.accounts.find(a => a.id === id)?.name;
const view = computed(() => book.value?.joined ? report(book.value,month.value) : undefined);
const active = computed(() => book.value?.accounts.filter(a => !a.hidden && !a.sold) || []);
const parts = (e: Entry) => e.batch ? book.value!.entries.filter(r => r.batch === e.batch) : [e];
const rows = computed(() => {
    const seen = new Set<string>();
    return (view.value?.entries || []).filter(e => {
        if (e.batch && seen.has(e.batch)) return false;
        if (e.batch) seen.add(e.batch);
        const f=filters.value;
        return parts(e).some(r=>(!f.owner||book.value?.accounts.some(a=>a.ownerId===f.owner && (a.id===r.accountId||a.id===r.toId))) &&
            (!f.creator||r.createdBy===f.creator) && (!f.beneficiary||r.beneficiaryId===f.beneficiary) &&
            (!f.contact||r.details?.contact?.includes(f.contact)) && (!f.event||r.details?.event?.includes(f.event)) &&
            [label(r),r.details?.contact,r.details?.event,r.category,r.comment, account(r.accountId), account(r.toId), financialLabel(book.value?.members || [], r.beneficiaryId),
            member(r.createdBy), money(r.amount), familyMinute(r.time)].join(' ').toLowerCase().includes(search.value.toLowerCase()));
    });
});
const writable = (e: Entry) => e.id && !book.value?.readOnly && !e.details?.operation &&
    !(e.details?.effect==='value' && book.value?.accounts.find(a=>a.id===e.accountId)?.sold);
const editable = (e: Entry) => !e.details?.feeFor && !(e.batch && e.refundOf);
const refundable = (e: Entry) => !e.refundOf && !e.details?.feeFor && parts(e).every(v=>v.kind==='expense') &&
    parts(e).some(v=>v.amount + sum(book.value!.entries,r=>r.refundOf===v.id ? r.amount : 0)>0);
const total = (e: Entry) => sum(parts(e), v => v.amount);
const title = (e: Entry) => [...new Set(parts(e).map(label))].join(' + ');

function open(section = '', id = '', entry?: Entry): void {
    error.value = invitation.value = name.value = realName.value = '';
    panel.value = section;
    selected.value = entry;
    editing.value = id;
    receipt.value = undefined;
    if (section) nextTick(() => {
        const modal = dialog.value;
        modal?.showModal();
        if (modal) modal.scrollTop = 0;
    });
}
function editRealName(m: Member): void {
    open('真实姓名', m.id);
    realName.value = m.realName || '';
}
function permissions(m?: Member): void {
    open('成员权限', m?.id);
    name.value=m?.name||'';
    access.value = {
        inventory:!!m?.access?.inventory,sharing:!!m?.access?.sharing,scope: m?.access?.scope || 'all', disabled: !!m?.access?.disabled,
        readOnly: !!m?.access?.readOnly, accountIds: [...(m?.access?.accountIds || [])]
    };
}
async function run(work: () => Promise<void>): Promise<void> {
    if (busy.value) return;
    busy.value = true;
    error.value = '';
    try {
        await work();
    } catch (e) {
        error.value = e instanceof TypeError ? '暂时连接不上服务，请刷新核对结果。' : (e as Error).message;
        nextTick(() => document.querySelector('[role=alert]')?.scrollIntoView({ block: 'nearest' }));
    } finally {
        busy.value = false;
    }
}

const dialog=ref<HTMLDialogElement>();
async function load(){
    open();
    if(tools)toolAccess.value=await family<AccessTools>(currentToken(),'tools',{action:'list'});
    book.value=await workspace.refresh(currentToken());
    settingsKey.value++;
}
async function refreshOpening() {
    invalidate();
    categories.updateTransactionCategoryListInvalidState(true);
    try {
        const current=await workspace.refresh(currentToken(),true);
        categories.replaceTransactionCategories(familyCategoryTree(current));
        book.value=current;
        settingsKey.value++;
    } catch {
        error.value='未能刷新账户和分类，请刷新页面核对导入结果，不要重复导入。';
    }
}
function chooseMonth(value: string): void {
    if (value && (!/^\d{4}-(0[1-9]|1[0-2])$/.test(value) || value > familyMinute().slice(0, 7) || value < '1970-02')) {
        error.value = '请选择有效的月份，不能晚于本月。';
        return;
    }
    run(async () => {
        month.value = value;
        search.value = '';
        await load();
    });
}
const settingsKey = ref(0);
function save(action: string, body: object, occurredAt = ''): void {
    run(async () => {
        let notice = '';
        try {
            const result = await family<string|number>(currentToken(), action, body);
            invalidate();
            if (action === 'trades') {
                notice = result===0 ? '流水号及内容相同，已跳过重复记录。' : result===-1 ? '已移除这条持仓明细。' : '已新增 '+result+' 条持仓明细，账户余额不变。';
            } else if (action === 'broker') {
                notice = 'undoId' in body ? '已撤销本次证券对账。' : '已保存本次证券对账，投资损益已更新。';
            }
            if (occurredAt && month.value) month.value = occurredAt.slice(0,7);
            search.value = '';
        } catch (e) {
            if (!(e instanceof FamilyInputError)) await load();
            throw e;
        }
        await load();
        if (notice && 'accountId' in body) {
            receipt.value = {id:String(body.accountId), text:notice};
            await nextTick();
            document.getElementById('investment-'+body.accountId)?.scrollIntoView({block:'start'});
        }
    });
}
function invite(m: Member): void {
    run(async () => {
        open('邀请加入', m.id);
        invitation.value = await family(currentToken(), 'invite', { memberId: m.id });
    });
}
function submit(): void {
    const adding = panel.value === '成员权限' && !editing.value;
    if (adding || panel.value === '真实姓名') {
        if (!realName.value || ['家庭共同','家庭共用'].includes(realName.value) ||
            book.value?.members.some(m => m.id !== editing.value && m.realName?.toLowerCase() === realName.value.toLowerCase())) {
            error.value = '请填写不重复的真实姓名，家庭共同为保留名称。';
            return;
        }
        if (!adding) {
            save('real-name', {memberId: editing.value, realName: realName.value});
            return;
        }
    }
    if (panel.value === '成员权限') {
        save(editing.value ? 'permission' : 'member', { ...access.value, ...(adding ? {realName: realName.value} : {}), memberId: editing.value || '0', name: editing.value && book.value?.members.find(m=>m.id===editing.value)?.access?.linked ? '' : name.value });
    }
}
run(async()=>{
    await load();
    if(props.section.startsWith('流水:')){
        const item=book.value?.entries.find(e=>e.id===props.section.slice(3));
        if(item)open('流水详情','',item);
    }
});
</script>
<template>
    <div class="family-ui" :style="styles">
    <div class="family-panel">
        <p v-if="error && !panel" role="alert">{{error}}</p>
        <section v-if="page==='偏好'">
            <h2>主题与登录</h2>
            <form @submit.prevent="run(preferences)" @input="saved=false">
                <h3>主题配色</h3>
            <div class="choices">
                <button type="button" v-for="c in presets" :key="c" :aria-label="'使用 '+c" :aria-pressed="color===c" class="swatch" :style="{background:c}" @click="saved=false;color=c"></button>
                <label>自选主色 <input v-model="color" type="color"></label><button type="button" class="link" @click="saved=false;color=presets[0]">恢复原版色</button>
            </div>

                <small>当前账号的主色会同步到手机和电脑。明暗模式可在偏好设置中单独选择。</small>
                <h3>这台设备</h3>
                <label><input type="checkbox" v-model="stay" :disabled="embedded?.protected || embedded?.demo">保持登录</label>
                <small>{{ embedded?.demo?'虚构体验账号仅在本次使用。':embedded?.protected?'已开启应用锁，重新打开时请登录。':'仅在个人设备上勾选，登录到期或退出后需重新验证。' }}</small>
                <button :disabled="busy">保存设置</button><small v-if="saved">已保存</small>
            </form>
            <FamilyShortcut v-if="book?.joined && book.scope==='all' && !book.readOnly && !embedded?.demo" :key="book.me" :member-id="book.me" :username="activeSession.username" :read-token="activeSession.readToken" />
        </section>
        <FamilyTools v-else-if="tools && toolAccess && book" :tools="toolAccess" :tab="page" :token="currentToken()" :book="book" @refresh="invalidate();run(load)" @exit="workspace.open('记账')" />
        <template v-else-if="book?.joined && view">
            <dialog ref="dialog" v-if="panel" :aria-label="panel" @cancel.prevent="open()">
            <p v-if="error" role="alert">{{ error }}</p>
            <FamilySplitRefund v-if="panel==='登记退款' && selected?.batch" :entry="selected" :book="book" :busy="busy" @close="open()" @save="save" />
            <FamilyEntryEditor v-else-if="panel === '更正流水' || panel === '登记退款'" :key="panel" :book="book" :entry="selected" :refund="panel === '登记退款'" :busy="busy" @close="open()" @save="save" />
            <section v-else-if="selected" class="editor">
                <div class="row"><h2>{{ panel }}</h2><button class="link" @click="open()">关闭</button></div>
                <div v-for="(p,i) in parts(selected)" :key="i" class="line">
                    <div>
                        <div class="value-row"><span class="value-label">{{ label(p) }}</span><b>{{ money(p.amount) }}</b></div>
                        <small v-if="p.comment">{{ p.comment }}</small>
                        <small>{{ account(p.accountId) }}{{ p.toId ? ' → ' + account(p.toId) : '' }} · {{ familyMinute(p.time).replace('T',' ') }}</small>
                        <small v-if="p.kind === 'expense' && p.beneficiaryId">受益人 {{ financialLabel(book.members, p.beneficiaryId) }}</small>
                        <small v-if="p.createdBy">{{ member(p.createdBy) }}录入 · {{ member(p.updatedBy) }}最后修改</small>
                        <small v-if="p.details?.broker">券商净资产 {{ money(p.details.broker.net) }} 元 · 负债 {{ money(p.details.broker.debt) }} 元</small>
                        <small v-if="p.details?.year">费用所属年份 {{ p.details.year }}</small>
                        <button v-if="p.refundOf && original(p)" class="link" @click="open('流水详情','',original(p))">查看原消费 · {{ familyMinute(original(p)!.time).slice(0,10) }} · {{ money(original(p)!.amount) }}</button>
                        <small v-if="p.details?.assetId && account(p.details.assetId)">关联资产 {{ account(p.details.assetId) }}</small>
                    </div>
                </div>
                <template v-if="panel === '删除流水'">
                    <p>这会撤销上面整笔业务的余额和收支影响。实际退货请使用退款功能。</p>
                    <button @click="save('remove',{id:selected.id,revision:selected.revision})">确认删除整笔</button>
                </template>
                <template v-else-if="writable(selected)">
                    <button v-if="active.length && refundable(selected)" class="link" @click="open('登记退款','',selected)">登记退款</button>
                    <button v-if="editable(selected)" class="link" @click="open('更正流水','',selected)">更正流水</button>
                    <button v-if="book.admin" class="link" @click="open('删除流水','',selected)">删除流水</button>
                </template>
            </section>
            <form v-else-if="panel" class="editor" @submit.prevent="submit">
                <div class="row">
                    <h2>{{ panel }}{{ editing ? ' · ' + member(editing) : '' }}</h2>
                    <button class="link" type="button" @click="open()">关闭</button>
                </div>
                <template v-if="panel === '真实姓名' || (panel === '成员权限' && !editing)">
                    <label>真实姓名<input v-model.trim="realName" maxlength="32" required></label>
                    <small>用于 Excel 归属、账户和受益人。更正后历史流水也会显示新姓名，已保存的账户名称保持原样。</small>
                </template>
                <template v-if="panel === '成员权限'">
                    <label v-if="!editing || !book.members.find(m=>m.id===editing)?.access?.linked">成员昵称<input v-model.trim="name" maxlength="32" required placeholder="例如丙"></label>
                    <label>财务范围<select v-model="access.scope"><option v-for="(label, key) in scopes" :key="key" :value="key">{{ label }}</option></select></label>
                    <div v-if="access.scope === 'selected'">
                        <small v-if="!book.accounts.length">请先添加账户。</small>
                        <label v-for="a in book.accounts" :key="a.id"><input v-model="access.accountIds" type="checkbox" :value="a.id">{{ a.name }}</label>
                    </div>
                    <label v-if="access.scope !== 'none'"><input v-model="access.readOnly" type="checkbox">只读，不能记账或更正流水</label>
                    <label><input type="checkbox" v-model="access.inventory">可管理家庭物品</label>
                    <label><input type="checkbox" v-model="access.sharing">可组织 AA 分账</label>
                    <label v-if="editing"><input v-model="access.disabled" type="checkbox">停用登录，所有设备需重新登录</label>
                    <small>{{ editing ? '停用保留历史。修改权限后，之前发出的邀请码失效。' : '登记归属、物品购买人或使用人只需添加成员，不用邀请。' }}</small>
                </template>
                <template v-if="panel === '邀请加入'">
                    <small>仅给这位家人使用，有效期 10 分钟。{{ financeRelease ? '家人在登录页点“首次安装或受邀注册”，填入此码即可加入。' : '请在另一个窗口登录独立测试账号，选择加入已有家庭。' }}</small>
                    <input readonly :value="invitation" aria-label="一次性邀请码" @focus="($event.target as HTMLInputElement).select()">
                </template>
                <button v-if="panel !== '邀请加入'" :disabled="busy || (panel === '成员权限' && access.scope === 'selected' && !access.accountIds.length)">保存</button>
            </form>
            </dialog>
            <div v-if="!panel && page!=='成员权限'" class="period">
                <button :class="{ light: !!month }" @click="chooseMonth('')">全部</button>
                <button :class="{ light: month !== previousMonth() }" @click="chooseMonth(previousMonth())">上月</button>
                <button :class="{ light: month !== now.slice(0,7) }" @click="chooseMonth(familyMinute().slice(0,7))">本月</button>
                <input type="month" aria-label="按月查看" :value="month" :max="now.slice(0,7)" placeholder="年-月" @change="chooseMonth(($event.target as HTMLInputElement).value)">
            </div>
            <small v-if="book.scope !== 'all'">可见账户合计 · 所有金额、明细仅含授权范围</small>
                    <section v-if="book.admin && page==='成员权限'">
                        <FamilyOpening :key="settingsKey" :token="currentToken()" @refresh="refreshOpening" />
                        <div class="row"><h2>家庭成员与权限</h2><button class="link" @click="permissions()">＋ 添加成员</button></div>
                        <small>登录后的个人昵称可随时修改。真实姓名用于账务，物品和 AA 可选用昵称。朋友只参加 AA 时请发送活动链接，无需在这里添加。</small>
                        <div v-for="m in book.members" :key="m.id" class="line">
                            <div>{{ m.name }}
                                <small v-if="m.id === book.me">管理员</small>
                                <small v-else-if="m.access">{{ m.access.disabled ? '已停用' : !m.access.linked ? '未关联登录' : scopes[m.access.scope] + (m.access.readOnly && m.access.scope !== 'none' ? ' · 只读' : '') }}</small>
                            </div>
                            <button class="link" :aria-label="m.name + '的真实姓名'" @click="editRealName(m)">{{ m.realName ? '编辑真实姓名' : '补填真实姓名' }}</button>
                            <div v-if="m.id !== book.me">
                                <button v-if="!m.access?.linked && !m.access?.disabled" class="link" @click="invite(m)">邀请</button>
                                <button class="link" :aria-label="m.name + '的权限'" @click="permissions(m)">权限</button>
                            </div>
                        </div>
                    </section>
            <FamilyReports v-else-if="page === '报表'" :month="month" :book="book" :view="view" @open="e => open('流水详情','',e)" />

            <FamilySettings v-model="accountTab" v-else-if="page === '账户'" :key="settingsKey" :receipt="receipt" :month="month" :book="book" :view="view" :busy="busy" @save="save" />
                    <section v-else-if="page==='明细'" class="ledger">
                        <div class="row"><h2>{{ month ? month + ' 流水' : '家庭流水' }}</h2><small>{{ rows.length }} 笔</small></div>
                        <input v-model.trim="search" type="search" aria-label="搜索流水" placeholder="查分类、备注、账户或家人">
                        <details><summary>更多筛选</summary>
                            <label>账户归属<select v-model="filters.owner"><option value="">全部</option><option value="0">家庭共同</option><option v-for="m in book.members" :key="m.id" :value="m.id">{{ financialName(m) }}</option></select></label>
                            <label>受益人<select v-model="filters.beneficiary"><option value="">全部</option><option value="-1">家庭共同</option><option v-for="m in book.members" :key="m.id" :value="m.id">{{ financialName(m) }}</option></select></label>
                            <label>录入人<select v-model="filters.creator"><option value="">全部</option><option v-for="m in book.members" :key="m.id" :value="m.id">{{ m.name }}</option></select></label>
                            <label>往来对象<input v-model.trim="filters.contact"></label><label>事项<input v-model.trim="filters.event"></label>
                            <button class="link" @click="filters={owner:'',creator:'',beneficiary:'',contact:'',event:''};search=''">清除筛选</button>
                        </details>
                        <p v-if="!rows.length">{{ search ? '没有匹配的可见流水。' : month ? '本月没有可见流水。' : '还没有流水，期初余额不计入收支。' }}</p>
                        <div v-for="(e,i) in rows" :key="e.id || i" class="line">
                            <div class="value-row">
                                <FamilyIcon :name="e.category || types[e.kind]" :appearance="book.classes.find(c=>c.id===e.categoryId)?.appearance || book.categoryIcons?.[e.categoryId || '']" />
                                <span class="value-label"><b>{{ title(e) }}</b>{{ e.comment ? ' · ' + e.comment : '' }}</span>
                                <b :class="e.kind">{{ e.batch ? '合计' : e.details?.effect ? '' : types[e.kind] }} {{ money(total(e)) }}</b>
                            </div>
                            <div>
                                <small v-for="(p,j) in parts(e)" :key="j" class="value-row"><span class="value-label">{{ account(p.accountId) }}{{ p.toId ? ' → ' + account(p.toId) : '' }}</span><span v-if="e.batch">{{ money(p.amount) }}</span></small>
                                <small v-if="e.kind === 'expense' && e.beneficiaryId">受益人 {{ financialLabel(book.members, e.beneficiaryId) }}</small>
                                <small>{{ familyMinute(e.time).replace('T',' ') }}</small>
                                <small v-if="e.details?.contact || e.details?.event">{{ e.details.contact }} {{ e.details.event }}</small>
                                <small v-if="e.createdBy">{{ member(e.createdBy) }}录入{{ e.updatedBy !== e.createdBy ? ' · ' + member(e.updatedBy) + '修改' : '' }}</small>
                            </div>
                            <div class="right">
                                <button class="link" @click="open('流水详情','',e)">详情</button>
                                <template v-if="writable(e)">
                                    <button v-if="editable(e)" class="link" @click="open('更正流水','',e)">更正</button>
                                    <button v-if="active.length && refundable(e)" class="link" @click="open('登记退款','',e)">退款</button>
                                </template>
                            </div>
                        </div>
                    </section>
        </template>
        <small v-if="busy" role="status">正在处理…</small>

    </div>
    </div>
</template>
