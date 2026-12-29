<script setup lang="ts">
import { embedded } from './lib/familySettingsSession';
defineProps<{current?:string}>();
</script>
<template>
    <label v-if="embedded" class="app-switcher">
        <span>{{ current || '家庭记账' }}</span>
        <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><path d="M3 6l5 5 5-5" fill="none" stroke="currentColor" stroke-width="1.8"/></svg>
        <select aria-label="切换应用" :value="current || '记账'" @change="embedded.workspace.open(($event.target as HTMLSelectElement).value)">
            <option value="记账">家庭记账</option>
            <option value="AA 分账">AA 分账</option>
            <option v-if="embedded.workspace.inventory" value="家庭物品">家庭物品管理</option>
        </select>
    </label>
</template>
<style scoped>
.app-switcher{position:relative;display:inline-flex;align-items:center;gap:5px;white-space:nowrap;cursor:pointer;font-size:16px;font-weight:600;padding:6px}
.app-switcher select{position:absolute;inset:0;opacity:0;width:100%;height:100%;cursor:pointer}
.app-switcher:focus-within{outline:2px solid currentColor;border-radius:6px}
</style>
