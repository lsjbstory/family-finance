<script setup lang="ts">
import type { Router } from 'framework7/types';
import FamilyPanel from '@/FamilyPanel.vue';
import FamilySwitcher from '@/FamilySwitcher.vue';
const props=defineProps<{f7route:Router.Route}>();
const section=decodeURIComponent(String(props.f7route.params['section']));
</script>
<template>
    <f7-page>
        <f7-navbar>
            <f7-nav-left back-link="返回" />
            <f7-nav-title>
                <FamilySwitcher v-if="['家庭物品','AA 分账'].includes(section)" :current="section"/>
                <template v-else>{{section.startsWith('流水:')?'流水详情':section==='偏好'?'主题与登录':section}}</template>
            </f7-nav-title>
        </f7-navbar>
        <FamilyPanel :section="section" />
    </f7-page>
</template>
