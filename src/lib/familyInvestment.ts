import { familyMinute, type Book, type Entry, type FamilyAccount, type Trade } from './family';
import { delta, invested, sum, type Report } from './familyLedger';

export function balanceAt(book:Book, account:FamilyAccount, minute:string) {
    return account.balance-sum(book.entries,e=>familyMinute(e.time)>minute ? delta(e,account.id) : 0);
}

export function investmentPeriod(view:Report) {
    const accounts=view.accounts.filter(a=>invested.includes(a.type) || a.type==='margin');
    const opening=sum(accounts,a=>a.startBalance);
    const closing=sum(accounts,a=>a.end);
    const flows:{entry:Entry;value:number}[]=[];
    for(const entry of view.entries) {
        if(entry.details?.effect==='profit') continue;
        const value=sum(accounts,a=>delta(entry,a.id));
        if(value) flows.push({entry,value});
    }
    const inflow=sum(flows,r=>Math.max(0,r.value));
    const outflow=sum(flows,r=>Math.max(0,-r.value));
    return {accounts,opening,closing,inflow,outflow,flows,change:closing-opening-inflow+outflow};
}

interface Position {
    code:string; product:Trade['product']; units:number; remaining?:number; realized?:number;
    value?:number; marked?:string; dividends:number; expenses:number; basis:number; history:Trade[];
}

// Allocate integer cents by moving average. The last sale takes the entire
// residual cost. Opening market value is independent of historical cost.
function soldCost(cost:number, sold:number, held:number) {
    return Number((BigInt(cost)*BigInt(sold)+BigInt(Math.floor(held/2)))/BigInt(held));
}
export function positions(trades:Trade[], month:string) {
    const map=new Map<string,Position>();
    for (const t of trades) {
        if(month && t.time.slice(0,7)>month) continue;
        const key=t.product+'/'+t.code;
        if(!map.has(key)) map.set(key,{code:t.code,product:t.product,units:0,remaining:0,realized:0,value:0,dividends:0,expenses:0,basis:0,history:[]});
        const p=map.get(key)!;
        p.history.push(t);
        switch(t.kind) {
        case '期初':
            p.units=t.units;
            p.remaining=t.cost;
            p.value=p.basis=t.value;
            p.marked=t.time;
            break;
        case '买入':
            p.units+=t.units;
            if(p.remaining!==undefined) p.remaining+=t.value+t.fee;
            p.basis+=t.value+t.fee;
            p.value=undefined;
            break;
        case '卖出': {
            const cost=p.remaining===undefined?undefined:soldCost(p.remaining,t.units,p.units);
            p.units-=t.units;
            p.realized=p.realized===undefined || cost===undefined ? undefined : p.realized + t.value-t.fee-cost;
            if(cost!==undefined) p.remaining=p.remaining!-cost;
            p.basis-=t.value-t.fee;
            if(!p.units) p.remaining=0;
            p.value=p.units?undefined:0;
            break;
        }
        case '分红': p.dividends+=t.value; break;
        case '费用': p.expenses+=t.value; break;
        case '估值': p.value=t.value; p.marked=t.time; break;
        }
    }
    return [...map.values()].map(p=>({...p,
        floating:p.remaining===undefined || p.value===undefined ? undefined : p.value-p.remaining,
        change:p.value===undefined ? undefined : p.value-p.basis+p.dividends-p.expenses
    }));
}

export const tradeTypes=['期初','买入','卖出','分红','费用','估值'] as const;
export const tradeHeader='流水号,时间,品种,代码,业务,数量,金额,费用,原始成本';
export const sampleCSV=tradeHeader+'\nT01,2025-12-01 09:00,股票,SIM01,期初,100,9000,0,10000\nT02,2026-01-14 10:00,股票,SIM01,卖出,100,9500,0,\n';

export const brokerHeader='成交编号,成交日期,成交时间,证券类别,证券代码,业务名称,成交数量,成交金额,佣金,印花税,过户费';
export function parseTrades(csv:string) {
    if(csv.trim().startsWith(brokerHeader)){
        const mapped=csv.trim().split(/\r?\n/).slice(1).map((line,i)=>{
            const [ref,date='',clock='',product,code,biz,qty,amount,...fees]=line.split(',').map(v=>v.trim());
            if(fees.length!==3||fees.some(s=>s&&!/^\d+(\.\d{1,2})?$/.test(s)))throw Error('第 '+(i+2)+' 行税费格式不正确');
            const fee=fees.reduce((s,v)=>s+Math.round(Number(v)*100),0);
            const kind=biz?.replace(/^证券(买入|卖出)$/,'$1').replace(/^(红利入账|股息入账)$/,'分红');
            return [ref,date.replace(/^(\d{4})(\d{2})(\d{2})$/,'$1-$2-$3')+' '+clock.slice(0,5),product,code,kind,qty||'0',amount,(fee/100).toFixed(2),''].join(',');
        });
        csv=[tradeHeader,...mapped].join('\n');
    }
    const [header,...rows]=csv.trim().split(/\r?\n/);
    if(header!==tradeHeader || !rows.length || rows.length>500) throw new Error('请使用虚构模板中的表头，每次导入 1 至 500 行。');
    return rows.map((line,i):Trade=>{
        const cells=line.split(',').map(s=>s.trim());
        const [ref,time,product,code,kind,units,value,fee,cost]=cells;
        const validMoney=(v:string)=>/^\d{1,13}(\.\d{1,2})?$/.test(v);
        if(cells.length!==9 || !ref || !time || !/^\d{4}-\d{2}-\d{2}[ T]\d{2}:\d{2}$/.test(time) ||
            (product!=='股票' && product!=='ETF') || !code || !tradeTypes.includes(kind as Trade['kind']) ||
            !/^\d{1,12}$/.test(units || '') || !validMoney(value || '') || (fee && !validMoney(fee)) || (cost && !validMoney(cost))) {
            throw new Error('第 '+(i+2)+' 行格式不正确，请按模板检查时间、整数数量和最多两位小数的金额。');
        }
        return {ref,time:time.replace(' ','T'),code:code.toUpperCase(),kind:kind as Trade['kind'],product,units:Number(units),
            value:Math.round(Number(value)*100),fee:Math.round(Number(fee || 0)*100),cost:cost?Math.round(Number(cost)*100):undefined};
    });
}
