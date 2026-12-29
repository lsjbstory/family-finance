<script setup lang="ts">
import { investmentPeriod } from './lib/familyInvestment';
import FamilyIcon from './FamilyIcon.vue';
import FamilyChart from './FamilyChart.vue';
import {dealings} from './lib/familyRecords';
import { computed, ref, watch } from 'vue';
import { accountTypes, familyMinute, type Book, type Entry } from './lib/family';
import { allocation, day, delta, invested, label, money, ratio, report, shiftMonth, sum, type Report } from './lib/familyLedger';

const props = defineProps<{ book: Book; month: string; view: Report }>();
const emit = defineEmits<{ open: [entry: Entry] }>();
const page = ref('收支表');
const analysis = ref(false);
const onlyInvest = ref(false);
const today=familyMinute().slice(0,10);
const from=ref(''),through=ref('');
const range=ref<string[]>([]);
watch(()=>props.month,()=>{range.value=[]});
const view=computed(()=>range.value.length?report(props.book,range.value[0]!,range.value[1]):props.view);
const previous=computed(()=>{
    if(!range.value.length)return props.month?report(props.book,shiftMonth(props.month,-1)):undefined;
    const start=Date.parse(view.value.from),end=Date.parse(view.value.through);
    const date=(t:number)=>new Date(t).toISOString().slice(0,10);
    return report(props.book,date(2*start-end-86400000),date(start-86400000));
});
const parties=computed(()=>dealings(props.book,view.value.entries));
const company=computed(()=>view.value.incomes.filter(e=>e.category?.includes('跟投')||e.parent?.includes('跟投')));
const annual=computed(()=>view.value.through.slice(0,4));
const name = (id: string) => props.book.accounts.find(a => a.id === id)?.name;
const total = (rows: { amount: number }[]) => sum(rows, v => v.amount);

interface Detail { entry: Entry; amount: number; title: string; group: string }
function groupRows(rows: Detail[]) {
    const groups = new Map<string, Detail[]>();
    for (const row of rows) {
        const key = analysis.value ? row.group : row.title;
        if (!groups.has(key)) groups.set(key, []);
        groups.get(key)!.push(row);
    }
    return [...groups].map(([title, lines]) => ({ title, lines, amount: total(lines) })).sort((a, b) => b.amount - a.amount);
}
const blocks = computed(() => {
    if (page.value === '收支表') {
        const section = (title: string, rows: Entry[]) => ({ title, total: total(rows), groups: groupRows(rows.map(entry => ({
            entry, amount: entry.amount, title: [entry.parent, entry.category].filter(Boolean).join(' / '), group: entry.group || '未指定'
        }))) });
        return [section('收入', view.value.incomes), section('净支出', view.value.expenses)];
    }
    return [1, -1].map(sign => {
        const rows = view.value.movements.filter(m => m.amount * sign > 0).map(m => ({ ...m, amount: m.amount * sign, group: m.purpose }));
        return { title: sign > 0 ? '现金流入' : '现金流出', total: total(rows), groups: groupRows(rows) };
    });
});
const investment = computed(()=>investmentPeriod(view.value));
const investments = computed(() => sum(view.value.accounts, a => invested.includes(a.type) ? Math.max(0, a.end) : 0));
const allocationRows = computed(() => {
    const old = previous.value ? allocation(previous.value, onlyInvest.value) : [];
    const current = allocation(view.value, onlyInvest.value);
    const before = sum(old, a => a.value);
    const after = sum(current, a => a.value);
    const keys = new Set([...current, ...old].map(g => g.name));
    return [...keys].map(key => {
        const item = current.find(g => g.name === key);
        const value = item?.value || 0;
        const last = old.find(g => g.name === key)?.value || 0;
        return { name: key, parts: item?.parts, last, priorShare:ratio(last,before), value, share: ratio(value, after), percent: after ? value * 100 / after : 0,
            change: value - last, points: before && after ? ((value / after - last / before) * 100).toFixed(2) : '—' };
    });
});
const sameScope = computed(() => !!previous.value && !previous.value.accounts.some(a=>a.mismatch)
    && view.value.accounts.length === previous.value.accounts.length && view.value.accounts.every(a=>previous.value!.accounts.some(b=>a.id===b.id)));
const currentYear = computed(() => annual.value);
const year = computed(() => report(props.book, currentYear.value));
const offsets = computed(() => props.book.entries.filter(e => e.details?.effect === 'claim' && String(e.details.year) === currentYear.value));
const restricted = computed(() => sum(view.value.incomes, e => view.value.accounts.find(a => a.id === e.accountId)?.type === 'restricted' ? e.amount : 0));
const cashBridge = computed(() => view.value.closing - view.value.opening - view.value.income + view.value.expense);
const special = computed(() => view.value.entries.filter(e => e.details?.effect && e.details.effect !== 'refund'));
const inconsistent = computed(() => view.value.accounts.some(a => a.mismatch));
</script>

