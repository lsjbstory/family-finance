<script setup lang="ts">
import { computed, ref } from 'vue';
import { familyMinute, type Book, type Entry } from './lib/family';
import { money, sum } from './lib/familyLedger';
const props = defineProps<{book:Book;entry:Entry;busy:boolean}>();
const emit = defineEmits<{ close: []; save: [action:string,body:object,date:string] }>();
const now=familyMinute();
const occurredAt=ref(now);
const lines=ref(props.book.entries.filter(e=>e.batch===props.entry.batch).map(e=>({
    id:e.id!,name:props.book.accounts.find(a=>a.id===e.accountId)?.name,amount:e.amount,
    remaining:e.amount+sum(props.book.entries,r=>r.refundOf===e.id?r.amount:0),refund:0
})));
const total=computed(()=>sum(lines.value,l=>Math.round(l.refund*100)));
function save(){
    const amounts=Object.fromEntries(lines.value.map(l=>[l.id,Math.round(l.refund*100)]));
    emit('save','split_refund',{id:props.entry.id,revision:props.entry.revision,occurredAt:occurredAt.value,amounts,total:total.value},occurredAt.value);
}
</script>

<template>
    <form class="editor" @submit.prevent="save">
        <div class="row"><h2>组合付款退款</h2><button type="button" class="link" @click="emit('close')">关闭</button></div>
        <small>按原付款账户填写本次实际退回金额。未收到退款的账户填 0。</small>
        <label v-for="l in lines" :key="l.id">
            <span class="value-row"><span class="value-label">{{ l.name }}</span><span class="value-pair">实付 {{ money(l.amount) }} · 可退 {{ money(l.remaining) }} 元</span></span>
            <input v-model="l.refund" type="number" step="0.01" inputmode="decimal" min="0" :max="l.remaining/100" required>
        </label>
        <button type="button" class="light" @click="lines.forEach(l=>l.refund=l.remaining/100)">退回全部剩余款项</button>
        <label>到账时间（上海时间）<input v-model="occurredAt" type="datetime-local" :min="familyMinute(entry.time)" :max="now" required></label>
        <b>本次合计退款 {{ money(total) }} 元</b>
        <button :disabled="busy || total<=0 || lines.some(l=>Math.round(l.refund*100)>l.remaining)">保存</button>
    </form>
</template>
