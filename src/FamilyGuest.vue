<script setup lang="ts">
import {ref} from 'vue';
import FamilyTools from './FamilyTools.vue';
import {request} from './lib/family';
import {palette} from './lib/familyTheme';
import type {Participation,AccessTools} from './lib/familyTools';

const tools=ref<AccessTools>(),alias=ref(''),error=ref(''),loading=ref(false);
const code=location.hash.slice(1);
function browserKey(){
    const key='aa.browser.v1';
    let secret=localStorage.getItem(key);
    if(!secret){
        secret=Array.from(crypto.getRandomValues(new Uint8Array(32)),b=>b.toString(16).padStart(2,'0')).join('');
        localStorage.setItem(key,secret);
    }
    return secret;
}
async function load(fields?:{people?:string[]}){
    if(!/^[A-Z2-7]{26}$/.test(code)){
        error.value='邀请链接不完整，请从微信重新打开原链接。';return;
    }
    if(loading.value)throw new Error('正在刷新，请稍后保存。');
    loading.value=true;error.value='';
    try{
        const p=await request<Participation & {alias:string}>('aa/guest','',{...fields,action:fields?.people?'roster':fields?'charge':'open',code,device:browserKey()});
        alias.value=p.alias;
        tools.value={joined:false,inventory:false,sharing:false,finance:false,items:[],activities:[p]};
    }catch(e){
        const message=e instanceof TypeError?'网络异常，请刷新核对费用，避免重复记账。':(e as Error).message;
        if(fields)throw new Error(message);
        error.value=message;
    }finally{loading.value=false}
}
load();
</script>
<template>
    <div class="family-ui" :style="palette('#3376cf').css">
        <div class="family-panel">
            <small v-if="tools">AA 分账 · {{tools.activities[0]?.activity.parties[tools.activities[0]!.party]?.name}} · {{alias}}</small>
            <p v-if="error" role="alert">{{error}}</p>
            <button v-if="error&&!tools" @click="load()">重新打开</button>
            <p v-if="loading&&!tools">正在打开活动…</p>
            <FamilyTools v-if="tools" :tools="tools" token="" tab="AA 分账" :guest-save="load" @refresh="load()"/>
        </div>
    </div>
</template>
