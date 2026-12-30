import { describe, expect, it } from 'vitest';
import { financialName, financialLabel } from '../familyIdentity';

describe('成员姓名与财务归属', () => {
    it('昵称改变不改历史流水的受益人或归属', () => {
        const person = {id:'2',name:'昵称甲',realName:'测试甲'};
        const people = [person,{id:'3',name:'测试甲',realName:'测试乙'}];
        person.name = '昵称改过';
        expect(financialName(person)).toBe('测试甲');
        expect(financialLabel(people,'2')).toBe('测试甲');
        expect(financialLabel(people,'3')).toBe('测试乙');
        expect(financialLabel(people,'-1')).toBe('家庭共同');
        expect(financialLabel(people)).toBe('未分配');
    });
    it('未补姓名有提示，受限视图不臆造真实姓名', () => {
        expect(financialName({id:'1',name:'昵称',realName:''})).toContain('待补姓名');
        expect(financialName({id:'1',name:'昵称'})).toBe('昵称');
    });
});
