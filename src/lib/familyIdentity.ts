import type { Member } from './family';

// Keep presentation separate from the IDs used to post and filter entries.
export function financialName(m: Member): string {
    if (m.realName) return m.realName;
    return m.realName === undefined ? m.name : m.name + '（待补姓名）';
}

export function financialLabel(members: Member[], id?: string): string {
    if (id === '-1') return '家庭共同';
    const person = members.find(m => m.id === id);
    return person ? financialName(person) : '未分配';
}
