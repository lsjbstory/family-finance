import { describe, expect, it } from 'vitest';
import type { Book, Entry, FamilyAccount } from '../family';
import { allocation, assetResult, distribute, availableCash, ratio, report, statements } from '../familyLedger';

const time = (s: string) => Date.parse(s + '+08:00') / 1000;
const start = time('2025-12-01T00:00');
const next = time('2026-01-01T00:00');
const make = (id: string, type: FamilyAccount['type'], balance: number): FamilyAccount =>
    ({ id, type, balance, start, name: id, hidden: false, ownerId: '0', available: false, cost: 0, billDay: 4 });
function book(accounts: FamilyAccount[], entries: Entry[]): Book {
    return { accounts, entries, classes: [], members: [], admin: true, joined: true, me: '1', readOnly: false, scope: 'all',
        income: 0, expense: 0, balance: accounts.reduce((s,a) => s + a.balance, 0) };
}

describe('family reports', () => {
    it('uses the Shanghai month boundary and excludes later openings', () => {
        const b = book([{ ...make('a','bank', 1500), hidden: true }, { ...make('b','bank',1200), start: next }], [
            { time: next, accountId: 'a', kind: 'expense', amount: -500, details: { effect: 'refund' } },
            { time: next - 1, accountId: 'a', kind: 'expense', amount: 1000 }
        ]);
        const prior = report(b, '2025-12');
        expect([prior.opening, prior.closing, prior.expense]).toEqual([2000, 1000, 1000]);
        expect(report(b,'2026-01').expense).toBe(-500);
        expect(report(b,'').difference).toBe(0);
    });
    it('cancels a visible cash pair but counts a single leg without inventing income', () => {
        const all = book([make('a','wallet',2000), make('b','bank',3000)], [
            { time: start, accountId: 'b', toId: 'a', amount: 2000, kind: 'transfer' }
        ]);
        expect(report(all, '').movements).toHaveLength(0);
        const own = report(book([make('a','wallet',2000)], [{ time: start, accountId: 'a', amount: 2000, kind: 'in' }]),'');
        expect([own.income, own.inflow, own.internal, own.difference]).toEqual([0,2000,2000,0]);
    });
    it('uses confirmed available funds only and caps them by the current holding', () => {
        const a = [make('b','bank',500000), { ...make('f','fund',1000000), limit:800000 }, make('s','securities',3000000)];
        expect(availableCash(a).total).toBe(1300000);
        expect(availableCash([make('x','fund',100)]).incomplete).toBe(true);
        expect(availableCash([{ ...make('x','fund',150), limit:200 }]).confirmed).toBe(150);
    });
    it('keeps investment movements separate from consumption and returns', () => {
        const v = report(book([make('f','fund',291200)], [
            { time: start+2, accountId:'f', kind:'income', amount:1200, details:{effect:'profit', verified:291200} },
            { time: start+1, accountId:'f', kind:'expense', amount:10000 },
            { time: start, accountId:'f', kind:'in', amount:100000 }
        ]),'');
        expect([v.income,v.expense,v.profit,v.inflow,v.outflow,v.difference]).toEqual([0,10000,1200,0,0,0]);
    });
    it('never counts securities twice and detects a corrected balance', () => {
        const snapshot: Entry = {time:start,accountId:'s',kind:'income',amount:0,details:{effect:'profit',verified:3000,holdings:{股票:2400}}};
        const r = report(book([make('s','securities',3000),make('b','bank',5000)], [snapshot]),'');
        expect(allocation(r,true).map(x=>x.value)).toEqual([2400,600]);
        expect(allocation(r,false).map(x=>x.value)).toEqual([5000,2400,600]);
        expect(r.assets).toBe(8000);
        expect(ratio(0,0)).toBe('—');
        const fixed = report(book([make('s','securities',3100)],[snapshot]),'');
        expect(fixed.accounts[0]?.mismatch).toBe(true);
        expect(allocation(fixed,true)[0]?.name).toBe('证券待分类');
    });
    it('retains installment cents, associates one payment and excludes plans from expenses', () => {
        const card = make('c','credit',-667);
        const data = book([card,make('b','bank',667)], [
            { time:next+5*86400,kind:'transfer',accountId:'b',toId:'c',amount:333,details:{bill:'2026-01'} },
            { time:next-1,kind:'expense',accountId:'c',amount:1000,details:{periods:3} }
        ]);
        expect(statements(data,card).months.map(m=>[m.due,m.paid])).toEqual([[333,333],[333,0],[334,0]]);
        expect(report(data,'2026-01').expense).toBe(0);
        card.plan = { principal:550000, periods:11, bill:'2026-01' };
        const old = book([card],[]);
        expect(statements(old,card).months).toHaveLength(11);
        expect(report(old,'').expense).toBe(0);
    });
    it('allocates confirmed partial payments and counts a posted fee once', () => {
        const lines=distribute('2026-01',3,10000,200);
        lines[0]!.paid=900;
        const card={ ...make('c','credit',-9300),schedules:{'2025-12':lines} };
        const b=book([card,make('b','bank',2000)],[
            {time:start,kind:'expense',accountId:'c',amount:10000},
            {time:next,kind:'expense',accountId:'c',amount:200,details:{feeFor:'2025-12/2026-01',bill:'2026-01'}},
            {time:next,kind:'transfer',accountId:'b',toId:'c',amount:900,details:{bill:'2026-01'}}
        ]);
        const result=statements(b,card);
        expect(result.months.map(m=>m.due)).toEqual([0,3533,3333,3334]);
        expect(result.plans[0]).toMatchObject({principal:10000,paid:900,fees:600,count:0});
        expect(report(b,'').expense).toBe(10200);
    });
    it('reconciles annual and lifetime costs without subtracting principal twice', () => {
        const asset={...make('car','property',0),cost:12800000,asset:{
            price:12000000,bought:'2025-12-01T00:00',loanId:'loan',borrowed:8000000,sold:'2026-01-05T00:00',
            proceeds:9000000,fee:100000,repaid:2000000,revision:2
        }};
        const b=book([asset,make('loan','loan',0),make('bank','bank',24500000)],[
            {time:next+4*86400,kind:'transfer',accountId:'car',toId:'bank',amount:6900000,details:{operation:'sell',assetId:'car'}},
            {time:next+4*86400,kind:'transfer',accountId:'car',toId:'loan',amount:2000000,details:{operation:'sell',assetId:'car'}},
            {time:next+4*86400,kind:'income',accountId:'car',amount:-1600000,details:{operation:'sell',effect:'value',assetId:'car'}},
            {time:next,kind:'expense',accountId:'bank',amount:800000,details:{assetId:'car'}},
            {time:next-1,kind:'income',accountId:'car',amount:-1500000,details:{effect:'value',verified:10500000}},
            {time:start+10,kind:'expense',accountId:'bank',amount:800000,batch:'repay'},
            {time:start+10,kind:'transfer',accountId:'bank',toId:'loan',amount:6000000,batch:'repay'},
            {time:start,kind:'expense',accountId:'bank',amount:800000,details:{assetId:'car',operation:'buy'}},
            {time:start,kind:'transfer',accountId:'bank',toId:'car',amount:4000000,details:{assetId:'car',operation:'buy'}},
            {time:start,kind:'transfer',accountId:'loan',toId:'car',amount:8000000,details:{assetId:'car',operation:'buy'}}
        ]);
        expect(['2025','2026',''].map(y=>assetResult(b,asset,y)?.cost)).toEqual([3100000,2400000,5500000]);
        expect(report(b,'')).toMatchObject({income:0,expense:2400000,difference:0});
    });
    it('uses opening valuation for an existing asset with unknown prior costs', () => {
        const car={...make('car','property',8600000),cost:12800000};
        const b=book([car],[{time:next,kind:'income',accountId:'car',amount:-400000,details:{effect:'value',verified:8600000}}]);
        expect(assetResult(b,car)).toMatchObject({basis:9000000,cost:400000});
    });
});
