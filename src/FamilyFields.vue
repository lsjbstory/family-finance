<script setup lang="ts">
import { financialName } from './lib/familyIdentity';
import {computed,watch,ref} from 'vue';
import type { Transaction, FamilyTransactionFields } from './models/transaction';
import {embedded} from './lib/familySettingsSession';
import {familyMinute} from './lib/family';
import {holdingTypes,money} from './lib/familyLedger';
const props=defineProps<{transaction:Transaction}>();
const accounts=embedded!.workspace.accounts.filter(a=>!a.hidden&&!a.sold);
const members=embedded!.workspace.book.members;
const t=computed(()=>props.transaction);
const fields=ref<FamilyTransactionFields>({parts:[]});
watch([t,()=>t.value.type],()=>{
    fields.value={parts:[],holdings:{},year:Number(familyMinute(t.value.time).slice(0,4))};
    t.value.familyFields=fields.value;
},{immediate:true});
const source=computed(()=>accounts.find(a=>a.id===t.value.sourceAccountId));
const card=computed(()=>accounts.find(a=>a.id===(t.value.type===4?t.value.destinationAccountId:t.value.sourceAccountId))?.type==='credit');
const remainder=computed(()=>t.value.sourceAmount-fields.value.parts.reduce((s,p)=>s+Math.round(Number(p.amount)*100),0));
const eligible=accounts.filter(a=>a.type!=='property');
function add(){
    const next=eligible.find(a=>a.id!==t.value.sourceAccountId&&!fields.value.parts.some(p=>p.accountId===a.id));
    if(next)fields.value.parts.push({accountId:next.id,amount:0});
}
</script>
<template>
    <div class="family-fields">
        <template v-if="t.type===3">
            <button type="button" class="split-add" @click="add" :disabled="fields.parts.length>=Math.min(7,eligible.length-1)">＋ 拆分付款</button>
            <span v-if="eligible.length<2">需要两个可用账户</span>
            <template v-if="fields.parts.length">
                <div class="payment-note">上方填写消费总额，{{source?.name||'第一账户'}} 支付 {{money(remainder)}} 元</div>
                <div v-for="(part,i) in fields.parts" :key="i" class="payment">
                    <select v-model="part.accountId" :aria-label="'付款账户 '+(i+2)">
                        <option v-for="a in eligible" :key="a.id" :value="a.id" :disabled="a.id===t.sourceAccountId||fields.parts.some(p=>p!==part&&p.accountId===a.id)">{{a.name}}</option>
                    </select>
                    <input type="number" inputmode="decimal" step="0.01" min="0.01" :aria-label="'付款金额 '+(i+2)" v-model.number="part.amount">
                    <button type="button" @click="fields.parts.splice(i,1)">移除</button>
                </div>
                <small v-if="remainder<=0 || fields.parts.some(p=>p.amount<=0||p.accountId===t.sourceAccountId)">各账户须不同，每份付款金额须大于零。</small>
            </template>
        </template>
        <details>
            <summary>{{t.type===3?'受益人、往来与分期':t.type===4?'还本付息、垫款与补贴':'医疗报销与资产核对'}}</summary>
            <label v-if="t.type===3">受益人<select v-model="fields.beneficiaryId"><option :value="undefined">未分配</option><option value="-1">家庭共同</option><option v-for="m in members" :key="m.id" :value="m.id">{{financialName(m)}}</option></select></label>
            <label v-if="t.type===2">收入用途<select v-model="fields.mode"><option :value="undefined">普通收入</option><option value="claim">医疗费用报销</option><option v-if="source && ['fund','fixed','securities'].includes(source.type)" value="profit">投资对账</option><option v-if="source?.type==='property'" value="value">资产估值</option></select></label>
            <label v-if="fields.mode==='claim'">费用所属年份<input type="number" min="1970" v-model.number="fields.year"></label>
            <template v-if="fields.mode==='profit'||fields.mode==='value'">
                <small>上方金额填写核对后的总值，系统按发生时间计算差额。</small>
                <template v-if="source?.type==='securities'&&fields.holdings">
                    <label v-for="h in holdingTypes" :key="h">{{h}}（元）<input type="number" min="0" step="0.01" v-model.number="fields.holdings[h]"></label>
                </template>
            </template>
            <template v-if="t.type===4">
                <label>转账用途<select v-model="fields.mode" @change="fields.extraCategory=fields.mode==='repay'?'贷款利息':fields.mode==='deposit'?'存款利息':'出差补贴'">
                    <option :value="undefined">普通转账</option><option value="repay">一次还本付息</option><option value="deposit">定期到期</option><option value="collect">收回垫款及补贴</option>
                </select></label>
                <template v-if="fields.mode">
                    <label>总额中包含的利息或补贴（元）<input type="number" step="0.01" min="0.01" v-model.number="fields.extra"></label>
                    <label>利息或补贴分类<input v-model.trim="fields.extraCategory" maxlength="64"></label>
                </template>
            </template>
            <template v-if="card && t.type!==2 && !fields.parts.length && !fields.mode">
                <label>入账日<input type="date" v-model="fields.postingDate"></label>
                <label>账单月<input type="month" v-model="fields.bill"></label>
                <label v-if="t.type===3">分期期数<input type="number" min="2" max="600" placeholder="不分期留空" v-model.number="fields.periods"></label>
            </template>
            <label>往来对象<input v-model.trim="fields.contact" maxlength="64"></label>
            <label>事项<input v-model.trim="fields.event" maxlength="64"></label>
            <label v-if="accounts.some(a=>a.type==='property')">关联资产<select v-model="fields.assetId"><option :value="undefined">无</option><option v-for="a in accounts.filter(a=>a.type==='property')" :key="a.id" :value="a.id">{{a.name}}</option></select></label>
        </details>
    </div>
</template>
