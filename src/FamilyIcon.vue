<script setup lang="ts">
import { computed } from 'vue';
import type { Appearance } from './lib/family';
import { iconInfo } from './lib/familyIcon';

const props = defineProps<{ name: string; type?: string; appearance?: Appearance }>();
const info = computed(()=>iconInfo(props.name, props.type, props.appearance));
</script>

<template>
    <img v-if="appearance?.custom" class="family-icon" alt="" :src="'data:image/png;base64,'+appearance.custom">
    <i v-else class="family-icon" :class="info.icon" :style="{color:info.color}" aria-hidden="true"></i>
</template>
