// The original mobile and desktop stores consume the same permission-filtered family snapshot.
import { familyMinute, type Book, type Entry, type FamilyAccount, type FamilyClass } from './family';
import { day, delta, sum } from './familyLedger';
import { iconInfo } from './familyIcon';

const accountGroups = {cash:1,bank:2,credit:3,wallet:4,loan:5,margin:5,payable:5,receivable:6,fixed:9,fund:7,securities:7,restricted:8,property:7};
export function nativeAccount(a:FamilyAccount, displayOrder:number) {
    const info=iconInfo(a.name,a.type,a.appearance);
    return {id:a.id,name:a.name,parentId:'0',type:1,category:accountGroups[a.type],currency:'CNY',
        icon:info.id,iconType:info.id.startsWith('data:')?1:0,color:info.color.slice(1),creditCardStatementDate:a.billDay||undefined,
        lastReconciledTime:a.lastReconciledTime,creditCardLimit:a.creditLimit?String(a.creditLimit):undefined,
        balance:String(a.sold?0:a.balance),comment:'',displayOrder,hidden:a.hidden||!!a.sold};
}

// Excel groups are metadata. The stock editors and transaction filters require real account IDs.
export function familyAccountOrder(b:Book,orders:{id:string;displayOrder:number}[]){
    const ids=new Set(b.accounts.map(a=>a.id));
    return orders.filter(row=>ids.delete(row.id)).sort((a,b)=>a.displayOrder-b.displayOrder)
        .map(({id},index)=>({id,displayOrder:index+1}));
}

export function familyCategories(b:Book) {
    // Limited members receive only the names already visible in their own entries.
    const classes=[...b.classes];
    if(b.scope!=='all'){
        const known=new Set<string>();
        for(const e of b.entries){
            if(!e.categoryId || known.has(e.categoryId))continue;
            const type=e.kind==='income'?1:e.kind==='expense'?2:3;
            const parentId=String(-type);
            const base={type,order:0,hidden:false,group:'',flow:''};
            if(!known.has(parentId)){
                classes.push({...base,id:parentId,name:['','收入','支出','转账'][type]!,parentId:'0'});
                known.add(parentId);
            }
            classes.push({...base,id:e.categoryId,name:e.category||'',parentId,appearance:b.categoryIcons?.[e.categoryId]});
            known.add(e.categoryId);
        }
        // A new restricted member needs an initial choice even before their first entry.
        for(const [type,name] of [[1,'工资收入'],[2,'餐饮'],[3,'家庭转账']] as const){
            const parentId=String(-type);
            const base={type,order:0,hidden:false,group:'',flow:''};
            if(!known.has(parentId))classes.push({...base,id:parentId,name:['','收入','支出','转账'][type]!,parentId:'0'});
            if(!classes.some(c=>c.type===type&&c.name===name))classes.push({...base,id:String(type),parentId,name});
        }
    }
    return classes;
}
function nativeCategory(c:FamilyClass){
    const info=iconInfo(c.name,undefined,c.appearance);
    return {id:c.id,name:c.name,parentId:c.parentId,type:c.type,icon:info.id,iconType:info.id.startsWith('data:')?1:0,color:info.color.slice(1),displayOrder:c.order,hidden:c.hidden,comment:''};
}
function categoryTree(classes: ReturnType<typeof nativeCategory>[]) {
    const roots=classes.filter(c=>c.parentId==='0').map(c=>({...c,subCategories:classes.filter(x=>x.parentId===c.id)}));
    return Object.fromEntries([1,2,3].map(t=>[t,roots.filter(c=>c.type===t)]));
}

export function familyCategoryTree(book: Book) {
    return categoryTree(familyCategories(book).map(nativeCategory));
}

