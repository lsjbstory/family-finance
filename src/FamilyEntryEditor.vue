<script setup lang="ts">
import { financialName } from './lib/familyIdentity';
import FamilyIcon from './FamilyIcon.vue';
import { computed, ref } from 'vue';
import { familyMinute, type Book, type Entry } from './lib/family';
import { sum, delta, holdingTypes, invested, money } from './lib/familyLedger';

const props = defineProps<{ book: Book; entry?: Entry; refund: boolean; busy: boolean }>();
const emit = defineEmits<{ close: []; save: [action: string, body: object, date: string] }>();
const original = props.refund ? undefined : props.entry;
const parts = original?.batch ? props.book.entries.filter(e => e.batch === original.batch).reverse() : [];
const first = parts.find(e => e.kind === 'transfer') || parts[0] || original;
const extra = parts.find(e => e !== first);
const accounts = props.book.accounts.filter(a => !a.hidden || (original && [...parts,original].some(e => e.accountId === a.id || e.toId === a.id)));
const assets = computed(()=>accounts.filter(a=>a.type==='property' &&
    (!a.sold || a.sold>=occurredAt.value || first?.details?.assetId===a.id)));
const assetId = ref(first?.details?.assetId || '0');
const additional = ref(parts.filter(e=>e!==first && e!==extra).map(e=>({ id:e.id,revision:e.revision,accountId:e.accountId,amount:e.amount/100 })));
const types = { expense: '支出', income: '收入', transfer: '转账' };
const kind = ref(first?.kind || 'expense');
const mode = ref<string>(props.refund ? 'refund' : first?.details?.effect || (extra ? first?.kind === 'expense' ? 'split' : extra.kind === 'expense' ? 'repay' : 'collect' : ''));
const accountId = ref(first?.accountId || accounts.find(a => a.id === props.entry?.accountId)?.id || accounts.find(a=>a.id===props.book.defaultAccountId)?.id || accounts.find(a=>a.type!=='property')?.id || '');
const toId = ref(first?.toId || '');
const other = ref(extra?.accountId || '');
const owner = ref(first?.beneficiaryId || '0');
const contact=ref(first?.details?.contact||'');
const eventName=ref(first?.details?.event||'');
const postingDate=ref(first?.details?.postingDate||'');
const comment = ref(first?.comment || '');
const category = ref((first || props.entry)?.category || '');
const categoryId = ref((first || props.entry)?.categoryId || '');
const extraCategory = ref(extra?.category || '');
const periods = ref(first?.details?.periods || 0);
const bill = ref(first?.details?.bill || '');
const year = ref(first?.details?.year || Number(familyMinute().slice(0,4)));
const now = ref(familyMinute());
const occurredAt = ref(first ? familyMinute(first.time) : now.value);
const amount = ref(first ? (Math.abs(first.amount) + (extra?.amount || 0) + sum(additional.value,e=>cents(e.amount))) / 100 : '');
const sub = ref(extra ? extra.amount / 100 : '');
const verified = ref(first?.details?.verified == null ? '' : first.details.verified / 100);
const holdings = ref<Record<string, number>>(Object.fromEntries(Object.entries(first?.details?.holdings || {}).map(([k,v]) => [k,v / 100])));
function cents(n:string|number) { return Math.round(Number(n)*100); }
const total = computed(() => cents(amount.value));
const secondary = computed(() => cents(sub.value) + sum(additional.value,e=>cents(e.amount)));
const multi = computed(() => ['split','repay','collect','deposit'].includes(mode.value));
const valuation = computed(() => mode.value === 'value' || mode.value === 'profit');
const selected = computed(() => accounts.find(a => a.id === accountId.value));
const target = computed(()=>accounts.find(a=>a.id===(mode.value==='split'?other.value:toId.value)));
const eligible = computed(() => accounts.filter(a => mode.value === 'value' ? a.type === 'property' && !a.sold : a.type !== 'property' && (mode.value !== 'profit' || invested.includes(a.type))));
const card = computed(() => accounts.find(a => a.id === (kind.value === 'transfer' ? toId.value : accountId.value))?.type === 'credit');
const choices = computed(() => {
    const list = props.book.classes;
    return list.filter(c => c.type === (kind.value === 'income' ? 1 : kind.value === 'expense' ? 2 : 3) && !c.hidden && c.parentId !== '0' &&
        !list.find(p => p.id === c.parentId)?.hidden);
});
const suggestions = computed(() => choices.value.length ? choices.value.slice(0,5).map(c => c.name)
    : [...new Set(props.book.entries.filter(e => e.kind === kind.value && e.categoryId).map(e => e.category!))].slice(0,5));
