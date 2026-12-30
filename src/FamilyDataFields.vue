<script setup lang="ts">
import { financialName } from './lib/familyIdentity';
import {ref,watch} from 'vue';
import type {Account,AccountFamilyFields} from './models/account';
import type {TransactionCategory,TransactionCategoryFamilyFields} from './models/transaction_category';
import {accountTypes} from './lib/family';
import {purposes} from './lib/familyLedger';
import {embedded} from './lib/familySettingsSession';
const props=defineProps<{account?:Account;category?:TransactionCategory}>();
const workspace=embedded!.workspace;
const info=ref<AccountFamilyFields>();
const analysis=ref<TransactionCategoryFamilyFields>();
const kinds:Record<number,(keyof typeof accountTypes)[]>={1:['cash'],2:['bank'],3:['credit'],4:['wallet'],5:['loan','margin','payable'],6:['receivable'],7:['securities','fund','property'],8:['bank','restricted'],9:['fixed']};
watch([()=>props.account,()=>props.account?.id,()=>props.account?.category],()=>{
    const a=props.account;
    if(!a)return;
    const value=workspace.accounts.find(item=>item.id===a.id);
    info.value={ownerId:value?.ownerId||'0',group:value?.group,accountType:value?.type||kinds[a.category]?.[0],dueDay:value?.dueDay,available:value?.available,limit:value?.limit!=null?value.limit/100:undefined,plans:[]};
    a.familyFields=info.value;
},{immediate:true});
watch([()=>props.category,()=>props.category?.id],()=>{
    const c=props.category;
    if(!c)return;
    const value=workspace.book.classes.find(item=>item.id===c.id);
    analysis.value={group:value?.group||'',flow:value?.flow||'',order:value?.order||0};
    c.familyFields=analysis.value;
},{immediate:true});
</script>
<template>
    <div class="family-data">
        <template v-if="account && info">
            <label>账户归属<select v-model="info.ownerId"><option value="0">家庭共同</option><option v-for="m in workspace.book.members" :key="m.id" :value="m.id">{{financialName(m)}}</option></select></label>
            <label>账户分组<input v-model.trim="info.group" maxlength="32" placeholder="例如银行活期，留空为独立账户"></label>
            <label v-if="(kinds[account.category]?.length||0)>1">账户用途<select :disabled="!!account.id && account.id!=='0'" v-model="info.accountType"><option v-for="k in kinds[account.category]" :key="k" :value="k">{{accountTypes[k]}}</option></select></label>
            <label v-if="info.accountType==='credit'">每月还款日<input type="number" v-model.number="info.dueDay" min="0" max="31" placeholder="未设置"></label>
            <template v-if="!account.id || account.id==='0'">
                <label v-if="info.accountType==='property'">购入成本（元）<input type="number" min="0" step="0.01" v-model.number="info.cost"></label>
                <details v-if="info.accountType==='credit'"><summary>期初剩余分期</summary>
                    <div v-for="(plan,i) in info.plans" :key="i">
                        <label>本金（元）<input type="number" min="0.01" step="0.01" v-model.number="plan.principal"></label>
                        <label>剩余期数<input type="number" v-model.number="plan.periods" min="1" max="600"></label>
                        <label>下一期账单月<input type="month" v-model="plan.bill"></label>
                        <button type="button" @click="info.plans.splice(i,1)">移除</button>
                    </div>
                    <button type="button" @click="info.plans.push({principal:0,periods:1,bill:''})">＋ 添加剩余分期</button>
                </details>
            </template>
            <template v-if="info.accountType==='fund'">
                <label>全部可用<input type="checkbox" v-model="info.available"></label>
                <label v-if="!info.available">可用上限（元）<input type="number" step="0.01" min="0" v-model.number="info.limit" placeholder="未知留空"></label>
            </template>
        </template>
        <template v-if="category && analysis">
            <template v-if="category.parentId && category.parentId!=='0'">
                <label v-if="category.type!==3">收支分析<select v-model="analysis.group"><option value="">未指定</option><option v-for="s in category.type===1?['稳定收入','偶发收入']:['固定支出','日常支出','偶发支出']" :key="s">{{s}}</option></select></label>
                <label>现金流用途<select v-model="analysis.flow"><option value="">按业务和账户判断</option><option v-for="s in purposes" :key="s">{{s}}</option></select></label>
            </template>
            <label>分类顺序<input type="number" min="0" v-model.number="analysis.order"></label>
        </template>
    </div>
</template>
