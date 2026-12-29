import { ALL_ACCOUNT_ICONS, ALL_CATEGORY_ICONS } from '../consts/icon';
import type { Appearance, accountTypes } from './family';

const accounts: Record<keyof typeof accountTypes, string> = {
    cash:'20', bank:'110', wallet:'1', fixed:'30', fund:'10', securities:'801', restricted:'560', receivable:'540',
    property:'910', credit:'100', loan:'700', margin:'800', payable:'701'
};
const categories: [RegExp,string,string][] = [
    [/餐|食|饮|饭|菜/, '1', 'ff7917'], [/房|居|租|水电|家电/, '200', '373638'], [/衣|服饰|外貌/, '100', '6b44cb'],
    [/交通|出行|车|油费/, '300', '009688'], [/通讯|通信|电话/, '400', '2596ff'], [/休闲|娱乐/, '500', 'ff315a'],
    [/学习|教育|书|文具/, '600', '9cab13'], [/人情|礼金|交际/, '700', '41bd55'], [/医疗|健康|药/, '800', 'ff3d34'],
    [/金融|银行|保险|利息/, '900', 'f79713'], [/投资|证券|股票/, '2101', '288bb3'], [/工资|收入|奖金/, '930', '30895b'],
    [/转账|还款|本金|转入|转出/, '4000', '5686c2']
];

export function iconInfo(name: string, type?: string, appearance?: Appearance) {
    const [,fallback='1000',tint='898990'] = categories.find(([pattern])=>pattern.test(name)) || [];
    const icons = type ? ALL_ACCOUNT_ICONS : ALL_CATEGORY_ICONS;
    const id = type ? accounts[type as keyof typeof accounts] || '1' : fallback;
    return {
        id: appearance?.custom ? 'data:image/png;base64,'+appearance.custom : icons[appearance?.icon || ''] ? appearance!.icon : id,
        icon: (icons[appearance?.icon || ''] || icons[id])!.icon,
        color: '#' + (appearance?.color || (type ? '9636b2' : tint))
    };
}
