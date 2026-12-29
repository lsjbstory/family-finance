<script setup lang="ts">
import { computed } from 'vue';
import FamilyIcon from './FamilyIcon.vue';
import { familyMinute, type Book } from './lib/family';
import { day, money, type Report } from './lib/familyLedger';

const props=defineProps<{month:string;view:Report;book:Book;firstDay?:number}>();
const emit=defineEmits<{filter:[query:string]}>();
const weekdays = computed(()=>Array.from({length:7},(_,i)=>'日一二三四五六'[(i+(props.firstDay ?? 1))%7]));
const calendar=computed(()=>{
    const month=props.month || (props.view.entries[0] && day(props.view.entries[0]).slice(0,7)) || familyMinute().slice(0,7);
    const date = new Date(month+'-01T00:00:00Z');
    const offset=(date.getUTCDay()+7-(props.firstDay ?? 1))%7;
    const days=new Date(Date.UTC(date.getUTCFullYear(),date.getUTCMonth()+1,0)).getUTCDate();
    const values=Array.from({length:days},()=>0);
    for(const e of props.view.expenses) if(day(e).startsWith(month)) {
        const i=Number(day(e).slice(-2))-1;
        values[i]=(values[i] || 0)+e.amount;
    }
    return {month,offset,values,max:Math.max(...values,1)};
});
const ranks=computed(()=>{
    const groups=new Map<string,number>();
    for(const e of props.view.expenses){
        const key=e.category || '其他';
        groups.set(key,(groups.get(key)||0)+e.amount);
    }
    return [...groups].filter(([,v])=>v>0).sort((a,b)=>b[1]-a[1]).slice(0,5);
});
</script>

<template>
    <div class="grid overview">
        <section>
            <div class="row"><h2>支出日历</h2><small>{{ calendar.month }}</small></div>
            <div class="calendar">
                <small v-for="s in weekdays" :key="s">{{ s }}</small>
                <button v-for="(v,i) in calendar.values" :key="i" :title="(i+1)+' 日 · '+money(v)+' 元'"
                        :style="{gridColumn:i===0 ? calendar.offset+1:undefined,'--heat':v>0?(10+40*v/calendar.max)+'%':'0%'}"
                        @click="emit('filter',calendar.month+'-'+String(i+1).padStart(2,'0'))">{{ i+1 }}</button>
            </div>
        </section>
        <section>
            <div class="row"><h2>支出排行</h2><small>{{ month || '全部期间' }} · 前五项</small></div>
            <p v-if="!ranks.length">还没有净支出，记账后可按分类查看。</p>
            <button v-for="([name,value],i) in ranks" :key="name" class="rank" @click="emit('filter',name)">
                <span class="value-label">{{ i+1 }}　<FamilyIcon :name="name" :appearance="book.classes.find(c=>c.type===2 && c.name===name)?.appearance || book.categoryIcons?.[view.expenses.find(e=>e.category===name)?.categoryId || '']" />{{ name }}</span><b>¥ {{ money(value) }}</b>
                <span class="bar"><i :style="{width:value/ranks[0]![1]*100+'%'}"></i></span>
            </button>
        </section>
    </div>
</template>
