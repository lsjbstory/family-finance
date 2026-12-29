<script setup lang="ts">
import { computed, ref } from 'vue';
import { familyMinute, type Book, type FamilyAccount } from './lib/family';
import { balanceAt } from './lib/familyInvestment';
import { day, holdingTypes, money, ratio, sum } from './lib/familyLedger';
import FamilyPositions from './FamilyPositions.vue';

const props=defineProps<{receipt?:string;book:Book;account:FamilyAccount;month:string;busy:boolean}>();
const emit=defineEmits<{save:[action:string,body:object]}>();
const account=props.account;
const checks=props.book.entries.filter(e=>e.accountId===account.id && e.details?.effect==='profit');
const previous=checks.find(e=>e.details?.broker);
const margins=props.book.accounts.filter(a=>!a.hidden && a.type==='margin');
const marginId=ref(previous?.details?.broker?.marginId || '0');
const margin=computed(()=>margins.find(m=>m.id===marginId.value));
const canWrite=!account.hidden && !props.book.readOnly;
const now=familyMinute();
const at=ref(now);
const assets=ref<number|string>('');
const debt=ref<number|string>('');
const net=ref<number|string>('');
const holdings=ref<Record<string,number|string>>({});
const fields={market:'持仓市值',available:'可用',withdrawable:'可取资金',collateral:'可用保证金',coverage:'维持担保比例'};
const memo=ref<Record<string,number|string>>({});
const amount=(n:number|string|undefined)=>Math.round(Number(n || 0)*100);
const expected=computed(()=>balanceAt(props.book,account,at.value));
const expectedDebt=computed(()=>margin.value ? -balanceAt(props.book,margin.value,at.value):0);
const reportedDebt=computed(()=>margin.value ? amount(debt.value):0);
const ready=computed(()=>assets.value!=='' && (!margin.value || debt.value!==''));
const difference=computed(()=>amount(assets.value)-reportedDebt.value-expected.value+expectedDebt.value);
const listed=computed(()=>sum(Object.values(holdings.value),amount));
const problem=computed(()=>{
    if(!ready.value) return '只知道净资产时，可先对照账面净额。总资产或负债待补，暂不入账。';
    if(net.value!=='' && amount(net.value)!==amount(assets.value)-reportedDebt.value) return '净资产不一致，请先核对总资产和负债。';
    if(listed.value>amount(assets.value)) return '各类资产之和超过总资产。';
    const market=memo.value['market'];
    if(market!==undefined && market!=='' && (amount(market)+amount(holdings.value['证券现金'])>amount(assets.value)
        || amount(market)<amount(holdings.value['股票'])+amount(holdings.value['ETF']))) return '持仓市值与现金、股票或 ETF 金额不符。';
    return '';
});
function filled(values:Record<string,number|string>){
    return Object.fromEntries(Object.entries(values).filter(([,v])=>v!=='').map(([k,v])=>[k,amount(v)]));
}
function save(){
    if(problem.value || net.value==='')return;
    emit('save','broker',{accountId:account.id,occurredAt:at.value,assets:amount(assets.value),expected:expected.value,expectedDebt:expectedDebt.value,
        holdings:filled(holdings.value),broker:{...filled(memo.value),marginId:marginId.value,debt:reportedDebt.value,net:amount(net.value)}});
}
</script>

