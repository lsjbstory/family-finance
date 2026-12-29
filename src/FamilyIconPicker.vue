<script setup lang="ts">
import { computed, ref } from 'vue';
import { ALL_ACCOUNT_ICONS, ALL_CATEGORY_ICONS } from './consts/icon';
import { financeRelease, request, type Appearance } from './lib/family';
import { iconInfo } from './lib/familyIcon';
import FamilyIcon from './FamilyIcon.vue';

const props = defineProps<{ token: string; name: string; type?: string }>();
const badge = defineModel<Appearance>();
const icons = computed(()=>props.type ? ALL_ACCOUNT_ICONS : ALL_CATEGORY_ICONS);
const color = computed(()=>iconInfo(props.name,props.type,badge.value).color);
const custom = ref(false);
const images = ref<string[]>([]);
const message = ref('');
const picker = ref<HTMLDetailsElement>();
async function library() {
    custom.value = true;
    message.value = '正在载入…';
    try {
        const list = await request<{items:{originalUrl:string}[]}>('v1/custom_icons/list',props.token);
        images.value = (list.items || []).map(item=>new URL(item.originalUrl,location.origin))
            .map(url=>url.pathname+url.search);
        message.value = images.value.length ? '将所选图标的副本保存到家庭账本。' : '可在头像 → 设置 → 自定义图标中维护个人图库，或直接选择图片。';
    } catch {
        message.value = '个人图库暂时不可用，可直接选择图片。';
    }
}
function choose(icon: string, image?: HTMLImageElement) {
    let data: string | undefined;
    if (image) {
        if (!image.naturalWidth) return;
        const canvas = document.createElement('canvas');
        canvas.width = canvas.height = 96;
        const scale = 96 / Math.max(image.naturalWidth,image.naturalHeight);
        const w = image.naturalWidth*scale, h = image.naturalHeight*scale;
        canvas.getContext('2d')!.drawImage(image,(96-w)/2,(96-h)/2,w,h);
        data = canvas.toDataURL('image/png').split(',')[1];
    }
    badge.value = { icon, color:color.value.slice(1), custom:data };
    picker.value!.open = false;
}
async function upload(event: Event) {
    const file = (event.target as HTMLInputElement).files?.[0];
    if (!file) return;
    if (!['image/png','image/jpeg','image/webp'].includes(file.type) || file.size>1048576) {
        message.value = '请选择 1 MB 以内的 PNG、JPEG 或 WebP 图片。';
        return;
    }
    const image = new Image();
    image.src = URL.createObjectURL(file);
    try {
        await image.decode();
        choose('0',image);
    } catch {
        message.value = '无法读取这张图片。';
    } finally {
        URL.revokeObjectURL(image.src);
    }
}
</script>

<template>
    <div class="badge-field">
        <details ref="picker">
            <summary><FamilyIcon :name="name" :type="type" :appearance="badge" />{{ type ? '账户图标' : '分类图标' }}</summary>
            <div class="choices">
                <button type="button" :class="{light:custom}" @click="custom=false">系统图标</button>
                <button type="button" :class="{light:!custom}" @click="library">自定义图标</button>
                <button type="button" class="link" @click="badge={icon:'0',color:''}">恢复默认</button>
            </div>
            <div v-if="!custom" class="badge-grid">
                <button v-for="(item,id) in icons" :key="id" type="button" :aria-label="'图标 '+id" :aria-pressed="badge?.icon===id" @click="choose(String(id))">
                    <i :class="item.icon" :style="{color}"></i>
                </button>
            </div>
            <template v-else>
                <small>{{ message }}</small>
                <div v-if="images.length" class="badge-grid">
                    <button v-for="(url,i) in images" :key="url" type="button" :aria-label="'个人图标 '+(i+1)" @click="choose('0',($event.currentTarget as HTMLElement).querySelector('img')!)"><img :src="url" alt=""></button>
                </div>
                <label>选择本地图片<input type="file" accept="image/png,image/jpeg,image/webp" @change="upload"></label>
                <small><template v-if="!financeRelease">请只用虚构图片。</template>保存后有权查看此项的家人可见。</small>
            </template>
        </details>
        <label v-if="!badge?.custom">图标颜色 <input type="color" :value="color" @input="badge={icon:badge?.icon || '0',color:($event.target as HTMLInputElement).value.slice(1)}"></label>
    </div>
</template>
