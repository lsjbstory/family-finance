<script setup lang="ts">
import {computed,ref} from 'vue';
import {family,familyMinute,type Book} from './lib/family';
import {day,money} from './lib/familyLedger';
import type {Stock, DirectoryMember, StockAssignment} from './lib/familyTools';

const props=defineProps<{items:Stock[];directory:DirectoryMember[];token:string;book?:Book}>();
const emit=defineEmits<{refresh:[];exit:[]}>();
const filter=ref('全部'),search=ref(''),place=ref(''),selected=ref(''),draft=ref<Stock>(),entry=ref('');
const assignment=ref<StockAssignment>({buyer:'',users:[]});
const memberFilter=ref('');
const person=(id:string)=>props.directory.find(m=>m.id===id)?.name||'原成员';
const usage=(item:Stock)=>item.assignment?.users?.length?item.assignment.users.map(person).join('、'):'家庭共用';
const buyer=(item:Stock)=>item.assignment?.buyer?person(item.assignment.buyer):'未指定';
const error=ref(''),busy=ref(false);
const active=computed(()=>props.items.find(i=>i.id===selected.value));
const places=computed(()=>Array.from(new Set(props.items.map(i=>i.place))));
const purchases=computed(()=>props.book?.entries.filter(e=>e.id&&e.kind==='expense')||[]);
const today=familyMinute().slice(0,10);
function stale(s:Stock){return Date.parse(today)-Date.parse(s.updated)>90*86400000}
const items=computed(()=>props.items.filter(i=>
    (!place.value||i.place===place.value)&&
    (!memberFilter.value || (memberFilter.value==='shared'?!i.assignment?.users?.length:i.assignment?.users?.includes(memberFilter.value)))&&
    (filter.value==='全部'||(filter.value==='待盘点'?stale(i):filter.value==='已用完'?!i.quantity&&i.state!=='待到货':i.state===filter.value&&(i.quantity||i.state==='待到货')))&&
    [i.name,i.alias,i.place,buyer(i),usage(i)].join(' ').toLowerCase().includes(search.value.trim().toLowerCase())));