const start = computed(() => {
    const ids = [accountId.value, kind.value === 'transfer' ? toId.value : '', mode.value === 'split' ? other.value : '', assetId.value,...additional.value.map(e=>e.accountId)];
    return familyMinute(Math.max(props.refund ? props.entry!.time : 0, ...accounts.filter(a => ids.includes(a.id)).map(a => a.start)));
});
const before = computed(() => {
    let balance = selected.value?.balance || 0;
    for (const e of props.book.entries) {
        if ((first && e.id === first.id) || familyMinute(e.time) > occurredAt.value) balance -= delta(e, accountId.value);
    }
    return balance;
});
const change = computed(() => cents(verified.value) - before.value);
const listed = computed(() => Object.values(holdings.value).reduce((s,n) => s + cents(n),0));
const invalid = computed(() => mode.value==='split' && new Set([accountId.value,other.value,...additional.value.map(e=>e.accountId)]).size !== 2+additional.value.length
    || multi.value && (secondary.value <= 0 || secondary.value >= total.value)
    || valuation.value && (!selected.value || listed.value > cents(verified.value))
    || !eligible.value.some(a => a.id === accountId.value));
const defaultCategory: Record<string,string> = { claim: '医疗报销', profit: '投资核对', value: '资产估值', repay: '偿还本金', collect: '收回垫款', deposit:'定期到期转回' };
function setMode(next: string) {
    const switchingSplit = (next==='split' || mode.value==='split');
    mode.value = next;
    assetId.value = '0';
    additional.value = [];
    if (!eligible.value.some(a => a.id === accountId.value)) accountId.value = eligible.value[0]?.id || '';
    if (!switchingSplit) {
        category.value = defaultCategory[next] || '';
        categoryId.value = '';
    }
    extraCategory.value = next === 'repay' ? '贷款利息' : next==='deposit'?'存款利息':'出差补贴';
    other.value = toId.value = bill.value = '';
    periods.value = 0;
    holdings.value = {};
}
function submit() {
    if (invalid.value) return;
    const id = categoryId.value || choices.value.find(c => c.name === category.value)?.id;
    const row = {
        ...(first ? { id: first.id, revision: first.revision } : {}),
        kind: kind.value, accountId: accountId.value, occurredAt: occurredAt.value, category: category.value, categoryId: id,
        amount: valuation.value ? change.value : total.value - (multi.value ? secondary.value : 0),
        contact:contact.value,event:eventName.value,postingDate:card.value?postingDate.value:undefined,
        tagIds:first?.tagIds,pictureIds:first?.pictures?.map(p=>p.pictureId),hideAmount:first?.hideAmount,geoLocation:first?.geoLocation,
        assetId: assetId.value, comment: comment.value, ...kind.value === 'expense' ? { beneficiaryId: owner.value } : {},
        ...kind.value === 'transfer' ? { toId: toId.value } : {}
    };
    if (multi.value) {
        const second = mode.value === 'split' ? { ...row, accountId: other.value }
            : { kind: mode.value === 'repay' ? 'expense' : 'income', accountId: mode.value === 'repay' ? accountId.value : toId.value,
                event:eventName.value,contact:contact.value,comment: comment.value, occurredAt: occurredAt.value, category: extraCategory.value };
        const removed=parts.filter(e=>e!==first && e!==extra && !additional.value.some(v=>e.id===v.id)).map(e=>({id:e.id,revision:e.revision}));
        emit('save','batch',{ removed, total: total.value, entries: [row, { ...second, pictureIds:extra?.pictures?.map(p=>p.pictureId), id: extra?.id, revision: extra?.revision, amount: cents(sub.value) },
            ...additional.value.map(e=>({...row,...e,pictureIds:parts.find(p=>p.id===e.id)?.pictures?.map(p=>p.pictureId),amount:cents(e.amount)}))] }, occurredAt.value);
        return;
    }
    const meta = valuation.value ? { verified: cents(verified.value), holdings: Object.fromEntries(Object.entries(holdings.value).filter(([,v]) => v > 0).map(([k,v]) => [k,cents(v)])) }
        : mode.value === 'refund' ? { refundOf: props.refund ? props.entry?.id : first?.refundOf }
        : mode.value === 'claim' ? { year: year.value }
        : card.value && kind.value !== 'income' ? { bill: bill.value, periods: Number(periods.value) } : {};
    emit('save', first ? 'edit' : 'entry', { ...row, effect: mode.value, ...meta }, occurredAt.value);
}
</script>

