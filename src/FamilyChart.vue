<script setup lang="ts">
import { computed, ref } from 'vue';
import VChart from 'vue-echarts';
import { use, type EChartsCoreOption } from 'echarts/core';
import { GridComponent, TooltipComponent, RadarComponent } from 'echarts/components';
import { BarChart, LineChart, PieChart, RadarChart, ScatterChart } from 'echarts/charts';
import { SVGRenderer } from 'echarts/renderers';
import { theme } from './lib/familyTheme';
import { familyMinute, type Entry } from './lib/family';
import { day, delta, invested, money, ratio, sum, type Report } from './lib/familyLedger';

use([GridComponent, TooltipComponent, RadarComponent, BarChart, PieChart, LineChart, RadarChart, ScatterChart, SVGRenderer]);
type Group = { title:string; amount:number; lines:{entry:Entry;amount:number}[] };
const props=defineProps<{page:string;month:string;view:Report;blocks:{title:string;groups:Group[]}[];
    allocationRows:{name:string;value:number}[];onlyInvest:boolean}>();
const charts=['横向柱状图','饼图','折线图','雷达图','散点图'];
const chart=ref('横向柱状图');
const side=ref(1);
const allocation=computed(()=>props.page==='资产配置表');
const balance=computed(()=>props.page==='资产负债表');
const flow=computed(()=>!balance.value && !allocation.value);
const categories=computed(()=>flow.value ? props.blocks.map(b=>b.title) : balance.value ? ['负债','资产'] : []);
const temporal=computed(()=>chart.value==='折线图' || chart.value==='散点图');
const positiveOnly=computed(()=>chart.value==='饼图' || chart.value==='雷达图');
const data=computed(()=>{
    if (allocation.value) return props.allocationRows.filter(r=>r.value);
    if (balance.value) return props.view.accounts.filter(a=>side.value?a.end>0:a.end<0).map(a=>({name:a.name,value:Math.abs(a.end)}));
    return props.blocks[side.value]!.groups.map(g=>({name:g.title,value:g.amount}));
});
const groups=computed(()=>{
    const rows=data.value.filter(r=>!positiveOnly.value || r.value>0).sort((a,b)=>b.value-a.value);
    return rows.length>8 ? [...rows.slice(0,7),{name:'其他 '+(rows.length-7)+' 项',value:sum(rows.slice(7),r=>r.value)}] : rows;
});
const denominator=computed(()=>sum(groups.value,r=>r.value));
const points=computed(()=>{
    const values=new Map<string,number>();
    const daily=!!props.view.from && Date.parse(props.view.through)-Date.parse(props.view.from)<=93*86400000;
    const key=(date:string)=>date.slice(0,daily?10:7);
    const dates=new Set<string>();
    if (flow.value) {
        for (const g of props.blocks[side.value]!.groups) for (const r of g.lines) {
            const date=key(day(r.entry));
            values.set(date,(values.get(date)||0)+r.amount);
            dates.add(date);
        }
        if(chart.value==='散点图') return props.blocks[side.value]!.groups.flatMap(g=>g.lines.map(l=>({name:day(l.entry),value:l.amount}))).sort((a,b)=>a.name.localeCompare(b.name));
    } else {
        const list=props.view.accounts.filter(a=>!allocation.value || !props.onlyInvest || invested.includes(a.type));
        const end=key(props.view.through<familyMinute()?props.view.through:familyMinute());
        dates.add(end);
        for (const a of list) {
            const start=key(familyMinute(a.start));
            dates.add(start<key(props.view.from)?key(props.view.from):start);
            for (const e of a.rows) dates.add(key(day(e)));
        }
        for (const date of dates) {
            const sign=allocation.value || side.value ? 1 : -1;
            values.set(date,sum(list,a=>key(familyMinute(a.start))>date ? 0 :
                Math.max(0,sign*(a.end-sum(a.rows,e=>key(day(e))>date?delta(e,a.id):0)))));
        }
    }
    return [...dates].sort().map(name=>({name,value:values.get(name)!}));
});
const caption=computed(()=>!temporal.value ? positiveOnly.value ? '按正数项目展示，合计 '+money(denominator.value)+' 元。负数和退款仍计入下方报表。' : '按金额排序，含退款抵减。'
    : flow.value && chart.value==='散点图' ? '每个点代表一笔明细，横轴为日期，纵轴为金额。' :
        (props.month?'按日':'按月')+(flow.value?'合计，仅列有记录的日期。':'显示期末余额，列出起点、变动和截止日。'));
const colors=computed(()=>theme.value.charts);
const option=computed<EChartsCoreOption>(()=>{
    const rows=groups.value;
    const base={color:colors.value,animation:false,tooltip:{renderMode:'richText',confine:true},textStyle:{fontFamily:'system-ui'}};
    if(chart.value==='饼图') return {...base,series:[{type:'pie',radius:['42%','80%'],label:{show:false},itemStyle:{borderWidth:2,borderColor:'#fff'},data:rows.map(r=>({name:r.name,value:r.value/100}))}]};
    if(chart.value==='雷达图') return {...base,radar:{radius:'68%',indicator:rows.map((_,i)=>({name:String(i+1),max:rows[0]!.value/100}))},
        series:[{type:'radar',areaStyle:{opacity:0.3},data:[{value:rows.map(r=>r.value/100)}]}]};
    const time=temporal.value;
    const list=time?points.value:rows;
    const names=time ? [...new Set(list.map(v=>v.name))] : list.map((_,i)=>String(i+1));
    const category={type:'category',inverse:!time,data:names,axisLabel:{hideOverlap:true,formatter:(v:string)=>time&&v.length===10?v.slice(5):v}};
    const value={type:'value',splitNumber:4,axisLabel:{hideOverlap:true,formatter:(v:number)=>Intl.NumberFormat('zh-CN',{notation:'compact'}).format(v)}};
    return {...base,grid:{top:16,left:8,right:16,bottom:12,containLabel:true},xAxis:time?category:value,yAxis:time?value:category,
        series:[{type:time?chart.value==='散点图'?'scatter':'line':'bar',barMaxWidth:22,symbolSize:8,
            data:list.map((r,i)=>time?[r.name,r.value/100]:{name:r.name,value:r.value/100,itemStyle:{color:colors.value[i],borderRadius:4}})}]};
});
</script>

<template>
    <div class="chart">
        <div class="row">
            <div class="choices">
                <button v-for="s in charts" :key="s" :class="{light:chart!==s}" :aria-pressed="chart===s" @click="chart=s">{{ s }}</button>
            </div>
            <select v-if="categories.length" v-model="side" aria-label="图表口径"><option v-for="(s,i) in categories" :key="s" :value="i">{{ s }}</option></select>
        </div>
        <p v-if="!(temporal?points:groups).length">当前范围没有可绘制的数据。</p>
        <p v-else-if="chart==='雷达图' && groups.length<3">雷达图需要至少三个正数项目，请调整月份或图表口径。</p>
        <template v-else>
            <div :class="{'chart-grid':!temporal}">
                <VChart class="plot" :aria-label="page+chart" :init-options="{renderer:'svg'}" :option="option" :update-options="{notMerge:true}" autoresize />
                <div v-if="!temporal" class="legend">
                    <div v-for="(g,i) in groups" :key="i"><span class="value-label"><i :style="{background:colors[i]}"></i>{{ i+1 }}　{{ g.name }}</span><b>{{ money(g.value) }} {{ chart==='饼图'?ratio(g.value,denominator):'' }}</b></div>
                </div>
            </div>
            <small>{{ caption }}</small>
        </template>
    </div>
</template>