<template>
    <section :id="'investment-'+account.id" class="investment">
        <p v-if="receipt" class="receipt" role="note">{{ receipt }}</p>
        <div class="row"><h2 class="value-label">{{ account.name }} · 证券对账</h2><small>当前资产 {{ money(account.balance) }} 元</small></div>
        <small>最近核对 {{ checks[0] ? day(checks[0]) : '暂无' }} · 资产和负债分别入账，账户内买卖不计家庭收支。</small>
        <details v-if="canWrite && book.scope==='all'">
            <summary>核对证券资产与负债</summary>
            <form @submit.prevent="save">
                <div class="fields">
                    <label>对账时间（上海时间）<input v-model="at" type="datetime-local" :min="familyMinute(Math.max(account.start,margin?.start || 0))" :max="now" required></label>
                    <label>对应融资账户<select v-model="marginId" @change="debt=''"><option value="0">普通账户，无融资负债</option>
                        <option v-for="m in margins" :key="m.id" :value="m.id">{{ m.name }}</option>
                    </select></label>
                </div>
                <small>信用账户请先选对应的证券融资账户。只录这一个证券账户的数据，勿把券商合并总览重复填入。</small>
                <div class="fields">
                    <label>券商总资产（元）<input v-model="assets" type="number" inputmode="decimal" min="0" step="0.01" required></label>
                    <label v-if="margin">券商总负债（元）<input v-model="debt" type="number" inputmode="decimal" min="0" step="0.01" required></label>
                    <label>券商净资产（元）<input v-model="net" type="number" step="0.01" required></label>
                </div>
                <small>当时账面资产 {{ money(expected) }} − 负债 {{ money(expectedDebt) }} ＝ 净额 {{ money(expected-expectedDebt) }} 元</small>
                <b v-if="ready">计算净资产 {{ money(amount(assets)-reportedDebt) }} 元 · 本次损益 {{ money(difference) }} 元</b>
                <b v-else-if="net!==''">与账面净额相差 {{ money(amount(net)-expected+expectedDebt) }} 元</b>
                <details>
                    <summary>证券现金与持仓构成</summary>
                    <div class="fields">
                        <label v-for="s in holdingTypes" :key="s">{{ s }}（元）<input v-model="holdings[s]" type="number" min="0" step="0.01" placeholder="未知留空"></label>
                    </div>
                    <small v-if="ready">已列 {{ money(listed) }} 元 · 待分类 {{ money(amount(assets)-listed) }} 元。未分类金额不推算为证券现金。</small>
                </details>
                <details>
                    <summary>券商参考字段</summary>
                    <small>仅供核对，不加入资产或家庭可用现金。持仓市值已包含在总资产中。</small>
                    <div class="fields"><label v-for="(s,k) in fields" :key="k">{{ s }}（{{ k==='coverage'?'%':'元' }}）<input v-model="memo[k]" type="number" :min="k==='collateral'?undefined:0" step="0.01"></label></div>
                </details>
                <small v-if="problem" class="warning">{{ problem }}</small>
                <label><input type="checkbox" required> 已核对转账、融资、在途款和已记费用，仅将尚未入账的差额计入投资损益</label>
                <button :disabled="busy || !!problem || net===''">确认证券对账</button>
            </form>
        </details>
        <details v-if="checks.length">
            <summary>历次核对与构成（{{ checks.length }}）</summary>
            <div v-for="(e,i) in checks" :key="i" class="line">
                <div>
                    <div class="value-row"><span class="value-label">{{ familyMinute(e.time).replace('T',' ') }}</span><b>损益 {{ money(e.batch ? sum(book.entries,r=>r.batch===e.batch?r.amount:0):e.amount) }}</b></div>
                    <small>总资产 {{ money(e.details!.verified!) }}</small>
                    <template v-if="e.details?.broker">
                        <small>{{ book.accounts.find(m=>m.id===e.details?.broker?.marginId)?.name || '无融资' }} · 总负债 {{ money(e.details.broker.debt) }} · 净资产 {{ money(e.details.broker.net) }}</small>
                        <template v-for="(s,k) in fields" :key="k"><small v-if="e.details.broker[k]!=null" class="value-row"><span class="value-label">{{ s }}</span><span>{{ money(e.details.broker[k]!) }}{{ k==='coverage'?'%':' 元' }}</span></small></template>
                    </template>
                    <small v-for="(v,k) in e.details?.holdings" :key="k" class="value-row"><span class="value-label">{{ k }}</span><span>{{ money(v) }} · {{ ratio(v,e.details!.verified!) }}</span></small>
                    <small>待分类 {{ money(e.details!.verified!-sum(Object.values(e.details?.holdings || {}),v=>v)) }} 元</small>
                    <details v-if="book.admin && i===0 && e.details?.broker">
                        <summary>撤销最近证券对账</summary><small>同时撤回这次核对的资产与负债变动，保留成交明细。</small>
                        <button :disabled="busy" @click="emit('save','broker',{accountId:account.id,undoId:e.batch})">确认整笔撤销</button>
                    </details>
                </div>
            </div>
        </details>
        <FamilyPositions :account="account" :admin="book.admin" :writable="canWrite" :busy="busy" :month="month" @save="body=>emit('save','trades',body)" />
    </section>
</template>
