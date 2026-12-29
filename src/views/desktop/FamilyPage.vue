<script setup lang="ts">
import FamilyPanel from '@/FamilyPanel.vue';
defineProps<{section:string}>();
</script>
<template>
    <main-page-layout no-navbar>
        <template #content><FamilyPanel :key="section" :section="section"/></template>
    </main-page-layout>
</template>
