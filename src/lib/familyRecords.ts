import {familyMinute, type Book, type Entry, type FamilyAccount} from './family';
import {day,delta,shiftMonth,statements,sum} from './familyLedger';

export const kinds=['授信','贷款','保单','对账','待补估值','逆回购','融资息费'] as const;
export type Kind=typeof kinds[number];
export type Line={date:string;amount:number;fee:number;type:string;note:string;entry:string};
export type RecordData={name:string;kind:Kind;member:string;account:string;card:string;parent:string;start:string;end:string;stop:string;since:string;amount:number;note:string;mode:string;lines:Line[]};
export type LedgerRecord={id:string;revision:number;data:RecordData};

export function dueDate(month:string,n:number){
    const last=new Date(Date.parse(shiftMonth(month,1)+'-01')-86400000).getUTCDate();
    return month+'-'+String(Math.min(n,last)).padStart(2,'0');
}
export function amortize(principal:number,rate:number,count:number,first:string,equalPrincipal:boolean){
    const r=rate/1200;
    const fixed=r?principal*r/(1-Math.pow(1+r,-count)):principal/count;
    let balance=principal;
    return Array.from({length:count},(_,i)=>{
        const fee=Math.round(balance*r);
        const amount=i===count-1?balance:Math.min(balance,equalPrincipal?Math.floor(principal/count):Math.round(fixed)-fee);
        balance-=amount;
        return {amount,fee,type:'还本付息',date:dueDate(shiftMonth(first.slice(0,7),i),Number(first.slice(-2))),entry:'',note:''};
    });
}
export function readLines(text:string){
    const rows=text.trim().split(/\r?\n/).map(s=>s.split(/[,，\t]/).map(v=>v.trim()));
    if(rows[0]?.[0]==='日期')rows.shift();
    return rows.map(([date='',n='',fee='',type='',note=''],i)=>{
        if(!/^\d{4}-\d{2}-\d{2}$/.test(date)||!Number.isFinite(Date.parse(date))||new Date(date).toISOString().slice(0,10)!==date||
            !/^-?\d+(\.\d{1,2})?$/.test(n)||fee&&!/^\d+(\.\d{1,2})?$/.test(fee))throw Error('第 '+(i+1)+' 条的日期或金额不正确');
        return {date,amount:Math.round(Number(n)*100),fee:Math.round(Number(fee)*100),type,note,entry:''};
    });
}
export function lineActual(book:Book,d:RecordData,line:Line){
    const entry=book.entries.find(e=>e.id && e.id===line.entry);
    if(!entry)return;
    if(d.kind==='对账')return -delta(entry,d.account);
    if(d.kind==='贷款' && entry.batch){
        return sum(book.entries.filter(e=>e.batch===entry.batch),e=>e.amount);
    }
    return entry.amount;
}
export function matchLines(book:Book,d:RecordData){
    const used=new Set(d.lines.map(l=>l.entry).filter(Boolean));
    for(const line of d.lines){
        if(line.entry)continue;
        const options=book.entries.filter(e=>e.id && !used.has(e.id) && [e.accountId,e.toId].includes(d.account) &&
            (e.details?.postingDate||day(e))===line.date && -delta(e,d.account)===line.amount);
        if(options.length===1){
            line.entry=options[0]!.id!;
            used.add(line.entry);
        }
    }
}
export function cardOverview(book:Book,a:FamilyAccount,today:string){
    const bills=statements(book,a);
    const rows=bills.months.map(m=>{
        const actual=book.records?.find(r=>r.data.kind==='对账' && r.data.account===a.id && r.data.start.startsWith(m.month))?.data;
        const date=actual?.start||dueDate(m.month,a.billDay);
        const due=actual?.end||(a.dueDay?dueDate(shiftMonth(m.month,a.dueDay<=a.billDay?1:0),a.dueDay):'');
        return {...m,date,dueDate:due,issued:date<=today,remaining:Math.max(0,m.due-m.paid)};
    });
    return {rows,plans:bills.plans,issued:sum(rows.filter(m=>m.issued),m=>m.remaining),pending:sum(rows.filter(m=>!m.issued),m=>m.remaining)};
}
export function reminders(book:Book,today=familyMinute().slice(0,10)){
    const rows:{date:string;title:string;amount?:number}[]=[];
    for(const {data:d} of book.records||[]){
        if(d.kind==='授信'&&d.end)rows.push({date:d.end,title:d.name+' · 授信到期'});
        if(d.kind==='逆回购'&&d.end&&!d.lines.some(l=>l.type==='到账'&&lineActual(book,d,l)!=null))rows.push({date:d.end,title:d.name+' · 逆回购到期',amount:d.amount});
        if(!['贷款','保单'].includes(d.kind))continue;
        for(const l of d.lines){
            if((d.stop&&l.date>=d.stop)||(d.end&&l.date>d.end)||l.date<(d.since||d.start)||lineActual(book,d,l)!=null)continue;
            if(d.kind==='保单'&&l.type!=='保费')continue;
            rows.push({date:l.date,title:d.name+' · '+(l.type||'还本付息'),amount:l.amount+l.fee});
        }
    }
    for(const a of book.accounts.filter(a=>a.type==='credit'&&a.dueDay)){
        for(const row of cardOverview(book,a,today).rows)if(row.remaining)rows.push({date:row.dueDate,title:a.name+' · 信用卡还款',amount:row.remaining});
    }
    return rows.sort((a,b)=>a.date.localeCompare(b.date));
}

export function dealings(book:Book,entries:Entry[]){
    const groups=new Map<string,Entry[]>();
    for(const e of entries){
        if(!e.details?.contact&&!e.details?.event)continue;
        const key=[e.details.contact,e.details.event].filter(Boolean).join(' · ');
        if(!groups.has(key))groups.set(key,[]);
        groups.get(key)!.push(e);
    }
    return [...groups].map(([name,rows])=>{
        const changes=book.accounts.filter(a=>a.type==='receivable'||a.type==='payable').flatMap(a=>rows.map(e=>delta(e,a.id)));
        return {name,rows,received:sum(rows,e=>e.kind==='income'?e.amount:0),paid:sum(rows,e=>e.kind==='expense'?e.amount:0),
            out:sum(changes,x=>Math.max(x,0)),back:sum(changes,x=>Math.max(-x,0))};
    });
}
