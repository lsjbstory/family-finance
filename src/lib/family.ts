export interface Access {
    inventory?:boolean;sharing?:boolean;
    scope: 'none' | 'own' | 'all' | 'selected';
    readOnly: boolean;
    disabled: boolean;
    accountIds: string[];
    linked?: boolean;
}

export interface Member {
    realName?: string;
    id: string;
    name: string;
    access?: Access;
}

export const accountTypes = {
    cash: '手头现金', bank: '银行活期', wallet: '电子钱包', fixed: '定期存款', fund: '货币基金',
    securities: '证券资产', restricted: '住房公积金', receivable: '应收款', property: '大额实物资产',
    credit: '信用卡', loan: '贷款本金', margin: '证券融资', payable: '应付款'
};

export interface Installment {
    month: string; principal: number; fee: number | null; paid: number;
}
export interface Asset {
    additionalLoans?:string[];
    price: number; bought?: string; loanId: string; borrowed: number; sold?: string; method?: string;
    proceeds: number; fee: number; fees?: {name:string;amount:number}[]; repaid: number; revision: number;
}
export interface Broker {
    marginId:string; debt:number; net:number; market?:number; available?:number;
    withdrawable?:number; collateral?:number; coverage?:number;
}
export interface Trade {
    ref:string; time:string; code:string; product:'股票'|'ETF'; kind:'期初'|'买入'|'卖出'|'分红'|'费用'|'估值';
    units:number; value:number; fee:number; cost?:number;
}
export interface Appearance {
    icon: string; color: string; custom?: string;
}

export interface FamilyAccount {
    group?:string; creditLimit?:number; dueDay?:number; lastReconciledTime?:number;
    appearance?: Appearance;
    trades?:Trade[]; tradeVersion?:number;
    id: string; name: string; balance: number; ownerId: string; start: number;
    type: keyof typeof accountTypes; hidden: boolean; billDay: number; cost: number; available: boolean;
    plans?: {principal:number;periods:number;bill:string}[]; limit?: number | null; plan?: { principal: number; periods: number; bill: string };
    asset?: Asset; sold?: string; schedules?: Record<string, Installment[]>; scheduleVersion?: number;
}

export interface FamilyClass {
    appearance?: Appearance;
    id: string; name: string; parentId: string; type: number; hidden: boolean; order: number; group: string; flow: string;
}

export interface Entry {
    pictures?:{pictureId:string;originalUrl:string}[]; hideAmount?:boolean; geoLocation?:{latitude:number;longitude:number};
    tagIds?: string[]; id?: string; revision?: number; time: number; kind: 'income' | 'transfer' | 'expense' | 'in' | 'out';
    accountId: string; toId?: string; amount: number; category?: string; categoryId?: string; parent?: string;
    group?: string; flow?: string; batch?: string; refundOf?: string;
    details?: { contact?:string; event?:string; postingDate?:string; effect?: 'profit' | 'value' | 'claim' | 'refund'; year?: number; periods?: number;
        assetId?: string; operation?: 'buy' | 'sell' | 'broker' | 'aa'; broker?:Broker; feeFor?: string;
        bill?: string; holdings?: Record<string, number>; verified?: number };
    createdBy?: string; updatedBy?: string; beneficiaryId?: string; comment?: string;
}

export interface Book {
    settlements?:import('./familyTools').Settlement[];
    records?:import("./familyRecords").LedgerRecord[];
    defaultAccountId?: string;
    categoryIcons?: Record<string,Appearance>;
    joined: boolean;
    me: string;
    admin: boolean;
    readOnly: boolean;
    scope: Access['scope'];
    members: Member[];
    accounts: FamilyAccount[];
    classes: FamilyClass[];
    balance: number;
    income: number;
    expense: number;
    entries: Entry[];
}

// Family inputs and month boundaries use the same UTC+8 clock as the ledger.
export function familyMinute(seconds = Date.now() / 1000): string {
    return new Date((seconds + 8 * 3600) * 1000).toISOString().slice(0, 16);
}

export function previousMonth(): string {
    const date = new Date(familyMinute().slice(0, 7) + '-01T00:00:00Z');
    date.setUTCMonth(date.getUTCMonth() - 1);
    return date.toISOString().slice(0, 7);
}

export const financeRelease = true;
export const familyBrand = 'Family Finance';
export class FamilyInputError extends Error {}

