<script setup lang="ts">
import { ref } from 'vue';
import { family } from './lib/family';

interface Summary {
    Date: string; Assets: string; Debts: string; Net: string;
    Problems: string[] | null; Preview: string; Saved: boolean; Future: boolean;
    Skipped: number; Plans: number; Parents: number; Children: number;
    Hidden:number; Reused: number; Existing: number; Accounts: string[]; Classes: string[];
}
const props = defineProps<{token: string}>();
const emit = defineEmits<{refresh: []}>();
const busy = ref(false);
const checked = ref(false);
const tidy=ref(true);
const result = ref<Summary>();
const message = ref('');
let encoded = '';

async function choose(event: Event) {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    if (!file || busy.value) return;
    input.value = '';
    checked.value = false;
    result.value = undefined;
    encoded = '';
    message.value = '';
    if (!/\.xlsx$/i.test(file.name) || !file.size || file.size > 2 * 1024 * 1024) {
        message.value = '请选择 2 MB 以内的 .xlsx 模板。';
        return;
    }
    busy.value = true;
    try {
        const data = new Uint8Array(await file.arrayBuffer());
        for (let i = 0; i < data.length; i += 12288) {
            encoded += btoa(String.fromCharCode(...data.subarray(i, i + 12288)));
        }
        result.value = await family<Summary>(props.token,'opening',{ file: encoded, tidy:tidy.value });
        if (result.value.Problems?.length || result.value.Future) encoded = '';
    } catch {
        message.value = '未能预览，请确认登录状态和文件格式，再重新选择。';
        encoded = '';
    } finally {
        busy.value = false;
    }
}
async function confirmImport() {
    const preview = result.value?.Preview;
    if (!checked.value || busy.value || !preview || !encoded || result.value?.Future) return;
    busy.value = true;
    try {
        result.value = await family<Summary>(props.token,'opening',{ file: encoded, tidy:tidy.value, confirm: preview });
        if (result.value.Saved) emit('refresh');
    } catch {
        result.value = undefined;
        message.value = '未收到导入成功确认。请先刷新账户核对结果，再重新预览，避免重复提交。';
        emit('refresh');
    } finally {
        encoded = '';
        checked.value = false;
        busy.value = false;
    }
}
</script>

<template>
    <details class="opening">
        <summary>Excel 期初建账</summary>
        <p>先在成员与权限中补齐真实姓名。Excel「导入设置」和「期初采集」归属填写真实姓名，共有账户填“家庭共同”。选择文件后只预览，确认后才写入。</p>
        <label><input type="checkbox" v-model="tidy" :disabled="busy" @change="result=undefined;encoded='';checked=false">首次建账时隐藏表格以外的未使用默认分类</label>
        <small>仅适用于还没有账户、预设分类未经修改的账本。导入后仍可在分类设置中恢复。</small>
        <label>选择 FF-OPEN-1 模板
            <input type="file" accept=".xlsx" :disabled="busy" @change="choose">
        </label>
        <p v-if="busy" role="status">正在处理，请稍候…</p>
        <p v-if="message" role="alert">{{ message }}</p>
        <template v-if="result">
            <div v-if="result.Problems?.length" role="alert">
                <strong>本次未写入，请修改后重新选择文件</strong>
                <ul><li v-for="(item,i) in result.Problems" :key="i">{{ item }}</li></ul>
                <small v-if="result.Problems.length >= 100">仅显示前 100 项。</small>
            </div>
            <template v-else>
                <strong role="status">{{ result.Saved ? '已成功导入' : '预览 · 尚未写入' }} · {{ result.Date }}</strong>
                <p>本批 {{ result.Accounts.length }} 个账户，{{ result.Plans }} 笔分期，跳过 {{ result.Skipped }} 行暂不建项目。</p>
                <dl>
                    <div><dt class="value-label">资产</dt><dd>¥ {{ result.Assets }}</dd></div>
                    <div><dt class="value-label">负债</dt><dd>¥ {{ result.Debts }}</dd></div>
                    <div><dt class="value-label">净资产</dt><dd>¥ {{ result.Net }}</dd></div>
                </dl>
                <p>一级分类 {{ result.Parents }} 个，二级分类 {{ result.Children }} 个。其中 {{ result.Reused }} 个同路径分类沿用原设置。保留已有 {{ result.Existing }} 个账户。{{result.Saved?"已隐藏":"将隐藏"}} {{result.Hidden||0}} 个默认分类。</p>
                <details><summary>核对账户、归属及金额</summary>
                    <ul><li v-for="a in result.Accounts" :key="a" class="value-row" :title="a">
                        <span class="value-label">{{ a.slice(0,a.lastIndexOf(' · ')) }}</span><span>{{ a.slice(a.lastIndexOf(' · ')+3) }}</span>
                    </li></ul>
                </details>
                <details><summary>核对分类</summary><ul><li v-for="c in result.Classes" :key="c">{{ c }}</li></ul></details>
                <p v-if="result.Future">尚未到期初日。请在 {{ result.Date }} 当天或之后重新选择文件。</p>
                <template v-else-if="!result.Saved">
                    <label><input v-model="checked" type="checkbox" :disabled="busy">已确认备份，并核对本批账户、期初金额和分类。导入后期初不能直接修改。</label>
                    <button type="button" :disabled="!checked || busy" @click="confirmImport">确认导入 {{ result.Accounts.length }} 个账户及分类</button>
                </template>
            </template>
        </template>
    </details>
</template>

<style scoped>
.opening { margin: 12px 0; padding: 14px; border: 1px solid var(--border); border-radius: 12px; overflow-wrap: anywhere; min-width: 0; }
summary { cursor: pointer; color: var(--brand); font-weight: 600; padding: 6px 0; }
label, strong, p, dl { display: block; margin: 12px 0; line-height: 1.6; }
dl { background: var(--soft); padding: 10px; border-radius: 8px; }
dl div { display: flex; gap: 8px; }
dd { margin: 0; font-variant-numeric: tabular-nums; font-weight: 600; }
ul { max-height: 18rem; overflow: auto; padding-left: 1.25rem; line-height: 1.8; }
input[type=file] { max-width: 100%; }
</style>
