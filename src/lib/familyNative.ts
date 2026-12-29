import type { AxiosAdapter } from 'axios';
import type { TransactionCreateRequest, TransactionModifyRequest } from '../models/transaction';
import type { AccountCreateRequest, AccountModifyRequest } from '../models/account';
import type { TransactionCategoryCreateRequest, TransactionCategoryModifyRequest } from '../models/transaction_category';
import { family, request, familyMinute, type Book, type Entry } from './family';
import { delta } from './familyLedger';
import { familyView, familyCategories, familyAccountOrder } from './familyViews';

type Form = TransactionCreateRequest & TransactionModifyRequest;
function entryRequest(book:Book,data:Form,old?:Entry){
    const category=familyCategories(book).find(c=>c.id===data.categoryId);
    if(!category||data.type!==category.type+1||data.type===1)throw new Error('请选择可用的家庭分类');
    if(old && (old.batch||old.refundOf||Object.keys(old.details||{}).length))throw new Error('请点「组合明细、退款与更正」处理这笔流水');
    return {id:old?.id,revision:old?.revision,occurredAt:familyMinute(data.time),kind:['','','income','expense','transfer'][data.type],
        accountId:data.sourceAccountId,toId:data.type===4?data.destinationAccountId:'0',amount:data.sourceAmount,
        category:category.name,categoryId:book.scope==='all'?category.id:undefined,beneficiaryId:old?.beneficiaryId,
        tagIds:data.tagIds,pictureIds:data.pictureIds,hideAmount:data.hideAmount,geoLocation:data.geoLocation,comment:data.comment};
}

export function postingRequest(book:Book,data:Form) {
    const row=entryRequest(book,data);
    const fields=data.familyFields;
    if(!fields)return {entries:[row]};
    const {parts,mode,year,extra,extraCategory,holdings,periods,bill,postingDate,beneficiaryId,...notes}=fields;
    const first={...row,...notes,beneficiaryId:row.kind==='expense'?beneficiaryId:undefined};
    const cents=(value:number)=>Math.round(value*100);
    if(row.kind==='expense' && parts.length){
        const seen=new Set([row.accountId]);
        const others=parts.map(p=>{
            const amount=cents(p.amount);
            if(!amount || amount<0 || !p.accountId || seen.has(p.accountId))throw new Error('请为每笔付款选择不同账户并填写正数金额');
            seen.add(p.accountId);
            first.amount-=amount;
            return {...first,accountId:p.accountId,amount,pictureIds:undefined};
        });
        if(first.amount<=0)throw new Error('其他账户付款合计必须小于消费总额');
        return {batchTotal:row.amount,entries:[first,...others]};
    }
    if(row.kind==='transfer' && mode){
        const amount=cents(extra||0);
        if(amount<=0||amount>=row.amount||!extraCategory)throw new Error('请填写利息或补贴分类及金额，金额应小于合计');
        const expense=mode==='repay';
        return {batchTotal:row.amount,entries:[{...first,amount:row.amount-amount},
            {...first,kind:expense?'expense':'income',accountId:expense?row.accountId:row.toId,toId:'0',
                amount,category:extraCategory,categoryId:undefined,pictureIds:undefined}]};
    }
    if(row.kind==='income' && mode){
        if(mode==='claim')return {entries:[{...first,effect:mode,year}]};
        const account=book.accounts.find(a=>a.id===row.accountId);
        if(!account)throw new Error('请选择要核对的账户');
        const later=book.entries.filter(e=>familyMinute(e.time)>row.occurredAt);
        const before=account.balance-later.reduce((s,e)=>s+delta(e,account.id),0);
        return {entries:[{...first,effect:mode,verified:row.amount,amount:row.amount-before,
            holdings:Object.fromEntries(Object.entries(holdings||{}).filter(([,n])=>n>0).map(([k,n])=>[k,cents(n)]))}]};
    }
    const card=book.accounts.find(a=>a.id===(row.kind==='transfer'?row.toId:row.accountId))?.type==='credit';
    return {entries:[card?{...first,periods:Number(periods||0),bill,postingDate}:first]};
}

