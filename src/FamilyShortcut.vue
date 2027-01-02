<script setup lang="ts">
import { ref } from 'vue';
import { family } from './lib/family';

interface Status {
    memberId:string;
    accounts: {id:string; name:string}[];
    selected: string[] | null;
    expires: number;
    suffix: string;
    active: boolean;
}
const props = defineProps<{readToken:()=>string|null; memberId:string; username:string}>();
const status = ref<Status>();
const selected = ref<string[]>([]);
const secret = ref('');
const busy = ref(false);
const error = ref('');
const confirm = ref<'issue'|'revoke'>();
const search = ref('');

async function manage(action?: 'issue'|'revoke') {
    if (busy.value) return;
    busy.value = true;
    error.value = secret.value = '';
    confirm.value = undefined;
    try {
        const token=props.readToken();
        if(!token || !props.memberId || (action && status.value?.memberId!==props.memberId)){
            throw Error('identity');
        }
        const expectedMember=props.memberId;
        if (action === 'issue') {
            const result = await family<{token:string; suffix:string; expires:number}>(token, 'shortcut', {action, expectedMember, accounts:selected.value});
            if(!props.readToken() || expectedMember!==props.memberId) throw Error('identity');
            secret.value = result.token;
            status.value = {memberId:expectedMember, accounts:status.value!.accounts, selected:[...selected.value], active:true, suffix:result.suffix, expires:result.expires};
        } else {
            if (action) await family(token,'shortcut',{action,expectedMember});
            const current = await family<Status>(token, 'shortcut');
            if(current.memberId!==expectedMember || props.memberId!==expectedMember || !props.readToken())throw Error('identity');
            // V1.1 returns null before the first grant and after revocation.
            const ids = current.selected ?? [];
            if (!Array.isArray(ids) || (current.active && !ids.length)) throw new Error('Invalid account selection');
            selected.value = current.accounts.filter(a => ids.includes(a.id)).map(a => a.id);
            status.value = current;
        }
    } catch (e) {
        status.value = undefined;
        selected.value = [];
        if(e instanceof Error && e.message==='identity'){
            error.value='登录身份与授权成员不一致或会话已结束，请重新登录后核对。';
            return;
        }
        error.value = action === 'issue'
            ? '无法确认密钥是否生成。请重新查看授权状态，若新密钥未显示，请重新生成。'
            : '无法确认授权状态，请重新查看。';
    } finally {
        busy.value = false;
    }
}
</script>
<template>
    <h3>快捷指令记支出</h3>
    <p>当前登录账号 · {{ username }}</p>
    <p v-if="error" role="alert">{{error}}</p>
    <button v-if="!status" class="link" :disabled="busy" @click="manage()">管理个人授权</button>
    <template v-else>
        <p>{{status.active ? '已授权 · 尾号 '+status.suffix+' · '+new Date(status.expires*1000).toLocaleDateString()+' 到期' : '未授权或已过期'}}</p>
        <template v-if="secret">
            <small>密钥只显示这一次。请保存到个人 Bitwarden，勿截图或分享含密钥的快捷指令。</small>
            <textarea aria-label="个人记账密钥" readonly rows="4" :value="secret" @focus="($event.target as HTMLTextAreaElement).select()"></textarea>
            <button @click="secret=''">已保存，隐藏密钥</button>
        </template>
        <template v-else-if="confirm">
            <p>{{username}} · {{confirm==='revoke'?'撤销后快捷指令将无法记账。':'仅可读取所选账户名称、支出分类和受益人并新增支出。密钥有效期一年，原密钥立即失效。'}}</p>
            <button @click="manage(confirm)">确认{{confirm==='revoke'?'撤销':'生成'}}</button>
            <button class="link" @click="confirm=undefined">取消</button>
        </template>
        <template v-else>
            <label>允许记账的账户（已选 {{selected.length}}）<input type="search" v-model.trim="search" placeholder="搜索账户"></label>
            <div class="shortcut-accounts">
                <label v-for="a in status.accounts.filter(a=>a.name.includes(search))" :key="a.id">
                    <input type="checkbox" v-model="selected" :value="a.id">{{a.name}}
                </label>
            </div>
            <small>每人一把密钥。修改账户范围后需重新生成并更新手机上的密钥。</small>
            <button :disabled="busy || !selected.length" @click="confirm='issue'">{{status.active?'重新生成':'生成密钥'}}</button>
            <button v-if="status.active" class="link" :disabled="busy" @click="confirm='revoke'">撤销授权</button>
        </template>
    </template>
</template>
<style scoped>
.shortcut-accounts { max-height: 14rem; overflow: auto; }
.shortcut-accounts label { display:flex; align-items:center; gap: .6rem; padding:.4rem; }
textarea { width:100%; overflow-wrap:anywhere; color:inherit; }
</style>
