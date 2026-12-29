<script setup lang="ts">
import { computed, nextTick, ref } from 'vue';
import { familyMinute, type Book, type FamilyAccount, type Installment } from './lib/family';
import { day, distribute, money, shiftMonth, statements, sum } from './lib/familyLedger';

const props = defineProps<{ book: Book; card: FamilyAccount; busy: boolean }>();
const emit = defineEmits<{ save: [action: string, body: object] }>();
const bills = computed(()=>statements(props.book,props.card));
const writable = computed(()=>!props.card.hidden && !props.book.readOnly && props.book.scope==='all');
const current = familyMinute().slice(0,10);
const projected = (month: string) => current < month+'-'+String(Math.min(props.card.billDay,new Date(Date.UTC(Number(month.slice(0,4)),Number(month.slice(-2)),0)).getUTCDate())).padStart(2,'0');
const source = ref('');
const nextBill = computed(()=>bills.value.months.find(m=>projected(m.month))?.month);
const convertible = (m:typeof bills.value.months[number])=>Math.min(m.normal,m.due-m.paid);
function showPlan(key:string) {
    const plan=document.getElementById('plan-'+props.card.id+'-'+key) as HTMLDetailsElement;
    plan.open=true;
    plan.scrollIntoView({block:'center'});
}
const principal = ref(0);
const count = ref(2);
const first = ref('');
const fee = ref<number | string>('');
const feeDate = ref(current);
const convert = computed(()=>source.value.includes('-'));
const lines = ref<{month:string;principal:number;fee:number|string;paid:number}[]>([]);
const cents = (v: number | string) => Math.round(Number(v)*100);
const allocated = computed(()=>sum(lines.value,l=>cents(l.principal)));
function fill(rows: Installment[]) {
    lines.value=rows.map(l=>({ month:l.month, principal:l.principal/100, paid:l.paid/100, fee:l.fee==null?'':l.fee/100 }));
}
function edit(id:string, amount:number, rows?:Installment[]) {
    source.value=id;
    principal.value=amount/100;
    count.value=rows?.length || 2;
    first.value=rows?.[0]?.month || shiftMonth(id,1);
    fee.value='';
    fill(rows || distribute(first.value,count.value,amount));
    nextTick(()=>document.querySelector('.plan')?.scrollIntoView({block:'start'}));
}
function generate(){
    if (!first.value || count.value<1 || count.value>600 || !Number.isInteger(count.value)) return;
    fill(distribute(first.value,count.value,cents(principal.value),fee.value===''?null:cents(fee.value)));
}
function save(clear = false) {
    emit('save','schedule',{ accountId:props.card.id,source:source.value, revision:props.card.scheduleVersion || 0,
        lines:clear ? [] : lines.value.map(l=>({month:l.month,principal:cents(l.principal),fee:l.fee===''?null:cents(l.fee),paid:cents(l.paid)})) });
}
function postFee(id:string,line:Installment) {
    emit('save','entry',{kind:'expense',category:'分期费用',accountId:props.card.id,feeFor:id+'/'+line.month,bill:line.month,amount:line.fee,occurredAt:feeDate.value+'T00:00'});
}
</script>