async function icon(token:string,data:{iconType:number;icon:string;color:string}){
    if(data.iconType && data.icon.startsWith('data:image/png;base64,'))return {icon:'0',custom:data.icon.slice(22),color:data.color.replace('#','')};
    if(data.iconType){
        const library=await request<{items:{id:string;originalUrl:string}[]}>('v1/custom_icons/list',token);
        const item=library.items.find(i=>i.id===data.icon);
        if(!item)throw new Error('请重新选择自定义图标');
        const url=new URL(item.originalUrl,location.origin);
        const image=new Image();
        image.src=url.pathname+url.search;
        await image.decode();
        const canvas=document.createElement('canvas');
        canvas.width=canvas.height=96;
        const ratio=96/Math.max(image.naturalWidth,image.naturalHeight);
        const w=image.naturalWidth*ratio,h=image.naturalHeight*ratio;
        canvas.getContext('2d')!.drawImage(image,(96-w)/2,(96-h)/2,w,h);
        return {icon:'0',custom:canvas.toDataURL('image/png').slice(22),color:data.color.replace('#','')};
    }
    return {icon:data.icon,color:data.color.replace('#','')};
}

async function changeAccount(book:Book,token:string,data:AccountCreateRequest&AccountModifyRequest,path:string){
    const a=book.accounts.find(item=>item.id===data.id);
    const fields=data.familyFields;
    const details=fields?{
        ownerId:fields.ownerId,group:fields.group,dueDay:Number(fields.dueDay||0),available:!!fields.available,
        limit:!fields.available && typeof fields.limit==='number'?Math.round(fields.limit*100):undefined
    }:{};
    if(path==='accounts/hide'&&a){
        await family(token,'update_account',{...a,hidden:data.hidden});
        return true;
    }
    if(path==='accounts/modify'&&a){
        await family(token,'update_account',{...a,...details,name:data.name,hidden:data.hidden,appearance:await icon(token,data),creditLimit:Number(data.creditCardLimit)||undefined});
        return a.id;
    }
    if(path==='accounts/add'&&data.currency==='CNY'&&data.type===1){
        const accountType=fields?.accountType||['','cash','bank','credit','wallet','loan','receivable','securities','bank','fixed'][data.category];
        if(!accountType||data.category===3&&!data.creditCardStatementDate)throw new Error('信用卡需要设置账单日');
        return family(token,'account',{name:data.name,accountType,appearance:await icon(token,data),ownerId:'0',...details,opening:Math.abs(Number(data.balance)),
            creditLimit:accountType==='credit'?Number(data.creditCardLimit)||undefined:undefined,
            cost:Math.round((fields?.cost||0)*100),plans:fields?.plans.map(p=>({...p,principal:Math.round(p.principal*100)})),
            openingDate:familyMinute(data.balanceTime||Date.now()/1000).slice(0,10),billDay:data.creditCardStatementDate||0});
    }
    throw new Error('请选择具体账户进行编辑。家庭账本仅支持人民币账户，停用时请隐藏账户。');
}

async function changeCategory(book:Book,token:string,data:TransactionCategoryCreateRequest&TransactionCategoryModifyRequest,path:string){
    const c=book.classes.find(item=>item.id===data.id);
    if(!c&&path!=='transaction/categories/add')throw new Error('请选择已有的家庭分类');
    const id=await family(token,'class',{...c,...data.familyFields,name:data.name??c?.name,parentId:data.parentId||c?.parentId,type:c?.type||data.type,
        hidden:data.hidden??c?.hidden,appearance:data.icon?await icon(token,data):c?.appearance,remove:path.endsWith('/delete')});
    return path.endsWith('/hide')||path.endsWith('/delete')?true:id;
}

interface BulkRequest {
    transactionIds:string[]; categoryId:string; accountId:string; isDestinationAccount:boolean;
    tagIds:string[]; fromAccountId:string; toAccountId:string;
}
export function bulkEntries(book:Book,path:string,req:BulkRequest){
    if(!book.admin)throw new Error('仅管理员可以批量修改家庭流水');
    const move=path==='transactions/move/all';
    const selection=new Set(req.transactionIds);
    const rows=book.entries.filter(e=>move?e.accountId===req.fromAccountId||e.toId===req.fromAccountId:e.id&&selection.has(e.id));
    if(!move&&rows.length!==selection.size)throw new Error('部分流水已变更，请刷新后重试');
    return rows.map(e=>{
        if(!e.id||e.batch||e.refundOf||Object.keys(e.details||{}).length)throw new Error('请在流水详情中逐笔处理特殊交易');
        let accountId=e.accountId,toId=e.toId,categoryId=e.categoryId,tagIds=e.tagIds;
        if(move){
            if(accountId===req.fromAccountId)accountId=req.toAccountId;
            if(toId===req.fromAccountId)toId=req.toAccountId;
        }else if(path.endsWith('/category'))categoryId=req.categoryId;
        else if(path.endsWith('/account')){
            if(req.isDestinationAccount)toId=req.accountId;
            else accountId=req.accountId;
        }else if(path.endsWith('/tag/add'))tagIds=[...new Set([...(tagIds||[]),...req.tagIds])];
        else if(path.endsWith('/tag/remove'))tagIds=(tagIds||[]).filter(id=>!req.tagIds.includes(id));
        else if(path.endsWith('/tag/clear'))tagIds=[];
        else throw new Error('不支持此批量操作');
        return {id:e.id,revision:e.revision,kind:e.kind,amount:e.amount,category:e.category,categoryId,accountId,toId,tagIds,
            comment:e.comment,beneficiaryId:e.beneficiaryId,hideAmount:e.hideAmount};
    });
}

