import { describe, expect, it } from 'vitest';
import { familyView, familyAccountOrder, familyCategories } from '../familyViews';
import type { Book, FamilyAccount } from '../family';

const bank = (id:string,balance:number):FamilyAccount=>({id,balance,group:'银行',name:id,ownerId:'1',start:1,type:'bank',hidden:false,billDay:0,cost:0,available:false});
const book:Book = {admin:true,accounts:[bank('11',350),bank('12',200)],classes:[],categoryIcons:{},entries:[
    {time:20,kind:'transfer',amount:200,accountId:'11',toId:'12'},
    {time:10,kind:'expense',amount:50,accountId:'11',tagIds:['2']}
],scope:'all',readOnly:false,me:'1',joined:true,members:[],balance:550,income:0,expense:50};
const read=(path:string,filter='',b=book)=>familyView(b,path,new URLSearchParams(filter));
describe('original views of a shared family',()=>{
    it('shows each imported bank card as a single editable account and preserves hidden status',()=>{
        const cards=Array.from({length:11},(_,i)=>({...bank(String(100+i),1000+i),name:'测试卡'+i,hidden:i===10}));
        const b={...book,accounts:cards};
        const list=read('accounts/list','',b) as ReturnType<typeof bank>[];
        expect(list).toHaveLength(11);
        for(const [i,a] of list.entries()){
            expect(a).toMatchObject({id:cards[i]!.id,name:cards[i]!.name,balance:String(1000+i),parentId:'0',type:1});
            expect(a).not.toHaveProperty('subAccounts');
            expect(read('accounts/get','id='+a.id,b)).toEqual(a);
        }
        expect(read('accounts/list','visible_only=true',b)).toHaveLength(10);
        expect(read('accounts/get','id=9100',b)).toBeUndefined();
        expect(cards.every(a=>a.group==='银行')).toBe(true);
    });
    it('filters by card id and includes both sides of transfers',()=>{
        expect(read('transactions/list/all','account_ids=11')).toHaveLength(2);
        expect(read('transactions/list/all','account_ids=12')).toHaveLength(1);
        expect(read('transactions/list/all','account_ids=911')).toHaveLength(0);
    });
    it('orders real cards independently and offers safe defaults to a new restricted member',()=>{
        expect(familyAccountOrder(book,[{id:'911',displayOrder:1},{id:'11',displayOrder:2},{id:'12',displayOrder:1}])).toEqual([{id:'12',displayOrder:1},{id:'11',displayOrder:2}]);
        const limited=familyCategories({...book,scope:'own',entries:[]});
        expect(limited.filter(c=>c.parentId!=='0').map(c=>c.name)).toEqual(['工资收入','餐饮','家庭转账']);
    });
    it('counts an internal transfer once and applies tags and amount filters together',()=>{
        expect(read('transactions/list/all','account_ids=11,12&tag_filter=none')).toHaveLength(1);
        expect(read('transactions/list/all','tag_filter=0:2&amount_filter=bt:10:50')).toMatchObject([{sourceAmount:50}]);
        expect(read('transactions/reconciliation_statements','account_id=11')).toMatchObject({openingBalance:'600',closingBalance:'350'});
    });
});

