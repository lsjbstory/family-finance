<script setup lang="ts">
import {ref,onUnmounted} from 'vue';
import {request} from './lib/family';
const props=defineProps<{mode:string; ticket:string}>();
const emit=defineEmits<{close:[]}>();
const timeout=window.setTimeout(()=>emit('close'),600000);
onUnmounted(()=>window.clearTimeout(timeout));
const step=ref(props.mode);
const password=ref(''),next=ref(''),confirm=ref(''),login=ref(''),nickname=ref(''),email=ref('');
const notice=ref(''),error=ref(''),busy=ref(false),temporary=ref('');
type Result={change?:boolean;temporary?:string;first?:boolean};
async function submit(){
 if(busy.value)return;
 busy.value=true;
 error.value=notice.value=temporary.value='';
 try{
  const action=step.value;
  if(['rotate','reset'].includes(action)){
   if([...next.value].length<12 || next.value!==confirm.value)throw Error('新密码至少 12 个字符，两次输入须一致。');
   if(action==='rotate' && (new TextEncoder().encode(next.value).length>72||next.value===password.value))throw Error('请换用不同的密码，最多 72 字节。');
  }
  if(action==='forgot'){
   await request('forget_password/request','',{email:email.value});
   notice.value='若邮箱已验证且已配置邮件服务，请检查收件箱和垃圾邮件。';
  }else if(action==='reset'||action==='verify'){
   await request(action==='reset'?'forget_password/reset/by_token':'verify_email/by_token',props.ticket,action==='reset'?{email:email.value,password:next.value}:{});
   step.value='done';notice.value=action==='reset'?'密码已更新，请重新登录。':'邮箱已验证。';
  }else{
   const result=await request<Result>('maintenance','',{action,password:password.value,new:next.value,username:login.value,name:nickname.value});
   if(action==='rotate')password.value=next.value;
   step.value=result.change?'rotate':'issue';
   if(result.temporary){
    temporary.value=result.temporary;
    notice.value=(result.first?'首位用户为家庭管理员，请先完成激活，再添加下一位。':'成员默认只管理自己的账户，已有成员沿用原权限。')+' 请私下告知账号、昵称和临时密码。24 小时内首次登录时设置个人密码。';
   }
  }
  next.value=confirm.value='';
 }catch(e){
  error.value=e instanceof Error && /^(新密码|请换用)/.test(e.message)?e.message:
    step.value==='forgot'?'若邮箱已验证且已配置邮件服务，请检查收件箱和垃圾邮件。':
    ['reset','verify'].includes(step.value)?'请检查邮箱、链接有效期和新密码，必要时重新申请。':
    step.value==='issue'?'请检查账号是否已占用、昵称是否已关联，或重新登录系统管理。':'请核对系统密码与部署配置。连续失败后请等一分钟。';
 }finally{busy.value=false;}
}
</script>
<template>
<form @submit.prevent="submit">
 <h2>{{ ({login:'系统管理',rotate:'修改系统密码',issue:'设置 · 家庭用户',forgot:'找回密码',reset:'重设密码',verify:'验证邮箱',done:'操作完成'} as Record<string,string>)[step] }}</h2>
 <template v-if="step==='login'">
  <small>独立维护账号 system，不参与日常记账。首次使用部署时设置的系统初始密码。</small>
  <label>系统密码<input type="password" v-model="password" required autocomplete="current-password"></label>
 </template>
 <template v-if="step==='issue'">
  <small>新家庭先创建一位家庭管理员。已有家庭可输入尚未关联的成员昵称。激活前重发会使原临时密码失效。</small>
  <label>登录账号<input v-model.trim="login" pattern="[a-zA-Z0-9_]+" maxlength="32" required autocomplete="off"></label>
  <label>成员昵称<input v-model.trim="nickname" maxlength="32" required></label>
 </template>
 <label v-if="step==='forgot'||step==='reset'">已验证邮箱<input type="email" v-model.trim="email" autocomplete="email" required></label>
 <template v-if="step==='rotate'||step==='reset'">
  <label>新密码（至少 12 个字符）<input v-model="next" type="password" minlength="12" required autocomplete="new-password"></label>
  <label>确认新密码<input v-model="confirm" type="password" required autocomplete="new-password"></label>
 </template>
 <p v-if="error" role="alert">{{error}}</p>
 <p v-if="notice" role="status">{{notice}}</p>
 <label v-if="temporary">一次性临时密码<input readonly :value="temporary" @focus="($event.target as HTMLInputElement).select()"></label>
 <button v-if="step!=='done'" :disabled="busy">{{ ({login:'进入系统管理',rotate:'保存密码',issue:'分配临时密码',forgot:'发送重置邮件',reset:'保存新密码',verify:'确认验证'} as Record<string,string>)[step] }}</button>
 <button type="button" v-if="step==='issue'" class="link" @click="step='rotate';temporary=notice=error=''">修改系统密码</button>
 <button type="button" class="link" @click="$emit('close')">{{step==='issue'?'退出系统管理':'返回登录'}}</button>
</form>
</template>
