<script setup lang="ts">
import { financialName, financialLabel } from './lib/familyIdentity';
import {computed,ref} from 'vue';
import {familyMinute,type Book} from './lib/family';
import {day,label,money,sum} from './lib/familyLedger';
import {amortize,cardOverview,kinds,lineActual,matchLines,readLines,reminders,type Kind,type LedgerRecord,type Line,type RecordData} from './lib/familyRecords';

const props=defineProps<{book:Book;busy:boolean}>();
const emit=defineEmits<{save:[action:string,body:object]}>();
const today=familyMinute().slice(0,10);
const cards=computed(()=>props.book.accounts.filter(a=>a.type==='credit').map(a=>({a,...cardOverview(props.book,a,today)})));
const alerts=computed(()=>reminders(props.book,today));
const records=computed(()=>props.book.records||[]);
const editing=ref<LedgerRecord>();
const form=computed(()=>editing.value?.data);
const first=ref(today), rate=ref(0), count=ref(12), equal=ref(false);
const csv=ref(''),message=ref('');
const accounts=computed(()=>props.book.accounts.filter(a=>form.value?.kind==='对账'?['credit','bank'].includes(a.type):
    ['贷款','授信'].includes(form.value?.kind||'')?a.type==='loan':a.type==='securities'));
const lineTypes:Record<string,string[]>={
    '保单':['保费','医疗报销','保险赔付','退保收入','保险返还'],'贷款':['还本付息','提款','还本','付息'],
    '对账':['消费','退款','费用','分期抵扣','往期未清','还款','其他'],'逆回购':['本金','到账','净收益'],
    '融资息费':['计入负债','已扣款'],'待补估值':['总资产','融资负债','持仓','证券现金']
};
const choices=computed(()=>props.book.entries.filter(e=>e.id && (!form.value?.account||[e.accountId,e.toId].includes(form.value.account))));
function start(kind:Kind,record?:LedgerRecord){
    message.value=csv.value='';
    editing.value=record?JSON.parse(JSON.stringify(record)):{id:'0',revision:0,data:{kind,start:today,name:'',amount:0,member:'',account:'',parent:'',card:'',end:'',since:'',stop:'',note:'',mode:'',lines:[]}};
    if(!form.value!.lines)form.value!.lines=[];
}
function add(d:RecordData){
    d.lines.push({type:lineTypes[d.kind]?.[0]||'',date:today,amount:0,fee:0,entry:'',note:''});
}
function loadLines(d:RecordData){
    try{
        const rows=readLines(csv.value);
        d.lines.push(...rows);
        if(d.kind==='对账')matchLines(props.book,d);
        csv.value='';
        message.value='已加入 '+rows.length+' 行，请核对后保存。';
    }catch(e){message.value=(e as Error).message}
}
function plan(d:RecordData){
    if(!first.value||!Number.isInteger(count.value)||count.value<1||count.value>600||rate.value<0||rate.value>100||d.amount<count.value){
        message.value='请核对本金、首期日期、年利率和期数。';
        return;
    }
    d.mode=equal.value?'等额本金':'等额本息';
    d.lines=amortize(d.amount,rate.value,count.value,first.value,equal.value);
    message.value='试算仅供核对，可逐期按银行计划修改。';
}
const cents=(e:Event)=>Math.round(Number((e.target as HTMLInputElement).value)*100);
function linked(d:RecordData,l:Line){
    const n=lineActual(props.book,d,l);
    return n==null?(l.entry?'关联已失效':'待核对'):'实际 '+money(n)+' · 差额 '+money(l.amount+l.fee-n);
}
function paid(d:RecordData,type:string){
    return sum(d.lines.filter(l=>l.type===type&&l.date>=(d.since||d.start)),l=>lineActual(props.book,d,l)||0);
}
function policyStatus(d:RecordData){
    return d.stop&&d.stop<=today?'已终止':d.end&&d.end<today?'已到期':d.start>today?'未生效':'保障中';
}
function save(){
    const d=form.value!;
    if(d.lines.some(l=>l.date===''||!Number.isSafeInteger(l.amount)||l.fee<0)){message.value='请检查各行的日期与金额。';return}
    if(d.kind==='保单'){
        for(const l of d.lines.filter(l=>l.entry)){
            const e=choices.value.find(e=>e.id===l.entry);
            if(!e||(l.type==='保费'?e.kind!=='expense':l.type==='医疗报销'?e.details?.effect!=='claim':e.kind!=='income'||e.details?.effect)){
                message.value='保费须关联支出，医疗报销须关联报销，赔付与返还须关联普通收入。';return;
            }
        }
    }
    emit('save','record',editing.value!);
}
</script>
<template>
    <section>
        <h2>到期提醒</h2>
        <small>按到期日排序。计划只作提示，记账后在档案中关联实际流水。</small>
        <details v-if="alerts.length"><summary><span class="value-label">{{ alerts[0]!.date }} · {{ alerts[0]!.title }}</span><span>等 {{ alerts.length }} 项</span></summary>
            <p v-for="(r,i) in alerts" :key="i" class="value-row"><span class="value-label">{{ r.date }} {{ r.date<today?'已到期 · ':'' }}{{ r.title }}</span><span v-if="r.amount!=null">{{ money(r.amount) }}</span></p>
        </details>
        <small v-else>暂无待核对的到期事项</small>
        <details v-if="cards.length"><summary>全部信用卡与分期</summary>
            <div v-for="c in cards" :key="c.a.id">
                <h3 class="value-row"><span class="value-label">{{ c.a.name }}</span><span>总欠款 {{ money(Math.max(0,-c.a.balance)) }}</span></h3>
                <p>已出未还 {{ money(c.issued) }} · 未出账计划 {{ money(c.pending) }} · 可用额度 {{ c.a.creditLimit?money(Math.max(0,c.a.creditLimit+Math.min(0,c.a.balance))):'待填' }}</p>
                <small v-if="-c.a.balance!==c.issued+c.pending">总欠款与账单计划差 {{ money(-c.a.balance-c.issued-c.pending) }}，请核对期初、费用、退款及未分配还款。</small>
                <small v-for="m in c.rows" :key="m.month" class="value-row">
                    <span class="value-label">{{ m.date }} {{ m.issued?'已出':'待出' }} · 到期 {{ m.dueDate||'未设' }}</span>
                    <span>应还 {{ money(m.due) }} · 已还 {{ money(m.paid) }}</span>
                </small>
                <p v-for="p in c.plans" :key="p.source">
                    <span class="value-row"><span class="value-label">{{ p.title }}</span><span>已结 {{ p.count }}/{{ p.lines.length }} 期</span></span>
                    <small>本金 {{ money(p.principal) }} · 已知费用 {{ money(p.fees) }} · 已还 {{ money(p.paid) }}</small>
                </p>
            </div>
        </details>
    </section>
    <section v-if="book.scope==='all'">
        <h2>合同、保单与对账档案</h2>
        <div v-if="!book.readOnly&&!form" class="choices"><button v-for="k in kinds" :key="k" class="light" @click="start(k)">＋ {{ k }}</button></div>
        <form v-if="form" @submit.prevent="save">
            <div class="row"><h3>{{ form.kind }}</h3><button type="button" class="link" @click="editing=undefined">取消</button></div>
            <label>名称<input v-model.trim="form.name" maxlength="64" required></label>
            <template v-if="form.kind==='保单'">
                <label>被保人<select v-model="form.member" required><option v-for="m in book.members" :key="m.id" :value="m.id">{{ financialName(m) }}</option></select></label>
                <label>险种<input v-model.trim="form.mode" maxlength="32" required></label>
                <label>缴费统计起点<input type="date" v-model="form.since"></label>
                <label>退保生效日<input type="date" v-model="form.stop" :min="form.start"></label>
                <small>保额不计入净资产。终止保障与实际收到退保款分别记录。医疗报销请关联原费用年度的报销流水。</small>
            </template>
            <template v-else>
                <label>对应账户<select v-model="form.account" required><option v-for="a in accounts" :key="a.id" :value="a.id">{{ a.name }}</option></select></label>
                <small v-if="!accounts.length">请先在后台添加{{ form.kind==='对账'?'银行或信用卡':['授信','贷款'].includes(form.kind)?'贷款本金':'证券资产' }}账户。</small>
            </template>
            <label v-if="form.kind==='授信'">配套卡<select v-model="form.card"><option value="">无</option><option v-for="a in book.accounts.filter(a=>['bank','credit'].includes(a.type))" :key="a.id" :value="a.id">{{ a.name }}</option></select></label>
            <label v-if="form.kind==='贷款'">关联授信<select v-model="form.parent"><option value="">单独贷款</option><option v-for="a in records.filter(r=>r.data.kind==='授信')" :key="a.id" :value="a.id">{{ a.data.name }}</option></select></label>
            <div class="fields">
                <label>{{ form.kind==='对账'?'实际出账日':'开始日期' }}<input type="date" v-model="form.start" required></label>
                <label>到期日<input type="date" v-model="form.end" :min="form.start"></label>
                <label>{{ form.kind==='保单'?'保额':form.kind==='授信'?'额度':form.kind==='对账'?'银行应还总额':'本金或核对金额' }}（元）<input type="number" min="0" step="0.01" :value="form.amount/100" @change="form.amount=cents($event)" required></label>
            </div>
            <label>备注<textarea v-model="form.note" maxlength="512" placeholder="补充资料、差异原因或合同说明"></textarea></label>
            <details v-if="form.kind==='贷款' && !form.lines.length">
                <summary>试算还款计划</summary>
                <label>还款方式<select v-model="equal"><option :value="false">等额本息</option><option :value="true">等额本金</option></select></label>
                <label>年利率 %<input type="number" min="0" step="any" v-model="rate"></label><label>期数<input type="number" min="1" max="600" v-model="count"></label>
                <label>首期日期<input type="date" v-model="first"></label><button type="button" @click="plan(form)">生成月度计划</button>
            </details>
            <details v-if="form.kind==='对账'||form.kind==='贷款'">
                <summary>导入银行明细或还款计划</summary>
                <small>按日期、金额、费用、类型、备注排列。对账时扣款为正，退款及还款为负，费用单独一行。无唯一匹配时手工选择。</small>
                <input type="file" accept=".csv,.txt" @change="async e=>csv=await (e.target as HTMLInputElement).files?.[0]?.text()||''">
                <textarea v-model="csv" placeholder="2025-01-03,240.50,0,消费,购物"></textarea>
                <button type="button" @click="loadLines(form)">预览并匹配</button>
            </details>
            <small v-if="form.kind==='待补估值'">资料不全先保留草稿。补齐资产与负债后，在对应证券账户完成正式核对。</small>
            <small v-if="form.kind==='融资息费'">已计入融资负债的扣款按转账还债处理，勿再记支出。</small>
            <div v-for="(l,i) in form.lines" :key="i">
                <div class="fields">
                    <label>日期<input type="date" v-model="l.date" required></label>
                    <label>类型<select v-model="l.type"><option value="">其他</option><option v-for="v in lineTypes[form.kind]" :key="v">{{ v }}</option></select></label>
                    <label>金额（元）<input type="number" step="0.01" :value="l.amount/100" @change="l.amount=cents($event)" required></label>
                    <label v-if="form.kind==='贷款'">利息（元）<input type="number" min="0" step="0.01" :value="l.fee/100" @change="l.fee=cents($event)"></label>
                </div>
                <label>已有流水<select v-model="l.entry"><option value="">未关联</option><option v-for="e in choices" :key="e.id" :value="e.id">{{ day(e) }} · {{ label(e) }} {{ money(e.amount) }} {{ e.comment }}</option></select></label>
                <small>{{ linked(form,l) }}</small>
                <label>差异或备注<input v-model="l.note" maxlength="128"></label><button type="button" class="link" @click="form.lines.splice(i,1)">移除此行</button>
            </div>
            <button type="button" class="light" v-if="form.kind!=='授信'" @click="add(form)">＋ 一行</button>
            <p v-if="form.kind==='对账'">银行总额与明细差 {{ money(form.amount-sum(form.lines,l=>l.amount)) }} 元 · 待核对 {{ form.lines.filter(l=>lineActual(book,form!,l)!==l.amount).length }} 条</p>
            <p v-if="message">{{ message }}</p><button :disabled="busy">保存档案，不改变余额</button>
        </form>
        <template v-for="{id,data:d,revision} in records" :key="id">
            <details v-if="!form">
                <summary><span class="value-label">{{ d.kind }} · {{ d.name }}</span><span>{{ d.kind==='保单'?policyStatus(d):d.end&&d.end<today?'已到期':d.start }}</span></summary>
                <p>{{ financialLabel(book.members, d.member) }} {{ book.accounts.find(a=>a.id===d.account)?.name }} {{ d.mode }} · {{ money(d.amount) }} 元 · {{ d.start }} 至 {{ d.stop||d.end||'长期' }}</p>
                <p v-if="d.kind==='授信'">关联提款 {{ records.filter(r=>r.data.parent===id).map(r=>r.data.name).join('、')||'暂无' }} · 授信到期不冲销欠款</p>
                <p v-if="d.kind==='保单'">保费 {{ money(paid(d,'保费')) }} · 理赔 {{ money(paid(d,'医疗报销')+paid(d,'保险赔付')) }} · 保险返还 {{ money(paid(d,'保险返还')) }} · 退保收入 {{ money(paid(d,'退保收入')) }}</p>
                <p v-if="d.kind==='对账'">总额与明细差 {{ money(d.amount-sum(d.lines,l=>l.amount)) }} 元</p>
                <small>{{ d.note }}</small>
                <p v-for="(l,i) in d.lines" :key="i">
                    <span class="value-row"><span class="value-label">{{ l.date }} {{ l.type }}</span><span>{{ money(l.amount+l.fee) }}</span></span>
                    <small>{{ linked(d,l) }} {{ l.note }}</small>
                </p>
                <button class="link" v-if="!book.readOnly" @click="start(d.kind,{id,revision,data:d})">核对与修改</button>
            </details>
        </template>
    </section>
</template>