<template>
    <form class="editor" @submit.prevent="submit">
        <div class="row"><h2>{{ props.refund ? '登记退款' : '更正流水' }}</h2><button class="link" type="button" @click="emit('close')">关闭</button></div>
        <div v-if="mode !== 'refund'" class="kind" role="group" aria-label="业务类型">
            <button v-for="(text,key) in types" :key="key" type="button" :aria-pressed="kind === key" :class="{ light: kind !== key }"
                    :disabled="!!first || (key === 'transfer' && accounts.length < 2)" @click="kind = key; setMode('')">{{ text }}</button>
        </div>
        <small v-if="mode === 'refund'">原消费保留，按实际到账日期冲减支出。累计退款不能超过实付金额。</small>
        <small v-else-if="mode === 'claim'">到账当月增加资金。年度收支按费用年份计算实际承担额。</small>
        <small v-else-if="valuation">只记录已查明的金额变动。先核实所有转账和已记费用，再核对估值。这笔变动不计入日常收支。</small>
        <small v-else-if="kind === 'transfer'">本金在两个账户之间移动，不计入收支。贷款提款从贷款账户转往银行，还本方向相反。</small>
        <label v-if="!valuation">{{ multi ? '实收或实付总额（元）' : '金额（元）' }}
            <input v-model="amount" type="number" inputmode="decimal" step="0.01" min="0.01" max="9999999999999.99" required>
        </label>
        <label><FamilyIcon v-if="selected" :name="selected.name" :type="selected.type" :appearance="selected.appearance" />{{ kind === 'income' || mode === 'refund' ? '收款账户' : '付款账户' }}
            <select v-model="accountId" required @change="if (toId === accountId) toId = ''; if (other === accountId) other = ''; holdings = {}; periods = 0; bill = ''">
                <option v-for="a in eligible" :key="a.id" :value="a.id" :disabled="a.hidden && first?.accountId !== a.id">{{ a.name }}{{ a.hidden ? ' · 已停用' : '' }}</option>
            </select>
        </label>
        <small v-if="!eligible.length">请让管理员在后台添加对应类型的账户。</small>
        <label v-if="kind === 'transfer' || mode === 'split'"><FamilyIcon v-if="target" :name="target.name" :type="target.type" :appearance="target.appearance" />{{ mode === 'split' ? '第二个付款账户' : '收款账户' }}
            <select :value="mode === 'split' ? other : toId" required @change="mode === 'split' ? other = ($event.target as HTMLSelectElement).value : toId = ($event.target as HTMLSelectElement).value">
                <option disabled value="">请选择</option>
                <option v-for="a in eligible" :key="a.id" :value="a.id" :disabled="a.id === accountId || (a.hidden && a.id !== (mode==='split' ? extra?.accountId : first?.toId))">{{ a.name }}{{ a.hidden ? ' · 已停用' : '' }}</option>
            </select>
        </label>
        <template v-if="multi">
            <label>{{ mode === 'split' ? '第二个账户支付' : mode === 'repay' || mode === 'deposit' ? '其中利息' : '其中补贴' }}（元）<input v-model="sub" type="number" min="0.01" :max="(total-1)/100" step="0.01" required></label>
            <template v-if="mode==='split'">
                <div v-for="(r,i) in additional" :key="i" class="fields">
                    <label>付款账户 {{ i+3 }}<select v-model="r.accountId" required><option value="" disabled>请选择</option>
                        <option v-for="a in eligible" :key="a.id" :value="a.id" :disabled="a.id===accountId || a.id===other || additional.some(v=>v!==r && v.accountId===a.id)">{{ a.name }}</option>
                    </select></label>
                    <label>付款金额 {{ i+3 }}<input v-model="r.amount" type="number" min="0.01" step="0.01" required></label>
                    <button v-if="!r.id || book.admin" class="link" type="button" @click="additional.splice(i,1)">移除</button>
                </div>
                <button v-if="additional.length+2<Math.min(eligible.length,8)" type="button" class="link" @click="additional.push({id:undefined,revision:undefined,accountId:'',amount:0})">＋ 增加付款账户</button>
            </template>
            <small>其余{{ mode === 'split' ? '由首个账户支付' : mode === 'repay' ? '归还本金' : mode==='deposit'?'转回本金':'收回垫款' }} {{ money(total-secondary) }} 元</small>
            <label v-if="mode !== 'split'">利息或补贴分类<input v-model.trim="extraCategory" maxlength="64" required></label>
        </template>
        <label>发生时间（上海时间）<input v-model="occurredAt" type="datetime-local" :min="start" :max="now" required @focus="now = familyMinute()"></label>
        <small class="start-hint">最早可记到 {{ start.replace('T', ' ') }}</small>
        <template v-if="valuation">
            <label>核对后总资产（元）<input v-model="verified" type="number" min="0" step="0.01" required></label>
            <small>当时账面 {{ money(before) }} 元 · 待确认变动 {{ money(change) }} 元</small>
            <template v-if="selected?.type === 'securities'">
                <label v-for="key in holdingTypes" :key="key">{{ key }}（元）<input v-model="holdings[key]" type="number" min="0" step="0.01" placeholder="未核对可留空"></label>
                <small>{{ listed > cents(verified) ? '构成超过了总资产，请核对。' : '待分类 ' + money(cents(verified)-listed) + ' 元。融资负债另设账户。' }}</small>
            </template>
            <label><input type="checkbox" required> 我已核对资金进出，确认上述变动</label>
        </template>
        <label v-if="mode === 'claim'">费用所属年份<input v-model="year" type="number" min="1970" :max="occurredAt.slice(0,4)" required></label>
        <template v-if="card && !mode && kind !== 'income'">
            <label v-if="kind === 'expense'">分期期数（不分期填 0）<input v-model="periods" type="number" min="0" max="600" step="1" required></label>
            <small v-if="periods === 1">分期至少两期，普通消费请填 0。</small>
            <label>{{ kind === 'expense' ? '首期账单月（默认按账单日）' : '已确认归还的账单月（未核对可留空）' }}<input v-model="bill" type="month"></label>
        </template>
        <template v-if="mode !== 'refund'">
            <label><FamilyIcon :name="category" :appearance="choices.find(c=>categoryId ? c.id===categoryId : c.name===category)?.appearance || book.categoryIcons?.[categoryId]" />分类<input v-model.trim="category" placeholder="选择常用分类或输入名称" maxlength="64" required @input="categoryId = ''"></label>
            <div class="choices">
                <button v-for="text in suggestions" :key="text" type="button" class="light" @click="category = text; categoryId = ''"><FamilyIcon :name="text" :appearance="choices.find(c=>c.name===text)?.appearance || book.categoryIcons?.[book.entries.find(e=>e.category===text)?.categoryId || '']" />{{ text }}</button>
            </div>
            <select v-if="choices.length" aria-label="所有分类" :value="categoryId" @change="categoryId = ($event.target as HTMLSelectElement).value; category = choices.find(c => c.id === categoryId)?.name || ''">
                <option value="">按一级分类查找</option>
                <option v-for="c in choices" :key="c.id" :value="c.id">{{ book.classes.find(p => p.id === c.parentId)?.name }} / {{ c.name }}</option>
            </select>
        </template>
        <label v-if="kind === 'expense' && mode !== 'refund'">受益人
            <select v-model="owner"><option value="0">未分配</option><option value="-1">家庭共同</option><option v-for="m in book.members" :key="m.id" :value="m.id">{{ financialName(m) }}</option></select>
        </label>
        <label v-if="assets.length && kind!=='transfer' && (!mode || mode==='split')">关联实物资产
            <select v-model="assetId"><option value="0">不关联</option><option v-for="a in assets" :key="a.id" :value="a.id">{{ a.name }}{{ a.sold?' · 已处置':'' }}</option></select>
        </label>
        <details v-if="!valuation" :open="!!contact || !!eventName || !!postingDate">
            <summary>往来对象、事项与入账日期</summary>
            <label>往来对象<input v-model.trim="contact" maxlength="64" placeholder="如亲友、单位"></label>
            <label>事项<input v-model.trim="eventName" maxlength="64" placeholder="同一次垫付和收回使用同一名称"></label>
            <label v-if="card">银行入账日<input v-model="postingDate" type="date" :max="now.slice(0,10)"></label>
        </details>
        <label>备注<input v-model.trim="comment" maxlength="255" placeholder="选填"></label>
        <button :disabled="busy || invalid || periods === 1">保存</button>
    </form>
</template>
