export type Stock={assignment?:StockAssignment;id:string;name:string;alias:string;place:string;unit:string;quantity:number;state:string;updated:string;revision:number;purchases?:string[]};
export type Party={name:string;people:string[]};
export type Charge={date:string;name:string;amount:number;paidBy:number;payer:string;author:string;byPeople:boolean;exact?:number[][];included:string[][];shares:number[]};
export type Arrangement={from:number;to:number;amount:number};
export type Trip={id:string;revision:number;name:string;state:string;parties:Party[];charges:Charge[];lines:Arrangement[]};
export type Participation={favorite?:boolean;activity:Trip;party:number;organizer:boolean};
export type AccessTools={directory?:DirectoryMember[];themeColor?:string;joined:boolean;inventory:boolean;sharing:boolean;finance:boolean;items:Stock[];activities:Participation[]};
export type Due={contact:string;receive:boolean;amount:number;settled:number};
export type Settlement={id:string;source:string;name:string;revision:number;lines:Due[];share:number;payable:string;receivable:string};

export function shares(c:Charge){
    if(c.exact)return c.exact.map(row=>row.reduce((subtotal,v)=>subtotal+v,0));
    const weights=c.included.map(p=>c.byPeople?p.length:Number(!!p.length));
    const total=weights.reduce((s,n)=>s+n,0);
    const result=weights.map(n=>total?Math.floor(c.amount*n/total):0);
    const left=c.amount-result.reduce((s,n)=>s+n,0);
    const order=weights.map((n,i)=>({i,rem:total?c.amount*n%total:0})).sort((a,b)=>b.rem-a.rem);
    for(const {i} of order.slice(0,left))if(total)result[i]!++;
    return result;
}
export function pairwise(a:Trip){
    const result:Arrangement[]=[];
    for(let i=0;i<a.parties.length;i++)for(let j=i+1;j<a.parties.length;j++){
        const n=a.charges.reduce((s,c)=>s+(c.paidBy===i?c.shares[j]!:c.paidBy===j?-c.shares[i]!:0),0);
        if(n)result.push({from:n>0?j:i,to:n>0?i:j,amount:Math.abs(n)});
    }
    return result;
}
export function ownDues(p:Participation):Due[]{
    const {party,activity:a}=p;
    return a.lines.filter(l=>l.from===party||l.to===party).map(l=>({contact:a.parties[l.from===party?l.to:l.from]!.name,receive:l.to===party,amount:l.amount,settled:0}));
}

export type DirectoryMember={id:string;name:string;disabled:boolean;self:boolean};
export type StockAssignment={buyer:string;users:string[]};
export function partyCopy(p:Party):Party {
    return {name:p.name,people:[...p.people]};
}
export function draftParty(p:Party):Party {
    const people=p.people.map(n=>n.trim());
    return {name:p.name.trim()||[...(people[0]||'')].slice(0,31).join('')+'家',people};
}
export function rosterValid(people:string[]){
    return people.length>0 && people.length<=100 && people.every(n=>!!n.trim() && n===n.trim() && [...n].length<=32) && new Set(people).size===people.length;
}
// Historical charges keep their attendee snapshot. Expand only a new edit draft.
export function editCharge(c:Charge,parties:Party[]):Charge {
    const draft:Charge=JSON.parse(JSON.stringify(c));
    if(c.exact){
        draft.exact=parties.map((p,i)=>p.people.map(person=>{
            const k=c.included[i]!.indexOf(person);
            return k<0?0:c.exact![i]![k]!;
        }));
        draft.included=parties.map(p=>[...p.people]);
    }
    return draft;
}
