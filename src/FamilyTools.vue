<script setup lang="ts">
import {computed,ref,watch,nextTick} from 'vue';
import {family,familyMinute,type Book} from './lib/family';
import {money,sum} from './lib/familyLedger';
import FamilyRoster from './FamilyRoster.vue';
import {draftParty,partyCopy,rosterValid,editCharge,type Party,shares,pairwise,type Charge,type Arrangement,type AccessTools} from './lib/familyTools';
import FamilyInventory from './FamilyInventory.vue';
import FamilySettlement from './FamilySettlement.vue';

const props=defineProps<{tools:AccessTools;token:string;book?:Book;tab:string;guestSave?:(fields:object)=>Promise<void>}>();
const emit=defineEmits<{refresh:[];exit:[]}>();
const headings={home:'AA 分账',roster:'我家参加人',create:'新建活动',join:'加入活动',trip:'费用明细',charge:'记一笔',detail:'费用详情',review:'分账核对',confirm:'确认分账',invite:'邀请共同记账',ledger:'我家的收付款'};
type Screen=keyof typeof headings;
const page=ref<Screen>(props.guestSave?'trip':'home');
const active=ref(props.guestSave?props.tools.activities[0]!.activity.id:''),error=ref(''),busy=ref(false),code=ref(''),ticket=ref(''),invite=ref(''),party=ref(0);
const directory=computed(()=>props.tools.directory??props.book?.members.map(m=>({name:m.name,id:m.id,self:m.id===props.book?.me,disabled:!!m.access?.disabled}))??[]);
const blank=():Party=>({name:'',people:['']});
const tripName=ref(''),groups=ref<Party[]>([blank(),blank()]);
const previous=computed(()=>props.tools.activities.filter(p=>p.organizer).sort((a,b)=>Number(!!b.favorite)-Number(!!a.favorite)));
const roster=ref<string[]>([]),draftRevision=ref(0),locked=ref(0);
function startTrip(parties?:Party[]){
    groups.value=parties?parties.map(partyCopy):[blank(),blank()];
    if(!parties)groups.value[0]!.people=[directory.value.find(m=>m.self)?.name||''];
    tripName.value='';show('create');
}
function reuse(e:Event){
    const select=e.target as HTMLSelectElement;
    const [a,b]=select.value.split('/').map(Number);
    const group=previous.value[a!]?.activity.parties[b!];
    if(group){
        const empty=groups.value.findIndex((g,i)=>i>0&&!g.name&&!g.people.some(Boolean));
        if(empty>=0)groups.value[empty]=partyCopy(group);
        else if(groups.value.length<50)groups.value.push(partyCopy(group));
    }
    select.value='';
}
function editRoster(){
    roster.value=[...trip.value!.parties[current.value!.party]!.people];
    locked.value=trip.value!.charges.length?roster.value.length:0;
    draftRevision.value=trip.value!.revision;
    show('roster');
}
function saveRoster(){
    if(!rosterValid(roster.value)){error.value='请为每人填写不同的姓名或昵称。';return}
    act('roster',{people:roster.value,revision:draftRevision.value});
}
function chooseInvite(i:number){
    party.value=i;invite.value='';ticket.value=trip.value?.parties[i]?.people[0]||'';
}

