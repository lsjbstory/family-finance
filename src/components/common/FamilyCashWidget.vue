<script setup lang="ts">
import {computed,ref} from 'vue';
import {embedded} from '@/lib/familySettingsSession';
import {availableCash,money} from '@/lib/familyLedger';
const props=defineProps<{loading?:boolean}>();
const hidden=ref(true);
const funds=computed(()=>!props.loading&&embedded?.workspace?availableCash(embedded.workspace.accounts):undefined);
</script>
<template>
    <div class="family-funds" v-if="funds">
        <button type="button" @click="hidden=!hidden">家庭可用资金 · {{ hidden?'显示':'隐藏' }}</button>
        <strong>{{ hidden?'••••••':'¥ '+money(funds.total) }}</strong>
        <small v-if="!hidden">日常现金 {{ money(funds.daily) }} · 可用理财 {{ money(funds.confirmed) }}</small>
        <small v-if="funds.incomplete">部分理财可用额待确认</small>
    </div>
</template>
<style scoped>
.family-funds{padding:1rem;display:grid;align-content:center;gap:.25rem;border-radius:1rem;background:rgba(128,128,128,.12);overflow-wrap:anywhere;min-height:8rem}
.family-funds strong{font-size:1.4rem}
.family-funds button{text-align:start;color:inherit}
</style>