<template>
    <section class="card-bills">
        <h2>{{ card.name }} · 账单和分期</h2>
        <small>全部期间 · 每月 {{ card.billDay }} 日出账 · 当前欠款 {{ money(Math.max(0,-card.balance)) }} 元</small>
        <small>账单按归期列示。未确认的费用和还款分配待核对。未来计划不计入消费。</small>
        <p v-if="bills.pending.length">待核对收款 {{ money(sum(bills.pending,e=>e.amount)) }} 元</p>
        <form v-if="source" class="plan" @submit.prevent="save()">
            <div class="row"><h3>{{ convert ? source+' 账单转分期' : '核对逐期计划' }}</h3><button type="button" class="link" @click="source=''">取消</button></div>
            <div class="fields">
                <label>本金（元）<input v-model="principal" :readonly="!convert" type="number" min="0.01" step="0.01" required></label>
                <label>期数<input v-model="count" type="number" min="1" max="600" required></label>
                <label>首期账单月<input v-model="first" type="month" required></label>
                <label>每期费用（元）<input v-model="fee" type="number" min="0" step="0.01" placeholder="未知留空"></label>
            </div>
            <button type="button" class="light" @click="generate">按以上条件生成明细</button>
            <small>可逐行修改首尾期、费用及账单月。“部分已还”仅填银行已明确分配给本期的实际还款。整期结清自动核对。</small>
            <div v-for="(r,i) in lines" :key="i" class="fields">
                <label>第 {{ i+1 }} 期<input v-model="r.month" type="month" required></label>
                <label>本金<input v-model="r.principal" type="number" min="0.01" step="0.01" required></label>
                <label>费用<input v-model="r.fee" type="number" min="0" step="0.01" placeholder="待核对"></label>
                <label>部分已还<input v-model="r.paid" type="number" min="0" step="0.01" required></label>
            </div>
            <b>已分配 {{ money(allocated) }} 元 · 差额 {{ money(cents(principal)-allocated) }} 元</b>
            <button :disabled="busy || allocated!==cents(principal) || count!==lines.length || lines[0]?.month!==first">确认分期计划</button>
            <details v-if="card.schedules?.[source]"><summary>撤销已确认计划</summary><button type="button" @click="save(true)">恢复原账单或原预计计划</button></details>
        </form>
        <template v-else>
            <details v-for="m in bills.months.filter(b=>!projected(b.month) || b.month===nextBill || b.lines.some(l=>!l.source) || b.paid)" :key="m.month">
                <summary><span class="value-label">{{ m.month }} · {{ projected(m.month) ? '未出账 · 预计' : '已出账' }}</span> <b>{{ money(m.due) }}</b></summary>
                <small v-if="m.converted">原账单 {{ money(m.due+m.converted) }} · 已转分期 {{ money(m.converted) }}</small>
                <small>已还 {{ money(m.paid) }} · {{ m.paid === m.due ? '已结清' : m.paid > 0 || m.due < 0 ? '分配待核对' : '尚未结清' }} · 差额 {{ money(m.due-m.paid) }}</small>
                <div v-for="(line,i) in m.lines" :key="i" class="line"><button v-if="line.source" class="link value-label" @click="showPlan(line.source)">{{ line.name }}</button><span v-else class="value-label">{{ line.name }}</span> <b>{{ money(line.amount) }}</b></div>
                <div v-for="e in m.receipts" :key="e.id" class="line"><span class="value-label">{{ day(e) }} 还款到账</span> <b>{{ money(e.amount) }}</b></div>
                <button v-if="writable && !projected(m.month) && !m.converted && convertible(m)>0" class="link" @click="edit(m.month,convertible(m))">登记账单分期</button>
            </details>
            <h3 v-if="bills.plans.length">分期管理</h3>
            <details v-for="p in bills.plans" :id="'plan-'+card.id+'-'+p.source" :key="p.source">
                <summary><span class="value-label">{{ p.title }}</span><span>共 {{ p.rows.length }} 期　<b>已还 {{ p.count }} 期</b></span></summary>
                <p>本金 {{ money(p.principal) }} · 已知费用 {{ money(p.fees) }}{{ p.rows.some(l=>l.fee==null) ? '（部分待核对）' : '' }} · 合计 {{ money(p.principal+p.fees) }}</p>
                <small>已还本金 {{ money(sum(p.lines.filter(l=>l.settled),l=>l.principal)) }} · 已还费用 {{ money(sum(p.lines.filter(l=>l.settled),l=>l.fee || 0)) }}（仅列已结清期次）</small>
                <p>已还 {{ money(p.paid) }} · 剩余 {{ p.rows.length-p.count }} 期，含已知费用 {{ money(p.principal+p.fees-p.paid) }} 元</p>
                <button v-if="writable" class="link" @click="edit(p.source,p.principal,p.rows)">核对逐期计划</button>
                <div v-for="(l,i) in p.lines" :key="l.month" class="line">
                    <div>
                        <div class="value-row">
                            <span class="value-label">{{ l.month }} · 第 {{ i+1 }} 期</span>
                            <b>{{ l.settled ? '已还' : l.applied ? '已还 '+money(l.applied) : '待还' }}</b>
                        </div>
                        <small>本金 {{ money(l.principal) }} · 费用 {{ l.fee==null ? '待核对' : money(l.fee) }}{{ l.posted ? '（已入账）' : '' }} · 合计 {{ money(l.principal+(l.fee||0)) }}</small>
                        <details v-if="writable && l.fee && !l.posted">
                            <summary>登记实际费用</summary>
                            <label>实际入账日<input v-model="feeDate" type="date" :max="current"></label>
                            <button :disabled="!feeDate || feeDate>current" @click="postFee(p.source,l)">确认已扣 {{ money(l.fee) }} 元</button>
                        </details>
                    </div>
                </div>
            </details>
        </template>
    </section>
</template>