const index=ref<number>(),charge=ref<Charge>(),routing=ref<Arrangement[]>([]);
const today=familyMinute().slice(0,10);
const current=computed(()=>props.tools.activities.find(p=>p.activity.id===active.value));
const trip=computed(()=>current.value?.activity);
const detail=computed(()=>index.value===undefined?undefined:trip.value?.charges[index.value]);
const finance=computed(()=>props.book?.scope==='all'&&!props.book.readOnly&&props.tools.sharing);
const posted=computed(()=>props.book?.settlements?.some(r=>r.source===active.value));
const rows=computed(()=>trip.value?.parties.map((p,i)=>{
    const paid=sum(trip.value!.charges,c=>c.paidBy===i?c.amount:0);
    const share=sum(trip.value!.charges,c=>c.shares[i]!);
    return {name:p.name,paid,share,net:paid-share};
})??[]);
const mine=computed(()=>rows.value[current.value?.party??0]);
const lines=computed(()=>trip.value?.state==='记录'?routing.value:trip.value?.lines||[]);
const adjust=ref(false),panel=ref<HTMLElement>(),copied=ref(false);
function show(screen:Screen){
    error.value='';page.value=screen;
    nextTick(()=>panel.value?.scrollIntoView({block:'start'}));
}
function select(id=''){
    active.value=id;index.value=undefined;invite.value=ticket.value='';party.value=0;
    charge.value=undefined;show(id?'trip':'home');
}
watch(()=>props.tab,()=>select());
function back(){
    if(page.value==='home')emit('exit');
    else if(page.value==='trip')select();
    else if(page.value==='confirm')show('review');
    else {charge.value=undefined;show(active.value?'trip':'home')}
}
async function submit(action:string,fields:object={}){
    if(busy.value)return;
    error.value='';busy.value=true;
    try{
        if(props.guestSave){
            if(action==='charge'||action==='roster'){
                await props.guestSave(fields);
                charge.value=undefined;show('trip');
            }
            return;
        }
        const value=await family<string>(props.token,'tools',{action,...fields});
        if(action==='guestInvite'){invite.value=value;copied.value=false;return}
        if(action==='create'){
            select(value);tripName.value='';groups.value=[blank(),blank()];
        }else if(action==='join'){code.value='';select(value)}
        else {charge.value=undefined;show(action==='review'?'review':'trip')}
        emit('refresh');
    }catch(e){error.value=action==='join'?'加入失败，请核对活动码是否过期、已使用或已加入。':(e as Error).message}
    finally{busy.value=false}
}
function act(action:string,fields:object={}){
    submit(action,{id:trip.value!.id,revision:trip.value!.revision,...fields});
}
function create(){
    const parties=groups.value.map(draftParty);
    if(parties.some(p=>!p.name||!rosterValid(p.people))||new Set(parties.map(p=>p.name)).size!==parties.length){
        error.value='请填写每家的名称和参加人，家庭名称和同一家内的称呼不能重复。';return;
    }
    submit('create',{name:tripName.value,parties});
}
const bulk=ref(''),draftExact=ref<number[][]>();
const bulkCents=computed(()=>/^\d{1,9}(?:\.\d{1,2})?$/.test(bulk.value)?Math.round(Number(bulk.value)*100):null);
const allocated=computed(()=>charge.value?sum(charge.value.shares,n=>n):0);
const remaining=computed(()=>(charge.value?.amount??0)-allocated.value);
function fillAll(){
    if(bulkCents.value!==null&&charge.value?.exact){
        charge.value.exact=charge.value.exact.map(row=>row.map(()=>bulkCents.value!));
    }
}
function changeMode(e:Event){
    const mode=(e.target as HTMLSelectElement).value;
    const c=charge.value!;
    if(c.exact)draftExact.value=c.exact;
    c.included=trip.value!.parties.map(p=>[...p.people]);
    c.byPeople=mode==='people';
    if(mode==='exact')c.exact=draftExact.value??c.included.map(p=>p.map(()=>0));
    else delete c.exact;
}
function edit(i?:number){
    bulk.value='';draftExact.value=undefined;
    index.value=i;
    const a=trip.value!;
    draftRevision.value=a.revision;
    charge.value=i!=null?editCharge(a.charges[i]!,a.parties):{date:today,name:'',amount:0,paidBy:current.value!.party,payer:'',author:'',byPeople:false,included:a.parties.map(p=>[...p.people]),shares:a.parties.map(()=>0)};
    show('charge');
}
function cents(e:Event){return Math.round(Number((e.target as HTMLInputElement).value)*100)}
watch(()=>charge.value&&JSON.stringify([charge.value.amount,charge.value.byPeople,charge.value.included,charge.value.exact]),(_,old)=>{
    if(old&&charge.value&&page.value==='charge')charge.value.shares=shares(charge.value);
},{flush:'sync'});
function review(){
    routing.value=pairwise(trip.value!);adjust.value=false;show('review');
}
const invitation=computed(()=>window.location.origin+'/aa#'+invite.value);
async function copy(){
    try{await navigator.clipboard.writeText(invitation.value);copied.value=true}
    catch{error.value='请长按下方文字，复制给受邀人。'}
}
</script>
<template>
<section class="toolapp" ref="panel">
    <FamilyInventory v-if="tab==='家庭物品'&&tools.inventory" :items="tools.items" :directory="directory" :book="book" :token="token" @exit="emit('exit')" @refresh="emit('refresh')"/>
    <template v-else-if="tab==='AA 分账'">
        <FamilySettlement v-if="page==='ledger'&&book&&finance" :book="book" :token="token" :trip="current" @back="back" @saved="back();emit('refresh')"/>
        <template v-else>
            <div class="row">
                <span v-if="guestSave&&page==='trip'"/>
                <button v-else class="link" :disabled="busy" @click="back">‹ {{page==='home'&&book?.joined?'返回记账':'返回'}}</button>
                <h2>{{ page==='charge'&&index!==undefined?'编辑费用':headings[page] }}</h2>
                <button v-if="page==='home'||page==='trip'" class="link" @click="emit('refresh')">刷新</button>
                <span v-else/>
            </div>
            <p v-if="error" role="alert">{{error}}</p>
            <template v-if="page==='home'">
                <div class="choices activity-actions">
                    <button v-if="tools.sharing" @click="startTrip()">＋ 新建活动</button>
                    <button class="light" @click="show('join')">加入活动</button>
                    <button v-if="finance" class="light" @click="show('ledger')">我家的收付款</button>
                </div>
                <template v-if="previous.some(p=>p.favorite)">
                    <h3>常用同行名单</h3>
                    <button v-for="p in previous.filter(p=>p.favorite)" :key="p.activity.id" class="detail" @click="startTrip(p.activity.parties)"><span class="value-label">{{p.activity.name}}<small>{{p.activity.parties.map(g=>g.name).join('、')}}</small></span><span>沿用名单 ›</span></button>
                </template>
                <h3>我的活动</h3>
                <p v-if="!tools.activities.length">暂无活动。创建一次出游，或输入朋友发来的活动码。</p>
                <button v-for="p in tools.activities" :key="p.activity.id" class="detail" @click="select(p.activity.id)">
                    <span class="value-label">{{p.activity.name}}<small>{{p.activity.parties.length}} 家 · {{p.activity.charges.length}} 笔 · {{p.organizer?'我发起的':'我加入的'}}</small></span>
                    <span>¥{{money(sum(p.activity.charges,c=>c.amount))}}<small>{{p.activity.state}}　›</small></span>
                </button>
            </template>
            <form v-else-if="page==='join'" @submit.prevent="submit('join',{code})">
                <label>活动邀请码<input required maxlength="64" v-model.trim="code" autocapitalize="none" autocorrect="off"></label>
                <small>只加入这次活动，不加入对方家庭。</small>
                <button :disabled="busy">加入活动</button>
            </form>
            <form v-else-if="page==='create'" @submit.prevent="create">
                <label>活动名称<input required maxlength="64" v-model.trim="tripName" placeholder="例如，周末露营"></label>
                <small>每家先填一位代表即可，其他人可在微信邀请里补充。活动内所有人可见参加人的称呼，建议用昵称。</small>
                <label v-if="previous.length&&groups.length<50">从以往活动添加一家
                    <select @change="reuse"><option value="">选择已有家庭</option>
                        <optgroup v-for="(p,a) in previous" :key="p.activity.id" :label="p.activity.name"><option v-for="(g,b) in p.activity.parties" :key="b" :value="a+'/'+b" :disabled="!b">{{g.name}} · {{g.people.join('、')}}</option></optgroup>
                    </select>
                </label>
                <div class="groupbox" v-for="(g,i) in groups" :key="i">
                    <div class="row"><b>{{i?'同行家庭 '+i:'我家'}}</b><button v-if="i&&groups.length>2" class="link" type="button" @click="groups.splice(i,1)">移除</button></div>
                    <FamilyRoster v-model="g.people" :locked="0" :directory="i?undefined:directory"/>
                    <label>家庭称呼（可选）<input maxlength="32" v-model.trim="g.name" :placeholder="g.people[0]?draftParty(g).name:'默认使用代表称呼加「家」'"></label>
                </div>
                <button v-if="groups.length<50" class="light" type="button" @click="groups.push(blank())">＋ 再加一家</button>
                <button :disabled="busy">创建活动</button>
            </form>
            <template v-else-if="trip&&current">
                <template v-if="page==='trip'">
                    <div class="toolhero"><small>{{trip.name}} · {{trip.state}} · 共 {{trip.charges.length}} 笔</small>
                        <b>¥{{money(sum(trip.charges,c=>c.amount))}}</b>
                        <p v-if="mine">我家已付 ¥{{money(mine.paid)}}　我家分摊 ¥{{money(mine.share)}}</p>
                    </div>
                    <div class="choices">
                        <button v-if="trip.state==='记录'" @click="edit()">＋ 记一笔</button>
                        <button v-if="current.organizer&&trip.state==='记录'" class="light" @click="chooseInvite(1);show('invite')">邀请共记</button>
                        <button v-if="trip.charges.length" :class="{light:trip.state==='记录'}" @click="review">{{trip.state==='记录'?'算一算':'查看分账'}}</button>
                        <button v-if="trip.state==='已确认'&&finance" @click="show('ledger')">{{posted?'我家的收付款':'记入我家账本'}}</button>
                    </div>
                    <div class="groupbox">
                        <div class="row"><b>参加家庭</b><button v-if="trip.state==='记录'" class="link" @click="editRoster">补充我家参加人</button></div>
                        <p v-for="(g,i) in trip.parties" :key="i">{{g.name}}{{i===current.party?'（我家）':''}} · {{g.people.join('、')}}</p>
                        <div v-if="current.organizer" class="choices">
                            <button class="light" :disabled="busy" @click="act('favorite',{favorite:!current.favorite})">{{current.favorite?'取消常用名单':'保存为常用名单'}}</button>
                            <button class="light" @click="startTrip(trip.parties)">用此名单新建活动</button>
                        </div>
                    </div>
                    <p v-if="!trip.charges.length">还没有费用，点「记一笔」开始。</p>
                    <div v-for="(c,i) in trip.charges" :key="i" class="bill">
                        <button class="detail" @click="index=i;show('detail')"><span class="value-label">{{c.name}}<small>{{c.date}} · {{trip.parties[c.paidBy]?.name}} 付</small></span><b>¥{{money(c.amount)}}　›</b></button>
                        <button v-if="current.organizer&&trip.state==='记录'" class="link" @click="edit(i)">编辑</button>
                    </div>
                </template>
                <form v-else-if="page==='roster'" @submit.prevent="saveRoster">
                    <h3>{{trip.parties[current.party]?.name}}</h3>
                    <small>参加人称呼会显示给本次同行者，发起人可在下次活动沿用。不会加入对方的家庭账本。</small>
                    <FamilyRoster v-model="roster" :locked="locked" :directory="directory"/>
                    <small v-if="locked">已有费用时只能追加。过去的分摊不变，新费用可按人勾选。</small>
                    <button :disabled="busy">保存我家名单</button>
                </form>
                <template v-else-if="page==='detail'&&detail">
                    <div class="toolhero"><small>{{detail.date}} · {{detail.name}}</small><b>¥{{money(detail.amount)}}</b>
                        <p>{{trip.parties[detail.paidBy]?.name}} {{detail.payer}} 付款 · {{detail.author}} 录入</p></div>
                    <h3>{{detail.exact?'按指定金额分摊':detail.byPeople?'按人数分摊':'按家庭分摊'}}</h3>
                    <div class="line" v-for="(v,j) in detail.shares" :key="j">
                        <span class="value-label">{{trip.parties[j]?.name}}</span><span>¥{{money(v)}}</span>
                        <template v-if="detail.exact"><small v-for="(person,k) in detail.included[j]" :key="person" class="value-row"><span class="value-label">{{person}}</span><span>¥{{money(detail.exact[j]![k]!)}}</span></small></template>
                        <small v-else>{{detail.included[j]?.join('、')}}</small>
                    </div>
                    <button v-if="current.organizer&&trip.state==='记录'" @click="edit(index)">编辑费用</button>
                    <small v-else>{{trip.state==='已确认'?'分账已确认，费用已锁定。':trip.state==='核对'?'请组织者退回修改后再编辑。':'如需修改，请联系组织者。'}}</small>
                </template>
                <form v-else-if="page==='invite'" @submit.prevent="act('guestInvite',{party,alias:ticket})">
                    <label>受邀人属于哪一家？<select v-model="party" @change="chooseInvite(party)"><option v-for="(p,i) in trip.parties" :key="i" :value="i">{{p.name}}</option></select></label>
                    <label>怎么称呼对方？<input v-model.trim="ticket" required maxlength="32" @input="invite=''"></label>
                    <small>对方可补充所选家庭的参加人。请用朋友能访问的外网 HTTPS 地址打开系统。每人生成一条链接，在微信里单独发送。</small>
                    <button v-if="!invite" :disabled="busy">生成微信邀请链接</button>
                    <template v-else>
                        <textarea readonly :value="invitation" rows="3" aria-label="邀请链接"/>
                        <button type="button" @click="copy">{{copied?'已复制，去微信粘贴':'复制邀请链接'}}</button>
                        <small>请勿自己试点或发到群里。首位打开者须在 10 分钟内进入，无需注册。之后 30 天内可用原浏览器重新打开。</small>
                        <button type="button" class="link" @click="invite=ticket='';copied=false">邀请下一位</button>
                    </template>
                </form>
                <form v-else-if="page==='charge'&&charge" @submit.prevent="act('charge',{charge,index,revision:draftRevision})">
                    <label>日期<input type="date" required v-model="charge.date" :max="today"></label>
                    <label>用途<input required v-model.trim="charge.name"></label>
                    <label>实付金额（元）<input type="number" min="0.01" step="0.01" :value="charge.amount?charge.amount/100:''" @input="charge.amount=cents($event)" required></label>
                    <label>付款家庭<select v-model="charge.paidBy" @change="charge.payer=''"><option v-for="(p,i) in trip.parties" :key="i" :value="i">{{ p.name }}</option></select></label>
                    <label>实际付款人<select v-model="charge.payer"><option value="">只记家庭</option><option v-for="p in trip.parties[charge.paidBy]?.people" :key="p">{{ p }}</option></select></label>
                    <label>分摊方式<select :value="charge.exact?'exact':charge.byPeople?'people':'family'" @change="changeMode">
                        <option value="family">按家庭均分</option><option value="people">按人数均分</option><option value="exact">按指定金额分摊</option>
                    </select></label>
                    <template v-if="charge.exact">
                        <div class="fields">
                            <label>统一金额（元）<input v-model="bulk" inputmode="decimal" placeholder="可选，如 120"></label>
                            <button type="button" class="light" :disabled="bulkCents===null" @click="fillAll">填入所有人</button>
                        </div>
                        <small>可先填入统一金额，再修改个别人的金额。免票或不分摊填 0。</small>
                        <div class="groupbox" v-for="(row,i) in charge.exact" :key="i">
                            <div class="row"><b class="value-label">{{trip.parties[i]?.name}}</b><b>小计 ¥{{money(charge.shares[i]!)}}</b></div>
                            <label class="person-price" v-for="(v,k) in row" :key="k"><span class="value-label">{{trip.parties[i]?.people[k]}}</span>
                                <input type="number" required min="0" max="999999999.99" step="0.01" inputmode="decimal" :value="v/100" @input="row[k]=cents($event)">
                            </label>
                        </div>
                        <div class="row groupbox" aria-live="polite">
                            <span>已分摊 ¥{{money(allocated)}}</span>
                            <b>{{remaining<0?'超出':remaining>0?'待分摊':'已分摊完成'}}{{remaining?' ¥'+money(Math.abs(remaining)):''}}</b>
                        </div>
                    </template>
                    <template v-else>
                    <div v-for="(p,i) in trip.parties" :key="i">
                        <label v-if="!charge.byPeople"><input type="checkbox" :checked="!!charge.included[i]?.length" @change="charge.included[i]=charge.included[i]?.length?[]:[...p.people]">{{ p.name }}</label>
                        <template v-else>
                            <b>{{p.name}} · 已选 {{charge.included[i]?.length}} 人</b>
                            <div class="choices"><label v-for="person in p.people" :key="person"><input type="checkbox" v-model="charge.included[i]" :value="person">{{person}}</label></div>
                        </template>
                        <label>分摊额（可调整尾分）<input type="number" min="0" step="0.01" :value="(charge.shares[i]||0)/100" @change="charge.shares[i]=cents($event)"></label>
                    </div>
                    </template>
                    <div class="choices"><button :disabled="busy||charge.amount<=0||remaining!==0">保存费用</button><button type="button" class="link" @click="back">取消</button></div>
                </form>
                <template v-else-if="page==='review'">
                    <div class="toolhero" v-if="mine"><small>{{trip.name}} · 我家分摊</small><b>¥{{money(mine.share)}}</b>
                        <p>{{mine.net===0?'我家已付和分摊相等':(mine.net>0?'我家合计还要收':'我家合计还要付')+' ¥'+money(Math.abs(mine.net))}}</p></div>
                    <div class="line" v-for="p in rows" :key="p.name">
                        <span class="value-label">{{p.name}}</span><b>{{p.net>0?'收 ':p.net<0?'付 ':'已平 '}}{{money(Math.abs(p.net))}}</b>
                        <small>已付 {{money(p.paid)}} · 分摊 {{money(p.share)}}</small>
                    </div>
                    <div class="row"><h3>谁转给谁</h3><button v-if="current.organizer&&trip.state==='记录'" class="link" @click="adjust=!adjust">{{adjust?'完成调整':'调整转账'}}</button></div>
                    <template v-if="adjust">
                                        <div class="fields" v-for="(l,i) in routing" :key="i">
                        <label>付款<select v-model="l.from"><option v-for="(p,j) in trip.parties" :key="j" :value="j">{{ p.name }}</option></select></label>
                        <label>收款<select v-model="l.to"><option v-for="(p,j) in trip.parties" :key="j" :value="j">{{ p.name }}</option></select></label>
                        <input aria-label="约定金额" type="number" step="0.01" :value="l.amount/100" @change="l.amount=cents($event)">
                        <button class="link" @click="routing.splice(i,1)">移除</button>
                    </div>
                    <button class="light" @click="routing.push({from:0,to:1,amount:0})">增加安排</button>
                    </template>
                    <template v-else>
                        <p v-if="!lines.length">无需转账</p>
                        <p v-for="(l,i) in lines" :key="i" class="value-row"><span class="value-label">{{trip.parties[l.from]?.name}}</span><span>→</span><span class="value-label">{{trip.parties[l.to]?.name}}</span><span>¥{{money(l.amount)}}</span></p>
                    </template>
                    <template v-if="current.organizer">
                        <button v-if="trip.state==='记录'&&!adjust" :disabled="busy" @click="act('review',{lines:routing})">发起核对</button>
                        <div class="choices" v-if="trip.state==='核对'"><button class="light" :disabled="busy" @click="act('reopen')">退回修改</button><button @click="show('confirm')">确认分账</button></div>
                    </template>
                    <button v-if="trip.state==='已确认'&&finance" @click="show('ledger')">{{posted?'我家的收付款':'记入我家账本'}}</button>
                </template>
                <template v-else-if="page==='confirm'">
                    <h3>{{trip.name}}</h3><p>请先与大家核对。确认后费用将锁定，不会自动转钱或写入家庭账本。</p>
                    <button :disabled="busy" @click="act('confirm')">已核对，确认分账</button>
                </template>
            </template>
            <p v-else>正在加载活动…</p>
        </template>
    </template>
