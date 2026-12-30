<script setup lang="ts">
import { financialName } from './lib/familyIdentity';
import { computed, ref } from 'vue';
import { familyMinute, type FamilyAccount, type Book } from './lib/family';
import { assetResult, cashTypes, day, delta, label, money, ratio, sum } from './lib/familyLedger';

const props = defineProps<{ book: Book; asset?: FamilyAccount; busy: boolean }>();
const emit = defineEmits<{ save: [action: string, body: object] }>();
const action = ref('');
const now = familyMinute();
const at = ref(now);
const ownerId = ref('0');
const name = ref('');
const bankId = ref('0');
const loanId = ref('0');
const price = ref<number|string>('');
const principal = ref(0);
const other=ref<{accountId:string;amount:number}[]>([]);
const fees = ref<{name:string;amount:number|string}[]>([]);
const method = ref('出售');
const year = ref('');
const a = props.asset;
const p = a?.asset;
const accounts = props.book.accounts.filter(v=>!v.hidden);
const selected = computed(()=>accounts.find(v=>v.id===loanId.value));
const history = props.book.entries.filter(e=>a && (e.accountId===a.id || e.details?.assetId===a.id));
const opening = a ? a.balance-sum(history,e=>delta(e,a.id)) : 0;
const last = history.find(e=>e.details?.effect==='value' && !e.details.operation);
const years = a ? Array.from({length:Number((a.sold || now).slice(0,4))-Number(familyMinute(a.start).slice(0,4))+1},(_,i)=>Number(familyMinute(a.start).slice(0,4))+i) : [];
function afterRepayment(entry:Book['entries'][number]) {
    const loan=result.value?.loan;
    if(!loan)return 0;
    return sum(loan.rows.slice(0,loan.rows.indexOf(entry)),e=>delta(e,loan.id))-loan.end;
}
const result = computed(()=>a && props.book.scope==='all' ? assetResult(props.book,a,year.value) : undefined);
const cents = (v: number|string)=>Math.round(Number(v)*100);
const fee = computed(()=>sum(fees.value,f=>cents(f.amount)));
const extra=computed(()=>sum(other.value,l=>cents(l.amount)));
const net = computed(()=>cents(price.value)-cents(principal.value)-extra.value+(action.value==='buy'?fee.value:-fee.value));
function start(next:string) {
    action.value=next;
    price.value=next==='profile' && p?.price ? p.price/100 : '';
    principal.value=0;
    loanId.value=p?.loanId || '0';
    bankId.value=accounts.find(v=>cashTypes.includes(v.type))?.id || '0';
    other.value=[];
    fees.value=[];
    method.value='出售';
}
function save() {
    emit('save','asset',{action:action.value,id:a?.id || '0',expected:a?.balance || 0,revision:p?.revision || 0,
        name:name.value,ownerId:ownerId.value,occurredAt:at.value,loanId:loanId.value,bankId:bankId.value,
        other:other.value.map(l=>({...l,amount:cents(l.amount)})),method:method.value,price:cents(price.value),principal:cents(principal.value),fees:fees.value.map(f=>({...f,amount:cents(f.amount)}))});
}
</script>