function edit(item?:Stock){
    assignment.value={buyer:item?.assignment?.buyer||'',users:[...(item?.assignment?.users||[])]};
    draft.value=item?{...item}:{id:'0',name:'',alias:'',quantity:1,place:place.value,unit:'件',revision:0,state:'备用',updated:''};
    entry.value='';error.value='';
}
function back(){
    error.value='';
    if(draft.value)draft.value=undefined;
    else if(selected.value)selected.value='';
    else emit('exit');
}
async function save(){
    if(!draft.value||busy.value)return;
    busy.value=true;
    try{
        const id=await family<string>(props.token,'tools',{action:'stock',...draft.value,assignment:assignment.value,entry:entry.value});
        selected.value=id;draft.value=undefined;error.value='';
        if(place.value&&!props.items.some(i=>i.id!==id&&i.place===place.value))place.value='';
        emit('refresh');
    }catch(e){error.value=(e as Error).message}
    finally{busy.value=false}
}
</script>
<template>
    <div class="row">
        <button type="button" class="link" :disabled="busy" @click="back">‹ 返回</button>
        <h2>{{ draft ? (draft.id==='0'?'登记物品':'盘点与移位') : selected?'物品详情':'家庭物品' }}</h2>
        <button v-if="!selected&&!draft" @click="edit()">＋ 登记</button>
        <button v-else-if="active&&!draft" class="link" @click="edit(active)">编辑</button>
        <span v-else></span>
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
    <form v-if="draft" @submit.prevent="save">
        <label>物品名称<input v-model.trim="draft.name" maxlength="64" required></label>
        <label>别名<input v-model.trim="draft.alias" maxlength="64"></label>
        <label>存放位置<input v-model.trim="draft.place" required maxlength="64" list="places"></label>
        <datalist id="places"><option v-for="p in places" :key="p" :value="p"/></datalist>
        <div class="fields">
            <label>现有数量<input v-model.number="draft.quantity" type="number" min="0" max="999999" required></label>
            <label>单位<input v-model.trim="draft.unit" required maxlength="12"></label>
            <label>状态<select v-model="draft.state"><option>在用</option><option>备用</option><option>待到货</option></select></label>
        </div>
        <label>谁买的
            <select v-model="assignment.buyer"><option value="">未指定</option>
                <option v-for="m in directory" :key="m.id" :value="m.id" :disabled="m.disabled&&draft.assignment?.buyer!==m.id">{{m.name}}</option>
            </select>
        </label>
        <fieldset class="groupbox">
            <legend>给谁用</legend>
            <div class="choices">
                <button type="button" :class="{light:assignment.users.length>0}" @click="assignment.users=[]">家庭共用</button>
                <label v-for="m in directory" :key="m.id"><input v-model="assignment.users" type="checkbox" :value="m.id" :disabled="m.disabled&&!draft.assignment?.users?.includes(m.id)">{{m.name}}</label>
            </div>
            <small>可多选，不选代表家庭共用。使用人只用于标记，不改变物品管理权限。</small>
        </fieldset>
        <label v-if="book?.scope==='all'&&!book.readOnly">关联购物或退款（可选）
            <select v-model="entry"><option value="">不新增关联</option>
                <option v-for="e in purchases" :key="e.id" :value="e.id">{{ day(e) }} · {{ e.category }} {{ money(e.amount) }} {{ e.comment }}</option>
            </select>
        </label>
        <small>登记数量和位置不会改变家庭账本余额。</small>
        <button :disabled="busy">保存</button>
    </form>
    <template v-else-if="active">
        <div class="toolhero"><small>{{ active.place }} · {{ active.state }}</small>
            <h2>{{ active.name }} {{ active.alias }}</h2><b>{{ active.quantity }} {{ active.unit }}</b>
            <p>购买人 {{buyer(active)}} · 使用人 {{usage(active)}}</p>
            <small>上次盘点 {{ active.updated }} {{ stale(active)?' · 建议核对数量':'' }}</small>
        </div>
        <button class="primary" @click="edit(active)">盘点 / 移位</button>
        <h3 v-if="active.purchases?.length">关联账单</h3>
        <div v-for="id in active.purchases" :key="id" class="line"><span class="value-label">{{ purchases.find(e=>e.id===id)?.category||'待核对' }}</span><span v-if="purchases.some(e=>e.id===id)">{{ money(purchases.find(e=>e.id===id)!.amount) }}</span></div>
    </template>
    <template v-else-if="!selected">
        <div class="fields"><input v-model="search" type="search" placeholder="搜索物品、位置或成员" aria-label="搜索物品">
            <select v-model="memberFilter" aria-label="按使用人筛选"><option value="">全部使用人</option><option value="shared">家庭共用</option><option v-for="m in directory" :key="m.id" :value="m.id">{{m.name}}专用或合用</option></select>
            <select v-model="place" aria-label="按位置筛选"><option value="">全部位置</option><option v-for="p in places" :key="p">{{ p }}</option></select>
        </div>
        <div class="choices inventory-filters"><button v-for="f in ['全部','在用','备用','待到货','已用完','待盘点']" :key="f" :class="{light:filter!==f}" @click="filter=f">{{ f }}</button></div>
        <small>共 {{ items.length }} 项</small>
        <button v-for="i in items" :key="i.id" class="detail" @click="selected=i.id">
            <span class="value-label">{{ i.name }}<small>{{ i.place }} · {{ i.state }} {{ stale(i)?' · 待盘点':'' }}</small></span>
            <span>{{ i.quantity }} {{ i.unit }}　›</span>
        </button>
        <p v-if="!items.length">{{ props.items.length?'没有符合条件的物品':'点右上角「登记」添加第一件物品。' }}</p>
    </template>
    <p v-else>正在更新物品…</p>
</template>
