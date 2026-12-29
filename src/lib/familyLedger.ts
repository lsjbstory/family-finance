import { accountTypes, familyMinute, type Book, type Entry, type FamilyAccount, type Installment } from './family';

export const money = (fen: number) => (fen / 100).toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
export const cashTypes = ['cash', 'bank', 'wallet'];
export const invested = ['securities', 'fixed', 'fund'];
export const debts = ['credit', 'loan', 'margin', 'payable'];
export const effects = { profit: '投资损益', value: '估值变动', claim: '医疗报销', refund: '消费退款' };
export const purposes = ['日常生活', '投资理财', '借贷', '大额资产', '往来', '其他资金调拨', '待核对'];
export const holdingTypes = ['股票', 'ETF', '逆回购', '证券现金', '其他投资'];
export const day = (e: Entry) => familyMinute(e.time).slice(0, 10);
export const sum = <T>(rows: T[], fn: (row: T) => number) => rows.reduce((s, r) => s + fn(r), 0);
export const ratio = (amount: number, total: number) => total > 0 ? (amount * 100 / total).toFixed(2) + '%' : '—';
export const label = (e: Entry) => e.details?.effect && !e.details.operation ? effects[e.details.effect] : e.category || '家庭内部转账';
export const delta = (e: Entry, id: string) => e.toId === id ? e.amount
    : e.accountId !== id ? 0 : e.kind === 'income' || e.kind === 'in' ? e.amount : -e.amount;

export function availableCash(accounts: FamilyAccount[]) {
    const daily = sum(accounts.filter(a => cashTypes.includes(a.type)), a => a.balance);
    const funds = accounts.filter(a => a.type === 'fund');
    const confirmed = sum(funds, a => Math.max(0, a.available ? a.balance : Math.min(a.balance, a.limit ?? 0)));
    const incomplete = funds.some(a => a.balance > 0 && !a.available && a.limit == null);
    return { daily, confirmed, incomplete, total: daily + confirmed };
}

function purpose(e: Entry, other?: FamilyAccount): string {
    if (e.kind === 'in' || e.kind === 'out') return '家庭内部转账';
    if (e.details?.operation) return '大额资产';
    if (e.flow) return e.flow;
    if (!other) return '日常生活';
    if (invested.includes(other.type)) return '投资理财';
    if (other.type === 'payable' || other.type === 'receivable') return '往来';
    if (debts.includes(other.type)) return '借贷';
    if (other.type === 'property') return '大额资产';
    return '其他资金调拨';
}

// Each period is derived from a single permission-filtered snapshot. Undo later
// movements to obtain closing balances, then undo this period for the opening.
export function report(book: Book, period: string, cutoff?: string) {
    const from=cutoff?period:period.length===7?period+'-01':period.length===4?period+'-01-01':period;
    const through=cutoff|| (period.length===7?new Date(Date.parse(shiftMonth(period,1)+'-01')-86400000).toISOString().slice(0,10):period.length===4?period+'-12-31':period||familyMinute().slice(0,10));
    const entries = book.entries.filter(e => day(e)>=from && day(e)<=through);
    const later = book.entries.filter(e => day(e)>through);
    const accounts = book.accounts.filter(a => familyMinute(a.start).slice(0,10)<=through).map(a => {
        const end = a.balance - sum(later, e => delta(e, a.id));
        const rows = entries.filter(e => e.accountId === a.id || e.toId === a.id);
        const start = end - sum(rows, e => delta(e, a.id));
        const history = book.entries.filter(e => day(e)<=through && (e.accountId === a.id || e.toId === a.id));
        const last = history.find(e => e.details?.effect === 'value' || e.details?.effect === 'profit');
        const verified = last?.details?.verified;
        const mismatch = verified !== undefined && last && end - sum(history.slice(0, history.indexOf(last)), e => delta(e, a.id)) !== verified;
        const holdings = !mismatch && history[0] === last ? last?.details?.holdings : undefined;
        return { ...a, rows, startBalance: start, end, last, mismatch, holdings };
    });
    const cash = accounts.filter(a => cashTypes.includes(a.type));
    const movements = entries.flatMap(e => {
        const source = cash.find(a => a.id === e.accountId);
        const target = cash.find(a => a.id === e.toId);
        if (!!source === !!target) return [];
        const other = accounts.find(a => a.id === (source ? e.toId : e.accountId));
        return [{ entry: e, amount: source ? delta(e, source.id) : e.amount, purpose: purpose(e, other),
            title: other ? accountTypes[other.type] + (source ? ' · 转出' : ' · 转入') : label(e) }];
    });
    const incomes = entries.filter(e => e.kind === 'income' && !e.details?.effect);
    const expenses = entries.filter(e => e.kind === 'expense');
    const income = sum(incomes, e => e.amount);
    const expense = sum(expenses, e => e.amount);
    const profit = sum(entries, e => e.details?.effect === 'profit' ? e.amount : 0);
    const revaluation = sum(entries, e => e.details?.effect === 'value' ? e.amount : 0);
    const claims = sum(entries, e => e.details?.effect === 'claim' ? e.amount : 0);
    const opening = sum(cash, a => a.startBalance);
    const closing = sum(cash, a => a.end);
    const inflow = sum(movements, m => Math.max(0, m.amount));
    const outflow = sum(movements, m => Math.max(0, -m.amount));
    const assets = sum(accounts, a => Math.max(a.end, 0));
    const debt = sum(accounts, a => Math.max(-a.end, 0));
    const change = assets - debt - sum(accounts, a => a.startBalance);
    const internal = sum(entries, e => e.kind === 'in' ? e.amount : e.kind === 'out' ? -e.amount : 0);
    const difference = change - (income - expense + profit + revaluation + claims + internal);
    return { from,through,entries, accounts, movements, incomes, expenses, income, expense, profit, revaluation, claims,
        opening, closing, inflow, outflow, assets, debt, change, internal, difference };
}