<template>
    <section class="property">
        <div class="row">
            <h2>{{ a ? a.name+' · '+(a.sold ? '已处置' : '持有中') : '大额实物资产' }}</h2>
            <div v-if="book.admin && !a?.hidden && !action" class="choices">
                <button v-if="!a" class="link" @click="start('buy')">＋ 登记新购</button>
                <button v-else-if="a.sold" class="link" @click="start('undo')">撤销处置</button>
                <template v-else>
                    <button v-if="!p?.bought" class="link" @click="start('profile')">补充成交价与贷款</button>
                    <button class="link" @click="start('sell')">登记处置</button>
                </template>
            </div>
        </div>
        <small v-if="!a">已有资产可通过“添加账户”填写期初估值。新购时先建好付款账户，贷款直付请先建余额为零的贷款账户。</small>
        <form v-if="action" @submit.prevent="save">
            <template v-if="action==='undo'">撤销将还原处置前的估值、收款和代还本金。请先核对相关账户。</template>
            <template v-else>
                <div v-if="action==='buy'" class="fields">
                    <label>资产名称<input v-model.trim="name" required maxlength="32" placeholder="例如家庭用车"></label>
                    <label>归属<select v-model="ownerId"><option value="0">家庭共同</option><option v-for="m in book.members" :key="m.id" :value="m.id">{{ financialName(m) }}</option></select></label>
                </div>
                <label v-if="action==='sell'">处置方式<select v-model="method" @change="method==='赠与' && (price=0)"><option v-for="s in ['出售','赠与','报废','其他处置']" :key="s">{{ s }}</option></select></label>
                <div class="fields">
                    <label v-if="action!=='profile'">发生时间（上海时间）<input v-model="at" type="datetime-local" :max="now" :min="p?.bought || (a && familyMinute(a.start))" required></label>
                    <label>{{ action==='sell' ? '实际价款' : '资产本身成交价' }}（元）<input v-model="price" type="number" :readonly="method==='赠与'" :min="action==='buy'?0.01:0" step="0.01" :required="action!=='profile'" placeholder="未知留空"></label>
                    <label v-if="action!=='sell'">关联贷款<select v-model="loanId" @change="principal=0"><option value="0">无</option><option v-for="v in accounts.filter(v=>v.type==='loan')" :key="v.id" :value="v.id">{{ v.name }}</option></select></label>
                    <label v-if="selected && action!=='profile'">{{ action==='buy'?'贷款直接支付':'从价款代还本金' }}（元）<input v-model="principal" type="number" min="0" :max="action==='buy'?price:Math.max(0,-selected.balance/100)" step="0.01" required></label>
                </div>
                <template v-if="action!=='profile'">
                    <div v-for="(f,i) in fees" :key="i" class="fields">
                        <label>费用项目<input v-model.trim="f.name" maxlength="64" required></label>
                        <label>费用（元）<input v-model="f.amount" type="number" min="0.01" step="0.01" required></label>
                        <button type="button" class="link" @click="fees.splice(i,1)">移除</button>
                    </div>
                    <button v-if="fees.length<30" type="button" class="link" @click="fees.push({name:'',amount:''})">＋ 添加费用</button>
                    <div class="fields" v-for="(l,i) in other" :key="i">
                        <label>额外结算账户<select v-model="l.accountId" required>
                            <option v-for="v in accounts.filter(v=>v.id!==bankId && v.id!==loanId && (cashTypes.includes(v.type)||(action==='buy'?v.type==='loan':v.type==='receivable'||p?.additionalLoans?.includes(v.id))))" :key="v.id" :value="v.id">{{ v.name }}</option>
                        </select></label>
                        <label>金额（元）<input type="number" min="0.01" step="0.01" v-model="l.amount" required></label>
                        <button class="link" type="button" @click="other.splice(i,1)">移除</button>
                    </div>
                    <button type="button" class="link" @click="other.push({accountId:'',amount:0})">＋ {{ action==='buy'?'其他付款账户或贷款':'另一笔收款、待收款或还贷' }}</button>
                    <small v-if="action==='sell'">尚未到账的部分选择应收账户，实际收到时再转到银行。</small>
                    <label v-if="net!==0">结算账户<select v-model="bankId" required><option disabled value="0">请先添加活期、钱包或现金账户</option><option v-for="v in accounts.filter(v=>cashTypes.includes(v.type))" :key="v.id" :value="v.id">{{ v.name }}</option></select></label>
                    <b v-if="action==='buy'">总花费 {{ money(cents(price)+fee) }} · 主账户支付 {{ money(net) }} 元</b>
                    <b v-else>处置净价款 {{ money(cents(price)-fee) }} · {{ net<0?'主账户需补付':'主账户到账' }} {{ money(Math.abs(net)) }} 元</b>
                    <small>{{ action==='buy' ? '购置费用计入当期支出。请核对后提交，购置记录不能单独更改。' : '已扣除处置费和代还本金。剩余贷款继续列为负债。' }}</small>
                </template>
                <small v-else>未知的成交价留空，保持原期初估值不变。</small>
            </template>
            <div class="choices"><button :disabled="busy || (['buy','sell'].includes(action) && !!net && bankId==='0')">{{ action==='undo'?'确认撤销处置':'确认保存档案' }}</button><button type="button" class="light" @click="action=''">取消</button></div>
        </form>
        <template v-if="a">
            <small v-if="!result">仅显示已授权的资产记录，无法核算完整持有成本。</small>
            <template v-else>
                <small>购置总花费 {{ a.cost ? money(a.cost) : '未知' }} · {{ p?.price ? '成交价 '+money(p.price) : '买入价未知' }}</small>
                <small v-if="p?.bought">{{ p.bought.slice(0,10) }} 购入 · 自付 {{ money(a.cost-p.borrowed) }} · 原贷款 {{ money(p.borrowed) }}</small>
                <small v-if="p?.sold">{{ p.sold.slice(0,10) }} {{ p.method }} · 价款 {{ money(p.proceeds) }} · 费用 {{ money(p.fee) }} · 代还 {{ money(p.repaid) }} · 结算 {{ money(p.proceeds-p.fee-p.repaid) }}</small>
                <small v-else>当前估值 {{ money(a.balance) }} · {{ last ? day(last) : familyMinute(a.start).slice(0,10) }}<template v-if="p?.price"> · 累计升贬值 {{ money(a.balance-p.price) }}（{{ ratio(a.balance-p.price,p.price) }}）</template></small>
                <label>成本与收益<select v-model="year"><option value="">{{ p?.bought?'整个持有期间':'自启用以来' }}</option><option v-for="y in years" :key="y" :value="String(y)">{{ y }} 年</option></select></label>
                <div class="metrics">
                    <div>持有费用<b>{{ money(result.expense) }}</b></div><div>关联收入<b>{{ money(result.income) }}</b></div>
                    <div>{{ result.cost<0?'净收益':'净成本' }}<b>{{ money(Math.abs(result.cost)) }}</b></div>
                </div>
                <small v-if="!result.sold">估值日期 {{ result.valuationDate }}</small>
                <small>起算 {{ money(result.basis) }} ＋ 费用 − 收入 − {{ result.sold?'处置净价款':'期末估值' }} {{ money(result.residual) }} 元。还本不计入费用。</small>
                <small v-if="result.loan">{{ result.loan.name }} · 期末剩余本金 {{ money(-result.loan.end) }}<template v-if="!result.sold"> · 扣贷后净值 {{ money(result.value+result.loan.end) }}</template></small>
                <details><summary>收支与还款明细</summary>
                    <div v-for="e in [...result.related,...result.repayments].sort((l,r)=>r.time-l.time)" :key="e.id" class="line"><span class="value-label">{{ day(e) }} · {{ label(e) }}</span><b>{{ money(e.amount) }}</b><small v-if="e.kind==='transfer'">还后剩余本金 {{ money(afterRepayment(e)) }} 元</small></div>
                </details>
            </template>
            <details><summary>购置、历次估值与处置</summary>
                <div v-if="!p?.bought" class="line"><span class="value-label">期初估值 {{ familyMinute(a.start).slice(0,10) }}</span><b>{{ money(opening) }}</b></div>
                <div v-for="(f,i) in p?.fees" :key="i" class="line"><span class="value-label">处置费用 · {{ f.name }}</span><b>{{ money(f.amount) }}</b></div>
                <div v-for="e in history.filter(e=>e.details?.operation || e.details?.effect==='value')" :key="e.id" class="line"><span class="value-label">{{ day(e) }} · {{ label(e) }}</span><b>{{ money(e.details?.verified ?? e.amount) }}</b></div>
            </details>
        </template>
    </section>
</template>