function type(e:Entry) {
    if(e.kind==='transfer'||e.kind==='in'||e.kind==='out')return 4;
    if(e.kind==='expense')return 3;
    return e.details?.effect?1:2;
}
function totals(entries:Entry[]) {
    return [{currency:'CNY',incomeAmount:String(sum(entries,e=>type(e)===2?e.amount:0)),expenseAmount:String(sum(entries,e=>type(e)===3?e.amount:0))}];
}
function matchesAmount(value:number,filter:string){
    const [op,x,y]=filter.split(':'),a=Number(x),b=Number(y);
    switch(op){
        case 'gt':return value>a;
        case 'lt':return value<a;
        case 'eq':return value===a;
        case 'ne':return value!==a;
        case 'bt':return value>=a&&value<=b;
        case 'nb':return value<a||value>b;
        default:return true;
    }
}
function matchesTags(ids:string[],filter:string){
    if(!filter)return true;
    if(filter==='none')return !ids.length;
    return filter.split(';').every(rule=>{
        const [op,values]=rule.split(':'),tags=values?.split(',')||[];
        const has=op==='0'||op==='2'?tags.some(t=>ids.includes(t)):tags.every(t=>ids.includes(t));
        return op==='2'||op==='3'?!has:has;
    });
}
function byPeriod(entries:Entry[],length:number) {
    const groups:Record<string,Entry[]>={};
    for (const e of entries) (groups[day(e).slice(0,length)]??=[]).push(e);
    return Object.entries(groups);
}
export function familyView(b:Book,path:string,q:URLSearchParams){
    const get=(key:string)=>q.get(key)||'';
    const num=(key:string)=>Number(get(key))||0;
    const ids=(key:string)=>get(key).split(',').filter(id=>id&&id!=='0');
    const accounts=b.accounts.map(nativeAccount);
    const classes=familyCategories(b).map(nativeCategory);
    if(path==='accounts/list')return get('visible_only')==='true'?accounts.filter(a=>!a.hidden):accounts;
    if(path==='accounts/get')return accounts.find(a=>a.id===get('id'));
    if(path==='transaction/categories/list')return categoryTree(classes);
    if(path==='transaction/categories/get')return classes.find(c=>c.id===get('id'));
    if(/^transaction\/(tags|templates)\/(groups\/|schedules\/)?(list|by_month)$/.test(path))return [];
    const start=num('start_time'),end=num('end_time');
    const balances=(start:number,end:number)=>b.accounts.map(a=>{
        const closing=a.balance-sum(b.entries,e=>e.time>end?delta(e,a.id):0);
        const change=sum(b.entries,e=>e.time>=start&&e.time<=end?delta(e,a.id):0);
        return {accountId:a.id,accountOpeningBalance:String(a.start<start?closing-change:0),accountClosingBalance:String(a.start<=end?closing:0)};
    });
    const positive=ids('account_ids'),negative=ids('exclude_account_ids');
    const categories=ids('category_ids'),excluded=ids('exclude_category_ids');
    const parents=new Map(classes.map(c=>[c.id,c.parentId]));
    const seq=new Map<Entry,number>();
    let last=Infinity;
    for(const e of b.entries){
        last=Math.min(e.time*1000+999,last-1);
        seq.set(e,last);
    }
    function transaction(e:Entry){
        return {id:e.id||String(-seq.get(e)!),timeSequenceId:String(seq.get(e)),type:type(e),time:e.time,utcOffset:480,
            categoryId:e.categoryId||'0',comment:e.comment||e.category||'',sourceAccountId:e.kind==='in'?'0':e.accountId,
            destinationAccountId:e.kind==='in'?e.accountId:e.toId||'0',sourceAmount:e.amount,destinationAmount:e.toId||e.kind==='in'?e.amount:0,
            hideAmount:!!e.hideAmount,pictures:e.pictures,geoLocation:e.geoLocation,tagIds:e.tagIds||[],editable:!!e.id&&!b.readOnly&&!e.batch&&!e.refundOf&&!Object.keys(e.details||{}).length};
    }
    const entries=b.entries.filter(e=>{
        const code=seq.get(e)!;
        const period=familyMinute(e.time).slice(0,7);
        const parent=parents.get(e.categoryId||'')||'';
        return (!start||e.time>=start)&&(!end||e.time<=end)&&(!num('max_time')||code<=num('max_time'))&&code>=num('min_time')&&
            (!get('start_year_month')||period>=get('start_year_month'))&&(!get('end_year_month')||period<=get('end_year_month'))&&
            (!num('month')||period===get('year')+'-'+get('month').padStart(2,'0'))&&(!num('type')||type(e)===num('type'))&&
            (!positive.length||positive.includes(e.accountId)||positive.includes(e.toId||''))&&!negative.includes(e.accountId)&&!negative.includes(e.toId||'')&&
            (!categories.length||categories.includes(e.categoryId||'')||categories.includes(parent))&&!excluded.includes(e.categoryId||'')&&!excluded.includes(parent)&&
            matchesAmount(e.amount,get('amount_filter'))&&matchesTags(e.tagIds||[],get('tag_filter'))&&
            (num('match_mode')?(e.comment||'').toLowerCase().includes(get('keyword').toLowerCase()):(e.comment||'').includes(get('keyword')))&&(get('must_have_pictures')!=='true'||!!e.pictures?.length);
    });
    const statistic=(rows:Entry[])=>rows.filter(e=>e.categoryId&&type(e)!==1).flatMap(e=>{
        const item={categoryId:e.categoryId,accountId:e.accountId,amount:String(e.amount)};
        return e.toId?[{...item,relatedAccountId:e.toId,relatedAccountType:2},{...item,accountId:e.toId,relatedAccountId:e.accountId,relatedAccountType:1}]:[item];
    });
    switch(path){
        case 'transactions/amounts':
            return Object.fromEntries(get('query').split('|').filter(Boolean).map(item=>{
                const [name,x,y]=item.split('_'),startTime=Number(x),endTime=Number(y);
                return [name,{startTime,endTime,amounts:totals(entries.filter(e=>e.time>=startTime&&e.time<=endTime))}];
            }));
        case 'transactions/amounts/daily':
            return byPeriod(entries,10).map(([date,rows])=>({date,amounts:totals(rows!)}));
        case 'transactions/statistics':return {startTime:start,endTime:end,items:statistic(entries)};
        case 'transactions/statistics/trends':
            return byPeriod(entries,7).reverse().map(([period,rows])=>({
                year:Number(period.slice(0,4)),month:Number(period.slice(5)),items:statistic(rows!)}));
        case 'transactions/statistics/asset_trends': {
            const dates=new Set(entries.map(day));
            for(const a of b.accounts)if(a.start>=start&&(!end||a.start<=end))dates.add(familyMinute(a.start).slice(0,10));
            return [...dates].sort().map(date=>{
                const t=Date.parse(date+'T00:00:00+08:00')/1000;
                const [year,month,d]=date.split('-').map(Number);
                return {year,month,day:d,items:balances(t,t+86399)};
            });
        }
        case 'transactions/unreconciled_transaction_counts':return {items:accounts.map(a=>({accountId:a.id,count:entries.filter(e=>e.time>(a.lastReconciledTime||0)&&(e.accountId===a.id||e.toId===a.id)).length}))};
        case 'transactions/list/all':return entries.map(transaction);
        case 'transactions/list':
        case 'transactions/list/by_month':{
            const count=num('count')||entries.length,offset=Math.max(0,num('page')-1)*count;
            const next=entries[offset+count];
            return {items:entries.slice(offset,offset+count).map(transaction),totalCount:entries.length,nextTimeSequenceId:next?seq.get(next):undefined};
        }
        case 'transactions/get':return entries.map(transaction).find(e=>e.id===get('id'));
        case 'transactions/reconciliation_statements':{
            const id=get('account_id');
            const closingBalance=balances(start,end||Infinity).find(a=>a.accountId===id)?.accountClosingBalance;
            let balance=Number(closingBalance),totalInflows=0,totalOutflows=0;
            const transactions=entries.filter(e=>e.accountId===id||e.toId===id).map(e=>{
                const accountClosingBalance=String(balance),change=delta(e,id);
                balance-=change;
                totalInflows+=Math.max(0,change);
                totalOutflows+=Math.max(0,-change);
                return {...transaction(e),accountClosingBalance,accountOpeningBalance:String(balance)};
            });
            return {closingBalance,openingBalance:String(balance),totalInflows:String(totalInflows),totalOutflows:String(totalOutflows),transactions};
        }
    }
}
