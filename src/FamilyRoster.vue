<script setup lang="ts">
import type { DirectoryMember } from './lib/familyTools';
const people = defineModel<string[]>({required:true});
defineProps<{locked:number; directory?:DirectoryMember[]}>();
function add(value=''){
    const empty=people.value.indexOf('');
    if(empty>=0 && value)people.value[empty]=value;
    else if(people.value.length<100)people.value.push(value);
}
</script>
<template>
    <div class="roster">
        <div v-if="directory?.length" class="choices">
            <button v-for="m in directory.filter(m=>!m.disabled&&!people.includes(m.name))" :key="m.id" type="button" class="light" @click="add(m.name)">＋ {{m.name}}</button>
        </div>
        <div v-for="(_,i) in people" :key="i" class="roster-person">
            <input v-model.trim="people[i]" :aria-label="i?'参加人 '+(i+1):'家庭代表'" :placeholder="i?'姓名或昵称':'家庭代表的姓名或昵称'" required maxlength="32" :readonly="i<locked" @keydown.enter.prevent="add()">
            <button v-if="i>=locked&&people.length>1" type="button" class="link" @click="people.splice(i,1)">移除</button>
        </div>
        <button v-if="people.length<100" type="button" class="link" @click="add()">＋ 添加参加人</button>
    </div>
</template>
<style scoped>
.roster-person{display:flex;align-items:center;gap:8px;margin-top:8px}
.roster-person input{flex:1;min-width:0}
.roster .roster-person button{width:auto;flex:none}
</style>