<template>
    <section class="reports">
        <div class="choices tabs">
            <button v-for="s in ['收支表','现金流量表','资产负债表','资产配置表']" :key="s" :class="{ light: page !== s }" @click="page = s">{{ s }}</button>
        </div>
        <details>
            <summary>自定期间与资产截止日</summary>
            <form @submit.prevent="range=[from,through]">
                <div class="fields"><label>起始日<input required type="date" :max="through||today" v-model="from"></label>
                <label>截止日<input required type="date" :min="from" :max="today" v-model="through"></label></div>
                <div class="choices"><button>应用区间</button><button type="button" class="light" @click="range=[today.slice(0,4)+'-01-01',today]">今年</button>
                <button type="button" class="link" @click="range=[]">恢复上方期间</button></div>
            </form>
        </details>
        <div class="row">
            <h2>{{ range.length?range.join(' 至 '):month || '全部期间' }} · {{ page }}</h2>
            <button class="link" @click="analysis = !analysis">{{ analysis ? '返回普通视图' : '分析视图' }}</button>
        </div>
        <small>{{ book.scope === 'all' ? '全家合计' : '可见账户合计' }} · 人民币元 · 截至 {{ view.through>today?today:view.through }}</small>
        <p v-if="!view.accounts.length">所选期间尚无已起记的可见账户。</p>
        <template v-else>
            <p v-if="inconsistent" role="alert">历史流水与已核对的估值不一致。下方按账面金额展示，请复核估值记录。</p>
            <template v-if="page === '收支表' || page === '现金流量表'">
                <div class="metrics">
                    <div v-if="page === '现金流量表'">期初现金<b>{{ money(view.opening) }}</b></div>
                    <div v-for="b in blocks" :key="b.title">{{ b.title }}<b>{{ money(b.total) }}</b></div>
                    <div>{{ page === '收支表' ? '收支结余' : '净增加' }}<b>{{ money(page === '收支表' ? view.income - view.expense : view.inflow - view.outflow) }}</b></div>
                    <div v-if="page === '现金流量表'">期末现金<b>{{ money(view.closing) }}</b></div>
                </div>
                <small v-if="page === '收支表'">其中受限收入 {{ money(restricted) }} 元。退款按到账月冲减原分类支出。</small>
                <small v-else>只含活期、钱包和手头现金。范围内互转已抵销，期内新建账户的期初金额并入起点。</small>
                <FamilyChart :page="page" :month="month" :view="view" :blocks="blocks" :allocation-rows="allocationRows" :only-invest="onlyInvest" />
                <details v-if="company.length"><summary><span class="value-label">公司跟投到账</span><span>{{ money(total(company)) }} 元</span></summary>
                    <button v-for="e in company" :key="e.id" class="detail" @click="emit('open',e)"><span class="value-label">{{ day(e) }} {{ label(e) }}</span><span>{{ money(e.amount) }}</span></button>
                </details>
                <details v-if="parties.length"><summary>按对象与事项查看收送及往来</summary>
                    <details v-for="p in parties" :key="p.name"><summary><span class="value-label">{{ p.name }}</span><span class="value-pair">收入 {{ money(p.received) }} · 支出 {{ money(p.paid) }}</span></summary>
                        <small>往来增加 {{ money(p.out) }} · 减少 {{ money(p.back) }} · 本期净变动 {{ money(p.out-p.back) }}。应收为正，应付为负。</small>
                        <button v-for="e in p.rows" :key="e.id" class="detail" @click="emit('open',e)"><span class="value-label">{{ day(e) }} {{ label(e) }}</span><span>{{ money(e.amount) }}</span></button>
                    </details>
                </details>
                <details v-for="b in blocks" :key="b.title" open>
                    <summary><span class="value-label">{{ b.title }}</span><span>{{ money(b.total) }}</span></summary>
                    <small v-if="!b.groups.length">本期无记录</small>
                    <details v-for="g in b.groups" :key="g.title">
                        <summary><FamilyIcon v-if="!analysis && page==='收支表'" :name="g.title" :appearance="book.classes.find(c=>c.id===g.lines[0]?.entry.categoryId)?.appearance || book.categoryIcons?.[g.lines[0]?.entry.categoryId || '']" /><span class="value-label">{{ g.title }}</span> <b>{{ money(g.amount) }}</b></summary>
                        <small v-if="page==='收支表' && b.title==='净支出' && g.lines.some(r=>r.amount<0)">当期购买 {{ money(sum(g.lines,r=>Math.max(0,r.amount))) }} 元 · 当期退款 {{ money(sum(g.lines,r=>Math.max(0,-r.amount))) }} 元</small>
                        <button v-for="(r,i) in g.lines" :key="i" class="detail" @click="emit('open',r.entry)">
                            <span class="value-label">{{ day(r.entry) }} · {{ label(r.entry) }} {{ r.entry.comment }}</span>
                            <b>{{ money(r.amount) }}</b>
                            <small>{{ name(r.entry.accountId) }}{{ r.entry.toId ? ' → ' + name(r.entry.toId) : '' }}{{ r.entry.batch ? ' · 组合明细' : '' }}</small>
                        </button>
                    </details>
                </details>
                <details v-if="page === '收支表' && (month || range.length)">
                    <summary>{{ currentYear }} 年 · 医疗报销与年度收支</summary>
                    <p>已记录收入 {{ money(year.income) }}，原净支出 {{ money(year.expense) }}。减去归属该年度的报销 {{ money(total(offsets)) }}，实际承担 {{ money(year.expense - total(offsets)) }}，调整后结余 {{ money(year.income - year.expense + total(offsets)) }}。</p>
                    <small>仅含已记流水，报销统计至 {{ familyMinute().slice(0,10) }}。月报保留实际付款和到账日期。</small>
                    <button v-for="e in offsets" :key="e.id" class="detail" @click="emit('open',e)"><span class="value-label">{{ day(e) }} 报销到账</span> <b>{{ money(e.amount) }}</b></button>
                </details>
                <details v-if="page === '现金流量表'">
                    <summary><span class="value-label">与收支结余的差额</span><span>{{ money(cashBridge) }}</span></summary>
                    <p>结余 {{ money(view.income - view.expense) }}，加投资、估值、报销和单边转账 {{ money(view.profit + view.revaluation + view.claims + view.internal) }}，再扣除下列非现金账户的净增加额。</p>
                    <div v-for="a in view.accounts.filter(a => !['cash','wallet','bank'].includes(a.type) && a.startBalance !== a.end)" :key="a.id" class="line"><span class="value-label">{{ a.name }}</span><b>{{ money(a.end - a.startBalance) }}</b></div>
                    <p v-if="view.closing !== view.opening + view.inflow - view.outflow" role="alert">期初加净流入与期末不符，请逐笔核对。</p>
                </details>
            </template>
            <template v-else-if="page === '资产负债表'">
                <div class="metrics"><div>总资产<b>{{ money(view.assets) }}</b></div><div>总负债<b>{{ money(view.debt) }}</b></div><div>净资产<b>{{ money(view.assets - view.debt) }}</b></div></div>
                <p v-if="analysis">负债占资产 {{ ratio(view.debt,view.assets) }} · 本期净资产变化 {{ money(view.change) }} 元（不含期初建账）。</p>
                <FamilyChart :page="page" :month="month" :view="view" :blocks="blocks" :allocation-rows="allocationRows" :only-invest="onlyInvest" />
                <details v-for="a in view.accounts.filter(v=>!v.sold || v.sold.slice(0,10)>view.through)" :key="a.id">
                    <summary><FamilyIcon :name="a.name" :type="a.type" :appearance="a.appearance" /><span class="value-label">{{ a.name }} · {{ a.end < 0 ? '负债' : accountTypes[a.type] }}</span> <b>{{ money(Math.abs(a.end)) }}</b></summary>
                    <small>期初 {{ money(a.startBalance) }} · 变动 {{ money(a.end-a.startBalance) }} · 期末 {{ money(a.end) }}（欠款为负）</small>
                    <small v-if="a.type === 'property' || invested.includes(a.type)">最近估值或期初 {{ a.last ? day(a.last) : familyMinute(a.start).slice(0,10) }} {{ a.cost ? ' · 购置总额 ' + money(a.cost) : '' }}{{ a.mismatch ? ' · 待核对' : '' }}</small>
                    <button v-for="(e,i) in a.rows" :key="i" class="detail" @click="emit('open',e)"><span class="value-label">{{ day(e) }} · {{ label(e) }}</span><b>{{ money(delta(e,a.id)) }}</b></button>
                </details>
                <details :open="analysis">
                    <summary><span class="value-label">净资产变化</span><span>{{ money(view.change) }}</span></summary>
                    <p>收支结余 {{ money(view.income-view.expense) }}，投资损益 {{ money(view.profit) }}，实物估值变动 {{ money(view.revaluation) }}，医疗报销 {{ money(view.claims) }}，单边转账 {{ money(view.internal) }}。</p>
                    <button v-for="e in special" :key="e.id" class="detail" @click="emit('open',e)"><span class="value-label">{{ day(e) }} · {{ name(e.accountId) }} · {{ label(e) }}</span><b>{{ money(e.amount) }}</b></button>
                    <p v-if="view.difference" role="alert">待核对差额 {{ money(view.difference) }}</p>
                </details>
            </template>
            <template v-else>
                <div class="choices tabs">
                    <button :class="{light: onlyInvest}" @click="onlyInvest=false">全部资产</button>
                    <button :class="{light: !onlyInvest}" @click="onlyInvest=true">仅看投资</button>
                </div>
                <h2>占比基数 · {{ money(onlyInvest ? investments : view.assets) }}</h2>
                <small>{{ onlyInvest ? '投资理财总额' : '全部资产总额，未扣负债' }} · 构成只分配一次。展开可看来源。</small>
                <FamilyChart :page="page" :month="month" :view="view" :blocks="blocks" :allocation-rows="allocationRows" :only-invest="onlyInvest" />
                <details v-if="investment.accounts.length" class="investment-period">
                    <summary><span class="value-label">投资净资产变动与资金进出</span> <b>{{ money(investment.change) }} 元</b></summary>
                    <small>仅含可见的定期、货币基金、证券及融资。范围内划转互相抵销。消费与退款列入资金进出。新开账户的期初金额并入起点。</small>
                    <p>期末净额 {{ money(investment.closing) }} − 期初净额 {{ money(investment.opening) }} − 转入 {{ money(investment.inflow) }} ＋ 转出 {{ money(investment.outflow) }} ＝ {{ money(investment.change) }} 元</p>
                    <small v-if="inconsistent || investment.change!==view.profit" class="warning">核对记录与账面金额不一致，请复核历史流水。</small>
                    <small v-else>这是已入账的投资结果。未核对的期间不能推算实际盈亏或收益率。</small>
                    <div v-for="a in investment.accounts" :key="a.id" class="line">
                        <span class="value-label">{{ a.name }}</span><b class="value-pair">{{ money(a.startBalance) }} → {{ money(a.end) }}</b>
                        <small>{{ a.last?'上次核对 '+day(a.last):'起记 '+familyMinute(a.start).slice(0,10)+' · 尚未核对' }}</small>
                    </div>
                    <button v-for="(f,i) in investment.flows" :key="i" class="detail" @click="emit('open',f.entry)">
                        <span class="value-label">{{ day(f.entry) }} · {{ label(f.entry) }}</span><b>{{ money(f.value) }}</b>
                    </button>
                </details>
                <p v-if="analysis && sameScope && !inconsistent">上期投资资产 {{ money(sum(previous!.accounts,a=>invested.includes(a.type)?Math.max(0,a.end):0)) }} 元，本期 {{ money(investments) }} 元。当期已入账的投资损益为 {{ money(view.profit) }} 元，转账和消费另计。</p>
                <p v-if="!allocationRows.length">{{ onlyInvest ? '暂无投资资产' : '暂无资产' }}</p>
                <p v-if="analysis && !sameScope">请选择有相同账户范围的相邻期间，再比较变化。</p>
                <details v-for="row in allocationRows" :key="row.name">
                    <summary><span class="value-label">{{ row.name }}</span><span>{{ money(row.value) }}　<b>{{ inconsistent ? '待核对' : row.share }}</b></span>
                        <span v-if="!inconsistent" class="bar"><i :style="{ width: row.percent + '%' }"></i></span>
                        <small v-if="analysis && sameScope && !inconsistent">比上期变化 {{ money(row.change) }} 元 · {{ row.points }} 个百分点</small>
                    </summary>
                    <small v-if="analysis && sameScope && !inconsistent">上月 {{ money(row.last) }} 元 · {{ row.priorShare }}　　本月 {{ money(row.value) }} 元 · {{ row.share }}</small>
                    <div v-for="(part,i) in row.parts" :key="i" class="line"><span class="value-label">{{ part.name }}</span> <b>{{ money(part.value) }}</b></div>
                </details>
                <small v-for="a in view.accounts.filter(a => (a.type === 'property' && (!a.sold || a.sold.slice(0,10)>view.through)) || invested.includes(a.type))" :key="a.id">{{ a.name }} · 估值或期初 {{ a.last ? day(a.last) : familyMinute(a.start).slice(0,10) }}</small>
            </template>
        </template>
    </section>
</template>