export type Report = ReturnType<typeof report>;

export function allocation(r: Report, investmentOnly: boolean) {
    const groups = new Map<string, { name: string; value: number; parts: { name: string; value: number }[] }>();
    function add(key: string, name: string, value: number) {
        if (!value) return;
        const group = groups.get(key) || { name: key, value: 0, parts: [] };
        group.parts.push({ name, value });
        group.value += value;
        groups.set(key, group);
    }
    for (const a of r.accounts) {
        if (a.end <= 0 || (investmentOnly && !invested.includes(a.type))) continue;
        if (a.type === 'securities') {
            let rest = a.end;
            for (const [name, value] of Object.entries(a.holdings || {})) {
                add(name, a.name, value);
                rest -= value;
            }
            add('证券待分类', a.name, rest);
        } else {
            add(debts.includes(a.type) ? '账户溢缴款' : accountTypes[a.type], a.name, a.end);
        }
    }
    return [...groups.values()].sort((a, b) => b.value - a.value);
}

export function shiftMonth(month: string, shift: number) {
    const date = new Date(month + '-01T00:00:00Z');
    date.setUTCMonth(date.getUTCMonth() + shift);
    return date.toISOString().slice(0, 7);
}

// Statements are projections from posted purchases and confirmed repayments.
// They never create new ledger entries. Unallocated payments stay separate.
export function distribute(first: string, count: number, principal: number, fee: number | null = null): Installment[] {
    const part = Math.trunc(principal / count);
    return Array.from({ length: count }, (_, i) => ({ month: shiftMonth(first,i), principal: i + 1 === count ? principal - part * i : part, fee, paid: 0 }));
}
export function statements(book: Book, card: FamilyAccount) {
    type Line = { source?: string; name: string; amount: number; entry?: Entry };
    type Bill = { month: string; due: number; paid: number; converted: number; normal: number; lines: Line[]; receipts: Entry[] };
    const months = new Map<string,Bill>();
    function get(month: string): Bill {
        if (!months.has(month)) months.set(month,{month,due:0,paid:0,converted:0,normal:0,lines:[],receipts:[]});
        return months.get(month)!;
    }
    const pending: Entry[] = [];
    const plans: { source: string; title: string; rows: Installment[]; principal: number }[] = [];
    function add(source: string, rows: Installment[], title: string, entry?: Entry) {
        const principal = sum(rows,r=>r.principal);
        plans.push({source,title,rows,principal});
        rows.forEach((r,i) => {
            const bill = get(r.month);
            bill.lines.push({source,name: title + ' · 第 ' + (i+1) + '/' + rows.length + ' 期', amount:r.principal,entry});
            bill.due += r.principal;
        });
    }
    const schedules = card.schedules || {};
    card.plans?.forEach((plan,i)=>{
        const key='opening'+(i+2);
        add(key,schedules[key]||distribute(plan.bill,plan.periods,plan.principal),'期初剩余分期 '+(i+2));
    });
    if (card.plan) add('opening',schedules['opening'] || distribute(card.plan.bill,card.plan.periods,card.plan.principal),'期初剩余分期');
    for (const e of book.entries) {
        if (e.accountId !== card.id && e.toId !== card.id) continue;
        if (e.kind === 'expense' || e.kind === 'out' || (e.kind === 'transfer' && e.accountId === card.id)) {
            const posted=e.details?.postingDate || day(e);
            const first = e.details?.bill || shiftMonth(posted.slice(0, 7), Number(posted.slice(-2)) > card.billDay ? 1 : 0);
            if (e.details?.periods || (e.id && schedules[e.id])) {
                const source=e.id || String(e.time);
                add(source, schedules[source] || distribute(first,e.details!.periods!, e.amount),label(e),e);
            } else {
                const bill = get(first);
                bill.lines.push({name:label(e),amount:e.amount,entry:e});
                bill.due += e.amount;
                if (e.kind === 'expense' && !e.details?.feeFor) bill.normal += e.amount;
            }
        } else if (e.kind === 'transfer' && e.details?.bill) {
            const bill = get(e.details.bill);
            bill.paid += e.amount;
            bill.receipts.push(e);
        } else pending.push(e);
    }
    for (const [source,rows] of Object.entries(schedules)) {
        if (!/^\d{4}-\d{2}$/.test(source)) continue;
        const bill = get(source);
        bill.converted = sum(rows, r=>r.principal);
        bill.due -= bill.converted;
        add(source,rows,source+' 账单分期');
    }
    return { months: [...months.values()].sort((a,b)=>a.month.localeCompare(b.month)), pending,
        plans: plans.map(plan => {
            const lines = plan.rows.map(r => {
                const bill = get(r.month);
                const posted = bill.lines.find(l=>l.entry?.details?.feeFor === plan.source+'/'+r.month);
                const actual = r.principal + (posted?.amount || 0);
                const paid = bill.due > 0 && bill.paid === bill.due ? actual : r.paid;
                return { ...r, posted, applied: paid, settled: paid === actual && (!r.fee || !!posted) };
            });
            return { ...plan, lines, paid: sum(lines,l=>l.applied), fees: sum(lines,l=>l.fee || 0), count: lines.filter(l=>l.settled).length };
        }) };
}

