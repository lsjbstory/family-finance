import { describe, expect, it } from 'vitest';
import type { Book, Entry, FamilyAccount, Trade } from '../family';
import { report } from '../familyLedger';
import { investmentPeriod, parseTrades, positions, sampleCSV } from '../familyInvestment';

const trade=(kind:Trade['kind'],units:number,value:number,fee=0):Trade=>({
    ref:'T',time:'2026-01-02T13:00',product:'ETF',code:'SIM01',kind,units,value,fee
});
const account=(id:string,type:FamilyAccount['type'],balance:number):FamilyAccount=>({
    id,name:id,type,balance,start:0,ownerId:'0',hidden:false,billDay:4,cost:0,available:false
});
describe('family investment detail',()=>{
    it('separates opening value from original cost and excludes future sales',()=>{
        const trades=parseTrades(sampleCSV);
        expect(positions(trades,'2025-12')[0]).toMatchObject({units:100,remaining:1000000,floating:-100000,change:0});
        expect(positions(trades,'2026-01')[0]).toMatchObject({units:0,remaining:0,realized:-50000,change:50000});
    });
    it('leaves historical results unknown without manufacturing missing costs',()=>{
        const trades=[trade('期初',100,900000),trade('卖出',50,475000),trade('估值',50,470000)];
        expect(positions(trades,'')[0]).toMatchObject({units:50,remaining:undefined,realized:undefined,floating:undefined,change:45000});
        expect(positions([...trades,trade('买入',1,400)],'')[0]?.value).toBeUndefined();
    });
    it('reconciles partial sales, rounding, fees and dividends on final liquidation',()=>{
        const trades=[trade('买入',2,600,1),trade('买入',1,399,1),trade('卖出',1,450,5),trade('估值',2,900),
            trade('分红',0,20),trade('费用',0,5)];
        expect(positions(trades,'')[0]).toMatchObject({units:2,remaining:667,realized:111,floating:233,change:359});
        expect(positions([...trades,trade('卖出',2,900,1)],'')[0]).toMatchObject({units:0,remaining:0,realized:343,change:358});
    });
    it('rejects malformed template amounts and retains zero cost separately from unknown',()=>{
        expect(()=>parseTrades(sampleCSV.replace('9000','1.234'))).toThrow('第 2 行');
        expect(()=>parseTrades(sampleCSV.replace('100,9000','-1,9000'))).toThrow('第 2 行');
        expect(parseTrades(sampleCSV.replace('10000','0'))[0]?.cost).toBe(0);
        expect(parseTrades(sampleCSV.replace('10000',''))[0]?.cost).toBeUndefined();
    });
    it('cancels principal, includes consumption in outflows and does not double count a financing charge',()=>{
        const accounts=[account('a','securities',0),account('b','bank',895000),account('c','margin',0),account('d','fund',240200)];
        const time=Date.parse('2026-01-01T09:00+08:00')/1000;
        const entries:Entry[]=[
            {kind:'transfer',accountId:'a',toId:'c',amount:500000,time},
            {kind:'income',accountId:'a',amount:-5000,time,details:{effect:'profit'}},
            {kind:'transfer',accountId:'a',toId:'b',amount:895000,time},
            {kind:'expense',accountId:'d',amount:50000,time},
            {kind:'income',accountId:'d',amount:-1000,time,details:{effect:'profit'}}
        ];
        const view=report({accounts,entries} as Book,'2026-01');
        expect(investmentPeriod(view)).toMatchObject({opening:1191200,closing:240200,inflow:0,outflow:945000,change:-6000});
        expect(view.difference).toBe(0);
    });
});
