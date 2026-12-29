import { describe, expect, it, vi } from 'vitest';
import { createPinia, setActivePinia } from 'pinia';
import { useTransactionCategoriesStore } from '../../stores/transactionCategory';
import { familyCategoryTree } from '../familyViews';
import type { Book } from '../family';
import services from '../services';

vi.mock('../services',()=>({default:{getAllTransactionCategories:vi.fn()}}));
vi.mock('../logger',()=>({default:{error:vi.fn()}}));

function pair(type:number,id:string,name:string,child:string) {
    const base={type,group:'',flow:'',hidden:false,order:1};
    return [{...base,id,parentId:'0',name},{...base,id:id+'1',parentId:id,name:child}];
}
const previous={scope:'all',classes:pair(2,'9','支出','餐饮')} as Book;
const updated={...previous,classes:[...previous.classes,...pair(1,'12','劳动收入','出差补贴'),
    ...pair(2,'13','日常消费','烟酒消费'),...pair(3,'14','资金调拨','银行互转')]};
describe('opening import category cache',()=>{
    it('replaces a warm list and its id map in the same session, including all three types',async()=>{
        setActivePinia(createPinia());
        const store=useTransactionCategoriesStore();
        store.replaceTransactionCategories(familyCategoryTree(previous));
        expect(store.allAvailablePrimaryCategoriesCount).toBe(1);
        store.updateTransactionCategoryListInvalidState(true);
        store.replaceTransactionCategories(familyCategoryTree(updated));
        const data=await store.loadAllCategories({force:false});
        expect(services.getAllTransactionCategories).not.toHaveBeenCalled();
        expect(data[2]!.map(c=>c.name)).toEqual(['支出','日常消费']);
        for (const c of updated.classes) {
            expect(store.allTransactionCategoriesMap[c.id]).toMatchObject({name:c.name,type:c.type,parentId:c.parentId});
        }
        expect(store.allAvailableSecondaryCategoriesCount).toBe(4);
    });
});