export function assetResult(book: Book, asset: FamilyAccount, year = '') {
    const p = asset.asset;
    const begin = (p?.bought || familyMinute(asset.start)).slice(0,4);
    if (year && (year < begin || (p?.sold && year > p.sold.slice(0,4)))) return;
    const sold = !!p?.sold && (!year || p.sold.slice(0,4) <= year);
    const snapshot = report(book,year);
    const a = snapshot.accounts.find(a=>a.id===asset.id);
    if (!a) return;
    const loan = snapshot.accounts.find(v=>v.id===p?.loanId);
    const repayments = snapshot.entries.filter(e=>e.toId && (e.toId===loan?.id || p?.additionalLoans?.includes(e.toId)) && !e.details?.operation &&
        (!p?.bought || familyMinute(e.time)>=p.bought) && (!p?.sold || familyMinute(e.time)<=p.sold));
    const related = snapshot.entries.filter(e=>!e.details?.operation && (e.details?.assetId === asset.id ||
        (e.kind==='expense' && e.batch && repayments.some(v=>v.batch===e.batch))));
    const expense = sum(related, e=>e.kind==='expense'?e.amount:0);
    const income = sum(related, e=>e.kind==='income'?e.amount:0);
    const basis = p?.bought && (!year || year === begin) ? asset.cost : a.startBalance;
    const residual = sold ? p!.proceeds - p!.fee : a.end;
    const valuationDate = a.last ? day(a.last) : (p?.bought || familyMinute(a.start)).slice(0,10);
    return { basis, valuationDate, expense, income, related, repayments, loan, sold, value: a.end, residual, cost: basis + expense - income - residual };
}
