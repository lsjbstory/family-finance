<script setup lang="ts">
import {computed,ref,watch} from 'vue';
import {family,familyMinute,type Book} from './lib/family';
import {day,money,sum} from './lib/familyLedger';
import {ownDues,type Participation,type Settlement} from './lib/familyTools';

const props=defineProps<{token:string;book:Book;trip?:Participation}>();
const emit=defineEmits<{back:[];saved:[]}>();
const error=ref(''),busy=ref(false);
const accounts=(...kinds:string[])=>props.book.accounts.filter(a=>!a.hidden&&kinds.includes(a.type));
const banks=accounts('bank','cash','credit','wallet');
const receivable=accounts('receivable'),payable=accounts('payable');
const ar=ref(receivable.length===1?receivable[0]!.id:''),ap=ref(payable.length===1?payable[0]!.id:'');
const own=props.trip;
const dues=own?ownDues(own):[];
const owes=dues.some(l=>!l.receive);
const parts=own?.activity.charges??[];
const share=sum(parts,c=>c.shares[own!.party]!);
const payments=ref(parts.filter(c=>c.paidBy===own!.party).map(c=>({name:c.name,amount:c.amount,date:c.date,entry:'',bank:''})));
const records=computed(()=>props.book.settlements?.filter(r=>!own||r.source===own.activity.id)??[]);
const settling=ref<{record:Settlement;i:number}>();
const line=computed(()=>settling.value?.record.lines[settling.value.i]);
const date=ref(familyMinute().slice(0,10)),payment=ref(0),bank=ref(''),link=ref('');
watch([date,payment,bank],()=>link.value='');
watch(ar,()=>payments.value.forEach(p=>p.entry=''));
const available=props.book.entries.filter(e=>e.id&&!e.batch&&!e.refundOf&&!e.details?.operation);
const accountName=(id:string)=>banks.find(a=>a.id===id)?.name;
function matches(p:typeof payments.value[number]){
    return available.filter(e=>accountName(e.accountId)&&day(e)===p.date&&e.amount===p.amount&&
        (e.kind==='expense'||(e.kind==='transfer'&&e.toId===ar.value))&&
        !payments.value.some(other=>other!==p&&other.entry===e.id));
}
const links=computed(()=>available.filter(e=>{
    const r=settling.value?.record;
    return r&&e.kind==='transfer'&&day(e)===date.value&&e.amount===payment.value&&
        (line.value?.receive?e.accountId===r.receivable&&e.toId===bank.value:e.accountId===bank.value&&e.toId===r.payable);
}));
async function save(){
    if(busy.value)return;
    busy.value=true;error.value='';
    try{
        const paymentInfo=(id:string,account:string)=>{
            const e=available.find(e=>e.id===id);
            return {entry:e?.id||'0',revision:e?.revision||0,bank:account||e?.accountId};
        };
        const s=settling.value;
        const body=s?{id:s.record.id,index:s.i,revision:s.record.revision,paid:payment.value,date:date.value,payments:[paymentInfo(link.value,bank.value)]}:
            {activity:own!.activity.id,revision:own!.activity.revision,receivable:ar.value,payable:owes?ap.value:'0',
            payments:payments.value.map(p=>paymentInfo(p.entry,p.entry==='new'?p.bank:''))};
        await family(props.token,'split_book',body);
        emit('saved');
    }catch(e){error.value=(e as Error).message}
    finally{busy.value=false}
}
</script>
<template>
    <div class="row"><button class="link" :disabled="busy" @click="settling?settling=undefined:emit('back')">‹ 返回</button>
        <h2>{{ line?(line.receive?'登记收到的钱':'登记已转出的钱'):records.length||!own?'我家的收付款':'记入我家账本' }}</h2><span/></div>
    <p v-if="error" role="alert">{{ error }}</p>
    <form v-if="line" @submit.prevent="save">
        <h3>{{ line.receive?line.contact+' 还要给我家':'我家还要给 '+line.contact }} ¥{{ money(line.amount-line.settled) }}</h3>
        <label>实际日期<input type="date" required v-model="date" :max="familyMinute().slice(0,10)"></label>
        <label>实际金额（元）<input type="number" required step="0.01" min="0.01" :max="(line.amount-line.settled)/100" :value="payment/100" @input="payment=Math.round(+($event.target as HTMLInputElement).value*100)"></label>
        <label>{{ line.receive?'钱收到了哪里？':'从哪里转出？' }}<select v-model="bank" required><option value="">请选择账户</option><option v-for="a in banks" :key="a.id" :value="a.id">{{ a.name }}</option></select></label>
        <label>家庭账本里有这笔转账吗？<select v-model="link" required><option value="">请选择</option><option value="new">还没记，新增一笔转账</option>
            <option v-for="e in links" :key="e.id" :value="e.id">已记过 · {{ e.category }} {{ e.comment }}</option></select></label>
        <small>只登记已经发生的转账，不会发起真实付款，也不会再计一次消费。</small>
        <button :disabled="busy">确认登记</button>
    </form>
    <template v-else-if="records.length||!own">
        <p v-if="!records.length">还没有入账的活动。</p>
        <div v-for="r in records" :key="r.id">
            <h3 class="value-row"><span class="value-label">{{ r.name }}</span><span>我家花了 ¥{{ money(r.share) }}</span></h3>
            <small v-if="!r.lines?.length">无需转账</small>
            <div v-for="(l,i) in r.lines" :key="i" class="line">
                <span class="value-label">{{ l.receive?l.contact+' → 我家':'我家 → '+l.contact }}</span><span>¥{{ money(l.amount) }}</span>
                <small>{{ l.settled===l.amount?'已结清':'还差 ¥'+money(l.amount-l.settled) }}</small>
                <button v-if="l.amount>l.settled" class="light" @click="settling={record:r,i};payment=l.amount-l.settled;link=bank=error='';date=familyMinute().slice(0,10)">{{ l.receive?'已收到':'已转出' }}</button>
            </div>
        </div>
    </template>
    <form v-else @submit.prevent="save">
        <div class="toolhero"><small>{{ own.activity.name }} · 我家实际消费</small><b>¥{{ money(share) }}</b>
            <p>我家已付 ¥{{ money(sum(payments,p=>p.amount)) }}</p>
            <p v-for="(l,i) in dues" :key="i" class="value-row"><span class="value-label">{{ l.receive?l.contact+' 还要给我家':'我家还要给 '+l.contact }}</span><span>¥{{ money(l.amount) }}</span></p>
            <p v-if="!dues.length">无需再转账</p>
        </div>
        <h3>往来款放在哪里？</h3>
        <small>系统通过以下账户核算垫款和分摊。请在账户管理中补齐缺少的账户。</small>
        <label>垫付款和待收款<select v-model="ar" required><option value="">选择应收款账户</option><option v-for="a in receivable" :key="a.id" :value="a.id">{{ a.name }}</option></select></label>
        <label v-if="owes">我家还没付的钱<select v-model="ap" required><option value="">选择应付款账户</option><option v-for="a in payable" :key="a.id" :value="a.id">{{ a.name }}</option></select></label>
        <h3 v-if="payments.length">这些付款在家里记过吗？</h3>
        <div v-for="(p,i) in payments" :key="i">
            <label><span class="value-row"><span class="value-label">{{ p.date }} · {{ p.name }}</span><span>¥{{ money(p.amount) }}</span></span>
                <select v-model="p.entry" required><option value="">请选择，避免重复记账</option>
                    <option v-for="e in matches(p)" :key="e.id" :value="e.id">已记过 · {{ accountName(e.accountId) }} {{ e.category }} {{ e.comment }}</option>
                    <option value="new">还没记，登记这次付款</option>
                </select></label>
            <label v-if="p.entry==='new'">当时用哪个账户付的？<select v-model="p.bank" required><option value="">请选择</option><option v-for="a in banks" :key="a.id" :value="a.id">{{ a.name }}</option></select></label>
            <small v-else-if="p.entry">如原来记的是支出，会改为垫款转账，只把我家分摊的部分记为消费。</small>
            <small v-else>仅列出同一天、同金额且可关联的记录。已记过但找不到时请先核对账本。</small>
        </div>
        <small>入账不会自动转钱。实际收到或付出后，再到「我家的收付款」登记。</small>
        <button :disabled="busy">确认记入我家账本</button>
    </form>
</template>