<script setup lang="ts">
import { APPLICATION_LOGO_PATH } from './consts/asset';
import FamilyAccess from './FamilyAccess.vue';
import AuthIllustration from './components/desktop/AuthIllustration.vue';
import { computed, defineAsyncComponent, nextTick, ref } from 'vue';
import { family, familyBrand, financeRelease, request, signIn, SecondFactor, type Book } from './lib/family';
import { remember, remembered, embedded, sameLogin, activate, settingsSession } from './lib/familySettingsSession';
import { seed, palette, presets } from './lib/familyTheme';
import { familyWorkspace } from './lib/familyNative';
import type { UserProfileResponse } from './models/user';
import type { AccessTools } from './lib/familyTools';
const FamilyTools=defineAsyncComponent(()=>import('./FamilyTools.vue'));
const toolAccess=ref<AccessTools>();
const toolTab=ref('');
const sessions = ref<string[]>([]);
const token = computed(() => sessions.value[0] || '');
const book = ref<Book>();
const busy = ref(false);
const error = ref(sessionStorage.getItem('family.loginNotice')||'');
sessionStorage.removeItem('family.loginNotice');
const register = ref(false);
const nickname=ref('');
const mailLink=location.hash.match(/^#\/(resetpassword|verify_email)\?(.+)$/);
const mailToken=new URLSearchParams(mailLink?.[2]||'').get('token')||'';
const accessPage=ref(mailToken?(mailLink?.[1]==='resetpassword'?'reset':'verify'):'');
if(mailToken) history.replaceState(null,'','/');
const username = ref('');
const password = ref('');
const code = ref('');
const emit=defineEmits<{ready:[mobile:boolean]}>();
const stay=ref(false);
const demoLogin=ref(false);
const ticket=ref('');
const passcode=ref('');
const recovery=ref(false);
const brand=familyBrand;
const styles=computed(()=>palette(seed.value,matchMedia('(prefers-color-scheme: dark)').matches).css);
const layoutMode=()=>sessionStorage.getItem('family.mode') || (matchMedia(
    '(max-width: 760px), (pointer: coarse) and (max-height: 540px), ' +
    '(pointer: coarse) and (orientation: landscape) and (max-width: 1000px) and (max-height: 720px)'
).matches?'mobile':'desktop');

async function load(expected=''){
    const profile=await request<UserProfileResponse>('v1/users/profile/get',token.value);
    if(!profile?.username || (expected && !sameLogin(expected,profile.username))){
        throw Error('返回的个人信息与登录账号不一致，已停止进入账本。请重新登录。');
    }
    const rights=await family<AccessTools>(token.value,'tools',{action:'list'});
    const data=rights.finance||!rights.joined?await family<Book>(token.value,'book'):undefined;
    if (rights.joined) {
        seed.value=rights.themeColor || presets[0];
        if (!demoLogin.value && !rights.themeColor) {
            const legacy=localStorage.getItem('family.theme');
            if (legacy && /^#[0-9a-f]{6}$/i.test(legacy)) {
                await family(token.value,'tools',{action:'theme',themeColor:legacy});
                seed.value=legacy;
                localStorage.removeItem('family.theme');
            }
        }
    }
    toolAccess.value=rights;
    book.value=data;
    if(!rights.joined)return;
    if(!rights.finance){
        if(!toolTab.value || !rights.inventory)toolTab.value=rights.inventory?'家庭物品':'AA 分账';
        if(stay.value)remember(token.value);
        return;
    }
    if(!data?.joined)throw new Error('无法打开家庭账本。');
    const mobile=layoutMode()==='mobile';
    const workspace=familyWorkspace(data,section=>{
        if(section==='退出'){void logout();return;}
        if(section==='切换'){
            const t=session.readToken();
            if(!t || session.protected){void logout();return;}
            sessionStorage.setItem('family.mode',mobile?'desktop':'mobile');
            sessionStorage.setItem('family.transfer',t);
            if(demoLogin.value)sessionStorage.setItem('family.demo','1');
            location.replace('/?switch');
            return;
        }
        session.navigate(section);
    },rights.inventory);
    const session=settingsSession(token.value,profile,workspace,demoLogin.value);
    activate(session);
    if(stay.value && !demoLogin.value)remember(token.value);
    document.addEventListener('visibilitychange',async()=>{
        const t=session.readToken();
        if(document.hidden || !t)return;
        try{
            const latest=await family<AccessTools>(t,'tools',{action:'list'});
            seed.value=latest.themeColor||presets[0];
        }catch{ /* Session validity is checked on the next authenticated request. */ }
    });
    emit('ready',mobile);
}
async function logout(){
    const t=embedded?.readToken()||token.value;
    embedded?.close();
    sessionStorage.removeItem('family.transfer');
    if(remembered()===t)remember(null);
    const all=[t,...sessions.value.slice(1)];
    sessions.value=[];
    try{await Promise.allSettled(all.filter(Boolean).map(v=>request('logout',v)));}
    finally{location.replace('/');}
}
async function run(work: () => Promise<void>): Promise<void> {
    if (busy.value) return;
    busy.value = true;
    error.value = '';
    try {
        await work();
    } catch (e) {
        error.value = e instanceof TypeError ? '暂时连接不上服务，请刷新核对结果。' : (e as Error).message;
        if(!token.value && !register.value)password.value='';
        nextTick(() => document.querySelector('[role=alert]')?.scrollIntoView({ block: 'nearest' }));
    } finally {
        busy.value = false;
    }
}
function login(): void {
    run(async () => {
        try {
            if (ticket.value) {
                const result = await request<{token:string}>(recovery.value ? '2fa/recovery' : '2fa/authorize',ticket.value,
                    recovery.value ? {recoveryCode:passcode.value} : {passcode:passcode.value});
                sessions.value = [result.token];
             } else {
 if(register.value&&financeRelease){
  if([...password.value].length<12)throw Error('密码至少需要 12 个字符。');
  if(code.value===password.value)throw Error('请设置与临时密码不同的个人密码。');
  if(code.value.startsWith('T.')&&!nickname.value)throw Error('请输入系统管理员分配的成员昵称。');
 }
 sessions.value=[await signIn(username.value,password.value,register.value,code.value,nickname.value)];
 }
        } catch (e) {
            if (!(e instanceof SecondFactor)) throw e;
            ticket.value = e.ticket;
            password.value = '';
            return;
        }
        ticket.value = passcode.value = '';
        recovery.value = false;
        const expected=username.value;
        password.value = code.value = '';

        demoLogin.value=false;
        try {
            await load(expected);
            username.value='';
        } catch(e) {
            const failed=token.value;
            sessions.value=[];
            book.value=undefined;
            toolAccess.value=undefined;
            if(failed)void request('logout',failed).catch(()=>{});
            throw e;
        }
    });
}
const transfer=sessionStorage.getItem('family.transfer');
sessionStorage.removeItem('family.transfer');
demoLogin.value=!!transfer&&sessionStorage.getItem('family.demo')==='1';
sessionStorage.removeItem('family.demo');
const previous=transfer||remembered();
if(previous&&!mailToken&&!error.value)run(async()=>{
    sessions.value=[previous];
    stay.value=remembered()===previous;
    try { await load(); }
    catch(e){
        sessions.value=[];
        book.value=undefined;toolAccess.value=undefined;
        if(!(e instanceof TypeError) && stay.value)remember(null);
        throw e;
    }
});
</script>

<template>
    <div class="family-ui">
    <main :aria-busy="busy" :style="styles">
        <header>
            <button class="logo"><img :src="APPLICATION_LOGO_PATH" alt="" width="36" height="36">{{ brand }}</button>
            <small class="notice">家庭财务管理 · V1.3</small>

            <button v-if="token" class="link" @click="logout">退出登录</button>
        </header>
        <p v-if="error" role="alert">{{error}}</p>
        <div v-if="token && toolAccess && !toolAccess.finance" class="choices">
            <button v-if="toolAccess.inventory" :class="{light:toolTab!=='家庭物品'}" @click="toolTab='家庭物品'">家庭物品</button>
            <button :class="{light:toolTab!=='AA 分账'}" @click="toolTab='AA 分账'">AA 分账</button>
        </div>
        <FamilyTools v-if="token&&toolAccess&&toolTab" :tools="toolAccess" :tab="toolTab" :token="token" :book="book" @refresh="run(()=>load())" @exit="toolTab=''" />
        <div v-else-if="!token" class="welcome">
            <AuthIllustration :variant="ticket?'unlock':register?'signup':'login'" />
            <FamilyAccess v-if="accessPage" :mode="accessPage" :ticket="mailToken" @close="accessPage=''; error=''" />
            <form v-else @submit.prevent="login()">
                <template v-if="ticket">
                    <h2>两步验证</h2>
                    <label>{{ recovery ? '恢复码' : '动态验证码' }}<input v-model.trim="passcode" required autocomplete="one-time-code" :inputmode="recovery?'text':'numeric'"></label>
                    <button :disabled="busy">验证并登录</button>
                    <button type="button" class="link" @click="recovery=!recovery;passcode=''">{{ recovery ? '使用动态验证码' : '使用恢复码' }}</button>
                    <button type="button" class="link" @click="ticket=passcode=error='';recovery=false">返回登录</button>
                </template>
                <template v-else>
                <h2>{{ register ? '首次登录 · 设置个人密码' : '独立账号登录' }}</h2>
                <template v-if="financeRelease && register">
                    <small>使用管理员分配的账号、昵称和临时密码。原有安装码和家庭邀请码仍可使用。</small>
                    <label>临时密码、安装码或邀请码<input type="password" v-model.trim="code" autocomplete="one-time-code" required minlength="20" maxlength="64" autocapitalize="none" autocorrect="off"></label>
                </template>
                <label>账号名<input v-model.trim="username" autocapitalize="none" autocorrect="off" autocomplete="username" required maxlength="32" pattern="[a-zA-Z0-9_]+" placeholder="使用字母、数字或下划线"></label>
                <label v-if="register&&financeRelease">成员昵称<input v-model.trim="nickname" maxlength="32" placeholder="与管理员设置一致"></label>
                <label>{{ register&&financeRelease?'个人新密码（至少 12 位）':'密码' }}<input v-model="password" type="password" :autocomplete="register?'new-password':'current-password'" :minlength="financeRelease && register ? 12 : 6" maxlength="128" required :placeholder="register ? '请使用至少 12 位的独立密码' : '请输入密码'"></label>
                <label><input v-model="stay" type="checkbox">在这台个人设备上保持登录</label>
                <button :disabled="busy">{{ register ? '注册并登录' : '登录' }}</button>
                <button type="button" class="link" @click="register = !register; error = ''; password = code = ''">{{ register ? '已有账号，去登录' : '首次登录或受邀注册' }}</button>
                <div class="choices" v-if="financeRelease&&!register">
                    <button type="button" class="link" @click="accessPage='forgot';error=password=''">忘记密码</button>
                    <button type="button" class="link" @click="accessPage='login';error=password=''">系统管理</button>
                </div>
                </template>
            </form>
        </div>

        <small v-if="busy" role="status">正在打开…</small>
        <button v-if="error && token" class="link" @click="run(load)">重试</button>
    </main>
    </div>
</template>