export async function request<T>(path: string, token: string, body?: object): Promise<T> {
    const headers = new Headers({ 'Content-Type': 'application/json', 'X-Timezone-Offset': '480' });
    if (token) headers.set('Authorization', 'Bearer ' + token);
    const response = await fetch('/api/' + path + '.json', {
        method: body ? 'POST' : 'GET', body: JSON.stringify(body), headers, cache: 'no-store', redirect: 'error'
    });
    const result = await response.json().catch(()=>{throw new Error('服务器响应异常，请稍后重试。')});
    if(!result || typeof result.success!=='boolean')throw new Error('服务器响应异常，请稍后重试。');
    if (!response.ok || !result.success) {
        if (path === 'aa/guest') {
            if (response.status === 403) throw new Error('链接已失效或已在其他浏览器打开，请联系发起人重新邀请。');
            if (response.status === 409) throw new Error('活动已更新，请返回明细刷新，核对后再记账。');
            throw new Error('请核对费用和活动状态，返回明细刷新后重试。');
        }
        if (result.errorCode === 200022) throw new FamilyInputError('请填写有效的日期和时间，不能晚于现在。');
        if (result.errorCode === 205028) throw new FamilyInputError('发生时间早于账户起记时间，请核对日期和账户。');
        if (result.errorCode === 201038) throw new FamilyInputError('请核对原消费日期和已退金额。退款不能早于原消费，累计不能超过实付金额。');
        if (result.errorCode === 201039) throw new FamilyInputError('请核对实物资产的持有日期、估值、付款账户及未还本金。处置后改动估值须先撤销处置。');
        if (result.errorCode === 201040) throw new FamilyInputError('请核对账单月份、本金合计、已还分配和已入账的费用。已转分期的本金不能重复使用。');
        if (result.errorCode === 201041) throw new FamilyInputError('请核对总资产、负债和持仓构成。新核对的时间须晚于这两个账户的上一次核对，撤销请从最近一次开始。');
        if (result.errorCode === 201042) throw new FamilyInputError('请核对流水号、日期、品种和持仓。不能超卖或重复建期初，估值数量要与当时持有量一致。');
        if (result.errorCode === 206006) throw new FamilyInputError('分类仍有子分类或使用记录，可以先隐藏。');
        if (result.errorCode === 201016) throw new Error('此账号已停用，请联系家庭管理员。');
        if (path.startsWith('2fa/')) throw new Error('验证失败，请核对验证码或恢复码。');
        if (path === 'authorize') throw new Error('登录失败，请核对账号和密码。');
        if(path==='register'&&financeRelease){
            const field=String(result.errorMessage||'');
            if(field.includes('"password"')) throw Error('密码需要 12 至 128 个字符。');
            if(field.includes('"username"')||field.includes('"email"')) throw Error('账号请用 1 至 32 位字母、数字或下划线。');
            if(result.errorCode===200000)throw Error('请核对昵称、账号及密码的格式。');
            if(result.errorCode===200001)throw Error('创建账号时写入失败，请查看应用日志。');
            throw Error('请核对账号、昵称和临时密码。过期或已使用的邀请不能重复使用。');
        }
        if (path === 'register') throw new Error(financeRelease ? '创建失败，请核对安装码或邀请码、账号名和密码。已用过的码不能重复使用。' : '注册失败，请换一个虚构账号名再试。');
        if (path.endsWith('/join')) throw new Error('无法加入，请确认邀请码有效，且当前账号尚未加入家庭。');
        if (response.status === 409) throw new Error('流水或估值时的余额已经变化。已刷新账本，请重新核对。');
        if (response.status === 403) throw new Error('暂时无权访问，请让家庭管理员检查权限。');
        if (response.status === 401) throw new Error('登录已失效或被停用。恢复后请重新登录。');
        if (response.status === 400) throw new FamilyInputError('未能保存，请核对金额、日期、账户和分类是否可用。');
        throw new Error('未能保存，请检查名称是否重复、金额和账户是否正确。');
    }
    return result.result;
}

export class SecondFactor extends Error {
    constructor(readonly ticket: string) { super(); }
}

export async function signIn(username: string, password: string, register: boolean, familyCode = '', nickname = ''): Promise<string> {
    const auth: { token: string; need2FA?: boolean } = register
        ? await request<{ token: string }>('register', '', {
            username, password, familyCode, nickname: nickname || username, email: username + (financeRelease ? '@family.invalid' : '@example.invalid'),
            language: 'zh-Hans', defaultCurrency: 'CNY', categories: []
        })
        : await request<{ token: string }>('authorize', '', { loginName: username, password });
    if (!auth.token) throw new Error('登录未完成。');
    if (auth.need2FA) throw new SecondFactor(auth.token);
    return auth.token;
}

export function family<T = string>(token: string, action: string, body?: object): Promise<T> {
    return request<T>('v1/family/' + action, token, body);
}
