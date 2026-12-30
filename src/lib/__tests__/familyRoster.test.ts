import {describe,it,expect} from 'vitest';
import {draftParty, editCharge, partyCopy, rosterValid, shares, type Charge} from '../familyTools';

describe('AA 名单与分摊',()=>{
    it('只需家庭代表，不复制身份或邀请凭证',()=>{
        expect(draftParty({name:'',people:['小周']})).toEqual({name:'小周家',people:['小周']});
        const original={name:'甲家',people:['小甲'],ticket:'旧活动',id:1};
        const next=partyCopy(original);
        next.people.push('小乙');
        expect(next).toEqual({name:'甲家',people:['小甲','小乙']});
        expect(original.people).toEqual(['小甲']);
    });
    it('拒绝重名、空白和超长的参加人',()=>{
        for(const row of [[],[''],['  '],['甲','甲'],['甲'.repeat(33)]])expect(rosterValid(row)).toBe(false);
        expect(rosterValid(['甲','乙'])).toBe(true);
    });
    const parties=[{name:'甲家',people:['甲']},{name:'乙家',people:['乙','小乙','客人']}];
    const c:Charge={date:'2026-12-01',name:'门票',amount:300,paidBy:0,payer:'甲',author:'甲',byPeople:false,exact:[[180],[120,0]],included:[['甲'],['乙','小乙']],shares:[180,120]};
    it('编辑旧费用时新成员初始分摊为零，原费用不改',()=>{
        const edited=editCharge(c,parties);
        expect(edited.exact).toEqual([[180],[120,0,0]]);
        expect(shares(edited)).toEqual([180,120]);
        expect(c.included[1]).toEqual(['乙','小乙']);
        expect(c.exact![1]).toEqual([120,0]);
    });
    it('不同日期可选不同的人，按人和按家庭都保留总金额',()=>{
        const charge=editCharge(c,parties);
        delete charge.exact;
        charge.byPeople=true;
        expect(shares(charge)).toEqual([75,225]);
        charge.included[1]=['乙','客人'];
        expect(shares(charge)).toEqual([100,200]);
        charge.byPeople=false;
        expect(shares(charge)).toEqual([150,150]);
    });
});