</section>
</template>
<style>
.family-ui .toolapp { display:grid; gap:14px; grid-template-columns:minmax(0,1fr); width:100%; margin:0; align-content:start; }
.family-ui .toolapp form { display:grid; gap:14px; margin:0; padding:0; }
.family-ui .toolapp .toolhero { background:var(--soft); padding:18px; border-radius:14px; }
.family-ui .toolapp .toolhero b { display:block; font-size:1.85rem; color:var(--brand); font-weight:600; margin:4px 0; }
.family-ui .toolapp .bill { display:flex; align-items:center; gap:4px; border-bottom:1px solid var(--border); }
.family-ui .toolapp .detail { padding:12px; background:var(--surface); border-bottom:1px solid var(--border); border-radius:0; margin:0; }
.family-ui .toolapp .bill .detail {flex:1; border:none}
.family-ui .toolapp .groupbox {padding:12px;background:var(--subtle);border-radius:12px}
.family-ui .toolapp .person-price {display:grid;grid-template-columns:minmax(0,1fr) minmax(min(100px,100%),42%);align-items:center;gap:8px;margin-top:8px}
.family-ui .toolapp .person-price input {text-align:right}
.family-ui .toolapp .fields {display:grid;gap:10px;grid-template-columns:repeat(auto-fit,minmax(min(200px,100%),1fr))}
.family-ui .toolapp [role=alert] {color:var(--brand);background:var(--soft);padding:10px}
.family-ui .toolapp button {min-height:var(--ff-row)}
.family-ui .toolapp .bill button.link {width:auto;flex-shrink:0}
</style>