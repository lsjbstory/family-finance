import { family, type Book, type FamilyAccount } from './family';

// Same amounts as the two-month design example, moved back a year to avoid future dates.
export async function createSample(a: string, b: string, ownerId: string, memberId: string) {
    const account = (name: string, accountType: FamilyAccount['type'], opening = 0, options = {}) =>
        family(a, 'account', { name, accountType, openingDate: '2025-12-01', ownerId, opening: opening * 100, ...options });
    const bank = await account('日常卡', 'bank', 20000);
    const second = await account('贷款配套卡', 'bank');
    const wallet = await account('家人钱包', 'wallet', 500, { ownerId: memberId });
    const cash = await account('手头现金', 'cash', 100);
    const old = await account('停用旧卡', 'bank', 400);
    await family(a, 'update_account', { id: old, name: '停用旧卡', hidden: true });
    const limited = await account('公积金', 'restricted', 10000);
    const advance = await account('单位应收', 'receivable');
    const due = await account('旅行应收', 'receivable');
    const fund = await account('余额宝', 'fund', 2000, { available: true });
    const stock = await account('证券账户', 'securities');
    const car = await account('车辆估值', 'property', 90000);
    const card = await account('信用卡', 'credit', 0, { billDay: 4 });
    const loan = await account('贷款本金', 'loan');
    const margin = await account('证券融资', 'margin');
    const payable = await account('旅行应付', 'payable');
    let minute = 0;
    const at = (date: string) => (date.startsWith('12') ? '2025-' : '2026-') + date + 'T10:' + String(minute++ % 60).padStart(2, '0');
    const post = (date: string, accountId: string, amount: number, category: string, extra = {}) =>
        family(a, 'entry', { occurredAt: at(date), kind: 'expense', accountId, amount: amount * 100, category, ...extra });
    const income = (date: string, id: string, amount: number, category: string, extra = {}) =>
        post(date, id, amount, category, { kind: 'income', ...extra });
    const move = (date: string, from: string, toId: string, amount: number, category: string, bill?: string) =>
        post(date, from, amount, category, { kind: 'transfer', toId, bill });
    const split = (date: string, category: string, one: number, two: number, other: string) => {
        const occurredAt = at(date);
        return family(b, 'batch', { total: (one + two) * 100, entries: [
            { kind: 'expense', accountId: bank, amount: one * 100, category, occurredAt },
            { kind: 'expense', accountId: other, amount: two * 100, category, occurredAt }
        ] });
    };
    const wages = async (month: string) => {
        await income(month + '-01', bank, 12000, '工资收入');
        await income(month + '-02', limited, 2000, '公积金缴存');
    };
    const expenseRoot=(await family<Book>(a,'book')).classes.find(c=>c.type===2&&c.parentId==='0')!;
    for(const name of ['购物','旅行分摊'])await family(a,'class',{name,type:2,parentId:expenseRoot.id});
    await wages('12');
    await move('12-03', bank, wallet, 300, '家庭转账');
    await move('12-03', bank, cash, 500, '取现');
    await split('12-04', '购物', 90, 10, wallet);
    await post('12-05', card, 6000, '家电', { periods: 12 });
    await post('12-06', card, 300, '购物');
    const refundOf = await post('12-07', bank, 500, '服装');
    await move('12-08', bank, advance, 300, '出差垫付');
    await move('12-10', loan, second, 10000, '贷款提款');
    await move('12-11', second, bank, 10000, '调入活期');
    await move('12-12', bank, fund, 1000, '转入理财');
    await post('12-13', fund, 100, '餐饮');
    await post('12-14', cash, 60, '水果');
    await move('12-15', bank, stock, 10000, '银行转证券');
    await income('12-16', stock, 0, '买入核对', { effect: 'profit', verified: 1000000, holdings: { 股票: 1000000 } });
    await move('12-17', margin, stock, 5000, '融资买入');
    await split('12-18', '旅行分摊', 270, 60, payable);
    await move('12-18', bank, due, 90, '旅行代付');
    await post('12-19', bank, 600, '医疗');
    await post('12-21', bank, 400, '医疗');
    await post('12-23', bank, 2000, '房租');
    await post('12-24', bank, 300, '保费');
    await income('12-30', fund, 12, '理财核对', { effect: 'profit', verified: 291200 });
    await income('12-31', stock, -1000, '证券核对', { effect: 'profit', verified: 1400000, holdings: { 股票: 1400000 } });
    await wages('01');
    await post('01-03', bank, 200, '餐饮');
    const receipt = at('01-04');
    await family(a, 'batch', { total: 50000, entries: [
        { accountId: advance, toId: bank, kind: 'transfer', amount: 30000, category: '收回垫款', occurredAt: receipt },
        { accountId: bank, kind: 'income', amount: 20000, category: '出差补贴', occurredAt: receipt }
    ] });
    await post('01-05', bank, 300, '服装', { effect: 'refund', refundOf });
    await move('01-06', due, bank, 90, '收回旅行垫款');
    await move('01-06', bank, payable, 60, '付清旅行欠款');
    await move('01-07', limited, bank, 600, '提取公积金');
    await post('01-08', bank, 600, '物业费');
    await income('01-09', bank, 15, '存款利息');
    await income('01-11', wallet, 5, '消费返现');
    await move('01-12', bank, second, 1100, '备款');
    const debit = at('01-13');
    await family(a, 'batch', { total: 110000, entries: [
        { accountId: second, toId: loan, kind: 'transfer', amount: 100000, category: '偿还本金', occurredAt: debit },
        { accountId: second, kind: 'expense', amount: 10000, category: '贷款利息', occurredAt: debit }
    ] });
    await income('01-14', stock, 0, '卖出核对', { effect: 'profit', verified: 1400000, holdings: { 证券现金: 1400000 } });
    await move('01-14', stock, margin, 5000, '结清融资');
    await income('01-14', stock, -50, '融资利息', { effect: 'profit', verified: 895000, holdings: { 证券现金: 895000 } });
    await move('01-15', stock, bank, 8950, '证券转银行');
    await move('01-16', bank, card, 800, '信用卡还款', '2026-01');
    await move('01-17', fund, bank, 500, '转回活期');
    await income('01-18', bank, 600, '医疗报销', { effect: 'claim', year: 2025 });
    await income('01-18', bank, 200, '住院津贴');
    await income('01-20', bank, 3000, '公司跟投');
    await post('01-23', bank, 2000, '房租');
    await income('01-30', fund, -10, '理财核对', { effect: 'profit', verified: 240200 });
    await income('01-31', car, -2000, '车辆重新估值', { effect: 'value', verified: 8800000 });
    const data = await family<Book>(a, 'book');
    for (const c of data.classes.filter(c => c.parentId !== '0' && c.type !== 3)) {
        const group = c.type === 1 ? (['工资收入','公积金缴存'].includes(c.name) ? '稳定收入' : '偶发收入')
            : ['房租','保费','贷款利息','物业费'].includes(c.name) ? '固定支出'
            : ['家电','医疗','旅行分摊'].includes(c.name) ? '偶发支出' : '日常支出';
        const flow = ['公司跟投','存款利息'].includes(c.name) ? '投资理财'
            : c.name === '贷款利息' ? '借贷' : c.name === '旅行分摊' ? '往来' : '日常生活';
        await family(a, 'class', { ...c, group, flow });
    }
}
