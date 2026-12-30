import {expect, it} from 'vitest';
import {createSSRApp, h} from 'vue';
import {renderToString} from 'vue/server-renderer';
import FamilyTools from '../../FamilyTools.vue';
import FamilyRoster from '../../FamilyRoster.vue';
import type {AccessTools, Participation} from '../familyTools';

const participation:Participation={
    organizer:false,party:1,activity:{id:'41',revision:1,name:'周末游',state:'记录',charges:[],lines:[],
        parties:[{name:'甲家',people:['小甲']},{name:'乙家',people:['小乙','小小乙']}]}
};
const tools:AccessTools={activities:[participation],sharing:false,inventory:false,finance:false,joined:false,items:[]};

it('匿名邀请只显示本次参加家庭和补充入口',async()=>{
    const html=await renderToString(createSSRApp({render:()=>h(FamilyTools,{tools,token:'',tab:'AA 分账',guestSave:async()=>{}})}));
    expect(html).toContain('补充我家参加人');
    expect(html).toContain('乙家（我家）');
    expect(html).not.toContain('邀请共记');
    expect(html).not.toContain('保存为常用名单');
});
it('发起人可以从常用名单新建活动',async()=>{
    const owner={...tools,sharing:true,activities:[{...participation,organizer:true,favorite:true,party:0}]};
    const html=await renderToString(createSSRApp({render:()=>h(FamilyTools,{tools:owner,token:'',tab:'AA 分账'})}));
    expect(html).toContain('沿用名单');
    expect(html).toContain('甲家、乙家');
});
it('家庭名单以单独输入框显示，已使用的成员禁止覆盖',async()=>{
    const html=await renderToString(createSSRApp({render:()=>h(FamilyRoster,{modelValue:['小甲','小乙'],locked:1})}));
    expect(html.match(/<input /g)).toHaveLength(2);
    expect(html.match(/ readonly/g)).toHaveLength(1);
    expect(html).toContain('添加参加人');
});
