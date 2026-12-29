<script setup lang="ts">
import { computed, ref } from 'vue';
import { financeRelease, familyMinute, type FamilyAccount, type Trade } from './lib/family';
import { money } from './lib/familyLedger';
import { brokerHeader,parseTrades, positions, sampleCSV, tradeTypes } from './lib/familyInvestment';

const props=defineProps<{account:FamilyAccount;month:string;admin:boolean;writable:boolean;busy:boolean}>();
const emit=defineEmits<{save:[body:object]}>();
const now=familyMinute();
const first=familyMinute(props.account.start);
const history=props.account.trades || [];
const rows=computed(()=>positions(history,props.month));
const reference=ref('');
const time=ref(now);
const code=ref('');
const product=ref<Trade['product']>('股票');
const kind=ref<Trade['kind']>('买入');
const units=ref(0);
const value=ref<number|string>('');
const cost=ref<number|string>('');
const fee=ref(0);
const hasUnits=computed(()=>!['费用','分红'].includes(kind.value));
const exchange=computed(()=>['买入','卖出'].includes(kind.value));
const preview=ref<Trade[]>([]);
const warning=ref('');
const amount=(v:number|string)=>Math.round(Number(v)*100);
const display=(v?:number)=>v===undefined?'待核对':money(v);
const template='data:text/csv;charset=utf-8,'+encodeURIComponent('\ufeff'+sampleCSV);

function save(trades:Trade[],removeRef?:string){
    emit('save',{accountId:props.account.id,revision:props.account.tradeVersion || 0,trades,removeRef});
}
function submit(){
    save([{ref:reference.value,time:time.value,code:code.value,product:product.value,kind:kind.value,
        units:hasUnits.value?units.value:0,value:amount(value.value),fee:exchange.value?amount(fee.value):0,
        cost:kind.value==='期初' && cost.value!=='' ? amount(cost.value):undefined}]);
}
async function read(event:Event){
    const input=event.target as HTMLInputElement;
    const file=input.files?.[0];
    warning.value='';
    preview.value=[];
    if(!file)return;
    try {
        if(file.size>512000) throw new Error('文件过大，请分为每份最多 500 行的小文件。');
        const records=parseTrades(await file.text());
        const seen=new Map(history.map(t=>[t.ref,t]));
        const fresh:Trade[]=[];
        for(const r of records){
            const old=seen.get(r.ref);
            if(old) {
                if((Object.keys(r) as (keyof Trade)[]).some(k=>old[k]!==r[k])) throw new Error('同一流水号对应不同内容，请核对后重新选择文件。');
                continue;
            }
            fresh.push(r);
            seen.set(r.ref,r);
        }
        preview.value=fresh;
        warning.value='共 '+records.length+' 条，跳过重复 '+(records.length-fresh.length)+' 条，待导入 '+fresh.length+' 条。';
    } catch(e) {
        warning.value=(e as Error).message;
    } finally {
        input.value='';
    }
}
</script>

