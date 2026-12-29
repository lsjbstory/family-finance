import { it,expect } from 'vitest';
import {amortize,readLines,dueDate,matchLines,reminders,type RecordData} from '../familyRecords';
import type { Book } from '../family';

it('preserves every cent and month end across repayment methods',()=>{
    for(const equal of [false,true]){
        const rows=amortize(100003,4.8,12,'2024-01-31',equal);
        expect(rows.reduce((v,l)=>v+l.amount,0)).toBe(100003);
        expect(rows[1]!.date).toBe('2024-02-29');
        expect(rows[2]!.date).toBe('2024-03-31');
        expect(rows[0]!.fee).toBe(400);
    }
    expect(dueDate('2025-02',31)).toBe('2025-02-28');
    expect(()=>readLines('2025-02-29,18')).toThrow();
});
it('never guesses duplicate statement matches, or bills a terminated policy',()=>{
    const lines=readLines('日期,金额\n2025-03-01,12.35');
    const e={id:'1',kind:'expense',accountId:'a',time:Date.parse('2025-03-01')/1000,amount:1235};
    const d={kind:'对账',account:'a',lines} as RecordData;
    const book={accounts:[],entries:[e,{...e,id:'2'}]} as unknown as Book;
    matchLines(book,d);
    expect(lines[0]!.entry).toBe('');
    book.entries.pop();
    matchLines(book,d);
    expect(lines[0]!.entry).toBe('1');
    book.records=[{id:'3',revision:1,data:{...d,kind:'保单',start:'2025-01-01',stop:'2025-03-01',lines:[{...lines[0]!,entry:'',type:'保费'}]}}];
    expect(reminders(book)).toHaveLength(0);
    book.records[0]!.data.stop='';
    expect(reminders(book)).toHaveLength(1);
});

import { pairwise,shares,type Charge,type Trip } from '../familyTools';
import { parseTrades,brokerHeader } from '../familyInvestment';
import {report} from '../familyLedger';
it('balances cents, broker taxes and selected report days',()=>{
    expect(shares({included:[['甲'],['乙']],amount:1001} as Charge)).toEqual([501,500]);
    const a={parties:[{},{},{}],charges:[
        {paidBy:0,shares:[12000,12000,12000]},{paidBy:1,shares:[18000,27000,9000]},{paidBy:2,shares:[3000,3000,3000]}
    ]} as Trip;
    expect(pairwise(a)).toEqual([{from:0,to:1,amount:6000},{from:2,to:0,amount:9000},{from:2,to:1,amount:6000}]);
    expect(parseTrades(brokerHeader+'\nT1,20250101,12:04:00,股票,SIM01,证券卖出,100,130.00,1.11,0.12,0.01')[0])
        .toMatchObject({kind:'卖出',fee:124,value:13000,time:'2025-01-01T12:04'});
    const b={accounts:[],entries:[1,2,3].map(n=>({time:Date.parse('2025-01-0'+n)/1000,kind:'expense',amount:n*100}))} as unknown as Book;
    expect(report(b,'2025-01-02','2025-01-02').expense).toBe(200);
    expect(report(b,'2025').expense).toBe(600);
});

it('keeps free attendees and combines exact tickets and equal shares in one trip',()=>{
    const c={paidBy:0,amount:61500,included:[['甲','乙','丙'],['丁','戊','己'],['庚','辛']],
        exact:[[12000,12000,6000],[12000,12000,1500],[0,6000]]} as Charge;
    c.shares=shares(c);
    expect(c.shares).toEqual([30000,25500,6000]);
    const a={parties:[{},{},{}],charges:[c]} as Trip;
    expect(pairwise(a)).toEqual([{from:1,to:0,amount:25500},{from:2,to:0,amount:6000}]);
    const dinner={paidBy:1,amount:8000,included:c.included,byPeople:true} as Charge;
    dinner.shares=shares(dinner);
    expect(dinner.shares).toEqual([3000,3000,2000]);
    const room={paidBy:2,amount:9000,included:c.included,byPeople:false} as Charge;
    room.shares=shares(room);
    expect(room.shares).toEqual([3000,3000,3000]);
    a.charges.push(dinner,room);
    expect(pairwise(a)).toEqual([{from:1,to:0,amount:22500},{from:2,to:0,amount:3000},{from:1,to:2,amount:1000}]);
});
