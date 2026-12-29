<script setup lang="ts">
import FamilyRecords from "./FamilyRecords.vue";
import FamilyIcon from './FamilyIcon.vue';
import FamilyInvestment from './FamilyInvestment.vue';
import FamilyAsset from './FamilyAsset.vue';
import FamilyCards from './FamilyCards.vue';
import { computed } from 'vue';
import { type Book, accountTypes, familyMinute } from './lib/family';
import { availableCash, debts, delta, label, money, sum, type Report } from './lib/familyLedger';

const props = defineProps<{ book: Book; view: Report; month: string; receipt?: {id:string;text:string}; busy: boolean }>();
const emit = defineEmits<{ save: [action: string, body: object] }>();
const funds = computed(() => availableCash(props.book.accounts));
const tab=defineModel<string>({required:true});
</script>
<template>
    <div class="choices">
        <button v-for="item in ['资金核对','保险与往来','投资持仓','资产处置','信用卡分期']" :key="item" :class="{light:tab!==item}" @click="tab=item">{{item}}</button>
    </div>
    <section v-if="tab==='资金核对'">
            <div class="metrics">
                <div>当前日常现金<b>{{ money(funds.daily) }}</b></div><div>确认可用理财<b>{{ money(funds.confirmed) }}</b></div><div>合计可用资金<b>{{ money(funds.total) }}</b></div>
            </div>
            <small>合计不含授信。点开账户核对所选期间的余额与明细，欠款用负数表示。停用账户保留余额和历史。</small>
            <details v-for="a in view.accounts" :key="a.id">
                <summary><FamilyIcon :name="a.name" :type="a.type" :appearance="a.appearance" /><span class="value-label">{{ a.group ? a.group+' / ' : '' }}{{ a.name }}{{ a.hidden ? ' · 已停用' : '' }}</span> <b>{{ money(a.end) }}</b></summary>
                <small>{{ accountTypes[a.type] }} · {{ familyMinute(a.start).slice(0,10) }} 起记 · {{ debts.includes(a.type) ? '负债' : '资产' }}</small>
                <small>期初 {{ money(a.startBalance) }} · 增加 {{ money(sum(a.rows,e=>Math.max(0,delta(e,a.id)))) }} · 减少 {{ money(sum(a.rows,e=>Math.max(0,-delta(e,a.id)))) }}</small>
                <div v-for="(e,i) in a.rows" :key="i" class="line"><span class="value-label">{{ label(e) }} · {{ e.comment }}</span><b>{{ money(delta(e,a.id)) }}</b><small>{{ familyMinute(e.time).replace('T',' ') }}</small></div>
            </details>
        </section>
        <FamilyRecords v-if="tab==='保险与往来'" :book="book" :busy="busy" @save="(action,body)=>emit('save',action,body)" />
        <template v-if="tab==='投资持仓'">
            <section v-if="!book.accounts.some(a=>a.type==='securities')">请先在账户中添加证券账户。</section>
        <FamilyInvestment v-for="stock in book.accounts.filter(a=>a.type==='securities')" :key="stock.id" :receipt="receipt?.id===stock.id?receipt.text:undefined" :book="book" :account="stock" :month="month" :busy="busy" @save="(action,body)=>emit('save',action,body)" />
        </template>
        <template v-if="tab==='资产处置'">
        <FamilyAsset v-if="book.admin" :book="book" :busy="busy" @save="(action,body)=>emit('save',action,body)" />
        <FamilyAsset v-for="asset in book.accounts.filter(a=>a.type==='property')" :key="asset.id" :book="book" :asset="asset" :busy="busy" @save="(action,body)=>emit('save',action,body)" />
        </template>
        <template v-if="tab==='信用卡分期'">
            <section v-if="!book.accounts.some(a=>a.type==='credit')">请先在账户中添加信用卡。</section>
        <FamilyCards v-for="card in book.accounts.filter(a=>a.type==='credit')" :key="card.id" :book="book" :card="card" :busy="busy" @save="(action,body)=>emit('save',action,body)" />
        </template>
</template>