export function familyWorkspace(initial: Book, open:(page:string)=>void,inventory=false) {
    let book=initial;
    let pending:Promise<Book>|undefined;
    function fresh(token:string, force=false){
        if(!pending || force){
            const active=family<Book>(token,'book').finally(()=>{if(pending===active)pending=undefined});
            pending=active;
        }
        return pending;
    }
    const adapter=(token:string):AxiosAdapter=>async config=>{
        const uri=new URL(config.url!, 'https://local.invalid/');
        const path=uri.pathname.slice(4).replace(/\.json$/,'');
        const q=uri.searchParams;
        let result;
        try {
            if(config.method==='post'){
                const body=JSON.parse(config.data as string);
                const data:Form=body;
                const old=book.entries.find(e=>e.id===data.id);
                if(path==='accounts/move'){
                    result=await family(token,path,{newDisplayOrders:familyAccountOrder(book,body.newDisplayOrders)});
                } else if(path.startsWith('transactions/batch_update/')||path==='transactions/move/all'){
                    const entries=bulkEntries(book,path,body);
                    result=entries.length?await family(token,'bulk',{entries}):true;
                    book=await family<Book>(token,'book');
                } else if(path==='transactions/delete'&&old){
                    await family(token,'remove',{id:old.id,revision:old.revision});
                    result=true;
                } else if(path==='transactions/modify'&&old){
                    await family(token,'edit',entryRequest(book,data,old));
                    book=await family<Book>(token,'book');
                    result=familyView(book,'transactions/get',new URLSearchParams({id:data.id}));
                } else if(['transactions/add','transactions/add_batch','transactions/import'].includes(path)){
                    const rows:Form[]=path==='transactions/add'?[data]:body.transactions;
                    const clientId=data.clientSessionId||rows[0]?.clientSessionId||crypto.getRandomValues(new Uint32Array(4)).join('-');
                    const ids=await family<string[]>(token,'postings',{clientId,...(path==='transactions/add'?postingRequest(book,data):{entries:rows.map(row=>entryRequest(book,row))})});
                    book=await family<Book>(token,'book');
                    const saved=new Set(ids);
                    const entries=book.entries.filter(e=>e.id&&saved.has(e.id));
                    const added=familyView({...book,entries},'transactions/list/all',new URLSearchParams()) as unknown[];
                    result=path==='transactions/import'?{finished:true,importedCount:ids.length,totalCount:ids.length}:path==='transactions/add'?added[0]:added;
                } else if(path.startsWith('accounts/')||path.startsWith('transaction/categories/')){
                    const account=path.startsWith('accounts/');
                    const id=account?await changeAccount(book,token,body,path):await changeCategory(book,token,body,path);
                    book=await family<Book>(token,'book');
                    result=id===true?true:familyView(book,account?'accounts/get':'transaction/categories/get',new URLSearchParams({id}));
                } else throw new Error('家庭账本暂不支持这项操作');
            } else if(path==='transactions/import/process'){
                result=null;
            } else {
                book=await fresh(token);
                result=familyView(book,path,q);
            }
            if(result===undefined)throw new Error('当前家庭账本无法执行这项操作');
            return {config,headers:{},status:200,statusText:'OK',data:{success:true,result}};
        } catch(e) {
            const message=(e as Error).message;
            if(config.method==='post')window.alert(message);
            return Promise.reject({response:{config,status:400,data:{success:false,errorMessage:message}}});
        }
    };
    async function setDefault(token:string, accountId:string){
        if((book.defaultAccountId||'0')===accountId)return;
        await family(token,'preference',{accountId});
        book.defaultAccountId=accountId;
    }
    return {adapter,open,inventory,setDefault,get book(){return book},async refresh(token:string, force=false){return book=await fresh(token,force)},get accounts(){return book.accounts},get defaultId(){return book.defaultAccountId||'0'},admin:initial.admin,full:initial.scope==='all',readOnly:initial.readOnly};
}