<template>
    <details class="positions">
        <summary>单只持仓与成交明细（{{ rows.length }}）</summary>
        <small>{{ month ? month+' 截止' : '截至当前' }} · 明细用来解释总账。买卖、分红和费用不会重复改变账户余额。请另行核对券商总资产及负债。</small>
        <details v-if="writable">
            <summary>手工登记持仓或成交</summary>
            <form @submit.prevent="submit">
                <div class="fields">
                    <label>业务<select v-model="kind" @change="time=kind==='期初'?first:now; value=''; units=fee=0"><option v-for="k in tradeTypes" :key="k">{{ k }}</option></select></label>
                    <label>发生时间（上海时间）<input v-model="time" type="datetime-local" :min="first" :max="kind==='期初'?first:now" required></label>
                    <label>品种<select v-model="product"><option>股票</option><option>ETF</option></select></label>
                    <label>证券代码<input v-model.trim="code" required maxlength="24" placeholder="例如 SIM01"></label>
                    <label>流水号<input v-model.trim="reference" required maxlength="64" placeholder="在本账户中唯一"></label>
                    <label v-if="hasUnits">数量（股或份）<input v-model="units" required type="number" step="1" min="1"></label>
                    <label>{{ exchange?'成交总额（未扣费）':kind==='期初'||kind==='估值'?'持仓总市值':kind+'金额' }}（元）<input v-model="value" required type="number" step="0.01" :min="kind==='估值'||kind==='期初'?0:0.01"></label>
                    <label v-if="exchange">税费（元）<input v-model="fee" required type="number" min="0" step="0.01"></label>
                    <label v-if="kind==='期初'">原始剩余成本（元）<input v-model="cost" type="number" min="0" step="0.01" placeholder="未知留空"></label>
                </div>
                <small v-if="kind==='估值'">填当前全部持有数量和对应总市值。买卖后需重新估值。</small>
                <small v-if="kind==='期初'">期初按账户起记日登记。切换后的损益从当日市值起算。</small>
                <button :disabled="busy">保存持仓明细</button>
            </form>
        </details>
        <details v-if="writable">
            <summary>{{ financeRelease ? '导入交割单' : '导入虚构交割单' }}</summary>
            <a :href="template" download="虚构交割单.csv">下载虚构 CSV 模板</a>
            <small><template v-if="!financeRelease">只用虚构数据。</template>UTF-8 编码，英文逗号分隔，字段内不含逗号或引号。时间精确到分钟，同一分钟按文件顺序。金额填元，分红和费用数量填 0。期初日期须等于起记日。</small>
            <label>选择交割单<small>也可导入券商交割 CSV。表头为 {{ brokerHeader }}</small>
                    <input type="file" accept=".csv,text/csv" @change="read"></label>
            <small role="note">{{ warning }}</small>
            <div v-for="r in preview.slice(0,5)" :key="r.ref" class="line"><span class="value-label">{{ r.ref }} · {{ r.time.replace('T',' ') }} · {{ r.code }} {{ r.kind }} {{ r.units }}</span><b>{{ money(r.value) }}</b></div>
            <small v-if="preview.length>5">仅预览前五条。</small>
            <button v-if="preview.length" :disabled="busy" @click="save(preview)">确认导入 {{ preview.length }} 条</button>
        </details>
        <p v-if="!rows.length">所选期间尚无持仓明细。</p>
        <small v-else>剩余成本按移动加权平均计算。买入费计入成本，卖出费冲减实收。已实现损益仅含卖出，启用后结果含分红和单列费用。原始成本未知不推算。</small>
        <details v-for="p in rows" :key="p.product+p.code" class="holding">
            <summary><span class="value-label">{{ p.product }} · {{ p.code }} · {{ p.units ? p.units+' 股或份':'已清仓' }}</span><b>启用后 {{ display(p.change) }}</b></summary>
            <div class="fields">
                <div>市值 <b>{{ display(p.value) }}</b><small v-if="p.marked && p.units">最近估值 {{ p.marked.slice(0,10) }}</small></div>
                <div>剩余成本 <b>{{ display(p.remaining) }}</b></div>
                <div>浮动损益 <b>{{ display(p.floating) }}</b></div>
                <div>已实现损益 <b>{{ display(p.realized) }}</b></div>
                <div>分红 <b>{{ money(p.dividends) }}</b></div>
                <div>单列费用 <b>{{ money(p.expenses) }}</b></div>
            </div>
            <div v-for="r in p.history" :key="r.ref" class="line">
                <div>
                    <div class="value-row"><span class="value-label">{{ r.time.replace('T',' ') }} · {{ r.kind }} {{ r.units || '' }}</span><b>{{ money(r.value) }}</b></div>
                    <small>流水号 {{ r.ref }} · 税费 {{ money(r.fee) }}<template v-if="r.kind==='期初'"> · 原始成本 {{ display(r.cost) }}</template></small>
                    <details v-if="admin && writable"><summary>移除这条明细</summary><button :disabled="busy" @click="save([],r.ref)">确认移除</button></details>
                </div>
            </div>
        </details>
    </details>
</template>
